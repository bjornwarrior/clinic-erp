package evidence

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func evidenceUploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("buat form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("tulis isi file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("tutup multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/evidence", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestUploadEvidenceValidationAndStorage(t *testing.T) {
	dir := t.TempDir()
	e := echo.New()
	registerRoutesWithDir(e.Group("/api/v1"), dir)

	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	webp := []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}

	cases := []struct {
		name       string
		filename   string
		content    []byte
		wantStatus int
		wantCode   string
	}{
		{
			name:       "tolak ekstensi tidak didukung",
			filename:   "bukti.gif",
			content:    []byte("GIF89a"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "tolak MIME palsu",
			filename:   "bukti-palsu.jpg",
			content:    []byte("ini hanya teks biasa bukan foto"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "tolak ukuran di atas 5MB",
			filename:   "terlalu-besar.jpg",
			content:    append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{0x00}, maxEvidenceFileSize+1)...),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "terima JPEG valid",
			filename:   "bukti.jpg",
			content:    jpeg,
			wantStatus: http.StatusOK,
		},
		{
			name:       "terima PNG valid",
			filename:   "bukti.png",
			content:    png,
			wantStatus: http.StatusOK,
		},
		{
			name:       "terima WEBP valid",
			filename:   "bukti.webp",
			content:    webp,
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := evidenceUploadRequest(t, tc.filename, tc.content)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status harus %d, dapat %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			var payload struct {
				Success bool `json:"success"`
				Data    struct {
					URL string `json:"url"`
				} `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("parse respons: %v", err)
			}
			if tc.wantStatus != http.StatusOK {
				if payload.Success {
					t.Fatalf("respons gagal harus success=false")
				}
				if entries, _ := os.ReadDir(dir); len(entries) != 0 {
					t.Fatalf("file gagal validasi tidak boleh tersimpan, ada %d file", len(entries))
				}
				return
			}
			if !payload.Success || !strings.HasPrefix(payload.Data.URL, "/uploads/evidence/evidence_") {
				t.Fatalf("url bukti tidak valid: %+v", payload)
			}
			name := filepath.Base(payload.Data.URL)
			stored, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("file bukti tidak tersimpan: %v", err)
			}
			if !bytes.Equal(stored, tc.content) {
				t.Fatalf("isi file tersimpan tidak sama dengan unggahan")
			}
		})
	}
}

func TestUploadEvidenceValidRequestSavesReusablePath(t *testing.T) {
	dir := t.TempDir()
	e := echo.New()
	registerRoutesWithDir(e.Group("/api/v1"), dir)
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10, 'E', 'x', 'i', 'f', 0x00, 0x00}
	req := evidenceUploadRequest(t, "foto-bukti.jpeg", jpeg)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unggah JPEG .jpeg harus berhasil, status %d: %s", rec.Code, rec.Body.String())
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "/uploads/evidence/evidence_") {
		t.Fatalf("respons harus memuat URL bukti: %s", string(body))
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("harus ada tepat 1 file bukti tersimpan, dapat %d (err=%v)", len(entries), err)
	}
	if !strings.HasSuffix(entries[0].Name(), ".jpg") {
		t.Fatalf("ekstensi .jpeg harus dinormalkan menjadi .jpg, dapat %s", entries[0].Name())
	}
}
