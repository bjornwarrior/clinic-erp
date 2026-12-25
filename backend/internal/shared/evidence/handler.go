package evidence

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

const maxEvidenceFileSize = 5 * 1024 * 1024

type uploadHandler struct {
	uploadDir string
}

// RegisterRoutes mounts authenticated evidence image upload under /api/v1/uploads/evidence.
func RegisterRoutes(v1 *echo.Group, mw *iam.Middleware) {
	registerRoutesWithDir(v1.Group("", mw.Authenticate), filepath.Join("uploads", "evidence"))
}

func registerRoutesWithDir(g *echo.Group, dir string) {
	h := &uploadHandler{uploadDir: dir}
	g.POST("/uploads/evidence", h.UploadEvidence)
}

func (h *uploadHandler) UploadEvidence(c echo.Context) error {
	file, err := c.FormFile("file")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "File foto bukti wajib diunggah (field: file)", "INVALID_FILE")
	}
	if file.Size > maxEvidenceFileSize {
		return response.Error(c, http.StatusBadRequest, "Ukuran foto maksimal 5MB", "FILE_TOO_LARGE")
	}
	if file.Size <= 0 {
		return response.Error(c, http.StatusBadRequest, "File foto kosong", "INVALID_FILE")
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	var expectedType string
	switch ext {
	case ".jpg", ".jpeg":
		expectedType = "image/jpeg"
	case ".png":
		expectedType = "image/png"
	case ".webp":
		expectedType = "image/webp"
	default:
		return response.Error(c, http.StatusBadRequest, "Format foto harus JPG, PNG, atau WEBP", "INVALID_FILE_TYPE")
	}
	src, err := file.Open()
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Gagal membaca file foto", "INVALID_FILE")
	}
	defer src.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	head = head[:n]
	actualType := http.DetectContentType(head)
	if actualType != expectedType {
		return response.Error(c, http.StatusBadRequest, "Isi file tidak sesuai dengan format foto JPG, PNG, atau WEBP", "INVALID_FILE_TYPE")
	}
	if _, err := src.Seek(0, 0); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal memproses file foto", "FILE_READ_ERROR")
	}
	if err := os.MkdirAll(h.uploadDir, 0o755); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyiapkan folder upload", "UPLOAD_DIR_ERROR")
	}
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal membuat nama file foto", "UPLOAD_SAVE_ERROR")
	}
	canonicalExt := ext
	if ext == ".jpeg" {
		canonicalExt = ".jpg"
	}
	name := fmt.Sprintf("evidence_%s%s", hex.EncodeToString(randomBytes), canonicalExt)
	dstPath := filepath.Join(h.uploadDir, name)
	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		_ = os.Remove(dstPath)
		return response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	baseName := "evidence"
	return response.JSON(c, http.StatusOK, "Foto bukti berhasil diunggah", map[string]any{
		"url": "/uploads/" + baseName + "/" + name,
	})
}
