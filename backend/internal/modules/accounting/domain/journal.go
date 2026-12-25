package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// MappingFilter describes the dimensions used when resolving an operational
// event to a posting account. CompanyID carries the highest override weight.
type MappingFilter struct {
	CompanyID        int
	MappingKey       string
	ItemType         string
	DeviceType       string
	PaymentMethodID  *int
	PaymentGatewayID *int
	BankID           *int
	TaxRateID        *int
}

// JournalLineInput is one debit or credit line submitted to PostJournal.
// AccountID may be omitted when MappingKey/Mapping is provided.
type JournalLineInput struct {
	AccountID         *int
	MappingKey        string
	Mapping           *MappingFilter
	OutletID          *int
	DebitAmount       decimal.Decimal
	CreditAmount      decimal.Decimal
	VendorID          *int
	DeviceID          *int
	CustomerAccountID *string
	PaymentMethodID   *int
	PaymentGatewayID  *int
	BankID            *int
	TaxRateID         *int
	ReferenceItemType *string
	Memo              *string
}

// PostJournalInput is the header + balanced lines of a journal entry.
type PostJournalInput struct {
	CompanyID            int
	TransactionDate      string
	PostingDate          string
	EntryType            string
	SourceModule         string
	SourceDocumentType   *string
	SourceDocumentID     *string
	SourceDocumentNumber *string
	EventType            string
	CurrencyCode         string
	ExchangeRate         decimal.Decimal
	Description          string
	ActorUserID          string
	Lines                []JournalLineInput
}

// ReverseJournalInput requests a posting reversal of an existing journal.
type ReverseJournalInput struct {
	OriginalEntryID string
	ReversalDate    string
	Reason          string
	ActorUserID     string
}

// JournalEntry is the header + lines returned by the read API.
type JournalEntry struct {
	ID                   string          `json:"id"`
	CompanyID            int             `json:"company_id"`
	CompanyName          string          `json:"company_name"`
	PeriodID             int             `json:"period_id"`
	JournalNumber        string          `json:"journal_number"`
	TransactionDate      string          `json:"transaction_date"`
	PostingDate          string          `json:"posting_date"`
	EntryType            string          `json:"entry_type"`
	Status               string          `json:"status"`
	IsReversed           bool            `json:"is_reversed"`
	ReversalOfEntryID    *string         `json:"reversal_of_entry_id"`
	ReversalReason       *string         `json:"reversal_reason"`
	SourceModule         string          `json:"source_module"`
	SourceDocumentType   *string         `json:"source_document_type"`
	SourceDocumentID     *string         `json:"source_document_id"`
	SourceDocumentNumber *string         `json:"source_document_number"`
	EventType            string          `json:"event_type"`
	CurrencyCode         string          `json:"currency_code"`
	ExchangeRate         decimal.Decimal `json:"exchange_rate"`
	TotalDebitAmount     decimal.Decimal `json:"total_debit_amount"`
	TotalCreditAmount    decimal.Decimal `json:"total_credit_amount"`
	Description          string          `json:"description"`
	PostedAt             *time.Time      `json:"posted_at"`
	PostedByUserID       *string         `json:"posted_by_user_id"`
	CreatedByUserID      string          `json:"created_by_user_id"`
	CreatedAt            time.Time       `json:"created_at"`
	Lines                []JournalLine   `json:"lines"`
}

// JournalLine is one enriched ledger line for the UI detail panel.
type JournalLine struct {
	ID                 string          `json:"id"`
	LineNumber         int             `json:"line_number"`
	AccountID          int             `json:"account_id"`
	AccountCode        string          `json:"account_code"`
	AccountName        string          `json:"account_name"`
	AccountType        string          `json:"account_type"`
	NormalBalance      string          `json:"normal_balance"`
	OutletID           *int            `json:"outlet_id"`
	OutletName         *string         `json:"outlet_name"`
	DebitAmount        decimal.Decimal `json:"debit_amount"`
	CreditAmount       decimal.Decimal `json:"credit_amount"`
	VendorID           *int            `json:"vendor_id"`
	VendorName         *string         `json:"vendor_name"`
	DeviceID           *int            `json:"device_id"`
	DeviceName         *string         `json:"device_name"`
	PaymentMethodID    *int            `json:"payment_method_id"`
	PaymentMethodName  *string         `json:"payment_method_name"`
	PaymentGatewayID   *int            `json:"payment_gateway_id"`
	PaymentGatewayName *string         `json:"payment_gateway_name"`
	BankID             *int            `json:"bank_id"`
	BankName           *string         `json:"bank_name"`
	TaxRateID          *int            `json:"tax_rate_id"`
	TaxRateCode        *string         `json:"tax_rate_code"`
	ReferenceItemType  *string         `json:"reference_item_type"`
	Memo               *string         `json:"memo"`
}

// JournalSourceFilter identifies dangling source document journal requests.
type JournalSourceFilter struct {
	SourceDocumentType string
	SourceDocumentID   string
}

// SourceLineSummary is a compact journal summary used by Supply Chain lineage.
type SourceLineSummary struct {
	ID                   string          `json:"id"`
	JournalNumber        string          `json:"journal_number"`
	EntryType            string          `json:"entry_type"`
	EventType            string          `json:"event_type"`
	SourceModule         string          `json:"source_module"`
	SourceDocumentType   *string         `json:"source_document_type"`
	SourceDocumentID     *string         `json:"source_document_id"`
	SourceDocumentNumber *string         `json:"source_document_number"`
	LinkedDocumentID     *string         `json:"linked_document_id,omitempty"`
	TotalDebitAmount     decimal.Decimal `json:"total_debit_amount"`
	IsReversed           bool            `json:"is_reversed"`
	Status               string          `json:"status"`
	PostingDate          string          `json:"posting_date"`
}
