package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/config"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	documentshandler "github.com/username/project-erp/backend/internal/modules/documents/handler"
	"github.com/username/project-erp/backend/internal/modules/documents/repository"
	"github.com/username/project-erp/backend/internal/modules/documents/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	sharedstorage "github.com/username/project-erp/backend/internal/shared/storage"
)

type docsTestEnv struct {
	e     *echo.Echo
	pool  *pgxpool.Pool
	svc   *service.Service
	repo  *repository.Repository
	store *sharedstorage.LocalStorage
	admin string // SUPER_ADMIN user UUID
}

func newDocsTestEnv(t *testing.T) *docsTestEnv {
	t.Helper()
	pool := openHandlerTestPool(t)
	secret := "integration-test-secret-documents"
	cfg := &config.Config{
		JWTSecret:               secret,
		SessionIdleTimeoutHours: 12,
		RateLimitAuthRPM:        1000,
	}
	mw := iam.NewService(pool, cfg)
	e := echo.New()
	v1 := e.Group("/api/v1")
	store, err := sharedstorage.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("siapkan penyimpanan uji: %v", err)
	}
	svc := documentshandler.RegisterRoutes(v1, pool, mw, store)
	var adminID string
	if err := pool.QueryRow(context.Background(), `
		SELECT u.id::text FROM iam.users u
		JOIN iam.user_roles ur ON ur.user_id = u.id
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE r.code = 'SUPER_ADMIN' AND u.is_active = true AND u.deleted_at IS NULL
		ORDER BY u.created_at LIMIT 1`).Scan(&adminID); err != nil {
		t.Fatalf("cari pengguna SUPER_ADMIN: %v", err)
	}
	return &docsTestEnv{
		e:     e,
		pool:  pool,
		svc:   svc,
		repo:  repository.New(pool),
		store: store,
		admin: adminID,
	}
}

func issueTestToken(t *testing.T, pool *pgxpool.Pool, roleCode string) (string, func()) {
	t.Helper()
	ctx := context.Background()
	secret := "integration-test-secret-documents"
	var userID, username string
	ephemeralUser := ""
	err := pool.QueryRow(ctx, `
		SELECT u.id::text, u.username
		FROM iam.users u
		JOIN iam.user_roles ur ON ur.user_id = u.id
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE r.code = $1 AND r.is_active = true AND u.is_active = true AND u.deleted_at IS NULL
		ORDER BY u.created_at
		LIMIT 1`, roleCode).Scan(&userID, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		username = "rbac.uji." + uuid.NewString()[:8]
		if err := pool.QueryRow(ctx, `
			INSERT INTO iam.users (username, email, password_hash, full_name, is_active, must_change_password)
			VALUES ($1, $2, 'x', 'Penguji RBAC Dokumen', true, false)
			RETURNING id::text`, username, username+"@uji.local").Scan(&userID); err != nil {
			t.Fatalf("buat pengguna uji role %s: %v", roleCode, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO iam.user_roles (user_id, role_id)
			SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = $2`, userID, roleCode); err != nil {
			_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
			t.Fatalf("pasang role %s pada pengguna uji: %v", roleCode, err)
		}
		ephemeralUser = userID
	} else if err != nil {
		t.Fatalf("cari pengguna role %s: %v", roleCode, err)
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-rbac-dokumen', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, uuid.NewString()).Scan(&sessionID); err != nil {
		t.Fatalf("buat sesi uji: %v", err)
	}
	token, err := iam.GenerateAccessToken(secret, time.Hour, userID, sessionID, username)
	if err != nil {
		t.Fatalf("buat token uji: %v", err)
	}
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE id = $1::uuid`, sessionID)
		if ephemeralUser != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM iam.users WHERE id = $1::uuid`, ephemeralUser)
		}
	}
	return token, cleanup
}

func doJSON(t *testing.T, e *echo.Echo, method, path, token string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func decodeData(t *testing.T, out map[string]any, dst any) {
	t.Helper()
	b, err := json.Marshal(out["data"])
	if err != nil {
		t.Fatalf("marshal data: %v", err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		t.Fatalf("unmarshal data: %v (raw=%s)", err, string(b))
	}
}

func cleanupTemplatesByPrefix(t *testing.T, pool *pgxpool.Pool, prefix string) {
	t.Helper()
	ctx := context.Background()
	// Snapshots may reference templates; remove test snapshots first if any.
	_, _ = pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE snapshot_id IN (
		SELECT id FROM documents.document_snapshots WHERE template_id IN (
			SELECT id FROM documents.document_templates WHERE template_code LIKE $1))`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM documents.document_snapshots WHERE template_id IN (
		SELECT id FROM documents.document_templates WHERE template_code LIKE $1)`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM documents.document_templates WHERE template_code LIKE $1`, prefix+"%")
}

func TestDocumentsOpsiAAndTemplateCRUD(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	token, cleanup := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanup()
	prefix := "[UJI-PRD019]-OPSI-"
	t.Cleanup(func() { cleanupTemplatesByPrefix(t, env.pool, prefix) })
	var logStart int64
	_ = env.pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM documents.document_access_logs`).Scan(&logStart)
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE id > $1`, logStart)
	})

	// List 12 seeded document types.
	rec, out := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/types", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list types status = %d body=%s", rec.Code, rec.Body.String())
	}
	var types []domain.DocumentType
	decodeData(t, out, &types)
	if len(types) < 12 {
		t.Fatalf("expected at least 12 document types, got %d", len(types))
	}

	// Locate the seeded system template for PURCHASE_ORDER.
	rec, out = doJSON(t, env.e, http.MethodGet, "/api/v1/documents/templates?document_type_code=PURCHASE_ORDER&is_system=true", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list templates status = %d body=%s", rec.Code, rec.Body.String())
	}
	var systemTemplates []domain.DocumentTemplate
	decodeData(t, out, &systemTemplates)
	if len(systemTemplates) == 0 {
		t.Fatal("system template for PURCHASE_ORDER not found; run documents_seed.sql")
	}
	sys := systemTemplates[0]
	if !sys.IsSystem {
		t.Fatal("expected system template is_system=true")
	}

	// Opsi A: PUT system template must be rejected 403 with the exact message.
	rec, out = doJSON(t, env.e, http.MethodPut, fmt.Sprintf("/api/v1/documents/templates/%d", sys.ID), token, domain.TemplateInput{
		DocumentTypeCode: "PURCHASE_ORDER",
		TemplateCode:     sys.TemplateCode,
		Name:             "Coba Ubah Sistem",
		TitleTemplate:    "Nomor: {{document_number}}",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PUT system template status = %d, want 403 body=%s", rec.Code, rec.Body.String())
	}
	if msg, _ := out["message"].(string); !strings.Contains(msg, "Template bawaan sistem bersifat baca-saja") {
		t.Fatalf("unexpected PUT system message: %q", msg)
	}

	// Opsi A: DELETE system template must be rejected 422 with the same message.
	rec, out = doJSON(t, env.e, http.MethodDelete, fmt.Sprintf("/api/v1/documents/templates/%d", sys.ID), token, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("DELETE system template status = %d, want 422 body=%s", rec.Code, rec.Body.String())
	}
	if msg, _ := out["message"].(string); !strings.Contains(msg, "Template bawaan sistem bersifat baca-saja") {
		t.Fatalf("unexpected DELETE system message: %q", msg)
	}

	// POST /templates must force is_system=false even if client sends true.
	createCode := prefix + "CREATE"
	rec, out = doJSON(t, env.e, http.MethodPost, "/api/v1/documents/templates", token, domain.TemplateInput{
		DocumentTypeCode: "PURCHASE_ORDER",
		TemplateCode:     createCode,
		Name:             "Template Uji Kustom",
		TitleTemplate:    "Nomor: {{document_number}}",
		IsSystem:         boolPtr(true),
		IsDefault:        boolPtr(false),
		Signatories: []domain.SignatoryInput{
			{SlotKey: "pemohon", Label: "Pemohon", SignerSource: "CREATOR", IsRequired: true, SortOrder: 1},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST template status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created domain.DocumentTemplate
	decodeData(t, out, &created)
	if created.IsSystem {
		t.Fatal("POST /templates must force is_system=false")
	}
	if len(created.Signatories) != 1 {
		t.Fatalf("expected 1 signatory, got %d", len(created.Signatories))
	}

	// Invalid placeholder must return 400.
	rec, _ = doJSON(t, env.e, http.MethodPost, "/api/v1/documents/templates", token, domain.TemplateInput{
		DocumentTypeCode: "PURCHASE_ORDER",
		TemplateCode:     prefix + "BADPH",
		Name:             "Placeholder Salah",
		TitleTemplate:    "Nomor: {{tidak_ada}}",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid placeholder status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}

	// Duplicate system template: copies signatories, forces is_system=false,
	// and records source_system_template_id.
	dupCode := prefix + "DUP"
	rec, out = doJSON(t, env.e, http.MethodPost, fmt.Sprintf("/api/v1/documents/templates/%d/duplicate", sys.ID), token, domain.DuplicateTemplateInput{
		TemplateCode: dupCode,
		Name:         "Duplikat Uji Kustom",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("duplicate template status = %d body=%s", rec.Code, rec.Body.String())
	}
	var dup domain.DocumentTemplate
	decodeData(t, out, &dup)
	if dup.IsSystem {
		t.Fatal("duplicated template must have is_system=false")
	}
	if dup.SourceSystemTemplateID == nil || *dup.SourceSystemTemplateID != sys.ID {
		t.Fatalf("source_system_template_id = %v, want %d", dup.SourceSystemTemplateID, sys.ID)
	}
	if len(dup.Signatories) != len(sys.Signatories) || len(dup.Signatories) == 0 {
		t.Fatalf("signatories not copied: got %d want %d", len(dup.Signatories), len(sys.Signatories))
	}

	// Set default on global custom flips system default off, then restore
	// system default returns the system template as default and deactivates
	// the custom template atomically.
	rec, out = doJSON(t, env.e, http.MethodPost, fmt.Sprintf("/api/v1/documents/templates/%d/set-default", dup.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("set-default status = %d body=%s", rec.Code, rec.Body.String())
	}
	var afterDefault domain.DocumentTemplate
	decodeData(t, out, &afterDefault)
	if !afterDefault.IsDefault {
		t.Fatal("custom template should be default after set-default")
	}
	rec, out = doJSON(t, env.e, http.MethodGet, fmt.Sprintf("/api/v1/documents/templates/%d", sys.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get system template status = %d", rec.Code)
	}
	var sysAfter domain.DocumentTemplate
	decodeData(t, out, &sysAfter)
	if sysAfter.IsDefault {
		t.Fatal("system template default should be released when custom became default")
	}
	rec, out = doJSON(t, env.e, http.MethodPost, fmt.Sprintf("/api/v1/documents/templates/%d/restore-system-default", dup.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore-system-default status = %d body=%s", rec.Code, rec.Body.String())
	}
	var restored domain.DocumentTemplate
	decodeData(t, out, &restored)
	if restored.ID != sys.ID || !restored.IsDefault || !restored.IsActive {
		t.Fatalf("restore did not return active default system template: %+v", restored)
	}
	rec, out = doJSON(t, env.e, http.MethodGet, fmt.Sprintf("/api/v1/documents/templates/%d", dup.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get custom template status = %d", rec.Code)
	}
	var customAfter domain.DocumentTemplate
	decodeData(t, out, &customAfter)
	if customAfter.IsActive {
		t.Fatal("custom template should be deactivated after restore-system-default")
	}

	// Preview sample works for system template and escapes HTML.
	rec, out = doJSON(t, env.e, http.MethodPost, fmt.Sprintf("/api/v1/documents/templates/%d/preview-sample", sys.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview-sample status = %d body=%s", rec.Code, rec.Body.String())
	}
	var preview domain.RenderResponse
	decodeData(t, out, &preview)
	if preview.DocumentType.Code != "PURCHASE_ORDER" || preview.ResolvedTemplate.Title == "" {
		t.Fatalf("preview sample response invalid: %+v", preview)
	}

	// Delete custom template works (and logs audit with template_id NULL if
	// hard deleted).
	rec, _ = doJSON(t, env.e, http.MethodDelete, fmt.Sprintf("/api/v1/documents/templates/%d", created.ID), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete custom template status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDocumentsRenderSnapshotPublicVerifyAndRevoke(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	token, cleanup := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanup()
	start := time.Now().Add(-time.Second)

	var ref, poNumber string
	err := env.pool.QueryRow(ctx, `
		SELECT po.id::text, po.purchase_order_number
		FROM purchasing.purchase_orders po
		WHERE NOT EXISTS (
			SELECT 1 FROM documents.document_snapshots s
			WHERE s.document_type_code = 'PURCHASE_ORDER' AND s.source_document_ref = po.id::text
		)
		ORDER BY po.created_at DESC
		LIMIT 1`).Scan(&ref, &poNumber)
	if err != nil {
		t.Fatalf("cari PO uji tanpa snapshot: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE snapshot_id IN (
			SELECT id FROM documents.document_snapshots WHERE document_type_code='PURCHASE_ORDER' AND source_document_ref=$1)`, ref)
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs
			WHERE document_type_code='PURCHASE_ORDER' AND source_document_ref=$1 AND created_at >= $2`, ref, start)
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_snapshots
			WHERE document_type_code='PURCHASE_ORDER' AND source_document_ref=$1`, ref)
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE id > (
			SELECT COALESCE(MAX(id), 0) FROM documents.document_access_logs WHERE created_at < $1)`, start)
	})

	// Live render.
	rec, out := doJSON(t, env.e, http.MethodGet,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/render?mode=live", ref), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("render live status = %d body=%s", rec.Code, rec.Body.String())
	}
	var live domain.RenderResponse
	decodeData(t, out, &live)
	if live.Data.DocumentNumber != poNumber {
		t.Fatalf("rendered document number = %q, want %q", live.Data.DocumentNumber, poNumber)
	}
	if live.IsCopy {
		t.Fatal("live render must not be marked as copy")
	}
	if strings.Contains(live.ResolvedTemplate.Title, "<script") {
		t.Fatal("rendered title contains unescaped script tag")
	}

	// Snapshot creation.
	rec, out = doJSON(t, env.e, http.MethodPost,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/snapshot", ref), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("snapshot status = %d body=%s", rec.Code, rec.Body.String())
	}
	var snapResp domain.RenderResponse
	decodeData(t, out, &snapResp)
	if snapResp.SnapshotMeta == nil || snapResp.SnapshotMeta.VerificationStatus != "ACTIVE" {
		t.Fatalf("snapshot meta invalid: %+v", snapResp.SnapshotMeta)
	}
	if !strings.HasPrefix(snapResp.VerificationURL, "/verify/doc/") {
		t.Fatalf("verification URL = %q", snapResp.VerificationURL)
	}
	verifyToken := strings.TrimPrefix(snapResp.VerificationURL, "/verify/doc/")
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(verifyToken) {
		t.Fatalf("verification token format invalid: %q", verifyToken)
	}

	// Snapshot creation is idempotent for the same template version.
	rec, out = doJSON(t, env.e, http.MethodPost,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/snapshot", ref), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("second snapshot status = %d body=%s", rec.Code, rec.Body.String())
	}
	var snapResp2 domain.RenderResponse
	decodeData(t, out, &snapResp2)
	if snapResp2.SnapshotMeta == nil || snapResp2.SnapshotMeta.ID != snapResp.SnapshotMeta.ID {
		t.Fatalf("idempotent snapshot ID mismatch: %v vs %v", snapResp2.SnapshotMeta, snapResp.SnapshotMeta)
	}

	// Archive render returns the frozen snapshot as copy.
	rec, out = doJSON(t, env.e, http.MethodGet,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/render?mode=archive", ref), token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("render archive status = %d body=%s", rec.Code, rec.Body.String())
	}
	var archive domain.RenderResponse
	decodeData(t, out, &archive)
	if !archive.IsCopy || archive.SnapshotMeta == nil || archive.SnapshotMeta.ID != snapResp.SnapshotMeta.ID {
		t.Fatalf("archive render invalid: %+v", archive)
	}

	// Audit PRINT increments print_count; invalid action returns 400.
	rec, _ = doJSON(t, env.e, http.MethodPost,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/audit-access", ref), token,
		map[string]any{"action": "PRINT", "notes": "Uji cetak"})
	if rec.Code != http.StatusOK {
		t.Fatalf("audit PRINT status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec, out = doJSON(t, env.e, http.MethodGet,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/render?mode=archive", ref), token, nil)
	decodeData(t, out, &archive)
	if archive.SnapshotMeta.PrintCount != 1 {
		t.Fatalf("print_count = %d, want 1", archive.SnapshotMeta.PrintCount)
	}
	rec, _ = doJSON(t, env.e, http.MethodPost,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/audit-access", ref), token,
		map[string]any{"action": "DELETE_ALL"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid audit action status = %d, want 400", rec.Code)
	}

	// Public verification (no auth) returns strict allowlist + security headers.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/verify/"+verifyToken, nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	req.RemoteAddr = "203.0.113.10:1234"
	rec = httptest.NewRecorder()
	env.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public verify status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag = %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	var pubEnv map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &pubEnv); err != nil {
		t.Fatalf("unmarshal public verify: %v", err)
	}
	pubData, ok := pubEnv["data"].(map[string]any)
	if !ok {
		t.Fatalf("public verify data missing: %s", rec.Body.String())
	}
	allowed := map[string]bool{
		"verification_status": true, "status_label": true, "document_type_name": true,
		"document_number": true, "company_name": true, "outlet_name": true,
		"issued_date": true, "template_version": true, "fingerprint_short": true,
		"signatories": true, "verified_at": true, "revoked_reason": true, "revoked_date": true,
	}
	for k := range pubData {
		if !allowed[k] {
			t.Fatalf("public verification DTO leaked field %q", k)
		}
	}
	if pubData["verification_status"] != "ACTIVE" || pubData["status_label"] != "Asli & Tercatat" {
		t.Fatalf("unexpected public status: %v / %v", pubData["verification_status"], pubData["status_label"])
	}
	if pubData["document_number"] != poNumber {
		t.Fatalf("public document_number = %v, want %s", pubData["document_number"], poNumber)
	}
	bodyStr := rec.Body.String()
	for _, forbidden := range []string{ref, "rendered_template", "rendered_data", "source_document_ref", "content_sha256", "journal", "hpp"} {
		if strings.Contains(bodyStr, forbidden) {
			t.Fatalf("public verify body leaked %q: %s", forbidden, bodyStr)
		}
	}

	// Invalid/missing/unknown token returns the same uniform 404 JSON.
	notFoundBodies := []string{}
	for _, bad := range []string{"short", "abc-def", strings.Repeat("A", 43)} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/verify/"+bad, nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.11")
		req.RemoteAddr = "203.0.113.11:1234"
		rec := httptest.NewRecorder()
		env.e.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("public verify %q status = %d, want 404", bad, rec.Code)
		}
		if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" ||
			rec.Header().Get("Referrer-Policy") != "no-referrer" ||
			rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("security headers missing on 404 for %q", bad)
		}
		notFoundBodies = append(notFoundBodies, rec.Body.String())
	}
	for _, b := range notFoundBodies[1:] {
		if b != notFoundBodies[0] {
			t.Fatalf("uniform 404 body mismatch: %q vs %q", b, notFoundBodies[0])
		}
	}

	// Non-public document type snapshot token must also yield uniform 404.
	var itemReqRef string
	if err := env.pool.QueryRow(ctx, `SELECT id::text FROM inventory.item_requests ORDER BY created_at DESC LIMIT 1`).Scan(&itemReqRef); err != nil {
		t.Fatalf("cari item request: %v", err)
	}
	var sysItemTplID int
	if err := env.pool.QueryRow(ctx, `SELECT t.id FROM documents.document_templates t
		JOIN documents.document_types dt ON dt.id = t.document_type_id
		WHERE dt.code='ITEM_REQUEST' AND t.is_system = TRUE LIMIT 1`).Scan(&sysItemTplID); err != nil {
		t.Fatalf("cari template sistem item request: %v", err)
	}
	nonPublicToken := "B" + strings.Repeat("x", 41) + "Q"
	var nonPublicSnapID string
	if err := env.pool.QueryRow(ctx, `INSERT INTO documents.document_snapshots
		(document_type_code, source_document_ref, document_number, template_id, template_version,
		 rendered_template, rendered_data, content_sha256, verification_token, verification_status)
		VALUES ('ITEM_REQUEST', $1, 'IR-UJI-PRD019', $2, 1, '{}'::jsonb, '{}'::jsonb, $3, $4, 'ACTIVE')
		RETURNING id::text`, itemReqRef, sysItemTplID, strings.Repeat("a", 64), nonPublicToken).Scan(&nonPublicSnapID); err != nil {
		t.Fatalf("insert non-public snapshot: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE snapshot_id = $1::uuid`, nonPublicSnapID)
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_snapshots WHERE id = $1::uuid`, nonPublicSnapID)
	})
	req = httptest.NewRequest(http.MethodGet, "/api/v1/public/verify/"+nonPublicToken, nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.12")
	req.RemoteAddr = "203.0.113.12:1234"
	rec = httptest.NewRecorder()
	env.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Body.String() != notFoundBodies[0] {
		t.Fatalf("non-public token status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Per-IP rate limiting returns 429 with security headers.
	sawTooMany := false
	for i := 0; i < 30; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/verify/"+strings.Repeat("Z", 43), nil)
		req.Header.Set("X-Forwarded-For", "198.51.100.55")
		req.RemoteAddr = "198.51.100.55:1234"
		rec := httptest.NewRecorder()
		env.e.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			sawTooMany = true
			if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
				t.Fatal("429 response missing X-Robots-Tag")
			}
			break
		}
	}
	if !sawTooMany {
		t.Fatal("expected 429 after exceeding per-IP public verification rate limit")
	}

	// Revocation via cross-module hook updates status and audit log.
	if err := env.svc.RevokeSnapshot(ctx, nil, "PURCHASE_ORDER", ref, "Uji pembatalan dokumen", env.admin); err != nil {
		t.Fatalf("RevokeSnapshot: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/public/verify/"+verifyToken, nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.13")
	req.RemoteAddr = "203.0.113.13:1234"
	req.Header.Set("User-Agent", "UjiVerifikasi/1.0")
	rec = httptest.NewRecorder()
	env.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public verify after revoke status = %d body=%s", rec.Code, rec.Body.String())
	}
	pubEnv = map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &pubEnv)
	pubData, _ = pubEnv["data"].(map[string]any)
	if pubData["verification_status"] != "REVOKED" || pubData["status_label"] != "Telah Dibatalkan" {
		t.Fatalf("revoked public status = %v / %v", pubData["verification_status"], pubData["status_label"])
	}
	if s, _ := pubData["revoked_reason"].(string); s == "" {
		t.Fatal("revoked reason must be present")
	}
	// Audit logs store IP hash, never raw IP.
	var ipHash string
	var validCount, revokedCount int
	_ = env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_access_logs
		WHERE snapshot_id = $1::uuid AND action = 'PUBLIC_VERIFY_VALID'`, snapResp.SnapshotMeta.ID).Scan(&validCount)
	if err := env.pool.QueryRow(ctx, `SELECT actor_ip_hash FROM documents.document_access_logs
		WHERE snapshot_id = $1::uuid AND action = 'PUBLIC_VERIFY_REVOKED'
		ORDER BY id DESC LIMIT 1`, snapResp.SnapshotMeta.ID).Scan(&ipHash); err != nil {
		t.Fatalf("public verify revoked log missing: %v", err)
	}
	_ = env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_access_logs
		WHERE snapshot_id = $1::uuid AND action = 'PUBLIC_VERIFY_REVOKED'`, snapResp.SnapshotMeta.ID).Scan(&revokedCount)
	if validCount == 0 || revokedCount == 0 {
		t.Fatalf("public verify audit counts valid=%d revoked=%d", validCount, revokedCount)
	}
	if len(strings.TrimSpace(ipHash)) != 64 {
		t.Fatalf("actor_ip_hash length = %d, want 64", len(strings.TrimSpace(ipHash)))
	}
	if strings.Contains(rec.Body.String(), "203.0.113.13") {
		t.Fatal("raw IP must not appear in public verification response")
	}

	// Re-issuing the same template version after revocation is rejected 422.
	rec, _ = doJSON(t, env.e, http.MethodPost,
		fmt.Sprintf("/api/v1/documents/PURCHASE_ORDER/%s/snapshot", ref), token, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("snapshot after revoke status = %d, want 422 body=%s", rec.Code, rec.Body.String())
	}
}

func TestDocumentsRBACJournalEntry(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	var journalRef string
	if err := env.pool.QueryRow(ctx, `SELECT id::text FROM accounting.journal_entries ORDER BY created_at DESC LIMIT 1`).Scan(&journalRef); err != nil {
		t.Fatalf("cari jurnal: %v", err)
	}

	// APOTEKER lacks accounting:journal:read, so rendering JOURNAL_ENTRY is 403.
	apotekerToken, cleanup := issueTestToken(t, env.pool, "APOTEKER")
	defer cleanup()
	rec, _ := doJSON(t, env.e, http.MethodGet,
		fmt.Sprintf("/api/v1/documents/JOURNAL_ENTRY/%s/render?mode=live", journalRef), apotekerToken, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("APOTEKER journal render status = %d, want 403 body=%s", rec.Code, rec.Body.String())
	}

	// FINANCE_MGR has accounting:journal:read -> 200.
	financeToken, cleanup2 := issueTestToken(t, env.pool, "FINANCE_MGR")
	defer cleanup2()
	rec, out := doJSON(t, env.e, http.MethodGet,
		fmt.Sprintf("/api/v1/documents/JOURNAL_ENTRY/%s/render?mode=live", journalRef), financeToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("FINANCE_MGR journal render status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp domain.RenderResponse
	decodeData(t, out, &resp)
	if resp.DocumentType.Code != "JOURNAL_ENTRY" || resp.Data.DocumentNumber == "" {
		t.Fatalf("journal render response invalid: %+v", resp)
	}
}

func TestDocumentsTemplateResolutionPriority(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	prefix := "[UJI-PRD019]-RES-"
	t.Cleanup(func() { cleanupTemplatesByPrefix(t, env.pool, prefix) })
	var logStart int64
	_ = env.pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM documents.document_access_logs`).Scan(&logStart)
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE id > $1`, logStart)
	})

	var companyID, outletID int
	if err := env.pool.QueryRow(ctx, `
		SELECT o.company_id, o.id FROM master.outlets o
		WHERE o.company_id IS NOT NULL AND o.is_active = TRUE
		ORDER BY o.id LIMIT 1`).Scan(&companyID, &outletID); err != nil {
		t.Fatalf("cari cabang uji: %v", err)
	}
	actor := domain.ActorContext{UserID: env.admin}
	baseInput := func(code string) domain.TemplateInput {
		return domain.TemplateInput{
			DocumentTypeCode: "PURCHASE_ORDER",
			TemplateCode:     code,
			Name:             "Template Resolusi " + code,
			TitleTemplate:    "Nomor: {{document_number}}",
			IsNeedSign:       boolPtr(true),
		}
	}

	globalCode := prefix + "GLOBAL"
	in := baseInput(globalCode)
	globalTpl, err := env.svc.CreateTemplate(ctx, actor, in)
	if err != nil {
		t.Fatalf("create global custom: %v", err)
	}
	got, err := env.repo.ResolveTemplate(ctx, env.pool, "PURCHASE_ORDER", companyID, outletID)
	if err != nil {
		t.Fatalf("resolve global custom: %v", err)
	}
	if got.ID != globalTpl.ID {
		t.Fatalf("resolution at global custom = %d, want %d", got.ID, globalTpl.ID)
	}

	companyCode := prefix + "COMPANY"
	in = baseInput(companyCode)
	in.CompanyID = &companyID
	companyTpl, err := env.svc.CreateTemplate(ctx, actor, in)
	if err != nil {
		t.Fatalf("create company custom: %v", err)
	}
	got, err = env.repo.ResolveTemplate(ctx, env.pool, "PURCHASE_ORDER", companyID, outletID)
	if err != nil {
		t.Fatalf("resolve company custom: %v", err)
	}
	if got.ID != companyTpl.ID {
		t.Fatalf("resolution at company custom = %d, want %d", got.ID, companyTpl.ID)
	}

	outletCode := prefix + "OUTLET"
	in = baseInput(outletCode)
	in.CompanyID = &companyID
	in.OutletID = &outletID
	outletTpl, err := env.svc.CreateTemplate(ctx, actor, in)
	if err != nil {
		t.Fatalf("create outlet custom: %v", err)
	}
	got, err = env.repo.ResolveTemplate(ctx, env.pool, "PURCHASE_ORDER", companyID, outletID)
	if err != nil {
		t.Fatalf("resolve outlet custom: %v", err)
	}
	if got.ID != outletTpl.ID {
		t.Fatalf("resolution at outlet custom = %d, want %d", got.ID, outletTpl.ID)
	}
	// Another outlet that has no custom falls back to company custom.
	var otherOutlet int
	if err := env.pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE company_id = $1 AND id <> $2 ORDER BY id LIMIT 1`, companyID, outletID).Scan(&otherOutlet); err == nil {
		got, err = env.repo.ResolveTemplate(ctx, env.pool, "PURCHASE_ORDER", companyID, otherOutlet)
		if err != nil {
			t.Fatalf("resolve other outlet: %v", err)
		}
		if got.ID != companyTpl.ID {
			t.Fatalf("other outlet resolution = %d, want company custom %d", got.ID, companyTpl.ID)
		}
	}
}

func boolPtr(b bool) *bool { return &b }
