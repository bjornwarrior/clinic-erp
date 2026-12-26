package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
)

func signatureRGBA(width, height int, transparent bool, drawInk bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if !transparent {
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				img.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	if drawInk {
		for x := 10; x < width-10; x++ {
			y := height/2 + int(float64(height)/8*math.Sin(float64(x)/14))
			for dy := -2; dy <= 2; dy++ {
				if y+dy >= 0 && y+dy < height {
					img.Set(x, y+dy, color.RGBA{R: 10, G: 20, B: 35, A: 255})
				}
			}
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func assertNormalizedPNG(t *testing.T, out *NormalizedSignatureImage, wantWidth, wantHeight int) {
	t.Helper()
	if out == nil {
		t.Fatal("hasil normalisasi nil")
	}
	if !bytes.HasPrefix(out.PNG, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		t.Fatal("hasil harus PNG kanonik")
	}
	sum := sha256.Sum256(out.PNG)
	if out.SHA256 != hex.EncodeToString(sum[:]) || len(out.SHA256) != 64 {
		t.Fatalf("sha256 tidak cocok: got=%s want=%x", out.SHA256, sum)
	}
	if out.Width != wantWidth || out.Height != wantHeight {
		t.Fatalf("dimensi = %dx%d, ingin %dx%d", out.Width, out.Height, wantWidth, wantHeight)
	}
	if _, err := png.Decode(bytes.NewReader(out.PNG)); err != nil {
		t.Fatalf("PNG hasil tidak dapat didekode: %v", err)
	}
}

func TestValidateSignatureImagePNGCanonicalAndSHA(t *testing.T) {
	raw := encodePNG(t, signatureRGBA(320, 120, true, true))
	out, err := ValidateAndNormalizeSignatureImage(raw)
	if err != nil {
		t.Fatalf("PNG valid ditolak: %v", err)
	}
	assertNormalizedPNG(t, out, 320, 120)
}

func TestValidateSignatureImageJPEGStripsEXIF(t *testing.T) {
	raw := encodeJPEG(t, signatureRGBA(320, 120, false, true))
	// Inject a fake EXIF APP1 segment right after SOI to prove metadata is dropped.
	exifPayload := append([]byte("Exif\x00\x00"), []byte("FAKEEXIFPAYLOAD")...)
	app1Len := len(exifPayload) + 2
	withExif := append([]byte{}, raw[:2]...)
	withExif = append(withExif, 0xFF, 0xE1, byte(app1Len>>8), byte(app1Len))
	withExif = append(withExif, exifPayload...)
	withExif = append(withExif, raw[2:]...)
	out, err := ValidateAndNormalizeSignatureImage(withExif)
	if err != nil {
		t.Fatalf("JPEG valid ditolak: %v", err)
	}
	assertNormalizedPNG(t, out, 320, 120)
	if bytes.Contains(out.PNG, []byte("FAKEEXIF")) || bytes.Contains(out.PNG, []byte("Exif")) {
		t.Fatal("metadata EXIF masih terbawa pada PNG hasil")
	}
}

func TestValidateSignatureImageWebP(t *testing.T) {
	const webpB64 = "UklGRogBAABXRUJQVlA4THsBAAAvP8EdAA/wiv8v/P/jf/7jAbBb24pbYWXgkxIohdJwaZRCCf7MgHzewN2XFBApov+M3LaN5LltHiJTdP4QvkeOpoTZlZdzqGK6tJwhbZSHdFmNpEg5pbSYXY5IWr7QHVH7S12+U6qOVot5KAyhdntoW8tZQifRo4a2+qBS2El05hAUF5+8/KmMaL428uJq2f5EibWPYhOxqwYUNU0Uq03YVSYRa5usNmNXnkSs3e3YO2bEWYTaYMd+YM7LLCItjf1hTtPzp5HoYh/nt1DnyKw9itVyF4qaDMZqsYtFvXJdE3cx5Sjc2yt2JSvit+lC77CjZNFIVkNa49qcD3bhDzYifrbAIm28AE6ny4pY26dOpwtErG1a6AKR0dqx+10k4sHq4nUpkoBW4SwYvOtcULSTdmTWhoNGOUropH1U1oZBI3o4G9Chy0HaruJtb842KDRlFqF2d7QPJUeUne23YC7OBh75J4D2hz77PURcVZ/8bljbP/ph/V35cjgCAA=="
	raw, err := base64.StdEncoding.DecodeString(webpB64)
	if err != nil {
		t.Fatalf("decode fixture webp: %v", err)
	}
	out, err := ValidateAndNormalizeSignatureImage(raw)
	if err != nil {
		t.Fatalf("WebP valid ditolak: %v", err)
	}
	assertNormalizedPNG(t, out, 320, 120)
}

func TestValidateSignatureImageRejections(t *testing.T) {
	validPNG := encodePNG(t, signatureRGBA(300, 100, true, true))
	blankTransparent := encodePNG(t, signatureRGBA(300, 100, true, false))
	blankWhite := encodePNG(t, signatureRGBA(300, 100, false, false))
	oversize := make([]byte, MaxSignatureImageBytes+1)
	copy(oversize, validPNG)
	tooWide := encodePNG(t, signatureRGBA(1601, 10, false, true))
	tooHigh := encodePNG(t, signatureRGBA(10, 801, false, true))

	cases := []struct {
		name string
		data []byte
	}{
		{"empty", []byte{}},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`)},
		{"xml_svg", []byte(`<?xml version="1.0"?><svg></svg>`)},
		{"html_spoof", []byte(`<html><body><img src=x onerror=alert(1)></body></html>`)},
		{"gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")},
		{"pdf", []byte("%PDF-1.4\n1 0 obj\n")},
		{"png_magic_spoof", append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("not a real png")...)},
		{"jpeg_magic_spoof", append([]byte{0xFF, 0xD8, 0xFF}, []byte("plain text")...)},
		{"webp_magic_spoof", append([]byte("RIFF\x10\x00\x00\x00WEBP"), []byte("bad")...)},
		{"over_512kb", oversize},
		{"too_wide", tooWide},
		{"too_high", tooHigh},
		{"blank_transparent", blankTransparent},
		{"blank_white", blankWhite},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateAndNormalizeSignatureImage(tc.data); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("harus ErrInvalidInput, dapat %v", err)
			}
		})
	}
	// A valid tiny transparent canvas with a few ink pixels below the minimum
	// threshold must also be rejected as blank.
	almostBlank := image.NewRGBA(image.Rect(0, 0, 400, 200))
	almostBlank.Set(10, 10, color.RGBA{R: 0, G: 0, B: 0, A: 255})
	if _, err := ValidateAndNormalizeSignatureImage(encodePNG(t, almostBlank)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("kanvas hampir kosong harus ditolak, dapat %v", err)
	}
	// Ensure the baseline fixture passes so rejections are meaningful.
	if _, err := ValidateAndNormalizeSignatureImage(validPNG); err != nil {
		t.Fatalf("fixture valid harus lolos: %v", err)
	}
	if !strings.HasPrefix(hex.EncodeToString(validPNG[:4]), "89504e47") {
		t.Fatal("fixture PNG tidak valid")
	}
}
