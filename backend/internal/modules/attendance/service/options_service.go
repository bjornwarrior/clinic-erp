package service

import (
	"context"

	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

func (s *Service) EmployeeOptions(ctx context.Context, outletID *int, search string) ([]repository.EmployeeOption, error) {
	return s.repo.ListEmployeeOptions(ctx, nil, outletID, search)
}

func (s *Service) OutletOptions(ctx context.Context) ([]repository.OutletOption, error) {
	return s.repo.ListOutletOptions(ctx, nil)
}

func (s *Service) PositionOptions(ctx context.Context) ([]repository.PositionOption, error) {
	return s.repo.ListPositionOptions(ctx, nil)
}

var _ = attdomain.Actor{}
