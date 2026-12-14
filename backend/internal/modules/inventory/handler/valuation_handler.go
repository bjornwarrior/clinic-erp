package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListValuation(c echo.Context) error {
	var f domain.ValuationFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	res, err := h.service.ListValuation(c.Request().Context(), f)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat laporan valuasi")
	}
	return response.JSON(c, http.StatusOK, "laporan valuasi persediaan", res)
}

func (h *Handler) ListCostAdjustments(c echo.Context) error {
	var f domain.CostAdjustmentFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListCostAdjustments(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat landed cost")
	}
	return response.JSON(c, http.StatusOK, "daftar landed cost", map[string]any{
		"items": res.Items, "total": res.Total, "page": res.Page, "limit": res.Limit,
	})
}

func (h *Handler) CreateCostAdjustment(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.CostAdjustmentRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	id, err := h.service.CreateCostAdjustment(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencatat landed cost")
	}
	return response.JSON(c, http.StatusCreated, "landed cost berhasil dicatat", map[string]any{"id": id})
}

// ---------------------------------------------------------------------------
// Serial numbers
// ---------------------------------------------------------------------------
