package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	_ "image/jpeg" // register JPEG decoder
	"math"

	_ "golang.org/x/image/webp" // register WebP decoder
)

const (
	// MaxSignatureImageBytes is the maximum accepted raw signature image size.
	MaxSignatureImageBytes = 512 * 1024
	// MaxSignatureImageWidth is the maximum accepted signature image width.
	MaxSignatureImageWidth = 1600
	// MaxSignatureImageHeight is the maximum accepted signature image height.
	MaxSignatureImageHeight = 800
)

// NormalizedSignatureImage is a sanitized signature image re-encoded as a
// clean PNG with all original metadata stripped.
type NormalizedSignatureImage struct {
	PNG    []byte
	SHA256 string
	Width  int
	Height int
}

var (
	pngMagic  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	jpegMagic = []byte{0xFF, 0xD8, 0xFF}
)

func sniffSignatureFormat(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("%w: berkas gambar tanda tangan kosong", ErrInvalidInput)
	}
	if len(raw) > MaxSignatureImageBytes {
		return "", fmt.Errorf("%w: ukuran gambar tanda tangan melebihi batas 512 KB", ErrInvalidInput)
	}
	if bytes.HasPrefix(raw, pngMagic) {
		return "png", nil
	}
	if bytes.HasPrefix(raw, jpegMagic) {
		return "jpeg", nil
	}
	if len(raw) >= 12 && bytes.Equal(raw[0:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")) {
		return "webp", nil
	}
	return "", fmt.Errorf("%w: hanya gambar PNG, JPEG, atau WebP yang diizinkan", ErrInvalidInput)
}

func pixelIsVisible(r, g, b, a uint32) bool { return a>>8 > 16 }

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ValidateAndNormalizeSignatureImage validates raw uploaded signature bytes
// (magic bytes, dimensions, anti-blank), re-encodes them as a canonical PNG and
// returns the SHA-256 of the stored PNG bytes.
func ValidateAndNormalizeSignatureImage(raw []byte) (*NormalizedSignatureImage, error) {
	format, err := sniffSignatureFormat(raw)
	if err != nil {
		return nil, err
	}

	// DecodeConfig first to reject decompression bombs before allocating pixels.
	cfg, cfgFormat, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: gambar tanda tangan tidak dapat dibaca", ErrInvalidInput)
	}
	if cfgFormat != format {
		return nil, fmt.Errorf("%w: format gambar tidak sesuai dengan isi berkas", ErrInvalidInput)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxSignatureImageWidth || cfg.Height > MaxSignatureImageHeight {
		return nil, fmt.Errorf("%w: dimensi gambar harus antara 1x1 dan %dx%d piksel", ErrInvalidInput, MaxSignatureImageWidth, MaxSignatureImageHeight)
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: gambar tanda tangan rusak atau tidak didukung", ErrInvalidInput)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || width > MaxSignatureImageWidth || height > MaxSignatureImageHeight {
		return nil, fmt.Errorf("%w: dimensi gambar tidak valid", ErrInvalidInput)
	}
	total := width * height
	minInk := int(math.Ceil(float64(total) * 0.002))
	if minInk < 50 {
		minInk = 50
	}

	// Pass 1: check visible alpha coverage and build dominant color histogram.
	type colorBucket struct {
		count, r, g, b int64
	}
	var buckets [4096]colorBucket
	alphaVisible := 0
	transparentCount := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			a8 := int(a16 >> 8)
			if a8 < 250 {
				transparentCount++
			}
			if !pixelIsVisible(r16, g16, b16, a16) {
				continue
			}
			alphaVisible++
			// Premultiplied RGBA -> straight RGB for opaque pixels; for
			// semi-transparent pixels use the color channels as-is when opaque.
			r8, g8, b8 := int(r16>>8), int(g16>>8), int(b16>>8)
			if a16 > 0 && a16 < 0xffff {
				r8 = int(int64(r16) * 0xff / int64(a16))
				g8 = int(int64(g16) * 0xff / int64(a16))
				b8 = int(int64(b16) * 0xff / int64(a16))
				if r8 > 255 {
					r8 = 255
				}
				if g8 > 255 {
					g8 = 255
				}
				if b8 > 255 {
					b8 = 255
				}
			}
			idx := ((r8 >> 4) << 8) | ((g8 >> 4) << 4) | (b8 >> 4)
			buckets[idx].count++
			buckets[idx].r += int64(r8)
			buckets[idx].g += int64(g8)
			buckets[idx].b += int64(b8)
		}
	}
	if alphaVisible < minInk {
		return nil, fmt.Errorf("%w: gambar tanda tangan kosong atau terlalu transparan", ErrInvalidInput)
	}

	hasTransparentBackground := transparentCount*2 >= total
	inkPixels := 0
	if hasTransparentBackground {
		// Composite onto white and require dark/contrasting ink relative to white.
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := img.At(x, y)
				r16, g16, b16, a16 := c.RGBA()
				if !pixelIsVisible(r16, g16, b16, a16) {
					continue
				}
				// Convert premultiplied color over transparent black to RGBA on white.
				// r16 is already premultiplied by alpha.
				rOnWhite := (int(r16>>8)*255 + 255*(255-int(a16>>8))) / 255
				gOnWhite := (int(g16>>8)*255 + 255*(255-int(a16>>8))) / 255
				bOnWhite := (int(b16>>8)*255 + 255*(255-int(a16>>8))) / 255
				diff := absInt(rOnWhite-255) + absInt(gOnWhite-255) + absInt(bOnWhite-255)
				if diff > 90 {
					inkPixels++
					if inkPixels >= minInk {
						break
					}
				}
			}
			if inkPixels >= minInk {
				break
			}
		}
	} else {
		// Opaque image: find the dominant background color, then count pixels
		// that contrast with it (rejects blank white/black canvases).
		bestIdx := 0
		var best colorBucket
		for i := range buckets {
			if buckets[i].count > best.count {
				best = buckets[i]
				bestIdx = i
			}
		}
		_ = bestIdx
		bgR, bgG, bgB := 255, 255, 255
		if best.count > 0 {
			bgR = int(best.r / best.count)
			bgG = int(best.g / best.count)
			bgB = int(best.b / best.count)
		}
		for y := bounds.Min.Y; y < bounds.Max.Y && inkPixels < minInk; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := img.At(x, y)
				r16, g16, b16, a16 := c.RGBA()
				if !pixelIsVisible(r16, g16, b16, a16) {
					continue
				}
				r8, g8, b8 := int(r16>>8), int(g16>>8), int(b16>>8)
				diff := absInt(r8-bgR) + absInt(g8-bgG) + absInt(b8-bgB)
				if diff > 90 {
					inkPixels++
					if inkPixels >= minInk {
						break
					}
				}
			}
		}
	}
	if inkPixels < minInk {
		return nil, fmt.Errorf("%w: gambar tanda tangan kosong atau tidak memiliki cukup goresan", ErrInvalidInput)
	}

	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("tulis ulang gambar tanda tangan: %w", err)
	}
	cleanPNG := out.Bytes()
	sum := sha256.Sum256(cleanPNG)
	return &NormalizedSignatureImage{
		PNG:    cleanPNG,
		SHA256: hex.EncodeToString(sum[:]),
		Width:  width,
		Height: height,
	}, nil
}
