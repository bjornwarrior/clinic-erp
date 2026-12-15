package service

import (
	"context"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type EmployeeScheduleConfigService struct {
	repo  *repository.EmployeeScheduleConfigRepository
	audit *AuditService
}

func NewEmployeeScheduleConfigService(repo *repository.EmployeeScheduleConfigRepository, audit *AuditService) *EmployeeScheduleConfigService {
	return &EmployeeScheduleConfigService{repo: repo, audit: audit}
}

func (s *EmployeeScheduleConfigService) List(ctx context.Context, employeeID *string, outletID *int) ([]domain.EmployeeScheduleConfig, error) {
	return s.repo.List(ctx, employeeID, outletID)
}

func validateEmpSched(req domain.UpsertEmployeeScheduleConfigRequest) error {
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || req.WorkDaysPerWeek <= 0 || strings.TrimSpace(req.EffectiveFrom) == "" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE_CONFIG", "employee_id, outlet_id, work_days_per_week, dan effective_from wajib diisi")
	}
	if req.WorkDaysPerWeek < 1 || req.WorkDaysPerWeek > 7 {
		return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days_per_week harus 1-7")
	}
	seen := map[int16]bool{}
	for _, d := range req.WorkDays {
		if d < 0 || d > 6 {
			return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days hanya boleh 0-6 (Minggu-Sabtu)")
		}
		if seen[d] {
			return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days tidak boleh duplikat")
		}
		seen[d] = true
	}
	return nil
}

func (s *EmployeeScheduleConfigService) Create(ctx context.Context, req domain.UpsertEmployeeScheduleConfigRequest, actor AuditActor) (*domain.EmployeeScheduleConfig, error) {
	if err := validateEmpSched(req); err != nil {
		return nil, err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.Create(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Log(ctx, tx, "EMPLOYEE_SCHEDULE_CONFIG", res.ID, &res.EmployeeID, "CREATED", actor, nil, res, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeScheduleConfigService) Update(ctx context.Context, id string, req domain.UpsertEmployeeScheduleConfigRequest, actor AuditActor) (*domain.EmployeeScheduleConfig, error) {
	if err := validateEmpSched(req); err != nil {
		return nil, err
	}
	old, _ := s.repo.GetByID(ctx, id)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.Update(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Log(ctx, tx, "EMPLOYEE_SCHEDULE_CONFIG", res.ID, &res.EmployeeID, "UPDATED", actor, old, res, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeScheduleConfigService) Delete(ctx context.Context, id string, actor AuditActor) error {
	old, _ := s.repo.GetByID(ctx, id)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.Delete(ctx, tx, id); err != nil {
		return err
	}
	var empID *string
	if old != nil {
		empID = &old.EmployeeID
	}
	if err := s.audit.Log(ctx, tx, "EMPLOYEE_SCHEDULE_CONFIG", id, empID, "DELETED", actor, old, nil, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
