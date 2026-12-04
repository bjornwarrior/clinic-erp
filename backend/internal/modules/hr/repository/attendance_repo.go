package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

type AttendanceRepository struct {
	db *pgxpool.Pool
}

func NewAttendanceRepository(db *pgxpool.Pool) *AttendanceRepository {
	return &AttendanceRepository{db: db}
}

func (r *AttendanceRepository) HasApprovedOfficialDuty(ctx context.Context, employeeID, workDate string) (bool, *int, error) {
	var targetOutletID *int
	err := r.db.QueryRow(ctx, `
		SELECT target_outlet_id
		FROM attendance.official_duties
		WHERE employee_id = $1::uuid
		  AND status IN ('APPROVED', 'COMPLETED')
		  AND $2::date BETWEEN start_date AND end_date
		ORDER BY created_at DESC
		LIMIT 1
	`, employeeID, workDate).Scan(&targetOutletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, targetOutletID, nil
}

func (r *AttendanceRepository) GetActiveWorkLocation(ctx context.Context, locationID *string, outletID *int) (*domain.WorkLocation, error) {
	var w domain.WorkLocation
	var err error
	if locationID != nil && *locationID != "" {
		err = r.db.QueryRow(ctx, `
			SELECT id::text, outlet_id, code, name, latitude::double precision, longitude::double precision, radius_meters
			FROM attendance.work_locations
			WHERE id = $1::uuid AND is_active = true
		`, *locationID).Scan(&w.ID, &w.OutletID, &w.Code, &w.Name, &w.Latitude, &w.Longitude, &w.RadiusMeters)
	} else if outletID != nil {
		err = r.db.QueryRow(ctx, `
			SELECT id::text, outlet_id, code, name, latitude::double precision, longitude::double precision, radius_meters
			FROM attendance.work_locations
			WHERE outlet_id = $1 AND is_active = true
			ORDER BY created_at ASC
			LIMIT 1
		`, *outletID).Scan(&w.ID, &w.OutletID, &w.Code, &w.Name, &w.Latitude, &w.Longitude, &w.RadiusMeters)
	} else {
		return nil, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *AttendanceRepository) RecordClockEvent(
	ctx context.Context,
	req domain.ClockAttendanceRequest,
	loggedAt time.Time,
	withinGeofence *bool,
	resolvedLocationID *string,
) (*domain.AttendanceLog, *domain.DailyAttendance, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var logEntry domain.AttendanceLog
	err = tx.QueryRow(ctx, `
		INSERT INTO attendance.attendance_logs (
			employee_id, outlet_id, work_location_id, log_type, logged_at,
			latitude, longitude, photo_url, device_id, is_within_geofence
		)
		VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text, employee_id::text, outlet_id, work_location_id::text,
				  log_type, logged_at, latitude::double precision, longitude::double precision,
				  photo_url, device_id, is_within_geofence, created_at
	`, req.EmployeeID, req.OutletID, resolvedLocationID, req.LogType, loggedAt, req.Latitude, req.Longitude, nullableStr(req.PhotoURL), req.DeviceID, withinGeofence).Scan(
		&logEntry.ID, &logEntry.EmployeeID, &logEntry.OutletID, &logEntry.WorkLocationID,
		&logEntry.LogType, &logEntry.LoggedAt, &logEntry.Latitude, &logEntry.Longitude,
		&logEntry.PhotoURL, &logEntry.DeviceID, &logEntry.IsWithinGeofence, &logEntry.CreatedAt,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("insert attendance log: %w", err)
	}

	workDate := loggedAt.Format("2006-01-02")

	// Find active scheduled shift for employee on workDate
	var (
		schedID     *string
		shiftID     *string
		shiftStart  *string
		shiftEnd    *string
		graceMin    int
	)
	err = tx.QueryRow(ctx, `
		SELECT ws.id::text, ws.shift_id::text, sh.start_time::text, sh.end_time::text, sh.grace_minutes
		FROM attendance.work_schedules ws
		JOIN attendance.shifts sh ON sh.id = ws.shift_id
		WHERE ws.employee_id = $1::uuid
		  AND ws.work_date = $2::date
		  AND ws.status <> 'CANCELLED'
		ORDER BY sh.start_time ASC
		LIMIT 1
	`, req.EmployeeID, workDate).Scan(&schedID, &shiftID, &shiftStart, &shiftEnd, &graceMin)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}

	var dailyID string
	var existingClockIn *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id::text, clock_in_at
		FROM attendance.daily_attendances
		WHERE employee_id = $1::uuid AND work_date = $2::date
		FOR UPDATE
	`, req.EmployeeID, workDate).Scan(&dailyID, &existingClockIn)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}

	if req.LogType == "CLOCK_IN" {
		lateMinutes := 0
		status := "PRESENT"
		if shiftStart != nil {
			if stTime, parseErr := time.ParseInLocation("2006-01-02 15:04:05", workDate+" "+*shiftStart, loggedAt.Location()); parseErr == nil {
				diff := int(loggedAt.Sub(stTime).Minutes())
				if diff > graceMin {
					lateMinutes = diff
					status = "LATE"
				}
			}
		}
		if dailyID == "" {
			if err := tx.QueryRow(ctx, `
				INSERT INTO attendance.daily_attendances (
					employee_id, work_date, schedule_id, shift_id,
					clock_in_at, clock_in_log_id, work_location_id, late_minutes, status
				)
				VALUES ($1::uuid, $2::date, $3::uuid, $4::uuid, $5, $6::uuid, $7::uuid, $8, $9)
				RETURNING id::text
			`, req.EmployeeID, workDate, schedID, shiftID, loggedAt, logEntry.ID, resolvedLocationID, lateMinutes, status).Scan(&dailyID); err != nil {
				return nil, nil, err
			}
		} else if existingClockIn == nil {
			if _, err := tx.Exec(ctx, `
				UPDATE attendance.daily_attendances
				SET clock_in_at = $2, clock_in_log_id = $3::uuid, work_location_id = COALESCE($4::uuid, work_location_id),
					late_minutes = $5, status = $6, updated_at = NOW()
				WHERE id = $1::uuid
			`, dailyID, loggedAt, logEntry.ID, resolvedLocationID, lateMinutes, status); err != nil {
				return nil, nil, err
			}
		}
	} else {
		// CLOCK_OUT
		if dailyID == "" {
			if err := tx.QueryRow(ctx, `
				INSERT INTO attendance.daily_attendances (
					employee_id, work_date, schedule_id, shift_id,
					clock_out_at, clock_out_log_id, work_location_id, status
				)
				VALUES ($1::uuid, $2::date, $3::uuid, $4::uuid, $5, $6::uuid, $7::uuid, 'PRESENT')
				RETURNING id::text
			`, req.EmployeeID, workDate, schedID, shiftID, loggedAt, logEntry.ID, resolvedLocationID).Scan(&dailyID); err != nil {
				return nil, nil, err
			}
		} else {
			var workMin *int
			if existingClockIn != nil {
				mins := int(loggedAt.Sub(*existingClockIn).Minutes())
				if mins < 0 {
					mins = 0
				}
				workMin = &mins
			}
			if _, err := tx.Exec(ctx, `
				UPDATE attendance.daily_attendances
				SET clock_out_at = $2, clock_out_log_id = $3::uuid, total_work_minutes = COALESCE($4, total_work_minutes), updated_at = NOW()
				WHERE id = $1::uuid
			`, dailyID, loggedAt, logEntry.ID, workMin); err != nil {
				return nil, nil, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}

	dailyList, err := r.ListDailyAttendances(ctx, &req.EmployeeID, &workDate, &workDate)
	if err != nil {
		return &logEntry, nil, nil
	}
	if len(dailyList) > 0 {
		return &logEntry, &dailyList[0], nil
	}
	return &logEntry, nil, nil
}

func (r *AttendanceRepository) ListDailyAttendances(ctx context.Context, employeeID *string, startDate, endDate *string) ([]domain.DailyAttendance, error) {
	rows, err := r.db.Query(ctx, `
		SELECT da.id::text, da.employee_id::text, e.full_name, e.employee_number,
			   da.work_date::text, da.schedule_id::text, da.shift_id::text, sh.name,
			   da.clock_in_at, da.clock_out_at, da.clock_in_log_id::text, da.clock_out_log_id::text,
			   da.work_location_id::text, da.total_work_minutes, da.late_minutes, da.early_leave_minutes,
			   da.overtime_minutes, da.status, da.is_verified, da.verified_by_employee_id::text,
			   da.created_at, da.updated_at
		FROM attendance.daily_attendances da
		JOIN hr.employees e ON e.id = da.employee_id
		LEFT JOIN attendance.shifts sh ON sh.id = da.shift_id
		WHERE ($1::uuid IS NULL OR da.employee_id = $1::uuid)
		  AND ($2::date IS NULL OR da.work_date >= $2::date)
		  AND ($3::date IS NULL OR da.work_date <= $3::date)
		ORDER BY da.work_date DESC, e.full_name ASC
	`, employeeID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DailyAttendance, 0)
	for rows.Next() {
		var d domain.DailyAttendance
		if err := rows.Scan(
			&d.ID, &d.EmployeeID, &d.EmployeeName, &d.EmployeeNo,
			&d.WorkDate, &d.ScheduleID, &d.ShiftID, &d.ShiftName,
			&d.ClockInAt, &d.ClockOutAt, &d.ClockInLogID, &d.ClockOutLogID,
			&d.WorkLocationID, &d.TotalWorkMinutes, &d.LateMinutes, &d.EarlyLeaveMinutes,
			&d.OvertimeMinutes, &d.Status, &d.IsVerified, &d.VerifiedByEmployeeID,
			&d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *AttendanceRepository) ListCorrections(ctx context.Context, employeeID *string) ([]domain.AttendanceCorrection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ac.id::text, ac.employee_id::text, e.full_name, ac.daily_attendance_id::text,
			   da.work_date::text, ac.correction_type, ac.requested_at, ac.reason,
			   ac.status, ac.reviewed_by_employee_id::text, ac.reviewed_at, ac.created_at, ac.updated_at
		FROM attendance.attendance_corrections ac
		JOIN hr.employees e ON e.id = ac.employee_id
		LEFT JOIN attendance.daily_attendances da ON da.id = ac.daily_attendance_id
		WHERE ($1::uuid IS NULL OR ac.employee_id = $1::uuid)
		ORDER BY ac.created_at DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AttendanceCorrection, 0)
	for rows.Next() {
		var c domain.AttendanceCorrection
		if err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.EmployeeName, &c.DailyAttendanceID,
			&c.WorkDate, &c.CorrectionType, &c.RequestedAt, &c.Reason,
			&c.Status, &c.ReviewedByEmployeeID, &c.ReviewedAt, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *AttendanceRepository) CreateCorrection(ctx context.Context, req domain.CreateCorrectionRequest) (*domain.AttendanceCorrection, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.attendance_corrections (employee_id, daily_attendance_id, correction_type, reason, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, 'PENDING')
		RETURNING id::text
	`, req.EmployeeID, nullableStr(req.DailyAttendanceID), req.CorrectionType, strings.TrimSpace(req.Reason)).Scan(&id)
	if err != nil {
		return nil, err
	}
	list, err := r.ListCorrections(ctx, &req.EmployeeID)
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

func (r *AttendanceRepository) DecideCorrection(ctx context.Context, correctionID string, req domain.DecideCorrectionRequest) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		status     string
		dailyID    *string
		employeeID string
	)
	err = tx.QueryRow(ctx, `
		SELECT status, daily_attendance_id::text, employee_id::text
		FROM attendance.attendance_corrections
		WHERE id = $1::uuid
		FOR UPDATE
	`, correctionID).Scan(&status, &dailyID, &employeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.NewAppError(domain.ErrNotFound, "CORRECTION_NOT_FOUND", "Koreksi absensi tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if status != "PENDING" {
		return domain.NewAppError(domain.ErrConflict, "CORRECTION_ALREADY_DECIDED", "Koreksi absensi sudah diproses sebelumnya")
	}

	if req.Decision == "APPROVED" && dailyID != nil && *dailyID != "" {
		var oldIn, oldOut *time.Time
		var oldStatus string
		if err := tx.QueryRow(ctx, `
			SELECT clock_in_at, clock_out_at, status
			FROM attendance.daily_attendances
			WHERE id = $1::uuid
			FOR UPDATE
		`, *dailyID).Scan(&oldIn, &oldOut, &oldStatus); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE attendance.daily_attendances
			SET clock_in_at = COALESCE($2::timestamptz, clock_in_at),
				clock_out_at = COALESCE($3::timestamptz, clock_out_at),
				status = COALESCE($4, status),
				is_verified = true,
				verified_by_employee_id = $5::uuid,
				updated_at = NOW()
			WHERE id = $1::uuid
		`, *dailyID, nullableStr(req.ClockInAt), nullableStr(req.ClockOutAt), nullableStr(req.Status), nullableStr(req.ReviewedByEmployeeID)); err != nil {
			return err
		}

		oldVal, _ := json.Marshal(map[string]interface{}{"clock_in_at": oldIn, "clock_out_at": oldOut, "status": oldStatus})
		newVal, _ := json.Marshal(map[string]interface{}{"clock_in_at": req.ClockInAt, "clock_out_at": req.ClockOutAt, "status": req.Status})
		if _, err := tx.Exec(ctx, `
			INSERT INTO attendance.attendance_audit_logs (entity_type, entity_id, action, actor_employee_id, old_values, new_values)
			VALUES ('CORRECTION', $1::uuid, 'APPROVED', $2::uuid, $3::jsonb, $4::jsonb)
		`, correctionID, nullableStr(req.ReviewedByEmployeeID), string(oldVal), string(newVal)); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE attendance.attendance_corrections
		SET status = $2, reviewed_by_employee_id = $3::uuid, reviewed_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, correctionID, req.Decision, nullableStr(req.ReviewedByEmployeeID)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// Official Duties
func (r *AttendanceRepository) ListOfficialDuties(ctx context.Context, employeeID *string) ([]domain.OfficialDuty, error) {
	rows, err := r.db.Query(ctx, `
		SELECT od.id::text, od.duty_number, od.employee_id::text, e.full_name,
			   od.target_outlet_id, o.name, od.start_date::text, od.end_date::text,
			   od.reason, od.assignment_letter_no, od.status,
			   od.approved_by_employee_id::text, od.approved_at, od.created_at, od.updated_at
		FROM attendance.official_duties od
		JOIN hr.employees e ON e.id = od.employee_id
		LEFT JOIN master.outlets o ON o.id = od.target_outlet_id
		WHERE ($1::uuid IS NULL OR od.employee_id = $1::uuid)
		ORDER BY od.start_date DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OfficialDuty, 0)
	for rows.Next() {
		var d domain.OfficialDuty
		if err := rows.Scan(
			&d.ID, &d.DutyNumber, &d.EmployeeID, &d.EmployeeName,
			&d.TargetOutletID, &d.TargetOutletName, &d.StartDate, &d.EndDate,
			&d.Reason, &d.AssignmentLetterNo, &d.Status,
			&d.ApprovedByEmployeeID, &d.ApprovedAt, &d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *AttendanceRepository) CreateOfficialDuty(ctx context.Context, dutyNo string, req domain.CreateOfficialDutyRequest) (*domain.OfficialDuty, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.official_duties (duty_number, employee_id, target_outlet_id, start_date, end_date, reason, assignment_letter_no, status)
		VALUES ($1, $2::uuid, $3, $4::date, $5::date, $6, $7, 'PENDING')
		RETURNING id::text
	`, dutyNo, req.EmployeeID, req.TargetOutletID, req.StartDate, req.EndDate, strings.TrimSpace(req.Reason), nullableStr(req.AssignmentLetterNo)).Scan(&id)
	if err != nil {
		return nil, err
	}
	list, err := r.ListOfficialDuties(ctx, &req.EmployeeID)
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		if d.ID == id {
			return &d, nil
		}
	}
	return nil, nil
}

func (r *AttendanceRepository) DecideOfficialDuty(ctx context.Context, dutyID string, req domain.DecideOfficialDutyRequest) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE attendance.official_duties
		SET status = $2, approved_by_employee_id = $3::uuid, approved_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, dutyID, req.Decision, nullableStr(req.ApprovedByEmployeeID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "OFFICIAL_DUTY_NOT_FOUND", "Surat dinas luar tidak ditemukan")
	}
	return nil
}

// Monthly Attendance Summaries (Payroll Bridge)
func (r *AttendanceRepository) ListMonthlySummaries(ctx context.Context, period string, outletID *int) ([]domain.MonthlyAttendanceSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ms.id::text, ms.employee_id::text, e.full_name, e.employee_number,
			   e.home_outlet_id, o.name, ms.period,
			   ms.total_work_days, ms.total_late_minutes, ms.total_leave_days,
			   ms.total_overtime_minutes, ms.total_absent_days, ms.total_official_duty_days,
			   ms.processed_at, ms.is_locked, ms.created_at, ms.updated_at
		FROM attendance.monthly_attendance_summaries ms
		JOIN hr.employees e ON e.id = ms.employee_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		WHERE ($1 = '' OR ms.period = $1)
		  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		ORDER BY ms.period DESC, e.full_name ASC
	`, strings.TrimSpace(period), outletID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MonthlyAttendanceSummary, 0)
	for rows.Next() {
		var m domain.MonthlyAttendanceSummary
		if err := rows.Scan(
			&m.ID, &m.EmployeeID, &m.EmployeeName, &m.EmployeeNo,
			&m.OutletID, &m.OutletName, &m.Period,
			&m.TotalWorkDays, &m.TotalLateMinutes, &m.TotalLeaveDays,
			&m.TotalOvertimeMinutes, &m.TotalAbsentDays, &m.TotalOfficialDutyDays,
			&m.ProcessedAt, &m.IsLocked, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *AttendanceRepository) GenerateMonthlySummaries(ctx context.Context, period, startDate, endDate string, outletID *int) ([]domain.MonthlyAttendanceSummary, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Refuse regeneration if any matching employee summary for this period is already locked
	var lockedExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM attendance.monthly_attendance_summaries ms
			JOIN hr.employees e ON e.id = ms.employee_id
			WHERE ms.period = $1
			  AND ms.is_locked = true
			  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		)
	`, period, outletID).Scan(&lockedExists); err != nil {
		return nil, err
	}
	if lockedExists {
		return nil, domain.NewAppError(domain.ErrPeriodLocked, "ATTENDANCE_PERIOD_LOCKED", "Rekap absensi periode "+period+" sudah dikunci; buka kunci terlebih dahulu untuk regenerate")
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO attendance.monthly_attendance_summaries (
			employee_id, period, total_work_days, total_late_minutes,
			total_leave_days, total_overtime_minutes, total_absent_days, total_official_duty_days,
			processed_at, is_locked
		)
		SELECT
			e.id,
			$1 AS period,
			COALESCE(COUNT(da.id) FILTER (WHERE da.status IN ('PRESENT','LATE','OFFICIAL_DUTY')), 0)::int AS total_work_days,
			COALESCE(SUM(da.late_minutes), 0)::int AS total_late_minutes,
			COALESCE(COUNT(da.id) FILTER (WHERE da.status = 'ON_LEAVE'), 0)::numeric(6,2) AS total_leave_days,
			COALESCE((
				SELECT SUM(ROUND(ol.actual_minutes * ol.multiplier))::int
				FROM attendance.overtime_logs ol
				JOIN attendance.overtime_requests orq ON orq.id = ol.overtime_request_id
				WHERE ol.employee_id = e.id
				  AND ol.is_verified = true
				  AND orq.status = 'APPROVED'
				  AND ol.work_date BETWEEN $2::date AND $3::date
			), 0)::int AS total_overtime_minutes,
			COALESCE(COUNT(da.id) FILTER (WHERE da.status = 'ABSENT'), 0)::numeric(6,2) AS total_absent_days,
			COALESCE(COUNT(da.id) FILTER (WHERE da.status = 'OFFICIAL_DUTY'), 0)::numeric(6,2) AS total_official_duty_days,
			NOW(),
			false
		FROM hr.employees e
		LEFT JOIN attendance.daily_attendances da
			   ON da.employee_id = e.id
			  AND da.work_date BETWEEN $2::date AND $3::date
		WHERE e.is_active = true
		  AND ($4::int IS NULL OR e.home_outlet_id = $4::int)
		GROUP BY e.id
		ON CONFLICT (employee_id, period) DO UPDATE SET
			total_work_days = EXCLUDED.total_work_days,
			total_late_minutes = EXCLUDED.total_late_minutes,
			total_leave_days = EXCLUDED.total_leave_days,
			total_overtime_minutes = EXCLUDED.total_overtime_minutes,
			total_absent_days = EXCLUDED.total_absent_days,
			total_official_duty_days = EXCLUDED.total_official_duty_days,
			processed_at = NOW(),
			updated_at = NOW()
	`, period, startDate, endDate, outletID); err != nil {
		return nil, fmt.Errorf("generate monthly attendance summaries: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.ListMonthlySummaries(ctx, period, outletID)
}

func (r *AttendanceRepository) SetMonthlySummaryLock(ctx context.Context, req domain.LockMonthlySummaryRequest) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE attendance.monthly_attendance_summaries ms
		SET is_locked = $2, updated_at = NOW()
		FROM hr.employees e
		WHERE ms.employee_id = e.id
		  AND ms.period = $1
		  AND ($3::int IS NULL OR e.home_outlet_id = $3::int)
	`, req.Period, req.Lock, req.OutletID)
	if err != nil {
		return 0, err
	}

	action := "LOCKED"
	if !req.Lock {
		action = "UPDATED"
	}
	payload, _ := json.Marshal(map[string]interface{}{"period": req.Period, "is_locked": req.Lock, "outlet_id": req.OutletID})
	_, _ = tx.Exec(ctx, `
		INSERT INTO attendance.attendance_audit_logs (entity_type, entity_id, action, actor_employee_id, new_values)
		SELECT 'DAILY_ATTENDANCE', ms.id, $2, $3::uuid, $4::jsonb
		FROM attendance.monthly_attendance_summaries ms
		JOIN hr.employees e ON e.id = ms.employee_id
		WHERE ms.period = $1
		  AND ($5::int IS NULL OR e.home_outlet_id = $5::int)
		LIMIT 1
	`, req.Period, action, nullableStr(req.ActorEmployeeID), string(payload), req.OutletID)

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *AttendanceRepository) ListAuditLogs(ctx context.Context) ([]domain.AttendanceAuditLog, error) {
	rows, err := r.db.Query(ctx, `
		SELECT al.id::text, al.entity_type, al.entity_id::text, al.action,
			   al.actor_employee_id::text, e.full_name, al.old_values, al.new_values, al.created_at
		FROM attendance.attendance_audit_logs al
		LEFT JOIN hr.employees e ON e.id = al.actor_employee_id
		ORDER BY al.created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AttendanceAuditLog, 0)
	for rows.Next() {
		var l domain.AttendanceAuditLog
		if err := rows.Scan(&l.ID, &l.EntityType, &l.EntityID, &l.Action, &l.ActorEmployeeID, &l.ActorName, &l.OldValues, &l.NewValues, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
