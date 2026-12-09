package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

type WorkScheduleFilter struct {
	EmployeeID string
	OutletID   *int
	DateFrom   string
	DateTo     string
	Search     string
	Page       int
	Limit      int
}

const scheduleSelect = `
	SELECT ws.id::text, ws.employee_id::text, e.full_name, e.employee_number,
	       ws.outlet_id, o.code, o.name,
	       ws.shift_id, s.code, s.name, s.start_time::text, s.end_time::text, s.is_overnight,
	       ws.work_date::text, ws.is_floating, ws.source, ws.status, ws.created_at, ws.updated_at
	FROM attendance.work_schedules ws
	JOIN hr.employees e ON e.id = ws.employee_id
	JOIN master.outlets o ON o.id = ws.outlet_id
	JOIN attendance.shifts s ON s.id = ws.shift_id
`

func scanSchedule(row pgx.Row, w *attdomain.WorkSchedule) error {
	return row.Scan(&w.ID, &w.EmployeeID, &w.EmployeeName, &w.EmployeeNumber,
		&w.OutletID, &w.OutletCode, &w.OutletName,
		&w.ShiftID, &w.ShiftCode, &w.ShiftName, &w.ShiftStart, &w.ShiftEnd, &w.IsOvernight,
		&w.WorkDate, &w.IsFloating, &w.Source, &w.Status, &w.CreatedAt, &w.UpdatedAt)
}

func (r *Repository) ListWorkSchedules(ctx context.Context, exec DBTX, f WorkScheduleFilter) ([]attdomain.WorkSchedule, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	var total int64
	err := exec.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM attendance.work_schedules ws
		JOIN hr.employees e ON e.id = ws.employee_id
		JOIN attendance.shifts s ON s.id = ws.shift_id
		WHERE ($1::uuid IS NULL OR ws.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR ws.outlet_id = $2::int)
		  AND ($3::date IS NULL OR ws.work_date >= $3::date)
		  AND ($4::date IS NULL OR ws.work_date <= $4::date)
		  AND ($5::text = '' OR e.full_name ILIKE '%' || $5::text || '%' OR e.employee_number ILIKE '%' || $5::text || '%'
		       OR s.name ILIKE '%' || $5::text || '%')
	`, strOrNil(f.EmployeeID), f.OutletID, strOrNil(f.DateFrom), strOrNil(f.DateTo), norm(f.Search)).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, scheduleSelect+`
		WHERE ($1::uuid IS NULL OR ws.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR ws.outlet_id = $2::int)
		  AND ($3::date IS NULL OR ws.work_date >= $3::date)
		  AND ($4::date IS NULL OR ws.work_date <= $4::date)
		  AND ($5::text = '' OR e.full_name ILIKE '%' || $5::text || '%' OR e.employee_number ILIKE '%' || $5::text || '%'
		       OR s.name ILIKE '%' || $5::text || '%')
		ORDER BY ws.work_date ASC, e.full_name ASC
		LIMIT $6 OFFSET $7
	`, strOrNil(f.EmployeeID), f.OutletID, strOrNil(f.DateFrom), strOrNil(f.DateTo), norm(f.Search), limit, offsetOf(page, limit))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.WorkSchedule, 0)
	for rows.Next() {
		var w attdomain.WorkSchedule
		if err := scanSchedule(rows, &w); err != nil {
			return nil, 0, err
		}
		out = append(out, w)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetWorkSchedule(ctx context.Context, exec DBTX, id string) (*attdomain.WorkSchedule, error) {
	if exec == nil {
		exec = r.db
	}
	var w attdomain.WorkSchedule
	err := scanSchedule(exec.QueryRow(ctx, scheduleSelect+` WHERE ws.id = $1::uuid`, id), &w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "SCHEDULE_NOT_FOUND", "Jadwal kerja tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *Repository) FindScheduleByEmployeeDate(ctx context.Context, exec DBTX, employeeID, workDate string) (*attdomain.WorkSchedule, error) {
	if exec == nil {
		exec = r.db
	}
	var w attdomain.WorkSchedule
	err := scanSchedule(exec.QueryRow(ctx, scheduleSelect+`
		WHERE ws.employee_id = $1::uuid AND ws.work_date = $2::date AND ws.status <> 'CANCELLED'
		ORDER BY ws.created_at ASC LIMIT 1
	`, employeeID, workDate), &w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *Repository) CreateWorkSchedule(ctx context.Context, exec DBTX, req attdomain.CreateWorkScheduleRequest, source, status string) (*attdomain.WorkSchedule, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.work_schedules (employee_id, outlet_id, shift_id, work_date, is_floating, source, status)
		VALUES ($1::uuid,$2,$3,$4::date,$5,$6,$7)
		ON CONFLICT (employee_id, work_date, shift_id)
		DO UPDATE SET outlet_id = EXCLUDED.outlet_id, is_floating = EXCLUDED.is_floating,
		              status = EXCLUDED.status, updated_at = clock_timestamp()
		RETURNING id::text
	`, req.EmployeeID, req.OutletID, req.ShiftID, req.WorkDate, req.IsFloating, source, status).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_SCHEDULE", "Jadwal kerja pada tanggal & shift tersebut sudah ada")
	}
	return r.GetWorkSchedule(ctx, exec, id)
}

// RemoveOtherSchedules keeps one active shift per employee per day during roster generation.
func (r *Repository) RemoveOtherSchedules(ctx context.Context, exec DBTX, employeeID, workDate string, keepShiftID int) error {
	_, err := exec.Exec(ctx, `
		DELETE FROM attendance.work_schedules
		WHERE employee_id = $1::uuid AND work_date = $2::date AND shift_id <> $3
	`, employeeID, workDate, keepShiftID)
	return err
}

// SyncScheduleShift aligns the roster row with a shift change made from Summary Daily.
func (r *Repository) SyncScheduleShift(ctx context.Context, exec DBTX, employeeID, workDate string, outletID int, shiftID int) error {
	_, err := exec.Exec(ctx, `
		INSERT INTO attendance.work_schedules (employee_id, outlet_id, shift_id, work_date, source, status)
		VALUES ($1::uuid,$2,$3,$4::date,'MANUAL','SCHEDULED')
		ON CONFLICT (employee_id, work_date, shift_id)
		DO UPDATE SET outlet_id = EXCLUDED.outlet_id, updated_at = clock_timestamp()
	`, employeeID, outletID, shiftID, workDate)
	return err
}

func (r *Repository) UpdateWorkSchedule(ctx context.Context, exec DBTX, id string, req attdomain.UpdateWorkScheduleRequest, current *attdomain.WorkSchedule) (*attdomain.WorkSchedule, error) {
	outletID := current.OutletID
	if req.OutletID != nil {
		outletID = *req.OutletID
	}
	shiftID := current.ShiftID
	if req.ShiftID != nil {
		shiftID = *req.ShiftID
	}
	isFloating := current.IsFloating
	if req.IsFloating != nil {
		isFloating = *req.IsFloating
	}
	status := current.Status
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		status = strings.ToUpper(strings.TrimSpace(*req.Status))
	}
	_, err := exec.Exec(ctx, `
		UPDATE attendance.work_schedules
		SET outlet_id = $2, shift_id = $3, is_floating = $4, status = $5, updated_at = clock_timestamp()
		WHERE id = $1::uuid
	`, id, outletID, shiftID, isFloating, status)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_SCHEDULE", "Shift baru bentrok dengan jadwal lain pada tanggal yang sama")
	}
	return r.GetWorkSchedule(ctx, exec, id)
}
