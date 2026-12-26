package handler_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/modules/iam"
)

func issueTempOutsiderToken(t *testing.T, pool *pgxpool.Pool) (string, func()) {
	t.Helper()
	ctx := context.Background()
	username := "uji.outsider." + uuid.NewString()[:8]
	var userID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.users (username, email, password_hash, full_name, is_active, must_change_password)
		VALUES ($1, $2, 'x', 'Pengguna Luar Dokumen', true, false)
		RETURNING id::text`, username, username+"@uji.local").Scan(&userID); err != nil {
		t.Fatalf("buat pengguna luar: %v", err)
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-prd019-2b', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, fmt.Sprintf("uji-2b-%d", time.Now().UnixNano())).Scan(&sessionID); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id=$1::uuid`, userID)
		t.Fatalf("buat sesi pengguna luar: %v", err)
	}
	token, err := iam.GenerateAccessToken(testJWTSecret, time.Hour, userID, sessionID, username)
	if err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM iam.user_sessions WHERE id=$1::uuid`, sessionID)
		_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id=$1::uuid`, userID)
		t.Fatalf("buat token pengguna luar: %v", err)
	}
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE id=$1::uuid`, sessionID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.users WHERE id=$1::uuid`, userID)
	}
	return token, cleanup
}

func countStoredSignatureFiles(t *testing.T, signaturesDir string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(signaturesDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatalf("hitung berkas signatures: %v", err)
	}
	return count
}

func TestDocumentsSignatureImageCaptureProxyRBACAndRollback(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	outsiderTok, cleanOutsider := issueTempOutsiderToken(t, env.pool)
	defer cleanOutsider()

	const discID = "22222222-0012-4000-8000-000000000001"
	recSnap, outSnap := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/snapshot", superTok, nil)
	if recSnap.Code != http.StatusOK {
		t.Fatalf("snapshot = %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "DISCIPLINARY_LETTER", discID)
	snapResp := decodeRenderResponse(t, outSnap)
	snapshotID := snapResp.SnapshotMeta.ID
	verifyToken := tokenFromVerificationURL(snapResp.VerificationURL)
	var contentHash string
	if err := env.pool.QueryRow(ctx, `SELECT content_sha256 FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&contentHash); err != nil {
		t.Fatalf("baca content_sha256: %v", err)
	}
	validPNG := testSignaturePNG(t)

	// Guard: SIGNED baru tanpa gambar / capture NONE / SIGNING_LINK ditolak.
	recNone, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", superTok,
		map[string]any{"slot_key": "karyawan", "signature_status": "SIGNED", "signing_mode": "SHARED_DEVICE", "capture_method": "NONE"})
	if recNone.Code != http.StatusBadRequest {
		t.Fatalf("SIGNED capture NONE harus 400, dapat %d body=%s", recNone.Code, recNone.Body.String())
	}
	recNoFile, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SHARED_DEVICE", "capture_method": "DRAW"}, "", nil)
	if recNoFile.Code != http.StatusBadRequest {
		t.Fatalf("SIGNED tanpa file harus 400, dapat %d body=%s", recNoFile.Code, recNoFile.Body.String())
	}
	recSignLink, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SIGNING_LINK", "capture_method": "DRAW"},
		"link.png", validPNG)
	if recSignLink.Code != http.StatusBadRequest {
		t.Fatalf("SIGNING_LINK di endpoint internal harus 400, dapat %d body=%s", recSignLink.Code, recSignLink.Body.String())
	}
	recOutsiderPost, _ := doMultipartSignature(t, env.e, snapshotID, outsiderTok,
		map[string]string{"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SHARED_DEVICE", "capture_method": "DRAW"},
		"outsider.png", validPNG)
	if recOutsiderPost.Code != http.StatusForbidden {
		t.Fatalf("pengguna luar tanpa hak signing harus 403, dapat %d body=%s", recOutsiderPost.Code, recOutsiderPost.Body.String())
	}
	recRefuseWithFile, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{"slot_key": "karyawan", "status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE", "capture_method": "NONE", "notes": "tidak setuju"},
		"extra.png", validPNG)
	if recRefuseWithFile.Code != http.StatusBadRequest {
		t.Fatalf("REFUSED_TO_SIGN dengan file harus 400, dapat %d body=%s", recRefuseWithFile.Code, recRefuseWithFile.Body.String())
	}
	if n := countStoredSignatureFiles(t, env.store.SignaturesDir()); n != 0 {
		t.Fatalf("validasi gagal tidak boleh meninggalkan berkas, ditemukan %d", n)
	}

	// Skenario utama: DRAW valid menyimpan PNG kanonik, SHA cocok, content_sha256 tetap.
	recSign, outSign := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{
			"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SHARED_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true", "notes": "Uji tanda tangan gambar",
		}, "kanvas.png", validPNG)
	if recSign.Code != http.StatusOK {
		t.Fatalf("SIGNED DRAW = %d body=%s", recSign.Code, recSign.Body.String())
	}
	var sigRec domain.SignatureRecord
	decodeData(t, outSign, &sigRec)
	if sigRec.SignatureStatus != "SIGNED" || sigRec.CaptureMethod == nil || *sigRec.CaptureMethod != "DRAW" ||
		!sigRec.HasImage || sigRec.SignatureSHA256 == nil || len(*sigRec.SignatureSHA256) != 64 {
		t.Fatalf("respons tanda tangan tidak lengkap: %+v", sigRec)
	}
	var imageKey, dbSHA, dbMethod string
	if err := env.pool.QueryRow(ctx, `SELECT signature_image_key, signature_sha256, capture_method
		FROM documents.document_signatures WHERE id=$1::uuid`, sigRec.ID).Scan(&imageKey, &dbSHA, &dbMethod); err != nil {
		t.Fatalf("baca signature DB: %v", err)
	}
	if !strings.HasPrefix(imageKey, fmt.Sprintf("signatures/%s/", time.Now().UTC().Format("2006"))) {
		t.Fatalf("format signature_image_key tidak sesuai: %s", imageKey)
	}
	stored, err := env.store.Get(ctx, imageKey)
	if err != nil {
		t.Fatalf("baca berkas storage: %v", err)
	}
	if !bytes.HasPrefix(stored, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		t.Fatal("berkas tersimpan harus PNG kanonik")
	}
	sum := sha256.Sum256(stored)
	if dbSHA != hex.EncodeToString(sum[:]) || dbSHA != *sigRec.SignatureSHA256 {
		t.Fatalf("signature_sha256 tidak cocok dengan berkas: db=%s file=%x resp=%s", dbSHA, sum, *sigRec.SignatureSHA256)
	}
	if dbMethod != "DRAW" {
		t.Fatalf("capture_method DB = %s", dbMethod)
	}
	var hashAfter string
	if err := env.pool.QueryRow(ctx, `SELECT content_sha256 FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&hashAfter); err != nil {
		t.Fatalf("baca content_sha256 setelah signing: %v", err)
	}
	if hashAfter != contentHash {
		t.Fatalf("content_sha256 berubah: %s -> %s", contentHash, hashAfter)
	}

	// Proxy gambar: auth + header keamanan + audit SIGNATURE_IMAGE_VIEW.
	recNoAuth, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+sigRec.ID+"/image", "", nil)
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("akses gambar tanpa login harus 401, dapat %d", recNoAuth.Code)
	}
	recForbidden, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+sigRec.ID+"/image", outsiderTok, nil)
	if recForbidden.Code != http.StatusForbidden {
		t.Fatalf("akses gambar oleh pengguna luar harus 403, dapat %d body=%s", recForbidden.Code, recForbidden.Body.String())
	}
	recMissing, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+uuid.NewString()+"/image", superTok, nil)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("ID gambar tidak ditemukan harus 404, dapat %d", recMissing.Code)
	}
	recImage, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+sigRec.ID+"/image", superTok, nil)
	if recImage.Code != http.StatusOK {
		t.Fatalf("proxy gambar = %d body=%s", recImage.Code, recImage.Body.String())
	}
	if got := recImage.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q", got)
	}
	if recImage.Header().Get("X-Content-Type-Options") != "nosniff" ||
		recImage.Header().Get("Cache-Control") != "private, no-store" ||
		recImage.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("header keamanan gambar tidak lengkap: %v", recImage.Header())
	}
	if !bytes.Equal(recImage.Body.Bytes(), stored) {
		t.Fatal("byte gambar dari proxy tidak sama dengan berkas storage")
	}
	var auditCount int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs
		WHERE snapshot_id=$1::uuid AND action='SIGNATURE_IMAGE_VIEW' AND actor_user_id=$2::uuid`,
		snapshotID, env.admin).Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit SIGNATURE_IMAGE_VIEW: %v", err)
	}
	if auditCount < 1 {
		t.Fatal("audit SIGNATURE_IMAGE_VIEW tidak tercatat")
	}

	// REFUSED_TO_SIGN tanpa gambar + lock terminal + proxy 404.
	recRefuse, outRefuse := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{
			"slot_key": "hrd", "status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE",
			"capture_method": "NONE", "notes": "Menolak karena isi tidak sesuai",
		}, "", nil)
	if recRefuse.Code != http.StatusOK {
		t.Fatalf("REFUSED_TO_SIGN = %d body=%s", recRefuse.Code, recRefuse.Body.String())
	}
	var refuseRec domain.SignatureRecord
	decodeData(t, outRefuse, &refuseRec)
	if refuseRec.SignatureStatus != "REFUSED_TO_SIGN" || refuseRec.HasImage || refuseRec.SignatureSHA256 != nil ||
		refuseRec.CaptureMethod == nil || *refuseRec.CaptureMethod != "NONE" {
		t.Fatalf("record penolakan tidak sesuai: %+v", refuseRec)
	}
	var refuseKey *string
	var refuseSHA *string
	if err := env.pool.QueryRow(ctx, `SELECT signature_image_key, signature_sha256
		FROM documents.document_signatures WHERE id=$1::uuid`, refuseRec.ID).Scan(&refuseKey, &refuseSHA); err != nil {
		t.Fatalf("baca record penolakan: %v", err)
	}
	if refuseKey != nil || refuseSHA != nil {
		t.Fatalf("REFUSED_TO_SIGN tidak boleh punya gambar/sha: key=%v sha=%v", refuseKey, refuseSHA)
	}
	recRefuseImage, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+refuseRec.ID+"/image", superTok, nil)
	if recRefuseImage.Code != http.StatusNotFound {
		t.Fatalf("gambar untuk REFUSED_TO_SIGN harus 404, dapat %d", recRefuseImage.Code)
	}
	recOverwrite, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{"slot_key": "hrd", "status": "SIGNED", "signing_mode": "SHARED_DEVICE", "capture_method": "DRAW"},
		"overwrite.png", validPNG)
	if recOverwrite.Code != http.StatusConflict && recOverwrite.Code != http.StatusUnprocessableEntity {
		t.Fatalf("overwrite slot REFUSED harus 409/422, dapat %d body=%s", recOverwrite.Code, recOverwrite.Body.String())
	}

	// Public verification tidak boleh mengekspos gambar/key/sha dalam bentuk apa pun.
	recPub, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/public/verify/"+verifyToken, "", nil)
	if recPub.Code != http.StatusOK {
		t.Fatalf("verifikasi publik = %d body=%s", recPub.Code, recPub.Body.String())
	}
	pubRaw := strings.ToLower(recPub.Body.String())
	for _, forbidden := range []string{
		"signature_image_key", "signature_sha256", "has_image", "capture_method",
		"signatures/", strings.ToLower(imageKey), strings.ToLower(dbSHA),
	} {
		if strings.Contains(pubRaw, forbidden) {
			t.Fatalf("verifikasi publik membocorkan %q: %s", forbidden, truncate(recPub.Body.String(), 600))
		}
	}
	var pubOut map[string]any
	if err := json.Unmarshal(recPub.Body.Bytes(), &pubOut); err != nil {
		t.Fatalf("unmarshal public: %v", err)
	}
	dto := decodePublicResponse(t, pubOut)
	if dto.VerificationStatus != "ACTIVE" {
		t.Fatalf("status publik = %s", dto.VerificationStatus)
	}

	// Rollback delete: paksa audit SIGNATURE_RECORD gagal setelah file ditulis.
	beforeFiles := countStoredSignatureFiles(t, env.store.SignaturesDir())
	if _, err := env.pool.Exec(ctx, `
		CREATE OR REPLACE FUNCTION public.uji_fail_doc_access_log() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'simulasi kegagalan audit'; END; $$ LANGUAGE plpgsql`); err != nil {
		t.Fatalf("buat fungsi trigger: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `DROP TRIGGER IF EXISTS trg_uji_fail_doc_access_log ON documents.document_access_logs`); err != nil {
		t.Fatalf("drop trigger lama: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		CREATE TRIGGER trg_uji_fail_doc_access_log
		BEFORE INSERT ON documents.document_access_logs
		FOR EACH ROW WHEN (NEW.action = 'SIGNATURE_RECORD' AND NEW.notes LIKE '%ROLLBACK_SIGNATURE_TEST%')
		EXECUTE FUNCTION public.uji_fail_doc_access_log()`); err != nil {
		t.Fatalf("buat trigger gagal audit: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS trg_uji_fail_doc_access_log ON documents.document_access_logs`)
		_, _ = env.pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS public.uji_fail_doc_access_log()`)
	})
	recRollback, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{
			"slot_key": "saksi", "status": "SIGNED", "signing_mode": "SHARED_DEVICE",
			"capture_method": "DRAW", "signer_name": "Saksi Rollback", "notes": "ROLLBACK_SIGNATURE_TEST",
		}, "rollback.png", validPNG)
	if recRollback.Code != http.StatusInternalServerError {
		t.Fatalf("kegagalan DB harus 500, dapat %d body=%s", recRollback.Code, recRollback.Body.String())
	}
	afterFiles := countStoredSignatureFiles(t, env.store.SignaturesDir())
	if afterFiles != beforeFiles {
		t.Fatalf("rollback DB harus menghapus berkas baru: sebelum=%d sesudah=%d", beforeFiles, afterFiles)
	}
	var slotStatus string
	var slotKey *string
	if err := env.pool.QueryRow(ctx, `SELECT signature_status, signature_image_key
		FROM documents.document_signatures WHERE snapshot_id=$1::uuid AND slot_key='saksi'`, snapshotID).Scan(&slotStatus, &slotKey); err != nil {
		t.Fatalf("baca slot saksi: %v", err)
	}
	if slotStatus != "PENDING" || slotKey != nil {
		t.Fatalf("rollback DB harus mengembalikan slot PENDING tanpa gambar: status=%s key=%v", slotStatus, slotKey)
	}
	_, _ = env.pool.Exec(ctx, `DROP TRIGGER IF EXISTS trg_uji_fail_doc_access_log ON documents.document_access_logs`)
	_, _ = env.pool.Exec(ctx, `DROP FUNCTION IF EXISTS public.uji_fail_doc_access_log()`)
}
