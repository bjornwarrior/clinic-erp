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

// ListConvertibleItemRequestLines returns the remaining-quantity request lines
// that can be converted into a purchase request from the Purchasing page.
func (h *Handler) ListConvertibleItemRequestLines(c echo.Context) error {
	var f domain.TriageFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter konversi tidak valid", nil)
	}
	f.Page, f.Limit = 1, 200
	_, scope := h.actor(c)
	if scope != nil {
		f.OutletID = scope
	}
	res, err := h.service.ListTriageLines(c.Request().Context(), f)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat baris permintaan barang yang dapat dikonversi")
	}
	return response.JSON(c, http.StatusOK, "baris permintaan barang yang dapat dikonversi", res.Items)
}

func (h *Handler) BulkTriagePurchaseRequests(c echo.Context) error {
	var input domain.BulkPurchaseRequestInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data triage permintaan pembelian tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	res, err := h.service.BulkTriagePurchaseRequests(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat permintaan pembelian dari triage")
	}
	return response.JSON(c, http.StatusCreated, "permintaan pembelian gabungan berhasil dibuat", res)
}

func (h *Handler) BulkTriageTransfers(c echo.Context) error {
	var input domain.BulkTransferInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data triage transfer tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	res, err := h.service.BulkTriageTransfers(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membuat transfer dari triage")
	}
	return response.JSON(c, http.StatusCreated, "transfer barang berhasil dibuat", res)
}

// ListTriageDeviceUnits feeds the physical unit picker of a DEVICE triage line:
// GET /item-requests/triage/device-units?line_id=<uuid>&source_outlet_id=<int>
func (h *Handler) ListTriageDeviceUnits(c echo.Context) error {
	lineID := strings.TrimSpace(c.QueryParam("line_id"))
	sourceOutletID := 0
	if raw := strings.TrimSpace(c.QueryParam("source_outlet_id")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return response.JSON(c, http.StatusBadRequest, "parameter cabang sumber tidak valid", nil)
		}
		sourceOutletID = parsed
	}
	search := strings.TrimSpace(c.QueryParam("search"))
	units, err := h.service.ListTriageDeviceUnits(c.Request().Context(), lineID, sourceOutletID, search)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat daftar unit perangkat")
	}
	return response.JSON(c, http.StatusOK, "daftar unit perangkat tersedia", units)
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
