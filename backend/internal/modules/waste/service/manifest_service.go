package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func (s *Service) ListManifests(ctx context.Context, f domain.WasteManifestFilter) (*domain.PageResult[domain.WasteManifestRow], error) {
	items, total, summary, err := s.repo.ListManifests(ctx, s.repo.DB(), f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		enrichManifest(&items[i])
	}
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return &domain.PageResult[domain.WasteManifestRow]{Items: items, Total: total, Page: page, Limit: limit, Summary: summary}, nil
}

func (s *Service) GetManifest(ctx context.Context, id string) (*domain.WasteManifestRow, error) {
	row, err := s.repo.GetManifest(ctx, s.repo.DB(), id)
	if err != nil {
		return nil, err
	}
	enrichManifest(row)
	return row, nil
}

func enrichManifest(row *domain.WasteManifestRow) {
	row.StatusLabel = labelOr(manifestStatusLabels, row.Status, row.Status)
}

func (s *Service) transporterExists(ctx context.Context, exec interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, vendorID int) (bool, error) {
	var exists bool
	err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM master.vendors
		WHERE id = $1 AND is_active = true AND is_hazardous_waste_transporter = true)`, vendorID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("validasi transporter B3: %w", err)
	}
	return exists, nil
}

func (s *Service) CreateManifest(ctx context.Context, input domain.WasteManifestInput, actorID string) (string, error) {
	if input.OutletID <= 0 {
		return "", fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	if input.TransporterVendorID <= 0 {
		return "", fmt.Errorf("%w: transporter limbah B3 wajib dipilih", ErrInvalidInput)
	}
	if strings.TrimSpace(input.VehiclePlateNumber) == "" {
		return "", fmt.Errorf("%w: nomor polisi kendaraan wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.DriverName) == "" {
		return "", fmt.Errorf("%w: nama pengemudi wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.InternalWitnessName) == "" {
		return "", fmt.Errorf("%w: nama saksi internal wajib diisi", ErrInvalidInput)
	}
	if len(input.ClinicalWasteLogIDs) == 0 {
		return "", fmt.Errorf("%w: minimal satu timbulan TPS harus dipilih", ErrInvalidInput)
	}
	var id string
	err := withTx(ctx, s.repo, func(tx pgx.Tx) error {
		exists, err := s.transporterExists(ctx, tx, input.TransporterVendorID)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: vendor bukan transporter limbah B3 berizin", ErrInvalidInput)
		}
		number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.waste_manifests", "manifest_number", "MNF")
		if err != nil {
			return err
		}
		id, err = s.repo.InsertManifest(ctx, tx, number, input, actorID)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, logID := range input.ClinicalWasteLogIDs {
			logID = strings.TrimSpace(logID)
			if logID == "" || seen[logID] {
				continue
			}
			seen[logID] = true
			outletID, weight, containers, status, err := s.repo.LogForManifest(ctx, tx, logID)
			if err != nil {
				return err
			}
			if outletID != input.OutletID {
				return fmt.Errorf("%w: timbulan TPS berasal dari cabang berbeda", ErrInvalidInput)
			}
			if status != "STORED_IN_TPS" && status != "SCHEDULED_FOR_PICKUP" {
				return fmt.Errorf("%w: timbulan TPS sudah tidak tersedia untuk diangkut", ErrInvalidState)
			}
			if err := s.repo.AddManifestItem(ctx, tx, id, logID, weight, containers); err != nil {
				return err
			}
			if err := s.repo.UpdateLogStatus(ctx, tx, logID, "SCHEDULED_FOR_PICKUP"); err != nil {
				return err
			}
		}
		if err := s.repo.RecalculateManifestTotals(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "WASTE_MANIFEST", id, "CREATE", actorID, &input.OutletID, nil, nil,
			map[string]any{
				"document_number":      number,
				"status":               labelOr(manifestStatusLabels, "DRAFT", "DRAFT"),
				"vehicle_plate_number": input.VehiclePlateNumber,
				"driver_name":          input.DriverName,
				"item_count":           len(seen),
			})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) HandoverManifest(ctx context.Context, id string, input domain.WasteManifestHandoverInput, actorID string) error {
	if strings.TrimSpace(strVal(input.FestronikManifestNumber)) == "" {
		return fmt.Errorf("%w: nomor manifest Festronik wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.VehiclePlateNumber) == "" || strings.TrimSpace(input.DriverName) == "" || strings.TrimSpace(input.InternalWitnessName) == "" {
		return fmt.Errorf("%w: nomor polisi, pengemudi, dan saksi internal wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(strVal(input.HandoverPhotoURL)) == "" {
		return fmt.Errorf("%w: foto serah terima wajib diunggah", ErrInvalidInput)
	}
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetManifest(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.HandoverManifest(ctx, tx, id, input); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "WASTE_MANIFEST", id, "HANDOVER", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(manifestStatusLabels, "DRAFT", "DRAFT")},
			map[string]any{
				"document_number":           row.ManifestNumber,
				"festronik_manifest_number": strVal(input.FestronikManifestNumber),
				"vehicle_plate_number":      input.VehiclePlateNumber,
				"driver_name":               input.DriverName,
				"status":                    labelOr(manifestStatusLabels, "HANDED_OVER", "HANDED_OVER"),
			})
	})
}

func (s *Service) CertifyManifest(ctx context.Context, id string, input domain.WasteManifestCertifyInput, actorID string) error {
	if strings.TrimSpace(input.DestructionCertificateNumber) == "" {
		return fmt.Errorf("%w: nomor sertifikat pemusnahan wajib diisi", ErrInvalidInput)
	}
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetManifest(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.CertifyManifest(ctx, tx, id, input); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "WASTE_MANIFEST", id, "CERTIFY", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(manifestStatusLabels, "HANDED_OVER", "HANDED_OVER")},
			map[string]any{
				"document_number":                row.ManifestNumber,
				"destruction_certificate_number": input.DestructionCertificateNumber,
				"status":                         labelOr(manifestStatusLabels, "CERTIFIED_DESTROYED", "CERTIFIED_DESTROYED"),
			})
	})
}

func (s *Service) CancelManifest(ctx context.Context, id, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetManifest(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.CancelManifest(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "WASTE_MANIFEST", id, "CANCEL", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(manifestStatusLabels, "DRAFT", "DRAFT")},
			map[string]any{"document_number": row.ManifestNumber, "status": labelOr(manifestStatusLabels, "CANCELLED", "CANCELLED")})
	})
}
