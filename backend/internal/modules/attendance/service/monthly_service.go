package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

// MonthlyAggregate is the Go-side roll-up result of one employee's daily rows.
type MonthlyAggregate struct {
	WorkDays         int
	LateMinutes      int
	LeaveDays        float64
	OvertimeMinutes  int
	AbsentDays       float64
	OfficialDutyDays float64
}

// AggregateMonthlyRows is the pure calculation used by GenerateMonthly and by
// the integration tests. No aggregation happens inside PostgreSQL.
func AggregateMonthlyRows(rows []attdomain.DailyAttendance) MonthlyAggregate {
	var agg MonthlyAggregate
	for _, row := range rows {
		switch row.Status {
		case "PRESENT", "LATE":
			agg.WorkDays++
		case "ON_LEAVE":
			agg.LeaveDays += 1
		case "ABSENT":
			agg.AbsentDays += 1
		case "OFFICIAL_DUTY":
			agg.OfficialDutyDays += 1
		}
		agg.LateMinutes += row.LateMinutes
		agg.OvertimeMinutes += row.OvertimeMinutes
	}
	return agg
}

func (s *Service) ListMonthlySummaries(ctx context.Context, f attdomain.MonthlyFilter) ([]attdomain.MonthlyAttendanceSummary, int64, error) {
	if strings.TrimSpace(f.Period) == "" {
		return nil, 0, attdomain.NewAppError(attdomain.ErrValidation, "PERIOD_REQUIRED", "Periode bulan wajib dipilih")
	}
	return s.repo.ListMonthlySummaries(ctx, nil, f)
}

func (s *Service) GenerateMonthlySummaries(ctx context.Context, actor attdomain.Actor, req attdomain.GenerateMonthlyRequest) (int, error) {
	if _, _, err := PeriodRange(req.Period); err != nil {
		return 0, err
	}
	employeeIDs, err := s.repo.ListEmployeeIDsWithDaily(ctx, nil, req.Period, req.OutletID)
	if err != nil {
		return 0, err
	}
	if len(employeeIDs) == 0 {
		return 0, nil
	}
	rows, err := s.repo.ListDailyForPeriod(ctx, nil, req.Period, req.OutletID, employeeIDs)
	if err != nil {
		return 0, err
	}
	grouped := map[string][]attdomain.DailyAttendance{}
	for _, row := range rows {
		grouped[row.EmployeeID] = append(grouped[row.EmployeeID], row)
	}

	processed := 0
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		for employeeID, list := range grouped {
			if len(list) == 0 {
				continue
			}
			locked, err := s.repo.IsPeriodLocked(ctx, tx, employeeID, req.Period)
			if err != nil {
				return err
			}
			if locked {
				continue
			}
			agg := AggregateMonthlyRows(list)
			if err := s.repo.UpsertMonthlySummary(ctx, tx, repository.UpsertMonthlyParams{
				EmployeeID:            employeeID,
				Period:                req.Period,
				TotalWorkDays:         agg.WorkDays,
				TotalLateMinutes:      agg.LateMinutes,
				TotalLeaveDays:        agg.LeaveDays,
				TotalOvertimeMinutes:  agg.OvertimeMinutes,
				TotalAbsentDays:       agg.AbsentDays,
				TotalOfficialDutyDays: agg.OfficialDutyDays,
			}); err != nil {
				return err
			}
			summary, err := s.repo.GetMonthlySummary(ctx, tx, employeeID, req.Period)
			if err != nil {
				return err
			}
			if summary == nil {
				continue
			}
			newValues := map[string]any{
				"employee_name":      ptrString(summary.EmployeeName),
				"period":             summary.Period,
				"total_work_days":    summary.TotalWorkDays,
				"total_late_minutes": summary.TotalLateMinutes,
				"total_leave_days":   summary.TotalLeaveDays,
				"total_absent_days":  summary.TotalAbsentDays,
			}
			if err := s.recordAudit(ctx, tx, actor, "MONTHLY_SUMMARY", summary.ID, "UPDATED",
				&employeeID, summary.OutletID, nil, nil, newValues); err != nil {
				return err
			}
			processed++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return processed, nil
}

// SetMonthlyLock locks or unlocks every summary of a period (per outlet / all).
func (s *Service) SetMonthlyLock(ctx context.Context, actor attdomain.Actor, req attdomain.LockMonthlyRequest) (int64, error) {
	if _, _, err := PeriodRange(req.Period); err != nil {
		return 0, err
	}
	if strings.TrimSpace(req.Reason) == "" {
		return 0, attdomain.NewAppError(attdomain.ErrValidation, "REASON_REQUIRED",
			"Alasan penguncian / pembukaan periode wajib diisi untuk kebutuhan audit.")
	}
	action := "LOCKED"
	if !req.Lock {
		action = "UNLOCKED"
	}
	var affected int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		count, err := s.repo.LockMonthlyPeriod(ctx, tx, req.Period, req.OutletID, req.Lock, actor.EmployeeID)
		if err != nil {
			return err
		}
		if count == 0 {
			return attdomain.NewAppError(attdomain.ErrNotFound, "NO_SUMMARY",
				fmt.Sprintf("Belum ada rekap bulanan pada periode %s. Jalankan proses generate terlebih dahulu.", req.Period))
		}
		reason := strings.TrimSpace(req.Reason)
		newValues := map[string]any{
			"period":     req.Period,
			"is_locked":  req.Lock,
			"total_rows": count,
			"reason":     reason,
		}
		// One audit row per period action, anchored on a deterministic UUID.
		entityID := masterEntityUUID("monthly_period", 0)
		if err := s.recordAudit(ctx, tx, actor, "MONTHLY_SUMMARY", entityID, action,
			actorEmployeeID(actor), req.OutletID, &reason, nil, newValues); err != nil {
			return err
		}
		affected = count
		return nil
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (s *Service) ListAuditLogs(ctx context.Context, f attdomain.AuditFilter) ([]attdomain.AttendanceAuditLog, int64, error) {
	return s.repo.ListAuditLogs(ctx, nil, f)
}
