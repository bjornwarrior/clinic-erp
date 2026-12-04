package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type LeaveOvertimeHandler struct {
	leaveSvc *service.LeaveService
	otSvc    *service.OvertimeService
}

func NewLeaveOvertimeHandler(leaveSvc *service.LeaveService, otSvc *service.OvertimeService) *LeaveOvertimeHandler {
	return &LeaveOvertimeHandler{leaveSvc: leaveSvc, otSvc: otSvc}
}

func (h *LeaveOvertimeHandler) ListLeaveTypes(c echo.Context) error {
	items, err := h.leaveSvc.ListLeaveTypes(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Master jenis cuti berhasil dimuat", items)
}

func (h *LeaveOvertimeHandler) CreateLeaveType(c echo.Context) error {
	var req domain.UpsertLeaveTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jenis cuti tidak valid", "INVALID_JSON")
	}
	item, err := h.leaveSvc.CreateLeaveType(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jenis cuti berhasil ditambahkan", item)
}

func (h *LeaveOvertimeHandler) ListLeaveBalances(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	var yearPtr *int16
	if rawY := c.QueryParam("year"); rawY != "" {
		y, convErr := strconv.Atoi(rawY)
		if convErr != nil {
			return response.Error(c, http.StatusBadRequest, "Parameter year harus angka tahun valid", "INVALID_FILTER")
		}
		y16 := int16(y)
		yearPtr = &y16
	}
	items, err := h.leaveSvc.ListLeaveBalances(c.Request().Context(), empID, yearPtr)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Saldo kuota cuti berhasil dimuat", items)
}

func (h *LeaveOvertimeHandler) UpsertLeaveBalance(c echo.Context) error {
	var req domain.UpsertLeaveBalanceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kuota cuti tidak valid", "INVALID_JSON")
	}
	item, err := h.leaveSvc.UpsertLeaveBalance(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kuota cuti karyawan berhasil disimpan", item)
}

func (h *LeaveOvertimeHandler) ListLeaveRequests(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	items, err := h.leaveSvc.ListLeaveRequests(c.Request().Context(), empID, c.QueryParam("status"))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar pengajuan cuti berhasil dimuat", items)
}

func (h *LeaveOvertimeHandler) CreateLeaveRequest(c echo.Context) error {
	var req domain.CreateLeaveRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pengajuan cuti tidak valid", "INVALID_JSON")
	}
	item, err := h.leaveSvc.CreateLeaveRequest(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan cuti berhasil dikirim", item)
}

func (h *LeaveOvertimeHandler) DecideLeaveRequest(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID cuti harus UUID valid", "INVALID_UUID")
	}
	var req domain.DecideLeaveRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan cuti tidak valid", "INVALID_JSON")
	}
	if err := h.leaveSvc.DecideLeaveRequest(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan pengajuan cuti berhasil diproses", nil)
}

func (h *LeaveOvertimeHandler) ListOvertimeRequests(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	items, err := h.otSvc.ListOvertimeRequests(c.Request().Context(), empID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar SPKL lembur berhasil dimuat", items)
}

func (h *LeaveOvertimeHandler) CreateOvertimeRequest(c echo.Context) error {
	var req domain.CreateOvertimeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON SPKL tidak valid", "INVALID_JSON")
	}
	item, err := h.otSvc.CreateOvertimeRequest(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan SPKL lembur berhasil dibuat", item)
}

func (h *LeaveOvertimeHandler) DecideOvertimeRequest(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID SPKL harus UUID valid", "INVALID_UUID")
	}
	var req domain.DecideOvertimeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan SPKL tidak valid", "INVALID_JSON")
	}
	if err := h.otSvc.DecideOvertimeRequest(c.Request().Context(), id, req); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan SPKL lembur berhasil diproses", nil)
}

func (h *LeaveOvertimeHandler) ListOvertimeLogs(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	items, err := h.otSvc.ListOvertimeLogs(c.Request().Context(), empID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Log realisasi lembur berhasil dimuat", items)
}

func (h *LeaveOvertimeHandler) LogOvertime(c echo.Context) error {
	var req domain.LogOvertimeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON realisasi lembur tidak valid", "INVALID_JSON")
	}
	item, err := h.otSvc.LogOvertime(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Realisasi jam lembur berhasil dicatat", item)
}

func (h *LeaveOvertimeHandler) VerifyOvertimeLog(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID log lembur harus UUID valid", "INVALID_UUID")
	}
	var body struct {
		VerifiedByEmployeeID *string `json:"verified_by_employee_id"`
	}
	_ = c.Bind(&body)
	if err := h.otSvc.VerifyOvertimeLog(c.Request().Context(), id, body.VerifiedByEmployeeID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Log lembur berhasil diverifikasi untuk Payroll", nil)
}
