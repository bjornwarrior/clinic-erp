package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/modules/documents/repository"
	"github.com/username/project-erp/backend/internal/modules/documents/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
	"golang.org/x/time/rate"
)

var tokenFormatRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

type Handler struct {
	service *service.Service
	limiter *ipRateLimiter
}

func NewHandler(s *service.Service) *Handler {
	return &Handler{
		service: s,
		limiter: newIPRateLimiter(rate.Limit(2), 20, 5*time.Minute),
	}
}

// ResourceDefinitions declares document template permissions in the IAM
// registry so boot-time SyncPermissions keeps the RBAC catalog current.
func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "documents",
			Resource: "template",
			Label:    "Master Template Dokumen Digital",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Master Template Dokumen", Description: "Melihat daftar jenis dan template dokumen digital"},
				{Action: "manage", Name: "Kelola Master Template Dokumen", Description: "Membuat, menduplikasi, mengubah, dan menghapus template dokumen kustom"},
			},
		},
		{
			Module:   "documents",
			Resource: "signature",
			Label:    "Status Tanda Tangan Dokumen",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Catat Status Tanda Tangan Dokumen", Description: "Mencatat status penandatanganan dokumen (ditandatangani, menolak menandatangani, atau menunggu)"},
			},
		},
	}
}

func actorFromContext(c echo.Context) domain.ActorContext {
	authCtx, _ := iam.GetAuthContext(c)
	if authCtx == nil {
		return domain.ActorContext{}
	}
	return domain.ActorContext{
		UserID:         authCtx.UserID,
		Username:       authCtx.Username,
		OutletID:       authCtx.OutletID,
		EffectiveScope: authCtx.EffectiveScope,
	}
}

func hashIP(ip string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(ip)))
	return hex.EncodeToString(sum[:])
}

func (h *Handler) writeServiceError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return response.JSON(c, http.StatusNotFound, "Dokumen tidak ditemukan", nil)
	case errors.Is(err, service.ErrInvalidInput):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, service.ErrForbidden):
		return response.JSON(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, service.ErrReadOnlySystem):
		return response.JSON(c, http.StatusForbidden, service.ErrReadOnlySystem.Error(), nil)
	case errors.Is(err, service.ErrDuplicate):
		return response.JSON(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidState):
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, repository.ErrNotFound):
		return response.JSON(c, http.StatusNotFound, "Dokumen tidak ditemukan", nil)
	case errors.Is(err, service.ErrPDFUnavailable):
		return response.JSON(c, http.StatusServiceUnavailable, "Layanan pembuat PDF sedang tidak tersedia. Silakan coba lagi beberapa saat.", nil)
	case errors.Is(err, service.ErrPDFTimeout):
		return response.JSON(c, http.StatusGatewayTimeout, "Pembuatan PDF melebihi batas waktu. Silakan coba lagi.", nil)
	case errors.Is(err, service.ErrPDFPayloadTooLarge):
		return response.JSON(c, http.StatusRequestEntityTooLarge, "Dokumen terlalu besar untuk dibuat PDF.", nil)
	case errors.Is(err, service.ErrPDFBadGateway):
		return response.JSON(c, http.StatusBadGateway, "Gagal membuat PDF dokumen. Silakan coba lagi.", nil)
	default:
		return response.JSON(c, http.StatusInternalServerError, fallback, nil)
	}
}

// -----------------------------------------------------------------------------
// Public QR verification (no IAM middleware)
// -----------------------------------------------------------------------------

func (h *Handler) PublicVerify(c echo.Context) error {
	// Required security headers on every response, including errors.
	c.Response().Header().Set("X-Robots-Tag", "noindex, nofollow")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	c.Response().Header().Set("Cache-Control", "no-store")

	ip := c.RealIP()
	if !h.limiter.Allow(ip) {
		return response.Error(c, http.StatusTooManyRequests, "Terlalu banyak permintaan verifikasi. Silakan coba lagi beberapa saat.", "RATE_LIMIT_EXCEEDED")
	}
	token := c.Param("token")
	// Token format is validated before touching the database (defense in depth
	// is also applied in the service).
	if !tokenFormatRe.MatchString(token) {
		return uniformPublicNotFound(c)
	}
	dto, err := h.service.PublicVerify(c.Request().Context(), token, hashIP(ip), c.Request().UserAgent())
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return uniformPublicNotFound(c)
		}
		return uniformPublicNotFound(c)
	}
	return response.JSON(c, http.StatusOK, "Dokumen terverifikasi", dto)
}

func uniformPublicNotFound(c echo.Context) error {
	return response.JSON(c, http.StatusNotFound, "Dokumen tidak ditemukan", nil)
}

// -----------------------------------------------------------------------------
// Types & templates
// -----------------------------------------------------------------------------

func (h *Handler) ListTypes(c echo.Context) error {
	types, err := h.service.ListTypes(c.Request().Context())
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat jenis dokumen")
	}
	return response.JSON(c, http.StatusOK, "daftar jenis dokumen", types)
}

func parseOptionalIntQuery(c echo.Context, name string) (*int, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return nil, errors.New("parameter " + name + " harus berupa angka")
	}
	return &v, nil
}

func parseOptionalBoolQuery(c echo.Context, name string) (*bool, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, errors.New("parameter " + name + " harus berupa boolean")
	}
	return &v, nil
}

func (h *Handler) ListTemplates(c echo.Context) error {
	companyID, err := parseOptionalIntQuery(c, "company_id")
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	isSystem, err := parseOptionalBoolQuery(c, "is_system")
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	isActive, err := parseOptionalBoolQuery(c, "is_active")
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	filter := domain.TemplateFilter{
		DocumentTypeCode: c.QueryParam("document_type_code"),
		CompanyID:        companyID,
		OutletID:         outletID,
		IsSystem:         isSystem,
		IsActive:         isActive,
		Search:           c.QueryParam("search"),
		SortBy:           c.QueryParam("sort_by"),
		SortDir:          c.QueryParam("sort_dir"),
	}
	list, err := h.service.ListTemplates(c.Request().Context(), filter)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat template dokumen")
	}
	return response.JSON(c, http.StatusOK, "daftar template dokumen", list)
}

func parseIDParam(c echo.Context) (int, error) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("ID template tidak valid")
	}
	return id, nil
}

func (h *Handler) GetTemplate(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	tpl, err := h.service.GetTemplate(c.Request().Context(), id)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail template")
	}
	return response.JSON(c, http.StatusOK, "detail template dokumen", tpl)
}

func (h *Handler) CreateTemplate(c echo.Context) error {
	var in domain.TemplateInput
	if err := c.Bind(&in); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload template tidak valid", nil)
	}
	tpl, err := h.service.CreateTemplate(c.Request().Context(), actorFromContext(c), in)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat template dokumen")
	}
	return response.JSON(c, http.StatusCreated, "template dokumen berhasil dibuat", tpl)
}

func (h *Handler) DuplicateTemplate(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	var in domain.DuplicateTemplateInput
	if err := decodeOptionalJSON(c, &in); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload duplikasi tidak valid", nil)
	}
	tpl, err := h.service.DuplicateTemplate(c.Request().Context(), actorFromContext(c), id, in)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menduplikasi template dokumen")
	}
	return response.JSON(c, http.StatusCreated, "template kustom berhasil dibuat dari duplikasi", tpl)
}

func (h *Handler) UpdateTemplate(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	var in domain.TemplateInput
	if err := c.Bind(&in); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload template tidak valid", nil)
	}
	tpl, err := h.service.UpdateTemplate(c.Request().Context(), actorFromContext(c), id, in)
	if err != nil {
		if errors.Is(err, service.ErrReadOnlySystem) {
			return response.JSON(c, http.StatusForbidden, service.ErrReadOnlySystem.Error(), nil)
		}
		return h.writeServiceError(c, err, "gagal memperbarui template dokumen")
	}
	return response.JSON(c, http.StatusOK, "template dokumen berhasil diperbarui", tpl)
}

func (h *Handler) SetDefault(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	tpl, err := h.service.SetDefault(c.Request().Context(), actorFromContext(c), id)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menetapkan template default")
	}
	return response.JSON(c, http.StatusOK, "template berhasil dijadikan default", tpl)
}

func (h *Handler) RestoreSystemDefault(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	tpl, err := h.service.RestoreSystemDefault(c.Request().Context(), actorFromContext(c), id)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mengembalikan template default sistem")
	}
	return response.JSON(c, http.StatusOK, "template dikembalikan ke default sistem", tpl)
}

func (h *Handler) DeleteTemplate(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if err := h.service.DeleteTemplate(c.Request().Context(), actorFromContext(c), id); err != nil {
		if errors.Is(err, service.ErrReadOnlySystem) {
			return response.JSON(c, http.StatusUnprocessableEntity, service.ErrReadOnlySystem.Error(), nil)
		}
		return h.writeServiceError(c, err, "gagal menghapus template dokumen")
	}
	return response.JSON(c, http.StatusOK, "template dokumen berhasil dihapus", nil)
}

func (h *Handler) PreviewSample(c echo.Context) error {
	id, err := parseIDParam(c)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	var override domain.TemplateInput
	hasOverride := false
	if c.Request().Body != nil {
		if err := decodeOptionalJSON(c, &override); err != nil {
			return response.JSON(c, http.StatusBadRequest, "payload pratinjau tidak valid", nil)
		}
		if override.TitleTemplate != "" || override.HeaderText != nil || override.BodyIntroText != nil ||
			override.BodyClosingText != nil || override.FooterText != nil || override.EndNoteText != nil ||
			len(override.Signatories) > 0 || len(override.LayoutConfig) > 0 || len(override.ColumnsConfig) > 0 ||
			override.SubtitleTemplate != nil || override.ConsentTitle != nil || override.ConsentText != nil ||
			override.IsNeedConsent || override.IsNeedSign != nil {
			hasOverride = true
		}
	}
	var overridePtr *domain.TemplateInput
	if hasOverride {
		overridePtr = &override
	}
	resp, err := h.service.PreviewSample(c.Request().Context(), actorFromContext(c), id, overridePtr)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat pratinjau contoh")
	}
	return response.JSON(c, http.StatusOK, "pratinjau contoh dokumen", resp)
}

// -----------------------------------------------------------------------------
// Document render / snapshot / audit
// -----------------------------------------------------------------------------

// decodeSourceRef normalizes the sourceRef path param. Echo matches on RawPath
// when the client percent-encodes characters such as ":" (PRODUCT%3A34), so we
// unescape here to keep references like PRODUCT:34, OUTLET:14 and
// COMPANY:1:... readable by providers.
func decodeSourceRef(raw string) string {
	if decoded, err := url.PathUnescape(raw); err == nil {
		return decoded
	}
	return raw
}

func (h *Handler) Render(c echo.Context) error {
	resp, err := h.service.Render(c.Request().Context(), actorFromContext(c),
		c.Param("docType"), decodeSourceRef(c.Param("sourceRef")), c.QueryParam("mode"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal merender dokumen")
	}
	return response.JSON(c, http.StatusOK, "dokumen berhasil dirender", resp)
}

// RenderPDF streams the on-the-fly Gotenberg PDF with strict download headers
// and records DOWNLOAD_PDF audit only after a successful render.
func (h *Handler) RenderPDF(c echo.Context) error {
	copyFlag, err := parseOptionalBoolQuery(c, "copy")
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "Parameter copy harus bernilai true atau false", nil)
	}
	headers := c.Response().Header()
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Cache-Control", "private, no-store")
	headers.Set("Referrer-Policy", "no-referrer")
	ip := c.RealIP()
	res, err := h.service.RenderPDF(c.Request().Context(), actorFromContext(c),
		c.Param("docType"), decodeSourceRef(c.Param("sourceRef")), service.PDFExportOptions{
			Mode:      c.QueryParam("mode"),
			Copy:      copyFlag,
			IPHash:    hashIP(ip),
			UserAgent: c.Request().UserAgent(),
		})
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat PDF dokumen")
	}
	headers.Set("Content-Type", "application/pdf")
	headers.Set("Content-Disposition", `attachment; filename="`+res.Filename+`"`)
	headers.Set("Content-Length", strconv.Itoa(len(res.PDF)))
	return c.Blob(http.StatusOK, "application/pdf", res.PDF)
}

func (h *Handler) Snapshot(c echo.Context) error {
	resp, err := h.service.CreateSnapshot(c.Request().Context(), actorFromContext(c),
		c.Param("docType"), decodeSourceRef(c.Param("sourceRef")))
	if err != nil {
		return h.writeServiceError(c, err, "gagal membekukan snapshot dokumen")
	}
	return response.JSON(c, http.StatusOK, "snapshot dokumen berhasil dibuat", resp)
}

type auditAccessRequest struct {
	Action     string `json:"action"`
	SnapshotID string `json:"snapshot_id"`
	Notes      string `json:"notes"`
}

func (h *Handler) AuditAccess(c echo.Context) error {
	var req auditAccessRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload audit tidak valid", nil)
	}
	ip := c.RealIP()
	err := h.service.AuditAccess(c.Request().Context(), actorFromContext(c),
		hashIP(ip), c.Request().UserAgent(), c.Param("docType"), decodeSourceRef(c.Param("sourceRef")),
		req.Action, req.SnapshotID, req.Notes)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencatat audit akses dokumen")
	}
	return response.JSON(c, http.StatusOK, "audit akses dokumen tercatat", nil)
}

func (h *Handler) RecordSignature(c echo.Context) error {
	var req domain.RecordSignatureInput
	contentType := strings.ToLower(strings.TrimSpace(c.Request().Header.Get(echo.HeaderContentType)))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body,
			int64(service.MaxSignatureImageBytes)+512*1024)
		form, err := c.MultipartForm()
		if err != nil {
			return response.JSON(c, http.StatusBadRequest, "payload multipart tanda tangan tidak valid atau melebihi batas ukuran", nil)
		}
		defer func() { _ = form.RemoveAll() }()
		getField := func(keys ...string) string {
			for _, key := range keys {
				if vals := form.Value[key]; len(vals) > 0 {
					return strings.TrimSpace(vals[0])
				}
			}
			return ""
		}
		req.SlotKey = getField("slot_key")
		req.SigningMode = getField("signing_mode")
		req.SignatureStatus = getField("status", "signature_status")
		req.CaptureMethod = getField("capture_method")
		req.SignerName = getField("signer_name")
		req.SignerRole = getField("signer_role")
		req.Notes = getField("notes")
		if raw := getField("consent_accepted"); raw != "" {
			parsed, parseErr := strconv.ParseBool(raw)
			if parseErr != nil {
				return response.JSON(c, http.StatusBadRequest, "nilai consent_accepted harus berupa boolean", nil)
			}
			req.ConsentAccepted = &parsed
		}
		if files := form.File["file"]; len(files) > 0 && files[0] != nil {
			req.HasImageFile = true
			file, openErr := files[0].Open()
			if openErr != nil {
				return response.JSON(c, http.StatusBadRequest, "berkas gambar tanda tangan tidak dapat dibaca", nil)
			}
			data, readErr := io.ReadAll(io.LimitReader(file, int64(service.MaxSignatureImageBytes)+1))
			_ = file.Close()
			if readErr != nil {
				return response.JSON(c, http.StatusBadRequest, "berkas gambar tanda tangan tidak dapat dibaca", nil)
			}
			if len(data) > service.MaxSignatureImageBytes {
				return response.JSON(c, http.StatusBadRequest, "ukuran gambar tanda tangan melebihi batas 512 KB", nil)
			}
			req.ImageData = data
		}
	} else {
		if err := c.Bind(&req); err != nil {
			return response.JSON(c, http.StatusBadRequest, "payload tanda tangan tidak valid", nil)
		}
	}
	rec, err := h.service.RecordSignature(c.Request().Context(), actorFromContext(c),
		c.Param("snapshotId"), req, hashIP(c.RealIP()))
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencatat status tanda tangan dokumen")
	}
	return response.JSON(c, http.StatusOK, "status tanda tangan dokumen berhasil dicatat", rec)
}

// GetSignatureImage serves a private signature PNG through an authenticated,
// RBAC-checked proxy with strict browser security headers.
func (h *Handler) GetSignatureImage(c echo.Context) error {
	headers := c.Response().Header()
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Cache-Control", "private, no-store")
	headers.Set("Referrer-Policy", "no-referrer")
	img, err := h.service.GetSignatureImage(c.Request().Context(), actorFromContext(c),
		c.Param("signatureId"), hashIP(c.RealIP()), c.Request().UserAgent())
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat gambar tanda tangan dokumen")
	}
	headers.Set("Content-Type", "image/png")
	return c.Blob(http.StatusOK, "image/png", img.PNG)
}

func parseNonNegativeIntQuery(c echo.Context, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, errors.New("parameter " + name + " harus berupa angka tidak negatif")
	}
	return v, nil
}

func (h *Handler) SearchSigners(c echo.Context) error {
	companyID, err := parseNonNegativeIntQuery(c, "company_id", 0)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	outletID, err := parseNonNegativeIntQuery(c, "outlet_id", 0)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	page, err := parseNonNegativeIntQuery(c, "page", 1)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if page <= 0 {
		page = 1
	}
	limit, err := parseNonNegativeIntQuery(c, "limit", 15)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if limit <= 0 {
		limit = 15
	}
	if limit > 50 {
		limit = 50
	}
	offset, err := parseNonNegativeIntQuery(c, "offset", 0)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if offset > 0 {
		page = offset/limit + 1
	}
	rawSource := strings.TrimSpace(c.QueryParam("signer_source"))
	strictRole := strings.EqualFold(rawSource, "HRD")
	if raw := strings.TrimSpace(c.QueryParam("strict_role")); raw != "" {
		parsed, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return response.JSON(c, http.StatusBadRequest, "parameter strict_role harus berupa boolean", nil)
		}
		strictRole = parsed
	}
	items, total, err := h.service.SearchSigners(c.Request().Context(), actorFromContext(c), domain.SignerSearchFilter{
		Query:        c.QueryParam("q"),
		SignerSource: rawSource,
		CompanyID:    companyID,
		OutletID:     outletID,
		StrictRole:   strictRole,
		Limit:        limit,
		Offset:       offset,
		Page:         page,
	})
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencari penanda tangan")
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	meta := map[string]any{
		"page":        page,
		"limit":       limit,
		"total_items": total,
		"total_pages": totalPages,
		"total":       total,
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar penanda tangan berhasil dimuat", items, meta)
}

func (h *Handler) AssignSignatory(c echo.Context) error {
	var req domain.AssignSignatoryInput
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload penanda tangan tidak valid", nil)
	}
	rec, err := h.service.AssignSignatory(c.Request().Context(), actorFromContext(c),
		c.Param("snapshotId"), c.Param("slotKey"), req)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menetapkan penanda tangan dokumen")
	}
	return response.JSON(c, http.StatusOK, "penanda tangan dokumen berhasil ditetapkan", rec)
}

func (h *Handler) ListPendingSignatures(c echo.Context) error {
	page, err := parseNonNegativeIntQuery(c, "page", 1)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if page <= 0 {
		page = 1
	}
	limit, err := parseNonNegativeIntQuery(c, "limit", 15)
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	if limit <= 0 {
		limit = 15
	}
	if limit > 100 {
		limit = 100
	}
	items, total, required, normalizedPage, normalizedLimit, err := h.service.ListPendingSignatures(
		c.Request().Context(), actorFromContext(c), domain.PendingSignatureFilter{
			Query:   c.QueryParam("q"),
			DocType: c.QueryParam("doc_type"),
			Module:  c.QueryParam("module"),
			Page:    page,
			Limit:   limit,
		})
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat inbox tanda tangan")
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(normalizedLimit) - 1) / int64(normalizedLimit))
	}
	optional := total - required
	if optional < 0 {
		optional = 0
	}
	meta := map[string]any{
		"page":        normalizedPage,
		"limit":       normalizedLimit,
		"total_items": total,
		"total_pages": totalPages,
		"total":       total,
		"summary": domain.PendingSignatureSummary{
			PendingCount:  total,
			RequiredCount: required,
			OptionalCount: optional,
		},
	}
	return response.JSONWithMeta(c, http.StatusOK, "inbox tanda tangan berhasil dimuat", items, meta)
}

func decodeOptionalJSON(c echo.Context, dst interface{}) error {
	if c.Request().Body == nil {
		return nil
	}
	dec := json.NewDecoder(c.Request().Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

// -----------------------------------------------------------------------------
// Per-IP rate limiter for public verification
// -----------------------------------------------------------------------------

type ipRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*ipLimiterEntry
	rate     rate.Limit
	burst    int
	ttl      time.Duration
}

type ipLimiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newIPRateLimiter(r rate.Limit, burst int, ttl time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limiters: make(map[string]*ipLimiterEntry),
		rate:     r,
		burst:    burst,
		ttl:      ttl,
	}
}

func (l *ipRateLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.limiters) > 1024 {
		for k, e := range l.limiters {
			if now.Sub(e.lastSeen) > l.ttl {
				delete(l.limiters, k)
			}
		}
	}
	entry, ok := l.limiters[ip]
	if !ok {
		entry = &ipLimiterEntry{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.limiters[ip] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}
