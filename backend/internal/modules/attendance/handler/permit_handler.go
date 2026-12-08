package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// -----------------------------------------------------------------------------
// TIME PERMITS (LATE ARRIVAL / EARLY LEAVE)
// -----------------------------------------------------------------------------

func (h *Handler) ListPermits(c echo.Context) error {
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

	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	items, total, err := h.svc.ListPermits(c.Request().Context(), actor, attdomain.AttendancePermitFilter{
		Search:     c.QueryParam("search"),
		OutletID:   outletID,
		PermitType: c.QueryParam("permit_type"),
		Status:     c.QueryParam("status"),
		DateFrom:   dateFrom,
		DateTo:     dateTo,
		EmployeeID: empID,
		Page:       page,
		Limit:      limit,
	}, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar izin terlambat dan pulang cepat berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) CreatePermit(c echo.Context) error {
	var req attdomain.CreateAttendancePermitRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pengajuan izin tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreatePermit(c.Request().Context(), actor, req, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan izin waktu berhasil dikirim", item)
}

func (h *Handler) DecidePermit(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengajuan izin harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.DecideAttendancePermitRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan izin tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.DecidePermit(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan pengajuan izin waktu berhasil disimpan", item)
}

func (h *Handler) CancelPermit(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengajuan izin harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.CancelAttendancePermitRequest
	_ = c.Bind(&req) // optional body
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CancelPermit(c.Request().Context(), actor, id, selfScoped(c), req.Reason)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pengajuan izin waktu berhasil dibatalkan", item)
}
