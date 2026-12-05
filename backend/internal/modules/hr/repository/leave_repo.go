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
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

type LeaveRepository struct {
	db *pgxpool.Pool
}

func NewLeaveRepository(db *pgxpool.Pool) *LeaveRepository {
	return &LeaveRepository{db: db}
}

func (r *LeaveRepository) ListLeaveTypes(ctx context.Context) ([]domain.LeaveType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, code, name, is_paid, max_days_per_year, requires_attachment, is_active, created_at, updated_at
		FROM attendance.leave_types
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveType, 0)
	for rows.Next() {
		var l domain.LeaveType
		if err := rows.Scan(&l.ID, &l.Code, &l.Name, &l.IsPaid, &l.MaxDaysPerYear, &l.RequiresAttachment, &l.IsActive, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *LeaveRepository) CreateLeaveType(ctx context.Context, req domain.UpsertLeaveTypeRequest) (*domain.LeaveType, error) {
	var l domain.LeaveType
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.leave_types (code, name, is_paid, max_days_per_year, requires_attachment, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, code, name, is_paid, max_days_per_year, requires_attachment, is_active, created_at, updated_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), boolOrDefault(req.IsPaid, true), req.MaxDaysPerYear, req.RequiresAttachment, boolOrDefault(req.IsActive, true)).Scan(
		&l.ID, &l.Code, &l.Name, &l.IsPaid, &l.MaxDaysPerYear, &l.RequiresAttachment, &l.IsActive, &l.CreatedAt, &l.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_LEAVE_TYPE", "Kode jenis cuti sudah digunakan")
		}
		return nil, err
	}
	return &l, nil
}

func (r *LeaveRepository) GetLeaveTypeByID(ctx context.Context, id string) (*domain.LeaveType, error) {
	var l domain.LeaveType
	err := r.db.QueryRow(ctx, `
		SELECT id::text, code, name, is_paid, max_days_per_year, requires_attachment, is_active, created_at, updated_at
		FROM attendance.leave_types
		WHERE id = $1::uuid
	`, id).Scan(&l.ID, &l.Code, &l.Name, &l.IsPaid, &l.MaxDaysPerYear, &l.RequiresAttachment, &l.IsActive, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "LEAVE_TYPE_NOT_FOUND", "Jenis cuti tidak ditemukan")
	}
	return &l, err
}

func (r *LeaveRepository) ListLeaveBalances(ctx context.Context, employeeID *string, year *int16) ([]domain.LeaveBalance, error) {
	rows, err := r.db.Query(ctx, `
		SELECT lb.id::text, lb.employee_id::text, e.full_name, lb.leave_type_id::text,
			   lt.code, lt.name, lb.period_year, lb.entitled_days, lb.used_days, lb.remaining_days,
			   lb.created_at, lb.updated_at
		FROM attendance.leave_balances lb
		JOIN hr.employees e ON e.id = lb.employee_id
		JOIN attendance.leave_types lt ON lt.id = lb.leave_type_id
		WHERE ($1::uuid IS NULL OR lb.employee_id = $1::uuid)
		  AND ($2::smallint IS NULL OR lb.period_year = $2::smallint)
		ORDER BY lb.period_year DESC, e.full_name ASC, lt.name ASC
	`, employeeID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveBalance, 0)
	for rows.Next() {
		var b domain.LeaveBalance
		if err := rows.Scan(&b.ID, &b.EmployeeID, &b.EmployeeName, &b.LeaveTypeID, &b.LeaveTypeCode, &b.LeaveTypeName, &b.PeriodYear, &b.EntitledDays, &b.UsedDays, &b.RemainingDays, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *LeaveRepository) UpsertLeaveBalance(ctx context.Context, req domain.UpsertLeaveBalanceRequest) (*domain.LeaveBalance, error) {
	_, err := r.db.Exec(ctx, `
		INSERT INTO attendance.leave_balances (employee_id, leave_type_id, period_year, entitled_days)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (employee_id, leave_type_id, period_year) DO UPDATE SET
			entitled_days = EXCLUDED.entitled_days,
			updated_at = NOW()
	`, req.EmployeeID, req.LeaveTypeID, req.PeriodYear, req.EntitledDays)
	if err != nil {
		return nil, err
	}
	list, err := r.ListLeaveBalances(ctx, &req.EmployeeID, &req.PeriodYear)
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		if b.LeaveTypeID == req.LeaveTypeID {
			return &b, nil
		}
	}
	return nil, nil
}

func (r *LeaveRepository) ListLeaveRequests(ctx context.Context, employeeID *string, status string) ([]domain.LeaveRequest, error) {
	rows, err := r.db.Query(ctx, `
		SELECT lr.id::text, lr.leave_number, lr.employee_id::text, e.full_name,
			   lr.leave_type_id::text, lt.name, lr.start_date::text, lr.end_date::text,
			   lr.days_requested, lr.reason, lr.attachment_url, lr.status, lr.created_at, lr.updated_at
		FROM attendance.leave_requests lr
		JOIN hr.employees e ON e.id = lr.employee_id
		JOIN attendance.leave_types lt ON lt.id = lr.leave_type_id
		WHERE ($1::uuid IS NULL OR lr.employee_id = $1::uuid)
		  AND ($2 = '' OR lr.status = $2)
		ORDER BY lr.created_at DESC
	`, employeeID, strings.TrimSpace(status))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveRequest, 0)
	for rows.Next() {
		var lr domain.LeaveRequest
		if err := rows.Scan(
			&lr.ID, &lr.LeaveNumber, &lr.EmployeeID, &lr.EmployeeName,
			&lr.LeaveTypeID, &lr.LeaveTypeName, &lr.StartDate, &lr.EndDate,
			&lr.DaysRequested, &lr.Reason, &lr.AttachmentURL, &lr.Status, &lr.CreatedAt, &lr.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, lr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		approvals, err := r.ListLeaveApprovals(ctx, out[i].ID)
		if err == nil {
			out[i].Approvals = approvals
		}
	}
	return out, nil
}

func (r *LeaveRepository) ListLeaveApprovals(ctx context.Context, leaveRequestID string) ([]domain.LeaveApproval, error) {
	rows, err := r.db.Query(ctx, `
		SELECT la.id::text, la.leave_request_id::text, la.approver_employee_id::text, e.full_name,
			   la.approval_level, la.decision, la.note, la.decided_at, la.created_at
		FROM attendance.leave_approvals la
		JOIN hr.employees e ON e.id = la.approver_employee_id
		WHERE la.leave_request_id = $1::uuid
		ORDER BY la.approval_level ASC
	`, leaveRequestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.LeaveApproval, 0)
	for rows.Next() {
		var a domain.LeaveApproval
		if err := rows.Scan(&a.ID, &a.LeaveRequestID, &a.ApproverEmployeeID, &a.ApproverName, &a.ApprovalLevel, &a.Decision, &a.Note, &a.DecidedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *LeaveRepository) CreateLeaveRequest(ctx context.Context, leaveNumber string, req domain.CreateLeaveRequest, periodYear int16) (*domain.LeaveRequest, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		requiresAttachment bool
		maxDays            *int
	)
	if err := tx.QueryRow(ctx, `SELECT requires_attachment, max_days_per_year FROM attendance.leave_types WHERE id = $1::uuid AND is_active = true`, req.LeaveTypeID).Scan(&requiresAttachment, &maxDays); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "LEAVE_TYPE_NOT_FOUND", "Jenis cuti tidak ditemukan atau nonaktif")
		}
		return nil, err
	}
	if requiresAttachment && (req.AttachmentURL == nil || strings.TrimSpace(*req.AttachmentURL) == "") {
		return nil, domain.NewAppError(domain.ErrValidation, "ATTACHMENT_REQUIRED", "Jenis cuti ini wajib melampirkan dokumen pendukung")
	}

	if maxDays != nil {
		var remaining decimal.Decimal
		err := tx.QueryRow(ctx, `
			SELECT remaining_days
			FROM attendance.leave_balances
			WHERE employee_id = $1::uuid AND leave_type_id = $2::uuid AND period_year = $3
			FOR UPDATE
		`, req.EmployeeID, req.LeaveTypeID, periodYear).Scan(&remaining)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrInsufficientLeaveQuota, "LEAVE_BALANCE_NOT_FOUND", "Kuota cuti karyawan untuk tahun ini belum dialokasikan")
		}
		if err != nil {
			return nil, err
		}
		if req.DaysRequested.GreaterThan(remaining) {
			return nil, domain.NewAppError(domain.ErrInsufficientLeaveQuota, "INSUFFICIENT_LEAVE_BALANCE", "Sisa kuota cuti tidak mencukupi")
		}
	}

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO attendance.leave_requests (leave_number, employee_id, leave_type_id, start_date, end_date, days_requested, reason, attachment_url, status)
		VALUES ($1, $2::uuid, $3::uuid, $4::date, $5::date, $6, $7, $8, 'PENDING')
		RETURNING id::text
	`, leaveNumber, req.EmployeeID, req.LeaveTypeID, req.StartDate, req.EndDate, req.DaysRequested, strings.TrimSpace(req.Reason), nullableStr(req.AttachmentURL)).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create leave request: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	list, err := r.ListLeaveRequests(ctx, &req.EmployeeID, "")
	if err != nil {
		return nil, err
	}
	for _, lr := range list {
		if lr.ID == id {
			return &lr, nil
		}
	}
	return nil, nil
}

// DecideLeaveRequest records a multi-level approval decision. On final APPROVED:
// 1. Deducts used_days on attendance.leave_balances
// 2. Marks daily_attendances as ON_LEAVE across [start_date..end_date]
// 3. Cancels scheduled work_schedules in [start_date..end_date] to block bookings
// 4. Writes audit trail to attendance.attendance_audit_logs
func (r *LeaveRepository) DecideLeaveRequest(ctx context.Context, leaveID string, req domain.DecideLeaveRequest) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		employeeID, leaveTypeID, startDate, endDate, status string
		daysRequested                                       decimal.Decimal
		maxDays                                             *int
	)
	err = tx.QueryRow(ctx, `
		SELECT lr.employee_id::text, lr.leave_type_id::text, lr.start_date::text, lr.end_date::text,
			   lr.days_requested, lr.status, lt.max_days_per_year
		FROM attendance.leave_requests lr
		JOIN attendance.leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.id = $1::uuid
		FOR UPDATE OF lr
	`, leaveID).Scan(&employeeID, &leaveTypeID, &startDate, &endDate, &daysRequested, &status, &maxDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.NewAppError(domain.ErrNotFound, "LEAVE_REQUEST_NOT_FOUND", "Pengajuan cuti tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if status != "PENDING" && status != "DRAFT" {
		return domain.NewAppError(domain.ErrConflict, "LEAVE_ALREADY_FINAL", "Pengajuan cuti sudah memiliki keputusan akhir")
	}

	level := req.ApprovalLevel
	if level <= 0 {
		level = 1
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO attendance.leave_approvals (leave_request_id, approver_employee_id, approval_level, decision, note, decided_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, NOW())
		ON CONFLICT (leave_request_id, approval_level) DO UPDATE SET
			approver_employee_id = EXCLUDED.approver_employee_id,
			decision = EXCLUDED.decision,
			note = EXCLUDED.note,
			decided_at = NOW()
	`, leaveID, req.ApproverEmployeeID, level, req.Decision, nullableStr(req.Note)); err != nil {
		return err
	}

	switch req.Decision {
	case "FORWARDED":
		if _, err := tx.Exec(ctx, `UPDATE attendance.leave_requests SET status = 'PENDING', updated_at = NOW() WHERE id = $1::uuid`, leaveID); err != nil {
			return err
		}
	case "REJECTED":
		if _, err := tx.Exec(ctx, `UPDATE attendance.leave_requests SET status = 'REJECTED', updated_at = NOW() WHERE id = $1::uuid`, leaveID); err != nil {
			return err
		}
	case "APPROVED":
		if maxDays != nil {
			startTime, _ := time.Parse("2006-01-02", startDate)
			periodYear := int16(startTime.Year())
			var remaining decimal.Decimal
			err := tx.QueryRow(ctx, `
				SELECT remaining_days
				FROM attendance.leave_balances
				WHERE employee_id = $1::uuid AND leave_type_id = $2::uuid AND period_year = $3
				FOR UPDATE
			`, employeeID, leaveTypeID, periodYear).Scan(&remaining)
			if errors.Is(err, pgx.ErrNoRows) || remaining.LessThan(daysRequested) {
				return domain.NewAppError(domain.ErrInsufficientLeaveQuota, "INSUFFICIENT_LEAVE_BALANCE", "Sisa saldo cuti tidak mencukupi saat approval")
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE attendance.leave_balances
				SET used_days = used_days + $4, updated_at = NOW()
				WHERE employee_id = $1::uuid AND leave_type_id = $2::uuid AND period_year = $3
			`, employeeID, leaveTypeID, periodYear, daysRequested); err != nil {
				return err
			}
		}

		// Mark daily_attendances ON_LEAVE across [start_date..end_date]
		if _, err := tx.Exec(ctx, `
			INSERT INTO attendance.daily_attendances (employee_id, work_date, status, is_verified)
			SELECT $1::uuid, gs::date, 'ON_LEAVE', true
			FROM generate_series($2::date, $3::date, '1 day'::interval) AS gs
			ON CONFLICT (employee_id, work_date) DO UPDATE SET
				status = 'ON_LEAVE',
				is_verified = true,
				updated_at = NOW()
		`, employeeID, startDate, endDate); err != nil {
			return err
		}

		// Cancel any active work_schedules in the approved leave range to block bookings
		if _, err := tx.Exec(ctx, `
			UPDATE attendance.work_schedules
			SET status = 'CANCELLED', updated_at = NOW()
			WHERE employee_id = $1::uuid
			  AND work_date BETWEEN $2::date AND $3::date
			  AND status IN ('SCHEDULED', 'CONFIRMED')
		`, employeeID, startDate, endDate); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE attendance.leave_requests SET status = 'APPROVED', updated_at = NOW() WHERE id = $1::uuid`, leaveID); err != nil {
			return err
		}

		payload, _ := json.Marshal(map[string]interface{}{"status": "APPROVED", "start_date": startDate, "end_date": endDate, "days_requested": daysRequested})
		_, _ = tx.Exec(ctx, `
			INSERT INTO attendance.attendance_audit_logs (entity_type, entity_id, action, actor_employee_id, new_values)
			VALUES ('LEAVE_REQUEST', $1::uuid, 'APPROVED', $2::uuid, $3::jsonb)
		`, leaveID, req.ApproverEmployeeID, string(payload))
	default:
		return domain.NewAppError(domain.ErrValidation, "INVALID_LEAVE_DECISION", "Keputusan harus APPROVED, REJECTED, atau FORWARDED")
	}

	return tx.Commit(ctx)
}
