package service

import (
	"context"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type WorkExperienceService struct {
	repo *repository.WorkExperienceRepository
	audit *AuditService
}

func NewWorkExperienceService(repo *repository.WorkExperienceRepository, audit *AuditService) *WorkExperienceService {
	return &WorkExperienceService{repo: repo, audit: audit}
}

func (s *WorkExperienceService) List(ctx context.Context, employeeID string) ([]domain.EmployeeWorkExperience, error) {
	return s.repo.ListByEmployee(ctx, employeeID)
}
func (s *WorkExperienceService) Create(ctx context.Context, employeeID string, req domain.UpsertWorkExperienceRequest, actor AuditActor) (*domain.EmployeeWorkExperience, error) {
	if strings.TrimSpace(req.CompanyName) == "" || strings.TrimSpace(req.Position) == "" || strings.TrimSpace(req.StartDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_WORK_EXPERIENCE", "Perusahaan, posisi, dan tanggal mulai wajib diisi")
	}
	res, err := s.repo.Create(ctx, employeeID, req)
	if err != nil { return nil, err }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_WORK_EXPERIENCE", res.ID, &employeeID, "CREATED", actor, nil, res, nil); err != nil { return nil, err }
	return res, nil
}
func (s *WorkExperienceService) Update(ctx context.Context, employeeID, id string, req domain.UpsertWorkExperienceRequest, actor AuditActor) (*domain.EmployeeWorkExperience, error) {
	if strings.TrimSpace(req.CompanyName) == "" || strings.TrimSpace(req.Position) == "" || strings.TrimSpace(req.StartDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_WORK_EXPERIENCE", "Perusahaan, posisi, dan tanggal mulai wajib diisi")
	}
	// fetch old
	list, _ := s.repo.ListByEmployee(ctx, employeeID)
	var old *domain.EmployeeWorkExperience
	for i := range list { if list[i].ID == id { old = &list[i]; break } }
	res, err := s.repo.Update(ctx, employeeID, id, req)
	if err != nil { return nil, err }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_WORK_EXPERIENCE", res.ID, &employeeID, "UPDATED", actor, old, res, nil); err != nil { return nil, err }
	return res, nil
}
func (s *WorkExperienceService) Delete(ctx context.Context, employeeID, id string, actor AuditActor) error {
	list, _ := s.repo.ListByEmployee(ctx, employeeID)
	var old *domain.EmployeeWorkExperience
	for i := range list { if list[i].ID == id { old = &list[i]; break } }
	if err := s.repo.Delete(ctx, employeeID, id); err != nil { return err }
	if err := s.audit.Log(ctx, nil, "EMPLOYEE_WORK_EXPERIENCE", id, &employeeID, "DELETED", actor, old, nil, nil); err != nil { return err }
	return nil
}
