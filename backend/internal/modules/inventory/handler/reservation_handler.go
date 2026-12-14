package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListReservations(c echo.Context) error {
	var f domain.ReservationFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListReservations(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat kunci stok")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar kunci stok", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) CreateReservation(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.ReservationCreateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.CreateReservation(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat kunci stok")
	}
	return response.JSON(c, http.StatusCreated, "kunci stok berhasil dibuat", res)
}

func (h *Handler) ReleaseReservation(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.Bind(&body); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		reason = c.FormValue("reason")
	}
	if reason == "" {
		reason = "Dilepas manual oleh pengguna"
	}
	if err := h.service.ReleaseReservation(c.Request().Context(), c.Param("id"), reason, userID); err != nil {
		return h.writeServiceError(c, err, "gagal melepas kunci stok")
	}
	return response.JSON(c, http.StatusOK, "kunci stok berhasil dilepas", nil)
}

// ---------------------------------------------------------------------------
// Transfers
// ---------------------------------------------------------------------------
