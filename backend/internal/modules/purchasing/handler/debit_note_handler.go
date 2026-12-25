package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func (h *Handler) ReturnableGoodsReceipts(c echo.Context) error {
	_, headerScope := h.actor(c)
	scope := effectiveOptionOutletScope(c, headerScope)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	res, err := h.service.ReturnableGoodsReceipts(c.Request().Context(), scope, c.QueryParam("q"), limit)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat penerimaan layak retur")
	}
	return response.JSON(c, http.StatusOK, "daftar penerimaan layak retur", res)
}

func (h *Handler) ListDebitNotes(c echo.Context) error {
	var f domain.DebitNoteFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListDebitNotes(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat nota debit")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar nota debit", res.Items,
		h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}

func (h *Handler) GetDebitNote(c echo.Context) error {
	res, err := h.service.GetDebitNote(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat nota debit")
	}
	return response.JSON(c, http.StatusOK, "detail nota debit", res)
}

func (h *Handler) CreateDebitNote(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.DebitNoteInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload nota debit tidak valid", nil)
	}
	id, err := h.service.CreateDebitNote(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan nota debit")
	}
	return response.JSON(c, http.StatusCreated, "nota debit berhasil dibuat", map[string]any{"id": id})
}

func (h *Handler) IssueDebitNote(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.IssueDebitNote(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menerbitkan nota debit")
	}
	return response.JSON(c, http.StatusOK, "nota debit berhasil diterbitkan ke pemasok", nil)
}

func (h *Handler) AcceptDebitNote(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.AcceptDebitNote(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui nota debit")
	}
	return response.JSON(c, http.StatusOK, "persetujuan vendor atas nota debit berhasil dicatat", nil)
}

func (h *Handler) DisputeDebitNote(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.DebitNoteReasonInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "alasan sengketa wajib diisi", nil)
	}
	if err := h.service.DisputeDebitNote(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal menandai sengketa nota debit")
	}
	return response.JSON(c, http.StatusOK, "sengketa nota debit berhasil dicatat", nil)
}

func (h *Handler) RejectDebitNote(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.DebitNoteReasonInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "alasan penolakan wajib diisi", nil)
	}
	if err := h.service.RejectDebitNote(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal mencatat penolakan vendor atas nota debit")
	}
	return response.JSON(c, http.StatusOK, "penolakan vendor atas nota debit berhasil dicatat dan jurnal telah dibalik", nil)
}
