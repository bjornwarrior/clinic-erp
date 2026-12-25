package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
	"github.com/username/project-erp/backend/internal/modules/inventory/service"
	wasterepo "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wastesvc "github.com/username/project-erp/backend/internal/modules/waste/service"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires every Sprint 3.1 inventory endpoint under /api/v1/inventory.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, revokers ...docrevoke.Revoker) {
	wasteSvc := wastesvc.New(wasterepo.New(db))
	svc := service.New(repository.New(db), wasteSvc)
	if len(revokers) > 0 && revokers[0] != nil {
		svc.SetDocumentRevoker(revokers[0])
		wasteSvc.SetDocumentRevoker(revokers[0])
	}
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

	// --- Sprint 3.2: Reservations (Real ATP) ---------------------------------
	g.GET("/reservations", h.ListReservations, mw.RequirePermission("inventory:stock:read"))
	g.POST("/reservations", h.CreateReservation, mw.RequirePermission("inventory:reservation:manage"))
	g.POST("/reservations/:id/release", h.ReleaseReservation, mw.RequirePermission("inventory:reservation:manage"))

	// --- Sprint 3.2: Inter-branch transfers ----------------------------------
	g.GET("/couriers", h.ListCouriers, mw.RequirePermission("inventory:transfer:read"))
	g.GET("/transfers", h.ListTransfers, mw.RequirePermission("inventory:transfer:read"))
	g.GET("/transfers/:id", h.GetTransfer, mw.RequirePermission("inventory:transfer:read"))
	g.POST("/transfers", h.CreateTransfer, mw.RequirePermission("inventory:transfer:request"))
	g.POST("/transfers/:id/approve", h.ApproveTransfer, mw.RequirePermission("inventory:transfer:approve"))
	g.POST("/transfers/:id/ship", h.ShipTransfer, mw.RequirePermission("inventory:transfer:request"))
	g.POST("/transfers/:id/receive", h.ReceiveTransfer, mw.RequirePermission("inventory:transfer:request"))
	g.POST("/transfers/:id/cancel", h.CancelTransfer, mw.RequirePermission("inventory:transfer:request"))
	g.POST("/transfers/:id/reject", h.RejectTransfer, mw.RequirePermission("inventory:transfer:approve"))

	// --- Sprint 3.2: Stock opname & adjustments -------------------------------
	g.GET("/opname", h.ListStockCounts, mw.RequirePermission("inventory:opname:manage"))
	g.GET("/opname/:id", h.GetStockCount, mw.RequirePermission("inventory:opname:manage"))
	g.POST("/opname", h.CreateStockCount, mw.RequirePermission("inventory:opname:manage"))
	g.PUT("/opname/:id/items", h.UpdateStockCountItems, mw.RequirePermission("inventory:opname:manage"))
	g.POST("/opname/:id/submit", h.SubmitStockCount, mw.RequirePermission("inventory:opname:manage"))

	g.GET("/adjustments", h.ListAdjustments, mw.RequirePermission("inventory:opname:manage"))
	g.GET("/adjustments/:id", h.GetAdjustment, mw.RequirePermission("inventory:opname:manage"))
	g.POST("/adjustments", h.CreateAdjustment, mw.RequirePermission("inventory:opname:manage"))
	g.POST("/adjustments/:id/post", h.PostAdjustment, mw.RequirePermission("inventory:opname:approve"))

	// --- Sprint 3.2: Valuation & landed cost ----------------------------------
	g.GET("/valuation", h.ListValuation, mw.RequirePermission("inventory:valuation:read"))
	g.GET("/cost-adjustments", h.ListCostAdjustments, mw.RequirePermission("inventory:valuation:read"))
	g.POST("/cost-adjustments", h.CreateCostAdjustment, mw.RequirePermission("inventory:valuation:adjust"))

	// --- Sprint 3.2: Serial numbers & offline delta sync ----------------------
	g.GET("/serial-numbers", h.ListSerialNumbers, mw.RequirePermission("inventory:batch:read"))
	g.POST("/serial-numbers", h.CreateSerialNumber, mw.RequirePermission("inventory:batch:manage"))
	g.PATCH("/serial-numbers/:id", h.UpdateSerialNumber, mw.RequirePermission("inventory:batch:manage"))
	g.POST("/sync/deltas", h.SyncDeltas, mw.RequirePermission("inventory:movement:create"))

	// --- Sprint 3.3: Item Request (permintaan barang cabang) ------------------
	g.GET("/item-requests/options", h.ItemRequestOptions, mw.RequirePermission("inventory:item_request:read"))
	g.GET("/item-requests", h.ListItemRequests, mw.RequirePermission("inventory:item_request:read"))
	g.GET("/item-requests/triage", h.ListTriageLines, mw.RequirePermission("inventory:item_request:triage"))
	g.GET("/item-requests/triage/device-units", h.ListTriageDeviceUnits, mw.RequirePermission("inventory:item_request:triage"))
	g.GET("/item-requests/convertible-lines", h.ListConvertibleItemRequestLines, mw.RequirePermission("inventory:item_request:triage"))
	g.POST("/item-requests/bulk/purchase-request", h.BulkTriagePurchaseRequests, mw.RequirePermission("inventory:item_request:triage"))
	g.POST("/item-requests/bulk/transfer", h.BulkTriageTransfers, mw.RequirePermission("inventory:item_request:triage"))
	g.GET("/item-requests/:id", h.GetItemRequest, mw.RequirePermission("inventory:item_request:read"))
	g.POST("/item-requests", h.CreateItemRequest, mw.RequirePermission("inventory:item_request:create"))
	g.POST("/item-requests/:id/submit", h.SubmitItemRequest, mw.RequirePermission("inventory:item_request:create"))
	g.POST("/item-requests/:id/validate", h.ValidateItemRequest, mw.RequirePermission("inventory:item_request:validate"))
	g.POST("/item-requests/:id/approve", h.ApproveItemRequest, mw.RequirePermission("inventory:item_request:approve"))
	g.POST("/item-requests/:id/reject", h.RejectItemRequest, mw.RequirePermission("inventory:item_request:approve"))
	g.POST("/item-requests/:id/cancel", h.CancelItemRequest, mw.RequirePermission("inventory:item_request:create"))
	g.POST("/item-requests/:id/forward", h.ForwardItemRequest, mw.RequirePermission("inventory:item_request:forward"))
	g.POST("/item-requests/:id/fulfill", h.FulfillItemRequest, mw.RequirePermission("inventory:item_request:fulfill_transfer"))
}
