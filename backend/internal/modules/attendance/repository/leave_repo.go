package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// -----------------------------------------------------------------------------
// LEAVE BALANCES
// -----------------------------------------------------------------------------

const leaveBalanceSelect = `
	SELECT b.id::text, b.employee_id::text, e.full_name, e.employee_number,
	       b.leave_type_id, lt.code, lt.name, b.period_year,
	       b.entitled_days::double precision, b.used_days::double precision, b.remaining_days::double precision,
	       b.created_at, b.updated_at
	FROM attendance.leave_balances b
	JOIN hr.employees e ON e.id = b.employee_id
	JOIN attendance.leave_types lt ON lt.id = b.leave_type_id
`

func scanLeaveBalance(row pgx.Row, b *attdomain.LeaveBalance) error {
	return row.Scan(&b.ID, &b.EmployeeID, &b.EmployeeName, &b.EmployeeNo,
		&b.LeaveTypeID, &b.LeaveTypeCode, &b.LeaveTypeName, &b.PeriodYear,
		&b.EntitledDays, &b.UsedDays, &b.RemainingDays, &b.CreatedAt, &b.UpdatedAt)
}

type LeaveBalanceFilter struct {
	EmployeeID string
	OutletID   *int
	Year       *int
	Search     string
	Page       int
	Limit      int
}

func (r *Repository) ListLeaveBalances(ctx context.Context, exec DBTX, f LeaveBalanceFilter) ([]attdomain.LeaveBalance, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::uuid IS NULL OR b.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR e.home_outlet_id = $2::int)
		  AND ($3::int IS NULL OR b.period_year = $3::smallint)
		  AND ($4::text = '' OR e.full_name ILIKE '%' || $4::text || '%' OR e.employee_number ILIKE '%' || $4::text || '%'
		       OR lt.name ILIKE '%' || $4::text || '%')
	`
	args := []any{strOrNil(f.EmployeeID), f.OutletID, f.Year, norm(f.Search)}
	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.leave_balances b
		JOIN hr.employees e ON e.id = b.employee_id
		JOIN attendance.leave_types lt ON lt.id = b.leave_type_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, leaveBalanceSelect+where+`
		ORDER BY b.period_year DESC, e.full_name ASC, lt.name ASC
		LIMIT $5 OFFSET $6
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.LeaveBalance, 0)
	for rows.Next() {
		var b attdomain.LeaveBalance
		if err := scanLeaveBalance(rows, &b); err != nil {
			return nil, 0, err
		}
		out = append(out, b)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetLeaveBalance(ctx context.Context, exec DBTX, employeeID string, leaveTypeID int, year int16) (*attdomain.LeaveBalance, error) {
	if exec == nil {
		exec = r.db
	}
	var b attdomain.LeaveBalance
	err := scanLeaveBalance(exec.QueryRow(ctx, leaveBalanceSelect+`
		WHERE b.employee_id = $1::uuid AND b.leave_type_id = $2 AND b.period_year = $3::smallint
	`, employeeID, leaveTypeID, year), &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *Repository) UpsertLeaveBalance(ctx context.Context, exec DBTX, req attdomain.UpsertLeaveBalanceRequest) (*attdomain.LeaveBalance, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.leave_balances (employee_id, leave_type_id, period_year, entitled_days)
		VALUES ($1::uuid,$2,$3,$4)
		ON CONFLICT (employee_id, leave_type_id, period_year)
		DO UPDATE SET entitled_days = EXCLUDED.entitled_days, updated_at = clock_timestamp()
		RETURNING id::text
	`, req.EmployeeID, req.LeaveTypeID, req.PeriodYear, req.EntitledDays).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "LEAVE_BALANCE_FAILED", "Kuota cuti gagal disimpan")
	}
	return r.getLeaveBalanceByID(ctx, exec, id)
}

func (r *Repository) getLeaveBalanceByID(ctx context.Context, exec DBTX, id string) (*attdomain.LeaveBalance, error) {
	var b attdomain.LeaveBalance
	err := scanLeaveBalance(exec.QueryRow(ctx, leaveBalanceSelect+` WHERE b.id = $1::uuid`, id), &b)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *Repository) AddUsedLeaveDays(ctx context.Context, exec DBTX, employeeID string, leaveTypeID int, year int16, days float64) error {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.leave_balances
		SET used_days = used_days + $4, updated_at = clock_timestamp()
		WHERE employee_id = $1::uuid AND leave_type_id = $2 AND period_year = $3::smallint
		  AND remaining_days >= $4
	`, employeeID, leaveTypeID, year, days)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrInsufficientLeaveQuota, "INSUFFICIENT_LEAVE_QUOTA",
			"Sisa kuota cuti tidak mencukupi untuk approval ini")
	}
	return nil
}

// -----------------------------------------------------------------------------
// LEAVE REQUESTS
// -----------------------------------------------------------------------------

const leaveRequestSelect = `
	SELECT lr.id::text, lr.leave_number, lr.employee_id::text, e.full_name, e.employee_number,
	       e.home_outlet_id, o.name,
	       lr.leave_type_id, lt.name, lr.start_date::text, lr.end_date::text,
	       lr.days_requested::double precision, lr.reason, lr.attachment_url, lr.status,
	       (SELECT MAX(la.decided_at) FROM attendance.leave_approvals la WHERE la.leave_request_id = lr.id),
	       lr.created_at, lr.updated_at
	FROM attendance.leave_requests lr
	JOIN hr.employees e ON e.id = lr.employee_id
	LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
	JOIN attendance.leave_types lt ON lt.id = lr.leave_type_id
`

func scanLeaveRequest(row pgx.Row, l *attdomain.LeaveRequest) error {
	return row.Scan(&l.ID, &l.LeaveNumber, &l.EmployeeID, &l.EmployeeName, &l.EmployeeNo,
		&l.OutletID, &l.OutletName,
		&l.LeaveTypeID, &l.LeaveTypeName, &l.StartDate, &l.EndDate,
		&l.DaysRequested, &l.Reason, &l.AttachmentURL, &l.Status, &l.DecidedAt,
		&l.CreatedAt, &l.UpdatedAt)
}

func (r *Repository) ListLeaveRequests(ctx context.Context, exec DBTX, f attdomain.LeaveRequestFilter) ([]attdomain.LeaveRequest, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::uuid IS NULL OR lr.employee_id = $1::uuid)
		  AND ($2::text = '' OR lr.status = $2::text)
		  AND ($3::int IS NULL OR lr.leave_type_id = $3::int)
		  AND ($4::int IS NULL OR e.home_outlet_id = $4::int)
		  AND ($5::date IS NULL OR lr.end_date >= $5::date)
		  AND ($6::date IS NULL OR lr.start_date <= $6::date)
		  AND ($7::text = '' OR e.full_name ILIKE '%' || $7::text || '%' OR e.employee_number ILIKE '%' || $7::text || '%'
		       OR lr.leave_number ILIKE '%' || $7::text || '%')
	`
	args := []any{strOrNil(f.EmployeeID), strings.ToUpper(norm(f.Status)), f.LeaveTypeID, f.OutletID,
		strOrNil(f.DateFrom), strOrNil(f.DateTo), norm(f.Search)}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.leave_requests lr
		JOIN hr.employees e ON e.id = lr.employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, leaveRequestSelect+where+`
		ORDER BY lr.created_at DESC
		LIMIT $8 OFFSET $9
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.LeaveRequest, 0)
	for rows.Next() {
		var l attdomain.LeaveRequest
		if err := scanLeaveRequest(rows, &l); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetLeaveRequest(ctx context.Context, exec DBTX, id string) (*attdomain.LeaveRequest, error) {
	if exec == nil {
		exec = r.db
	}
	var l attdomain.LeaveRequest
	err := scanLeaveRequest(exec.QueryRow(ctx, leaveRequestSelect+` WHERE lr.id = $1::uuid`, id), &l)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "LEAVE_REQUEST_NOT_FOUND", "Pengajuan cuti tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	approvals, err := r.ListLeaveApprovals(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	l.Approvals = approvals
	return &l, nil
}

func (r *Repository) ListLeaveApprovals(ctx context.Context, exec DBTX, requestID string) ([]attdomain.LeaveApproval, error) {
	rows, err := exec.Query(ctx, `
		SELECT la.id::text, la.leave_request_id::text, la.approver_employee_id::text, e.full_name,
		       la.approval_level, la.decision, la.note, la.decided_at, la.created_at
		FROM attendance.leave_approvals la
		JOIN hr.employees e ON e.id = la.approver_employee_id
		WHERE la.leave_request_id = $1::uuid
		ORDER BY la.approval_level ASC
	`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attdomain.LeaveApproval, 0)
	for rows.Next() {
		var a attdomain.LeaveApproval
		if err := rows.Scan(&a.ID, &a.LeaveRequestID, &a.ApproverEmployeeID, &a.ApproverName,
			&a.ApprovalLevel, &a.Decision, &a.Note, &a.DecidedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type CreateLeaveRequestParams struct {
	EmployeeID    string
	LeaveTypeID   int
	StartDate     string
	EndDate       string
	DaysRequested float64
	Reason        string
	AttachmentURL *string
}

func (r *Repository) NextLeaveNumber(ctx context.Context, exec DBTX, prefix string) (string, error) {
	var count int
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) + 1 FROM attendance.leave_requests WHERE leave_number LIKE $1 || '%'
	`, prefix).Scan(&count); err != nil {
		return "", err
	}
	return prefix + "-" + pad4(count), nil
}

func pad4(n int) string { return fmt.Sprintf("%04d", n) }

func (r *Repository) CreateLeaveRequest(ctx context.Context, exec DBTX, p CreateLeaveRequestParams, leaveNumber string) (*attdomain.LeaveRequest, error) {
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO attendance.leave_requests
			(leave_number, employee_id, leave_type_id, start_date, end_date, days_requested, reason, attachment_url, status)
		VALUES ($1,$2::uuid,$3,$4::date,$5::date,$6,$7,$8,'PENDING')
		RETURNING id::text
	`, leaveNumber, p.EmployeeID, p.LeaveTypeID, p.StartDate, p.EndDate, p.DaysRequested, p.Reason, p.AttachmentURL).Scan(&id)
	if err != nil {
		return nil, mapDBError(err, "LEAVE_REQUEST_FAILED", "Pengajuan cuti gagal disimpan")
	}
	return r.GetLeaveRequest(ctx, exec, id)
}

func (r *Repository) UpdateLeaveRequestStatus(ctx context.Context, exec DBTX, id, status string) error {
	tag, err := exec.Exec(ctx, `
		UPDATE attendance.leave_requests SET status = $2, updated_at = clock_timestamp()
		WHERE id = $1::uuid AND status = 'PENDING'
	`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return attdomain.NewAppError(attdomain.ErrConflict, "LEAVE_NOT_PENDING", "Pengajuan cuti sudah diproses sebelumnya")
	}
	return nil
}

func (r *Repository) InsertLeaveApproval(ctx context.Context, exec DBTX, requestID, approverID, decision, note string) error {
	_, err := exec.Exec(ctx, `
		INSERT INTO attendance.leave_approvals (leave_request_id, approver_employee_id, approval_level, decision, note, decided_at)
		VALUES ($1::uuid,$2::uuid,
		        COALESCE((SELECT MAX(approval_level) FROM attendance.leave_approvals WHERE leave_request_id = $1::uuid), 0) + 1,
		        $3,$4, clock_timestamp())
	`, requestID, approverID, decision, strOrNil(note))
	if err != nil {
		return mapDBError(err, "LEAVE_APPROVAL_FAILED", "Riwayat persetujuan cuti gagal disimpan")
	}
	return nil
}
