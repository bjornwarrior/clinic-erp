package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

var (
	ErrNotFound     = errors.New("dokumen tidak ditemukan")
	ErrInvalidInput = errors.New("data dokumen tidak valid")
	ErrInvalidState = errors.New("status dokumen tidak mengizinkan aksi ini")
)

type DBTX = dbtx.DBTX

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() DBTX { return r.db }

func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

const defaultLayoutJSON = `{
	"paper_size": "A4",
	"orientation": "portrait",
	"margin_mm": {"top": 12, "right": 12, "bottom": 12, "left": 12},
	"show_logo": true,
	"show_company_header": true,
	"show_qr_verification": true,
	"show_page_number": true,
	"show_printed_meta": true,
	"show_copy_watermark": true
}`

// -----------------------------------------------------------------------------
// Document types
// -----------------------------------------------------------------------------

const typeColumns = `SELECT id, code, name, module, required_permission, default_render_mode,
	is_public_verifiable, public_masking_policy, available_placeholders, available_columns,
	supports_copy_text, is_system, is_active, created_at, updated_at
	FROM documents.document_types`

func scanType(row interface{ Scan(dest ...any) error }) (*domain.DocumentType, error) {
	var t domain.DocumentType
	var placeholdersRaw, columnsRaw []byte
	if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.Module, &t.RequiredPermission, &t.DefaultRenderMode,
		&t.IsPublicVerifiable, &t.PublicMaskingPolicy, &placeholdersRaw, &columnsRaw,
		&t.SupportsCopyText, &t.IsSystem, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	if len(placeholdersRaw) > 0 {
		if err := json.Unmarshal(placeholdersRaw, &t.AvailablePlaceholders); err != nil {
			return nil, fmt.Errorf("parse available_placeholders: %w", err)
		}
	}
	if len(columnsRaw) > 0 {
		if err := json.Unmarshal(columnsRaw, &t.AvailableColumns); err != nil {
			return nil, fmt.Errorf("parse available_columns: %w", err)
		}
	}
	if t.AvailablePlaceholders == nil {
		t.AvailablePlaceholders = []domain.PlaceholderDef{}
	}
	if t.AvailableColumns == nil {
		t.AvailableColumns = []domain.ColumnDef{}
	}
	return &t, nil
}

func (r *Repository) ListTypes(ctx context.Context) ([]domain.DocumentType, error) {
	rows, err := r.db.Query(ctx, typeColumns+` WHERE is_active = TRUE ORDER BY module, name, id`)
	if err != nil {
		return nil, fmt.Errorf("daftar jenis dokumen: %w", err)
	}
	defer rows.Close()
	out := make([]domain.DocumentType, 0)
	for rows.Next() {
		t, err := scanType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *Repository) GetTypeByCode(ctx context.Context, exec DBTX, code string) (*domain.DocumentType, error) {
	row := exec.QueryRow(ctx, typeColumns+` WHERE code = $1 AND is_active = TRUE`, strings.ToUpper(strings.TrimSpace(code)))
	t, err := scanType(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil jenis dokumen: %w", err)
	}
	return t, nil
}

// -----------------------------------------------------------------------------
// Templates
// -----------------------------------------------------------------------------

const templateSelect = `SELECT t.id, t.document_type_id, dt.code, dt.name,
	t.source_system_template_id,
	CASE WHEN t.source_system_template_id IS NOT NULL AND st.version > t.version THEN TRUE ELSE FALSE END,
	t.company_id, c.name, t.outlet_id, o.name,
	t.template_code, t.name, t.version,
	t.header_text, t.title_template, t.subtitle_template, t.body_intro_text, t.body_closing_text,
	t.is_need_consent, t.consent_title, t.consent_text, t.footer_text, t.end_note_text, t.is_need_sign,
	t.layout_config, t.columns_config,
	t.is_system, t.is_default, t.is_active, t.effective_from,
	t.created_by::text, t.updated_by::text, t.created_at, t.updated_at
	FROM documents.document_templates t
	JOIN documents.document_types dt ON dt.id = t.document_type_id
	LEFT JOIN documents.document_templates st ON st.id = t.source_system_template_id
	LEFT JOIN master.companies c ON c.id = t.company_id
	LEFT JOIN master.outlets o ON o.id = t.outlet_id`

func scanTemplate(row interface{ Scan(dest ...any) error }) (*domain.DocumentTemplate, error) {
	var t domain.DocumentTemplate
	var layoutRaw, columnsRaw []byte
	if err := row.Scan(&t.ID, &t.DocumentTypeID, &t.DocumentTypeCode, &t.DocumentTypeName,
		&t.SourceSystemTemplateID, &t.HasSystemUpdate,
		&t.CompanyID, &t.CompanyName, &t.OutletID, &t.OutletName,
		&t.TemplateCode, &t.Name, &t.Version,
		&t.HeaderText, &t.TitleTemplate, &t.SubtitleTemplate, &t.BodyIntroText, &t.BodyClosingText,
		&t.IsNeedConsent, &t.ConsentTitle, &t.ConsentText, &t.FooterText, &t.EndNoteText, &t.IsNeedSign,
		&layoutRaw, &columnsRaw,
		&t.IsSystem, &t.IsDefault, &t.IsActive, &t.EffectiveFrom,
		&t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.LayoutConfig = json.RawMessage(layoutRaw)
	t.ColumnsConfig = json.RawMessage(columnsRaw)
	if t.Signatories == nil {
		t.Signatories = []domain.Signatory{}
	}
	return &t, nil
}

func (r *Repository) loadSignatories(ctx context.Context, exec DBTX, templateID int) ([]domain.Signatory, error) {
	rows, err := exec.Query(ctx, `SELECT id, template_id, slot_key, label, role_hint, signer_source, is_required, sort_order
		FROM documents.template_signatories WHERE template_id = $1 ORDER BY sort_order, id`, templateID)
	if err != nil {
		return nil, fmt.Errorf("ambil tanda tangan template: %w", err)
	}
	defer rows.Close()
	out := make([]domain.Signatory, 0)
	for rows.Next() {
		var s domain.Signatory
		if err := rows.Scan(&s.ID, &s.TemplateID, &s.SlotKey, &s.Label, &s.RoleHint, &s.SignerSource, &s.IsRequired, &s.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// LoadSignatories exposes signatory loading for service-level list enrichment.
func (r *Repository) LoadSignatories(ctx context.Context, exec DBTX, templateID int) ([]domain.Signatory, error) {
	return r.loadSignatories(ctx, exec, templateID)
}

func (r *Repository) OutletBelongsToCompany(ctx context.Context, exec DBTX, companyID, outletID int) (bool, error) {
	var ok bool
	err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM master.outlets WHERE id = $1 AND company_id = $2)`, outletID, companyID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("validasi cabang perusahaan: %w", err)
	}
	return ok, nil
}

var templateSortColumns = map[string]string{
	"name":               "t.name",
	"template_code":      "t.template_code",
	"document_type_code": "dt.code",
	"document_type_name": "dt.name",
	"version":            "t.version",
	"is_system":          "t.is_system",
	"is_default":         "t.is_default",
	"is_active":          "t.is_active",
	"effective_from":     "t.effective_from",
	"created_at":         "t.created_at",
	"updated_at":         "t.updated_at",
}

func (r *Repository) ListTemplates(ctx context.Context, f domain.TemplateFilter) ([]domain.DocumentTemplate, error) {
	conditions := []string{"1 = 1"}
	args := make([]any, 0)
	add := func(cond string, val any) {
		args = append(args, val)
		conditions = append(conditions, fmt.Sprintf(cond, fmt.Sprintf("$%d", len(args))))
	}
	if code := strings.ToUpper(strings.TrimSpace(f.DocumentTypeCode)); code != "" {
		add("dt.code = %s", code)
	}
	if f.CompanyID != nil {
		add("t.company_id = %s", *f.CompanyID)
	}
	if f.OutletID != nil {
		add("t.outlet_id = %s", *f.OutletID)
	}
	if f.IsSystem != nil {
		add("t.is_system = %s", *f.IsSystem)
	}
	if f.IsActive != nil {
		add("t.is_active = %s", *f.IsActive)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		pattern := "%" + queryutil.EscapeLikePattern(search) + "%"
		add("(t.name ILIKE %s OR t.template_code ILIKE %s OR dt.name ILIKE %s)", pattern)
		// The same placeholder is referenced three times; append pattern only once.
		// Replace the last condition with a version using the same parameter index.
		idx := len(args)
		conditions[len(conditions)-1] = fmt.Sprintf("(t.name ILIKE $%d OR t.template_code ILIKE $%d OR dt.name ILIKE $%d)", idx, idx, idx)
	}
	col, dir := queryutil.SanitizeSort(f.SortBy, f.SortDir, templateSortColumns, "dt.code")
	// Put system templates first within the same type for predictable ordering.
	query := templateSelect + " WHERE " + strings.Join(conditions, " AND ") +
		" ORDER BY dt.code ASC, " + col + " " + dir + ", t.id ASC"
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar template dokumen: %w", err)
	}
	defer rows.Close()
	out := make([]domain.DocumentTemplate, 0)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *Repository) GetTemplate(ctx context.Context, exec DBTX, id int) (*domain.DocumentTemplate, error) {
	row := exec.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, id)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil template dokumen: %w", err)
	}
	signs, err := r.loadSignatories(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	t.Signatories = signs
	return t, nil
}

// InsertTemplate inserts a custom template (is_system is always false here) and
// returns the new identity id.
func (r *Repository) InsertTemplate(ctx context.Context, exec DBTX, input domain.TemplateInput, documentTypeID int, actorID string, sourceSystemTemplateID *int) (int, error) {
	layout := input.LayoutConfig
	if len(layout) == 0 {
		layout = json.RawMessage(defaultLayoutJSON)
	}
	columns := input.ColumnsConfig
	if len(columns) == 0 {
		columns = json.RawMessage(`[]`)
	}
	isNeedSign := true
	if input.IsNeedSign != nil {
		isNeedSign = *input.IsNeedSign
	}
	isDefault := false
	if input.IsDefault != nil {
		isDefault = *input.IsDefault
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id int
	err := exec.QueryRow(ctx, `INSERT INTO documents.document_templates
		(document_type_id, source_system_template_id, company_id, outlet_id, template_code, name, version,
		 header_text, title_template, subtitle_template, body_intro_text, body_closing_text,
		 is_need_consent, consent_title, consent_text, footer_text, end_note_text, is_need_sign,
		 layout_config, columns_config, is_system, is_default, is_active, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, 1,
		 $7, $8, $9, $10, $11,
		 $12, $13, $14, $15, $16, $17,
		 $18::jsonb, $19::jsonb, FALSE, $20, $21, NULLIF($22, '')::uuid, NULLIF($22, '')::uuid)
		RETURNING id`,
		documentTypeID, sourceSystemTemplateID, input.CompanyID, input.OutletID, input.TemplateCode, input.Name,
		input.HeaderText, input.TitleTemplate, input.SubtitleTemplate, input.BodyIntroText, input.BodyClosingText,
		input.IsNeedConsent, input.ConsentTitle, input.ConsentText, input.FooterText, input.EndNoteText, isNeedSign,
		string(layout), string(columns), isDefault, isActive, actorID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("simpan template dokumen: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateTemplate(ctx context.Context, exec DBTX, id int, input domain.TemplateInput, actorID string) error {
	layout := input.LayoutConfig
	if len(layout) == 0 {
		layout = json.RawMessage(defaultLayoutJSON)
	}
	columns := input.ColumnsConfig
	if len(columns) == 0 {
		columns = json.RawMessage(`[]`)
	}
	isNeedSign := true
	if input.IsNeedSign != nil {
		isNeedSign = *input.IsNeedSign
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	tag, err := exec.Exec(ctx, `UPDATE documents.document_templates SET
		company_id = $2, outlet_id = $3, template_code = $4, name = $5,
		header_text = $6, title_template = $7, subtitle_template = $8,
		body_intro_text = $9, body_closing_text = $10,
		is_need_consent = $11, consent_title = $12, consent_text = $13,
		footer_text = $14, end_note_text = $15, is_need_sign = $16,
		layout_config = $17::jsonb, columns_config = $18::jsonb,
		is_active = $19, updated_by = NULLIF($20, '')::uuid, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND is_system = FALSE`,
		id, input.CompanyID, input.OutletID, input.TemplateCode, input.Name,
		input.HeaderText, input.TitleTemplate, input.SubtitleTemplate,
		input.BodyIntroText, input.BodyClosingText,
		input.IsNeedConsent, input.ConsentTitle, input.ConsentText,
		input.FooterText, input.EndNoteText, isNeedSign,
		string(layout), string(columns), isActive, actorID)
	if err != nil {
		return fmt.Errorf("ubah template dokumen: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ReplaceSignatories(ctx context.Context, exec DBTX, templateID int, signs []domain.SignatoryInput) error {
	if _, err := exec.Exec(ctx, `DELETE FROM documents.template_signatories WHERE template_id = $1`, templateID); err != nil {
		return fmt.Errorf("hapus tanda tangan lama: %w", err)
	}
	for i, s := range signs {
		order := s.SortOrder
		if order <= 0 {
			order = i + 1
		}
		if _, err := exec.Exec(ctx, `INSERT INTO documents.template_signatories
			(template_id, slot_key, label, role_hint, signer_source, is_required, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			templateID, s.SlotKey, s.Label, s.RoleHint, s.SignerSource, s.IsRequired, order); err != nil {
			return fmt.Errorf("simpan tanda tangan template: %w", err)
		}
	}
	return nil
}

func (r *Repository) SetDefault(ctx context.Context, exec DBTX, id int) error {
	var documentTypeID int
	var companyID, outletID *int
	if err := exec.QueryRow(ctx, `SELECT document_type_id, company_id, outlet_id FROM documents.document_templates WHERE id = $1 AND is_active = TRUE`, id).Scan(&documentTypeID, &companyID, &outletID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("cari template default: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
		WHERE document_type_id = $1
		  AND COALESCE(company_id, 0) = COALESCE($2::int, 0)
		  AND COALESCE(outlet_id, 0) = COALESCE($3::int, 0)
		  AND is_default = TRUE AND id <> $4`, documentTypeID, companyID, outletID, id); err != nil {
		return fmt.Errorf("lepas default lama: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = TRUE, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, id); err != nil {
		return fmt.Errorf("tetapkan default baru: %w", err)
	}
	return nil
}

// RestoreSystemDefault deactivates a custom template and re-enables the system
// template as the global default for the same document type.
func (r *Repository) RestoreSystemDefault(ctx context.Context, exec DBTX, customID int) (int, error) {
	var documentTypeID int
	var isSystem bool
	var companyID, outletID *int
	if err := exec.QueryRow(ctx, `SELECT document_type_id, is_system, company_id, outlet_id FROM documents.document_templates WHERE id = $1`, customID).Scan(&documentTypeID, &isSystem, &companyID, &outletID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("cari template kustom: %w", err)
	}
	if isSystem {
		return 0, fmt.Errorf("%w: template bawaan sistem tidak dapat dikembalikan", ErrInvalidState)
	}
	var systemID int
	if err := exec.QueryRow(ctx, `SELECT id FROM documents.document_templates WHERE document_type_id = $1 AND is_system = TRUE LIMIT 1`, documentTypeID).Scan(&systemID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("cari template sistem: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = FALSE, is_active = FALSE, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, customID); err != nil {
		return 0, fmt.Errorf("nonaktifkan template kustom: %w", err)
	}
	// Release the default in the custom template's scope.
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
		WHERE document_type_id = $1
		  AND COALESCE(company_id, 0) = COALESCE($2::int, 0)
		  AND COALESCE(outlet_id, 0) = COALESCE($3::int, 0)
		  AND is_default = TRUE`, documentTypeID, companyID, outletID); err != nil {
		return 0, fmt.Errorf("lepas default kustom lain: %w", err)
	}
	// The system template lives in the global scope; release any competing
	// global default before re-enabling it.
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
		WHERE document_type_id = $1 AND company_id IS NULL AND outlet_id IS NULL
		  AND is_default = TRUE AND id <> $2`, documentTypeID, systemID); err != nil {
		return 0, fmt.Errorf("lepas default global lain: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE documents.document_templates
		SET is_default = TRUE, is_active = TRUE, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, systemID); err != nil {
		return 0, fmt.Errorf("aktifkan default sistem: %w", err)
	}
	return systemID, nil
}

func (r *Repository) DeleteTemplate(ctx context.Context, exec DBTX, id int) (bool, error) {
	// If the template has never been used in a snapshot, delete permanently.
	var snapshotCount int
	if err := exec.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_snapshots WHERE template_id = $1`, id).Scan(&snapshotCount); err != nil {
		return false, fmt.Errorf("cek snapshot template: %w", err)
	}
	if snapshotCount > 0 {
		tag, err := exec.Exec(ctx, `UPDATE documents.document_templates SET is_active = FALSE, is_default = FALSE, updated_at = CURRENT_TIMESTAMP WHERE id = $1 AND is_system = FALSE`, id)
		if err != nil {
			return false, fmt.Errorf("nonaktifkan template dokumen: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return false, ErrNotFound
		}
		return false, nil
	}
	tag, err := exec.Exec(ctx, `DELETE FROM documents.document_templates WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return false, fmt.Errorf("hapus template dokumen: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, ErrNotFound
	}
	return true, nil
}

// ResolveTemplate implements the tiered resolution:
// outlet+company -> company -> global custom -> global system.
func (r *Repository) ResolveTemplate(ctx context.Context, exec DBTX, docTypeCode string, companyID, outletID int) (*domain.DocumentTemplate, error) {
	row := exec.QueryRow(ctx, templateSelect+`
		WHERE dt.code = $1 AND t.is_active = TRUE AND dt.is_active = TRUE
		  AND (
			(t.is_system = FALSE AND t.company_id = $2 AND t.outlet_id = $3)
			OR (t.is_system = FALSE AND t.company_id = $2 AND t.outlet_id IS NULL)
			OR (t.is_system = FALSE AND t.company_id IS NULL AND t.outlet_id IS NULL)
			OR (t.is_system = TRUE AND t.company_id IS NULL AND t.outlet_id IS NULL)
		  )
		ORDER BY
		  CASE
			WHEN t.is_system = FALSE AND t.company_id = $2 AND t.outlet_id = $3 THEN 1
			WHEN t.is_system = FALSE AND t.company_id = $2 AND t.outlet_id IS NULL THEN 2
			WHEN t.is_system = FALSE AND t.company_id IS NULL AND t.outlet_id IS NULL THEN 3
			ELSE 4
		  END ASC,
		  t.is_default DESC,
		  t.effective_from DESC,
		  t.id DESC
		LIMIT 1`, strings.ToUpper(strings.TrimSpace(docTypeCode)), companyID, outletID)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("resolusi template dokumen: %w", err)
	}
	signs, err := r.loadSignatories(ctx, exec, t.ID)
	if err != nil {
		return nil, err
	}
	t.Signatories = signs
	return t, nil
}

// -----------------------------------------------------------------------------
// Snapshots
// -----------------------------------------------------------------------------

const snapshotColumns = `SELECT id::text, document_type_code, source_document_ref, document_number,
	template_id, template_version, rendered_template, rendered_data, content_sha256,
	verification_token, verification_status, revoked_reason, revoked_at,
	revoked_by_user_id::text, pdf_storage_key, print_count, last_printed_at, issued_by::text, issued_at
	FROM documents.document_snapshots`

func scanSnapshot(row interface{ Scan(dest ...any) error }) (*domain.Snapshot, error) {
	var s domain.Snapshot
	var templateRaw, dataRaw []byte
	if err := row.Scan(&s.ID, &s.DocumentTypeCode, &s.SourceDocumentRef, &s.DocumentNumber,
		&s.TemplateID, &s.TemplateVersion, &templateRaw, &dataRaw, &s.ContentSHA256,
		&s.VerificationToken, &s.VerificationStatus, &s.RevokedReason, &s.RevokedAt,
		&s.RevokedByUserID, &s.PDFStorageKey, &s.PrintCount, &s.LastPrintedAt, &s.IssuedBy, &s.IssuedAt); err != nil {
		return nil, err
	}
	s.RenderedTemplate = json.RawMessage(templateRaw)
	s.RenderedData = json.RawMessage(dataRaw)
	return &s, nil
}

func (r *Repository) GetSnapshotByKey(ctx context.Context, exec DBTX, docType, sourceRef string, templateID, templateVersion int) (*domain.Snapshot, error) {
	row := exec.QueryRow(ctx, snapshotColumns+`
		WHERE document_type_code = $1 AND source_document_ref = $2
		  AND template_id = $3 AND template_version = $4`, docType, sourceRef, templateID, templateVersion)
	s, err := scanSnapshot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil snapshot dokumen: %w", err)
	}
	return s, nil
}

func (r *Repository) GetLatestSnapshot(ctx context.Context, exec DBTX, docType, sourceRef string) (*domain.Snapshot, error) {
	row := exec.QueryRow(ctx, snapshotColumns+`
		WHERE document_type_code = $1 AND source_document_ref = $2
		ORDER BY issued_at DESC, id DESC LIMIT 1`, docType, sourceRef)
	s, err := scanSnapshot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil snapshot terbaru: %w", err)
	}
	return s, nil
}

func (r *Repository) SupersedeActiveSnapshots(ctx context.Context, exec DBTX, docType, sourceRef string) error {
	_, err := exec.Exec(ctx, `UPDATE documents.document_snapshots
		SET verification_status = 'SUPERSEDED'
		WHERE document_type_code = $1 AND source_document_ref = $2
		  AND verification_status = 'ACTIVE'`, docType, sourceRef)
	if err != nil {
		return fmt.Errorf("tandai snapshot lama digantikan: %w", err)
	}
	return nil
}

func (r *Repository) InsertSnapshot(ctx context.Context, exec DBTX, s *domain.Snapshot) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	err := exec.QueryRow(ctx, `INSERT INTO documents.document_snapshots
		(id, document_type_code, source_document_ref, document_number, template_id, template_version,
		 rendered_template, rendered_data, content_sha256, verification_token, verification_status, issued_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9, $10, $11, NULLIF($12, '')::uuid)
		RETURNING issued_at`,
		s.ID, s.DocumentTypeCode, s.SourceDocumentRef, s.DocumentNumber, s.TemplateID, s.TemplateVersion,
		string(s.RenderedTemplate), string(s.RenderedData), s.ContentSHA256, s.VerificationToken,
		s.VerificationStatus, ptrString(s.IssuedBy)).Scan(&s.IssuedAt)
	if err != nil {
		return fmt.Errorf("simpan snapshot dokumen: %w", err)
	}
	return nil
}

func (r *Repository) RevokeActiveSnapshots(ctx context.Context, exec DBTX, docType, sourceRef, reason, actorID string) error {
	_, err := exec.Exec(ctx, `UPDATE documents.document_snapshots
		SET verification_status = 'REVOKED',
		    revoked_reason = $3,
		    revoked_at = CURRENT_TIMESTAMP,
		    revoked_by_user_id = NULLIF($4, '')::uuid
		WHERE document_type_code = $1 AND source_document_ref = $2
		  AND verification_status IN ('ACTIVE', 'SUPERSEDED')`, docType, sourceRef, reason, actorID)
	if err != nil {
		return fmt.Errorf("cabut snapshot dokumen: %w", err)
	}
	return nil
}

func (r *Repository) IncrementSnapshotPrint(ctx context.Context, exec DBTX, snapshotID string) error {
	_, err := exec.Exec(ctx, `UPDATE documents.document_snapshots
		SET print_count = print_count + 1, last_printed_at = CURRENT_TIMESTAMP
		WHERE id = $1::uuid`, snapshotID)
	if err != nil {
		return fmt.Errorf("catat cetak snapshot: %w", err)
	}
	return nil
}

func (r *Repository) GetSnapshotForPublicVerify(ctx context.Context, exec DBTX, token string) (*domain.PublicSnapshotRow, error) {
	row := exec.QueryRow(ctx, `SELECT s.id::text, s.document_type_code, s.source_document_ref, s.document_number,
		s.template_id, s.template_version, s.rendered_template, s.rendered_data, s.content_sha256,
		s.verification_token, s.verification_status, s.revoked_reason, s.revoked_at,
		s.revoked_by_user_id::text, s.pdf_storage_key, s.print_count, s.last_printed_at,
		s.issued_by::text, s.issued_at,
		dt.name, dt.is_public_verifiable, dt.public_masking_policy, dt.default_render_mode
		FROM documents.document_snapshots s
		JOIN documents.document_types dt ON dt.code = s.document_type_code
		WHERE s.verification_token = $1
		  AND dt.is_public_verifiable = TRUE
		  AND dt.is_active = TRUE`, token)
	var out domain.PublicSnapshotRow
	var templateRaw, dataRaw []byte
	if err := row.Scan(&out.ID, &out.DocumentTypeCode, &out.SourceDocumentRef, &out.DocumentNumber,
		&out.TemplateID, &out.TemplateVersion, &templateRaw, &dataRaw, &out.ContentSHA256,
		&out.VerificationToken, &out.VerificationStatus, &out.RevokedReason, &out.RevokedAt,
		&out.RevokedByUserID, &out.PDFStorageKey, &out.PrintCount, &out.LastPrintedAt,
		&out.IssuedBy, &out.IssuedAt,
		&out.DocumentTypeName, &out.IsPublicVerifiable, &out.PublicMaskingPolicy, &out.DefaultRenderMode); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("verifikasi snapshot publik: %w", err)
	}
	out.RenderedTemplate = json.RawMessage(templateRaw)
	out.RenderedData = json.RawMessage(dataRaw)
	return &out, nil
}

func (r *Repository) GetSnapshotByID(ctx context.Context, exec DBTX, id string) (*domain.Snapshot, error) {
	row := exec.QueryRow(ctx, snapshotColumns+` WHERE id = $1::uuid`, strings.TrimSpace(id))
	s, err := scanSnapshot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil snapshot dokumen: %w", err)
	}
	return s, nil
}

// -----------------------------------------------------------------------------
// Digital signatures (Fase 1B + Fase 2A)
// -----------------------------------------------------------------------------

const signatureSelectColumns = `id::text, snapshot_id::text, slot_key, signer_user_id::text,
	assigned_user_id::text, captured_by_user_id::text, signing_mode, capture_method,
	signer_name, COALESCE(signer_role,''), signature_status, consent_accepted,
	signature_image_key, NULLIF(BTRIM(signature_sha256), ''), NULLIF(BTRIM(actor_ip_hash), ''),
	COALESCE(notes,''), signed_at`

const signatureColumns = `SELECT ` + signatureSelectColumns + `
	FROM documents.document_signatures`

func scanSignature(row interface{ Scan(dest ...any) error }) (*domain.SignatureRecord, error) {
	var s domain.SignatureRecord
	if err := row.Scan(&s.ID, &s.SnapshotID, &s.SlotKey, &s.SignerUserID,
		&s.AssignedUserID, &s.CapturedByUserID, &s.SigningMode, &s.CaptureMethod,
		&s.SignerName, &s.SignerRole, &s.SignatureStatus, &s.ConsentAccepted,
		&s.SignatureImageKey, &s.SignatureSHA256, &s.ActorIPHash,
		&s.Notes, &s.SignedAt); err != nil {
		return nil, err
	}
	s.HasImage = s.SignatureImageKey != nil && strings.TrimSpace(*s.SignatureImageKey) != ""
	return &s, nil
}

// GetSignatureByID loads one signature row for the RBAC-protected image proxy.
func (r *Repository) GetSignatureByID(ctx context.Context, exec DBTX, id string) (*domain.SignatureRecord, error) {
	row := exec.QueryRow(ctx, signatureColumns+` WHERE id = $1::uuid`, strings.TrimSpace(id))
	s, err := scanSignature(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil tanda tangan dokumen: %w", err)
	}
	return s, nil
}

func (r *Repository) ListSignaturesBySnapshot(ctx context.Context, exec DBTX, snapshotID string) ([]domain.SignatureRecord, error) {
	rows, err := exec.Query(ctx, signatureColumns+` WHERE snapshot_id = $1::uuid ORDER BY signed_at, id`, strings.TrimSpace(snapshotID))
	if err != nil {
		return nil, fmt.Errorf("ambil tanda tangan dokumen: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SignatureRecord, 0)
	for rows.Next() {
		s, err := scanSignature(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

// EnsurePendingSlots inserts PENDING rows for every template slot that does not
// yet have a signature row. ON CONFLICT DO NOTHING guarantees existing SIGNED
// or REFUSED_TO_SIGN rows are never overwritten and old snapshots can be
// lazily initialized safely.
func (r *Repository) EnsurePendingSlots(ctx context.Context, exec DBTX, snapshotID string, slots []domain.PendingSlotSeed) error {
	for _, slot := range slots {
		if strings.TrimSpace(slot.SlotKey) == "" {
			continue
		}
		_, err := exec.Exec(ctx, `INSERT INTO documents.document_signatures
			(snapshot_id, slot_key, signer_name, signer_role, signature_status,
			 consent_accepted, signing_mode, capture_method)
			VALUES ($1::uuid, $2, $3, NULLIF($4, ''), 'PENDING', FALSE, 'SHARED_DEVICE', NULL)
			ON CONFLICT (snapshot_id, slot_key) DO NOTHING`,
			strings.TrimSpace(snapshotID), strings.TrimSpace(slot.SlotKey),
			strings.TrimSpace(slot.SignerName), strings.TrimSpace(slot.SignerRole))
		if err != nil {
			return fmt.Errorf("inisialisasi slot tanda tangan: %w", err)
		}
	}
	return nil
}

// IsAssignedSignerForSource reports whether the user is assigned to any
// signature slot on the latest ACTIVE snapshot for the given document source.
// Used to let an assigned signer (internal or external) open the document from
// "Tanda Tangan Saya" without weakening normal ownership rules.
func (r *Repository) IsAssignedSignerForSource(ctx context.Context, exec DBTX, userID, docTypeCode, sourceRef string) (bool, error) {
	var ok bool
	err := exec.QueryRow(ctx, `WITH latest AS (
		SELECT id FROM documents.document_snapshots
		WHERE verification_status = 'ACTIVE'
		  AND document_type_code = $2
		  AND source_document_ref = $3
		ORDER BY issued_at DESC, id DESC
		LIMIT 1
	)
	SELECT EXISTS(
		SELECT 1 FROM documents.document_signatures ds
		JOIN latest l ON l.id = ds.snapshot_id
		WHERE ds.assigned_user_id = $1::uuid)`,
		strings.TrimSpace(userID), strings.ToUpper(strings.TrimSpace(docTypeCode)), strings.TrimSpace(sourceRef)).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("cek penanda tangan tertugaskan: %w", err)
	}
	return ok, nil
}

// IsAssignedSignerForSnapshot reports whether the user is the assigned signer
// of any signature slot on the given snapshot.
func (r *Repository) IsAssignedSignerForSnapshot(ctx context.Context, exec DBTX, userID, snapshotID string) (bool, error) {
	var ok bool
	err := exec.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM documents.document_signatures
		WHERE snapshot_id = $2::uuid AND assigned_user_id = $1::uuid)`,
		strings.TrimSpace(userID), strings.TrimSpace(snapshotID)).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("cek penanda tangan snapshot: %w", err)
	}
	return ok, nil
}

func (r *Repository) GetSignatureBySlotForUpdate(ctx context.Context, exec DBTX, snapshotID, slotKey string) (*domain.SignatureRecord, error) {
	row := exec.QueryRow(ctx, signatureColumns+`
		WHERE snapshot_id = $1::uuid AND slot_key = $2 FOR UPDATE`,
		strings.TrimSpace(snapshotID), strings.TrimSpace(slotKey))
	s, err := scanSignature(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("kunci slot tanda tangan dokumen: %w", err)
	}
	return s, nil
}

// UpdateSignatureAssignment updates the signer of a PENDING slot, returning
// the updated row. Returns ErrInvalidState if the slot is already terminal.
func (r *Repository) UpdateSignatureAssignment(ctx context.Context, exec DBTX, snapshotID, slotKey string, assignedUserID *string, signerName, signerRole string) (*domain.SignatureRecord, error) {
	row := exec.QueryRow(ctx, `UPDATE documents.document_signatures
		SET assigned_user_id = NULLIF($3, '')::uuid,
		    signer_name = $4,
		    signer_role = NULLIF($5, '')
		WHERE snapshot_id = $1::uuid AND slot_key = $2 AND signature_status = 'PENDING'
		RETURNING `+signatureSelectColumns,
		strings.TrimSpace(snapshotID), strings.TrimSpace(slotKey),
		ptrString(assignedUserID), strings.TrimSpace(signerName), strings.TrimSpace(signerRole))
	s, err := scanSignature(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidState
	}
	if err != nil {
		return nil, fmt.Errorf("tetapkan penanda tangan slot: %w", err)
	}
	return s, nil
}

// UpsertSignature inserts or updates one signatory slot for a snapshot.
func (r *Repository) UpsertSignature(ctx context.Context, exec DBTX, in domain.SignatureRecord) (*domain.SignatureRecord, error) {
	mode := strings.TrimSpace(in.SigningMode)
	if mode == "" {
		mode = "SHARED_DEVICE"
	}
	row := exec.QueryRow(ctx, `INSERT INTO documents.document_signatures
		(snapshot_id, slot_key, signer_user_id, assigned_user_id, captured_by_user_id,
		 signing_mode, capture_method, signature_sha256, actor_ip_hash,
		 signer_name, signer_role, signature_status, consent_accepted,
		 signature_image_key, notes, signed_at)
		VALUES ($1::uuid, $2, NULLIF($3, '')::uuid, NULLIF($4, '')::uuid, NULLIF($5, '')::uuid,
		 $6, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''),
		 $10, NULLIF($11, ''), $12, $13,
		 NULLIF($14, ''), NULLIF($15, ''), CURRENT_TIMESTAMP)
		ON CONFLICT (snapshot_id, slot_key) DO UPDATE SET
			signer_user_id = EXCLUDED.signer_user_id,
			assigned_user_id = EXCLUDED.assigned_user_id,
			captured_by_user_id = EXCLUDED.captured_by_user_id,
			signing_mode = EXCLUDED.signing_mode,
			capture_method = EXCLUDED.capture_method,
			signature_sha256 = EXCLUDED.signature_sha256,
			actor_ip_hash = EXCLUDED.actor_ip_hash,
			signer_name = EXCLUDED.signer_name,
			signer_role = EXCLUDED.signer_role,
			signature_status = EXCLUDED.signature_status,
			consent_accepted = EXCLUDED.consent_accepted,
			signature_image_key = EXCLUDED.signature_image_key,
			notes = EXCLUDED.notes,
			signed_at = CURRENT_TIMESTAMP
		RETURNING `+signatureSelectColumns,
		in.SnapshotID, in.SlotKey, ptrString(in.SignerUserID), ptrString(in.AssignedUserID),
		ptrString(in.CapturedByUserID), mode, ptrString(in.CaptureMethod),
		ptrString(in.SignatureSHA256), ptrString(in.ActorIPHash),
		in.SignerName, in.SignerRole, in.SignatureStatus, in.ConsentAccepted,
		ptrString(in.SignatureImageKey), in.Notes)
	s, err := scanSignature(row)
	if err != nil {
		return nil, fmt.Errorf("simpan tanda tangan dokumen: %w", err)
	}
	return s, nil
}

// -----------------------------------------------------------------------------
// Signer search, assignment lookup & pending-signatures inbox (Fase 2A)
// -----------------------------------------------------------------------------

const signerBaseCTE = `WITH roles AS (
	SELECT ur.user_id,
		STRING_AGG(r.code, ',' ORDER BY r.code) AS role_codes,
		BOOL_OR(r.code ILIKE 'HR%' OR r.name ILIKE '%HR%' OR r.name ILIKE '%People%'
			OR r.name ILIKE '%SDM%' OR r.name ILIKE '%Sumber Daya Manusia%') AS has_hr_role
	FROM iam.user_roles ur
	JOIN iam.roles r ON r.id = ur.role_id
	WHERE r.is_active = TRUE
	GROUP BY ur.user_id
), perms AS (
	SELECT ur.user_id,
		BOOL_OR(p.code IN (
			'hr:employee:create','hr:employee:read','hr:employee:update','hr:employee:delete',
			'hr:pii:read','hr:pii:update','hr:compensation:update','hr:organization:manage',
			'hr:organization:read','hr:employee:offboard','hr:payroll:manage','hr:medical:read'
		)) AS has_hr_perm
	FROM iam.user_roles ur
	JOIN iam.role_permissions rp ON rp.role_id = ur.role_id
	JOIN iam.permissions p ON p.id = rp.permission_id
	GROUP BY ur.user_id
), base AS (
	SELECT e.id AS employee_id,
		CASE WHEN u.id IS NOT NULL AND u.is_active = TRUE AND u.deleted_at IS NULL THEN u.id END AS user_id,
		e.full_name,
		e.employee_number,
		COALESCE(jp.name, '') AS position_name,
		COALESCE(d.name, '') AS department_name,
		COALESCE(o.name, '') AS outlet_name,
		(u.id IS NOT NULL AND u.is_active = TRUE AND u.deleted_at IS NULL) AS has_erp_account,
		(e.is_active AND UPPER(COALESCE(e.employment_status, 'ACTIVE'))
			NOT IN ('RESIGNED', 'TERMINATED', 'INACTIVE')) AS is_active,
		COALESCE(u.username, '') AS username,
		COALESCE(u.email, '') AS email,
		COALESCE(er.role_codes, '') AS role_codes,
		COALESCE(er.has_hr_role, FALSE) AS has_hr_role,
		COALESCE(ep.has_hr_perm, FALSE) AS has_hr_perm,
		(COALESCE(jp.name, '') ILIKE '%HR%' OR COALESCE(jp.name, '') ILIKE '%People%'
			OR COALESCE(jp.name, '') ILIKE '%SDM%' OR COALESCE(d.name, '') ILIKE '%HR%'
			OR COALESCE(d.name, '') ILIKE '%People%' OR COALESCE(d.name, '') ILIKE '%SDM%') AS has_hr_position,
		(
			COALESCE(er.role_codes, '') ~ '(^|,)(DOCTOR|THERAPIST|PERAWAT|APOTEKER)(,|$)'
			OR EXISTS (
				SELECT 1 FROM hr.medical_practitioner_details mpd
				WHERE mpd.employee_id = e.id AND (mpd.is_doctor = TRUE OR mpd.is_therapist = TRUE)
			)
			OR COALESCE(jp.name, '') ILIKE '%Doctor%' OR COALESCE(jp.name, '') ILIKE '%Dokter%'
			OR COALESCE(jp.name, '') ILIKE '%Therapist%' OR COALESCE(jp.name, '') ILIKE '%Terapis%'
			OR COALESCE(jp.name, '') ILIKE '%Perawat%' OR COALESCE(jp.name, '') ILIKE '%Apoteker%'
		) AS is_clinical,
		(
			CASE WHEN COALESCE(er.has_hr_role, FALSE)
				OR COALESCE(jp.name, '') ILIKE '%HR%' OR COALESCE(jp.name, '') ILIKE '%People%'
				OR COALESCE(jp.name, '') ILIKE '%SDM%' OR COALESCE(d.name, '') ILIKE '%HR%'
				OR COALESCE(d.name, '') ILIKE '%People%' OR COALESCE(d.name, '') ILIKE '%SDM%'
				OR COALESCE(ep.has_hr_perm, FALSE)
			THEN 'HRD'
			WHEN COALESCE(er.role_codes, '') ILIKE '%BRANCH_MGR%' THEN 'Kepala Cabang'
			WHEN COALESCE(jp.name, '') ILIKE '%Doctor%' OR COALESCE(jp.name, '') ILIKE '%Dokter%' THEN 'Dokter'
			WHEN COALESCE(jp.name, '') ILIKE '%Therapist%' OR COALESCE(jp.name, '') ILIKE '%Terapis%' THEN 'Terapis'
			WHEN COALESCE(jp.name, '') ILIKE '%Perawat%' THEN 'Perawat'
			WHEN COALESCE(jp.name, '') ILIKE '%Apoteker%' THEN 'Apoteker'
			WHEN COALESCE(er.role_codes, '') ILIKE '%FINANCE_MGR%' THEN 'Keuangan'
			WHEN COALESCE(jp.name, '') <> '' THEN jp.name
			ELSE 'Karyawan'
			END
		) AS role_badge
	FROM hr.employees e
	LEFT JOIN LATERAL (
		SELECT ea.position_id, ea.outlet_id
		FROM hr.employee_assignments ea
		WHERE ea.employee_id = e.id AND ea.is_active = TRUE
		ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id
		LIMIT 1
	) a ON TRUE
	LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
	LEFT JOIN master.departments d ON d.id = jp.department_id
	LEFT JOIN master.outlets o ON o.id = COALESCE(a.outlet_id, e.home_outlet_id)
	LEFT JOIN iam.users u ON u.id = e.user_id AND u.user_type = 'INTERNAL'
	LEFT JOIN roles er ON er.user_id = u.id
	LEFT JOIN perms ep ON ep.user_id = u.id
)`

func scanSignerOption(row interface{ Scan(dest ...any) error }) (*domain.SignerOption, error) {
	var s domain.SignerOption
	if err := row.Scan(&s.EmployeeID, &s.UserID, &s.FullName, &s.EmployeeNumber,
		&s.PositionName, &s.DepartmentName, &s.OutletName, &s.HasERPAccount,
		&s.RoleBadge, &s.IsActive); err != nil {
		return nil, err
	}
	return &s, nil
}

var externalSignerSources = map[string]bool{
	"VENDOR": true, "COURIER": true, "AUDITOR": true, "RECEIVER": true,
	"WITNESS": true, "PATIENT": true, "MANUAL": true,
}

// IsExternalSignerSource reports whether a signature slot source belongs to
// an external party slot (vendor, courier, auditor, witness, etc.).
func IsExternalSignerSource(source string) bool {
	return externalSignerSources[strings.ToUpper(strings.TrimSpace(source))]
}

func (r *Repository) SearchSigners(ctx context.Context, exec DBTX, f domain.SignerSearchFilter) ([]domain.SignerOption, int64, error) {
	q := strings.TrimSpace(f.Query)
	source := strings.ToUpper(strings.TrimSpace(f.SignerSource))
	if IsExternalSignerSource(source) {
		return r.searchExternalSlotSigners(ctx, exec, f, q)
	}
	rows, err := exec.Query(ctx, signerBaseCTE+`
		SELECT employee_id::text, user_id::text, full_name, employee_number,
			position_name, department_name, outlet_name, has_erp_account, role_badge, is_active,
			COUNT(*) OVER() AS total_count
		FROM base
		WHERE is_active = TRUE
		  AND ($1 = '' OR full_name ILIKE '%' || $1 || '%'
		       OR employee_number ILIKE '%' || $1 || '%'
		       OR position_name ILIKE '%' || $1 || '%'
		       OR department_name ILIKE '%' || $1 || '%'
		       OR username ILIKE '%' || $1 || '%'
		       OR email ILIKE '%' || $1 || '%')
		  AND ($3 <= 0 OR EXISTS (
		       SELECT 1 FROM hr.employees e2 WHERE e2.id = base.employee_id AND e2.company_id = $3))
		  AND ($4 <= 0 OR EXISTS (
		       SELECT 1 FROM hr.employees e3
		       LEFT JOIN LATERAL (
		         SELECT ea.outlet_id FROM hr.employee_assignments ea
		         WHERE ea.employee_id = e3.id AND ea.is_active = TRUE
		         ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id LIMIT 1
		       ) a3 ON TRUE
		       WHERE e3.id = base.employee_id
		         AND COALESCE(a3.outlet_id, e3.home_outlet_id, 0) = $4))
		  AND ($5 = FALSE OR $2 <> 'HRD' OR (is_clinical = FALSE AND (has_hr_role OR has_hr_perm OR has_hr_position)))
		ORDER BY
		  CASE WHEN $2 = 'HRD' THEN (is_clinical = FALSE AND (has_hr_role OR has_hr_perm OR has_hr_position)) END DESC NULLS LAST,
		  full_name, employee_id
		LIMIT $6 OFFSET $7`,
		q, source, f.CompanyID, f.OutletID, f.StrictRole, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("cari penanda tangan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SignerOption, 0)
	var total int64
	for rows.Next() {
		var s domain.SignerOption
		var rowTotal int64
		if err := rows.Scan(&s.EmployeeID, &s.UserID, &s.FullName, &s.EmployeeNumber,
			&s.PositionName, &s.DepartmentName, &s.OutletName, &s.HasERPAccount,
			&s.RoleBadge, &s.IsActive, &rowTotal); err != nil {
			return nil, 0, err
		}
		if total == 0 {
			total = rowTotal
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

// searchExternalSlotSigners returns internal employees plus EXTERNAL IAM
// accounts for external-party signature slots. Active, non-expired accounts
// are ordered first, and company/outlet filters only constrain employees.
func (r *Repository) searchExternalSlotSigners(ctx context.Context, exec DBTX, f domain.SignerSearchFilter, q string) ([]domain.SignerOption, int64, error) {
	rows, err := exec.Query(ctx, signerBaseCTE+`, ext AS (
		SELECT u.id,
			COALESCE(NULLIF(TRIM(u.full_name), ''), u.username) AS full_name,
			COALESCE(u.external_party_ref, '') AS party_ref,
			CASE UPPER(COALESCE(u.external_party_type, ''))
				WHEN 'VENDOR' THEN 'Vendor'
				WHEN 'COURIER' THEN 'Kurir'
				WHEN 'AUDITOR' THEN 'Auditor'
				WHEN 'PATIENT' THEN 'Pasien'
				ELSE 'Lainnya'
			END AS party_label,
			u.username,
			COALESCE(u.email, '') AS email,
			(u.is_active AND (u.access_expires_at IS NULL OR u.access_expires_at > NOW())) AS active_ok
		FROM iam.users u
		WHERE u.user_type = 'EXTERNAL' AND u.deleted_at IS NULL
	), combined AS (
		SELECT base.employee_id::text AS employee_id, base.user_id::text AS user_id,
			base.full_name, base.employee_number, base.position_name, base.department_name,
			base.outlet_name, base.has_erp_account, base.role_badge, base.is_active,
			FALSE AS is_external, base.username, base.email
		FROM base
		WHERE base.is_active = TRUE
		  AND ($3 <= 0 OR EXISTS (
		       SELECT 1 FROM hr.employees e2 WHERE e2.id = base.employee_id AND e2.company_id = $3))
		  AND ($4 <= 0 OR EXISTS (
		       SELECT 1 FROM hr.employees e3
		       LEFT JOIN LATERAL (
		         SELECT ea.outlet_id FROM hr.employee_assignments ea
		         WHERE ea.employee_id = e3.id AND ea.is_active = TRUE
		         ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id LIMIT 1
		       ) a3 ON TRUE
		       WHERE e3.id = base.employee_id
		         AND COALESCE(a3.outlet_id, e3.home_outlet_id, 0) = $4))
		UNION ALL
		SELECT ''::text AS employee_id, ext.id::text AS user_id,
			ext.full_name, ext.party_ref AS employee_number,
			ext.party_label AS position_name, ''::text AS department_name, ''::text AS outlet_name,
			TRUE AS has_erp_account, 'Eksternal · ' || ext.party_label AS role_badge,
			ext.active_ok AS is_active, TRUE AS is_external, ext.username, ext.email
		FROM ext
	)
	SELECT employee_id, user_id, full_name, employee_number, position_name, department_name,
		outlet_name, has_erp_account, role_badge, is_active, COUNT(*) OVER() AS total_count
	FROM combined
	WHERE ($2::text IS NOT NULL)
	  AND ($5::boolean IS NOT NULL)
	  AND ($1 = '' OR full_name ILIKE '%' || $1 || '%'
	       OR employee_number ILIKE '%' || $1 || '%'
	       OR position_name ILIKE '%' || $1 || '%'
	       OR department_name ILIKE '%' || $1 || '%'
	       OR username ILIKE '%' || $1 || '%'
	       OR email ILIKE '%' || $1 || '%')
	ORDER BY is_external DESC, is_active DESC, full_name, employee_id
	LIMIT $6 OFFSET $7`,
		q, strings.ToUpper(strings.TrimSpace(f.SignerSource)), f.CompanyID, f.OutletID, f.StrictRole, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("cari penanda tangan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SignerOption, 0)
	var total int64
	for rows.Next() {
		var s domain.SignerOption
		var rowTotal int64
		if err := rows.Scan(&s.EmployeeID, &s.UserID, &s.FullName, &s.EmployeeNumber,
			&s.PositionName, &s.DepartmentName, &s.OutletName, &s.HasERPAccount,
			&s.RoleBadge, &s.IsActive, &rowTotal); err != nil {
			return nil, 0, err
		}
		if total == 0 {
			total = rowTotal
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetSignerEmployeeByID(ctx context.Context, exec DBTX, employeeID string) (*domain.SignerOption, error) {
	row := exec.QueryRow(ctx, signerBaseCTE+`
		SELECT employee_id::text, user_id::text, full_name, employee_number,
			position_name, department_name, outlet_name, has_erp_account, role_badge, is_active
		FROM base WHERE employee_id = $1::uuid`, strings.TrimSpace(employeeID))
	s, err := scanSignerOption(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("validasi karyawan penanda tangan: %w", err)
	}
	return s, nil
}

func (r *Repository) GetSignerUserByID(ctx context.Context, exec DBTX, userID string) (*domain.SignerOption, error) {
	row := exec.QueryRow(ctx, signerBaseCTE+`
		SELECT employee_id::text, user_id::text, full_name, employee_number,
			position_name, department_name, outlet_name, has_erp_account, role_badge, is_active
		FROM base WHERE user_id = $1::uuid AND has_erp_account = TRUE LIMIT 1`, strings.TrimSpace(userID))
	s, err := scanSignerOption(row)
	if err == nil {
		return s, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("validasi pengguna penanda tangan: %w", err)
	}
	var fullName, username string
	err = exec.QueryRow(ctx, `SELECT COALESCE(NULLIF(TRIM(full_name),''), username), username
		FROM iam.users WHERE id = $1::uuid AND is_active = TRUE AND deleted_at IS NULL
		  AND user_type = 'INTERNAL'`,
		strings.TrimSpace(userID)).Scan(&fullName, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("validasi pengguna penanda tangan: %w", err)
	}
	uid := strings.TrimSpace(userID)
	return &domain.SignerOption{
		UserID: &uid, FullName: fullName, HasERPAccount: true,
		RoleBadge: "Pengguna ERP", IsActive: true,
	}, nil
}

// GetExternalSignerUserByID resolves an active, non-expired EXTERNAL IAM
// account so it can be assigned to an external signature slot.
func (r *Repository) GetExternalSignerUserByID(ctx context.Context, exec DBTX, userID string) (*domain.SignerOption, error) {
	var fullName, partyType string
	var partyRef *string
	err := exec.QueryRow(ctx, `SELECT COALESCE(NULLIF(TRIM(full_name), ''), username),
			COALESCE(external_party_type, ''), external_party_ref
		FROM iam.users
		WHERE id = $1::uuid AND is_active = TRUE AND deleted_at IS NULL
		  AND user_type = 'EXTERNAL'
		  AND (access_expires_at IS NULL OR access_expires_at > NOW())`,
		strings.TrimSpace(userID)).Scan(&fullName, &partyType, &partyRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("validasi pengguna eksternal penanda tangan: %w", err)
	}
	uid := strings.TrimSpace(userID)
	label := externalPartyLabel(partyType)
	s := &domain.SignerOption{
		UserID: &uid, FullName: strings.TrimSpace(fullName), PositionName: label,
		HasERPAccount: true, RoleBadge: "Eksternal · " + label, IsActive: true,
	}
	if partyRef != nil {
		s.EmployeeNumber = strings.TrimSpace(*partyRef)
	}
	return s, nil
}

// SearchExternalSigners lists non-deleted EXTERNAL accounts as compact signer
// candidates for external slots, preferring active & non-expired accounts.
func (r *Repository) SearchExternalSigners(ctx context.Context, exec DBTX, f domain.SignerSearchFilter) ([]domain.SignerOption, int64, error) {
	q := strings.TrimSpace(f.Query)
	rows, err := exec.Query(ctx, `WITH ext AS (
		SELECT u.id,
			COALESCE(NULLIF(TRIM(u.full_name), ''), u.username) AS full_name,
			COALESCE(u.external_party_type, '') AS party_type,
			COALESCE(u.external_party_ref, '') AS party_ref,
			(u.is_active AND u.deleted_at IS NULL
			 AND (u.access_expires_at IS NULL OR u.access_expires_at > NOW())) AS active_ok
		FROM iam.users u
		WHERE u.user_type = 'EXTERNAL' AND u.deleted_at IS NULL
		  AND ($1 = '' OR u.username ILIKE '%' || $1 || '%'
		       OR u.full_name ILIKE '%' || $1 || '%'
		       OR COALESCE(u.email, '') ILIKE '%' || $1 || '%'
		       OR COALESCE(u.external_party_ref, '') ILIKE '%' || $1 || '%')
	), labelled AS (
		SELECT id, full_name, party_ref, active_ok,
			CASE party_type
				WHEN 'VENDOR' THEN 'Vendor'
				WHEN 'COURIER' THEN 'Kurir'
				WHEN 'AUDITOR' THEN 'Auditor'
				WHEN 'PATIENT' THEN 'Pasien'
				ELSE 'Lainnya'
			END AS party_label
		FROM ext
	)
	SELECT id::text, ''::text, full_name, party_ref, party_label, '', '',
		TRUE, 'Eksternal · ' || party_label, active_ok, COUNT(*) OVER() AS total_count
	FROM labelled
	ORDER BY active_ok DESC, full_name, id
	LIMIT $2 OFFSET $3`, q, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("cari penanda tangan eksternal: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SignerOption, 0)
	var total int64
	for rows.Next() {
		var s domain.SignerOption
		var rowTotal int64
		if err := rows.Scan(&s.EmployeeID, &s.UserID, &s.FullName, &s.EmployeeNumber,
			&s.PositionName, &s.DepartmentName, &s.OutletName, &s.HasERPAccount,
			&s.RoleBadge, &s.IsActive, &rowTotal); err != nil {
			return nil, 0, err
		}
		if s.EmployeeNumber == "" {
			s.EmployeeNumber = ""
		}
		if total == 0 {
			total = rowTotal
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

func externalPartyLabel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "VENDOR":
		return "Vendor"
	case "COURIER":
		return "Kurir"
	case "AUDITOR":
		return "Auditor"
	case "PATIENT":
		return "Pasien"
	default:
		return "Lainnya"
	}
}

// GetUserDisplayName resolves the active operator account display name
// (iam.users.full_name), independent from any linked employee profile name.
func (r *Repository) GetUserDisplayName(ctx context.Context, exec DBTX, userID string) (string, error) {
	var name string
	err := exec.QueryRow(ctx, `SELECT COALESCE(NULLIF(TRIM(full_name), ''), username)
		FROM iam.users WHERE id = $1::uuid AND is_active = TRUE AND deleted_at IS NULL
		  AND user_type = 'INTERNAL'`,
		strings.TrimSpace(userID)).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("ambil nama operator: %w", err)
	}
	return strings.TrimSpace(name), nil
}

// GetAnyUserDisplayName resolves an active account display name regardless of
// INTERNAL/EXTERNAL type (used to label external signers in audit metadata).
func (r *Repository) GetAnyUserDisplayName(ctx context.Context, exec DBTX, userID string) (string, error) {
	var name string
	err := exec.QueryRow(ctx, `SELECT COALESCE(NULLIF(TRIM(full_name), ''), username)
		FROM iam.users WHERE id = $1::uuid AND is_active = TRUE AND deleted_at IS NULL`,
		strings.TrimSpace(userID)).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("ambil nama pengguna: %w", err)
	}
	return strings.TrimSpace(name), nil
}

// GetUserType returns the IAM user_type for an active, non-deleted account.
func (r *Repository) GetUserType(ctx context.Context, exec DBTX, userID string) (string, error) {
	var userType string
	err := exec.QueryRow(ctx, `SELECT COALESCE(user_type, 'INTERNAL')
		FROM iam.users WHERE id = $1::uuid AND deleted_at IS NULL`,
		strings.TrimSpace(userID)).Scan(&userType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("ambil tipe pengguna: %w", err)
	}
	return strings.ToUpper(strings.TrimSpace(userType)), nil
}

func (r *Repository) ListPendingSignaturesByUser(ctx context.Context, exec DBTX, userID string, f domain.PendingSignatureFilter) ([]domain.PendingSignatureItem, int64, int64, error) {
	q := strings.TrimSpace(f.Query)
	docType := strings.ToUpper(strings.TrimSpace(f.DocType))
	module := strings.TrimSpace(f.Module)
	offset := (f.Page - 1) * f.Limit
	if offset < 0 {
		offset = 0
	}
	rows, err := exec.Query(ctx, `WITH base AS (
		SELECT s.id AS snapshot_id, s.document_type_code, dt.name AS document_type_name, dt.module,
			s.document_number, s.source_document_ref, ds.slot_key,
			COALESCE(slot.slot_label, ds.slot_key) AS slot_label,
			COALESCE(slot.is_required, FALSE) AS is_required,
			COALESCE(s.rendered_data->'company'->>'name', '') AS company_name,
			COALESCE(s.rendered_data->'outlet'->>'name', '') AS outlet_name,
			s.issued_at, ds.signer_name, COALESCE(ds.signer_role, '') AS signer_role
		FROM documents.document_signatures ds
		JOIN documents.document_snapshots s ON s.id = ds.snapshot_id
		JOIN documents.document_types dt ON dt.code = s.document_type_code
		LEFT JOIN LATERAL (
			SELECT elem->>'label' AS slot_label,
				COALESCE((elem->>'is_required')::boolean, FALSE) AS is_required
			FROM jsonb_array_elements(COALESCE(s.rendered_template->'signatories', '[]'::jsonb)) elem
			WHERE elem->>'slot_key' = ds.slot_key
			LIMIT 1
		) slot ON TRUE
		WHERE ds.assigned_user_id = $1::uuid
		  AND ds.signature_status = 'PENDING'
		  AND s.verification_status = 'ACTIVE'
		  AND ($2 = '' OR s.document_number ILIKE '%' || $2 || '%'
		       OR s.source_document_ref ILIKE '%' || $2 || '%'
		       OR dt.name ILIKE '%' || $2 || '%'
		       OR ds.signer_name ILIKE '%' || $2 || '%'
		       OR COALESCE(slot.slot_label, ds.slot_key) ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR s.document_type_code = $3)
		  AND ($4 = '' OR dt.module = $4)
	)
	SELECT snapshot_id::text, document_type_code, document_type_name, module,
		document_number, source_document_ref, slot_key, slot_label, is_required,
		company_name, outlet_name, issued_at, signer_name, signer_role,
		COUNT(*) OVER() AS total_count,
		COUNT(*) FILTER (WHERE is_required) OVER() AS required_total
	FROM base
	ORDER BY issued_at DESC, slot_key
	LIMIT $5 OFFSET $6`, strings.TrimSpace(userID), q, docType, module, f.Limit, offset)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("ambil inbox tanda tangan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.PendingSignatureItem, 0)
	var total, requiredTotal int64
	for rows.Next() {
		var it domain.PendingSignatureItem
		var rowTotal, rowRequired int64
		if err := rows.Scan(&it.SnapshotID, &it.DocumentTypeCode, &it.DocumentTypeName, &it.Module,
			&it.DocumentNumber, &it.SourceDocumentRef, &it.SlotKey, &it.SlotLabel,
			&it.IsRequired, &it.CompanyName, &it.OutletName, &it.IssuedAt,
			&it.SignerName, &it.SignerRole, &rowTotal, &rowRequired); err != nil {
			return nil, 0, 0, err
		}
		if total == 0 {
			total = rowTotal
			requiredTotal = rowRequired
		}
		out = append(out, it)
	}
	return out, total, requiredTotal, rows.Err()
}

// -----------------------------------------------------------------------------
// Actor enrichment helpers
// -----------------------------------------------------------------------------

func (r *Repository) ListRoleCodesByUser(ctx context.Context, exec DBTX, userID string) ([]string, error) {
	rows, err := exec.Query(ctx, `SELECT r.code FROM iam.user_roles ur
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1::uuid AND r.is_active = TRUE ORDER BY r.code`, strings.TrimSpace(userID))
	if err != nil {
		return nil, fmt.Errorf("ambil peran pengguna: %w", err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out = append(out, code)
	}
	return out, rows.Err()
}

func (r *Repository) UserHasGlobalScope(ctx context.Context, exec DBTX, userID string) (bool, error) {
	var ok bool
	err := exec.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM iam.user_roles ur
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1::uuid AND ur.outlet_id IS NULL
		  AND r.is_active = TRUE AND r.data_scope = 'GLOBAL')`, strings.TrimSpace(userID)).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("periksa cakupan global pengguna: %w", err)
	}
	return ok, nil
}

func (r *Repository) GetEmployeeIDByUserID(ctx context.Context, exec DBTX, userID string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM hr.employees WHERE user_id = $1::uuid LIMIT 1`, strings.TrimSpace(userID)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cari karyawan pengguna: %w", err)
	}
	return id, nil
}

func (r *Repository) HasPriorPrintOrDownload(ctx context.Context, exec DBTX, docTypeCode, sourceRef string) (bool, error) {
	var exists bool
	err := exec.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM documents.document_access_logs
		WHERE document_type_code = $1
		  AND source_document_ref = $2
		  AND action IN ('PRINT', 'DOWNLOAD_PDF')
	)`, strings.ToUpper(strings.TrimSpace(docTypeCode)), strings.TrimSpace(sourceRef)).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("periksa riwayat cetak/unduh dokumen: %w", err)
	}
	return exists, nil
}

func (r *Repository) InsertAccessLog(ctx context.Context, exec DBTX, input domain.AccessLogInput) error {
	_, err := exec.Exec(ctx, `INSERT INTO documents.document_access_logs
		(document_type_code, source_document_ref, snapshot_id, template_id, action, is_copy,
		 actor_user_id, actor_ip_hash, user_agent, notes)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6,
		 NULLIF($7, '')::uuid, NULLIF($8, '')::char(64), $9, $10)`,
		input.DocumentTypeCode, input.SourceDocumentRef, ptrString(input.SnapshotID), input.TemplateID,
		input.Action, input.IsCopy, ptrString(input.ActorUserID), ptrString(input.ActorIPHash),
		input.UserAgent, input.Notes)
	if err != nil {
		return fmt.Errorf("catat audit akses dokumen: %w", err)
	}
	return nil
}

func ptrString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
