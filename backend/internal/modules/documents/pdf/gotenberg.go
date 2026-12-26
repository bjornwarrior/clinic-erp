package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrUnavailable indicates the PDF sidecar cannot be reached or is busy.
	ErrUnavailable = errors.New("layanan pembuat PDF tidak tersedia")
	// ErrTimeout indicates the PDF render exceeded the configured deadline.
	ErrTimeout = errors.New("pembuatan PDF melebihi batas waktu")
	// ErrPayloadTooLarge indicates Gotenberg rejected the payload size.
	ErrPayloadTooLarge = errors.New("dokumen terlalu besar untuk dibuat PDF")
	// ErrBadGateway indicates an unexpected Gotenberg response or non-PDF body.
	ErrBadGateway = errors.New("respons layanan pembuat PDF tidak valid")
)

const (
	maxResponseBytes = 25 * 1024 * 1024
	defaultTimeout   = 30 * time.Second
)

// ConvertOptions controls the Gotenberg Chromium HTML-to-PDF conversion.
type ConvertOptions struct {
	// PaperSize is one of A4, A5 or 80mm. Unknown values fall back to A4.
	PaperSize string
	// Orientation is portrait (default) or landscape.
	Orientation string
	// Margins in millimetres.
	MarginTop    float64
	MarginRight  float64
	MarginBottom float64
	MarginLeft   float64
	// Landscape rotates the selected paper.
	Landscape bool
	// HeaderHTML and FooterHTML are optional Gotenberg header/footer templates.
	HeaderHTML []byte
	FooterHTML []byte
}

// Client talks to a Gotenberg instance over the isolated internal network.
type Client struct {
	baseURL string
	timeout time.Duration
	http    *http.Client
}

// NewClient returns a Gotenberg client. timeout is the configured render
// timeout; the actual HTTP deadline adds a 5 second grace period.
func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		timeout: timeout,
		http: &http.Client{
			Timeout: timeout + 5*time.Second,
		},
	}
}

func (c *Client) endpoint() string {
	return c.baseURL + "/forms/chromium/convert/html"
}

type paperDimensions struct {
	width  float64
	height float64
}

func resolvePaper(size string) paperDimensions {
	switch strings.ToUpper(strings.TrimSpace(size)) {
	case "A5":
		return paperDimensions{width: 5.83, height: 8.27}
	case "80MM":
		return paperDimensions{width: 3.15, height: 11.69}
	default:
		return paperDimensions{width: 8.27, height: 11.69}
	}
}

func clampMargin(mm float64) float64 {
	if mm < 0 {
		return 0
	}
	if mm > 50 {
		return 50
	}
	return mm
}

func inches(mm float64) string {
	return strconv.FormatFloat(clampMargin(mm)/25.4, 'f', 4, 64)
}

func writeHTMLFile(writer *multipart.Writer, filename string, content []byte) error {
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="files"; filename="%s"`, filename)},
		"Content-Type":        {"text/html; charset=utf-8"},
	})
	if err != nil {
		return err
	}
	_, err = part.Write(content)
	return err
}

func writeField(writer *multipart.Writer, key, value string) error {
	return writer.WriteField(key, value)
}

// ConvertHTML sends index.html (plus optional header/footer templates) to
// Gotenberg and returns validated PDF bytes. It never forwards caller headers,
// cookies, external URLs, downloadFrom, webhook or stage options.
func (c *Client) ConvertHTML(ctx context.Context, indexHTML []byte, opts ConvertOptions) ([]byte, error) {
	if c == nil || c.baseURL == "" {
		return nil, fmt.Errorf("%w: alamat layanan PDF belum dikonfigurasi", ErrUnavailable)
	}
	if len(indexHTML) == 0 {
		return nil, fmt.Errorf("%w: konten HTML kosong", ErrBadGateway)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writeHTMLFile(writer, "index.html", indexHTML); err != nil {
		return nil, fmt.Errorf("%w: siapkan berkas HTML: %v", ErrBadGateway, err)
	}
	if len(opts.HeaderHTML) > 0 {
		if err := writeHTMLFile(writer, "header.html", opts.HeaderHTML); err != nil {
			return nil, fmt.Errorf("%w: siapkan header HTML: %v", ErrBadGateway, err)
		}
	}
	if len(opts.FooterHTML) > 0 {
		if err := writeHTMLFile(writer, "footer.html", opts.FooterHTML); err != nil {
			return nil, fmt.Errorf("%w: siapkan footer HTML: %v", ErrBadGateway, err)
		}
	}

	dims := resolvePaper(opts.PaperSize)
	fields := [][2]string{
		{"paperWidth", strconv.FormatFloat(dims.width, 'f', 2, 64)},
		{"paperHeight", strconv.FormatFloat(dims.height, 'f', 2, 64)},
		{"marginTop", inches(opts.MarginTop)},
		{"marginRight", inches(opts.MarginRight)},
		{"marginBottom", inches(opts.MarginBottom)},
		{"marginLeft", inches(opts.MarginLeft)},
		{"printBackground", "true"},
	}
	if strings.EqualFold(strings.TrimSpace(opts.Orientation), "landscape") || opts.Landscape {
		fields = append(fields, [2]string{"landscape", "true"})
	}
	for _, field := range fields {
		if err := writeField(writer, field[0], field[1]); err != nil {
			return nil, fmt.Errorf("%w: siapkan parameter PDF: %v", ErrBadGateway, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("%w: tutup payload PDF: %v", ErrBadGateway, err)
	}

	deadline := c.timeout + 5*time.Second
	reqCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint(), &body)
	if err != nil {
		return nil, fmt.Errorf("%w: permintaan layanan PDF tidak valid", ErrBadGateway)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/pdf")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || isTimeoutError(err) {
			return nil, fmt.Errorf("%w", ErrTimeout)
		}
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// read and validate below
	case http.StatusRequestEntityTooLarge:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, ErrPayloadTooLarge
	case http.StatusGatewayTimeout, http.StatusRequestTimeout:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, ErrTimeout
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, ErrUnavailable
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%w: status %d", ErrBadGateway, resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, maxResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || isTimeoutError(err) {
			return nil, fmt.Errorf("%w", ErrTimeout)
		}
		return nil, fmt.Errorf("%w: baca respons PDF: %v", ErrBadGateway, err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("%w: ukuran PDF melebihi 25 MB", ErrBadGateway)
	}
	if len(data) < 5 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: respons bukan berkas PDF", ErrBadGateway)
	}
	return data, nil
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded")
}

// PageNumberFooterHTML returns a Gotenberg footer template with explicit font
// size, inline styles and the magic pageNumber/totalPages classes.
func PageNumberFooterHTML() []byte {
	return []byte(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><style>
.pdf-footer-root { width: 100%; box-sizing: border-box; padding: 0 12mm; font-family: "Liberation Sans", Arial, sans-serif; font-size: 8px; color: #64748b; }
.pdf-footer-page { text-align: right; letter-spacing: 0.02em; }
</style></head><body><div class="pdf-footer-root pdf-footer-page" style="width:100%;font-family:'Liberation Sans',Arial,sans-serif;font-size:8px;color:#64748b;text-align:right;">Halaman <span class="pageNumber"></span> dari <span class="totalPages"></span></div></body></html>`)
}
