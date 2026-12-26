package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	documentspdf "github.com/username/project-erp/backend/internal/modules/documents/pdf"
)

var (
	// ErrPDFUnavailable indicates the Gotenberg sidecar cannot be reached or is busy.
	ErrPDFUnavailable = errors.New("layanan pembuat PDF tidak tersedia")
	// ErrPDFTimeout indicates PDF conversion exceeded its deadline.
	ErrPDFTimeout = errors.New("pembuatan PDF melebihi batas waktu")
	// ErrPDFPayloadTooLarge indicates Gotenberg rejected the payload size.
	ErrPDFPayloadTooLarge = errors.New("dokumen terlalu besar untuk dibuat PDF")
	// ErrPDFBadGateway indicates Gotenberg returned an invalid response or non-PDF.
	ErrPDFBadGateway = errors.New("gagal membuat PDF dokumen")
)

// PDFExportOptions controls the on-the-fly PDF export request.
type PDFExportOptions struct {
	Mode      string
	Copy      *bool
	IPHash    string
	UserAgent string
}

// PDFExportResult is the rendered PDF binary plus safe download metadata.
type PDFExportResult struct {
	PDF                 []byte
	Filename            string
	IsCopy              bool
	WatermarkSalinan    bool
	WatermarkDibatalkan bool
	WatermarkDigantikan bool
}

// RenderPDF renders the same authorized document payload as Render and
// converts the printable HTML to PDF via the isolated Gotenberg sidecar.
// Audit DOWNLOAD_PDF is written only after a successful conversion.
func (s *Service) RenderPDF(ctx context.Context, actor domain.ActorContext, docTypeCode, sourceRef string, opts PDFExportOptions) (*PDFExportResult, error) {
	resp, err := s.Render(ctx, actor, docTypeCode, sourceRef, opts.Mode)
	if err != nil {
		return nil, err
	}
	actor = s.resolveActor(ctx, actor)

	autoCopy := resp.IsCopy || (resp.SnapshotMeta != nil && resp.SnapshotMeta.PrintCount > 0)
	if !autoCopy {
		if prior, err := s.repo.HasPriorPrintOrDownload(ctx, s.repo.DB(), resp.DocumentType.Code, sourceRef); err == nil && prior {
			autoCopy = true
		}
	}
	isCopy := autoCopy
	if opts.Copy != nil && *opts.Copy {
		isCopy = true
	}
	// ?copy=false can never strip auto SALINAN or mandatory revocation stamps.

	status := ""
	if resp.SnapshotMeta != nil {
		status = strings.ToUpper(strings.TrimSpace(resp.SnapshotMeta.VerificationStatus))
	}
	marks := documentspdf.Watermarks{
		Salinan:    isCopy,
		Dibatalkan: status == "REVOKED",
		Digantikan: status == "SUPERSEDED",
	}

	input := s.buildPDFRenderInput(ctx, resp, marks)
	html, err := documentspdf.RenderHTML(input)
	if err != nil {
		return nil, ErrPDFBadGateway
	}
	layout := documentspdf.ParseLayout(resp.ResolvedTemplate.LayoutConfig)
	footer := documentspdf.BuildFooterHTML(input)

	if s.pdfClient == nil {
		return nil, ErrPDFUnavailable
	}
	pdfBytes, err := s.pdfClient.ConvertHTML(ctx, html, documentspdf.ConvertOptions{
		PaperSize:    layout.PaperSize,
		Orientation:  layout.Orientation,
		MarginTop:    layout.MarginTop,
		MarginRight:  layout.MarginRight,
		MarginBottom: layout.MarginBottom,
		MarginLeft:   layout.MarginLeft,
		FooterHTML:   footer,
	})
	if err != nil {
		return nil, mapPDFConversionError(err)
	}

	if err := s.recordPDFDownload(ctx, actor, resp, sourceRef, opts, isCopy); err != nil {
		return nil, err
	}
	return &PDFExportResult{
		PDF:                 pdfBytes,
		Filename:            documentspdf.SanitizeFilename(resp.DocumentType.Code, resp.Data.DocumentNumber),
		IsCopy:              isCopy,
		WatermarkSalinan:    marks.Salinan,
		WatermarkDibatalkan: marks.Dibatalkan,
		WatermarkDigantikan: marks.Digantikan,
	}, nil
}

func mapPDFConversionError(err error) error {
	switch {
	case errors.Is(err, documentspdf.ErrTimeout):
		return ErrPDFTimeout
	case errors.Is(err, documentspdf.ErrPayloadTooLarge):
		return ErrPDFPayloadTooLarge
	case errors.Is(err, documentspdf.ErrUnavailable):
		return ErrPDFUnavailable
	default:
		return ErrPDFBadGateway
	}
}

func (s *Service) recordPDFDownload(ctx context.Context, actor domain.ActorContext, resp *domain.RenderResponse, sourceRef string, opts PDFExportOptions, isCopy bool) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var snapID *string
	if resp.SnapshotMeta != nil && strings.TrimSpace(resp.SnapshotMeta.ID) != "" {
		id := strings.TrimSpace(resp.SnapshotMeta.ID)
		snapID = &id
		if err := s.repo.IncrementSnapshotPrint(ctx, tx, id); err != nil {
			return err
		}
	}
	var actorPtr, ipPtr, uaPtr *string
	if strings.TrimSpace(actor.UserID) != "" {
		v := strings.TrimSpace(actor.UserID)
		actorPtr = &v
	}
	if strings.TrimSpace(opts.IPHash) != "" {
		v := strings.TrimSpace(opts.IPHash)
		ipPtr = &v
	}
	if strings.TrimSpace(opts.UserAgent) != "" {
		v := strings.TrimSpace(opts.UserAgent)
		uaPtr = &v
	}
	note := "Unduh PDF"
	ref := strings.TrimSpace(sourceRef)
	if err := s.repo.InsertAccessLog(ctx, tx, domain.AccessLogInput{
		DocumentTypeCode:  resp.DocumentType.Code,
		SourceDocumentRef: &ref,
		SnapshotID:        snapID,
		Action:            "DOWNLOAD_PDF",
		IsCopy:            isCopy,
		ActorUserID:       actorPtr,
		ActorIPHash:       ipPtr,
		UserAgent:         uaPtr,
		Notes:             &note,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// unescapeRenderedText reverses the HTML escaping applied by renderTemplate
// so html/template escapes the value exactly once into the printable PDF.
func unescapeRenderedText(s string) string {
	return strings.NewReplacer(
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&#39;", "'",
	).Replace(s)
}

func (s *Service) buildPDFRenderInput(ctx context.Context, resp *domain.RenderResponse, marks documentspdf.Watermarks) documentspdf.RenderInput {
	layout := resp.ResolvedTemplate.LayoutConfig
	if len(bytes.TrimSpace(layout)) == 0 {
		layout = []byte(`{}`)
	}
	colsCfg := resp.ResolvedTemplate.ColumnsConfig
	if len(bytes.TrimSpace(colsCfg)) == 0 {
		colsCfg = []byte(`[]`)
	}
	signs := make([]documentspdf.SignatoryInfo, 0, len(resp.ResolvedTemplate.Signatories))
	for _, sg := range resp.ResolvedTemplate.Signatories {
		signs = append(signs, documentspdf.SignatoryInfo{
			SlotKey:    sg.SlotKey,
			Label:      sg.Label,
			RoleHint:   sg.RoleHint,
			IsRequired: sg.IsRequired,
			SortOrder:  sg.SortOrder,
			SignerName: sg.SignerName,
		})
	}

	meta := make([]documentspdf.LabelValueInfo, 0, len(resp.Data.MetaFields))
	for _, m := range resp.Data.MetaFields {
		meta = append(meta, documentspdf.LabelValueInfo{Label: m.Label, Value: m.Value})
	}
	totals := make([]documentspdf.LabelValueInfo, 0, len(resp.Data.Totals))
	for _, t := range resp.Data.Totals {
		totals = append(totals, documentspdf.LabelValueInfo{Label: t.Label, Value: t.Value})
	}
	columns := make([]documentspdf.ColumnInfo, 0, len(resp.Data.Columns))
	for _, c := range resp.Data.Columns {
		columns = append(columns, documentspdf.ColumnInfo{Key: c.Key, Label: c.Label, Align: c.Align})
	}
	sections := make([]documentspdf.SectionInfo, 0, len(resp.Data.Sections))
	for _, sec := range resp.Data.Sections {
		fields := make([]documentspdf.LabelValueInfo, 0, len(sec.Fields))
		for _, f := range sec.Fields {
			fields = append(fields, documentspdf.LabelValueInfo{Label: f.Label, Value: f.Value})
		}
		secCols := make([]documentspdf.ColumnInfo, 0, len(sec.Columns))
		for _, c := range sec.Columns {
			secCols = append(secCols, documentspdf.ColumnInfo{Key: c.Key, Label: c.Label, Align: c.Align})
		}
		sections = append(sections, documentspdf.SectionInfo{
			Key: sec.Key, Title: sec.Title, Layout: sec.Layout, Fields: fields,
			Columns: secCols, Rows: sec.Rows, Text: sec.Text,
		})
	}
	var counterparty *documentspdf.PartyInfo
	if resp.Data.Counterparty != nil {
		counterparty = &documentspdf.PartyInfo{
			Name: resp.Data.Counterparty.Name, LegalName: resp.Data.Counterparty.LegalName,
			Address: resp.Data.Counterparty.Address, Phone: resp.Data.Counterparty.Phone,
			Email: resp.Data.Counterparty.Email, TaxID: resp.Data.Counterparty.TaxID,
			Contact: resp.Data.Counterparty.Contact,
		}
	}

	sigInfos := make([]documentspdf.SignatureInfo, 0, len(resp.Signatures))
	sigImages := make(map[string]string)
	for _, sg := range resp.Signatures {
		info := documentspdf.SignatureInfo{
			SlotKey: sg.SlotKey, SignerName: sg.SignerName, SignerRole: sg.SignerRole,
			SignatureStatus: sg.SignatureStatus, Notes: sg.Notes, HasImage: sg.HasImage,
		}
		if sg.CaptureMethod != nil {
			info.CaptureMethod = *sg.CaptureMethod
		}
		if sg.SignatureStatus == "SIGNED" && sg.HasImage && sg.SignatureImageKey != nil {
			if data, ok := s.loadSignatureImage(ctx, *sg.SignatureImageKey); ok {
				sigImages[sg.SlotKey] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
		sigInfos = append(sigInfos, info)
	}

	photoRef := strings.TrimSpace(resp.Data.PhotoRef)
	photoURI := ""
	if photoRef != "" {
		photoURI = s.loadPhotoDataURI(photoRef)
	}

	in := documentspdf.RenderInput{
		DocumentType: documentspdf.DocumentTypeInfo{
			Code: resp.DocumentType.Code, Name: resp.DocumentType.Name,
			DefaultRenderMode:  resp.DocumentType.DefaultRenderMode,
			IsPublicVerifiable: resp.DocumentType.IsPublicVerifiable,
		},
		Template: documentspdf.TemplateInfo{
			Title:           unescapeRenderedText(resp.ResolvedTemplate.Title),
			Subtitle:        unescapeRenderedText(resp.ResolvedTemplate.Subtitle),
			HeaderText:      unescapeRenderedText(resp.ResolvedTemplate.HeaderText),
			BodyIntroText:   unescapeRenderedText(resp.ResolvedTemplate.BodyIntroText),
			BodyClosingText: unescapeRenderedText(resp.ResolvedTemplate.BodyClosingText),
			IsNeedConsent:   resp.ResolvedTemplate.IsNeedConsent,
			ConsentTitle:    unescapeRenderedText(resp.ResolvedTemplate.ConsentTitle),
			ConsentText:     unescapeRenderedText(resp.ResolvedTemplate.ConsentText),
			FooterText:      unescapeRenderedText(resp.ResolvedTemplate.FooterText),
			EndNoteText:     unescapeRenderedText(resp.ResolvedTemplate.EndNoteText),
			IsNeedSign:      resp.ResolvedTemplate.IsNeedSign,
			LayoutConfig:    layout,
			ColumnsConfig:   colsCfg,
			Signatories:     signs,
		},
		Data: documentspdf.DataInfo{
			DocumentNumber: resp.Data.DocumentNumber,
			DocumentDate:   resp.Data.DocumentDate,
			StatusLabel:    resp.Data.StatusLabel,
			Company: documentspdf.PartyInfo{
				Name: resp.Data.Company.Name, LegalName: resp.Data.Company.LegalName,
				Address: resp.Data.Company.Address, Phone: resp.Data.Company.Phone,
				Email: resp.Data.Company.Email, TaxID: resp.Data.Company.TaxID,
				Contact: resp.Data.Company.Contact,
			},
			Outlet: documentspdf.PartyInfo{
				Name: resp.Data.Outlet.Name, LegalName: resp.Data.Outlet.LegalName,
				Address: resp.Data.Outlet.Address, Phone: resp.Data.Outlet.Phone,
				Email: resp.Data.Outlet.Email, TaxID: resp.Data.Outlet.TaxID,
				Contact: resp.Data.Outlet.Contact,
			},
			Counterparty: counterparty,
			MetaFields:   meta,
			Sections:     sections,
			Columns:      columns,
			Rows:         resp.Data.Rows,
			Totals:       totals,
			Notes:        resp.Data.Notes,
		},
		VerificationURL: resp.VerificationURL,
		Signatures:      sigInfos,
		SignatureImages: sigImages,
		PhotoRef:        photoRef,
		PhotoDataURI:    photoURI,
		Watermarks:      marks,
		GeneratedAt:     time.Now(),
	}
	if resp.SnapshotMeta != nil {
		in.Snapshot = &documentspdf.SnapshotInfo{
			TemplateVersion:    resp.SnapshotMeta.TemplateVersion,
			VerificationStatus: resp.SnapshotMeta.VerificationStatus,
			ContentSHA256:      resp.SnapshotMeta.ContentSHA256,
			IssuedAt:           resp.SnapshotMeta.IssuedAt,
			PrintCount:         resp.SnapshotMeta.PrintCount,
		}
		if strings.TrimSpace(in.VerificationURL) == "" {
			in.VerificationURL = resp.SnapshotMeta.VerificationURL
		}
	}
	return in
}

func (s *Service) loadSignatureImage(ctx context.Context, key string) ([]byte, bool) {
	key = strings.TrimSpace(key)
	if key == "" || s.store == nil {
		return nil, false
	}
	data, err := s.store.Get(ctx, key)
	if err != nil || len(data) == 0 || len(data) > 2*1024*1024 {
		return nil, false
	}
	if !bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return nil, false
	}
	return data, true
}

// loadPhotoDataURI resolves ONLY local /uploads/... references beneath the
// configured uploads root. External URLs, traversal segments, symlinks and
// non-image bytes are rejected (renderer shows a placeholder instead).
func (s *Service) loadPhotoDataURI(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || !strings.HasPrefix(ref, "/uploads/") {
		return ""
	}
	if strings.ContainsAny(ref, "\\?#%\x00") {
		return ""
	}
	rel := strings.TrimPrefix(ref, "/uploads/")
	if rel == "" || path.Clean(rel) != rel {
		return ""
	}
	segments := strings.Split(rel, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return ""
		}
		for _, r := range seg {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
			if !ok {
				return ""
			}
		}
	}
	root := strings.TrimSpace(s.uploadsRoot)
	if root == "" {
		root = "uploads"
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return ""
	}
	cur := realRoot
	for _, seg := range segments {
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return ""
		}
	}
	info, err := os.Lstat(cur)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8*1024*1024 {
		return ""
	}
	data, err := os.ReadFile(cur)
	if err != nil || len(data) == 0 {
		return ""
	}
	prefix := ""
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}):
		prefix = "data:image/png;base64,"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		prefix = "data:image/jpeg;base64,"
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		prefix = "data:image/webp;base64,"
	default:
		// Magic checks above are stricter than extension-based checks.
		return ""
	}
	return prefix + base64.StdEncoding.EncodeToString(data)
}
