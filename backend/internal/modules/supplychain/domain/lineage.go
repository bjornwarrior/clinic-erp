package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type Node struct {
	Key          string          `json:"key"`
	DocumentType string          `json:"document_type"`
	DocumentID   string          `json:"document_id"`
	DocumentNumber string        `json:"document_number"`
	Status       string          `json:"status"`
	DocumentDate *time.Time      `json:"document_date"`
	OutletName   string          `json:"outlet_name"`
	VendorName   string          `json:"vendor_name"`
	Amount       decimal.Decimal `json:"amount"`
	Description  string          `json:"description"`
	IsRoot       bool            `json:"is_root"`
}

type Edge struct {
	FromKey  string `json:"from_key"`
	ToKey    string `json:"to_key"`
	Relation string `json:"relation"`
}

type TimelineEvent struct {
	DocumentType   string    `json:"document_type"`
	DocumentNumber string    `json:"document_number"`
	Status         string    `json:"status"`
	OccurredAt     time.Time `json:"occurred_at"`
	Description    string    `json:"description"`
}

type LineageResult struct {
	Root     Node            `json:"root"`
	Nodes    []Node          `json:"nodes"`
	Edges    []Edge          `json:"edges"`
	Timeline []TimelineEvent `json:"timeline"`
}

type LineageFilter struct {
	DocumentType string `query:"document_type"`
	DocumentID   string `query:"document_id"`
	Direction    string `query:"direction"`
}

// SearchResult is one row of the global AJAX search that replaces the old pair
// of dropdowns on the lineage page.
type SearchResult struct {
	DocumentType      string          `json:"document_type"`
	DocumentTypeLabel string          `json:"document_type_label"`
	DocumentID        string          `json:"document_id"`
	DocumentNumber    string          `json:"document_number"`
	Status            string          `json:"status"`
	StatusLabel       string          `json:"status_label"`
	StatusTone        string          `json:"status_tone"`
	CounterpartyName  string          `json:"counterparty_name"`
	DocumentDate      *string         `json:"document_date"`
	TotalAmount       decimal.Decimal `json:"total_amount"`
}
