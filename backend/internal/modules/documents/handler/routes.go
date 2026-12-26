package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/documents/provider"
	"github.com/username/project-erp/backend/internal/modules/documents/repository"
	"github.com/username/project-erp/backend/internal/modules/documents/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/storage"
)

func init() {
	iam.RegisterGeneratedResources(ResourceDefinitions())
}

// RegisterRoutes wires the document management API under /api/v1/documents and
// the isolated public verification endpoint under /api/v1/public/verify.
// It returns the document service so other modules can use it as the
// same-transaction snapshot revocation hook.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, stores ...storage.ObjectStorage) *service.Service {
	var store storage.ObjectStorage
	if len(stores) > 0 {
		store = stores[0]
	}
	if store == nil {
		if envStore, err := storage.NewFromEnv(); err == nil {
			store = envStore
		}
	}
	repo := repository.New(db)
	svc := service.New(repo, provider.NewRegistry(), mw, store)
	h := NewHandler(svc)

	// Public endpoint: strictly outside authentication/IAM middleware.
	v1.GET("/public/verify/:token", h.PublicVerify)

	g := v1.Group("/documents", mw.Authenticate)

	// Master template management.
	g.GET("/types", h.ListTypes, mw.RequirePermission("documents:template:read"))
	g.GET("/templates", h.ListTemplates, mw.RequirePermission("documents:template:read"))
	g.GET("/templates/:id", h.GetTemplate, mw.RequirePermission("documents:template:read"))
	g.POST("/templates", h.CreateTemplate, mw.RequirePermission("documents:template:manage"))
	g.POST("/templates/:id/duplicate", h.DuplicateTemplate, mw.RequirePermission("documents:template:manage"))
	g.PUT("/templates/:id", h.UpdateTemplate, mw.RequirePermission("documents:template:manage"))
	g.POST("/templates/:id/set-default", h.SetDefault, mw.RequirePermission("documents:template:manage"))
	g.POST("/templates/:id/restore-system-default", h.RestoreSystemDefault, mw.RequirePermission("documents:template:manage"))
	g.DELETE("/templates/:id", h.DeleteTemplate, mw.RequirePermission("documents:template:manage"))
	g.POST("/templates/:id/preview-sample", h.PreviewSample, mw.RequirePermission("documents:template:read"))

	// Fase 2A: signer AJAX search, signatory assignment and pending inbox.
	g.GET("/signers/search", h.SearchSigners)
	g.GET("/pending-signatures", h.ListPendingSignatures)
	g.PUT("/snapshots/:snapshotId/signatories/:slotKey", h.AssignSignatory)

	// Transactional document rendering, snapshots and access audit. Dynamic
	// per-type permissions and SELF_DEVICE/SHARED_DEVICE authorization are
	// enforced inside the service.
	g.GET("/:docType/:sourceRef/render", h.Render)
	g.GET("/:docType/:sourceRef/pdf", h.RenderPDF)
	g.POST("/:docType/:sourceRef/snapshot", h.Snapshot)
	g.POST("/:docType/:sourceRef/audit-access", h.AuditAccess)
	g.POST("/snapshots/:snapshotId/signatures", h.RecordSignature)
	g.GET("/signatures/:signatureId/image", h.GetSignatureImage)

	return svc
}
