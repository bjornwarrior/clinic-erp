package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

func (s *Service) ListValuation(ctx context.Context, f domain.ValuationFilter) (*domain.ValuationReport, error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	return s.repo.ListValuationReport(ctx, f)
}

func (s *Service) ListCostAdjustments(ctx context.Context, f domain.CostAdjustmentFilter, outletScope *int) (*PageResult[domain.CostAdjustmentRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListCostAdjustments(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.CostAdjustmentRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) CreateCostAdjustment(ctx context.Context, req domain.CostAdjustmentRequest, actorID string, outletScope *int) (string, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return "", err
	}
	itemType, err := normalizeItemRefs(req.ItemType, &req.ProductID, &req.IngredientID)
	if err != nil {
		return "", err
	}
	if req.Amount <= 0 {
		return "", fmt.Errorf("%w: nominal landed cost harus lebih dari 0", ErrInvalidRequest)
	}
	itemID := itemIDFor(itemType, req.ProductID, req.IngredientID)

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repo.ItemExists(ctx, tx, itemType, req.ProductID, req.IngredientID); err != nil {
		return "", err
	}
	var batchID *string
	if req.BatchID != nil && strings.TrimSpace(*req.BatchID) != "" {
		id := strings.TrimSpace(*req.BatchID)
		batch, err := s.repo.GetBatch(ctx, tx, id)
		if err != nil {
			return "", err
		}
		if batch.ItemType != itemType || !sameItemRef(batch.ProductID, batch.IngredientID, req.ProductID, req.IngredientID) {
			return "", fmt.Errorf("%w: batch tidak sesuai dengan item landed cost", ErrInvalidRequest)
		}
		batchID = &id
	}
	total, err := s.repo.DistributeLandedCost(ctx, tx, itemType, itemID, outletID, batchID, req.Amount)
	if err != nil {
		return "", err
	}
	perUnit := decimal.NewFromFloat(req.Amount).Div(decimal.NewFromFloat(total)).InexactFloat64()

	id, err := s.repo.InsertCostAdjustment(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, batchID,
		strings.ToUpper(strings.TrimSpace(req.AdjustmentType)), req.Amount, trimmedPtr(req.Notes), actorID)
	if err != nil {
		return "", err
	}
	batchNumber := ""
	if batchID != nil {
		if batch, err := s.repo.GetBatch(ctx, tx, *batchID); err == nil && batch != nil {
			batchNumber = batch.BatchNumber
		}
	}
	itemName, itemCode := s.itemAuditIdentity(ctx, tx, itemType, req.ProductID, req.IngredientID)
	if err := s.repo.InsertAudit(ctx, tx, "COST_ADJUSTMENT", id, "POSTED", &outletID, actorID, trimmedPtr(req.Notes),
		nil, auditIdentity(map[string]any{
			"item_type":   itemType,
			"item_id":     itemID,
			"batch_id":    batchID,
			"amount":      req.Amount,
			"per_unit":    perUnit,
			"total_layer": total,
			"adjustment":  req.AdjustmentType,
		}, "", batchNumber, itemName, itemCode)); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit landed cost: %w", err)
	}
	return id, nil
}

// ---------------------------------------------------------------------------
// Serial numbers
// ---------------------------------------------------------------------------
