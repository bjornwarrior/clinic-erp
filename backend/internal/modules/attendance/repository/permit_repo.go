package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

const permitSelect = `
	SELECT p.id::text, p.permit_number, p.employee_id::text, e.full_name, e.employee_number,
	       e.home_outlet_id, o.name,
	       p.work_date::text, p.permit_type, to_char(p.permitted_time, 'HH24:MI'),
	       p.approved_minutes, p.reason, p.attachment_url, p.status,
	       p.decided_by_employee_id::text, de.full_name, p.decided_at, p.decision_note,
	       p.created_at, p.updated_at
	FROM attendance.attendance_permits p
	JOIN hr.employees e ON e.id = p.employee_id
	LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
	LEFT JOIN hr.employees de ON de.id = p.decided_by_employee_id
`

func scanPermit(row pgx.Row, p *attdomain.AttendancePermit) error {
	return row.Scan(
		&p.ID, &p.PermitNumber, &p.EmployeeID, &p.EmployeeName, &p.EmployeeNumber,
		&p.OutletID, &p.OutletName,
		&p.WorkDate, &p.PermitType, &p.PermittedTime,
		&p.ApprovedMinutes, &p.Reason, &p.AttachmentURL, &p.Status,
		&p.DecidedByEmployeeID, &p.DecidedByName, &p.DecidedAt, &p.DecisionNote,
		&p.CreatedAt, &p.UpdatedAt,
	)
}

func (r *Repository) ListPermits(ctx context.Context, exec DBTX, f attdomain.AttendancePermitFilter) ([]attdomain.AttendancePermit, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	escapedSearch := queryutil.EscapeLikePattern(norm(f.Search))
	where := `
		WHERE ($1::uuid IS NULL OR p.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		  AND ($3::text = '' OR p.permit_type = $3::text)
		  AND ($4::text = '' OR p.status = $4::text)
		  AND ($5::date IS NULL OR p.work_date >= $5::date)
		  AND ($6::date IS NULL OR p.work_date <= $6::date)
		  AND ($7::text = '' OR e.full_name ILIKE '%' || $7::text || '%' ESCAPE '\'
		       OR e.employee_number ILIKE '%' || $7::text || '%' ESCAPE '\'
		       OR p.permit_number ILIKE '%' || $7::text || '%' ESCAPE '\')
	`
	args := []any{
		strOrNil(f.EmployeeID),
		f.OutletID,
		strings.ToUpper(norm(f.PermitType)),
		strings.ToUpper(norm(f.Status)),
		strOrNil(f.DateFrom),
		strOrNil(f.DateTo),
		escapedSearch,
	}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM attendance.attendance_permits p
		JOIN hr.employees e ON e.id = p.employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := exec.Query(ctx, permitSelect+where+`
		ORDER BY p.work_date DESC, p.created_at DESC
		LIMIT $8 OFFSET $9
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]attdomain.AttendancePermit, 0)
	for rows.Next() {
		var item attdomain.AttendancePermit
		if err := scanPermit(rows, &item); err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetPermit(ctx context.Context, exec DBTX, id string) (*attdomain.AttendancePermit, error) {
	if exec == nil {
		exec = r.db
	}
	var item attdomain.AttendancePermit
	err := scanPermit(exec.QueryRow(ctx, permitSelect+` WHERE p.id = $1::uuid`, id), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "PERMIT_NOT_FOUND", "Pengajuan izin waktu tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindApprovedPermitsForDate returns active APPROVED LATE_ARRIVAL and/or EARLY_LEAVE permits
// for one employee on a single work date.
func (r *Repository) FindApprovedPermitsForDate(ctx context.Context, exec DBTX, employeeID, workDate string) (latePermit *attdomain.AttendancePermit, earlyPermit *attdomain.AttendancePermit, err error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, permitSelect+`
		WHERE p.employee_id = $1::uuid
		  AND p.work_date = $2::date
		  AND p.status = 'APPROVED'
	`, employeeID, workDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item attdomain.AttendancePermit
		if scanErr := scanPermit(rows, &item); scanErr != nil {
			return nil, nil, scanErr
		}
		switch item.PermitType {
		case "LATE_ARRIVAL":
			cp := item
			latePermit = &cp
		case "EARLY_LEAVE":
			cp := item
			earlyPermit = &cp
		}
	}
	return latePermit, earlyPermit, rows.Err()
}

// ListApprovedPermitDatesForPeriod returns a map[employeeID][workDate] = true for all APPROVED
// time permits inside the YYYY-MM period, used when computing monthly summary counts in Go.
func (r *Repository) ListApprovedPermitDatesForPeriod(ctx context.Context, exec DBTX, period string, employeeIDs []string) (map[string]map[string]bool, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT p.employee_id::text, p.work_date::text
		FROM attendance.attendance_permits p
		WHERE p.status = 'APPROVED'
		  AND p.work_date >= ($1 || '-01')::date
		  AND p.work_date < (($1 || '-01')::date + INTERVAL '1 month')
		  AND (cardinality($2::uuid[]) = 0 OR p.employee_id = ANY($2::uuid[]))
	`, period, employeeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]map[string]bool)
	for rows.Next() {
		var empID, workDate string
		if err := rows.Scan(&empID, &workDate); err != nil {
			return nil, err
		}
		if result[empID] == nil {
			result[empID] = make(map[string]bool)
		}
		result[empID][workDate] = true
	}
	return result, rows.Err()
}

func (r *Repository) NextPermitNumber(ctx context.Context, exec DBTX, prefix string) (string, error) {
	var next int
	if err := exec.QueryRow(ctx, `
		SELECT COALESCE(MAX(NULLIF(substring(permit_number from '([0-9]+)$'), '')::int), 0) + 1
		FROM attendance.attendance_permits
		WHERE permit_number LIKE $1 || '-%'
	`, prefix).Scan(&next); err != nil {
		return "", err
	}
	return prefix + "-" + pad4(next), nil
}

type CreatePermitParams struct {
	EmployeeID    string
	WorkDate      string
	PermitType    string
	PermittedTime string
	Reason        string
	AttachmentURL *string
}

func (r *Repository) CreatePermit(ctx context.Context, exec DBTX, p CreatePermitParams, permitNumber string) (*attdomain.AttendancePermit, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.attendance_permits
			(permit_number, employee_id, work_date, permit_type, permitted_time, reason, attachment_url, status)
		VALUES ($1, $2::uuid, $3::date, $4, $5::time, $6, $7, 'PENDING')
		RETURNING id::text
	`, permitNumber, p.EmployeeID, p.WorkDate, p.PermitType, p.PermittedTime, p.Reason, nullableStr(p.AttachmentURL)).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "PERMIT_ALREADY_ACTIVE",
			"Sudah ada pengajuan izin dengan jenis dan tanggal yang sama dalam status menunggu atau disetujui.")
	}
	return r.GetPermit(ctx, exec, id)
}

func (r *Repository) DecidePermit(ctx context.Context, exec DBTX, id, deciderID, status string, approvedMinutes int, note string) (*attdomain.AttendancePermit, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.attendance_permits
		SET status = $2,
		    approved_minutes = $3,
		    decided_by_employee_id = $4::uuid,
		    decided_at = clock_timestamp(),
		    decision_note = $5,
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid AND status = 'PENDING'
	`, id, status, approvedMinutes, deciderID, strOrNil(note))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrConflict, "PERMIT_NOT_PENDING",
			"Pengajuan izin waktu sudah diproses atau dibatalkan sebelumnya")
	}
	return r.GetPermit(ctx, exec, id)
}

func (r *Repository) CancelPermit(ctx context.Context, exec DBTX, id string) (*attdomain.AttendancePermit, error) {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.attendance_permits
		SET status = 'CANCELLED',
		    updated_at = clock_timestamp()
		WHERE id = $1::uuid AND status = 'PENDING'
	`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrConflict, "PERMIT_NOT_PENDING",
			"Hanya pengajuan izin berstatus Menunggu yang dapat dibatalkan")
	}
	return r.GetPermit(ctx, exec, id)
}
