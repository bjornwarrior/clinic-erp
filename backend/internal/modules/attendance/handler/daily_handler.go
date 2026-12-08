package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
	attsvc "github.com/username/project-erp/backend/internal/modules/attendance/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// -----------------------------------------------------------------------------
// ROSTER / WORK SCHEDULES
// -----------------------------------------------------------------------------

func (h *Handler) ListWorkSchedules(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, limit = pagination(page, limit)
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	employeeID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id tidak valid", "INVALID_FILTER")
	}
	empID := ""
	if employeeID != nil {
		empID = *employeeID
	}
	dateFrom, dateTo, err := parseDateRangeQuery(c)
	if err != nil {
		message := "Parameter tanggal tidak valid (format YYYY-MM-DD)"
		if errors.Is(err, errDateRangeInverted) {
			message = "Tanggal selesai tidak boleh lebih awal dari tanggal mulai"
		}
		return response.Error(c, http.StatusBadRequest, message, "INVALID_FILTER")
	}
	if period := c.QueryParam("period"); period != "" && dateFrom == "" && dateTo == "" {
		if first, last, perr := attsvc.PeriodRange(period); perr == nil {
			dateFrom, dateTo = first, last
		}
	}
	items, total, err := h.svc.ListWorkSchedules(c.Request().Context(), repository.WorkScheduleFilter{
		EmployeeID: empID,
		OutletID:   outletID,
		DateFrom:   dateFrom,
		DateTo:     dateTo,
		Search:     c.QueryParam("search"),
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar roster kerja berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) CreateWorkSchedule(c echo.Context) error {
	var req attdomain.CreateWorkScheduleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON roster tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateWorkSchedule(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jadwal kerja berhasil ditambahkan", item)
}

func (h *Handler) UpdateWorkSchedule(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID jadwal kerja harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.UpdateWorkScheduleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON roster tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpdateWorkSchedule(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Jadwal kerja berhasil diperbarui", item)
}

func (h *Handler) GenerateWorkSchedules(c echo.Context) error {
	var req attdomain.GenerateScheduleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON generate roster tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	result, err := h.svc.GenerateSchedules(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Roster kerja berhasil di-generate", result)
}

// -----------------------------------------------------------------------------
// CLOCK IN / OUT
// -----------------------------------------------------------------------------

func (h *Handler) ClockToday(c echo.Context) error {
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	today, err := h.svc.ClockToday(c.Request().Context(), actor)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Status presensi hari ini berhasil dimuat", today)
}

func parseClockRequest(c echo.Context) (attdomain.ClockRequest, error) {
	var req attdomain.ClockRequest
	if err := c.Bind(&req); err != nil {
		return req, response.Error(c, http.StatusBadRequest, "Format JSON presensi tidak valid", "INVALID_JSON")
	}
	if lat, lng, ok := parseFormCoordinates(c); ok {
		req.Latitude, req.Longitude = lat, lng
	}
	return req, nil
}

func parseFormCoordinates(c echo.Context) (*float64, *float64, bool) {
	latStr := c.FormValue("latitude")
	lngStr := c.FormValue("longitude")
	if latStr == "" || lngStr == "" {
		return nil, nil, false
	}
	lat, err1 := strconv.ParseFloat(latStr, 64)
	lng, err2 := strconv.ParseFloat(lngStr, 64)
	if err1 != nil || err2 != nil {
		return nil, nil, false
	}
	return &lat, &lng, true
}

func (h *Handler) ClockIn(c echo.Context) error {
	req, errResp := parseClockRequest(c)
	if errResp != nil {
		return errResp
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.ClockIn(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Clock-in berhasil dicatat", item)
}

func (h *Handler) ClockOut(c echo.Context) error {
	req, errResp := parseClockRequest(c)
	if errResp != nil {
		return errResp
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.ClockOut(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Clock-out berhasil dicatat", item)
}

// -----------------------------------------------------------------------------
// DAILY SUMMARY & LOGS
// -----------------------------------------------------------------------------

func (h *Handler) ListDailySummaries(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, limit = pagination(page, limit)
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	positionID, err := parseOptionalIntQuery(c, "position_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter position_id tidak valid", "INVALID_FILTER")
	}
	jobLevelID, err := parseOptionalIntQuery(c, "job_level_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter job_level_id tidak valid", "INVALID_FILTER")
	}
	shiftID, err := parseOptionalIntQuery(c, "shift_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter shift_id tidak valid", "INVALID_FILTER")
	}
	isVerified, err := parseOptionalBoolQuery(c, "is_verified")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter is_verified harus true/false", "INVALID_FILTER")
	}
	employeeID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id tidak valid", "INVALID_FILTER")
	}
	empID := ""
	if employeeID != nil {
		empID = *employeeID
	}
	dateFrom, dateTo, err := parseDateRangeQuery(c)
	if err != nil {
		message := "Parameter tanggal tidak valid (format YYYY-MM-DD)"
		if errors.Is(err, errDateRangeInverted) {
			message = "Tanggal selesai tidak boleh lebih awal dari tanggal mulai"
		}
		return response.Error(c, http.StatusBadRequest, message, "INVALID_FILTER")
	}
	// SELF scope users only see their own rows.
	if selfScoped(c) {
		actor, aerr := h.withActor(c)
		if aerr != nil {
			return handleError(c, aerr)
		}
		empID = actor.EmployeeID
	}
	items, total, err := h.svc.ListDailySummaries(c.Request().Context(), attdomain.DailySummaryFilter{
		Period:     c.QueryParam("period"),
		DateFrom:   dateFrom,
		DateTo:     dateTo,
		OutletID:   outletID,
		PositionID: positionID,
		JobLevelID: jobLevelID,
		ShiftID:    shiftID,
		Status:     c.QueryParam("status"),
		IsVerified: isVerified,
		Search:     c.QueryParam("search"),
		EmployeeID: empID,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Rekap kehadiran harian berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) ListAttendanceLogs(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, limit = pagination(page, limit)
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	within, err := parseOptionalBoolQuery(c, "is_within_geofence")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter is_within_geofence harus true/false", "INVALID_FILTER")
	}
	empID := ""
	if selfScoped(c) {
		actor, aerr := h.withActor(c)
		if aerr != nil {
			return handleError(c, aerr)
		}
		empID = actor.EmployeeID
	} else if emp, err := parseOptionalUUIDQuery(c, "employee_id"); err == nil && emp != nil {
		empID = *emp
	}
	items, total, err := h.svc.ListAttendanceLogs(c.Request().Context(), repository.AttendanceLogFilter{
		EmployeeID:     empID,
		OutletID:       outletID,
		DateFrom:       c.QueryParam("date_from"),
		DateTo:         c.QueryParam("date_to"),
		LogType:        c.QueryParam("log_type"),
		WithinGeofence: within,
		Search:         c.QueryParam("search"),
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Log presensi berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) EditDailyShift(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID rekap harian harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.EditDailyShiftRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON perubahan shift tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.EditDailyShift(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Shift pada rekap harian berhasil diubah dan dihitung ulang", item)
}

func (h *Handler) VerifyDaily(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID rekap harian harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.VerifyDailyRequest
	_ = c.Bind(&req)
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.VerifyDaily(c.Request().Context(), actor, id, req.Note)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Rekap kehadiran berhasil diverifikasi", item)
}
