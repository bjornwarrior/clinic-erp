package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// Repository aggregates every SQL access path for the attendance module.
type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() *pgxpool.Pool { return r.db }

const shiftColumns = `id, code, name, start_time::text, end_time::text, grace_minutes,
	break_start::text, break_end::text, is_overnight, is_active, created_at, updated_at`

func scanShift(row pgx.Row, s *attdomain.Shift) error {
	return row.Scan(&s.ID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &s.GraceMinutes,
		&s.BreakStart, &s.BreakEnd, &s.IsOvernight, &s.IsActive, &s.CreatedAt, &s.UpdatedAt)
}

func (r *Repository) ListShifts(ctx context.Context, exec DBTX, activeOnly bool, search string) ([]attdomain.Shift, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT `+shiftColumns+`
		FROM attendance.shifts
		WHERE ($1::bool = false OR is_active = true)
		  AND ($2::text = '' OR name ILIKE '%' || $2::text || '%' OR code ILIKE '%' || $2::text || '%')
		ORDER BY is_active DESC, start_time ASC, code ASC
	`, activeOnly, norm(search))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.Shift, 0)
	for rows.Next() {
		var s attdomain.Shift
		if err := scanShift(rows, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetShift(ctx context.Context, exec DBTX, id int) (*attdomain.Shift, error) {
	if exec == nil {
		exec = r.db
	}
	var s attdomain.Shift
	err := scanShift(exec.QueryRow(ctx, `SELECT `+shiftColumns+` FROM attendance.shifts WHERE id = $1`, id), &s)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "SHIFT_NOT_FOUND", "Master shift tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) CreateShift(ctx context.Context, exec DBTX, req attdomain.UpsertShiftRequest) (*attdomain.Shift, error) {
	var s attdomain.Shift
	err := scanShift(exec.QueryRow(ctx, `
		INSERT INTO attendance.shifts (code, name, start_time, end_time, grace_minutes, break_start, break_end, is_overnight, is_active)
		VALUES ($1,$2,$3::time,$4::time,$5,$6::time,$7::time,$8,$9)
		RETURNING `+shiftColumns+`
	`, strings.ToUpper(norm(req.Code)), norm(req.Name), req.StartTime, req.EndTime, req.GraceMinutes,
		nullableStr(req.BreakStart), nullableStr(req.BreakEnd), req.IsOvernight, boolOrDefault(req.IsActive, true)), &s)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_SHIFT", "Kode shift sudah digunakan")
	}
	return &s, nil
}

func (r *Repository) UpdateShift(ctx context.Context, exec DBTX, id int, req attdomain.UpsertShiftRequest) (*attdomain.Shift, error) {
	var s attdomain.Shift
	err := scanShift(exec.QueryRow(ctx, `
		UPDATE attendance.shifts
		SET code = $2, name = $3, start_time = $4::time, end_time = $5::time, grace_minutes = $6,
		    break_start = $7::time, break_end = $8::time, is_overnight = $9, is_active = $10, updated_at = clock_timestamp()
		WHERE id = $1
		RETURNING `+shiftColumns+`
	`, id, strings.ToUpper(norm(req.Code)), norm(req.Name), req.StartTime, req.EndTime, req.GraceMinutes,
		nullableStr(req.BreakStart), nullableStr(req.BreakEnd), req.IsOvernight, boolOrDefault(req.IsActive, true)), &s)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "SHIFT_NOT_FOUND", "Master shift tidak ditemukan")
	}
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_SHIFT", "Kode shift sudah digunakan")
	}
	return &s, nil
}

func (r *Repository) DeactivateShift(ctx context.Context, exec DBTX, id int) error {
	tag, err := exec.Exec(ctx, `UPDATE attendance.shifts SET is_active = false, updated_at = clock_timestamp() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrNotFound, "SHIFT_NOT_FOUND", "Master shift tidak ditemukan")
	}
	return nil
}

// -----------------------------------------------------------------------------
// SHIFT PATTERNS
// -----------------------------------------------------------------------------

const patternColumns = `id, code, name, pattern_days, description, is_active, created_at, updated_at`

func (r *Repository) ListShiftPatterns(ctx context.Context, exec DBTX) ([]attdomain.ShiftPattern, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `SELECT `+patternColumns+` FROM attendance.shift_patterns ORDER BY is_active DESC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.ShiftPattern, 0)
	for rows.Next() {
		var p attdomain.ShiftPattern
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.PatternDays, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) CreateShiftPattern(ctx context.Context, exec DBTX, req attdomain.UpsertShiftPatternRequest) (*attdomain.ShiftPattern, error) {
	var p attdomain.ShiftPattern
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.shift_patterns (code, name, pattern_days, description, is_active)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING `+patternColumns+`
	`, strings.ToUpper(norm(req.Code)), norm(req.Name), req.PatternDays, nullableStr(req.Description),
		boolOrDefault(req.IsActive, true)).Scan(&p.ID, &p.Code, &p.Name, &p.PatternDays, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_PATTERN", "Kode pola shift sudah digunakan")
	}
	return &p, nil
}

func (r *Repository) UpdateShiftPattern(ctx context.Context, exec DBTX, id int, req attdomain.UpsertShiftPatternRequest) (*attdomain.ShiftPattern, error) {
	var p attdomain.ShiftPattern
	err := exec.QueryRow(ctx, `
		UPDATE attendance.shift_patterns
		SET code = $2, name = $3, pattern_days = $4, description = $5, is_active = $6, updated_at = clock_timestamp()
		WHERE id = $1
		RETURNING `+patternColumns+`
	`, id, strings.ToUpper(norm(req.Code)), norm(req.Name), req.PatternDays, nullableStr(req.Description),
		boolOrDefault(req.IsActive, true)).Scan(&p.ID, &p.Code, &p.Name, &p.PatternDays, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "PATTERN_NOT_FOUND", "Pola shift tidak ditemukan")
	}
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_PATTERN", "Kode pola shift sudah digunakan")
	}
	return &p, nil
}

func (r *Repository) DeactivateShiftPattern(ctx context.Context, exec DBTX, id int) error {
	tag, err := exec.Exec(ctx, `UPDATE attendance.shift_patterns SET is_active = false, updated_at = clock_timestamp() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrNotFound, "PATTERN_NOT_FOUND", "Pola shift tidak ditemukan")
	}
	return nil
}

// -----------------------------------------------------------------------------
// WORK LOCATIONS (GEOFENCING)
// -----------------------------------------------------------------------------

const workLocationColumns = `wl.id, wl.outlet_id, o.code, o.name, wl.code, wl.name,
	wl.latitude::double precision, wl.longitude::double precision, wl.radius_meters, wl.is_active, wl.created_at, wl.updated_at`

func scanWorkLocation(row pgx.Row, w *attdomain.WorkLocation) error {
	return row.Scan(&w.ID, &w.OutletID, &w.OutletCode, &w.OutletName, &w.Code, &w.Name,
		&w.Latitude, &w.Longitude, &w.RadiusMeters, &w.IsActive, &w.CreatedAt, &w.UpdatedAt)
}

func (r *Repository) ListWorkLocations(ctx context.Context, exec DBTX, outletID *int, activeOnly bool) ([]attdomain.WorkLocation, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT `+workLocationColumns+`
		FROM attendance.work_locations wl
		JOIN master.outlets o ON o.id = wl.outlet_id
		WHERE ($1::int IS NULL OR wl.outlet_id = $1::int)
		  AND ($2::bool = false OR wl.is_active = true)
		ORDER BY o.code ASC, wl.name ASC
	`, outletID, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.WorkLocation, 0)
	for rows.Next() {
		var w attdomain.WorkLocation
		if err := scanWorkLocation(rows, &w); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *Repository) GetWorkLocation(ctx context.Context, exec DBTX, id int) (*attdomain.WorkLocation, error) {
	if exec == nil {
		exec = r.db
	}
	var w attdomain.WorkLocation
	err := scanWorkLocation(exec.QueryRow(ctx, `
		SELECT `+workLocationColumns+`
		FROM attendance.work_locations wl
		JOIN master.outlets o ON o.id = wl.outlet_id
		WHERE wl.id = $1
	`, id), &w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "WORK_LOCATION_NOT_FOUND", "Lokasi kerja tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *Repository) CreateWorkLocation(ctx context.Context, exec DBTX, req attdomain.UpsertWorkLocationRequest) (*attdomain.WorkLocation, error) {
	var id int
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.work_locations (outlet_id, code, name, latitude, longitude, radius_meters, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id
	`, req.OutletID, strings.ToUpper(norm(req.Code)), norm(req.Name), req.Latitude, req.Longitude,
		req.RadiusMeters, boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_WORK_LOCATION", "Kode lokasi kerja sudah digunakan")
	}
	return r.GetWorkLocation(ctx, exec, id)
}

func (r *Repository) UpdateWorkLocation(ctx context.Context, exec DBTX, id int, req attdomain.UpsertWorkLocationRequest) (*attdomain.WorkLocation, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.work_locations
		SET outlet_id = $2, code = $3, name = $4, latitude = $5, longitude = $6,
		    radius_meters = $7, is_active = $8, updated_at = clock_timestamp()
		WHERE id = $1
	`, id, req.OutletID, strings.ToUpper(norm(req.Code)), norm(req.Name), req.Latitude, req.Longitude,
		req.RadiusMeters, boolOrDefault(req.IsActive, true))
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_WORK_LOCATION", "Kode lokasi kerja sudah digunakan")
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "WORK_LOCATION_NOT_FOUND", "Lokasi kerja tidak ditemukan")
	}
	return r.GetWorkLocation(ctx, exec, id)
}

func (r *Repository) DeactivateWorkLocation(ctx context.Context, exec DBTX, id int) error {
	tag, err := exec.Exec(ctx, `UPDATE attendance.work_locations SET is_active = false, updated_at = clock_timestamp() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrNotFound, "WORK_LOCATION_NOT_FOUND", "Lokasi kerja tidak ditemukan")
	}
	return nil
}

// -----------------------------------------------------------------------------
// HOLIDAY CALENDARS
// -----------------------------------------------------------------------------

const holidayColumns = `id, holiday_date::text, name, is_national, is_cuti_bersama, year, created_at`

func (r *Repository) ListHolidays(ctx context.Context, exec DBTX, year *int) ([]attdomain.HolidayCalendar, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT `+holidayColumns+`
		FROM attendance.holiday_calendars
		WHERE ($1::int IS NULL OR year = $1::smallint)
		ORDER BY holiday_date ASC
	`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.HolidayCalendar, 0)
	for rows.Next() {
		var h attdomain.HolidayCalendar
		if err := rows.Scan(&h.ID, &h.HolidayDate, &h.Name, &h.IsNational, &h.IsCutiBersama, &h.Year, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *Repository) CreateHoliday(ctx context.Context, exec DBTX, req attdomain.UpsertHolidayRequest, year int16) (*attdomain.HolidayCalendar, error) {
	var h attdomain.HolidayCalendar
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.holiday_calendars (holiday_date, name, is_national, is_cuti_bersama, year)
		VALUES ($1::date,$2,$3,$4,$5)
		RETURNING `+holidayColumns+`
	`, req.HolidayDate, norm(req.Name), req.IsNational, req.IsCutiBersama, year).Scan(
		&h.ID, &h.HolidayDate, &h.Name, &h.IsNational, &h.IsCutiBersama, &h.Year, &h.CreatedAt)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_HOLIDAY", "Hari libur pada tanggal tersebut sudah terdaftar")
	}
	return &h, nil
}

func (r *Repository) UpdateHoliday(ctx context.Context, exec DBTX, id int, req attdomain.UpsertHolidayRequest, year int16) (*attdomain.HolidayCalendar, error) {
	var h attdomain.HolidayCalendar
	err := exec.QueryRow(ctx, `
		UPDATE attendance.holiday_calendars
		SET holiday_date = $2::date, name = $3, is_national = $4, is_cuti_bersama = $5, year = $6
		WHERE id = $1
		RETURNING `+holidayColumns+`
	`, id, req.HolidayDate, norm(req.Name), req.IsNational, req.IsCutiBersama, year).Scan(
		&h.ID, &h.HolidayDate, &h.Name, &h.IsNational, &h.IsCutiBersama, &h.Year, &h.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "HOLIDAY_NOT_FOUND", "Hari libur tidak ditemukan")
	}
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_HOLIDAY", "Hari libur pada tanggal tersebut sudah terdaftar")
	}
	return &h, nil
}

func (r *Repository) DeleteHoliday(ctx context.Context, exec DBTX, id int) error {
	tag, err := exec.Exec(ctx, `DELETE FROM attendance.holiday_calendars WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrNotFound, "HOLIDAY_NOT_FOUND", "Hari libur tidak ditemukan")
	}
	return nil
}

// -----------------------------------------------------------------------------
// LEAVE TYPES
// -----------------------------------------------------------------------------

const leaveTypeColumns = `id, code, name, is_paid, max_days_per_year, requires_attachment, is_active, created_at, updated_at`

func scanLeaveType(row pgx.Row, t *attdomain.LeaveType) error {
	return row.Scan(&t.ID, &t.Code, &t.Name, &t.IsPaid, &t.MaxDaysPerYear, &t.RequiresAttachment, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
}

func (r *Repository) ListLeaveTypes(ctx context.Context, exec DBTX, activeOnly bool) ([]attdomain.LeaveType, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT `+leaveTypeColumns+`
		FROM attendance.leave_types
		WHERE ($1::bool = false OR is_active = true)
		ORDER BY is_active DESC, name ASC
	`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.LeaveType, 0)
	for rows.Next() {
		var t attdomain.LeaveType
		if err := scanLeaveType(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) GetLeaveType(ctx context.Context, exec DBTX, id int) (*attdomain.LeaveType, error) {
	if exec == nil {
		exec = r.db
	}
	var t attdomain.LeaveType
	err := scanLeaveType(exec.QueryRow(ctx, `SELECT `+leaveTypeColumns+` FROM attendance.leave_types WHERE id = $1`, id), &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "LEAVE_TYPE_NOT_FOUND", "Jenis cuti tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repository) CreateLeaveType(ctx context.Context, exec DBTX, req attdomain.UpsertLeaveTypeRequest) (*attdomain.LeaveType, error) {
	var t attdomain.LeaveType
	err := scanLeaveType(exec.QueryRow(ctx, `
		INSERT INTO attendance.leave_types (code, name, is_paid, max_days_per_year, requires_attachment, is_active)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING `+leaveTypeColumns+`
	`, strings.ToUpper(norm(req.Code)), norm(req.Name), boolOrDefault(req.IsPaid, true), req.MaxDaysPerYear,
		req.RequiresAttachment, boolOrDefault(req.IsActive, true)), &t)
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_LEAVE_TYPE", "Kode jenis cuti sudah digunakan")
	}
	return &t, nil
}

func (r *Repository) UpdateLeaveType(ctx context.Context, exec DBTX, id int, req attdomain.UpsertLeaveTypeRequest) (*attdomain.LeaveType, error) {
	var t attdomain.LeaveType
	err := scanLeaveType(exec.QueryRow(ctx, `
		UPDATE attendance.leave_types
		SET code = $2, name = $3, is_paid = $4, max_days_per_year = $5, requires_attachment = $6,
		    is_active = $7, updated_at = clock_timestamp()
		WHERE id = $1
		RETURNING `+leaveTypeColumns+`
	`, id, strings.ToUpper(norm(req.Code)), norm(req.Name), boolOrDefault(req.IsPaid, true), req.MaxDaysPerYear,
		req.RequiresAttachment, boolOrDefault(req.IsActive, true)), &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "LEAVE_TYPE_NOT_FOUND", "Jenis cuti tidak ditemukan")
	}
	if err != nil {
		return nil, mapDBError(err, "DUPLICATE_LEAVE_TYPE", "Kode jenis cuti sudah digunakan")
	}
	return &t, nil
}

func (r *Repository) DeactivateLeaveType(ctx context.Context, exec DBTX, id int) error {
	tag, err := exec.Exec(ctx, `UPDATE attendance.leave_types SET is_active = false, updated_at = clock_timestamp() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrNotFound, "LEAVE_TYPE_NOT_FOUND", "Jenis cuti tidak ditemukan")
	}
	return nil
}
