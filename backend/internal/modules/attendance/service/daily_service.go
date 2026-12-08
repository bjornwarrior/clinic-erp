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

func (s *Service) ListDailySummaries(ctx context.Context, f attdomain.DailySummaryFilter) ([]attdomain.DailyAttendance, int64, error) {
	// An explicit date range always wins over the month period so the two
	// filters can be combined predictably in the UI.
	if strings.TrimSpace(f.Period) != "" && strings.TrimSpace(f.DateFrom) == "" && strings.TrimSpace(f.DateTo) == "" {
		first, last, err := PeriodRange(f.Period)
		if err != nil {
			return nil, 0, err
		}
		f.DateFrom, f.DateTo = first, last
	}
	return s.repo.ListDailySummaries(ctx, nil, f)
}

func (s *Service) ListAttendanceLogs(ctx context.Context, f repository.AttendanceLogFilter) ([]attdomain.AttendanceLog, int64, error) {
	return s.repo.ListAttendanceLogs(ctx, nil, f)
}

// EditDailyShift changes the shift of one daily summary, syncs the roster row and
// recalculates late / early-leave / status using the new shift boundaries.
// It refuses to operate on a locked payroll period and requires an audit reason.
func (s *Service) EditDailyShift(ctx context.Context, actor attdomain.Actor, dailyID string, req attdomain.EditDailyShiftRequest) (*attdomain.DailyAttendance, error) {
	if strings.TrimSpace(req.Reason) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "REASON_REQUIRED",
			"Alasan perubahan shift wajib diisi untuk kebutuhan audit.")
	}
	if req.ShiftID <= 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "SHIFT_REQUIRED", "Shift pengganti wajib dipilih")
	}

	var result *attdomain.DailyAttendance
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetDailyByID(ctx, tx, dailyID)
		if err != nil {
			return err
		}
		period := before.WorkDate[:7]
		locked, err := s.repo.IsPeriodLocked(ctx, tx, before.EmployeeID, period)
		if err != nil {
			return err
		}
		if locked {
			return attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
				fmt.Sprintf("Periode %s sudah dikunci untuk payroll. Buka kunci terlebih dahulu.", period))
		}

		shift, err := s.repo.GetShift(ctx, tx, req.ShiftID)
		if err != nil {
			return err
		}
		if !shift.IsActive {
			return attdomain.NewAppError(attdomain.ErrValidation, "SHIFT_INACTIVE", "Shift yang dipilih sudah tidak aktif")
		}

		late := 0
		early := 0
		if before.ClockInAt != nil {
			start, calcErr := shiftBoundary(before.WorkDate, shift.StartTime, shift.IsOvernight)
			if calcErr != nil {
				return calcErr
			}
			late = LateMinutes(start, shift.GraceMinutes, before.ClockInAt.In(Jakarta))
		}
		if before.ClockOutAt != nil {
			end, calcErr := shiftBoundary(before.WorkDate, shift.EndTime, shift.IsOvernight)
			if calcErr != nil {
				return calcErr
			}
			early = EarlyLeaveMinutes(end, before.ClockOutAt.In(Jakarta))
		}
		status := before.Status
		switch status {
		case "PRESENT", "LATE", "ABSENT":
			status = AttendanceStatus(before.ClockInAt != nil, late)
		}

		outletID := before.OutletID
		if outletID == nil {
			emp, empErr := s.repo.GetEmployeeSummary(ctx, tx, before.EmployeeID)
			if empErr != nil {
				return empErr
			}
			outletID = emp.OutletID
		}

		updated, err := s.repo.ApplyDailyRecalculation(ctx, tx, repository.RecalcDailyParams{
			DailyID:           dailyID,
			ShiftID:           &shift.ID,
			OutletID:          outletID,
			ClockInAt:         before.ClockInAt,
			ClockOutAt:        before.ClockOutAt,
			LateMinutes:       late,
			EarlyLeaveMinutes: early,
			TotalWorkMinutes:  before.TotalWorkMinutes,
			Status:            status,
		})
		if err != nil {
			return err
		}

		// Keep the roster source of truth aligned with the manual shift change.
		if outletID != nil {
			if err := s.repo.SyncScheduleShift(ctx, tx, before.EmployeeID, before.WorkDate, *outletID, shift.ID); err != nil {
				return err
			}
		}

		reason := req.Reason
		oldValues := map[string]any{
			"employee_name":       ptrString(before.EmployeeName),
			"work_date":           before.WorkDate,
			"shift_name":          ptrString(before.ShiftName),
			"late_minutes":        before.LateMinutes,
			"early_leave_minutes": before.EarlyLeaveMinutes,
			"status":              before.Status,
		}
		newValues := map[string]any{
			"employee_name":       ptrString(updated.EmployeeName),
			"work_date":           updated.WorkDate,
			"shift_name":          shift.Name,
			"late_minutes":        late,
			"early_leave_minutes": early,
			"status":              status,
		}
		if err := s.recordAudit(ctx, tx, actor, "DAILY_ATTENDANCE", dailyID, "SHIFT_CHANGED",
			&before.EmployeeID, outletID, &reason, oldValues, newValues); err != nil {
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

// VerifyDaily marks a daily summary as verified by the current approver.
func (s *Service) VerifyDaily(ctx context.Context, actor attdomain.Actor, dailyID, note string) (*attdomain.DailyAttendance, error) {
	if strings.TrimSpace(actor.EmployeeID) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrForbidden, "ACTOR_REQUIRED", "Identitas verifikator tidak dikenali")
	}
	var result *attdomain.DailyAttendance
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetDailyByID(ctx, tx, dailyID)
		if err != nil {
			return err
		}
		locked, err := s.repo.IsPeriodLocked(ctx, tx, before.EmployeeID, before.WorkDate[:7])
		if err != nil {
			return err
		}
		if locked {
			return attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
				"Periode absensi sudah dikunci untuk payroll sehingga tidak dapat diverifikasi ulang.")
		}
		updated, err := s.repo.SetDailyVerified(ctx, tx, dailyID, actor.EmployeeID)
		if err != nil {
			return err
		}
		oldValues := map[string]any{"is_verified": before.IsVerified}
		newValues := map[string]any{
			"employee_name": ptrString(updated.EmployeeName),
			"work_date":     updated.WorkDate,
			"is_verified":   true,
		}
		var reason *string
		if strings.TrimSpace(note) != "" {
			reason = &note
		}
		if err := s.recordAudit(ctx, tx, actor, "DAILY_ATTENDANCE", dailyID, "VERIFIED",
			&before.EmployeeID, before.OutletID, reason, oldValues, newValues); err != nil {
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

func ptrString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

var _ = time.Now
