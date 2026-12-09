package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type ScheduleService struct {
	repo *repository.ScheduleRepository
}

func NewScheduleService(repo *repository.ScheduleRepository) *ScheduleService {
	return &ScheduleService{repo: repo}
}

// ShiftsOverlap checks whether two shifts overlap in real wall-clock time,
// accurately handling overnight shifts spanning across midnight.
func ShiftsOverlap(
	dateA, startA, endA string, overnightA bool,
	dateB, startB, endB string, overnightB bool,
) (bool, error) {
	aStart, aEnd, err := buildShiftWindow(dateA, startA, endA, overnightA)
	if err != nil {
		return false, err
	}
	bStart, bEnd, err := buildShiftWindow(dateB, startB, endB, overnightB)
	if err != nil {
		return false, err
	}
	return aStart.Before(bEnd) && bStart.Before(aEnd), nil
}

func buildShiftWindow(dateStr, startStr, endStr string, isOvernight bool) (time.Time, time.Time, error) {
	sClock := normalizeTimeStr(startStr)
	eClock := normalizeTimeStr(endStr)

	startTime, err := time.Parse("2006-01-02 15:04:05", dateStr+" "+sClock)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parse start window %s %s: %w", dateStr, sClock, err)
	}
	endTime, err := time.Parse("2006-01-02 15:04:05", dateStr+" "+eClock)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("parse end window %s %s: %w", dateStr, eClock, err)
	}
	if isOvernight || !endTime.After(startTime) {
		endTime = endTime.Add(24 * time.Hour)
	}
	return startTime, endTime, nil
}

func normalizeTimeStr(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 5 {
		return trimmed + ":00"
	}
	return trimmed
}

func CheckScheduleOverlap(candidate domain.WorkSchedule, existing []domain.WorkSchedule) error {
	if candidate.ShiftStart == nil || candidate.ShiftEnd == nil {
		return nil
	}
	for _, ex := range existing {
		if ex.ID == candidate.ID || ex.ShiftStart == nil || ex.ShiftEnd == nil {
			continue
		}
		overlap, err := ShiftsOverlap(
			candidate.WorkDate, *candidate.ShiftStart, *candidate.ShiftEnd, candidate.IsOvernight,
			ex.WorkDate, *ex.ShiftStart, *ex.ShiftEnd, ex.IsOvernight,
		)
		if err != nil {
			return err
		}
		if overlap {
			outletLabel := fmt.Sprintf("Outlet #%d", ex.OutletID)
			if ex.OutletName != nil {
				outletLabel = *ex.OutletName
			}
			return domain.NewAppError(
				domain.ErrShiftOverlap,
				"SHIFT_OVERLAP",
				fmt.Sprintf("Jadwal bentrok dengan shift aktif di %s pada %s (%s - %s)", outletLabel, ex.WorkDate, *ex.ShiftStart, *ex.ShiftEnd),
			)
		}
	}
	return nil
}

func (s *ScheduleService) ListShifts(ctx context.Context) ([]domain.Shift, error) {
	return s.repo.ListShifts(ctx)
}

func (s *ScheduleService) CreateShift(ctx context.Context, req domain.UpsertShiftRequest) (*domain.Shift, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SHIFT", "Kode dan nama shift wajib diisi")
	}
	if strings.TrimSpace(req.StartTime) == "" || strings.TrimSpace(req.EndTime) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SHIFT_TIME", "start_time dan end_time wajib diisi")
	}
	return s.repo.CreateShift(ctx, req)
}

func (s *ScheduleService) ListShiftPatterns(ctx context.Context) ([]domain.ShiftPattern, error) {
	return s.repo.ListShiftPatterns(ctx)
}

func (s *ScheduleService) CreateShiftPattern(ctx context.Context, req domain.UpsertShiftPatternRequest) (*domain.ShiftPattern, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || req.PatternDays <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_PATTERN", "Kode, nama, dan pattern_days (> 0) wajib diisi")
	}
	return s.repo.CreateShiftPattern(ctx, req)
}

func (s *ScheduleService) ListWorkLocations(ctx context.Context, outletID *int) ([]domain.WorkLocation, error) {
	return s.repo.ListWorkLocations(ctx, outletID)
}

func (s *ScheduleService) CreateWorkLocation(ctx context.Context, req domain.UpsertWorkLocationRequest) (*domain.WorkLocation, error) {
	if req.OutletID <= 0 || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || req.RadiusMeters <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_WORK_LOC", "Outlet, kode, nama, dan radius_meters (> 0) wajib diisi")
	}
	return s.repo.CreateWorkLocation(ctx, req)
}

func (s *ScheduleService) ListHolidays(ctx context.Context, year *int) ([]domain.HolidayCalendar, error) {
	return s.repo.ListHolidays(ctx, year)
}

func (s *ScheduleService) CreateHoliday(ctx context.Context, req domain.CreateHolidayRequest) (*domain.HolidayCalendar, error) {
	if strings.TrimSpace(req.HolidayDate) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_HOLIDAY", "Tanggal dan nama hari libur wajib diisi")
	}
	return s.repo.CreateHoliday(ctx, req)
}

func (s *ScheduleService) ListWorkSchedules(ctx context.Context, outletID *int, employeeID *string, startDate, endDate *string) ([]domain.WorkSchedule, error) {
	return s.repo.ListWorkSchedules(ctx, outletID, employeeID, startDate, endDate)
}

func (s *ScheduleService) CreateWorkSchedule(ctx context.Context, req domain.CreateWorkScheduleRequest) (*domain.WorkSchedule, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.OutletID <= 0 || strings.TrimSpace(req.ShiftID) == "" || strings.TrimSpace(req.WorkDate) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SCHEDULE", "employee_id, outlet_id, shift_id, dan work_date wajib diisi")
	}
	if _, err := time.Parse("2006-01-02", req.WorkDate); err != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE", "Format work_date harus YYYY-MM-DD")
	}
	return s.repo.CreateWorkScheduleWithGuard(ctx, req, CheckScheduleOverlap)
}

func (s *ScheduleService) UpdateWorkScheduleStatus(ctx context.Context, id string, req domain.UpdateWorkScheduleStatusRequest) error {
	if strings.TrimSpace(req.Status) == "" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_STATUS", "status jadwal wajib diisi")
	}
	return s.repo.UpdateWorkScheduleStatus(ctx, id, req)
}

func (s *ScheduleService) ListShiftSwaps(ctx context.Context) ([]domain.ShiftSwap, error) {
	return s.repo.ListShiftSwaps(ctx)
}

func (s *ScheduleService) CreateShiftSwap(ctx context.Context, req domain.CreateShiftSwapRequest) (*domain.ShiftSwap, error) {
	if req.RequesterEmployeeID == "" || req.TargetEmployeeID == "" || req.ScheduleID == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SWAP", "Pengaju, target karyawan, dan schedule_id wajib diisi")
	}
	if req.RequesterEmployeeID == req.TargetEmployeeID {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_SWAP", "Tidak dapat menukar shift dengan diri sendiri")
	}
	return s.repo.CreateShiftSwap(ctx, req)
}

func (s *ScheduleService) DecideShiftSwap(ctx context.Context, swapID string, req domain.DecideShiftSwapRequest) error {
	if req.Decision != "APPROVED" && req.Decision != "REJECTED" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_DECISION", "Decision tukar shift harus APPROVED atau REJECTED")
	}
	return s.repo.DecideShiftSwap(ctx, swapID, req, CheckScheduleOverlap)
}
