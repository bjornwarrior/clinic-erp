package service

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	documentspdf "github.com/username/project-erp/backend/internal/modules/documents/pdf"
	sharedstorage "github.com/username/project-erp/backend/internal/shared/storage"
)

func tinyPNGForServiceTest(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for x := 2; x < 10; x++ {
		img.Set(x, 4, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return buf.Bytes()
}

func TestLoadPhotoDataURIValidation(t *testing.T) {
	root := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("eval symlink root: %v", err)
	}
	s := &Service{uploadsRoot: realRoot}
	write := func(rel string, data []byte) string {
		full := filepath.Join(realRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
		return "/uploads/" + rel
	}
	pngBytes := tinyPNGForServiceTest(t)
	jpegBytes := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("jpeg-body")...)
	webpBytes := append([]byte("RIFF\x00\x00\x00\x00WEBP"), []byte("vp8 ")...)

	cases := []struct {
		name   string
		ref    string
		prefix string
	}{
		{"png valid", write("hr/photos/a.png", pngBytes), "data:image/png;base64,"},
		{"jpeg valid", write("hr/photos/b.jpg", jpegBytes), "data:image/jpeg;base64,"},
		{"webp valid", write("hr/photos/c.webp", webpBytes), "data:image/webp;base64,"},
	}
	for _, tc := range cases {
		got := s.loadPhotoDataURI(tc.ref)
		if !strings.HasPrefix(got, tc.prefix) {
			t.Fatalf("%s: hasil %q tidak diawali %q", tc.name, got, tc.prefix)
		}
	}

	// Berbagai referensi berbahaya harus ditolak.
	secret := write("../secret.png", pngBytes)
	_ = secret
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsideFile, pngBytes, 0o644); err != nil {
		t.Fatalf("tulis file luar: %v", err)
	}
	linkPath := filepath.Join(realRoot, "hr", "photos", "link.png")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatalf("buat symlink file: %v", err)
	}
	linkDir := filepath.Join(realRoot, "hr", "linked")
	if err := os.Symlink(outsideDir, linkDir); err != nil {
		t.Fatalf("buat symlink dir: %v", err)
	}
	invalidMagic := write("hr/photos/fake.png", []byte("bukan-gambar"))
	invalidRefs := []string{
		"",
		"https://evil.test/a.png",
		"http://evil.test/a.png",
		"/uploads/../secret.png",
		"/uploads/hr/photos/../../secret.png",
		"/uploads/%2e%2e/secret.png",
		"/uploads/hr/photos\\..\\secret.png",
		"/uploads/hr/photos/a.png?x=1",
		"/uploads/hr/photos/a.png#frag",
		"/uploads/hr/photos/link.png",
		"/uploads/hr/linked/secret.png",
		"/uploads/" + invalidMagic[len("/uploads/"):],
		"/uploads/hr/photos/missing.png",
	}
	for _, ref := range invalidRefs {
		if got := s.loadPhotoDataURI(ref); got != "" {
			t.Fatalf("ref berbahaya %q seharusnya ditolak, dapat %d byte data URI", ref, len(got))
		}
	}

	// Path tanpa prefix /uploads juga ditolak.
	if got := s.loadPhotoDataURI("hr/photos/a.png"); got != "" {
		t.Fatal("ref relatif tanpa /uploads harus ditolak")
	}

	// Service tanpa uploadsRoot memakai default "uploads" (missing -> aman "").
	empty := &Service{}
	if got := empty.loadPhotoDataURI("/uploads/does/not/exist.png"); got != "" {
		t.Fatal("root default tidak ada harus mengembalikan string kosong")
	}
}

func TestLoadSignatureImageValidation(t *testing.T) {
	ctx := context.Background()
	store, err := sharedstorage.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("buat storage lokal: %v", err)
	}
	s := &Service{store: store}
	pngBytes := tinyPNGForServiceTest(t)
	if err := store.Put(ctx, "signatures/2026/12/valid.png", pngBytes, "image/png"); err != nil {
		t.Fatalf("simpan PNG valid: %v", err)
	}
	data, ok := s.loadSignatureImage(ctx, "signatures/2026/12/valid.png")
	if !ok || !bytes.Equal(data, pngBytes) {
		t.Fatal("gambar tanda tangan PNG valid seharusnya dimuat")
	}
	if _, ok := s.loadSignatureImage(ctx, "signatures/2026/12/missing.png"); ok {
		t.Fatal("key tidak ditemukan harus false")
	}
	if err := store.Put(ctx, "signatures/2026/12/fake.png", []byte("bukan png"), "image/png"); err != nil {
		t.Fatalf("simpan file palsu: %v", err)
	}
	if _, ok := s.loadSignatureImage(ctx, "signatures/2026/12/fake.png"); ok {
		t.Fatal("file non-PNG harus ditolak")
	}
	if _, ok := s.loadSignatureImage(ctx, ""); ok {
		t.Fatal("key kosong harus false")
	}
	if _, ok := s.loadSignatureImage(ctx, "../outside.png"); ok {
		t.Fatal("key traversal harus false")
	}
	noStore := &Service{}
	if _, ok := noStore.loadSignatureImage(ctx, "signatures/2026/12/valid.png"); ok {
		t.Fatal("service tanpa store harus false")
	}
}

func TestUnescapeRenderedText(t *testing.T) {
	got := unescapeRenderedText("&lt;b&gt; &quot;x&quot; &#39;y&#39; &amp;")
	if got != `<b> "x" 'y' &amp;` {
		t.Fatalf("unescapeRenderedText = %q", got)
	}
}

func TestMapPDFConversionError(t *testing.T) {
	cases := []struct {
		in   error
		want error
	}{
		{documentspdf.ErrTimeout, ErrPDFTimeout},
		{documentspdf.ErrPayloadTooLarge, ErrPDFPayloadTooLarge},
		{documentspdf.ErrUnavailable, ErrPDFUnavailable},
		{documentspdf.ErrBadGateway, ErrPDFBadGateway},
	}
	for _, tc := range cases {
		if got := mapPDFConversionError(tc.in); got != tc.want {
			t.Fatalf("mapPDFConversionError(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
