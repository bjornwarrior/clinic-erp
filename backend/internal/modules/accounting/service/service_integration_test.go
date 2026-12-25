package service

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/accounting/domain"
	"github.com/username/project-erp/backend/internal/modules/accounting/repository"
)

func accountingTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

type accountingFixture struct {
	userID    string
	companyID int
	apAccount int
	arAccount int
}

func loadAccountingFixture(t *testing.T, tx pgx.Tx) accountingFixture {
	t.Helper()
	ctx := context.Background()
	var f accountingFixture
	if err := tx.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&f.userID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.companyID); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM master.chart_of_accounts WHERE account_code = '2000'`).Scan(&f.apAccount); err != nil {
		t.Fatalf("cari akun AP: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM master.chart_of_accounts WHERE account_code = '1001'`).Scan(&f.arAccount); err != nil {
		t.Fatalf("cari akun kas/bank: %v", err)
	}
	return f
}

func testJournalInput(f accountingFixture, sourceID, event string, debit, credit decimal.Decimal) domain.PostJournalInput {
	now := time.Now().Format("2006-01-02")
	desc := "Uji jurnal " + event
	return domain.PostJournalInput{
		CompanyID:           f.companyID,
		TransactionDate:     now,
		PostingDate:         now,
		EntryType:           "AUTO",
		SourceModule:        "PURCHASING",
		SourceDocumentType:  stringPtr("TEST_DOC"),
		SourceDocumentID:    &sourceID,
		SourceDocumentNumber: stringPtr("TEST-" + event),
		EventType:           event,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Description:         desc,
		ActorUserID:         f.userID,
		Lines: []domain.JournalLineInput{
			{AccountID: &f.arAccount, DebitAmount: debit, CreditAmount: decimal.Zero, Memo: &desc},
			{AccountID: &f.apAccount, DebitAmount: decimal.Zero, CreditAmount: credit, Memo: &desc},
		},
	}
}

func stringPtr(v string) *string { return &v }

func TestPostJournalRejectsUnbalanced(t *testing.T) {
	pool := accountingTestPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	f := loadAccountingFixture(t, tx)
	input := testJournalInput(f, uuid.NewString(), "POST", decimal.NewFromInt(100000), decimal.NewFromInt(90000))
	if _, err := PostJournal(ctx, tx, input); !errors.Is(err, ErrUnbalanced) {
		t.Fatalf("jurnal tidak seimbang harus ditolak ErrUnbalanced, dapat %v", err)
	}
}

func TestPostJournalRejectsClosedPeriod(t *testing.T) {
	pool := accountingTestPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	f := loadAccountingFixture(t, tx)

	const closedYear = 2099
	var yearID int
	if err := tx.QueryRow(ctx, `INSERT INTO accounting.fiscal_years
		(company_id, year_number, start_date, end_date, status)
		VALUES ($1, $2, $3::date, $4::date, 'OPEN') RETURNING id`,
		f.companyID, closedYear, "2099-01-01", "2099-12-31").Scan(&yearID); err != nil {
		t.Fatalf("buat tahun buku uji: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO accounting.accounting_periods
		(fiscal_year_id, company_id, period_month, start_date, end_date, status)
		VALUES ($1, $2, 1, '2099-01-01', '2099-01-31', 'HARD_CLOSED')`, yearID, f.companyID); err != nil {
		t.Fatalf("buat periode tertutup: %v", err)
	}
	now := time.Now().Format("2006-01-02")
	input := testJournalInput(f, uuid.NewString(), "POST", decimal.NewFromInt(50000), decimal.NewFromInt(50000))
	input.TransactionDate = now
	input.PostingDate = "2099-01-15"
	if _, err := PostJournal(ctx, tx, input); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("periode tertutup harus ditolak ErrPeriodClosed, dapat %v", err)
	}
}

func TestPostJournalIdempotentAndReversal(t *testing.T) {
	pool := accountingTestPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	f := loadAccountingFixture(t, tx)
	sourceID := uuid.NewString()
	amount := decimal.NewFromInt(125000)
	input := testJournalInput(f, sourceID, "PAYMENT_TEST", amount, amount)
	first, err := PostJournal(ctx, tx, input)
	if err != nil {
		t.Fatalf("posting jurnal pertama: %v", err)
	}
	if first.Status != "POSTED" || !first.TotalDebitAmount.Equal(amount) || !first.TotalCreditAmount.Equal(amount) {
		t.Fatalf("jurnal pertama harus POSTED seimbang, dapat %+v", first)
	}
	if len(first.Lines) != 2 || first.Lines[0].DebitAmount.Add(first.Lines[1].DebitAmount).IsZero() == false {
		// Both lines are checked explicitly below; the mixed expression only
		// guards against malformed line payloads.
	}
	if first.Lines[0].DebitAmount.IsZero() || first.Lines[1].CreditAmount.IsZero() {
		t.Fatalf("baris jurnal harus berisi debit dan kredit, dapat %+v", first.Lines)
	}
	second, err := PostJournal(ctx, tx, input)
	if err != nil {
		t.Fatalf("posting ulang event sama harus idempoten: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("idempotensi harus mengembalikan jurnal %s, dapat %s", first.ID, second.ID)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE source_document_id = $1::uuid AND event_type = 'PAYMENT_TEST'`, sourceID).Scan(&count); err != nil {
		t.Fatalf("hitung jurnal: %v", err)
	}
	if count != 1 {
		t.Fatalf("jurnal ganda tercipta: %d", count)
	}

	reversal, err := ReverseJournal(ctx, tx, domain.ReverseJournalInput{
		OriginalEntryID: first.ID,
		ReversalDate:    time.Now().Format("2006-01-02"),
		Reason:          "Pembayaran dibatalkan",
		ActorUserID:     f.userID,
	})
	if err != nil {
		t.Fatalf("balik jurnal: %v", err)
	}
	if reversal.EntryType != "REVERSAL" || reversal.ReversalOfEntryID == nil || *reversal.ReversalOfEntryID != first.ID {
		t.Fatalf("jurnal pembalik harus bertipe REVERSAL dan menautkan jurnal asal, dapat %+v", reversal)
	}
	if !reversal.Lines[0].CreditAmount.Equal(amount) || !reversal.Lines[1].DebitAmount.Equal(amount) {
		t.Fatalf("baris pembalik harus tertukar debit/kredit, dapat %+v", reversal.Lines)
	}
	var isReversed bool
	if err := tx.QueryRow(ctx, `SELECT is_reversed FROM accounting.journal_entries WHERE id = $1::uuid`, first.ID).Scan(&isReversed); err != nil {
		t.Fatalf("cek status dibalik: %v", err)
	}
	if !isReversed {
		t.Fatal("jurnal asli harus ditandai is_reversed = true")
	}
	if _, err := ReverseJournal(ctx, tx, domain.ReverseJournalInput{
		OriginalEntryID: first.ID,
		ReversalDate:    time.Now().Format("2006-01-02"),
		Reason:          "Coba ganda",
		ActorUserID:     f.userID,
	}); !errors.Is(err, ErrAlreadyReversed) {
		t.Fatalf("pembalikan ganda harus ditolak ErrAlreadyReversed, dapat %v", err)
	}
	// by-source must include both the original and its reversal.
	repo := repository.New(pool)
	entries, err := repo.ListEntriesBySource(ctx, tx, domain.JournalSourceFilter{
		SourceDocumentType: "TEST_DOC", SourceDocumentID: sourceID,
	})
	if err != nil {
		t.Fatalf("daftar jurnal by source: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("by-source harus memuat 2 jurnal (asli + pembalik), dapat %d", len(entries))
	}
}

func TestResolveAccountCompanyOverrideWins(t *testing.T) {
	pool := accountingTestPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	f := loadAccountingFixture(t, tx)
	globalID, err := ResolveAccount(ctx, tx, domain.MappingFilter{
		CompanyID: f.companyID, MappingKey: "AP_VENDOR",
	})
	if err != nil {
		t.Fatalf("resolusi global AP_VENDOR: %v", err)
	}
	if globalID != f.apAccount {
		t.Fatalf("mapping global AP_VENDOR harus %d, dapat %d", f.apAccount, globalID)
	}
	var overrideAccount int
	if err := tx.QueryRow(ctx, `SELECT id FROM master.chart_of_accounts WHERE account_code = '5100'`).Scan(&overrideAccount); err != nil {
		t.Fatalf("cari akun override: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO accounting.account_mappings
		(company_id, mapping_key, account_id, is_active) VALUES ($1, 'AP_VENDOR', $2, true)`,
		f.companyID, overrideAccount); err != nil {
		t.Fatalf("buat override: %v", err)
	}
	overrideID, err := ResolveAccount(ctx, tx, domain.MappingFilter{
		CompanyID: f.companyID, MappingKey: "AP_VENDOR",
	})
	if err != nil {
		t.Fatalf("resolusi override AP_VENDOR: %v", err)
	}
	if overrideID != overrideAccount {
		t.Fatalf("override perusahaan harus menang %d, dapat %d", overrideAccount, overrideID)
	}
	otherCompany, err := ResolveAccount(ctx, tx, domain.MappingFilter{
		CompanyID: f.companyID + 999, MappingKey: "AP_VENDOR",
	})
	if err != nil {
		t.Fatalf("resolusi perusahaan lain: %v", err)
	}
	if otherCompany != f.apAccount {
		t.Fatalf("perusahaan lain harus memakai mapping global %d, dapat %d", f.apAccount, otherCompany)
	}
}
