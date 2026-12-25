package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type EmployeeScheduleConfigHandler struct {
	svc *service.EmployeeScheduleConfigService
}

func NewEmployeeScheduleConfigHandler(svc *service.EmployeeScheduleConfigService) *EmployeeScheduleConfigHandler {
	return &EmployeeScheduleConfigHandler{svc: svc}
}

func (h *EmployeeScheduleConfigHandler) List(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "employee_id harus UUID valid", "INVALID_UUID")
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.List(c.Request().Context(), empID, outletID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Konfigurasi jadwal kerja karyawan berhasil dimuat", items)
}
func (h *EmployeeScheduleConfigHandler) Create(c echo.Context) error {
	var req domain.UpsertEmployeeScheduleConfigRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jadwal kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.Create(c.Request().Context(), req, actorFrom(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Konfigurasi jadwal kerja karyawan berhasil disimpan", item)
}
func (h *EmployeeScheduleConfigHandler) Update(c echo.Context) error {
	id, err := parseUUIDParam(c, "configId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID konfigurasi harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeScheduleConfigRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jadwal kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.Update(c.Request().Context(), id, req, actorFrom(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Konfigurasi jadwal kerja karyawan berhasil diperbarui", item)
}
func (h *EmployeeScheduleConfigHandler) Delete(c echo.Context) error {
	id, err := parseUUIDParam(c, "configId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID konfigurasi harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.Delete(c.Request().Context(), id, actorFrom(c)); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Konfigurasi jadwal kerja karyawan berhasil dihapus", nil)
}
