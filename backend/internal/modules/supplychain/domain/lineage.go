package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Node is one document inside the lineage graph. The extra fields below are
// enrichment used to build the 8-stage swimlanes and the item-level matrices
// without ever exposing raw identifiers to the UI.
type Node struct {
	Key            string          `json:"key"`
	DocumentType   string          `json:"document_type"`
	DocumentID     string          `json:"document_id"`
	DocumentNumber string          `json:"document_number"`
	Status         string          `json:"status"`
	DocumentDate   *time.Time      `json:"document_date"`
	OutletName     string          `json:"outlet_name"`
	OutletCode     string          `json:"outlet_code"`
	VendorName     string          `json:"vendor_name"`
	Amount         decimal.Decimal `json:"amount"`
	Description    string          `json:"description"`
	IsRoot         bool            `json:"is_root"`
	ItemCount      int             `json:"item_count"`

	// Cross-document references used for stage classification and pairing.
	ReferenceType         string `json:"reference_type"`
	ReferenceID           string `json:"reference_id"`
	SourcePurchaseOrderID string `json:"source_purchase_order_id"`
	SourceGoodsReceiptID  string `json:"source_goods_receipt_id"`
	ItemRequestID         string `json:"item_request_id"`
	ShipmentID            string `json:"shipment_id"`
	PurchaseOrderID       string `json:"purchase_order_id"`
	GoodsReceiptID        string `json:"goods_receipt_id"`
	VendorBillID          string `json:"vendor_bill_id"`

	// Presentation helpers.
	PairedDocumentNumber string `json:"paired_document_number"`
	PairGroup            string `json:"pair_group"`
	DeliverySequence     int    `json:"delivery_sequence"`
	SourceOutletName     string `json:"source_outlet_name"`
	TargetOutletName     string `json:"target_outlet_name"`
	InvoiceNumber        string `json:"invoice_number"`
	MatchStatus          string `json:"match_status"`
	RelatedDocument      string `json:"related_document"`
}

// Edge is a Many-to-Many relation between two document node keys.
type Edge struct {
	FromID        string `json:"from_id"`
	ToID          string `json:"to_id"`
	RelationType  string `json:"relation_type"`
	RelationLabel string `json:"relation_label"`
}

type TimelineEvent struct {
	DocumentType   string    `json:"document_type"`
	DocumentNumber string    `json:"document_number"`
	Status         string    `json:"status"`
	OccurredAt     time.Time `json:"occurred_at"`
	Description    string    `json:"description"`
}

// FocalNode is the document currently being traced.
type FocalNode struct {
	DocumentType      string          `json:"document_type"`
	DocumentTypeLabel string          `json:"document_type_label"`
	DocumentID        string          `json:"document_id"`
	DocumentNumber    string          `json:"document_number"`
	Status            string          `json:"status"`
	StatusLabel       string          `json:"status_label"`
	StatusTone        string          `json:"status_tone"`
	CounterpartyName  string          `json:"counterparty_name"`
	OutletName        string          `json:"outlet_name"`
	DocumentDate      *string         `json:"document_date"`
	TotalAmount       decimal.Decimal `json:"total_amount"`
}

// LineageSummary powers the four dynamic KPI cards.
type LineageSummary struct {
	ConnectedDocumentsCount int             `json:"connected_documents_count"`
	ConnectedBreakdownLabel string          `json:"connected_breakdown_label"`
	ThreeWayMatchStatus     string          `json:"three_way_match_status"`
	ThreeWayMatchLabel      string          `json:"three_way_match_label"`
	ThreeWayMatchSubtitle   string          `json:"three_way_match_subtitle"`
	MatchPercentage         int             `json:"match_percentage"`
	TotalProcurementAmount  decimal.Decimal `json:"total_procurement_amount"`
	BillingStatusLabel      string          `json:"billing_status_label"`
	DestinationOutletsCount int             `json:"destination_outlets_count"`
	DebitNoteTotalAmount    decimal.Decimal `json:"debit_note_total_amount"`
	WriteOffTotalAmount     decimal.Decimal `json:"write_off_total_amount"`
}

// ThreeWayMatching lists the three anchor document numbers.
type ThreeWayMatching struct {
	PurchaseOrderNumbers []string `json:"purchase_order_numbers"`
	GoodsReceiptNumbers  []string `json:"goods_receipt_numbers"`
	VendorBillNumbers    []string `json:"vendor_bill_numbers"`
}

// LineageDocument is one card inside a swimlane.
type LineageDocument struct {
	NodeKey              string          `json:"node_key"`
	DocumentType         string          `json:"document_type"`
	DocumentTypeLabel    string          `json:"document_type_label"`
	DocumentID           string          `json:"document_id"`
	DocumentNumber       string          `json:"document_number"`
	Status               string          `json:"status"`
	StatusLabel          string          `json:"status_label"`
	StatusTone           string          `json:"status_tone"`
	CounterpartyName     string          `json:"counterparty_name"`
	OutletName           string          `json:"outlet_name"`
	DocumentDate         *string         `json:"document_date"`
	TotalAmount          decimal.Decimal `json:"total_amount"`
	Description          string          `json:"description"`
	Badge                string          `json:"badge"`
	IsFocal              bool            `json:"is_focal"`
	ItemCount            int             `json:"item_count"`
	DeliverySequence     int             `json:"delivery_sequence"`
	PairedDocumentID     string          `json:"paired_document_id"`
	PairedDocumentNumber string          `json:"paired_document_number"`
	PairGroup            string          `json:"pair_group"`
	SourceOutletName     string          `json:"source_outlet_name"`
	TargetOutletName     string          `json:"target_outlet_name"`
	RelatedDocument      string          `json:"related_document"`
}

// LineageLane is one of the eight supply-chain stages.
type LineageLane struct {
	StageKey  string            `json:"stage_key"`
	Title     string            `json:"title"`
	Subtitle  string            `json:"subtitle"`
	Documents []LineageDocument `json:"documents"`
}

// ThreeWayItem compares PO, GRN and vendor bill at item level.
type ThreeWayItem struct {
	ItemCode            string               `json:"item_code"`
	ItemName            string               `json:"item_name"`
	ItemTypeLabel       string               `json:"item_type_label"`
	UnitCode            string               `json:"unit_code"`
	DeviceCodes         []string             `json:"device_codes,omitempty"`
	DeviceSerials       []string             `json:"device_serials,omitempty"`
	SourceIRNumbers     []string             `json:"source_ir_numbers"`
	SourcePRNumbers     []string             `json:"source_pr_numbers"`
	POQuantity          decimal.Decimal      `json:"po_quantity"`
	POAmount            decimal.Decimal      `json:"po_amount"`
	GRNQuantity         decimal.Decimal      `json:"grn_quantity"`
	GRNAmount           decimal.Decimal      `json:"grn_amount"`
	GRNDeliveryCount    int                  `json:"grn_delivery_count"`
	BillQuantity        decimal.Decimal      `json:"bill_quantity"`
	BillAmount          decimal.Decimal      `json:"bill_amount"`
	MatchStatus         string               `json:"match_status"`
	MatchStatusLabel    string               `json:"match_status_label"`
	DebitNoteNumber     string               `json:"debit_note_number"`
	DebitNoteAmount     decimal.Decimal      `json:"debit_note_amount"`
	PostGRNDestinations []PostGRNDestination `json:"post_grn_destinations"`
}

// PostGRNDestination is one branch distribution after goods receipt.
type PostGRNDestination struct {
	DocumentNumber string          `json:"document_number"`
	OutletName     string          `json:"outlet_name"`
	Quantity       decimal.Decimal `json:"quantity"`
}

// BranchFulfillmentItem explains IR fulfilment via Item Transit vs PR.
type BranchFulfillmentItem struct {
	IRNumber                     string          `json:"ir_number"`
	OutletName                   string          `json:"outlet_name"`
	ItemName                     string          `json:"item_name"`
	ItemCode                     string          `json:"item_code"`
	UnitCode                     string          `json:"unit_code"`
	RequestedQuantity            decimal.Decimal `json:"requested_quantity"`
	FulfilledViaTransferQuantity decimal.Decimal `json:"fulfilled_via_transfer_quantity"`
	FulfilledViaPRQuantity       decimal.Decimal `json:"fulfilled_via_pr_quantity"`
	DeliveredQuantity            decimal.Decimal `json:"delivered_quantity"`
	FulfillmentStatusLabel       string          `json:"fulfillment_status_label"`
}

// AuditEvent is one human-readable entry in the combined audit trail.
type AuditEvent struct {
	OccurredAt        time.Time `json:"occurred_at"`
	ActorName         string    `json:"actor_name"`
	DocumentType      string    `json:"document_type"`
	DocumentTypeLabel string    `json:"document_type_label"`
	DocumentNumber    string    `json:"document_number"`
	Action            string    `json:"action"`
	ActionLabel       string    `json:"action_label"`
	Summary           string    `json:"summary"`
	StatusTone        string    `json:"status_tone"`
}

// ItemMatrices groups the three lower tables.
type ItemMatrices struct {
	ThreeWayItems          []ThreeWayItem          `json:"three_way_items"`
	BranchFulfillmentItems []BranchFulfillmentItem `json:"branch_fulfillment_items"`
	AuditEvents            []AuditEvent            `json:"audit_events"`
}

type LineageResult struct {
	Root             Node             `json:"root"`
	Nodes            []Node           `json:"nodes"`
	Edges            []Edge           `json:"edges"`
	Timeline         []TimelineEvent  `json:"timeline"`
	FocalNode        FocalNode        `json:"focal_node"`
	Summary          LineageSummary   `json:"summary"`
	ThreeWayMatching ThreeWayMatching `json:"three_way_matching"`
	Lanes            []LineageLane    `json:"lanes"`
	ItemMatrices     ItemMatrices     `json:"item_matrices"`
	// JournalEntries summarizes accounting journals for documents in the
	// lineage. It is populated only when the caller holds
	// accounting:journal:read; other roles receive an empty array.
	JournalEntries []LineageJournalSummary `json:"journal_entries"`
}

// LineageJournalSummary is a compact ledger summary attached to the lineage
// payload for Finance / Super Admin users.
type LineageJournalSummary struct {
	ID                   string          `json:"id"`
	JournalNumber        string          `json:"journal_number"`
	EntryType            string          `json:"entry_type"`
	EventType            string          `json:"event_type"`
	SourceDocumentType   *string         `json:"source_document_type"`
	SourceDocumentID     *string         `json:"source_document_id"`
	SourceDocumentNumber *string         `json:"source_document_number"`
	LinkedDocumentID     *string         `json:"linked_document_id,omitempty"`
	TotalDebitAmount     decimal.Decimal `json:"total_debit_amount"`
	IsReversed           bool            `json:"is_reversed"`
	Status               string          `json:"status"`
	PostingDate          string          `json:"posting_date"`
}

type LineageFilter struct {
	DocumentType string `query:"type"`
	DocumentID   string `query:"id"`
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
