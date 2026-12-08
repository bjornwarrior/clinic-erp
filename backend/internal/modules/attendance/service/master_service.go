package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

// masterEntityUUID returns a deterministic UUID for INT-keyed master rows so the
// audit trail (entity_id UUID) can reference them consistently.
func masterEntityUUID(kind string, id int) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("attendance.%s:%d", kind, id))).String()
}

func toMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// recordAudit is the single write path for attendance.attendance_audit_logs.
// It always runs on the caller's transaction so business data and audit trail
// commit or roll back together (hard-fail on audit error).
func (s *Service) recordAudit(ctx context.Context, tx pgx.Tx, actor attdomain.Actor, entityType, entityID, action string,
	employeeID *string, outletID *int, reason *string, oldValues, newValues any) error {
	return s.repo.InsertAudit(ctx, tx, repository.AuditEntry{
		EntityType:      entityType,
		EntityID:        entityID,
		Action:          action,
		EmployeeID:      employeeID,
		ActorEmployeeID: actorEmployeeID(actor),
		ActorUserID:     actorUserID(actor),
		OutletID:        outletID,
		Reason:          reason,
		OldValues:       toMap(oldValues),
		NewValues:       toMap(newValues),
	})
}

// -----------------------------------------------------------------------------
// SHIFTS
// -----------------------------------------------------------------------------

func (s *Service) ListShifts(ctx context.Context, activeOnly bool, search string) ([]attdomain.Shift, error) {
	return s.repo.ListShifts(ctx, nil, activeOnly, search)
}

func (s *Service) CreateShift(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertShiftRequest) (*attdomain.Shift, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_SHIFT", "Kode dan nama shift wajib diisi")
	}
	var created *attdomain.Shift
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateShift(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "SHIFT", masterEntityUUID("shift", row.ID), "CREATED", nil, nil, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateShift(ctx context.Context, actor attdomain.Actor, id int, req attdomain.UpsertShiftRequest) (*attdomain.Shift, error) {
	var updated *attdomain.Shift
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetShift(ctx, tx, id)
		if err != nil {
			return err
		}
		row, err := s.repo.UpdateShift(ctx, tx, id, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "SHIFT", masterEntityUUID("shift", id), "UPDATED", nil, nil, nil, before, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

func (s *Service) DeactivateShift(ctx context.Context, actor attdomain.Actor, id int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetShift(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.DeactivateShift(ctx, tx, id); err != nil {
			return err
		}
		return s.recordAudit(ctx, tx, actor, "SHIFT", masterEntityUUID("shift", id), "UPDATED", nil, nil, nil, before, map[string]any{"is_active": false})
	})
}

// -----------------------------------------------------------------------------
// SHIFT PATTERNS
// -----------------------------------------------------------------------------

func (s *Service) ListShiftPatterns(ctx context.Context) ([]attdomain.ShiftPattern, error) {
	return s.repo.ListShiftPatterns(ctx, nil)
}

func (s *Service) CreateShiftPattern(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertShiftPatternRequest) (*attdomain.ShiftPattern, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_PATTERN", "Kode dan nama pola shift wajib diisi")
	}
	var created *attdomain.ShiftPattern
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateShiftPattern(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "SHIFT_PATTERN", masterEntityUUID("pattern", row.ID), "CREATED", nil, nil, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateShiftPattern(ctx context.Context, actor attdomain.Actor, id int, req attdomain.UpsertShiftPatternRequest) (*attdomain.ShiftPattern, error) {
	var updated *attdomain.ShiftPattern
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		list, err := s.repo.ListShiftPatterns(ctx, tx)
		if err != nil {
			return err
		}
		var before *attdomain.ShiftPattern
		for i := range list {
			if list[i].ID == id {
				before = &list[i]
			}
		}
		if before == nil {
			return attdomain.NewAppError(attdomain.ErrNotFound, "PATTERN_NOT_FOUND", "Pola shift tidak ditemukan")
		}
		row, err := s.repo.UpdateShiftPattern(ctx, tx, id, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "SHIFT_PATTERN", masterEntityUUID("pattern", id), "UPDATED", nil, nil, nil, before, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

func (s *Service) DeactivateShiftPattern(ctx context.Context, actor attdomain.Actor, id int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := s.repo.DeactivateShiftPattern(ctx, tx, id); err != nil {
			return err
		}
		return s.recordAudit(ctx, tx, actor, "SHIFT_PATTERN", masterEntityUUID("pattern", id), "UPDATED", nil, nil, nil, nil, map[string]any{"is_active": false})
	})
}

// -----------------------------------------------------------------------------
// WORK LOCATIONS
// -----------------------------------------------------------------------------

func (s *Service) ListWorkLocations(ctx context.Context, outletID *int, activeOnly bool) ([]attdomain.WorkLocation, error) {
	return s.repo.ListWorkLocations(ctx, nil, outletID, activeOnly)
}

func (s *Service) CreateWorkLocation(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertWorkLocationRequest) (*attdomain.WorkLocation, error) {
	if req.OutletID <= 0 || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_WORK_LOCATION", "Cabang, kode, dan nama lokasi wajib diisi")
	}
	if req.RadiusMeters <= 0 {
		req.RadiusMeters = 100
	}
	ok, err := s.repo.OutletExists(ctx, nil, req.OutletID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_OUTLET", "Cabang tidak ditemukan")
	}
	var created *attdomain.WorkLocation
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateWorkLocation(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "WORK_LOCATION", masterEntityUUID("work_location", row.ID), "CREATED",
			nil, &row.OutletID, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateWorkLocation(ctx context.Context, actor attdomain.Actor, id int, req attdomain.UpsertWorkLocationRequest) (*attdomain.WorkLocation, error) {
	var updated *attdomain.WorkLocation
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetWorkLocation(ctx, tx, id)
		if err != nil {
			return err
		}
		row, err := s.repo.UpdateWorkLocation(ctx, tx, id, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "WORK_LOCATION", masterEntityUUID("work_location", id), "UPDATED",
			nil, &row.OutletID, nil, before, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

func (s *Service) DeactivateWorkLocation(ctx context.Context, actor attdomain.Actor, id int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetWorkLocation(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.DeactivateWorkLocation(ctx, tx, id); err != nil {
			return err
		}
		return s.recordAudit(ctx, tx, actor, "WORK_LOCATION", masterEntityUUID("work_location", id), "UPDATED",
			nil, &before.OutletID, nil, before, map[string]any{"is_active": false})
	})
}

// -----------------------------------------------------------------------------
// HOLIDAY CALENDARS
// -----------------------------------------------------------------------------

func (s *Service) ListHolidays(ctx context.Context, year *int) ([]attdomain.HolidayCalendar, error) {
	return s.repo.ListHolidays(ctx, nil, year)
}

func (s *Service) CreateHoliday(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertHolidayRequest) (*attdomain.HolidayCalendar, error) {
	d, err := parseWorkDate(req.HolidayDate)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_HOLIDAY", "Nama hari libur wajib diisi")
	}
	var created *attdomain.HolidayCalendar
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateHoliday(ctx, tx, req, int16(d.Year()))
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "HOLIDAY_CALENDAR", masterEntityUUID("holiday", row.ID), "CREATED", nil, nil, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateHoliday(ctx context.Context, actor attdomain.Actor, id int, req attdomain.UpsertHolidayRequest) (*attdomain.HolidayCalendar, error) {
	d, err := parseWorkDate(req.HolidayDate)
	if err != nil {
		return nil, err
	}
	var updated *attdomain.HolidayCalendar
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.UpdateHoliday(ctx, tx, id, req, int16(d.Year()))
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "HOLIDAY_CALENDAR", masterEntityUUID("holiday", id), "UPDATED", nil, nil, nil, nil, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

func (s *Service) DeleteHoliday(ctx context.Context, actor attdomain.Actor, id int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := s.repo.DeleteHoliday(ctx, tx, id); err != nil {
			return err
		}
		return s.recordAudit(ctx, tx, actor, "HOLIDAY_CALENDAR", masterEntityUUID("holiday", id), "CANCELLED", nil, nil, nil, nil, nil)
	})
}

// -----------------------------------------------------------------------------
// LEAVE TYPES
// -----------------------------------------------------------------------------

func (s *Service) ListLeaveTypes(ctx context.Context, activeOnly bool) ([]attdomain.LeaveType, error) {
	return s.repo.ListLeaveTypes(ctx, nil, activeOnly)
}

func (s *Service) CreateLeaveType(ctx context.Context, actor attdomain.Actor, req attdomain.UpsertLeaveTypeRequest) (*attdomain.LeaveType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, attdomain.NewAppError(attdomain.ErrValidation, "INVALID_LEAVE_TYPE", "Kode dan nama jenis cuti wajib diisi")
	}
	var created *attdomain.LeaveType
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.CreateLeaveType(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "LEAVE_TYPE", masterEntityUUID("leave_type", row.ID), "CREATED", nil, nil, nil, nil, row); err != nil {
			return err
		}
		created = row
		return nil
	})
	return created, err
}

func (s *Service) UpdateLeaveType(ctx context.Context, actor attdomain.Actor, id int, req attdomain.UpsertLeaveTypeRequest) (*attdomain.LeaveType, error) {
	var updated *attdomain.LeaveType
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetLeaveType(ctx, tx, id)
		if err != nil {
			return err
		}
		row, err := s.repo.UpdateLeaveType(ctx, tx, id, req)
		if err != nil {
			return err
		}
		if err := s.recordAudit(ctx, tx, actor, "LEAVE_TYPE", masterEntityUUID("leave_type", id), "UPDATED", nil, nil, nil, before, row); err != nil {
			return err
		}
		updated = row
		return nil
	})
	return updated, err
}

func (s *Service) DeactivateLeaveType(ctx context.Context, actor attdomain.Actor, id int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		before, err := s.repo.GetLeaveType(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.DeactivateLeaveType(ctx, tx, id); err != nil {
			return err
		}
		return s.recordAudit(ctx, tx, actor, "LEAVE_TYPE", masterEntityUUID("leave_type", id), "UPDATED", nil, nil, nil, before, map[string]any{"is_active": false})
	})
}
