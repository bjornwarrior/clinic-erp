package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// deterministicSourceID generates a stable UUID for offline deltas that omit a
// document id, so the unique idempotency index still applies.
func deterministicSourceID(syncBatchID, sourceType, itemType string, itemID int) string {
	seed := fmt.Sprintf("%s|%s|%s|%d", syncBatchID, sourceType, itemType, itemID)
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String()
}

func (s *Service) SyncDeltas(ctx context.Context, req domain.SyncDeltaRequest, actorID string) (*domain.SyncDeltaResult, error) {
	if strings.TrimSpace(req.SyncBatchID) == "" {
		return nil, fmt.Errorf("%w: sync batch wajib diisi", ErrInvalidRequest)
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu delta", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result := &domain.SyncDeltaResult{SyncBatchID: req.SyncBatchID, Status: "ALREADY_APPLIED"}
	for _, raw := range req.Items {
		item := raw
		itemType, err := normalizeItemRefs(item.ItemType, &item.ProductID, &item.IngredientID)
		if err != nil {
			return nil, err
		}
		if item.DeltaQuantity == 0 {
			result.Skipped++
			continue
		}
		if err := s.repo.ItemExists(ctx, tx, itemType, item.ProductID, item.IngredientID); err != nil {
			return nil, err
		}
		itemID := itemIDFor(itemType, item.ProductID, item.IngredientID)
		sourceID := ""
		if item.SourceID != nil && strings.TrimSpace(*item.SourceID) != "" {
			sourceID = strings.TrimSpace(*item.SourceID)
		} else {
			sourceID = deterministicSourceID(req.SyncBatchID, strings.ToUpper(item.SourceType), itemType, itemID)
		}
		var batchID *string
		if item.BatchID != nil && strings.TrimSpace(*item.BatchID) != "" {
			id := strings.TrimSpace(*item.BatchID)
			if err := s.repo.BatchExists(ctx, tx, id); err != nil {
				return nil, err
			}
			batchID = &id
		}
		fresh, err := s.repo.InsertSyncDelta(ctx, tx, req.SyncBatchID, sourceID, itemType, item.ProductID, item.IngredientID,
			req.OutletID, item.DeltaQuantity, strings.ToUpper(strings.TrimSpace(item.SourceType)), batchID)
		if err != nil {
			return nil, err
		}
		if !fresh {
			result.AlreadyApplied++
			continue
		}
		if err := s.repo.EnsureStockRow(ctx, tx, itemType, item.ProductID, item.IngredientID, req.OutletID, "MAIN", nil); err != nil {
			return nil, err
		}
		if item.DeltaQuantity > 0 {
			delta := item.DeltaQuantity
			targetBatch := batchID
			if targetBatch == nil {
				created, err := s.repo.UpsertBatch(ctx, tx, itemType, item.ProductID, item.IngredientID,
					strings.ToUpper("SYNC-"+req.SyncBatchID), nil, nil, nil, 0)
				if err != nil {
					return nil, err
				}
				targetBatch = &created
			}
			if err := s.repo.AddBatchStock(ctx, tx, *targetBatch, req.OutletID, delta); err != nil {
				return nil, err
			}
			if err := s.repo.AddStock(ctx, tx, itemType, item.ProductID, item.IngredientID, req.OutletID, "MAIN", delta); err != nil {
				return nil, err
			}
			receivedAt := time.Now()
			if err := s.repo.InsertValuationLayer(ctx, tx, itemType, item.ProductID, item.IngredientID, req.OutletID,
				targetBatch, delta, 0, "FIFO", &receivedAt); err != nil {
				return nil, err
			}
		} else {
			qty := -item.DeltaQuantity
			if batchID != nil {
				available, err := s.repo.LockBatchStock(ctx, tx, *batchID, req.OutletID)
				if err != nil {
					return nil, err
				}
				if available+1e-9 < qty {
					return nil, fmt.Errorf("%w: batch hanya tersedia %.4f", ErrInsufficientStock, available)
				}
				if err := s.repo.AddBatchStock(ctx, tx, *batchID, req.OutletID, -qty); err != nil {
					return nil, err
				}
			} else {
				lots, err := s.repo.LockFEFOLots(ctx, tx, itemType, item.ProductID, item.IngredientID, req.OutletID, "MAIN")
				if err != nil {
					return nil, err
				}
				remaining := qty
				for _, lot := range lots {
					if remaining <= 1e-9 {
						break
					}
					take := lot.Quantity
					if take > remaining {
						take = remaining
					}
					if err := s.repo.AddBatchStock(ctx, tx, lot.BatchID, req.OutletID, -take); err != nil {
						return nil, err
					}
					remaining -= take
				}
				if remaining > 1e-9 {
					return nil, fmt.Errorf("%w: kekurangan %.4f untuk sinkronisasi", ErrInsufficientStock, remaining)
				}
			}
			if err := s.repo.AddStock(ctx, tx, itemType, item.ProductID, item.IngredientID, req.OutletID, "MAIN", -qty); err != nil {
				return nil, err
			}
		}
		result.Applied++
	}
	if result.Applied > 0 {
		result.Status = "APPLIED"
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit sinkronisasi delta: %w", err)
	}
	return result, nil
}
