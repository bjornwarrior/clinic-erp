package handler

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type WorkExperienceHandler struct {
	svc *service.WorkExperienceService
}

func NewWorkExperienceHandler(svc *service.WorkExperienceService) *WorkExperienceHandler {
	return &WorkExperienceHandler{svc: svc}
}

func actorFrom(c echo.Context) service.AuditActor {
	auth, ok := iam.GetAuthContext(c)
	if !ok {
		return service.AuditActor{}
	}
	id := auth.UserID
	return service.AuditActor{UserID: &id}
}

func withActor(c echo.Context) context.Context {
	return service.WithActor(c.Request().Context(), actorFrom(c))
}

func (h *WorkExperienceHandler) List(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	items, err := h.svc.List(c.Request().Context(), empID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Riwayat pengalaman kerja berhasil dimuat", items)
}
func (h *WorkExperienceHandler) Create(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertWorkExperienceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pengalaman kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.Create(c.Request().Context(), empID, req, actorFrom(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Riwayat pengalaman kerja berhasil ditambahkan", item)
}
func (h *WorkExperienceHandler) Update(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	id, err := parseUUIDParam(c, "workExperienceId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengalaman kerja harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertWorkExperienceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pengalaman kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.Update(c.Request().Context(), empID, id, req, actorFrom(c))
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Riwayat pengalaman kerja berhasil diperbarui", item)
}
func (h *WorkExperienceHandler) Delete(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	id, err := parseUUIDParam(c, "workExperienceId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pengalaman kerja harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.Delete(c.Request().Context(), empID, id, actorFrom(c)); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Riwayat pengalaman kerja berhasil dihapus", nil)
}
