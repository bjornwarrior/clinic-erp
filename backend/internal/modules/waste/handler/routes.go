package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	purchrepo "github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	purchsvc "github.com/username/project-erp/backend/internal/modules/purchasing/service"
	"github.com/username/project-erp/backend/internal/modules/waste/repository"
	"github.com/username/project-erp/backend/internal/modules/waste/service"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires the waste module under /api/v1/waste.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
	svc := service.New(repository.New(db), purchsvc.New(purchrepo.New(db)))
	h := NewHandler(svc)
	g := v1.Group("/waste", mw.Authenticate)

	g.GET("/options", h.Options, mw.RequirePermission("waste:category:read"))
	g.GET("/categories", h.ListCategories, mw.RequirePermission("waste:category:read"))
	g.POST("/categories", h.SaveCategory, mw.RequirePermission("waste:category:manage"))
	g.PUT("/categories/:id", h.SaveCategory, mw.RequirePermission("waste:category:manage"))

	g.GET("/write-offs", h.ListWriteOffs, mw.RequirePermission("waste:write_off:read"))
	g.GET("/write-offs/batches", h.BatchOptions, mw.RequirePermission("waste:write_off:read"))
	g.GET("/write-offs/:id", h.GetWriteOff, mw.RequirePermission("waste:write_off:read"))
	g.POST("/write-offs", h.CreateWriteOff, mw.RequirePermission("waste:write_off:create"))
	g.PUT("/write-offs/:id", h.UpdateWriteOff, mw.RequirePermission("waste:write_off:create"))
	g.POST("/write-offs/:id/submit", h.SubmitWriteOff, mw.RequirePermission("waste:write_off:create"))
	g.POST("/write-offs/:id/approve", h.ApproveWriteOff, mw.RequirePermission("waste:write_off:approve"))
	g.POST("/write-offs/:id/reject", h.RejectWriteOff, mw.RequirePermission("waste:write_off:approve"))
	g.POST("/write-offs/:id/cancel", h.CancelWriteOff, mw.RequirePermission("waste:write_off:create"))

	g.GET("/clinical-logs", h.ListClinicalLogs, mw.RequirePermission("waste:log:read"))
	g.GET("/clinical-logs/:id", h.GetClinicalLog, mw.RequirePermission("waste:log:read"))
	g.POST("/clinical-logs", h.CreateClinicalLog, mw.RequirePermission("waste:log:create"))
	g.PUT("/clinical-logs/:id", h.UpdateClinicalLog, mw.RequirePermission("waste:log:create"))
	g.DELETE("/clinical-logs/:id", h.DeleteClinicalLog, mw.RequirePermission("waste:log:create"))

	g.GET("/manifests", h.ListManifests, mw.RequirePermission("waste:manifest:read"))
	g.GET("/manifests/available-logs", h.AvailableLogs, mw.RequirePermission("waste:manifest:create"))
	g.GET("/manifests/:id", h.GetManifest, mw.RequirePermission("waste:manifest:read"))
	g.POST("/manifests", h.CreateManifest, mw.RequirePermission("waste:manifest:create"))
	g.POST("/manifests/:id/handover", h.HandoverManifest, mw.RequirePermission("waste:manifest:handover"))
	g.POST("/manifests/:id/certify", h.CertifyManifest, mw.RequirePermission("waste:manifest:certify"))
	g.POST("/manifests/:id/cancel", h.CancelManifest, mw.RequirePermission("waste:manifest:create"))

	g.GET("/reconciliations", h.ListReconciliations, mw.RequirePermission("waste:reconciliation:read"))
	g.GET("/reconciliations/items", h.VialItems, mw.RequirePermission("waste:reconciliation:read"))
	g.GET("/reconciliations/expected-consumption", h.PreviewExpectedConsumption, mw.RequirePermission("waste:reconciliation:create"))
	g.GET("/reconciliations/:id", h.GetReconciliation, mw.RequirePermission("waste:reconciliation:read"))
	g.POST("/reconciliations", h.CreateReconciliation, mw.RequirePermission("waste:reconciliation:create"))

	g.GET("/audit-logs", h.ListAuditLogs, mw.RequirePermission("waste:audit:read"))
}
