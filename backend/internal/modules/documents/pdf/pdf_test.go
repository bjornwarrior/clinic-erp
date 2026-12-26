package pdf

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for x := 2; x < 10; x++ {
		img.Set(x, 4, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func pngDataURI(t *testing.T) string {
	t.Helper()
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG(t))
}

var all22DocTypes = []struct {
	Code string
	Name string
}{
	{"ITEM_REQUEST", "Permintaan Barang Cabang"},
	{"STOCK_TRANSFER", "Surat Transfer / Item Transit"},
	{"PURCHASE_REQUEST", "Permintaan Pembelian (PR)"},
	{"PURCHASE_ORDER", "Pesanan Pembelian (PO)"},
	{"GOODS_RECEIPT", "Bukti Penerimaan Barang (GRN)"},
	{"VENDOR_BILL_GOODS", "Faktur Pemasok (Barang)"},
	{"VENDOR_BILL_FREIGHT", "Faktur Jasa Ekspedisi"},
	{"VENDOR_BILL_PAYMENT", "Bukti Pembayaran Faktur (BP)"},
	{"DEBIT_NOTE", "Nota Debit / Retur Pembelian"},
	{"DELIVERY_SHIPMENT", "Surat Jalan Pengiriman"},
	{"STOCK_WRITE_OFF", "Berita Acara Pemusnahan Stok"},
	{"JOURNAL_ENTRY", "Bukti Jurnal Umum (JE)"},
	{"CATALOG_SKU_SHEET", "Lembar Detail SKU, Bahan Pakai & Harga"},
	{"CATALOG_PRICE_LIST", "Daftar Harga & Ringkasan Katalog SKU"},
	{"LEAVE_REQUEST", "Formulir Pengajuan Cuti & Izin"},
	{"ATTENDANCE_PERMIT", "Formulir Izin Terlambat & Pulang Cepat"},
	{"EMPLOYEE_PROFILE", "Profil & Biodata Karyawan"},
	{"EMPLOYEE_APPRAISAL", "Formulir Evaluasi Kinerja (Appraisal)"},
	{"DISCIPLINARY_LETTER", "Surat Disipliner / Peringatan"},
	{"OFFBOARDING_CLEARANCE", "Berita Acara Exit Clearance & Serah Terima"},
	{"TERMINATION_LETTER", "Surat Pemutusan Hubungan Kerja / Resign"},
	{"EXPERIENCE_CERTIFICATE", "Surat Keterangan Kerja / Paklaring"},
}

func sampleRenderInput(t *testing.T, docTypeCode, docTypeName string) RenderInput {
	t.Helper()
	pngURI := pngDataURI(t)
	verifyURL := "https://erp.example.test/verify/doc/" + strings.Repeat("A", 43)
	return RenderInput{
		DocumentType: DocumentTypeInfo{
			Code: docTypeCode, Name: docTypeName,
			DefaultRenderMode: "SNAPSHOT", IsPublicVerifiable: true,
		},
		Template: TemplateInfo{
			Title:         docTypeName,
			Subtitle:      "Subjudul Pengujian",
			HeaderText:    "Dokumen resmi internal.",
			BodyIntroText: "Pembuka dokumen.",
			IsNeedConsent: true,
			ConsentTitle:  "Persetujuan_Pihak",
			ConsentText:   "Pihak menyetujui isi dokumen.",
			FooterText:    "Dokumen ini sah dan tercatat.",
			EndNoteText:   "Akhir dokumen.",
			IsNeedSign:    true,
			LayoutConfig: json.RawMessage(`{
				"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},
				"show_logo":true,"show_company_header":true,"show_qr_verification":true,
				"show_copy_watermark":true,"show_page_number":true,"show_printed_meta":true
			}`),
			ColumnsConfig: json.RawMessage(`[{"key":"item_name","label":"Nama_Item"},{"key":"qty","label":"Jumlah","align":"right"},{"key":"price","label":"Harga","align":"right"}]`),
			Signatories: []SignatoryInfo{
				{SlotKey: "pembuat", Label: "Penanda_Tangan", RoleHint: "Kepala_Bagian", SortOrder: 1, SignerName: "Budi Santoso"},
				{SlotKey: "pemeriksa", Label: "Pemeriksa", RoleHint: "Supervisor", SortOrder: 2, SignerName: "Sari Dewi"},
			},
		},
		Data: DataInfo{
			DocumentNumber: "DOK-2026-0001",
			DocumentDate:   time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC),
			StatusLabel:    "Aktif",
			Company: PartyInfo{
				Name: "PT Klinik Estetika Nusantara", LegalName: "PT Klinik Estetika Nusantara",
				Address: "Jl. Kecantikan No. 1, Jakarta", Phone: "021-5550100", Email: "info@klinik.test",
			},
			Outlet: PartyInfo{Name: "Cabang Kemang", Address: "Jl. Kemang Raya No. 8"},
			MetaFields: []LabelValueInfo{
				{Label: "tanggal_efektif", Value: "25 Des 2026"},
				{Label: "Catatan", Value: "Tidak ada catatan khusus"},
			},
			Sections: []SectionInfo{
				{
					Key: "ringkasan", Title: "Ringkasan_Dokumen", Layout: "fields",
					Fields: []LabelValueInfo{{Label: "nomor_registrasi", Value: "REG-001"}},
					Text:   "Narasi dokumen yang cukup panjang untuk memastikan tata letak paragraf tercetak rapi pada PDF.",
				},
				{
					Key: "rincian", Title: "Rincian_Barang", Layout: "table",
					Columns: []ColumnInfo{
						{Key: "item_name", Label: "Nama_Item"},
						{Key: "qty", Label: "Jumlah", Align: "right"},
						{Key: "price", Label: "Harga", Align: "right"},
					},
					Rows: []map[string]any{
						{"item_name": "Layanan Perawatan", "qty": int64(3), "price": "Rp 10.000.000"},
						{"item_name": "Produk Skincare", "qty": 10000000, "price": "Rp 2.500.000"},
					},
				},
			},
			Columns: []ColumnInfo{
				{Key: "item_name", Label: "Nama_Item"},
				{Key: "qty", Label: "Jumlah", Align: "right"},
				{Key: "price", Label: "Harga", Align: "right"},
			},
			Rows: []map[string]any{
				{"item_name": "Layanan Perawatan", "qty": int64(3), "price": "Rp 10.000.000"},
				{"item_name": "Produk Skincare", "qty": 10000000, "price": "Rp 2.500.000"},
			},
			Totals: []LabelValueInfo{{Label: "Grand Total", Value: "Rp 10.000.000"}},
			Notes:  "Catatan tambahan dokumen.",
		},
		VerificationURL: verifyURL,
		Signatures: []SignatureInfo{
			{SlotKey: "pembuat", SignerName: "Budi Santoso", SignerRole: "Kepala Bagian", SignatureStatus: "SIGNED", CaptureMethod: "DRAW", HasImage: true},
		},
		SignatureImages: map[string]string{"pembuat": pngURI},
		Watermarks:      Watermarks{Salinan: true},
		GeneratedAt:     time.Date(2026, 12, 26, 10, 30, 0, 0, time.UTC),
	}
}

func visibleText(raw string) string {
	styleRe := regexp.MustCompile(`(?s)<style>.*?</style>`)
	raw = styleRe.ReplaceAllString(raw, " ")
	tagRe := regexp.MustCompile(`(?s)<[^>]+>`)
	raw = tagRe.ReplaceAllString(raw, " ")
	raw = strings.ReplaceAll(raw, "&lt;", "<")
	raw = strings.ReplaceAll(raw, "&gt;", ">")
	raw = strings.ReplaceAll(raw, "&quot;", `"`)
	raw = strings.ReplaceAll(raw, "&#39;", "'")
	raw = strings.ReplaceAll(raw, "&amp;", "&")
	return raw
}

func TestRenderHTMLSmokeAll22Types(t *testing.T) {
	if len(all22DocTypes) != 22 {
		t.Fatalf("expected 22 document types, got %d", len(all22DocTypes))
	}
	uuidRe := regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	tagRe := regexp.MustCompile(`(?is)<[a-z][^>]*>`)
	imgRe := regexp.MustCompile(`(?is)<img\b[^>]*>`)
	for _, dt := range all22DocTypes {
		t.Run(dt.Code, func(t *testing.T) {
			in := sampleRenderInput(t, dt.Code, dt.Name)
			out, err := RenderHTML(in)
			if err != nil {
				t.Fatalf("RenderHTML %s: %v", dt.Code, err)
			}
			htmlStr := string(out)
			lower := strings.ToLower(htmlStr)
			if !strings.HasPrefix(htmlStr, "<!DOCTYPE html>") {
				t.Fatalf("%s: output bukan HTML dokumen", dt.Code)
			}
			if !strings.Contains(visibleText(htmlStr), dt.Name) || !strings.Contains(htmlStr, "DOK-2026-0001") {
				t.Fatalf("%s: nama jenis/nomor dokumen hilang", dt.Code)
			}
			for _, banned := range []string{"<script", "<iframe", "javascript:", "onerror=", "onclick=", "onload=", "{{", "}}"} {
				if strings.Contains(lower, banned) {
					t.Fatalf("%s: HTML memuat elemen/placeholder terlarang %q", dt.Code, banned)
				}
			}
			// Remove the verification URL that is legitimately printed as plain
			// text, then ensure no external or file URL remains anywhere.
			stripped := strings.ReplaceAll(htmlStr, in.VerificationURL, "")
			for _, external := range []string{"http://", "https://", "file://", "//evil", "src=\"//", "href=\"//"} {
				if strings.Contains(strings.ToLower(stripped), strings.ToLower(external)) {
					t.Fatalf("%s: masih ada referensi aset eksternal %q", dt.Code, external)
				}
			}
			for _, tag := range tagRe.FindAllString(htmlStr, -1) {
				lowerTag := strings.ToLower(tag)
				for _, attr := range []string{" onerror", " onclick", " onload", " srcdoc", " xlink:href"} {
					if strings.Contains(lowerTag, attr) {
						t.Fatalf("%s: atribut event handler terlarang pada tag %q", dt.Code, tag)
					}
				}
			}
			for _, imgTag := range imgRe.FindAllString(htmlStr, -1) {
				if !strings.Contains(imgTag, `src="data:image/`) {
					t.Fatalf("%s: gambar tidak memakai data URI internal: %q", dt.Code, imgTag)
				}
			}
			if uuidRe.MatchString(htmlStr) {
				t.Fatalf("%s: HTML memuat UUID mentah", dt.Code)
			}
			// No database-style underscores in the rendered HTML or visible text.
			if strings.Contains(htmlStr, "_") {
				t.Fatalf("%s: HTML memuat karakter underscore", dt.Code)
			}
			text := visibleText(htmlStr)
			if strings.Contains(text, "_") {
				t.Fatalf("%s: teks tampak memuat underscore", dt.Code)
			}
			if uuidRe.MatchString(text) {
				t.Fatalf("%s: teks tampak memuat UUID mentah", dt.Code)
			}
			for _, rawJSON := range []string{`{"`, `snapshot_id`, `slot_key`, `content_sha256`, `rendered_data`} {
				if strings.Contains(text, rawJSON) || strings.Contains(htmlStr, rawJSON) {
					t.Fatalf("%s: HTML memuat dump/field JSON mentah %q", dt.Code, rawJSON)
				}
			}
			// Table, rows, Rupiah and layout essentials.
			for _, want := range []string{
				`<table class="pdf-table">`, `<thead>`, `break-inside: avoid`,
				`Layanan Perawatan`, `Rp 10.000.000`, `10.000.000`, `Grand Total`,
				`Ditandatangani`, `Pindai untuk verifikasi`, `SALINAN`,
			} {
				if !strings.Contains(htmlStr, want) {
					t.Fatalf("%s: output PDF tidak memuat %q", dt.Code, want)
				}
			}
			if dw := visibleText(htmlStr); !strings.Contains(dw, "Nama Item") || !strings.Contains(dw, "Grand Total") {
				t.Fatalf("%s: label tabel tidak human-readable", dt.Code)
			}
		})
	}
}

func TestRenderHTMLWatermarks(t *testing.T) {
	base := func(marks Watermarks) string {
		in := sampleRenderInput(t, "PURCHASE_ORDER", "Pesanan Pembelian (PO)")
		in.Watermarks = marks
		in.VerificationURL = ""
		out, err := RenderHTML(in)
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		return string(out)
	}
	if out := base(Watermarks{}); strings.Contains(out, "SALINAN") || strings.Contains(out, "DIBATALKAN") || strings.Contains(out, "DIGANTIKAN") {
		t.Fatal("tanpa watermark tidak boleh ada teks SALINAN/DIBATALKAN/DIGANTIKAN")
	}
	out := base(Watermarks{Salinan: true})
	if !strings.Contains(out, ">SALINAN</div>") || !strings.Contains(out, "watermark-copy") {
		t.Fatalf("watermark SALINAN tidak dirender: %s", truncateForTest(out))
	}
	out = base(Watermarks{Dibatalkan: true})
	if !strings.Contains(out, ">DIBATALKAN</div>") || !strings.Contains(out, "watermark-danger") {
		t.Fatalf("watermark DIBATALKAN tidak dirender")
	}
	if strings.Contains(out, "SALINAN") {
		t.Fatal("DIBATALKAN tidak boleh otomatis menambah SALINAN tanpa flag")
	}
	out = base(Watermarks{Digantikan: true})
	if !strings.Contains(out, ">DIGANTIKAN</div>") {
		t.Fatal("watermark DIGANTIKAN tidak dirender")
	}
	out = base(Watermarks{Salinan: true, Dibatalkan: true, Digantikan: true})
	for _, want := range []string{">DIBATALKAN</div>", ">DIGANTIKAN</div>", ">SALINAN</div>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("watermark gabungan tidak memuat %s", want)
		}
	}
	if got := strings.Count(out, `class="watermark `); got != 3 {
		t.Fatalf("jumlah watermark = %d, want 3", got)
	}
}

func TestRenderHTMLSignatureStates(t *testing.T) {
	in := sampleRenderInput(t, "DISCIPLINARY_LETTER", "Surat Disipliner / Peringatan")
	in.VerificationURL = ""
	in.Template.Signatories = []SignatoryInfo{
		{SlotKey: "img", Label: "Penanda Tangan Bergambar", SortOrder: 1, SignerName: "Andi"},
		{SlotKey: "noimg", Label: "Tanpa Gambar", SortOrder: 2, SignerName: "Bela"},
		{SlotKey: "refused", Label: "Menolak", SortOrder: 3, SignerName: "Candra"},
		{SlotKey: "pending", Label: "Menunggu", SortOrder: 4, SignerName: "Dina"},
	}
	in.Signatures = []SignatureInfo{
		{SlotKey: "img", SignerName: "Andi", SignatureStatus: "SIGNED", CaptureMethod: "DRAW", HasImage: true},
		{SlotKey: "noimg", SignerName: "Bela", SignatureStatus: "SIGNED", CaptureMethod: "NONE", HasImage: false},
		{SlotKey: "refused", SignerName: "Candra", SignatureStatus: "REFUSED_TO_SIGN", CaptureMethod: "NONE", Notes: "Tidak setuju isi surat"},
		{SlotKey: "pending", SignerName: "Dina", SignatureStatus: "PENDING"},
	}
	in.SignatureImages = map[string]string{"img": pngDataURI(t)}
	out, err := RenderHTML(in)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	htmlStr := string(out)
	must := []string{
		`class="pdf-sign-image"`, `src="data:image/png;base64,`,
		`Ditandatangani (tanpa gambar)`, `Menolak Menandatangani`, `Alasan: Tidak setuju isi surat`,
		`Menunggu Tanda Tangan`, `Andi`, `Bela`, `Candra`, `Dina`,
	}
	for _, want := range must {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("signature render tidak memuat %q", want)
		}
	}
	if strings.Count(htmlStr, "Ditandatangani (tanpa gambar)") != 1 {
		t.Fatalf("fallback tanpa gambar seharusnya hanya untuk 1 slot")
	}

	// Invalid data URI for a signed slot must safely fall back.
	in.SignatureImages = map[string]string{"img": "data:image/png;base64,AAAA"}
	out, err = RenderHTML(in)
	if err != nil {
		t.Fatalf("RenderHTML invalid image: %v", err)
	}
	if !strings.Contains(string(out), "Ditandatangani (tanpa gambar)") || strings.Contains(string(out), `src="data:image/png;base64,AAAA`) {
		t.Fatal("gambar tanda tangan tidak valid harus fallback ke teks aman")
	}
}

func TestRenderHTMLPhotoAndQR(t *testing.T) {
	in := sampleRenderInput(t, "EMPLOYEE_PROFILE", "Profil & Biodata Karyawan")
	in.PhotoRef = "/uploads/hr/photos/contoh.png"
	in.PhotoDataURI = pngDataURI(t)
	out, err := RenderHTML(in)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	htmlStr := string(out)
	if !strings.Contains(htmlStr, `class="pdf-photo-img"`) || !strings.Contains(htmlStr, `src="data:image/png;base64,`) {
		t.Fatal("foto valid tidak tertanam sebagai data URI")
	}
	if !strings.Contains(htmlStr, `class="pdf-qr-image"`) {
		t.Fatal("QR verifikasi tidak dirender untuk dokumen snapshot publik")
	}
	if !strings.Contains(htmlStr, in.VerificationURL) {
		t.Fatal("URL verifikasi tidak dicetak sebagai teks")
	}

	in.PhotoDataURI = "https://evil.test/foto.png"
	out, _ = RenderHTML(in)
	if !strings.Contains(string(out), "Foto lampiran tidak tersedia") || strings.Contains(string(out), "evil.test/foto.png") {
		t.Fatal("foto eksternal/tidak valid harus menampilkan placeholder")
	}

	in.PhotoDataURI = "data:image/png;base64,AAAA"
	out, _ = RenderHTML(in)
	if !strings.Contains(string(out), "Foto lampiran tidak tersedia") {
		t.Fatal("data URI rusak harus menampilkan placeholder")
	}

	// QR conditions.
	in = sampleRenderInput(t, "CATALOG_SKU_SHEET", "Lembar Detail SKU")
	in.DocumentType.IsPublicVerifiable = false
	out, _ = RenderHTML(in)
	if strings.Contains(string(out), `class="pdf-qr-image"`) {
		t.Fatal("QR tidak boleh tampil untuk dokumen non-publik")
	}
	in = sampleRenderInput(t, "PURCHASE_ORDER", "Pesanan Pembelian (PO)")
	in.DocumentType.DefaultRenderMode = "LIVE"
	out, _ = RenderHTML(in)
	if strings.Contains(string(out), `class="pdf-qr-image"`) {
		t.Fatal("QR tidak boleh tampil untuk dokumen LIVE")
	}
	in = sampleRenderInput(t, "PURCHASE_ORDER", "Pesanan Pembelian (PO)")
	in.Template.LayoutConfig = json.RawMessage(`{"show_qr_verification":false}`)
	out, _ = RenderHTML(in)
	if strings.Contains(string(out), `class="pdf-qr-image"`) {
		t.Fatal("QR harus mengikuti show_qr_verification=false")
	}
}

func TestRenderHTMLEscapesUntrustedData(t *testing.T) {
	in := sampleRenderInput(t, "DISCIPLINARY_LETTER", "<script>alert('type')</script>")
	in.Template.Title = `Judul "><script>alert(1)</script>`
	in.Template.Subtitle = `<img src=x onerror="alert('sub')">`
	in.Template.HeaderText = `<iframe src="https://evil.test">`
	in.Template.BodyIntroText = `intro <svg onload=alert(2)>`
	in.Template.ConsentTitle = `Persetujuan <b>tebal</b>`
	in.Template.ConsentText = `<a href="javascript:alert(3)">klik</a>`
	in.Template.FooterText = `<script>alert(4)</script>`
	in.Template.EndNoteText = `<object data="http://evil.test/x"></object>`
	in.Data.Company.Name = `<img src=x onerror=alert(5)>`
	in.Data.Company.Address = `<script>alert(6)</script>`
	in.Data.MetaFields = []LabelValueInfo{{Label: `Label <script>`, Value: `<b>nilai</b> "kutip"`}}
	in.Data.Notes = `<iframe src="//evil.test"></iframe>`
	in.Data.Sections[0].Text = `<script>alert(7)</script>`
	in.Data.Sections[1].Rows[0]["item_name"] = `<img src=x onerror=alert(8)>`
	in.Data.Totals = []LabelValueInfo{{Label: `<script>total</script>`, Value: `<b>Rp 1</b>`}}
	in.Signatures = []SignatureInfo{{SlotKey: "pembuat", SignerName: `<script>alert(9)</script>`, SignerRole: `<svg onload=alert(10)>`, SignatureStatus: "REFUSED_TO_SIGN", Notes: `<script>alert(11)</script>`}}
	in.VerificationURL = "javascript:alert(12)"
	in.PhotoRef = "/uploads/x.png"
	in.PhotoDataURI = "javascript:alert(13)"
	in.DocumentType.IsPublicVerifiable = false

	out, err := RenderHTML(in)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	htmlStr := string(out)
	lower := strings.ToLower(htmlStr)
	for _, raw := range []string{"<script", "<iframe", "<object", "<svg", "<a href"} {
		if strings.Contains(lower, raw) {
			t.Fatalf("HTML masih memuat markup berbahaya mentah %q", raw)
		}
	}
	tagRe := regexp.MustCompile(`(?is)<[a-z][^>]*>`)
	for _, tag := range tagRe.FindAllString(htmlStr, -1) {
		lt := strings.ToLower(tag)
		if regexp.MustCompile(`\s(on[a-z]+\s*=|srcdoc\s*=|xlink:href\s*=)`).MatchString(lt) {
			t.Fatalf("tag memuat atribut berbahaya: %s", tag)
		}
		if regexp.MustCompile(`(href|src)\s*=\s*["'][^"']*javascript:`).MatchString(lt) {
			t.Fatalf("tag memuat URL javascript: %s", tag)
		}
	}
	if strings.Contains(htmlStr, "javascript:alert(12)") {
		// URL verifikasi dicetak sebagai teks yang di-escape; tidak boleh
		// menjadi atribut href/src.
		re := regexp.MustCompile(`(?i)(href|src)\s*=\s*["'][^"']*javascript:`)
		if re.MatchString(htmlStr) {
			t.Fatal("javascript URL masuk ke atribut HTML")
		}
	}
	if strings.Contains(htmlStr, "javascript:alert(13)") {
		t.Fatal("PhotoDataURI berbahaya tidak boleh dirender")
	}
	if !strings.Contains(htmlStr, "Foto lampiran tidak tersedia") {
		t.Fatal("placeholder foto hilang")
	}
	if !strings.Contains(htmlStr, "&lt;script&gt;") {
		t.Fatal("data pengguna tidak ter-escape sebagai teks")
	}
	// Every img must be a validated data URI.
	imgRe := regexp.MustCompile(`(?is)<img\b[^>]*>`)
	for _, imgTag := range imgRe.FindAllString(htmlStr, -1) {
		if !strings.Contains(imgTag, `src="data:image/`) {
			t.Fatalf("img tag tidak valid: %s", imgTag)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		parts []string
		want  string
	}{
		{[]string{"PURCHASE_ORDER", "PO/2026/001"}, "PURCHASE_ORDER-PO-2026-001.pdf"},
		{[]string{"../../etc/passwd", "line\r\nX-Injected: 1", `a"b\c`}, "etc-passwd-line-X-Injected-1-a-b-c.pdf"},
		{[]string{"   ", "///", `""`, ".."}, "dokumen.pdf"},
		{[]string{"Uji Dokumen — 100% & Selesai!"}, "Uji-Dokumen-100-Selesai.pdf"},
	}
	for _, tc := range cases {
		got := SanitizeFilename(tc.parts...)
		if got != tc.want {
			t.Fatalf("SanitizeFilename(%q) = %q, want %q", tc.parts, got, tc.want)
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+\.pdf$`).MatchString(got) {
			t.Fatalf("filename tidak aman: %q", got)
		}
	}
	long := strings.Repeat("A", 300)
	got := SanitizeFilename(long)
	if len(got) > 124 || !strings.HasSuffix(got, ".pdf") {
		t.Fatalf("filename panjang tidak dipotong: len=%d", len(got))
	}
	for _, bad := range []string{"/", "\\", "..", "\"", "\r", "\n", "\x00", " "} {
		if strings.Contains(got, bad) {
			t.Fatalf("filename hasil sanitasi memuat %q", bad)
		}
	}
}

func TestParseLayoutDefaultsAndClamps(t *testing.T) {
	l := ParseLayout(nil)
	if l.PaperSize != "A4" || l.Orientation != "portrait" || l.MarginTop != 12 || !l.ShowQRVerification {
		t.Fatalf("default layout tidak sesuai: %+v", l)
	}
	l = ParseLayout(json.RawMessage(`{"paper_size":"A5","orientation":"landscape","margin_mm":{"top":-5,"right":99,"bottom":10,"left":15},"show_logo":false,"show_qr_verification":false}`))
	if l.PaperSize != "A5" || l.Orientation != "landscape" || l.MarginTop != 0 || l.MarginRight != 50 || l.MarginBottom != 10 || l.MarginLeft != 15 || l.ShowLogo || l.ShowQRVerification {
		t.Fatalf("parsing/clamp layout gagal: %+v", l)
	}
	if ParseLayout(json.RawMessage(`not-json`)).PaperSize != "A4" {
		t.Fatal("layout rusak harus fallback A4")
	}
	if ParseLayout(json.RawMessage(`{"paper_size":"80mm"}`)).PaperSize != "80mm" {
		t.Fatal("paper_size 80mm tidak dikenali")
	}
}

func TestPageNumberFooterHTML(t *testing.T) {
	footer := string(PageNumberFooterHTML())
	for _, want := range []string{"pageNumber", "totalPages", "font-size", "Liberation Sans", "<!DOCTYPE html>"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("footer Gotenberg tidak memuat %q", want)
		}
	}
}

func TestGotenbergConvertHTMLSuccessAndPayload(t *testing.T) {
	var gotMethod, gotPath, gotCT string
	var gotFields map[string]string
	var gotFiles map[string][]byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotCT = r.Header.Get("Content-Type")
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			w.WriteHeader(400)
			return
		}
		gotFields = map[string]string{}
		for k, vals := range r.MultipartForm.Value {
			if len(vals) > 0 {
				gotFields[k] = vals[0]
			}
		}
		gotFiles = map[string][]byte{}
		for _, fh := range r.MultipartForm.File["files"] {
			f, err := fh.Open()
			if err != nil {
				t.Errorf("open file: %v", err)
				continue
			}
			data, _ := io.ReadAll(f)
			f.Close()
			gotFiles[fh.Filename] = data
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("%PDF-1.7\nmock-pdf-body"))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 2*time.Second)
	ctx := context.Background()
	html := []byte(`<html><body>Halo</body></html>`)
	header := []byte(`<html><body>Header</body></html>`)
	footer := PageNumberFooterHTML()
	pdfBytes, err := client.ConvertHTML(ctx, html, ConvertOptions{
		PaperSize: "A5", Orientation: "landscape", MarginTop: 10, MarginRight: 12, MarginBottom: 14, MarginLeft: 16,
		HeaderHTML: header, FooterHTML: footer,
	})
	if err != nil {
		t.Fatalf("ConvertHTML: %v", err)
	}
	if !bytes.Equal(pdfBytes, []byte("%PDF-1.7\nmock-pdf-body")) {
		t.Fatalf("PDF response tidak sesuai: %q", pdfBytes)
	}
	if gotMethod != http.MethodPost || gotPath != "/forms/chromium/convert/html" {
		t.Fatalf("endpoint salah: %s %s", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotCT, "multipart/form-data;") {
		t.Fatalf("Content-Type bukan multipart: %q", gotCT)
	}
	if string(gotFiles["index.html"]) != string(html) || string(gotFiles["header.html"]) != string(header) || string(gotFiles["footer.html"]) != string(footer) {
		t.Fatalf("file multipart tidak lengkap: keys=%v", keysOf(gotFiles))
	}
	wantFields := map[string]string{
		"paperWidth": "5.83", "paperHeight": "8.27", "printBackground": "true", "landscape": "true",
		"marginTop": "0.3937", "marginRight": "0.4724", "marginBottom": "0.5512", "marginLeft": "0.6299",
	}
	for k, want := range wantFields {
		if gotFields[k] != want {
			t.Fatalf("field %s = %q, want %q", k, gotFields[k], want)
		}
	}
	for _, forbidden := range []string{"downloadFrom", "webhook", "stages", "url", "extraHttpHeaders", "cookies"} {
		if _, ok := gotFields[forbidden]; ok {
			t.Fatalf("field terlarang %q dikirim ke Gotenberg", forbidden)
		}
	}
	if _, _, err := mime.ParseMediaType(gotCT); err != nil {
		t.Fatalf("media type tidak valid: %v", err)
	}
}

func keysOf[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestGotenbergConvertHTMLErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantErr    error
		sleep      time.Duration
		useContext bool
	}{
		{name: "413 too large", status: http.StatusRequestEntityTooLarge, body: "too big", wantErr: ErrPayloadTooLarge},
		{name: "429 busy", status: http.StatusTooManyRequests, body: "busy", wantErr: ErrUnavailable},
		{name: "503 unavailable", status: http.StatusServiceUnavailable, body: "down", wantErr: ErrUnavailable},
		{name: "504 timeout", status: http.StatusGatewayTimeout, body: "timeout", wantErr: ErrTimeout},
		{name: "408 timeout", status: http.StatusRequestTimeout, body: "timeout", wantErr: ErrTimeout},
		{name: "500 bad gateway", status: http.StatusInternalServerError, body: "boom", wantErr: ErrBadGateway},
		{name: "200 non-pdf", status: http.StatusOK, body: "<html>bukan pdf</html>", wantErr: ErrBadGateway},
		{name: "200 garbage pdf prefix", status: http.StatusOK, body: "%PDF", wantErr: ErrBadGateway},
		{name: "200 pdf magic too short", status: http.StatusOK, body: "%PDF", wantErr: ErrBadGateway},
		{name: "context timeout", status: http.StatusOK, body: "", wantErr: ErrTimeout, sleep: 200 * time.Millisecond, useContext: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.sleep > 0 {
					select {
					case <-time.After(tc.sleep):
					case <-r.Context().Done():
						return
					}
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			ctx := context.Background()
			timeout := 2 * time.Second
			if tc.useContext {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 40*time.Millisecond)
				defer cancel()
				timeout = 2 * time.Second
			}
			client := NewClient(srv.URL, timeout)
			_, err := client.ConvertHTML(ctx, []byte("<html></html>"), ConvertOptions{PaperSize: "A4"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestGotenbergConvertHTMLConnectionRefusedAndInputGuards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	client := NewClient(url, time.Second)
	if _, err := client.ConvertHTML(context.Background(), []byte("<html></html>"), ConvertOptions{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("connection refused harus ErrUnavailable, dapat %v", err)
	}
	empty := NewClient("", time.Second)
	if _, err := empty.ConvertHTML(context.Background(), []byte("<html></html>"), ConvertOptions{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("base URL kosong harus ErrUnavailable, dapat %v", err)
	}
	valid := NewClient(url, time.Second)
	if _, err := valid.ConvertHTML(context.Background(), nil, ConvertOptions{}); !errors.Is(err, ErrBadGateway) {
		t.Fatalf("HTML kosong harus ErrBadGateway, dapat %v", err)
	}
}

func truncateForTest(s string) string {
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}
