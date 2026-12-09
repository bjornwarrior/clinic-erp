package handler

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// UploadClockPhoto stores a multipart photo under uploads/attendance/YYYY-MM/
// and returns its public URL. Only images are accepted (max 5MB).
func (h *Handler) UploadClockPhoto(c echo.Context) error {
	file, err := c.FormFile("file")
	if err != nil {
		// Accept "photo" as an alias so camera captures and older clients both work.
		file, err = c.FormFile("photo")
	}
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "File foto wajib diunggah (field: file atau photo)", "INVALID_FILE")
	}
	if file.Size > 5*1024*1024 {
		return response.Error(c, http.StatusBadRequest, "Ukuran foto maksimal 5MB", "FILE_TOO_LARGE")
	}
	src, err := file.Open()
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Gagal membaca file foto", "INVALID_FILE")
	}
	defer src.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	head = head[:n]
	contentType := http.DetectContentType(head)
	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	default:
		lower := strings.ToLower(filepath.Ext(file.Filename))
		switch lower {
		case ".jpg", ".jpeg":
			ext, contentType = ".jpg", "image/jpeg"
		case ".png":
			ext, contentType = ".png", "image/png"
		case ".webp":
			ext, contentType = ".webp", "image/webp"
		}
	}
	if ext == "" {
		return response.Error(c, http.StatusBadRequest, "Format foto harus JPG, PNG, atau WEBP", "INVALID_FILE_TYPE")
	}
	if _, err := src.Seek(0, 0); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal memproses file foto", "FILE_READ_ERROR")
	}

	period := time.Now().In(jakartaLocation()).Format("2006-01")
	dir := filepath.Join("uploads", "attendance", period)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyiapkan folder upload", "UPLOAD_DIR_ERROR")
	}
	name := fmt.Sprintf("clock_%d%s", time.Now().UnixNano(), ext)
	dst, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	url := fmt.Sprintf("/uploads/attendance/%s/%s", period, name)
	return response.JSON(c, http.StatusOK, "Foto presensi berhasil diunggah", map[string]any{"url": url})
}

// UploadLeaveAttachment stores a supporting document (PDF/image) for leave requests.
func (h *Handler) UploadLeaveAttachment(c echo.Context) error {
	file, err := c.FormFile("file")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "File lampiran wajib diunggah (field: file)", "INVALID_FILE")
	}
	if file.Size > 8*1024*1024 {
		return response.Error(c, http.StatusBadRequest, "Ukuran lampiran maksimal 8MB", "FILE_TOO_LARGE")
	}
	src, err := file.Open()
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Gagal membaca file lampiran", "INVALID_FILE")
	}
	defer src.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	head = head[:n]
	contentType := http.DetectContentType(head)
	ext := ""
	switch contentType {
	case "application/pdf":
		ext = ".pdf"
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		lower := strings.ToLower(filepath.Ext(file.Filename))
		switch lower {
		case ".pdf":
			ext = ".pdf"
		case ".jpg", ".jpeg":
			ext = ".jpg"
		case ".png":
			ext = ".png"
		}
	}
	if ext == "" {
		return response.Error(c, http.StatusBadRequest, "Lampiran harus berupa PDF, JPG, atau PNG", "INVALID_FILE_TYPE")
	}
	if _, err := src.Seek(0, 0); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal memproses file lampiran", "FILE_READ_ERROR")
	}
	period := time.Now().In(jakartaLocation()).Format("2006-01")
	dir := filepath.Join("uploads", "attendance", period)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyiapkan folder upload", "UPLOAD_DIR_ERROR")
	}
	name := fmt.Sprintf("leave_%d%s", time.Now().UnixNano(), ext)
	dst, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file lampiran", "UPLOAD_SAVE_ERROR")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file lampiran", "UPLOAD_SAVE_ERROR")
	}
	url := fmt.Sprintf("/uploads/attendance/%s/%s", period, name)
	return response.JSON(c, http.StatusOK, "Lampiran pengajuan berhasil diunggah", map[string]any{"url": url})
}
