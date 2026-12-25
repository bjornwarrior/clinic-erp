package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// -----------------------------------------------------------------------------
// LEAVE BALANCES
// -----------------------------------------------------------------------------

func (h *Handler) ListLeaveBalances(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, limit = pagination(page, limit)
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	year, err := parseOptionalIntQuery(c, "year")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter tahun tidak valid", "INVALID_FILTER")
	}
	employeeID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id tidak valid", "INVALID_FILTER")
	}
	empID := ""
	if employeeID != nil {
		empID = *employeeID
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	items, total, err := h.svc.ListLeaveBalances(c.Request().Context(), actor, repository.LeaveBalanceFilter{
		EmployeeID: empID,
		OutletID:   outletID,
		Year:       year,
		Search:     c.QueryParam("search"),
		Page:       page,
		Limit:      limit,
	}, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Kuota cuti berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) UpsertLeaveBalance(c echo.Context) error {
	var req attdomain.UpsertLeaveBalanceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kuota cuti tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.UpsertLeaveBalance(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kuota cuti berhasil disimpan", item)
}

// -----------------------------------------------------------------------------
// LEAVE REQUESTS
// -----------------------------------------------------------------------------

func (h *Handler) ListLeaveRequests(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	page, limit = pagination(page, limit)
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id tidak valid", "INVALID_FILTER")
	}
	leaveTypeID, err := parseOptionalIntQuery(c, "leave_type_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter leave_type_id tidak valid", "INVALID_FILTER")
	}
	employeeID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id tidak valid", "INVALID_FILTER")
	}
	empID := ""
	if employeeID != nil {
		empID = *employeeID
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	items, total, err := h.svc.ListLeaveRequests(c.Request().Context(), actor, attdomain.LeaveRequestFilter{
		Status:      c.QueryParam("status"),
		LeaveTypeID: leaveTypeID,
		OutletID:    outletID,
		EmployeeID:  empID,
		Search:      c.QueryParam("search"),
		DateFrom:    c.QueryParam("date_from"),
		DateTo:      c.QueryParam("date_to"),
		Page:        page,
		Limit:       limit,
	}, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar pengajuan cuti berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) GetLeaveRequest(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengajuan cuti harus UUID valid", "INVALID_UUID")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.GetLeaveRequest(c.Request().Context(), actor, id, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Detail pengajuan cuti berhasil dimuat", item)
}

func (h *Handler) CreateLeaveRequest(c echo.Context) error {
	var req attdomain.CreateLeaveRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pengajuan cuti tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateLeaveRequest(c.Request().Context(), actor, req, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan cuti berhasil dikirim", item)
}

func (h *Handler) DecideLeaveRequest(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengajuan cuti harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.DecideLeaveRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.DecideLeaveRequest(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan pengajuan cuti berhasil disimpan", item)
}

// -----------------------------------------------------------------------------
// MONTHLY SUMMARY
// -----------------------------------------------------------------------------

func (h *Handler) ListMonthlySummaries(c echo.Context) error {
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
	locked, err := parseOptionalBoolQuery(c, "is_locked")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter is_locked harus true/false", "INVALID_FILTER")
	}
	items, total, err := h.svc.ListMonthlySummaries(c.Request().Context(), attdomain.MonthlyFilter{
		Period:     c.QueryParam("period"),
		OutletID:   outletID,
		PositionID: positionID,
		Locked:     locked,
		Search:     c.QueryParam("search"),
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Rekap kehadiran bulanan berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) GenerateMonthlySummaries(c echo.Context) error {
	var req attdomain.GenerateMonthlyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON generate rekap tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	count, err := h.svc.GenerateMonthlySummaries(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Rekap bulanan berhasil dihitung ulang",
		map[string]any{"period": req.Period, "processed": count})
}

func (h *Handler) LockMonthlySummaries(c echo.Context) error {
	var req attdomain.LockMonthlyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON penguncian periode tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	count, err := h.svc.SetMonthlyLock(c.Request().Context(), actor, req)
	if err != nil {
		return handleError(c, err)
	}
	message := "Periode rekap bulanan berhasil dibuka kembali"
	if req.Lock {
		message = "Periode rekap bulanan berhasil dikunci untuk payroll"
	}
	return response.JSON(c, http.StatusOK, message, map[string]any{"period": req.Period, "affected": count, "is_locked": req.Lock})
}

// -----------------------------------------------------------------------------
// AUDIT
// -----------------------------------------------------------------------------

func (h *Handler) ListAuditLogs(c echo.Context) error {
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
	items, total, err := h.svc.ListAuditLogs(c.Request().Context(), attdomain.AuditFilter{
		EntityType:     c.QueryParam("entity_type"),
		Action:         c.QueryParam("action"),
		EmployeeSearch: c.QueryParam("employee_search"),
		ActorSearch:    c.QueryParam("actor_search"),
		OutletID:       outletID,
		DateFrom:       c.QueryParam("date_from"),
		DateTo:         c.QueryParam("date_to"),
		EmployeeID:     empID,
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Audit log attendance berhasil dimuat", items, metaOf(page, limit, total))
}
