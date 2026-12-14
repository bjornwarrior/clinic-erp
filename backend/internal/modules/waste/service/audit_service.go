package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func (s *Service) ListAuditLogs(ctx context.Context, f domain.AuditLogFilter) (*domain.PageResult[domain.AuditLogRow], error) {
	items, total, err := s.repo.ListAuditLogs(ctx, s.repo.DB(), f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].EntityTypeLabel = labelOr(entityTypeLabels, items[i].EntityType, items[i].EntityType)
		items[i].ActionLabel = labelOr(actionLabels, items[i].Action, items[i].Action)
	}
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return &domain.PageResult[domain.AuditLogRow]{Items: items, Total: total, Page: page, Limit: limit}, nil
}

func (s *Service) SaveCategory(ctx context.Context, id string, input domain.WasteCategoryInput, actorID string) (string, error) {
	if strings.TrimSpace(input.CategoryCode) == "" || strings.TrimSpace(input.CategoryName) == "" {
		return "", fmt.Errorf("%w: kode dan nama kategori limbah wajib diisi", ErrInvalidInput)
	}
	if input.MaxStorageDays < 1 {
		return "", fmt.Errorf("%w: masa simpan maksimal minimal 1 hari", ErrInvalidInput)
	}
	if strings.TrimSpace(input.HazardClassification) == "" {
		input.HazardClassification = "GENERAL_MEDICAL"
	}
	if strings.TrimSpace(input.DefaultUnitCode) == "" {
		input.DefaultUnitCode = "KG"
	}
	var savedID string
	err := withTx(ctx, s.repo, func(tx pgx.Tx) error {
		var oldValues any
		if id != "" {
			old, err := s.repo.CategoryByID(ctx, tx, id)
			if err != nil {
				return err
			}
			oldValues = map[string]any{
				"kode": old.CategoryCode, "nama": old.CategoryName,
				"maksimal_hari_simpan": old.MaxStorageDays, "aktif": old.IsActive,
			}
		}
		var err error
		savedID, err = s.repo.SaveCategory(ctx, tx, map[string]any{
			"category_code":        strings.TrimSpace(input.CategoryCode),
			"category_name":        strings.TrimSpace(input.CategoryName),
			"hazard_classification": strings.ToUpper(strings.TrimSpace(input.HazardClassification)),
			"max_storage_days":     input.MaxStorageDays,
			"default_unit_code":    strings.ToUpper(strings.TrimSpace(input.DefaultUnitCode)),
			"handling_instructions": input.HandlingInstructions,
			"is_active":            input.IsActive,
		}, id)
		if err != nil {
			return err
		}
		action := "CREATE"
		if id != "" {
			action = "UPDATE"
		}
		return s.repo.InsertAudit(ctx, tx, "WASTE_CATEGORY", savedID, action, actorID, nil, nil, oldValues,
			map[string]any{
				"document_number": input.CategoryCode,
				"nama":            input.CategoryName,
				"maksimal_hari_simpan": input.MaxStorageDays,
				"aktif":           input.IsActive,
			})
	})
	if err != nil {
		return "", err
	}
	return savedID, nil
}
