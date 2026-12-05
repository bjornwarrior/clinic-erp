package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

type OvertimeRepository struct {
	db *pgxpool.Pool
}

func NewOvertimeRepository(db *pgxpool.Pool) *OvertimeRepository {
	return &OvertimeRepository{db: db}
}

func (r *OvertimeRepository) ListOvertimeRequests(ctx context.Context, employeeID *string) ([]domain.OvertimeRequest, error) {
	rows, err := r.db.Query(ctx, `
		SELECT o.id::text, o.overtime_number, o.employee_id::text, e.full_name,
			   o.work_date::text, o.requested_minutes, o.reason,
			   o.approved_by_employee_id::text, o.status, o.created_at, o.updated_at
		FROM attendance.overtime_requests o
		JOIN hr.employees e ON e.id = o.employee_id
		WHERE ($1::uuid IS NULL OR o.employee_id = $1::uuid)
		ORDER BY o.work_date DESC, o.created_at DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OvertimeRequest, 0)
	for rows.Next() {
		var o domain.OvertimeRequest
		if err := rows.Scan(&o.ID, &o.OvertimeNumber, &o.EmployeeID, &o.EmployeeName, &o.WorkDate, &o.RequestedMinutes, &o.Reason, &o.ApprovedByEmployeeID, &o.Status, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *OvertimeRepository) CreateOvertimeRequest(ctx context.Context, overtimeNo string, req domain.CreateOvertimeRequest) (*domain.OvertimeRequest, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO attendance.overtime_requests (overtime_number, employee_id, work_date, requested_minutes, reason, status)
		VALUES ($1, $2::uuid, $3::date, $4, $5, 'PENDING')
		RETURNING id::text
	`, overtimeNo, req.EmployeeID, req.WorkDate, req.RequestedMinutes, strings.TrimSpace(req.Reason)).Scan(&id)
	if err != nil {
		return nil, err
	}
	list, err := r.ListOvertimeRequests(ctx, &req.EmployeeID)
	if err != nil {
		return nil, err
	}
	for _, o := range list {
		if o.ID == id {
			return &o, nil
		}
	}
	return nil, nil
}

func (r *OvertimeRepository) DecideOvertimeRequest(ctx context.Context, id string, req domain.DecideOvertimeRequest) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE attendance.overtime_requests
		SET status = $2, approved_by_employee_id = $3::uuid, updated_at = NOW()
		WHERE id = $1::uuid AND status = 'PENDING'
	`, id, req.Decision, nullableStr(req.ApprovedByEmployeeID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrConflict, "OVERTIME_NOT_PENDING", "SPKL tidak ditemukan atau sudah diproses")
	}
	return nil
}

func (r *OvertimeRepository) ListOvertimeLogs(ctx context.Context, employeeID *string) ([]domain.OvertimeLog, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ol.id::text, ol.overtime_request_id::text, oq.overtime_number, ol.employee_id::text, e.full_name,
			   ol.work_date::text, ol.start_time, ol.end_time, ol.actual_minutes, ol.multiplier,
			   ol.is_verified, ol.verified_by_employee_id::text, ol.created_at
		FROM attendance.overtime_logs ol
		JOIN attendance.overtime_requests oq ON oq.id = ol.overtime_request_id
		JOIN hr.employees e ON e.id = ol.employee_id
		WHERE ($1::uuid IS NULL OR ol.employee_id = $1::uuid)
		ORDER BY ol.work_date DESC, ol.created_at DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OvertimeLog, 0)
	for rows.Next() {
		var l domain.OvertimeLog
		if err := rows.Scan(
			&l.ID, &l.OvertimeRequestID, &l.OvertimeNumber, &l.EmployeeID, &l.EmployeeName,
			&l.WorkDate, &l.StartTime, &l.EndTime, &l.ActualMinutes, &l.Multiplier,
			&l.IsVerified, &l.VerifiedByEmployeeID, &l.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *OvertimeRepository) CreateOvertimeLog(ctx context.Context, req domain.LogOvertimeRequest, startTime, endTime time.Time, actualMinutes int) (*domain.OvertimeLog, error) {
	var spklStatus string
	err := r.db.QueryRow(ctx, `SELECT status FROM attendance.overtime_requests WHERE id = $1::uuid`, req.OvertimeRequestID).Scan(&spklStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "SPKL_NOT_FOUND", "SPKL lembur tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if spklStatus != "APPROVED" {
		return nil, domain.NewAppError(domain.ErrConflict, "SPKL_NOT_APPROVED", "Realisasi lembur hanya dapat dicatat untuk SPKL yang sudah APPROVED")
	}

	var id string
	err = r.db.QueryRow(ctx, `
		INSERT INTO attendance.overtime_logs (
			overtime_request_id, employee_id, work_date, start_time, end_time,
			actual_minutes, multiplier, is_verified, verified_by_employee_id
		)
		VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6, $7, $8, $9::uuid)
		RETURNING id::text
	`, req.OvertimeRequestID, req.EmployeeID, req.WorkDate, startTime, endTime, actualMinutes, req.Multiplier, req.IsVerified, nullableStr(req.VerifiedByEmployeeID)).Scan(&id)
	if err != nil {
		return nil, err
	}
	list, err := r.ListOvertimeLogs(ctx, &req.EmployeeID)
	if err != nil {
		return nil, err
	}
	for _, l := range list {
		if l.ID == id {
			return &l, nil
		}
	}
	return nil, nil
}

func (r *OvertimeRepository) VerifyOvertimeLog(ctx context.Context, id string, verifierID *string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE attendance.overtime_logs
		SET is_verified = true, verified_by_employee_id = $2::uuid
		WHERE id = $1::uuid
	`, id, nullableStr(verifierID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "OVERTIME_LOG_NOT_FOUND", "Log lembur tidak ditemukan")
	}
	return nil
}
