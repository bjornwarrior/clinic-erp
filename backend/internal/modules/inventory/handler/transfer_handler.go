package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListTransfers(c echo.Context) error {
	var f domain.TransferFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	res, err := h.service.ListTransfers(c.Request().Context(), f)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat transfer antar-cabang")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar transfer antar-cabang", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
		Summary: res.Summary,
	})
}

func (h *Handler) GetTransfer(c echo.Context) error {
	res, err := h.service.GetTransfer(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail transfer")
	}
	return response.JSON(c, http.StatusOK, "detail transfer", res)
}

func (h *Handler) CreateTransfer(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.TransferCreateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.CreateTransfer(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat pengajuan transfer")
	}
	return response.JSON(c, http.StatusCreated, "pengajuan transfer berhasil dibuat", res)
}

func (h *Handler) ApproveTransfer(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	res, err := h.service.ApproveTransfer(c.Request().Context(), c.Param("id"), userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui transfer")
	}
	return response.JSON(c, http.StatusOK, "transfer berhasil disetujui", res)
}

func (h *Handler) ShipTransfer(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.TransferShipRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	res, err := h.service.ShipTransfer(c.Request().Context(), c.Param("id"), req, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mengirim transfer")
	}
	return response.JSON(c, http.StatusOK, "transfer berhasil dikirim", res)
}

func (h *Handler) ReceiveTransfer(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.TransferReceiveRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.ReceiveTransfer(c.Request().Context(), c.Param("id"), req, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menerima transfer")
	}
	return response.JSON(c, http.StatusOK, "penerimaan transfer berhasil dicatat", res)
}

func (h *Handler) RejectTransfer(c echo.Context) error {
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
		return response.JSON(c, http.StatusBadRequest, "alasan penolakan wajib diisi", nil)
	}
	res, err := h.service.RejectTransfer(c.Request().Context(), c.Param("id"), reason, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menolak transfer")
	}
	return response.JSON(c, http.StatusOK, "transfer berhasil ditolak", res)
}

func (h *Handler) CancelTransfer(c echo.Context) error {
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
		reason = "Dibatalkan oleh pengguna"
	}
	res, err := h.service.CancelTransfer(c.Request().Context(), c.Param("id"), reason, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan transfer")
	}
	return response.JSON(c, http.StatusOK, "transfer berhasil dibatalkan", res)
}

func (h *Handler) ListCouriers(c echo.Context) error {
	res, err := h.service.Couriers(c.Request().Context())
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat daftar kurir", nil)
	}
	return response.JSON(c, http.StatusOK, "daftar kurir", res)
}

// ---------------------------------------------------------------------------
// Stock opname & adjustments
// ---------------------------------------------------------------------------
