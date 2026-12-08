package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

type AttendanceLogFilter struct {
	EmployeeID     string
	OutletID       *int
	DateFrom       string
	DateTo         string
	LogType        string
	WithinGeofence *bool
	Search         string
	Page           int
	Limit          int
}

const attendanceLogSelect = `
	SELECT l.id::text, l.employee_id::text, e.full_name, e.employee_number,
	       l.outlet_id, o.code, o.name, l.work_location_id, wl.name,
	       l.log_type, l.logged_at, l.latitude::double precision, l.longitude::double precision,
	       l.distance_meters::double precision, l.photo_url, l.device_id, l.is_within_geofence, l.created_at
	FROM attendance.attendance_logs l
	JOIN hr.employees e ON e.id = l.employee_id
	LEFT JOIN master.outlets o ON o.id = l.outlet_id
	LEFT JOIN attendance.work_locations wl ON wl.id = l.work_location_id
`

func scanAttendanceLog(row pgx.Row, a *attdomain.AttendanceLog) error {
	return row.Scan(&a.ID, &a.EmployeeID, &a.EmployeeName, &a.EmployeeNumber,
		&a.OutletID, &a.OutletCode, &a.OutletName, &a.WorkLocationID, &a.WorkLocationName,
		&a.LogType, &a.LoggedAt, &a.Latitude, &a.Longitude, &a.DistanceMeters,
		&a.PhotoURL, &a.DeviceID, &a.IsWithinGeofence, &a.CreatedAt)
}

type InsertAttendanceLogParams struct {
	EmployeeID       string
	OutletID         *int
	WorkLocationID   *int
	LogType          string
	LoggedAt         time.Time
	Latitude         *float64
	Longitude        *float64
	DistanceMeters   *float64
	PhotoURL         *string
	IsWithinGeofence *bool
}

func (r *Repository) InsertAttendanceLog(ctx context.Context, exec DBTX, p InsertAttendanceLogParams) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.attendance_logs
			(employee_id, outlet_id, work_location_id, log_type, logged_at, latitude, longitude,
			 distance_meters, photo_url, is_within_geofence)
		VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING id::text
	`, p.EmployeeID, p.OutletID, p.WorkLocationID, p.LogType, p.LoggedAt, p.Latitude, p.Longitude,
		p.DistanceMeters, nullableStr(p.PhotoURL), p.IsWithinGeofence).Scan(&id)
	if err != nil {
		return "", mapDBError(err, "DUPLICATE_LOG", "Log presensi gagal disimpan")
	}
	return id, nil
}

func (r *Repository) GetAttendanceLog(ctx context.Context, exec DBTX, id string) (*attdomain.AttendanceLog, error) {
	if exec == nil {
		exec = r.db
	}
	var a attdomain.AttendanceLog
	err := scanAttendanceLog(exec.QueryRow(ctx, attendanceLogSelect+` WHERE l.id = $1::uuid`, id), &a)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "LOG_NOT_FOUND", "Log presensi tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *Repository) ListAttendanceLogs(ctx context.Context, exec DBTX, f AttendanceLogFilter) ([]attdomain.AttendanceLog, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::uuid IS NULL OR l.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR l.outlet_id = $2::int)
		  AND ($3::date IS NULL OR l.logged_at >= $3::date)
		  AND ($4::date IS NULL OR l.logged_at < ($4::date + INTERVAL '1 day'))
		  AND ($5::text = '' OR l.log_type = $5::text)
		  AND ($6::bool IS NULL OR l.is_within_geofence = $6::bool)
		  AND ($7::text = '' OR e.full_name ILIKE '%' || $7::text || '%' OR e.employee_number ILIKE '%' || $7::text || '%')
	`
	args := []any{strOrNil(f.EmployeeID), f.OutletID, strOrNil(f.DateFrom), strOrNil(f.DateTo),
		strings.ToUpper(norm(f.LogType)), f.WithinGeofence, norm(f.Search)}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.attendance_logs l
		JOIN hr.employees e ON e.id = l.employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, attendanceLogSelect+where+`
		ORDER BY l.logged_at DESC
		LIMIT $8 OFFSET $9
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.AttendanceLog, 0)
	for rows.Next() {
		var a attdomain.AttendanceLog
		if err := scanAttendanceLog(rows, &a); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// -----------------------------------------------------------------------------
// DAILY ATTENDANCE
// -----------------------------------------------------------------------------

const dailySelect = `
	SELECT d.id::text, d.employee_id::text, e.full_name, e.employee_number,
	       (SELECT jp.name FROM hr.employee_assignments asg
	          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
	         WHERE asg.employee_id = e.id AND asg.is_active = true
	         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1),
	       (SELECT jl.name FROM hr.employee_assignments asg
	          LEFT JOIN hr.job_levels jl ON jl.id = asg.job_level_id
	         WHERE asg.employee_id = e.id AND asg.is_active = true
	         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1),
	       d.work_date::text, d.schedule_id::text, d.shift_id, s.name, s.code, s.start_time::text, s.end_time::text,
	       d.outlet_id, o.code, o.name,
	       d.clock_in_at, d.clock_out_at, d.clock_in_log_id::text, d.clock_out_log_id::text, d.work_location_id,
	       d.total_work_minutes, d.late_minutes, d.early_leave_minutes,
	       d.excused_late_minutes, d.excused_early_leave_minutes,
	       d.late_permit_id::text, d.early_leave_permit_id::text,
	       lp.permit_number, to_char(lp.permitted_time, 'HH24:MI'),
	       ep.permit_number, to_char(ep.permitted_time, 'HH24:MI'),
	       d.overtime_minutes,
	       d.status, d.is_verified, d.verified_by_employee_id::text, ve.full_name, d.verified_at,
	       d.created_at, d.updated_at
	FROM attendance.daily_attendances d
	JOIN hr.employees e ON e.id = d.employee_id
	LEFT JOIN attendance.shifts s ON s.id = d.shift_id
	LEFT JOIN master.outlets o ON o.id = d.outlet_id
	LEFT JOIN hr.employees ve ON ve.id = d.verified_by_employee_id
	LEFT JOIN attendance.attendance_permits lp ON lp.id = d.late_permit_id
	LEFT JOIN attendance.attendance_permits ep ON ep.id = d.early_leave_permit_id
`

func scanDaily(row pgx.Row, d *attdomain.DailyAttendance) error {
	return row.Scan(&d.ID, &d.EmployeeID, &d.EmployeeName, &d.EmployeeNumber,
		&d.PositionName, &d.JobLevelName,
		&d.WorkDate, &d.ScheduleID, &d.ShiftID, &d.ShiftName, &d.ShiftCode, &d.ShiftStart, &d.ShiftEnd,
		&d.OutletID, &d.OutletCode, &d.OutletName,
		&d.ClockInAt, &d.ClockOutAt, &d.ClockInLogID, &d.ClockOutLogID, &d.WorkLocationID,
		&d.TotalWorkMinutes, &d.LateMinutes, &d.EarlyLeaveMinutes,
		&d.ExcusedLateMinutes, &d.ExcusedEarlyLeaveMinutes,
		&d.LatePermitID, &d.EarlyLeavePermitID,
		&d.LatePermitNumber, &d.LatePermittedTime,
		&d.EarlyLeavePermitNumber, &d.EarlyLeavePermittedTime,
		&d.OvertimeMinutes,
		&d.Status, &d.IsVerified, &d.VerifiedByEmployeeID, &d.VerifiedByName, &d.VerifiedAt,
		&d.CreatedAt, &d.UpdatedAt)
}

func (r *Repository) GetDailyByID(ctx context.Context, exec DBTX, id string) (*attdomain.DailyAttendance, error) {
	if exec == nil {
		exec = r.db
	}
	var d attdomain.DailyAttendance
	err := scanDaily(exec.QueryRow(ctx, dailySelect+` WHERE d.id = $1::uuid`, id), &d)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "DAILY_NOT_FOUND", "Rekap kehadiran harian tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) GetDailyByEmployeeDate(ctx context.Context, exec DBTX, employeeID, workDate string) (*attdomain.DailyAttendance, error) {
	if exec == nil {
		exec = r.db
	}
	var d attdomain.DailyAttendance
	err := scanDaily(exec.QueryRow(ctx, dailySelect+` WHERE d.employee_id = $1::uuid AND d.work_date = $2::date`, employeeID, workDate), &d)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) ListDailySummaries(ctx context.Context, exec DBTX, f attdomain.DailySummaryFilter) ([]attdomain.DailyAttendance, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::uuid IS NULL OR d.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR d.outlet_id = $2::int)
		  AND ($3::date IS NULL OR d.work_date >= $3::date)
		  AND ($4::date IS NULL OR d.work_date <= $4::date)
		  AND ($5::int IS NULL OR (
		        SELECT asg.position_id FROM hr.employee_assignments asg
		        WHERE asg.employee_id = d.employee_id AND asg.is_active = true
		        ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1) = $5::int)
		  AND ($6::int IS NULL OR (
		        SELECT asg.job_level_id FROM hr.employee_assignments asg
		        WHERE asg.employee_id = d.employee_id AND asg.is_active = true
		        ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1) = $6::int)
		  AND ($7::int IS NULL OR d.shift_id = $7::int)
		  AND ($8::text = '' OR d.status = $8::text)
		  AND ($9::bool IS NULL OR d.is_verified = $9::bool)
		  AND ($10::text = '' OR e.full_name ILIKE '%' || $10::text || '%' OR e.employee_number ILIKE '%' || $10::text || '%')
	`
	args := []any{strOrNil(f.EmployeeID), f.OutletID, strOrNil(f.DateFrom), strOrNil(f.DateTo),
		f.PositionID, f.JobLevelID, f.ShiftID, strings.ToUpper(norm(f.Status)), f.IsVerified, norm(f.Search)}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.daily_attendances d
		JOIN hr.employees e ON e.id = d.employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, dailySelect+where+`
		ORDER BY d.work_date DESC, e.full_name ASC
		LIMIT $11 OFFSET $12
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.DailyAttendance, 0)
	for rows.Next() {
		var d attdomain.DailyAttendance
		if err := scanDaily(rows, &d); err != nil {
			return nil, 0, err
		}
		out = append(out, d)
	}
	return out, total, rows.Err()
}

type UpsertClockInParams struct {
	EmployeeID         string
	WorkDate           string
	ScheduleID         *string
	ShiftID            *int
	OutletID           *int
	WorkLocationID     *int
	ClockInAt          time.Time
	ClockInLogID       string
	LateMinutes        int
	ExcusedLateMinutes int
	LatePermitID       *string
	Status             string
}

func (r *Repository) UpsertClockIn(ctx context.Context, exec DBTX, p UpsertClockInParams) (*attdomain.DailyAttendance, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.daily_attendances
			(employee_id, work_date, schedule_id, shift_id, outlet_id, work_location_id,
			 clock_in_at, clock_in_log_id, late_minutes, excused_late_minutes, late_permit_id, status)
		VALUES ($1::uuid,$2::date,$3::uuid,$4,$5,$6,$7,$8::uuid,$9,$10,$11::uuid,$12)
		ON CONFLICT (employee_id, work_date) DO UPDATE SET
			schedule_id = COALESCE(attendance.daily_attendances.schedule_id, EXCLUDED.schedule_id),
			shift_id = COALESCE(EXCLUDED.shift_id, attendance.daily_attendances.shift_id),
			outlet_id = COALESCE(EXCLUDED.outlet_id, attendance.daily_attendances.outlet_id),
			work_location_id = EXCLUDED.work_location_id,
			clock_in_at = EXCLUDED.clock_in_at,
			clock_in_log_id = EXCLUDED.clock_in_log_id,
			late_minutes = EXCLUDED.late_minutes,
			excused_late_minutes = EXCLUDED.excused_late_minutes,
			late_permit_id = EXCLUDED.late_permit_id,
			status = EXCLUDED.status,
			updated_at = clock_timestamp()
		RETURNING id::text
	`, p.EmployeeID, p.WorkDate, p.ScheduleID, p.ShiftID, p.OutletID, p.WorkLocationID,
		p.ClockInAt, p.ClockInLogID, p.LateMinutes, p.ExcusedLateMinutes, p.LatePermitID, p.Status).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "DAILY_UPSERT_FAILED", "Rekap kehadiran harian gagal disimpan")
	}
	return r.GetDailyByID(ctx, exec, id)
}

type UpdateClockOutParams struct {
	DailyID                  string
	ClockOutAt               time.Time
	ClockOutLogID            string
	TotalWorkMinutes         int
	EarlyLeaveMinutes        int
	ExcusedEarlyLeaveMinutes int
	EarlyLeavePermitID       *string
	Status                   string
}

func (r *Repository) UpdateClockOut(ctx context.Context, exec DBTX, p UpdateClockOutParams) (*attdomain.DailyAttendance, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.daily_attendances
		SET clock_out_at = $2, clock_out_log_id = $3::uuid, total_work_minutes = $4,
		    early_leave_minutes = $5, excused_early_leave_minutes = $6,
		    early_leave_permit_id = $7::uuid, status = $8, updated_at = clock_timestamp()
		WHERE id = $1::uuid
	`, p.DailyID, p.ClockOutAt, p.ClockOutLogID, p.TotalWorkMinutes,
		p.EarlyLeaveMinutes, p.ExcusedEarlyLeaveMinutes, p.EarlyLeavePermitID, p.Status)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "DAILY_NOT_FOUND", "Rekap kehadiran harian tidak ditemukan")
	}
	return r.GetDailyByID(ctx, exec, p.DailyID)
}

type RecalcDailyParams struct {
	DailyID                  string
	ShiftID                  *int
	ScheduleID               *string
	OutletID                 *int
	ClockInAt                *time.Time
	ClockOutAt               *time.Time
	LateMinutes              int
	EarlyLeaveMinutes        int
	ExcusedLateMinutes       int
	ExcusedEarlyLeaveMinutes int
	LatePermitID             *string
	EarlyLeavePermitID       *string
	TotalWorkMinutes         *int
	Status                   string
}

// ApplyDailyRecalculation persists write-through calculations (clock, edit shift, correction approval, permit decision).
func (r *Repository) ApplyDailyRecalculation(ctx context.Context, exec DBTX, p RecalcDailyParams) (*attdomain.DailyAttendance, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.daily_attendances
		SET shift_id = $2,
		    schedule_id = COALESCE($3::uuid, schedule_id),
		    outlet_id = COALESCE($4::int, outlet_id),
		    clock_in_at = $5,
		    clock_out_at = $6,
		    late_minutes = $7,
		    early_leave_minutes = $8,
		    excused_late_minutes = $9,
		    excused_early_leave_minutes = $10,
		    late_permit_id = $11::uuid,
		    early_leave_permit_id = $12::uuid,
		    total_work_minutes = $13,
		    status = $14,
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid
	`, p.DailyID, p.ShiftID, p.ScheduleID, p.OutletID, p.ClockInAt, p.ClockOutAt,
		p.LateMinutes, p.EarlyLeaveMinutes, p.ExcusedLateMinutes, p.ExcusedEarlyLeaveMinutes,
		p.LatePermitID, p.EarlyLeavePermitID, p.TotalWorkMinutes, p.Status)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "DAILY_NOT_FOUND", "Rekap kehadiran harian tidak ditemukan")
	}
	return r.GetDailyByID(ctx, exec, p.DailyID)
}

func (r *Repository) SetDailyVerified(ctx context.Context, exec DBTX, dailyID, verifierID string) (*attdomain.DailyAttendance, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.daily_attendances
		SET is_verified = true, verified_by_employee_id = $2::uuid, verified_at = clock_timestamp(),
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid
	`, dailyID, verifierID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "DAILY_NOT_FOUND", "Rekap kehadiran harian tidak ditemukan")
	}
	return r.GetDailyByID(ctx, exec, dailyID)
}

// UpsertDailyStatusRange writes ON_LEAVE rows for each date in the approved leave period.
func (r *Repository) UpsertDailyStatusRange(ctx context.Context, exec DBTX, employeeID, from, to, status string, shiftID *int, outletID *int) error {
	_, err := exec.Exec(ctx, `
		INSERT INTO attendance.daily_attendances (employee_id, work_date, shift_id, outlet_id, status)
		SELECT $1::uuid, d::date,
		       COALESCE($5::int, (SELECT ws.shift_id FROM attendance.work_schedules ws
		                          WHERE ws.employee_id = $1::uuid AND ws.work_date = d::date
		                          ORDER BY ws.created_at ASC LIMIT 1)),
		       COALESCE($6::int, (SELECT ws.outlet_id FROM attendance.work_schedules ws
		                          WHERE ws.employee_id = $1::uuid AND ws.work_date = d::date
		                          ORDER BY ws.created_at ASC LIMIT 1)),
		       $4
		FROM generate_series($2::date, $3::date, INTERVAL '1 day') AS d
		ON CONFLICT (employee_id, work_date) DO UPDATE SET
			status = EXCLUDED.status,
			shift_id = COALESCE(attendance.daily_attendances.shift_id, EXCLUDED.shift_id),
			outlet_id = COALESCE(attendance.daily_attendances.outlet_id, EXCLUDED.outlet_id),
			updated_at = clock_timestamp()
	`, employeeID, from, to, status, shiftID, outletID)
	return err
}

// ListDailyForPeriod feeds the monthly aggregation (computed in Go, never in SQL SP).
func (r *Repository) ListDailyForPeriod(ctx context.Context, exec DBTX, period string, outletID *int, employeeIDs []string) ([]attdomain.DailyAttendance, error) {
	if exec == nil {
		exec = r.db
	}
	dateFrom := period + "-01"
	dateTo := period + "-01"
	rows, err := exec.Query(ctx, dailySelect+`
		WHERE d.work_date >= $1::date AND d.work_date < ($1::date + INTERVAL '1 month')
		  AND ($2::int IS NULL OR d.outlet_id = $2::int)
		  AND (cardinality($3::uuid[]) = 0 OR d.employee_id = ANY($3::uuid[]))
		ORDER BY d.employee_id, d.work_date
	`, dateFrom, outletID, employeeIDs)
	_ = dateTo
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.DailyAttendance, 0)
	for rows.Next() {
		var d attdomain.DailyAttendance
		if err := scanDaily(rows, &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
