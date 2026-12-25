package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type MedicalService struct {
	repo      *repository.MedicalRepository
	empRepo   *repository.EmployeeRepository
	schedRepo *repository.ScheduleRepository
	audit     *AuditService
}

func NewMedicalService(repo *repository.MedicalRepository, empRepo *repository.EmployeeRepository, schedRepo *repository.ScheduleRepository) *MedicalService {
	return &MedicalService{repo: repo, empRepo: empRepo, schedRepo: schedRepo}
}

func (s *MedicalService) WithAudit(a *AuditService) *MedicalService { s.audit = a; return s }

func (s *MedicalService) log(ctx context.Context, tx DBTX, entityType, entityID string, employeeID *string, action string, oldVal, newVal any) error {
	if s.audit == nil {
		return fmt.Errorf("audit service is not configured")
	}
	return s.audit.Log(ctx, tx, entityType, entityID, employeeID, action, ActorFromContext(ctx), oldVal, newVal, nil)
}

// ValidateSTRSIP enforces UU Kesehatan No. 17/2023 rules:
// - Lifetime STR (strExpiry == nil) is valid.
// - When both strExpiry and sipExpiry are present, sipExpiry <= strExpiry.
func ValidateSTRSIP(strExpiry, sipExpiry *string) error {
	if strExpiry == nil || strings.TrimSpace(*strExpiry) == "" {
		if sipExpiry != nil && strings.TrimSpace(*sipExpiry) != "" {
			if _, err := time.Parse("2006-01-02", strings.TrimSpace(*sipExpiry)); err != nil {
				return domain.NewAppError(domain.ErrValidation, "INVALID_SIP_DATE", "Format sip_expiry_date harus YYYY-MM-DD")
			}
		}
		return nil
	}

	strTime, err := time.Parse("2006-01-02", strings.TrimSpace(*strExpiry))
	if err != nil {
		return domain.NewAppError(domain.ErrValidation, "INVALID_STR_DATE", "Format str_expiry_date harus YYYY-MM-DD")
	}

	if sipExpiry != nil && strings.TrimSpace(*sipExpiry) != "" {
		sipTime, err := time.Parse("2006-01-02", strings.TrimSpace(*sipExpiry))
		if err != nil {
			return domain.NewAppError(domain.ErrValidation, "INVALID_SIP_DATE", "Format sip_expiry_date harus YYYY-MM-DD")
		}
		if sipTime.After(strTime) {
			return domain.NewAppError(domain.ErrValidation, "SIP_EXCEEDS_STR", "Masa berlaku SIP tidak boleh melampaui masa berlaku STR")
		}
	}
	return nil
}

// CheckPracticeLegalEligibility evaluates whether a medical practitioner can legally
// perform treatments on targetDate based on STR (lifetime or >= targetDate) and SIP (>= targetDate).
func CheckPracticeLegalEligibility(detail *domain.MedicalPractitionerDetail, targetDate time.Time) (bool, string, string) {
	if detail == nil || (!detail.IsDoctor && !detail.IsTherapist) {
		return false, "Karyawan bukan tenaga medis terdaftar", "NON_MEDICAL"
	}
	if detail.SIPNumber == nil || strings.TrimSpace(*detail.SIPNumber) == "" || detail.SIPExpiryDate == nil {
		return false, "Nomor atau masa berlaku SIP belum dilengkapi", "SIP_MISSING"
	}

	sipTime, err := time.Parse("2006-01-02", *detail.SIPExpiryDate)
	if err != nil {
		return false, "Format tanggal SIP tidak valid", "SIP_INVALID"
	}
	if sipTime.Before(targetDate) {
		return false, "Izin praktik (SIP) telah kedaluwarsa pada tanggal layanan", "SIP_EXPIRED"
	}

	if detail.STRExpiryDate != nil && strings.TrimSpace(*detail.STRExpiryDate) != "" {
		strTime, err := time.Parse("2006-01-02", *detail.STRExpiryDate)
		if err == nil && strTime.Before(targetDate) {
			return false, "STR tenaga medis telah kedaluwarsa pada tanggal layanan", "STR_EXPIRED"
		}
	}
	return true, "SIP & STR aktif dan memenuhi syarat praktik", "VALID"
}

func (s *MedicalService) ListMedicalDetails(ctx context.Context, filter domain.MedicalComplianceFilter) ([]domain.MedicalPractitionerDetail, error) {
	return s.repo.ListMedicalDetails(ctx, filter)
}

func (s *MedicalService) UpsertMedicalDetail(ctx context.Context, employeeID string, req domain.UpsertMedicalDetailRequest) (*domain.MedicalPractitionerDetail, error) {
	if _, err := s.empRepo.GetEmployeeByID(ctx, employeeID); err != nil {
		return nil, err
	}
	if err := ValidateSTRSIP(req.STRExpiryDate, req.SIPExpiryDate); err != nil {
		return nil, err
	}
	old, _ := s.repo.GetMedicalDetailByEmployee(ctx, employeeID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpsertMedicalDetail(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	action := "CREATED"
	if old != nil {
		action = "UPDATED"
	}
	if err := s.log(ctx, tx, "MEDICAL_PRACTITIONER_DETAIL", res.ID, &eid, action, old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *MedicalService) DeleteMedicalDetail(ctx context.Context, employeeID string) error {
	old, _ := s.repo.GetMedicalDetailByEmployee(ctx, employeeID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteMedicalDetail(ctx, tx, employeeID); err != nil {
		return err
	}
	eid := employeeID
	entityID := employeeID
	if old != nil {
		entityID = old.ID
	}
	if err := s.log(ctx, tx, "MEDICAL_PRACTITIONER_DETAIL", entityID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *MedicalService) ListScheduleConfigs(ctx context.Context, employeeID *string, outletID *int) ([]domain.PractitionerScheduleConfig, error) {
	return s.repo.ListScheduleConfigs(ctx, employeeID, outletID)
}

func (s *MedicalService) CreateScheduleConfig(ctx context.Context, req domain.UpsertScheduleConfigRequest) (*domain.PractitionerScheduleConfig, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || req.MaxDailySlots <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE_CFG", "employee_id, outlet_id, dan max_daily_slots (> 0) wajib diisi")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateScheduleConfig(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "PRACTITIONER_SCHEDULE_CONFIG", res.ID, &res.EmployeeID, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *MedicalService) UpdateScheduleConfig(ctx context.Context, id string, req domain.UpsertScheduleConfigRequest) (*domain.PractitionerScheduleConfig, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || req.MaxDailySlots <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE_CFG", "employee_id, outlet_id, dan max_daily_slots (> 0) wajib diisi")
	}
	old, _ := s.repo.GetScheduleConfigByID(ctx, id)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateScheduleConfig(ctx, tx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.log(ctx, tx, "PRACTITIONER_SCHEDULE_CONFIG", id, &res.EmployeeID, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *MedicalService) DeleteScheduleConfig(ctx context.Context, id string) error {
	old, _ := s.repo.GetScheduleConfigByID(ctx, id)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteScheduleConfig(ctx, tx, id); err != nil {
		return err
	}
	var empID *string
	if old != nil {
		empID = &old.EmployeeID
	}
	if err := s.log(ctx, tx, "PRACTITIONER_SCHEDULE_CONFIG", id, empID, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *MedicalService) CreateCertification(ctx context.Context, employeeID string, req domain.UpsertCertificationRequest) (*domain.EmployeeCertification, error) {
	if strings.TrimSpace(req.CertificateName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CERT", "Nama sertifikat wajib diisi")
	}
	if req.IssuedAt != nil && req.ExpiryDate != nil && strings.TrimSpace(*req.IssuedAt) != "" && strings.TrimSpace(*req.ExpiryDate) != "" && strings.TrimSpace(*req.ExpiryDate) < strings.TrimSpace(*req.IssuedAt) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CERT_DATE", "Tanggal kedaluwarsa tidak boleh sebelum tanggal terbit")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateCertification(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CERTIFICATION", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *MedicalService) UpdateCertification(ctx context.Context, employeeID, certID string, req domain.UpsertCertificationRequest) (*domain.EmployeeCertification, error) {
	if strings.TrimSpace(req.CertificateName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CERT", "Nama sertifikat wajib diisi")
	}
	if req.IssuedAt != nil && req.ExpiryDate != nil && strings.TrimSpace(*req.IssuedAt) != "" && strings.TrimSpace(*req.ExpiryDate) != "" && strings.TrimSpace(*req.ExpiryDate) < strings.TrimSpace(*req.IssuedAt) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CERT_DATE", "Tanggal kedaluwarsa tidak boleh sebelum tanggal terbit")
	}
	old, _ := s.repo.GetCertificationByID(ctx, employeeID, certID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateCertification(ctx, tx, employeeID, certID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CERTIFICATION", certID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *MedicalService) DeleteCertification(ctx context.Context, employeeID, certID string) error {
	old, _ := s.repo.GetCertificationByID(ctx, employeeID, certID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteCertification(ctx, tx, employeeID, certID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_CERTIFICATION", certID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *MedicalService) CreateEducation(ctx context.Context, employeeID string, req domain.UpsertEducationRequest) (*domain.EmployeeEducation, error) {
	if strings.TrimSpace(req.InstitutionName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EDU", "Nama institusi pendidikan wajib diisi")
	}
	if req.StartYear != nil && req.EndYear != nil && *req.EndYear < *req.StartYear {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EDU_YEAR", "Tahun selesai tidak boleh sebelum tahun mulai")
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.CreateEducation(ctx, tx, employeeID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_EDUCATION", res.ID, &eid, "CREATED", nil, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *MedicalService) UpdateEducation(ctx context.Context, employeeID, eduID string, req domain.UpsertEducationRequest) (*domain.EmployeeEducation, error) {
	if strings.TrimSpace(req.InstitutionName) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EDU", "Nama institusi pendidikan wajib diisi")
	}
	if req.StartYear != nil && req.EndYear != nil && *req.EndYear < *req.StartYear {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EDU_YEAR", "Tahun selesai tidak boleh sebelum tahun mulai")
	}
	old, _ := s.repo.GetEducationByID(ctx, employeeID, eduID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.repo.UpdateEducation(ctx, tx, employeeID, eduID, req)
	if err != nil {
		return nil, err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_EDUCATION", eduID, &eid, "UPDATED", old, res); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
func (s *MedicalService) DeleteEducation(ctx context.Context, employeeID, eduID string) error {
	old, _ := s.repo.GetEducationByID(ctx, employeeID, eduID)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.DeleteEducation(ctx, tx, employeeID, eduID); err != nil {
		return err
	}
	eid := employeeID
	if err := s.log(ctx, tx, "EMPLOYEE_EDUCATION", eduID, &eid, "DELETED", old, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *MedicalService) CheckPractitionerEligibility(ctx context.Context, employeeID, targetDateStr string, outletID *int) (*domain.PractitionerEligibilityResult, error) {
	targetDate, err := time.Parse("2006-01-02", targetDateStr)
	if err != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_TARGET_DATE", "Parameter target_date harus berformat YYYY-MM-DD")
	}

	emp, err := s.empRepo.GetEmployeeByID(ctx, employeeID)
	if err != nil {
		return nil, err
	}

	detail, err := s.repo.GetMedicalDetailByEmployee(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	onLeave, err := s.repo.IsEmployeeOnApprovedLeave(ctx, employeeID, targetDateStr)
	if err != nil {
		return nil, err
	}
	schedules, err := s.schedRepo.ListWorkSchedules(ctx, outletID, &employeeID, &targetDateStr, &targetDateStr)
	if err != nil {
		return nil, err
	}
	configs, err := s.repo.ListScheduleConfigs(ctx, &employeeID, outletID)
	if err != nil {
		return nil, err
	}

	activeSchedules := make([]domain.WorkSchedule, 0)
	for _, ws := range schedules {
		if ws.Status == "SCHEDULED" || ws.Status == "CONFIRMED" {
			activeSchedules = append(activeSchedules, ws)
		}
	}

	if !emp.IsActive || (emp.EmploymentStatus != "ACTIVE" && emp.EmploymentStatus != "PROBATION") {
		return &domain.PractitionerEligibilityResult{
			Eligible:        false,
			Reason:          "Status karyawan tidak aktif (" + emp.EmploymentStatus + ")",
			EmployeeID:      employeeID,
			TargetDate:      targetDateStr,
			OutletID:        outletID,
			SIPLegalStatus:  "INACTIVE_EMPLOYEE",
			OnLeave:         onLeave,
			ScheduledShifts: activeSchedules,
			CapacityConfigs: configs,
		}, nil
	}

	legalOK, legalMsg, legalCode := CheckPracticeLegalEligibility(detail, targetDate)
	if !legalOK {
		return &domain.PractitionerEligibilityResult{
			Eligible:        false,
			Reason:          legalMsg,
			EmployeeID:      employeeID,
			TargetDate:      targetDateStr,
			OutletID:        outletID,
			SIPLegalStatus:  legalCode,
			OnLeave:         onLeave,
			ScheduledShifts: activeSchedules,
			CapacityConfigs: configs,
		}, nil
	}

	if onLeave {
		return &domain.PractitionerEligibilityResult{
			Eligible:        false,
			Reason:          "Praktisi sedang dalam status cuti disetujui pada tanggal tersebut",
			EmployeeID:      employeeID,
			TargetDate:      targetDateStr,
			OutletID:        outletID,
			SIPLegalStatus:  legalCode,
			OnLeave:         true,
			ScheduledShifts: activeSchedules,
			CapacityConfigs: configs,
		}, nil
	}

	if len(activeSchedules) == 0 {
		return &domain.PractitionerEligibilityResult{
			Eligible:        false,
			Reason:          "Tidak ada jadwal shift aktif (work_schedules) pada tanggal tersebut",
			EmployeeID:      employeeID,
			TargetDate:      targetDateStr,
			OutletID:        outletID,
			SIPLegalStatus:  legalCode,
			OnLeave:         false,
			ScheduledShifts: activeSchedules,
			CapacityConfigs: configs,
		}, nil
	}

	return &domain.PractitionerEligibilityResult{
		Eligible:        true,
		Reason:          "Praktisi aktif, SIP valid, dan terjadwal untuk melayani pasien",
		EmployeeID:      employeeID,
		TargetDate:      targetDateStr,
		OutletID:        outletID,
		SIPLegalStatus:  legalCode,
		OnLeave:         false,
		ScheduledShifts: activeSchedules,
		CapacityConfigs: configs,
	}, nil
}
