package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ListItemRequests(c echo.Context) error {
	var f domain.ItemRequestFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar permintaan barang tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListItemRequests(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat permintaan barang")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar permintaan barang", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
		Summary: res.Summary,
	})
}

func (h *Handler) GetItemRequest(c echo.Context) error {
	row, err := h.service.GetItemRequest(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat detail permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "detail permintaan barang", row)
}

func (h *Handler) ItemRequestOptions(c echo.Context) error {
	data, err := h.service.ItemRequestOptions(c.Request().Context())
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pilihan permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "pilihan permintaan barang", data)
}

func (h *Handler) CreateItemRequest(c echo.Context) error {
	var input domain.ItemRequestInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data permintaan barang tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	row, err := h.service.CreateItemRequest(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat permintaan barang")
	}
	return response.JSON(c, http.StatusCreated, "permintaan barang berhasil dibuat", row)
}

func (h *Handler) SubmitItemRequest(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.SubmitItemRequest(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal mengajukan permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil diajukan", nil)
}

func (h *Handler) ValidateItemRequest(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.ValidateItemRequest(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal memvalidasi permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil divalidasi", nil)
}

func (h *Handler) ApproveItemRequest(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.ApproveItemRequest(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil disetujui", nil)
}

func (h *Handler) RejectItemRequest(c echo.Context) error {
	var payload domain.ReasonInput
	_ = c.Bind(&payload)
	actorID, _ := h.actor(c)
	reason := ""
	if payload.Reason != nil {
		reason = *payload.Reason
	}
	if err := h.service.RejectItemRequest(c.Request().Context(), c.Param("id"), actorID, reason); err != nil {
		return h.writeServiceError(c, err, "gagal menolak permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil ditolak", nil)
}

func (h *Handler) CancelItemRequest(c echo.Context) error {
	var payload domain.ReasonInput
	_ = c.Bind(&payload)
	actorID, _ := h.actor(c)
	reason := ""
	if payload.Reason != nil {
		reason = *payload.Reason
	}
	if err := h.service.CancelItemRequest(c.Request().Context(), c.Param("id"), actorID, reason); err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil dibatalkan", nil)
}

func (h *Handler) ForwardItemRequest(c echo.Context) error {
	var payload domain.ForwardInput
	_ = c.Bind(&payload)
	actorID, _ := h.actor(c)
	if err := h.service.ForwardItemRequest(c.Request().Context(), c.Param("id"), actorID, payload.Notes); err != nil {
		return h.writeServiceError(c, err, "gagal meneruskan permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil diteruskan ke Purchasing", nil)
}

func (h *Handler) FulfillItemRequest(c echo.Context) error {
	var input domain.FulfillInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data pemenuhan permintaan tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	row, err := h.service.FulfillItemRequest(c.Request().Context(), c.Param("id"), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memproses pemenuhan permintaan barang")
	}
	return response.JSON(c, http.StatusOK, "permintaan barang berhasil dipenuhi", row)
}

func (h *Handler) ListTriageLines(c echo.Context) error {
	var f domain.TriageFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter triage tidak valid", nil)
	}
	res, err := h.service.ListTriageLines(c.Request().Context(), f)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat triage permintaan barang")
	}
	return response.JSONWithMeta(c, http.StatusOK, "triage permintaan barang", res.Items, response.PaginationMeta{
		Page: res.Page, Limit: res.Limit, TotalItems: res.Total, TotalPages: totalPages(res.Total, res.Limit),
		Summary: res.Summary,
	})
}

// itemRequestIDParam validates a UUID-ish identifier before hitting SQL.
func itemRequestIDParam(c echo.Context) (string, bool) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" || len(id) < 8 {
		return "", false
	}
	return id, true
}

func parseBoolQuery(value string) *bool {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil
	}
	return &parsed
}
