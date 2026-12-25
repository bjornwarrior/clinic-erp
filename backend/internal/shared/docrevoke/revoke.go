// Package docrevoke defines the cross-module contract for revoking digital
// document snapshots inside the same database transaction (DBTX) as the
// cancelling/voiding business mutation.
package docrevoke

import (
	"context"

	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// Revoker is implemented by the documents service.
type Revoker interface {
	RevokeSnapshot(ctx context.Context, tx dbtx.DBTX, docType, sourceRef, reason, actorID string) error
}
