package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type EmployeeService struct {
	repo         *repository.EmployeeRepository
	medRepo      *repository.MedicalRepository
	audit        *AuditService
	workRepo     *repository.WorkExperienceRepository
	empSchedRepo *repository.EmployeeScheduleConfigRepository
	docRevoker   docrevoke.Revoker
}

func (s *EmployeeService) SetDocumentRevoker(r docrevoke.Revoker) { s.docRevoker = r }

func (s *EmployeeService) revokeSnapshot(ctx context.Context, tx dbtx.DBTX, docType, sourceRef, reason string) error {
	if s.docRevoker == nil {
		return nil
	}
	actorID := ""
	if actor := ActorFromContext(ctx); actor.UserID != nil {
		actorID = *actor.UserID
	}
	return s.docRevoker.RevokeSnapshot(ctx, tx, docType, sourceRef, reason, actorID)
}

func NewEmployeeService(repo *repository.EmployeeRepository, medRepo *repository.MedicalRepository, audit *AuditService) *EmployeeService {
	return &EmployeeService{repo: repo, medRepo: medRepo, audit: audit}
}
func (s *EmployeeService) WithExtras(workRepo *repository.WorkExperienceRepository, empSchedRepo *repository.EmployeeScheduleConfigRepository) *EmployeeService {
	s.workRepo = workRepo
	s.empSchedRepo = empSchedRepo
	return s
}

func boolOrDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}
func _unused() {} //
func (s *EmployeeService) log(ctx context.Context, tx DBTX, entityType, entityID string, employeeID *string, action string, oldVal, newVal any) error {
	if s.audit == nil {
		return fmt.Errorf("audit service is not configured")
	}
	actor := ActorFromContext(ctx)
	return s.audit.Log(ctx, tx, entityType, entityID, employeeID, action, actor, oldVal, newVal, nil)
}

func (s *EmployeeService) ListEmployees(ctx context.Context, f domain.ListEmployeeFilter) ([]domain.Employee, response.PaginationMeta, error) {
	return s.repo.ListEmployees(ctx, f)
}

func (s *EmployeeService) GetEmployeeProfileBundle(ctx context.Context, id string) (*domain.EmployeeProfileBundle, error) {
	emp, err := s.repo.GetEmployeeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	personal, _ := s.repo.GetPersonalDetail(ctx, id)
	addresses, _ := s.repo.ListAddresses(ctx, id)
	families, _ := s.repo.ListFamilies(ctx, id)
	assignments, _ := s.repo.ListAssignments(ctx, id)
	contracts, _ := s.repo.ListContracts(ctx, &id, nil)
	medical, _ := s.medRepo.GetMedicalDetailByEmployee(ctx, id)
	certs, _ := s.medRepo.ListCertifications(ctx, id)
	edus, _ := s.medRepo.ListEducations(ctx, id)
	var workExps []domain.EmployeeWorkExperience
	var empScheds []domain.EmployeeScheduleConfig
	var pracScheds []domain.PractitionerScheduleConfig
	if s.workRepo != nil {
		workExps, _ = s.workRepo.ListByEmployee(ctx, id)
	}
	if s.empSchedRepo != nil {
		empScheds, _ = s.empSchedRepo.List(ctx, &id, nil)
	}
	pracScheds, _ = s.medRepo.ListScheduleConfigs(ctx, &id, nil)
	salaries, _ := s.repo.ListEmployeeSalaries(ctx, id)
	allowances, _ := s.repo.ListEmployeeAllowances(ctx, id)
	appraisals, _ := s.repo.ListAppraisals(ctx, id)
	disc, _ := s.repo.ListDisciplinaryActions(ctx, id)
	term, _ := s.repo.GetTerminationByEmployee(ctx, id)

	var activeSalary *domain.EmployeeSalary
	for i := range salaries {
		if salaries[i].IsActive {
			activeSalary = &salaries[i]
			break
		}
	}

	marital := "SINGLE"
	if emp.MaritalStatus != nil {
		marital = *emp.MaritalStatus
	}
	recPTKP := ComputeRecommendedPTKP(marital, families)

	return &domain.EmployeeProfileBundle{
		Employee:                    *emp,
		Personal:                    personal,
		Addresses:                   addresses,
		Families:                    families,
		RecommendedPTKP:             recPTKP,
		Assignments:                 assignments,
		Contracts:                   contracts,
		Medical:                     medical,
		Certifications:              certs,
		Educations:                  edus,
		WorkExperiences:             workExps,
		EmployeeScheduleConfigs:     empScheds,
		PractitionerScheduleConfigs: pracScheds,
		ActiveSalary:                activeSalary,
		Salaries:                    salaries,
		Allowances:                  allowances,
		Appraisals:                  appraisals,
		Disciplinary:                disc,
		Termination:                 term,
	}, nil
}

// ComputeRecommendedPTKP derives Indonesian PTKP code (TK/0..K/3) from marital status
// and up to 3 tax-dependent family members.
func ComputeRecommendedPTKP(maritalStatus string, families []domain.EmployeeFamily) string {
	dependents := 0
	for _, f := range families {
		if f.IsTaxDependent && f.Relation != "SPOUSE" {
			dependents++
		}
	}
	if dependents > 3 {
		dependents = 3
	}
	if strings.ToUpper(strings.TrimSpace(maritalStatus)) == "MARRIED" {
		return fmt.Sprintf("K/%d", dependents)
	}
	return fmt.Sprintf("TK/%d", dependents)
}

func (s *EmployeeService) UploadEmployeePhoto(ctx context.Context, employeeID string, photoType string, url string) (*domain.Employee, error) {
	if photoType != "avatar" && photoType != "formal" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_PHOTO_TYPE", "photo_type harus avatar atau formal")
	}
	old, err := s.repo.GetEmployeeByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	updated, err := s.repo.UpdateEmployeePhoto(ctx, tx, employeeID, photoType, url)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	// `logs.hr_audit_logs.entity_type` only allows registered entity types, so the
	// photo update is audited as an EMPLOYEE change (with photo_type in the values).
	if err := s.log(ctx, tx, "EMPLOYEE", employeeID, &eid, "UPDATED", map[string]any{"photo_url": old.PhotoURL, "image_url_person": old.ImageURLPerson, "photo_type": photoType}, map[string]any{"photo_url": updated.PhotoURL, "image_url_person": updated.ImageURLPerson, "photo_type": photoType, "url": url}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *EmployeeService) CreateEmployee(ctx context.Context, req domain.UpsertEmployeeRequest) (*domain.Employee, error) {
	if strings.TrimSpace(req.EmployeeNumber) == "" || strings.TrimSpace(req.FullName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_INPUT", "Nomor induk karyawan dan nama lengkap wajib diisi")
	}
	if req.CompanyID <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMPANY", "company_id wajib diisi")
	}
	if strings.TrimSpace(req.EmploymentStatus) == "" {
		req.EmploymentStatus = "ACTIVE"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateEmployee(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	eid := res.ID
	if err := s.log(ctx, tx, "EMPLOYEE", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateEmployee(ctx context.Context, id string, req domain.UpsertEmployeeRequest) (*domain.Employee, error) {
	if strings.TrimSpace(req.EmployeeNumber) == "" || strings.TrimSpace(req.FullName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_INPUT", "Nomor induk karyawan dan nama lengkap wajib diisi")
	}
	old, _ := s.repo.GetEmployeeByID(ctx, id)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateEmployee(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	eid := id
	if err := s.log(ctx, tx, "EMPLOYEE", id, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpsertPersonalDetail(ctx context.Context, employeeID string, req domain.UpsertPersonalDetailRequest) (*domain.EmployeePersonalDetail, error) {
	if _, err := s.repo.GetEmployeeByID(ctx, employeeID); err != nil {
		return nil, err
	}
	old, _ := s.repo.GetPersonalDetail(ctx, employeeID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpsertPersonalDetail(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	action := "UPDATED"
	if old == nil {
		action = "CREATED"
	}
	if err := s.log(ctx, tx, "EMPLOYEE_PERSONAL_DETAIL", employeeID, &eid, action, old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) CreateAddress(ctx context.Context, employeeID string, req domain.UpsertAddressRequest) (*domain.EmployeeAddress, error) {
	if strings.TrimSpace(req.Address) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ADDRESS", "Alamat wajib diisi")
	}
	if req.AddressType == "" {
		req.AddressType = "DOMICILE"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateAddress(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ADDRESS", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateAddress(ctx context.Context, employeeID, addressID string, req domain.UpsertAddressRequest) (*domain.EmployeeAddress, error) {
	if strings.TrimSpace(req.Address) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ADDRESS", "Alamat wajib diisi")
	}
	if req.AddressType == "" {
		req.AddressType = "DOMICILE"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateAddress(ctx, tx, employeeID, addressID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ADDRESS", addressID, &eid, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteAddress(ctx context.Context, employeeID, addressID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteAddress(ctx, tx, employeeID, addressID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ADDRESS", addressID, &eid, "DELETED", nil, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) CreateFamily(ctx context.Context, employeeID string, req domain.UpsertFamilyRequest) (*domain.EmployeeFamily, error) {
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.Relation) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_FAMILY", "Nama dan hubungan keluarga wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateFamily(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_FAMILY", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateFamily(ctx context.Context, employeeID, familyID string, req domain.UpsertFamilyRequest) (*domain.EmployeeFamily, error) {
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.Relation) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_FAMILY", "Nama dan hubungan keluarga wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateFamily(ctx, tx, employeeID, familyID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_FAMILY", familyID, &eid, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteFamily(ctx context.Context, employeeID, familyID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteFamily(ctx, tx, employeeID, familyID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_FAMILY", familyID, &eid, "DELETED", nil, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListJobPositions(ctx context.Context) ([]domain.JobPosition, error) {
	return s.repo.ListJobPositions(ctx)
}

func (s *EmployeeService) CreateJobPosition(ctx context.Context, req domain.UpsertJobPositionRequest) (*domain.JobPosition, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_POSITION", "Kode dan nama posisi wajib diisi")
	}
	if req.JobCategory == "" {
		req.JobCategory = "OPERATIONAL"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateJobPosition(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "JOB_POSITION", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateJobPosition(ctx context.Context, id int, req domain.UpsertJobPositionRequest) (*domain.JobPosition, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_POSITION", "Kode dan nama posisi wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateJobPosition(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "JOB_POSITION", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeactivateJobPosition(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateJobPosition(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "JOB_POSITION", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateJobLevel(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateJobLevel(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "JOB_LEVEL", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateEmploymentType(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateEmploymentType(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "EMPLOYMENT_TYPE", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateSalaryGrade(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateSalaryGrade(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "SALARY_GRADE", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateAllowanceType(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateAllowanceType(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "ALLOWANCE_TYPE", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateCommissionRule(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateCommissionRule(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "COMMISSION_ELIGIBILITY_RULE", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) DeactivateTerminationReason(ctx context.Context, id int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeactivateTerminationReason(ctx, tx, id); err != nil {
		return err
	}
	if err := s.log(ctx, tx, "TERMINATION_REASON", fmt.Sprint(id), nil, "DEACTIVATED", nil, map[string]any{"id": id, "is_active": false}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *EmployeeService) ListJobLevels(ctx context.Context) ([]domain.JobLevel, error) {
	return s.repo.ListJobLevels(ctx)
}

func (s *EmployeeService) CreateJobLevel(ctx context.Context, req domain.UpsertJobLevelRequest) (*domain.JobLevel, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || req.LevelOrder <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_LEVEL", "Kode, nama, dan level_order (> 0) wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateJobLevel(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "JOB_LEVEL", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateJobLevel(ctx context.Context, id int, req domain.UpsertJobLevelRequest) (*domain.JobLevel, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || req.LevelOrder <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_LEVEL", "Kode, nama, dan level_order (> 0) wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateJobLevel(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "JOB_LEVEL", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) ListEmploymentTypes(ctx context.Context) ([]domain.EmploymentType, error) {
	return s.repo.ListEmploymentTypes(ctx)
}

func (s *EmployeeService) CreateEmploymentType(ctx context.Context, req domain.UpsertEmploymentTypeRequest) (*domain.EmploymentType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMP_TYPE", "Kode dan nama ikatan kerja wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateEmploymentType(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "EMPLOYMENT_TYPE", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateEmploymentType(ctx context.Context, id int, req domain.UpsertEmploymentTypeRequest) (*domain.EmploymentType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMP_TYPE", "Kode dan nama ikatan kerja wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateEmploymentType(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "EMPLOYMENT_TYPE", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) CreateAssignment(ctx context.Context, employeeID string, req domain.UpsertAssignmentRequest) (*domain.EmployeeAssignment, error) {
	if req.OutletID <= 0 || req.PositionID <= 0 || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ASSIGNMENT", "Outlet, posisi, dan tanggal mulai efektif wajib diisi")
	}
	if req.EffectiveTo != nil && *req.EffectiveTo != "" && *req.EffectiveTo < req.EffectiveFrom {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE_RANGE", "effective_to tidak boleh lebih awal dari effective_from")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateAssignment(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ASSIGNMENT", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateAssignment(ctx context.Context, employeeID, assignmentID string, req domain.UpsertAssignmentRequest) (*domain.EmployeeAssignment, error) {
	if req.OutletID <= 0 || req.PositionID <= 0 || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ASSIGNMENT", "Outlet, posisi, dan tanggal mulai efektif wajib diisi")
	}
	if req.EffectiveTo != nil && *req.EffectiveTo != "" && *req.EffectiveTo < req.EffectiveFrom {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE_RANGE", "effective_to tidak boleh lebih awal dari effective_from")
	}
	old, _ := s.repo.GetAssignmentByID(ctx, employeeID, assignmentID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateAssignment(ctx, tx, employeeID, assignmentID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ASSIGNMENT", assignmentID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteAssignment(ctx context.Context, employeeID, assignmentID string) error {
	old, _ := s.repo.GetAssignmentByID(ctx, employeeID, assignmentID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteAssignment(ctx, tx, employeeID, assignmentID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ASSIGNMENT", assignmentID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListContracts(ctx context.Context, employeeID *string, expiringWithinDays *int) ([]domain.EmployeeContract, error) {
	return s.repo.ListContracts(ctx, employeeID, expiringWithinDays)
}

func (s *EmployeeService) CreateContract(ctx context.Context, employeeID string, req domain.UpsertContractRequest) (*domain.EmployeeContract, error) {
	if req.EmploymentTypeID <= 0 || strings.TrimSpace(req.StartDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT", "Jenis ikatan kerja dan start_date wajib diisi")
	}
	if req.EndDate != nil && *req.EndDate != "" && *req.EndDate < req.StartDate {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT_DATES", "end_date kontrak tidak boleh lebih awal dari start_date")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateContract(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CONTRACT", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateContract(ctx context.Context, employeeID, contractID string, req domain.UpsertContractRequest) (*domain.EmployeeContract, error) {
	if req.EmploymentTypeID <= 0 || strings.TrimSpace(req.StartDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT", "Jenis ikatan kerja dan start_date wajib diisi")
	}
	if req.EndDate != nil && *req.EndDate != "" && *req.EndDate < req.StartDate {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT_DATES", "end_date kontrak tidak boleh lebih awal dari start_date")
	}
	old, _ := s.repo.GetContractByID(ctx, employeeID, contractID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateContract(ctx, tx, employeeID, contractID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CONTRACT", contractID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteContract(ctx context.Context, employeeID, contractID string) error {
	old, _ := s.repo.GetContractByID(ctx, employeeID, contractID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteContract(ctx, tx, employeeID, contractID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CONTRACT", contractID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListSalaryGrades(ctx context.Context) ([]domain.SalaryGrade, error) {
	return s.repo.ListSalaryGrades(ctx)
}

func (s *EmployeeService) CreateSalaryGrade(ctx context.Context, req domain.UpsertSalaryGradeRequest) (*domain.SalaryGrade, error) {
	if strings.TrimSpace(req.Code) == "" || req.MinSalary.LessThan(decimal.Zero) || req.MaxSalary.LessThan(req.MinSalary) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY_GRADE", "Kode grade dan rentang min/max gaji tidak valid")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateSalaryGrade(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "SALARY_GRADE", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateSalaryGrade(ctx context.Context, id int, req domain.UpsertSalaryGradeRequest) (*domain.SalaryGrade, error) {
	if strings.TrimSpace(req.Code) == "" || req.MinSalary.LessThan(decimal.Zero) || req.MaxSalary.LessThan(req.MinSalary) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY_GRADE", "Kode grade dan rentang min/max gaji tidak valid")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateSalaryGrade(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "SALARY_GRADE", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) CreateEmployeeSalary(ctx context.Context, employeeID string, req domain.UpsertEmployeeSalaryRequest) (*domain.EmployeeSalary, error) {
	if req.BasicSalary.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY", "Nominal gaji pokok dan tanggal efektif wajib diisi")
	}

	var softWarning *string
	if req.SalaryGradeID != nil && *req.SalaryGradeID > 0 {
		if grade, err := s.repo.GetSalaryGradeByID(ctx, *req.SalaryGradeID); err == nil && grade != nil {
			if req.BasicSalary.LessThan(grade.MinSalary) || req.BasicSalary.GreaterThan(grade.MaxSalary) {
				msg := fmt.Sprintf("Peringatan: gaji pokok (%s) berada di luar rentang grade %s (%s - %s)",
					req.BasicSalary.StringFixed(0), grade.Code, grade.MinSalary.StringFixed(0), grade.MaxSalary.StringFixed(0))
				softWarning = &msg
			}
		}
	}

	prevActive := []domain.EmployeeSalary{}
	if boolOrDefault(req.IsActive, true) {
		if rows, err := s.repo.ListEmployeeSalaries(ctx, employeeID); err == nil {
			for _, r := range rows {
				if r.IsActive {
					prevActive = append(prevActive, r)
				}
			}
		}
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateEmployeeSalary(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	for _, old := range prevActive {
		oldCopy := old
		if err := s.log(ctx, tx, "EMPLOYEE_SALARY", oldCopy.ID, &eid, "DEACTIVATED", oldCopy, map[string]any{"id": oldCopy.ID, "is_active": false, "deactivated_by_new_salary": res.ID}); err != nil {
			return nil, err
		}
	}
	if err := s.log(ctx, tx, "EMPLOYEE_SALARY", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	res.SoftWarning = softWarning
	return res, nil
}

func (s *EmployeeService) UpdateEmployeeSalary(ctx context.Context, employeeID, salaryID string, req domain.UpsertEmployeeSalaryRequest) (*domain.EmployeeSalary, error) {
	if req.BasicSalary.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY", "Nominal gaji pokok dan tanggal efektif wajib diisi")
	}
	old, _ := s.repo.GetEmployeeSalaryByID(ctx, employeeID, salaryID)
	prevActive := []domain.EmployeeSalary{}
	if boolOrDefault(req.IsActive, true) {
		if rows, err := s.repo.ListEmployeeSalaries(ctx, employeeID); err == nil {
			for _, r := range rows {
				if r.IsActive && r.ID != salaryID {
					prevActive = append(prevActive, r)
				}
			}
		}
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateEmployeeSalary(ctx, tx, employeeID, salaryID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	for _, oa := range prevActive {
		oldCopy := oa
		if err := s.log(ctx, tx, "EMPLOYEE_SALARY", oldCopy.ID, &eid, "DEACTIVATED", oldCopy, map[string]any{"id": oldCopy.ID, "is_active": false, "deactivated_by_new_salary": res.ID}); err != nil {
			return nil, err
		}
	}
	if err := s.log(ctx, tx, "EMPLOYEE_SALARY", salaryID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteEmployeeSalary(ctx context.Context, employeeID, salaryID string) error {
	old, _ := s.repo.GetEmployeeSalaryByID(ctx, employeeID, salaryID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteEmployeeSalary(ctx, tx, employeeID, salaryID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_SALARY", salaryID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListAllowanceTypes(ctx context.Context) ([]domain.AllowanceType, error) {
	return s.repo.ListAllowanceTypes(ctx)
}

func (s *EmployeeService) CreateAllowanceType(ctx context.Context, req domain.UpsertAllowanceTypeRequest) (*domain.AllowanceType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ALLOWANCE_TYPE", "Kode dan nama tunjangan wajib diisi")
	}
	if req.AllowanceCategory == "" {
		req.AllowanceCategory = "FIXED"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateAllowanceType(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "ALLOWANCE_TYPE", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateAllowanceType(ctx context.Context, id int, req domain.UpsertAllowanceTypeRequest) (*domain.AllowanceType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ALLOWANCE_TYPE", "Kode dan nama tipe tunjangan wajib diisi")
	}
	if req.AllowanceCategory == "" {
		req.AllowanceCategory = "OTHER"
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateAllowanceType(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "ALLOWANCE_TYPE", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) CreateEmployeeAllowance(ctx context.Context, employeeID string, req domain.UpsertEmployeeAllowanceRequest) (*domain.EmployeeAllowance, error) {
	if req.AllowanceTypeID <= 0 || req.Amount.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ALLOWANCE", "Jenis tunjangan, nominal, dan tanggal efektif wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateEmployeeAllowance(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ALLOWANCE", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateEmployeeAllowance(ctx context.Context, employeeID, allowanceID string, req domain.UpsertEmployeeAllowanceRequest) (*domain.EmployeeAllowance, error) {
	if req.AllowanceTypeID <= 0 || req.Amount.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ALLOWANCE", "Jenis tunjangan, nominal, dan tanggal efektif wajib diisi")
	}
	old, _ := s.repo.GetEmployeeAllowanceByID(ctx, employeeID, allowanceID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateEmployeeAllowance(ctx, tx, employeeID, allowanceID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ALLOWANCE", allowanceID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) DeleteEmployeeAllowance(ctx context.Context, employeeID, allowanceID string) error {
	old, _ := s.repo.GetEmployeeAllowanceByID(ctx, employeeID, allowanceID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteEmployeeAllowance(ctx, tx, employeeID, allowanceID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_ALLOWANCE", allowanceID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) DeleteTermination(ctx context.Context, employeeID string) error {
	old, _ := s.repo.GetTerminationByEmployee(ctx, employeeID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteTermination(ctx, tx, employeeID); err != nil {
		return err
	}
	eid := employeeID
	entityID := employeeID
	if old != nil {
		entityID = old.ID
	}
	if err := s.log(ctx, tx, "EMPLOYEE_TERMINATION", entityID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	for _, docType := range []string{"TERMINATION_LETTER", "OFFBOARDING_CLEARANCE", "EXPERIENCE_CERTIFICATE"} {
		if err := s.revokeSnapshot(ctx, tx, docType, employeeID, "Data terminasi karyawan dihapus"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListCommissionRules(ctx context.Context) ([]domain.CommissionEligibilityRule, error) {
	return s.repo.ListCommissionRules(ctx)
}

var allowedCommissionRoleTypes = map[string]bool{
	"BC": true, "OM": true, "DOCTOR": true, "THERAPIST": true,
	"NURSE": true, "HOS": true, "HOD": true, "NEW_STAR_CUSTOMER": true,
}

func (s *EmployeeService) CreateCommissionRule(ctx context.Context, req domain.UpsertCommissionRuleRequest) (*domain.CommissionEligibilityRule, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.RoleType) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "Kode, nama, dan role_type wajib diisi")
	}
	if !allowedCommissionRoleTypes[req.RoleType] {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_ROLE", "role_type tidak valid")
	}
	if req.MinTenureMonths < 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "min_tenure_months tidak boleh negatif")
	}
	if req.MinTargetAmount.LessThan(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "min_target_amount tidak boleh negatif")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateCommissionRule(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "COMMISSION_ELIGIBILITY_RULE", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateCommissionRule(ctx context.Context, id int, req domain.UpsertCommissionRuleRequest) (*domain.CommissionEligibilityRule, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "Kode dan nama aturan komisi wajib diisi")
	}
	if !allowedCommissionRoleTypes[req.RoleType] {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_ROLE", "role_type tidak valid")
	}
	if req.MinTenureMonths < 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "min_tenure_months tidak boleh negatif")
	}
	if req.MinTargetAmount.LessThan(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "min_target_amount tidak boleh negatif")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateCommissionRule(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "COMMISSION_ELIGIBILITY_RULE", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

var allowedAppraisalRatings = map[string]bool{
	"A": true, "B": true, "C": true, "D": true, "E": true,
	"OUTSTANDING": true, "GOOD": true, "FAIR": true, "POOR": true,
}

func validateAppraisalRating(rating *string) error {
	if rating == nil || strings.TrimSpace(*rating) == "" {
		return nil
	}
	if !allowedAppraisalRatings[strings.ToUpper(strings.TrimSpace(*rating))] {
		return domain.NewAppError(domain.ErrValidation, "INVALID_APPRAISAL_RATING", "Rating appraisal harus A-E, OUTSTANDING, GOOD, FAIR, atau POOR")
	}
	return nil
}

func (s *EmployeeService) CreateAppraisal(ctx context.Context, employeeID string, req domain.CreateAppraisalRequest) (*domain.PerformanceAppraisal, error) {
	if strings.TrimSpace(req.AppraisalPeriod) == "" || req.Score == nil || req.Score.LessThan(decimal.Zero) || req.Score.GreaterThan(decimal.NewFromInt(100)) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_APPRAISAL", "Periode appraisal dan skor 0-100 wajib diisi")
	}
	if err := validateAppraisalRating(req.Rating); err != nil {
		return nil, err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateAppraisal(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "PERFORMANCE_APPRAISAL", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateAppraisal(ctx context.Context, employeeID, appraisalID string, req domain.CreateAppraisalRequest) (*domain.PerformanceAppraisal, error) {
	if strings.TrimSpace(req.AppraisalPeriod) == "" || req.Score == nil || req.Score.LessThan(decimal.Zero) || req.Score.GreaterThan(decimal.NewFromInt(100)) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_APPRAISAL", "Periode appraisal dan skor 0-100 wajib diisi")
	}
	if err := validateAppraisalRating(req.Rating); err != nil {
		return nil, err
	}
	old, _ := s.repo.GetAppraisalByID(ctx, employeeID, appraisalID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateAppraisal(ctx, tx, employeeID, appraisalID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "PERFORMANCE_APPRAISAL", appraisalID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *EmployeeService) DeleteAppraisal(ctx context.Context, employeeID, appraisalID string) error {
	old, _ := s.repo.GetAppraisalByID(ctx, employeeID, appraisalID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteAppraisal(ctx, tx, employeeID, appraisalID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "PERFORMANCE_APPRAISAL", appraisalID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	if err := s.revokeSnapshot(ctx, tx, "EMPLOYEE_APPRAISAL", appraisalID, "Evaluasi kinerja dihapus"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) CreateDisciplinaryAction(ctx context.Context, employeeID string, req domain.CreateDisciplinaryRequest) (*domain.DisciplinaryAction, error) {
	if strings.TrimSpace(req.ActionType) == "" || strings.TrimSpace(req.Reason) == "" || strings.TrimSpace(req.ActionDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DISCIPLINARY", "Jenis, alasan, dan tanggal tindakan wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateDisciplinaryAction(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "DISCIPLINARY_ACTION", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateDisciplinaryAction(ctx context.Context, employeeID, actionID string, req domain.CreateDisciplinaryRequest) (*domain.DisciplinaryAction, error) {
	if strings.TrimSpace(req.ActionType) == "" || strings.TrimSpace(req.Reason) == "" || strings.TrimSpace(req.ActionDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DISCIPLINARY", "Jenis, alasan, dan tanggal tindakan wajib diisi")
	}
	old, _ := s.repo.GetDisciplinaryActionByID(ctx, employeeID, actionID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateDisciplinaryAction(ctx, tx, employeeID, actionID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "DISCIPLINARY_ACTION", actionID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *EmployeeService) DeleteDisciplinaryAction(ctx context.Context, employeeID, actionID string) error {
	old, _ := s.repo.GetDisciplinaryActionByID(ctx, employeeID, actionID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteDisciplinaryAction(ctx, tx, employeeID, actionID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "DISCIPLINARY_ACTION", actionID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	if err := s.revokeSnapshot(ctx, tx, "DISCIPLINARY_LETTER", actionID, "Tindakan disipliner dihapus"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *EmployeeService) ListTerminationReasons(ctx context.Context) ([]domain.TerminationReason, error) {
	return s.repo.ListTerminationReasons(ctx)
}

func (s *EmployeeService) CreateTerminationReason(ctx context.Context, req domain.UpsertTerminationReasonRequest) (*domain.TerminationReason, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.ReasonCategory) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERM_REASON", "Kode, nama, dan kategori alasan wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateTerminationReason(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "TERMINATION_REASON", fmt.Sprint(res.ID), nil, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpdateTerminationReason(ctx context.Context, id int, req domain.UpsertTerminationReasonRequest) (*domain.TerminationReason, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERM_REASON", "Kode dan nama alasan terminasi wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateTerminationReason(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "TERMINATION_REASON", fmt.Sprint(id), nil, "UPDATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) UpsertTermination(ctx context.Context, employeeID string, req domain.UpsertTerminationRequest) (*domain.EmployeeTermination, error) {
	if strings.TrimSpace(req.TerminationDate) == "" || strings.TrimSpace(req.LastWorkingDate) == "" || req.TerminationReasonID <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERMINATION", "Alasan, tanggal terminasi, dan last working date wajib diisi")
	}
	if req.SeveranceAmount.LessThan(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERMINATION", "severance_amount tidak boleh negatif")
	}
	if strings.TrimSpace(req.LastWorkingDate) < strings.TrimSpace(req.TerminationDate) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERMINATION", "last_working_date tidak boleh sebelum termination_date")
	}
	old, _ := s.repo.GetTerminationByEmployee(ctx, employeeID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpsertTermination(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	action := "CREATED"
	if old != nil {
		action = "UPDATED"
	}
	if err := s.log(ctx, tx, "EMPLOYEE_TERMINATION", res.ID, &eid, action, old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *EmployeeService) GetEmployeeSummary(ctx context.Context, f domain.ListEmployeeFilter) (domain.EmployeeStatusSummary, error) {
	return s.repo.GetEmployeeSummary(ctx, f)
}
