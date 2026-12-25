package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var ErrNotFound = errors.New("dokumen sumber tidak ditemukan")

// Provider fetches and normalizes one source document type.
type Provider interface {
	DocType() string
	RequiredPermission() string
	FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, actor domain.ActorContext) (*domain.NormalizedDocumentData, error)
}

// Registry maps document type codes to their providers.
type Registry struct {
	providers map[string]Provider
}

func NewRegistry() *Registry {
	r := &Registry{providers: map[string]Provider{}}
	for _, p := range []Provider{
		itemRequestProvider{}, stockTransferProvider{}, purchaseRequestProvider{},
		purchaseOrderProvider{}, goodsReceiptProvider{}, vendorBillGoodsProvider{},
		vendorBillFreightProvider{}, vendorBillPaymentProvider{}, debitNoteProvider{},
		deliveryShipmentProvider{}, stockWriteOffProvider{}, journalEntryProvider{},
		catalogSKUSheetProvider{}, catalogPriceListProvider{},
		leaveRequestProvider{}, attendancePermitProvider{},
		employeeProfileProvider{}, employeeAppraisalProvider{}, disciplinaryLetterProvider{},
		offboardingClearanceProvider{}, terminationLetterProvider{}, experienceCertificateProvider{},
	} {
		r.providers[p.DocType()] = p
	}
	return r
}

func (r *Registry) Get(docType string) (Provider, bool) {
	p, ok := r.providers[strings.ToUpper(strings.TrimSpace(docType))]
	return p, ok
}

func (r *Registry) All() []Provider {
	out := make([]Provider, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p)
	}
	return out
}

// -----------------------------------------------------------------------------
// Shared helpers
// -----------------------------------------------------------------------------

var statusLabels = map[string]string{
	"DRAFT": "Draf", "SUBMITTED": "Diajukan", "APPROVED": "Disetujui",
	"REJECTED": "Ditolak", "CANCELLED": "Dibatalkan", "CLOSED": "Ditutup",
	"RECEIVED": "Diterima", "INSPECTED": "Diperiksa", "RETURNED_PARTIAL": "Retur Sebagian",
	"PARTIALLY_RECEIVED": "Diterima Sebagian", "COMPLETED": "Selesai",
	"IN_TRANSIT": "Dalam Perjalanan", "REQUESTED": "Diminta", "MANIFESTED": "Dimanifest",
	"DISPATCHED": "Diberangkatkan", "DELIVERED": "Terkirim", "PARTIALLY_FULFILLED": "Terpenuhi Sebagian",
	"FULFILLED": "Terpenuhi", "PROCESSING": "Diproses", "VALIDATED_BY_MANAGER": "Divalidasi Kepala Cabang",
	"PARTIALLY_ORDERED": "Dipesan Sebagian", "ORDERED": "Dipesan",
	"UNPAID": "Belum Dibayar", "PARTIALLY_PAID": "Dibayar Sebagian", "PAID": "Lunas",
	"VOIDED": "Dibatalkan", "POSTED": "Tercatat", "ISSUED_TO_VENDOR": "Diterbitkan ke Vendor",
	"ACCEPTED_BY_VENDOR": "Diterima Vendor", "DISPUTED": "Dispute", "REJECTED_BY_VENDOR": "Ditolak Vendor",
	"PENDING": "Menunggu", "ACTIVE": "Aktif", "INACTIVE": "Nonaktif",
}

func statusLabel(status string) string {
	s := strings.ToUpper(strings.TrimSpace(status))
	if label, ok := statusLabels[s]; ok {
		return label
	}
	if s == "" {
		return "-"
	}
	parts := strings.Split(strings.ToLower(s), "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

var monthNames = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
var monthShort = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func formatDateShort(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), monthShort[int(t.Month())-1], t.Year())
}

func formatDateLong(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), monthNames[int(t.Month())-1], t.Year())
}

func formatDateShortPtr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "-"
	}
	return formatDateShort(*t)
}

func formatDateString(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		return formatDateShort(parsed)
	}
	return raw
}

func formatDateLongString(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		return formatDateLong(parsed)
	}
	return raw
}

func dec(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return d
}

func decPtrString(raw *string) decimal.Decimal {
	if raw == nil {
		return decimal.Zero
	}
	return dec(*raw)
}

func formatIDR(d decimal.Decimal) string {
	rounded := d.Round(2)
	negative := rounded.IsNegative()
	if negative {
		rounded = rounded.Neg()
	}
	whole, frac := rounded.QuoRem(decimal.NewFromInt(1), 0)
	intPart := whole.StringFixed(0)
	var b strings.Builder
	for i, ch := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	out := "Rp " + b.String()
	fracStr := frac.StringFixed(2)
	if fracStr != "0.00" && fracStr != "00" {
		// QuoRem returns fractional part in whole? Use original rounded string instead.
	}
	_ = fracStr
	// Compute fractional part from the decimal string reliably.
	decStr := rounded.StringFixed(2)
	parts := strings.SplitN(decStr, ".", 2)
	if len(parts) == 2 && parts[1] != "00" {
		out += "," + strings.TrimRight(parts[1], "0")
	}
	if negative {
		out = "-" + out
	}
	return out
}

func formatQty(d decimal.Decimal) string {
	s := d.StringFixed(4)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

func formatQtyStr(raw string) string { return formatQty(dec(raw)) }

func strVal(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "-"
	}
	return s
}

func nullableStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func fetchCompany(ctx context.Context, q dbtx.DBTX, id int) (domain.PartyBlock, error) {
	var p domain.PartyBlock
	var legal, taxID *string
	err := q.QueryRow(ctx, `SELECT COALESCE(name,''), COALESCE(code,''), legal_name, tax_id_number
		FROM master.companies WHERE id = $1`, id).Scan(&p.Name, &p.Code, &legal, &taxID)
	if err != nil {
		return p, fmt.Errorf("ambil perusahaan: %w", err)
	}
	p.LegalName = nullableStr(legal)
	p.TaxID = nullableStr(taxID)
	return p, nil
}

func fetchOutlet(ctx context.Context, q dbtx.DBTX, id int) (domain.PartyBlock, error) {
	var p domain.PartyBlock
	var address, phone, email *string
	err := q.QueryRow(ctx, `SELECT COALESCE(name,''), COALESCE(code,''), address, phone, email
		FROM master.outlets WHERE id = $1`, id).Scan(&p.Name, &p.Code, &address, &phone, &email)
	if err != nil {
		return p, fmt.Errorf("ambil cabang: %w", err)
	}
	p.Address = nullableStr(address)
	p.Phone = nullableStr(phone)
	p.Email = nullableStr(email)
	return p, nil
}

func fetchVendor(ctx context.Context, q dbtx.DBTX, id int) (domain.PartyBlock, error) {
	var p domain.PartyBlock
	var address, phone, email, taxID *string
	err := q.QueryRow(ctx, `SELECT COALESCE(name,''), COALESCE(vendor_code,''), address, phone, email, tax_id_number
		FROM master.vendors WHERE id = $1`, id).Scan(&p.Name, &p.Code, &address, &phone, &email, &taxID)
	if err != nil {
		return p, fmt.Errorf("ambil vendor: %w", err)
	}
	p.Address = nullableStr(address)
	p.Phone = nullableStr(phone)
	p.Email = nullableStr(email)
	p.TaxID = nullableStr(taxID)
	return p, nil
}

func fetchUserName(ctx context.Context, q dbtx.DBTX, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	var name string
	if err := q.QueryRow(ctx, `SELECT COALESCE(full_name, username, '') FROM iam.users WHERE id = $1::uuid`, id).Scan(&name); err != nil {
		return ""
	}
	return name
}

func commonPlaceholders(data *domain.NormalizedDocumentData, counterparty string) map[string]string {
	ph := map[string]string{
		"document_number":     data.DocumentNumber,
		"document_date":       formatDateShort(data.DocumentDate),
		"document_date_long":  formatDateLong(data.DocumentDate),
		"status":              data.StatusLabel,
		"company_name":        data.Company.Name,
		"company_legal_name":  data.Company.LegalName,
		"company_address":     data.Company.Address,
		"outlet_name":         data.Outlet.Name,
		"outlet_address":      data.Outlet.Address,
		"counterparty_name":   counterparty,
		"notes":               data.Notes,
	}
	return ph
}

func mapColumns(defs ...domain.ColumnDef) []domain.ColumnDef { return defs }

func col(key, label string, align ...string) domain.ColumnDef {
	c := domain.ColumnDef{Key: key, Label: label}
	if len(align) > 0 {
		c.Align = align[0]
	}
	return c
}

func lv(label, value string) domain.LabelValue {
	return domain.LabelValue{Label: label, Value: strVal(value)}
}

func itemNameExpr(productAlias, ingredientAlias, deviceAlias string) string {
	return fmt.Sprintf("COALESCE(%s.name, %s.name, NULLIF(%s.device_name,''), '-')", productAlias, ingredientAlias, deviceAlias)
}
