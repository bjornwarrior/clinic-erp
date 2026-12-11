package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListAuditLogs(c echo.Context) error {
	var f domain.AuditFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListAuditLogs(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat audit pengadaan")
	}
	return response.JSONWithMeta(c, http.StatusOK, "audit pengadaan", res.Items, h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}
