package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type AttendanceService struct {
	repo *repository.AttendanceRepository
}

func NewAttendanceService(repo *repository.AttendanceRepository) *AttendanceService {
	return &AttendanceService{repo: repo}
}

// HaversineMeters calculates the great-circle distance in meters between two WGS84 coordinates.
func HaversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusMeters = 6371000.0
	rad := func(deg float64) float64 { return deg * math.Pi / 180.0 }
	dLat := rad(lat2 - lat1)
	dLon := rad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusMeters * c
}

func (s *AttendanceService) Clock(ctx context.Context, req domain.ClockAttendanceRequest) (*domain.AttendanceLog, *domain.DailyAttendance, error) {
	if strings.TrimSpace(req.EmployeeID) == "" {
		return nil, nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMPLOYEE", "employee_id wajib diisi")
	}
	if req.LogType != "CLOCK_IN" && req.LogType != "CLOCK_OUT" {
		return nil, nil, domain.NewAppError(domain.ErrValidation, "INVALID_LOG_TYPE", "log_type harus CLOCK_IN atau CLOCK_OUT")
	}

	loggedAt := time.Now().UTC()
	if req.LoggedAt != nil && strings.TrimSpace(*req.LoggedAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.LoggedAt))
		if err != nil {
			return nil, nil, domain.NewAppError(domain.ErrValidation, "INVALID_TIMESTAMP", "Format logged_at harus RFC3339")
		}
		loggedAt = parsed
	}

	workDate := loggedAt.Format("2006-01-02")
	onDuty, _, err := s.repo.HasApprovedOfficialDuty(ctx, req.EmployeeID, workDate)
	if err != nil {
		return nil, nil, err
	}

	var withinGeofence *bool
	var resolvedLocationID *string

	loc, err := s.repo.GetActiveWorkLocation(ctx, req.WorkLocationID, req.OutletID)
	if err != nil {
		return nil, nil, err
	}
	if loc != nil {
		resolvedLocationID = &loc.ID
		if onDuty {
			t := true
			withinGeofence = &t
		} else if loc.Latitude != nil && loc.Longitude != nil && req.Latitude != nil && req.Longitude != nil {
			dist := HaversineMeters(*req.Latitude, *req.Longitude, *loc.Latitude, *loc.Longitude)
			ok := dist <= float64(loc.RadiusMeters)
			withinGeofence = &ok
			if !ok {
				return nil, nil, domain.NewAppError(
					domain.ErrOutsideGeofence,
					"OUTSIDE_GEOFENCE",
					fmt.Sprintf("Lokasi Anda berjarak %.0f meter dari %s (maksimum %d meter)", dist, loc.Name, loc.RadiusMeters),
				)
			}
		}
	}

	return s.repo.RecordClockEvent(ctx, req, loggedAt, withinGeofence, resolvedLocationID)
}

func (s *AttendanceService) ListDailyAttendances(ctx context.Context, employeeID *string, startDate, endDate *string) ([]domain.DailyAttendance, error) {
	return s.repo.ListDailyAttendances(ctx, employeeID, startDate, endDate)
}

func (s *AttendanceService) ListCorrections(ctx context.Context, employeeID *string) ([]domain.AttendanceCorrection, error) {
	return s.repo.ListCorrections(ctx, employeeID)
}

func (s *AttendanceService) CreateCorrection(ctx context.Context, req domain.CreateCorrectionRequest) (*domain.AttendanceCorrection, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || strings.TrimSpace(req.Reason) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_CORRECTION", "employee_id dan alasan koreksi wajib diisi")
	}
	return s.repo.CreateCorrection(ctx, req)
}

func (s *AttendanceService) DecideCorrection(ctx context.Context, correctionID string, req domain.DecideCorrectionRequest) error {
	if req.Decision != "APPROVED" && req.Decision != "REJECTED" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_DECISION", "Decision koreksi harus APPROVED atau REJECTED")
	}
	return s.repo.DecideCorrection(ctx, correctionID, req)
}

func (s *AttendanceService) ListOfficialDuties(ctx context.Context, employeeID *string) ([]domain.OfficialDuty, error) {
	return s.repo.ListOfficialDuties(ctx, employeeID)
}

func (s *AttendanceService) CreateOfficialDuty(ctx context.Context, req domain.CreateOfficialDutyRequest) (*domain.OfficialDuty, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || strings.TrimSpace(req.StartDate) == "" || strings.TrimSpace(req.EndDate) == "" || strings.TrimSpace(req.Reason) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DUTY", "Karyawan, rentang tanggal, dan alasan dinas luar wajib diisi")
	}
	if req.EndDate < req.StartDate {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE_RANGE", "end_date tidak boleh lebih awal dari start_date")
	}
	dutyNo := fmt.Sprintf("DUTY-%s-%04d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	return s.repo.CreateOfficialDuty(ctx, dutyNo, req)
}

func (s *AttendanceService) DecideOfficialDuty(ctx context.Context, dutyID string, req domain.DecideOfficialDutyRequest) error {
	return s.repo.DecideOfficialDuty(ctx, dutyID, req)
}

func (s *AttendanceService) ListMonthlySummaries(ctx context.Context, period string, outletID *int) ([]domain.MonthlyAttendanceSummary, error) {
	return s.repo.ListMonthlySummaries(ctx, period, outletID)
}

func (s *AttendanceService) GenerateMonthlySummaries(ctx context.Context, req domain.GenerateMonthlySummaryRequest) ([]domain.MonthlyAttendanceSummary, error) {
	monthStart, err := time.Parse("2006-01", strings.TrimSpace(req.Period))
	if err != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_PERIOD", "Format period harus YYYY-MM (misal 2026-12)")
	}
	startDate := monthStart.Format("2006-01-02")
	endDate := monthStart.AddDate(0, 1, -1).Format("2006-01-02")
	return s.repo.GenerateMonthlySummaries(ctx, strings.TrimSpace(req.Period), startDate, endDate, req.OutletID)
}

func (s *AttendanceService) SetMonthlySummaryLock(ctx context.Context, req domain.LockMonthlySummaryRequest) (int64, error) {
	if _, err := time.Parse("2006-01", strings.TrimSpace(req.Period)); err != nil {
		return 0, domain.NewAppError(domain.ErrValidation, "INVALID_PERIOD", "Format period harus YYYY-MM")
	}
	return s.repo.SetMonthlySummaryLock(ctx, req)
}

func (s *AttendanceService) ListAuditLogs(ctx context.Context) ([]domain.AttendanceAuditLog, error) {
	return s.repo.ListAuditLogs(ctx)
}
