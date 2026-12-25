package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

// Jakarta is the operational timezone for every attendance calculation.
var Jakarta = time.FixedZone("WIB", 7*60*60)

// Service contains the entire business logic of the attendance module. All time
// arithmetic, geofencing (Haversine), write-through recalculation and monthly
// aggregation run here — never inside PostgreSQL stored procedures/triggers.
type Service struct {
	repo       *repository.Repository
	docRevoker docrevoke.Revoker
}

func New(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) SetDocumentRevoker(r docrevoke.Revoker) { s.docRevoker = r }

func (s *Service) revokeSnapshot(ctx context.Context, tx pgx.Tx, docType, sourceRef, reason, actorID string) error {
	if s.docRevoker == nil {
		return nil
	}
	return s.docRevoker.RevokeSnapshot(ctx, tx, docType, sourceRef, reason, actorID)
}

func (s *Service) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.repo.DB().Begin(ctx)
	if err != nil {
		return fmt.Errorf("gagal membuka transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("gagal commit transaksi: %w", err)
	}
	return nil
}

func actorEmployeeID(a attdomain.Actor) *string {
	if strings.TrimSpace(a.EmployeeID) == "" {
		return nil
	}
	return &a.EmployeeID
}

func actorUserID(a attdomain.Actor) *string {
	if strings.TrimSpace(a.UserID) == "" {
		return nil
	}
	return &a.UserID
}

// -----------------------------------------------------------------------------
// Haversine geofencing
// -----------------------------------------------------------------------------

const earthRadiusMeters = 6371000.0

// HaversineMeters returns the great-circle distance between two coordinates.
func HaversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusMeters * c
}

// WithinGeofence marks a coordinate pair as inside the configured radius.
func WithinGeofence(distanceMeters float64, radiusMeters int) bool {
	if radiusMeters <= 0 {
		return false
	}
	return distanceMeters <= float64(radiusMeters)
}

// -----------------------------------------------------------------------------
// Time arithmetic & write-through calculation
// -----------------------------------------------------------------------------

func parseWorkDate(workDate string) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", workDate, Jakarta)
	if err != nil {
		return time.Time{}, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_DATE",
			"Format tanggal harus YYYY-MM-DD")
	}
	return d, nil
}

// shiftBoundary merges a work date with a HH:MM[:SS] shift time in WIB.
func shiftBoundary(workDate, clock string, overnight bool) (time.Time, error) {
	base, err := parseWorkDate(workDate)
	if err != nil {
		return time.Time{}, err
	}
	layout := "15:04:05"
	if len(clock) == 5 {
		layout = "15:04"
	}
	t, err := time.Parse(layout, clock)
	if err != nil {
		return time.Time{}, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_SHIFT_TIME",
			"Format jam shift tidak valid")
	}
	result := time.Date(base.Year(), base.Month(), base.Day(), t.Hour(), t.Minute(), t.Second(), 0, Jakarta)
	if overnight && result.Before(base.Add(12*time.Hour)) {
		result = result.Add(24 * time.Hour)
	}
	return result, nil
}

// LateMinutes compares clock-in against shift start + grace and returns the
// number of late minutes from the shift start (0 when still within grace).
func LateMinutes(shiftStart time.Time, graceMinutes int, clockIn time.Time) int {
	if clockIn.Before(shiftStart.Add(time.Duration(graceMinutes) * time.Minute)) {
		return 0
	}
	diff := clockIn.Sub(shiftStart)
	if diff <= 0 {
		return 0
	}
	return int(math.Ceil(diff.Minutes()))
}

// EarlyLeaveMinutes compares clock-out against the shift end.
func EarlyLeaveMinutes(shiftEnd time.Time, clockOut time.Time) int {
	if !clockOut.Before(shiftEnd) {
		return 0
	}
	return int(math.Ceil(shiftEnd.Sub(clockOut).Minutes()))
}

// LateMinutesWithPermit splits raw lateness from shift start into unexcused late_minutes
// and excused_late_minutes based on an approved LATE_ARRIVAL permit boundary.
func LateMinutesWithPermit(shiftStart time.Time, graceMinutes int, clockIn time.Time, permittedTime *time.Time) (unexcused int, excused int) {
	rawLate := LateMinutes(shiftStart, graceMinutes, clockIn)
	if rawLate == 0 {
		return 0, 0
	}
	if permittedTime == nil || !permittedTime.After(shiftStart) {
		return rawLate, 0
	}
	if !clockIn.After(*permittedTime) {
		return 0, rawLate
	}
	excused = int(math.Ceil(permittedTime.Sub(shiftStart).Minutes()))
	unexcused = int(math.Ceil(clockIn.Sub(*permittedTime).Minutes()))
	return unexcused, excused
}

// EarlyLeaveMinutesWithPermit splits early departure before shift end into unexcused
// early_leave_minutes and excused_early_leave_minutes based on an approved EARLY_LEAVE permit.
func EarlyLeaveMinutesWithPermit(shiftEnd time.Time, clockOut time.Time, permittedTime *time.Time) (unexcused int, excused int) {
	rawEarly := EarlyLeaveMinutes(shiftEnd, clockOut)
	if rawEarly == 0 {
		return 0, 0
	}
	if permittedTime == nil || !permittedTime.Before(shiftEnd) {
		return rawEarly, 0
	}
	if !clockOut.Before(*permittedTime) {
		return 0, rawEarly
	}
	excused = int(math.Ceil(shiftEnd.Sub(*permittedTime).Minutes()))
	unexcused = int(math.Ceil(permittedTime.Sub(clockOut).Minutes()))
	return unexcused, excused
}

// AuthorizedPermitMinutes computes the nominal authorized window in minutes relative
// to the assigned shift boundary (shiftStart..permitted_time or permitted_time..shiftEnd).
func AuthorizedPermitMinutes(workDate, permitType, permittedTime string, shift *attdomain.Shift) (int, error) {
	if shift == nil {
		return 0, nil
	}
	permBound, err := shiftBoundary(workDate, permittedTime, shift.IsOvernight)
	if err != nil {
		return 0, err
	}
	switch permitType {
	case "LATE_ARRIVAL":
		start, err := shiftBoundary(workDate, shift.StartTime, shift.IsOvernight)
		if err != nil {
			return 0, err
		}
		if permBound.After(start) {
			return int(math.Ceil(permBound.Sub(start).Minutes())), nil
		}
	case "EARLY_LEAVE":
		end, err := shiftBoundary(workDate, shift.EndTime, shift.IsOvernight)
		if err != nil {
			return 0, err
		}
		if end.After(permBound) {
			return int(math.Ceil(end.Sub(permBound).Minutes())), nil
		}
	}
	return 0, nil
}

// TotalWorkMinutes counts the elapsed minutes between clock-in and clock-out.
func TotalWorkMinutes(clockIn, clockOut time.Time) int {
	if clockOut.Before(clockIn) {
		return 0
	}
	return int(clockOut.Sub(clockIn).Minutes())
}

// AttendanceStatus derives the daily status from the recorded clock-in time.
func AttendanceStatus(clockedIn bool, lateMinutes int) string {
	if !clockedIn {
		return "ABSENT"
	}
	if lateMinutes > 0 {
		return "LATE"
	}
	return "PRESENT"
}

// PeriodRange returns the first and last day of a YYYY-MM period.
func PeriodRange(period string) (string, string, error) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", "", attdomain.NewAppError(attdomain.ErrValidation, "INVALID_PERIOD",
			"Format periode harus YYYY-MM")
	}
	first := t.Format("2006-01-02")
	last := t.AddDate(0, 1, -1).Format("2006-01-02")
	return first, last, nil
}

func todayWIB() string { return time.Now().In(Jakarta).Format("2006-01-02") }

func isNotFound(err error) bool { return errors.Is(err, attdomain.ErrNotFound) }

func strOrNil(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

// Ping verifies the pool is reachable (used by tests / readiness checks).
func (s *Service) Ping(ctx context.Context) error {
	if s.repo.DB() == nil {
		return errors.New("database pool tidak tersedia")
	}
	return s.repo.DB().Ping(ctx)
}

var _ = pgxpool.Pool{}
