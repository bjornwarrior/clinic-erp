package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	supplychaindomain "github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	supplychainrepository "github.com/username/project-erp/backend/internal/modules/supplychain/repository"
	supplychainservice "github.com/username/project-erp/backend/internal/modules/supplychain/service"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

// deviceFixture bundles the outlets and units a DEVICE lifecycle test needs.
type deviceFixture struct {
	supplyFlowFixture
	PCSUnitID int
}

func loadDeviceFixture(t *testing.T, h *purchasingHarness) deviceFixture {
	t.Helper()
	f := deviceFixture{supplyFlowFixture: loadSupplyFlowFixture(t, h.pool)}
	if err := h.pool.QueryRow(context.Background(),
		`SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1`).Scan(&f.PCSUnitID); err != nil {
		t.Fatalf("cari satuan PCS: %v", err)
	}
	return f
}

func insertApprovedDeviceItemRequest(t *testing.T, h *purchasingHarness, f deviceFixture, number string, outletID int,
	name, deviceType string, quantity int) (string, string) {
	t.Helper()
	ctx := context.Background()
	var requestID, lineID string
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, status, needed_by_date)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'URGENT', 'APPROVED', CURRENT_DATE)
		RETURNING id::text`, number, outletID, f.DepartmentID, f.UserID).Scan(&requestID); err != nil {
		t.Fatalf("buat permintaan barang perangkat: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, device_type, device_name, device_brand, device_model, unit_id, quantity_requested)
		VALUES ($1::uuid, 'DEVICE', $2, $3, 'Philips', 'IntelliVue MX450', $4, $5)
		RETURNING id::text`, requestID, deviceType, name, f.PCSUnitID, quantity).Scan(&lineID); err != nil {
		t.Fatalf("buat baris permintaan perangkat: %v", err)
	}
	return requestID, lineID
}

func cleanupDeviceProcurement(t *testing.T, h *purchasingHarness, requestID, purchaseRequestID, orderID, receiptID, billID string) {
	t.Helper()
	ctx := context.Background()
	deleteJournalsForSourceIDs(t, h.pool, receiptID, billID)
	if billID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.three_way_matches WHERE vendor_bill_id = $1::uuid`, billID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, billID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID)
	}
	if receiptID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.cost_adjustments WHERE source_document_id = $1::uuid`, receiptID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE source_document_id = $1::uuid`, receiptID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.goods_receipt_items WHERE goods_receipt_id = $1::uuid`, receiptID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, receiptID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.goods_receipts WHERE id = $1::uuid`, receiptID)
	}
	if requestID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE item_request_id = $1::uuid`, requestID)
	}
	if orderID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID)
	}
	if purchaseRequestID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE purchase_request_id = $1::uuid`, purchaseRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id = $1::uuid`, purchaseRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, purchaseRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests WHERE id = $1::uuid`, purchaseRequestID)
	}
	if requestID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
	}
}

// TestDeviceProcurementGrantsRegisteredUnits walks the DEVICE lane from the
// branch item request through triage, purchase request, purchase order and
// goods receipt, then proves the serialised units were registered, matched by
// the vendor bill three-way match, and rendered with DEV- codes in the lineage
// matrix.
func TestDeviceProcurementGrantsRegisteredUnits(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	supSvc := supplychainservice.New(supplychainrepository.New(h.pool))
	stamp := time.Now().Format("20060102150405000000")

	requestID, lineID := insertApprovedDeviceItemRequest(t, h, f, "IR-DEV-PROC-"+stamp, f.RequesterA,
		"Patient Monitor", "MEDICAL", 2)
	var purchaseRequestID, orderID, receiptID, billID string
	t.Cleanup(func() {
		cleanupDeviceProcurement(t, h, requestID, purchaseRequestID, orderID, receiptID, billID)
	})

	triage, err := invSvc.BulkTriagePurchaseRequests(ctx, inventorydomain.BulkPurchaseRequestInput{
		LineIDs:                []string{lineID},
		DestinationOutletID:    f.CentralID,
		BuyerCompanyID:         h.fix.CompanyID,
		RequestingDepartmentID: f.DepartmentID,
		Urgency:                "URGENT",
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("triage permintaan pembelian perangkat: %v", err)
	}
	purchaseRequestID = triage.PurchaseRequestID
	if purchaseRequestID == "" {
		t.Fatal("triage harus menghasilkan permintaan pembelian")
	}

	var forwardedType, forwardedName, forwardedBrand string
	if err := h.pool.QueryRow(ctx, `SELECT item_type, COALESCE(device_name, ''), COALESCE(device_brand, '')
		FROM purchasing.purchase_request_items WHERE purchase_request_id = $1::uuid`, purchaseRequestID).
		Scan(&forwardedType, &forwardedName, &forwardedBrand); err != nil {
		t.Fatalf("baca item permintaan pembelian: %v", err)
	}
	if forwardedType != "DEVICE" || forwardedName != "Patient Monitor" || forwardedBrand != "Philips" {
		t.Fatalf("metadata perangkat tidak diteruskan ke PR: %s/%s/%s", forwardedType, forwardedName, forwardedBrand)
	}

	for _, step := range []struct {
		label string
		fn    func() error
	}{
		{"setujui PR L1", func() error { return h.svc.ApprovePurchaseRequestLevel1(ctx, purchaseRequestID, h.fix.UserID) }},
		{"setujui PR L2", func() error { return h.svc.ApprovePurchaseRequestLevel2(ctx, purchaseRequestID, h.fix.UserID) }},
	} {
		if err := step.fn(); err != nil {
			t.Fatalf("%s: %v", step.label, err)
		}
	}
	request, err := h.svc.GetPurchaseRequest(ctx, purchaseRequestID)
	if err != nil {
		t.Fatalf("ambil PR: %v", err)
	}
	if len(request.Items) != 1 {
		t.Fatalf("PR harus punya satu baris, dapat %d", len(request.Items))
	}
	requestItem := request.Items[0]
	if !strings.EqualFold(requestItem.ItemType, "DEVICE") {
		t.Fatalf("baris PR harus DEVICE, dapat %s", requestItem.ItemType)
	}

	orderInput := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: f.CentralID,
		PurchaseRequestIDs:  []string{purchaseRequestID},
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			PurchaseRequestItemID: &requestItem.ID,
			ItemType:              "DEVICE",
			DeviceType:            requestItem.DeviceType,
			DeviceName:            requestItem.DeviceName,
			DeviceBrand:           requestItem.DeviceBrand,
			DeviceModel:           requestItem.DeviceModel,
			UnitID:                f.PCSUnitID,
			QuantityOrdered:       decimal.NewFromInt(2),
			UnitPrice:             decimal.NewFromInt(45000000),
			BuyerCompanyID:        h.fix.CompanyID,
		}},
	}
	orderID, err = h.svc.CreatePurchaseOrder(ctx, orderInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO perangkat: %v", err)
	}
	if err := h.svc.SubmitPurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PO: %v", err)
	}
	if err := h.svc.ApprovePurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PO: %v", err)
	}
	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	if len(order.Items) != 1 {
		t.Fatalf("PO harus punya satu baris, dapat %d", len(order.Items))
	}
	expectedDeviceGR := round4(order.Items[0].UnitPrice.Mul(order.Items[0].QuantityOrdered).Sub(order.Items[0].DiscountAmount)).StringFixed(4)

	// Serial length must equal the accepted quantity: the receipt is rejected
	// before any device row is written.
	invalidInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  f.CentralID,
		CostAllocationMethod: "BY_VALUE",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "DEVICE",
			DeviceType:          order.Items[0].DeviceType,
			DeviceName:          order.Items[0].DeviceName,
			UnitID:              f.PCSUnitID,
			QuantityReceived:    decimal.NewFromInt(2),
			QuantityAccepted:    decimal.NewFromInt(2),
			DeviceUnits:         []domain.DeviceUnit{},
		}},
	}
	if _, err := h.svc.CreateGoodsReceipt(ctx, invalidInput, h.fix.UserID, nil); err == nil {
		t.Fatal("GRN perangkat tanpa nomor seri harus ditolak")
	}

	serial := fmt.Sprintf("SN-DEV-A-%s", stamp)
	secondSerial := fmt.Sprintf("SN-DEV-B-%s", stamp)
	warranty := time.Now().AddDate(2, 0, 0).Format("2006-01-02")
	receiptInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  f.CentralID,
		ShippingCost:         decimal.NewFromInt(1500000),
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_VALUE",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "DEVICE",
			DeviceType:          order.Items[0].DeviceType,
			DeviceName:          order.Items[0].DeviceName,
			DeviceBrand:         order.Items[0].DeviceBrand,
			DeviceModel:         order.Items[0].DeviceModel,
			UnitID:              f.PCSUnitID,
			QuantityReceived:    decimal.NewFromInt(2),
			QuantityAccepted:    decimal.NewFromInt(2),
			DeviceUnits: []domain.DeviceUnit{
				{SerialNumber: serial, WarrantyExpiresAt: &warranty},
				{SerialNumber: secondSerial, WarrantyExpiresAt: &warranty},
			},
		}},
	}
	receiptID, err = h.svc.CreateGoodsReceipt(ctx, receiptInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN perangkat: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN perangkat: %v", err)
	}
	var grDeviceDebitAcc, grDeviceCreditAcc, grDeviceDebit, grDeviceCredit string
	if err := h.pool.QueryRow(ctx, `SELECT da.account_code, ca.account_code, dl.debit_amount::text, cl.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN master.chart_of_accounts da ON da.id = dl.account_id
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_type = 'GOODS_RECEIPT' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'GRN_POST'`, receiptID).Scan(&grDeviceDebitAcc, &grDeviceCreditAcc, &grDeviceDebit, &grDeviceCredit); err != nil {
		t.Fatalf("baca jurnal GRN perangkat: %v", err)
	}
	if grDeviceDebitAcc != "1200" || grDeviceCreditAcc != "2100" || grDeviceDebit != expectedDeviceGR || grDeviceCredit != expectedDeviceGR {
		t.Fatalf("jurnal GRN perangkat salah: debit %s %s, kredit %s %s (harus %s)", grDeviceDebitAcc, grDeviceDebit, grDeviceCreditAcc, grDeviceCredit, expectedDeviceGR)
	}

	var deviceID int
	var code, status, name string
	var outletID int
	var acquisition string
	var poID, grID, irID *string
	if err := h.pool.QueryRow(ctx, `SELECT id, device_code, device_name, operational_status, outlet_id,
		acquisition_cost::text, purchase_order_id::text, goods_receipt_id::text, item_request_id::text
		FROM master.devices WHERE serial_number = $1`, serial).
		Scan(&deviceID, &code, &name, &status, &outletID, &acquisition, &poID, &grID, &irID); err != nil {
		t.Fatalf("perangkat hasil GRN tidak terdaftar: %v", err)
	}
	if !strings.HasPrefix(code, "DEV-") {
		t.Fatalf("kode perangkat harus berawalan DEV-, dapat %s", code)
	}
	if name != "Patient Monitor" {
		t.Fatalf("nama perangkat harus Patient Monitor, dapat %s", name)
	}
	if status != "AVAILABLE" || outletID != f.CentralID {
		t.Fatalf("perangkat baru harus AVAILABLE di cabang tujuan, dapat %s/%d", status, outletID)
	}
	if poID == nil || *poID != orderID || grID == nil || *grID != receiptID || irID == nil || *irID != requestID {
		t.Fatalf("tautan dokumen perangkat tidak lengkap: PO=%v GRN=%v IR=%v", poID, grID, irID)
	}
	// Biaya perolehan = harga satuan bersih PO + porsi ongkos kirim (satu baris).
	var unitPriceText, discountText, poQtyText string
	if err := h.pool.QueryRow(ctx, `SELECT unit_price::text, discount_amount::text, quantity_ordered::text
		FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID).
		Scan(&unitPriceText, &discountText, &poQtyText); err != nil {
		t.Fatalf("baca harga PO perangkat: %v", err)
	}
	unitPrice, _ := decimal.NewFromString(unitPriceText)
	discount, _ := decimal.NewFromString(discountText)
	poQty, _ := decimal.NewFromString(poQtyText)
	netUnit := unitPrice.Sub(discount.Div(poQty))
	// Ongkir dibagi proporsional per unit (dua unit bernilai sama).
	expectedCost := netUnit.Add(decimal.NewFromInt(1500000).Div(poQty)).StringFixed(4)
	if acquisition != expectedCost {
		t.Fatalf("biaya perolehan harus %s (harga bersih + ongkir per unit), dapat %s", expectedCost, acquisition)
	}
	var createdCount int
	if err := h.pool.QueryRow(ctx, `SELECT cardinality(created_device_ids)
		FROM purchasing.goods_receipt_items WHERE goods_receipt_id = $1::uuid`, receiptID).Scan(&createdCount); err != nil {
		t.Fatalf("baca daftar perangkat GRN: %v", err)
	}
	if createdCount != 2 {
		t.Fatalf("GRN harus menautkan 2 perangkat, dapat %d", createdCount)
	}
	// Buku mutasi mencatat satu baris perangkat per unit yang diterima, tanpa
	// memotong/menambah batch maupun saldo produk.
	var stockMovementCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.stock_movement_details d
		JOIN inventory.stock_movements m ON m.id = d.stock_movement_id
		WHERE m.source_document_id = $1::uuid
		  AND m.movement_type = 'PURCHASE_RECEIPT'
		  AND d.item_type = 'DEVICE'
		  AND d.device_id IS NOT NULL
		  AND d.product_id IS NULL AND d.ingredient_id IS NULL AND d.batch_id IS NULL
		  AND d.quantity = 1`, receiptID).Scan(&stockMovementCount); err != nil {
		t.Fatalf("hitung rincian mutasi stok GRN perangkat: %v", err)
	}
	if stockMovementCount != 2 {
		t.Fatalf("penerimaan perangkat harus mencatat 2 baris mutasi perangkat, dapat %d baris", stockMovementCount)
	}

	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-DEV-" + stamp,
		PurchaseOrderID:     orderID,
		SubtotalAmount:      unitPrice.Mul(poQty).Sub(discount),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur pemasok perangkat: %v", err)
	}
	var matchStatus string
	var qtyVariance string
	if err := h.pool.QueryRow(ctx, `SELECT match_status, quantity_variance::text
		FROM purchasing.three_way_matches WHERE vendor_bill_id = $1::uuid`, billID).Scan(&matchStatus, &qtyVariance); err != nil {
		t.Fatalf("baca tiga arah faktur perangkat: %v", err)
	}
	if matchStatus != "MATCHED" {
		t.Fatalf("status tiga arah harus MATCHED, dapat %s (variance %s)", matchStatus, qtyVariance)
	}
	var billTotalDebit, billTotalCredit string
	if err := h.pool.QueryRow(ctx, `SELECT total_debit_amount::text, total_credit_amount::text
		FROM accounting.journal_entries
		WHERE source_document_type = 'VENDOR_BILL' AND source_document_id = $1::uuid
		  AND event_type = 'VENDOR_BILL_POST'`, billID).Scan(&billTotalDebit, &billTotalCredit); err != nil {
		t.Fatalf("baca jurnal faktur perangkat: %v", err)
	}
	if billTotalDebit != expectedDeviceGR || billTotalCredit != expectedDeviceGR {
		t.Fatalf("jurnal faktur perangkat harus seimbang %s, dapat %s/%s", expectedDeviceGR, billTotalDebit, billTotalCredit)
	}

	lineage, err := supSvc.Lineage(ctx, supplychaindomain.LineageFilter{
		DocumentType: "PURCHASE_ORDER",
		DocumentID:   orderID,
	})
	if err != nil {
		t.Fatalf("muat alur dokumen perangkat: %v", err)
	}
	var deviceCodes, deviceSerials []string
	var deviceLabel string
	for i := range lineage.ItemMatrices.ThreeWayItems {
		item := lineage.ItemMatrices.ThreeWayItems[i]
		if item.ItemCode == "DEV" || strings.Contains(strings.ToLower(item.ItemName), "patient monitor") {
			deviceCodes, deviceSerials, deviceLabel = item.DeviceCodes, item.DeviceSerials, item.ItemTypeLabel
			break
		}
	}
	if deviceLabel == "" {
		t.Fatal("matriks alur harus memuat baris perangkat")
	}
	if len(deviceCodes) != 2 || !containsString(deviceCodes, code) {
		t.Fatalf("kode perangkat pada alur harus memuat %s, dapat %v", code, deviceCodes)
	}
	if len(deviceSerials) != 2 || !containsString(deviceSerials, serial) || !containsString(deviceSerials, secondSerial) {
		t.Fatalf("nomor seri pada alur harus memuat %s & %s, dapat %v", serial, secondSerial, deviceSerials)
	}
	if deviceLabel != "Perangkat" {
		t.Fatalf("label tipe item harus Perangkat, dapat %s", deviceLabel)
	}
}

// TestDeviceTransitTriageMovesUnitToBranch proves the internal transit path:
// an approved branch request triaged to a stock transfer locks a concrete
// AVAILABLE unit, marks it IN_TRANSIT after triage, and finally re-homes the
// unit to the requesting outlet as AVAILABLE on receipt.
func TestDeviceTransitTriageMovesUnitToBranch(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	// Pick the concrete unit the allocator will lock: the lowest-id AVAILABLE
	// device at the central warehouse matching the request specification
	// (MEDICAL / Ultrasound Unit / Philips / IntelliVue MX450).
	stamp := time.Now().Format("20060102150405000000")
	var deviceID int
	created := false
	err := h.pool.QueryRow(ctx, `SELECT id FROM master.devices
		WHERE outlet_id = $1 AND operational_status = 'AVAILABLE' AND is_active
		  AND room_id IS NULL
		  AND device_type = 'MEDICAL'
		  AND LOWER(TRIM(device_name)) = LOWER(TRIM('Ultrasound Unit'))
		  AND COALESCE(LOWER(TRIM(brand)), '') = 'philips'
		  AND COALESCE(LOWER(TRIM(model_name)), '') = 'intellivue mx450'
		ORDER BY id LIMIT 1`, f.CentralID).Scan(&deviceID)
	if err != nil {
		deviceCode := "DEV-TEST-" + stamp
		if err := h.pool.QueryRow(ctx, `INSERT INTO master.devices
			(outlet_id, device_code, device_name, device_type, brand, model_name, serial_number, operational_status, is_active)
			VALUES ($1, $2, 'Ultrasound Unit', 'MEDICAL', 'Philips', 'IntelliVue MX450', $3, 'AVAILABLE', true)
			RETURNING id`, f.CentralID, deviceCode, "SN-TRANSIT-"+stamp).Scan(&deviceID); err != nil {
			t.Fatalf("siapkan perangkat gudang pusat: %v", err)
		}
		created = true
	}
	originalOutlet := f.CentralID
	requestID, lineID := insertApprovedDeviceItemRequest(t, h, f, "IR-DEV-TRANSIT-"+stamp, f.RequesterA,
		"Ultrasound Unit", "MEDICAL", 1)
	var transferID string
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
		if created {
			_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, deviceID)
		} else {
			_, _ = h.pool.Exec(ctx, `UPDATE master.devices SET outlet_id = $2, operational_status = 'AVAILABLE', updated_at = NOW() WHERE id = $1`,
				deviceID, originalOutlet)
		}
	})

	result, err := invSvc.BulkTriageTransfers(ctx, inventorydomain.BulkTransferInput{
		LineIDs:        []string{lineID},
		SourceOutletID: f.CentralID,
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("triage transfer perangkat: %v", err)
	}
	if len(result.TransferIDs) != 1 {
		t.Fatalf("triage harus membuat satu transfer, dapat %d", len(result.TransferIDs))
	}
	transferID = result.TransferIDs[0]

	var linkedDeviceID *int
	if err := h.pool.QueryRow(ctx, `SELECT device_id FROM inventory.stock_transfer_items
		WHERE stock_transfer_id = $1::uuid AND item_type = 'DEVICE'`, transferID).Scan(&linkedDeviceID); err != nil {
		t.Fatalf("baca item transfer perangkat: %v", err)
	}
	if linkedDeviceID == nil || *linkedDeviceID != deviceID {
		t.Fatalf("transfer harus menautkan perangkat %d, dapat %v", deviceID, linkedDeviceID)
	}
	if status := deviceStatus(t, h, deviceID); status != "IN_TRANSIT" {
		t.Fatalf("perangkat harus IN_TRANSIT setelah triage, dapat %s", status)
	}

	if _, err := invSvc.ApproveTransfer(ctx, transferID, h.fix.UserID); err != nil {
		t.Fatalf("setujui transfer: %v", err)
	}
	transfer, err := invSvc.GetTransfer(ctx, transferID)
	if err != nil {
		t.Fatalf("ambil transfer setelah setuju: %v", err)
	}
	if len(transfer.Items) != 1 {
		t.Fatalf("transfer harus punya satu baris, dapat %d", len(transfer.Items))
	}
	transferItemID := transfer.Items[0].ID

	if _, err := invSvc.ShipTransfer(ctx, transferID, inventorydomain.TransferShipRequest{
		Items: []inventorydomain.TransferShipItem{{ID: transferItemID, QuantitySent: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("kirim transfer perangkat: %v", err)
	}
	if _, err := invSvc.ReceiveTransfer(ctx, transferID, inventorydomain.TransferReceiveRequest{
		Items: []inventorydomain.TransferReceiveItem{{ID: transferItemID, QuantityReceived: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("terima transfer perangkat: %v", err)
	}

	var outletID int
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT outlet_id, operational_status FROM master.devices WHERE id = $1`, deviceID).
		Scan(&outletID, &status); err != nil {
		t.Fatalf("baca perangkat setelah diterima: %v", err)
	}
	if outletID != f.RequesterA || status != "AVAILABLE" {
		t.Fatalf("perangkat harus AVAILABLE di cabang peminta %d, dapat %s/%d", f.RequesterA, status, outletID)
	}
}

func deviceStatus(t *testing.T, h *purchasingHarness, deviceID int) string {
	t.Helper()
	var status string
	if err := h.pool.QueryRow(context.Background(),
		`SELECT operational_status FROM master.devices WHERE id = $1`, deviceID).Scan(&status); err != nil {
		t.Fatalf("baca status perangkat: %v", err)
	}
	return status
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// lineageHasNode reports whether the traversal graph contains at least one
// node of the given document type.
func lineageHasNode(lineage *supplychaindomain.LineageResult, documentType string) bool {
	for i := range lineage.Nodes {
		if lineage.Nodes[i].DocumentType == documentType {
			return true
		}
	}
	return false
}

// lineageHasPostGRNTransfer reports whether the transfer card is placed in the
// STAGE_7_POST_GRN_DISTRIBUTION lane.
func lineageHasPostGRNTransfer(lineage *supplychaindomain.LineageResult, transferID string) bool {
	for _, lane := range lineage.Lanes {
		if lane.StageKey != "STAGE_7_POST_GRN_DISTRIBUTION" {
			continue
		}
		for _, document := range lane.Documents {
			if document.DocumentType == "STOCK_TRANSFER" && document.DocumentID == transferID {
				return true
			}
		}
	}
	return false
}

// TestDeviceLineageTracesFromItemRequestThroughBill walks the DEVICE chain
// end-to-end: an approved item request triaged to a purchase request, a PO
// converted WITHOUT an explicit purchase_request_item_id (proving the service
// auto-links the device line), the posted receipt with serial numbers, the
// vendor bill, and finally the lineage graph plus the registered-device
// payload of GET-level receipt data.
func TestDeviceLineageTracesFromItemRequestThroughBill(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	supSvc := supplychainservice.New(supplychainrepository.New(h.pool))
	stamp := time.Now().Format("20060102150405000000")

	requestID, lineID := insertApprovedDeviceItemRequest(t, h, f, "IR-DEV-LINEAGE-"+stamp, f.RequesterA,
		"Ventilator Unit", "MEDICAL", 2)
	var purchaseRequestID, orderID, receiptID, billID string
	t.Cleanup(func() {
		cleanupDeviceProcurement(t, h, requestID, purchaseRequestID, orderID, receiptID, billID)
	})

	triage, err := invSvc.BulkTriagePurchaseRequests(ctx, inventorydomain.BulkPurchaseRequestInput{
		LineIDs:                []string{lineID},
		DestinationOutletID:    f.CentralID,
		BuyerCompanyID:         h.fix.CompanyID,
		RequestingDepartmentID: f.DepartmentID,
		Urgency:                "URGENT",
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("triage permintaan pembelian perangkat: %v", err)
	}
	purchaseRequestID = triage.PurchaseRequestID
	if purchaseRequestID == "" {
		t.Fatal("triage harus menghasilkan permintaan pembelian")
	}

	for _, step := range []struct {
		label string
		fn    func() error
	}{
		{"setujui PR L1", func() error { return h.svc.ApprovePurchaseRequestLevel1(ctx, purchaseRequestID, h.fix.UserID) }},
		{"setujui PR L2", func() error { return h.svc.ApprovePurchaseRequestLevel2(ctx, purchaseRequestID, h.fix.UserID) }},
	} {
		if err := step.fn(); err != nil {
			t.Fatalf("%s: %v", step.label, err)
		}
	}

	// PO sengaja dibuat tanpa PurchaseRequestItemID eksplisit: hanya
	// PurchaseRequestIDs yang dikirim, sehingga tautan baris perangkat wajib
	// terbentuk otomatis di sisi layanan.
	orderInput := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: f.CentralID,
		PurchaseRequestIDs:  []string{purchaseRequestID},
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			ItemType:        "DEVICE",
			DeviceType:      strPtr("MEDICAL"),
			DeviceName:      strPtr("Ventilator Unit"),
			UnitID:          f.PCSUnitID,
			QuantityOrdered: decimal.NewFromInt(2),
			UnitPrice:       decimal.NewFromInt(60000000),
			BuyerCompanyID:  h.fix.CompanyID,
		}},
	}
	orderID, err = h.svc.CreatePurchaseOrder(ctx, orderInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO perangkat tanpa tautan eksplisit: %v", err)
	}

	var linkedPRItemID *string
	var storedBrand, storedModel *string
	if err := h.pool.QueryRow(ctx, `SELECT purchase_request_item_id::text, device_brand, device_model
		FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID).
		Scan(&linkedPRItemID, &storedBrand, &storedModel); err != nil {
		t.Fatalf("baca tautan baris PO: %v", err)
	}
	if linkedPRItemID == nil || strings.TrimSpace(*linkedPRItemID) == "" {
		t.Fatal("purchase_request_item_id pada baris PO DEVICE harus terisi otomatis dari PR terpilih")
	}
	if storedBrand == nil || *storedBrand != "Philips" || storedModel == nil || *storedModel != "IntelliVue MX450" {
		t.Fatalf("spesifikasi pabrikan harus diwarisi dari PR, dapat %v/%v", storedBrand, storedModel)
	}

	if err := h.svc.SubmitPurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PO: %v", err)
	}
	if err := h.svc.ApprovePurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PO: %v", err)
	}
	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	if len(order.Items) != 1 {
		t.Fatalf("PO harus punya satu baris, dapat %d", len(order.Items))
	}

	serialA := fmt.Sprintf("SN-LIN-A-%s", stamp)
	serialB := fmt.Sprintf("SN-LIN-B-%s", stamp)
	receiptInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  f.CentralID,
		CostAllocationMethod: "BY_VALUE",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "DEVICE",
			DeviceType:          order.Items[0].DeviceType,
			DeviceName:          order.Items[0].DeviceName,
			DeviceBrand:         order.Items[0].DeviceBrand,
			DeviceModel:         order.Items[0].DeviceModel,
			UnitID:              f.PCSUnitID,
			QuantityReceived:    decimal.NewFromInt(2),
			QuantityAccepted:    decimal.NewFromInt(2),
			DeviceUnits: []domain.DeviceUnit{
				{SerialNumber: serialA},
				{SerialNumber: serialB},
			},
		}},
	}
	receiptID, err = h.svc.CreateGoodsReceipt(ctx, receiptInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN perangkat: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN perangkat: %v", err)
	}

	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-LIN-" + stamp,
		PurchaseOrderID:     orderID,
		SubtotalAmount:      decimal.NewFromInt(60000000).Mul(decimal.NewFromInt(2)),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur pemasok perangkat: %v", err)
	}

	// Alur dokumen dari permintaan barang harus mencapai faktur pemasok.
	lineage, err := supSvc.Lineage(ctx, supplychaindomain.LineageFilter{
		DocumentType: "ITEM_REQUEST",
		DocumentID:   requestID,
	})
	if err != nil {
		t.Fatalf("telusuri alur dari permintaan barang: %v", err)
	}
	for _, want := range []string{"PURCHASE_REQUEST", "PURCHASE_ORDER", "GOODS_RECEIPT", "VENDOR_BILL"} {
		if !lineageHasNode(lineage, want) {
			t.Fatalf("alur dari permintaan barang harus memuat dokumen %s", want)
		}
	}

	// Data tingkat endpoint penerimaan: unit terdaftar beserta DEV- code,
	// nomor seri, status, dan cabang tujuan.
	receipt, err := h.svc.GetGoodsReceipt(ctx, receiptID)
	if err != nil {
		t.Fatalf("ambil rincian penerimaan: %v", err)
	}
	if len(receipt.RegisteredDevices) != 2 {
		t.Fatalf("penerimaan harus memuat 2 perangkat terdaftar, dapat %d", len(receipt.RegisteredDevices))
	}
	var centralName string
	if err := h.pool.QueryRow(ctx, `SELECT name FROM master.outlets WHERE id = $1`, f.CentralID).
		Scan(&centralName); err != nil {
		t.Fatalf("baca nama gudang pusat: %v", err)
	}
	seenSerials := map[string]bool{}
	for _, device := range receipt.RegisteredDevices {
		if !strings.HasPrefix(device.DeviceCode, "DEV-") {
			t.Fatalf("kode perangkat harus berawalan DEV-, dapat %s", device.DeviceCode)
		}
		if device.SerialNumber == nil || (*device.SerialNumber != serialA && *device.SerialNumber != serialB) {
			t.Fatalf("nomor seri perangkat tidak dikenal: %v", device.SerialNumber)
		}
		seenSerials[*device.SerialNumber] = true
		if device.OperationalStatus != "AVAILABLE" {
			t.Fatalf("perangkat harus AVAILABLE, dapat %s", device.OperationalStatus)
		}
		if device.CurrentOutletID != f.CentralID || device.CurrentOutletName != centralName {
			t.Fatalf("perangkat harus berada di gudang pusat (%s), dapat %d/%s",
				centralName, device.CurrentOutletID, device.CurrentOutletName)
		}
		if device.TargetIROutletID == nil || *device.TargetIROutletID != f.RequesterA ||
			device.TargetIROutletName == nil || strings.TrimSpace(*device.TargetIROutletName) == "" {
			t.Fatalf("perangkat harus menautkan cabang peminta IR, dapat %v/%v",
				device.TargetIROutletID, device.TargetIROutletName)
		}
	}
	if !seenSerials[serialA] || !seenSerials[serialB] {
		t.Fatalf("perangkat terdaftar harus memuat kedua nomor seri, dapat %v", seenSerials)
	}

	// Distribusi pasca-GRN: transfer perangkat hasil GRN — baik yang membawa
	// goods_receipt_id eksplisit maupun transfer manual yang hanya menautkan
	// device_id — harus tersimpan ke stock_transfers.goods_receipt_id dan
	// tampil di Lajur 7 dari seluruh perspektif dokumen.
	deviceIDs := []int{receipt.RegisteredDevices[0].ID, receipt.RegisteredDevices[1].ID}
	transferIDs := make([]string, 0, 2)
	t.Cleanup(func() {
		for _, transferID := range transferIDs {
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		}
	})
	explicitTransfer, err := invSvc.CreateTransfer(ctx, inventorydomain.TransferCreateRequest{
		SourceOutletID: &f.CentralID,
		TargetOutletID: f.RequesterA,
		GoodsReceiptID: &receiptID,
		Status:         "REQUESTED",
		Items: []inventorydomain.TransferItemRequest{{
			ItemType: "DEVICE", DeviceID: &deviceIDs[0], Quantity: 1,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat transfer distribusi pasca-GRN: %v", err)
	}
	transferIDs = append(transferIDs, explicitTransfer.ID)

	manualTransfer, err := invSvc.CreateTransfer(ctx, inventorydomain.TransferCreateRequest{
		SourceOutletID: &f.CentralID,
		TargetOutletID: f.RequesterA,
		Status:         "REQUESTED",
		Items: []inventorydomain.TransferItemRequest{{
			ItemType: "DEVICE", DeviceID: &deviceIDs[1], Quantity: 1,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat transfer manual perangkat: %v", err)
	}
	transferIDs = append(transferIDs, manualTransfer.ID)

	for _, transferID := range transferIDs {
		var storedGRN *string
		if err := h.pool.QueryRow(ctx, `SELECT goods_receipt_id::text FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID).
			Scan(&storedGRN); err != nil {
			t.Fatalf("baca tautan GRN transfer: %v", err)
		}
		if storedGRN == nil || *storedGRN != receiptID {
			t.Fatalf("transfer %s harus tertaut ke GRN %s, dapat %v", transferID, receiptID, storedGRN)
		}
		views := []struct {
			documentType string
			documentID   string
		}{
			{"ITEM_REQUEST", requestID},
			{"GOODS_RECEIPT", receiptID},
			{"STOCK_TRANSFER", transferID},
		}
		for _, view := range views {
			result, err := supSvc.Lineage(ctx, supplychaindomain.LineageFilter{
				DocumentType: view.documentType,
				DocumentID:   view.documentID,
			})
			if err != nil {
				t.Fatalf("telusuri alur dari %s: %v", view.documentType, err)
			}
			if !lineageHasPostGRNTransfer(result, transferID) {
				t.Fatalf("transfer %s harus tampil di lajur STAGE_7_POST_GRN_DISTRIBUTION saat ditelusuri dari %s",
					transferID, view.documentType)
			}
		}
	}

	// Buktikan jalur relasi cadangan: tanpa tautan baris langsung, PO tetap
	// terhubung ke PR lewat kecocokan kepala + nama perangkat DEVICE, dan
	// matriks item tetap memuat nomor PR.
	if _, err := h.pool.Exec(ctx, `UPDATE purchasing.purchase_order_items
		SET purchase_request_item_id = NULL WHERE purchase_order_id = $1::uuid`, orderID); err != nil {
		t.Fatalf("lepas tautan baris PO: %v", err)
	}
	fallback, err := supSvc.Lineage(ctx, supplychaindomain.LineageFilter{
		DocumentType: "PURCHASE_ORDER",
		DocumentID:   orderID,
	})
	if err != nil {
		t.Fatalf("telusuri alur PO tanpa tautan baris: %v", err)
	}
	if !lineageHasNode(fallback, "PURCHASE_REQUEST") {
		t.Fatal("PO tanpa tautan baris harus tetap terhubung ke PR lewat kepala + nama perangkat")
	}
	matrixPRFilled := false
	for _, item := range fallback.ItemMatrices.ThreeWayItems {
		if len(item.SourcePRNumbers) > 0 {
			matrixPRFilled = true
			break
		}
	}
	if !matrixPRFilled {
		t.Fatal("matriks item harus tetap memuat nomor PR tanpa tautan baris langsung")
	}
}

// TestDeviceTransitDamageCreatesMaintenanceWriteOff proves the damaged branch:
// the unit arrives at the requesting branch in MAINTENANCE and a non-stock
// e-waste write-off is opened for the damaged device.
func TestDeviceTransitDamageCreatesMaintenanceWriteOff(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)
	wasteSvc := wasteservice.New(wasterepository.New(h.pool))
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool), wasteSvc)
	stamp := time.Now().Format("20060102150405000000")

	var deviceID int
	if err := h.pool.QueryRow(ctx, `INSERT INTO master.devices
		(outlet_id, device_code, device_name, device_type, serial_number, operational_status, is_active, acquisition_cost)
		VALUES ($1, $2, 'Laser Unit', 'MEDICAL', $3, 'AVAILABLE', true, 12000000)
		RETURNING id`, f.CentralID, "DEV-DMG-"+stamp, "SN-DMG-"+stamp).Scan(&deviceID); err != nil {
		t.Fatalf("siapkan perangkat gudang pusat: %v", err)
	}
	requestID, lineID := insertApprovedDeviceItemRequest(t, h, f, "IR-DEV-DMG-"+stamp, f.RequesterA,
		"Laser Unit", "MEDICAL", 1)
	// Pin the request to the concrete unit so triage locks this device.
	if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET reference_device_id = $1 WHERE id = $2::uuid`,
		deviceID, lineID); err != nil {
		t.Fatalf("tautkan unit acuan permintaan: %v", err)
	}
	var transferID string
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `DELETE FROM waste.stock_write_off_items WHERE device_id = $1`, deviceID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM waste.stock_write_offs WHERE source_document_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.devices WHERE id = $1`, deviceID)
	})

	result, err := invSvc.BulkTriageTransfers(ctx, inventorydomain.BulkTransferInput{
		LineIDs:        []string{lineID},
		SourceOutletID: f.CentralID,
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("triage transfer perangkat: %v", err)
	}
	transferID = result.TransferIDs[0]
	if _, err := invSvc.ApproveTransfer(ctx, transferID, h.fix.UserID); err != nil {
		t.Fatalf("setujui transfer: %v", err)
	}
	transfer, err := invSvc.GetTransfer(ctx, transferID)
	if err != nil {
		t.Fatalf("ambil transfer: %v", err)
	}
	transferItemID := transfer.Items[0].ID
	if _, err := invSvc.ShipTransfer(ctx, transferID, inventorydomain.TransferShipRequest{
		Items: []inventorydomain.TransferShipItem{{ID: transferItemID, QuantitySent: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("kirim transfer perangkat: %v", err)
	}
	if _, err := invSvc.ReceiveTransfer(ctx, transferID, inventorydomain.TransferReceiveRequest{
		Items: []inventorydomain.TransferReceiveItem{{ID: transferItemID, QuantityReceived: 0, QuantityDamaged: 1}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("terima transfer perangkat rusak: %v", err)
	}

	var outletID int
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT outlet_id, operational_status FROM master.devices WHERE id = $1`, deviceID).
		Scan(&outletID, &status); err != nil {
		t.Fatalf("baca perangkat rusak: %v", err)
	}
	if outletID != f.RequesterA || status != "MAINTENANCE" {
		t.Fatalf("perangkat rusak harus MAINTENANCE di cabang peminta %d, dapat %s/%d", f.RequesterA, status, outletID)
	}

	var writeOffID, writeOffNumber, sourceType string
	var deductsInventory bool
	if err := h.pool.QueryRow(ctx, `SELECT id::text, write_off_number, source_type, deducts_inventory
		FROM waste.stock_write_offs WHERE source_document_id = $1::uuid`, transferID).
		Scan(&writeOffID, &writeOffNumber, &sourceType, &deductsInventory); err != nil {
		t.Fatalf("pemusnahan otomatis perangkat tidak terbentuk: %v", err)
	}
	if sourceType != "DELIVERY_POD" || deductsInventory {
		t.Fatalf("pemusnahan perangkat harus non-stok dari POD, dapat %s/deduct=%v", sourceType, deductsInventory)
	}
	var itemDeviceID *int
	var itemType, itemName string
	if err := h.pool.QueryRow(ctx, `SELECT i.device_id, i.item_type, COALESCE(d.device_name, '')
		FROM waste.stock_write_off_items i LEFT JOIN master.devices d ON d.id = i.device_id
		WHERE i.stock_write_off_id = $1::uuid`, writeOffID).Scan(&itemDeviceID, &itemType, &itemName); err != nil {
		t.Fatalf("baca rincian pemusnahan perangkat: %v", err)
	}
	if itemDeviceID == nil || *itemDeviceID != deviceID || itemType != "DEVICE" || itemName != "Laser Unit" {
		t.Fatalf("rincian pemusnahan harus menautkan perangkat %d, dapat %v/%s/%s", deviceID, itemDeviceID, itemType, itemName)
	}
	_ = writeOffNumber
}
