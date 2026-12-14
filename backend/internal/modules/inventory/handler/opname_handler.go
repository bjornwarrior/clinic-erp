package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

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
		Summary: res.Summary,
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
