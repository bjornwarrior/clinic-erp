package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func cleanupBillPaymentArtifacts(t *testing.T, h *purchasingHarness, billID string) {
	t.Helper()
	ctx := context.Background()
	rows, err := h.pool.Query(ctx, `SELECT id::text FROM accounting.journal_entries
		WHERE source_document_type = 'VENDOR_BILL_PAYMENT'
		  AND source_document_id IN (SELECT id FROM purchasing.vendor_bill_payments WHERE vendor_bill_id = $1::uuid)`,
		billID)
	var ids []string
	if err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
	}
	if len(ids) > 0 {
		_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id = ANY($1::uuid[])`, ids)
		_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.accounting_audit_logs WHERE entity_type = 'JOURNAL_ENTRY' AND entity_id = ANY($1::text[])`, ids)
		_, _ = h.pool.Exec(ctx, `UPDATE accounting.journal_entries SET reversal_of_entry_id = NULL WHERE reversal_of_entry_id = ANY($1::uuid[])`, ids)
		_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.journal_entries WHERE id = ANY($1::uuid[])`, ids)
	}
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_bill_payments WHERE vendor_bill_id = $1::uuid`, billID)
	h.cleanupBill(t, billID)
}

func (h *purchasingHarness) createBillForPayment(t *testing.T, unitPrice decimal.Decimal) string {
	t.Helper()
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	batchNumber := "TST-PAY-" + h.stamp
	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		cleanupBillPaymentArtifacts(t, h, billID)
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batchNumber)
	billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-PAY-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      quantity.Mul(unitPrice),
		TaxAmount:           decimal.Zero,
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat faktur pembayaran: %v", err)
	}
	return billID
}

func paymentMethodIDByCode(t *testing.T, h *purchasingHarness, code string) int {
	t.Helper()
	var id int
	if err := h.pool.QueryRow(context.Background(), `SELECT id FROM master.payment_methods WHERE code = $1`, code).Scan(&id); err != nil {
		t.Fatalf("cari metode pembayaran %s: %v", code, err)
	}
	return id
}

func TestVendorBillPaymentPartialFullAndVoid(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	unitPrice := decimal.NewFromInt(100000)
	billID := h.createBillForPayment(t, unitPrice)
	total := decimal.NewFromInt(400000)
	cashID := paymentMethodIDByCode(t, h, "CASH")
	methodBank := paymentMethodIDByCode(t, h, "BANK_TRANSFER")
	var bankID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.banks WHERE bank_code = 'BCA'`).Scan(&bankID); err != nil {
		t.Fatalf("cari bank: %v", err)
	}

	first, err := h.svc.CreateVendorBillPayment(ctx, billID, domain.VendorBillPaymentInput{
		PaymentDate:     time.Now().Format("2006-01-02"),
		Amount:          decimal.NewFromInt(150000),
		PaymentMethodID: cashID,
		ReferenceNumber: "REF-PARTIAL-" + h.stamp,
		Notes:           "Pembayaran tahap pertama",
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat pembayaran parsial: %v", err)
	}
	if first.Status != "POSTED" || !first.Amount.Equal(decimal.NewFromInt(150000)) {
		t.Fatalf("pembayaran parsial tidak sesuai: %+v", first)
	}
	if len(first.PaymentNumber) < 10 || first.PaymentNumber[:3] != "BP-" {
		t.Fatalf("nomor pembayaran harus BP-YYYYMM-XXXX, dapat %s", first.PaymentNumber)
	}
	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah parsial: %v", err)
	}
	if bill.PaymentStatus != "PARTIALLY_PAID" || !bill.PaidAmount.Equal(decimal.NewFromInt(150000)) ||
		!bill.RemainingAmount.Equal(decimal.NewFromInt(250000)) {
		t.Fatalf("faktur parsial tidak sinkron: status=%s paid=%s remaining=%s",
			bill.PaymentStatus, bill.PaidAmount, bill.RemainingAmount)
	}
	// CASH maps to Kas Operasional (1000); AP maps to 2000.
	var debitAcc, creditAcc string
	if err := h.pool.QueryRow(ctx, `SELECT da.account_code, ca.account_code
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN master.chart_of_accounts da ON da.id = dl.account_id
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_id = $1::uuid AND je.event_type = 'VENDOR_BILL_PAYMENT'`, first.ID).Scan(&debitAcc, &creditAcc); err != nil {
		t.Fatalf("baca jurnal pembayaran: %v", err)
	}
	if debitAcc != "2000" || creditAcc != "1000" {
		t.Fatalf("akun jurnal pembayaran harus debit 2000 dan kredit 1000, dapat %s/%s", debitAcc, creditAcc)
	}

	// Overpayment must be rejected without side effects.
	if _, err := h.svc.CreateVendorBillPayment(ctx, billID, domain.VendorBillPaymentInput{
		PaymentDate:     time.Now().Format("2006-01-02"),
		Amount:          decimal.NewFromInt(300000),
		PaymentMethodID: cashID,
	}, h.fix.UserID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("kelebihan pembayaran harus ErrInvalidInput, dapat %v", err)
	}

	second, err := h.svc.CreateVendorBillPayment(ctx, billID, domain.VendorBillPaymentInput{
		PaymentDate:     time.Now().Format("2006-01-02"),
		Amount:          decimal.NewFromInt(250000),
		PaymentMethodID: methodBank,
		BankID:          &bankID,
		ReferenceNumber: "REF-FULL-" + h.stamp,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat pembayaran penuh: %v", err)
	}
	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah lunas: %v", err)
	}
	if bill.PaymentStatus != "PAID" || !bill.PaidAmount.Equal(total) || !bill.RemainingAmount.IsZero() {
		t.Fatalf("faktur harus PAID penuh, dapat status=%s paid=%s remaining=%s",
			bill.PaymentStatus, bill.PaidAmount, bill.RemainingAmount)
	}
	// BANK_TRANSFER has no specific mapping, so it falls back to Bank Operasional (1001).
	if err := h.pool.QueryRow(ctx, `SELECT ca.account_code
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_id = $1::uuid`, second.ID).Scan(&creditAcc); err != nil {
		t.Fatalf("baca akun bank jurnal: %v", err)
	}
	if creditAcc != "1001" {
		t.Fatalf("kredit bank harus 1001, dapat %s", creditAcc)
	}

	// Payment history lists both payments newest first.
	payments, err := h.svc.ListVendorBillPayments(ctx, billID)
	if err != nil {
		t.Fatalf("daftar riwayat pembayaran: %v", err)
	}
	if len(payments) != 2 {
		t.Fatalf("riwayat harus berisi 2 pembayaran, dapat %d", len(payments))
	}

	// Void the full payment -> bill falls back to PARTIALLY_PAID and reversal journal exists.
	voided, err := h.svc.VoidVendorBillPayment(ctx, billID, second.ID, domain.VoidBillPaymentInput{VoidReason: "Salah transfer bank"}, h.fix.UserID)
	if err != nil {
		t.Fatalf("void pembayaran: %v", err)
	}
	if voided.Status != "VOIDED" || voided.VoidReason == nil || *voided.VoidReason != "Salah transfer bank" {
		t.Fatalf("pembayaran tidak ter-void dengan benar: %+v", voided)
	}
	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah void: %v", err)
	}
	if bill.PaymentStatus != "PARTIALLY_PAID" || !bill.PaidAmount.Equal(decimal.NewFromInt(150000)) {
		t.Fatalf("void harus mengembalikan sisa utang, dapat status=%s paid=%s", bill.PaymentStatus, bill.PaidAmount)
	}
	var reversalCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE reversal_of_entry_id = (SELECT id FROM accounting.journal_entries WHERE source_document_id = $1::uuid AND event_type = 'VENDOR_BILL_PAYMENT')`,
		second.ID).Scan(&reversalCount); err != nil {
		t.Fatalf("hitung jurnal pembalik: %v", err)
	}
	if reversalCount != 1 {
		t.Fatalf("harus ada 1 jurnal pembalik, dapat %d", reversalCount)
	}
	if _, err := h.svc.VoidVendorBillPayment(ctx, billID, second.ID, domain.VoidBillPaymentInput{VoidReason: "Coba lagi"}, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("void ganda harus ErrInvalidState, dapat %v", err)
	}
	if _, err := h.svc.VoidVendorBillPayment(ctx, billID, first.ID, domain.VoidBillPaymentInput{}, h.fix.UserID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("void tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}
	// Void remaining payment -> UNPAID.
	if _, err := h.svc.VoidVendorBillPayment(ctx, billID, first.ID, domain.VoidBillPaymentInput{Reason: "Batal tunai"}, h.fix.UserID); err != nil {
		t.Fatalf("void pembayaran pertama: %v", err)
	}
	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah semua void: %v", err)
	}
	if bill.PaymentStatus != "UNPAID" || !bill.PaidAmount.IsZero() || !bill.RemainingAmount.Equal(total) {
		t.Fatalf("semua void harus mengembalikan UNPAID, dapat status=%s paid=%s", bill.PaymentStatus, bill.PaidAmount)
	}
}

func TestVendorBillPaymentRollsBackOnAccountingFailure(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	billID := h.createBillForPayment(t, decimal.NewFromInt(100000))
	cashID := paymentMethodIDByCode(t, h, "CASH")
	// Force a posting failure via a closed accounting period for next month.
	closedDate := time.Now().AddDate(0, 1, 0)
	closedYear := closedDate.Year()
	closedMonth := int(closedDate.Month())
	var yearID int
	if err := h.pool.QueryRow(ctx, `INSERT INTO accounting.fiscal_years
		(company_id, year_number, start_date, end_date, status)
		VALUES ($1, $2, make_date($2,1,1), make_date($2,12,31), 'OPEN')
		ON CONFLICT (company_id, year_number) DO UPDATE SET updated_at = NOW()
		RETURNING id`, h.fix.CompanyID, closedYear).Scan(&yearID); err != nil {
		t.Fatalf("siapkan tahun buku uji: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO accounting.accounting_periods
		(fiscal_year_id, company_id, period_month, start_date, end_date, status)
		VALUES ($1, $2, $3, make_date($4,$3,1), (make_date($4,$3,1) + INTERVAL '1 month - 1 day')::date, 'HARD_CLOSED')
		ON CONFLICT (fiscal_year_id, period_month) DO UPDATE SET status = 'HARD_CLOSED'`,
		yearID, h.fix.CompanyID, closedMonth, closedYear); err != nil {
		t.Fatalf("tutup periode uji: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `UPDATE accounting.accounting_periods SET status = 'OPEN'
			WHERE company_id = $1 AND period_month = $2
			  AND fiscal_year_id IN (SELECT id FROM accounting.fiscal_years WHERE year_number = $3)`,
			h.fix.CompanyID, closedMonth, closedYear)
	})
	_, err := h.svc.CreateVendorBillPayment(ctx, billID, domain.VendorBillPaymentInput{
		PaymentDate:     closedDate.Format("2006-01-02"),
		Amount:          decimal.NewFromInt(50000),
		PaymentMethodID: cashID,
		ReferenceNumber: uuid.NewString(),
	}, h.fix.UserID)
	if err == nil {
		t.Fatal("pembayaran pada periode tertutup harus gagal")
	}
	if !errors.Is(err, ErrInvalidState) {
		t.Fatalf("kegagalan jurnal harus dipetakan ke ErrInvalidState, dapat %v", err)
	}
	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur: %v", err)
	}
	if bill.PaymentStatus != "UNPAID" || !bill.PaidAmount.IsZero() {
		t.Fatalf("rollback harus menjaga faktur UNPAID paid=0, dapat %s %s", bill.PaymentStatus, bill.PaidAmount)
	}
	payments, err := h.svc.ListVendorBillPayments(ctx, billID)
	if err != nil {
		t.Fatalf("daftar pembayaran: %v", err)
	}
	if len(payments) != 0 {
		t.Fatalf("tidak boleh ada pembayaran tersimpan setelah rollback, dapat %d", len(payments))
	}
}
