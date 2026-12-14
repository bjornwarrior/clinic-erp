package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

// GetAutoDraftDistribution exposes the FIFO allocation of one purchase order so
// the head of inventory can review and re-prioritise it while the transfers are
// still drafts.
func (h *Handler) GetAutoDraftDistribution(c echo.Context) error {
	res, err := h.service.GetAutoDraftDistribution(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat distribusi alokasi otomatis")
	}
	return response.JSON(c, http.StatusOK, "distribusi alokasi otomatis", res)
}

// ReprioritizeAutoDraftDistribution applies a new branch priority order and
// recomputes the quantity split without changing the total locked stock.
func (h *Handler) ReprioritizeAutoDraftDistribution(c echo.Context) error {
	var input domain.AutoDraftReprioritizeInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "urutan prioritas tidak valid", nil)
	}
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	res, err := h.service.ReprioritizeAutoDraftDistribution(c.Request().Context(), c.Param("id"), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan prioritas distribusi")
	}
	return response.JSON(c, http.StatusOK, "prioritas distribusi berhasil disimpan", res)
}
