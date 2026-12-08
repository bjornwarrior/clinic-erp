package service

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

type GenerateResult struct {
	Period           string `json:"period"`
	Employees        int    `json:"employees"`
	Created          int    `json:"created"`
	SkippedHoliday   int    `json:"skipped_holiday"`
	SkippedNoConfig  int    `json:"skipped_no_config"`
	SkippedInactive  int    `json:"skipped_no_shift"`
}

func (s *Service) ListWorkSchedules(ctx context.Context, f repository.WorkScheduleFilter) ([]attdomain.WorkSchedule, int64, error) {
	return s.repo.ListWorkSchedules(ctx, nil, f)
}

func (s *Service) CreateWorkSchedule(ctx context.Context, actor attdomain.Actor, req attdomain.CreateWorkScheduleRequest) (*attdomain.WorkSchedule, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || req.ShiftID <= 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_SCHEDULE", "Karyawan, cabang, dan shift wajib dipilih")
	}
	if _, err := parseWorkDate(req.WorkDate); err != nil {
		return nil, err
	}
	source := strings.ToUpper(strings.TrimSpace(req.Source))
	if source == "" {
		source = "MANUAL"
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status == "" {
		status = "SCHEDULED"
	}
	var created *attdomain.WorkSchedule
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateWorkSchedule(ctx, tx, req, source, status)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "WORK_SCHEDULE", row.ID, "CREATED", &row.EmployeeID, &row.OutletID, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateWorkSchedule(ctx context.Context, actor attdomain.Actor, id string, req attdomain.UpdateWorkScheduleRequest) (*attdomain.WorkSchedule, error) {
	var updated *attdomain.WorkSchedule
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetWorkSchedule(ctx, tx, id)
		if err != nil {
			return err
		}
		row, err := s.repo.UpdateWorkSchedule(ctx, tx, id, req, before)
		if err != nil {
			return err
		}
		reason := strOrNil(req.Reason)
		if err := s.recordAudit(ctx, tx, actor, "WORK_SCHEDULE", row.ID, "UPDATED", &row.EmployeeID, &row.OutletID, reason, before, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

// GenerateSchedules reads hr.employee_schedule_configs weekly work days, maps them
// to attendance.work_schedules for the requested period, and skips holidays.
func (s *Service) GenerateSchedules(ctx context.Context, actor attdomain.Actor, req attdomain.GenerateScheduleRequest) (*GenerateResult, error) {
	first, last, err := PeriodRange(req.Period)
	if err != nil {
		return nil, err
	}
	employees, err := s.repo.ListRosterEmployees(ctx, nil, req.OutletID, req.EmployeeIDs)
	if err != nil {
		return nil, err
	}
	shifts, err := s.repo.ListShifts(ctx, nil, true, "")
	if err != nil {
		return nil, err
	}
	if len(shifts) == 0 {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "NO_ACTIVE_SHIFT", "Belum ada master shift aktif untuk roster")
	}
	holidays, err := s.repo.HolidaySet(ctx, nil, first, last)
	if err != nil {
		return nil, err
	}

	result := &GenerateResult{Period: req.Period}

	err = s.withTx(ctx, func(tx pgx.Tx) error {
		for _, emp := range employees {
			result.Employees++
			if len(emp.WorkDays) == 0 {
				result.SkippedNoConfig++
				continue
			}
			shift := pickShiftForEmployee(shifts, emp, req.ShiftID)
			if shift == nil {
				result.SkippedInactive++
				continue
			}
			start, _ := time.ParseInLocation("2006-01-02", first, Jakarta)
			end, _ := time.ParseInLocation("2006-01-02", last, Jakarta)
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				if !containsWeekday(emp.WorkDays, int(d.Weekday())) {
					continue
				}
				dateStr := d.Format("2006-01-02")
				if _, isHoliday := holidays[dateStr]; isHoliday {
					result.SkippedHoliday++
					continue
				}
				if req.Overwrite {
					if err := s.repo.RemoveOtherSchedules(ctx, tx, emp.EmployeeID, dateStr, shift.ID); err != nil {
						return err
					}
				}
				row, err := s.repo.CreateWorkSchedule(ctx, tx, attdomain.CreateWorkScheduleRequest{
					EmployeeID: emp.EmployeeID,
					OutletID:   emp.OutletID,
					ShiftID:    shift.ID,
					WorkDate:   dateStr,
				}, "ROSTER", "SCHEDULED")
				if err != nil {
					return err
				}
				if err := s.recordAudit(ctx, tx, actor, "WORK_SCHEDULE", row.ID, "CREATED", &row.EmployeeID, &row.OutletID, nil, nil, row); err != nil {
					return err
				}
				result.Created++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func containsWeekday(days []int16, target int) bool {
	for _, d := range days {
		if int(d) == target {
			return true
		}
	}
	return false
}

// pickShiftForEmployee prefers an explicit shift, then the employee's configured
// default start time, then the first active shift.
func pickShiftForEmployee(shifts []attdomain.Shift, emp repository.RosterEmployee, explicit *int) *attdomain.Shift {
	if explicit != nil {
		for i := range shifts {
			if shifts[i].ID == *explicit {
				return &shifts[i]
			}
		}
		return nil
	}
	if emp.DefaultStartTime != nil {
		want := normalizeClock(*emp.DefaultStartTime)
		for i := range shifts {
			if normalizeClock(shifts[i].StartTime) == want {
				return &shifts[i]
			}
		}
	}
	return &shifts[0]
}

func normalizeClock(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 5 {
		return v[:5]
	}
	return v
}
