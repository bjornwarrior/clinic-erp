package service

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

// resolveSelf maps the authenticated IAM user to an active HR employee.
func (s *Service) resolveSelf(ctx context.Context, actor attdomain.Actor) (*attdomain.EmployeeSummary, error) {
	emp, err := s.repo.ResolveEmployeeByUserID(ctx, nil, actor.UserID)
	if err != nil {
		return nil, err
	}
	switch emp.EmploymentStatus {
	case "RESIGNED", "TERMINATED", "RETIRED":
		return nil, attdomain.NewAppError(attdomain.ErrEmployeeInactive, "EMPLOYEE_INACTIVE",
			"Status karyawan Anda tidak aktif. Hubungi HR Administrator.")
	}
	return emp, nil
}

// ResolveActor completes an Actor with the employee + active outlet of the JWT user.
func (s *Service) ResolveActor(ctx context.Context, actor attdomain.Actor) (attdomain.Actor, error) {
	emp, err := s.repo.ResolveEmployeeByUserID(ctx, nil, actor.UserID)
	if err != nil {
		return actor, err
	}
	actor.EmployeeID = emp.ID
	if actor.OutletID == nil {
		actor.OutletID = emp.OutletID
	}
	return actor, nil
}

func (s *Service) ClockToday(ctx context.Context, actor attdomain.Actor) (*attdomain.ClockToday, error) {
	emp, err := s.resolveSelf(ctx, actor)
	if err != nil {
		return nil, err
	}
	workDate := todayWIB()
	today := &attdomain.ClockToday{
		Employee:   *emp,
		WorkDate:   workDate,
		ServerTime: time.Now().In(Jakarta),
	}
	sched, err := s.repo.FindScheduleByEmployeeDate(ctx, nil, emp.ID, workDate)
	if err != nil {
		return nil, err
	}
	today.Schedule = sched
	if sched != nil {
		shift, err := s.repo.GetShift(ctx, nil, sched.ShiftID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
		today.Shift = shift
	}

	daily, err := s.repo.GetDailyByEmployeeDate(ctx, nil, emp.ID, workDate)
	if err != nil {
		return nil, err
	}
	today.Daily = daily
	if daily != nil && daily.ShiftID != nil && today.Shift == nil {
		shift, err := s.repo.GetShift(ctx, nil, *daily.ShiftID)
		if err == nil {
			today.Shift = shift
		}
	}

	outletID := emp.OutletID
	if sched != nil {
		outletID = &sched.OutletID
	}
	locations, err := s.repo.ListWorkLocations(ctx, nil, outletID, true)
	if err != nil {
		return nil, err
	}
	if len(locations) > 0 {
		today.WorkLocation = &locations[0]
	}
	today.CanClockIn = daily == nil || daily.ClockInAt == nil
	today.CanClockOut = daily != nil && daily.ClockInAt != nil && daily.ClockOutAt == nil
	return today, nil
}

// ClockIn persists the raw log and write-through daily summary in one transaction.
func (s *Service) ClockIn(ctx context.Context, actor attdomain.Actor, req attdomain.ClockRequest) (*attdomain.DailyAttendance, error) {
	emp, err := s.resolveSelf(ctx, actor)
	if err != nil {
		return nil, err
	}
	workDate := todayWIB()
	now := time.Now().In(Jakarta)
	if req.LoggedAt != nil && strings.TrimSpace(*req.LoggedAt) != "" {
		parsed, parseErr := time.Parse(time.RFC3339, *req.LoggedAt)
		if parseErr != nil {
			return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_LOGGED_AT", "Format waktu presensi tidak valid")
		}
		now = parsed.In(Jakarta)
		workDate = now.Format("2006-01-02")
	}
	if req.Latitude == nil || req.Longitude == nil {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "GPS_REQUIRED",
			"Koordinat GPS wajib tersedia. Aktifkan izin lokasi pada perangkat Anda.")
	}
	if req.PhotoURL == nil || strings.TrimSpace(*req.PhotoURL) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "PHOTO_REQUIRED",
			"Foto bukti presensi wajib diunggah.")
	}

	existing, err := s.repo.GetDailyByEmployeeDate(ctx, nil, emp.ID, workDate)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ClockInAt != nil {
		return nil, attdomain.NewAppError(attdomain.ErrAlreadyClocked, "ALREADY_CLOCKED_IN",
			"Anda sudah melakukan clock-in hari ini.")
	}

	outletID := req.OutletID
	if outletID == nil {
		outletID = emp.OutletID
	}
	location, distance, err := s.resolveLocation(ctx, req.WorkLocationID, outletID, *req.Latitude, *req.Longitude)
	if err != nil {
		return nil, err
	}
	within := false
	if location != nil && distance != nil {
		within = WithinGeofence(*distance, location.RadiusMeters)
	}

	var sched *attdomain.WorkSchedule
	if existing != nil && existing.ScheduleID != nil {
		sched, _ = s.repo.GetWorkSchedule(ctx, nil, *existing.ScheduleID)
	}
	if sched == nil {
		sched, err = s.repo.FindScheduleByEmployeeDate(ctx, nil, emp.ID, workDate)
		if err != nil {
			return nil, err
		}
	}

	var shift *attdomain.Shift
	if sched != nil {
		shift, err = s.repo.GetShift(ctx, nil, sched.ShiftID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
	}

	var result *attdomain.DailyAttendance
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		lateMinutes, excusedLateMinutes, _, _, latePermitID, _, err := s.computeDailyMetricsWithPermits(
			ctx, tx, emp.ID, workDate, shift, &now, nil,
		)
		if err != nil {
			return err
		}
		status := AttendanceStatus(true, lateMinutes)

		logID, err := s.repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
			EmployeeID:       emp.ID,
			OutletID:         outletID,
			WorkLocationID:   locationID(location),
			LogType:          "CLOCK_IN",
			LoggedAt:         now,
			Latitude:         req.Latitude,
			Longitude:        req.Longitude,
			DistanceMeters:   distance,
			PhotoURL:         req.PhotoURL,
			IsWithinGeofence: &within,
		})
		if err != nil {
			return err
		}
		var scheduleID *string
		var shiftID *int
		if sched != nil {
			scheduleID = &sched.ID
			shiftID = &sched.ShiftID
		}
		daily, err := s.repo.UpsertClockIn(ctx, tx, repository.UpsertClockInParams{
			EmployeeID:         emp.ID,
			WorkDate:           workDate,
			ScheduleID:         scheduleID,
			ShiftID:            shiftID,
			OutletID:           outletID,
			WorkLocationID:     locationID(location),
			ClockInAt:          now,
			ClockInLogID:       logID,
			LateMinutes:        lateMinutes,
			ExcusedLateMinutes: excusedLateMinutes,
			LatePermitID:       latePermitID,
			Status:             status,
		})
		if err != nil {
			return err
		}
		newValues := map[string]any{
			"employee_name":        emp.FullName,
			"work_date":            workDate,
			"clock_in_at":          now.Format(time.RFC3339),
			"late_minutes":         lateMinutes,
			"excused_late_minutes": excusedLateMinutes,
			"status":               status,
			"is_within_geofence":   within,
		}
		if location != nil {
			newValues["work_location_name"] = location.Name
		}
		if shift != nil {
			newValues["shift_name"] = shift.Name
		}
		if err := s.recordAudit(ctx, tx, actor, "DAILY_ATTENDANCE", daily.ID, "CREATED", &emp.ID, outletID, nil, nil, newValues); err != nil {
			return err
		}
		result = daily
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ClockOut completes the daily summary with duration and early-leave calculations.
func (s *Service) ClockOut(ctx context.Context, actor attdomain.Actor, req attdomain.ClockRequest) (*attdomain.DailyAttendance, error) {
	emp, err := s.resolveSelf(ctx, actor)
	if err != nil {
		return nil, err
	}
	workDate := todayWIB()
	now := time.Now().In(Jakarta)
	if req.LoggedAt != nil && strings.TrimSpace(*req.LoggedAt) != "" {
		parsed, parseErr := time.Parse(time.RFC3339, *req.LoggedAt)
		if parseErr != nil {
			return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_LOGGED_AT", "Format waktu presensi tidak valid")
		}
		now = parsed.In(Jakarta)
		workDate = now.Format("2006-01-02")
	}
	if req.Latitude == nil || req.Longitude == nil {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "GPS_REQUIRED",
			"Koordinat GPS wajib tersedia. Aktifkan izin lokasi pada perangkat Anda.")
	}
	if req.PhotoURL == nil || strings.TrimSpace(*req.PhotoURL) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "PHOTO_REQUIRED",
			"Foto bukti presensi wajib diunggah.")
	}

	daily, err := s.repo.GetDailyByEmployeeDate(ctx, nil, emp.ID, workDate)
	if err != nil {
		return nil, err
	}
	if daily == nil || daily.ClockInAt == nil {
		return nil, attdomain.NewAppError(attdomain.ErrNotClockedIn, "NOT_CLOCKED_IN",
			"Belum ada clock-in hari ini. Lakukan clock-in terlebih dahulu.")
	}
	if daily.ClockOutAt != nil {
		return nil, attdomain.NewAppError(attdomain.ErrAlreadyClocked, "ALREADY_CLOCKED_OUT",
			"Anda sudah melakukan clock-out hari ini.")
	}

	var shift *attdomain.Shift
	if daily.ShiftID != nil {
		shift, err = s.repo.GetShift(ctx, nil, *daily.ShiftID)
		if err != nil && !isNotFound(err) {
			return nil, err
		}
	}
	totalMinutes := TotalWorkMinutes(*daily.ClockInAt, now)
	status := daily.Status
	if status != "LATE" {
		status = AttendanceStatus(true, 0)
	}

	outletID := req.OutletID
	if outletID == nil {
		outletID = emp.OutletID
	}
	location, distance, err := s.resolveLocation(ctx, req.WorkLocationID, outletID, *req.Latitude, *req.Longitude)
	if err != nil {
		return nil, err
	}
	within := false
	if location != nil && distance != nil {
		within = WithinGeofence(*distance, location.RadiusMeters)
	}

	var result *attdomain.DailyAttendance
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		_, _, earlyLeave, excusedEarlyLeave, _, earlyLeavePermitID, err := s.computeDailyMetricsWithPermits(
			ctx, tx, emp.ID, workDate, shift, nil, &now,
		)
		if err != nil {
			return err
		}

		logID, err := s.repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
			EmployeeID:       emp.ID,
			OutletID:         outletID,
			WorkLocationID:   locationID(location),
			LogType:          "CLOCK_OUT",
			LoggedAt:         now,
			Latitude:         req.Latitude,
			Longitude:        req.Longitude,
			DistanceMeters:   distance,
			PhotoURL:         req.PhotoURL,
			IsWithinGeofence: &within,
		})
		if err != nil {
			return err
		}
		updated, err := s.repo.UpdateClockOut(ctx, tx, repository.UpdateClockOutParams{
			DailyID:                  daily.ID,
			ClockOutAt:               now,
			ClockOutLogID:            logID,
			TotalWorkMinutes:         totalMinutes,
			EarlyLeaveMinutes:        earlyLeave,
			ExcusedEarlyLeaveMinutes: excusedEarlyLeave,
			EarlyLeavePermitID:       earlyLeavePermitID,
			Status:                   status,
		})
		if err != nil {
			return err
		}
		oldValues := map[string]any{
			"clock_out_at":                nil,
			"total_work_minutes":          nil,
			"early_leave_minutes":         0,
			"excused_early_leave_minutes": 0,
		}
		newValues := map[string]any{
			"employee_name":               emp.FullName,
			"work_date":                   workDate,
			"clock_out_at":                now.Format(time.RFC3339),
			"total_work_minutes":          totalMinutes,
			"early_leave_minutes":         earlyLeave,
			"excused_early_leave_minutes": excusedEarlyLeave,
			"status":                      status,
			"is_within_geofence":          within,
		}
		if err := s.recordAudit(ctx, tx, actor, "DAILY_ATTENDANCE", updated.ID, "UPDATED", &emp.ID, outletID, nil, oldValues, newValues); err != nil {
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

func locationID(l *attdomain.WorkLocation) *int {
	if l == nil {
		return nil
	}
	return &l.ID
}

// resolveLocation picks the geofence point and computes the Haversine distance.
func (s *Service) resolveLocation(ctx context.Context, explicitLocationID *int, outletID *int, lat, lon float64) (*attdomain.WorkLocation, *float64, error) {
	var location *attdomain.WorkLocation
	var err error
	if explicitLocationID != nil {
		location, err = s.repo.GetWorkLocation(ctx, nil, *explicitLocationID)
		if err != nil {
			return nil, nil, err
		}
	} else {
		locations, listErr := s.repo.ListWorkLocations(ctx, nil, outletID, true)
		if listErr != nil {
			return nil, nil, listErr
		}
		if len(locations) == 0 {
			return nil, nil, nil
		}
		// Pick the nearest configured point for the outlet.
		best := 0
		var bestDistance float64
		for i := range locations {
			if locations[i].Latitude == nil || locations[i].Longitude == nil {
				continue
			}
			d := HaversineMeters(lat, lon, *locations[i].Latitude, *locations[i].Longitude)
			if i == 0 || d < bestDistance {
				best = i
				bestDistance = d
			}
		}
		location = &locations[best]
	}
	if location == nil || location.Latitude == nil || location.Longitude == nil {
		return location, nil, nil
	}
	distance := HaversineMeters(lat, lon, *location.Latitude, *location.Longitude)
	return location, &distance, nil
}
