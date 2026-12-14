package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListVendorDiscountRules(c echo.Context) error {
	var f domain.VendorDiscountRuleFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar aturan diskon tidak valid", nil)
	}
	res, err := h.service.ListVendorDiscountRules(c.Request().Context(), f)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat aturan diskon vendor")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar aturan diskon vendor", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
		Summary: res.Summary,
	})
}

func (h *Handler) GetVendorDiscountRule(c echo.Context) error {
	row, err := h.service.GetVendorDiscountRule(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail aturan diskon")
	}
	return response.JSON(c, http.StatusOK, "detail aturan diskon vendor", row)
}

func (h *Handler) VendorDiscountOptions(c echo.Context) error {
	data, err := h.service.VendorDiscountOptions(c.Request().Context())
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pilihan aturan diskon")
	}
	return response.JSON(c, http.StatusOK, "pilihan aturan diskon vendor", data)
}

func (h *Handler) CreateVendorDiscountRule(c echo.Context) error {
	var input domain.VendorDiscountRuleInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data aturan diskon tidak valid", nil)
	}
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return h.writeServiceError(c, err, "identitas pengguna tidak valid")
	}
	id, err := h.service.CreateVendorDiscountRule(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat aturan diskon vendor")
	}
	return response.JSON(c, http.StatusCreated, "aturan diskon vendor berhasil dibuat", map[string]string{"id": id})
}

func (h *Handler) UpdateVendorDiscountRule(c echo.Context) error {
	var input domain.VendorDiscountRuleInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data aturan diskon tidak valid", nil)
	}
	if err := h.service.UpdateVendorDiscountRule(c.Request().Context(), c.Param("id"), input); err != nil {
		return h.writeServiceError(c, err, "gagal mengubah aturan diskon vendor")
	}
	return response.JSON(c, http.StatusOK, "aturan diskon vendor berhasil diperbarui", nil)
}

func (h *Handler) ToggleVendorDiscountRule(c echo.Context) error {
	var payload struct {
		IsActive bool `json:"is_active"`
	}
	if err := c.Bind(&payload); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data status aturan diskon tidak valid", nil)
	}
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return h.writeServiceError(c, err, "identitas pengguna tidak valid")
	}
	if err := h.service.ToggleVendorDiscountRule(c.Request().Context(), c.Param("id"), actorID, payload.IsActive); err != nil {
		return h.writeServiceError(c, err, "gagal mengubah status aturan diskon")
	}
	message := "aturan diskon vendor berhasil diaktifkan"
	if !payload.IsActive {
		message = "aturan diskon vendor berhasil dinonaktifkan"
	}
	return response.JSON(c, http.StatusOK, message, nil)
}
