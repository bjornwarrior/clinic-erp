package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

type capturedGotenbergRequest struct {
	Path   string
	Files  map[string][]byte
	Fields map[string]string
}

type pdfMock struct {
	mu       sync.Mutex
	server   *httptest.Server
	requests []capturedGotenbergRequest
	status   int
	body     []byte
	sleep    time.Duration
}

var mockPDFBytes = []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")

func newPDFMock(t *testing.T) *pdfMock {
	t.Helper()
	m := &pdfMock{status: http.StatusOK, body: mockPDFBytes}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/forms/chromium/convert/html" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "bad multipart", http.StatusBadRequest)
			return
		}
		req := capturedGotenbergRequest{
			Path:   r.URL.Path,
			Files:  map[string][]byte{},
			Fields: map[string]string{},
		}
		for k, vals := range r.MultipartForm.Value {
			if len(vals) > 0 {
				req.Fields[k] = vals[0]
			}
		}
		for _, fh := range r.MultipartForm.File["files"] {
			f, err := fh.Open()
			if err != nil {
				continue
			}
			data, _ := io.ReadAll(f)
			f.Close()
			req.Files[fh.Filename] = data
		}
		m.mu.Lock()
		m.requests = append(m.requests, req)
		status, body, sleep := m.status, append([]byte(nil), m.body...), m.sleep
		m.mu.Unlock()
		if sleep > 0 {
			select {
			case <-time.After(sleep):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *pdfMock) setResponse(status int, body []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status = status
	m.body = body
}

func (m *pdfMock) requestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.requests)
}

func (m *pdfMock) lastRequest(t *testing.T) capturedGotenbergRequest {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.requests) == 0 {
		t.Fatal("mock Gotenberg belum menerima permintaan")
	}
	return m.requests[len(m.requests)-1]
}

func (m *pdfMock) lastHTML(t *testing.T) string {
	t.Helper()
	req := m.lastRequest(t)
	return string(req.Files["index.html"])
}

func maxAccessLogID(t *testing.T, env *docsTestEnv) int64 {
	t.Helper()
	var id int64
	if err := env.pool.QueryRow(context.Background(), `SELECT COALESCE(MAX(id), 0) FROM documents.document_access_logs`).Scan(&id); err != nil {
		t.Fatalf("baca max access log id: %v", err)
	}
	return id
}

func cleanupAccessLogsAfter(t *testing.T, env *docsTestEnv, startID int64) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM documents.document_access_logs WHERE id > $1`, startID)
	})
}

func visibleHTMLText(t *testing.T, html string) string {
	t.Helper()
	styleRe := regexp.MustCompile(`(?s)<style>.*?</style>`)
	raw := styleRe.ReplaceAllString(html, " ")
	tagRe := regexp.MustCompile(`(?s)<[^>]+>`)
	raw = tagRe.ReplaceAllString(raw, " ")
	replacer := strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&amp;", "&",
	)
	return replacer.Replace(raw)
}

func assertNoInternalLeak(t *testing.T, label string, raw string, serverURL string) {
	t.Helper()
	lower := strings.ToLower(raw)
	if serverURL != "" && strings.Contains(raw, serverURL) {
		t.Fatalf("%s membocorkan URL internal Gotenberg", label)
	}
	for _, forbidden := range []string{"goroutine", "stack trace", "panic:", "dial tcp", "connection refused", "/forms/chromium", "gotenberg:3000"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("%s membocorkan detail internal %q: %s", label, forbidden, truncate(raw, 400))
		}
	}
}

func TestDocumentsFase2CPDFRBACHeadersAndAuthGuard(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	mock := newPDFMock(t)
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	logStart := maxAccessLogID(t, env)
	cleanupAccessLogsAfter(t, env, logStart)

	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	branchTok, cleanBranch := issueTokenForUsername(t, env.pool, "andini.prameswari")
	defer cleanBranch()

	// 401 tanpa token.
	rec401, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", "", nil)
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token harus 401, dapat %d body=%s", rec401.Code, rec401.Body.String())
	}

	// 403 lintas cabang (Andini cabang 14 mencoba profil karyawan cabang 16).
	const kartikaEmp = "11111111-2026-4000-8000-000000000123"
	rec403, out403 := doJSONAs(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+kartikaEmp+"/pdf", branchTok, 14, nil)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("PDF lintas cabang harus 403, dapat %d body=%s", rec403.Code, rec403.Body.String())
	}
	if msg, _ := out403["message"].(string); !strings.Contains(msg, "tidak memiliki akses") {
		t.Fatalf("pesan 403 tidak ramah: %q", msg)
	}

	// 404 jenis/sumber tidak dikenal.
	rec404Type, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/JENIS_TIDAK_ADA/x/pdf", superTok, nil)
	if rec404Type.Code != http.StatusNotFound {
		t.Fatalf("jenis tidak dikenal harus 404, dapat %d", rec404Type.Code)
	}
	rec404Ref, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/PURCHASE_ORDER/00000000-0000-4000-8000-000000000000/pdf", superTok, nil)
	if rec404Ref.Code != http.StatusNotFound {
		t.Fatalf("sumber tidak ditemukan harus 404, dapat %d body=%s", rec404Ref.Code, rec404Ref.Body.String())
	}

	// 400 parameter copy tidak valid dan tidak boleh memicu render/audit.
	rec400, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf?copy=maybe", superTok, nil)
	if rec400.Code != http.StatusBadRequest {
		t.Fatalf("copy=maybe harus 400, dapat %d body=%s", rec400.Code, rec400.Body.String())
	}
	if mock.requestCount() != 0 {
		t.Fatal("permintaan tidak valid tidak boleh dikirim ke Gotenberg")
	}

	// Sukses: unduh PDF LIVE sebagai Super Admin.
	rec, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", superTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unduh PDF gagal: %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type = %q, want application/pdf", ct)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, `attachment; filename="`) || !strings.HasSuffix(cd, `.pdf"`) {
		t.Fatalf("Content-Disposition tidak sesuai: %q", cd)
	}
	filename := strings.TrimSuffix(strings.TrimPrefix(cd, `attachment; filename="`), `"`)
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+\.pdf$`).MatchString(filename) {
		t.Fatalf("filename tidak aman: %q", filename)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Cache-Control") != "private, no-store" ||
		rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("header keamanan PDF tidak lengkap: %v", rec.Header())
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(rec.Body.Bytes())) {
		t.Fatalf("Content-Length = %q, want %d", got, len(rec.Body.Bytes()))
	}
	if !bytes.Equal(rec.Body.Bytes(), mockPDFBytes) {
		t.Fatalf("body PDF tidak sama dengan respons Gotenberg")
	}
	req := mock.lastRequest(t)
	if req.Path != "/forms/chromium/convert/html" {
		t.Fatalf("path Gotenberg salah: %s", req.Path)
	}
	if req.Fields["printBackground"] != "true" || req.Fields["paperWidth"] != "8.27" || req.Fields["paperHeight"] != "11.69" {
		t.Fatalf("parameter Gotenberg tidak sesuai: %+v", req.Fields)
	}
	if _, ok := req.Files["footer.html"]; !ok {
		t.Fatal("footer nomor halaman tidak dikirim")
	}
	for _, forbidden := range []string{"downloadFrom", "webhook", "stages", "url", "cookies", "userAgent"} {
		if _, ok := req.Fields[forbidden]; ok {
			t.Fatalf("parameter terlarang dikirim ke Gotenberg: %s", forbidden)
		}
	}

	// Audit DOWNLOAD_PDF hanya tercatat setelah sukses.
	var action, actorID, docType, ref string
	var isCopy bool
	var snapshotID *string
	if err := env.pool.QueryRow(ctx, `SELECT action, actor_user_id::text, document_type_code, source_document_ref,
		is_copy, snapshot_id::text
		FROM documents.document_access_logs
		WHERE action='DOWNLOAD_PDF' AND id > $1 ORDER BY id DESC LIMIT 1`, logStart).
		Scan(&action, &actorID, &docType, &ref, &isCopy, &snapshotID); err != nil {
		t.Fatalf("baca audit DOWNLOAD_PDF: %v", err)
	}
	if action != "DOWNLOAD_PDF" || actorID != env.admin || docType != "CATALOG_SKU_SHEET" || ref != "PRODUCT:26" || isCopy {
		t.Fatalf("audit DOWNLOAD_PDF tidak sesuai: action=%s actor=%s doc=%s ref=%s copy=%v", action, actorID, docType, ref, isCopy)
	}

	// ?copy=true memaksa SALINAN pada PDF berikutnya.
	recCopy, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf?copy=true", superTok, nil)
	if recCopy.Code != http.StatusOK {
		t.Fatalf("unduh PDF copy=true gagal: %d body=%s", recCopy.Code, recCopy.Body.String())
	}
	if html := mock.lastHTML(t); !strings.Contains(html, ">SALINAN</div>") {
		t.Fatal("copy=true harus menandai SALINAN")
	}
	if err := env.pool.QueryRow(ctx, `SELECT is_copy FROM documents.document_access_logs
		WHERE action='DOWNLOAD_PDF' AND id > $1 ORDER BY id DESC LIMIT 1`, logStart).Scan(&isCopy); err != nil {
		t.Fatalf("baca is_copy audit: %v", err)
	}
	if !isCopy {
		t.Fatal("audit copy=true harus is_copy=true")
	}

	// ?copy=false tidak boleh menghapus SALINAN otomatis (sudah ada riwayat unduh).
	recFalse, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf?copy=false", superTok, nil)
	if recFalse.Code != http.StatusOK {
		t.Fatalf("unduh PDF copy=false gagal: %d body=%s", recFalse.Code, recFalse.Body.String())
	}
	if html := mock.lastHTML(t); !strings.Contains(html, ">SALINAN</div>") {
		t.Fatal("copy=false tidak boleh menghapus SALINAN otomatis")
	}
	if err := env.pool.QueryRow(ctx, `SELECT is_copy FROM documents.document_access_logs
		WHERE action='DOWNLOAD_PDF' AND id > $1 ORDER BY id DESC LIMIT 1`, logStart).Scan(&isCopy); err != nil {
		t.Fatalf("baca is_copy audit: %v", err)
	}
	if !isCopy {
		t.Fatal("audit copy=false pada salinan otomatis harus is_copy=true")
	}
}

func TestDocumentsFase2CPDFWatermarksSignatureAndPublicLeak(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	mock := newPDFMock(t)
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	logStart := maxAccessLogID(t, env)
	cleanupAccessLogsAfter(t, env, logStart)
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()

	const discID = "22222222-0012-4000-8000-000000000001"
	registerSnapshotCleanup(t, env.pool, "DISCIPLINARY_LETTER", discID)
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM documents.document_access_logs
			WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref=$1`, discID)
	})
	recSnap, outSnap := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/snapshot", superTok, nil)
	if recSnap.Code != http.StatusOK {
		t.Fatalf("snapshot gagal: %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	snapResp := decodeRenderResponse(t, outSnap)
	snapshotID := snapResp.SnapshotMeta.ID
	validPNG := testSignaturePNG(t)

	recSign1, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{
			"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SHARED_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true", "notes": "Ditandatangani dengan goresan",
		}, "ttd.png", validPNG)
	if recSign1.Code != http.StatusOK {
		t.Fatalf("rekam tanda tangan bergambar gagal: %d body=%s", recSign1.Code, recSign1.Body.String())
	}
	recSign2, _ := doMultipartSignature(t, env.e, snapshotID, superTok,
		map[string]string{
			"slot_key": "hrd", "status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE",
			"capture_method": "NONE", "notes": "Tidak setuju isi surat",
		}, "", nil)
	if recSign2.Code != http.StatusOK {
		t.Fatalf("rekam penolakan gagal: %d body=%s", recSign2.Code, recSign2.Body.String())
	}

	// Unduhan pertama (LIVE dengan snapshot): memuat gambar TTD, penolakan,
	// slot pending, QR, dan tidak wajib SALINAN bila belum ada riwayat cetak.
	recFirst, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf", superTok, nil)
	if recFirst.Code != http.StatusOK {
		t.Fatalf("PDF pertama gagal: %d body=%s", recFirst.Code, recFirst.Body.String())
	}
	htmlFirst := mock.lastHTML(t)
	for _, want := range []string{
		`class="pdf-sign-image"`, `src="data:image/png;base64,`,
		`Menolak Menandatangani`, `Alasan: Tidak setuju isi surat`,
		`Menunggu Tanda Tangan`, `class="pdf-qr-image"`, `Pindai untuk verifikasi`,
	} {
		if !strings.Contains(htmlFirst, want) {
			t.Fatalf("HTML PDF pertama tidak memuat %q", want)
		}
	}
	if strings.Contains(htmlFirst, `>DIBATALKAN</div>`) || strings.Contains(htmlFirst, `>DIGANTIKAN</div>`) {
		t.Fatal("dokumen ACTIVE tidak boleh memuat DIBATALKAN/DIGANTIKAN")
	}

	var printCount int
	if err := env.pool.QueryRow(ctx, `SELECT print_count FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&printCount); err != nil {
		t.Fatalf("baca print_count: %v", err)
	}
	if printCount != 1 {
		t.Fatalf("print_count setelah 1 unduhan = %d, want 1", printCount)
	}

	// Unduhan kedua otomatis SALINAN.
	recSecond, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf", superTok, nil)
	if recSecond.Code != http.StatusOK {
		t.Fatalf("PDF kedua gagal: %d body=%s", recSecond.Code, recSecond.Body.String())
	}
	if !strings.Contains(mock.lastHTML(t), ">SALINAN</div>") {
		t.Fatal("unduhan kedua harus otomatis SALINAN")
	}

	// Revoke -> DIBATALKAN wajib, dan ?copy=false tidak boleh menghapusnya.
	if err := env.svc.RevokeSnapshot(ctx, nil, "DISCIPLINARY_LETTER", discID, "Dibatalkan untuk uji PDF", env.admin); err != nil {
		t.Fatalf("RevokeSnapshot: %v", err)
	}
	var status string
	if err := env.pool.QueryRow(ctx, `SELECT verification_status FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&status); err != nil {
		t.Fatalf("baca status snapshot: %v", err)
	}
	if status != "REVOKED" {
		t.Fatalf("status snapshot = %s, want REVOKED", status)
	}
	recRevoked, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf?copy=false", superTok, nil)
	if recRevoked.Code != http.StatusOK {
		t.Fatalf("PDF revoked gagal: %d body=%s", recRevoked.Code, recRevoked.Body.String())
	}
	htmlRevoked := mock.lastHTML(t)
	if !strings.Contains(htmlRevoked, ">DIBATALKAN</div>") {
		t.Fatal("snapshot REVOKED wajib memuat watermark DIBATALKAN")
	}
	if !strings.Contains(htmlRevoked, ">SALINAN</div>") {
		t.Fatal("copy=false tidak boleh menghapus SALINAN otomatis")
	}
	if strings.Contains(htmlRevoked, ">DIGANTIKAN</div>") {
		t.Fatal("snapshot REVOKED tidak boleh memuat DIGANTIKAN")
	}

	// Audit DOWNLOAD_PDF untuk snapshot: punya snapshot_id, is_copy benar.
	var auditCount int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs
		WHERE action='DOWNLOAD_PDF' AND snapshot_id=$1::uuid`, snapshotID).Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit snapshot: %v", err)
	}
	if auditCount != 3 {
		t.Fatalf("jumlah audit DOWNLOAD_PDF snapshot = %d, want 3", auditCount)
	}

	// Verifikasi publik: status REVOKED dan nol kebocoran data tanda tangan/internal.
	var pubToken string
	if err := env.pool.QueryRow(ctx, `SELECT verification_token FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&pubToken); err != nil {
		t.Fatalf("baca token verifikasi: %v", err)
	}
	recPub, outPub := doJSON(t, env.e, http.MethodGet, "/api/v1/public/verify/"+pubToken, "", nil)
	if recPub.Code != http.StatusOK {
		t.Fatalf("verifikasi publik gagal: %d body=%s", recPub.Code, recPub.Body.String())
	}
	dto := decodePublicResponse(t, outPub)
	if dto.VerificationStatus != "REVOKED" {
		t.Fatalf("status verifikasi publik = %s, want REVOKED", dto.VerificationStatus)
	}
	pubRaw := recPub.Body.String()
	pubLower := strings.ToLower(pubRaw)
	for _, forbidden := range []string{
		"signature_image_key", "signature_sha256", "has_image", "capture_method",
		"data:image", "signatures/", "signature_image", "assigned_user_id",
		"captured_by", "png", "base64",
	} {
		if strings.Contains(pubLower, forbidden) {
			t.Fatalf("PublicVerificationDTO membocorkan %q: %s", forbidden, truncate(pubRaw, 600))
		}
	}
	if dto.VerificationStatus != "REVOKED" || strings.Contains(pubRaw, snapshotID) {
		t.Fatalf("PublicVerificationDTO memuat snapshot UUID internal: %s", truncate(pubRaw, 400))
	}

	// SUPERSEDED -> DIGANTIKAN (dan bukan DIBATALKAN).
	if _, err := env.pool.Exec(ctx, `UPDATE documents.document_snapshots SET verification_status='SUPERSEDED' WHERE id=$1::uuid`, snapshotID); err != nil {
		t.Fatalf("ubah status SUPERSEDED: %v", err)
	}
	recSup, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf?copy=false", superTok, nil)
	if recSup.Code != http.StatusOK {
		t.Fatalf("PDF superseded gagal: %d body=%s", recSup.Code, recSup.Body.String())
	}
	htmlSup := mock.lastHTML(t)
	if !strings.Contains(htmlSup, ">DIGANTIKAN</div>") || strings.Contains(htmlSup, ">DIBATALKAN</div>") {
		t.Fatal("snapshot SUPERSEDED harus memuat DIGANTIKAN saja")
	}
}

func TestDocumentsFase2CPDFCostGuardLiveAndPIIMasking(t *testing.T) {
	env := newDocsTestEnv(t)
	mock := newPDFMock(t)
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	logStart := maxAccessLogID(t, env)
	cleanupAccessLogsAfter(t, env, logStart)

	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	branchTok, cleanBranch := issueTokenForUsername(t, env.pool, "andini.prameswari")
	defer cleanBranch()
	dodiTok, cleanDodi := issueTokenForUsername(t, env.pool, "dodi")
	defer cleanDodi()
	mayaTok, cleanMaya := issueTokenForUsername(t, env.pool, "maya.anggraini")
	defer cleanMaya()

	// Non-finance: PDF tetap sukses tetapi HPP/margin tersembunyi dari HTML.
	recBranch, _ := doJSONAs(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", branchTok, 14, nil)
	if recBranch.Code != http.StatusOK {
		t.Fatalf("PDF SKU non-finance gagal: %d body=%s", recBranch.Code, recBranch.Body.String())
	}
	htmlBranch := mock.lastHTML(t)
	textBranch := strings.ToLower(visibleHTMLText(t, htmlBranch))
	if !strings.Contains(textBranch, "eudora") {
		t.Fatalf("PDF non-finance harus tetap memuat identitas produk: %s", truncate(textBranch, 500))
	}
	for _, forbidden := range []string{
		"harga pokok", "hpp", "margin", "cost_amount", "margin_amount", "margin_percent",
		"bom_unit_cost", "bom_line_cost", "biaya satuan", "total biaya",
	} {
		if strings.Contains(textBranch, forbidden) {
			t.Fatalf("PDF SKU non-finance memuat indikator biaya %q: %s", forbidden, truncate(textBranch, 800))
		}
	}
	lowerRaw := strings.ToLower(htmlBranch)
	for _, key := range []string{"cost_amount", "margin_amount", "margin_percent", "bom_unit_cost", "bom_line_cost"} {
		if strings.Contains(lowerRaw, key) {
			t.Fatalf("HTML PDF non-finance memuat key biaya %q", key)
		}
	}
	// Pastikan tidak ada harga HPP yang ikut bocor di baris mentah.
	assertNoCostLeak(t, "PDF SKU non-finance", []byte(visibleHTMLText(t, htmlBranch)))

	// Finance/Super Admin: HPP dan margin tampil.
	recSuper, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", superTok, nil)
	if recSuper.Code != http.StatusOK {
		t.Fatalf("PDF SKU Super Admin gagal: %d body=%s", recSuper.Code, recSuper.Body.String())
	}
	textSuper := strings.ToLower(visibleHTMLText(t, mock.lastHTML(t)))
	if !strings.Contains(textSuper, "harga pokok") || !strings.Contains(textSuper, "margin") {
		t.Fatalf("PDF Super Admin seharusnya memuat HPP/margin: %s", truncate(textSuper, 800))
	}

	// PII masking: pemilik tanpa hr:pii:read melihat NIK tersamar, HR melihat lengkap.
	const hendraEmp = "22222222-0001-4000-8000-000000000009"
	const hendraNIK = "3174093001870009"
	recDodi, _ := doJSONAs(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/pdf", dodiTok, 1, nil)
	if recDodi.Code != http.StatusOK {
		t.Fatalf("PDF profil Dodi gagal: %d body=%s", recDodi.Code, recDodi.Body.String())
	}
	htmlDodi := mock.lastHTML(t)
	if strings.Contains(htmlDodi, hendraNIK) {
		t.Fatal("NIK mentah bocor ke PDF pemilik tanpa hr:pii:read")
	}
	if !strings.Contains(htmlDodi, "••••0009") && !strings.Contains(htmlDodi, "0009") {
		t.Fatal("NIK tersamar tidak ditemukan pada PDF pemilik")
	}
	recMaya, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/pdf", mayaTok, nil)
	if recMaya.Code != http.StatusOK {
		t.Fatalf("PDF profil HR gagal: %d body=%s", recMaya.Code, recMaya.Body.String())
	}
	if !strings.Contains(mock.lastHTML(t), hendraNIK) {
		t.Fatal("HR dengan hr:pii:read seharusnya melihat NIK lengkap di PDF")
	}
}

func TestDocumentsFase2CPDFPhotoEmbedAndErrorMapping(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	mock := newPDFMock(t)
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	logStart := maxAccessLogID(t, env)
	cleanupAccessLogsAfter(t, env, logStart)
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()

	// Foto lokal valid di uploads root dinamis ditanam sebagai data URI.
	uploadsDir := t.TempDir()
	env.svc.SetUploadsRoot(uploadsDir)
	const photoEmp = "7079fb9c-070c-4a5d-8561-e43843dcc537"
	photoPath := filepath.Join(uploadsDir, "hr", "photos", "avatar_1796641652030011507.jpg")
	if err := os.MkdirAll(filepath.Dir(photoPath), 0o755); err != nil {
		t.Fatalf("buat direktori foto: %v", err)
	}
	if err := os.WriteFile(photoPath, testSignaturePNG(t), 0o644); err != nil {
		t.Fatalf("tulis foto uji: %v", err)
	}
	recPhoto, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+photoEmp+"/pdf", superTok, nil)
	if recPhoto.Code != http.StatusOK {
		t.Fatalf("PDF profil berfoto gagal: %d body=%s", recPhoto.Code, recPhoto.Body.String())
	}
	htmlPhoto := mock.lastHTML(t)
	if !strings.Contains(htmlPhoto, `class="pdf-photo-img"`) || !strings.Contains(htmlPhoto, `src="data:image/png;base64,`) {
		t.Fatal("foto lokal valid tidak ditanam sebagai data URI di PDF")
	}
	if strings.Contains(htmlPhoto, "Foto lampiran tidak tersedia") {
		t.Fatal("foto valid tidak boleh menampilkan placeholder")
	}

	// Foto hilang/eksternal -> placeholder (tidak ada referensi eksternal).
	if err := os.Remove(photoPath); err != nil {
		t.Fatalf("hapus foto uji: %v", err)
	}
	recMissing, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+photoEmp+"/pdf", superTok, nil)
	if recMissing.Code != http.StatusOK {
		t.Fatalf("PDF tanpa foto gagal: %d body=%s", recMissing.Code, recMissing.Body.String())
	}
	if !strings.Contains(mock.lastHTML(t), "Foto lampiran tidak tersedia") {
		t.Fatal("foto hilang harus menampilkan placeholder")
	}

	// Stock write off dengan evidence URL eksternal -> placeholder, bukan fetch keluar.
	recExternalPhoto, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/STOCK_WRITE_OFF/2bfb62cf-db5c-43b1-8988-613c2ed0df50/pdf", superTok, nil)
	if recExternalPhoto.Code != http.StatusOK {
		t.Fatalf("PDF write-off gagal: %d body=%s", recExternalPhoto.Code, recExternalPhoto.Body.String())
	}
	htmlExt := mock.lastHTML(t)
	if !strings.Contains(htmlExt, "Foto lampiran tidak tersedia") || strings.Contains(htmlExt, "https://evidence.test") {
		t.Fatal("foto eksternal tidak boleh diambil; harus placeholder")
	}

	// Error mapping Gotenberg -> HTTP ramah tanpa bocor detail internal & tanpa audit.
	cases := []struct {
		name         string
		status       int
		body         []byte
		wantHTTP     int
		wantContains string
	}{
		{"503 unavailable", http.StatusServiceUnavailable, []byte("down"), http.StatusServiceUnavailable, "Layanan pembuat PDF"},
		{"504 timeout", http.StatusGatewayTimeout, []byte("timeout"), http.StatusGatewayTimeout, "melebihi batas waktu"},
		{"408 timeout", http.StatusRequestTimeout, []byte("timeout"), http.StatusGatewayTimeout, "melebihi batas waktu"},
		{"413 too large", http.StatusRequestEntityTooLarge, []byte("too big"), http.StatusRequestEntityTooLarge, "terlalu besar"},
		{"429 busy", http.StatusTooManyRequests, []byte("busy"), http.StatusServiceUnavailable, "Layanan pembuat PDF"},
		{"500 bad gateway", http.StatusInternalServerError, []byte("boom"), http.StatusBadGateway, "Gagal membuat PDF"},
		{"non-pdf", http.StatusOK, []byte("<html>bukan pdf</html>"), http.StatusBadGateway, "Gagal membuat PDF"},
	}
	var beforeAudit int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs WHERE action='DOWNLOAD_PDF' AND id > $1`, logStart).Scan(&beforeAudit); err != nil {
		t.Fatalf("hitung audit sebelum error: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock.setResponse(tc.status, tc.body)
			recErr, outErr := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", superTok, nil)
			if recErr.Code != tc.wantHTTP {
				t.Fatalf("status = %d, want %d body=%s", recErr.Code, tc.wantHTTP, recErr.Body.String())
			}
			msg, _ := outErr["message"].(string)
			if !strings.Contains(msg, tc.wantContains) {
				t.Fatalf("pesan error = %q, ingin memuat %q", msg, tc.wantContains)
			}
			assertNoInternalLeak(t, tc.name, recErr.Body.String(), mock.server.URL)
			if strings.Contains(recErr.Body.String(), "pdf") && strings.Contains(recErr.Body.String(), "%PDF") {
				t.Fatalf("respons error tidak boleh berupa PDF: %s", recErr.Body.String())
			}
		})
	}
	mock.setResponse(http.StatusOK, mockPDFBytes)
	var afterAudit int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs WHERE action='DOWNLOAD_PDF' AND id > $1`, logStart).Scan(&afterAudit); err != nil {
		t.Fatalf("hitung audit setelah error: %v", err)
	}
	if afterAudit != beforeAudit {
		t.Fatalf("error Gotenberg tidak boleh menulis audit DOWNLOAD_PDF (%d -> %d)", beforeAudit, afterAudit)
	}

	// Connection refused -> 503 ramah.
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	env.svc.ConfigurePDFExport(closedURL, time.Second)
	recDown, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", superTok, nil)
	if recDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("Gotenberg mati harus 503, dapat %d body=%s", recDown.Code, recDown.Body.String())
	}
	assertNoInternalLeak(t, "connection refused", recDown.Body.String(), closedURL)

	// Invalid copy query pada error juga 400.
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	recBad, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf?copy=false&mode=invalid", superTok, nil)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("mode invalid harus 400, dapat %d body=%s", recBad.Code, recBad.Body.String())
	}
}

// TestDocumentsFase2CPDFCustomContextTimeout memastikan request context yang
// melewati batas waktu dipetakan ke 504 tanpa menggantung.
func TestDocumentsFase2CPDFCustomContextTimeout(t *testing.T) {
	env := newDocsTestEnv(t)
	mock := newPDFMock(t)
	mock.mu.Lock()
	mock.sleep = 2 * time.Second
	mock.mu.Unlock()
	env.svc.ConfigurePDFExport(mock.server.URL, 30*time.Second)
	logStart := maxAccessLogID(t, env)
	cleanupAccessLogsAfter(t, env, logStart)
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()

	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/documents/CATALOG_SKU_SHEET/PRODUCT:26/pdf", nil).WithContext(ctx)
	req.Header.Set(echo.HeaderAuthorization, "Bearer "+superTok)
	rec := httptest.NewRecorder()
	env.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusGatewayTimeout && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("timeout konteks harus 504 (atau 503), dapat %d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("respons error bukan JSON: %v body=%s", err, rec.Body.String())
	}
	if msg, _ := out["message"].(string); msg == "" {
		t.Fatal("respons timeout harus memuat pesan ramah")
	}
	assertNoInternalLeak(t, "context timeout", rec.Body.String(), mock.server.URL)
	var auditCount int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM documents.document_access_logs
		WHERE action='DOWNLOAD_PDF' AND id > $1`, logStart).Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit: %v", err)
	}
	if auditCount != 0 {
		t.Fatalf("timeout tidak boleh menulis audit DOWNLOAD_PDF, ditemukan %d", auditCount)
	}
}
