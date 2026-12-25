package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

type deviceMovementFixture struct {
	UserID         string
	SourceOutletID int
	TargetOutletID int
	RoomAID        int
	RoomBID        int
}

type deviceMovementHarness struct {
	svc  *Service
	pool *pgxpool.Pool
	fix  deviceMovementFixture
}

func newDeviceMovementHarness(t *testing.T) *deviceMovementHarness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)

	f := deviceMovementFixture{}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&f.UserID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.SourceOutletID); err != nil {
		t.Fatalf("cari cabang asal: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, f.SourceOutletID).
		Scan(&f.TargetOutletID); err != nil {
		t.Fatalf("cari cabang tujuan: %v", err)
	}
	stamp := time.Now().Format("20060102150405")
	for _, room := range []struct {
		code string
		name string
		dest *int
	}{
		{"TST-A-" + stamp, "Ruang Uji A " + stamp, &f.RoomAID},
		{"TST-B-" + stamp, "Ruang Uji B " + stamp, &f.RoomBID},
	} {
		if err := pool.QueryRow(ctx, `INSERT INTO master.rooms (outlet_id, code, name, room_type)
			VALUES ($1, $2, $3, 'TREATMENT') RETURNING id`, f.SourceOutletID, room.code, room.name).Scan(room.dest); err != nil {
			t.Fatalf("siapkan ruangan uji: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE master.devices SET room_id = NULL WHERE room_id IN ($1, $2)`, f.RoomAID, f.RoomBID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM master.rooms WHERE id IN ($1, $2)`, f.RoomAID, f.RoomBID)
	})

	return &deviceMovementHarness{
		svc:  New(repository.New(pool)),
		pool: pool,
		fix:  f,
	}
}

func (h *deviceMovementHarness) insertDevice(t *testing.T, code, name, serial, status string, roomID *int) int {
	t.Helper()
	var id int
	if err := h.pool.QueryRow(context.Background(), `INSERT INTO master.devices
		(outlet_id, device_code, device_name, device_type, serial_number, operational_status, room_id, is_active, acquisition_cost)
		VALUES ($1, $2, $3, 'MEDICAL', $4, $5, $6, true, 7500000)
		RETURNING id`, h.fix.SourceOutletID, code, name, serial, status, roomID).Scan(&id); err != nil {
		t.Fatalf("siapkan perangkat uji: %v", err)
	}
	return id
}

func (h *deviceMovementHarness) deviceState(t *testing.T, deviceID int) (int, string, *int) {
	t.Helper()
	var outletID int
	var status string
	var roomID *int
	if err := h.pool.QueryRow(context.Background(), `SELECT outlet_id, operational_status, room_id
		FROM master.devices WHERE id = $1`, deviceID).Scan(&outletID, &status, &roomID); err != nil {
		t.Fatalf("baca status perangkat: %v", err)
	}
	return outletID, status, roomID
}

// TestDeviceManualTransferWritesStockMovements proves a hand-made DEVICE
// transfer locks the unit in transit, re-homes it on receipt, and records one
// non-stock movement row per direction so the ledger shows the unit trail.
func TestDeviceManualTransferWritesStockMovements(t *testing.T) {
	h := newDeviceMovementHarness(t)
	ctx := context.Background()
	stamp := time.Now().Format("20060102150405000000")

	deviceID := h.insertDevice(t, "DEV-TRF-"+stamp, "Ultrasound Portable", "SN-TRF-"+stamp, "AVAILABLE", nil)
	var transferID, transferNumber string
	t.Cleanup(func() {
		ctx := context.Background()
		if transferID != "" {
			deleteInventoryJournals(t, h.pool, transferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE reference_number = $1`, transferNumber)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		}
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, deviceID)
	})

	transfer, err := h.svc.CreateTransfer(ctx, domain.TransferCreateRequest{
		SourceOutletID: &h.fix.SourceOutletID,
		TargetOutletID: h.fix.TargetOutletID,
		Notes:          strPtr("Uji transfer perangkat manual " + stamp),
		Items: []domain.TransferItemRequest{{
			ItemType: "DEVICE",
			DeviceID: &deviceID,
			Quantity: 1,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat transfer perangkat: %v", err)
	}
	transferID = transfer.ID
	transferNumber = transfer.TransferNumber
	if len(transfer.Items) != 1 {
		t.Fatalf("transfer perangkat harus punya satu baris, dapat %d", len(transfer.Items))
	}
	item := transfer.Items[0]
	if item.ItemType != "DEVICE" || item.DeviceID == nil || *item.DeviceID != deviceID {
		t.Fatalf("baris transfer harus menautkan perangkat %d, dapat %s/%v", deviceID, item.ItemType, item.DeviceID)
	}
	if item.DeviceCode == nil || *item.DeviceCode != "DEV-TRF-"+stamp {
		t.Fatalf("detail transfer harus memuat kode perangkat, dapat %v", item.DeviceCode)
	}
	if item.SerialNumber == nil || *item.SerialNumber != "SN-TRF-"+stamp {
		t.Fatalf("detail transfer harus memuat nomor seri, dapat %v", item.SerialNumber)
	}
	if item.DeviceType == nil || *item.DeviceType != "MEDICAL" {
		t.Fatalf("detail transfer harus memuat jenis perangkat, dapat %v", item.DeviceType)
	}
	if _, status, _ := h.deviceState(t, deviceID); status != "IN_TRANSIT" {
		t.Fatalf("perangkat harus IN_TRANSIT setelah dibuat transfer, dapat %s", status)
	}

	if _, err := h.svc.ApproveTransfer(ctx, transferID, h.fix.UserID); err != nil {
		t.Fatalf("setujui transfer perangkat: %v", err)
	}
	if _, err := h.svc.ShipTransfer(ctx, transferID, domain.TransferShipRequest{
		Items: []domain.TransferShipItem{{ID: item.ID, QuantitySent: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("kirim transfer perangkat: %v", err)
	}

	var outCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.stock_movements m
		JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
		WHERE m.reference_number = $1 AND m.movement_type = 'TRANSFER_OUT'
		  AND d.item_type = 'DEVICE' AND d.device_id = $2 AND d.quantity = 1`, transferNumber, deviceID).Scan(&outCount); err != nil {
		t.Fatalf("hitung mutasi keluar perangkat: %v", err)
	}
	if outCount != 1 {
		t.Fatalf("pengiriman perangkat harus mencatat 1 baris mutasi keluar, dapat %d", outCount)
	}

	if _, err := h.svc.ReceiveTransfer(ctx, transferID, domain.TransferReceiveRequest{
		Items: []domain.TransferReceiveItem{{ID: item.ID, QuantityReceived: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("terima transfer perangkat: %v", err)
	}

	var inCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.stock_movements m
		JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
		WHERE m.reference_number = $1 AND m.movement_type = 'TRANSFER_IN'
		  AND d.item_type = 'DEVICE' AND d.device_id = $2`, transferNumber, deviceID).Scan(&inCount); err != nil {
		t.Fatalf("hitung mutasi masuk perangkat: %v", err)
	}
	if inCount != 1 {
		t.Fatalf("penerimaan perangkat harus mencatat 1 baris mutasi masuk, dapat %d", inCount)
	}
	var trDebitOutlet, trCreditOutlet *int
	var trDebit, trCredit, trCode string
	if err := h.pool.QueryRow(ctx, `SELECT dl.outlet_id, cl.outlet_id, dl.debit_amount::text, cl.credit_amount::text, coa.account_code
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts coa ON coa.id = dl.account_id
		WHERE je.source_document_type = 'STOCK_TRANSFER' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'STOCK_TRANSFER_COMPLETE'`, transferID).
		Scan(&trDebitOutlet, &trCreditOutlet, &trDebit, &trCredit, &trCode); err != nil {
		t.Fatalf("baca jurnal transfer perangkat: %v", err)
	}
	if trDebitOutlet == nil || *trDebitOutlet != h.fix.TargetOutletID ||
		trCreditOutlet == nil || *trCreditOutlet != h.fix.SourceOutletID ||
		trDebit != "7500000.0000" || trCredit != "7500000.0000" || trCode != "1200" {
		t.Fatalf("jurnal transfer perangkat salah: akun=%s debit=%s@%v kredit=%s@%v",
			trCode, trDebit, trDebitOutlet, trCredit, trCreditOutlet)
	}

	outletID, status, _ := h.deviceState(t, deviceID)
	if outletID != h.fix.TargetOutletID || status != "AVAILABLE" {
		t.Fatalf("perangkat harus AVAILABLE di cabang tujuan %d, dapat %s/%d", h.fix.TargetOutletID, status, outletID)
	}

	// Damaged devices land in maintenance instead of becoming available.
	var damagedID int
	if err := h.pool.QueryRow(ctx, `INSERT INTO master.devices
		(outlet_id, device_code, device_name, device_type, serial_number, operational_status, is_active, acquisition_cost)
		VALUES ($1, $2, 'Laser Unit', 'MEDICAL', $3, 'AVAILABLE', true, 9000000)
		RETURNING id`, h.fix.TargetOutletID, "DEV-DMG-TRF-"+stamp, "SN-DMG-TRF-"+stamp).Scan(&damagedID); err != nil {
		t.Fatalf("siapkan perangkat rusak: %v", err)
	}
	var damagedTransferID, damagedTransferNumber string
	t.Cleanup(func() {
		ctx := context.Background()
		if damagedTransferID != "" {
			deleteInventoryJournals(t, h.pool, damagedTransferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE reference_number = $1`, damagedTransferNumber)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, damagedTransferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, damagedTransferID)
		}
		_, _ = h.pool.Exec(ctx, `UPDATE master.devices SET room_id = NULL WHERE id = $1`, damagedID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, damagedID)
	})
	damagedTransfer, err := h.svc.CreateTransfer(ctx, domain.TransferCreateRequest{
		SourceOutletID: &h.fix.TargetOutletID,
		TargetOutletID: h.fix.SourceOutletID,
		Items: []domain.TransferItemRequest{{
			ItemType: "DEVICE",
			DeviceID: &damagedID,
			Quantity: 1,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat transfer perangkat rusak: %v", err)
	}
	damagedTransferID = damagedTransfer.ID
	damagedTransferNumber = damagedTransfer.TransferNumber
	damagedItemID := damagedTransfer.Items[0].ID
	if _, err := h.svc.ApproveTransfer(ctx, damagedTransferID, h.fix.UserID); err != nil {
		t.Fatalf("setujui transfer perangkat rusak: %v", err)
	}
	if _, err := h.svc.ShipTransfer(ctx, damagedTransferID, domain.TransferShipRequest{
		Items: []domain.TransferShipItem{{ID: damagedItemID, QuantitySent: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("kirim transfer perangkat rusak: %v", err)
	}
	if _, err := h.svc.ReceiveTransfer(ctx, damagedTransferID, domain.TransferReceiveRequest{
		Items: []domain.TransferReceiveItem{{ID: damagedItemID, QuantityDamaged: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("terima transfer perangkat rusak: %v", err)
	}
	outletID, status, _ = h.deviceState(t, damagedID)
	if outletID != h.fix.SourceOutletID || status != "MAINTENANCE" {
		t.Fatalf("perangkat rusak harus MAINTENANCE di cabang asal, dapat %s/%d", status, outletID)
	}
}

// TestDeviceManualMovementRoomAndMaintenance covers the manual movement ledger
// for devices: room relocation, maintenance toggle, inbound adjustment, the
// list filter, and the guards that keep device actions device-only.
func TestDeviceManualMovementRoomAndMaintenance(t *testing.T) {
	h := newDeviceMovementHarness(t)
	ctx := context.Background()
	stamp := time.Now().Format("20060102150405000000")
	source := h.fix.SourceOutletID

	deviceID := h.insertDevice(t, "DEV-MV-"+stamp, "Patient Monitor", "SN-MV-"+stamp, "AVAILABLE", &h.fix.RoomAID)
	movementIDs := make([]string, 0, 4)
	t.Cleanup(func() {
		ctx := context.Background()
		for _, id := range movementIDs {
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, id)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE id = $1::uuid`, id)
		}
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, deviceID)
	})

	postMovement := func(movementType, direction string, item domain.ManualMovementItem) *domain.MovementRow {
		t.Helper()
		row, err := h.svc.CreateManualMovement(ctx, domain.ManualMovementRequest{
			OutletID:     &source,
			MovementType: movementType,
			Direction:    direction,
			Notes:        strPtr(fmt.Sprintf("Uji %s %s", movementType, stamp)),
			Items:        []domain.ManualMovementItem{item},
		}, "", h.fix.UserID, nil)
		if err != nil {
			t.Fatalf("catat mutasi %s: %v", movementType, err)
		}
		movementIDs = append(movementIDs, row.ID)
		return row
	}

	// 1. Relocation moves the unit into the target room.
	roomB := h.fix.RoomBID
	relocation := postMovement("ROOM_RELOCATION", "OUT", domain.ManualMovementItem{
		ItemType: "DEVICE",
		DeviceID: &deviceID,
		RoomID:   &roomB,
		Quantity: 1,
	})
	if outgoing, status, roomID := h.deviceState(t, deviceID); outgoing != source || status != "AVAILABLE" || roomID == nil || *roomID != h.fix.RoomBID {
		t.Fatalf("relokasi harus memindahkan perangkat ke ruang B, dapat cabang=%d status=%s ruang=%v", outgoing, status, roomID)
	}
	if len(relocation.Details) != 1 {
		t.Fatalf("mutasi relokasi harus punya satu rincian, dapat %d", len(relocation.Details))
	}
	detail := relocation.Details[0]
	if detail.ItemType != "DEVICE" || detail.DeviceID == nil || *detail.DeviceID != deviceID {
		t.Fatalf("rincian mutasi harus menautkan perangkat %d, dapat %s/%v", deviceID, detail.ItemType, detail.DeviceID)
	}
	if detail.DeviceCode == nil || *detail.DeviceCode != "DEV-MV-"+stamp {
		t.Fatalf("rincian mutasi harus memuat kode perangkat, dapat %v", detail.DeviceCode)
	}
	if detail.SerialNumber == nil || *detail.SerialNumber != "SN-MV-"+stamp {
		t.Fatalf("rincian mutasi harus memuat nomor seri, dapat %v", detail.SerialNumber)
	}
	if detail.DeviceType == nil || *detail.DeviceType != "MEDICAL" {
		t.Fatalf("rincian mutasi harus memuat jenis perangkat, dapat %v", detail.DeviceType)
	}
	if detail.RoomName == nil || !strings.Contains(*detail.RoomName, "Ruang Uji B") {
		t.Fatalf("rincian mutasi harus memuat nama ruangan tujuan, dapat %v", detail.RoomName)
	}
	if detail.Quantity != 1 {
		t.Fatalf("kuantitas mutasi perangkat harus 1, dapat %v", detail.Quantity)
	}

	// 2. Maintenance out, then back in.
	postMovement("MAINTENANCE_OUT", "OUT", domain.ManualMovementItem{ItemType: "DEVICE", DeviceID: &deviceID, Quantity: 1})
	if _, status, _ := h.deviceState(t, deviceID); status != "MAINTENANCE" {
		t.Fatalf("perangkat harus MAINTENANCE setelah keluar perawatan, dapat %s", status)
	}
	postMovement("MAINTENANCE_IN", "IN", domain.ManualMovementItem{ItemType: "DEVICE", DeviceID: &deviceID, Quantity: 1})
	if _, status, _ := h.deviceState(t, deviceID); status != "AVAILABLE" {
		t.Fatalf("perangkat harus AVAILABLE setelah selesai perawatan, dapat %s", status)
	}

	// 3. Inbound adjustment restores availability (and may set the room).
	postMovement("ADJUSTMENT_IN", "IN", domain.ManualMovementItem{
		ItemType: "DEVICE",
		DeviceID: &deviceID,
		RoomID:   &h.fix.RoomAID,
		Quantity: 1,
	})
	if _, status, roomID := h.deviceState(t, deviceID); status != "AVAILABLE" || roomID == nil || *roomID != h.fix.RoomAID {
		t.Fatalf("penyesuaian masuk harus mengembalikan perangkat ke ruang A, dapat status=%s ruang=%v", status, roomID)
	}

	// 4. Guards: device actions reject non-device rows, and device rows reject
	// stock movement types.
	if _, err := h.svc.CreateManualMovement(ctx, domain.ManualMovementRequest{
		OutletID:     &source,
		MovementType: "ROOM_RELOCATION",
		Direction:    "OUT",
		Items: []domain.ManualMovementItem{{
			ItemType: "DEVICE",
			DeviceID: &deviceID,
			Quantity: 2,
		}},
	}, "", h.fix.UserID, nil); err == nil {
		t.Fatal("kuantitas perangkat selain 1 harus ditolak")
	}
	if _, err := h.svc.CreateManualMovement(ctx, domain.ManualMovementRequest{
		OutletID:     &source,
		MovementType: "MAINTENANCE_IN",
		Direction:    "IN",
		Items:        []domain.ManualMovementItem{{ItemType: "DEVICE", DeviceID: &deviceID, Quantity: 1}},
	}, "", h.fix.UserID, nil); err == nil {
		t.Fatal("selesai perawatan untuk perangkat yang tidak dalam perawatan harus ditolak")
	}
	if _, err := h.svc.CreateManualMovement(ctx, domain.ManualMovementRequest{
		OutletID:     &source,
		MovementType: "ADJUSTMENT",
		Direction:    "IN",
		Items:        []domain.ManualMovementItem{{ItemType: "DEVICE", DeviceID: &deviceID, Quantity: 1}},
	}, "", h.fix.UserID, nil); err == nil {
		t.Fatal("jenis mutasi stok biasa tidak boleh dipakai untuk perangkat")
	}

	// 5. Ledger filter: DEVICE movements are searchable by device identity.
	page, err := h.svc.ListMovements(ctx, domain.MovementFilter{ItemType: "DEVICE", Search: "DEV-MV-" + stamp, Page: 1, Limit: 50}, nil)
	if err != nil {
		t.Fatalf("baca buku mutasi perangkat: %v", err)
	}
	if len(page.Items) != len(movementIDs) {
		t.Fatalf("filter perangkat harus memuat %d mutasi, dapat %d", len(movementIDs), len(page.Items))
	}
	for _, row := range page.Items {
		if row.MovementType == "ADJUSTMENT" {
			t.Fatalf("mutasi stok biasa tidak boleh muncul pada filter perangkat: %s", row.MovementType)
		}
	}
	productPage, err := h.svc.ListMovements(ctx, domain.MovementFilter{ItemType: "PRODUCT", Search: "DEV-MV-" + stamp, Page: 1, Limit: 50}, nil)
	if err != nil {
		t.Fatalf("baca buku mutasi produk: %v", err)
	}
	if len(productPage.Items) != 0 {
		t.Fatalf("filter produk tidak boleh memuat mutasi perangkat, dapat %d", len(productPage.Items))
	}
}
