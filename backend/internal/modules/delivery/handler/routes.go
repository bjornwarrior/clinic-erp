package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
	"github.com/username/project-erp/backend/internal/modules/delivery/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires the delivery module under /api/v1/delivery.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, revokers ...docrevoke.Revoker) {
	wasteSvc := wasteservice.New(wasterepository.New(db))
	inventoryTransfers := inventoryservice.New(inventoryrepository.New(db), wasteSvc)
	svc := service.New(repository.New(db), inventoryTransfers)
	if len(revokers) > 0 && revokers[0] != nil {
		svc.SetDocumentRevoker(revokers[0])
		inventoryTransfers.SetDocumentRevoker(revokers[0])
		wasteSvc.SetDocumentRevoker(revokers[0])
	}
	h := NewHandler(svc)
	g := v1.Group("/delivery", mw.Authenticate)

	g.GET("/options", h.Options, mw.RequirePermission("delivery:shipment:read"))
	g.GET("/references/search", h.SearchReferences, mw.RequirePermission("delivery:shipment:read"))
	g.GET("/references/:reference_type/:reference_id", h.GetReferenceDetail, mw.RequirePermission("delivery:shipment:read"))
	g.GET("/shipments", h.ListShipments, mw.RequirePermission("delivery:shipment:read"))
	g.GET("/shipments/:id", h.GetShipment, mw.RequirePermission("delivery:shipment:read"))
	g.POST("/shipments", h.CreateShipment, mw.RequirePermission("delivery:shipment:create"))
	g.POST("/shipments/:id/freight-costs", h.AddFreightCost, mw.RequirePermission("delivery:freight:manage"))
	g.POST("/shipments/:id/manifest", h.ManifestShipment, mw.RequirePermission("delivery:shipment:manifest"))
	g.POST("/shipments/:id/dispatch", h.DispatchShipment, mw.RequirePermission("delivery:shipment:dispatch"))
	g.POST("/shipments/:id/deliver", h.DeliverShipment, mw.RequirePermission("delivery:shipment:deliver"))
	g.POST("/shipments/:id/cancel", h.CancelShipment, mw.RequirePermission("delivery:shipment:cancel"))
	g.POST("/shipments/:id/preview-allocation", h.PreviewAllocation, mw.RequirePermission("delivery:shipment:read"))
	g.POST("/shipments/:id/apply-allocation", h.ApplyAllocation, mw.RequirePermission("delivery:allocation:manage"))
	g.GET("/audit-logs", h.ListAuditLogs, mw.RequirePermission("delivery:audit:read"))
}
