package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func (s *Service) ListClinicalLogs(ctx context.Context, f domain.ClinicalWasteLogFilter) (*domain.PageResult[domain.ClinicalWasteLogRow], error) {
	items, total, summary, err := s.repo.ListClinicalLogs(ctx, s.repo.DB(), f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		enrichClinicalLog(&items[i])
	}
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return &domain.PageResult[domain.ClinicalWasteLogRow]{Items: items, Total: total, Page: page, Limit: limit, Summary: summary}, nil
}

func (s *Service) GetClinicalLog(ctx context.Context, id string) (*domain.ClinicalWasteLogRow, error) {
	row, err := s.repo.GetClinicalLog(ctx, s.repo.DB(), id)
	if err != nil {
		return nil, err
	}
	enrichClinicalLog(row)
	return row, nil
}

func enrichClinicalLog(row *domain.ClinicalWasteLogRow) {
	row.StatusLabel = labelOr(clinicalStatusLabels, row.Status, row.Status)
	row.SourceTypeLabel = labelOr(sourceTypeLabels, row.SourceType, row.SourceType)
	row.ContainerTypeLabel = labelOr(containerTypeLabels, row.ContainerType, row.ContainerType)
	row.HazardLabel = labelOr(hazardLabels, row.HazardLabel, row.HazardLabel)
}

func (s *Service) CreateClinicalLog(ctx context.Context, input domain.ClinicalWasteLogInput, actorID string) (string, error) {
	if input.OutletID <= 0 {
		return "", fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	if input.WasteTypeID <= 0 {
		return "", fmt.Errorf("%w: jenis limbah wajib dipilih", ErrInvalidInput)
	}
	if input.WeightKilogram.LessThanOrEqual(decimal.Zero) {
		return "", fmt.Errorf("%w: berat timbulan harus lebih dari nol", ErrInvalidInput)
	}
	if strings.TrimSpace(input.SourceType) == "" {
		input.SourceType = "MANUAL_TPS_ENTRY"
	}
	var id string
	err := withTx(ctx, s.repo, func(tx pgx.Tx) error {
		companyID, err := s.repo.OutletCompany(ctx, tx, input.OutletID)
		if err != nil {
			return err
		}
		input.CompanyID = companyID
		id, err = s.RecordClinicalWaste(ctx, tx, input, actorID)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) UpdateClinicalLog(ctx context.Context, id string, input domain.ClinicalWasteLogInput, actorID string) error {
	if input.WeightKilogram.LessThanOrEqual(decimal.Zero) {
		return fmt.Errorf("%w: berat timbulan harus lebih dari nol", ErrInvalidInput)
	}
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetClinicalLog(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "STORED_IN_TPS" {
			return fmt.Errorf("%w: hanya timbulan yang masih tersimpan di TPS dapat diubah", ErrInvalidState)
		}
		input.CompanyID = row.CompanyID
		input.OutletID = row.OutletID
		if input.WasteTypeID <= 0 {
			input.WasteTypeID = row.WasteTypeID
		}
		if input.GeneratedAt == nil {
			generatedAt := row.GeneratedAt
			input.GeneratedAt = &generatedAt
		}
		if strings.TrimSpace(input.ContainerType) == "" {
			input.ContainerType = row.ContainerType
		}
		if input.ContainerCount <= 0 {
			input.ContainerCount = row.ContainerCount
		}
		if err := s.repo.UpdateClinicalLog(ctx, tx, id, input); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "CLINICAL_WASTE_LOG", id, "UPDATE", actorID, &row.OutletID, nil,
			map[string]any{"weight_kilogram": row.WeightKilogram.String(), "container_count": row.ContainerCount},
			map[string]any{
				"document_number": row.WasteLogNumber,
				"weight_kilogram": input.WeightKilogram.String(),
				"container_count": input.ContainerCount,
			})
	})
}

func (s *Service) DeleteClinicalLog(ctx context.Context, id, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetClinicalLog(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.DeleteClinicalLog(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "CLINICAL_WASTE_LOG", id, "DELETE", actorID, &row.OutletID, nil,
			map[string]any{
				"document_number": row.WasteLogNumber,
				"weight_kilogram": row.WeightKilogram.String(),
				"status":          labelOr(clinicalStatusLabels, row.Status, row.Status),
			}, nil)
	})
}

func (s *Service) AvailableLogs(ctx context.Context, outletID int) ([]domain.ClinicalWasteLogRow, error) {
	if outletID <= 0 {
		return nil, fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	items, err := s.repo.AvailableLogs(ctx, s.repo.DB(), outletID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		enrichClinicalLog(&items[i])
	}
	return items, nil
}
