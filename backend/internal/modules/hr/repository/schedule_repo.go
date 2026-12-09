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

type ScheduleRepository struct {
	db *pgxpool.Pool
}

func NewScheduleRepository(db *pgxpool.Pool) *ScheduleRepository {
	return &ScheduleRepository{db: db}
}

func (r *ScheduleRepository) ListShifts(ctx context.Context) ([]domain.Shift, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, code, name, start_time::text, end_time::text, grace_minutes,
			   break_start::text, break_end::text, is_overnight, is_active, created_at, updated_at
		FROM attendance.shifts
		ORDER BY code ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Shift, 0)
	for rows.Next() {
		var s domain.Shift
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &s.GraceMinutes, &s.BreakStart, &s.BreakEnd, &s.IsOvernight, &s.IsActive, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ScheduleRepository) GetShiftByID(ctx context.Context, id string) (*domain.Shift, error) {
	var s domain.Shift
	err := r.db.QueryRow(ctx, `
		SELECT id::text, code, name, start_time::text, end_time::text, grace_minutes,
			   break_start::text, break_end::text, is_overnight, is_active, created_at, updated_at
		FROM attendance.shifts
		WHERE id = $1::uuid
	`, id).Scan(&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &s.GraceMinutes, &s.BreakStart, &s.BreakEnd, &s.IsOvernight, &s.IsActive, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "SHIFT_NOT_FOUND", "Master shift tidak ditemukan")
	}
	return &s, err
}

func (r *ScheduleRepository) CreateShift(ctx context.Context, req domain.UpsertShiftRequest) (*domain.Shift, error) {
	var s domain.Shift
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.shifts (code, name, start_time, end_time, grace_minutes, break_start, break_end, is_overnight, is_active)
		VALUES ($1, $2, $3::time, $4::time, $5, $6::time, $7::time, $8, $9)
		RETURNING id::text, code, name, start_time::text, end_time::text, grace_minutes,
				  break_start::text, break_end::text, is_overnight, is_active, created_at, updated_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.StartTime, req.EndTime, req.GraceMinutes, nullableStr(req.BreakStart), nullableStr(req.BreakEnd), req.IsOvernight, boolOrDefault(req.IsActive, true)).Scan(
		&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &s.GraceMinutes, &s.BreakStart, &s.BreakEnd, &s.IsOvernight, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_SHIFT", "Kode shift sudah digunakan")
		}
		if isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SHIFT_TIME", "Jam selesai harus lebih besar dari jam mulai kecuali shift overnight")
		}
		return nil, err
	}
	return &s, nil
}

func (r *ScheduleRepository) ListShiftPatterns(ctx context.Context) ([]domain.ShiftPattern, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, code, name, pattern_days, description, is_active, created_at, updated_at
		FROM attendance.shift_patterns
		ORDER BY code ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ShiftPattern, 0)
	for rows.Next() {
		var p domain.ShiftPattern
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.PatternDays, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ScheduleRepository) CreateShiftPattern(ctx context.Context, req domain.UpsertShiftPatternRequest) (*domain.ShiftPattern, error) {
	var p domain.ShiftPattern
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.shift_patterns (code, name, pattern_days, description, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, code, name, pattern_days, description, is_active, created_at, updated_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.PatternDays, nullableStr(req.Description), boolOrDefault(req.IsActive, true)).Scan(
		&p.ID, &p.Code, &p.Name, &p.PatternDays, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_PATTERN", "Kode pola shift sudah digunakan")
		}
		return nil, err
	}
	return &p, nil
}

func (r *ScheduleRepository) ListWorkLocations(ctx context.Context, outletID *int) ([]domain.WorkLocation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT wl.id::text, wl.outlet_id, o.code, o.name, wl.code, wl.name,
			   wl.latitude::double precision, wl.longitude::double precision, wl.radius_meters,
			   wl.is_active, wl.created_at, wl.updated_at
		FROM attendance.work_locations wl
		JOIN master.outlets o ON o.id = wl.outlet_id
		WHERE ($1::int IS NULL OR wl.outlet_id = $1::int)
		ORDER BY o.code ASC, wl.name ASC
	`, outletID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WorkLocation, 0)
	for rows.Next() {
		var w domain.WorkLocation
		if err := rows.Scan(&w.ID, &w.OutletID, &w.OutletCode, &w.OutletName, &w.Code, &w.Name, &w.Latitude, &w.Longitude, &w.RadiusMeters, &w.IsActive, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *ScheduleRepository) CreateWorkLocation(ctx context.Context, req domain.UpsertWorkLocationRequest) (*domain.WorkLocation, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.work_locations (outlet_id, code, name, latitude, longitude, radius_meters, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text
	`, req.OutletID, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.Latitude, req.Longitude, req.RadiusMeters, boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_WORK_LOC", "Kode lokasi geofence sudah digunakan")
		}
		return nil, err
	}
	list, err := r.ListWorkLocations(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, w := range list {
		if w.ID == id {
			return &w, nil
		}
	}
	return nil, nil
}

func (r *ScheduleRepository) ListHolidays(ctx context.Context, year *int) ([]domain.HolidayCalendar, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, holiday_date::text, name, is_national, is_cuti_bersama, year, created_at
		FROM attendance.holiday_calendars
		WHERE ($1::int IS NULL OR year = $1::smallint)
		ORDER BY holiday_date ASC
	`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.HolidayCalendar, 0)
	for rows.Next() {
		var h domain.HolidayCalendar
		if err := rows.Scan(&h.ID, &h.HolidayDate, &h.Name, &h.IsNational, &h.IsCutiBersama, &h.Year, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *ScheduleRepository) CreateHoliday(ctx context.Context, req domain.CreateHolidayRequest) (*domain.HolidayCalendar, error) {
	d, err := time.Parse("2006-01-02", req.HolidayDate)
	if err != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE", "Format tanggal libur harus YYYY-MM-DD")
	}
	var h domain.HolidayCalendar
	err = r.db.QueryRow(ctx, `
		INSERT INTO attendance.holiday_calendars (holiday_date, name, is_national, is_cuti_bersama, year)
		VALUES ($1::date, $2, $3, $4, $5)
		RETURNING id::text, holiday_date::text, name, is_national, is_cuti_bersama, year, created_at
	`, req.HolidayDate, strings.TrimSpace(req.Name), req.IsNational, req.IsCutiBersama, int16(d.Year())).Scan(
		&h.ID, &h.HolidayDate, &h.Name, &h.IsNational, &h.IsCutiBersama, &h.Year, &h.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_HOLIDAY", "Hari libur pada tanggal tersebut sudah terdaftar")
		}
		return nil, err
	}
	return &h, nil
}

func (r *ScheduleRepository) ListWorkSchedules(ctx context.Context, outletID *int, employeeID *string, startDate, endDate *string) ([]domain.WorkSchedule, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ws.id::text, ws.employee_id::text, e.full_name, e.employee_number,
			   ws.outlet_id, o.code, o.name, ws.shift_id::text,
			   sh.code, sh.name, sh.start_time::text, sh.end_time::text, sh.is_overnight,
			   ws.work_date::text, ws.is_floating, ws.source, ws.status, ws.created_at, ws.updated_at
		FROM attendance.work_schedules ws
		JOIN hr.employees e ON e.id = ws.employee_id
		JOIN master.outlets o ON o.id = ws.outlet_id
		JOIN attendance.shifts sh ON sh.id = ws.shift_id
		WHERE ($1::int IS NULL OR ws.outlet_id = $1::int)
		  AND ($2::uuid IS NULL OR ws.employee_id = $2::uuid)
		  AND ($3::date IS NULL OR ws.work_date >= $3::date)
		  AND ($4::date IS NULL OR ws.work_date <= $4::date)
		ORDER BY ws.work_date ASC, sh.start_time ASC, e.full_name ASC
	`, outletID, employeeID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("list work schedules: %w", err)
	}
	defer rows.Close()
	out := make([]domain.WorkSchedule, 0)
	for rows.Next() {
		var ws domain.WorkSchedule
		if err := rows.Scan(
			&ws.ID, &ws.EmployeeID, &ws.EmployeeName, &ws.EmployeeNo,
			&ws.OutletID, &ws.OutletCode, &ws.OutletName, &ws.ShiftID,
			&ws.ShiftCode, &ws.ShiftName, &ws.ShiftStart, &ws.ShiftEnd, &ws.IsOvernight,
			&ws.WorkDate, &ws.IsFloating, &ws.Source, &ws.Status, &ws.CreatedAt, &ws.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

type OverlapChecker func(candidate domain.WorkSchedule, existing []domain.WorkSchedule) error

func (r *ScheduleRepository) CreateWorkScheduleWithGuard(ctx context.Context, req domain.CreateWorkScheduleRequest, checkOverlap OverlapChecker) (*domain.WorkSchedule, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var targetShift domain.Shift
	if err := tx.QueryRow(ctx, `
		SELECT id::text, code, name, start_time::text, end_time::text, is_overnight
		FROM attendance.shifts
		WHERE id = $1::uuid AND is_active = true
	`, req.ShiftID).Scan(&targetShift.ID, &targetShift.Code, &targetShift.Name, &targetShift.StartTime, &targetShift.EndTime, &targetShift.IsOvernight); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "SHIFT_NOT_FOUND", "Shift tidak ditemukan atau tidak aktif")
		}
		return nil, err
	}

	// Lock existing non-cancelled schedules for this employee within [work_date-1, work_date+1]
	rows, err := tx.Query(ctx, `
		SELECT ws.id::text, ws.employee_id::text, ws.outlet_id, o.name, ws.shift_id::text,
			   sh.start_time::text, sh.end_time::text, sh.is_overnight, ws.work_date::text, ws.status
		FROM attendance.work_schedules ws
		JOIN attendance.shifts sh ON sh.id = ws.shift_id
		JOIN master.outlets o ON o.id = ws.outlet_id
		WHERE ws.employee_id = $1::uuid
		  AND ws.status <> 'CANCELLED'
		  AND ws.work_date BETWEEN ($2::date - INTERVAL '1 day')::date AND ($2::date + INTERVAL '1 day')::date
		FOR UPDATE OF ws
	`, req.EmployeeID, req.WorkDate)
	if err != nil {
		return nil, err
	}
	existing := make([]domain.WorkSchedule, 0)
	for rows.Next() {
		var ws domain.WorkSchedule
		var st, en string
		if err := rows.Scan(&ws.ID, &ws.EmployeeID, &ws.OutletID, &ws.OutletName, &ws.ShiftID, &st, &en, &ws.IsOvernight, &ws.WorkDate, &ws.Status); err != nil {
			rows.Close()
			return nil, err
		}
		ws.ShiftStart = &st
		ws.ShiftEnd = &en
		existing = append(existing, ws)
	}
	rows.Close()

	candidate := domain.WorkSchedule{
		EmployeeID:  req.EmployeeID,
		OutletID:    req.OutletID,
		ShiftID:     req.ShiftID,
		ShiftStart:  &targetShift.StartTime,
		ShiftEnd:    &targetShift.EndTime,
		IsOvernight: targetShift.IsOvernight,
		WorkDate:    req.WorkDate,
	}
	if checkOverlap != nil {
		if err := checkOverlap(candidate, existing); err != nil {
			return nil, err
		}
	}

	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "ROSTER"
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "SCHEDULED"
	}

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO attendance.work_schedules (employee_id, outlet_id, shift_id, work_date, is_floating, source, status)
		VALUES ($1::uuid, $2, $3::uuid, $4::date, $5, $6, $7)
		RETURNING id::text
	`, req.EmployeeID, req.OutletID, req.ShiftID, req.WorkDate, req.IsFloating, source, status).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrShiftOverlap, "DUPLICATE_SCHEDULE", "Karyawan sudah memiliki jadwal pada tanggal dan shift tersebut")
		}
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	list, err := r.ListWorkSchedules(ctx, nil, &req.EmployeeID, &req.WorkDate, &req.WorkDate)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, nil
}

func (r *ScheduleRepository) UpdateWorkScheduleStatus(ctx context.Context, id string, req domain.UpdateWorkScheduleStatusRequest) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE attendance.work_schedules
		SET status = $2,
			is_floating = COALESCE($3, is_floating),
			updated_at = NOW()
		WHERE id = $1::uuid
	`, id, req.Status, req.IsFloating)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "SCHEDULE_NOT_FOUND", "Jadwal kerja tidak ditemukan")
	}
	return nil
}

// Shift Swaps
func (r *ScheduleRepository) ListShiftSwaps(ctx context.Context) ([]domain.ShiftSwap, error) {
	rows, err := r.db.Query(ctx, `
		SELECT sw.id::text, sw.requester_employee_id::text, r1.full_name,
			   sw.target_employee_id::text, r2.full_name, sw.schedule_id::text,
			   ws.work_date::text, sh.name, o.name, sw.reason, sw.status,
			   sw.approved_by_employee_id::text, sw.approved_at, sw.created_at, sw.updated_at
		FROM attendance.shift_swaps sw
		JOIN hr.employees r1 ON r1.id = sw.requester_employee_id
		JOIN hr.employees r2 ON r2.id = sw.target_employee_id
		JOIN attendance.work_schedules ws ON ws.id = sw.schedule_id
		JOIN attendance.shifts sh ON sh.id = ws.shift_id
		JOIN master.outlets o ON o.id = ws.outlet_id
		ORDER BY sw.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ShiftSwap, 0)
	for rows.Next() {
		var sw domain.ShiftSwap
		if err := rows.Scan(
			&sw.ID, &sw.RequesterEmployeeID, &sw.RequesterName,
			&sw.TargetEmployeeID, &sw.TargetName, &sw.ScheduleID,
			&sw.WorkDate, &sw.ShiftName, &sw.OutletName, &sw.Reason, &sw.Status,
			&sw.ApprovedByEmployeeID, &sw.ApprovedAt, &sw.CreatedAt, &sw.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

func (r *ScheduleRepository) CreateShiftSwap(ctx context.Context, req domain.CreateShiftSwapRequest) (*domain.ShiftSwap, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.shift_swaps (requester_employee_id, target_employee_id, schedule_id, reason, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'PENDING')
		RETURNING id::text
	`, req.RequesterEmployeeID, req.TargetEmployeeID, req.ScheduleID, nullableStr(req.Reason)).Scan(&id)
	if err != nil {
		if isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SWAP", "Karyawan pengaju dan pengganti harus berbeda")
		}
		return nil, err
	}
	list, err := r.ListShiftSwaps(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range list {
		if s.ID == id {
			return &s, nil
		}
	}
	return nil, nil
}

func (r *ScheduleRepository) DecideShiftSwap(ctx context.Context, swapID string, req domain.DecideShiftSwapRequest, checkOverlap OverlapChecker) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		requesterID, targetID, scheduleID, currentStatus string
		outletID                                         int
		shiftID, workDate, startTime, endTime            string
		isOvernight                                      bool
	)
	err = tx.QueryRow(ctx, `
		SELECT sw.requester_employee_id::text, sw.target_employee_id::text, sw.schedule_id::text, sw.status,
			   ws.outlet_id, ws.shift_id::text, ws.work_date::text, sh.start_time::text, sh.end_time::text, sh.is_overnight
		FROM attendance.shift_swaps sw
		JOIN attendance.work_schedules ws ON ws.id = sw.schedule_id
		JOIN attendance.shifts sh ON sh.id = ws.shift_id
		WHERE sw.id = $1::uuid
		FOR UPDATE OF sw, ws
	`, swapID).Scan(&requesterID, &targetID, &scheduleID, &currentStatus, &outletID, &shiftID, &workDate, &startTime, &endTime, &isOvernight)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.NewAppError(domain.ErrNotFound, "SWAP_NOT_FOUND", "Pengajuan tukar shift tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if currentStatus != "PENDING" {
		return domain.NewAppError(domain.ErrConflict, "SWAP_ALREADY_DECIDED", "Pengajuan tukar shift sudah diproses sebelumnya")
	}

	if req.Decision == "APPROVED" {
		rows, err := tx.Query(ctx, `
			SELECT ws.id::text, ws.employee_id::text, ws.outlet_id, o.name, ws.shift_id::text,
				   sh.start_time::text, sh.end_time::text, sh.is_overnight, ws.work_date::text, ws.status
			FROM attendance.work_schedules ws
			JOIN attendance.shifts sh ON sh.id = ws.shift_id
			JOIN master.outlets o ON o.id = ws.outlet_id
			WHERE ws.employee_id = $1::uuid
			  AND ws.status <> 'CANCELLED'
			  AND ws.work_date BETWEEN ($2::date - INTERVAL '1 day')::date AND ($2::date + INTERVAL '1 day')::date
			FOR UPDATE OF ws
		`, targetID, workDate)
		if err != nil {
			return err
		}
		existing := make([]domain.WorkSchedule, 0)
		for rows.Next() {
			var ws domain.WorkSchedule
			var st, en string
			if err := rows.Scan(&ws.ID, &ws.EmployeeID, &ws.OutletID, &ws.OutletName, &ws.ShiftID, &st, &en, &ws.IsOvernight, &ws.WorkDate, &ws.Status); err != nil {
				rows.Close()
				return err
			}
			ws.ShiftStart = &st
			ws.ShiftEnd = &en
			existing = append(existing, ws)
		}
		rows.Close()

		if checkOverlap != nil {
			cand := domain.WorkSchedule{
				EmployeeID:  targetID,
				OutletID:    outletID,
				ShiftID:     shiftID,
				ShiftStart:  &startTime,
				ShiftEnd:    &endTime,
				IsOvernight: isOvernight,
				WorkDate:    workDate,
			}
			if err := checkOverlap(cand, existing); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE attendance.work_schedules
			SET employee_id = $2::uuid, source = 'SHIFT_SWAP', updated_at = NOW()
			WHERE id = $1::uuid
		`, scheduleID, targetID); err != nil {
			return err
		}

		oldVal, _ := json.Marshal(map[string]string{"employee_id": requesterID})
		newVal, _ := json.Marshal(map[string]string{"employee_id": targetID, "source": "SHIFT_SWAP"})
		_, _ = tx.Exec(ctx, `
			INSERT INTO attendance.attendance_audit_logs (entity_type, entity_id, action, actor_employee_id, old_values, new_values)
			VALUES ('SHIFT_SWAP', $1::uuid, 'APPROVED', $2::uuid, $3::jsonb, $4::jsonb)
		`, swapID, nullableStr(req.ApprovedByEmployeeID), string(oldVal), string(newVal))
	}

	if _, err := tx.Exec(ctx, `
		UPDATE attendance.shift_swaps
		SET status = $2, approved_by_employee_id = $3::uuid, approved_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, swapID, req.Decision, nullableStr(req.ApprovedByEmployeeID)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
