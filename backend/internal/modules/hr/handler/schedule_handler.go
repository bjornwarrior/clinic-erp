package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type ScheduleHandler struct {
	svc *service.ScheduleService
}

func NewScheduleHandler(svc *service.ScheduleService) *ScheduleHandler {
	return &ScheduleHandler{svc: svc}
}

func (h *ScheduleHandler) ListShifts(c echo.Context) error {
	items, err := h.svc.ListShifts(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Master shift berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateShift(c echo.Context) error {
	var req domain.UpsertShiftRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON shift tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateShift(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Master shift berhasil ditambahkan", item)
}

func (h *ScheduleHandler) ListShiftPatterns(c echo.Context) error {
	items, err := h.svc.ListShiftPatterns(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pola rotasi shift berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateShiftPattern(c echo.Context) error {
	var req domain.UpsertShiftPatternRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pola shift tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateShiftPattern(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pola rotasi shift berhasil ditambahkan", item)
}

func (h *ScheduleHandler) ListWorkLocations(c echo.Context) error {
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.ListWorkLocations(c.Request().Context(), outletID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Lokasi geofence absensi berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateWorkLocation(c echo.Context) error {
	var req domain.UpsertWorkLocationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON lokasi geofence tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateWorkLocation(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Lokasi geofence berhasil disimpan", item)
}

func (h *ScheduleHandler) ListHolidays(c echo.Context) error {
	year, err := parseOptionalIntQuery(c, "year")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter year harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.ListHolidays(c.Request().Context(), year)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kalender hari libur berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateHoliday(c echo.Context) error {
	var req domain.CreateHolidayRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON hari libur tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateHoliday(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Hari libur berhasil ditambahkan", item)
}

func (h *ScheduleHandler) ListWorkSchedules(c echo.Context) error {
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	if outletID == nil {
		if authCtx, ok := iam.GetAuthContext(c); ok && authCtx.EffectiveScope != iam.ScopeGlobal && authCtx.OutletID != nil {
			outletID = authCtx.OutletID
		}
	}
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	var startPtr, endPtr *string
	if s := strings.TrimSpace(c.QueryParam("start_date")); s != "" {
		startPtr = &s
	}
	if e := strings.TrimSpace(c.QueryParam("end_date")); e != "" {
		endPtr = &e
	}
	items, err := h.svc.ListWorkSchedules(c.Request().Context(), outletID, empID, startPtr, endPtr)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Roster jadwal kerja berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateWorkSchedule(c echo.Context) error {
	var req domain.CreateWorkScheduleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON roster kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateWorkSchedule(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jadwal kerja berhasil ditambahkan ke roster", item)
}

func (h *ScheduleHandler) UpdateWorkScheduleStatus(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID jadwal harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpdateWorkScheduleStatusRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON status jadwal tidak valid", "INVALID_JSON")
	}
	if err := h.svc.UpdateWorkScheduleStatus(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Status jadwal kerja berhasil diperbarui", nil)
}

func (h *ScheduleHandler) ListShiftSwaps(c echo.Context) error {
	items, err := h.svc.ListShiftSwaps(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar pengajuan tukar shift berhasil dimuat", items)
}

func (h *ScheduleHandler) CreateShiftSwap(c echo.Context) error {
	var req domain.CreateShiftSwapRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON tukar shift tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateShiftSwap(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan tukar shift berhasil dibuat", item)
}

func (h *ScheduleHandler) DecideShiftSwap(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tukar shift harus UUID valid", "INVALID_UUID")
	}
	var req domain.DecideShiftSwapRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan tukar shift tidak valid", "INVALID_JSON")
	}
	if err := h.svc.DecideShiftSwap(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan tukar shift berhasil diproses", nil)
}
