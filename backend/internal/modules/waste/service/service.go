package service

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/modules/waste/repository"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

var (
	ErrNotFound     = repository.ErrNotFound
	ErrDuplicate    = repository.ErrDuplicate
	ErrInvalidState = repository.ErrInvalidState
	ErrInvalidInput = repository.ErrInvalidInput
)

type Service struct {
	repo *repository.Repository
	// financialDebitNotes is injected at wiring time so a vendor credit
	// settlement can issue a financial debit note in the same DBTX.
	financialDebitNotes FinancialDebitNoteIssuer
	docRevoker          docrevoke.Revoker
}

// FinancialDebitNoteIssuer is implemented by the purchasing service.
type FinancialDebitNoteIssuer interface {
	CreateFinancialDebitNote(ctx context.Context, tx repository.DBTX, input domain.FinancialDebitNoteInput, actorID string) (domain.FinancialDebitNoteResult, error)
}

func (s *Service) SetDocumentRevoker(r docrevoke.Revoker) { s.docRevoker = r }

func (s *Service) revokeSnapshot(ctx context.Context, tx repository.DBTX, docType, sourceRef, reason, actorID string) error {
	if s.docRevoker == nil {
		return nil
	}
	return s.docRevoker.RevokeSnapshot(ctx, tx, docType, sourceRef, reason, actorID)
}

func New(repo *repository.Repository, issuers ...FinancialDebitNoteIssuer) *Service {
	svc := &Service{repo: repo}
	if len(issuers) > 0 {
		svc.financialDebitNotes = issuers[0]
	}
	return svc
}

// Repository exposes the underlying repository so the HTTP handler can bind
// transactions where needed. The module itself keeps all business logic in the
// service layer.
func (s *Service) Repository() *repository.Repository { return s.repo }

var writeOffReasonLabels = map[string]string{
	"EXPIRED":                     "Kedaluwarsa",
	"DAMAGED_IN_STORAGE":          "Rusak di Penyimpanan",
	"CONTAMINATED":                "Terkontaminasi",
	"OPENED_VIAL_LEFTOVER":        "Sisa Vial Terbuka",
	"RECALLED_NON_RETURNABLE":     "Penarikan Peredaran",
	"DAMAGED_IN_TRANSIT":          "Rusak dalam Perjalanan",
	"QC_REJECTED_DESTROY_ON_SITE": "Ditolak QC dan Dimusnahkan di Tempat",
	"OTHER":                       "Alasan Lain",
}

var writeOffStatusLabels = map[string]string{
	"DRAFT":     "Draf",
	"SUBMITTED": "Menunggu Persetujuan",
	"APPROVED":  "Disetujui & Dimusnahkan",
	"REJECTED":  "Ditolak",
	"CANCELLED": "Dibatalkan",
}

var clinicalStatusLabels = map[string]string{
	"STORED_IN_TPS":        "Tersimpan di TPS",
	"SCHEDULED_FOR_PICKUP": "Dijadwalkan Angkut",
	"HANDED_OVER":          "Diserahterimakan",
	"CERTIFIED_DESTROYED":  "Sertifikat Dimusnahkan",
}

var sourceTypeLabels = map[string]string{
	"STOCK_WRITE_OFF":         "Pemusnahan Stok",
	"CLINICAL_TREATMENT":      "Tindakan Klinis",
	"MANUAL_TPS_ENTRY":        "Input Manual TPS",
	"EMPTY_VIAL_COLLECTION":   "Pengumpulan Vial Bekas",
	"MANUAL":                  "Input Manual",
	"STOCK_OPNAME":            "Stock Opname",
	"DELIVERY_POD":            "Bukti Terima Pengiriman",
	"GOODS_RECEIPT_REJECTION": "Penolakan QC Penerimaan",
}

var settlementSchemeLabels = map[string]string{
	"FINANCIAL_CREDIT": "Kredit Finansial (Nota Debit)",
	"REPLACEMENT":      "Penggantian Barang",
	"INTERNAL_LOSS":    "Kerugian Internal",
}

var containerTypeLabels = map[string]string{
	"KANTONG_KUNING":     "Kantong Plastik Kuning Medis",
	"SAFETY_BOX":         "Safety Box Benda Tajam",
	"JERIGEN_KIMIA":      "Jerigen Limbah Kimia",
	"KONTAINER_TERTUTUP": "Kontainer Tertutup Vials",
}

var hazardLabels = map[string]string{
	"INFECTIOUS":             "Infeksius",
	"SHARPS":                 "Benda Tajam",
	"PHARMACEUTICAL":         "Farmasi Kedaluwarsa",
	"CONTAMINATED_PACKAGING": "Kemasan Terkontaminasi",
	"CHEMICAL":               "Bahan Kimia",
	"GENERAL_MEDICAL":        "Limbah Medis Umum",
}

var manifestStatusLabels = map[string]string{
	"DRAFT":               "Draf",
	"HANDED_OVER":         "Diserahterimakan",
	"CERTIFIED_DESTROYED": "Sertifikat Dimusnahkan",
	"CANCELLED":           "Dibatalkan",
}

var entityTypeLabels = map[string]string{
	"STOCK_WRITE_OFF":                "Pemusnahan Stok",
	"WASTE_TYPE":                     "Jenis Limbah B3",
	"CLINICAL_WASTE_LOG":             "Timbulan TPS",
	"WASTE_MANIFEST":                 "Manifest Pengangkutan B3",
	"EMPTY_CONTAINER_RECONCILIATION": "Rekonsiliasi Vial Bekas",
}

var actionLabels = map[string]string{
	"CREATE":   "Dibuat",
	"UPDATE":   "Diperbarui",
	"SUBMIT":   "Diajukan",
	"APPROVE":  "Disetujui",
	"REJECT":   "Ditolak",
	"CANCEL":   "Dibatalkan",
	"DELETE":   "Dihapus",
	"HANDOVER": "Diserahterimakan",
	"CERTIFY":  "Disertifikasi",
}

func labelOr(m map[string]string, key, fallback string) string {
	if v, ok := m[strings.ToUpper(strings.TrimSpace(key))]; ok {
		return v
	}
	if strings.TrimSpace(fallback) != "" {
		return fallback
	}
	return strings.ReplaceAll(strings.Title(strings.ToLower(strings.ReplaceAll(key, "_", " "))), "_", " ")
}

func withTx(ctx context.Context, repo *repository.Repository, fn func(tx pgx.Tx) error) error {
	tx, err := repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func roundValue(v decimal.Decimal, places int32) decimal.Decimal {
	return v.Round(places)
}

func strVal(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func parseTimePtr(raw *string) *time.Time {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return &t
	}
	if t, err := time.Parse("2006-01-02T15:04", trimmed); err == nil {
		return &t
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		return &t
	}
	return nil
}

func (s *Service) enrichOptions(out *domain.Options) {
	for i := range out.WasteTypes {
		out.WasteTypes[i].HazardLabel = labelOr(hazardLabels, out.WasteTypes[i].HazardClassification, out.WasteTypes[i].HazardClassification)
	}
}

func (s *Service) Options(ctx context.Context) (*domain.Options, error) {
	out, err := s.repo.Options(ctx)
	if err != nil {
		return nil, err
	}
	s.enrichOptions(out)
	return out, nil
}
