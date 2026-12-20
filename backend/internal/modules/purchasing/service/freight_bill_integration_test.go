package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

type testAccountAmount struct {
	Debit  decimal.Decimal
	Credit decimal.Decimal
}

func billJournalAmounts(t *testing.T, h *purchasingHarness, billID string) map[string]testAccountAmount {
	t.Helper()
	ctx := context.Background()
	rows, err := h.pool.Query(ctx, `SELECT coa.account_code,
		COALESCE(SUM(l.debit_amount), 0)::text, COALESCE(SUM(l.credit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'VENDOR_BILL' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'VENDOR_BILL_POST'
		GROUP BY coa.account_code`, billID)
	if err != nil {
		t.Fatalf("baca jurnal faktur: %v", err)
	}
	defer rows.Close()
	out := make(map[string]testAccountAmount)
	for rows.Next() {
		var code, debit, credit string
		if err := rows.Scan(&code, &debit, &credit); err != nil {
			t.Fatalf("scan jurnal faktur: %v", err)
		}
		out[code] = testAccountAmount{
			Debit:  decimal.RequireFromString(debit),
			Credit: decimal.RequireFromString(credit),
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterasi jurnal faktur: %v", err)
	}
	return out
}

func assertJournalAccount(t *testing.T, got map[string]testAccountAmount, code string, debit, credit decimal.Decimal) {
	t.Helper()
	row, ok := got[code]
	if !ok {
		t.Fatalf("akun %s tidak ada pada jurnal: %+v", code, got)
	}
	if !row.Debit.Equal(debit) || !row.Credit.Equal(credit) {
		t.Fatalf("akun %s harus debit=%s kredit=%s, dapat debit=%s kredit=%s",
			code, debit, credit, row.Debit, row.Credit)
	}
}

func assertJournalBalanced(t *testing.T, got map[string]testAccountAmount) {
	t.Helper()
	totalDebit, totalCredit := decimal.Zero, decimal.Zero
	for _, row := range got {
		totalDebit = totalDebit.Add(row.Debit)
		totalCredit = totalCredit.Add(row.Credit)
	}
	if !totalDebit.Equal(totalCredit) {
		t.Fatalf("jurnal tidak seimbang: debit=%s kredit=%s", totalDebit, totalCredit)
	}
}

// createTestShipment inserts one shipment plus its buyer freight cost and,
// when withAccrual is true, posts the FREIGHT_ALLOCATE journal that credits
// the 2110 accrual for the shipment.
func (h *purchasingHarness) createTestShipment(t *testing.T, courierType, scope, referenceType, referenceID string,
	buyerFreight decimal.Decimal, withAccrual bool, suffix string) string {
	t.Helper()
	ctx := context.Background()
	var courierID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.couriers
		WHERE UPPER(courier_type) = $1 ORDER BY id LIMIT 1`, strings.ToUpper(courierType)).Scan(&courierID); err != nil {
		t.Fatalf("cari kurir %s: %v", courierType, err)
	}
	number := "SHP-TST-" + suffix + "-" + h.stamp
	var shipmentID string
	if err := h.pool.QueryRow(ctx, `INSERT INTO delivery.shipments
		(shipment_number, company_id, reference_type, reference_id, shipment_scope, courier_id,
		 source_outlet_id, target_outlet_id, origin_address, destination_address, status, created_by_user_id)
		VALUES ($1, $2, $3, $4::uuid, $5, $6, $7, $7, 'Gudang Uji', 'Cabang Uji', 'IN_TRANSIT', $8::uuid)
		RETURNING id::text`, number, h.fix.CompanyID, referenceType, referenceID, scope, courierID,
		h.fix.OutletID, h.fix.UserID).Scan(&shipmentID); err != nil {
		t.Fatalf("buat surat jalan uji: %v", err)
	}
	if buyerFreight.GreaterThan(decimal.Zero) {
		if _, err := h.pool.Exec(ctx, `INSERT INTO delivery.freight_costs
			(shipment_id, company_id, cost_type, amount, payment_bearer, payment_status)
			VALUES ($1::uuid, $2, 'BASE_FREIGHT', $3, 'BUYER', 'UNPAID')`,
			shipmentID, h.fix.CompanyID, buyerFreight); err != nil {
			t.Fatalf("buat ongkos kirim uji: %v", err)
		}
	}
	if withAccrual {
		itemType := "PRODUCT"
		docType := "SHIPMENT"
		docID := shipmentID
		docNumber := number
		today := time.Now().Format("2006-01-02")
		if _, err := accountingsvc.PostJournal(ctx, h.pool, accountingdomain.PostJournalInput{
			CompanyID:            h.fix.CompanyID,
			TransactionDate:      today,
			PostingDate:          today,
			EntryType:            "AUTO",
			SourceModule:         "DELIVERY",
			SourceDocumentType:   &docType,
			SourceDocumentID:     &docID,
			SourceDocumentNumber: &docNumber,
			EventType:            "FREIGHT_ALLOCATE",
			CurrencyCode:         "IDR",
			ExchangeRate:         decimal.NewFromInt(1),
			Description:          "Alokasi ongkos kirim uji " + number,
			ActorUserID:          h.fix.UserID,
			Lines: []accountingdomain.JournalLineInput{
				{
					MappingKey: "INVENTORY_ASSET",
					Mapping: &accountingdomain.MappingFilter{
						CompanyID: h.fix.CompanyID, MappingKey: "INVENTORY_ASSET", ItemType: itemType,
					},
					OutletID:          &h.fix.OutletID,
					DebitAmount:       buyerFreight,
					ReferenceItemType: &itemType,
				},
				{
					MappingKey: "FREIGHT_ACCRUAL",
					Mapping: &accountingdomain.MappingFilter{
						CompanyID: h.fix.CompanyID, MappingKey: "FREIGHT_ACCRUAL",
					},
					OutletID:     &h.fix.OutletID,
					CreditAmount: buyerFreight,
				},
			},
		}); err != nil {
			t.Fatalf("posting akrual ongkos kirim uji: %v", err)
		}
	}
	return shipmentID
}

func cleanupTestBillsAndShipments(t *testing.T, h *purchasingHarness, billIDs, shipmentIDs []string) {
	t.Helper()
	ctx := context.Background()
	for _, billID := range billIDs {
		if strings.TrimSpace(billID) == "" {
			continue
		}
		deleteJournalsForSourceIDs(t, h.pool, billID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_bill_shipments WHERE vendor_bill_id = $1::uuid`, billID)
		_, _ = h.pool.Exec(ctx, `UPDATE delivery.freight_costs SET vendor_bill_id = NULL WHERE vendor_bill_id = $1::uuid`, billID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, billID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID)
	}
	for _, shipmentID := range shipmentIDs {
		if strings.TrimSpace(shipmentID) == "" {
			continue
		}
		deleteJournalsForSourceIDs(t, h.pool, shipmentID)
		_, _ = h.pool.Exec(ctx, `UPDATE purchasing.purchase_orders SET shipment_id = NULL WHERE shipment_id = $1::uuid`, shipmentID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
	}
}

// TestGoodsVendorBillShippingUsesFreightAccrualAndClaims proves a GOODS bill
// shipping fee consumes the 2110 accrual of its linked shipment first, books
// the exact accrual difference to 5400, records an active claim, and blocks a
// later FREIGHT bill from double-billing the same shipment.
func TestGoodsVendorBillShippingUsesFreightAccrualAndClaims(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	today := time.Now().Format("2006-01-02")
	dueDate := time.Now().AddDate(0, 0, 14).Format("2006-01-02")

	var billIDs, shipmentIDs []string
	type flow struct {
		requestID, requestItemID, orderID, receiptID, batch, shipmentID, billID string
	}
	var flows []flow
	t.Cleanup(func() {
		cleanupTestBillsAndShipments(t, h, billIDs, shipmentIDs)
		for _, f := range flows {
			h.cleanup(t, f.requestID, f.orderID, f.receiptID, f.batch)
		}
	})

	createFlow := func(suffix string, shippingFee decimal.Decimal) flow {
		batch := "TST-SHP-" + suffix + "-" + h.stamp
		requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
		orderID := h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
		receiptID := h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batch)
		shipmentID := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID,
			decimal.NewFromInt(30000), true, suffix)
		shipmentIDs = append(shipmentIDs, shipmentID)
		if _, err := h.pool.Exec(ctx, `UPDATE purchasing.purchase_orders SET shipment_id = $1::uuid WHERE id = $2::uuid`,
			shipmentID, orderID); err != nil {
			t.Fatalf("tautkan shipment ke PO: %v", err)
		}
		billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
			VendorInvoiceNumber: "INV-GSHP-" + suffix + "-" + h.stamp,
			PurchaseOrderID:     orderID,
			BillDate:            today,
			DueDate:             dueDate,
			SubtotalAmount:      quantity.Mul(unitPrice),
			TaxAmount:           decimal.Zero,
			ShippingFeeAmount:   shippingFee,
		}, h.fix.UserID)
		if err != nil {
			t.Fatalf("buat faktur barang %s: %v", suffix, err)
		}
		billIDs = append(billIDs, billID)
		f := flow{requestID: requestID, requestItemID: requestItemID, orderID: orderID,
			receiptID: receiptID, batch: batch, shipmentID: shipmentID, billID: billID}
		flows = append(flows, f)
		return f
	}

	// Case A: shipping fee equals the remaining 2110 accrual.
	flowA := createFlow("A", decimal.NewFromInt(30000))
	gotA := billJournalAmounts(t, h, flowA.billID)
	assertJournalBalanced(t, gotA)
	assertJournalAccount(t, gotA, "2100", decimal.NewFromInt(400000), decimal.Zero)
	assertJournalAccount(t, gotA, "2110", decimal.NewFromInt(30000), decimal.Zero)
	assertJournalAccount(t, gotA, "2000", decimal.Zero, decimal.NewFromInt(430000))
	if _, exists := gotA["5400"]; exists {
		t.Fatalf("faktur barang dengan ongkos sama akrual tidak boleh menyentuh 5400: %+v", gotA["5400"])
	}
	var accruedA, billedA string
	var activeA bool
	if err := h.pool.QueryRow(ctx, `SELECT accrued_amount::text, billed_amount::text, is_active
		FROM purchasing.vendor_bill_shipments WHERE vendor_bill_id = $1::uuid AND shipment_id = $2::uuid`,
		flowA.billID, flowA.shipmentID).Scan(&accruedA, &billedA, &activeA); err != nil {
		t.Fatalf("baca klaim pengiriman faktur barang A: %v", err)
	}
	if !activeA || !decimal.RequireFromString(accruedA).Equal(decimal.NewFromInt(30000)) ||
		!decimal.RequireFromString(billedA).Equal(decimal.NewFromInt(30000)) {
		t.Fatalf("klaim pengiriman faktur barang A salah: accrued=%s billed=%s active=%v", accruedA, billedA, activeA)
	}

	// A shipment already claimed by a GOODS bill must reject FREIGHT billing.
	if _, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-FRT-DUP-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{flowA.shipmentID},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(30000),
	}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("faktur ekspedisi untuk shipment yang sudah diklaim faktur barang harus ErrInvalidState, dapat %v", err)
	}

	// Case B: shipping fee exceeds the remaining accrual; the excess is expensed to 5400.
	flowB := createFlow("B", decimal.NewFromInt(50000))
	gotB := billJournalAmounts(t, h, flowB.billID)
	assertJournalBalanced(t, gotB)
	assertJournalAccount(t, gotB, "2100", decimal.NewFromInt(400000), decimal.Zero)
	assertJournalAccount(t, gotB, "2110", decimal.NewFromInt(30000), decimal.Zero)
	assertJournalAccount(t, gotB, "5400", decimal.NewFromInt(20000), decimal.Zero)
	assertJournalAccount(t, gotB, "2000", decimal.Zero, decimal.NewFromInt(450000))
	var accruedB, billedB string
	if err := h.pool.QueryRow(ctx, `SELECT accrued_amount::text, billed_amount::text
		FROM purchasing.vendor_bill_shipments WHERE vendor_bill_id = $1::uuid AND shipment_id = $2::uuid AND is_active = TRUE`,
		flowB.billID, flowB.shipmentID).Scan(&accruedB, &billedB); err != nil {
		t.Fatalf("baca klaim pengiriman faktur barang B: %v", err)
	}
	if !decimal.RequireFromString(accruedB).Equal(decimal.NewFromInt(30000)) ||
		!decimal.RequireFromString(billedB).Equal(decimal.NewFromInt(50000)) {
		t.Fatalf("klaim pengiriman faktur barang B salah: accrued=%s billed=%s", accruedB, billedB)
	}
}

// TestFreightVendorBillMultiShipmentCancelAndRebill proves a standalone
// FREIGHT bill records the 2110 accrual, variance to 5400, optional PPN, AP
// total, proportional multi-shipment allocation, shipment/cost linkage, blocks
// duplicates and INTERNAL fleet, and can be cancelled then re-billed.
func TestFreightVendorBillMultiShipmentCancelAndRebill(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	today := time.Now().Format("2006-01-02")
	dueDate := time.Now().AddDate(0, 0, 14).Format("2006-01-02")

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, decimal.NewFromInt(4), h.fix.BaseUnitID)
	orderID := h.createApprovedPurchaseOrder(t, requestID, requestItemID, decimal.NewFromInt(4),
		h.fix.BaseUnitID, decimal.NewFromInt(100000))
	var billIDs, shipmentIDs []string
	t.Cleanup(func() {
		cleanupTestBillsAndShipments(t, h, billIDs, shipmentIDs)
		h.cleanup(t, requestID, orderID, "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp)
	})

	shipmentA := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID,
		decimal.NewFromInt(30000), true, "FA")
	shipmentB := h.createTestShipment(t, "EXTERNAL", "EXTERNAL_INBOUND", "PURCHASE_ORDER", orderID,
		decimal.NewFromInt(20000), true, "FB")
	shipmentInternal := h.createTestShipment(t, "INTERNAL", "INTERNAL_TRANSFER", "PURCHASE_ORDER", orderID,
		decimal.NewFromInt(5000), false, "FC")
	shipmentIDs = append(shipmentIDs, shipmentA, shipmentB, shipmentInternal)

	bill1, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-FRT-1-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{shipmentA, shipmentB},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(60000),
		TaxAmount:           decimal.NewFromInt(6600),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur ekspedisi multi shipment: %v", err)
	}
	billIDs = append(billIDs, bill1)

	bill, err := h.svc.GetVendorBill(ctx, bill1)
	if err != nil {
		t.Fatalf("ambil detail faktur ekspedisi: %v", err)
	}
	if bill.BillType != "FREIGHT" || bill.MatchStatus != "FREIGHT" || bill.PurchaseOrderID != "" ||
		bill.BuyerCompanyID != h.fix.CompanyID || !bill.SubtotalAmount.Equal(decimal.NewFromInt(60000)) ||
		!bill.TaxAmount.Equal(decimal.NewFromInt(6600)) || !bill.TotalAmount.Equal(decimal.NewFromInt(66600)) {
		t.Fatalf("header faktur ekspedisi salah: %+v", bill)
	}
	if len(bill.Shipments) != 2 {
		t.Fatalf("faktur ekspedisi harus menautkan 2 shipment, dapat %d", len(bill.Shipments))
	}

	claims := map[string][2]decimal.Decimal{}
	claimRows, err := h.pool.Query(ctx, `SELECT shipment_id::text, accrued_amount::text, billed_amount::text
		FROM purchasing.vendor_bill_shipments WHERE vendor_bill_id = $1::uuid AND is_active = TRUE`, bill1)
	if err != nil {
		t.Fatalf("baca klaim faktur ekspedisi: %v", err)
	}
	for claimRows.Next() {
		var id, accrued, billed string
		if err := claimRows.Scan(&id, &accrued, &billed); err != nil {
			t.Fatalf("scan klaim faktur ekspedisi: %v", err)
		}
		claims[id] = [2]decimal.Decimal{decimal.RequireFromString(accrued), decimal.RequireFromString(billed)}
	}
	claimRows.Close()
	if len(claims) != 2 {
		t.Fatalf("klaim faktur ekspedisi harus 2, dapat %d", len(claims))
	}
	claimA, okA := claims[shipmentA]
	claimB, okB := claims[shipmentB]
	if !okA || !okB ||
		!claimA[0].Equal(decimal.NewFromInt(30000)) || !claimA[1].Equal(decimal.NewFromInt(36000)) ||
		!claimB[0].Equal(decimal.NewFromInt(20000)) || !claimB[1].Equal(decimal.NewFromInt(24000)) {
		t.Fatalf("alokasi klaim faktur ekspedisi tidak proporsional: %+v", claims)
	}

	got1 := billJournalAmounts(t, h, bill1)
	assertJournalBalanced(t, got1)
	assertJournalAccount(t, got1, "2110", decimal.NewFromInt(50000), decimal.Zero)
	assertJournalAccount(t, got1, "5400", decimal.NewFromInt(10000), decimal.Zero)
	assertJournalAccount(t, got1, "1300", decimal.NewFromInt(6600), decimal.Zero)
	assertJournalAccount(t, got1, "2000", decimal.Zero, decimal.NewFromInt(66600))

	var linkedCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM delivery.freight_costs
		WHERE shipment_id = ANY($1::uuid[]) AND vendor_bill_id = $2::uuid AND payment_status = 'INCLUDED_IN_BILL'`,
		[]string{shipmentA, shipmentB}, bill1).Scan(&linkedCount); err != nil {
		t.Fatalf("periksa tautan ongkos kirim: %v", err)
	}
	if linkedCount != 2 {
		t.Fatalf("dua ongkos kirim pembeli harus tertaut dan INCLUDED_IN_BILL, dapat %d", linkedCount)
	}

	if _, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-FRT-DUP-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{shipmentA},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(30000),
	}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("faktur ekspedisi ganda harus ErrInvalidState, dapat %v", err)
	}
	if _, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-FRT-INT-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{shipmentInternal},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(5000),
	}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("faktur ekspedisi armada internal harus ErrInvalidState, dapat %v", err)
	}

	if err := h.svc.CancelVendorBill(ctx, bill1, domain.CancelVendorBillInput{}, h.fix.UserID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("pembatalan tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}
	if err := h.svc.CancelVendorBill(ctx, bill1, domain.CancelVendorBillInput{
		Reason: "UJI faktur ekspedisi salah nominal",
	}, h.fix.UserID); err != nil {
		t.Fatalf("batalkan faktur ekspedisi: %v", err)
	}
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT payment_status FROM purchasing.vendor_bills WHERE id = $1::uuid`, bill1).Scan(&status); err != nil {
		t.Fatalf("baca status faktur ekspedisi batal: %v", err)
	}
	if status != "CANCELLED" {
		t.Fatalf("status faktur ekspedisi setelah batal harus CANCELLED, dapat %s", status)
	}
	var activeClaims int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM purchasing.vendor_bill_shipments
		WHERE vendor_bill_id = $1::uuid AND is_active = TRUE`, bill1).Scan(&activeClaims); err != nil {
		t.Fatalf("hitung klaim aktif setelah batal: %v", err)
	}
	if activeClaims != 0 {
		t.Fatalf("klaim pengiriman harus dilepas setelah pembatalan, aktif=%d", activeClaims)
	}
	var unlinked int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM delivery.freight_costs
		WHERE shipment_id = ANY($1::uuid[]) AND vendor_bill_id IS NULL AND payment_status = 'UNPAID'`,
		[]string{shipmentA, shipmentB}).Scan(&unlinked); err != nil {
		t.Fatalf("periksa pelepasan tautan ongkos kirim: %v", err)
	}
	if unlinked != 2 {
		t.Fatalf("ongkos kirim harus dilepas dan kembali UNPAID, dapat %d", unlinked)
	}
	var originalJournalID string
	if err := h.pool.QueryRow(ctx, `SELECT id::text FROM accounting.journal_entries
		WHERE source_document_type = 'VENDOR_BILL' AND source_document_id = $1::uuid
		  AND event_type = 'VENDOR_BILL_POST' LIMIT 1`, bill1).Scan(&originalJournalID); err != nil {
		t.Fatalf("baca jurnal asli faktur ekspedisi: %v", err)
	}
	var reversalCount int
	var reversalDebit, reversalCredit string
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int, COALESCE(SUM(total_debit_amount), 0)::text,
		COALESCE(SUM(total_credit_amount), 0)::text
		FROM accounting.journal_entries WHERE reversal_of_entry_id = $1::uuid`, originalJournalID).
		Scan(&reversalCount, &reversalDebit, &reversalCredit); err != nil {
		t.Fatalf("periksa jurnal pembalik faktur ekspedisi: %v", err)
	}
	if reversalCount != 1 || reversalDebit != "66600.0000" || reversalCredit != "66600.0000" {
		t.Fatalf("jurnal pembalik faktur ekspedisi salah: count=%d debit=%s kredit=%s",
			reversalCount, reversalDebit, reversalCredit)
	}
	if err := h.svc.CancelVendorBill(ctx, bill1, domain.CancelVendorBillInput{Reason: "UJI ulang batal"}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("pembatalan faktur yang sudah batal harus ErrInvalidState, dapat %v", err)
	}

	bill2, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-FRT-2-" + h.stamp,
		BillType:            "FREIGHT",
		ShipmentIDs:         []string{shipmentA, shipmentB},
		VendorID:            h.fix.VendorID,
		BillDate:            today,
		DueDate:             dueDate,
		SubtotalAmount:      decimal.NewFromInt(45000),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("terbitkan ulang faktur ekspedisi setelah batal: %v", err)
	}
	billIDs = append(billIDs, bill2)
	got2 := billJournalAmounts(t, h, bill2)
	assertJournalBalanced(t, got2)
	assertJournalAccount(t, got2, "2110", decimal.NewFromInt(50000), decimal.Zero)
	assertJournalAccount(t, got2, "5400", decimal.Zero, decimal.NewFromInt(5000))
	assertJournalAccount(t, got2, "2000", decimal.Zero, decimal.NewFromInt(45000))
	if _, exists := got2["1300"]; exists {
		t.Fatalf("faktur ekspedisi tanpa PPN tidak boleh menyentuh 1300: %+v", got2["1300"])
	}
	var rebillLinked int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM delivery.freight_costs
		WHERE shipment_id = ANY($1::uuid[]) AND vendor_bill_id = $2::uuid AND payment_status = 'INCLUDED_IN_BILL'`,
		[]string{shipmentA, shipmentB}, bill2).Scan(&rebillLinked); err != nil {
		t.Fatalf("periksa tautan ulang ongkos kirim: %v", err)
	}
	if rebillLinked != 2 {
		t.Fatalf("ongkos kirim harus tertaut ke faktur ekspedisi baru, dapat %d", rebillLinked)
	}
}
