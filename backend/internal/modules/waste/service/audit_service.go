package service

import (
	"context"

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
