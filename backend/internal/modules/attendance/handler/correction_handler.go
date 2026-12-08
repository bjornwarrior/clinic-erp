package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListCorrections(c echo.Context) error {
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
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	items, total, err := h.svc.ListCorrections(c.Request().Context(), actor, attdomain.CorrectionFilter{
		Status:     c.QueryParam("status"),
		OutletID:   outletID,
		EmployeeID: empID,
		Search:     c.QueryParam("search"),
		DateFrom:   c.QueryParam("date_from"),
		DateTo:     c.QueryParam("date_to"),
		Page:       page,
		Limit:      limit,
	}, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar pengajuan koreksi berhasil dimuat", items, metaOf(page, limit, total))
}

func (h *Handler) CreateCorrection(c echo.Context) error {
	var req attdomain.CreateCorrectionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON koreksi tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.CreateCorrection(c.Request().Context(), actor, req, selfScoped(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Pengajuan koreksi kehadiran berhasil dikirim", item)
}

func (h *Handler) DecideCorrection(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID koreksi harus UUID valid", "INVALID_UUID")
	}
	var req attdomain.DecideCorrectionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keputusan tidak valid", "INVALID_JSON")
	}
	actor, err := h.withActor(c)
	if err != nil {
		return handleError(c, err)
	}
	item, err := h.svc.DecideCorrection(c.Request().Context(), actor, id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Keputusan koreksi berhasil disimpan", item)
}
