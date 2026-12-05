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
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || strings.TrimSpace(req.EffectiveFrom) == "" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "employee_id, outlet_id, dan effective_from wajib diisi")
	}
	if req.WorkDaysPerWeek < 1 || req.WorkDaysPerWeek > 7 {
		return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days_per_week harus 1-7")
	}
	if len(req.WorkDays) != int(req.WorkDaysPerWeek) {
		return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "Jumlah work_days harus sama dengan work_days_per_week")
	}
	seen := map[int16]bool{}
	for _, d := range req.WorkDays {
		if d < 0 || d > 6 { return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days hanya boleh 0-6 (Minggu-Sabtu)") }
		if seen[d] { return domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "work_days tidak boleh duplikat") }
		seen[d] = true
	}
	return nil
}

func (s *EmployeeScheduleConfigService) Create(ctx context.Context, req domain.UpsertEmployeeScheduleConfigRequest, actor AuditActor) (*domain.EmployeeScheduleConfig, error) {
	if err := validateEmpSched(req); err != nil { return nil, err }
	res, err := s.repo.Create(ctx, req)
	if err != nil { return nil, err }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_SCHEDULE_CONFIG", res.ID, &res.EmployeeID, "CREATED", actor, nil, res, nil); err != nil { return nil, err }
	return res, nil
}
func (s *EmployeeScheduleConfigService) Update(ctx context.Context, id string, req domain.UpsertEmployeeScheduleConfigRequest, actor AuditActor) (*domain.EmployeeScheduleConfig, error) {
	if err := validateEmpSched(req); err != nil { return nil, err }
	oldList, _ := s.repo.List(ctx, &req.EmployeeID, nil)
	var old *domain.EmployeeScheduleConfig
	for i := range oldList { if oldList[i].ID == id { old = &oldList[i]; break } }
	res, err := s.repo.Update(ctx, id, req)
	if err != nil { return nil, err }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_SCHEDULE_CONFIG", res.ID, &res.EmployeeID, "UPDATED", actor, old, res, nil); err != nil { return nil, err }
	return res, nil
}
func (s *EmployeeScheduleConfigService) Delete(ctx context.Context, id string, actor AuditActor) error {
	// best effort old lookup
	res, err := s.repo.List(ctx, nil, nil)
	var old *domain.EmployeeScheduleConfig
	if err == nil { for i := range res { if res[i].ID == id { old = &res[i]; break } } }
	if err := s.repo.Delete(ctx, id); err != nil { return err }
	var empID *string
	if old != nil { empID = &old.EmployeeID }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_SCHEDULE_CONFIG", id, empID, "DELETED", actor, old, nil, nil); err != nil { return err }
	return nil
}
