package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

const correctionSelect = `
	SELECT c.id::text, c.employee_id::text, e.full_name, e.employee_number,
	       c.daily_attendance_id::text, d.work_date::text, s.name,
	       c.correction_type, c.requested_at, c.proposed_clock_in_at, c.proposed_clock_out_at,
	       c.reason, c.status, c.reviewed_by_employee_id::text, rv.full_name, c.reviewed_at, c.review_note,
	       c.created_at, c.updated_at
	FROM attendance.attendance_corrections c
	JOIN hr.employees e ON e.id = c.employee_id
	LEFT JOIN attendance.daily_attendances d ON d.id = c.daily_attendance_id
	LEFT JOIN attendance.shifts s ON s.id = d.shift_id
	LEFT JOIN hr.employees rv ON rv.id = c.reviewed_by_employee_id
`

func scanCorrection(row pgx.Row, c *attdomain.AttendanceCorrection) error {
	return row.Scan(&c.ID, &c.EmployeeID, &c.EmployeeName, &c.EmployeeNumber,
		&c.DailyAttendanceID, &c.WorkDate, &c.ShiftName,
		&c.CorrectionType, &c.RequestedAt, &c.ProposedClockInAt, &c.ProposedClockOutAt,
		&c.Reason, &c.Status, &c.ReviewedByEmployeeID, &c.ReviewedByName, &c.ReviewedAt, &c.ReviewNote,
		&c.CreatedAt, &c.UpdatedAt)
}

func (r *Repository) ListCorrections(ctx context.Context, exec DBTX, f attdomain.CorrectionFilter) ([]attdomain.AttendanceCorrection, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::uuid IS NULL OR c.employee_id = $1::uuid)
		  AND ($2::text = '' OR c.status = $2::text)
		  AND ($3::int IS NULL OR d.outlet_id = $3::int)
		  AND ($4::date IS NULL OR d.work_date >= $4::date)
		  AND ($5::date IS NULL OR d.work_date <= $5::date)
		  AND ($6::text = '' OR e.full_name ILIKE '%' || $6::text || '%' OR e.employee_number ILIKE '%' || $6::text || '%')
	`
	args := []any{strOrNil(f.EmployeeID), strings.ToUpper(norm(f.Status)), f.OutletID,
		strOrNil(f.DateFrom), strOrNil(f.DateTo), norm(f.Search)}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.attendance_corrections c
		JOIN hr.employees e ON e.id = c.employee_id
		LEFT JOIN attendance.daily_attendances d ON d.id = c.daily_attendance_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, correctionSelect+where+`
		ORDER BY c.requested_at DESC
		LIMIT $7 OFFSET $8
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.AttendanceCorrection, 0)
	for rows.Next() {
		var c attdomain.AttendanceCorrection
		if err := scanCorrection(rows, &c); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetCorrection(ctx context.Context, exec DBTX, id string) (*attdomain.AttendanceCorrection, error) {
	if exec == nil {
		exec = r.db
	}
	var c attdomain.AttendanceCorrection
	err := scanCorrection(exec.QueryRow(ctx, correctionSelect+` WHERE c.id = $1::uuid`, id), &c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "CORRECTION_NOT_FOUND", "Pengajuan koreksi tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

type CreateCorrectionParams struct {
	EmployeeID        string
	DailyAttendanceID *string
	CorrectionType    string
	ProposedClockIn   *time.Time
	ProposedClockOut  *time.Time
	Reason            string
}

func (r *Repository) CreateCorrection(ctx context.Context, exec DBTX, p CreateCorrectionParams) (*attdomain.AttendanceCorrection, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.attendance_corrections
			(employee_id, daily_attendance_id, correction_type, proposed_clock_in_at, proposed_clock_out_at, reason)
		VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6)
		RETURNING id::text
	`, p.EmployeeID, p.DailyAttendanceID, p.CorrectionType, p.ProposedClockIn, p.ProposedClockOut, p.Reason).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "CORRECTION_CREATE_FAILED", "Pengajuan koreksi gagal disimpan")
	}
	return r.GetCorrection(ctx, exec, id)
}

func (r *Repository) DecideCorrection(ctx context.Context, exec DBTX, id, reviewerID, status, note string) (*attdomain.AttendanceCorrection, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.attendance_corrections
		SET status = $2, reviewed_by_employee_id = $3::uuid, reviewed_at = clock_timestamp(),
		    review_note = $4, updated_at = clock_timestamp()
		WHERE id = $1::uuid AND status = 'PENDING'
	`, id, status, reviewerID, strOrNil(note))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrConflict, "CORRECTION_NOT_PENDING", "Pengajuan koreksi sudah diproses sebelumnya")
	}
	return r.GetCorrection(ctx, exec, id)
}
