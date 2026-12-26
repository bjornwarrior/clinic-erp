package domain

import (
	"encoding/json"
	"time"
)

// PlaceholderDef describes one allowed {{placeholder}} token for a document type.
type PlaceholderDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// ColumnDef describes one column in a document table.
type ColumnDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Align string `json:"align,omitempty"`
}

// LabelValue is a human-readable label/value pair used by meta fields & totals.
type LabelValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// PartyBlock is a human-readable company/outlet/counterparty block.
type PartyBlock struct {
	Name      string `json:"name"`
	Code      string `json:"code,omitempty"`
	LegalName string `json:"legal_name,omitempty"`
	Address   string `json:"address,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
	TaxID     string `json:"tax_id,omitempty"`
	Contact   string `json:"contact,omitempty"`
}

// DocumentSection supports key_value_2col, table, and paragraph layouts.
type DocumentSection struct {
	Key     string           `json:"key"`
	Title   string           `json:"title"`
	Layout  string           `json:"layout"`
	Fields  []LabelValue     `json:"fields,omitempty"`
	Columns []ColumnDef      `json:"columns,omitempty"`
	Rows    []map[string]any `json:"rows,omitempty"`
	Text    string           `json:"text,omitempty"`
}

// NormalizedDocumentData is the provider-independent document payload.
type NormalizedDocumentData struct {
	DocumentNumber string            `json:"document_number"`
	DocumentDate   time.Time         `json:"document_date"`
	StatusLabel    string            `json:"status_label"`
	CompanyID      int               `json:"company_id"`
	OutletID       int               `json:"outlet_id"`
	Company        PartyBlock        `json:"company"`
	Outlet         PartyBlock        `json:"outlet"`
	Counterparty   *PartyBlock       `json:"counterparty,omitempty"`
	PhotoRef       string            `json:"photo_ref,omitempty"`
	MetaFields     []LabelValue      `json:"meta_fields"`
	Sections       []DocumentSection `json:"sections,omitempty"`
	Columns        []ColumnDef       `json:"columns,omitempty"`
	Rows           []map[string]any  `json:"rows,omitempty"`
	Totals         []LabelValue      `json:"totals,omitempty"`
	Notes          string            `json:"notes,omitempty"`
	Signatories    map[string]string `json:"signatories,omitempty"`
	Placeholders   map[string]string `json:"placeholders"`
	SummaryAmount  string            `json:"summary_amount,omitempty"`
}

// DocumentType is one row of documents.document_types.
type DocumentType struct {
	ID                    int              `json:"id"`
	Code                  string           `json:"code"`
	Name                  string           `json:"name"`
	Module                string           `json:"module"`
	RequiredPermission    string           `json:"required_permission"`
	DefaultRenderMode     string           `json:"default_render_mode"`
	IsPublicVerifiable    bool             `json:"is_public_verifiable"`
	PublicMaskingPolicy   string           `json:"public_masking_policy"`
	AvailablePlaceholders []PlaceholderDef `json:"available_placeholders"`
	AvailableColumns      []ColumnDef      `json:"available_columns"`
	SupportsCopyText      bool             `json:"supports_copy_text"`
	IsSystem              bool             `json:"is_system"`
	IsActive              bool             `json:"is_active"`
	CreatedAt             time.Time        `json:"created_at"`
	UpdatedAt             time.Time        `json:"updated_at"`
}

// Signatory is one row of documents.template_signatories.
type Signatory struct {
	ID           int     `json:"id,omitempty"`
	TemplateID   int     `json:"template_id,omitempty"`
	SlotKey      string  `json:"slot_key"`
	Label        string  `json:"label"`
	RoleHint     *string `json:"role_hint"`
	SignerSource string  `json:"signer_source"`
	IsRequired   bool    `json:"is_required"`
	SortOrder    int     `json:"sort_order"`
}

// SignatoryInput is the editable signatory payload.
type SignatoryInput struct {
	SlotKey      string  `json:"slot_key"`
	Label        string  `json:"label"`
	RoleHint     *string `json:"role_hint"`
	SignerSource string  `json:"signer_source"`
	IsRequired   bool    `json:"is_required"`
	SortOrder    int     `json:"sort_order"`
}

// DocumentTemplate is one row of documents.document_templates with metadata.
type DocumentTemplate struct {
	ID                     int             `json:"id"`
	DocumentTypeID         int             `json:"document_type_id"`
	DocumentTypeCode       string          `json:"document_type_code"`
	DocumentTypeName       string          `json:"document_type_name"`
	SourceSystemTemplateID *int            `json:"source_system_template_id"`
	HasSystemUpdate        bool            `json:"has_system_update"`
	CompanyID              *int            `json:"company_id"`
	CompanyName            *string         `json:"company_name,omitempty"`
	OutletID               *int            `json:"outlet_id"`
	OutletName             *string         `json:"outlet_name,omitempty"`
	TemplateCode           string          `json:"template_code"`
	Name                   string          `json:"name"`
	Version                int             `json:"version"`
	HeaderText             *string         `json:"header_text"`
	TitleTemplate          string          `json:"title_template"`
	SubtitleTemplate       *string         `json:"subtitle_template"`
	BodyIntroText          *string         `json:"body_intro_text"`
	BodyClosingText        *string         `json:"body_closing_text"`
	IsNeedConsent          bool            `json:"is_need_consent"`
	ConsentTitle           *string         `json:"consent_title"`
	ConsentText            *string         `json:"consent_text"`
	FooterText             *string         `json:"footer_text"`
	EndNoteText            *string         `json:"end_note_text"`
	IsNeedSign             bool            `json:"is_need_sign"`
	LayoutConfig           json.RawMessage `json:"layout_config"`
	ColumnsConfig          json.RawMessage `json:"columns_config"`
	IsSystem               bool            `json:"is_system"`
	IsDefault              bool            `json:"is_default"`
	IsActive               bool            `json:"is_active"`
	EffectiveFrom          time.Time       `json:"effective_from"`
	CreatedBy              *string         `json:"created_by"`
	UpdatedBy              *string         `json:"updated_by"`
	CreatedAt              time.Time       `json:"created_at"`
	UpdatedAt              time.Time       `json:"updated_at"`
	Signatories            []Signatory     `json:"signatories"`
}

// TemplateInput is the create/update payload for a document template.
type TemplateInput struct {
	DocumentTypeCode string           `json:"document_type_code"`
	CompanyID        *int             `json:"company_id"`
	OutletID         *int             `json:"outlet_id"`
	TemplateCode     string           `json:"template_code"`
	Name             string           `json:"name"`
	HeaderText       *string          `json:"header_text"`
	TitleTemplate    string           `json:"title_template"`
	SubtitleTemplate *string          `json:"subtitle_template"`
	BodyIntroText    *string          `json:"body_intro_text"`
	BodyClosingText  *string          `json:"body_closing_text"`
	IsNeedConsent    bool             `json:"is_need_consent"`
	ConsentTitle     *string          `json:"consent_title"`
	ConsentText      *string          `json:"consent_text"`
	FooterText       *string          `json:"footer_text"`
	EndNoteText      *string          `json:"end_note_text"`
	IsNeedSign       *bool            `json:"is_need_sign"`
	LayoutConfig     json.RawMessage  `json:"layout_config"`
	ColumnsConfig    json.RawMessage  `json:"columns_config"`
	IsSystem         *bool            `json:"is_system"` // ignored; kept to prove backend forces false
	IsDefault        *bool            `json:"is_default"`
	IsActive         *bool            `json:"is_active"`
	Signatories      []SignatoryInput `json:"signatories"`
}

// DuplicateTemplateInput carries optional overrides for POST /templates/:id/duplicate.
type DuplicateTemplateInput struct {
	TemplateCode string `json:"template_code"`
	Name         string `json:"name"`
	CompanyID    *int   `json:"company_id"`
	OutletID     *int   `json:"outlet_id"`
	SetDefault   bool   `json:"is_default"`
}

// TemplateFilter filters the template list.
type TemplateFilter struct {
	DocumentTypeCode string `query:"document_type_code"`
	CompanyID        *int   `query:"company_id"`
	OutletID         *int   `query:"outlet_id"`
	IsSystem         *bool  `query:"is_system"`
	IsActive         *bool  `query:"is_active"`
	Search           string `query:"search"`
	SortBy           string `query:"sort_by"`
	SortDir          string `query:"sort_dir"`
}

// Snapshot is one row of documents.document_snapshots.
type Snapshot struct {
	ID                 string          `json:"id"`
	DocumentTypeCode   string          `json:"document_type_code"`
	SourceDocumentRef  string          `json:"source_document_ref"`
	DocumentNumber     string          `json:"document_number"`
	TemplateID         int             `json:"template_id"`
	TemplateVersion    int             `json:"template_version"`
	RenderedTemplate   json.RawMessage `json:"rendered_template"`
	RenderedData       json.RawMessage `json:"rendered_data"`
	ContentSHA256      string          `json:"content_sha256"`
	VerificationToken  *string         `json:"verification_token,omitempty"`
	VerificationStatus string          `json:"verification_status"`
	RevokedReason      *string         `json:"revoked_reason,omitempty"`
	RevokedAt          *time.Time      `json:"revoked_at,omitempty"`
	RevokedByUserID    *string         `json:"revoked_by_user_id,omitempty"`
	PDFStorageKey      *string         `json:"pdf_storage_key,omitempty"`
	PrintCount         int             `json:"print_count"`
	LastPrintedAt      *time.Time      `json:"last_printed_at,omitempty"`
	IssuedBy           *string         `json:"issued_by,omitempty"`
	IssuedAt           time.Time       `json:"issued_at"`
}

// RenderedSignatory is a signatory slot with the resolved signer name.
type RenderedSignatory struct {
	SlotKey      string `json:"slot_key"`
	Label        string `json:"label"`
	RoleHint     string `json:"role_hint"`
	SignerSource string `json:"signer_source"`
	IsRequired   bool   `json:"is_required"`
	SortOrder    int    `json:"sort_order"`
	SignerName   string `json:"signer_name"`
}

// RenderedTemplate is the immutable template snapshot embedded in documents.
type RenderedTemplate struct {
	ID              int                 `json:"id"`
	TemplateCode    string              `json:"template_code"`
	Name            string              `json:"name"`
	Version         int                 `json:"version"`
	IsSystem        bool                `json:"is_system"`
	CompanyID       *int                `json:"company_id"`
	OutletID        *int                `json:"outlet_id"`
	HeaderText      string              `json:"header_text"`
	Title           string              `json:"title"`
	Subtitle        string              `json:"subtitle"`
	BodyIntroText   string              `json:"body_intro_text"`
	BodyClosingText string              `json:"body_closing_text"`
	IsNeedConsent   bool                `json:"is_need_consent"`
	ConsentTitle    string              `json:"consent_title"`
	ConsentText     string              `json:"consent_text"`
	FooterText      string              `json:"footer_text"`
	EndNoteText     string              `json:"end_note_text"`
	IsNeedSign      bool                `json:"is_need_sign"`
	LayoutConfig    json.RawMessage     `json:"layout_config"`
	ColumnsConfig   json.RawMessage     `json:"columns_config"`
	Signatories     []RenderedSignatory `json:"signatories"`
}

// SnapshotMeta is the non-sensitive snapshot metadata returned by internal APIs.
type SnapshotMeta struct {
	ID                 string     `json:"id"`
	DocumentNumber     string     `json:"document_number"`
	TemplateID         int        `json:"template_id"`
	TemplateVersion    int        `json:"template_version"`
	VerificationStatus string     `json:"verification_status"`
	VerificationURL    string     `json:"verification_url,omitempty"`
	IssuedAt           time.Time  `json:"issued_at"`
	PrintCount         int        `json:"print_count"`
	LastPrintedAt      *time.Time `json:"last_printed_at,omitempty"`
	IsCopy             bool       `json:"is_copy"`
	ContentSHA256      string     `json:"content_sha256,omitempty"`
	IssuedBy           *string    `json:"issued_by,omitempty"`
}

// SignatureCompletionSummary is the slot completeness summary returned on
// document render responses.
type SignatureCompletionSummary struct {
	PendingCount      int    `json:"pending_count"`
	SignedCount       int    `json:"signed_count"`
	RefusedCount      int    `json:"refused_count"`
	RequiredRemaining int    `json:"required_remaining"`
	CompletionStatus  string `json:"completion_status"`
}

// RenderResponse is the unified render/snapshot/preview response.
type RenderResponse struct {
	DocumentType      DocumentType                `json:"document_type"`
	ResolvedTemplate  RenderedTemplate            `json:"resolved_template"`
	Data              NormalizedDocumentData      `json:"data"`
	CopyText          string                      `json:"copy_text"`
	SnapshotMeta      *SnapshotMeta               `json:"snapshot_meta,omitempty"`
	VerificationURL   string                      `json:"verification_url,omitempty"`
	Signatures        []SignatureRecord           `json:"signatures,omitempty"`
	IsCopy            bool                        `json:"is_copy"`
	PendingCount      int                         `json:"pending_count"`
	SignedCount       int                         `json:"signed_count"`
	RefusedCount      int                         `json:"refused_count"`
	RequiredRemaining int                         `json:"required_remaining"`
	CompletionStatus  string                      `json:"completion_status"`
	CompletionSummary *SignatureCompletionSummary `json:"completion_summary,omitempty"`
}

// SignatureRecord is one row of documents.document_signatures.
type SignatureRecord struct {
	ID                string    `json:"id"`
	SnapshotID        string    `json:"snapshot_id"`
	SlotKey           string    `json:"slot_key"`
	SignerUserID      *string   `json:"signer_user_id,omitempty"`
	AssignedUserID    *string   `json:"assigned_user_id,omitempty"`
	CapturedByUserID  *string   `json:"captured_by_user_id,omitempty"`
	CapturedByName    string    `json:"captured_by_name,omitempty"`
	SigningMode       string    `json:"signing_mode"`
	CaptureMethod     *string   `json:"capture_method,omitempty"`
	SignerName        string    `json:"signer_name"`
	SignerRole        string    `json:"signer_role,omitempty"`
	SignatureStatus   string    `json:"signature_status"`
	ConsentAccepted   bool      `json:"consent_accepted"`
	SignatureImageKey *string   `json:"-"`
	HasImage          bool      `json:"has_image"`
	SignatureSHA256   *string   `json:"signature_sha256,omitempty"`
	ActorIPHash       *string   `json:"-"`
	Notes             string    `json:"notes,omitempty"`
	SignedAt          time.Time `json:"signed_at"`
}

// RecordSignatureInput is the payload for recording a signatory status.
// For SIGNED captures the raw image bytes are provided out-of-band via
// ImageData (multipart file field) and validated/normalized by the service.
type RecordSignatureInput struct {
	SlotKey         string `json:"slot_key"`
	SignatureStatus string `json:"signature_status"`
	SigningMode     string `json:"signing_mode"`
	CaptureMethod   string `json:"capture_method"`
	SignerName      string `json:"signer_name"`
	SignerRole      string `json:"signer_role"`
	ConsentAccepted *bool  `json:"consent_accepted"`
	Notes           string `json:"notes"`
	ImageData       []byte `json:"-"`
	HasImageFile    bool   `json:"-"`
}

// SignatureImage is the private PNG binary served by the RBAC proxy endpoint.
type SignatureImage struct {
	SignatureID string
	PNG         []byte
}

// AssignSignatoryInput is the payload for PUT /snapshots/:id/signatories/:slotKey.
type AssignSignatoryInput struct {
	AssignedUserID *string `json:"assigned_user_id"`
	EmployeeID     *string `json:"employee_id"`
	SignerName     string  `json:"signer_name"`
	SignerRole     string  `json:"signer_role"`
}

// SignerOption is one compact AJAX signer-search result (anti excess PII).
type SignerOption struct {
	EmployeeID     string  `json:"employee_id"`
	UserID         *string `json:"user_id"`
	FullName       string  `json:"full_name"`
	EmployeeNumber string  `json:"employee_number"`
	PositionName   string  `json:"position_name"`
	DepartmentName string  `json:"department_name"`
	OutletName     string  `json:"outlet_name"`
	HasERPAccount  bool    `json:"has_erp_account"`
	RoleBadge      string  `json:"role_badge"`
	IsActive       bool    `json:"is_active"`
}

// SignerSearchFilter holds the validated AJAX signer-search query parameters.
type SignerSearchFilter struct {
	Query        string
	SignerSource string
	CompanyID    int
	OutletID     int
	StrictRole   bool
	Limit        int
	Offset       int
	Page         int
}

// PendingSignatureItem is the anti-leak inbox row for "Tanda Tangan Saya".
type PendingSignatureItem struct {
	SnapshotID        string    `json:"snapshot_id"`
	DocumentTypeCode  string    `json:"document_type_code"`
	DocumentTypeName  string    `json:"document_type_name"`
	Module            string    `json:"module"`
	DocumentNumber    string    `json:"document_number"`
	SourceDocumentRef string    `json:"source_document_ref"`
	SlotKey           string    `json:"slot_key"`
	SlotLabel         string    `json:"slot_label"`
	IsRequired        bool      `json:"is_required"`
	CompanyName       string    `json:"company_name"`
	OutletName        string    `json:"outlet_name"`
	IssuedAt          time.Time `json:"issued_at"`
	SignerName        string    `json:"signer_name"`
	SignerRole        string    `json:"signer_role"`
}

// PendingSignatureFilter holds the inbox filter/pagination parameters.
type PendingSignatureFilter struct {
	Query   string
	DocType string
	Module  string
	Page    int
	Limit   int
}

// PendingSignatureSummary is returned in the inbox pagination metadata.
type PendingSignatureSummary struct {
	PendingCount  int64 `json:"pending_count"`
	RequiredCount int64 `json:"required_count"`
	OptionalCount int64 `json:"optional_count"`
}

// PendingSlotSeed is one slot initialized to PENDING on snapshot creation.
type PendingSlotSeed struct {
	SlotKey    string
	SignerName string
	SignerRole string
}

// AccessLogInput is one audit row in documents.document_access_logs.
type AccessLogInput struct {
	DocumentTypeCode  string
	SourceDocumentRef *string
	SnapshotID        *string
	TemplateID        *int
	Action            string
	IsCopy            bool
	ActorUserID       *string
	ActorIPHash       *string
	UserAgent         *string
	Notes             *string
}

// ActorContext carries the authenticated user for internal document actions.
type ActorContext struct {
	UserID         string
	Username       string
	OutletID       *int
	EffectiveScope string
	Roles          []string
	EmployeeID     string
	IsFinance      bool
	CanReadPII     bool
	IsExternal     bool
}

// PublicSignatoryItem is the public allowlist signatory shape.
type PublicSignatoryItem struct {
	Label  string `json:"label"`
	Name   string `json:"name"`
	Role   string `json:"role,omitempty"`
	Status string `json:"status"`
}

// PublicVerificationDTO is the strict public verification allowlist.
type PublicVerificationDTO struct {
	VerificationStatus string                `json:"verification_status"`
	StatusLabel        string                `json:"status_label"`
	DocumentTypeName   string                `json:"document_type_name"`
	DocumentNumber     string                `json:"document_number"`
	CompanyName        string                `json:"company_name"`
	OutletName         string                `json:"outlet_name,omitempty"`
	IssuedDate         string                `json:"issued_date"`
	TemplateVersion    int                   `json:"template_version"`
	FingerprintShort   string                `json:"fingerprint_short"`
	SummaryAmount      string                `json:"summary_amount,omitempty"`
	RevokedReason      string                `json:"revoked_reason,omitempty"`
	RevokedDate        string                `json:"revoked_date,omitempty"`
	Signatories        []PublicSignatoryItem `json:"signatories,omitempty"`
	VerifiedAt         time.Time             `json:"verified_at"`
}

// PublicSnapshotRow is the repository projection for public QR verification.
type PublicSnapshotRow struct {
	Snapshot
	DocumentTypeName    string
	IsPublicVerifiable  bool
	PublicMaskingPolicy string
	DefaultRenderMode   string
}

// AccessLogFilter is reserved for future audit listing endpoints.
type AccessLogFilter struct {
	DocumentTypeCode  string
	SourceDocumentRef string
	Action            string
}
