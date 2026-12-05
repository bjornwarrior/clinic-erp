package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type EmployeeService struct {
	repo    *repository.EmployeeRepository
	medRepo *repository.MedicalRepository
}

func NewEmployeeService(repo *repository.EmployeeRepository, medRepo *repository.MedicalRepository) *EmployeeService {
	return &EmployeeService{repo: repo, medRepo: medRepo}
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
		Employee:        *emp,
		Personal:        personal,
		Addresses:       addresses,
		Families:        families,
		RecommendedPTKP: recPTKP,
		Assignments:     assignments,
		Contracts:       contracts,
		Medical:         medical,
		Certifications:  certs,
		Educations:      edus,
		ActiveSalary:    activeSalary,
		Salaries:        salaries,
		Allowances:      allowances,
		Appraisals:      appraisals,
		Disciplinary:    disc,
		Termination:     term,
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
	return s.repo.CreateEmployee(ctx, req)
}

func (s *EmployeeService) UpdateEmployee(ctx context.Context, id string, req domain.UpsertEmployeeRequest) (*domain.Employee, error) {
	if strings.TrimSpace(req.EmployeeNumber) == "" || strings.TrimSpace(req.FullName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_INPUT", "Nomor induk karyawan dan nama lengkap wajib diisi")
	}
	return s.repo.UpdateEmployee(ctx, id, req)
}

func (s *EmployeeService) UpsertPersonalDetail(ctx context.Context, employeeID string, req domain.UpsertPersonalDetailRequest) (*domain.EmployeePersonalDetail, error) {
	if _, err := s.repo.GetEmployeeByID(ctx, employeeID); err != nil {
		return nil, err
	}
	return s.repo.UpsertPersonalDetail(ctx, employeeID, req)
}

func (s *EmployeeService) CreateAddress(ctx context.Context, employeeID string, req domain.UpsertAddressRequest) (*domain.EmployeeAddress, error) {
	if strings.TrimSpace(req.Address) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ADDRESS", "Alamat wajib diisi")
	}
	if req.AddressType == "" {
		req.AddressType = "DOMICILE"
	}
	return s.repo.CreateAddress(ctx, employeeID, req)
}

func (s *EmployeeService) DeleteAddress(ctx context.Context, employeeID, addressID string) error {
	return s.repo.DeleteAddress(ctx, employeeID, addressID)
}

func (s *EmployeeService) CreateFamily(ctx context.Context, employeeID string, req domain.UpsertFamilyRequest) (*domain.EmployeeFamily, error) {
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.Relation) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_FAMILY", "Nama dan hubungan keluarga wajib diisi")
	}
	return s.repo.CreateFamily(ctx, employeeID, req)
}

func (s *EmployeeService) DeleteFamily(ctx context.Context, employeeID, familyID string) error {
	return s.repo.DeleteFamily(ctx, employeeID, familyID)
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
	return s.repo.CreateJobPosition(ctx, req)
}

func (s *EmployeeService) ListJobLevels(ctx context.Context) ([]domain.JobLevel, error) {
	return s.repo.ListJobLevels(ctx)
}

func (s *EmployeeService) CreateJobLevel(ctx context.Context, req domain.UpsertJobLevelRequest) (*domain.JobLevel, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || req.LevelOrder <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_LEVEL", "Kode, nama, dan level_order (> 0) wajib diisi")
	}
	return s.repo.CreateJobLevel(ctx, req)
}

func (s *EmployeeService) ListEmploymentTypes(ctx context.Context) ([]domain.EmploymentType, error) {
	return s.repo.ListEmploymentTypes(ctx)
}

func (s *EmployeeService) CreateEmploymentType(ctx context.Context, req domain.UpsertEmploymentTypeRequest) (*domain.EmploymentType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMP_TYPE", "Kode dan nama ikatan kerja wajib diisi")
	}
	return s.repo.CreateEmploymentType(ctx, req)
}

func (s *EmployeeService) CreateAssignment(ctx context.Context, employeeID string, req domain.UpsertAssignmentRequest) (*domain.EmployeeAssignment, error) {
	if req.OutletID <= 0 || strings.TrimSpace(req.PositionID) == "" || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ASSIGNMENT", "Outlet, posisi, dan tanggal mulai efektif wajib diisi")
	}
	if req.EffectiveTo != nil && *req.EffectiveTo != "" && *req.EffectiveTo < req.EffectiveFrom {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE_RANGE", "effective_to tidak boleh lebih awal dari effective_from")
	}
	return s.repo.CreateAssignment(ctx, employeeID, req)
}

func (s *EmployeeService) ListContracts(ctx context.Context, employeeID *string, expiringWithinDays *int) ([]domain.EmployeeContract, error) {
	return s.repo.ListContracts(ctx, employeeID, expiringWithinDays)
}

func (s *EmployeeService) CreateContract(ctx context.Context, employeeID string, req domain.UpsertContractRequest) (*domain.EmployeeContract, error) {
	if strings.TrimSpace(req.EmploymentTypeID) == "" || strings.TrimSpace(req.StartDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT", "Jenis ikatan kerja dan start_date wajib diisi")
	}
	if req.EndDate != nil && *req.EndDate != "" && *req.EndDate < req.StartDate {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CONTRACT_DATES", "end_date kontrak tidak boleh lebih awal dari start_date")
	}
	return s.repo.CreateContract(ctx, employeeID, req)
}

func (s *EmployeeService) ListSalaryGrades(ctx context.Context) ([]domain.SalaryGrade, error) {
	return s.repo.ListSalaryGrades(ctx)
}

func (s *EmployeeService) CreateSalaryGrade(ctx context.Context, req domain.UpsertSalaryGradeRequest) (*domain.SalaryGrade, error) {
	if strings.TrimSpace(req.Code) == "" || req.MinSalary.LessThan(decimal.Zero) || req.MaxSalary.LessThan(req.MinSalary) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY_GRADE", "Kode grade dan rentang min/max gaji tidak valid")
	}
	return s.repo.CreateSalaryGrade(ctx, req)
}

func (s *EmployeeService) CreateEmployeeSalary(ctx context.Context, employeeID string, req domain.UpsertEmployeeSalaryRequest) (*domain.EmployeeSalary, error) {
	if req.BasicSalary.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SALARY", "Nominal gaji pokok dan tanggal efektif wajib diisi")
	}

	var softWarning *string
	if req.SalaryGradeID != nil && *req.SalaryGradeID != "" {
		if grade, err := s.repo.GetSalaryGradeByID(ctx, *req.SalaryGradeID); err == nil && grade != nil {
			if req.BasicSalary.LessThan(grade.MinSalary) || req.BasicSalary.GreaterThan(grade.MaxSalary) {
				msg := fmt.Sprintf("Peringatan: gaji pokok (%s) berada di luar rentang grade %s (%s - %s)",
					req.BasicSalary.StringFixed(0), grade.Code, grade.MinSalary.StringFixed(0), grade.MaxSalary.StringFixed(0))
				softWarning = &msg
			}
		}
	}

	res, err := s.repo.CreateEmployeeSalary(ctx, employeeID, req)
	if err != nil {
		return nil, err
	}
	res.SoftWarning = softWarning
	return res, nil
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
	return s.repo.CreateAllowanceType(ctx, req)
}

func (s *EmployeeService) CreateEmployeeAllowance(ctx context.Context, employeeID string, req domain.UpsertEmployeeAllowanceRequest) (*domain.EmployeeAllowance, error) {
	if strings.TrimSpace(req.AllowanceTypeID) == "" || req.Amount.LessThan(decimal.Zero) || strings.TrimSpace(req.EffectiveFrom) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ALLOWANCE", "Jenis tunjangan, nominal, dan tanggal efektif wajib diisi")
	}
	return s.repo.CreateEmployeeAllowance(ctx, employeeID, req)
}

func (s *EmployeeService) ListCommissionRules(ctx context.Context) ([]domain.CommissionEligibilityRule, error) {
	return s.repo.ListCommissionRules(ctx)
}

func (s *EmployeeService) CreateCommissionRule(ctx context.Context, req domain.UpsertCommissionRuleRequest) (*domain.CommissionEligibilityRule, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.RoleType) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_COMM_RULE", "Kode, nama, dan role_type wajib diisi")
	}
	return s.repo.CreateCommissionRule(ctx, req)
}

func (s *EmployeeService) CreateAppraisal(ctx context.Context, employeeID string, req domain.CreateAppraisalRequest) (*domain.PerformanceAppraisal, error) {
	if strings.TrimSpace(req.AppraisalPeriod) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_APPRAISAL", "Periode evaluasi KPI wajib diisi")
	}
	return s.repo.CreateAppraisal(ctx, employeeID, req)
}

func (s *EmployeeService) CreateDisciplinaryAction(ctx context.Context, employeeID string, req domain.CreateDisciplinaryRequest) (*domain.DisciplinaryAction, error) {
	if strings.TrimSpace(req.ActionType) == "" || strings.TrimSpace(req.Reason) == "" || strings.TrimSpace(req.ActionDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DISCIPLINARY", "Jenis sanksi, alasan, dan tanggal tindakan wajib diisi")
	}
	return s.repo.CreateDisciplinaryAction(ctx, employeeID, req)
}

func (s *EmployeeService) ListTerminationReasons(ctx context.Context) ([]domain.TerminationReason, error) {
	return s.repo.ListTerminationReasons(ctx)
}

func (s *EmployeeService) CreateTerminationReason(ctx context.Context, req domain.UpsertTerminationReasonRequest) (*domain.TerminationReason, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.ReasonCategory) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERM_REASON", "Kode, nama, dan kategori alasan wajib diisi")
	}
	return s.repo.CreateTerminationReason(ctx, req)
}

func (s *EmployeeService) UpsertTermination(ctx context.Context, employeeID string, req domain.UpsertTerminationRequest) (*domain.EmployeeTermination, error) {
	tDate, err1 := time.Parse("2006-01-02", req.TerminationDate)
	lDate, err2 := time.Parse("2006-01-02", req.LastWorkingDate)
	if err1 != nil || err2 != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERMINATION_DATES", "Format tanggal termination_date dan last_working_date harus YYYY-MM-DD")
	}
	if lDate.Before(tDate) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TERMINATION_DATES", "last_working_date tidak boleh lebih awal dari termination_date")
	}
	if req.SeveranceAmount.LessThan(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SEVERANCE", "Nominal pesangon tidak boleh negatif")
	}
	return s.repo.UpsertTermination(ctx, employeeID, req)
}
