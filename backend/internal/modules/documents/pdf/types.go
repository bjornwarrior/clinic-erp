package pdf

import (
	"encoding/json"
	"time"
)

// Watermarks controls the visible DI watermark overlay. Dibatalkan and
// Digantikan are mandatory compliance marks and can never be disabled.
type Watermarks struct {
	Salinan    bool
	Dibatalkan bool
	Digantikan bool
}

// RenderInput carries all data needed to build the printable HTML document.
// Only SignatureImages and PhotoDataURI may contain internally validated
// data image URIs; every other field is treated as untrusted text and escaped
// by html/template.
type RenderInput struct {
	DocumentType    DocumentTypeInfo
	Template        TemplateInfo
	Data            DataInfo
	Snapshot        *SnapshotInfo
	VerificationURL string
	Signatures      []SignatureInfo
	SignatureImages map[string]string // slot_key -> data:image/png;base64,...
	PhotoRef        string
	PhotoDataURI    string // empty when unavailable/invalid
	Watermarks      Watermarks
	GeneratedAt     time.Time
}

// DocumentTypeInfo is the subset of documents.document_types needed for PDF.
type DocumentTypeInfo struct {
	Code               string
	Name               string
	DefaultRenderMode  string
	IsPublicVerifiable bool
}

// TemplateInfo is the subset of the rendered template needed for PDF.
type TemplateInfo struct {
	Title           string
	Subtitle        string
	HeaderText      string
	BodyIntroText   string
	BodyClosingText string
	IsNeedConsent   bool
	ConsentTitle    string
	ConsentText     string
	FooterText      string
	EndNoteText     string
	IsNeedSign      bool
	LayoutConfig    json.RawMessage
	ColumnsConfig   json.RawMessage
	Signatories     []SignatoryInfo
}

// SignatoryInfo describes one frozen signature slot.
type SignatoryInfo struct {
	SlotKey    string
	Label      string
	RoleHint   string
	IsRequired bool
	SortOrder  int
	SignerName string
}

// LabelValueInfo is a label/value pair.
type LabelValueInfo struct {
	Label string
	Value string
}

// ColumnInfo describes a table column.
type ColumnInfo struct {
	Key   string
	Label string
	Align string
}

// SectionInfo is one rendered document section.
type SectionInfo struct {
	Key     string
	Title   string
	Layout  string
	Fields  []LabelValueInfo
	Columns []ColumnInfo
	Rows    []map[string]any
	Text    string
}

// PartyInfo is a company/outlet/counterparty block.
type PartyInfo struct {
	Name      string
	LegalName string
	Address   string
	Phone     string
	Email     string
	TaxID     string
	Contact   string
}

// DataInfo is the subset of normalized document data needed for PDF.
type DataInfo struct {
	DocumentNumber string
	DocumentDate   time.Time
	StatusLabel    string
	Company        PartyInfo
	Outlet         PartyInfo
	Counterparty   *PartyInfo
	MetaFields     []LabelValueInfo
	Sections       []SectionInfo
	Columns        []ColumnInfo
	Rows           []map[string]any
	Totals         []LabelValueInfo
	Notes          string
}

// SnapshotInfo is the non-sensitive snapshot metadata printed in the PDF.
type SnapshotInfo struct {
	TemplateVersion    int
	VerificationStatus string
	ContentSHA256      string
	IssuedAt           time.Time
	PrintCount         int
}

// SignatureInfo is one recorded signature status.
type SignatureInfo struct {
	SlotKey         string
	SignerName      string
	SignerRole      string
	SignatureStatus string
	CaptureMethod   string
	Notes           string
	HasImage        bool
}
