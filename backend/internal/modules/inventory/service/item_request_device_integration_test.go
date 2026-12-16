package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

func testDeviceSuffix() string {
	return fmt.Sprintf("%d", time.Now().UnixNano()%100000000)
}

func insertTestDevice(t *testing.T, pool *pgxpool.Pool, outletID int, code, name, deviceType,
	brand, model, serial string, roomID *int, status string, active bool) int {
	t.Helper()
	var id int
	if err := pool.QueryRow(context.Background(), `INSERT INTO master.devices
		(outlet_id, device_code, device_name, device_type, brand, model_name, serial_number,
		 room_id, operational_status, is_active, acquisition_cost)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9, $10, 1000000)
		RETURNING id`,
		outletID, code, name, deviceType, brand, model, serial, roomID, status, active).Scan(&id); err != nil {
		t.Fatalf("siapkan perangkat uji %s: %v", code, err)
	}
	return id
}

func cleanupDeviceRequestArtifacts(t *testing.T, pool *pgxpool.Pool, requestIDs []string) {
	t.Helper()
	ctx := context.Background()
	for _, id := range requestIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs
			WHERE entity_id = $1::uuid
			   OR entity_id IN (SELECT stock_transfer_id FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid)`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items
			WHERE stock_transfer_id IN (SELECT stock_transfer_id FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid)`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfers
			WHERE id IN (SELECT stock_transfer_id FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid)`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs
			WHERE entity_id IN (
				SELECT id FROM purchasing.purchase_requests
				WHERE item_request_id = $1::uuid
				   OR id IN (SELECT purchase_request_id FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid))`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_order_links
			WHERE purchase_request_id IN (
				SELECT id FROM purchasing.purchase_requests
				WHERE item_request_id = $1::uuid
				   OR id IN (SELECT purchase_request_id FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid))`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_items
			WHERE purchase_request_id IN (
				SELECT id FROM purchasing.purchase_requests
				WHERE item_request_id = $1::uuid
				   OR id IN (SELECT purchase_request_id FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid))`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests
			WHERE item_request_id = $1::uuid
			   OR id IN (SELECT purchase_request_id FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid)`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, id)
	}
}

func cleanupTestDevices(pool *pgxpool.Pool, deviceIDs []int, roomID int) {
	ctx := context.Background()
	for _, id := range deviceIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, id)
	}
	if roomID > 0 {
		_, _ = pool.Exec(ctx, `DELETE FROM master.rooms WHERE id = $1`, roomID)
	}
}

func createApprovedDeviceRequest(t *testing.T, svc *Service, f itemRequestFixture, deviceName, deviceType,
	brand, model string, quantity int64) *domain.ItemRequestRow {
	t.Helper()
	ctx := context.Background()
	var deviceTypePtr *string
	if deviceType != "" {
		deviceTypePtr = &deviceType
	}
	var brandPtr, modelPtr *string
	if brand != "" {
		brandPtr = &brand
	}
	if model != "" {
		modelPtr = &model
	}
	created, err := svc.CreateItemRequest(ctx, domain.ItemRequestInput{
		RequestingOutletID:     f.OutletID,
		RequestingDepartmentID: f.DepartmentID,
		Purpose:                "OUTLET_REPLENISHMENT",
		Urgency:                "NORMAL",
		Items: []domain.ItemRequestItemInput{{
			ItemType:    "DEVICE",
			DeviceType:  deviceTypePtr,
			DeviceName:  &deviceName,
			DeviceBrand: brandPtr,
			DeviceModel: modelPtr,
			UnitID:      f.UnitID,
			Quantity:    decimal.NewFromInt(quantity),
		}},
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("buat permintaan perangkat %q: %v", deviceName, err)
	}
	for _, step := range []struct {
		name string
		fn   func(context.Context, string, string) error
	}{
		{"submit", svc.SubmitItemRequest},
		{"validate", svc.ValidateItemRequest},
		{"approve", svc.ApproveItemRequest},
	} {
		if err := step.fn(ctx, created.ID, f.UserID); err != nil {
			t.Fatalf("%s permintaan perangkat: %v", step.name, err)
		}
	}
	return created
}

// TestDeviceRealATPStrictSpecificationAndPurchaseRequestNormalization
// memastikan perangkat baru yang tidak ada di gudang pusat bernilai Real ATP 0
// meskipun ada perangkat AVAILABLE lain, triage transfer menolak dengan pesan
// kekurangan unit, dan triage ke PR menormalkan kolom DEVICE tanpa melanggar
// constraint.
func TestDeviceRealATPStrictSpecificationAndPurchaseRequestNormalization(t *testing.T) {
	svc, pool, f := newItemRequestHarness(t)
	ctx := context.Background()
	suffix := testDeviceSuffix()

	var requestIDs []string
	var deviceIDs []int
	t.Cleanup(func() {
		cleanupDeviceRequestArtifacts(t, pool, requestIDs)
		cleanupTestDevices(pool, deviceIDs, 0)
	})

	// Tiga perangkat lain berstatus AVAILABLE di gudang pusat tidak boleh ikut
	// terhitung karena nama dan spesifikasinya berbeda.
	for i := 1; i <= 3; i++ {
		deviceIDs = append(deviceIDs, insertTestDevice(t, pool, f.CentralID,
			fmt.Sprintf("E2E-OTH-%s-%d", suffix, i),
			fmt.Sprintf("Perangkat Lain %s %d", suffix, i), "MEDICAL",
			"GE Healthcare", "Venue", fmt.Sprintf("SN-OTH-%s-%d", suffix, i), nil, "AVAILABLE", true))
	}

	uniqueName := fmt.Sprintf("E2E USG Baru %s", suffix)
	request := createApprovedDeviceRequest(t, svc, f, uniqueName, "MEDICAL", "Philips", "IntelliVue MX450", 1)
	requestIDs = append(requestIDs, request.ID)
	lineID := request.Items[0].ID

	triage, err := svc.ListTriageLines(ctx, domain.TriageFilter{Search: request.ItemRequestNumber, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("baca triage perangkat baru: %v", err)
	}
	if len(triage.Items) != 1 {
		t.Fatalf("triage perangkat baru harus 1 baris, dapat %d", len(triage.Items))
	}
	if !triage.Items[0].RealATP.Equal(decimal.Zero) {
		t.Fatalf("Real ATP perangkat baru tanpa unit cocok harus 0, dapat %s", triage.Items[0].RealATP.String())
	}

	units, err := svc.ListTriageDeviceUnits(ctx, lineID, f.CentralID, "")
	if err != nil {
		t.Fatalf("daftar unit perangkat: %v", err)
	}
	if len(units) != 0 {
		t.Fatalf("pemilih unit perangkat harus kosong untuk spesifikasi baru, dapat %d unit", len(units))
	}

	if _, err := svc.BulkTriageTransfers(ctx, domain.BulkTransferInput{
		LineIDs:        []string{lineID},
		SourceOutletID: f.CentralID,
	}, f.UserID, nil); !errors.Is(err, ErrInsufficientDeviceUnits) {
		t.Fatalf("triage transfer tanpa unit cocok harus ErrInsufficientDeviceUnits, dapat %v", err)
	}

	// Baris kedua sengaja tidak mengisi jenis perangkat; triage PR wajib
	// menormalkan device_type menjadi OTHER.
	prDeviceName := fmt.Sprintf("E2E Pulse Oximeter %s", suffix)
	prRequest := createApprovedDeviceRequest(t, svc, f, prDeviceName, "", "Masimo", "Radical-7", 2)
	requestIDs = append(requestIDs, prRequest.ID)
	prLineID := prRequest.Items[0].ID

	result, err := svc.BulkTriagePurchaseRequests(ctx, domain.BulkPurchaseRequestInput{
		LineIDs:             []string{prLineID},
		DestinationOutletID: f.CentralID,
		Notes:               strPtr("Triage E2E perangkat " + suffix),
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("triage perangkat ke PR: %v", err)
	}
	if result.PurchaseRequestID == "" || result.PurchaseRequestNumber == "" {
		t.Fatal("triage ke PR harus mengembalikan nomor permintaan pembelian")
	}
	var itemType, deviceType, storedName string
	var brand, model *string
	var productID, ingredientID, referenceID *int
	var unitID int
	if err := pool.QueryRow(ctx, `SELECT pri.item_type, COALESCE(pri.device_type, ''), COALESCE(pri.device_name, ''),
			pri.device_brand, pri.device_model, pri.product_id, pri.ingredient_id, pri.reference_device_id, pri.unit_id
		FROM purchasing.purchase_request_items pri
		WHERE pri.purchase_request_id = $1::uuid`, result.PurchaseRequestID).
		Scan(&itemType, &deviceType, &storedName, &brand, &model, &productID, &ingredientID, &referenceID, &unitID); err != nil {
		t.Fatalf("baca item PR perangkat: %v", err)
	}
	if itemType != "DEVICE" || deviceType != "OTHER" || storedName != prDeviceName {
		t.Fatalf("item PR perangkat tidak ternormalisasi: type=%s device_type=%s name=%s", itemType, deviceType, storedName)
	}
	if productID != nil || ingredientID != nil || referenceID != nil {
		t.Fatalf("item PR DEVICE tidak boleh menyimpan product/ingredient/reference: %v %v %v", productID, ingredientID, referenceID)
	}
	if brand == nil || *brand != "Masimo" || model == nil || *model != "Radical-7" {
		t.Fatalf("merek/model perangkat harus tersalin, dapat brand=%v model=%v", brand, model)
	}
	if unitID != f.UnitID {
		t.Fatalf("unit_id perangkat harus tersalin dari baris IR (%d), dapat %d", f.UnitID, unitID)
	}
}

// TestDeviceRealATPSpecificationPickerAndBulkTransferAllocation memverifikasi
// Real ATP ketat berdasarkan spesifikasi, pemilih unit fisik hanya menawarkan
// unit cocok, validasi unit terpilih menolak unit tidak tersedia, dan setiap
// unit terpilih menjadi satu baris transfer serta berstatus IN_TRANSIT.
func TestDeviceRealATPSpecificationPickerAndBulkTransferAllocation(t *testing.T) {
	svc, pool, f := newItemRequestHarness(t)
	ctx := context.Background()
	suffix := testDeviceSuffix()
	name := fmt.Sprintf("E2E USG Triage %s", suffix)

	var requestIDs []string
	var deviceIDs []int
	roomID := 0
	t.Cleanup(func() {
		cleanupDeviceRequestArtifacts(t, pool, requestIDs)
		cleanupTestDevices(pool, deviceIDs, roomID)
	})

	if err := pool.QueryRow(ctx, `INSERT INTO master.rooms (outlet_id, code, name, room_type)
		VALUES ($1, $2, $3, 'TREATMENT') RETURNING id`,
		f.CentralID, "TRG"+suffix, "Ruang E2E "+suffix).Scan(&roomID); err != nil {
		t.Fatalf("buat ruang uji: %v", err)
	}

	matchA := insertTestDevice(t, pool, f.CentralID, "E2E-TA-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-TA-"+suffix, nil, "AVAILABLE", true)
	matchB := insertTestDevice(t, pool, f.CentralID, "E2E-TB-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-TB-"+suffix, nil, "AVAILABLE", true)
	wrongBrand := insertTestDevice(t, pool, f.CentralID, "E2E-TC-"+suffix, name, "MEDICAL",
		"GE Healthcare", "IntelliVue MX450", "SN-TC-"+suffix, nil, "AVAILABLE", true)
	inRoom := insertTestDevice(t, pool, f.CentralID, "E2E-TD-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-TD-"+suffix, &roomID, "AVAILABLE", true)
	inUse := insertTestDevice(t, pool, f.CentralID, "E2E-TE-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-TE-"+suffix, nil, "IN_USE", true)
	deviceIDs = append(deviceIDs, matchA, matchB, wrongBrand, inRoom, inUse)

	request := createApprovedDeviceRequest(t, svc, f, name, "MEDICAL", "Philips", "IntelliVue MX450", 2)
	requestIDs = append(requestIDs, request.ID)
	lineID := request.Items[0].ID

	triage, err := svc.ListTriageLines(ctx, domain.TriageFilter{Search: request.ItemRequestNumber, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("baca triage perangkat: %v", err)
	}
	if len(triage.Items) != 1 {
		t.Fatalf("triage perangkat harus 1 baris, dapat %d", len(triage.Items))
	}
	if !triage.Items[0].RealATP.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("Real ATP ketat harus 2, dapat %s", triage.Items[0].RealATP.String())
	}

	units, err := svc.ListTriageDeviceUnits(ctx, lineID, f.CentralID, "")
	if err != nil {
		t.Fatalf("daftar unit perangkat: %v", err)
	}
	if len(units) != 2 {
		t.Fatalf("pemilih unit harus menawarkan 2 unit cocok, dapat %d", len(units))
	}
	offered := map[int]domain.TriageDeviceUnit{}
	for _, unit := range units {
		offered[unit.ID] = unit
	}
	for _, expected := range []int{matchA, matchB} {
		unit, ok := offered[expected]
		if !ok {
			t.Fatalf("unit %d harus ditawarkan pemilih", expected)
		}
		if unit.DeviceName != name || unit.DeviceBrand == nil || *unit.DeviceBrand != "Philips" ||
			unit.DeviceModel == nil || *unit.DeviceModel != "IntelliVue MX450" ||
			unit.SerialNumber == nil || *unit.SerialNumber == "" {
			t.Fatalf("data unit pemilih tidak lengkap: %+v", unit)
		}
	}
	for _, excluded := range []int{wrongBrand, inRoom, inUse} {
		if _, ok := offered[excluded]; ok {
			t.Fatalf("unit %d tidak boleh ditawarkan pemilih", excluded)
		}
	}

	// Memilih unit yang sedang dipakai harus ditolak dan transaksi di-rollback.
	if _, err := svc.BulkTriageTransfers(ctx, domain.BulkTransferInput{
		LineIDs:        []string{lineID},
		SourceOutletID: f.CentralID,
		DeviceIDs:      []int{inUse, matchA},
	}, f.UserID, nil); !errors.Is(err, ErrInvalidDeviceUnit) {
		t.Fatalf("unit tidak tersedia harus ErrInvalidDeviceUnit, dapat %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT operational_status FROM master.devices WHERE id = $1`, matchA).Scan(&status); err != nil {
		t.Fatalf("baca status unit setelah rollback: %v", err)
	}
	if status != "AVAILABLE" {
		t.Fatalf("unit tidak boleh berubah status setelah rollback, dapat %s", status)
	}

	result, err := svc.BulkTriageTransfers(ctx, domain.BulkTransferInput{
		LineIDs:        []string{lineID},
		SourceOutletID: f.CentralID,
		DeviceIDs:      []int{matchB, matchA},
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("triage transfer perangkat: %v", err)
	}
	if len(result.TransferIDs) != 1 {
		t.Fatalf("triage harus membuat 1 transfer, dapat %d", len(result.TransferIDs))
	}
	var transferItemCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_transfer_items
		WHERE stock_transfer_id = $1::uuid AND item_type = 'DEVICE' AND quantity_requested = 1`,
		result.TransferIDs[0]).Scan(&transferItemCount); err != nil {
		t.Fatalf("hitung baris transfer perangkat: %v", err)
	}
	if transferItemCount != 2 {
		t.Fatalf("dua unit harus menjadi dua baris transfer, dapat %d", transferItemCount)
	}
	var transitCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM master.devices
		WHERE id IN ($1, $2) AND operational_status = 'IN_TRANSIT'`, matchA, matchB).Scan(&transitCount); err != nil {
		t.Fatalf("cek status transit: %v", err)
	}
	if transitCount != 2 {
		t.Fatalf("dua unit terpilih harus IN_TRANSIT, dapat %d", transitCount)
	}
	if err := pool.QueryRow(ctx, `SELECT operational_status FROM master.devices WHERE id = $1`, wrongBrand).Scan(&status); err != nil {
		t.Fatalf("cek unit lain tetap tersedia: %v", err)
	}
	if status != "AVAILABLE" {
		t.Fatalf("unit lain tidak boleh ikut berubah, dapat %s", status)
	}
}

// TestDeviceSingleFulfillUsesSelectedDeviceIDs memastikan pemenuhan tunggal
// DEVICE memakai fulfilled_device_ids, menulis tautan transfer, dan menandai
// unit yang dipilih sebagai IN_TRANSIT.
func TestDeviceSingleFulfillUsesSelectedDeviceIDs(t *testing.T) {
	svc, pool, f := newItemRequestHarness(t)
	ctx := context.Background()
	suffix := testDeviceSuffix()
	name := fmt.Sprintf("E2E USG Fulfill %s", suffix)

	var requestIDs []string
	var deviceIDs []int
	t.Cleanup(func() {
		cleanupDeviceRequestArtifacts(t, pool, requestIDs)
		cleanupTestDevices(pool, deviceIDs, 0)
	})

	first := insertTestDevice(t, pool, f.CentralID, "E2E-FA-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-FA-"+suffix, nil, "AVAILABLE", true)
	second := insertTestDevice(t, pool, f.CentralID, "E2E-FB-"+suffix, name, "MEDICAL",
		"Philips", "IntelliVue MX450", "SN-FB-"+suffix, nil, "AVAILABLE", true)
	deviceIDs = append(deviceIDs, first, second)

	request := createApprovedDeviceRequest(t, svc, f, name, "MEDICAL", "Philips", "IntelliVue MX450", 1)
	requestIDs = append(requestIDs, request.ID)
	lineID := request.Items[0].ID

	updated, err := svc.FulfillItemRequest(ctx, request.ID, domain.FulfillInput{
		Allocations: []domain.FulfillAllocationInput{{
			ItemRequestItemID:  lineID,
			Channel:            "STOCK_TRANSFER",
			Quantity:           decimal.NewFromInt(1),
			SourceOutletID:     &f.CentralID,
			FulfilledItemType:  "DEVICE",
			FulfilledDeviceIDs: []int{second},
			UnitID:             f.UnitID,
		}},
	}, f.UserID)
	if err != nil {
		t.Fatalf("pemenuhan tunggal perangkat: %v", err)
	}
	if updated.Status != "PROCESSING" {
		t.Fatalf("status setelah alokasi perangkat harus PROCESSING, dapat %s", updated.Status)
	}
	var selectedDeviceID int
	if err := pool.QueryRow(ctx, `SELECT sti.device_id FROM inventory.stock_transfer_items sti
		JOIN inventory.item_request_transfer_links l ON l.stock_transfer_item_id = sti.id
		WHERE l.item_request_item_id = $1::uuid`, lineID).Scan(&selectedDeviceID); err != nil {
		t.Fatalf("baca unit terpilih pada transfer: %v", err)
	}
	if selectedDeviceID != second {
		t.Fatalf("transfer harus memakai unit pilihan %d, dapat %d", second, selectedDeviceID)
	}
	var firstStatus, secondStatus string
	if err := pool.QueryRow(ctx, `SELECT operational_status FROM master.devices WHERE id = $1`, first).Scan(&firstStatus); err != nil {
		t.Fatalf("baca status unit pertama: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT operational_status FROM master.devices WHERE id = $1`, second).Scan(&secondStatus); err != nil {
		t.Fatalf("baca status unit kedua: %v", err)
	}
	if firstStatus != "AVAILABLE" || secondStatus != "IN_TRANSIT" {
		t.Fatalf("status unit tidak sesuai: pertama=%s kedua=%s", firstStatus, secondStatus)
	}
	var linkCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.item_request_transfer_links
		WHERE item_request_id = $1::uuid`, request.ID).Scan(&linkCount); err != nil {
		t.Fatalf("hitung tautan transfer: %v", err)
	}
	if linkCount != 1 {
		t.Fatalf("pemenuhan perangkat harus mencatat 1 tautan transfer, dapat %d", linkCount)
	}
}
