package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type AuditHandler struct{ svc *service.AuditQueryService }

func NewAuditHandler(svc *service.AuditQueryService) *AuditHandler { return &AuditHandler{svc: svc} }

func (h *AuditHandler) List(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "employee_id harus UUID valid", "INVALID_UUID")
	}
	actorID, err := parseOptionalUUIDQuery(c, "actor_user_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "actor_user_id harus UUID valid", "INVALID_UUID")
	}
	dateFrom := c.QueryParam("date_from")
	dateTo := c.QueryParam("date_to")
	var df, dt *string
	if dateFrom != "" {
		df = &dateFrom
	}
	if dateTo != "" {
		dt = &dateTo
	}
	items, meta, err := h.svc.List(c.Request().Context(), domain.ListHRAuditLogFilter{
		EntityType: c.QueryParam("entity_type"), EntityID: c.QueryParam("entity_id"), EmployeeID: empID, ActorUserID: actorID,
		Action: c.QueryParam("action"), DateFrom: df, DateTo: dt, Page: page, Limit: limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Audit log HR berhasil dimuat", items, meta)
}

func (h *AuditHandler) ListByEmployee(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	items, meta, err := h.svc.List(c.Request().Context(), domain.ListHRAuditLogFilter{EmployeeID: &id, Page: page, Limit: limit, EntityType: c.QueryParam("entity_type"), Action: c.QueryParam("action")})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Riwayat audit karyawan berhasil dimuat", items, meta)
}
