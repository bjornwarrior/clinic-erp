package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	deliveryrepository "github.com/username/project-erp/backend/internal/modules/delivery/repository"
	purchasingrepository "github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// TestQAFreightBillSettles2110PerOriginatingOutlet ensures one FREIGHT bill
// covering shipments whose 2110 accruals were recorded at different outlets
// emits one debit line per originating outlet so every branch clears to zero.
func TestQAFreightBillSettles2110PerOriginatingOutlet(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	today := time.Now().Format("2006-01-02")
	dueDate := time.Now().AddDate(0, 0, 14).Format("2006-01-02")

	var secondOutlet int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.outlets
		WHERE id <> $1 AND company_id = $2 AND is_active = true ORDER BY id LIMIT 1`,
		h.fix.OutletID, h.fix.CompanyID).Scan(&secondOutlet); err != nil {
		t.Fatalf("cari cabang kedua: %v", err)
	}

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(4), h.fix.BaseUnitID)
	orderID := h.createApprovedPurchaseOrder(t, requestID, requestItemID, decimal.NewFromInt(4), h.fix.BaseUnitID, decimal.NewFromInt(100000))
	receiptID := h.createPostedReceipt(t, orderID, decimal.NewFromInt(4), h.fix.BaseUnitID, "TST-QA2110-"+h.stamp)
	shipmentA := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID, decimal.NewFromInt(30000), true, "2110A")
	shipmentB := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID, decimal.NewFromInt(20000), true, "2110B")
	var billID string
	t.Cleanup(func() {
		cleanupTestBillsAndShipments(t, h, []string{billID}, []string{shipmentA, shipmentB})
		h.cleanup(t, requestID, orderID, receiptID, "TST-QA2110-"+h.stamp)
	})

	// Move shipment B's accrual credit to another outlet, mirroring a shipment
	// whose freight allocation was recorded at that branch.
	tag, err := h.pool.Exec(ctx, `UPDATE accounting.journal_entry_lines l
		SET outlet_id = $2
		FROM accounting.journal_entries je, master.chart_of_accounts coa
		WHERE l.journal_entry_id = je.id AND l.account_id = coa.id
		  AND je.source_document_type = 'SHIPMENT' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'FREIGHT_ALLOCATE' AND coa.account_code = '2110'
		  AND l.credit_amount > 0`, shipmentB, secondOutlet)
	if err != nil {
		t.Fatalf("pindahkan akrual 2110 shipment B: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("harus ada 1 baris akrual 2110 dipindahkan, dapat %d", tag.RowsAffected())
	}
	if _, err := h.pool.Exec(ctx, `UPDATE delivery.shipments SET source_outlet_id = $2, target_outlet_id = $2 WHERE id = $1::uuid`,
		shipmentB, secondOutlet); err != nil {
		t.Fatalf("perbarui outlet shipment B: %v", err)
	}

	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-QA2110-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{shipmentA, shipmentB},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(50000),
		TaxAmount:           decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur ekspedisi lintas cabang: %v", err)
	}

	got := billJournalAmounts(t, h, billID)
	assertJournalBalanced(t, got)
	assertJournalAccount(t, got, "2000", decimal.Zero, decimal.NewFromInt(50000))

	rows, err := h.pool.Query(ctx, `SELECT l.outlet_id, l.debit_amount::text, l.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'VENDOR_BILL' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'VENDOR_BILL_POST' AND coa.account_code = '2110'
		ORDER BY l.outlet_id`, billID)
	if err != nil {
		t.Fatalf("baca baris debit 2110 faktur ekspedisi: %v", err)
	}
	defer rows.Close()
	debits := map[int]decimal.Decimal{}
	for rows.Next() {
		var outletID int
		var debit, credit string
		if err := rows.Scan(&outletID, &debit, &credit); err != nil {
			t.Fatalf("scan baris debit 2110: %v", err)
		}
		if !decimal.RequireFromString(credit).IsZero() {
			t.Fatalf("baris debit 2110 tidak boleh punya kredit, dapat %s", credit)
		}
		debits[outletID] = debits[outletID].Add(decimal.RequireFromString(debit))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterasi baris debit 2110: %v", err)
	}
	if !debits[h.fix.OutletID].Equal(decimal.NewFromInt(30000)) {
		t.Fatalf("debit 2110 cabang asal harus 30000, dapat %s", debits[h.fix.OutletID])
	}
	if !debits[secondOutlet].Equal(decimal.NewFromInt(20000)) {
		t.Fatalf("debit 2110 cabang kedua harus 20000, dapat %s", debits[secondOutlet])
	}

	// Net movement of 2110 across both accrual journals and the bill must be
	// zero at every outlet.
	netRows, err := h.pool.Query(ctx, `SELECT l.outlet_id,
		COALESCE(SUM(l.debit_amount - l.credit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE coa.account_code = '2110'
		  AND (je.source_document_id IN ($1::uuid, $2::uuid, $3::uuid))
		GROUP BY l.outlet_id ORDER BY l.outlet_id`, shipmentA, shipmentB, billID)
	if err != nil {
		t.Fatalf("hitung saldo bersih 2110 per cabang: %v", err)
	}
	defer netRows.Close()
	checked := 0
	for netRows.Next() {
		var outletID int
		var net string
		if err := netRows.Scan(&outletID, &net); err != nil {
			t.Fatalf("scan saldo bersih 2110: %v", err)
		}
		checked++
		if !decimal.RequireFromString(net).IsZero() {
			t.Fatalf("saldo bersih 2110 cabang %d harus 0, dapat %s", outletID, net)
		}
	}
	if checked < 2 {
		t.Fatalf("harus memeriksa minimal 2 cabang untuk 2110, dapat %d", checked)
	}
}

// TestQACancelApprovedPurchaseRequestWithoutActivePO proves a PR that is still
// APPROVED can be cancelled with a mandatory reason, releasing triage
// allocations in the same transaction, while a PR already converted to an
// active PO is rejected with ErrInvalidState.
func TestQACancelApprovedPurchaseRequestWithoutActivePO(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(4), h.fix.BaseUnitID)
	var itemRequestID, itemRequestItemID string
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE purchase_request_id = $1::uuid`, requestID)
		if itemRequestItemID != "" {
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE id = $1::uuid`, itemRequestItemID)
		}
		if itemRequestID != "" {
			_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, itemRequestID)
		}
		h.cleanup(t, requestID, "00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp)
	})

	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, needed_by_date, status)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', CURRENT_DATE, 'PROCESSING')
		RETURNING id::text`, "IR-QA-CANCEL-"+h.stamp, h.fix.OutletID, h.fix.DepartmentID, h.fix.UserID).Scan(&itemRequestID); err != nil {
		t.Fatalf("buat item request: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, product_id, unit_id, quantity_requested, quantity_purchased)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, 4, 4) RETURNING id::text`,
		itemRequestID, h.fix.ProductID, h.fix.BaseUnitID).Scan(&itemRequestItemID); err != nil {
		t.Fatalf("buat item request item: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.item_request_purchase_request_links
		(item_request_id, item_request_item_id, purchase_request_id, purchase_request_item_id, quantity, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 4, 'ACTIVE')`,
		itemRequestID, itemRequestItemID, requestID, requestItemID); err != nil {
		t.Fatalf("tautkan item request ke PR: %v", err)
	}

	if err := h.svc.CancelPurchaseRequest(ctx, requestID, h.fix.UserID, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("batal PR tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}
	reason := "Kebutuhan dibatalkan outlet"
	if err := h.svc.CancelPurchaseRequest(ctx, requestID, h.fix.UserID, &reason); err != nil {
		t.Fatalf("batal PR APPROVED tanpa PO: %v", err)
	}

	var prStatus, linkStatus, purchased string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.purchase_requests WHERE id = $1::uuid`, requestID).Scan(&prStatus); err != nil {
		t.Fatalf("baca status PR: %v", err)
	}
	if prStatus != "CANCELLED" {
		t.Fatalf("status PR harus CANCELLED, dapat %s", prStatus)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM inventory.item_request_purchase_request_links
		WHERE purchase_request_id = $1::uuid AND item_request_item_id = $2::uuid`, requestID, itemRequestItemID).Scan(&linkStatus); err != nil {
		t.Fatalf("baca tautan item request: %v", err)
	}
	if linkStatus != "CANCELLED" {
		t.Fatalf("status tautan item request harus CANCELLED, dapat %s", linkStatus)
	}
	if err := h.pool.QueryRow(ctx, `SELECT quantity_purchased::text FROM inventory.item_request_items WHERE id = $1::uuid`,
		itemRequestItemID).Scan(&purchased); err != nil {
		t.Fatalf("baca quantity_purchased: %v", err)
	}
	if !decimal.RequireFromString(purchased).IsZero() {
		t.Fatalf("quantity_purchased harus kembali 0, dapat %s", purchased)
	}
	var auditCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM purchasing.purchasing_audit_logs
		WHERE entity_id = $1::uuid AND action = 'CANCELLED'`, requestID).Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit pembatalan PR: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("audit CANCELLED PR harus 1, dapat %d", auditCount)
	}

	// The same guardrail must reject cancelling an APPROVED PR with an active PO.
	request2, item2 := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(2), h.fix.BaseUnitID)
	var orderID string
	t.Cleanup(func() {
		h.cleanup(t, request2, orderID, "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp)
	})
	orderID = h.createApprovedPurchaseOrder(t, request2, item2, decimal.NewFromInt(2), h.fix.BaseUnitID, decimal.NewFromInt(50000))
	if err := h.svc.CancelPurchaseRequest(ctx, request2, h.fix.UserID, &reason); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("batal PR yang sudah menjadi PO aktif harus ErrInvalidState, dapat %v", err)
	}
	var stillApproved string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.purchase_requests WHERE id = $1::uuid`, request2).Scan(&stillApproved); err != nil {
		t.Fatalf("baca status PR kedua: %v", err)
	}
	if stillApproved != "ORDERED" {
		t.Fatalf("status PR dengan PO aktif harus tetap ORDERED, dapat %s", stillApproved)
	}
}

// TestQAPricingGrossDiscountDPPAndTax verifies the 7.000.000 gross with 10%
// discount and 11% VAT case across PO, net inventory valuation, and the vendor
// bill line breakdown, and proves BY_VALUE uses net (DPP) unit cost.
func TestQAPricingGrossDiscountDPPAndTax(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	productID := h.fix.ProductID
	batchNumber := "TST-QAPRICE-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(1), h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		if billID != "" {
			h.cleanupBill(t, billID)
		}
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})

	orderID, err := h.svc.CreatePurchaseOrder(ctx, domain.PurchaseOrderInput{
		VendorID:             h.fix.VendorID,
		BuyerCompanyID:       h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		PurchaseRequestIDs:   []string{requestID},
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			PurchaseRequestItemID: &requestItemID,
			ItemType:              "PRODUCT",
			ProductID:             &productID,
			UnitID:                h.fix.BaseUnitID,
			QuantityOrdered:       decimal.NewFromInt(1),
			UnitPrice:             decimal.NewFromInt(7000000),
			DiscountAmount:        decimal.NewFromInt(700000),
			TaxRate:               decimal.NewFromInt(11),
			BuyerCompanyID:        h.fix.CompanyID,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO harga contoh: %v", err)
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
	assertDecimal := func(label string, got, want decimal.Decimal) {
		t.Helper()
		if !got.Equal(want) {
			t.Fatalf("%s harus %s, dapat %s", label, want.StringFixed(4), got.StringFixed(4))
		}
	}
	assertDecimal("Total Bruto PO", order.GrossAmount, decimal.NewFromInt(7000000))
	assertDecimal("Total Diskon PO", order.DiscountAmount, decimal.NewFromInt(700000))
	assertDecimal("DPP PO", order.SubtotalAmount, decimal.NewFromInt(6300000))
	assertDecimal("PPN PO", order.TaxAmount, decimal.NewFromInt(693000))
	assertDecimal("Grand Total PO", order.TotalAmount, decimal.NewFromInt(6993000))
	if len(order.Items) != 1 {
		t.Fatalf("PO harus 1 baris, dapat %d", len(order.Items))
	}
	item := order.Items[0]
	assertDecimal("Bruto baris PO", item.GrossAmount, decimal.NewFromInt(7000000))
	assertDecimal("Diskon baris PO", item.DiscountAmount, decimal.NewFromInt(700000))
	assertDecimal("Persen diskon baris PO", item.DiscountPercent, decimal.NewFromInt(10))
	assertDecimal("DPP baris PO", item.SubtotalAmount, decimal.NewFromInt(6300000))
	assertDecimal("PPN baris PO", item.TaxAmount, decimal.NewFromInt(693000))
	assertDecimal("Total baris PO", item.LineTotal, decimal.NewFromInt(6993000))

	reason := "Barang sesuai"
	receiptID, err = h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(1),
			QuantityAccepted:    decimal.NewFromInt(1),
			QuantityRejected:    decimal.Zero,
			RejectionReason:     &reason,
			BatchNumber:         &batchNumber,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN harga contoh: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN harga contoh: %v", err)
	}

	var layerCost, grnDebit, grnCredit string
	if err := h.pool.QueryRow(ctx, `SELECT unit_cost::text FROM inventory.valuation_layers
		WHERE batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batchNumber).Scan(&layerCost); err != nil {
		t.Fatalf("baca lapisan valuasi GRN: %v", err)
	}
	assertDecimal("HPP unit GRN", decimal.RequireFromString(layerCost), decimal.NewFromInt(6300000))
	if err := h.pool.QueryRow(ctx, `SELECT
		COALESCE(SUM(CASE WHEN coa.account_code = '1101' THEN l.debit_amount ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN coa.account_code = '2100' THEN l.credit_amount ELSE 0 END), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'GOODS_RECEIPT' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'GRN_POST'`, receiptID).Scan(&grnDebit, &grnCredit); err != nil {
		t.Fatalf("baca jurnal GRN_POST: %v", err)
	}
	assertDecimal("Debit persediaan GRN_POST", decimal.RequireFromString(grnDebit), decimal.NewFromInt(6300000))
	assertDecimal("Kredit GR/IR GRN_POST", decimal.RequireFromString(grnCredit), decimal.NewFromInt(6300000))

	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-QAPRICE-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      decimal.NewFromInt(6300000),
		TaxAmount:           decimal.NewFromInt(693000),
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur harga contoh: %v", err)
	}
	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur harga contoh: %v", err)
	}
	assertDecimal("Total Bruto Faktur", bill.GrossAmount, decimal.NewFromInt(7000000))
	assertDecimal("Total Diskon Faktur", bill.DiscountAmount, decimal.NewFromInt(700000))
	assertDecimal("DPP Faktur", bill.SubtotalAmount, decimal.NewFromInt(6300000))
	assertDecimal("PPN Faktur", bill.TaxAmount, decimal.NewFromInt(693000))
	assertDecimal("Total Faktur", bill.TotalAmount, decimal.NewFromInt(6993000))
	if len(bill.Items) != 1 {
		t.Fatalf("faktur harus 1 baris, dapat %d", len(bill.Items))
	}
	line := bill.Items[0]
	assertDecimal("Harga bruto satuan faktur", line.GrossUnitPrice, decimal.NewFromInt(7000000))
	assertDecimal("Diskon baris faktur", line.DiscountAmount, decimal.NewFromInt(700000))
	assertDecimal("Persen diskon baris faktur", line.DiscountPercent, decimal.NewFromInt(10))
	assertDecimal("Harga neto satuan faktur", line.NetUnitPrice, decimal.NewFromInt(6300000))
	assertDecimal("DPP baris faktur", line.LineSubtotal, decimal.NewFromInt(6300000))
	assertDecimal("Tarif PPN baris faktur", line.TaxRate, decimal.NewFromInt(11))
	assertDecimal("PPN baris faktur", line.TaxAmount, decimal.NewFromInt(693000))
	assertDecimal("Total baris faktur", line.LineTotal, decimal.NewFromInt(6993000))

	// BY_VALUE allocation must use the discounted net unit cost, not gross.
	ref := domain.PurchaseOrderItemRow{
		UnitPrice:      decimal.NewFromInt(100000),
		DiscountAmount: decimal.NewFromInt(20000),
		QuantityOrdered: decimal.NewFromInt(1),
	}
	netUnit := baseUnitCost(ref, decimal.NewFromInt(1), decimal.NewFromInt(1))
	assertDecimal("Harga neto BY_VALUE", netUnit, decimal.NewFromInt(80000))
	calc, err := calculateCostAllocation([]allocationSource{
		{ItemType: "PRODUCT", ItemName: "A", BaseQuantityAccepted: decimal.NewFromInt(1), BaseUnitCost: netUnit},
		{ItemType: "PRODUCT", ItemName: "B", BaseQuantityAccepted: decimal.NewFromInt(1), BaseUnitCost: decimal.NewFromInt(100000)},
	}, decimal.NewFromInt(180000), "BY_VALUE")
	if err != nil {
		t.Fatalf("alokasi BY_VALUE neto: %v", err)
	}
	assertDecimal("Alokasi BY_VALUE baris A", calc.Lines[0].AllocatedAmount, decimal.NewFromInt(80000))
	assertDecimal("Alokasi BY_VALUE baris B", calc.Lines[1].AllocatedAmount, decimal.NewFromInt(100000))
}

// TestQAQCRedeliveryRemainingQuantityAndReject proves rejected QC items stay
// available for the next GRN until an active financial debit note settles them,
// and rejecting that debit note reopens the remaining quantity and reverses the
// journal append-only.
func TestQAQCRedeliveryRemainingQuantityAndReject(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	productID := h.fix.ProductID
	unitPrice := decimal.NewFromInt(100000)

	// Use three distinct products so each PO line's rejected-quantity
	// settlement is attributable to that line unambiguously.
	product2, unit2, product3, unit3 := 27, 49, 28, 50
	if err := h.pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE id = 27`).Scan(&product2, &unit2); err != nil {
		t.Fatalf("cari produk kedua: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE id = 28`).Scan(&product3, &unit3); err != nil {
		t.Fatalf("cari produk ketiga: %v", err)
	}

	type prLine struct {
		requestID, requestItemID string
		productID                int
		unitID                   int
		qty                      decimal.Decimal
	}
	lines := []prLine{
		{productID: productID, unitID: h.fix.BaseUnitID, qty: decimal.NewFromInt(1)},
		{productID: product2, unitID: unit2, qty: decimal.NewFromInt(2)},
		{productID: product3, unitID: unit3, qty: decimal.NewFromInt(2)},
	}
	totalQty := decimal.Zero
	for i := range lines {
		lines[i].requestID, lines[i].requestItemID = h.createApprovedPRForProduct(t, lines[i].productID, lines[i].unitID, lines[i].qty)
		totalQty = totalQty.Add(lines[i].qty)
	}
	var orderID, receiptID, billID, noteID string
	t.Cleanup(func() {
		if noteID != "" {
			h.cleanupDebitNote(t, noteID)
		}
		if billID != "" {
			h.cleanupBill(t, billID)
		}
		for _, line := range lines {
			h.cleanup(t, line.requestID, orderID, receiptID, "noop-"+h.stamp)
		}
	})

	poInput := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: h.fix.OutletID,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
	}
	for _, line := range lines {
		poInput.PurchaseRequestIDs = append(poInput.PurchaseRequestIDs, line.requestID)
		prItem := line.requestItemID
		lineProduct := line.productID
		poInput.Items = append(poInput.Items, domain.PurchaseOrderItemInput{
			PurchaseRequestItemID: &prItem,
			ItemType:              "PRODUCT",
			ProductID:             &lineProduct,
			UnitID:                line.unitID,
			QuantityOrdered:       line.qty,
			UnitPrice:             unitPrice,
			BuyerCompanyID:        h.fix.CompanyID,
		})
	}
	var err error
	orderID, err = h.svc.CreatePurchaseOrder(ctx, poInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO 3 item: %v", err)
	}
	if err := h.svc.SubmitPurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PO 3 item: %v", err)
	}
	if err := h.svc.ApprovePurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PO 3 item: %v", err)
	}
	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO 3 item: %v", err)
	}
	itemByPRItem := map[string]domain.PurchaseOrderItemRow{}
	for _, item := range order.Items {
		if item.PurchaseRequestItemID != nil {
			itemByPRItem[*item.PurchaseRequestItemID] = item
		}
	}
	if len(itemByPRItem) != 3 {
		t.Fatalf("PO harus punya 3 item terpetakan, dapat %d", len(itemByPRItem))
	}

	reason := "Ditolak QC saat terima"
	grnItems := make([]domain.GoodsReceiptItemInput, 0, len(lines))
	for _, line := range lines {
		item := itemByPRItem[line.requestItemID]
		lineProduct := line.productID
		grnItems = append(grnItems, domain.GoodsReceiptItemInput{
			PurchaseOrderItemID: item.ID,
			ItemType:            "PRODUCT",
			ProductID:           &lineProduct,
			UnitID:              line.unitID,
			QuantityReceived:    line.qty,
			QuantityAccepted:    decimal.Zero,
			QuantityRejected:    line.qty,
			RejectionReason:     &reason,
		})
	}
	receiptID, err = h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items:                grnItems,
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN semua ditolak QC: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN semua ditolak QC: %v", err)
	}

	order, err = h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO setelah GRN ditolak: %v", err)
	}
	remainingByPRItem := map[string]decimal.Decimal{}
	for _, item := range order.Items {
		prID := ""
		if item.PurchaseRequestItemID != nil {
			prID = *item.PurchaseRequestItemID
		}
		remainingByPRItem[prID] = item.RemainingQuantity
		if !item.RejectedSettledQty.IsZero() || !item.RejectedUnsettledQty.Equal(item.QuantityRejected) {
			t.Fatalf("barang ditolak tanpa nota debit aktif harus unsettled penuh: %+v", item)
		}
	}
	for _, line := range lines {
		if !remainingByPRItem[line.requestItemID].Equal(line.qty) {
			t.Fatalf("sisa terima sebelum nota debit harus %s, dapat %s", line.qty, remainingByPRItem[line.requestItemID])
		}
	}
	if !order.TotalRemainingQty.Equal(totalQty) {
		t.Fatalf("total sisa terima PO harus %s, dapat %s", totalQty, order.TotalRemainingQty)
	}
	if order.Status != "PARTIALLY_RECEIVED" {
		t.Fatalf("status PO setelah GRN ditolak QC harus PARTIALLY_RECEIVED, dapat %s", order.Status)
	}

	// Full vendor bill is required so the QC-rejected debit note can credit GR/IR.
	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-QAREDEL-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      totalQty.Mul(unitPrice),
		TaxAmount:           totalQty.Mul(unitPrice).Mul(decimal.NewFromInt(11)).Div(decimal.NewFromInt(100)),
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur penuh untuk nota debit QC: %v", err)
	}

	// Active financial debit note settles exactly one rejected unit of line 1.
	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		TaxAmount:      decimal.NewFromInt(11000),
		Items: []domain.DebitNoteItemInput{{
			ItemType:         "PRODUCT",
			ProductID:        &productID,
			UnitID:           lines[0].unitID,
			QuantityReturned: decimal.NewFromInt(1),
			UnitPrice:        unitPrice,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat nota debit QC: %v", err)
	}
	if err := h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("terbitkan nota debit QC: %v", err)
	}
	order, err = h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO setelah nota debit aktif: %v", err)
	}
	remainingByPRItem = map[string]decimal.Decimal{}
	for _, item := range order.Items {
		prID := ""
		if item.PurchaseRequestItemID != nil {
			prID = *item.PurchaseRequestItemID
		}
		remainingByPRItem[prID] = item.RemainingQuantity
	}
	if !remainingByPRItem[lines[0].requestItemID].IsZero() {
		t.Fatalf("baris 1 yang ditutup DN aktif harus sisa 0, dapat %s", remainingByPRItem[lines[0].requestItemID])
	}
	if !remainingByPRItem[lines[1].requestItemID].Equal(decimal.NewFromInt(2)) ||
		!remainingByPRItem[lines[2].requestItemID].Equal(decimal.NewFromInt(2)) {
		t.Fatalf("baris 2 dan 3 harus tetap tersisa 2/2, dapat %s/%s",
			remainingByPRItem[lines[1].requestItemID], remainingByPRItem[lines[2].requestItemID])
	}
	// Trying to re-deliver the financially settled line must be rejected as over-receipt.
	if _, err := h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: itemByPRItem[lines[0].requestItemID].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              lines[0].unitID,
			QuantityReceived:    decimal.NewFromInt(1),
			QuantityAccepted:    decimal.NewFromInt(1),
			QuantityRejected:    decimal.Zero,
		}},
	}, h.fix.UserID, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("GRN ulang untuk baris yang sudah diselesaikan DN aktif harus ErrInvalidState, dapat %v", err)
	}

	// Rejecting the debit note reverses the journal append-only, releases the
	// rejected quantity, and makes line 1 reappear as remaining.
	if err := h.svc.RejectDebitNote(ctx, noteID, h.fix.UserID, "Vendor menolak klaim QC"); err != nil {
		t.Fatalf("tolak nota debit QC: %v", err)
	}
	var noteStatus, rejectionReason, resolved string
	if err := h.pool.QueryRow(ctx, `SELECT status, COALESCE(rejection_reason, '')
		FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&noteStatus, &rejectionReason); err != nil {
		t.Fatalf("baca status nota debit ditolak: %v", err)
	}
	if noteStatus != "REJECTED_BY_VENDOR" || rejectionReason == "" {
		t.Fatalf("status/alasan penolakan salah: %s/%s", noteStatus, rejectionReason)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(rejected_resolved_quantity), 0)::text
		FROM purchasing.goods_receipt_items WHERE goods_receipt_id = $1::uuid`, receiptID).Scan(&resolved); err != nil {
		t.Fatalf("baca rejected_resolved_quantity: %v", err)
	}
	if !decimal.RequireFromString(resolved).IsZero() {
		t.Fatalf("rejected_resolved_quantity harus dilepas ke 0, dapat %s", resolved)
	}
	order, err = h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO setelah DN ditolak: %v", err)
	}
	remainingByPRItem = map[string]decimal.Decimal{}
	for _, item := range order.Items {
		prID := ""
		if item.PurchaseRequestItemID != nil {
			prID = *item.PurchaseRequestItemID
		}
		remainingByPRItem[prID] = item.RemainingQuantity
	}
	if !remainingByPRItem[lines[0].requestItemID].Equal(decimal.NewFromInt(1)) {
		t.Fatalf("baris 1 harus kembali tersisa 1 setelah DN ditolak, dapat %s", remainingByPRItem[lines[0].requestItemID])
	}
	if !order.TotalRemainingQty.Equal(totalQty) {
		t.Fatalf("total sisa terima PO harus kembali %s, dapat %s", totalQty, order.TotalRemainingQty)
	}

	// Journal: original DEBIT_NOTE_ISSUE plus one append-only REVERSAL entry.
	var originalID, originalReversed, reversalCount, reversalLinked, reversalEvent string
	if err := h.pool.QueryRow(ctx, `SELECT id::text, is_reversed::text
		FROM accounting.journal_entries
		WHERE source_document_type = 'DEBIT_NOTE' AND source_document_id = $1::uuid
		  AND event_type = 'DEBIT_NOTE_ISSUE'`, noteID).Scan(&originalID, &originalReversed); err != nil {
		t.Fatalf("baca jurnal asli nota debit: %v", err)
	}
	if originalReversed != "true" {
		t.Fatalf("jurnal asli harus ditandai reversed, dapat %s", originalReversed)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int::text, COALESCE(MIN(reversal_of_entry_id::text), ''), COALESCE(MIN(event_type), '')
		FROM accounting.journal_entries
		WHERE source_document_type = 'DEBIT_NOTE' AND source_document_id = $1::uuid
		  AND entry_type = 'REVERSAL' AND status = 'POSTED'`, noteID).Scan(&reversalCount, &reversalLinked, &reversalEvent); err != nil {
		t.Fatalf("baca jurnal pembalik: %v", err)
	}
	if reversalCount != "1" || reversalLinked != originalID || reversalEvent != "REVERSAL" {
		t.Fatalf("jurnal pembalik salah: count=%s linked=%s event=%s", reversalCount, reversalLinked, reversalEvent)
	}
	var revDebit2100, revCredit2000, revDebit1300 string
	if err := h.pool.QueryRow(ctx, `SELECT
		COALESCE(SUM(CASE WHEN coa.account_code = '2100' THEN l.debit_amount ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN coa.account_code = '2000' THEN l.credit_amount ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN coa.account_code = '1300' THEN l.debit_amount ELSE 0 END), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'DEBIT_NOTE' AND je.source_document_id = $1::uuid
		  AND je.entry_type = 'REVERSAL'`, noteID).Scan(&revDebit2100, &revCredit2000, &revDebit1300); err != nil {
		t.Fatalf("baca baris jurnal pembalik: %v", err)
	}
	if !decimal.RequireFromString(revDebit2100).Equal(decimal.NewFromInt(100000)) ||
		!decimal.RequireFromString(revCredit2000).Equal(decimal.NewFromInt(111000)) ||
		!decimal.RequireFromString(revDebit1300).Equal(decimal.NewFromInt(11000)) {
		t.Fatalf("jurnal pembalik QC salah: debit2100=%s kredit2000=%s debit1300=%s",
			revDebit2100, revCredit2000, revDebit1300)
	}

	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah DN ditolak: %v", err)
	}
	if !bill.CreditedAmount.IsZero() || bill.PaymentStatus != "UNPAID" ||
		!bill.RemainingAmount.Equal(bill.TotalAmount) {
		t.Fatalf("faktur harus tetap terbuka tanpa kredit: status=%s credited=%s remaining=%s total=%s",
			bill.PaymentStatus, bill.CreditedAmount, bill.RemainingAmount, bill.TotalAmount)
	}

	// Final state rejects every further transition.
	if err := h.svc.RejectDebitNote(ctx, noteID, h.fix.UserID, "tolak ulang"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("tolak ulang harus ErrInvalidState, dapat %v", err)
	}
	if err := h.svc.DisputeDebitNote(ctx, noteID, h.fix.UserID, "sengketa ulang"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("sengketa setelah ditolak harus ErrInvalidState, dapat %v", err)
	}
	if err := h.svc.AcceptDebitNote(ctx, noteID, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("setujui setelah ditolak harus ErrInvalidState, dapat %v", err)
	}
}

// TestQADebitNoteDisputeAndRejectStockReturn covers an active stock return:
// dispute keeps the stock reduction and journal intact, while final rejection
// restores physical stock, valuation layers, return movement, and the bill.
func TestQADebitNoteDisputeAndRejectStockReturn(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-QADNRET-" + h.stamp
	productID := h.fix.ProductID

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID, noteID string
	t.Cleanup(func() {
		if noteID != "" {
			h.cleanupDebitNote(t, noteID)
		}
		if billID != "" {
			h.cleanupBill(t, billID)
		}
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batchNumber)
	billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-QADNRET-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      quantity.Mul(unitPrice),
		TaxAmount:           decimal.Zero,
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur retur: %v", err)
	}
	var batchID string
	if err := h.pool.QueryRow(ctx, `SELECT id::text FROM inventory.item_batches WHERE batch_number = $1`, batchNumber).Scan(&batchID); err != nil {
		t.Fatalf("cari batch retur: %v", err)
	}
	var stockBeforeRaw string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
		WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`, productID, h.fix.OutletID).Scan(&stockBeforeRaw); err != nil {
		t.Fatalf("baca stok sebelum retur: %v", err)
	}
	stockBefore := decimal.RequireFromString(stockBeforeRaw)

	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		Items: []domain.DebitNoteItemInput{{
			ItemType:         "PRODUCT",
			ProductID:        &productID,
			UnitID:           h.fix.BaseUnitID,
			BatchID:          &batchID,
			QuantityReturned: quantity,
			UnitPrice:        unitPrice,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat nota debit retur: %v", err)
	}
	if err := h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("terbitkan nota debit retur: %v", err)
	}
	stockAfterIssue := func() decimal.Decimal {
		var raw string
		if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
			WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`, productID, h.fix.OutletID).Scan(&raw); err != nil {
			t.Fatalf("baca stok setelah terbit: %v", err)
		}
		return decimal.RequireFromString(raw)
	}()
	if !stockAfterIssue.Equal(stockBefore.Sub(quantity)) {
		t.Fatalf("stok setelah terbit harus berkurang %s, dapat selisih %s", quantity, stockBefore.Sub(stockAfterIssue))
	}

	if err := h.svc.DisputeDebitNote(ctx, noteID, h.fix.UserID, "   "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("sengketa tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}
	disputeReason := "Vendor meminta bukti foto barang rusak"
	if err := h.svc.DisputeDebitNote(ctx, noteID, h.fix.UserID, disputeReason); err != nil {
		t.Fatalf("tandai sengketa: %v", err)
	}
	var status, storedDispute, disputeAtSet string
	if err := h.pool.QueryRow(ctx, `SELECT status, COALESCE(dispute_reason, ''), (dispute_at IS NOT NULL)::text
		FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&status, &storedDispute, &disputeAtSet); err != nil {
		t.Fatalf("baca nota debit sengketa: %v", err)
	}
	if status != "DISPUTED" || storedDispute != disputeReason || disputeAtSet != "true" {
		t.Fatalf("status sengketa salah: status=%s reason=%q dispute_at=%s", status, storedDispute, disputeAtSet)
	}
	var journalCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE source_document_type = 'DEBIT_NOTE' AND source_document_id = $1::uuid`, noteID).Scan(&journalCount); err != nil {
		t.Fatalf("hitung jurnal sengketa: %v", err)
	}
	if journalCount != 1 {
		t.Fatalf("sengketa tidak boleh membalik jurnal; jumlah jurnal harus 1, dapat %d", journalCount)
	}
	if now := func() decimal.Decimal {
		var raw string
		if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
			WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`, productID, h.fix.OutletID).Scan(&raw); err != nil {
			t.Fatalf("baca stok sengketa: %v", err)
		}
		return decimal.RequireFromString(raw)
	}(); !now.Equal(stockAfterIssue) {
		t.Fatalf("stok saat sengketa harus tetap %s, dapat %s", stockAfterIssue, now)
	}
	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur saat sengketa: %v", err)
	}
	if !bill.CreditedAmount.IsZero() || bill.PaymentStatus != "UNPAID" {
		t.Fatalf("faktur saat sengketa belum boleh dikredit: status=%s credited=%s", bill.PaymentStatus, bill.CreditedAmount)
	}
	if err := h.svc.DisputeDebitNote(ctx, noteID, h.fix.UserID, "sengketa ganda"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("sengketa ganda harus ErrInvalidState, dapat %v", err)
	}

	if err := h.svc.RejectDebitNote(ctx, noteID, h.fix.UserID, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tolak tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}
	rejectReason := "Vendor menolak retur barang rusak"
	if err := h.svc.RejectDebitNote(ctx, noteID, h.fix.UserID, rejectReason); err != nil {
		t.Fatalf("tolak nota debit retur: %v", err)
	}

	if err := h.pool.QueryRow(ctx, `SELECT status, COALESCE(rejection_reason, ''), (rejected_at IS NOT NULL)::text
		FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&status, &storedDispute, &disputeAtSet); err != nil {
		t.Fatalf("baca nota debit ditolak: %v", err)
	}
	if status != "REJECTED_BY_VENDOR" || storedDispute != rejectReason || disputeAtSet != "true" {
		t.Fatalf("status penolakan salah: status=%s reason=%q rejected_at=%s", status, storedDispute, disputeAtSet)
	}

	var restoredStockRaw, restoredBatchRaw, restoredLayerRaw string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
		WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`, productID, h.fix.OutletID).Scan(&restoredStockRaw); err != nil {
		t.Fatalf("baca stok pulih: %v", err)
	}
	if !decimal.RequireFromString(restoredStockRaw).Equal(stockBefore) {
		t.Fatalf("stok produk harus pulih ke %s, dapat %s", stockBefore, restoredStockRaw)
	}
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.batch_stocks
		WHERE batch_id = $1::uuid AND outlet_id = $2`, batchID, h.fix.OutletID).Scan(&restoredBatchRaw); err != nil {
		t.Fatalf("baca batch pulih: %v", err)
	}
	if !decimal.RequireFromString(restoredBatchRaw).Equal(quantity) {
		t.Fatalf("saldo batch harus pulih ke %s, dapat %s", quantity, restoredBatchRaw)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining), 0)::text
		FROM inventory.valuation_layers WHERE batch_id = $1::uuid AND outlet_id = $2`, batchID, h.fix.OutletID).Scan(&restoredLayerRaw); err != nil {
		t.Fatalf("baca lapisan valuasi pulih: %v", err)
	}
	if !decimal.RequireFromString(restoredLayerRaw).Equal(quantity) {
		t.Fatalf("lapisan valuasi harus pulih ke %s, dapat %s", quantity, restoredLayerRaw)
	}
	var reversalMovementCount, movementDetails int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_movements
		WHERE movement_type = 'PURCHASE_RETURN_REVERSAL' AND source_document_id = $1::uuid`, noteID).Scan(&reversalMovementCount); err != nil {
		t.Fatalf("hitung mutasi pembalik retur: %v", err)
	}
	if reversalMovementCount != 1 {
		t.Fatalf("harus ada 1 mutasi PURCHASE_RETURN_REVERSAL, dapat %d", reversalMovementCount)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_movement_details d
		JOIN inventory.stock_movements m ON m.id = d.stock_movement_id
		WHERE m.movement_type = 'PURCHASE_RETURN_REVERSAL' AND m.source_document_id = $1::uuid
		  AND d.quantity = $2`, noteID, quantity).Scan(&movementDetails); err != nil {
		t.Fatalf("hitung detail mutasi pembalik: %v", err)
	}
	if movementDetails != 1 {
		t.Fatalf("detail mutasi pembalik harus 1 baris berkuantitas %s, dapat %d", quantity, movementDetails)
	}

	var revDebit1101, revCredit2000 string
	if err := h.pool.QueryRow(ctx, `SELECT
		COALESCE(SUM(CASE WHEN coa.account_code = '1101' THEN l.debit_amount ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN coa.account_code = '2000' THEN l.credit_amount ELSE 0 END), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'DEBIT_NOTE' AND je.source_document_id = $1::uuid
		  AND je.entry_type = 'REVERSAL' AND je.status = 'POSTED'`, noteID).Scan(&revDebit1101, &revCredit2000); err != nil {
		t.Fatalf("baca jurnal pembalik retur: %v", err)
	}
	if !decimal.RequireFromString(revDebit1101).Equal(decimal.NewFromInt(400000)) ||
		!decimal.RequireFromString(revCredit2000).Equal(decimal.NewFromInt(400000)) {
		t.Fatalf("jurnal pembalik retur harus Dr 1101 400000 / Cr 2000 400000, dapat %s/%s", revDebit1101, revCredit2000)
	}

	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah tolak retur: %v", err)
	}
	if !bill.CreditedAmount.IsZero() || bill.PaymentStatus != "UNPAID" ||
		!bill.RemainingAmount.Equal(decimal.NewFromInt(400000)) {
		t.Fatalf("faktur harus terbuka kembali: status=%s credited=%s remaining=%s",
			bill.PaymentStatus, bill.CreditedAmount, bill.RemainingAmount)
	}
	if err := h.svc.RejectDebitNote(ctx, noteID, h.fix.UserID, "tolak ulang"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("tolak ulang harus ErrInvalidState, dapat %v", err)
	}
	if err := h.svc.AcceptDebitNote(ctx, noteID, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("setujui setelah ditolak harus ErrInvalidState, dapat %v", err)
	}
}

// TestQAGRNGuardsAndShipmentSummaryFields protects duplicate GRN per shipment,
// over-receipt against settled remaining quantity, and the shipment/PO summary
// fields used by the workspace gating.
func TestQAGRNGuardsAndShipmentSummaryFields(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	productID := h.fix.ProductID
	batch1 := "TST-QAGRN1-" + h.stamp
	batch2 := "TST-QAGRN2-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(4), h.fix.BaseUnitID)
	orderID := h.createApprovedPurchaseOrder(t, requestID, requestItemID, decimal.NewFromInt(4), h.fix.BaseUnitID, decimal.NewFromInt(100000))
	shipmentID := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID, decimal.Zero, false, "QAGRN")
	if _, err := h.pool.Exec(ctx, `UPDATE purchasing.purchase_orders SET shipment_id = $1::uuid WHERE id = $2::uuid`, shipmentID, orderID); err != nil {
		t.Fatalf("tautkan shipment ke PO: %v", err)
	}
	var billID string
	t.Cleanup(func() {
		cleanupTestBillsAndShipments(t, h, []string{billID}, []string{shipmentID})
		h.cleanup(t, requestID, orderID, "", batch1)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.valuation_layers WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batch2)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.batch_stocks WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batch2)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_batches WHERE batch_number = $1`, batch2)
	})

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	shipmentIDCopy := shipmentID
	receiptID, err := h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ShipmentID:           &shipmentIDCopy,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(2),
			QuantityAccepted:    decimal.NewFromInt(2),
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batch1,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN pertama: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN pertama: %v", err)
	}
	t.Cleanup(func() {
		h.cleanup(t, "00000000-0000-0000-0000-000000000000", orderID, receiptID, batch1)
	})

	order, err = h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO setelah GRN: %v", err)
	}
	if order.ShipmentID == nil || *order.ShipmentID != shipmentID {
		t.Fatalf("shipment_id PO harus %s, dapat %v", shipmentID, order.ShipmentID)
	}
	if !order.HasActiveGRN || order.GRNID == nil || *order.GRNID != receiptID || order.GRNNumber == nil || *order.GRNNumber == "" {
		t.Fatalf("ringkasan GRN PO salah: has=%v id=%v number=%v", order.HasActiveGRN, order.GRNID, order.GRNNumber)
	}
	if !order.TotalOrderedQty.Equal(decimal.NewFromInt(4)) ||
		!order.TotalReceivedQty.Equal(decimal.NewFromInt(2)) ||
		!order.TotalRemainingQty.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("total kuantitas PO salah: ordered=%s received=%s remaining=%s",
			order.TotalOrderedQty, order.TotalReceivedQty, order.TotalRemainingQty)
	}

	shipment, err := deliveryrepository.New(h.pool).GetShipment(ctx, h.pool, shipmentID)
	if err != nil {
		t.Fatalf("ambil shipment: %v", err)
	}
	if !shipment.HasActiveGRN || shipment.GRNID == nil || *shipment.GRNID != receiptID || shipment.GRNNumber == nil || *shipment.GRNNumber == "" {
		t.Fatalf("ringkasan GRN shipment salah: has=%v id=%v number=%v",
			shipment.HasActiveGRN, shipment.GRNID, shipment.GRNNumber)
	}
	if !shipment.TotalOrderedQty.Equal(decimal.NewFromInt(4)) ||
		!shipment.TotalReceivedQty.Equal(decimal.NewFromInt(2)) ||
		!shipment.TotalRemainingQty.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("total kuantitas shipment salah: ordered=%s received=%s remaining=%s",
			shipment.TotalOrderedQty, shipment.TotalReceivedQty, shipment.TotalRemainingQty)
	}

	// Second GRN for the same shipment must be rejected.
	if _, err := h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ShipmentID:           &shipmentIDCopy,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(2),
			QuantityAccepted:    decimal.NewFromInt(2),
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batch2,
		}},
	}, h.fix.UserID, nil); !errors.Is(err, ErrInvalidState) || !strings.Contains(err.Error(), *order.GRNNumber) {
		t.Fatalf("GRN ganda untuk shipment sama harus ErrInvalidState dengan nomor GRN aktif, dapat %v", err)
	}

	// Receipt above remaining quantity must be rejected.
	if _, err := h.svc.CreateGoodsReceipt(ctx, domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(3),
			QuantityAccepted:    decimal.NewFromInt(3),
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batch2,
		}},
	}, h.fix.UserID, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("GRN melebihi sisa qty PO harus ErrInvalidState, dapat %v", err)
	}
}

// TestQAVendorBillFinalStateGuards ensures CANCELLED and PAID bills refuse
// rematch and force-approve actions with ErrInvalidState.
func TestQAVendorBillFinalStateGuards(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()

	cancelledBillID := h.createBillForPayment(t, decimal.NewFromInt(100000))
	var paidBillID string
	t.Cleanup(func() {
		cleanupBillPaymentArtifacts(t, h, cancelledBillID)
		if paidBillID != "" {
			cleanupBillPaymentArtifacts(t, h, paidBillID)
		}
	})
	if err := h.svc.CancelVendorBill(ctx, cancelledBillID, domain.CancelVendorBillInput{Reason: "Salah input faktur"}, h.fix.UserID); err != nil {
		t.Fatalf("batalkan faktur: %v", err)
	}
	notes := "Selisih sudah disepakati"
	if err := h.svc.RematchVendorBill(ctx, cancelledBillID, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("cocokkan ulang faktur CANCELLED harus ErrInvalidState, dapat %v", err)
	}
	if err := h.svc.ForceApproveVendorBill(ctx, cancelledBillID, h.fix.UserID, domain.ForceApproveInput{DiscrepancyNotes: notes}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("setujui selisih faktur CANCELLED harus ErrInvalidState, dapat %v", err)
	}

	// A different harness stamp is needed for a second vendor invoice number.
	h2 := newPurchasingHarness(t)
	h2.stamp = h2.stamp + "B"
	paidBillID = h2.createBillForPayment(t, decimal.NewFromInt(100000))
	t.Cleanup(func() {
		cleanupBillPaymentArtifacts(t, h2, paidBillID)
	})
	cashID := paymentMethodIDByCode(t, h2, "CASH")
	if _, err := h2.svc.CreateVendorBillPayment(ctx, paidBillID, domain.VendorBillPaymentInput{
		PaymentDate:     time.Now().Format("2006-01-02"),
		Amount:          decimal.NewFromInt(400000),
		PaymentMethodID: cashID,
		ReferenceNumber: "REF-QAPAID-" + h2.stamp,
		Notes:           "Pelunasan penuh",
	}, h2.fix.UserID); err != nil {
		t.Fatalf("bayar lunas faktur: %v", err)
	}
	bill, err := h2.svc.GetVendorBill(ctx, paidBillID)
	if err != nil {
		t.Fatalf("ambil faktur lunas: %v", err)
	}
	if bill.PaymentStatus != "PAID" {
		t.Fatalf("status faktur harus PAID, dapat %s", bill.PaymentStatus)
	}
	if err := h2.svc.RematchVendorBill(ctx, paidBillID, h2.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("cocokkan ulang faktur PAID harus ErrInvalidState, dapat %v", err)
	}
	if err := h2.svc.ForceApproveVendorBill(ctx, paidBillID, h2.fix.UserID, domain.ForceApproveInput{DiscrepancyNotes: notes}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("setujui selisih faktur PAID harus ErrInvalidState, dapat %v", err)
	}
	_ = purchasingrepository.New
}

func (h *purchasingHarness) createApprovedPRForProduct(t *testing.T, productID, unitID int, quantity decimal.Decimal) (requestID, requestItemID string) {
	t.Helper()
	ctx := context.Background()
	input := domain.PurchaseRequestInput{
		RequestingDepartmentID: h.fix.DepartmentID,
		DestinationOutletID:    h.fix.OutletID,
		BuyerCompanyID:         h.fix.CompanyID,
		Purpose:                "STOCK_REPLENISHMENT",
		Urgency:                "NORMAL",
		Priority:               "MEDIUM",
		Items: []domain.PurchaseRequestItemInput{{
			ItemType:          "PRODUCT",
			ProductID:         &productID,
			UnitID:            unitID,
			QuantityRequested: quantity,
			BuyerCompanyID:    h.fix.CompanyID,
		}},
	}
	id, err := h.svc.CreatePurchaseRequest(ctx, input, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PR produk %d: %v", productID, err)
	}
	if err := h.svc.SubmitPurchaseRequest(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PR produk %d: %v", productID, err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel1(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L1 produk %d: %v", productID, err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel2(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L2 produk %d: %v", productID, err)
	}
	request, err := h.svc.GetPurchaseRequest(ctx, id)
	if err != nil {
		t.Fatalf("ambil PR produk %d: %v", productID, err)
	}
	if request.Status != "APPROVED" {
		t.Fatalf("status PR produk %d harus APPROVED, dapat %s", productID, request.Status)
	}
	return id, request.Items[0].ID
}
