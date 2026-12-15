package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	attsvc "github.com/username/project-erp/backend/internal/modules/attendance/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// Handler exposes every attendance endpoint.
type Handler struct {
	svc *attsvc.Service
}

func NewHandler(svc *attsvc.Service) *Handler { return &Handler{svc: svc} }

// -----------------------------------------------------------------------------
// OPTIONS (dropdowns)
// -----------------------------------------------------------------------------

func (h *Handler) Options(c echo.Context) error {
	ctx := c.Request().Context()
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	employees, err := h.svc.EmployeeOptions(ctx, outletID, c.QueryParam("search"))
	if err != nil {
		return handleError(c, err)
	}
	shifts, err := h.svc.ListShifts(ctx, true, "")
	if err != nil {
		return handleError(c, err)
	}
	locations, err := h.svc.ListWorkLocations(ctx, outletID, true)
	if err != nil {
		return handleError(c, err)
	}
	leaveTypes, err := h.svc.ListLeaveTypes(ctx, true)
	if err != nil {
		return handleError(c, err)
	}
	outlets, err := h.svc.OutletOptions(ctx)
	if err != nil {
		return handleError(c, err)
	}
	positions, err := h.svc.PositionOptions(ctx)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Opsi modul attendance berhasil dimuat", map[string]any{
		"employees":      employees,
		"shifts":         shifts,
		"work_locations": locations,
		"leave_types":    leaveTypes,
		"outlets":        outlets,
		"positions":      positions,
	})
}

// -----------------------------------------------------------------------------
// SHIFTS
// -----------------------------------------------------------------------------

func (h *Handler) ListShifts(c echo.Context) error {
	activeOnly, _ := parseOptionalBoolQuery(c, "active_only")
	items, err := h.svc.ListShifts(c.Request().Context(), activeOnly != nil && *activeOnly, c.QueryParam("search"))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar master shift berhasil dimuat", items)
}

func (h *Handler) CreateShift(c echo.Context) error {
	var req attdomain.UpsertShiftRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON shift tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateShift(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Master shift berhasil ditambahkan", item)
}

func (h *Handler) UpdateShift(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID shift tidak valid", "INVALID_ID")
	}
	var req attdomain.UpsertShiftRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON shift tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateShift(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Master shift berhasil diperbarui", item)
}

func (h *Handler) DeactivateShift(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID shift tidak valid", "INVALID_ID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	if err := h.svc.DeactivateShift(c.Request().Context(), actor, id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Master shift berhasil dinonaktifkan", map[string]any{"id": id})
}

// -----------------------------------------------------------------------------
// SHIFT PATTERNS
// -----------------------------------------------------------------------------

func (h *Handler) ListShiftPatterns(c echo.Context) error {
	items, err := h.svc.ListShiftPatterns(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar pola shift berhasil dimuat", items)
}

func (h *Handler) CreateShiftPattern(c echo.Context) error {
	var req attdomain.UpsertShiftPatternRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pola shift tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateShiftPattern(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pola shift berhasil ditambahkan", item)
}

func (h *Handler) UpdateShiftPattern(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID pola shift tidak valid", "INVALID_ID")
	}
	var req attdomain.UpsertShiftPatternRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pola shift tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateShiftPattern(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pola shift berhasil diperbarui", item)
}

func (h *Handler) DeactivateShiftPattern(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID pola shift tidak valid", "INVALID_ID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	if err := h.svc.DeactivateShiftPattern(c.Request().Context(), actor, id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pola shift berhasil dinonaktifkan", map[string]any{"id": id})
}

// -----------------------------------------------------------------------------
// WORK LOCATIONS (GEOFENCING)
// -----------------------------------------------------------------------------

func (h *Handler) ListWorkLocations(c echo.Context) error {
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	activeOnly, _ := parseOptionalBoolQuery(c, "active_only")
	items, err := h.svc.ListWorkLocations(c.Request().Context(), outletID, activeOnly != nil && *activeOnly)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar lokasi kerja berhasil dimuat", items)
}

func (h *Handler) CreateWorkLocation(c echo.Context) error {
	var req attdomain.UpsertWorkLocationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON lokasi kerja tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateWorkLocation(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Lokasi kerja berhasil ditambahkan", item)
}

func (h *Handler) UpdateWorkLocation(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID lokasi kerja tidak valid", "INVALID_ID")
	}
	var req attdomain.UpsertWorkLocationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON lokasi kerja tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateWorkLocation(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Lokasi kerja berhasil diperbarui", item)
}

func (h *Handler) DeactivateWorkLocation(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID lokasi kerja tidak valid", "INVALID_ID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	if err := h.svc.DeactivateWorkLocation(c.Request().Context(), actor, id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Lokasi kerja berhasil dinonaktifkan", map[string]any{"id": id})
}

// -----------------------------------------------------------------------------
// HOLIDAY CALENDARS
// -----------------------------------------------------------------------------

func (h *Handler) ListHolidays(c echo.Context) error {
	year, err := parseOptionalIntQuery(c, "year")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter year tidak valid", "INVALID_FILTER")
	}
	items, err := h.svc.ListHolidays(c.Request().Context(), year)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kalender hari libur berhasil dimuat", items)
}

func (h *Handler) CreateHoliday(c echo.Context) error {
	var req attdomain.UpsertHolidayRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON hari libur tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateHoliday(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Hari libur berhasil ditambahkan", item)
}

func (h *Handler) UpdateHoliday(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID hari libur tidak valid", "INVALID_ID")
	}
	var req attdomain.UpsertHolidayRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON hari libur tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateHoliday(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Hari libur berhasil diperbarui", item)
}

func (h *Handler) DeleteHoliday(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID hari libur tidak valid", "INVALID_ID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	if err := h.svc.DeleteHoliday(c.Request().Context(), actor, id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Hari libur berhasil dihapus", map[string]any{"id": id})
}

// -----------------------------------------------------------------------------
// LEAVE TYPES
// -----------------------------------------------------------------------------

func (h *Handler) ListLeaveTypes(c echo.Context) error {
	activeOnly, _ := parseOptionalBoolQuery(c, "active_only")
	items, err := h.svc.ListLeaveTypes(c.Request().Context(), activeOnly != nil && *activeOnly)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar jenis cuti berhasil dimuat", items)
}

func (h *Handler) CreateLeaveType(c echo.Context) error {
	var req attdomain.UpsertLeaveTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jenis cuti tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateLeaveType(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jenis cuti berhasil ditambahkan", item)
}

func (h *Handler) UpdateLeaveType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID jenis cuti tidak valid", "INVALID_ID")
	}
	var req attdomain.UpsertLeaveTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jenis cuti tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateLeaveType(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Jenis cuti berhasil diperbarui", item)
}

func (h *Handler) DeactivateLeaveType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID jenis cuti tidak valid", "INVALID_ID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	if err := h.svc.DeactivateLeaveType(c.Request().Context(), actor, id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Jenis cuti berhasil dinonaktifkan", map[string]any{"id": id})
}
