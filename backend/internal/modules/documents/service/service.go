package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/modules/documents/provider"
	"github.com/username/project-erp/backend/internal/modules/documents/repository"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var (
	ErrNotFound       = errors.New("dokumen tidak ditemukan")
	ErrInvalidInput   = errors.New("data tidak valid")
	ErrInvalidState   = errors.New("status tidak mengizinkan aksi ini")
	ErrForbidden      = errors.New("anda tidak memiliki akses ke dokumen ini")
	ErrReadOnlySystem = errors.New("Template bawaan sistem bersifat baca-saja. Silakan duplikasi untuk membuat versi kustom.")
	ErrDuplicate      = errors.New("data sudah ada")
)

const readOnlySystemMessage = "Template bawaan sistem bersifat baca-saja. Silakan duplikasi untuk membuat versi kustom."

var (
	placeholderRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)
	tokenRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// PermissionChecker is the minimal IAM contract needed for dynamic document
// permission checks (row/type-level RBAC).
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID string, outletID *int, permCode string) (bool, error)
}

type Service struct {
	repo        *repository.Repository
	registry    *provider.Registry
	permissions PermissionChecker
	publicBase  string
}

func New(repo *repository.Repository, reg *provider.Registry, permissions PermissionChecker) *Service {
	if reg == nil {
		reg = provider.NewRegistry()
	}
	return &Service{
		repo:        repo,
		registry:    reg,
		permissions: permissions,
		publicBase:  strings.TrimRight(strings.TrimSpace(os.Getenv("APP_PUBLIC_URL")), "/"),
	}
}

func (s *Service) Repo() *repository.Repository { return s.repo }

func (s *Service) verificationURL(token *string) string {
	if token == nil || strings.TrimSpace(*token) == "" {
		return ""
	}
	return s.publicBase + "/verify/doc/" + *token
}

// -----------------------------------------------------------------------------
// Types & Templates
// -----------------------------------------------------------------------------

func (s *Service) ListTypes(ctx context.Context) ([]domain.DocumentType, error) {
	types, err := s.repo.ListTypes(ctx)
	if err != nil {
		return nil, err
	}
	if types == nil {
		types = []domain.DocumentType{}
	}
	return types, nil
}

func (s *Service) ListTemplates(ctx context.Context, f domain.TemplateFilter) ([]domain.DocumentTemplate, error) {
	list, err := s.repo.ListTemplates(ctx, f)
	if err != nil {
		return nil, err
	}
	for i := range list {
		signs, err := s.repo.LoadSignatories(ctx, s.repo.DB(), list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Signatories = signs
	}
	if list == nil {
		list = []domain.DocumentTemplate{}
	}
	return list, nil
}

func (s *Service) GetTemplate(ctx context.Context, id int) (*domain.DocumentTemplate, error) {
	tpl, err := s.repo.GetTemplate(ctx, s.repo.DB(), id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	return tpl, err
}

func (s *Service) validateTemplateInput(ctx context.Context, exec dbtx.DBTX, docType *domain.DocumentType, in *domain.TemplateInput) error {
	in.TemplateCode = strings.TrimSpace(in.TemplateCode)
	in.Name = strings.TrimSpace(in.Name)
	in.TitleTemplate = strings.TrimSpace(in.TitleTemplate)
	if in.TemplateCode == "" || in.Name == "" || in.TitleTemplate == "" {
		return fmt.Errorf("%w: kode template, nama template, dan judul wajib diisi", ErrInvalidInput)
	}
	if len(in.TemplateCode) > 60 || len(in.Name) > 150 || len(in.TitleTemplate) > 200 {
		return fmt.Errorf("%w: panjang kode/nama/judul template melebihi batas", ErrInvalidInput)
	}
	if in.OutletID != nil && in.CompanyID == nil {
		return fmt.Errorf("%w: cabang hanya boleh dipilih bersama perusahaan", ErrInvalidInput)
	}
	if in.CompanyID != nil && in.OutletID != nil {
		ok, err := s.repo.OutletBelongsToCompany(ctx, exec, *in.CompanyID, *in.OutletID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: cabang tidak terdaftar pada perusahaan yang dipilih", ErrInvalidInput)
		}
	}
	if len(in.LayoutConfig) > 0 && !json.Valid(in.LayoutConfig) {
		return fmt.Errorf("%w: konfigurasi tata letak bukan JSON yang valid", ErrInvalidInput)
	}
	if len(in.ColumnsConfig) > 0 && !json.Valid(in.ColumnsConfig) {
		return fmt.Errorf("%w: konfigurasi kolom bukan JSON yang valid", ErrInvalidInput)
	}
	if in.IsNeedSign == nil {
		v := true
		in.IsNeedSign = &v
	}
	// Validate placeholders across all editable text fields.
	allowed := make(map[string]bool, len(docType.AvailablePlaceholders))
	for _, p := range docType.AvailablePlaceholders {
		allowed[p.Key] = true
	}
	fields := []string{
		in.TitleTemplate, ptrVal(in.SubtitleTemplate), ptrVal(in.HeaderText),
		ptrVal(in.BodyIntroText), ptrVal(in.BodyClosingText), ptrVal(in.ConsentTitle),
		ptrVal(in.ConsentText), ptrVal(in.FooterText), ptrVal(in.EndNoteText),
	}
	for _, field := range fields {
		for _, m := range placeholderRe.FindAllStringSubmatch(field, -1) {
			if !allowed[m[1]] {
				return fmt.Errorf("%w: placeholder {{%s}} tidak tersedia untuk jenis dokumen %s", ErrInvalidInput, m[1], docType.Code)
			}
		}
	}
	if err := validateSignatories(&in.Signatories); err != nil {
		return err
	}
	return nil
}

var validSignerSources = map[string]bool{
	"CREATOR": true, "APPROVER": true, "VENDOR": true, "COURIER": true,
	"RECEIVER": true, "EMPLOYEE": true, "SUPERVISOR": true, "HRD": true,
	"WITNESS": true, "PATIENT": true, "MANUAL": true,
}

func validateSignatories(signs *[]domain.SignatoryInput) error {
	seen := map[string]bool{}
	for i := range *signs {
		sg := &(*signs)[i]
		sg.SlotKey = strings.TrimSpace(sg.SlotKey)
		sg.Label = strings.TrimSpace(sg.Label)
		if sg.SlotKey == "" || sg.Label == "" {
			return fmt.Errorf("%w: kunci dan label slot tanda tangan wajib diisi", ErrInvalidInput)
		}
		if len(sg.SlotKey) > 40 || len(sg.Label) > 100 {
			return fmt.Errorf("%w: kunci/label tanda tangan melebihi batas panjang", ErrInvalidInput)
		}
		if seen[sg.SlotKey] {
			return fmt.Errorf("%w: slot tanda tangan %s duplikat", ErrInvalidInput, sg.SlotKey)
		}
		seen[sg.SlotKey] = true
		sg.SignerSource = strings.ToUpper(strings.TrimSpace(sg.SignerSource))
		if sg.SignerSource == "" {
			sg.SignerSource = "MANUAL"
		}
		if !validSignerSources[sg.SignerSource] {
			return fmt.Errorf("%w: sumber penanda tangan %s tidak dikenal", ErrInvalidInput, sg.SignerSource)
		}
		if sg.SortOrder <= 0 {
			sg.SortOrder = i + 1
		}
	}
	return nil
}

func ptrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) CreateTemplate(ctx context.Context, actor domain.ActorContext, in domain.TemplateInput) (*domain.DocumentTemplate, error) {
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), in.DocumentTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: jenis dokumen tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return nil, err
	}
	if err := s.validateTemplateInput(ctx, s.repo.DB(), docType, &in); err != nil {
		return nil, err
	}
	wantDefault := in.IsDefault != nil && *in.IsDefault
	in.IsDefault = nil
	in.IsSystem = nil
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	newID, err := s.repo.InsertTemplate(ctx, tx, in, docType.ID, actor.UserID, nil)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: template dengan kode tersebut sudah ada", ErrDuplicate)
		}
		return nil, err
	}
	if err := s.repo.ReplaceSignatories(ctx, tx, newID, in.Signatories); err != nil {
		return nil, err
	}
	if wantDefault {
		if err := s.repo.SetDefault(ctx, tx, newID); err != nil {
			return nil, err
		}
	}
	if err := s.logTemplateAccess(ctx, tx, docType.Code, &newID, "TEMPLATE_CREATE", actor, "Template kustom dibuat"); err != nil {
		return nil, err
	}
	tpl, err := s.repo.GetTemplate(ctx, tx, newID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tpl, nil
}

func (s *Service) DuplicateTemplate(ctx context.Context, actor domain.ActorContext, id int, in domain.DuplicateTemplateInput) (*domain.DocumentTemplate, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	src, err := s.repo.GetTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	docType, err := s.repo.GetTypeByCode(ctx, tx, src.DocumentTypeCode)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(in.TemplateCode)
	if code == "" {
		code = src.TemplateCode + "-KUSTOM"
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = src.Name + " (Kustom)"
	}
	companyID := src.CompanyID
	outletID := src.OutletID
	if in.CompanyID != nil || in.OutletID != nil {
		companyID = in.CompanyID
		outletID = in.OutletID
	}
	signs := make([]domain.SignatoryInput, 0, len(src.Signatories))
	for _, sg := range src.Signatories {
		signs = append(signs, domain.SignatoryInput{
			SlotKey: sg.SlotKey, Label: sg.Label, RoleHint: sg.RoleHint,
			SignerSource: sg.SignerSource, IsRequired: sg.IsRequired, SortOrder: sg.SortOrder,
		})
	}
	needSign := src.IsNeedSign
	active := true
	input := domain.TemplateInput{
		DocumentTypeCode: docType.Code,
		CompanyID:        companyID,
		OutletID:         outletID,
		TemplateCode:     code,
		Name:             name,
		HeaderText:       src.HeaderText,
		TitleTemplate:    src.TitleTemplate,
		SubtitleTemplate: src.SubtitleTemplate,
		BodyIntroText:    src.BodyIntroText,
		BodyClosingText:  src.BodyClosingText,
		IsNeedConsent:    src.IsNeedConsent,
		ConsentTitle:     src.ConsentTitle,
		ConsentText:      src.ConsentText,
		FooterText:       src.FooterText,
		EndNoteText:      src.EndNoteText,
		IsNeedSign:       &needSign,
		LayoutConfig:     src.LayoutConfig,
		ColumnsConfig:    src.ColumnsConfig,
		IsDefault:        nil,
		IsActive:         &active,
		Signatories:      signs,
	}
	if err := s.validateTemplateInput(ctx, tx, docType, &input); err != nil {
		return nil, err
	}
	var sourceSystemID *int
	if src.IsSystem {
		sid := src.ID
		sourceSystemID = &sid
	} else if src.SourceSystemTemplateID != nil {
		sid := *src.SourceSystemTemplateID
		sourceSystemID = &sid
	}
	newID, err := s.repo.InsertTemplate(ctx, tx, input, docType.ID, actor.UserID, sourceSystemID)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: template dengan kode tersebut sudah ada", ErrDuplicate)
		}
		return nil, err
	}
	if err := s.repo.ReplaceSignatories(ctx, tx, newID, input.Signatories); err != nil {
		return nil, err
	}
	if in.SetDefault {
		if err := s.repo.SetDefault(ctx, tx, newID); err != nil {
			return nil, err
		}
	}
	if err := s.logTemplateAccess(ctx, tx, docType.Code, &newID, "TEMPLATE_DUPLICATE", actor,
		"Duplikasi dari template "+src.TemplateCode); err != nil {
		return nil, err
	}
	tpl, err := s.repo.GetTemplate(ctx, tx, newID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tpl, nil
}

func (s *Service) UpdateTemplate(ctx context.Context, actor domain.ActorContext, id int, in domain.TemplateInput) (*domain.DocumentTemplate, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	existing, err := s.repo.GetTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if existing.IsSystem {
		return nil, ErrReadOnlySystem
	}
	docType, err := s.repo.GetTypeByCode(ctx, tx, existing.DocumentTypeCode)
	if err != nil {
		return nil, err
	}
	in.DocumentTypeCode = docType.Code
	if err := s.validateTemplateInput(ctx, tx, docType, &in); err != nil {
		return nil, err
	}
	wantDefault := in.IsDefault != nil && *in.IsDefault
	if err := s.repo.UpdateTemplate(ctx, tx, id, in, actor.UserID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := s.repo.ReplaceSignatories(ctx, tx, id, in.Signatories); err != nil {
		return nil, err
	}
	if wantDefault {
		if err := s.repo.SetDefault(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if err := s.logTemplateAccess(ctx, tx, docType.Code, &id, "TEMPLATE_UPDATE", actor, "Template kustom diperbarui"); err != nil {
		return nil, err
	}
	tpl, err := s.repo.GetTemplate(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tpl, nil
}

func (s *Service) SetDefault(ctx context.Context, actor domain.ActorContext, id int) (*domain.DocumentTemplate, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	tpl, err := s.repo.GetTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !tpl.IsActive {
		return nil, fmt.Errorf("%w: template nonaktif tidak dapat dijadikan default", ErrInvalidState)
	}
	if err := s.repo.SetDefault(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := s.logTemplateAccess(ctx, tx, tpl.DocumentTypeCode, &id, "TEMPLATE_UPDATE", actor, "Template dijadikan default"); err != nil {
		return nil, err
	}
	updated, err := s.repo.GetTemplate(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) RestoreSystemDefault(ctx context.Context, actor domain.ActorContext, id int) (*domain.DocumentTemplate, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	existing, err := s.repo.GetTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	systemID, err := s.repo.RestoreSystemDefault(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if errors.Is(err, repository.ErrInvalidState) {
		return nil, fmt.Errorf("%w: template bawaan sistem tidak dapat dikembalikan", ErrInvalidState)
	}
	if err != nil {
		return nil, err
	}
	if err := s.logTemplateAccess(ctx, tx, existing.DocumentTypeCode, &systemID, "TEMPLATE_UPDATE", actor,
		"Kembali ke default sistem dari template "+existing.TemplateCode); err != nil {
		return nil, err
	}
	tpl, err := s.repo.GetTemplate(ctx, tx, systemID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return tpl, nil
}

func (s *Service) DeleteTemplate(ctx context.Context, actor domain.ActorContext, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	existing, err := s.repo.GetTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.IsSystem {
		return ErrReadOnlySystem
	}
	hardDeleted, err := s.repo.DeleteTemplate(ctx, tx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var logTemplateID *int
	if !hardDeleted {
		logTemplateID = &id
	}
	note := "Template dihapus: " + existing.TemplateCode + " - " + existing.Name
	if err := s.logTemplateAccess(ctx, tx, existing.DocumentTypeCode, logTemplateID, "TEMPLATE_DELETE", actor, note); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) logTemplateAccess(ctx context.Context, exec dbtx.DBTX, docTypeCode string, templateID *int, action string, actor domain.ActorContext, notes string) error {
	userID := actor.UserID
	var actorPtr *string
	if userID != "" {
		actorPtr = &userID
	}
	var notesPtr *string
	if notes != "" {
		notesPtr = &notes
	}
	return s.repo.InsertAccessLog(ctx, exec, domain.AccessLogInput{
		DocumentTypeCode: docTypeCode,
		TemplateID:       templateID,
		Action:           action,
		ActorUserID:      actorPtr,
		Notes:            notesPtr,
	})
}

// -----------------------------------------------------------------------------
// Preview Sample
// -----------------------------------------------------------------------------

func (s *Service) PreviewSample(ctx context.Context, templateID int, override *domain.TemplateInput) (*domain.RenderResponse, error) {
	tpl, err := s.repo.GetTemplate(ctx, s.repo.DB(), templateID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), tpl.DocumentTypeCode)
	if err != nil {
		return nil, err
	}
	effective := *tpl
	if override != nil {
		if strings.TrimSpace(override.TitleTemplate) != "" {
			effective.TitleTemplate = override.TitleTemplate
		}
		if override.SubtitleTemplate != nil {
			effective.SubtitleTemplate = override.SubtitleTemplate
		}
		if override.HeaderText != nil {
			effective.HeaderText = override.HeaderText
		}
		if override.BodyIntroText != nil {
			effective.BodyIntroText = override.BodyIntroText
		}
		if override.BodyClosingText != nil {
			effective.BodyClosingText = override.BodyClosingText
		}
		if override.ConsentTitle != nil {
			effective.ConsentTitle = override.ConsentTitle
		}
		if override.ConsentText != nil {
			effective.ConsentText = override.ConsentText
		}
		if override.FooterText != nil {
			effective.FooterText = override.FooterText
		}
		if override.EndNoteText != nil {
			effective.EndNoteText = override.EndNoteText
		}
		effective.IsNeedConsent = override.IsNeedConsent
		if override.IsNeedSign != nil {
			effective.IsNeedSign = *override.IsNeedSign
		}
		if len(override.LayoutConfig) > 0 {
			if !json.Valid(override.LayoutConfig) {
				return nil, fmt.Errorf("%w: konfigurasi tata letak bukan JSON yang valid", ErrInvalidInput)
			}
			effective.LayoutConfig = override.LayoutConfig
		}
		if len(override.ColumnsConfig) > 0 {
			if !json.Valid(override.ColumnsConfig) {
				return nil, fmt.Errorf("%w: konfigurasi kolom bukan JSON yang valid", ErrInvalidInput)
			}
			effective.ColumnsConfig = override.ColumnsConfig
		}
		if len(override.Signatories) > 0 {
			signs := make([]domain.SignatoryInput, len(override.Signatories))
			copy(signs, override.Signatories)
			if err := validateSignatories(&signs); err != nil {
				return nil, err
			}
			effective.Signatories = make([]domain.Signatory, 0, len(signs))
			for _, sg := range signs {
				effective.Signatories = append(effective.Signatories, domain.Signatory{
					SlotKey: sg.SlotKey, Label: sg.Label, RoleHint: sg.RoleHint,
					SignerSource: sg.SignerSource, IsRequired: sg.IsRequired, SortOrder: sg.SortOrder,
				})
			}
		}
		// Validate placeholders of the override against the type.
		in := *override
		in.TemplateCode = effective.TemplateCode
		in.Name = effective.Name
		in.CompanyID = effective.CompanyID
		in.OutletID = effective.OutletID
		if err := validatePlaceholdersOnly(docType, in); err != nil {
			return nil, err
		}
	}
	data := sampleDocumentData(docType)
	rendered, copyText := renderTemplate(&effective, data)
	return &domain.RenderResponse{
		DocumentType:     *docType,
		ResolvedTemplate: rendered,
		Data:             *data,
		CopyText:         copyText,
		IsCopy:           false,
	}, nil
}

func validatePlaceholdersOnly(docType *domain.DocumentType, in domain.TemplateInput) error {
	allowed := make(map[string]bool, len(docType.AvailablePlaceholders))
	for _, p := range docType.AvailablePlaceholders {
		allowed[p.Key] = true
	}
	fields := []string{
		in.TitleTemplate, ptrVal(in.SubtitleTemplate), ptrVal(in.HeaderText),
		ptrVal(in.BodyIntroText), ptrVal(in.BodyClosingText), ptrVal(in.ConsentTitle),
		ptrVal(in.ConsentText), ptrVal(in.FooterText), ptrVal(in.EndNoteText),
	}
	for _, field := range fields {
		for _, m := range placeholderRe.FindAllStringSubmatch(field, -1) {
			if !allowed[m[1]] {
				return fmt.Errorf("%w: placeholder {{%s}} tidak tersedia untuk jenis dokumen %s", ErrInvalidInput, m[1], docType.Code)
			}
		}
	}
	return nil
}

func sampleDocumentData(docType *domain.DocumentType) *domain.NormalizedDocumentData {
	now := time.Now()
	ph := map[string]string{
		"document_number": "CONTOH-2026-0001", "document_date": "25 Des 2026",
		"document_date_long": "25 Desember 2026", "status": "Draf",
		"company_name": "PT Klinik Estetika Nusantara", "company_legal_name": "PT Klinik Estetika Nusantara",
		"company_address": "Jl. Contoh No. 1, Jakarta", "outlet_name": "Cabang Contoh",
		"outlet_address": "Jl. Cabang Contoh No. 2, Jakarta", "counterparty_name": "Mitra Contoh",
		"notes": "Catatan contoh dokumen.", "requester_name": "Budi Santoso",
		"department_name": "Operasional", "purpose": "Kebutuhan Operasional",
		"urgency": "Normal", "needed_by_date": "30 Des 2026", "total_items": "2",
		"source_outlet_name": "Cabang Asal", "target_outlet_name": "Cabang Tujuan",
		"courier_name": "Kurir Contoh", "tracking_number": "RESI-0001",
		"expected_delivery_date": "30 Des 2026", "vendor_name": "PT Vendor Contoh",
		"vendor_address": "Jl. Vendor No. 3", "vendor_phone": "021-5550001",
		"vendor_email": "vendor@contoh.id", "purchase_request_number": "PR-CONTOH-0001",
		"payment_terms": "Net 30", "subtotal_amount": "Rp 1.000.000",
		"discount_amount": "Rp 0", "tax_amount": "Rp 110.000", "total_amount": "Rp 1.110.000",
		"purchase_order_number": "PO-CONTOH-0001", "received_by_name": "Petugas Gudang",
		"received_at": "25 Des 2026", "shipping_cost": "Rp 25.000",
		"vendor_invoice_number": "INV-CONTOH-001", "bill_date": "25 Des 2026",
		"due_date": "24 Jan 2027", "shipping_fee_amount": "Rp 25.000",
		"paid_amount": "Rp 0", "remaining_amount": "Rp 1.110.000",
		"payment_status": "Belum Dibayar", "shipment_numbers": "SHP-CONTOH-0001",
		"vendor_bill_number": "BILL-CONTOH-0001", "payment_date": "25 Des 2026",
		"amount": "Rp 1.110.000", "payment_method": "Transfer Bank", "bank_name": "Bank Contoh",
		"reference_number": "REF-0001", "goods_receipt_number": "GRN-CONTOH-0001",
		"return_reason": "Barang Tidak Sesuai", "driver_name": "Pengemudi Contoh",
		"vehicle_plate_number": "B 1234 XYZ", "destination_address": "Jl. Tujuan No. 4",
		"destination_city": "Jakarta", "shipped_at": "25 Des 2026", "delivered_at": "-",
		"total_weight_gram": "1000", "total_packages": "1", "write_off_reason": "Kedaluwarsa",
		"reason_notes": "Barang melewati tanggal kedaluwarsa.", "approver_name": "Kepala Cabang",
		"approved_at": "25 Des 2026", "total_loss": "Rp 500.000", "total_weight": "2 kg",
		"evidence_photo_url": "", "description": "Contoh deskripsi jurnal",
		"source_document_number": "PO-CONTOH-0001", "event_type": "Pembelian",
		"transaction_date": "25 Des 2026", "posting_date": "25 Des 2026",
		"total_debit": "Rp 1.110.000", "total_credit": "Rp 1.110.000", "total_lines": "2",
	}
	for _, def := range docType.AvailablePlaceholders {
		if _, ok := ph[def.Key]; !ok {
			ph[def.Key] = "Contoh " + def.Label
		}
	}
	columns := docType.AvailableColumns
	if len(columns) == 0 {
		columns = []domain.ColumnDef{{Key: "item_name", Label: "Nama Barang"}}
	}
	rows := make([]map[string]any, 0, 2)
	for i := 1; i <= 2; i++ {
		row := map[string]any{}
		for _, c := range columns {
			switch c.Key {
			case "item_code":
				row[c.Key] = fmt.Sprintf("SKU-%03d", i)
			case "item_name":
				row[c.Key] = fmt.Sprintf("Produk Contoh %d", i)
			case "unit":
				row[c.Key] = "PCS"
			case "batch_number":
				row[c.Key] = "BATCH-001"
			case "expiry_date", "notes", "rejection_reason":
				row[c.Key] = "-"
			case "unit_price", "subtotal_amount", "discount_amount", "tax_amount", "total_cost", "unit_cost":
				row[c.Key] = "Rp 500.000"
			default:
				row[c.Key] = "10"
			}
		}
		rows = append(rows, row)
	}
	signers := map[string]string{}
	for _, sg := range []string{"pemohon", "kepala_cabang", "gudang", "pengaju", "penyetuju", "purchasing", "manajer", "admin_keuangan", "manajer_keuangan", "kasir_finance", "verifikator", "finance", "persetujuan_vendor", "kurir", "penerima", "petugas_qc", "kepala_gudang", "pelapor", "saksi", "penyusun", "pemeriksa"} {
		signers[sg] = "Nama Penanda Tangan"
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: "CONTOH-2026-0001",
		DocumentDate:   now,
		StatusLabel:    "Draf",
		CompanyID:      0,
		OutletID:       0,
		Company: domain.PartyBlock{
			Name: "PT Klinik Estetika Nusantara", Code: "CONTOH",
			Address: "Jl. Contoh No. 1, Jakarta", Phone: "021-5550000",
			Email: "info@contoh.id",
		},
		Outlet: domain.PartyBlock{
			Name: "Cabang Contoh", Code: "CBG-CONTOH",
			Address: "Jl. Cabang Contoh No. 2, Jakarta",
		},
		MetaFields: []domain.LabelValue{
			{Label: "Nomor Dokumen", Value: "CONTOH-2026-0001"},
			{Label: "Status", Value: "Draf"},
		},
		Columns: columns,
		Rows:    rows,
		Totals:  []domain.LabelValue{{Label: "Total", Value: "Rp 1.000.000"}},
		Notes:   "Catatan contoh dokumen.",
		Signatories: signers,
		Placeholders: ph,
	}
	return data
}

// -----------------------------------------------------------------------------
// Live render, archive render, snapshot & audit
// -----------------------------------------------------------------------------

func (s *Service) authorizeDocument(ctx context.Context, actor domain.ActorContext, docTypeCode string) (*domain.DocumentType, provider.Provider, error) {
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), docTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	p, ok := s.registry.Get(docType.Code)
	if !ok {
		return nil, nil, fmt.Errorf("%w: provider dokumen %s belum tersedia", ErrNotFound, docType.Code)
	}
	if s.permissions != nil && actor.UserID != "" {
		allowed, err := s.permissions.HasPermission(ctx, actor.UserID, actor.OutletID, docType.RequiredPermission)
		if err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, nil, ErrForbidden
		}
	}
	return docType, p, nil
}

func (s *Service) Render(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef, mode string) (*domain.RenderResponse, error) {
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return nil, fmt.Errorf("%w: referensi dokumen wajib diisi", ErrInvalidInput)
	}
	docType, p, err := s.authorizeDocument(ctx, actor, docTypeCode)
	if err != nil {
		return nil, err
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "live"
	}
	if mode != "live" && mode != "archive" {
		return nil, fmt.Errorf("%w: mode render harus live atau archive", ErrInvalidInput)
	}
	if mode == "archive" {
		snap, err := s.repo.GetLatestSnapshot(ctx, s.repo.DB(), docType.Code, sourceRef)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		var renderedTpl domain.RenderedTemplate
		var data domain.NormalizedDocumentData
		if err := json.Unmarshal(snap.RenderedTemplate, &renderedTpl); err != nil {
			return nil, fmt.Errorf("parse rendered template snapshot: %w", err)
		}
		if err := json.Unmarshal(snap.RenderedData, &data); err != nil {
			return nil, fmt.Errorf("parse rendered data snapshot: %w", err)
		}
		copyText := buildCopyText(&renderedTpl, &data, true)
		meta := snapshotMeta(snap, s.verificationURL(snap.VerificationToken), true)
		return &domain.RenderResponse{
			DocumentType:     *docType,
			ResolvedTemplate: renderedTpl,
			Data:             data,
			CopyText:         copyText,
			SnapshotMeta:     meta,
			VerificationURL:  meta.VerificationURL,
			IsCopy:           true,
		}, nil
	}
	data, err := p.FetchDocument(ctx, s.repo.DB(), sourceRef, actor)
	if errors.Is(err, provider.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tpl, err := s.repo.ResolveTemplate(ctx, s.repo.DB(), docType.Code, data.CompanyID, data.OutletID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: template aktif untuk jenis dokumen %s tidak ditemukan", ErrNotFound, docType.Code)
	}
	if err != nil {
		return nil, err
	}
	rendered, copyText := renderTemplate(tpl, data)
	resp := &domain.RenderResponse{
		DocumentType:     *docType,
		ResolvedTemplate: rendered,
		Data:             *data,
		CopyText:         copyText,
		IsCopy:           false,
	}
	if snap, err := s.repo.GetLatestSnapshot(ctx, s.repo.DB(), docType.Code, sourceRef); err == nil {
		meta := snapshotMeta(snap, s.verificationURL(snap.VerificationToken), false)
		resp.SnapshotMeta = meta
		resp.VerificationURL = meta.VerificationURL
	}
	return resp, nil
}

func (s *Service) CreateSnapshot(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef string) (*domain.RenderResponse, error) {
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return nil, fmt.Errorf("%w: referensi dokumen wajib diisi", ErrInvalidInput)
	}
	docType, p, err := s.authorizeDocument(ctx, actor, docTypeCode)
	if err != nil {
		return nil, err
	}
	data, err := p.FetchDocument(ctx, s.repo.DB(), sourceRef, actor)
	if errors.Is(err, provider.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tpl, err := s.repo.ResolveTemplate(ctx, s.repo.DB(), docType.Code, data.CompanyID, data.OutletID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: template aktif tidak ditemukan", ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	rendered, copyText := renderTemplate(tpl, data)
	renderedJSON, err := json.Marshal(rendered)
	if err != nil {
		return nil, err
	}
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(append(append([]byte{}, renderedJSON...), dataJSON...))
	sha := hex.EncodeToString(hash[:])

	// Idempotent: reuse an existing active snapshot for the same template
	// version. A revoked snapshot is immutable and cannot be re-issued under
	// the same template version; bump the template version instead.
	if existing, err := s.repo.GetSnapshotByKey(ctx, s.repo.DB(), docType.Code, sourceRef, tpl.ID, tpl.Version); err == nil {
		if existing.VerificationStatus == "REVOKED" {
			return nil, fmt.Errorf("%w: snapshot untuk template versi ini sudah dibatalkan", ErrInvalidState)
		}
		meta := snapshotMeta(existing, s.verificationURL(existing.VerificationToken), false)
		return &domain.RenderResponse{
			DocumentType:     *docType,
			ResolvedTemplate: rendered,
			Data:             *data,
			CopyText:         copyText,
			SnapshotMeta:     meta,
			VerificationURL:  meta.VerificationURL,
			IsCopy:           false,
		}, nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	var token *string
	if docType.IsPublicVerifiable {
		t, err := generateToken()
		if err != nil {
			return nil, err
		}
		token = &t
	}
	snap := &domain.Snapshot{
		DocumentTypeCode:   docType.Code,
		SourceDocumentRef:  sourceRef,
		DocumentNumber:     data.DocumentNumber,
		TemplateID:         tpl.ID,
		TemplateVersion:    tpl.Version,
		RenderedTemplate:   renderedJSON,
		RenderedData:       dataJSON,
		ContentSHA256:      sha,
		VerificationToken:  token,
		VerificationStatus: "ACTIVE",
		IssuedBy:           &actor.UserID,
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := s.repo.SupersedeActiveSnapshots(ctx, tx, docType.Code, sourceRef); err != nil {
		return nil, err
	}
	if err := s.repo.InsertSnapshot(ctx, tx, snap); err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: snapshot untuk template versi ini sudah ada", ErrDuplicate)
		}
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	meta := snapshotMeta(snap, s.verificationURL(snap.VerificationToken), false)
	return &domain.RenderResponse{
		DocumentType:     *docType,
		ResolvedTemplate: rendered,
		Data:             *data,
		CopyText:         copyText,
		SnapshotMeta:     meta,
		VerificationURL:  meta.VerificationURL,
		IsCopy:           false,
	}, nil
}

func (s *Service) AuditAccess(ctx context.Context, actor domain.ActorContext, ipHash, userAgent, docTypeCode, sourceRef, action, snapshotID, notes string) error {
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return fmt.Errorf("%w: referensi dokumen wajib diisi", ErrInvalidInput)
	}
	action = strings.ToUpper(strings.TrimSpace(action))
	switch action {
	case "PREVIEW", "PRINT", "DOWNLOAD_PDF", "COPY_TEXT":
	default:
		return fmt.Errorf("%w: aksi audit tidak dikenal", ErrInvalidInput)
	}
	docType, p, err := s.authorizeDocument(ctx, actor, docTypeCode)
	if err != nil {
		return err
	}
	if action == "COPY_TEXT" && !docType.SupportsCopyText {
		return fmt.Errorf("%w: salin teks tidak didukung untuk jenis dokumen ini", ErrInvalidState)
	}
	if _, err := p.FetchDocument(ctx, s.repo.DB(), sourceRef, actor); errors.Is(err, provider.ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var snapID *string
	if strings.TrimSpace(snapshotID) != "" {
		id := strings.TrimSpace(snapshotID)
		snapID = &id
	} else if snap, err := s.repo.GetLatestSnapshot(ctx, tx, docType.Code, sourceRef); err == nil {
		id := snap.ID
		snapID = &id
	}
	if action == "PRINT" || action == "DOWNLOAD_PDF" {
		if snapID != nil {
			if err := s.repo.IncrementSnapshotPrint(ctx, tx, *snapID); err != nil {
				return err
			}
		}
	}
	userID := actor.UserID
	var actorPtr *string
	if userID != "" {
		actorPtr = &userID
	}
	var ipPtr, uaPtr, notesPtr *string
	if strings.TrimSpace(ipHash) != "" {
		v := strings.TrimSpace(ipHash)
		ipPtr = &v
	}
	if strings.TrimSpace(userAgent) != "" {
		v := strings.TrimSpace(userAgent)
		uaPtr = &v
	}
	if strings.TrimSpace(notes) != "" {
		v := strings.TrimSpace(notes)
		notesPtr = &v
	}
	ref := sourceRef
	if err := s.repo.InsertAccessLog(ctx, tx, domain.AccessLogInput{
		DocumentTypeCode:  docType.Code,
		SourceDocumentRef: &ref,
		SnapshotID:        snapID,
		Action:            action,
		ActorUserID:       actorPtr,
		ActorIPHash:       ipPtr,
		UserAgent:         uaPtr,
		Notes:             notesPtr,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// -----------------------------------------------------------------------------
// Public QR verification
// -----------------------------------------------------------------------------

func (s *Service) PublicVerify(ctx context.Context, token, ipHash, userAgent string) (*domain.PublicVerificationDTO, error) {
	if !tokenRe.MatchString(token) {
		return nil, ErrNotFound
	}
	row, err := s.repo.GetSnapshotForPublicVerify(ctx, s.repo.DB(), token)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var renderedTpl domain.RenderedTemplate
	if err := json.Unmarshal(row.RenderedTemplate, &renderedTpl); err != nil {
		return nil, fmt.Errorf("parse rendered template publik: %w", err)
	}
	var data domain.NormalizedDocumentData
	if err := json.Unmarshal(row.RenderedData, &data); err != nil {
		return nil, fmt.Errorf("parse rendered data publik: %w", err)
	}
	statusLabel := publicStatusLabel(row.VerificationStatus)
	dto := &domain.PublicVerificationDTO{
		VerificationStatus: row.VerificationStatus,
		StatusLabel:        statusLabel,
		DocumentTypeName:   row.DocumentTypeName,
		DocumentNumber:     row.DocumentNumber,
		CompanyName:        data.Company.Name,
		IssuedDate:         formatDateLong(row.IssuedAt),
		TemplateVersion:    row.TemplateVersion,
		FingerprintShort:   shortHash(row.ContentSHA256),
		VerifiedAt:         time.Now(),
	}
	if dto.CompanyName == "" {
		dto.CompanyName = renderedTpl.HeaderText
	}
	if row.VerificationStatus == "REVOKED" {
		dto.RevokedReason = "Dokumen ini telah dibatalkan oleh penerbit."
		if row.RevokedAt != nil {
			dto.RevokedDate = formatDateLong(*row.RevokedAt)
		}
	} else if row.VerificationStatus == "SUPERSEDED" {
		dto.RevokedReason = "Dokumen ini telah digantikan oleh versi yang lebih baru."
		if row.RevokedAt != nil {
			dto.RevokedDate = formatDateLong(*row.RevokedAt)
		}
	}
	switch row.PublicMaskingPolicy {
	case "MINIMAL_LETTER":
		dto.DocumentTypeName = "Surat Resmi"
		dto.OutletName = ""
		dto.Signatories = nil
		dto.SummaryAmount = ""
	case "VENDOR_BILL_SUMMARY":
		dto.OutletName = data.Outlet.Name
		dto.SummaryAmount = summaryAmountOf(&data)
		dto.Signatories = publicSignatories(&renderedTpl, &data)
	case "STANDARD":
		dto.OutletName = data.Outlet.Name
		dto.Signatories = publicSignatories(&renderedTpl, &data)
	default:
		dto.OutletName = data.Outlet.Name
		dto.Signatories = publicSignatories(&renderedTpl, &data)
	}
	// Audit scan log only stores snapshot/type/ip hash and user agent; never
	// the raw token/query string.
	action := "PUBLIC_VERIFY_VALID"
	if row.VerificationStatus == "REVOKED" || row.VerificationStatus == "SUPERSEDED" {
		action = "PUBLIC_VERIFY_REVOKED"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var ipPtr, uaPtr *string
	if strings.TrimSpace(ipHash) != "" {
		v := strings.TrimSpace(ipHash)
		ipPtr = &v
	}
	if strings.TrimSpace(userAgent) != "" {
		v := strings.TrimSpace(userAgent)
		uaPtr = &v
	}
	snapID := row.ID
	if err := s.repo.InsertAccessLog(ctx, tx, domain.AccessLogInput{
		DocumentTypeCode: row.DocumentTypeCode,
		SnapshotID:       &snapID,
		Action:           action,
		ActorIPHash:      ipPtr,
		UserAgent:        uaPtr,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return dto, nil
}

func publicStatusLabel(status string) string {
	switch status {
	case "ACTIVE":
		return "Asli & Tercatat"
	case "REVOKED":
		return "Telah Dibatalkan"
	case "SUPERSEDED":
		return "Telah Digantikan"
	default:
		return "Tidak Dikenal"
	}
}

func shortHash(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func summaryAmountOf(data *domain.NormalizedDocumentData) string {
	if strings.TrimSpace(data.SummaryAmount) != "" {
		return data.SummaryAmount
	}
	for _, t := range data.Totals {
		if strings.EqualFold(strings.TrimSpace(t.Label), "Total") {
			return t.Value
		}
	}
	return ""
}

func publicSignatories(tpl *domain.RenderedTemplate, data *domain.NormalizedDocumentData) []domain.PublicSignatoryItem {
	items := make([]domain.PublicSignatoryItem, 0, len(tpl.Signatories))
	for _, sg := range tpl.Signatories {
		name := strings.TrimSpace(sg.SignerName)
		if name == "" && data.Signatories != nil {
			name = strings.TrimSpace(data.Signatories[sg.SlotKey])
		}
		status := "Menunggu"
		if name != "" {
			status = "Ditandatangani"
		} else {
			name = "-"
		}
		items = append(items, domain.PublicSignatoryItem{
			Label: sg.Label, Name: name, Role: sg.RoleHint, Status: status,
		})
	}
	return items
}

// RevokeSnapshot implements the cross-module revocation hook contract. It must
// be called with the same transaction (DBTX) as the cancelling mutation.
func (s *Service) RevokeSnapshot(ctx context.Context, tx dbtx.DBTX, docType, sourceRef, reason, actorID string) error {
	if tx == nil {
		tx = s.repo.DB()
	}
	docType = strings.ToUpper(strings.TrimSpace(docType))
	sourceRef = strings.TrimSpace(sourceRef)
	if docType == "" || sourceRef == "" {
		return nil
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Dokumen dibatalkan"
	}
	return s.repo.RevokeActiveSnapshots(ctx, tx, docType, sourceRef, reason, actorID)
}

// -----------------------------------------------------------------------------
// Rendering helpers
// -----------------------------------------------------------------------------

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("bangkitkan token verifikasi: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func escapeValue(s string) string {
	r := strings.NewReplacer("<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}

func sanitizeStatic(s string) string {
	r := strings.NewReplacer("<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func substitute(tpl string, ph map[string]string, escape bool) string {
	matches := placeholderRe.FindAllStringSubmatchIndex(tpl, -1)
	if len(matches) == 0 {
		if escape {
			return sanitizeStatic(tpl)
		}
		return tpl
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		keyStart, keyEnd := m[2], m[3]
		static := tpl[last:start]
		if escape {
			b.WriteString(sanitizeStatic(static))
		} else {
			b.WriteString(static)
		}
		key := tpl[keyStart:keyEnd]
		val := ph[key]
		if escape {
			val = escapeValue(val)
		}
		b.WriteString(val)
		last = end
	}
	tail := tpl[last:]
	if escape {
		b.WriteString(sanitizeStatic(tail))
	} else {
		b.WriteString(tail)
	}
	return b.String()
}

func renderTemplate(tpl *domain.DocumentTemplate, data *domain.NormalizedDocumentData) (domain.RenderedTemplate, string) {
	ph := map[string]string{}
	for k, v := range data.Placeholders {
		ph[k] = v
	}
	// Ensure common placeholders are always resolvable.
	defaults := map[string]string{
		"document_number":    data.DocumentNumber,
		"document_date":      formatDateShort(data.DocumentDate),
		"document_date_long": formatDateLong(data.DocumentDate),
		"status":             data.StatusLabel,
		"company_name":       data.Company.Name,
		"company_legal_name": data.Company.LegalName,
		"company_address":    data.Company.Address,
		"outlet_name":        data.Outlet.Name,
		"outlet_address":     data.Outlet.Address,
		"notes":              data.Notes,
	}
	if data.Counterparty != nil {
		defaults["counterparty_name"] = data.Counterparty.Name
	}
	for k, v := range defaults {
		if _, ok := ph[k]; !ok {
			ph[k] = v
		}
	}
	layout := tpl.LayoutConfig
	if len(layout) == 0 {
		layout = json.RawMessage(`{}`)
	}
	columns := tpl.ColumnsConfig
	if len(columns) == 0 {
		columns = json.RawMessage(`[]`)
	}
	signs := make([]domain.RenderedSignatory, 0, len(tpl.Signatories))
	for _, sg := range tpl.Signatories {
		roleHint := ""
		if sg.RoleHint != nil {
			roleHint = *sg.RoleHint
		}
		name := ""
		if data.Signatories != nil {
			name = strings.TrimSpace(data.Signatories[sg.SlotKey])
		}
		signs = append(signs, domain.RenderedSignatory{
			SlotKey: sg.SlotKey, Label: sg.Label, RoleHint: roleHint,
			SignerSource: sg.SignerSource, IsRequired: sg.IsRequired,
			SortOrder: sg.SortOrder, SignerName: name,
		})
	}
	rendered := domain.RenderedTemplate{
		ID:              tpl.ID,
		TemplateCode:    tpl.TemplateCode,
		Name:            tpl.Name,
		Version:         tpl.Version,
		IsSystem:        tpl.IsSystem,
		CompanyID:       tpl.CompanyID,
		OutletID:        tpl.OutletID,
		HeaderText:      substitute(ptrVal(tpl.HeaderText), ph, true),
		Title:           substitute(tpl.TitleTemplate, ph, true),
		Subtitle:        substitute(ptrVal(tpl.SubtitleTemplate), ph, true),
		BodyIntroText:   substitute(ptrVal(tpl.BodyIntroText), ph, true),
		BodyClosingText: substitute(ptrVal(tpl.BodyClosingText), ph, true),
		IsNeedConsent:   tpl.IsNeedConsent,
		ConsentTitle:    substitute(ptrVal(tpl.ConsentTitle), ph, true),
		ConsentText:     substitute(ptrVal(tpl.ConsentText), ph, true),
		FooterText:      substitute(ptrVal(tpl.FooterText), ph, true),
		EndNoteText:     substitute(ptrVal(tpl.EndNoteText), ph, true),
		IsNeedSign:      tpl.IsNeedSign,
		LayoutConfig:    layout,
		ColumnsConfig:   columns,
		Signatories:     signs,
	}
	copyText := buildCopyText(&rendered, data, false)
	return rendered, copyText
}

func buildCopyText(tpl *domain.RenderedTemplate, data *domain.NormalizedDocumentData, fromSnapshot bool) string {
	unescape := func(s string) string {
		if !fromSnapshot {
			return s
		}
		r := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'")
		return r.Replace(s)
	}
	var b strings.Builder
	writeLine := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			b.WriteString(s)
			b.WriteString("\n")
		}
	}
	writeLine(data.Company.Name)
	if data.Company.Address != "" {
		writeLine(data.Company.Address)
	}
	writeLine(data.Outlet.Name)
	b.WriteString("\n")
	writeLine(unescape(tpl.Title))
	writeLine(unescape(tpl.Subtitle))
	writeLine("Nomor: " + data.DocumentNumber)
	writeLine("Tanggal: " + formatDateLong(data.DocumentDate))
	writeLine("Status: " + data.StatusLabel)
	b.WriteString("\n")
	writeLine(unescape(tpl.BodyIntroText))
	for _, m := range data.MetaFields {
		if strings.TrimSpace(m.Value) != "" && m.Value != "-" {
			writeLine(m.Label + ": " + m.Value)
		}
	}
	if len(data.Columns) > 0 {
		b.WriteString("\n")
		headers := make([]string, 0, len(data.Columns))
		for _, c := range data.Columns {
			headers = append(headers, c.Label)
		}
		writeLine(strings.Join(headers, " | "))
		for _, row := range data.Rows {
			cells := make([]string, 0, len(data.Columns))
			for _, c := range data.Columns {
				cells = append(cells, fmt.Sprint(row[c.Key]))
			}
			writeLine(strings.Join(cells, " | "))
		}
	}
	if len(data.Totals) > 0 {
		b.WriteString("\n")
		for _, t := range data.Totals {
			writeLine(t.Label + ": " + t.Value)
		}
	}
	if strings.TrimSpace(data.Notes) != "" {
		b.WriteString("\n")
		writeLine("Catatan: " + data.Notes)
	}
	writeLine(unescape(tpl.BodyClosingText))
	if tpl.IsNeedConsent && strings.TrimSpace(tpl.ConsentText) != "" {
		b.WriteString("\n")
		writeLine(unescape(tpl.ConsentTitle))
		writeLine(unescape(tpl.ConsentText))
	}
	if tpl.IsNeedSign && len(tpl.Signatories) > 0 {
		b.WriteString("\n")
		for _, sg := range tpl.Signatories {
			name := strings.TrimSpace(sg.SignerName)
			if name == "" && data.Signatories != nil {
				name = strings.TrimSpace(data.Signatories[sg.SlotKey])
			}
			writeLine(sg.Label + ": " + name)
		}
	}
	if tpl.FooterText != "" {
		b.WriteString("\n")
		writeLine(unescape(tpl.FooterText))
	}
	if tpl.EndNoteText != "" {
		writeLine(unescape(tpl.EndNoteText))
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func snapshotMeta(s *domain.Snapshot, verificationURL string, isCopy bool) *domain.SnapshotMeta {
	return &domain.SnapshotMeta{
		ID:                 s.ID,
		DocumentNumber:     s.DocumentNumber,
		TemplateID:         s.TemplateID,
		TemplateVersion:    s.TemplateVersion,
		VerificationStatus: s.VerificationStatus,
		VerificationURL:    verificationURL,
		IssuedAt:           s.IssuedAt,
		PrintCount:         s.PrintCount,
		LastPrintedAt:      s.LastPrintedAt,
		IsCopy:             isCopy,
		ContentSHA256:      s.ContentSHA256,
	}
}

var monthShort = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
var monthLong = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func formatDateShort(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), monthShort[int(t.Month())-1], t.Year())
}

func formatDateLong(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), monthLong[int(t.Month())-1], t.Year())
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint") || strings.Contains(msg, "23505")
}
