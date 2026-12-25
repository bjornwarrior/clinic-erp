package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	"github.com/username/project-erp/backend/internal/modules/purchasing/service"
	wasterepo "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wastesvc "github.com/username/project-erp/backend/internal/modules/waste/service"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires every purchasing MVP-1 endpoint under /api/v1/purchasing.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, revokers ...docrevoke.Revoker) {
	wasteSvc := wastesvc.New(wasterepo.New(db))
	svc := service.New(repository.New(db), wasteSvc)
	if len(revokers) > 0 && revokers[0] != nil {
		svc.SetDocumentRevoker(revokers[0])
		wasteSvc.SetDocumentRevoker(revokers[0])
	}
	h := NewHandler(svc)

	g := v1.Group("/purchasing", mw.Authenticate)

	g.GET("/options", h.Options, mw.RequirePermission("purchasing:request:read"))

	// --- Purchase Requests ---------------------------------------------------
	g.GET("/requests", h.ListPurchaseRequests, mw.RequirePermission("purchasing:request:read"))
	g.GET("/requests/approved", h.ApprovedPurchaseRequests, mw.RequirePermission("purchasing:order:create"))
	g.GET("/requests/:id", h.GetPurchaseRequest, mw.RequirePermission("purchasing:request:read"))
	g.POST("/requests", h.CreatePurchaseRequest, mw.RequirePermission("purchasing:request:create"))
	g.PUT("/requests/:id", h.UpdatePurchaseRequest, mw.RequirePermission("purchasing:request:create"))
	g.POST("/requests/:id/submit", h.SubmitPurchaseRequest, mw.RequirePermission("purchasing:request:create"))
	g.POST("/requests/:id/approve-level-1", h.ApprovePurchaseRequestLevel1, mw.RequirePermission("purchasing:request:approve_l1"))
	g.POST("/requests/:id/approve-level-2", h.ApprovePurchaseRequestLevel2, mw.RequirePermission("purchasing:request:approve_l2"))
	g.POST("/requests/:id/reject", h.RejectPurchaseRequest, mw.RequirePermission("purchasing:request:approve_l1"))
	g.POST("/requests/:id/cancel", h.CancelPurchaseRequest, mw.RequirePermission("purchasing:request:create"))

	// --- Purchase Orders -----------------------------------------------------
	g.GET("/orders", h.ListPurchaseOrders, mw.RequirePermission("purchasing:order:read"))
	g.GET("/orders/available", h.AvailablePurchaseOrders, mw.RequirePermission("purchasing:receipt:create"))
	g.GET("/orders/:id", h.GetPurchaseOrder, mw.RequirePermission("purchasing:order:read"))
	g.POST("/orders", h.CreatePurchaseOrder, mw.RequirePermission("purchasing:order:create"))
	g.PUT("/orders/:id", h.UpdatePurchaseOrder, mw.RequirePermission("purchasing:order:create"))
	g.POST("/orders/:id/submit", h.SubmitPurchaseOrder, mw.RequirePermission("purchasing:order:create"))
	g.POST("/orders/:id/approve", h.ApprovePurchaseOrder, mw.RequirePermission("purchasing:order:approve"))
	g.POST("/orders/:id/cancel", h.CancelPurchaseOrder, mw.RequirePermission("purchasing:order:approve"))
	g.POST("/orders/:id/close", h.ClosePurchaseOrder, mw.RequirePermission("purchasing:order:approve"))

	// --- Goods Receipts ------------------------------------------------------
	g.GET("/receipts", h.ListGoodsReceipts, mw.RequirePermission("purchasing:receipt:read"))
	g.GET("/receipts/returnable", h.ReturnableGoodsReceipts, mw.RequirePermission("purchasing:return:create"))
	g.GET("/receipts/:id", h.GetGoodsReceipt, mw.RequirePermission("purchasing:receipt:read"))
	g.POST("/receipts/preview-allocation", h.PreviewGoodsReceiptAllocation, mw.RequirePermission("purchasing:receipt:create"))
	g.POST("/receipts", h.CreateGoodsReceipt, mw.RequirePermission("purchasing:receipt:create"))
	g.POST("/receipts/:id/post", h.PostGoodsReceipt, mw.RequirePermission("purchasing:receipt:post"))
	g.POST("/receipts/:id/destroy-on-site", h.DestroyOnSite, mw.RequireAnyPermission("purchasing:receipt:update", "waste:write_off:create"))
	g.POST("/receipts/:id/cancel", h.CancelGoodsReceipt, mw.RequirePermission("purchasing:receipt:create"))

	// --- Vendor Bills & Three-Way Matching -----------------------------------
	g.GET("/bills", h.ListVendorBills, mw.RequirePermission("purchasing:bill:read"))
	g.GET("/bills/options", h.BillingOptions, mw.RequirePermission("purchasing:bill:create"))
	g.GET("/bills/search-for-return", h.SearchBillsForReturn, mw.RequirePermission("purchasing:return:create"))
	g.GET("/bills/:id", h.GetVendorBill, mw.RequirePermission("purchasing:bill:read"))
	g.POST("/bills", h.CreateVendorBill, mw.RequirePermission("purchasing:bill:create"))
	g.POST("/bills/:id/cancel", h.CancelVendorBill, mw.RequirePermission("purchasing:bill:create"))
	g.POST("/bills/:id/rematch", h.RematchVendorBill, mw.RequirePermission("purchasing:bill:create"))
	g.POST("/bills/:id/force-approve", h.ForceApproveVendorBill, mw.RequirePermission("purchasing:bill:force_approve"))
	g.GET("/bills/:id/payments", h.ListVendorBillPayments, mw.RequirePermission("purchasing:bill:read"))
	g.POST("/bills/:id/payments", h.CreateVendorBillPayment, mw.RequirePermission("purchasing:bill_payment:create"))
	g.POST("/bills/:id/payments/:payment_id/void", h.VoidVendorBillPayment, mw.RequirePermission("purchasing:bill_payment:void"))

	// --- Debit Notes / Purchase Returns --------------------------------------
	g.GET("/returns", h.ListDebitNotes, mw.RequirePermission("purchasing:return:read"))
	g.GET("/returns/:id", h.GetDebitNote, mw.RequirePermission("purchasing:return:read"))
	g.POST("/returns", h.CreateDebitNote, mw.RequirePermission("purchasing:return:create"))
	g.POST("/returns/:id/issue", h.IssueDebitNote, mw.RequirePermission("purchasing:return:approve"))
	g.POST("/returns/:id/accept", h.AcceptDebitNote, mw.RequirePermission("purchasing:return:approve"))
	g.POST("/returns/:id/dispute", h.DisputeDebitNote, mw.RequirePermission("purchasing:return:approve"))
	g.POST("/returns/:id/reject", h.RejectDebitNote, mw.RequirePermission("purchasing:return:approve"))

	// --- Audit trail ---------------------------------------------------------
	g.GET("/audit-logs", h.ListAuditLogs, mw.RequirePermission("purchasing:audit:read"))

	// --- Sprint 3.3: Vendor discount rules (4 categories) ---------------------
	g.GET("/discounts/options", h.VendorDiscountOptions, mw.RequirePermission("purchasing:discount:read"))
	g.GET("/discounts", h.ListVendorDiscountRules, mw.RequirePermission("purchasing:discount:read"))
	g.GET("/discounts/:id", h.GetVendorDiscountRule, mw.RequirePermission("purchasing:discount:read"))
	g.POST("/discounts", h.CreateVendorDiscountRule, mw.RequirePermission("purchasing:discount:create"))
	g.PUT("/discounts/:id", h.UpdateVendorDiscountRule, mw.RequirePermission("purchasing:discount:create"))
	g.POST("/discounts/:id/toggle", h.ToggleVendorDiscountRule, mw.RequirePermission("purchasing:discount:toggle"))

	// --- Sprint 3.3: FIFO auto-draft distribution & branch re-prioritisation --
	g.GET("/orders/:id/auto-draft-distribution", h.GetAutoDraftDistribution, mw.RequirePermission("purchasing:order:read"))
	g.POST("/orders/:id/auto-draft-distribution/reprioritize", h.ReprioritizeAutoDraftDistribution, mw.RequirePermission("inventory:transfer:approve"))
}
