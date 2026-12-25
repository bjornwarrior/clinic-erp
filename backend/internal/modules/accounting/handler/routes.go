package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/accounting/repository"
	"github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires the accounting read API under /api/v1/accounting.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
	svc := service.New(repository.New(db))
	h := NewHandler(svc)
	g := v1.Group("/accounting", mw.Authenticate)
	g.GET("/journals/by-source", h.JournalsBySource, mw.RequirePermission("accounting:journal:read"))
}
