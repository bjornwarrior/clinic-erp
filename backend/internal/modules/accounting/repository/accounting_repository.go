package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/accounting/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var (
	ErrNotFound        = errors.New("data akuntansi tidak ditemukan")
	ErrMappingNotFound = errors.New("pemetaan akun akuntansi tidak ditemukan")
	ErrPeriodClosed    = errors.New("periode akuntansi tidak terbuka")
	ErrUnbalanced      = errors.New("jurnal tidak seimbang")
	ErrAlreadyReversed = errors.New("jurnal sudah dibalik sebelumnya")
	ErrInvalidState    = errors.New("status jurnal tidak mengizinkan aksi ini")
	ErrInvalidInput    = errors.New("data akuntansi tidak valid")
)

type DBTX = dbtx.DBTX

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() DBTX { return r.db }

func parseDecimal(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return d
}

// ResolveAccount picks one winning posting account using weighted specificity:
// company override (highest weight) > item_type > device_type > payment method >
// payment gateway > bank > tax rate, with global fallback (all NULL scopes).
func (r *Repository) ResolveAccount(ctx context.Context, exec DBTX, f domain.MappingFilter) (int, error) {
	if strings.TrimSpace(f.MappingKey) == "" {
		return 0, fmt.Errorf("%w: mapping key wajib diisi", ErrInvalidInput)
	}
	var accountID int
	err := exec.QueryRow(ctx, `
		SELECT am.account_id
		FROM accounting.account_mappings am
		JOIN master.chart_of_accounts coa ON coa.id = am.account_id
		WHERE am.mapping_key = $1
		  AND am.is_active = TRUE
		  AND coa.is_posting = TRUE
		  AND coa.is_active = TRUE
		  AND (am.company_id IS NULL OR am.company_id = $2)
		  AND (am.item_type IS NULL OR am.item_type = $3)
		  AND (am.device_type IS NULL OR am.device_type = $4)
		  AND (am.payment_method_id IS NULL OR am.payment_method_id = $5)
		  AND (am.payment_gateway_id IS NULL OR am.payment_gateway_id = $6)
		  AND (am.bank_id IS NULL OR am.bank_id = $7)
		  AND (am.tax_rate_id IS NULL OR am.tax_rate_id = $8)
		ORDER BY
		  (am.company_id IS NOT NULL)::int DESC,
		  (am.item_type IS NOT NULL)::int DESC,
		  (am.device_type IS NOT NULL)::int DESC,
		  (am.payment_method_id IS NOT NULL)::int DESC,
		  (am.payment_gateway_id IS NOT NULL)::int DESC,
		  (am.bank_id IS NOT NULL)::int DESC,
		  (am.tax_rate_id IS NOT NULL)::int DESC,
		  am.id ASC
		LIMIT 1`,
		f.MappingKey, f.CompanyID, nullableText(f.ItemType), nullableText(f.DeviceType),
		f.PaymentMethodID, f.PaymentGatewayID, f.BankID, f.TaxRateID,
	).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: %s", ErrMappingNotFound, f.MappingKey)
	}
	if err != nil {
		return 0, fmt.Errorf("resolusi akun %s: %w", f.MappingKey, err)
	}
	return accountID, nil
}

func nullableText(v string) *string {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (r *Repository) ValidatePostingAccount(ctx context.Context, exec DBTX, accountID int) error {
	var ok bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM master.chart_of_accounts
		WHERE id = $1 AND is_active = TRUE AND is_posting = TRUE
	)`, accountID).Scan(&ok); err != nil {
		return fmt.Errorf("validasi akun posting: %w", err)
	}
	if !ok {
		return fmt.Errorf("%w: akun %d bukan akun posting aktif", ErrMappingNotFound, accountID)
	}
	return nil
}

func (r *Repository) FindOpenPeriod(ctx context.Context, exec DBTX, companyID int, postingDate string) (int, error) {
	var periodID int
	err := exec.QueryRow(ctx, `
		SELECT ap.id
		FROM accounting.accounting_periods ap
		JOIN accounting.fiscal_years fy ON fy.id = ap.fiscal_year_id
		WHERE ap.company_id = $1
		  AND $2::date BETWEEN ap.start_date AND ap.end_date
		  AND ap.status = 'OPEN'
		  AND fy.status = 'OPEN'
		ORDER BY ap.id ASC
		LIMIT 1`, companyID, postingDate).Scan(&periodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: tidak ada periode OPEN untuk tanggal %s", ErrPeriodClosed, postingDate)
	}
	if err != nil {
		return 0, fmt.Errorf("cari periode akuntansi: %w", err)
	}
	return periodID, nil
}

func (r *Repository) NextJournalNumber(ctx context.Context, exec DBTX, companyID int, postingDate string) (string, error) {
	parsed, err := time.Parse("2006-01-02", postingDate)
	if err != nil {
		return "", fmt.Errorf("%w: tanggal posting tidak valid", ErrInvalidInput)
	}
	prefix := "JE-" + parsed.Format("200601") + "-"
	// Serialize number allocation per company/prefix inside the transaction.
	if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("accounting-je-%d-%s", companyID, prefix)); err != nil {
		return "", fmt.Errorf("kunci nomor jurnal: %w", err)
	}
	var maxSuffix int
	if err := exec.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(journal_number FROM '([0-9]+)$')::int), 0)
		FROM accounting.journal_entries
		WHERE company_id = $1 AND journal_number LIKE $2`, companyID, prefix+"%").Scan(&maxSuffix); err != nil {
		return "", fmt.Errorf("generate nomor jurnal: %w", err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxSuffix+1), nil
}

// FindExistingSourceEntry implements event idempotency for automated journals.
func (r *Repository) FindExistingSourceEntry(ctx context.Context, exec DBTX, input domain.PostJournalInput) (*domain.JournalEntry, error) {
	if input.SourceDocumentID == nil || strings.TrimSpace(*input.SourceDocumentID) == "" {
		return nil, ErrNotFound
	}
	docType := ""
	if input.SourceDocumentType != nil {
		docType = *input.SourceDocumentType
	}
	var id string
	err := exec.QueryRow(ctx, `
		SELECT id::text
		FROM accounting.journal_entries
		WHERE company_id = $1
		  AND source_module = $2
		  AND COALESCE(source_document_type, '') = $3
		  AND source_document_id = $4::uuid
		  AND event_type = $5
		  AND entry_type <> 'REVERSAL'
		LIMIT 1`, input.CompanyID, input.SourceModule, docType, *input.SourceDocumentID, input.EventType).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("cek idempotensi jurnal: %w", err)
	}
	return r.GetEntry(ctx, exec, id)
}

type InsertEntryParams struct {
	CompanyID            int
	PeriodID             int
	JournalNumber        string
	TransactionDate      string
	PostingDate          string
	EntryType            string
	ReversalOfEntryID    *string
	ReversalReason       *string
	SourceModule         string
	SourceDocumentType   *string
	SourceDocumentID     *string
	SourceDocumentNumber *string
	EventType            string
	CurrencyCode         string
	ExchangeRate         decimal.Decimal
	TotalDebit           decimal.Decimal
	TotalCredit          decimal.Decimal
	Description          string
	CreatedByUserID      string
}

func (r *Repository) InsertDraftEntry(ctx context.Context, exec DBTX, p InsertEntryParams) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO accounting.journal_entries
			(company_id, period_id, journal_number, transaction_date, posting_date,
			 entry_type, status, reversal_of_entry_id, reversal_reason,
			 source_module, source_document_type, source_document_id, source_document_number,
			 event_type, currency_code, exchange_rate, total_debit_amount, total_credit_amount,
			 description, created_by_user_id)
		VALUES ($1, $2, $3, $4::date, $5::date,
		        $6, 'DRAFT', NULLIF($7, '')::uuid, $8,
		        $9, $10, NULLIF($11, '')::uuid, $12,
		        $13, $14, $15, 0, 0,
		        $16, $17::uuid)
		RETURNING id::text`,
		p.CompanyID, p.PeriodID, p.JournalNumber, p.TransactionDate, p.PostingDate,
		p.EntryType, p.ReversalOfEntryID, p.ReversalReason,
		p.SourceModule, p.SourceDocumentType, p.SourceDocumentID, p.SourceDocumentNumber,
		p.EventType, p.CurrencyCode, p.ExchangeRate,
		p.Description, p.CreatedByUserID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("simpan header jurnal draft: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertLine(ctx context.Context, exec DBTX, entryID string, lineNumber int, line domain.JournalLineInput, accountID int) error {
	_, err := exec.Exec(ctx, `
		INSERT INTO accounting.journal_entry_lines
			(journal_entry_id, line_number, account_id, outlet_id, debit_amount, credit_amount,
			 vendor_id, device_id, customer_account_id, payment_method_id, payment_gateway_id,
			 bank_id, tax_rate_id, reference_item_type, memo)
		VALUES ($1::uuid, $2, $3, $4, $5, $6,
		        $7, $8, NULLIF($9, '')::uuid, $10, $11,
		        $12, $13, $14, $15)`,
		entryID, lineNumber, accountID, line.OutletID, line.DebitAmount, line.CreditAmount,
		line.VendorID, line.DeviceID, line.CustomerAccountID, line.PaymentMethodID, line.PaymentGatewayID,
		line.BankID, line.TaxRateID, line.ReferenceItemType, line.Memo)
	if err != nil {
		return fmt.Errorf("simpan baris jurnal: %w", err)
	}
	return nil
}

func (r *Repository) MarkPosted(ctx context.Context, exec DBTX, entryID string, totalDebit, totalCredit decimal.Decimal, actorID string) error {
	tag, err := exec.Exec(ctx, `
		UPDATE accounting.journal_entries
		SET status = 'POSTED',
		    total_debit_amount = $2,
		    total_credit_amount = $3,
		    posted_at = CURRENT_TIMESTAMP,
		    posted_by_user_id = $4::uuid,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::uuid AND status = 'DRAFT'`, entryID, totalDebit, totalCredit, actorID)
	if err != nil {
		return fmt.Errorf("posting jurnal: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) LockEntry(ctx context.Context, exec DBTX, id string) (*domain.JournalEntry, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounting.journal_entries WHERE id = $1::uuid)`, id).Scan(&exists); err != nil {
		return nil, fmt.Errorf("kunci jurnal: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}
	// Lock the row in the caller's transaction before reading header/lines.
	if _, err := exec.Exec(ctx, `SELECT id FROM accounting.journal_entries WHERE id = $1::uuid FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("kunci jurnal: %w", err)
	}
	return r.GetEntry(ctx, exec, id)
}

func (r *Repository) FindReversal(ctx context.Context, exec DBTX, originalID string) (*domain.JournalEntry, error) {
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM accounting.journal_entries WHERE reversal_of_entry_id = $1::uuid LIMIT 1`, originalID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("cari jurnal pembalik: %w", err)
	}
	return r.GetEntry(ctx, exec, id)
}

func (r *Repository) MarkReversed(ctx context.Context, exec DBTX, originalID string) error {
	tag, err := exec.Exec(ctx, `
		UPDATE accounting.journal_entries
		SET is_reversed = TRUE, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::uuid AND status = 'POSTED' AND is_reversed = FALSE`, originalID)
	if err != nil {
		return fmt.Errorf("tandai jurnal dibalik: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAlreadyReversed
	}
	return nil
}

func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, companyID int, entityType, entityID, documentNumber, action, actorID string, oldValues, newValues any, notes *string) error {
	oldJSON, err := jsonOrNull(oldValues)
	if err != nil {
		return err
	}
	newJSON, err := jsonOrNull(newValues)
	if err != nil {
		return err
	}
	_, err = exec.Exec(ctx, `
		INSERT INTO accounting.accounting_audit_logs
			(company_id, entity_type, entity_id, document_number, action, actor_user_id, old_values, new_values, notes)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8, $9)`,
		companyID, entityType, entityID, documentNumber, action, actorID, oldJSON, newJSON, notes)
	if err != nil {
		return fmt.Errorf("simpan audit akuntansi: %w", err)
	}
	return nil
}

func jsonOrNull(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("serialisasi audit akuntansi: %w", err)
	}
	return raw, nil
}

const entrySelect = `
SELECT je.id::text, je.company_id, c.name, je.period_id, je.journal_number,
       je.transaction_date::text, je.posting_date::text, je.entry_type, je.status, je.is_reversed,
       je.reversal_of_entry_id::text, je.reversal_reason, je.source_module,
       je.source_document_type, je.source_document_id::text, je.source_document_number,
       je.event_type, je.currency_code, je.exchange_rate::text, je.total_debit_amount::text,
       je.total_credit_amount::text, je.description, je.posted_at, je.posted_by_user_id::text,
       je.created_by_user_id::text, je.created_at
FROM accounting.journal_entries je
JOIN master.companies c ON c.id = je.company_id`

func scanEntry(row pgx.Row) (*domain.JournalEntry, error) {
	e := &domain.JournalEntry{}
	var exchangeRate, totalDebit, totalCredit string
	err := row.Scan(
		&e.ID, &e.CompanyID, &e.CompanyName, &e.PeriodID, &e.JournalNumber,
		&e.TransactionDate, &e.PostingDate, &e.EntryType, &e.Status, &e.IsReversed,
		&e.ReversalOfEntryID, &e.ReversalReason, &e.SourceModule,
		&e.SourceDocumentType, &e.SourceDocumentID, &e.SourceDocumentNumber,
		&e.EventType, &e.CurrencyCode, &exchangeRate, &totalDebit,
		&totalCredit, &e.Description, &e.PostedAt, &e.PostedByUserID,
		&e.CreatedByUserID, &e.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	e.ExchangeRate = parseDecimal(exchangeRate)
	e.TotalDebitAmount = parseDecimal(totalDebit)
	e.TotalCreditAmount = parseDecimal(totalCredit)
	e.Lines = []domain.JournalLine{}
	return e, nil
}

func (r *Repository) GetEntry(ctx context.Context, exec DBTX, id string) (*domain.JournalEntry, error) {
	entry, err := scanEntry(exec.QueryRow(ctx, entrySelect+` WHERE je.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil jurnal: %w", err)
	}
	lines, err := r.entryLines(ctx, exec, entry.ID)
	if err != nil {
		return nil, err
	}
	entry.Lines = lines
	return entry, nil
}

func (r *Repository) entryLines(ctx context.Context, exec DBTX, entryID string) ([]domain.JournalLine, error) {
	rows, err := exec.Query(ctx, `
		SELECT jel.id::text, jel.line_number, jel.account_id, coa.account_code, coa.account_name,
		       coa.account_type, coa.normal_balance, jel.outlet_id, o.name,
		       jel.debit_amount::text, jel.credit_amount::text,
		       jel.vendor_id, v.name, jel.device_id, d.device_name,
		       jel.payment_method_id, pm.name, jel.payment_gateway_id, pg.name,
		       jel.bank_id, b.name, jel.tax_rate_id, tr.tax_code,
		       jel.reference_item_type, jel.memo
		FROM accounting.journal_entry_lines jel
		JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
		LEFT JOIN master.outlets o ON o.id = jel.outlet_id
		LEFT JOIN master.vendors v ON v.id = jel.vendor_id
		LEFT JOIN master.devices d ON d.id = jel.device_id
		LEFT JOIN master.payment_methods pm ON pm.id = jel.payment_method_id
		LEFT JOIN master.payment_gateways pg ON pg.id = jel.payment_gateway_id
		LEFT JOIN master.banks b ON b.id = jel.bank_id
		LEFT JOIN master.tax_rates tr ON tr.id = jel.tax_rate_id
		WHERE jel.journal_entry_id = $1::uuid
		ORDER BY jel.line_number ASC`, entryID)
	if err != nil {
		return nil, fmt.Errorf("ambil baris jurnal: %w", err)
	}
	defer rows.Close()
	out := []domain.JournalLine{}
	for rows.Next() {
		var ln domain.JournalLine
		var debit, credit string
		if err := rows.Scan(&ln.ID, &ln.LineNumber, &ln.AccountID, &ln.AccountCode, &ln.AccountName,
			&ln.AccountType, &ln.NormalBalance, &ln.OutletID, &ln.OutletName,
			&debit, &credit,
			&ln.VendorID, &ln.VendorName, &ln.DeviceID, &ln.DeviceName,
			&ln.PaymentMethodID, &ln.PaymentMethodName, &ln.PaymentGatewayID, &ln.PaymentGatewayName,
			&ln.BankID, &ln.BankName, &ln.TaxRateID, &ln.TaxRateCode,
			&ln.ReferenceItemType, &ln.Memo); err != nil {
			return nil, fmt.Errorf("scan baris jurnal: %w", err)
		}
		ln.DebitAmount = parseDecimal(debit)
		ln.CreditAmount = parseDecimal(credit)
		out = append(out, ln)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterasi baris jurnal: %w", rows.Err())
	}
	return out, nil
}

// ListEntriesBySource returns all journals connected to a reference document,
// including payment journals / debit notes linked to a vendor bill.
func (r *Repository) ListEntriesBySource(ctx context.Context, exec DBTX, f domain.JournalSourceFilter) ([]domain.JournalEntry, error) {
	rows, err := exec.Query(ctx, entrySelect+`
		WHERE (je.source_document_type = $1 AND je.source_document_id = $2::uuid)
		   OR ($1 = 'VENDOR_BILL' AND je.source_document_type = 'VENDOR_BILL_PAYMENT'
		       AND je.source_document_id IN (
		           SELECT id FROM purchasing.vendor_bill_payments WHERE vendor_bill_id = $2::uuid))
		   OR ($1 = 'VENDOR_BILL' AND je.source_document_type = 'DEBIT_NOTE'
		       AND je.source_document_id IN (
		           SELECT id FROM purchasing.debit_notes WHERE vendor_bill_id = $2::uuid))
		ORDER BY je.posting_date ASC, je.created_at ASC, je.journal_number ASC`,
		f.SourceDocumentType, f.SourceDocumentID)
	if err != nil {
		return nil, fmt.Errorf("daftar jurnal referensi: %w", err)
	}
	defer rows.Close()
	entries := []domain.JournalEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("scan jurnal referensi: %w", err)
		}
		entries = append(entries, *e)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterasi jurnal referensi: %w", rows.Err())
	}
	for i := range entries {
		lines, err := r.entryLines(ctx, exec, entries[i].ID)
		if err != nil {
			return nil, err
		}
		entries[i].Lines = lines
	}
	return entries, nil
}

// ListSummariesForDocuments returns compact journal summaries for the given
// reference document ids across all document types (used by lineage).
func (r *Repository) ListSummariesForDocuments(ctx context.Context, exec DBTX, documentIDs []string) ([]domain.SourceLineSummary, error) {
	if len(documentIDs) == 0 {
		return []domain.SourceLineSummary{}, nil
	}
	rows, err := exec.Query(ctx, `
		SELECT je.id::text, je.journal_number, je.entry_type, je.event_type, je.source_module,
		       je.source_document_type, je.source_document_id::text, je.source_document_number,
		       COALESCE(vbp.vendor_bill_id, dn.vendor_bill_id, je.source_document_id)::text,
		       je.total_debit_amount::text, je.is_reversed, je.status, je.posting_date::text
		FROM accounting.journal_entries je
		LEFT JOIN purchasing.vendor_bill_payments vbp
		       ON je.source_document_type = 'VENDOR_BILL_PAYMENT' AND vbp.id = je.source_document_id
		LEFT JOIN purchasing.debit_notes dn
		       ON je.source_document_type = 'DEBIT_NOTE' AND dn.id = je.source_document_id
		WHERE je.source_document_id = ANY($1::uuid[])
		   OR vbp.vendor_bill_id = ANY($1::uuid[])
		   OR dn.vendor_bill_id = ANY($1::uuid[])
		ORDER BY je.posting_date ASC, je.created_at ASC, je.journal_number ASC`, documentIDs)
	if err != nil {
		return nil, fmt.Errorf("ringkasan jurnal dokumen: %w", err)
	}
	defer rows.Close()
	out := []domain.SourceLineSummary{}
	for rows.Next() {
		var s domain.SourceLineSummary
		var total string
		if err := rows.Scan(&s.ID, &s.JournalNumber, &s.EntryType, &s.EventType, &s.SourceModule,
			&s.SourceDocumentType, &s.SourceDocumentID, &s.SourceDocumentNumber, &s.LinkedDocumentID,
			&total, &s.IsReversed, &s.Status, &s.PostingDate); err != nil {
			return nil, fmt.Errorf("scan ringkasan jurnal: %w", err)
		}
		s.TotalDebitAmount = parseDecimal(total)
		out = append(out, s)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterasi ringkasan jurnal: %w", rows.Err())
	}
	return out, nil
}
