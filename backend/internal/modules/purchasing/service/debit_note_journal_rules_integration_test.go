package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func (h *purchasingHarness) createPostedReceiptWithRejection(t *testing.T, orderID string,
	accepted, rejected decimal.Decimal, batchNumber string) string {
	t.Helper()
	ctx := context.Background()
	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	productID := h.fix.ProductID
	reason := "Barang ditolak QC"
	input := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    order.BuyerCompanyID,
		DestinationOutletID:  order.DestinationOutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    accepted.Add(rejected),
			QuantityAccepted:    accepted,
			QuantityRejected:    rejected,
			RejectionReason:     &reason,
			BatchNumber:         &batchNumber,
		}},
	}
	receiptID, err := h.svc.CreateGoodsReceipt(ctx, input, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN campuran: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN campuran: %v", err)
	}
	return receiptID
}

type journalAccountAmounts struct {
	Debit  decimal.Decimal
	Credit decimal.Decimal
}

func debitNoteJournalAmounts(t *testing.T, h *purchasingHarness, noteID string) map[string]journalAccountAmounts {
	t.Helper()
	ctx := context.Background()
	rows, err := h.pool.Query(ctx, `SELECT coa.account_code, COALESCE(SUM(l.debit_amount), 0)::text,
		COALESCE(SUM(l.credit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'DEBIT_NOTE' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'DEBIT_NOTE_ISSUE'
		GROUP BY coa.account_code`, noteID)
	if err != nil {
		t.Fatalf("baca baris jurnal nota debit: %v", err)
	}
	defer rows.Close()
	out := make(map[string]journalAccountAmounts)
	for rows.Next() {
		var code, debit, credit string
		if err := rows.Scan(&code, &debit, &credit); err != nil {
			t.Fatalf("scan jurnal nota debit: %v", err)
		}
		out[code] = journalAccountAmounts{
			Debit:  decimal.RequireFromString(debit),
			Credit: decimal.RequireFromString(credit),
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterasi jurnal nota debit: %v", err)
	}
	return out
}

func grirNetDebitForOutlet(t *testing.T, h *purchasingHarness) decimal.Decimal {
	t.Helper()
	ctx := context.Background()
	var raw string
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(l.debit_amount - l.credit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.company_id = $1 AND je.status = 'POSTED'
		  AND coa.account_code = '2100' AND l.outlet_id = $2`,
		h.fix.CompanyID, h.fix.OutletID).Scan(&raw); err != nil {
		t.Fatalf("baca saldo GR/IR: %v", err)
	}
	return decimal.RequireFromString(raw)
}

// TestDebitNoteIssueQCRejectedCreditsGRIRWithVAT ensures rejected QC goods
// (never received into stock) debit AP vendor and credit GR/IR clearing plus
// VAT input instead of crediting inventory.
func TestDebitNoteIssueQCRejectedCreditsGRIRWithVAT(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	ordered := decimal.NewFromInt(10)
	accepted := decimal.NewFromInt(8)
	rejected := decimal.NewFromInt(2)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-DNQC-" + h.stamp
	grirBaseline := grirNetDebitForOutlet(t, h)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, ordered, h.fix.BaseUnitID)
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
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, ordered, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceiptWithRejection(t, orderID, accepted, rejected, batchNumber)

	var err error
	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-DNQC-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      ordered.Mul(unitPrice),
		TaxAmount:           decimal.NewFromInt(110000),
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur penuh: %v", err)
	}
	beforeGRIR := grirNetDebitForOutlet(t, h).Sub(grirBaseline)
	if !beforeGRIR.Equal(decimal.NewFromInt(200000)) {
		t.Fatalf("kenaikan saldo debit GR/IR sebelum nota debit harus 200000, dapat %s", beforeGRIR)
	}

	productID := h.fix.ProductID
	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		TaxAmount:      decimal.NewFromInt(22000),
		Notes:          strPtr("Kredit barang ditolak QC 2 unit + PPN."),
		Items: []domain.DebitNoteItemInput{{
			ItemType:         "PRODUCT",
			ProductID:        &productID,
			UnitID:           h.fix.BaseUnitID,
			QuantityReturned: rejected,
			UnitPrice:        unitPrice,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat nota debit QC: %v", err)
	}
	if err := h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("terbitkan nota debit QC: %v", err)
	}

	journal := debitNoteJournalAmounts(t, h, noteID)
	if !journal["2000"].Debit.Equal(decimal.RequireFromString("222000")) {
		t.Fatalf("debit AP 2000 harus 222000, dapat %+v", journal["2000"])
	}
	if !journal["2100"].Credit.Equal(decimal.RequireFromString("200000")) {
		t.Fatalf("kredit GR/IR 2100 harus 200000, dapat %+v", journal["2100"])
	}
	if !journal["1300"].Credit.Equal(decimal.RequireFromString("22000")) {
		t.Fatalf("kredit PPN masukan 1300 harus 22000, dapat %+v", journal["1300"])
	}
	if _, exists := journal["1101"]; exists {
		t.Fatalf("baris QC-rejected tidak boleh mengkredit persediaan 1101: %+v", journal["1101"])
	}
	if after := grirNetDebitForOutlet(t, h).Sub(grirBaseline); !after.IsZero() {
		t.Fatalf("kenaikan saldo debit GR/IR setelah nota debit harus 0, dapat %s", after)
	}
}

// TestDebitNoteIssueQCRejectedRequiresFullBill proves a QC-rejected debit note
// cannot credit GR/IR clearing when a full vendor bill is not posted yet; the
// issue transaction rolls back without creating a journal or negative GR/IR.
func TestDebitNoteIssueQCRejectedRequiresFullBill(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	ordered := decimal.NewFromInt(10)
	accepted := decimal.NewFromInt(8)
	rejected := decimal.NewFromInt(2)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-DNQC-PARTIAL-" + h.stamp
	grirBaseline := grirNetDebitForOutlet(t, h)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, ordered, h.fix.BaseUnitID)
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
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, ordered, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceiptWithRejection(t, orderID, accepted, rejected, batchNumber)

	// The invoice only covers the 8 accepted units, so GR/IR is already clear.
	var err error
	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-DNQC-PARTIAL-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      accepted.Mul(unitPrice),
		TaxAmount:           decimal.NewFromInt(88000),
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur sebagian: %v", err)
	}
	if before := grirNetDebitForOutlet(t, h).Sub(grirBaseline); !before.IsZero() {
		t.Fatalf("kenaikan saldo debit GR/IR sebelum nota debit harus 0, dapat %s", before)
	}

	productID := h.fix.ProductID
	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		TaxAmount:      decimal.NewFromInt(22000),
		Items: []domain.DebitNoteItemInput{{
			ItemType:         "PRODUCT",
			ProductID:        &productID,
			UnitID:           h.fix.BaseUnitID,
			QuantityReturned: rejected,
			UnitPrice:        unitPrice,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat draf nota debit QC: %v", err)
	}
	err = h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID)
	if err == nil || !errors.Is(err, ErrInvalidInput) ||
		!strings.Contains(strings.ToLower(err.Error()), "gr/ir") {
		t.Fatalf("penerbitan nota debit QC tanpa faktur penuh harus ditolak, dapat: %v", err)
	}
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&status); err != nil {
		t.Fatalf("baca status nota debit: %v", err)
	}
	if status != "DRAFT" {
		t.Fatalf("status nota debit gagal terbit harus tetap DRAFT, dapat %s", status)
	}
	if len(debitNoteJournalAmounts(t, h, noteID)) != 0 {
		t.Fatal("nota debit yang gagal terbit tidak boleh memiliki jurnal")
	}
	if after := grirNetDebitForOutlet(t, h).Sub(grirBaseline); !after.IsZero() {
		t.Fatalf("kenaikan saldo debit GR/IR tidak boleh menjadi negatif, dapat %s", after)
	}
}

// TestDebitNoteIssueMixedStockAndQCRejectedLines verifies one debit note can
// combine an active stock return (credit inventory) and a QC-rejected line
// (credit GR/IR clearing), sharing VAT input credit and AP debit.
func TestDebitNoteIssueMixedStockAndQCRejectedLines(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	ordered := decimal.NewFromInt(10)
	accepted := decimal.NewFromInt(8)
	rejected := decimal.NewFromInt(2)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-DNMIX-" + h.stamp
	grirBaseline := grirNetDebitForOutlet(t, h)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, ordered, h.fix.BaseUnitID)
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
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, ordered, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceiptWithRejection(t, orderID, accepted, rejected, batchNumber)

	var err error
	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-DNMIX-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      ordered.Mul(unitPrice),
		TaxAmount:           decimal.NewFromInt(110000),
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur penuh: %v", err)
	}

	var batchID string
	if err := h.pool.QueryRow(ctx, `SELECT batch_id::text FROM inventory.batch_stocks
		WHERE batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = $1)
		  AND outlet_id = $2`, batchNumber, h.fix.OutletID).Scan(&batchID); err != nil {
		t.Fatalf("baca batch: %v", err)
	}
	productID := h.fix.ProductID
	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		TaxAmount:      decimal.NewFromInt(22000),
		Notes:          strPtr("Campuran retur stok aktif 1 unit dan barang ditolak QC 1 unit."),
		Items: []domain.DebitNoteItemInput{
			{
				ItemType:         "PRODUCT",
				ProductID:        &productID,
				UnitID:           h.fix.BaseUnitID,
				BatchID:          &batchID,
				QuantityReturned: decimal.NewFromInt(1),
				UnitPrice:        unitPrice,
			},
			{
				ItemType:         "PRODUCT",
				ProductID:        &productID,
				UnitID:           h.fix.BaseUnitID,
				QuantityReturned: decimal.NewFromInt(1),
				UnitPrice:        unitPrice,
			},
		},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat nota debit campuran: %v", err)
	}
	if err := h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("terbitkan nota debit campuran: %v", err)
	}

	journal := debitNoteJournalAmounts(t, h, noteID)
	if !journal["2000"].Debit.Equal(decimal.RequireFromString("222000")) {
		t.Fatalf("debit AP campuran harus 222000, dapat %+v", journal["2000"])
	}
	if !journal["1101"].Credit.Equal(decimal.RequireFromString("100000")) {
		t.Fatalf("kredit persediaan untuk retur stok aktif harus 100000, dapat %+v", journal["1101"])
	}
	if !journal["2100"].Credit.Equal(decimal.RequireFromString("100000")) {
		t.Fatalf("kredit GR/IR untuk baris QC-rejected harus 100000, dapat %+v", journal["2100"])
	}
	if !journal["1300"].Credit.Equal(decimal.RequireFromString("22000")) {
		t.Fatalf("kredit PPN masukan harus 22000, dapat %+v", journal["1300"])
	}
	// 8 accepted + full bill 10 leaves 2 units of GR/IR debit; the mixed note
	// credits only the 1 rejected unit, leaving 1 unit still clearing.
	if after := grirNetDebitForOutlet(t, h).Sub(grirBaseline); !after.Equal(decimal.NewFromInt(100000)) {
		t.Fatalf("kenaikan saldo debit GR/IR setelah campuran harus 100000, dapat %s", after)
	}
}
