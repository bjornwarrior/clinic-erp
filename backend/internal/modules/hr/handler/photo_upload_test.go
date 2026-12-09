package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func newPhotoContext(t *testing.T, fieldName, filename string, data []byte, photoType string) echo.Context {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if photoType != "" {
		if err := writer.WriteField("photo_type", photoType); err != nil {
			t.Fatalf("write photo_type: %v", err)
		}
	}
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/hr/uploads/photo", body)
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	rec := httptest.NewRecorder()
	return echo.New().NewContext(req, rec)
}

// pngHeader is enough for http.DetectContentType to classify the upload as PNG.
var pngHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}

func TestSaveUploadedHRPhoto_Success(t *testing.T) {
	t.Chdir(t.TempDir())

	c := newPhotoContext(t, "file", "avatar.png", pngHeader, "avatar")
	photoType, url, err := saveUploadedHRPhoto(c)
	if err != nil {
		t.Fatalf("saveUploadedHRPhoto: %v", err)
	}
	if photoType != "avatar" {
		t.Fatalf("expected avatar photo type, got %s", photoType)
	}
	if !strings.HasPrefix(url, "/uploads/hr/photos/") || !strings.HasSuffix(url, ".png") {
		t.Fatalf("unexpected url: %s", url)
	}
	diskPath := filepath.Join(".", strings.TrimPrefix(url, "/"))
	if _, statErr := os.Stat(diskPath); statErr != nil {
		t.Fatalf("uploaded file not written to %s: %v", diskPath, statErr)
	}
}

func TestSaveUploadedHRPhoto_FormalAndValidation(t *testing.T) {
	t.Chdir(t.TempDir())

	c := newPhotoContext(t, "file", "formal.png", pngHeader, "formal")
	photoType, url, err := saveUploadedHRPhoto(c)
	if err != nil {
		t.Fatalf("saveUploadedHRPhoto formal: %v", err)
	}
	if photoType != "formal" || !strings.HasPrefix(url, "/uploads/hr/photos/formal_") {
		t.Fatalf("unexpected formal upload: type=%s url=%s", photoType, url)
	}

	invalidType := newPhotoContext(t, "file", "avatar.png", pngHeader, "wallpaper")
	if _, _, err := saveUploadedHRPhoto(invalidType); err == nil {
		t.Fatal("expected invalid photo_type to be rejected")
	}

	missingFile := newPhotoContext(t, "photo", "avatar.png", pngHeader, "avatar")
	if _, _, err := saveUploadedHRPhoto(missingFile); err == nil {
		t.Fatal("expected missing file field to be rejected")
	}

	notImage := newPhotoContext(t, "file", "notes.txt", []byte("this is not an image"), "avatar")
	if _, _, err := saveUploadedHRPhoto(notImage); err == nil {
		t.Fatal("expected non-image upload to be rejected")
	}
}
