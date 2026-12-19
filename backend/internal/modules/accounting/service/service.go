package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/accounting/domain"
	"github.com/username/project-erp/backend/internal/modules/accounting/repository"
)

var (
	ErrNotFound        = repository.ErrNotFound
	ErrMappingNotFound = repository.ErrMappingNotFound
	ErrPeriodClosed    = repository.ErrPeriodClosed
	ErrUnbalanced      = repository.ErrUnbalanced
	ErrAlreadyReversed = repository.ErrAlreadyReversed
	ErrInvalidState    = repository.ErrInvalidState
	ErrInvalidInput    = repository.ErrInvalidInput
)

// Service exposes the accounting write engine and read API. Every mutation is
// executed against the DBTX supplied by the caller so the operational document
// and its journal commit or roll back atomically.
type Service struct {
	repo *repository.Repository
}

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }

// Package-level write engine functions are used by other Sprint 3 modules that
// already own a pgx transaction and only need the DBTX contract.
func ResolveAccount(ctx context.Context, exec repository.DBTX, filter domain.MappingFilter) (int, error) {
	return repository.New(nil).ResolveAccount(ctx, exec, filter)
}

func PostJournal(ctx context.Context, exec repository.DBTX, input domain.PostJournalInput) (*domain.JournalEntry, error) {
	return postJournal(ctx, repository.New(nil), exec, input)
}

func ReverseJournal(ctx context.Context, exec repository.DBTX, input domain.ReverseJournalInput) (*domain.JournalEntry, error) {
	return reverseJournal(ctx, repository.New(nil), exec, input)
}

func (s *Service) ResolveAccount(ctx context.Context, exec repository.DBTX, filter domain.MappingFilter) (int, error) {
	return s.repo.ResolveAccount(ctx, exec, filter)
}

func (s *Service) PostJournal(ctx context.Context, exec repository.DBTX, input domain.PostJournalInput) (*domain.JournalEntry, error) {
	return postJournal(ctx, s.repo, exec, input)
}

func (s *Service) ReverseJournal(ctx context.Context, exec repository.DBTX, input domain.ReverseJournalInput) (*domain.JournalEntry, error) {
	return reverseJournal(ctx, s.repo, exec, input)
}

func (s *Service) ListJournalsBySource(ctx context.Context, sourceDocumentType, sourceDocumentID string) ([]domain.JournalEntry, error) {
	docType := strings.ToUpper(strings.TrimSpace(sourceDocumentType))
	docID := strings.TrimSpace(sourceDocumentID)
	if docType == "" || docID == "" {
		return nil, fmt.Errorf("%w: source_document_type dan source_document_id wajib diisi", ErrInvalidInput)
	}
	if _, err := uuid.Parse(docID); err != nil {
		return nil, fmt.Errorf("%w: source_document_id harus UUID yang valid", ErrInvalidInput)
	}
	return s.repo.ListEntriesBySource(ctx, s.repo.DB(), domain.JournalSourceFilter{
		SourceDocumentType: docType,
		SourceDocumentID:   docID,
	})
}

func (s *Service) ListSummariesForDocuments(ctx context.Context, documentIDs []string) ([]domain.SourceLineSummary, error) {
	return s.repo.ListSummariesForDocuments(ctx, s.repo.DB(), documentIDs)
}

func normalizeDate(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Now().Format("2006-01-02"), nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", fmt.Errorf("%w: format tanggal harus YYYY-MM-DD", ErrInvalidInput)
	}
	return parsed.Format("2006-01-02"), nil
}

func normalizeOptionalUUID(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, nil
	}
	if _, err := uuid.Parse(value); err != nil {
		return nil, fmt.Errorf("%w: identitas dokumen sumber tidak valid", ErrInvalidInput)
	}
	return &value, nil
}

func optionalTrimmed(raw *string) *string {
	if raw == nil {
		return nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil
	}
	return &value
}

func normalizePostInput(input domain.PostJournalInput) (domain.PostJournalInput, error) {
	if input.CompanyID <= 0 {
		return input, fmt.Errorf("%w: perusahaan wajib diisi", ErrInvalidInput)
	}
	input.EntryType = strings.ToUpper(strings.TrimSpace(input.EntryType))
	if input.EntryType == "" {
		input.EntryType = "AUTO"
	}
	switch input.EntryType {
	case "AUTO", "MANUAL", "OPENING_BALANCE", "CLOSING":
	default:
		return input, fmt.Errorf("%w: jenis jurnal %s tidak valid", ErrInvalidInput, input.EntryType)
	}
	input.SourceModule = strings.ToUpper(strings.TrimSpace(input.SourceModule))
	switch input.SourceModule {
	case "PURCHASING", "INVENTORY", "DELIVERY", "WASTE", "CRM", "POS", "MANUAL":
	default:
		return input, fmt.Errorf("%w: modul sumber jurnal tidak dikenal", ErrInvalidInput)
	}
	input.EventType = strings.ToUpper(strings.TrimSpace(input.EventType))
	if input.EventType == "" {
		input.EventType = "POST"
	}
	input.CurrencyCode = strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	if input.CurrencyCode == "" {
		input.CurrencyCode = "IDR"
	}
	if input.ExchangeRate.IsZero() {
		input.ExchangeRate = decimal.NewFromInt(1)
	}
	if !input.ExchangeRate.GreaterThan(decimal.Zero) {
		return input, fmt.Errorf("%w: kurs tidak boleh nol atau negatif", ErrInvalidInput)
	}
	postingDate, err := normalizeDate(input.PostingDate)
	if err != nil {
		return input, err
	}
	transactionDate := strings.TrimSpace(input.TransactionDate)
	if transactionDate == "" {
		transactionDate = postingDate
	}
	transactionDate, err = normalizeDate(transactionDate)
	if err != nil {
		return input, err
	}
	input.TransactionDate = transactionDate
	input.PostingDate = postingDate
	input.SourceDocumentType = optionalTrimmed(input.SourceDocumentType)
	input.SourceDocumentNumber = optionalTrimmed(input.SourceDocumentNumber)
	docID, err := normalizeOptionalUUID(input.SourceDocumentID)
	if err != nil {
		return input, err
	}
	input.SourceDocumentID = docID
	input.Description = strings.TrimSpace(input.Description)
	if input.Description == "" {
		input.Description = "Jurnal otomatis " + input.EventType
	}
	if strings.TrimSpace(input.ActorUserID) == "" {
		return input, fmt.Errorf("%w: pengguna pencatat jurnal wajib diisi", ErrInvalidInput)
	}
	if _, err := uuid.Parse(input.ActorUserID); err != nil {
		return input, fmt.Errorf("%w: identitas pengguna tidak valid", ErrInvalidInput)
	}
	if len(input.Lines) == 0 {
		return input, fmt.Errorf("%w: jurnal harus memiliki minimal satu baris", ErrInvalidInput)
	}
	for i := range input.Lines {
		line := &input.Lines[i]
		line.DebitAmount = line.DebitAmount.Round(4)
		line.CreditAmount = line.CreditAmount.Round(4)
		if line.DebitAmount.LessThan(decimal.Zero) || line.CreditAmount.LessThan(decimal.Zero) {
			return input, fmt.Errorf("%w: nominal debit/kredit tidak boleh negatif", ErrInvalidInput)
		}
		if line.DebitAmount.GreaterThan(decimal.Zero) == line.CreditAmount.GreaterThan(decimal.Zero) {
			return input, fmt.Errorf("%w: setiap baris jurnal harus bersifat debit atau kredit", ErrInvalidInput)
		}
		line.MappingKey = strings.ToUpper(strings.TrimSpace(line.MappingKey))
		line.ReferenceItemType = optionalTrimmed(line.ReferenceItemType)
		line.ReferenceItemType = upperPtr(line.ReferenceItemType)
		line.Memo = optionalTrimmed(line.Memo)
		line.CustomerAccountID = optionalTrimmed(line.CustomerAccountID)
		if line.CustomerAccountID != nil {
			if _, err := uuid.Parse(*line.CustomerAccountID); err != nil {
				return input, fmt.Errorf("%w: akun pelanggan tidak valid", ErrInvalidInput)
			}
		}
	}
	return input, nil
}

func upperPtr(v *string) *string {
	if v == nil {
		return nil
	}
	out := strings.ToUpper(*v)
	return &out
}

func lineAccountID(ctx context.Context, repo *repository.Repository, exec repository.DBTX, companyID int, line domain.JournalLineInput) (int, error) {
	if line.AccountID != nil && *line.AccountID > 0 {
		if err := repo.ValidatePostingAccount(ctx, exec, *line.AccountID); err != nil {
			return 0, err
		}
		return *line.AccountID, nil
	}
	filter := domain.MappingFilter{CompanyID: companyID}
	if line.Mapping != nil {
		filter = *line.Mapping
		if filter.CompanyID == 0 {
			filter.CompanyID = companyID
		}
	}
	if strings.TrimSpace(filter.MappingKey) == "" {
		filter.MappingKey = line.MappingKey
	}
	filter.MappingKey = strings.ToUpper(strings.TrimSpace(filter.MappingKey))
	if filter.PaymentMethodID == nil {
		filter.PaymentMethodID = line.PaymentMethodID
	}
	if filter.PaymentGatewayID == nil {
		filter.PaymentGatewayID = line.PaymentGatewayID
	}
	if filter.BankID == nil {
		filter.BankID = line.BankID
	}
	if filter.TaxRateID == nil {
		filter.TaxRateID = line.TaxRateID
	}
	if filter.ItemType == "" && line.ReferenceItemType != nil {
		filter.ItemType = *line.ReferenceItemType
	}
	return repo.ResolveAccount(ctx, exec, filter)
}

func postJournal(ctx context.Context, repo *repository.Repository, exec repository.DBTX, input domain.PostJournalInput) (*domain.JournalEntry, error) {
	normalized, err := normalizePostInput(input)
	if err != nil {
		return nil, err
	}
	input = normalized

	// Serialize identical automatic source events inside the caller's tx. The
	// unique index remains the final guard even if a caller bypasses this path.
	idempotencyKey := ""
	if input.SourceDocumentID != nil {
		docType := ""
		if input.SourceDocumentType != nil {
			docType = *input.SourceDocumentType
		}
		idempotencyKey = fmt.Sprintf("acct-je-%d-%s-%s-%s-%s", input.CompanyID, input.SourceModule, docType, *input.SourceDocumentID, input.EventType)
		if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, idempotencyKey); err != nil {
			return nil, fmt.Errorf("kunci idempotensi jurnal: %w", err)
		}
		existing, findErr := repo.FindExistingSourceEntry(ctx, exec, input)
		if findErr == nil && existing != nil {
			return existing, nil
		}
		if findErr != nil && !errors.Is(findErr, ErrNotFound) {
			return nil, findErr
		}
	}
	if input.EntryType == "AUTO" && input.SourceDocumentID == nil {
		return nil, fmt.Errorf("%w: jurnal otomatis wajib memiliki source_document_id", ErrInvalidInput)
	}

	totalDebit := decimal.Zero
	totalCredit := decimal.Zero
	accountIDs := make([]int, len(input.Lines))
	for i, line := range input.Lines {
		totalDebit = totalDebit.Add(line.DebitAmount)
		totalCredit = totalCredit.Add(line.CreditAmount)
		accountID, err := lineAccountID(ctx, repo, exec, input.CompanyID, line)
		if err != nil {
			return nil, err
		}
		accountIDs[i] = accountID
	}
	if totalDebit.IsZero() || totalDebit.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: total jurnal harus lebih dari 0", ErrInvalidInput)
	}
	if !totalDebit.Equal(totalCredit) {
		return nil, fmt.Errorf("%w: debit %s tidak sama dengan kredit %s", ErrUnbalanced, totalDebit.String(), totalCredit.String())
	}

	periodID, err := repo.FindOpenPeriod(ctx, exec, input.CompanyID, input.PostingDate)
	if err != nil {
		return nil, err
	}
	journalNumber, err := repo.NextJournalNumber(ctx, exec, input.CompanyID, input.PostingDate)
	if err != nil {
		return nil, err
	}
	entryID, err := repo.InsertDraftEntry(ctx, exec, repository.InsertEntryParams{
		CompanyID:            input.CompanyID,
		PeriodID:             periodID,
		JournalNumber:        journalNumber,
		TransactionDate:      input.TransactionDate,
		PostingDate:          input.PostingDate,
		EntryType:            input.EntryType,
		SourceModule:         input.SourceModule,
		SourceDocumentType:   input.SourceDocumentType,
		SourceDocumentID:     input.SourceDocumentID,
		SourceDocumentNumber: input.SourceDocumentNumber,
		EventType:            input.EventType,
		CurrencyCode:         input.CurrencyCode,
		ExchangeRate:         input.ExchangeRate,
		Description:          input.Description,
		CreatedByUserID:      input.ActorUserID,
	})
	if err != nil {
		return nil, err
	}
	for i, line := range input.Lines {
		if err := repo.InsertLine(ctx, exec, entryID, i+1, line, accountIDs[i]); err != nil {
			return nil, err
		}
	}
	if err := repo.MarkPosted(ctx, exec, entryID, totalDebit, totalCredit, input.ActorUserID); err != nil {
		return nil, err
	}
	entry, err := repo.GetEntry(ctx, exec, entryID)
	if err != nil {
		return nil, err
	}
	auditValues := map[string]any{
		"journal_number":     entry.JournalNumber,
		"posting_date":       entry.PostingDate,
		"event_type":         entry.EventType,
		"source_module":      entry.SourceModule,
		"source_document":    entry.SourceDocumentNumber,
		"total_debit_amount": entry.TotalDebitAmount,
		"status":             "POSTED",
	}
	if err := repo.InsertAudit(ctx, exec, input.CompanyID, "JOURNAL_ENTRY", entry.ID, entry.JournalNumber, "POSTED", input.ActorUserID, nil, auditValues, &input.Description); err != nil {
		return nil, err
	}
	return entry, nil
}

func reverseJournal(ctx context.Context, repo *repository.Repository, exec repository.DBTX, input domain.ReverseJournalInput) (*domain.JournalEntry, error) {
	originalID := strings.TrimSpace(input.OriginalEntryID)
	if _, err := uuid.Parse(originalID); err != nil {
		return nil, fmt.Errorf("%w: identitas jurnal asli tidak valid", ErrInvalidInput)
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, fmt.Errorf("%w: alasan pembalikan jurnal wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ActorUserID) == "" {
		return nil, fmt.Errorf("%w: pengguna pembalik jurnal wajib diisi", ErrInvalidInput)
	}
	if _, err := uuid.Parse(input.ActorUserID); err != nil {
		return nil, fmt.Errorf("%w: identitas pengguna tidak valid", ErrInvalidInput)
	}
	reversalDate, err := normalizeDate(input.ReversalDate)
	if err != nil {
		return nil, err
	}
	if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "acct-reversal-"+originalID); err != nil {
		return nil, fmt.Errorf("kunci idempotensi pembalikan: %w", err)
	}
	original, err := repo.LockEntry(ctx, exec, originalID)
	if err != nil {
		return nil, err
	}
	if original.Status != "POSTED" {
		return nil, fmt.Errorf("%w: hanya jurnal berstatus tercatat yang dapat dibalik", ErrInvalidState)
	}
	if original.EntryType == "REVERSAL" {
		return nil, fmt.Errorf("%w: jurnal pembalik tidak dapat dibalik kembali", ErrInvalidState)
	}
	if original.IsReversed {
		return nil, ErrAlreadyReversed
	}
	existing, findErr := repo.FindReversal(ctx, exec, original.ID)
	if findErr == nil && existing != nil {
		return existing, nil
	}
	if findErr != nil && !errors.Is(findErr, ErrNotFound) {
		return nil, findErr
	}
	periodID, err := repo.FindOpenPeriod(ctx, exec, original.CompanyID, reversalDate)
	if err != nil {
		return nil, err
	}
	journalNumber, err := repo.NextJournalNumber(ctx, exec, original.CompanyID, reversalDate)
	if err != nil {
		return nil, err
	}
	description := fmt.Sprintf("Pembalikan jurnal %s: %s", original.JournalNumber, reason)
	reversalID, err := repo.InsertDraftEntry(ctx, exec, repository.InsertEntryParams{
		CompanyID:            original.CompanyID,
		PeriodID:             periodID,
		JournalNumber:        journalNumber,
		TransactionDate:      reversalDate,
		PostingDate:          reversalDate,
		EntryType:            "REVERSAL",
		ReversalOfEntryID:    &original.ID,
		ReversalReason:       &reason,
		SourceModule:         original.SourceModule,
		SourceDocumentType:   original.SourceDocumentType,
		SourceDocumentID:     original.SourceDocumentID,
		SourceDocumentNumber: original.SourceDocumentNumber,
		EventType:            "REVERSAL",
		CurrencyCode:         original.CurrencyCode,
		ExchangeRate:         original.ExchangeRate,
		Description:          description,
		CreatedByUserID:      input.ActorUserID,
	})
	if err != nil {
		return nil, err
	}
	for i, line := range original.Lines {
		reversed := domain.JournalLineInput{
			AccountID:         &line.AccountID,
			OutletID:          line.OutletID,
			DebitAmount:       line.CreditAmount,
			CreditAmount:      line.DebitAmount,
			VendorID:          line.VendorID,
			DeviceID:          line.DeviceID,
			PaymentMethodID:   line.PaymentMethodID,
			PaymentGatewayID:  line.PaymentGatewayID,
			BankID:            line.BankID,
			TaxRateID:         line.TaxRateID,
			ReferenceItemType: line.ReferenceItemType,
		}
		memo := fmt.Sprintf("Pembalikan %s", original.JournalNumber)
		reversed.Memo = &memo
		if err := repo.InsertLine(ctx, exec, reversalID, i+1, reversed, line.AccountID); err != nil {
			return nil, err
		}
	}
	if err := repo.MarkPosted(ctx, exec, reversalID, original.TotalDebitAmount, original.TotalCreditAmount, input.ActorUserID); err != nil {
		return nil, err
	}
	if err := repo.MarkReversed(ctx, exec, original.ID); err != nil {
		return nil, err
	}
	reversal, err := repo.GetEntry(ctx, exec, reversalID)
	if err != nil {
		return nil, err
	}
	auditValues := map[string]any{
		"journal_number":       reversal.JournalNumber,
		"reversal_of_number":   original.JournalNumber,
		"reversal_of_entry_id": original.ID,
		"posting_date":         reversal.PostingDate,
		"total_debit_amount":   reversal.TotalDebitAmount,
		"status":               "POSTED",
		"reversal_reason":      reason,
	}
	if err := repo.InsertAudit(ctx, exec, original.CompanyID, "JOURNAL_ENTRY", original.ID, original.JournalNumber, "REVERSED", input.ActorUserID, map[string]any{"is_reversed": false}, auditValues, &reason); err != nil {
		return nil, err
	}
	return reversal, nil
}

// FindEntryBySource locates the original (non-reversal) journal for a source
// document event inside the caller's transaction, used by void/reversal flows.
func FindEntryBySource(ctx context.Context, exec repository.DBTX, companyID int, sourceModule, sourceDocType, sourceDocID, eventType string) (*domain.JournalEntry, error) {
	docType := strings.ToUpper(strings.TrimSpace(sourceDocType))
	docID := strings.TrimSpace(sourceDocID)
	if docID == "" {
		return nil, fmt.Errorf("%w: source_document_id wajib diisi", ErrInvalidInput)
	}
	if _, err := uuid.Parse(docID); err != nil {
		return nil, fmt.Errorf("%w: source_document_id harus UUID yang valid", ErrInvalidInput)
	}
	return repository.New(nil).FindExistingSourceEntry(ctx, exec, domain.PostJournalInput{
		CompanyID:          companyID,
		SourceModule:       strings.ToUpper(strings.TrimSpace(sourceModule)),
		SourceDocumentType: &docType,
		SourceDocumentID:   &docID,
		EventType:          strings.ToUpper(strings.TrimSpace(eventType)),
	})
}
