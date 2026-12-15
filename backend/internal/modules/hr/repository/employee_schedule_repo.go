package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

type EmployeeScheduleConfigRepository struct{ db *pgxpool.Pool }

func NewEmployeeScheduleConfigRepository(db *pgxpool.Pool) *EmployeeScheduleConfigRepository {
	return &EmployeeScheduleConfigRepository{db: db}
}
func (r *EmployeeScheduleConfigRepository) Begin(ctx context.Context) (pgx.Tx, error) {
	return r.db.Begin(ctx)
}

func (r *EmployeeScheduleConfigRepository) List(ctx context.Context, employeeID *string, outletID *int) ([]domain.EmployeeScheduleConfig, error) {
	return r.list(ctx, nil, employeeID, outletID)
}

func (r *EmployeeScheduleConfigRepository) list(ctx context.Context, exec DBTX, employeeID *string, outletID *int) ([]domain.EmployeeScheduleConfig, error) {
	var q DBTX = r.db
	if exec != nil {
		q = exec
	}
	rows, err := q.Query(ctx, `
		SELECT c.id::text,c.employee_id::text,e.full_name,c.outlet_id,o.name,c.work_days_per_week,c.work_days,c.max_weekly_hours,
		       c.default_start_time::text,c.default_end_time::text,c.is_flexible_shift,c.effective_from::text,c.effective_to::text,c.is_active,c.notes,c.created_at,c.updated_at
		FROM hr.employee_schedule_configs c
		JOIN hr.employees e ON e.id=c.employee_id
		JOIN master.outlets o ON o.id=c.outlet_id
		WHERE ($1::uuid IS NULL OR c.employee_id=$1::uuid)
		  AND ($2::int IS NULL OR c.outlet_id=$2::int)
		ORDER BY c.is_active DESC, c.effective_from DESC`, employeeID, outletID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.EmployeeScheduleConfig{}
	for rows.Next() {
		var c domain.EmployeeScheduleConfig
		if err := rows.Scan(&c.ID, &c.EmployeeID, &c.EmployeeName, &c.OutletID, &c.OutletName, &c.WorkDaysPerWeek, &c.WorkDays, &c.MaxWeeklyHours, &c.DefaultStartTime, &c.DefaultEndTime, &c.IsFlexibleShift, &c.EffectiveFrom, &c.EffectiveTo, &c.IsActive, &c.Notes, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *EmployeeScheduleConfigRepository) GetByID(ctx context.Context, id string) (*domain.EmployeeScheduleConfig, error) {
	return r.getByID(ctx, nil, id)
}

func (r *EmployeeScheduleConfigRepository) getByID(ctx context.Context, exec DBTX, id string) (*domain.EmployeeScheduleConfig, error) {
	rows, err := r.list(ctx, exec, nil, nil)
	if err != nil {
		return nil, err
	}
	for _, it := range rows {
		if it.ID == id {
			return &it, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "EMP_SCHEDULE_CFG_NOT_FOUND", "Konfigurasi jadwal kerja karyawan tidak ditemukan")
}

func (r *EmployeeScheduleConfigRepository) Create(ctx context.Context, exec DBTX, req domain.UpsertEmployeeScheduleConfigRequest) (*domain.EmployeeScheduleConfig, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_schedule_configs (employee_id,outlet_id,work_days_per_week,work_days,max_weekly_hours,default_start_time,default_end_time,is_flexible_shift,effective_from,effective_to,is_active,notes)
		VALUES ($1::uuid,$2,$3,$4,$5,$6::time,$7::time,$8,$9::date,$10::date,$11,$12) RETURNING id::text
	`, req.EmployeeID, req.OutletID, req.WorkDaysPerWeek, req.WorkDays, req.MaxWeeklyHours, nullableStr(req.DefaultStartTime), nullableStr(req.DefaultEndTime), req.IsFlexibleShift, req.EffectiveFrom, nullableStr(req.EffectiveTo), boolOrDefault(req.IsActive, true), nullableStr(req.Notes)).Scan(&id)
	if err != nil {
		if isCheckViolation(err) || isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "Konfigurasi jadwal kerja karyawan tidak valid")
		}
		return nil, fmt.Errorf("create employee schedule config: %w", err)
	}
	return r.getByID(ctx, exec, id)
}

func (r *EmployeeScheduleConfigRepository) Update(ctx context.Context, exec DBTX, id string, req domain.UpsertEmployeeScheduleConfigRequest) (*domain.EmployeeScheduleConfig, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.employee_schedule_configs SET employee_id=$2::uuid,outlet_id=$3,work_days_per_week=$4,work_days=$5,max_weekly_hours=$6,default_start_time=$7::time,default_end_time=$8::time,is_flexible_shift=$9,effective_from=$10::date,effective_to=$11::date,is_active=$12,notes=$13,updated_at=NOW()
		WHERE id=$1::uuid
	`, id, req.EmployeeID, req.OutletID, req.WorkDaysPerWeek, req.WorkDays, req.MaxWeeklyHours, nullableStr(req.DefaultStartTime), nullableStr(req.DefaultEndTime), req.IsFlexibleShift, req.EffectiveFrom, nullableStr(req.EffectiveTo), boolOrDefault(req.IsActive, true), nullableStr(req.Notes))
	if err != nil {
		if isCheckViolation(err) || isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMP_SCHEDULE_CFG", "Konfigurasi jadwal kerja karyawan tidak valid")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "EMP_SCHEDULE_CFG_NOT_FOUND", "Konfigurasi jadwal kerja karyawan tidak ditemukan")
	}
	return r.getByID(ctx, exec, id)
}

func (r *EmployeeScheduleConfigRepository) Delete(ctx context.Context, exec DBTX, id string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_schedule_configs WHERE id=$1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "EMP_SCHEDULE_CFG_NOT_FOUND", "Konfigurasi jadwal kerja karyawan tidak ditemukan")
	}
	return nil
}
