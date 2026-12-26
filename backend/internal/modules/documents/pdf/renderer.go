package pdf

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	qrcode "github.com/skip2/go-qrcode"
)

// ResolvedLayout is the validated print layout from layout_config.
type ResolvedLayout struct {
	PaperSize          string
	Orientation        string
	MarginTop          float64
	MarginRight        float64
	MarginBottom       float64
	MarginLeft         float64
	ShowLogo           bool
	ShowCompanyHeader  bool
	ShowQRVerification bool
	ShowCopyWatermark  bool
	ShowPageNumber     bool
	ShowPrintedMeta    bool
}

type rawLayout struct {
	PaperSize          string      `json:"paper_size"`
	Orientation        string      `json:"orientation"`
	MarginMM           *rawMargins `json:"margin_mm"`
	ShowLogo           *bool       `json:"show_logo"`
	ShowCompanyHeader  *bool       `json:"show_company_header"`
	ShowQRVerification *bool       `json:"show_qr_verification"`
	ShowCopyWatermark  *bool       `json:"show_copy_watermark"`
	ShowPageNumber     *bool       `json:"show_page_number"`
	ShowPrintedMeta    *bool       `json:"show_printed_meta"`
}

type rawMargins struct {
	Top    *float64 `json:"top"`
	Right  *float64 `json:"right"`
	Bottom *float64 `json:"bottom"`
	Left   *float64 `json:"left"`
}

func boolOr(p *bool, fallback bool) bool {
	if p == nil {
		return fallback
	}
	return *p
}

func floatOr(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

func clampMM(v float64) float64 {
	if v < 0 || v != v {
		return 0
	}
	if v > 50 {
		return 50
	}
	return v
}

// ParseLayout resolves the layout JSON with safe defaults.
func ParseLayout(raw json.RawMessage) ResolvedLayout {
	out := ResolvedLayout{
		PaperSize:          "A4",
		Orientation:        "portrait",
		MarginTop:          12,
		MarginRight:        12,
		MarginBottom:       12,
		MarginLeft:         12,
		ShowLogo:           true,
		ShowCompanyHeader:  true,
		ShowQRVerification: true,
		ShowCopyWatermark:  true,
		ShowPageNumber:     true,
		ShowPrintedMeta:    true,
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return out
	}
	var cfg rawLayout
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return out
	}
	switch strings.ToUpper(strings.TrimSpace(cfg.PaperSize)) {
	case "A4":
		out.PaperSize = "A4"
	case "A5":
		out.PaperSize = "A5"
	case "80MM":
		out.PaperSize = "80mm"
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Orientation), "landscape") {
		out.Orientation = "landscape"
	}
	if cfg.MarginMM != nil {
		out.MarginTop = clampMM(floatOr(cfg.MarginMM.Top, out.MarginTop))
		out.MarginRight = clampMM(floatOr(cfg.MarginMM.Right, out.MarginRight))
		out.MarginBottom = clampMM(floatOr(cfg.MarginMM.Bottom, out.MarginBottom))
		out.MarginLeft = clampMM(floatOr(cfg.MarginMM.Left, out.MarginLeft))
	}
	out.ShowLogo = boolOr(cfg.ShowLogo, out.ShowLogo)
	out.ShowCompanyHeader = boolOr(cfg.ShowCompanyHeader, out.ShowCompanyHeader)
	out.ShowQRVerification = boolOr(cfg.ShowQRVerification, out.ShowQRVerification)
	out.ShowCopyWatermark = boolOr(cfg.ShowCopyWatermark, out.ShowCopyWatermark)
	out.ShowPageNumber = boolOr(cfg.ShowPageNumber, out.ShowPageNumber)
	out.ShowPrintedMeta = boolOr(cfg.ShowPrintedMeta, out.ShowPrintedMeta)
	return out
}

type labelValueView struct {
	Label string
	Value string
}

type columnView struct {
	Key   string
	Label string
	Align string
}

type cellView struct {
	Text  string
	Class string
}

type sectionView struct {
	Title        string
	HasTitle     bool
	Text         string
	HasText      bool
	Fields       []labelValueView
	HasColumn    bool
	Columns      []columnView
	Rows         [][]cellView
	Empty        bool
	EmptyColSpan int
}

type signatoryView struct {
	Label      string
	Role       string
	Name       string
	HasName    bool
	StatusText string
	BoxText    string
	Reason     string
	ImageData  template.URL
	ShowImage  bool
}

type watermarkView struct {
	Text  string
	Class string
}

type snapshotView struct {
	FingerprintShort string
	IssuedAtText     string
	StatusLabel      string
	TemplateVersion  int
}

type pdfView struct {
	Layout               ResolvedLayout
	DocumentTypeName     string
	CompanyName          string
	CompanyInitial       string
	CompanyLegalName     string
	CompanyAddress       string
	CompanyContact       string
	OutletName           string
	OutletAddress        string
	HeaderText           string
	HasHeaderText        bool
	Title                string
	Subtitle             string
	HasSubtitle          bool
	DocumentNumber       string
	DocumentDateText     string
	StatusLabel          string
	ShowVersion          bool
	TemplateVersion      int
	BodyIntroText        string
	HasBodyIntro         bool
	Counterparty         *counterpartyView
	MetaFields           []labelValueView
	ShowPhoto            bool
	PhotoDataURL         template.URL
	ShowPhotoPlaceholder bool
	Sections             []sectionView
	HasColumn            bool
	Columns              []columnView
	Rows                 [][]cellView
	EmptyRows            bool
	EmptyColSpan         int
	Totals               []labelValueView
	Notes                string
	HasNotes             bool
	BodyClosingText      string
	HasBodyClosing       bool
	IsNeedConsent        bool
	ConsentTitle         string
	ConsentText          string
	HasSignBlock         bool
	Signatories          []signatoryView
	ShowQR               bool
	QRDataURL            template.URL
	VerificationURL      string
	HasSnapshot          bool
	Snapshot             snapshotView
	FooterText           string
	HasFooter            bool
	EndNoteText          string
	HasEndNote           bool
	ShowPrintedMeta      bool
	PrintedMeta          string
	Watermarks           []watermarkView
}

type counterpartyView struct {
	Name    string
	Address string
	Contact string
}

// cleanLabel removes database-style underscores from labels while preserving
// already human-readable text.
func cleanLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "_") {
		return s
	}
	parts := strings.Split(s, "_")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		runes := []rune(strings.ToLower(part))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		out = append(out, string(runes))
	}
	return strings.Join(out, " ")
}

// cleanTextValue replaces underscores only for label-like strings; content
// values are kept verbatim.
func cleanTextValue(raw string) string {
	if raw == "" {
		return "-"
	}
	return raw
}

var numericCellRe = regexp.MustCompile(`^[+-]?(Rp\s?)?[\d.,]+%?$`)

func looksNumericColumn(rows []map[string]any, key string) bool {
	seen := 0
	for _, row := range rows {
		v, ok := row[key]
		if !ok || v == nil {
			continue
		}
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "" || s == "-" {
			continue
		}
		seen++
		if !numericCellRe.MatchString(s) {
			return false
		}
	}
	return seen > 0
}

var rightAlignedKeyRe = regexp.MustCompile(`(?i)(amount|price|total|subtotal|qty|quantity|discount|tax|paid|remaining|score|percent|wastage|weight|balance|debit|credit|rate|stock|count|days|nominal|biaya|harga|jumlah|nilai)`)

func resolveAlign(key, label string, rows []map[string]any) string {
	if rightAlignedKeyRe.MatchString(key) || rightAlignedKeyRe.MatchString(label) {
		return "align-right"
	}
	if looksNumericColumn(rows, key) {
		return "align-right"
	}
	return ""
}

func humanizeKeyLabel(key string) string {
	s := strings.TrimSpace(key)
	if s == "" {
		return ""
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || unicode.IsSpace(r) })
	for i, part := range parts {
		runes := []rune(strings.ToLower(part))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

func resolveColumns(raw json.RawMessage, available []ColumnInfo, rows []map[string]any) []columnView {
	labelsByKey := map[string]ColumnInfo{}
	for _, c := range available {
		labelsByKey[c.Key] = c
	}
	var parsed []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Align string `json:"align"`
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}
	out := make([]columnView, 0)
	if len(parsed) > 0 {
		for _, c := range parsed {
			key := strings.TrimSpace(c.Key)
			if key == "" {
				continue
			}
			label := strings.TrimSpace(c.Label)
			if label == "" {
				if av, ok := labelsByKey[key]; ok {
					label = av.Label
				}
			}
			if label == "" {
				label = humanizeKeyLabel(key)
			}
			label = cleanLabel(label)
			if label == "" {
				label = humanizeKeyLabel(key)
			}
			align := ""
			switch strings.ToLower(strings.TrimSpace(c.Align)) {
			case "right":
				align = "align-right"
			case "center":
				align = "align-center"
			}
			if align == "" {
				align = resolveAlign(key, label, rows)
			}
			out = append(out, columnView{Key: key, Label: label, Align: align})
		}
		if len(out) > 0 {
			return out
		}
	}
	for _, c := range available {
		key := strings.TrimSpace(c.Key)
		if key == "" {
			continue
		}
		label := cleanLabel(c.Label)
		if label == "" {
			label = humanizeKeyLabel(key)
		}
		align := ""
		switch strings.ToLower(strings.TrimSpace(c.Align)) {
		case "right":
			align = "align-right"
		case "center":
			align = "align-center"
		}
		if align == "" {
			align = resolveAlign(key, label, rows)
		}
		out = append(out, columnView{Key: key, Label: label, Align: align})
	}
	return out
}

func formatNumberID(v float64) string {
	if v == float64(int64(v)) {
		raw := strconv.FormatInt(int64(v), 10)
		neg := strings.HasPrefix(raw, "-")
		if neg {
			raw = raw[1:]
		}
		var b strings.Builder
		for i, r := range raw {
			if i > 0 && (len(raw)-i)%3 == 0 {
				b.WriteByte('.')
			}
			b.WriteRune(r)
		}
		if neg {
			return "-" + b.String()
		}
		return b.String()
	}
	parts := strings.SplitN(strconv.FormatFloat(v, 'f', 4, 64), ".", 2)
	whole := parts[0]
	frac := ""
	if len(parts) == 2 {
		frac = strings.TrimRight(parts[1], "0")
	}
	neg := strings.HasPrefix(whole, "-")
	if neg {
		whole = whole[1:]
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 9 {
			break
		}
		_ = i
		_ = r
		break
	}
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if neg {
		out = "-" + out
	}
	if frac != "" {
		out += "," + frac
	}
	return out
}

func formatCell(v any) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		if strings.TrimSpace(x) == "" {
			return "-"
		}
		return x
	case bool:
		if x {
			return "Ya"
		}
		return "Tidak"
	case int:
		return formatNumberID(float64(x))
	case int64:
		return formatNumberID(float64(x))
	case int32:
		return formatNumberID(float64(x))
	case float64:
		return formatNumberID(x)
	case float32:
		return formatNumberID(float64(x))
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return formatNumberID(f)
		}
		return x.String()
	default:
		// Never dump raw JSON objects/arrays into the document.
		return "-"
	}
}

func buildRowCells(cols []columnView, rows []map[string]any) [][]cellView {
	out := make([][]cellView, 0, len(rows))
	for _, row := range rows {
		cells := make([]cellView, 0, len(cols))
		for _, c := range cols {
			cells = append(cells, cellView{Text: formatCell(row[c.Key]), Class: c.Align})
		}
		out = append(out, cells)
	}
	return out
}

func resolveSections(sections []SectionInfo) []sectionView {
	out := make([]sectionView, 0, len(sections))
	for _, sec := range sections {
		v := sectionView{
			Title:    cleanLabel(sec.Title),
			HasTitle: strings.TrimSpace(cleanLabel(sec.Title)) != "",
			Text:     sec.Text,
			HasText:  strings.TrimSpace(sec.Text) != "",
		}
		fields := make([]labelValueView, 0, len(sec.Fields))
		for _, f := range sec.Fields {
			fields = append(fields, labelValueView{
				Label: cleanLabel(f.Label),
				Value: cleanTextValue(strings.TrimSpace(f.Value)),
			})
		}
		v.Fields = fields
		layout := strings.ToLower(strings.TrimSpace(sec.Layout))
		if layout == "table" || len(sec.Columns) > 0 {
			cols := resolveColumnsFromDefs(sec.Columns, sec.Rows)
			if len(cols) > 0 {
				v.HasColumn = true
				v.Columns = cols
				v.Rows = buildRowCells(cols, sec.Rows)
				v.Empty = len(v.Rows) == 0
				v.EmptyColSpan = len(cols)
			}
		}
		if !v.HasTitle && !v.HasText && len(v.Fields) == 0 && !v.HasColumn {
			continue
		}
		out = append(out, v)
	}
	return out
}

func resolveColumnsFromDefs(defs []ColumnInfo, rows []map[string]any) []columnView {
	out := make([]columnView, 0, len(defs))
	for _, c := range defs {
		key := strings.TrimSpace(c.Key)
		if key == "" {
			continue
		}
		label := cleanLabel(c.Label)
		if label == "" {
			label = humanizeKeyLabel(key)
		}
		align := ""
		switch strings.ToLower(strings.TrimSpace(c.Align)) {
		case "right":
			align = "align-right"
		case "center":
			align = "align-center"
		}
		if align == "" {
			align = resolveAlign(key, label, rows)
		}
		out = append(out, columnView{Key: key, Label: label, Align: align})
	}
	return out
}

func sniffDataImage(raw string) template.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 12*1024*1024 {
		return ""
	}
	prefix := ""
	var magic []byte
	switch {
	case strings.HasPrefix(raw, "data:image/png;base64,"):
		prefix = "data:image/png;base64,"
		magic = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	case strings.HasPrefix(raw, "data:image/jpeg;base64,"):
		prefix = "data:image/jpeg;base64,"
		magic = []byte{0xFF, 0xD8, 0xFF}
	case strings.HasPrefix(raw, "data:image/webp;base64,"):
		prefix = "data:image/webp;base64,"
		magic = []byte("RIFF")
	default:
		return ""
	}
	payload := raw[len(prefix):]
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(decoded) < len(magic) || !bytes.HasPrefix(decoded, magic) {
		return ""
	}
	if strings.HasPrefix(prefix, "data:image/webp") {
		if len(decoded) < 12 || string(decoded[8:12]) != "WEBP" {
			return ""
		}
	}
	return template.URL(raw)
}

func makeQRDataURI(content string) template.URL {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	png, err := qrcode.Encode(content, qrcode.Medium, 256)
	if err != nil || len(png) == 0 {
		return ""
	}
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
}

func shortFingerprint(sha string) string {
	s := strings.TrimSpace(sha)
	if len(s) > 16 {
		return s[:16]
	}
	if s == "" {
		return "-"
	}
	return s
}

func formatDateID(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	months := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%02d %s %d", t.Day(), months[int(t.Month())-1], t.Year())
}

func verificationStatusLabelID(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "ACTIVE":
		return "Asli & Tercatat"
	case "REVOKED":
		return "Telah Dibatalkan"
	case "SUPERSEDED":
		return "Telah Digantikan"
	default:
		return "Tidak Diketahui"
	}
}

var htmlTemplate = template.Must(template.New("document-pdf").Funcs(template.FuncMap{
	"lastIndex": func(items []labelValueView) int { return len(items) - 1 },
}).Parse(documentHTMLTemplate))

func buildPDFView(in RenderInput) pdfView {
	layout := ParseLayout(in.Template.LayoutConfig)
	v := pdfView{
		Layout:           layout,
		DocumentTypeName: cleanLabel(in.DocumentType.Name),
		CompanyName:      strings.TrimSpace(in.Data.Company.Name),
		CompanyLegalName: strings.TrimSpace(in.Data.Company.LegalName),
		CompanyAddress:   strings.TrimSpace(in.Data.Company.Address),
		CompanyContact:   strings.TrimSpace(joinContact(in.Data.Company.Phone, in.Data.Company.Email, taxIDText(in.Data.Company.TaxID))),
		OutletName:       strings.TrimSpace(in.Data.Outlet.Name),
		OutletAddress:    strings.TrimSpace(in.Data.Outlet.Address),
		HeaderText:       in.Template.HeaderText,
		HasHeaderText:    strings.TrimSpace(in.Template.HeaderText) != "",
		Title:            strings.TrimSpace(in.Template.Title),
		Subtitle:         in.Template.Subtitle,
		HasSubtitle:      strings.TrimSpace(in.Template.Subtitle) != "",
		DocumentNumber:   strings.TrimSpace(in.Data.DocumentNumber),
		DocumentDateText: formatDateID(in.Data.DocumentDate),
		StatusLabel:      strings.TrimSpace(in.Data.StatusLabel),
		BodyIntroText:    in.Template.BodyIntroText,
		HasBodyIntro:     strings.TrimSpace(in.Template.BodyIntroText) != "",
		BodyClosingText:  in.Template.BodyClosingText,
		HasBodyClosing:   strings.TrimSpace(in.Template.BodyClosingText) != "",
		IsNeedConsent:    in.Template.IsNeedConsent,
		ConsentTitle:     cleanLabel(in.Template.ConsentTitle),
		ConsentText:      in.Template.ConsentText,
		HasSignBlock:     in.Template.IsNeedSign && len(in.Template.Signatories) > 0,
		Notes:            in.Data.Notes,
		HasNotes:         strings.TrimSpace(in.Data.Notes) != "",
		FooterText:       in.Template.FooterText,
		HasFooter:        strings.TrimSpace(in.Template.FooterText) != "",
		EndNoteText:      in.Template.EndNoteText,
		HasEndNote:       strings.TrimSpace(in.Template.EndNoteText) != "",
		ShowPrintedMeta:  layout.ShowPrintedMeta,
		VerificationURL:  strings.TrimSpace(in.VerificationURL),
	}
	if v.Title == "" {
		v.Title = v.DocumentTypeName
	}
	if v.Title == "" {
		v.Title = "Dokumen"
	}
	v.CompanyName = strings.TrimSpace(v.CompanyName)
	if v.CompanyName == "" {
		v.CompanyName = "Perusahaan"
	}
	initials := []rune(v.CompanyName)
	if len(initials) >= 2 {
		v.CompanyInitial = strings.ToUpper(string(initials[:2]))
	} else {
		v.CompanyInitial = strings.ToUpper(string(initials))
	}
	if in.Snapshot != nil {
		v.ShowVersion = true
		v.TemplateVersion = in.Snapshot.TemplateVersion
	}
	if in.Data.Counterparty != nil {
		cp := in.Data.Counterparty
		v.Counterparty = &counterpartyView{
			Name:    strings.TrimSpace(cp.Name),
			Address: strings.TrimSpace(cp.Address),
			Contact: strings.TrimSpace(joinContact(cp.Contact, cp.Phone, cp.Email)),
		}
		if v.Counterparty.Name == "" {
			v.Counterparty = nil
		}
	}
	for _, m := range in.Data.MetaFields {
		label := cleanLabel(m.Label)
		if label == "" {
			continue
		}
		v.MetaFields = append(v.MetaFields, labelValueView{
			Label: label,
			Value: cleanTextValue(strings.TrimSpace(m.Value)),
		})
	}
	if strings.TrimSpace(in.PhotoRef) != "" {
		v.ShowPhoto = true
		if uri := sniffDataImage(in.PhotoDataURI); uri != "" {
			v.PhotoDataURL = uri
		} else {
			v.ShowPhotoPlaceholder = true
		}
	}
	// Preserve section row data for alignment heuristics before view build.
	sections := resolveSections(in.Data.Sections)
	v.Sections = sections
	cols := resolveColumns(in.Template.ColumnsConfig, in.Data.Columns, in.Data.Rows)
	if len(cols) > 0 {
		v.HasColumn = true
		v.Columns = cols
		v.Rows = buildRowCells(cols, in.Data.Rows)
		v.EmptyRows = len(v.Rows) == 0
		v.EmptyColSpan = len(cols)
	}
	for _, t := range in.Data.Totals {
		v.Totals = append(v.Totals, labelValueView{
			Label: cleanLabel(t.Label),
			Value: cleanTextValue(strings.TrimSpace(t.Value)),
		})
	}
	// Signature slots in stable sort_order.
	signs := make([]SignatoryInfo, len(in.Template.Signatories))
	copy(signs, in.Template.Signatories)
	sort.SliceStable(signs, func(i, j int) bool {
		if signs[i].SortOrder == signs[j].SortOrder {
			return signs[i].SlotKey < signs[j].SlotKey
		}
		return signs[i].SortOrder < signs[j].SortOrder
	})
	sigBySlot := map[string]SignatureInfo{}
	for _, s := range in.Signatures {
		sigBySlot[s.SlotKey] = s
	}
	for _, slot := range signs {
		sig, hasSig := sigBySlot[slot.SlotKey]
		status := "PENDING"
		if hasSig && strings.TrimSpace(sig.SignatureStatus) != "" {
			status = strings.ToUpper(strings.TrimSpace(sig.SignatureStatus))
		}
		name := ""
		if hasSig {
			name = strings.TrimSpace(sig.SignerName)
		}
		if name == "" {
			name = strings.TrimSpace(slot.SignerName)
		}
		role := ""
		if hasSig {
			role = strings.TrimSpace(sig.SignerRole)
		}
		if role == "" {
			role = strings.TrimSpace(slot.RoleHint)
		}
		sv := signatoryView{
			Label: cleanLabel(slot.Label),
			Role:  cleanLabel(role),
			Name:  name,
		}
		sv.HasName = strings.TrimSpace(sv.Name) != ""
		switch status {
		case "SIGNED":
			sv.StatusText = "Ditandatangani"
			if hasSig && sig.HasImage {
				if uri := sniffDataImage(in.SignatureImages[slot.SlotKey]); uri != "" {
					sv.ImageData = uri
					sv.ShowImage = true
				}
			}
			if !sv.ShowImage {
				sv.BoxText = "Ditandatangani (tanpa gambar)"
			}
		case "REFUSED_TO_SIGN":
			sv.StatusText = "Menolak Menandatangani"
			sv.BoxText = "Menolak Menandatangani"
			if hasSig && strings.TrimSpace(sig.Notes) != "" {
				sv.Reason = "Alasan: " + strings.TrimSpace(sig.Notes)
			}
		default:
			sv.StatusText = "Menunggu Tanda Tangan"
		}
		v.Signatories = append(v.Signatories, sv)
	}
	showQR := layout.ShowQRVerification &&
		v.VerificationURL != "" &&
		in.DocumentType.IsPublicVerifiable &&
		!strings.EqualFold(strings.TrimSpace(in.DocumentType.DefaultRenderMode), "LIVE")
	if showQR {
		if uri := makeQRDataURI(v.VerificationURL); uri != "" {
			v.ShowQR = true
			v.QRDataURL = uri
		}
	}
	if in.Snapshot != nil {
		v.HasSnapshot = true
		v.Snapshot = snapshotView{
			FingerprintShort: shortFingerprint(in.Snapshot.ContentSHA256),
			IssuedAtText:     formatDateID(in.Snapshot.IssuedAt) + " " + in.Snapshot.IssuedAt.Format("15:04"),
			StatusLabel:      verificationStatusLabelID(in.Snapshot.VerificationStatus),
			TemplateVersion:  in.Snapshot.TemplateVersion,
		}
	}
	if layout.ShowPrintedMeta {
		printedAt := in.GeneratedAt
		if printedAt.IsZero() {
			printedAt = time.Now()
		}
		meta := "Dicetak melalui sistem ERP pada " + formatDateID(printedAt) + " " + printedAt.Format("15:04")
		if in.Snapshot != nil {
			meta += fmt.Sprintf(" · Cetak ke-%d", in.Snapshot.PrintCount+1)
		}
		v.PrintedMeta = meta
	}
	// Watermarks: DIBATALKAN/DIGANTIKAN are mandatory; SALINAN is applied
	// when the caller/service determines the output is a copy.
	if in.Watermarks.Dibatalkan {
		v.Watermarks = append(v.Watermarks, watermarkView{Text: "DIBATALKAN", Class: "watermark-danger"})
	}
	if in.Watermarks.Digantikan {
		v.Watermarks = append(v.Watermarks, watermarkView{Text: "DIGANTIKAN", Class: "watermark-danger"})
	}
	if in.Watermarks.Salinan {
		v.Watermarks = append(v.Watermarks, watermarkView{Text: "SALINAN", Class: "watermark-copy"})
	}
	return v
}

func joinContact(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func taxIDText(taxID string) string {
	taxID = strings.TrimSpace(taxID)
	if taxID == "" {
		return ""
	}
	return "NPWP " + taxID
}

// RenderHTML renders the printable HTML document for Gotenberg.
func RenderHTML(in RenderInput) ([]byte, error) {
	view := buildPDFView(in)
	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, view); err != nil {
		return nil, fmt.Errorf("render HTML dokumen: %w", err)
	}
	return buf.Bytes(), nil
}

// BuildFooterHTML returns the footer template based on layout settings.
func BuildFooterHTML(in RenderInput) []byte {
	layout := ParseLayout(in.Template.LayoutConfig)
	if !layout.ShowPageNumber {
		return nil
	}
	return PageNumberFooterHTML()
}

// TemplateLayout exposes the resolved layout from RenderInput for the service.
func TemplateLayout(raw json.RawMessage) ResolvedLayout {
	return ParseLayout(raw)
}

const documentHTMLTemplate = `<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<style>
/* Page margins are applied by Gotenberg print parameters. */
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; background: #ffffff; }
body { font-family: "Liberation Sans", Arial, Helvetica, sans-serif; font-size: 10.5px; line-height: 1.45; color: #0f172a; }
.pdf-page { position: relative; width: 100%; min-height: 100%; padding: 0; }
.pdf-content { position: relative; z-index: 2; }
.pdf-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; border-bottom: 2px solid #1e293b; padding-bottom: 10px; }
.pdf-brand { display: flex; align-items: center; gap: 10px; min-width: 0; }
.pdf-logo { display: flex; align-items: center; justify-content: center; width: 40px; height: 40px; border-radius: 8px; background: #0f172a; color: #ffffff; font-size: 13px; font-weight: 800; flex: 0 0 40px; }
.pdf-company-name { margin: 0; font-size: 15px; font-weight: 800; letter-spacing: -0.01em; color: #0f172a; }
.pdf-company-legal { margin: 1px 0 0; font-size: 9.5px; color: #64748b; }
.pdf-company-meta { margin: 4px 0 0; font-size: 9px; line-height: 1.45; color: #475569; }
.pdf-outlet { max-width: 42%; text-align: right; }
.pdf-outlet-label { margin: 0; font-size: 9.5px; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: #64748b; }
.pdf-outlet-name { margin: 1px 0 0; font-size: 11px; font-weight: 700; color: #1e293b; }
.pdf-outlet-address { margin: 2px 0 0; font-size: 9px; line-height: 1.4; color: #64748b; }
.pdf-header-text { margin: 10px 0 0; font-size: 9.5px; line-height: 1.5; color: #475569; white-space: pre-line; }
.pdf-title-block { margin-top: 16px; text-align: center; }
.pdf-title { margin: 0; font-size: 17px; font-weight: 800; letter-spacing: 0.04em; text-transform: uppercase; color: #0f172a; }
.pdf-subtitle { margin: 4px 0 0; font-size: 10.5px; font-weight: 600; color: #475569; }
.pdf-meta-ribbon { display: inline-block; margin-top: 8px; padding: 5px 10px; border-radius: 6px; background: #f1f5f9; font-size: 9.5px; color: #334155; }
.pdf-meta-ribbon span { display: inline-block; margin: 0 8px; }
.pdf-ribbon-strong { font-weight: 700; }
.pdf-intro { margin: 12px 0 0; font-size: 10.5px; line-height: 1.55; color: #334155; white-space: pre-line; }
.pdf-party { margin-top: 12px; padding: 8px 12px; border: 1px solid #cbd5e1; border-radius: 6px; background: #f8fafc; }
.pdf-party-label { margin: 0; font-size: 8.5px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: #64748b; }
.pdf-party-name { margin: 2px 0 0; font-size: 11px; font-weight: 700; color: #1e293b; }
.pdf-party-meta { margin: 2px 0 0; font-size: 9.5px; line-height: 1.45; color: #475569; }
.pdf-meta-grid { display: flex; flex-wrap: wrap; margin: 12px -10px 0; }
.pdf-meta-item { width: 50%; padding: 0 10px 6px; }
.pdf-meta-label { margin: 0; font-size: 8.5px; font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; color: #64748b; border-bottom: 1px dashed #e2e8f0; padding-bottom: 2px; }
.pdf-meta-value { margin: 2px 0 0; font-size: 10px; font-weight: 600; color: #1e293b; word-wrap: break-word; }
.pdf-block { margin-top: 12px; }
.pdf-block-title { margin: 0 0 5px; font-size: 10px; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: #334155; }
.pdf-block-text { margin: 0; font-size: 10px; line-height: 1.55; color: #334155; white-space: pre-line; }
.pdf-fields { display: flex; flex-wrap: wrap; margin: 0 -8px; }
.pdf-field { width: 50%; padding: 0 8px 5px; }
.pdf-field-label { margin: 0; font-size: 8.5px; font-weight: 600; letter-spacing: 0.03em; color: #64748b; }
.pdf-field-value { margin: 1px 0 0; font-size: 10px; color: #1e293b; word-wrap: break-word; }
table.pdf-table { width: 100%; border-collapse: collapse; margin-top: 8px; font-size: 9.5px; }
table.pdf-table thead { display: table-header-group; }
table.pdf-table tr { break-inside: avoid; page-break-inside: avoid; }
table.pdf-table th { border: 1px solid #cbd5e1; background: #f1f5f9; padding: 4px 6px; font-size: 9px; font-weight: 700; text-align: left; color: #334155; vertical-align: top; }
table.pdf-table td { border: 1px solid #cbd5e1; padding: 4px 6px; font-size: 9px; color: #1e293b; vertical-align: top; word-wrap: break-word; }
.align-right { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
.align-center { text-align: center; }
td.empty-cell { text-align: center; color: #64748b; padding: 8px; }
.pdf-photo { margin-top: 12px; }
.pdf-photo-img { max-width: 220px; max-height: 220px; border: 1px solid #cbd5e1; border-radius: 6px; object-fit: contain; }
.pdf-photo-placeholder { display: inline-block; padding: 10px 14px; border: 1px dashed #94a3b8; border-radius: 6px; font-size: 9.5px; color: #64748b; background: #f8fafc; }
.pdf-totals { margin-top: 12px; display: flex; justify-content: flex-end; }
.pdf-totals-box { width: 62%; }
.pdf-total-row { display: flex; justify-content: space-between; gap: 12px; padding: 3px 8px; border-bottom: 1px solid #e2e8f0; font-size: 10px; color: #334155; }
.pdf-total-row-final { background: #0f172a; color: #ffffff; border-radius: 5px; font-weight: 700; border-bottom: none; padding: 5px 8px; }
.pdf-notes { margin-top: 12px; padding: 8px 12px; border: 1px solid #e2e8f0; border-radius: 6px; background: #f8fafc; break-inside: avoid; }
.pdf-consent { margin-top: 12px; padding: 8px 12px; border: 1px solid #cbd5e1; border-radius: 6px; break-inside: avoid; }
.pdf-sign-area { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; margin-top: 22px; break-inside: avoid; }
.pdf-sign-grid { flex: 1 1 auto; display: flex; gap: 12px; }
.pdf-sign-slot { flex: 1 1 0; min-width: 0; text-align: center; break-inside: avoid; }
.pdf-sign-label { margin: 0; font-size: 9.5px; font-weight: 700; color: #334155; }
.pdf-sign-role { margin: 1px 0 0; font-size: 8.5px; color: #64748b; }
.pdf-sign-box { display: flex; align-items: center; justify-content: center; height: 62px; margin: 5px auto 4px; border-bottom: 1px solid #64748b; max-width: 170px; overflow: hidden; }
.pdf-sign-image { max-height: 60px; max-width: 100%; object-fit: contain; }
.pdf-sign-box-text { font-size: 8.5px; color: #475569; line-height: 1.3; }
.pdf-sign-name { margin: 0; font-size: 10px; font-weight: 700; color: #1e293b; }
.pdf-sign-status { margin: 2px 0 0; font-size: 8.5px; font-weight: 600; color: #475569; }
.pdf-sign-reason { margin: 2px 0 0; font-size: 8.5px; color: #b91c1c; line-height: 1.35; }
.pdf-qr { flex: 0 0 auto; text-align: center; }
.pdf-qr-box { display: inline-block; padding: 4px; border: 1px solid #cbd5e1; border-radius: 6px; background: #ffffff; }
.pdf-qr-image { width: 86px; height: 86px; display: block; }
.pdf-qr-caption { margin: 3px 0 0; font-size: 8px; line-height: 1.3; color: #64748b; }
.pdf-snapshot-meta { display: flex; justify-content: space-between; gap: 12px; margin-top: 14px; padding-top: 6px; border-top: 1px solid #e2e8f0; font-size: 8.5px; color: #64748b; }
.pdf-verify-url { margin: 4px 0 0; font-size: 8px; color: #64748b; word-break: break-all; }
.pdf-footer { margin-top: 10px; padding-top: 6px; border-top: 1px solid #e2e8f0; font-size: 8.5px; line-height: 1.5; color: #64748b; white-space: pre-line; }
.pdf-endnote { margin: 4px 0 0; font-size: 8.5px; font-style: italic; line-height: 1.45; color: #64748b; white-space: pre-line; }
.pdf-printed-meta { margin: 8px 0 0; font-size: 8px; color: #94a3b8; }
.watermark { position: fixed; left: 0; right: 0; z-index: 9999; text-align: center; transform: rotate(-32deg); font-size: 88px; font-weight: 900; letter-spacing: 10px; opacity: 0.13; pointer-events: none; color: #0f172a; }
.watermark-0 { top: 31%; }
.watermark-1 { top: 49%; }
.watermark-2 { top: 67%; }
.watermark-danger { color: #b91c1c; opacity: 0.2; }
.watermark-copy { color: #0f172a; opacity: 0.13; }
</style>
</head>
<body>
<div class="pdf-page">
  <div class="pdf-content">
    {{if .Layout.ShowCompanyHeader}}
    <header class="pdf-header">
      <div class="pdf-brand">
        {{if .Layout.ShowLogo}}<div class="pdf-logo">{{.CompanyInitial}}</div>{{end}}
        <div>
          <h1 class="pdf-company-name">{{.CompanyName}}</h1>
          {{if .CompanyLegalName}}<p class="pdf-company-legal">{{.CompanyLegalName}}</p>{{end}}
          <div class="pdf-company-meta">
            {{if .CompanyAddress}}<div>{{.CompanyAddress}}</div>{{end}}
            {{if .CompanyContact}}<div>{{.CompanyContact}}</div>{{end}}
          </div>
        </div>
      </div>
      {{if .OutletName}}
      <div class="pdf-outlet">
        <p class="pdf-outlet-label">Cabang</p>
        <p class="pdf-outlet-name">{{.OutletName}}</p>
        {{if .OutletAddress}}<p class="pdf-outlet-address">{{.OutletAddress}}</p>{{end}}
      </div>
      {{end}}
    </header>
    {{end}}
    {{if .HasHeaderText}}<p class="pdf-header-text">{{.HeaderText}}</p>{{end}}
    <section class="pdf-title-block">
      <h2 class="pdf-title">{{.Title}}</h2>
      {{if .HasSubtitle}}<p class="pdf-subtitle">{{.Subtitle}}</p>{{end}}
      <div class="pdf-meta-ribbon">
        <span><span class="pdf-ribbon-strong">Nomor:</span> {{.DocumentNumber}}</span>
        <span><span class="pdf-ribbon-strong">Tanggal:</span> {{.DocumentDateText}}</span>
        <span><span class="pdf-ribbon-strong">Status:</span> {{.StatusLabel}}</span>
        {{if .ShowVersion}}<span><span class="pdf-ribbon-strong">Versi Template:</span> {{.TemplateVersion}}</span>{{end}}
      </div>
    </section>
    {{if .HasBodyIntro}}<p class="pdf-intro">{{.BodyIntroText}}</p>{{end}}
    {{if .Counterparty}}
    <section class="pdf-party">
      <p class="pdf-party-label">Pihak Terkait</p>
      <p class="pdf-party-name">{{.Counterparty.Name}}</p>
      <div class="pdf-party-meta">
        {{if .Counterparty.Address}}<div>{{.Counterparty.Address}}</div>{{end}}
        {{if .Counterparty.Contact}}<div>{{.Counterparty.Contact}}</div>{{end}}
      </div>
    </section>
    {{end}}
    {{if .MetaFields}}
    <section class="pdf-meta-grid">
      {{range .MetaFields}}
      <div class="pdf-meta-item">
        <p class="pdf-meta-label">{{.Label}}</p>
        <p class="pdf-meta-value">{{.Value}}</p>
      </div>
      {{end}}
    </section>
    {{end}}
    {{if .ShowPhoto}}
    <figure class="pdf-photo">
      {{if .PhotoDataURL}}<img src="{{.PhotoDataURL}}" alt="Foto dokumen" class="pdf-photo-img">{{else}}<div class="pdf-photo-placeholder">Foto lampiran tidak tersedia</div>{{end}}
    </figure>
    {{end}}
    {{range .Sections}}
    <section class="pdf-block">
      {{if .HasTitle}}<h3 class="pdf-block-title">{{.Title}}</h3>{{end}}
      {{if .HasText}}<p class="pdf-block-text">{{.Text}}</p>{{end}}
      {{if .Fields}}
      <div class="pdf-fields">
        {{range .Fields}}
        <div class="pdf-field">
          <p class="pdf-field-label">{{.Label}}</p>
          <p class="pdf-field-value">{{.Value}}</p>
        </div>
        {{end}}
      </div>
      {{end}}
      {{if .HasColumn}}
      <table class="pdf-table">
        <thead>
          <tr>
            {{range .Columns}}<th class="{{.Align}}">{{.Label}}</th>{{end}}
          </tr>
        </thead>
        <tbody>
          {{range .Rows}}
          <tr>
            {{range .}}<td class="{{.Class}}">{{.Text}}</td>{{end}}
          </tr>
          {{end}}
          {{if .Empty}}
          <tr><td class="empty-cell" colspan="{{.EmptyColSpan}}">Tidak ada rincian.</td></tr>
          {{end}}
        </tbody>
      </table>
      {{end}}
    </section>
    {{end}}
    {{if .HasColumn}}
    <section class="pdf-block">
      <table class="pdf-table">
        <thead>
          <tr>
            {{range .Columns}}<th class="{{.Align}}">{{.Label}}</th>{{end}}
          </tr>
        </thead>
        <tbody>
          {{range .Rows}}
          <tr>
            {{range .}}<td class="{{.Class}}">{{.Text}}</td>{{end}}
          </tr>
          {{end}}
          {{if .EmptyRows}}
          <tr><td class="empty-cell" colspan="{{.EmptyColSpan}}">Tidak ada rincian.</td></tr>
          {{end}}
        </tbody>
      </table>
    </section>
    {{end}}
    {{if .Totals}}
    <section class="pdf-totals">
      <div class="pdf-totals-box">
        {{range $i, $t := .Totals}}
        <div class="pdf-total-row{{if eq $i (lastIndex $.Totals)}} pdf-total-row-final{{end}}">
          <span>{{$t.Label}}</span>
          <span>{{$t.Value}}</span>
        </div>
        {{end}}
      </div>
    </section>
    {{end}}
    {{if .HasNotes}}
    <section class="pdf-notes">
      <p class="pdf-block-title">Catatan</p>
      <p class="pdf-block-text">{{.Notes}}</p>
    </section>
    {{end}}
    {{if .HasBodyClosing}}<p class="pdf-intro">{{.BodyClosingText}}</p>{{end}}
    {{if .IsNeedConsent}}
    <section class="pdf-consent">
      <h3 class="pdf-block-title">{{if .ConsentTitle}}{{.ConsentTitle}}{{else}}Pernyataan Persetujuan{{end}}</h3>
      <p class="pdf-block-text">{{.ConsentText}}</p>
    </section>
    {{end}}
    <div class="pdf-sign-area">
      <div class="pdf-sign-grid">
        {{if .HasSignBlock}}
        {{range .Signatories}}
        <div class="pdf-sign-slot">
          <p class="pdf-sign-label">{{.Label}}</p>
          {{if .Role}}<p class="pdf-sign-role">{{.Role}}</p>{{end}}
          <div class="pdf-sign-box">
            {{if .ShowImage}}<img src="{{.ImageData}}" alt="Tanda tangan {{.Label}}" class="pdf-sign-image">{{else if .BoxText}}<span class="pdf-sign-box-text">{{.BoxText}}</span>{{end}}
          </div>
          {{if .HasName}}<p class="pdf-sign-name">{{.Name}}</p>{{end}}
          <p class="pdf-sign-status">{{.StatusText}}</p>
          {{if .Reason}}<p class="pdf-sign-reason">{{.Reason}}</p>{{end}}
        </div>
        {{end}}
        {{end}}
      </div>
      {{if .ShowQR}}
      <div class="pdf-qr">
        <div class="pdf-qr-box"><img src="{{.QRDataURL}}" alt="Kode verifikasi dokumen" class="pdf-qr-image"></div>
        <p class="pdf-qr-caption">Pindai untuk verifikasi<br>keaslian dokumen</p>
      </div>
      {{end}}
    </div>
    {{if .HasSnapshot}}
    <div class="pdf-snapshot-meta">
      <span>Sidik jari dokumen: {{.Snapshot.FingerprintShort}}</span>
      <span>Dibekukan {{.Snapshot.IssuedAtText}} · status {{.Snapshot.StatusLabel}}</span>
    </div>
    {{end}}
    {{if .VerificationURL}}<p class="pdf-verify-url">Verifikasi publik: {{.VerificationURL}}</p>{{end}}
    {{if .HasFooter}}<footer class="pdf-footer">{{.FooterText}}</footer>{{end}}
    {{if .HasEndNote}}<p class="pdf-endnote">{{.EndNoteText}}</p>{{end}}
    {{if .ShowPrintedMeta}}<p class="pdf-printed-meta">{{.PrintedMeta}}</p>{{end}}
  </div>
  {{range $i, $w := .Watermarks}}<div class="watermark watermark-{{$i}} {{$w.Class}}" aria-hidden="true">{{$w.Text}}</div>{{end}}
</div>
</body>
</html>
`
