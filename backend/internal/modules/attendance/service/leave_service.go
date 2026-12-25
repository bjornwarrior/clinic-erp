package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

// -----------------------------------------------------------------------------
// LEAVE BALANCES
// -----------------------------------------------------------------------------

func (s *Service) ListLeaveBalances(ctx context.Context, actor attdomain.Actor, f repository.LeaveBalanceFilter, selfOnly bool) ([]attdomain.LeaveBalance, int64, error) {
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, 0, err
		}
		f.EmployeeID = emp.ID
	}
	return s.repo.ListLeaveBalances(ctx, nil, f)
}

func (s *Service) UpsertLeaveBalance(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertLeaveBalanceRequest) (*attdomain.LeaveBalance, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.LeaveTypeID <= 0 || req.PeriodYear <= 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_LEAVE_BALANCE",
			"Karyawan, jenis cuti, dan tahun periode wajib diisi")
	}
	if req.EntitledDays < 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_ENTITLEMENT", "Jatah cuti tidak boleh negatif")
	}
	if _, err := s.repo.GetLeaveType(ctx, nil, req.LeaveTypeID); err != nil {
		return nil, err
	}
	if _, err := s.repo.GetEmployeeSummary(ctx, nil, req.EmployeeID); err != nil {
		return nil, err
	}
	var result *attdomain.LeaveBalance
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.UpsertLeaveBalance(ctx, tx, req)
		if err != nil {
			return err
		}
		newValues := map[string]any{
			"employee_name":   ptrString(row.EmployeeName),
			"leave_type_name": ptrString(row.LeaveTypeName),
			"period_year":     row.PeriodYear,
			"entitled_days":   row.EntitledDays,
			"used_days":       row.UsedDays,
			"remaining_days":  row.RemainingDays,
		}
		if err := s.recordAudit(ctx, tx, actor, "LEAVE_REQUEST", row.ID, "UPDATED",
			&row.EmployeeID, nil, nil, nil, newValues); err != nil {
			return err
		}
		result = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// -----------------------------------------------------------------------------
// LEAVE REQUESTS
// -----------------------------------------------------------------------------

func (s *Service) ListLeaveRequests(ctx context.Context, actor attdomain.Actor, f attdomain.LeaveRequestFilter, selfOnly bool) ([]attdomain.LeaveRequest, int64, error) {
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, 0, err
		}
		f.EmployeeID = emp.ID
	}
	return s.repo.ListLeaveRequests(ctx, nil, f)
}

func (s *Service) GetLeaveRequest(ctx context.Context, actor attdomain.Actor, id string, selfOnly bool) (*attdomain.LeaveRequest, error) {
	row, err := s.repo.GetLeaveRequest(ctx, nil, id)
	if err != nil {
		return nil, err
	}
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, err
		}
		if row.EmployeeID != emp.ID {
			return nil, attdomain.NewAppError(attdomain.ErrForbidden, "LEAVE_FORBIDDEN", "Pengajuan cuti ini bukan milik Anda")
		}
	}
	return row, nil
}

func (s *Service) CreateLeaveRequest(ctx context.Context, actor attdomain.Actor, req attdomain.CreateLeaveRequest, selfOnly bool) (*attdomain.LeaveRequest, error) {
	employeeID := strings.TrimSpace(req.EmployeeID)
	if selfOnly || employeeID == "" {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, err
		}
		employeeID = emp.ID
	}
	start, err := parseWorkDate(req.StartDate)
	if err != nil {
		return nil, err
	}
	end, err := parseWorkDate(req.EndDate)
	if err != nil {
		return nil, err
	}
	if end.Before(start) {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_LEAVE_PERIOD",
			"Tanggal selesai tidak boleh lebih awal dari tanggal mulai")
	}
	if req.LeaveTypeID <= 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "LEAVE_TYPE_REQUIRED", "Jenis cuti wajib dipilih")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "REASON_REQUIRED", "Alasan pengajuan wajib diisi")
	}
	leaveType, err := s.repo.GetLeaveType(ctx, nil, req.LeaveTypeID)
	if err != nil {
		return nil, err
	}
	if !leaveType.IsActive {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "LEAVE_TYPE_INACTIVE", "Jenis cuti yang dipilih sudah tidak aktif")
	}
	if leaveType.RequiresAttachment && (req.AttachmentURL == nil || strings.TrimSpace(*req.AttachmentURL) == "") {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "ATTACHMENT_REQUIRED",
			"Jenis cuti ini mewajibkan lampiran surat keterangan (mis. surat dokter)")
	}

	days := req.DaysRequested
	if days <= 0 {
		days = float64(int(end.Sub(start).Hours()/24) + 1)
	}
	year := int16(start.Year())
	if leaveType.MaxDaysPerYear != nil && float64(*leaveType.MaxDaysPerYear) > 0 {
		balance, balErr := s.repo.GetLeaveBalance(ctx, nil, employeeID, req.LeaveTypeID, year)
		if balErr != nil {
			return nil, balErr
		}
		if balance == nil {
			return nil, attdomain.NewAppError(attdomain.ErrInsufficientLeaveQuota, "NO_LEAVE_BALANCE",
				"Kuota cuti karyawan untuk jenis dan tahun tersebut belum diatur. Hubungi HR Administrator.")
		}
		if balance.RemainingDays < days {
			return nil, attdomain.NewAppError(attdomain.ErrInsufficientLeaveQuota, "INSUFFICIENT_LEAVE_QUOTA",
				fmt.Sprintf("Sisa kuota %s hanya %.1f hari, sedangkan pengajuan %.1f hari.",
					ptrString(balance.LeaveTypeName), balance.RemainingDays, days))
		}
	}

	var created *attdomain.LeaveRequest
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		prefix := fmt.Sprintf("LV-%d", start.Year())
		number, err := s.repo.NextLeaveNumber(ctx, tx, prefix)
		if err != nil {
			return err
		}
		row, err := s.repo.CreateLeaveRequest(ctx, tx, repository.CreateLeaveRequestParams{
			EmployeeID:    employeeID,
			LeaveTypeID:   req.LeaveTypeID,
			StartDate:     req.StartDate,
			EndDate:       req.EndDate,
			DaysRequested: days,
			Reason:        strings.TrimSpace(req.Reason),
			AttachmentURL: req.AttachmentURL,
		}, number)
		if err != nil {
			return err
		}
		reason := strings.TrimSpace(req.Reason)
		newValues := map[string]any{
			"leave_number":    row.LeaveNumber,
			"employee_name":   ptrString(row.EmployeeName),
			"leave_type_name": ptrString(row.LeaveTypeName),
			"start_date":      row.StartDate,
			"end_date":        row.EndDate,
			"days_requested":  row.DaysRequested,
			"status":          row.Status,
		}
		if err := s.recordAudit(ctx, tx, actor, "LEAVE_REQUEST", row.ID, "CREATED",
			&employeeID, row.OutletID, &reason, nil, newValues); err != nil {
			return err
		}
		created = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// DecideLeaveRequest approves/rejects a request. Approval deducts the leave
// quota, writes an approval history row, and marks the daily summaries ON_LEAVE
// inside the same transaction.
func (s *Service) DecideLeaveRequest(ctx context.Context, actor attdomain.Actor, id string, req attdomain.DecideLeaveRequest) (*attdomain.LeaveRequest, error) {
	decision := strings.ToUpper(strings.TrimSpace(req.Decision))
	if decision != "APPROVED" && decision != "REJECTED" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_DECISION", "Keputusan harus APPROVED atau REJECTED")
	}
	if strings.TrimSpace(actor.EmployeeID) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrForbidden, "ACTOR_REQUIRED", "Identitas penyetuju tidak dikenali")
	}
	action := "APPROVED"
	if decision == "REJECTED" {
		action = "REJECTED"
	}
	var result *attdomain.LeaveRequest
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetLeaveRequest(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status != "PENDING" {
			return attdomain.NewAppError(attdomain.ErrConflict, "LEAVE_NOT_PENDING", "Pengajuan cuti sudah diproses sebelumnya")
		}
		locked, err := s.repo.IsPeriodLocked(ctx, tx, before.EmployeeID, before.StartDate[:7])
		if err != nil {
			return err
		}
		if locked {
			return attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
				fmt.Sprintf("Periode %s sudah dikunci untuk payroll.", before.StartDate[:7]))
		}

		if decision == "APPROVED" {
			year := int16(time.Now().In(Jakarta).Year())
			if t, err := time.ParseInLocation("2006-01-02", before.StartDate, Jakarta); err == nil {
				year = int16(t.Year())
			}
			if err := s.repo.AddUsedLeaveDays(ctx, tx, before.EmployeeID, before.LeaveTypeID, year, before.DaysRequested); err != nil {
				return err
			}
			if err := s.repo.UpsertDailyStatusRange(ctx, tx, before.EmployeeID, before.StartDate, before.EndDate,
				"ON_LEAVE", nil, before.OutletID); err != nil {
				return err
			}
		}
		if err := s.repo.InsertLeaveApproval(ctx, tx, id, actor.EmployeeID, decision, req.Note); err != nil {
			return err
		}
		if err := s.repo.UpdateLeaveRequestStatus(ctx, tx, id, decision); err != nil {
			return err
		}
		updated, err := s.repo.GetLeaveRequest(ctx, tx, id)
		if err != nil {
			return err
		}
		oldValues := map[string]any{"status": before.Status}
		newValues := map[string]any{
			"leave_number":    updated.LeaveNumber,
			"employee_name":   ptrString(updated.EmployeeName),
			"leave_type_name": ptrString(updated.LeaveTypeName),
			"start_date":      updated.StartDate,
			"end_date":        updated.EndDate,
			"days_requested":  updated.DaysRequested,
			"status":          updated.Status,
			"review_note":     strings.TrimSpace(req.Note),
		}
		var reason *string
		if strings.TrimSpace(req.Note) != "" {
			n := strings.TrimSpace(req.Note)
			reason = &n
		}
		if err := s.recordAudit(ctx, tx, actor, "LEAVE_REQUEST", id, action,
			&before.EmployeeID, before.OutletID, reason, oldValues, newValues); err != nil {
			return err
		}
		if decision == "REJECTED" {
			revokeReason := "Pengajuan cuti ditolak"
			if strings.TrimSpace(req.Note) != "" {
				revokeReason += ": " + strings.TrimSpace(req.Note)
			}
			if err := s.revokeSnapshot(ctx, tx, "LEAVE_REQUEST", id, revokeReason, actor.UserID); err != nil {
				return err
			}
		}
		result = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
