package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

const monthlySelect = `
	SELECT m.id::text, m.employee_id::text, e.full_name, e.employee_number,
	       (SELECT jp.name FROM hr.employee_assignments asg
	          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
	         WHERE asg.employee_id = e.id AND asg.is_active = true
	         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1),
	       e.home_outlet_id, o.name, m.period,
	       m.total_work_days, m.total_late_minutes, m.total_early_leave_minutes,
	       m.total_excused_late_minutes, m.total_excused_early_leave_minutes,
	       m.total_time_permit_count, m.total_leave_days::double precision,
	       m.total_overtime_minutes, m.total_absent_days::double precision,
	       m.total_official_duty_days::double precision,
	       m.processed_at, m.is_locked, m.locked_at, m.created_at, m.updated_at
	FROM attendance.monthly_attendance_summaries m
	JOIN hr.employees e ON e.id = m.employee_id
	LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
`

func scanMonthly(row pgx.Row, m *attdomain.MonthlyAttendanceSummary) error {
	return row.Scan(&m.ID, &m.EmployeeID, &m.EmployeeName, &m.EmployeeNumber, &m.PositionName,
		&m.OutletID, &m.OutletName, &m.Period,
		&m.TotalWorkDays, &m.TotalLateMinutes, &m.TotalEarlyLeaveMinutes,
		&m.TotalExcusedLateMinutes, &m.TotalExcusedEarlyLeaveMinutes,
		&m.TotalTimePermitCount, &m.TotalLeaveDays,
		&m.TotalOvertimeMinutes, &m.TotalAbsentDays, &m.TotalOfficialDutyDays,
		&m.ProcessedAt, &m.IsLocked, &m.LockedAt, &m.CreatedAt, &m.UpdatedAt)
}

func (r *Repository) ListMonthlySummaries(ctx context.Context, exec DBTX, f attdomain.MonthlyFilter) ([]attdomain.MonthlyAttendanceSummary, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE m.period = $1
		  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		  AND ($3::bool IS NULL OR m.is_locked = $3::bool)
		  AND ($4::int IS NULL OR (
		        SELECT asg.position_id FROM hr.employee_assignments asg
		        WHERE asg.employee_id = e.id AND asg.is_active = true
		        ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1) = $4::int)
		  AND ($5::text = '' OR e.full_name ILIKE '%' || $5::text || '%' OR e.employee_number ILIKE '%' || $5::text || '%')
	`
	args := []any{norm(f.Period), f.OutletID, f.Locked, f.PositionID, norm(f.Search)}
	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.monthly_attendance_summaries m
		JOIN hr.employees e ON e.id = m.employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, monthlySelect+where+`
		ORDER BY e.full_name ASC
		LIMIT $6 OFFSET $7
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.MonthlyAttendanceSummary, 0)
	for rows.Next() {
		var m attdomain.MonthlyAttendanceSummary
		if err := scanMonthly(rows, &m); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetMonthlySummary(ctx context.Context, exec DBTX, employeeID, period string) (*attdomain.MonthlyAttendanceSummary, error) {
	if exec == nil {
		exec = r.db
	}
	var m attdomain.MonthlyAttendanceSummary
	err := scanMonthly(exec.QueryRow(ctx, monthlySelect+`
		WHERE m.employee_id = $1::uuid AND m.period = $2
	`, employeeID, period), &m)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) IsPeriodLocked(ctx context.Context, exec DBTX, employeeID, period string) (bool, error) {
	if exec == nil {
		exec = r.db
	}
	var locked bool
	err := exec.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM attendance.monthly_attendance_summaries
			WHERE period = $2 AND is_locked = true
			  AND ($1::uuid IS NULL OR employee_id = $1::uuid)
		)
	`, strOrNil(employeeID), period).Scan(&locked)
	return locked, err
}

type UpsertMonthlyParams struct {
	EmployeeID                    string
	Period                        string
	TotalWorkDays                 int
	TotalLateMinutes              int
	TotalEarlyLeaveMinutes        int
	TotalExcusedLateMinutes       int
	TotalExcusedEarlyLeaveMinutes int
	TotalTimePermitCount          int
	TotalLeaveDays                float64
	TotalOvertimeMinutes          int
	TotalAbsentDays               float64
	TotalOfficialDutyDays         float64
}

func (r *Repository) UpsertMonthlySummary(ctx context.Context, exec DBTX, p UpsertMonthlyParams) error {
	_, err := exec.Exec(ctx, `
		INSERT INTO attendance.monthly_attendance_summaries
			(employee_id, period, total_work_days, total_late_minutes, total_early_leave_minutes,
			 total_excused_late_minutes, total_excused_early_leave_minutes, total_time_permit_count,
			 total_leave_days, total_overtime_minutes, total_absent_days, total_official_duty_days, processed_at)
		VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12, clock_timestamp())
		ON CONFLICT (employee_id, period) DO UPDATE SET
			total_work_days = EXCLUDED.total_work_days,
			total_late_minutes = EXCLUDED.total_late_minutes,
			total_early_leave_minutes = EXCLUDED.total_early_leave_minutes,
			total_excused_late_minutes = EXCLUDED.total_excused_late_minutes,
			total_excused_early_leave_minutes = EXCLUDED.total_excused_early_leave_minutes,
			total_time_permit_count = EXCLUDED.total_time_permit_count,
			total_leave_days = EXCLUDED.total_leave_days,
			total_overtime_minutes = EXCLUDED.total_overtime_minutes,
			total_absent_days = EXCLUDED.total_absent_days,
			total_official_duty_days = EXCLUDED.total_official_duty_days,
			processed_at = clock_timestamp(),
			updated_at = clock_timestamp()
		WHERE attendance.monthly_attendance_summaries.is_locked = false
	`, p.EmployeeID, p.Period, p.TotalWorkDays, p.TotalLateMinutes, p.TotalEarlyLeaveMinutes,
		p.TotalExcusedLateMinutes, p.TotalExcusedEarlyLeaveMinutes, p.TotalTimePermitCount,
		p.TotalLeaveDays, p.TotalOvertimeMinutes, p.TotalAbsentDays, p.TotalOfficialDutyDays)
	return mapDBError(err, "MONTHLY_SUMMARY_FAILED", "Rekap bulanan gagal disimpan")
}

// LockMonthlyPeriod sets is_locked for every row in the period; returns affected rows.
func (r *Repository) LockMonthlyPeriod(ctx context.Context, exec DBTX, period string, outletID *int, lock bool, actorID string) (int64, error) {
	var tag pgconn.CommandTag
	var err error
	if lock {
		tag, err = exec.Exec(ctx, `
			UPDATE attendance.monthly_attendance_summaries m
			SET is_locked = true, locked_at = clock_timestamp(), locked_by_employee_id = $3::uuid,
			    processed_at = COALESCE(m.processed_at, clock_timestamp()), updated_at = clock_timestamp()
			FROM hr.employees e
			WHERE e.id = m.employee_id AND m.period = $1
			  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		`, period, outletID, strOrNil(actorID))
	} else {
		tag, err = exec.Exec(ctx, `
			UPDATE attendance.monthly_attendance_summaries m
			SET is_locked = false, locked_at = NULL, locked_by_employee_id = NULL, updated_at = clock_timestamp()
			FROM hr.employees e
			WHERE e.id = m.employee_id AND m.period = $1
			  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		`, period, outletID)
	}
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ListEmployeeIDsWithDaily returns employees that have attendance rows in the period.
func (r *Repository) ListEmployeeIDsWithDaily(ctx context.Context, exec DBTX, period string, outletID *int) ([]string, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT DISTINCT d.employee_id::text
		FROM attendance.daily_attendances d
		JOIN hr.employees e ON e.id = d.employee_id
		WHERE d.work_date >= ($1 || '-01')::date AND d.work_date < (($1 || '-01')::date + INTERVAL '1 month')
		  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
	`, period, outletID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
