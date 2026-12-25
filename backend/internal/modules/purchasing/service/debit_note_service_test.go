package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func (h *purchasingHarness) cleanupDebitNote(t *testing.T, noteID string) {
	t.Helper()
	ctx := context.Background()
	deleteJournalsForSourceIDs(t, h.pool, noteID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movement_details
		WHERE stock_movement_id IN (
			SELECT id FROM inventory.stock_movements
			WHERE movement_type IN ('PURCHASE_RETURN', 'PURCHASE_RETURN_REVERSAL')
			  AND source_document_id = $1::uuid)`, noteID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements
		WHERE movement_type IN ('PURCHASE_RETURN', 'PURCHASE_RETURN_REVERSAL')
		  AND source_document_id = $1::uuid`, noteID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.debit_note_items WHERE debit_note_id = $1::uuid`, noteID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, noteID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID)
}

func TestDebitNoteIssueAndAccept(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-DN-" + h.stamp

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
		VendorInvoiceNumber: "INV-DN-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      quantity.Mul(unitPrice),
		TaxAmount:           decimal.Zero,
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur: %v", err)
	}

	var batchID, initialQuantity string
	if err := h.pool.QueryRow(ctx, `SELECT batch_id::text, initial_quantity::text
		FROM inventory.batch_stocks
		WHERE batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = $1)
		  AND outlet_id = $2`, batchNumber, h.fix.OutletID).Scan(&batchID, &initialQuantity); err != nil {
		t.Fatalf("baca batch: %v", err)
	}

	productID := h.fix.ProductID
	returned := decimal.NewFromInt(4)
	noteID, err = h.svc.CreateDebitNote(ctx, domain.DebitNoteInput{
		VendorID:       h.fix.VendorID,
		BuyerCompanyID: h.fix.CompanyID,
		OutletID:       h.fix.OutletID,
		GoodsReceiptID: &receiptID,
		VendorBillID:   &billID,
		ReturnReason:   "DAMAGED_GOODS",
		Notes:          strPtr("Retur barang rusak saat inspeksi."),
		Items: []domain.DebitNoteItemInput{{
			ItemType:         "PRODUCT",
			ProductID:        &productID,
			UnitID:           h.fix.BaseUnitID,
			BatchID:          &batchID,
			QuantityReturned: returned,
			UnitPrice:        unitPrice,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat nota debit: %v", err)
	}
	note, err := h.svc.GetDebitNote(ctx, noteID)
	if err != nil {
		t.Fatalf("ambil nota debit: %v", err)
	}
	if note.Status != "DRAFT" {
		t.Fatalf("status awal nota debit harus DRAFT, dapat %s", note.Status)
	}
	if note.TotalAmount.String() != "400000" {
		t.Fatalf("total nota debit harus 400000, dapat %s", note.TotalAmount)
	}

	var stockBeforeRaw string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
		WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&stockBeforeRaw); err != nil {
		t.Fatalf("baca saldo cabang sebelum retur: %v", err)
	}
	stockBefore, err := decimal.NewFromString(stockBeforeRaw)
	if err != nil {
		t.Fatalf("parse saldo cabang sebelum retur: %v", err)
	}

	if err := h.svc.IssueDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("terbitkan nota debit: %v", err)
	}
	var dnDebitAcc, dnCreditAcc, dnDebit, dnCredit string
	if err := h.pool.QueryRow(ctx, `SELECT da.account_code, ca.account_code, dl.debit_amount::text, cl.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN master.chart_of_accounts da ON da.id = dl.account_id
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_type = 'DEBIT_NOTE' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'DEBIT_NOTE_ISSUE'`, noteID).Scan(&dnDebitAcc, &dnCreditAcc, &dnDebit, &dnCredit); err != nil {
		t.Fatalf("baca jurnal nota debit: %v", err)
	}
	if dnDebitAcc != "2000" || dnCreditAcc != "1101" || dnDebit != "400000.0000" || dnCredit != "400000.0000" {
		t.Fatalf("jurnal nota debit salah: debit %s %s, kredit %s %s", dnDebitAcc, dnDebit, dnCreditAcc, dnCredit)
	}

	var batchQuantity, batchInitial, stockQuantity, layerQuantity, grnStatus, noteStatus string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text, initial_quantity::text
		FROM inventory.batch_stocks WHERE batch_id = $1::uuid AND outlet_id = $2`,
		batchID, h.fix.OutletID).Scan(&batchQuantity, &batchInitial); err != nil {
		t.Fatalf("baca saldo batch setelah retur: %v", err)
	}
	if batchQuantity != "0.0000" {
		t.Fatalf("saldo batch harus berkurang menjadi 0, dapat %s", batchQuantity)
	}
	if batchInitial != initialQuantity {
		t.Fatalf("initial_quantity tidak boleh berubah (%s), dapat %s", initialQuantity, batchInitial)
	}
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
		WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&stockQuantity); err != nil {
		t.Fatalf("baca saldo cabang: %v", err)
	}
	stockAfter, err := decimal.NewFromString(stockQuantity)
	if err != nil {
		t.Fatalf("parse saldo cabang: %v", err)
	}
	if !stockAfter.Equal(stockBefore.Sub(returned)) {
		t.Fatalf("saldo cabang harus berkurang %s dari %s menjadi %s, dapat %s",
			returned, stockBefore, stockBefore.Sub(returned), stockAfter)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining), 0)::text
		FROM inventory.valuation_layers WHERE batch_id = $1::uuid AND outlet_id = $2`,
		batchID, h.fix.OutletID).Scan(&layerQuantity); err != nil {
		t.Fatalf("baca lapisan valuasi: %v", err)
	}
	if layerQuantity != "0.0000" {
		t.Fatalf("lapisan valuasi harus terkonsumsi penuh, dapat %s", layerQuantity)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.goods_receipts WHERE id = $1::uuid`, receiptID).Scan(&grnStatus); err != nil {
		t.Fatalf("baca status GRN: %v", err)
	}
	if grnStatus != "RETURNED_PARTIAL" {
		t.Fatalf("status GRN harus RETURNED_PARTIAL, dapat %s", grnStatus)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&noteStatus); err != nil {
		t.Fatalf("baca status nota debit: %v", err)
	}
	if noteStatus != "ISSUED_TO_VENDOR" {
		t.Fatalf("status nota debit harus ISSUED_TO_VENDOR, dapat %s", noteStatus)
	}

	var movementCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_movements
		WHERE movement_type = 'PURCHASE_RETURN' AND source_document_type = 'DEBIT_NOTE'
		  AND source_document_id = $1::uuid`, noteID).Scan(&movementCount); err != nil {
		t.Fatalf("hitung mutasi retur: %v", err)
	}
	if movementCount != 1 {
		t.Fatalf("harus ada 1 mutasi PURCHASE_RETURN, dapat %d", movementCount)
	}

	var auditCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM purchasing.purchasing_audit_logs
		WHERE entity_type = 'DEBIT_NOTE' AND entity_id = $1::uuid
		  AND new_values->>'document_number' = $2
		  AND new_values->>'batch_number' = $3`, noteID, note.DebitNoteNumber, batchNumber).Scan(&auditCount); err != nil {
		t.Fatalf("baca audit nota debit: %v", err)
	}
	if auditCount == 0 {
		t.Fatal("audit nota debit wajib memuat nomor dokumen dan nomor batch")
	}

	if err := h.svc.AcceptDebitNote(ctx, noteID, h.fix.UserID); err != nil {
		t.Fatalf("setujui nota debit: %v", err)
	}
	var billCredited, billPayment statusPair
	if err := h.pool.QueryRow(ctx, `SELECT credited_amount::text, payment_status FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID).
		Scan(&billCredited.value, &billPayment.value); err != nil {
		t.Fatalf("baca faktur setelah persetujuan retur: %v", err)
	}
	if billCredited.value != "400000.0000" {
		t.Fatalf("credited_amount faktur harus 400000, dapat %s", billCredited.value)
	}
	if billPayment.value != "PAID" {
		t.Fatalf("status bayar faktur harus PAID saat utang nol, dapat %s", billPayment.value)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.debit_notes WHERE id = $1::uuid`, noteID).Scan(&noteStatus); err != nil {
		t.Fatalf("baca status nota debit akhir: %v", err)
	}
	if noteStatus != "ACCEPTED_BY_VENDOR" {
		t.Fatalf("status nota debit akhir harus ACCEPTED_BY_VENDOR, dapat %s", noteStatus)
	}
}

type statusPair struct {
	value string
}
