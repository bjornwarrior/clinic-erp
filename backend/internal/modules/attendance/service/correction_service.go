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

var correctionTypes = map[string]bool{
	"CLOCK_IN": true, "CLOCK_OUT": true, "FORGOT_CLOCK": true, "WRONG_LOCATION": true, "OTHER": true,
}

func (s *Service) ListCorrections(ctx context.Context, actor attdomain.Actor, f attdomain.CorrectionFilter, selfOnly bool) ([]attdomain.AttendanceCorrection, int64, error) {
	if selfOnly {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, 0, err
		}
		f.EmployeeID = emp.ID
	}
	return s.repo.ListCorrections(ctx, nil, f)
}

func (s *Service) CreateCorrection(ctx context.Context, actor attdomain.Actor, req attdomain.CreateCorrectionRequest, selfOnly bool) (*attdomain.AttendanceCorrection, error) {
	employeeID := strings.TrimSpace(req.EmployeeID)
	if selfOnly || employeeID == "" {
		emp, err := s.resolveSelf(ctx, actor)
		if err != nil {
			return nil, err
		}
		employeeID = emp.ID
	}
	correctionType := strings.ToUpper(strings.TrimSpace(req.CorrectionType))
	if !correctionTypes[correctionType] {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_CORRECTION_TYPE", "Jenis koreksi tidak dikenali")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "REASON_REQUIRED", "Alasan koreksi wajib diisi")
	}

	var clockIn, clockOut *time.Time
	if strings.TrimSpace(req.ProposedClockInAt) != "" {
		t, err := parseDateTime(req.ProposedClockInAt)
		if err != nil {
			return nil, err
		}
		clockIn = &t
	}
	if strings.TrimSpace(req.ProposedClockOutAt) != "" {
		t, err := parseDateTime(req.ProposedClockOutAt)
		if err != nil {
			return nil, err
		}
		clockOut = &t
	}
	if clockIn == nil && clockOut == nil {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "PROPOSED_TIME_REQUIRED",
			"Minimal salah satu jam clock-in atau clock-out yang diajukan wajib diisi")
	}

	var dailyID *string
	workDate := ""
	if strings.TrimSpace(req.DailyAttendanceID) != "" {
		daily, err := s.repo.GetDailyByID(ctx, nil, req.DailyAttendanceID)
		if err != nil {
			return nil, err
		}
		if daily.EmployeeID != employeeID {
			return nil, attdomain.NewAppError(attdomain.ErrForbidden, "CORRECTION_FORBIDDEN",
				"Rekap kehadiran yang dipilih bukan milik karyawan tersebut")
		}
		dailyID = &daily.ID
		workDate = daily.WorkDate
	} else if clockIn != nil {
		workDate = clockIn.Format("2006-01-02")
	}

	if workDate != "" {
		locked, err := s.repo.IsPeriodLocked(ctx, nil, employeeID, workDate[:7])
		if err != nil {
			return nil, err
		}
		if locked {
			return nil, attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
				fmt.Sprintf("Periode %s sudah dikunci untuk payroll.", workDate[:7]))
		}
	}

	var created *attdomain.AttendanceCorrection
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateCorrection(ctx, tx, repository.CreateCorrectionParams{
			EmployeeID:        employeeID,
			DailyAttendanceID: dailyID,
			CorrectionType:    correctionType,
			ProposedClockIn:   clockIn,
			ProposedClockOut:  clockOut,
			Reason:            strings.TrimSpace(req.Reason),
		})
		if err != nil {
			return err
		}
		reason := strings.TrimSpace(req.Reason)
		newValues := map[string]any{
			"employee_name": ptrString(row.EmployeeName),
			"work_date":     ptrString(row.WorkDate),
			"correction_type": correctionType,
			"reason":        reason,
			"status":        row.Status,
		}
		if err := s.recordAudit(ctx, tx, actor, "CORRECTION", row.ID, "CREATED",
			&employeeID, nil, &reason, nil, newValues); err != nil {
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

// DecideCorrection approves or rejects a correction. On approval the daily
// summary is rewritten from the proposed timestamps and recalculated.
func (s *Service) DecideCorrection(ctx context.Context, actor attdomain.Actor, id string, req attdomain.DecideCorrectionRequest) (*attdomain.AttendanceCorrection, error) {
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

	var result *attdomain.AttendanceCorrection
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetCorrection(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status != "PENDING" {
			return attdomain.NewAppError(attdomain.ErrConflict, "CORRECTION_NOT_PENDING", "Pengajuan koreksi sudah diproses sebelumnya")
		}

		if decision == "APPROVED" && before.DailyAttendanceID != nil {
			daily, err := s.repo.GetDailyByID(ctx, tx, *before.DailyAttendanceID)
			if err != nil {
				return err
			}
			locked, err := s.repo.IsPeriodLocked(ctx, tx, daily.EmployeeID, daily.WorkDate[:7])
			if err != nil {
				return err
			}
			if locked {
				return attdomain.NewAppError(attdomain.ErrPeriodLocked, "PERIOD_LOCKED",
					fmt.Sprintf("Periode %s sudah dikunci untuk payroll sehingga koreksi tidak dapat disetujui.", daily.WorkDate[:7]))
			}
			clockIn := daily.ClockInAt
			if before.ProposedClockInAt != nil {
				clockIn = before.ProposedClockInAt
			}
			clockOut := daily.ClockOutAt
			if before.ProposedClockOutAt != nil {
				clockOut = before.ProposedClockOutAt
			}
			late := 0
			early := 0
			total := daily.TotalWorkMinutes
			var shift *attdomain.Shift
			if daily.ShiftID != nil {
				shift, err = s.repo.GetShift(ctx, tx, *daily.ShiftID)
				if err != nil && !isNotFound(err) {
					return err
				}
			}
			if shift != nil {
				if clockIn != nil {
					start, calcErr := shiftBoundary(daily.WorkDate, shift.StartTime, shift.IsOvernight)
					if calcErr != nil {
						return calcErr
					}
					late = LateMinutes(start, shift.GraceMinutes, clockIn.In(Jakarta))
				}
				if clockOut != nil {
					end, calcErr := shiftBoundary(daily.WorkDate, shift.EndTime, shift.IsOvernight)
					if calcErr != nil {
						return calcErr
					}
					early = EarlyLeaveMinutes(end, clockOut.In(Jakarta))
				}
			}
			if clockIn != nil && clockOut != nil {
				m := TotalWorkMinutes(clockIn.In(Jakarta), clockOut.In(Jakarta))
				total = &m
			}
			status := AttendanceStatus(clockIn != nil, late)
			if _, err := s.repo.ApplyDailyRecalculation(ctx, tx, repository.RecalcDailyParams{
				DailyID:           daily.ID,
				ShiftID:           daily.ShiftID,
				ClockInAt:         clockIn,
				ClockOutAt:        clockOut,
				LateMinutes:       late,
				EarlyLeaveMinutes: early,
				TotalWorkMinutes:  total,
				Status:            status,
			}); err != nil {
				return err
			}
		}

		updated, err := s.repo.DecideCorrection(ctx, tx, id, actor.EmployeeID, decision, req.Note)
		if err != nil {
			return err
		}
		oldValues := map[string]any{"status": before.Status}
		newValues := map[string]any{
			"employee_name": ptrString(updated.EmployeeName),
			"work_date":     ptrString(updated.WorkDate),
			"status":        updated.Status,
			"review_note":   strings.TrimSpace(req.Note),
		}
		var reason *string
		if strings.TrimSpace(req.Note) != "" {
			n := strings.TrimSpace(req.Note)
			reason = &n
		}
		if err := s.recordAudit(ctx, tx, actor, "CORRECTION", id, action,
			&before.EmployeeID, nil, reason, oldValues, newValues); err != nil {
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

func parseDateTime(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	layouts := []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, Jakarta); err == nil {
			return t.In(Jakarta), nil
		}
	}
	return time.Time{}, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_DATETIME",
		"Format tanggal & waktu tidak valid (gunakan YYYY-MM-DDTHH:MM)")
}
