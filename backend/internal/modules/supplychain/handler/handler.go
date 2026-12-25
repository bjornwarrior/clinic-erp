package handler

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	accountingrepo "github.com/username/project-erp/backend/internal/modules/accounting/repository"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	"github.com/username/project-erp/backend/internal/modules/supplychain/repository"
	"github.com/username/project-erp/backend/internal/modules/supplychain/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "supply_chain",
			Resource: "lineage",
			Label:    "Alur Dokumen Rantai Pasok",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Alur Dokumen", Description: "Menelusuri graf alur dokumen rantai pasok dua arah"},
			},
		},
	}
}

type Handler struct {
	service    *service.Service
	accounting *accountingsvc.Service
	iam        *iam.Middleware
}

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

func (h *Handler) Lineage(c echo.Context) error {
	var f domain.LineageFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter alur dokumen tidak valid", nil)
	}
	result, err := h.service.Lineage(c.Request().Context(), f)
	if err != nil {
		if err == service.ErrNotFound {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	}
	result.JournalEntries = []domain.LineageJournalSummary{}
	if h.accounting != nil && h.iam != nil {
		if authCtx, ok := iam.GetAuthContext(c); ok {
			allowed, permErr := h.iam.HasPermission(c.Request().Context(), authCtx.UserID, authCtx.OutletID, "accounting:journal:read")
			if permErr == nil && allowed {
				ids := make([]string, 0, len(result.Nodes))
				for _, node := range result.Nodes {
					if node.DocumentID != "" {
						ids = append(ids, node.DocumentID)
					}
				}
				summaries, err := h.accounting.ListSummariesForDocuments(c.Request().Context(), ids)
				if err == nil {
					for _, s := range summaries {
						result.JournalEntries = append(result.JournalEntries, domain.LineageJournalSummary{
							ID:                   s.ID,
							JournalNumber:        s.JournalNumber,
							EntryType:            s.EntryType,
							EventType:            s.EventType,
							SourceDocumentType:   s.SourceDocumentType,
							SourceDocumentID:     s.SourceDocumentID,
							SourceDocumentNumber: s.SourceDocumentNumber,
							LinkedDocumentID:     s.LinkedDocumentID,
							TotalDebitAmount:     s.TotalDebitAmount,
							IsReversed:           s.IsReversed,
							Status:               s.Status,
							PostingDate:          s.PostingDate,
						})
					}
				}
			}
		}
	}
	return response.JSON(c, http.StatusOK, "alur dokumen berhasil dimuat", result)
}

func (h *Handler) Search(c echo.Context) error {
	query := c.QueryParam("q")
	documentType := c.QueryParam("type")
	limit := 15
	if value := c.QueryParam("limit"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	rows, err := h.service.SearchDocumentsFiltered(c.Request().Context(), query, documentType, limit)
	if err != nil {
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	}
	return response.JSON(c, http.StatusOK, "hasil pencarian dokumen", rows)
}

func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
	svc := service.New(repository.New(db))
	h := NewHandler(svc)
	h.accounting = accountingsvc.New(accountingrepo.New(db))
	h.iam = mw
	g := v1.Group("/supply-chain", mw.Authenticate)
	g.GET("/lineage", h.Lineage, mw.RequirePermission("supply_chain:lineage:read"))
	g.GET("/lineage/search", h.Search, mw.RequirePermission("supply_chain:lineage:read"))
}
