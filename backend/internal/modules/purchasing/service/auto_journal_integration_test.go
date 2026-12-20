package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func deleteJournalsForSourceIDs(t *testing.T, pool *pgxpool.Pool, sourceIDs ...string) {
	t.Helper()
	ctx := context.Background()
	ids := make([]string, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		id = strings.TrimSpace(id)
		if id != "" && id != "00000000-0000-0000-0000-000000000000" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	rows, err := pool.Query(ctx, `
		SELECT id::text FROM accounting.journal_entries
		WHERE source_document_id = ANY($1::uuid[])
		   OR reversal_of_entry_id IN (SELECT id FROM accounting.journal_entries WHERE source_document_id = ANY($1::uuid[]))`, ids)
	if err != nil {
		return
	}
	journalIDs := make([]string, 0)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			journalIDs = append(journalIDs, id)
		}
	}
	rows.Close()
	if len(journalIDs) == 0 {
		return
	}
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id = ANY($1::uuid[])`, journalIDs)
	_, _ = pool.Exec(ctx, `UPDATE accounting.journal_entries SET reversal_of_entry_id = NULL WHERE reversal_of_entry_id = ANY($1::uuid[])`, journalIDs)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.accounting_audit_logs WHERE entity_type = 'JOURNAL_ENTRY' AND entity_id = ANY($1::text[])`, journalIDs)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entries WHERE id = ANY($1::uuid[])`, journalIDs)
}

// TestPurchasingAutoJournalGRNAndVendorBill proves the GRN and vendor bill
// write paths post balanced journals atomically inside their domain
// transactions and roll back completely when the posting period is closed.
func TestPurchasingAutoJournalGRNAndVendorBill(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-AJ-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		deleteJournalsForSourceIDs(t, h.pool, billID, receiptID)
		h.cleanupBill(t, billID)
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batchNumber)

	var grDebitAcc, grCreditAcc, grDebit, grCredit string
	if err := h.pool.QueryRow(ctx, `SELECT da.account_code, ca.account_code, dl.debit_amount::text, cl.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN master.chart_of_accounts da ON da.id = dl.account_id
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_type = 'GOODS_RECEIPT' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'GRN_POST'`, receiptID).Scan(&grDebitAcc, &grCreditAcc, &grDebit, &grCredit); err != nil {
		t.Fatalf("baca jurnal GRN: %v", err)
	}
	if grDebitAcc != "1101" || grCreditAcc != "2100" || grDebit != "400000.0000" || grCredit != "400000.0000" {
		t.Fatalf("jurnal GRN salah: debit %s %s, kredit %s %s", grDebitAcc, grDebit, grCreditAcc, grCredit)
	}

	var err error
	billID, err = h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-AJ-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      decimal.NewFromInt(400000),
		TaxAmount:           decimal.NewFromInt(44000),
		ShippingFeeAmount:   decimal.NewFromInt(10000),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur uji jurnal: %v", err)
	}
	rows, err := h.pool.Query(ctx, `SELECT coa.account_code, l.debit_amount::text, l.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'VENDOR_BILL' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'VENDOR_BILL_POST'
		ORDER BY coa.account_code`, billID)
	if err != nil {
		t.Fatalf("baca jurnal faktur: %v", err)
	}
	got := map[string][2]string{}
	for rows.Next() {
		var acc, debit, credit string
		if err := rows.Scan(&acc, &debit, &credit); err != nil {
			t.Fatalf("scan jurnal faktur: %v", err)
		}
		got[acc] = [2]string{debit, credit}
	}
	rows.Close()
	if got["2100"] != [2]string{"400000.0000", "0.0000"} ||
		got["5400"] != [2]string{"10000.0000", "0.0000"} ||
		got["1300"] != [2]string{"44000.0000", "0.0000"} ||
		got["2000"] != [2]string{"0.0000", "454000.0000"} {
		t.Fatalf("jurnal faktur tidak sesuai: %+v", got)
	}

	// A closed posting period must abort the whole bill transaction.
	if _, err := h.pool.Exec(ctx, `UPDATE accounting.accounting_periods
		SET status = 'HARD_CLOSED', closed_at = NOW(), closed_by_user_id = $2::uuid
		WHERE company_id = $1 AND CURRENT_DATE BETWEEN start_date AND end_date`, h.fix.CompanyID, h.fix.UserID); err != nil {
		t.Fatalf("tutup periode uji: %v", err)
	}
	defer func() {
		_, _ = h.pool.Exec(context.Background(), `UPDATE accounting.accounting_periods
			SET status = 'OPEN', closed_at = NULL, closed_by_user_id = NULL
			WHERE company_id = $1 AND CURRENT_DATE BETWEEN start_date AND end_date`, h.fix.CompanyID)
	}()
	if _, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-CLOSED-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      decimal.NewFromInt(400000),
	}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("faktur periode tertutup harus ErrInvalidState, dapat %v", err)
	}
	var count int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM purchasing.vendor_bills WHERE vendor_invoice_number = $1`,
		"INV-CLOSED-"+h.stamp).Scan(&count); err != nil {
		t.Fatalf("verifikasi rollback faktur: %v", err)
	}
	if count != 0 {
		t.Fatalf("faktur yang gagal dijurnal tidak boleh tersimpan, dapat %d", count)
	}
}
