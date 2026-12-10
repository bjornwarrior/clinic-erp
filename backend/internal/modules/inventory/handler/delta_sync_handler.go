package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) SyncDeltas(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.SyncDeltaRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.SyncDeltas(c.Request().Context(), req, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyinkronkan delta stok")
	}
	return response.JSON(c, http.StatusOK, "sinkronisasi delta selesai", res)
}
