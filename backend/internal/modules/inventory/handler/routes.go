package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
	"github.com/username/project-erp/backend/internal/modules/inventory/service"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires every Sprint 3.1 inventory endpoint under /api/v1/inventory.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
	svc := service.New(repository.New(db))
	h := NewHandler(svc)

	g := v1.Group("/inventory", mw.Authenticate)

	g.GET("/options", h.Options, mw.RequirePermission("inventory:stock:read"))

	g.GET("/stocks", h.ListStocks, mw.RequirePermission("inventory:stock:read"))
	g.POST("/stocks/opening-balance", h.OpeningBalance, mw.RequirePermission("inventory:stock:adjust"))
	g.PATCH("/stocks/:id/reorder-point", h.SetReorderPoint, mw.RequirePermission("inventory:stock:adjust"))

	g.GET("/items/search", h.SearchItems, mw.RequirePermission("inventory:stock:read"))

	g.GET("/batches", h.ListBatches, mw.RequirePermission("inventory:batch:read"))
	g.POST("/batches/:id/quarantine", h.SetBatchQuarantine, mw.RequirePermission("inventory:batch:manage"))

	g.GET("/movements", h.ListMovements, mw.RequirePermission("inventory:movement:read"))
	g.POST("/movements", h.CreateMovement, mw.RequirePermission("inventory:movement:create"))
	g.POST("/fefo/preview", h.PreviewFEFO, mw.RequirePermission("inventory:movement:read"))

	g.GET("/audit-logs", h.ListAuditLogs, mw.RequirePermission("inventory:audit:read"))
}
