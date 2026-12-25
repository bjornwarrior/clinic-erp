package handler

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct {
	service *service.Service
}

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

// ResourceDefinitions declares the accounting read permission in the IAM
// registry so boot-time SyncPermissions keeps the RBAC catalog current.
func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "accounting",
			Resource: "journal",
			Label:    "Jurnal Akuntansi",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Jurnal Akuntansi", Description: "Melihat detail jurnal akuntansi pada dokumen referensi (khusus Finance & Super Admin)"},
			},
		},
	}
}

func (h *Handler) writeServiceError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return response.JSON(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidInput), errors.Is(err, service.ErrUnbalanced):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, service.ErrPeriodClosed), errors.Is(err, service.ErrMappingNotFound),
		errors.Is(err, service.ErrInvalidState), errors.Is(err, service.ErrAlreadyReversed):
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		return response.JSON(c, http.StatusInternalServerError, fallback, nil)
	}
}

func (h *Handler) JournalsBySource(c echo.Context) error {
	entries, err := h.service.ListJournalsBySource(
		c.Request().Context(),
		c.QueryParam("source_document_type"),
		c.QueryParam("source_document_id"),
	)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat jurnal akuntansi dokumen referensi")
	}
	return response.JSON(c, http.StatusOK, "daftar jurnal akuntansi", entries)
}
