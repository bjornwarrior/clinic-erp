package service

import (
	"strings"
	"testing"
	"time"

	"github.com/username/project-erp/backend/internal/modules/documents/domain"
)

func TestRenderTemplateEscapesXSS(t *testing.T) {
	subtitle := "Sub"
	tpl := &domain.DocumentTemplate{
		ID:              1,
		TemplateCode:    "T",
		Name:            "T",
		Version:         1,
		TitleTemplate:   "Dokumen {{document_number}} <script>alert('x')</script>",
		SubtitleTemplate: &subtitle,
		HeaderText:      strPtr(`<img src=x onerror="alert(1)">`),
		IsNeedSign:      true,
		Signatories: []domain.Signatory{
			{SlotKey: "pemohon", Label: "Pemohon", SignerSource: "CREATOR", IsRequired: true, SortOrder: 1},
		},
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: `<b>"001"</b>`,
		DocumentDate:   time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC),
		StatusLabel:    "Aktif",
		Company:        domain.PartyBlock{Name: `<i>PT</i>`},
		Placeholders: map[string]string{
			"document_number": `<b>"001"</b>`,
			"notes":           `<script>alert(2)</script>`,
		},
		Signatories: map[string]string{"pemohon": `<svg onload=alert(3)>`},
	}
	rendered, copyText := renderTemplate(tpl, data)
	if strings.Contains(rendered.Title, "<script>") || strings.Contains(rendered.Title, "<b>") {
		t.Fatalf("title still contains raw HTML: %s", rendered.Title)
	}
	if !strings.Contains(rendered.Title, "&lt;script&gt;") || !strings.Contains(rendered.Title, "&quot;001&quot;") {
		t.Fatalf("expected escaped placeholder values in title: %s", rendered.Title)
	}
	if strings.Contains(rendered.Title, "<script>alert") {
		t.Fatalf("static script tag not escaped: %s", rendered.Title)
	}
	if strings.Contains(rendered.HeaderText, "<img") {
		t.Fatalf("header static tag not escaped: %s", rendered.HeaderText)
	}
	// Signer names are plain data rendered as text nodes by the frontend, never
	// interpolated as HTML, so they stay human readable.
	if rendered.Signatories[0].SignerName != `<svg onload=alert(3)>` {
		t.Fatalf("signer name should stay plain text: %s", rendered.Signatories[0].SignerName)
	}
	// Copy text must stay human readable for plain text consumers.
	if !strings.Contains(copyText, "Dokumen") {
		t.Fatalf("copy text missing title: %s", copyText)
	}
}

func strPtr(s string) *string { return &s }

func TestGenerateTokenFormat(t *testing.T) {
	tok, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken: %v", err)
	}
	if len(tok) != 43 {
		t.Fatalf("token length = %d, want 43", len(tok))
	}
	if !tokenRe.MatchString(tok) {
		t.Fatalf("token %q does not match allowed regex", tok)
	}
	tok2, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken second: %v", err)
	}
	if tok == tok2 {
		t.Fatal("two generated tokens must be unique")
	}
}

func TestPublicStatusLabels(t *testing.T) {
	cases := map[string]string{
		"ACTIVE":     "Asli & Tercatat",
		"REVOKED":    "Telah Dibatalkan",
		"SUPERSEDED": "Telah Digantikan",
		"UNKNOWN":    "Tidak Dikenal",
	}
	for in, want := range cases {
		if got := publicStatusLabel(in); got != want {
			t.Errorf("publicStatusLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShortHash(t *testing.T) {
	if got := shortHash("0123456789abcdef"); got != "0123456789ab" {
		t.Fatalf("shortHash = %q", got)
	}
	if got := shortHash("abc"); got != "abc" {
		t.Fatalf("shortHash short = %q", got)
	}
}
