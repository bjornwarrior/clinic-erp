package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct {
	service *service.Service
}

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

// RequiredPermissions lists every inventory permission code used by this module.
func RequiredPermissions() []string {
	return []string{
		"inventory:stock:read",
		"inventory:stock:adjust",
		"inventory:batch:read",
		"inventory:batch:manage",
		"inventory:movement:read",
		"inventory:movement:create",
		"inventory:recipe:manage",
		"inventory:audit:read",
		"inventory:reservation:manage",
		"inventory:transfer:read",
		"inventory:transfer:request",
		"inventory:transfer:approve",
		"inventory:opname:manage",
		"inventory:opname:approve",
		"inventory:valuation:read",
		"inventory:valuation:adjust",
	}
}

// ResourceDefinition is merged into IAM's declarative permission registry.
func ResourceDefinition() iam.ResourceDef {
	return iam.ResourceDef{
		Module:   "inventory",
		Resource: "stock",
		Label:    "Inventory",
		Permissions: []iam.PermissionDef{
			{Action: "read", Name: "Lihat Saldo Stok", Description: "Melihat saldo stok per cabang dan status stok menipis"},
			{Action: "adjust", Name: "Kelola Saldo Awal & Reorder Point", Description: "Input saldo awal dan batas minimum stok"},
		},
	}
}

func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		ResourceDefinition(),
		{
			Module:   "inventory",
			Resource: "batch",
			Label:    "Batch & Kedaluwarsa",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Batch & Kedaluwarsa", Description: "Melihat batch, radar kedaluwarsa, dan sisa stok per batch"},
				{Action: "manage", Name: "Kelola Batch & Karantina", Description: "Mengaktifkan atau mengarantina batch persediaan"},
			},
		},
		{
			Module:   "inventory",
			Resource: "movement",
			Label:    "Kartu Stok & Mutasi",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Kartu Stok", Description: "Melihat kartu stok dan rincian mutasi persediaan"},
				{Action: "create", Name: "Catat Mutasi Stok Manual", Description: "Mencatat mutasi stok manual masuk/keluar secara atomik"},
			},
		},
		{
			Module:   "inventory",
			Resource: "recipe",
			Label:    "Formula Racikan",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Kelola Formula Racikan", Description: "Mengelola formula resep produk racikan dan riwayat versinya"},
			},
		},
		{
			Module:   "inventory",
			Resource: "audit",
			Label:    "Audit Inventory",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Audit Inventory", Description: "Melihat jejak audit persediaan dalam Bahasa Indonesia"},
			},
		},
		{
			Module:   "inventory",
			Resource: "reservation",
			Label:    "Kunci Stok",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Kelola Kunci Stok", Description: "Membuat dan melepas reservasi/kunci stok manual"},
			},
		},
		{
			Module:   "inventory",
			Resource: "transfer",
			Label:    "Transfer Antar-Cabang",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Transfer Antar-Cabang", Description: "Melihat dokumen transfer antar-cabang dan status pengiriman"},
				{Action: "request", Name: "Ajukan & Kirim Transfer", Description: "Mengajukan, mengirim, menerima, dan membatalkan transfer antar-cabang"},
				{Action: "approve", Name: "Setujui Transfer Antar-Cabang", Description: "Menyetujui pengajuan transfer dan mengunci stok cabang asal"},
			},
		},
		{
			Module:   "inventory",
			Resource: "opname",
			Label:    "Stock Opname",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Kelola Stock Opname", Description: "Membuat sesi opname, input hitung fisik, dan berita acara penyesuaian"},
				{Action: "approve", Name: "Setujui Penyesuaian Stok", Description: "Menyetujui dan memposting berita acara penyesuaian stok"},
			},
		},
		{
			Module:   "inventory",
			Resource: "valuation",
			Label:    "Valuasi Persediaan",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Valuasi Persediaan", Description: "Melihat laporan nilai aset persediaan dan lapisan HPP"},
				{Action: "adjust", Name: "Kelola Landed Cost", Description: "Membebankan biaya tambahan ke lapisan valuasi persediaan"},
			},
		},
	}
}

func (h *Handler) actor(c echo.Context) (userID string, outletScope *int) {
	if auth, ok := iam.GetAuthContext(c); ok && auth != nil {
		return auth.UserID, auth.OutletID
	}
	return "", nil
}

func (h *Handler) actorUUID(c echo.Context) (string, *int, error) {
	userID, scope := h.actor(c)
	if userID == "" {
		return "", scope, errors.New("sesi pengguna tidak ditemukan")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return "", scope, errors.New("identitas pengguna tidak valid")
	}
	return userID, scope, nil
}

func (h *Handler) ListStocks(c echo.Context) error {
	var f domain.StockFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListStocks(c.Request().Context(), f, scope)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat saldo stok", nil)
	}
	return response.JSONWithMeta(c, http.StatusOK, "saldo stok", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) ListBatches(c echo.Context) error {
	var f domain.BatchFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListBatches(c.Request().Context(), f, scope)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat batch", nil)
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar batch", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) ListMovements(c echo.Context) error {
	var f domain.MovementFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListMovements(c.Request().Context(), f, scope)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat kartu stok", nil)
	}
	return response.JSONWithMeta(c, http.StatusOK, "kartu stok", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) ListAuditLogs(c echo.Context) error {
	var f domain.AuditFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListAuditLogs(c.Request().Context(), f, scope)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat audit inventory", nil)
	}
	return response.JSONWithMeta(c, http.StatusOK, "audit inventory", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
	})
}

func (h *Handler) Options(c echo.Context) error {
	res, err := h.service.Options(c.Request().Context())
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat pilihan data", nil)
	}
	return response.JSON(c, http.StatusOK, "pilihan data inventory", res)
}

func (h *Handler) SearchItems(c echo.Context) error {
	var f domain.ItemSearchFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter pencarian tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.SearchItems(c.Request().Context(), f, scope)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal mencari item", nil)
	}
	return response.JSON(c, http.StatusOK, "hasil pencarian item", res)
}

func (h *Handler) SetReorderPoint(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.ReorderPointRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.SetReorderPoint(c.Request().Context(), c.Param("id"), req.ReorderPoint, req.Reason, userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memperbarui batas minimum")
	}
	return response.JSON(c, http.StatusOK, "batas minimum berhasil diperbarui", res)
}

func (h *Handler) OpeningBalance(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.OpeningBalanceRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.OpeningBalance(c.Request().Context(), req, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan saldo awal")
	}
	return response.JSON(c, http.StatusCreated, "saldo awal berhasil disimpan", res)
}

func (h *Handler) CreateMovement(c echo.Context) error {
	userID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req domain.ManualMovementRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	key := c.Request().Header.Get("X-Idempotency-Key")
	res, err := h.service.CreateManualMovement(c.Request().Context(), req, key, userID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencatat mutasi stok")
	}
	return response.JSON(c, http.StatusCreated, "mutasi stok berhasil dicatat", res)
}

func (h *Handler) PreviewFEFO(c echo.Context) error {
	var req domain.FEFORequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.PreviewFEFO(c.Request().Context(), req, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menghitung alokasi FEFO")
	}
	return response.JSON(c, http.StatusOK, "alokasi FEFO", res)
}

type quarantineRequest struct {
	IsActive bool    `json:"is_active"`
	Reason   *string `json:"reason"`
}

func (h *Handler) SetBatchQuarantine(c echo.Context) error {
	userID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var req quarantineRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := h.service.SetBatchQuarantine(c.Request().Context(), c.Param("id"), req.IsActive, req.Reason, userID); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal memperbarui status batch", nil)
	}
	message := "batch berhasil diaktifkan kembali"
	if !req.IsActive {
		message = "batch berhasil dikarantina"
	}
	return response.JSON(c, http.StatusOK, message, nil)
}

func (h *Handler) writeServiceError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, service.ErrInsufficientDeviceUnits):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidDeviceUnit):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, service.ErrNotFound):
		return response.JSON(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, service.ErrDuplicate):
		return response.JSON(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, service.ErrInsufficientStock):
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidState):
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidRequest):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	default:
		return response.JSON(c, http.StatusInternalServerError, fallback, nil)
	}
}

func totalPages(total int64, limit int) int {
	if limit <= 0 {
		return 0
	}
	return int((total + int64(limit) - 1) / int64(limit))
}
