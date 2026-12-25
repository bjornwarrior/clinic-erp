package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

type MedicalRepository struct {
	db *pgxpool.Pool
}

func NewMedicalRepository(db *pgxpool.Pool) *MedicalRepository {
	return &MedicalRepository{db: db}
}

func (r *MedicalRepository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }
func (r *MedicalRepository) DB() *pgxpool.Pool                         { return r.db }

func (r *MedicalRepository) ListMedicalDetails(ctx context.Context, filter domain.MedicalComplianceFilter) ([]domain.MedicalPractitionerDetail, error) {
	return r.listMedicalDetails(ctx, nil, filter)
}

func (r *MedicalRepository) listMedicalDetails(ctx context.Context, exec DBTX, filter domain.MedicalComplianceFilter) ([]domain.MedicalPractitionerDetail, error) {
	search := queryutil.EscapeLikePattern(filter.Search)
	status := strings.ToUpper(strings.TrimSpace(filter.Status))
	switch status {
	case "ACTIVE":
		status = "VALID"
	case "INCOMPLETE":
		status = "MISSING"
	}

	var q DBTX = r.db
	if exec != nil {
		q = exec
	}

	rows, err := q.Query(ctx, `
		WITH practitioners AS (
			SELECT m.id::text AS id, m.employee_id::text AS employee_id,
				   e.full_name, e.employee_number,
				   m.str_number, m.str_expiry_date::text AS str_expiry_date,
				   m.sip_number, m.sip_expiry_date::text AS sip_expiry_date,
				   m.specialty_id, ps.name AS specialty_name, m.is_doctor, m.is_therapist,
				   CASE WHEN m.sip_expiry_date IS NULL THEN NULL ELSE (m.sip_expiry_date - CURRENT_DATE)::int END AS days_until_sip,
				   m.created_at, m.updated_at,
				   CASE
					   WHEN NULLIF(btrim(COALESCE(m.str_number, '')), '') IS NULL
							OR NULLIF(btrim(COALESCE(m.sip_number, '')), '') IS NULL
							OR m.sip_expiry_date IS NULL THEN 'MISSING'
					   WHEN LEAST(
							COALESCE(m.sip_expiry_date, DATE '9999-12-31'),
							COALESCE(m.str_expiry_date, DATE '9999-12-31')
					   ) < CURRENT_DATE THEN 'EXPIRED'
					   WHEN LEAST(
							COALESCE(m.sip_expiry_date, DATE '9999-12-31'),
							COALESCE(m.str_expiry_date, DATE '9999-12-31')
					   ) <= CURRENT_DATE + 90 THEN 'EXPIRING_SOON'
					   ELSE 'VALID'
				   END AS license_status
			FROM hr.medical_practitioner_details m
			JOIN hr.employees e ON e.id = m.employee_id
			LEFT JOIN master.practitioner_specialties ps ON ps.id = m.specialty_id
		)
		SELECT id, employee_id, full_name, employee_number,
			   str_number, str_expiry_date, sip_number, sip_expiry_date,
			   specialty_id, specialty_name, is_doctor, is_therapist,
			   days_until_sip, created_at, updated_at
		FROM practitioners
		WHERE ($1 = ''
			   OR full_name ILIKE '%' || $1 || '%' ESCAPE '\'
			   OR employee_number ILIKE '%' || $1 || '%' ESCAPE '\'
			   OR str_number ILIKE '%' || $1 || '%' ESCAPE '\'
			   OR sip_number ILIKE '%' || $1 || '%' ESCAPE '\')
		  AND ($2 = '' OR license_status = $2)
		ORDER BY sip_expiry_date ASC NULLS LAST, full_name ASC
	`, search, status)
	if err != nil {
		return nil, fmt.Errorf("list medical details: %w", err)
	}
	defer rows.Close()

	out := make([]domain.MedicalPractitionerDetail, 0)
	for rows.Next() {
		var m domain.MedicalPractitionerDetail
		if err := rows.Scan(
			&m.ID, &m.EmployeeID, &m.EmployeeName, &m.EmployeeNo,
			&m.STRNumber, &m.STRExpiryDate, &m.SIPNumber, &m.SIPExpiryDate,
			&m.SpecialtyID, &m.SpecialtyName, &m.IsDoctor, &m.IsTherapist,
			&m.DaysUntilSIP, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		m.AlertLevel = computeSIPAlertLevel(m.DaysUntilSIP)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MedicalRepository) GetMedicalDetailByEmployee(ctx context.Context, employeeID string) (*domain.MedicalPractitionerDetail, error) {
	return r.getMedicalDetailByEmployee(ctx, nil, employeeID)
}

func (r *MedicalRepository) getMedicalDetailByEmployee(ctx context.Context, exec DBTX, employeeID string) (*domain.MedicalPractitionerDetail, error) {
	var m domain.MedicalPractitionerDetail
	var q DBTX = r.db
	if exec != nil {
		q = exec
	}
	err := q.QueryRow(ctx, `
		SELECT m.id::text, m.employee_id::text, e.full_name, e.employee_number,
			   m.str_number, m.str_expiry_date::text, m.sip_number, m.sip_expiry_date::text,
			   m.specialty_id, ps.name, m.is_doctor, m.is_therapist,
			   CASE WHEN m.sip_expiry_date IS NULL THEN NULL ELSE (m.sip_expiry_date - CURRENT_DATE)::int END AS days_until_sip,
			   m.created_at, m.updated_at
		FROM hr.medical_practitioner_details m
		JOIN hr.employees e ON e.id = m.employee_id
		LEFT JOIN master.practitioner_specialties ps ON ps.id = m.specialty_id
		WHERE m.employee_id = $1::uuid
	`, employeeID).Scan(
		&m.ID, &m.EmployeeID, &m.EmployeeName, &m.EmployeeNo,
		&m.STRNumber, &m.STRExpiryDate, &m.SIPNumber, &m.SIPExpiryDate,
		&m.SpecialtyID, &m.SpecialtyName, &m.IsDoctor, &m.IsTherapist,
		&m.DaysUntilSIP, &m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.AlertLevel = computeSIPAlertLevel(m.DaysUntilSIP)
	return &m, nil
}

func (r *MedicalRepository) UpsertMedicalDetail(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertMedicalDetailRequest) (*domain.MedicalPractitionerDetail, error) {
	if exec == nil {
		exec = r.db
	}
	_, err := exec.Exec(ctx, `
		INSERT INTO hr.medical_practitioner_details (
			employee_id, str_number, str_expiry_date, sip_number, sip_expiry_date,
			specialty_id, is_doctor, is_therapist
		)
		VALUES ($1::uuid, $2, $3::date, $4, $5::date, $6, $7, $8)
		ON CONFLICT (employee_id) DO UPDATE SET
			str_number = EXCLUDED.str_number,
			str_expiry_date = EXCLUDED.str_expiry_date,
			sip_number = EXCLUDED.sip_number,
			sip_expiry_date = EXCLUDED.sip_expiry_date,
			specialty_id = EXCLUDED.specialty_id,
			is_doctor = EXCLUDED.is_doctor,
			is_therapist = EXCLUDED.is_therapist,
			updated_at = NOW()
	`, employeeID, nullableStr(req.STRNumber), nullableStr(req.STRExpiryDate), nullableStr(req.SIPNumber), nullableStr(req.SIPExpiryDate), req.SpecialtyID, req.IsDoctor, req.IsTherapist)
	if err != nil {
		if isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "SIP_EXCEEDS_STR", "Tanggal berakhir SIP tidak boleh melampaui masa berlaku STR")
		}
		if isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_MEDICAL_REF", "Karyawan atau spesialisasi tidak ditemukan")
		}
		return nil, err
	}
	return r.getMedicalDetailByEmployee(ctx, exec, employeeID)
}

func (r *MedicalRepository) DeleteMedicalDetail(ctx context.Context, exec DBTX, employeeID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.medical_practitioner_details WHERE employee_id=$1::uuid`, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "MEDICAL_DETAIL_NOT_FOUND", "Data medis praktisi tidak ditemukan")
	}
	return nil
}

func (r *MedicalRepository) ListScheduleConfigs(ctx context.Context, employeeID *string, outletID *int) ([]domain.PractitionerScheduleConfig, error) {
	return r.listScheduleConfigs(ctx, nil, employeeID, outletID)
}

func (r *MedicalRepository) listScheduleConfigs(ctx context.Context, exec DBTX, employeeID *string, outletID *int) ([]domain.PractitionerScheduleConfig, error) {
	var q DBTX = r.db
	if exec != nil {
		q = exec
	}
	rows, err := q.Query(ctx, `
		SELECT c.id::text, c.employee_id::text, e.full_name, c.outlet_id, o.name,
			   c.max_daily_slots, c.max_weekly_hours, c.day_of_week,
			   c.start_time::text, c.end_time::text, c.is_active, c.created_at, c.updated_at
		FROM hr.practitioner_schedules_config c
		JOIN hr.employees e ON e.id = c.employee_id
		JOIN master.outlets o ON o.id = c.outlet_id
		WHERE ($1::uuid IS NULL OR c.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR c.outlet_id = $2::int)
		ORDER BY c.outlet_id ASC, c.day_of_week ASC NULLS FIRST, c.start_time ASC NULLS FIRST
	`, employeeID, outletID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PractitionerScheduleConfig, 0)
	for rows.Next() {
		var c domain.PractitionerScheduleConfig
		if err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.EmployeeName, &c.OutletID, &c.OutletName,
			&c.MaxDailySlots, &c.MaxWeeklyHours, &c.DayOfWeek,
			&c.StartTime, &c.EndTime, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *MedicalRepository) CreateScheduleConfig(ctx context.Context, exec DBTX, req domain.UpsertScheduleConfigRequest) (*domain.PractitionerScheduleConfig, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.practitioner_schedules_config (
			employee_id, outlet_id, max_daily_slots, max_weekly_hours, day_of_week, start_time, end_time, is_active
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::time, $7::time, $8)
		RETURNING id::text
	`, req.EmployeeID, req.OutletID, req.MaxDailySlots, req.MaxWeeklyHours, req.DayOfWeek, nullableStr(req.StartTime), nullableStr(req.EndTime), boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		if isCheckViolation(err) || isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE_CFG", "Aturan kuota atau jam praktik tidak valid")
		}
		return nil, err
	}
	list, err := r.listScheduleConfigs(ctx, exec, &req.EmployeeID, nil)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, nil
}

func (r *MedicalRepository) GetScheduleConfigByID(ctx context.Context, id string) (*domain.PractitionerScheduleConfig, error) {
	return r.getScheduleConfigByID(ctx, nil, id)
}

func (r *MedicalRepository) getScheduleConfigByID(ctx context.Context, exec DBTX, id string) (*domain.PractitionerScheduleConfig, error) {
	list, err := r.listScheduleConfigs(ctx, exec, nil, nil)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "SCHEDULE_CFG_NOT_FOUND", "Konfigurasi kuota praktik tidak ditemukan")
}
func (r *MedicalRepository) UpdateScheduleConfig(ctx context.Context, exec DBTX, id string, req domain.UpsertScheduleConfigRequest) (*domain.PractitionerScheduleConfig, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.practitioner_schedules_config SET employee_id=$2::uuid, outlet_id=$3, max_daily_slots=$4, max_weekly_hours=$5, day_of_week=$6, start_time=$7::time, end_time=$8::time, is_active=$9, updated_at=NOW()
		WHERE id=$1::uuid
	`, id, req.EmployeeID, req.OutletID, req.MaxDailySlots, req.MaxWeeklyHours, req.DayOfWeek, nullableStr(req.StartTime), nullableStr(req.EndTime), boolOrDefault(req.IsActive, true))
	if err != nil {
		if isCheckViolation(err) || isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE_CFG", "Aturan kuota atau jam praktik tidak valid")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "SCHEDULE_CFG_NOT_FOUND", "Konfigurasi kuota praktik tidak ditemukan")
	}
	return r.getScheduleConfigByID(ctx, exec, id)
}
func (r *MedicalRepository) DeleteScheduleConfig(ctx context.Context, exec DBTX, id string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.practitioner_schedules_config WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "SCHEDULE_CFG_NOT_FOUND", "Konfigurasi kuota praktik tidak ditemukan")
	}
	return nil
}

func (r *MedicalRepository) ListCertifications(ctx context.Context, employeeID string) ([]domain.EmployeeCertification, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, employee_id::text, certificate_name, issuer, certificate_number,
			   issued_at::text, expiry_date::text, document_url, created_at, updated_at
		FROM hr.employee_certifications
		WHERE employee_id = $1::uuid
		ORDER BY expiry_date ASC NULLS LAST
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeCertification, 0)
	for rows.Next() {
		var c domain.EmployeeCertification
		if err := rows.Scan(&c.ID, &c.EmployeeID, &c.CertificateName, &c.Issuer, &c.CertificateNumber, &c.IssuedAt, &c.ExpiryDate, &c.DocumentURL, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *MedicalRepository) ListEducations(ctx context.Context, employeeID string) ([]domain.EmployeeEducation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, employee_id::text, institution_name, degree, major, start_year, end_year, is_graduated, created_at
		FROM hr.employee_educations
		WHERE employee_id = $1::uuid
		ORDER BY end_year DESC NULLS FIRST
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeEducation, 0)
	for rows.Next() {
		var e domain.EmployeeEducation
		if err := rows.Scan(&e.ID, &e.EmployeeID, &e.InstitutionName, &e.Degree, &e.Major, &e.StartYear, &e.EndYear, &e.IsGraduated, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *MedicalRepository) GetCertificationByID(ctx context.Context, employeeID, certID string) (*domain.EmployeeCertification, error) {
	var c domain.EmployeeCertification
	err := r.db.QueryRow(ctx, `SELECT id::text, employee_id::text, certificate_name, issuer, certificate_number, issued_at::text, expiry_date::text, document_url, created_at, updated_at FROM hr.employee_certifications WHERE id=$1::uuid AND employee_id=$2::uuid`, certID, employeeID).
		Scan(&c.ID, &c.EmployeeID, &c.CertificateName, &c.Issuer, &c.CertificateNumber, &c.IssuedAt, &c.ExpiryDate, &c.DocumentURL, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "CERTIFICATION_NOT_FOUND", "Sertifikasi tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
func (r *MedicalRepository) CreateCertification(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertCertificationRequest) (*domain.EmployeeCertification, error) {
	if exec == nil {
		exec = r.db
	}
	var c domain.EmployeeCertification
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_certifications (employee_id, certificate_name, issuer, certificate_number, issued_at, expiry_date, document_url)
		VALUES ($1::uuid, $2, $3, $4, $5::date, $6::date, $7)
		RETURNING id::text, employee_id::text, certificate_name, issuer, certificate_number, issued_at::text, expiry_date::text, document_url, created_at, updated_at
	`, employeeID, strings.TrimSpace(req.CertificateName), nullableStr(req.Issuer), nullableStr(req.CertificateNumber), nullableStr(req.IssuedAt), nullableStr(req.ExpiryDate), nullableStr(req.DocumentURL)).Scan(&c.ID, &c.EmployeeID, &c.CertificateName, &c.Issuer, &c.CertificateNumber, &c.IssuedAt, &c.ExpiryDate, &c.DocumentURL, &c.CreatedAt, &c.UpdatedAt)
	return &c, err
}
func (r *MedicalRepository) UpdateCertification(ctx context.Context, exec DBTX, employeeID, certID string, req domain.UpsertCertificationRequest) (*domain.EmployeeCertification, error) {
	if exec == nil {
		exec = r.db
	}
	var c domain.EmployeeCertification
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_certifications SET certificate_name=$3, issuer=$4, certificate_number=$5, issued_at=$6::date, expiry_date=$7::date, document_url=$8, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, certificate_name, issuer, certificate_number, issued_at::text, expiry_date::text, document_url, created_at, updated_at
	`, certID, employeeID, strings.TrimSpace(req.CertificateName), nullableStr(req.Issuer), nullableStr(req.CertificateNumber), nullableStr(req.IssuedAt), nullableStr(req.ExpiryDate), nullableStr(req.DocumentURL)).Scan(&c.ID, &c.EmployeeID, &c.CertificateName, &c.Issuer, &c.CertificateNumber, &c.IssuedAt, &c.ExpiryDate, &c.DocumentURL, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "CERTIFICATION_NOT_FOUND", "Sertifikasi tidak ditemukan")
	}
	return &c, err
}
func (r *MedicalRepository) DeleteCertification(ctx context.Context, exec DBTX, employeeID, certID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_certifications WHERE id=$1::uuid AND employee_id=$2::uuid`, certID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "CERTIFICATION_NOT_FOUND", "Sertifikasi tidak ditemukan")
	}
	return nil
}

func (r *MedicalRepository) GetEducationByID(ctx context.Context, employeeID, eduID string) (*domain.EmployeeEducation, error) {
	var e domain.EmployeeEducation
	err := r.db.QueryRow(ctx, `SELECT id::text, employee_id::text, institution_name, degree, major, start_year, end_year, is_graduated, created_at FROM hr.employee_educations WHERE id=$1::uuid AND employee_id=$2::uuid`, eduID, employeeID).
		Scan(&e.ID, &e.EmployeeID, &e.InstitutionName, &e.Degree, &e.Major, &e.StartYear, &e.EndYear, &e.IsGraduated, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "EDUCATION_NOT_FOUND", "Data pendidikan tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}
func (r *MedicalRepository) CreateEducation(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertEducationRequest) (*domain.EmployeeEducation, error) {
	if exec == nil {
		exec = r.db
	}
	var e domain.EmployeeEducation
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_educations (employee_id, institution_name, degree, major, start_year, end_year, is_graduated)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)
		RETURNING id::text, employee_id::text, institution_name, degree, major, start_year, end_year, is_graduated, created_at
	`, employeeID, strings.TrimSpace(req.InstitutionName), nullableStr(req.Degree), nullableStr(req.Major), req.StartYear, req.EndYear, boolOrDefault(req.IsGraduated, true)).Scan(&e.ID, &e.EmployeeID, &e.InstitutionName, &e.Degree, &e.Major, &e.StartYear, &e.EndYear, &e.IsGraduated, &e.CreatedAt)
	return &e, err
}
func (r *MedicalRepository) UpdateEducation(ctx context.Context, exec DBTX, employeeID, eduID string, req domain.UpsertEducationRequest) (*domain.EmployeeEducation, error) {
	if exec == nil {
		exec = r.db
	}
	var e domain.EmployeeEducation
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_educations SET institution_name=$3, degree=$4, major=$5, start_year=$6, end_year=$7, is_graduated=$8
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, institution_name, degree, major, start_year, end_year, is_graduated, created_at
	`, eduID, employeeID, strings.TrimSpace(req.InstitutionName), nullableStr(req.Degree), nullableStr(req.Major), req.StartYear, req.EndYear, boolOrDefault(req.IsGraduated, true)).Scan(&e.ID, &e.EmployeeID, &e.InstitutionName, &e.Degree, &e.Major, &e.StartYear, &e.EndYear, &e.IsGraduated, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "EDUCATION_NOT_FOUND", "Data pendidikan tidak ditemukan")
	}
	return &e, err
}
func (r *MedicalRepository) DeleteEducation(ctx context.Context, exec DBTX, employeeID, eduID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_educations WHERE id=$1::uuid AND employee_id=$2::uuid`, eduID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "EDUCATION_NOT_FOUND", "Data pendidikan tidak ditemukan")
	}
	return nil
}

func (r *MedicalRepository) IsEmployeeOnApprovedLeave(ctx context.Context, employeeID, targetDate string) (bool, error) {
	var onLeave bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM attendance.leave_requests
			WHERE employee_id = $1::uuid
			  AND status IN ('APPROVED', 'TAKEN')
			  AND $2::date BETWEEN start_date AND end_date
		)
	`, employeeID, targetDate).Scan(&onLeave)
	return onLeave, err
}

func computeSIPAlertLevel(days *int) string {
	if days == nil {
		return "UNSET"
	}
	switch {
	case *days < 0:
		return "EXPIRED"
	case *days <= 30:
		return "CRITICAL_30"
	case *days <= 60:
		return "WARNING_60"
	case *days <= 90:
		return "NOTICE_90"
	default:
		return "VALID"
	}
}
