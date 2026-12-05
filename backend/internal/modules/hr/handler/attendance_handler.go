package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type AttendanceHandler struct {
	svc *service.AttendanceService
}

func NewAttendanceHandler(svc *service.AttendanceService) *AttendanceHandler {
	return &AttendanceHandler{svc: svc}
}

func (h *AttendanceHandler) Clock(c echo.Context) error {
	var req domain.ClockAttendanceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON presensi tidak valid", "INVALID_JSON")
	}
	logEntry, daily, err := h.svc.Clock(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Presensi berhasil dicatat", map[string]interface{}{
		"log":   logEntry,
		"daily": daily,
	})
}

func (h *AttendanceHandler) ListDailyAttendances(c echo.Context) error {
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
	items, err := h.svc.ListDailyAttendances(c.Request().Context(), empID, startPtr, endPtr)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Rekap presensi harian berhasil dimuat", items)
}

func (h *AttendanceHandler) ListCorrections(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	items, err := h.svc.ListCorrections(c.Request().Context(), empID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar koreksi absensi berhasil dimuat", items)
}

func (h *AttendanceHandler) CreateCorrection(c echo.Context) error {
	var req domain.CreateCorrectionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON koreksi tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateCorrection(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan koreksi absensi berhasil dibuat", item)
}

func (h *AttendanceHandler) DecideCorrection(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID koreksi harus UUID valid", "INVALID_UUID")
	}
	var req domain.DecideCorrectionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan koreksi tidak valid", "INVALID_JSON")
	}
	if err := h.svc.DecideCorrection(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan koreksi absensi berhasil diproses", nil)
}

func (h *AttendanceHandler) ListOfficialDuties(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	items, err := h.svc.ListOfficialDuties(c.Request().Context(), empID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar surat tugas dinas luar berhasil dimuat", items)
}

func (h *AttendanceHandler) CreateOfficialDuty(c echo.Context) error {
	var req domain.CreateOfficialDutyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON dinas luar tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateOfficialDuty(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan dinas luar berhasil dibuat", item)
}

func (h *AttendanceHandler) DecideOfficialDuty(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID dinas luar harus UUID valid", "INVALID_UUID")
	}
	var req domain.DecideOfficialDutyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan dinas luar tidak valid", "INVALID_JSON")
	}
	if err := h.svc.DecideOfficialDuty(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Status dinas luar berhasil diperbarui", nil)
}

func (h *AttendanceHandler) ListMonthlySummaries(c echo.Context) error {
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.ListMonthlySummaries(c.Request().Context(), c.QueryParam("period"), outletID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Rekap presensi bulanan berhasil dimuat", items)
}

func (h *AttendanceHandler) GenerateMonthlySummaries(c echo.Context) error {
	var req domain.GenerateMonthlySummaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON generate rekap bulanan tidak valid", "INVALID_JSON")
	}
	items, err := h.svc.GenerateMonthlySummaries(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Rekap presensi bulanan berhasil dikompilasi", items)
}

func (h *AttendanceHandler) SetMonthlySummaryLock(c echo.Context) error {
	var req domain.LockMonthlySummaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kunci periode presensi tidak valid", "INVALID_JSON")
	}
	affected, err := h.svc.SetMonthlySummaryLock(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Status kunci rekap presensi bulanan diperbarui", map[string]int64{
		"affected_rows": affected,
	})
}

func (h *AttendanceHandler) ListAuditLogs(c echo.Context) error {
	items, err := h.svc.ListAuditLogs(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Jejak audit presensi berhasil dimuat", items)
}
