package service

import (
	"context"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type AuditQueryService struct {
	repo *repository.AuditRepository
}

func NewAuditQueryService(repo *repository.AuditRepository) *AuditQueryService {
	return &AuditQueryService{repo: repo}
}

func (s *AuditQueryService) List(ctx context.Context, f domain.ListHRAuditLogFilter) ([]domain.HRAuditLog, response.PaginationMeta, error) {
	return s.repo.List(ctx, f)
}
