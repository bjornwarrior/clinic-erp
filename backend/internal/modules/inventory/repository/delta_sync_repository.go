package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// InsertSyncDelta returns true when the delta was inserted for the first time.
func (r *Repository) InsertSyncDelta(ctx context.Context, exec DBTX, syncBatchID, sourceID, itemType string, productID, ingredientID *int, outletID int, delta float64, sourceType string, batchID *string) (bool, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_deltas
		(item_type, product_id, ingredient_id, outlet_id, delta_quantity, source_type, source_id, batch_id, sync_batch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8::uuid, $9)
		ON CONFLICT (sync_batch_id, source_id, COALESCE(product_id, ingredient_id)) WHERE sync_batch_id IS NOT NULL
		DO NOTHING RETURNING id::text`,
		itemType, productID, ingredientID, outletID, delta, sourceType, sourceID, batchID, syncBatchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("simpan delta offline: %w", err)
	}
	return true, nil
}
