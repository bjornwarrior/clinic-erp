package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

type WorkExperienceRepository struct{ db *pgxpool.Pool }

func NewWorkExperienceRepository(db *pgxpool.Pool) *WorkExperienceRepository {
	return &WorkExperienceRepository{db: db}
}

func (r *WorkExperienceRepository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

func (r *WorkExperienceRepository) ListByEmployee(ctx context.Context, employeeID string) ([]domain.EmployeeWorkExperience, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, employee_id::text, company_name, position, start_date::text, end_date::text, description, (end_date IS NULL) AS is_current, created_at, updated_at
		FROM hr.employee_work_experiences WHERE employee_id=$1::uuid ORDER BY start_date DESC, created_at DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.EmployeeWorkExperience{}
	for rows.Next() {
		var w domain.EmployeeWorkExperience
		if err := rows.Scan(&w.ID, &w.EmployeeID, &w.CompanyName, &w.Position, &w.StartDate, &w.EndDate, &w.Description, &w.IsCurrent, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *WorkExperienceRepository) GetByID(ctx context.Context, employeeID, id string) (*domain.EmployeeWorkExperience, error) {
	var w domain.EmployeeWorkExperience
	err := r.db.QueryRow(ctx, `
		SELECT id::text, employee_id::text, company_name, position, start_date::text, end_date::text, description, (end_date IS NULL) AS is_current, created_at, updated_at
		FROM hr.employee_work_experiences WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID).
		Scan(&w.ID, &w.EmployeeID, &w.CompanyName, &w.Position, &w.StartDate, &w.EndDate, &w.Description, &w.IsCurrent, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "WORK_EXPERIENCE_NOT_FOUND", "Riwayat pengalaman kerja tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *WorkExperienceRepository) Create(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertWorkExperienceRequest) (*domain.EmployeeWorkExperience, error) {
	if exec == nil {
		exec = r.db
	}
	var w domain.EmployeeWorkExperience
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_work_experiences (employee_id, company_name, position, start_date, end_date, description)
		VALUES ($1::uuid,$2,$3,$4::date,$5::date,$6)
		RETURNING id::text, employee_id::text, company_name, position, start_date::text, end_date::text, description, (end_date IS NULL) AS is_current, created_at, updated_at
	`, employeeID, strings.TrimSpace(req.CompanyName), strings.TrimSpace(req.Position), req.StartDate, nullableStr(req.EndDate), nullableStr(req.Description)).Scan(&w.ID, &w.EmployeeID, &w.CompanyName, &w.Position, &w.StartDate, &w.EndDate, &w.Description, &w.IsCurrent, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		if isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_WORK_EXPERIENCE", "Tanggal pengalaman kerja tidak valid")
		}
		if isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrNotFound, "EMPLOYEE_NOT_FOUND", "Karyawan tidak ditemukan")
		}
		return nil, fmt.Errorf("create work experience: %w", err)
	}
	return &w, nil
}

func (r *WorkExperienceRepository) Update(ctx context.Context, exec DBTX, employeeID, id string, req domain.UpsertWorkExperienceRequest) (*domain.EmployeeWorkExperience, error) {
	if exec == nil {
		exec = r.db
	}
	var w domain.EmployeeWorkExperience
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_work_experiences
		SET company_name=$3, position=$4, start_date=$5::date, end_date=$6::date, description=$7, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, company_name, position, start_date::text, end_date::text, description, (end_date IS NULL) AS is_current, created_at, updated_at
	`, id, employeeID, strings.TrimSpace(req.CompanyName), strings.TrimSpace(req.Position), req.StartDate, nullableStr(req.EndDate), nullableStr(req.Description)).Scan(&w.ID, &w.EmployeeID, &w.CompanyName, &w.Position, &w.StartDate, &w.EndDate, &w.Description, &w.IsCurrent, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "WORK_EXPERIENCE_NOT_FOUND", "Riwayat pengalaman kerja tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *WorkExperienceRepository) Delete(ctx context.Context, exec DBTX, employeeID, id string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_work_experiences WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "WORK_EXPERIENCE_NOT_FOUND", "Riwayat pengalaman kerja tidak ditemukan")
	}
	return nil
}
