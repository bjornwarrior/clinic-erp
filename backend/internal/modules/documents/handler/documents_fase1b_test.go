package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/shopspring/decimal"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	attrepository "github.com/username/project-erp/backend/internal/modules/attendance/repository"
	attservice "github.com/username/project-erp/backend/internal/modules/attendance/service"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	hrdomain "github.com/username/project-erp/backend/internal/modules/hr/domain"
	hrrepository "github.com/username/project-erp/backend/internal/modules/hr/repository"
	hrservice "github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

const testJWTSecret = "integration-test-secret-documents"

func issueTokenForUsername(t *testing.T, pool *pgxpool.Pool, username string) (string, func()) {
	t.Helper()
	ctx := context.Background()
	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users WHERE username = $1 AND is_active = true AND deleted_at IS NULL`, username).Scan(&userID); err != nil {
		t.Fatalf("cari pengguna %s: %v", username, err)
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-prd019-1b', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, fmt.Sprintf("uji-1b-%d", time.Now().UnixNano())).Scan(&sessionID); err != nil {
		t.Fatalf("buat sesi uji %s: %v", username, err)
	}
	token, err := iam.GenerateAccessToken(testJWTSecret, time.Hour, userID, sessionID, username)
	if err != nil {
		t.Fatalf("buat token uji %s: %v", username, err)
	}
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE id = $1::uuid`, sessionID)
	}
	return token, cleanup
}

func doJSONAs(t *testing.T, e *echo.Echo, method, path, token string, outletID int, body any) (*httptest.ResponseRecorder, map[string]any) {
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
	if outletID > 0 {
		req.Header.Set("X-Outlet-ID", strconv.Itoa(outletID))
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func registerSnapshotCleanup(t *testing.T, pool *pgxpool.Pool, docType, sourceRef string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM documents.document_signatures WHERE snapshot_id IN (
			SELECT id FROM documents.document_snapshots WHERE document_type_code=$1 AND source_document_ref=$2)`, docType, sourceRef)
		_, _ = pool.Exec(ctx, `DELETE FROM documents.document_access_logs WHERE snapshot_id IN (
			SELECT id FROM documents.document_snapshots WHERE document_type_code=$1 AND source_document_ref=$2)`, docType, sourceRef)
		_, _ = pool.Exec(ctx, `DELETE FROM documents.document_snapshots WHERE document_type_code=$1 AND source_document_ref=$2`, docType, sourceRef)
	})
}

func decodeRenderResponse(t *testing.T, out map[string]any) domain.RenderResponse {
	t.Helper()
	var resp domain.RenderResponse
	decodeData(t, out, &resp)
	return resp
}

func decodePublicResponse(t *testing.T, out map[string]any) domain.PublicVerificationDTO {
	t.Helper()
	var dto domain.PublicVerificationDTO
	decodeData(t, out, &dto)
	return dto
}

func assertNoCostLeak(t *testing.T, label string, raw []byte) {
	t.Helper()
	lower := strings.ToLower(string(raw))
	// Page layout margin keys (margin_mm) are not cost data.
	lower = strings.ReplaceAll(lower, "margin_mm", "")
	for _, needle := range []string{
		"cost_amount", "margin_amount", "margin_percent", "bom_unit_cost", "bom_line_cost",
		"harga pokok", "hpp", "margin", "biaya satuan", "total biaya",
	} {
		if strings.Contains(lower, needle) {
			t.Fatalf("%s masih memuat indikator biaya/margin %q: %s", label, needle, truncate(string(raw), 600))
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func tokenFromVerificationURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if idx := strings.LastIndex(raw, "/"); idx >= 0 {
		return raw[idx+1:]
	}
	return raw
}

func TestDocumentsFase1BSeederIdempotent(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	seedPath := filepath.Join("..", "..", "..", "..", "seeds", "documents_seed.sql")
	raw, err := os.ReadFile(seedPath)
	if err != nil {
		t.Fatalf("baca seeder: %v", err)
	}
	runSeed := func() {
		conn, err := env.pool.Acquire(ctx)
		if err != nil {
			t.Fatalf("acquire koneksi: %v", err)
		}
		defer conn.Release()
		if _, err := conn.Conn().PgConn().Exec(ctx, string(raw)).ReadAll(); err != nil {
			t.Fatalf("jalankan seeder: %v", err)
		}
	}
	runSeed()
	runSeed()

	var sysTypes, allTypes, sysTemplates, allTemplates int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE is_system), count(*) FROM documents.document_types`).Scan(&sysTypes, &allTypes); err != nil {
		t.Fatalf("hitung document_types: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE is_system), count(*) FROM documents.document_templates`).Scan(&sysTemplates, &allTemplates); err != nil {
		t.Fatalf("hitung document_templates: %v", err)
	}
	if sysTypes != 22 || sysTemplates != 22 {
		t.Fatalf("seeder tidak idempoten: system types=%d system templates=%d (all=%d/%d), ingin 22/22", sysTypes, sysTemplates, allTypes, allTemplates)
	}
	newCodes := []string{
		"CATALOG_SKU_SHEET", "CATALOG_PRICE_LIST", "LEAVE_REQUEST", "ATTENDANCE_PERMIT",
		"EMPLOYEE_PROFILE", "EMPLOYEE_APPRAISAL", "DISCIPLINARY_LETTER",
		"OFFBOARDING_CLEARANCE", "TERMINATION_LETTER", "EXPERIENCE_CERTIFICATE",
	}
	for _, code := range newCodes {
		var typeCount, tplCount int
		if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_types WHERE code=$1 AND is_system=TRUE AND is_active=TRUE`, code).Scan(&typeCount); err != nil {
			t.Fatalf("cek tipe %s: %v", code, err)
		}
		if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_templates t JOIN documents.document_types dt ON dt.id=t.document_type_id WHERE dt.code=$1 AND t.is_system=TRUE`, code).Scan(&tplCount); err != nil {
			t.Fatalf("cek template %s: %v", code, err)
		}
		if typeCount != 1 || tplCount != 1 {
			t.Fatalf("tipe %s: type=%d template=%d, ingin 1/1", code, typeCount, tplCount)
		}
	}
	wantSlots := map[string]int{
		"LEAVE_REQUEST": 3, "ATTENDANCE_PERMIT": 2, "EMPLOYEE_APPRAISAL": 3,
		"DISCIPLINARY_LETTER": 3, "OFFBOARDING_CLEARANCE": 3,
		"TERMINATION_LETTER": 2, "EXPERIENCE_CERTIFICATE": 1,
	}
	for code, want := range wantSlots {
		var got int
		if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.template_signatories ts JOIN documents.document_templates t ON t.id=ts.template_id JOIN documents.document_types dt ON dt.id=t.document_type_id WHERE dt.code=$1 AND t.is_system=TRUE`, code).Scan(&got); err != nil {
			t.Fatalf("hitung slot %s: %v", code, err)
		}
		if got != want {
			t.Fatalf("slot tanda tangan %s = %d, ingin %d", code, got, want)
		}
	}
}

func TestDocumentsFase1BCostGuardAndAntiCollision(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	branchTok, cleanBranch := issueTokenForUsername(t, env.pool, "andini.prameswari")
	defer cleanBranch()

	// Finance/Super Admin sees HPP & margin on SKU sheet.
	rec, _ := doJSON(t, env.e, "GET", "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/render", superTok, nil)
	if rec.Code != 200 {
		t.Fatalf("render super PRODUCT:26 = %d body=%s", rec.Code, rec.Body.String())
	}
	superRaw := strings.ToLower(rec.Body.String())
	if !strings.Contains(superRaw, "harga pokok") || !strings.Contains(superRaw, "margin") {
		t.Fatalf("Super Admin seharusnya melihat HPP/margin: %s", truncate(rec.Body.String(), 800))
	}
	if !strings.Contains(rec.Body.String(), "Eudora") {
		t.Fatalf("PRODUCT:26 harus memuat nama produk Eudora: %s", truncate(rec.Body.String(), 500))
	}

	// Anti-collision: PRODUCT:<id> vs TREATMENT:<id>.
	recT, _ := doJSON(t, env.e, "GET", "/api/v1/documents/CATALOG_SKU_SHEET/TREATMENT:7/render", superTok, nil)
	if recT.Code != 200 {
		t.Fatalf("render super TREATMENT:7 = %d body=%s", recT.Code, recT.Body.String())
	}
	if !strings.Contains(recT.Body.String(), "Pico Laser") || strings.Contains(recT.Body.String(), "Eudora") {
		t.Fatalf("TREATMENT:7 harus memuat Pico Laser dan bukan produk: %s", truncate(recT.Body.String(), 500))
	}
	for _, badRef := range []string{"TREATMENT:26", "PRODUCT:abc", "UNKNOWN:1"} {
		recBad, _ := doJSON(t, env.e, "GET", "/api/v1/documents/CATALOG_SKU_SHEET/"+badRef+"/render", superTok, nil)
		if recBad.Code != 404 && recBad.Code != 400 {
			t.Fatalf("ref %s seharusnya ditolak 400/404, dapat %d", badRef, recBad.Code)
		}
	}

	// Non-finance: render SKU sheet has no cost/margin anywhere (JSON + copy text).
	recB, outB := doJSONAs(t, env.e, "GET", "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/render", branchTok, 14, nil)
	if recB.Code != 200 {
		t.Fatalf("render branch PRODUCT:26 = %d body=%s", recB.Code, recB.Body.String())
	}
	assertNoCostLeak(t, "render SKU non-finance", recB.Body.Bytes())
	respB := decodeRenderResponse(t, outB)
	if strings.TrimSpace(respB.CopyText) == "" {
		t.Fatal("copy_text SKU non-finance kosong")
	}
	assertNoCostLeak(t, "copy_text SKU non-finance", []byte(respB.CopyText))
	if !strings.Contains(recB.Body.String(), "Eudora") {
		t.Fatal("render SKU non-finance seharusnya tetap memuat identitas produk")
	}

	// Non-finance: price list scope refs + no cost/margin columns/rows.
	for _, ref := range []string{"ALL", "COMPANY:1", "OUTLET:1", "ALL|CATEGORY:38"} {
		recPL, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/CATALOG_PRICE_LIST/"+ref+"/render", branchTok, 14, nil)
		if recPL.Code != 200 {
			t.Fatalf("render price list %s = %d body=%s", ref, recPL.Code, recPL.Body.String())
		}
		assertNoCostLeak(t, "render price list non-finance "+ref, recPL.Body.Bytes())
	}
	for _, badRef := range []string{"OUTLET:abc", "COMPANY:999999", "BOGUS:1"} {
		recBad, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/CATALOG_PRICE_LIST/"+badRef+"/render", branchTok, 14, nil)
		if recBad.Code != 404 && recBad.Code != 400 {
			t.Fatalf("scope %s seharusnya ditolak 400/404, dapat %d", badRef, recBad.Code)
		}
	}
	recPLSuper, _ := doJSON(t, env.e, "GET", "/api/v1/documents/CATALOG_PRICE_LIST/ALL/render", superTok, nil)
	if recPLSuper.Code != 200 || !strings.Contains(strings.ToLower(recPLSuper.Body.String()), "harga pokok") {
		t.Fatalf("price list Super Admin seharusnya memuat HPP: code=%d", recPLSuper.Code)
	}

	// Preview sample for catalog system templates: guarded for non-finance, full for finance.
	var skuTplID, priceTplID int
	if err := env.pool.QueryRow(ctx, `SELECT t.id FROM documents.document_templates t JOIN documents.document_types dt ON dt.id=t.document_type_id WHERE dt.code='CATALOG_SKU_SHEET' AND t.is_system=TRUE`).Scan(&skuTplID); err != nil {
		t.Fatalf("cari template SKU: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT t.id FROM documents.document_templates t JOIN documents.document_types dt ON dt.id=t.document_type_id WHERE dt.code='CATALOG_PRICE_LIST' AND t.is_system=TRUE`).Scan(&priceTplID); err != nil {
		t.Fatalf("cari template price list: %v", err)
	}
	for _, tplID := range []int{skuTplID, priceTplID} {
		recPrevB, _ := doJSONAs(t, env.e, "POST", fmt.Sprintf("/api/v1/documents/templates/%d/preview-sample", tplID), branchTok, 14, nil)
		if recPrevB.Code != 200 {
			t.Fatalf("preview non-finance tpl %d = %d body=%s", tplID, recPrevB.Code, recPrevB.Body.String())
		}
		assertNoCostLeak(t, fmt.Sprintf("preview-sample non-finance tpl %d", tplID), recPrevB.Body.Bytes())
		recPrevS, _ := doJSON(t, env.e, "POST", fmt.Sprintf("/api/v1/documents/templates/%d/preview-sample", tplID), superTok, nil)
		if recPrevS.Code != 200 || !strings.Contains(strings.ToLower(recPrevS.Body.String()), "harga pokok") {
			t.Fatalf("preview finance tpl %d seharusnya memuat HPP: code=%d", tplID, recPrevS.Code)
		}
	}

	// Non-finance snapshot must persist data without cost/margin.
	recSnap, _ := doJSONAs(t, env.e, "POST", "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/snapshot", branchTok, 14, nil)
	if recSnap.Code != 200 {
		t.Fatalf("snapshot SKU non-finance = %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "CATALOG_SKU_SHEET", "PRODUCT:26")
	var stored string
	if err := env.pool.QueryRow(ctx, `SELECT rendered_data::text FROM documents.document_snapshots WHERE document_type_code='CATALOG_SKU_SHEET' AND source_document_ref='PRODUCT:26'`).Scan(&stored); err != nil {
		t.Fatalf("baca snapshot SKU: %v", err)
	}
	assertNoCostLeak(t, "rendered_data snapshot non-finance", []byte(stored))
}

func TestDocumentsFase1BOwnershipAndPII(t *testing.T) {
	env := newDocsTestEnv(t)
	citraTok, cleanCitra := issueTokenForUsername(t, env.pool, "citra.halimah")
	defer cleanCitra()
	dodiTok, cleanDodi := issueTokenForUsername(t, env.pool, "dodi")
	defer cleanDodi()
	andiniTok, cleanAndini := issueTokenForUsername(t, env.pool, "andini.prameswari")
	defer cleanAndini()
	mayaTok, cleanMaya := issueTokenForUsername(t, env.pool, "maya.anggraini")
	defer cleanMaya()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()

	const (
		citraEmp   = "11111111-2026-4000-8000-000000000103"
		andiniEmp  = "11111111-2026-4000-8000-000000000101"
		kartikaEmp = "11111111-2026-4000-8000-000000000123"
		hendraEmp  = "22222222-0001-4000-8000-000000000009"
		hendraNIK  = "3174093001870009"
		citraLeave = "10568f8c-eb7d-4a40-915b-2c623d5c4a8e"
		otherLeave = "67eb089f-4171-49c7-b799-254b91d7993c"
	)

	// Regular employee may access own profile but not another employee.
	recOwn, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+citraEmp+"/render", citraTok, 14, nil)
	if recOwn.Code != 200 {
		t.Fatalf("Citra render profil sendiri = %d body=%s", recOwn.Code, recOwn.Body.String())
	}
	recOther, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", citraTok, 14, nil)
	if recOther.Code != 403 {
		t.Fatalf("Citra render profil karyawan lain seharusnya 403, dapat %d", recOther.Code)
	}

	// PII masking: own profile hides NIK; HR/Super Admin with hr:pii:read sees full NIK.
	recDodi, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", dodiTok, 1, nil)
	if recDodi.Code != 200 {
		t.Fatalf("Dodi render profil sendiri = %d body=%s", recDodi.Code, recDodi.Body.String())
	}
	if strings.Contains(recDodi.Body.String(), hendraNIK) {
		t.Fatalf("NIK mentah bocor ke pemilik tanpa hr:pii:read: %s", truncate(recDodi.Body.String(), 600))
	}
	if !strings.Contains(recDodi.Body.String(), "••••0009") {
		t.Fatalf("NIK seharusnya tersamar: %s", truncate(recDodi.Body.String(), 600))
	}
	recMaya, _ := doJSON(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", mayaTok, nil)
	if recMaya.Code != 200 || !strings.Contains(recMaya.Body.String(), hendraNIK) {
		t.Fatalf("HR_MGR seharusnya melihat NIK lengkap: code=%d body=%s", recMaya.Code, truncate(recMaya.Body.String(), 600))
	}
	recSuper, _ := doJSON(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", superTok, nil)
	if recSuper.Code != 200 || !strings.Contains(recSuper.Body.String(), hendraNIK) {
		t.Fatalf("Super Admin seharusnya melihat NIK lengkap: code=%d", recSuper.Code)
	}

	// Branch manager follows branch scope: outlet 14 allowed, outlet 16 forbidden.
	recAndiniOwn, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+andiniEmp+"/render", andiniTok, 14, nil)
	if recAndiniOwn.Code != 200 {
		t.Fatalf("Andini render profil sendiri = %d", recAndiniOwn.Code)
	}
	recAndini14, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+citraEmp+"/render", andiniTok, 14, nil)
	if recAndini14.Code != 200 {
		t.Fatalf("Andini (cabang 14) render karyawan cabang 14 = %d body=%s", recAndini14.Code, recAndini14.Body.String())
	}
	recAndini16, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/EMPLOYEE_PROFILE/"+kartikaEmp+"/render", andiniTok, 14, nil)
	if recAndini16.Code != 403 {
		t.Fatalf("Andini (cabang 14) render karyawan cabang 16 seharusnya 403, dapat %d", recAndini16.Code)
	}

	// Attendance ownership: employee own leave request allowed, other employee forbidden.
	recLeaveOwn, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/LEAVE_REQUEST/"+citraLeave+"/render", citraTok, 14, nil)
	if recLeaveOwn.Code != 200 {
		t.Fatalf("Citra render cuti sendiri = %d body=%s", recLeaveOwn.Code, recLeaveOwn.Body.String())
	}
	recLeaveOther, _ := doJSONAs(t, env.e, "GET", "/api/v1/documents/LEAVE_REQUEST/"+otherLeave+"/render", citraTok, 14, nil)
	if recLeaveOther.Code != 403 {
		t.Fatalf("Citra render cuti karyawan lain seharusnya 403, dapat %d", recLeaveOther.Code)
	}
	recLeaveHR, _ := doJSON(t, env.e, "GET", "/api/v1/documents/LEAVE_REQUEST/"+otherLeave+"/render", mayaTok, nil)
	if recLeaveHR.Code != 200 {
		t.Fatalf("HR_MGR render cuti lintas cabang seharusnya 200, dapat %d body=%s", recLeaveHR.Code, recLeaveHR.Body.String())
	}
}

func TestDocumentsFase1BPublicQRSignatureAndMasking(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	mayaTok, cleanMaya := issueTokenForUsername(t, env.pool, "maya.anggraini")
	defer cleanMaya()

	// 1. MINIMAL_LETTER disciplinary letter with REFUSED_TO_SIGN.
	const discID = "22222222-0012-4000-8000-000000000001"
	recSnap, outSnap := doJSON(t, env.e, "POST", "/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/snapshot", superTok, nil)
	if recSnap.Code != 200 {
		t.Fatalf("snapshot surat disipliner = %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "DISCIPLINARY_LETTER", discID)
	snapResp := decodeRenderResponse(t, outSnap)
	if snapResp.SnapshotMeta == nil || snapResp.VerificationURL == "" {
		t.Fatalf("snapshot surat publik seharusnya punya URL verifikasi: %+v", snapResp)
	}
	token := tokenFromVerificationURL(snapResp.VerificationURL)
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(token) {
		t.Fatalf("token QR harus 43 karakter base64url, dapat %q", token)
	}
	snapshotID := snapResp.SnapshotMeta.ID

	// Invalid slot/status rejected.
	recBadSlot, _ := doJSON(t, env.e, "POST", "/api/v1/documents/snapshots/"+snapshotID+"/signatures", mayaTok, map[string]any{
		"slot_key": "tidak_ada", "signature_status": "REFUSED_TO_SIGN",
	})
	if recBadSlot.Code != 400 {
		t.Fatalf("slot tidak dikenal seharusnya 400, dapat %d", recBadSlot.Code)
	}
	recBadStatus, _ := doJSON(t, env.e, "POST", "/api/v1/documents/snapshots/"+snapshotID+"/signatures", mayaTok, map[string]any{
		"slot_key": "karyawan", "signature_status": "INVALID",
	})
	if recBadStatus.Code != 400 {
		t.Fatalf("status tidak dikenal seharusnya 400, dapat %d", recBadStatus.Code)
	}

	recSig, outSig := doJSON(t, env.e, "POST", "/api/v1/documents/snapshots/"+snapshotID+"/signatures", mayaTok, map[string]any{
		"slot_key": "karyawan", "signature_status": "REFUSED_TO_SIGN",
		"signer_name": "Dewi Anggraini", "notes": "Tidak setuju dengan isi surat",
	})
	if recSig.Code != 200 {
		t.Fatalf("catat REFUSED_TO_SIGN = %d body=%s", recSig.Code, recSig.Body.String())
	}
	var sigRec domain.SignatureRecord
	decodeData(t, outSig, &sigRec)
	if sigRec.SignatureStatus != "REFUSED_TO_SIGN" || sigRec.SlotKey != "karyawan" {
		t.Fatalf("respons tanda tangan tidak sesuai: %+v", sigRec)
	}
	var dbStatus string
	if err := env.pool.QueryRow(ctx, `SELECT signature_status FROM documents.document_signatures WHERE snapshot_id=$1::uuid AND slot_key='karyawan'`, snapshotID).Scan(&dbStatus); err != nil || dbStatus != "REFUSED_TO_SIGN" {
		t.Fatalf("signature tidak tersimpan: status=%q err=%v", dbStatus, err)
	}
	var auditAction string
	if err := env.pool.QueryRow(ctx, `SELECT action FROM documents.document_access_logs WHERE snapshot_id=$1::uuid AND action='SIGNATURE_RECORD' ORDER BY created_at DESC LIMIT 1`, snapshotID).Scan(&auditAction); err != nil {
		t.Fatalf("audit SIGNATURE_RECORD tidak ditemukan: %v", err)
	}

	// Internal render exposes the signature status for the badge.
	recRender, outRender := doJSON(t, env.e, "GET", "/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/render", mayaTok, nil)
	if recRender.Code != 200 {
		t.Fatalf("render internal surat disipliner = %d", recRender.Code)
	}
	renderResp := decodeRenderResponse(t, outRender)
	foundRefused := false
	for _, s := range renderResp.Signatures {
		if s.SlotKey == "karyawan" && s.SignatureStatus == "REFUSED_TO_SIGN" {
			foundRefused = true
		}
	}
	if !foundRefused {
		t.Fatalf("render internal seharusnya memuat tanda tangan REFUSED_TO_SIGN: %+v", renderResp.Signatures)
	}

	// Public verification: MINIMAL_LETTER masks everything sensitive.
	recPub, outPub := doJSON(t, env.e, "GET", "/api/v1/public/verify/"+token, "", nil)
	if recPub.Code != 200 {
		t.Fatalf("verifikasi publik MINIMAL_LETTER = %d body=%s", recPub.Code, recPub.Body.String())
	}
	if recPub.Header().Get("X-Robots-Tag") != "noindex, nofollow" || recPub.Header().Get("Referrer-Policy") != "no-referrer" || recPub.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("header keamanan verifikasi publik tidak lengkap: %v", recPub.Header())
	}
	dto := decodePublicResponse(t, outPub)
	if dto.VerificationStatus != "ACTIVE" || dto.DocumentTypeName != "Surat Resmi" {
		t.Fatalf("DTO MINIMAL_LETTER tidak sesuai: %+v", dto)
	}
	if len(dto.Signatories) != 0 || dto.OutletName != "" || dto.SummaryAmount != "" {
		t.Fatalf("MINIMAL_LETTER seharusnya mengosongkan signatories/outlet/summary: %+v", dto)
	}
	pubBody := recPub.Body.String()
	for _, secret := range []string{
		"Dewi Anggraini", "3271065407980006", "Keterlambatan", "Pelanggaran", "SP1", "signatories",
	} {
		if strings.Contains(pubBody, secret) {
			t.Fatalf("respons publik MINIMAL_LETTER membocorkan %q: %s", secret, truncate(pubBody, 600))
		}
	}

	// 2. STANDARD experience certificate shows signer name/position/status.
	const paklaringEmp = "22222222-0001-4000-8000-000000000010"
	recPakSnap, outPakSnap := doJSON(t, env.e, "POST", "/api/v1/documents/EXPERIENCE_CERTIFICATE/"+paklaringEmp+"/snapshot", superTok, nil)
	if recPakSnap.Code != 200 {
		t.Fatalf("snapshot paklaring = %d body=%s", recPakSnap.Code, recPakSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "EXPERIENCE_CERTIFICATE", paklaringEmp)
	pakResp := decodeRenderResponse(t, outPakSnap)
	pakToken := tokenFromVerificationURL(pakResp.VerificationURL)
	recPakPub, outPakPub := doJSON(t, env.e, "GET", "/api/v1/public/verify/"+pakToken, "", nil)
	if recPakPub.Code != 200 {
		t.Fatalf("verifikasi publik paklaring = %d body=%s", recPakPub.Code, recPakPub.Body.String())
	}
	pakDTO := decodePublicResponse(t, outPakPub)
	if pakDTO.DocumentTypeName == "Surat Resmi" || pakDTO.DocumentTypeName == "" {
		t.Fatalf("paklaring STANDARD seharusnya memakai nama jenis resmi: %+v", pakDTO)
	}
	if len(pakDTO.Signatories) == 0 {
		t.Fatalf("paklaring STANDARD seharusnya menampilkan penanda tangan resmi: %+v", pakDTO)
	}
	firstSigner := pakDTO.Signatories[0]
	if strings.TrimSpace(firstSigner.Name) == "" || firstSigner.Name == "-" || strings.TrimSpace(firstSigner.Role) == "" || strings.TrimSpace(firstSigner.Status) == "" {
		t.Fatalf("penanda tangan paklaring tidak lengkap (nama/jabatan/status): %+v", firstSigner)
	}

	// 3. Six non-public types must not expose public verification (404).
	type nonPublicCase struct{ docType, ref string }
	cases := []nonPublicCase{
		{"CATALOG_SKU_SHEET", "PRODUCT:26"},
		{"CATALOG_PRICE_LIST", "ALL"},
		{"LEAVE_REQUEST", "10568f8c-eb7d-4a40-915b-2c623d5c4a8e"},
		{"EMPLOYEE_PROFILE", "11111111-2026-4000-8000-000000000103"},
		{"EMPLOYEE_APPRAISAL", "22222222-0011-4000-8000-000000000003"},
	}
	// Create a temporary attendance permit row for the permit case.
	permitNumber := fmt.Sprintf("UJI1B-PRM-%d", time.Now().UnixNano()%1000000000)
	var permitID string
	if err := env.pool.QueryRow(ctx, `INSERT INTO attendance.attendance_permits
		(permit_number, employee_id, work_date, permit_type, permitted_time, approved_minutes, reason, status)
		VALUES ($1, '11111111-2026-4000-8000-000000000103'::uuid, '2026-12-29', 'LATE_ARRIVAL', '10:00', 60, '[UJI-PRD019-1B] Izin uji non-publik', 'PENDING')
		RETURNING id::text`, permitNumber).Scan(&permitID); err != nil {
		t.Fatalf("buat izin waktu uji: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM attendance.attendance_permits WHERE id=$1::uuid`, permitID)
	})
	cases = append(cases, nonPublicCase{"ATTENDANCE_PERMIT", permitID})

	dummyToken := strings.Repeat("A", 43)
	for _, tc := range cases {
		recS, outS := doJSON(t, env.e, "POST", "/api/v1/documents/"+tc.docType+"/"+tc.ref+"/snapshot", superTok, nil)
		if recS.Code != 200 {
			t.Fatalf("snapshot %s = %d body=%s", tc.docType, recS.Code, recS.Body.String())
		}
		registerSnapshotCleanup(t, env.pool, tc.docType, tc.ref)
		respS := decodeRenderResponse(t, outS)
		if respS.VerificationURL != "" || (respS.SnapshotMeta != nil && respS.SnapshotMeta.VerificationURL != "") {
			t.Fatalf("%s non-publik tidak boleh memiliki URL verifikasi publik", tc.docType)
		}
		var tokenCount int
		if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_snapshots WHERE document_type_code=$1 AND source_document_ref=$2 AND verification_token IS NOT NULL`, tc.docType, tc.ref).Scan(&tokenCount); err != nil {
			t.Fatalf("cek token %s: %v", tc.docType, err)
		}
		if tokenCount != 0 {
			t.Fatalf("%s non-publik seharusnya tidak punya verification_token", tc.docType)
		}
		recPub, _ := doJSON(t, env.e, "GET", "/api/v1/public/verify/"+dummyToken, "", nil)
		if recPub.Code != 404 {
			t.Fatalf("verifikasi publik untuk tipe non-publik %s seharusnya 404, dapat %d", tc.docType, recPub.Code)
		}
	}
}

type failingRevoker struct{}

func (failingRevoker) RevokeSnapshot(context.Context, dbtx.DBTX, string, string, string, string) error {
	return errors.New("gagal mencabut snapshot uji")
}

func TestDocumentsFase1BRevokeSnapshotAtomicAttendanceAndHR(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superActor := domain.ActorContext{UserID: env.admin, Roles: []string{"SUPER_ADMIN"}}

	// ---- Attendance: reject leave request revokes snapshot in same tx. ----
	const citraEmp = "11111111-2026-4000-8000-000000000103"
	leaveNumber := fmt.Sprintf("UJI1B-LV-%d", time.Now().UnixNano()%1000000000)
	var leaveID string
	if err := env.pool.QueryRow(ctx, `INSERT INTO attendance.leave_requests
		(leave_number, employee_id, leave_type_id, start_date, end_date, days_requested, reason, status)
		VALUES ($1, $2::uuid, 1, '2026-12-30', '2026-12-31', 2, '[UJI-PRD019-1B] Cuti uji revoke', 'PENDING')
		RETURNING id::text`, leaveNumber, citraEmp).Scan(&leaveID); err != nil {
		t.Fatalf("buat cuti uji: %v", err)
	}
	registerSnapshotCleanup(t, env.pool, "LEAVE_REQUEST", leaveID)
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM attendance.attendance_audit_logs WHERE entity_type='LEAVE_REQUEST' AND entity_id=$1`, leaveID)
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM attendance.leave_approvals WHERE leave_request_id=$1::uuid`, leaveID)
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM attendance.leave_requests WHERE id=$1::uuid`, leaveID)
	})
	if _, err := env.svc.CreateSnapshot(ctx, superActor, "LEAVE_REQUEST", leaveID); err != nil {
		t.Fatalf("snapshot cuti uji: %v", err)
	}
	attsvc := attservice.New(attrepository.New(env.pool))
	attActor := attdomain.Actor{
		UserID: env.admin, EmployeeID: "22222222-0001-4000-8000-000000000001", Scope: "GLOBAL",
	}
	// Failing revoker rolls back the rejection (atomic DBTX).
	attsvc.SetDocumentRevoker(failingRevoker{})
	if _, err := attsvc.DecideLeaveRequest(ctx, attActor, leaveID, attdomain.DecideLeaveRequest{Decision: "REJECTED", Note: "uji rollback"}); err == nil {
		t.Fatal("penolakan cuti seharusnya gagal saat revoker error")
	}
	var leaveStatus, snapStatus string
	if err := env.pool.QueryRow(ctx, `SELECT status FROM attendance.leave_requests WHERE id=$1::uuid`, leaveID).Scan(&leaveStatus); err != nil {
		t.Fatalf("baca status cuti: %v", err)
	}
	if leaveStatus != "PENDING" {
		t.Fatalf("rollback cuti gagal: status=%s, ingin PENDING", leaveStatus)
	}
	if err := env.pool.QueryRow(ctx, `SELECT verification_status FROM documents.document_snapshots WHERE document_type_code='LEAVE_REQUEST' AND source_document_ref=$1`, leaveID).Scan(&snapStatus); err != nil {
		t.Fatalf("baca status snapshot cuti: %v", err)
	}
	if snapStatus != "ACTIVE" {
		t.Fatalf("snapshot cuti seharusnya tetap ACTIVE setelah rollback, dapat %s", snapStatus)
	}
	// Real revoker succeeds and commits both mutation + revocation.
	attsvc.SetDocumentRevoker(env.svc)
	if _, err := attsvc.DecideLeaveRequest(ctx, attActor, leaveID, attdomain.DecideLeaveRequest{Decision: "REJECTED", Note: "ditolak uji"}); err != nil {
		t.Fatalf("tolak cuti dengan revoker asli: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT status FROM attendance.leave_requests WHERE id=$1::uuid`, leaveID).Scan(&leaveStatus); err != nil || leaveStatus != "REJECTED" {
		t.Fatalf("status cuti seharusnya REJECTED: %s err=%v", leaveStatus, err)
	}
	var revokedReason *string
	if err := env.pool.QueryRow(ctx, `SELECT verification_status, revoked_reason FROM documents.document_snapshots WHERE document_type_code='LEAVE_REQUEST' AND source_document_ref=$1`, leaveID).Scan(&snapStatus, &revokedReason); err != nil {
		t.Fatalf("baca snapshot cuti: %v", err)
	}
	if snapStatus != "REVOKED" || revokedReason == nil || !strings.Contains(*revokedReason, "ditolak") {
		t.Fatalf("snapshot cuti seharusnya REVOKED dengan alasan penolakan: status=%s reason=%v", snapStatus, revokedReason)
	}

	// ---- HR: delete termination revokes termination/offboarding/paklaring snapshots atomically. ----
	var hrEmpID string
	if err := env.pool.QueryRow(ctx, `SELECT e.id::text FROM hr.employees e
		WHERE NOT EXISTS (SELECT 1 FROM hr.employee_terminations et WHERE et.employee_id = e.id)
		  AND e.is_active = true
		ORDER BY e.employee_number LIMIT 1`).Scan(&hrEmpID); err != nil {
		t.Fatalf("cari karyawan tanpa terminasi: %v", err)
	}
	hrSvc := hrservice.NewEmployeeService(hrrepository.NewEmployeeRepository(env.pool), hrrepository.NewMedicalRepository(env.pool), hrservice.NewAuditService(env.pool))
	notes := "[UJI-PRD019-1B] Serah terima uji"
	term, err := hrSvc.UpsertTermination(ctx, hrEmpID, hrdomain.UpsertTerminationRequest{
		TerminationReasonID: 1, TerminationDate: "2026-12-30", LastWorkingDate: "2026-12-31",
		SeveranceAmount: decimal.NewFromInt(1000000), HandoverNotes: &notes, ExitClearanceStatus: "PENDING",
	})
	if err != nil {
		t.Fatalf("buat terminasi uji: %v", err)
	}
	registerSnapshotCleanup(t, env.pool, "TERMINATION_LETTER", hrEmpID)
	registerSnapshotCleanup(t, env.pool, "OFFBOARDING_CLEARANCE", hrEmpID)
	registerSnapshotCleanup(t, env.pool, "EXPERIENCE_CERTIFICATE", hrEmpID)
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM logs.hr_audit_logs WHERE entity_type='EMPLOYEE_TERMINATION' AND entity_id=$1`, term.ID)
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM hr.employee_terminations WHERE employee_id=$1::uuid`, hrEmpID)
	})
	for _, dt := range []string{"TERMINATION_LETTER", "OFFBOARDING_CLEARANCE", "EXPERIENCE_CERTIFICATE"} {
		if _, err := env.svc.CreateSnapshot(ctx, superActor, dt, hrEmpID); err != nil {
			t.Fatalf("snapshot %s uji: %v", dt, err)
		}
	}
	hrSvc.SetDocumentRevoker(failingRevoker{})
	if err := hrSvc.DeleteTermination(ctx, hrEmpID); err == nil {
		t.Fatal("hapus terminasi seharusnya gagal saat revoker error")
	}
	var termCount int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM hr.employee_terminations WHERE employee_id=$1::uuid`, hrEmpID).Scan(&termCount); err != nil || termCount != 1 {
		t.Fatalf("rollback hapus terminasi gagal: count=%d err=%v", termCount, err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT verification_status FROM documents.document_snapshots WHERE document_type_code='TERMINATION_LETTER' AND source_document_ref=$1`, hrEmpID).Scan(&snapStatus); err != nil || snapStatus != "ACTIVE" {
		t.Fatalf("snapshot terminasi seharusnya tetap ACTIVE setelah rollback: %s err=%v", snapStatus, err)
	}
	hrSvc.SetDocumentRevoker(env.svc)
	if err := hrSvc.DeleteTermination(ctx, hrEmpID); err != nil {
		t.Fatalf("hapus terminasi dengan revoker asli: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM hr.employee_terminations WHERE employee_id=$1::uuid`, hrEmpID).Scan(&termCount); err != nil || termCount != 0 {
		t.Fatalf("terminasi seharusnya terhapus: count=%d err=%v", termCount, err)
	}
	for _, dt := range []string{"TERMINATION_LETTER", "OFFBOARDING_CLEARANCE", "EXPERIENCE_CERTIFICATE"} {
		if err := env.pool.QueryRow(ctx, `SELECT verification_status FROM documents.document_snapshots WHERE document_type_code=$1 AND source_document_ref=$2`, dt, hrEmpID).Scan(&snapStatus); err != nil || snapStatus != "REVOKED" {
			t.Fatalf("snapshot %s seharusnya REVOKED setelah hapus terminasi: status=%s err=%v", dt, snapStatus, err)
		}
	}
}
