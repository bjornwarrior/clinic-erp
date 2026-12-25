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

func normalizePermitTime(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", attdomain.NewAppError(attdomain.ErrValidation, "PERMITTED_TIME_REQUIRED",
			"Jam batas izin wajib diisi (format HH:MM)")
	}
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.Format("15:04:05"), nil
		}
	}
	return "", attdomain.NewAppError(attdomain.ErrValidation, "INVALID_PERMITTED_TIME",
		"Format jam batas izin harus HH:MM (contoh: 10:00)")
}

// ensurePeriodUnlocked rejects permit mutations when the payroll period owning
// the work date has been locked.
func (s *Service) ensurePeriodUnlocked(ctx context.Context, exec repository.DBTX, employeeID, period, action string) error {
	locked, err := s.repo.IsPeriodLocked(ctx, exec, employeeID, period)
	if err != nil {
		return err
	}
	if locked {
		return attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
			fmt.Sprintf("Periode %s sudah dikunci untuk payroll sehingga %s ditolak.", period, action))
	}
	return nil
}

func (s *Service) ListPermits(ctx context.Context, actor attdomain.Actor, f attdomain.AttendancePermitFilter, selfOnly bool) ([]attdomain.AttendancePermit, int64, error) {
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, 0, err
		}
		f.EmployeeID = emp.ID
	} else if actor.Scope == "OUTLET" && f.OutletID == nil && actor.OutletID != nil {
		f.OutletID = actor.OutletID
	}
	return s.repo.ListPermits(ctx, nil, f)
}

func (s *Service) CreatePermit(ctx context.Context, actor attdomain.Actor, req attdomain.CreateAttendancePermitRequest, selfOnly bool) (*attdomain.AttendancePermit, error) {
	employeeID := strings.TrimSpace(req.EmployeeID)
	if selfOnly || employeeID == "" {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, err
		}
		employeeID = emp.ID
	} else {
		if _, err := s.repo.GetEmployeeSummary(ctx, nil, employeeID); err != nil {
			return nil, err
		}
	}

	workDate := strings.TrimSpace(req.WorkDate)
	parsedDate, err := parseWorkDate(workDate)
	if err != nil {
		return nil, err
	}
	permitType := strings.ToUpper(strings.TrimSpace(req.PermitType))
	if permitType != "LATE_ARRIVAL" && permitType != "EARLY_LEAVE" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_PERMIT_TYPE",
			"Jenis izin waktu harus LATE_ARRIVAL (Datang Terlambat) atau EARLY_LEAVE (Pulang Cepat)")
	}
	permittedTime, err := normalizePermitTime(req.PermittedTime)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "REASON_REQUIRED", "Alasan pengajuan izin wajib diisi")
	}

	var created *attdomain.AttendancePermit
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		period := workDate[:7]
		if err := s.ensurePeriodUnlocked(ctx, tx, employeeID, period, "pengajuan izin"); err != nil {
			return err
		}

		prefix := fmt.Sprintf("PRM-%s", parsedDate.Format("200601"))
		number, err := s.repo.NextPermitNumber(ctx, tx, prefix)
		if err != nil {
			return err
		}

		row, err := s.repo.CreatePermit(ctx, tx, repository.CreatePermitParams{
			EmployeeID:    employeeID,
			WorkDate:      workDate,
			PermitType:    permitType,
			PermittedTime: permittedTime,
			Reason:        reason,
			AttachmentURL: req.AttachmentURL,
		}, number)
		if err != nil {
			return err
		}

		newValues := map[string]any{
			"permit_number":  row.PermitNumber,
			"employee_name":  ptrString(row.EmployeeName),
			"work_date":      row.WorkDate,
			"permit_type":    row.PermitType,
			"permitted_time": row.PermittedTime,
			"status":         row.Status,
		}
		if err := s.recordAudit(ctx, tx, actor, "ATTENDANCE_PERMIT", row.ID, "CREATED",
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

// DecidePermit approves or rejects an attendance time permit. When approved, any
// existing daily_attendance row for (employee_id, work_date) is recalculated
// atomically inside the same DBTX transaction (retroactive support).
func (s *Service) DecidePermit(ctx context.Context, actor attdomain.Actor, id string, req attdomain.DecideAttendancePermitRequest) (*attdomain.AttendancePermit, error) {
	decision := strings.ToUpper(strings.TrimSpace(req.Decision))
	if decision != "APPROVED" && decision != "REJECTED" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_DECISION",
			"Keputusan harus APPROVED atau REJECTED")
	}
	note := strings.TrimSpace(req.DecisionNote)
	if note == "" {
		note = strings.TrimSpace(req.Note)
	}
	if decision == "REJECTED" && note == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "DECISION_NOTE_REQUIRED",
			"Catatan keputusan wajib diisi saat menolak pengajuan izin.")
	}
	if strings.TrimSpace(actor.EmployeeID) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrForbidden, "ACTOR_REQUIRED",
			"Identitas penyetuju tidak dikenali")
	}

	var result *attdomain.AttendancePermit
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetPermit(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status != "PENDING" {
			return attdomain.NewAppError(attdomain.ErrConflict, "PERMIT_NOT_PENDING",
				"Pengajuan izin waktu sudah diproses atau dibatalkan sebelumnya")
		}
		period := before.WorkDate[:7]
		if err := s.ensurePeriodUnlocked(ctx, tx, before.EmployeeID, period, "keputusan izin"); err != nil {
			return err
		}

		daily, err := s.repo.GetDailyByEmployeeDate(ctx, tx, before.EmployeeID, before.WorkDate)
		if err != nil {
			return err
		}
		shift, err := s.resolveShiftForDate(ctx, tx, before.EmployeeID, before.WorkDate, daily)
		if err != nil {
			return err
		}

		approvedMinutes := 0
		if decision == "APPROVED" {
			approvedMinutes, err = AuthorizedPermitMinutes(before.WorkDate, before.PermitType, before.PermittedTime, shift)
			if err != nil {
				return err
			}
		}

		updated, err := s.repo.DecidePermit(ctx, tx, id, actor.EmployeeID, decision, approvedMinutes, note)
		if err != nil {
			return err
		}

		if decision == "APPROVED" && daily != nil {
			if err := s.recalculateDailyWithPermitsTx(ctx, tx, actor, daily, shift); err != nil {
				return err
			}
		}

		oldValues := map[string]any{
			"status":           before.Status,
			"approved_minutes": before.ApprovedMinutes,
		}
		newValues := map[string]any{
			"permit_number":    updated.PermitNumber,
			"employee_name":    ptrString(updated.EmployeeName),
			"work_date":        updated.WorkDate,
			"permit_type":      updated.PermitType,
			"permitted_time":   updated.PermittedTime,
			"approved_minutes": updated.ApprovedMinutes,
			"status":           updated.Status,
		}
		if note != "" {
			newValues["decision_note"] = note
		}
		var reasonPtr *string
		if note != "" {
			reasonPtr = &note
		}
		if err := s.recordAudit(ctx, tx, actor, "ATTENDANCE_PERMIT", id, decision,
			&before.EmployeeID, updated.OutletID, reasonPtr, oldValues, newValues); err != nil {
			return err
		}
		if decision == "REJECTED" {
			revokeReason := "Pengajuan izin waktu ditolak"
			if note != "" {
				revokeReason += ": " + note
			}
			if err := s.revokeSnapshot(ctx, tx, "ATTENDANCE_PERMIT", id, revokeReason, actor.UserID); err != nil {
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

func (s *Service) CancelPermit(ctx context.Context, actor attdomain.Actor, id string, selfOnly bool, reasonText string) (*attdomain.AttendancePermit, error) {
	var empID string
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, err
		}
		empID = emp.ID
	}

	var result *attdomain.AttendancePermit
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetPermit(ctx, tx, id)
		if err != nil {
			return err
		}
		if selfOnly && before.EmployeeID != empID {
			return attdomain.NewAppError(attdomain.ErrForbidden, "PERMIT_FORBIDDEN",
				"Anda hanya dapat membatalkan pengajuan izin milik Anda sendiri")
		}
		if before.Status != "PENDING" {
			return attdomain.NewAppError(attdomain.ErrConflict, "PERMIT_NOT_PENDING",
				"Hanya pengajuan izin berstatus Menunggu yang dapat dibatalkan")
		}

		updated, err := s.repo.CancelPermit(ctx, tx, id)
		if err != nil {
			return err
		}

		oldValues := map[string]any{"status": before.Status}
		newValues := map[string]any{
			"permit_number":  updated.PermitNumber,
			"employee_name":  ptrString(updated.EmployeeName),
			"work_date":      updated.WorkDate,
			"permit_type":    updated.PermitType,
			"permitted_time": updated.PermittedTime,
			"status":         updated.Status,
		}
		var reasonPtr *string
		if trimmed := strings.TrimSpace(reasonText); trimmed != "" {
			reasonPtr = &trimmed
		}
		if err := s.recordAudit(ctx, tx, actor, "ATTENDANCE_PERMIT", id, "CANCELLED",
			&before.EmployeeID, updated.OutletID, reasonPtr, oldValues, newValues); err != nil {
			return err
		}
		revokeReason := "Pengajuan izin waktu dibatalkan"
		if trimmed := strings.TrimSpace(reasonText); trimmed != "" {
			revokeReason += ": " + trimmed
		}
		if err := s.revokeSnapshot(ctx, tx, "ATTENDANCE_PERMIT", id, revokeReason, actor.UserID); err != nil {
			return err
		}
		result = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// resolveShiftForDate finds the shift from daily_attendance or the employee's work schedule.
func (s *Service) resolveShiftForDate(ctx context.Context, exec repository.DBTX, employeeID, workDate string, daily *attdomain.DailyAttendance) (*attdomain.Shift, error) {
	var shiftID *int
	if daily != nil && daily.ShiftID != nil {
		shiftID = daily.ShiftID
	} else {
		sched, err := s.repo.FindScheduleByEmployeeDate(ctx, exec, employeeID, workDate)
		if err != nil {
			return nil, err
		}
		if sched != nil {
			shiftID = &sched.ShiftID
		}
	}
	if shiftID == nil {
		return nil, nil
	}
	shift, err := s.repo.GetShift(ctx, exec, *shiftID)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return shift, nil
}

// computeDailyMetricsWithPermits computes unexcused & excused late/early-leave minutes
// using approved time permits for (employeeID, workDate) inside the active transaction.
func (s *Service) computeDailyMetricsWithPermits(
	ctx context.Context,
	exec repository.DBTX,
	employeeID, workDate string,
	shift *attdomain.Shift,
	clockInAt, clockOutAt *time.Time,
) (late, excusedLate, early, excusedEarly int, latePermitID, earlyLeavePermitID *string, err error) {
	latePermit, earlyPermit, err := s.repo.FindApprovedPermitsForDate(ctx, exec, employeeID, workDate)
	if err != nil {
		return 0, 0, 0, 0, nil, nil, err
	}
	if latePermit != nil {
		latePermitID = &latePermit.ID
	}
	if earlyPermit != nil {
		earlyLeavePermitID = &earlyPermit.ID
	}
	if shift == nil {
		return 0, 0, 0, 0, latePermitID, earlyLeavePermitID, nil
	}

	if clockInAt != nil {
		start, calcErr := shiftBoundary(workDate, shift.StartTime, shift.IsOvernight)
		if calcErr != nil {
			return 0, 0, 0, 0, nil, nil, calcErr
		}
		var permBound *time.Time
		if latePermit != nil {
			b, bErr := shiftBoundary(workDate, latePermit.PermittedTime, shift.IsOvernight)
			if bErr != nil {
				return 0, 0, 0, 0, nil, nil, bErr
			}
			permBound = &b
		}
		late, excusedLate = LateMinutesWithPermit(start, shift.GraceMinutes, clockInAt.In(Jakarta), permBound)
	}

	if clockOutAt != nil {
		end, calcErr := shiftBoundary(workDate, shift.EndTime, shift.IsOvernight)
		if calcErr != nil {
			return 0, 0, 0, 0, nil, nil, calcErr
		}
		var permBound *time.Time
		if earlyPermit != nil {
			b, bErr := shiftBoundary(workDate, earlyPermit.PermittedTime, shift.IsOvernight)
			if bErr != nil {
				return 0, 0, 0, 0, nil, nil, bErr
			}
			permBound = &b
		}
		early, excusedEarly = EarlyLeaveMinutesWithPermit(end, clockOutAt.In(Jakarta), permBound)
	}

	return late, excusedLate, early, excusedEarly, latePermitID, earlyLeavePermitID, nil
}

// recalculateDailyWithPermitsTx recalculates daily attendance fields in-place when
// a time permit is approved retroactively, and records an audit row on DAILY_ATTENDANCE.
func (s *Service) recalculateDailyWithPermitsTx(ctx context.Context, tx pgx.Tx, actor attdomain.Actor, daily *attdomain.DailyAttendance, shift *attdomain.Shift) error {
	late, excusedLate, early, excusedEarly, latePermitID, earlyPermitID, err := s.computeDailyMetricsWithPermits(
		ctx, tx, daily.EmployeeID, daily.WorkDate, shift, daily.ClockInAt, daily.ClockOutAt,
	)
	if err != nil {
		return err
	}

	status := daily.Status
	switch status {
	case "PRESENT", "LATE", "ABSENT":
		status = AttendanceStatus(daily.ClockInAt != nil, late)
	}

	var shiftID *int
	if shift != nil {
		shiftID = &shift.ID
	} else {
		shiftID = daily.ShiftID
	}

	updated, err := s.repo.ApplyDailyRecalculation(ctx, tx, repository.RecalcDailyParams{
		DailyID:                  daily.ID,
		ShiftID:                  shiftID,
		ScheduleID:               daily.ScheduleID,
		OutletID:                 daily.OutletID,
		ClockInAt:                daily.ClockInAt,
		ClockOutAt:               daily.ClockOutAt,
		LateMinutes:              late,
		EarlyLeaveMinutes:        early,
		ExcusedLateMinutes:       excusedLate,
		ExcusedEarlyLeaveMinutes: excusedEarly,
		LatePermitID:             latePermitID,
		EarlyLeavePermitID:       earlyPermitID,
		TotalWorkMinutes:         daily.TotalWorkMinutes,
		Status:                   status,
	})
	if err != nil {
		return err
	}

	oldValues := map[string]any{
		"late_minutes":                daily.LateMinutes,
		"excused_late_minutes":        daily.ExcusedLateMinutes,
		"early_leave_minutes":         daily.EarlyLeaveMinutes,
		"excused_early_leave_minutes": daily.ExcusedEarlyLeaveMinutes,
		"status":                      daily.Status,
	}
	newValues := map[string]any{
		"employee_name":               ptrString(updated.EmployeeName),
		"work_date":                   updated.WorkDate,
		"late_minutes":                updated.LateMinutes,
		"excused_late_minutes":        updated.ExcusedLateMinutes,
		"early_leave_minutes":         updated.EarlyLeaveMinutes,
		"excused_early_leave_minutes": updated.ExcusedEarlyLeaveMinutes,
		"status":                      updated.Status,
	}
	reason := "Rekalkulasi otomatis setelah persetujuan izin waktu"
	return s.recordAudit(ctx, tx, actor, "DAILY_ATTENDANCE", daily.ID, "UPDATED",
		&daily.EmployeeID, daily.OutletID, &reason, oldValues, newValues)
}
