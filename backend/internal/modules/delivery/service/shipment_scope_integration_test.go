package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
)

func shipmentTestPool(t *testing.T) *pgxpool.Pool {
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
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

func testUserID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	return id
}

func internalCourierID(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var id int
	if err := pool.QueryRow(context.Background(), `SELECT id FROM master.couriers
		WHERE courier_type = 'INTERNAL' AND is_active = true ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("cari kurir internal: %v", err)
	}
	return id
}

// shipmentItemsFromReference converts reference lines into shipment input lines
// taking the remaining quantity so the test exercises a realistic payload.
func shipmentItemsFromReference(items []domain.ReferenceItem) []domain.ShipmentItemInput {
	result := make([]domain.ShipmentItemInput, 0, len(items))
	for _, item := range items {
		remaining := decimal.NewFromFloat(item.RemainingQuantity)
		if !remaining.GreaterThan(decimal.Zero) {
			continue
		}
		result = append(result, domain.ShipmentItemInput{
			ItemType:              item.ItemType,
			ProductID:             item.ProductID,
			IngredientID:          item.IngredientID,
			DeviceID:              item.DeviceID,
			DeviceName:            item.DeviceName,
			DeviceType:            item.DeviceType,
			SerialNumber:          item.SerialNumber,
			UnitID:                item.UnitID,
			BatchID:               item.BatchID,
			QuantityShipped:       remaining,
			UnitValueAmount:       decimal.NewFromFloat(item.UnitValueAmount),
			WeightGram:            decimal.NewFromFloat(item.WeightGram),
			VolumeCubicCentimeter: decimal.NewFromFloat(item.VolumeCubicCentimeter),
		})
	}
	return result
}

func cleanupShipment(t *testing.T, pool *pgxpool.Pool, shipmentID string) {
	t.Helper()
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `UPDATE purchasing.purchase_orders SET shipment_id = NULL WHERE shipment_id = $1::uuid`, shipmentID)
	_, _ = pool.Exec(ctx, `UPDATE inventory.stock_transfers SET shipment_id = NULL WHERE shipment_id = $1::uuid`, shipmentID)
	_, _ = pool.Exec(ctx, `DELETE FROM delivery.delivery_audit_logs WHERE entity_id = $1::uuid`, shipmentID)
	_, _ = pool.Exec(ctx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
}

// TestExternalInboundReferenceSearchAndAutofill memastikan pengiriman masuk
// dari PO tidak membutuhkan cabang asal, mem-backfill vendor/tujuan dari
// dokumen referensi, dan mengisi armada internal otomatis.
func TestExternalInboundReferenceSearchAndAutofill(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var poID, poNumber, poStatus string
	var vendorID, targetOutlet, companyID int
	err := pool.QueryRow(ctx, `SELECT po.id::text, po.purchase_order_number, po.status,
		po.vendor_id, po.destination_outlet_id, po.buyer_company_id
		FROM purchasing.purchase_orders po
		WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED') AND po.shipment_id IS NULL
		  AND EXISTS (SELECT 1 FROM purchasing.purchase_order_items poi
			WHERE poi.purchase_order_id = po.id AND poi.quantity_received < poi.quantity_ordered)
		ORDER BY po.created_at DESC LIMIT 1`).
		Scan(&poID, &poNumber, &poStatus, &vendorID, &targetOutlet, &companyID)
	if err != nil {
		t.Fatalf("cari PO siap kirim: %v", err)
	}

	options, err := svc.SearchReferences(ctx, domain.ReferenceSearchFilter{Scope: "EXTERNAL_INBOUND", Search: poNumber, Limit: 10})
	if err != nil {
		t.Fatalf("cari referensi inbound: %v", err)
	}
	if len(options) == 0 || options[0].ID != poID {
		t.Fatalf("PO %s harus muncul pada pencarian referensi inbound: %+v", poNumber, options)
	}

	detail, err := svc.GetReferenceDetail(ctx, "PURCHASE_ORDER", poID)
	if err != nil {
		t.Fatalf("rincian PO: %v", err)
	}
	items := shipmentItemsFromReference(detail.Items)
	if len(items) == 0 {
		t.Fatalf("PO %s tidak memiliki sisa item", poNumber)
	}

	sourceOutlet := 1
	driver, plate := "Pengemudi Manual", "B 9999 TEST"
	input := domain.ShipmentInput{
		ReferenceType:      "PURCHASE_ORDER",
		ReferenceID:        poID,
		ShipmentScope:      "EXTERNAL_INBOUND",
		CourierID:          courierID,
		CompanyID:          companyID,
		SourceOutletID:     &sourceOutlet,
		TargetOutletID:     nil,
		VendorID:           nil,
		DriverName:         &driver,
		VehiclePlateNumber: &plate,
		OriginAddress:      "Gudang Vendor",
		DestinationAddress: "Cabang Penerima",
		TotalPackages:      1,
		Items:              items,
	}
	shipmentID, err := svc.CreateShipment(ctx, input, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan inbound dari PO: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, shipmentID) })

	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan: %v", err)
	}
	if saved.ShipmentScope != "EXTERNAL_INBOUND" {
		t.Fatalf("cakupan salah: %s", saved.ShipmentScope)
	}
	if saved.SourceOutletID != nil {
		t.Fatalf("pengiriman masuk tidak boleh memiliki cabang asal: %v", *saved.SourceOutletID)
	}
	if saved.TargetOutletID == nil || *saved.TargetOutletID != targetOutlet {
		t.Fatalf("cabang tujuan harus terisi dari PO %d, dapat %v", targetOutlet, saved.TargetOutletID)
	}
	if saved.VendorID == nil || *saved.VendorID != vendorID {
		t.Fatalf("vendor harus terisi dari PO %d, dapat %v", vendorID, saved.VendorID)
	}
	if saved.DriverName == nil || *saved.DriverName != driver {
		t.Fatalf("pengemudi manual harus dipertahankan, dapat %v", saved.DriverName)
	}
	if saved.VehiclePlateNumber == nil || *saved.VehiclePlateNumber != plate {
		t.Fatalf("nomor polisi manual harus dipertahankan, dapat %v", saved.VehiclePlateNumber)
	}

	// Armada internal harus mengisi data pengemudi/kendaraan saat kosong.
	autoInput := input
	autoInput.ReferenceID = poID
	autoInput.DriverName = nil
	autoInput.VehiclePlateNumber = nil
	autoInput.DriverPhone = nil
	autoInput.VehicleType = nil
	autoShipmentID, err := svc.CreateShipment(ctx, autoInput, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan dengan armada internal: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, autoShipmentID) })
	autoSaved, err := svc.GetShipment(ctx, autoShipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan armada: %v", err)
	}
	if autoSaved.DriverName == nil || strings.TrimSpace(*autoSaved.DriverName) == "" {
		t.Fatal("nama pengemudi armada internal harus terisi otomatis")
	}
	if autoSaved.VehiclePlateNumber == nil || strings.TrimSpace(*autoSaved.VehiclePlateNumber) == "" {
		t.Fatal("nomor polisi armada internal harus terisi otomatis")
	}
}

// TestInternalTransferFromStockTransfer memastikan surat jalan transfer
// internal mengisi cabang asal/tujuan dari dokumen transfer dan menolak asal
// yang sama dengan tujuan.
func TestInternalTransferFromStockTransfer(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var transferID, transferNumber string
	var sourceOutlet, targetOutlet, companyID int
	err := pool.QueryRow(ctx, `SELECT st.id::text, st.transfer_number, st.source_outlet_id, st.target_outlet_id,
		(SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1)
		FROM inventory.stock_transfers st
		WHERE st.status = 'APPROVED' AND st.source_outlet_id <> st.target_outlet_id
		  AND EXISTS (SELECT 1 FROM inventory.stock_transfer_items sti
			WHERE sti.stock_transfer_id = st.id AND sti.quantity_sent < sti.quantity_requested)
		ORDER BY st.requested_at DESC LIMIT 1`).
		Scan(&transferID, &transferNumber, &sourceOutlet, &targetOutlet, &companyID)
	if err != nil {
		t.Fatalf("cari transfer siap kirim: %v", err)
	}

	detail, err := svc.GetReferenceDetail(ctx, "STOCK_TRANSFER", transferID)
	if err != nil {
		t.Fatalf("rincian transfer: %v", err)
	}
	items := shipmentItemsFromReference(detail.Items)
	if len(items) == 0 {
		t.Fatalf("transfer %s tidak memiliki sisa item", transferNumber)
	}

	options, err := svc.SearchReferences(ctx, domain.ReferenceSearchFilter{Scope: "INTERNAL_TRANSFER", Search: transferNumber, Limit: 10})
	if err != nil {
		t.Fatalf("cari referensi transfer: %v", err)
	}
	if len(options) == 0 || options[0].ID != transferID {
		t.Fatalf("transfer %s harus muncul pada pencarian referensi internal: %+v", transferNumber, options)
	}

	input := domain.ShipmentInput{
		ReferenceType:      "STOCK_TRANSFER",
		ReferenceID:        transferID,
		ShipmentScope:      "INTERNAL_TRANSFER",
		CourierID:          courierID,
		CompanyID:          companyID,
		SourceOutletID:     nil,
		TargetOutletID:     nil,
		OriginAddress:      "Cabang Asal",
		DestinationAddress: "Cabang Tujuan",
		TotalPackages:      1,
		Items:              items,
	}
	shipmentID, err := svc.CreateShipment(ctx, input, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan transfer internal: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, shipmentID) })

	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan transfer: %v", err)
	}
	if saved.SourceOutletID == nil || *saved.SourceOutletID != sourceOutlet {
		t.Fatalf("cabang asal harus terisi %d, dapat %v", sourceOutlet, saved.SourceOutletID)
	}
	if saved.TargetOutletID == nil || *saved.TargetOutletID != targetOutlet {
		t.Fatalf("cabang tujuan harus terisi %d, dapat %v", targetOutlet, saved.TargetOutletID)
	}

	sameOutlet := sourceOutlet
	invalid := input
	invalid.SourceOutletID = &sameOutlet
	invalid.TargetOutletID = &sameOutlet
	invalid.ReferenceID = ""
	if _, err := svc.CreateShipment(ctx, invalid, userID, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("cabang asal/tujuan sama harus ditolak, dapat: %v", err)
	}
}

// TestDeviceShipmentFromStockTransfer memastikan unit perangkat pada transfer
// antar-cabang menghasilkan baris surat jalan DEVICE dengan identitas unit,
// kuantitas terkunci 1, dan sisa referensi menjadi 0 setelah surat jalan aktif.
func TestDeviceShipmentFromStockTransfer(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var deviceID, sourceOutlet, targetOutlet int
	var deviceCode, deviceName, deviceType string
	var serialNumber *string
	err := pool.QueryRow(ctx, `SELECT d.id, d.device_code, d.device_name, COALESCE(d.device_type, ''),
		d.serial_number, d.outlet_id,
		(SELECT o.id FROM master.outlets o WHERE o.is_active = true AND o.id <> d.outlet_id ORDER BY o.id LIMIT 1)
		FROM master.devices d
		WHERE d.is_active = true AND d.operational_status = 'AVAILABLE'
		ORDER BY d.id DESC LIMIT 1`).
		Scan(&deviceID, &deviceCode, &deviceName, &deviceType, &serialNumber, &sourceOutlet, &targetOutlet)
	if err != nil {
		t.Fatalf("cari perangkat tersedia: %v", err)
	}

	var transferID string
	transferNumber := "TRF-UJI-DEV-" + uuid.NewString()[:8]
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, notes)
		VALUES ($1, $2, $3, $4::uuid, 'APPROVED', 'Uji surat jalan perangkat')
		RETURNING id::text`,
		transferNumber, sourceOutlet, targetOutlet, userID).Scan(&transferID); err != nil {
		t.Fatalf("buat fixture transfer perangkat: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, device_id, device_name, device_type, quantity_requested, quantity_sent)
		VALUES ($1::uuid, 'DEVICE', $2, $3, NULLIF($4, ''), 1, 0)`,
		transferID, deviceID, deviceName, deviceType); err != nil {
		t.Fatalf("buat item transfer perangkat: %v", err)
	}

	detail, err := svc.GetReferenceDetail(ctx, "STOCK_TRANSFER", transferID)
	if err != nil {
		t.Fatalf("rincian transfer perangkat: %v", err)
	}
	if len(detail.Items) != 1 {
		t.Fatalf("transfer perangkat harus memiliki 1 item, dapat %d", len(detail.Items))
	}
	line := detail.Items[0]
	if line.ItemType != "DEVICE" || line.DeviceID == nil || *line.DeviceID != deviceID {
		t.Fatalf("item referensi bukan perangkat yang benar: %+v", line)
	}
	if line.ItemName != deviceName || line.ItemCode != deviceCode {
		t.Fatalf("identitas perangkat salah: nama=%q kode=%q", line.ItemName, line.ItemCode)
	}
	if line.QuantityReference != 1 || line.RemainingQuantity != 1 {
		t.Fatalf("kuantitas referensi perangkat harus 1/1, dapat %v/%v", line.QuantityReference, line.RemainingQuantity)
	}
	if line.SerialNumber == nil || serialNumber == nil || *line.SerialNumber != *serialNumber {
		t.Fatalf("serial number perangkat harus terbawa, dapat %v", line.SerialNumber)
	}

	items := shipmentItemsFromReference(detail.Items)
	var companyID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	input := domain.ShipmentInput{
		ReferenceType:      "STOCK_TRANSFER",
		ReferenceID:        transferID,
		ShipmentScope:      "INTERNAL_TRANSFER",
		CourierID:          courierID,
		CompanyID:          companyID,
		OriginAddress:      "Cabang Asal",
		DestinationAddress: "Cabang Tujuan",
		TotalPackages:      1,
		Items:              items,
	}
	shipmentID, err := svc.CreateShipment(ctx, input, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan perangkat dari transfer: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, shipmentID) })

	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan perangkat: %v", err)
	}
	if len(saved.Items) != 1 {
		t.Fatalf("surat jalan harus memiliki 1 item, dapat %d", len(saved.Items))
	}
	savedItem := saved.Items[0]
	if savedItem.ItemType != "DEVICE" || savedItem.DeviceID == nil || *savedItem.DeviceID != deviceID {
		t.Fatalf("baris surat jalan bukan perangkat yang benar: %+v", savedItem)
	}
	if savedItem.ItemName != deviceName || savedItem.ItemCode != deviceCode {
		t.Fatalf("identitas perangkat surat jalan salah: %+v", savedItem)
	}
	if savedItem.SerialNumber == nil || *savedItem.SerialNumber != *serialNumber {
		t.Fatalf("serial number surat jalan salah: %v", savedItem.SerialNumber)
	}
	if !savedItem.QuantityShipped.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("kuantitas kirim perangkat harus 1, dapat %s", savedItem.QuantityShipped)
	}

	after, err := svc.GetReferenceDetail(ctx, "STOCK_TRANSFER", transferID)
	if err != nil {
		t.Fatalf("rincian transfer setelah surat jalan: %v", err)
	}
	if len(after.Items) != 1 || after.Items[0].RemainingQuantity != 0 {
		t.Fatalf("sisa perangkat harus 0 setelah surat jalan aktif, dapat %+v", after.Items)
	}
}

// TestDeviceShipmentFromPurchaseOrderBeforeGRN memastikan PO berisi perangkat
// yang belum diterima (belum ada unit fisik) tetap dapat dibuat surat jalannya
// dengan device_id kosong dan nama perangkat dari PO.
func TestDeviceShipmentFromPurchaseOrderBeforeGRN(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var poID, poNumber, poDeviceName string
	var vendorID, targetOutlet, companyID int
	err := pool.QueryRow(ctx, `SELECT po.id::text, po.purchase_order_number,
		po.vendor_id, po.destination_outlet_id, po.buyer_company_id, poi.device_name
		FROM purchasing.purchase_orders po
		JOIN purchasing.purchase_order_items poi ON poi.purchase_order_id = po.id
		WHERE po.status IN ('APPROVED', 'PARTIALLY_RECEIVED')
		  AND po.shipment_id IS NULL
		  AND poi.item_type = 'DEVICE'
		  AND poi.reference_device_id IS NULL
		  AND poi.quantity_received < poi.quantity_ordered
		ORDER BY po.created_at DESC, poi.created_at ASC LIMIT 1`).
		Scan(&poID, &poNumber, &vendorID, &targetOutlet, &companyID, &poDeviceName)
	if err != nil {
		t.Fatalf("cari PO perangkat sebelum GRN: %v", err)
	}

	detail, err := svc.GetReferenceDetail(ctx, "PURCHASE_ORDER", poID)
	if err != nil {
		t.Fatalf("rincian PO perangkat: %v", err)
	}
	if detail.CompanyID == nil || *detail.CompanyID != companyID {
		t.Fatalf("company_id PO harus terbawa %d, dapat %v", companyID, detail.CompanyID)
	}
	deviceLineFound := false
	for _, line := range detail.Items {
		if line.ItemType != "DEVICE" {
			continue
		}
		deviceLineFound = true
		if line.ItemName == "" || line.ItemCode != "DEV" {
			t.Fatalf("item perangkat PO harus memiliki nama dan kode DEV: %+v", line)
		}
	}
	if !deviceLineFound {
		t.Fatalf("PO %s tidak memiliki item perangkat", poNumber)
	}

	items := shipmentItemsFromReference(detail.Items)
	for i := range items {
		if items[i].ItemType == "DEVICE" {
			items[i].DeviceID = nil
		}
	}
	input := domain.ShipmentInput{
		ReferenceType:      "PURCHASE_ORDER",
		ReferenceID:        poID,
		ShipmentScope:      "EXTERNAL_INBOUND",
		CourierID:          courierID,
		CompanyID:          companyID,
		OriginAddress:      "Gudang Vendor",
		DestinationAddress: "Cabang Penerima",
		TotalPackages:      1,
		Items:              items,
	}
	shipmentID, err := svc.CreateShipment(ctx, input, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan perangkat dari PO: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, shipmentID) })

	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan perangkat dari PO: %v", err)
	}
	if saved.VendorID == nil || *saved.VendorID != vendorID {
		t.Fatalf("vendor PO harus terisi %d, dapat %v", vendorID, saved.VendorID)
	}
	if saved.TargetOutletID == nil || *saved.TargetOutletID != targetOutlet {
		t.Fatalf("cabang tujuan PO harus terisi %d, dapat %v", targetOutlet, saved.TargetOutletID)
	}
	deviceSaved := false
	deviceNameMatched := false
	for _, item := range saved.Items {
		if item.ItemType != "DEVICE" {
			continue
		}
		deviceSaved = true
		if item.DeviceID != nil {
			t.Fatalf("perangkat PO sebelum GRN tidak harus memiliki device_id: %v", *item.DeviceID)
		}
		if item.DeviceName == nil || strings.TrimSpace(*item.DeviceName) == "" {
			t.Fatalf("nama perangkat PO harus tersimpan: %+v", item)
		}
		if *item.DeviceName == poDeviceName {
			deviceNameMatched = true
		}
		if item.ItemName == "" || item.ItemCode != "DEV" {
			t.Fatalf("identitas perangkat PO harus valid: %+v", item)
		}
	}
	if !deviceSaved || !deviceNameMatched {
		t.Fatalf("surat jalan PO %s tidak menyimpan baris perangkat %q", poNumber, poDeviceName)
	}
}

// TestExternalOutboundRequiresRecipient memastikan pengiriman keluar wajib
// memiliki penerima eksternal dan cabang tujuan dikosongkan.
func TestExternalOutboundRequiresRecipient(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var companyID, outletID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&outletID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	var productID, unitID int
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&productID, &unitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}

	base := domain.ShipmentInput{
		ReferenceType:      "MANUAL",
		ReferenceID:        uuid.NewString(),
		ShipmentScope:      "EXTERNAL_OUTBOUND",
		CourierID:          courierID,
		CompanyID:          companyID,
		SourceOutletID:     &outletID,
		TargetOutletID:     &outletID,
		OriginAddress:      "Cabang Asal",
		DestinationAddress: "Alamat Penerima",
		TotalPackages:      1,
		Items: []domain.ShipmentItemInput{{
			ItemType:        "PRODUCT",
			ProductID:       &productID,
			UnitID:          unitID,
			QuantityShipped: decimal.NewFromInt(1),
			UnitValueAmount: decimal.NewFromInt(1000),
			WeightGram:      decimal.NewFromInt(10),
		}},
	}
	if _, err := svc.CreateShipment(ctx, base, userID, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("pengiriman keluar tanpa penerima harus ditolak, dapat: %v", err)
	}

	name, address := "Penerima Uji", "Jl. Uji No. 1"
	base.ExternalPartyName = &name
	base.ExternalPartyAddress = &address
	shipmentID, err := svc.CreateShipment(ctx, base, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan keluar: %v", err)
	}
	t.Cleanup(func() { cleanupShipment(t, pool, shipmentID) })
	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan keluar: %v", err)
	}
	if saved.TargetOutletID != nil {
		t.Fatalf("pengiriman keluar tidak boleh memiliki cabang tujuan: %v", *saved.TargetOutletID)
	}
	if saved.ExternalPartyName == nil || *saved.ExternalPartyName != name {
		t.Fatalf("nama penerima eksternal harus tersimpan, dapat %v", saved.ExternalPartyName)
	}
}
