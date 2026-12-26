package handler_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func testSignaturePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 320, 120))
	for x := 30; x < 290; x++ {
		y := 60 + int(18*math.Sin(float64(x)/18))
		for dy := -3; dy <= 3; dy++ {
			img.Set(x, y+dy, color.RGBA{R: 15, G: 23, B: 42, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode signature PNG: %v", err)
	}
	return buf.Bytes()
}

func doMultipartSignature(
	t *testing.T,
	e *echo.Echo,
	snapshotID, token string,
	fields map[string]string,
	fileName string,
	fileBytes []byte,
) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("tulis field multipart %s: %v", key, err)
		}
	}
	if fileName != "" {
		part, err := writer.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("buat part file: %v", err)
		}
		if _, err := part.Write(fileBytes); err != nil {
			t.Fatalf("tulis part file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("tutup multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/snapshots/"+snapshotID+"/signatures", &body)
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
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
