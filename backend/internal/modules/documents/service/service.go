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
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	documentspdf "github.com/username/project-erp/backend/internal/modules/documents/pdf"
	"github.com/username/project-erp/backend/internal/modules/documents/provider"
	"github.com/username/project-erp/backend/internal/modules/documents/repository"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
	"github.com/username/project-erp/backend/internal/shared/storage"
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
	store       storage.ObjectStorage
	pdfClient   *documentspdf.Client
	uploadsRoot string
}

func New(repo *repository.Repository, reg *provider.Registry, permissions PermissionChecker, stores ...storage.ObjectStorage) *Service {
	if reg == nil {
		reg = provider.NewRegistry()
	}
	var store storage.ObjectStorage
	if len(stores) > 0 {
		store = stores[0]
	}
	gotenbergURL := strings.TrimSpace(os.Getenv("GOTENBERG_URL"))
	if gotenbergURL == "" {
		gotenbergURL = "http://gotenberg:3000"
	}
	timeoutSeconds := 30
	if raw := strings.TrimSpace(os.Getenv("GOTENBERG_TIMEOUT_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			timeoutSeconds = parsed
		}
	}
	uploadsRoot := strings.TrimSpace(os.Getenv("UPLOADS_ROOT"))
	if uploadsRoot == "" {
		uploadsRoot = "uploads"
	}
	return &Service{
		repo:        repo,
		registry:    reg,
		permissions: permissions,
		publicBase:  strings.TrimRight(strings.TrimSpace(os.Getenv("APP_PUBLIC_URL")), "/"),
		store:       store,
		pdfClient:   documentspdf.NewClient(gotenbergURL, time.Duration(timeoutSeconds)*time.Second),
		uploadsRoot: uploadsRoot,
	}
}

// ConfigurePDFExport overrides the Gotenberg sidecar endpoint/timeout. It is
// used by main wiring and by handler tests injecting an httptest mock.
func (s *Service) ConfigurePDFExport(baseURL string, timeout time.Duration) {
	s.pdfClient = documentspdf.NewClient(baseURL, timeout)
}

// SetUploadsRoot overrides the local uploads directory used to resolve
// PhotoRef paths for PDF export (defaults to ./uploads).
func (s *Service) SetUploadsRoot(dir string) {
	if strings.TrimSpace(dir) == "" {
		s.uploadsRoot = "uploads"
		return
	}
	s.uploadsRoot = strings.TrimSpace(dir)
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
	"WITNESS": true, "PATIENT": true, "AUDITOR": true, "MANUAL": true,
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

func (s *Service) PreviewSample(ctx context.Context, actor domain.ActorContext, templateID int, override *domain.TemplateInput) (*domain.RenderResponse, error) {
	actor = s.resolveActor(ctx, actor)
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
	applyCostGuard(docType.Code, actor, data, nil, docType)
	rendered, copyText := renderTemplate(&effective, data)
	resp := &domain.RenderResponse{
		DocumentType:     *docType,
		ResolvedTemplate: rendered,
		Data:             *data,
		CopyText:         copyText,
		IsCopy:           false,
	}
	applyCostGuard(docType.Code, actor, &resp.Data, resp, docType)
	return resp, nil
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
		// Katalog
		"item_type": "Produk", "item_code": "SKU-CONTOH-001", "item_name": "Produk Contoh",
		"category_name": "Perawatan Kulit", "unit_name": "PCS",
		"bom_count": "2", "regular_price": "Rp 500.000", "bottom_price": "Rp 400.000",
		"cost_amount": "Rp 250.000", "margin_amount": "Rp 250.000", "margin_percent": "50%",
		"scope_label": "Seluruh Cabang", "category_filter": "Semua Kategori",
		"generated_at": "25 Des 2026 10:00",
		// Kehadiran
		"employee_name": "Andini Prameswari", "employee_number": "EMP-CONTOH-001",
		"leave_number": "CUTI-CONTOH-0001", "leave_type_name": "Cuti Tahunan",
		"start_date": "25 Des 2026", "end_date": "26 Des 2026", "days_requested": "2",
		"reason":        "Keperluan keluarga",
		"decision_note": "Disetujui sesuai kuota cuti",
		"permit_number": "IZIN-CONTOH-0001", "permit_type_label": "Datang Terlambat",
		"work_date": "25 Des 2026", "permitted_time": "08:30", "approved_minutes": "30",
		// Kepegawaian
		"position_name": "Beauty Therapist", "job_level_name": "Junior",
		"employment_status": "Aktif", "joined_at": "01 Jan 2025",
		"email": "karyawan@contoh.id", "phone_number": "0812-3456-7890",
		"nik": "3171010101900001", "npwp": "01.234.567.8-901.000",
		"bpjs_kesehatan_no": "0001234567890", "bpjs_ketenagakerjaan_no": "12345678901",
		"bank_account_name": "Andini Prameswari", "bank_account_number": "1234567890",
		"str_number": "STR-2026-0001", "str_expiry_date": "31 Des 2027",
		"sip_number": "SIP-2026-0001", "sip_expiry_date": "31 Des 2027",
		"tenure_years": "1 tahun 11 bulan", "tenure_text": "1 tahun 11 bulan",
		"appraisal_period": "2026 Semester 1", "score": "85", "rating": "Baik",
		"reviewer_name": "Supervisor Klinik", "reviewed_at": "25 Des 2026",
		"evaluation_notes":  "Kinerja baik dan konsisten.",
		"action_type_label": "Surat Peringatan 1", "action_date": "25 Des 2026",
		"issuer_name": "Manajer HRD", "termination_date": "31 Des 2026",
		"last_working_date": "31 Des 2026", "exit_clearance_status": "Bersih",
		"handover_notes": "Seluruh tugas telah diserahterimakan.",
		"reason_name":    "Mengundurkan Diri", "reason_category_label": "Mengundurkan Diri",
		"action_date_label": "25 Des 2026",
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
			case "item_type":
				row[c.Key] = "Produk"
			case "category_name":
				row[c.Key] = "Perawatan Kulit"
			case "outlet_name":
				row[c.Key] = "Cabang Contoh"
			case "regular_price":
				row[c.Key] = "Rp 500.000"
			case "bottom_price":
				row[c.Key] = "Rp 400.000"
			case "cost_amount":
				row[c.Key] = "Rp 250.000"
			case "margin_amount":
				row[c.Key] = "Rp 250.000"
			case "bom_item_name":
				row[c.Key] = fmt.Sprintf("Bahan Contoh %d", i)
			case "bom_quantity":
				row[c.Key] = "2"
			case "bom_unit":
				row[c.Key] = "PCS"
			case "bom_wastage":
				row[c.Key] = "0"
			case "bom_unit_cost":
				row[c.Key] = "Rp 50.000"
			case "bom_line_cost":
				row[c.Key] = "Rp 100.000"
			default:
				row[c.Key] = "10"
			}
		}
		rows = append(rows, row)
	}
	signers := map[string]string{}
	for _, sg := range []string{"pemohon", "kepala_cabang", "gudang", "pengaju", "penyetuju", "purchasing", "manajer", "admin_keuangan", "manajer_keuangan", "kasir_finance", "verifikator", "finance", "persetujuan_vendor", "kurir", "penerima", "petugas_qc", "kepala_gudang", "pelapor", "saksi", "penyusun", "pemeriksa", "karyawan", "atasan", "hrd", "penilai", "manajemen_hrd", "atasan_it_gudang"} {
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
		Columns:      columns,
		Rows:         rows,
		Totals:       []domain.LabelValue{{Label: "Total", Value: "Rp 1.000.000"}},
		Notes:        "Catatan contoh dokumen.",
		Signatories:  signers,
		Placeholders: ph,
	}
	return data
}

// -----------------------------------------------------------------------------
// Live render, archive render, snapshot & audit
// -----------------------------------------------------------------------------

// resolveActor enriches the authenticated actor with role codes, employee id,
// finance flag and PII read permission needed by providers and guards.
func (s *Service) resolveActor(ctx context.Context, actor domain.ActorContext) domain.ActorContext {
	if actor.UserID != "" {
		if userType, err := s.repo.GetUserType(ctx, s.repo.DB(), actor.UserID); err == nil {
			actor.IsExternal = strings.EqualFold(strings.TrimSpace(userType), "EXTERNAL")
		}
		if roles, err := s.repo.ListRoleCodesByUser(ctx, s.repo.DB(), actor.UserID); err == nil {
			actor.Roles = roles
		}
		if actor.EmployeeID == "" {
			if eid, err := s.repo.GetEmployeeIDByUserID(ctx, s.repo.DB(), actor.UserID); err == nil {
				actor.EmployeeID = eid
			}
		}
	}
	if actor.IsExternal {
		// External accounts are always treated as non-finance and masked,
		// regardless of any read permission granted to their external role.
		actor.IsFinance = false
		actor.CanReadPII = false
		return actor
	}
	for _, r := range actor.Roles {
		switch strings.ToUpper(strings.TrimSpace(r)) {
		case "SUPER_ADMIN", "FINANCE_MGR":
			actor.IsFinance = true
		}
	}
	if s.permissions != nil && actor.UserID != "" {
		if ok, err := s.permissions.HasPermission(ctx, actor.UserID, actor.OutletID, "hr:pii:read"); err == nil && ok {
			actor.CanReadPII = true
		}
	}
	return actor
}

func (s *Service) hasAnyPermission(ctx context.Context, actor domain.ActorContext, perms ...string) bool {
	if s.permissions == nil || actor.UserID == "" {
		return false
	}
	for _, p := range perms {
		if ok, err := s.permissions.HasPermission(ctx, actor.UserID, actor.OutletID, p); err == nil && ok {
			return true
		}
	}
	return false
}

func (s *Service) hasRole(actor domain.ActorContext, codes ...string) bool {
	for _, have := range actor.Roles {
		for _, want := range codes {
			if strings.EqualFold(strings.TrimSpace(have), want) {
				return true
			}
		}
	}
	return false
}

func (s *Service) isHRDScopedRole(actor domain.ActorContext) bool {
	for _, role := range actor.Roles {
		code := strings.ToUpper(strings.TrimSpace(role))
		if code == "HR_MGR" || code == "HRD" || strings.HasPrefix(code, "HR_") || code == "HO_MANAGER" {
			return true
		}
	}
	return false
}

// canOperateSharedDevice ensures SHARED_DEVICE signing is only allowed for an
// operator with the document module permission, HRD, or Admin role.
func (s *Service) canOperateSharedDevice(ctx context.Context, actor domain.ActorContext, docType *domain.DocumentType) bool {
	if actor.UserID == "" || actor.IsExternal {
		return false
	}
	if s.hasRole(actor, "SUPER_ADMIN") || s.isHRDScopedRole(actor) {
		return true
	}
	perms := []string{"documents:signature:manage"}
	if docType != nil && strings.TrimSpace(docType.RequiredPermission) != "" {
		perms = append(perms, docType.RequiredPermission)
	}
	return s.hasAnyPermission(ctx, actor, perms...)
}

// canAssignSignatory authorizes signer assignment for PENDING slots: the
// snapshot creator, a holder of the document required permission (or signature
// manage), or HRD/Admin scoped roles.
func (s *Service) canAssignSignatory(ctx context.Context, actor domain.ActorContext, snap *domain.Snapshot, docType *domain.DocumentType) bool {
	if actor.UserID == "" || actor.IsExternal {
		return false
	}
	if snap != nil && snap.IssuedBy != nil && strings.TrimSpace(*snap.IssuedBy) == actor.UserID {
		return true
	}
	if s.hasRole(actor, "SUPER_ADMIN") || s.isHRDScopedRole(actor) {
		return true
	}
	perms := []string{"documents:signature:manage"}
	if docType != nil && strings.TrimSpace(docType.RequiredPermission) != "" {
		perms = append(perms, docType.RequiredPermission)
	}
	return s.hasAnyPermission(ctx, actor, perms...)
}

func pendingSeedsFromTemplate(tpl *domain.RenderedTemplate) []domain.PendingSlotSeed {
	if tpl == nil {
		return nil
	}
	seeds := make([]domain.PendingSlotSeed, 0, len(tpl.Signatories))
	for _, sg := range tpl.Signatories {
		seeds = append(seeds, domain.PendingSlotSeed{
			SlotKey:    sg.SlotKey,
			SignerName: strings.TrimSpace(sg.SignerName),
			SignerRole: strings.TrimSpace(sg.RoleHint),
		})
	}
	return seeds
}

func (s *Service) ensureSnapshotSlotsTx(ctx context.Context, exec dbtx.DBTX, snap *domain.Snapshot, tpl *domain.RenderedTemplate) error {
	if snap == nil || tpl == nil || !tpl.IsNeedSign || len(tpl.Signatories) == 0 {
		return nil
	}
	return s.repo.EnsurePendingSlots(ctx, exec, snap.ID, pendingSeedsFromTemplate(tpl))
}

// ensureSnapshotSlotsLazy safely initializes PENDING rows for legacy snapshots
// that were created before Fase 2A. Existing terminal rows are never touched.
func (s *Service) ensureSnapshotSlotsLazy(ctx context.Context, snap *domain.Snapshot) error {
	if snap == nil {
		return nil
	}
	var tpl domain.RenderedTemplate
	if err := json.Unmarshal(snap.RenderedTemplate, &tpl); err != nil {
		return nil
	}
	if !tpl.IsNeedSign || len(tpl.Signatories) == 0 {
		return nil
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := s.ensureSnapshotSlotsTx(ctx, tx, snap, &tpl); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func completionFromSignatures(tpl *domain.RenderedTemplate, signatures []domain.SignatureRecord) domain.SignatureCompletionSummary {
	summary := domain.SignatureCompletionSummary{CompletionStatus: "COMPLETE"}
	if tpl == nil || !tpl.IsNeedSign || len(tpl.Signatories) == 0 {
		return summary
	}
	bySlot := make(map[string]domain.SignatureRecord, len(signatures))
	for _, sig := range signatures {
		bySlot[sig.SlotKey] = sig
	}
	for _, slot := range tpl.Signatories {
		status := "PENDING"
		if sig, ok := bySlot[slot.SlotKey]; ok && strings.TrimSpace(sig.SignatureStatus) != "" {
			status = strings.ToUpper(strings.TrimSpace(sig.SignatureStatus))
		}
		switch status {
		case "SIGNED":
			summary.SignedCount++
		case "REFUSED_TO_SIGN":
			summary.RefusedCount++
		default:
			summary.PendingCount++
		}
		if slot.IsRequired && status != "SIGNED" {
			summary.RequiredRemaining++
		}
	}
	if summary.RequiredRemaining == 0 && summary.PendingCount == 0 {
		summary.CompletionStatus = "COMPLETE"
	} else if summary.SignedCount > 0 || summary.RefusedCount > 0 {
		summary.CompletionStatus = "PARTIAL"
	} else {
		summary.CompletionStatus = "PENDING"
	}
	return summary
}

func applyCompletionSummary(resp *domain.RenderResponse) {
	if resp == nil {
		return
	}
	summary := completionFromSignatures(&resp.ResolvedTemplate, resp.Signatures)
	resp.PendingCount = summary.PendingCount
	resp.SignedCount = summary.SignedCount
	resp.RefusedCount = summary.RefusedCount
	resp.RequiredRemaining = summary.RequiredRemaining
	resp.CompletionStatus = summary.CompletionStatus
	resp.CompletionSummary = &summary
}

func (s *Service) attachSignatures(ctx context.Context, resp *domain.RenderResponse, snap *domain.Snapshot, lazyInit bool) error {
	if resp == nil || snap == nil {
		applyCompletionSummary(resp)
		return nil
	}
	if lazyInit {
		if err := s.ensureSnapshotSlotsLazy(ctx, snap); err != nil {
			return err
		}
	}
	sigs, err := s.repo.ListSignaturesBySnapshot(ctx, s.repo.DB(), snap.ID)
	if err != nil {
		return err
	}
	s.enrichCapturedByNames(ctx, sigs)
	resp.Signatures = sigs
	applyCompletionSummary(resp)
	return nil
}

func (s *Service) enrichCapturedByNames(ctx context.Context, sigs []domain.SignatureRecord) {
	cache := make(map[string]string)
	for i := range sigs {
		if sigs[i].CapturedByUserID == nil || strings.TrimSpace(*sigs[i].CapturedByUserID) == "" {
			continue
		}
		uid := strings.TrimSpace(*sigs[i].CapturedByUserID)
		if name, ok := cache[uid]; ok {
			sigs[i].CapturedByName = name
			continue
		}
		name := ""
		if displayName, err := s.repo.GetUserDisplayName(ctx, s.repo.DB(), uid); err == nil {
			name = strings.TrimSpace(displayName)
		}
		cache[uid] = name
		sigs[i].CapturedByName = name
	}
}

func normalizePageLimit(page, limit, defaultLimit, maxLimit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

// enforceOwnership implements the row-level ownership guard for HR/Attendance
// documents: regular employees may only access documents belonging to
// themselves; HR/Attendance approvers and global roles follow branch scope.
func (s *Service) enforceOwnership(ctx context.Context, actor domain.ActorContext, docType *domain.DocumentType, sourceRef string) error {
	if docType == nil || !provider.IsOwnedDocumentType(docType.Code) {
		return nil
	}
	ownerEmployeeID, ownerOutletID, err := provider.ResolveOwnerEmployee(ctx, s.repo.DB(), docType.Code, sourceRef)
	if errors.Is(err, provider.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	module := provider.OwnedDocumentModule(docType.Code)
	var elevatedPerms []string
	if module == "attendance" {
		elevatedPerms = []string{"attendance:leave:approve", "attendance:permit:approve", "attendance:outlet:read"}
	} else {
		elevatedPerms = []string{"hr:employee:read"}
	}
	elevated := s.hasRole(actor, "SUPER_ADMIN") || s.hasAnyPermission(ctx, actor, elevatedPerms...)
	if !elevated {
		if actor.EmployeeID != "" && actor.EmployeeID == ownerEmployeeID {
			return nil
		}
		return ErrForbidden
	}
	// Elevated users still follow branch scope unless they hold a global role.
	global := s.hasRole(actor, "SUPER_ADMIN", "HR_MGR", "HO_MANAGER", "FINANCE_MGR")
	if !global && actor.UserID != "" {
		if ok, err := s.repo.UserHasGlobalScope(ctx, s.repo.DB(), actor.UserID); err == nil && ok {
			global = true
		}
	}
	if global {
		return nil
	}
	if actor.OutletID == nil || ownerOutletID == nil || *actor.OutletID != *ownerOutletID {
		return ErrForbidden
	}
	return nil
}

// costKeyRe matches sensitive cost/margin field keys and labels.
var costKeyRe = regexp.MustCompile(`(?i)(cost|cogs|margin|hpp)`)

func isCostKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	// Page layout margins (margin_mm, margin_top, ...) are not cost/margin data.
	if k == "margin_mm" || strings.HasPrefix(k, "margin_") {
		switch strings.TrimPrefix(k, "margin_") {
		case "mm", "top", "right", "bottom", "left":
			return false
		}
	}
	return costKeyRe.MatchString(k)
}

func stripCostRows(rows []map[string]any) []map[string]any {
	for _, row := range rows {
		for k := range row {
			if isCostKey(k) {
				delete(row, k)
			}
		}
	}
	return rows
}

func stripCostColumns(cols []domain.ColumnDef) []domain.ColumnDef {
	out := make([]domain.ColumnDef, 0, len(cols))
	for _, c := range cols {
		if isCostKey(c.Key) || isCostKey(c.Label) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func stripCostLabelValues(items []domain.LabelValue) []domain.LabelValue {
	out := make([]domain.LabelValue, 0, len(items))
	for _, it := range items {
		if isCostKey(it.Label) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func stripCostJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err == nil {
		kept := make([]map[string]any, 0, len(arr))
		for _, item := range arr {
			if key, ok := item["key"].(string); ok && isCostKey(key) {
				continue
			}
			if label, ok := item["label"].(string); ok && isCostKey(label) {
				continue
			}
			kept = append(kept, item)
		}
		if b, err := json.Marshal(kept); err == nil {
			return b
		}
		return raw
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		for k := range obj {
			if isCostKey(k) {
				delete(obj, k)
			}
		}
		if b, err := json.Marshal(obj); err == nil {
			return b
		}
	}
	return raw
}

// applyCostGuard removes every HPP/cost/margin field from document payloads
// and response metadata for non-finance/non-Super Admin actors on catalog
// document types. It is applied before rendering, snapshotting, copy-text and
// template sample previews so no response path can leak cost data.
func applyCostGuard(docTypeCode string, actor domain.ActorContext, data *domain.NormalizedDocumentData, resp *domain.RenderResponse, docType *domain.DocumentType) {
	code := strings.ToUpper(strings.TrimSpace(docTypeCode))
	if code != "CATALOG_SKU_SHEET" && code != "CATALOG_PRICE_LIST" {
		return
	}
	if actor.IsFinance {
		return
	}
	if data != nil {
		data.Columns = stripCostColumns(data.Columns)
		data.Rows = stripCostRows(data.Rows)
		data.MetaFields = stripCostLabelValues(data.MetaFields)
		data.Totals = stripCostLabelValues(data.Totals)
		for k := range data.Placeholders {
			if isCostKey(k) {
				delete(data.Placeholders, k)
			}
		}
		if len(data.Sections) > 0 {
			sections := make([]domain.DocumentSection, 0, len(data.Sections))
			for _, sec := range data.Sections {
				if isCostKey(sec.Key) || isCostKey(sec.Title) {
					continue
				}
				sec.Fields = stripCostLabelValues(sec.Fields)
				sec.Columns = stripCostColumns(sec.Columns)
				sec.Rows = stripCostRows(sec.Rows)
				sections = append(sections, sec)
			}
			data.Sections = sections
		}
	}
	if resp != nil {
		resp.Data.Columns = stripCostColumns(resp.Data.Columns)
		resp.Data.Rows = stripCostRows(resp.Data.Rows)
		resp.Data.MetaFields = stripCostLabelValues(resp.Data.MetaFields)
		resp.Data.Totals = stripCostLabelValues(resp.Data.Totals)
		for k := range resp.Data.Placeholders {
			if isCostKey(k) {
				delete(resp.Data.Placeholders, k)
			}
		}
		if len(resp.Data.Sections) > 0 {
			sections := make([]domain.DocumentSection, 0, len(resp.Data.Sections))
			for _, sec := range resp.Data.Sections {
				if isCostKey(sec.Key) || isCostKey(sec.Title) {
					continue
				}
				sec.Fields = stripCostLabelValues(sec.Fields)
				sec.Columns = stripCostColumns(sec.Columns)
				sec.Rows = stripCostRows(sec.Rows)
				sections = append(sections, sec)
			}
			resp.Data.Sections = sections
		}
		resp.DocumentType.AvailableColumns = stripCostColumns(resp.DocumentType.AvailableColumns)
		availablePH := make([]domain.PlaceholderDef, 0, len(resp.DocumentType.AvailablePlaceholders))
		for _, p := range resp.DocumentType.AvailablePlaceholders {
			if isCostKey(p.Key) || isCostKey(p.Label) {
				continue
			}
			availablePH = append(availablePH, p)
		}
		resp.DocumentType.AvailablePlaceholders = availablePH
		resp.ResolvedTemplate.ColumnsConfig = stripCostJSON(resp.ResolvedTemplate.ColumnsConfig)
		resp.ResolvedTemplate.LayoutConfig = stripCostJSON(resp.ResolvedTemplate.LayoutConfig)
		resp.CopyText = stripCostText(resp.CopyText)
	}
	if docType != nil {
		docType.AvailableColumns = stripCostColumns(docType.AvailableColumns)
	}
}

// stripCostText removes any residual cost/margin lines from copy text.
func stripCostText(text string) string {
	if text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "hpp") || strings.Contains(lower, "margin") ||
			strings.Contains(lower, "harga pokok") || strings.Contains(lower, "biaya satuan") ||
			strings.Contains(lower, "total biaya") || strings.Contains(lower, "bom_unit_cost") ||
			strings.Contains(lower, "bom_line_cost") || strings.Contains(lower, "cost_amount") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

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

// resolveDocumentAccess applies the shared document access guard used by both
// /render and /pdf: permission check for the document type, assigned-signer
// inbox bypass, and row-level HR/Attendance ownership enforcement.
// externalAssignedDocument resolves a document type/provider for an EXTERNAL
// account only when the account is assigned to a signature slot on the latest
// ACTIVE snapshot for that document source. This bypasses normal module
// permissions so external self-service works even with zero roles.
func (s *Service) externalAssignedDocument(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef string) (*domain.DocumentType, provider.Provider, error) {
	if actor.UserID == "" {
		return nil, nil, ErrForbidden
	}
	ok, err := s.repo.IsAssignedSignerForSource(ctx, s.repo.DB(), actor.UserID, docTypeCode, sourceRef)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, ErrForbidden
	}
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), docTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	p, okProv := s.registry.Get(docType.Code)
	if !okProv {
		return nil, nil, fmt.Errorf("%w: provider dokumen %s belum tersedia", ErrNotFound, docType.Code)
	}
	return docType, p, nil
}

func (s *Service) resolveDocumentAccess(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef string) (domain.ActorContext, string, *domain.DocumentType, provider.Provider, error) {
	actor = s.resolveActor(ctx, actor)
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return actor, sourceRef, nil, nil, fmt.Errorf("%w: referensi dokumen wajib diisi", ErrInvalidInput)
	}
	assignedBypass := false
	if actor.IsExternal {
		dt, pr, extErr := s.externalAssignedDocument(ctx, actor, docTypeCode, sourceRef)
		if extErr != nil {
			return actor, sourceRef, nil, nil, extErr
		}
		return actor, sourceRef, dt, pr, nil
	}
	docType, p, err := s.authorizeDocument(ctx, actor, docTypeCode)
	if err != nil && errors.Is(err, ErrForbidden) && actor.UserID != "" {
		if ok, okErr := s.repo.IsAssignedSignerForSource(ctx, s.repo.DB(), actor.UserID, docTypeCode, sourceRef); okErr == nil && ok {
			dt, dtErr := s.repo.GetTypeByCode(ctx, s.repo.DB(), docTypeCode)
			if dtErr == nil {
				if pr, okProv := s.registry.Get(dt.Code); okProv {
					docType, p, err = dt, pr, nil
					assignedBypass = true
				}
			}
		}
	}
	if err != nil {
		return actor, sourceRef, nil, nil, err
	}
	if ownErr := s.enforceOwnership(ctx, actor, docType, sourceRef); ownErr != nil && !assignedBypass {
		if errors.Is(ownErr, ErrForbidden) && actor.UserID != "" {
			if ok, okErr := s.repo.IsAssignedSignerForSource(ctx, s.repo.DB(), actor.UserID, docTypeCode, sourceRef); okErr == nil && ok {
				assignedBypass = true
			} else {
				return actor, sourceRef, nil, nil, ownErr
			}
		} else {
			return actor, sourceRef, nil, nil, ownErr
		}
	}
	return actor, sourceRef, docType, p, nil
}

func (s *Service) Render(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef, mode string) (*domain.RenderResponse, error) {
	var err error
	var docType *domain.DocumentType
	var p provider.Provider
	actor, sourceRef, docType, p, err = s.resolveDocumentAccess(ctx, actor, docTypeCode, sourceRef)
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
		applyCostGuard(docType.Code, actor, &data, nil, docType)
		if !actor.IsFinance {
			renderedTpl.ColumnsConfig = stripCostJSON(renderedTpl.ColumnsConfig)
			renderedTpl.LayoutConfig = stripCostJSON(renderedTpl.LayoutConfig)
		}
		copyText := buildCopyText(&renderedTpl, &data, true)
		meta := snapshotMeta(snap, s.verificationURL(snap.VerificationToken), true)
		resp := &domain.RenderResponse{
			DocumentType:     *docType,
			ResolvedTemplate: renderedTpl,
			Data:             data,
			CopyText:         copyText,
			SnapshotMeta:     meta,
			VerificationURL:  meta.VerificationURL,
			IsCopy:           true,
		}
		if err := s.attachSignatures(ctx, resp, snap, true); err != nil {
			return nil, err
		}
		applyCostGuard(docType.Code, actor, &resp.Data, resp, docType)
		return resp, nil
	}
	data, err := p.FetchDocument(ctx, s.repo.DB(), sourceRef, actor)
	if errors.Is(err, provider.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	applyCostGuard(docType.Code, actor, data, nil, docType)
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
		if err := s.attachSignatures(ctx, resp, snap, true); err != nil {
			return nil, err
		}
	} else {
		applyCompletionSummary(resp)
	}
	applyCostGuard(docType.Code, actor, &resp.Data, resp, docType)
	return resp, nil
}

func (s *Service) CreateSnapshot(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef string) (*domain.RenderResponse, error) {
	actor = s.resolveActor(ctx, actor)
	if actor.IsExternal {
		return nil, ErrForbidden
	}
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return nil, fmt.Errorf("%w: referensi dokumen wajib diisi", ErrInvalidInput)
	}
	docType, p, err := s.authorizeDocument(ctx, actor, docTypeCode)
	if err != nil {
		return nil, err
	}
	if err := s.enforceOwnership(ctx, actor, docType, sourceRef); err != nil {
		return nil, err
	}
	data, err := p.FetchDocument(ctx, s.repo.DB(), sourceRef, actor)
	if errors.Is(err, provider.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	applyCostGuard(docType.Code, actor, data, nil, docType)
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
		resp := &domain.RenderResponse{
			DocumentType:     *docType,
			ResolvedTemplate: rendered,
			Data:             *data,
			CopyText:         copyText,
			SnapshotMeta:     meta,
			VerificationURL:  meta.VerificationURL,
			IsCopy:           false,
		}
		if err := s.attachSignatures(ctx, resp, existing, true); err != nil {
			return nil, err
		}
		applyCostGuard(docType.Code, actor, &resp.Data, resp, docType)
		return resp, nil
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
	if err := s.ensureSnapshotSlotsTx(ctx, tx, snap, &rendered); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	meta := snapshotMeta(snap, s.verificationURL(snap.VerificationToken), false)
	resp := &domain.RenderResponse{
		DocumentType:     *docType,
		ResolvedTemplate: rendered,
		Data:             *data,
		CopyText:         copyText,
		SnapshotMeta:     meta,
		VerificationURL:  meta.VerificationURL,
		IsCopy:           false,
	}
	if err := s.attachSignatures(ctx, resp, snap, false); err != nil {
		return nil, err
	}
	applyCostGuard(docType.Code, actor, &resp.Data, resp, docType)
	return resp, nil
}

func (s *Service) AuditAccess(ctx context.Context, actor domain.ActorContext, ipHash, userAgent, docTypeCode, sourceRef, action, snapshotID, notes string) error {
	actor = s.resolveActor(ctx, actor)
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
	var docType *domain.DocumentType
	var p provider.Provider
	var err error
	if actor.IsExternal {
		docType, p, err = s.externalAssignedDocument(ctx, actor, docTypeCode, sourceRef)
	} else {
		docType, p, err = s.authorizeDocument(ctx, actor, docTypeCode)
	}
	if err != nil {
		return err
	}
	if !actor.IsExternal {
		if err := s.enforceOwnership(ctx, actor, docType, sourceRef); err != nil {
			return err
		}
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

func cleanOptionalString(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

// RecordSignature persists one signatory status (SIGNED, REFUSED_TO_SIGN or
// PENDING) for an ACTIVE snapshot, validating the slot against the frozen
// template, enforcing SELF_DEVICE vs SHARED_DEVICE authorization, locking
// terminal slots, and writing the audit trail in the same transaction.
// Fase 2A records capture_method = 'NONE' (no image capture yet).
func (s *Service) RecordSignature(ctx context.Context, actor domain.ActorContext, snapshotID string, in domain.RecordSignatureInput, ipHash ...string) (*domain.SignatureRecord, error) {
	actor = s.resolveActor(ctx, actor)
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return nil, fmt.Errorf("%w: snapshot wajib dipilih", ErrInvalidInput)
	}
	snap, err := s.repo.GetSnapshotByID(ctx, s.repo.DB(), snapshotID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if snap.VerificationStatus != "ACTIVE" {
		return nil, fmt.Errorf("%w: hanya snapshot berstatus ACTIVE yang dapat ditandatangani", ErrInvalidState)
	}
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), snap.DocumentTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	mode := strings.ToUpper(strings.TrimSpace(in.SigningMode))
	if mode == "" {
		mode = "SHARED_DEVICE"
	}
	if mode == "SIGNING_LINK" {
		return nil, fmt.Errorf("%w: mode SIGNING_LINK tidak diizinkan pada endpoint internal; gunakan SELF_DEVICE atau SHARED_DEVICE", ErrInvalidInput)
	}
	if mode != "SELF_DEVICE" && mode != "SHARED_DEVICE" {
		return nil, fmt.Errorf("%w: mode tanda tangan harus SELF_DEVICE atau SHARED_DEVICE", ErrInvalidInput)
	}
	if actor.IsExternal && mode != "SELF_DEVICE" {
		return nil, fmt.Errorf("%w: akun eksternal hanya dapat menandatangani melalui perangkat sendiri", ErrForbidden)
	}
	if mode == "SHARED_DEVICE" {
		if err := s.enforceOwnership(ctx, actor, docType, snap.SourceDocumentRef); err != nil {
			return nil, err
		}
	}
	var renderedTpl domain.RenderedTemplate
	if err := json.Unmarshal(snap.RenderedTemplate, &renderedTpl); err != nil {
		return nil, fmt.Errorf("parse rendered template snapshot: %w", err)
	}
	slotKey := strings.TrimSpace(in.SlotKey)
	var slot *domain.RenderedSignatory
	for i := range renderedTpl.Signatories {
		if renderedTpl.Signatories[i].SlotKey == slotKey {
			slot = &renderedTpl.Signatories[i]
			break
		}
	}
	if slot == nil {
		return nil, fmt.Errorf("%w: slot tanda tangan %s tidak tersedia pada template snapshot", ErrInvalidInput, slotKey)
	}
	if actor.IsExternal && !repository.IsExternalSignerSource(slot.SignerSource) {
		return nil, fmt.Errorf("%w: slot tanda tangan internal hanya untuk pengguna internal", ErrForbidden)
	}
	status := strings.ToUpper(strings.TrimSpace(in.SignatureStatus))
	switch status {
	case "SIGNED", "REFUSED_TO_SIGN", "PENDING":
	default:
		return nil, fmt.Errorf("%w: status tanda tangan harus SIGNED, REFUSED_TO_SIGN, atau PENDING", ErrInvalidInput)
	}
	notes := strings.TrimSpace(in.Notes)
	if status == "REFUSED_TO_SIGN" && notes == "" {
		return nil, fmt.Errorf("%w: alasan penolakan tanda tangan wajib diisi", ErrInvalidInput)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := s.ensureSnapshotSlotsTx(ctx, tx, snap, &renderedTpl); err != nil {
		return nil, err
	}
	existing, err := s.repo.GetSignatureBySlotForUpdate(ctx, tx, snap.ID, slotKey)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: slot tanda tangan %s belum terdaftar", ErrNotFound, slotKey)
	}
	if err != nil {
		return nil, err
	}
	if existing.SignatureStatus == "SIGNED" || existing.SignatureStatus == "REFUSED_TO_SIGN" {
		return nil, fmt.Errorf("%w: slot tanda tangan %s sudah terkunci dengan status %s", ErrInvalidState, slotKey, existing.SignatureStatus)
	}

	assigned := existing.AssignedUserID
	var signerUserID, capturedByUserID *string
	if mode == "SELF_DEVICE" {
		if assigned == nil || strings.TrimSpace(*assigned) == "" || actor.UserID == "" || strings.TrimSpace(*assigned) != actor.UserID {
			return nil, fmt.Errorf("%w: mode perangkat sendiri hanya untuk penanda tangan yang ditugaskan", ErrForbidden)
		}
		uid := actor.UserID
		signerUserID = &uid
		capturedByUserID = &uid
	} else {
		if !s.canOperateSharedDevice(ctx, actor, docType) {
			return nil, fmt.Errorf("%w: Anda tidak berwenang merekam tanda tangan di perangkat bersama", ErrForbidden)
		}
		if actor.UserID != "" {
			uid := actor.UserID
			capturedByUserID = &uid
		}
		signerUserID = assigned
	}

	consent := false
	if in.ConsentAccepted != nil {
		consent = *in.ConsentAccepted
	}
	if status == "SIGNED" && renderedTpl.IsNeedConsent && !consent {
		return nil, fmt.Errorf("%w: persetujuan penanda tangan wajib dicentang sebelum menandatangani", ErrInvalidInput)
	}

	captureMethod, normalizedImage, err := validateSignatureCaptureInput(status, in)
	if err != nil {
		return nil, err
	}

	signerName := strings.TrimSpace(existing.SignerName)
	if signerName == "" {
		signerName = strings.TrimSpace(slot.SignerName)
	}
	if signerName == "" {
		signerName = strings.TrimSpace(in.SignerName)
	}
	if signerName == "" && assigned != nil && strings.TrimSpace(*assigned) != "" {
		if opt, optErr := s.repo.GetSignerUserByID(ctx, tx, *assigned); optErr == nil && opt != nil {
			signerName = strings.TrimSpace(opt.FullName)
		}
		if signerName == "" {
			if name, optErr := s.repo.GetAnyUserDisplayName(ctx, tx, *assigned); optErr == nil {
				signerName = strings.TrimSpace(name)
			}
		}
	}
	if signerName == "" && mode == "SELF_DEVICE" {
		signerName = strings.TrimSpace(actor.Username)
	}
	if signerName == "" {
		return nil, fmt.Errorf("%w: nama penanda tangan wajib diisi", ErrInvalidInput)
	}
	signerRole := strings.TrimSpace(existing.SignerRole)
	if signerRole == "" {
		signerRole = strings.TrimSpace(slot.RoleHint)
	}
	if signerRole == "" {
		signerRole = strings.TrimSpace(in.SignerRole)
	}
	ip := ""
	if len(ipHash) > 0 {
		ip = strings.TrimSpace(ipHash[0])
	}
	var ipPtr *string
	if ip != "" {
		ipPtr = &ip
	}

	// Store the sanitized PNG before the DB mutation and delete it again on
	// every error path until the transaction has committed successfully.
	var imageKeyPtr *string
	var imageSHAPtr *string
	imageWritten := false
	if normalizedImage != nil {
		if s.store == nil {
			return nil, fmt.Errorf("%w: penyimpanan gambar tanda tangan belum dikonfigurasi", ErrInvalidState)
		}
		now := time.Now().UTC()
		key := fmt.Sprintf("signatures/%s/%s/%s.png", now.Format("2006"), now.Format("01"), uuid.NewString())
		if err := s.store.Put(ctx, key, normalizedImage.PNG, "image/png"); err != nil {
			return nil, fmt.Errorf("simpan gambar tanda tangan: %w", err)
		}
		imageWritten = true
		defer func() {
			if imageWritten {
				cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = s.store.Delete(cleanCtx, key)
			}
		}()
		imageKeyPtr = &key
		sha := normalizedImage.SHA256
		imageSHAPtr = &sha
	}

	record := domain.SignatureRecord{
		SnapshotID:        snap.ID,
		SlotKey:           slotKey,
		SignerUserID:      signerUserID,
		AssignedUserID:    assigned,
		CapturedByUserID:  capturedByUserID,
		SigningMode:       mode,
		CaptureMethod:     &captureMethod,
		SignerName:        signerName,
		SignerRole:        signerRole,
		SignatureStatus:   status,
		ConsentAccepted:   consent,
		ActorIPHash:       ipPtr,
		Notes:             notes,
		SignatureImageKey: imageKeyPtr,
		SignatureSHA256:   imageSHAPtr,
	}
	saved, err := s.repo.UpsertSignature(ctx, tx, record)
	if err != nil {
		return nil, err
	}
	ref := snap.SourceDocumentRef
	var actorPtr *string
	if actor.UserID != "" {
		actorPtr = &actor.UserID
	}
	note := "Status tanda tangan slot " + slotKey + " dicatat sebagai " + status + " (" + mode + ", " + captureMethod + ")"
	if notes != "" {
		note += ": " + notes
	}
	if err := s.repo.InsertAccessLog(ctx, tx, domain.AccessLogInput{
		DocumentTypeCode:  docType.Code,
		SourceDocumentRef: &ref,
		SnapshotID:        &snap.ID,
		Action:            "SIGNATURE_RECORD",
		ActorUserID:       actorPtr,
		ActorIPHash:       ipPtr,
		Notes:             &note,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	imageWritten = false
	loaded := []domain.SignatureRecord{*saved}
	s.enrichCapturedByNames(ctx, loaded)
	saved = &loaded[0]
	return saved, nil
}

func validateSignatureCaptureInput(status string, in domain.RecordSignatureInput) (string, *NormalizedSignatureImage, error) {
	rawCapture := strings.ToUpper(strings.TrimSpace(in.CaptureMethod))
	hasFile := in.HasImageFile || len(in.ImageData) > 0
	switch status {
	case "SIGNED":
		if rawCapture == "NONE" || rawCapture == "" {
			return "", nil, fmt.Errorf("%w: capture_method wajib DRAW atau UPLOAD untuk tanda tangan baru; NONE tidak diizinkan", ErrInvalidInput)
		}
		if rawCapture != "DRAW" && rawCapture != "UPLOAD" {
			return "", nil, fmt.Errorf("%w: capture_method harus DRAW atau UPLOAD", ErrInvalidInput)
		}
		if !hasFile || len(in.ImageData) == 0 {
			return "", nil, fmt.Errorf("%w: berkas gambar tanda tangan wajib diunggah untuk status SIGNED", ErrInvalidInput)
		}
		img, err := ValidateAndNormalizeSignatureImage(in.ImageData)
		if err != nil {
			return "", nil, err
		}
		return rawCapture, img, nil
	case "REFUSED_TO_SIGN":
		if rawCapture != "" && rawCapture != "NONE" {
			return "", nil, fmt.Errorf("%w: capture_method harus NONE untuk penolakan tanda tangan", ErrInvalidInput)
		}
		if hasFile {
			return "", nil, fmt.Errorf("%w: penolakan tanda tangan tidak boleh melampirkan berkas gambar", ErrInvalidInput)
		}
		return "NONE", nil, nil
	default: // PENDING
		if rawCapture != "" && rawCapture != "NONE" {
			return "", nil, fmt.Errorf("%w: capture_method harus NONE untuk status PENDING", ErrInvalidInput)
		}
		if hasFile {
			return "", nil, fmt.Errorf("%w: status PENDING tidak boleh melampirkan berkas gambar", ErrInvalidInput)
		}
		return "NONE", nil, nil
	}
}

// GetSignatureImage authorizes and returns the private signature PNG for the
// RBAC-protected proxy endpoint, writing SIGNATURE_IMAGE_VIEW to the audit log.
func (s *Service) GetSignatureImage(ctx context.Context, actor domain.ActorContext, signatureID, ipHash, userAgent string) (*domain.SignatureImage, error) {
	actor = s.resolveActor(ctx, actor)
	signatureID = strings.TrimSpace(signatureID)
	if _, err := uuid.Parse(signatureID); err != nil {
		return nil, ErrNotFound
	}
	sig, err := s.repo.GetSignatureByID(ctx, s.repo.DB(), signatureID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sig.SignatureImageKey == nil || strings.TrimSpace(*sig.SignatureImageKey) == "" || sig.SignatureStatus != "SIGNED" {
		return nil, ErrNotFound
	}
	snap, err := s.repo.GetSnapshotByID(ctx, s.repo.DB(), sig.SnapshotID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), snap.DocumentTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	allowed := false
	if actor.UserID != "" {
		if actor.IsExternal {
			if assigned, aErr := s.repo.IsAssignedSignerForSnapshot(ctx, s.repo.DB(), actor.UserID, snap.ID); aErr == nil && assigned {
				allowed = true
			}
		} else {
			if s.permissions != nil {
				if ok, permErr := s.permissions.HasPermission(ctx, actor.UserID, actor.OutletID, docType.RequiredPermission); permErr == nil && ok {
					if ownErr := s.enforceOwnership(ctx, actor, docType, snap.SourceDocumentRef); ownErr == nil {
						allowed = true
					}
				}
			}
			if !allowed {
				if assigned, aErr := s.repo.IsAssignedSignerForSnapshot(ctx, s.repo.DB(), actor.UserID, snap.ID); aErr == nil && assigned {
					allowed = true
				}
			}
		}
	}
	if !allowed {
		return nil, ErrForbidden
	}
	if s.store == nil {
		return nil, fmt.Errorf("%w: penyimpanan gambar tanda tangan belum dikonfigurasi", ErrInvalidState)
	}
	data, err := s.store.Get(ctx, *sig.SignatureImageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("baca gambar tanda tangan: %w", err)
	}
	var ipPtr *string
	if strings.TrimSpace(ipHash) != "" {
		h := strings.TrimSpace(ipHash)
		ipPtr = &h
	}
	var actorPtr *string
	if actor.UserID != "" {
		actorPtr = &actor.UserID
	}
	ref := snap.SourceDocumentRef
	note := "Melihat gambar tanda tangan slot " + sig.SlotKey
	var uaPtr *string
	if ua := strings.TrimSpace(userAgent); ua != "" {
		uaPtr = &ua
	}
	if err := s.repo.InsertAccessLog(ctx, s.repo.DB(), domain.AccessLogInput{
		DocumentTypeCode:  docType.Code,
		SourceDocumentRef: &ref,
		SnapshotID:        &snap.ID,
		Action:            "SIGNATURE_IMAGE_VIEW",
		ActorUserID:       actorPtr,
		ActorIPHash:       ipPtr,
		UserAgent:         uaPtr,
		Notes:             &note,
	}); err != nil {
		return nil, err
	}
	return &domain.SignatureImage{SignatureID: sig.ID, PNG: data}, nil
}

// AssignSignatory updates the signer of a PENDING slot on an ACTIVE snapshot.
// It validates internal employees/users or allows manual external signers,
// never mutates content_sha256, and writes SIGNER_ASSIGNED in the same tx.
func (s *Service) AssignSignatory(ctx context.Context, actor domain.ActorContext, snapshotID, slotKey string, in domain.AssignSignatoryInput) (*domain.SignatureRecord, error) {
	actor = s.resolveActor(ctx, actor)
	if actor.IsExternal {
		return nil, ErrForbidden
	}
	snapshotID = strings.TrimSpace(snapshotID)
	slotKey = strings.TrimSpace(slotKey)
	if snapshotID == "" || slotKey == "" {
		return nil, fmt.Errorf("%w: snapshot dan slot penanda tangan wajib dipilih", ErrInvalidInput)
	}
	snap, err := s.repo.GetSnapshotByID(ctx, s.repo.DB(), snapshotID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if snap.VerificationStatus != "ACTIVE" {
		return nil, fmt.Errorf("%w: penanda tangan hanya dapat ditetapkan pada snapshot ACTIVE", ErrInvalidState)
	}
	docType, err := s.repo.GetTypeByCode(ctx, s.repo.DB(), snap.DocumentTypeCode)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !s.canAssignSignatory(ctx, actor, snap, docType) {
		return nil, fmt.Errorf("%w: Anda tidak berwenang menetapkan penanda tangan dokumen ini", ErrForbidden)
	}
	if err := s.enforceOwnership(ctx, actor, docType, snap.SourceDocumentRef); err != nil {
		return nil, err
	}
	var renderedTpl domain.RenderedTemplate
	if err := json.Unmarshal(snap.RenderedTemplate, &renderedTpl); err != nil {
		return nil, fmt.Errorf("parse rendered template snapshot: %w", err)
	}
	var slot *domain.RenderedSignatory
	for i := range renderedTpl.Signatories {
		if renderedTpl.Signatories[i].SlotKey == slotKey {
			slot = &renderedTpl.Signatories[i]
			break
		}
	}
	if slot == nil {
		return nil, fmt.Errorf("%w: slot tanda tangan %s tidak tersedia pada template snapshot", ErrInvalidInput, slotKey)
	}
	source := strings.ToUpper(strings.TrimSpace(slot.SignerSource))
	employeeID := cleanOptionalString(in.EmployeeID)
	assignedUserID := cleanOptionalString(in.AssignedUserID)

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := s.ensureSnapshotSlotsTx(ctx, tx, snap, &renderedTpl); err != nil {
		return nil, err
	}
	existing, err := s.repo.GetSignatureBySlotForUpdate(ctx, tx, snap.ID, slotKey)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: slot tanda tangan %s belum terdaftar", ErrNotFound, slotKey)
	}
	if err != nil {
		return nil, err
	}
	if existing.SignatureStatus == "SIGNED" || existing.SignatureStatus == "REFUSED_TO_SIGN" {
		return nil, fmt.Errorf("%w: slot tanda tangan %s sudah terkunci dengan status %s", ErrInvalidState, slotKey, existing.SignatureStatus)
	}

	var resolved *domain.SignerOption
	externalSlot := repository.IsExternalSignerSource(source)
	if assignedUserID != nil {
		var opt *domain.SignerOption
		var lookupErr error
		if externalSlot {
			opt, lookupErr = s.repo.GetExternalSignerUserByID(ctx, tx, *assignedUserID)
			if errors.Is(lookupErr, repository.ErrNotFound) {
				opt, lookupErr = s.repo.GetSignerUserByID(ctx, tx, *assignedUserID)
			}
		} else {
			opt, lookupErr = s.repo.GetSignerUserByID(ctx, tx, *assignedUserID)
		}
		if errors.Is(lookupErr, repository.ErrNotFound) {
			if externalSlot {
				return nil, fmt.Errorf("%w: akun pengguna penanda tangan tidak ditemukan atau nonaktif", ErrInvalidInput)
			}
			return nil, fmt.Errorf("%w: slot internal hanya menerima akun pengguna internal yang aktif", ErrInvalidInput)
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		if opt.EmployeeID != "" && !opt.IsActive {
			return nil, fmt.Errorf("%w: karyawan penanda tangan tidak aktif", ErrInvalidInput)
		}
		resolved = opt
	}
	if employeeID != nil {
		opt, lookupErr := s.repo.GetSignerEmployeeByID(ctx, tx, *employeeID)
		if errors.Is(lookupErr, repository.ErrNotFound) {
			return nil, fmt.Errorf("%w: karyawan penanda tangan tidak ditemukan", ErrInvalidInput)
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		if !opt.IsActive {
			return nil, fmt.Errorf("%w: karyawan penanda tangan tidak aktif", ErrInvalidInput)
		}
		if resolved != nil && assignedUserID != nil && opt.UserID != nil && strings.TrimSpace(*opt.UserID) != strings.TrimSpace(*assignedUserID) {
			return nil, fmt.Errorf("%w: akun pengguna tidak sesuai dengan karyawan yang dipilih", ErrInvalidInput)
		}
		resolved = opt
		if assignedUserID == nil && opt.HasERPAccount && opt.UserID != nil {
			v := strings.TrimSpace(*opt.UserID)
			if v != "" {
				assignedUserID = &v
			}
		}
	}

	manualAllowed := externalSlot
	if resolved == nil && assignedUserID == nil && !manualAllowed {
		return nil, fmt.Errorf("%w: penanda tangan internal wajib memilih karyawan atau pengguna ERP aktif", ErrInvalidInput)
	}

	signerName := strings.TrimSpace(in.SignerName)
	if signerName == "" && resolved != nil {
		signerName = strings.TrimSpace(resolved.FullName)
	}
	if signerName == "" {
		signerName = strings.TrimSpace(existing.SignerName)
	}
	if signerName == "" {
		return nil, fmt.Errorf("%w: nama penanda tangan wajib diisi", ErrInvalidInput)
	}
	signerRole := strings.TrimSpace(in.SignerRole)
	if signerRole == "" && resolved != nil {
		if strings.TrimSpace(resolved.PositionName) != "" {
			signerRole = strings.TrimSpace(resolved.PositionName)
		} else {
			signerRole = strings.TrimSpace(resolved.RoleBadge)
		}
	}
	if signerRole == "" {
		signerRole = strings.TrimSpace(existing.SignerRole)
	}
	if signerRole == "" {
		signerRole = strings.TrimSpace(slot.RoleHint)
	}

	saved, err := s.repo.UpdateSignatureAssignment(ctx, tx, snap.ID, slotKey, assignedUserID, signerName, signerRole)
	if errors.Is(err, repository.ErrInvalidState) {
		return nil, fmt.Errorf("%w: slot tanda tangan %s sudah terkunci", ErrInvalidState, slotKey)
	}
	if err != nil {
		return nil, err
	}
	ref := snap.SourceDocumentRef
	var actorPtr *string
	if actor.UserID != "" {
		actorPtr = &actor.UserID
	}
	note := "Penanda tangan slot " + slotKey + " ditetapkan kepada " + signerName
	if signerRole != "" {
		note += " (" + signerRole + ")"
	}
	if err := s.repo.InsertAccessLog(ctx, tx, domain.AccessLogInput{
		DocumentTypeCode:  docType.Code,
		SourceDocumentRef: &ref,
		SnapshotID:        &snap.ID,
		Action:            "SIGNER_ASSIGNED",
		ActorUserID:       actorPtr,
		Notes:             &note,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return saved, nil
}

// SearchSigners returns compact active signer candidates for the AJAX select.
func (s *Service) SearchSigners(ctx context.Context, actor domain.ActorContext, f domain.SignerSearchFilter) ([]domain.SignerOption, int64, error) {
	actor = s.resolveActor(ctx, actor)
	if actor.UserID == "" {
		return nil, 0, ErrForbidden
	}
	if s.permissions != nil {
		allowed := s.hasAnyPermission(ctx, actor,
			"documents:template:read", "documents:signature:manage",
			"hr:employee:read", "hr:self:read", "attendance:self:read")
		if !allowed {
			return nil, 0, fmt.Errorf("%w: Anda tidak memiliki akses ke pencarian penanda tangan", ErrForbidden)
		}
	}
	page, limit := normalizePageLimit(f.Page, f.Limit, 15, 50)
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	if offset == 0 && page > 1 {
		offset = (page - 1) * limit
	}
	if f.Offset > 0 {
		page = offset/limit + 1
	}
	f.Page = page
	f.Limit = limit
	f.Offset = offset
	return s.repo.SearchSigners(ctx, s.repo.DB(), f)
}

// ListPendingSignatures returns the current user's PENDING slots in ACTIVE
// snapshots, with anti-leak metadata only.
func (s *Service) ListPendingSignatures(ctx context.Context, actor domain.ActorContext, f domain.PendingSignatureFilter) ([]domain.PendingSignatureItem, int64, int64, int, int, error) {
	actor = s.resolveActor(ctx, actor)
	if actor.UserID == "" {
		return nil, 0, 0, 0, 0, ErrForbidden
	}
	page, limit := normalizePageLimit(f.Page, f.Limit, 15, 100)
	f.Page = page
	f.Limit = limit
	items, total, required, err := s.repo.ListPendingSignaturesByUser(ctx, s.repo.DB(), actor.UserID, f)
	if err != nil {
		return nil, 0, 0, page, limit, err
	}
	return items, total, required, page, limit, nil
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
	sigs, _ := s.repo.ListSignaturesBySnapshot(ctx, s.repo.DB(), row.ID)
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
		dto.Signatories = publicSignatories(&renderedTpl, &data, sigs)
	case "STANDARD":
		dto.OutletName = data.Outlet.Name
		dto.Signatories = publicSignatories(&renderedTpl, &data, sigs)
	default:
		dto.OutletName = data.Outlet.Name
		dto.Signatories = publicSignatories(&renderedTpl, &data, sigs)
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

func publicSignatories(tpl *domain.RenderedTemplate, data *domain.NormalizedDocumentData, signatures []domain.SignatureRecord) []domain.PublicSignatoryItem {
	bySlot := make(map[string]domain.SignatureRecord, len(signatures))
	for _, sig := range signatures {
		bySlot[sig.SlotKey] = sig
	}
	items := make([]domain.PublicSignatoryItem, 0, len(tpl.Signatories))
	for _, sg := range tpl.Signatories {
		name := strings.TrimSpace(sg.SignerName)
		if name == "" && data.Signatories != nil {
			name = strings.TrimSpace(data.Signatories[sg.SlotKey])
		}
		status := "Menunggu"
		if sig, ok := bySlot[sg.SlotKey]; ok {
			if strings.TrimSpace(sig.SignerName) != "" {
				name = strings.TrimSpace(sig.SignerName)
			}
			switch sig.SignatureStatus {
			case "SIGNED":
				status = "Ditandatangani"
			case "REFUSED_TO_SIGN":
				status = "Menolak Menandatangani"
			case "PENDING":
				status = "Menunggu"
			}
		} else if name != "" {
			status = "Ditandatangani"
		}
		if name == "" {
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
	for _, sec := range data.Sections {
		title := strings.TrimSpace(sec.Title)
		hasContent := strings.TrimSpace(sec.Text) != "" || len(sec.Fields) > 0 || len(sec.Rows) > 0
		if title == "" && !hasContent {
			continue
		}
		b.WriteString("\n")
		writeLine(title)
		if strings.TrimSpace(sec.Text) != "" {
			writeLine(sec.Text)
		}
		switch sec.Layout {
		case "table":
			if len(sec.Columns) > 0 {
				headers := make([]string, 0, len(sec.Columns))
				for _, c := range sec.Columns {
					headers = append(headers, c.Label)
				}
				writeLine(strings.Join(headers, " | "))
				for _, row := range sec.Rows {
					cells := make([]string, 0, len(sec.Columns))
					for _, c := range sec.Columns {
						cells = append(cells, fmt.Sprint(row[c.Key]))
					}
					writeLine(strings.Join(cells, " | "))
				}
			}
		default:
			for _, f := range sec.Fields {
				if strings.TrimSpace(f.Value) != "" && f.Value != "-" {
					writeLine(f.Label + ": " + f.Value)
				}
			}
			if len(sec.Columns) > 0 && len(sec.Rows) > 0 {
				headers := make([]string, 0, len(sec.Columns))
				for _, c := range sec.Columns {
					headers = append(headers, c.Label)
				}
				writeLine(strings.Join(headers, " | "))
				for _, row := range sec.Rows {
					cells := make([]string, 0, len(sec.Columns))
					for _, c := range sec.Columns {
						cells = append(cells, fmt.Sprint(row[c.Key]))
					}
					writeLine(strings.Join(cells, " | "))
				}
			}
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
		IssuedBy:           s.IssuedBy,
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
