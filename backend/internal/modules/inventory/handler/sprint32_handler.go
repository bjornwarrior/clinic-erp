package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// ---------------------------------------------------------------------------
// Reservations
// ---------------------------------------------------------------------------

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

func (h *Handler) ListStockCounts(c echo.Context) error {
	var f domain.StockCountFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListStockCounts(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat sesi opname")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar sesi opname", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) GetStockCount(c echo.Context) error {
	res, err := h.service.GetStockCount(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail opname")
	}
	return response.JSON(c, http.StatusOK, "detail sesi opname", res)
}

func (h *Handler) CreateStockCount(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.StockCountCreateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.CreateStockCount(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat sesi opname")
	}
	return response.JSON(c, http.StatusCreated, "sesi opname berhasil dibuat", res)
}

func (h *Handler) UpdateStockCountItems(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.StockCountUpdateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.UpdateStockCountItems(c.Request().Context(), c.Param("id"), req, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan hitung fisik")
	}
	return response.JSON(c, http.StatusOK, "hitung fisik berhasil disimpan", res)
}

func (h *Handler) SubmitStockCount(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	res, err := h.service.SubmitStockCount(c.Request().Context(), c.Param("id"), userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal finalisasi opname")
	}
	return response.JSON(c, http.StatusOK, "sesi opname berhasil difinalisasi", res)
}

func (h *Handler) ListAdjustments(c echo.Context) error {
	var f domain.AdjustmentFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListAdjustments(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat berita acara penyesuaian")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar berita acara penyesuaian", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) GetAdjustment(c echo.Context) error {
	res, err := h.service.GetAdjustment(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail penyesuaian")
	}
	return response.JSON(c, http.StatusOK, "detail penyesuaian", res)
}

func (h *Handler) CreateAdjustment(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.AdjustmentCreateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.CreateAdjustment(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat penyesuaian stok")
	}
	return response.JSON(c, http.StatusCreated, "penyesuaian stok berhasil dibuat", res)
}

func (h *Handler) PostAdjustment(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	res, err := h.service.PostAdjustment(c.Request().Context(), c.Param("id"), userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memposting penyesuaian stok")
	}
	return response.JSON(c, http.StatusOK, "penyesuaian stok berhasil diposting", res)
}

// ---------------------------------------------------------------------------
// Valuation & landed cost
// ---------------------------------------------------------------------------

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
	_, scope := h.actor(c)
	res, err := h.service.ListCostAdjustments(c.Request().Context(), scope, 50)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat landed cost")
	}
	return response.JSON(c, http.StatusOK, "daftar landed cost", res)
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

func (h *Handler) ListSerialNumbers(c echo.Context) error {
	var f domain.SerialNumberFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListSerialNumbers(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat nomor seri")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar nomor seri", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) CreateSerialNumber(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.SerialNumberCreateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.CreateSerialNumber(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mendaftarkan nomor seri")
	}
	return response.JSON(c, http.StatusCreated, "nomor seri berhasil didaftarkan", res)
}

func (h *Handler) UpdateSerialNumber(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.SerialNumberUpdateRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.UpdateSerialNumber(c.Request().Context(), c.Param("id"), req, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memperbarui nomor seri")
	}
	return response.JSON(c, http.StatusOK, "nomor seri berhasil diperbarui", res)
}

// ---------------------------------------------------------------------------
// Idempotent offline delta sync
// ---------------------------------------------------------------------------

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
