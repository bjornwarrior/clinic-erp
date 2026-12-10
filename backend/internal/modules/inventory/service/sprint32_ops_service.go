package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// ---------------------------------------------------------------------------
// Stock opname
// ---------------------------------------------------------------------------

func (s *Service) ListStockCounts(ctx context.Context, f domain.StockCountFilter, outletScope *int) (*PageResult[domain.StockCountRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListStockCounts(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.StockCountRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) GetStockCount(ctx context.Context, id string) (*domain.StockCountRow, error) {
	return s.repo.GetStockCount(ctx, nil, id, false)
}

func (s *Service) CreateStockCount(ctx context.Context, req domain.StockCountCreateRequest, actorID string, outletScope *int) (*domain.StockCountRow, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	req.CountType = strings.ToUpper(strings.TrimSpace(req.CountType))
	req.ItemType = strings.ToUpper(strings.TrimSpace(req.ItemType))
	location := ""
	if req.LocationCode != nil {
		location = strings.ToUpper(strings.TrimSpace(*req.LocationCode))
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	number := movementNumber("OPN")
	countID, err := s.repo.InsertStockCount(ctx, tx, number, outletID, req.CountType, trimmedPtr(req.LocationCode),
		req.ScheduledDate, &actorID, trimmedPtr(req.Notes))
	if err != nil {
		return nil, err
	}
	batches, err := s.repo.SnapshotBatches(ctx, tx, outletID, req.ItemType, location)
	if err != nil {
		return nil, err
	}
	if len(batches) == 0 {
		return nil, fmt.Errorf("%w: tidak ada saldo batch aktif untuk dihitung", ErrInvalidRequest)
	}
	for _, b := range batches {
		if err := s.repo.InsertStockCountItem(ctx, tx, countID, b.ItemType, b.ProductID, b.IngredientID,
			&b.BatchID, b.Quantity, b.UnitCost); err != nil {
			return nil, err
		}
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", countID, "CREATED", &outletID, actorID, trimmedPtr(req.Notes),
		nil, map[string]any{
			"count_number": number,
			"count_type":   req.CountType,
			"line_count":   len(batches),
			"status":       "IN_PROGRESS",
		}); err != nil {
		return nil, err
	}
	if err := s.repo.SetStockCountStatus(ctx, tx, countID, "IN_PROGRESS", nil); err != nil {
		return nil, err
	}

	result, err := s.repo.GetStockCount(ctx, tx, countID, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit sesi opname: %w", err)
	}
	return result, nil
}

func (s *Service) UpdateStockCountItems(ctx context.Context, id string, req domain.StockCountUpdateRequest, actorID string) (*domain.StockCountRow, error) {
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu baris hitung fisik", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	count, err := s.repo.GetStockCount(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if count.Status != "IN_PROGRESS" && count.Status != "DRAFT" {
		return nil, fmt.Errorf("%w: sesi opname berstatus %s tidak dapat diubah", ErrInvalidRequest, count.Status)
	}
	byID := map[string]domain.StockCountItem{}
	for _, it := range count.Items {
		byID[it.ID] = it
	}
	updated := make([]map[string]any, 0, len(req.Items))
	for _, raw := range req.Items {
		line, ok := byID[raw.ID]
		if !ok {
			return nil, fmt.Errorf("%w: baris opname tidak ditemukan", ErrNotFound)
		}
		qty := raw.PhysicalQty
		if qty < 0 {
			return nil, fmt.Errorf("%w: hitung fisik tidak boleh negatif", ErrInvalidRequest)
		}
		if err := applyInputUnit(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, raw.InputUnitID, &qty, nil); err != nil {
			return nil, err
		}
		if _, err := s.repo.UpdateStockCountItemPhysical(ctx, tx, raw.ID, qty, trimmedPtr(raw.Note)); err != nil {
			return nil, err
		}
		updated = append(updated, map[string]any{"id": raw.ID, "physical_qty": qty, "system_qty": line.SystemQty})
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "UPDATED", &count.OutletID, actorID, nil,
		map[string]any{"status": count.Status}, map[string]any{"updated_lines": updated}); err != nil {
		return nil, err
	}
	result, err := s.repo.GetStockCount(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit hitung fisik: %w", err)
	}
	return result, nil
}

func (s *Service) SubmitStockCount(ctx context.Context, id, actorID string) (*domain.StockCountRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	count, err := s.repo.GetStockCount(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if count.Status != "IN_PROGRESS" && count.Status != "DRAFT" {
		return nil, fmt.Errorf("%w: sesi opname berstatus %s tidak dapat difinalisasi", ErrInvalidRequest, count.Status)
	}
	variances, err := s.repo.ListCountVariances(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if len(variances) == 0 {
		if err := s.repo.SetStockCountStatus(ctx, tx, id, "RECONCILED", &actorID); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "POSTED", &count.OutletID, actorID, strPtr("Seluruh selisih nol"),
			map[string]any{"status": count.Status}, map[string]any{"status": "RECONCILED", "variance_lines": 0}); err != nil {
			return nil, err
		}
	} else {
		number := movementNumber("ADJ")
		adjustmentID, err := s.repo.InsertAdjustment(ctx, tx, number, count.OutletID, "OPNAME_VARIANCE", &id,
			fmt.Sprintf("Berita acara selisih opname %s", count.CountNumber), actorID)
		if err != nil {
			return nil, err
		}
		for _, v := range variances {
			if err := s.repo.InsertAdjustmentItem(ctx, tx, adjustmentID, v.ItemType, v.ProductID, v.IngredientID,
				v.BatchID, v.VarianceQty, v.UnitCost, nil); err != nil {
				return nil, err
			}
		}
		if err := s.repo.SetStockCountStatus(ctx, tx, id, "DIFFERENCE_FOUND", &actorID); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "APPROVED", &count.OutletID, actorID, nil,
			map[string]any{"status": count.Status},
			map[string]any{"status": "DIFFERENCE_FOUND", "adjustment_number": number, "variance_lines": len(variances)}); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", adjustmentID, "CREATED", &count.OutletID, actorID, nil,
			nil, map[string]any{"adjustment_number": number, "adjustment_type": "OPNAME_VARIANCE", "stock_count_id": id}); err != nil {
			return nil, err
		}
	}

	result, err := s.repo.GetStockCount(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit finalisasi opname: %w", err)
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Stock adjustments
// ---------------------------------------------------------------------------

func (s *Service) ListAdjustments(ctx context.Context, f domain.AdjustmentFilter, outletScope *int) (*PageResult[domain.AdjustmentRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListAdjustments(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.AdjustmentRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) GetAdjustment(ctx context.Context, id string) (*domain.AdjustmentRow, error) {
	return s.repo.GetAdjustment(ctx, nil, id, false)
}

func (s *Service) CreateAdjustment(ctx context.Context, req domain.AdjustmentCreateRequest, actorID string, outletScope *int) (*domain.AdjustmentRow, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu item penyesuaian", ErrInvalidRequest)
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, fmt.Errorf("%w: alasan penyesuaian wajib diisi", ErrInvalidRequest)
	}
	adjType := strings.ToUpper(strings.TrimSpace(req.AdjustmentType))

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	number := movementNumber("ADJ")
	adjID, err := s.repo.InsertAdjustment(ctx, tx, number, outletID, adjType, nil, strings.TrimSpace(req.Reason), actorID)
	if err != nil {
		return nil, err
	}
	for _, raw := range req.Items {
		item := raw
		itemType, err := normalizeItemRefs(item.ItemType, &item.ProductID, &item.IngredientID)
		if err != nil {
			return nil, err
		}
		if item.QuantityDelta == 0 {
			return nil, fmt.Errorf("%w: selisih kuantitas tidak boleh nol", ErrInvalidRequest)
		}
		if err := s.repo.ItemExists(ctx, tx, itemType, item.ProductID, item.IngredientID); err != nil {
			return nil, err
		}
		if item.BatchID != nil && strings.TrimSpace(*item.BatchID) != "" {
			batchID := strings.TrimSpace(*item.BatchID)
			batch, err := s.repo.GetBatch(ctx, tx, batchID)
			if err != nil {
				return nil, err
			}
			if batch.ItemType != itemType {
				return nil, fmt.Errorf("%w: batch tidak sesuai dengan tipe item", ErrInvalidRequest)
			}
			item.BatchID = &batchID
		} else {
			item.BatchID = nil
		}
		if err := s.repo.InsertAdjustmentItem(ctx, tx, adjID, itemType, item.ProductID, item.IngredientID,
			item.BatchID, item.QuantityDelta, item.UnitCost, trimmedPtr(item.Note)); err != nil {
			return nil, err
		}
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", adjID, "CREATED", &outletID, actorID, &req.Reason,
		nil, map[string]any{"adjustment_number": number, "adjustment_type": adjType, "line_count": len(req.Items)}); err != nil {
		return nil, err
	}

	result, err := s.repo.GetAdjustment(ctx, tx, adjID, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit penyesuaian stok: %w", err)
	}
	return result, nil
}

func (s *Service) PostAdjustment(ctx context.Context, id, actorID string) (*domain.AdjustmentRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	adj, err := s.repo.GetAdjustment(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if adj.Status != "DRAFT" {
		return nil, fmt.Errorf("%w: penyesuaian berstatus %s tidak dapat diposting", ErrInvalidRequest, adj.Status)
	}
	if len(adj.Items) == 0 {
		return nil, fmt.Errorf("%w: penyesuaian tidak memiliki item", ErrInvalidRequest)
	}

	movementType := "ADJUSTMENT"
	sourceType := "ADJUSTMENT"
	if adj.AdjustmentType == "OPNAME_VARIANCE" {
		movementType = "OPNAME"
		sourceType = "OPNAME"
	}
	movementID, err := s.repo.InsertMovement(ctx, tx, movementNumber("ADJP"), nil, adj.OutletID, movementType,
		strPtr("ADJUSTMENT"), &adj.AdjustmentNumber, &adj.Reason, actorID)
	if err != nil {
		return nil, err
	}

	beforeValue := 0.0
	afterValue := 0.0
	for _, line := range adj.Items {
		itemID := itemIDFor(line.ItemType, line.ProductID, line.IngredientID)
		if err := s.repo.EnsureStockRow(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, adj.OutletID, "MAIN", nil); err != nil {
			return nil, err
		}
		unitCost := 0.0
		if line.UnitCost != nil {
			unitCost = *line.UnitCost
		}

		if line.QuantityDelta > 0 {
			delta := line.QuantityDelta
			batchID := ""
			if line.BatchID != nil && strings.TrimSpace(*line.BatchID) != "" {
				batchID = strings.TrimSpace(*line.BatchID)
				if _, err := s.repo.GetBatch(ctx, tx, batchID); err != nil {
					return nil, err
				}
			} else {
				created, err := s.repo.UpsertBatch(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
					strings.ToUpper(movementNumber("ADJ")), nil, nil, nil, 0)
				if err != nil {
					return nil, err
				}
				batchID = created
			}
			if err := s.repo.AddBatchStock(ctx, tx, batchID, adj.OutletID, delta); err != nil {
				return nil, err
			}
			if err := s.repo.AddStock(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, adj.OutletID, "MAIN", delta); err != nil {
				return nil, err
			}
			receivedAt := time.Now()
			if err := s.repo.InsertValuationLayer(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
				adj.OutletID, &batchID, delta, unitCost, "FIFO", &receivedAt); err != nil {
				return nil, err
			}
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				delta, &unitCost, &batchID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertDelta(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				adj.OutletID, delta, sourceType, &batchID); err != nil {
				return nil, err
			}
			afterValue += delta * unitCost
			continue
		}

		qty := -line.QuantityDelta
		type allocation struct {
			batchID  string
			quantity float64
		}
		allocations := make([]allocation, 0)
		remaining := qty
		if line.BatchID != nil && strings.TrimSpace(*line.BatchID) != "" {
			batchID := strings.TrimSpace(*line.BatchID)
			available, err := s.repo.LockBatchStock(ctx, tx, batchID, adj.OutletID)
			if err != nil {
				return nil, err
			}
			if available+1e-9 < remaining {
				return nil, fmt.Errorf("%w: batch hanya tersedia %.4f", ErrInsufficientStock, available)
			}
			allocations = append(allocations, allocation{batchID: batchID, quantity: remaining})
			remaining = 0
		} else {
			lots, err := s.repo.LockFEFOLots(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, adj.OutletID, "MAIN")
			if err != nil {
				return nil, err
			}
			for _, lot := range lots {
				if remaining <= 1e-9 {
					break
				}
				take := lot.Quantity
				if take > remaining {
					take = remaining
				}
				allocations = append(allocations, allocation{batchID: lot.BatchID, quantity: take})
				remaining -= take
			}
		}
		if remaining > 1e-9 {
			return nil, fmt.Errorf("%w: kekurangan %.4f untuk penyesuaian", ErrInsufficientStock, remaining)
		}
		for _, a := range allocations {
			if err := s.repo.AddBatchStock(ctx, tx, a.batchID, adj.OutletID, -a.quantity); err != nil {
				return nil, err
			}
			actualCost, err := s.repo.ConsumeValuationLayers(ctx, tx, line.ItemType, itemID, adj.OutletID, a.quantity, "FIFO")
			if err != nil {
				return nil, err
			}
			cost := actualCost
			batchID := a.batchID
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				a.quantity, &cost, &batchID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertDelta(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				adj.OutletID, -a.quantity, sourceType, &batchID); err != nil {
				return nil, err
			}
			beforeValue += a.quantity * cost
		}
		if err := s.repo.AddStock(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, adj.OutletID, "MAIN", -qty); err != nil {
			return nil, err
		}
	}

	if err := s.repo.SetAdjustmentPosted(ctx, tx, id, actorID); err != nil {
		return nil, err
	}
	if adj.StockCountID != nil && strings.TrimSpace(*adj.StockCountID) != "" {
		if err := s.repo.SetStockCountStatus(ctx, tx, *adj.StockCountID, "RECONCILED", &actorID); err != nil {
			return nil, err
		}
	}
	newValues := map[string]any{
		"status":                "POSTED",
		"adjustment_number":     adj.AdjustmentNumber,
		"value_before":          beforeValue,
		"value_after":           afterValue,
		"net_value_change":      afterValue - beforeValue,
		"movement_number":       movementNumber("ADJP"),
		"stock_count_reference": adj.StockCountID,
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", id, "POSTED", &adj.OutletID, actorID, &adj.Reason,
		map[string]any{"status": adj.Status}, newValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetAdjustment(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit posting penyesuaian: %w", err)
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Valuation & landed cost
// ---------------------------------------------------------------------------

func (s *Service) ListValuation(ctx context.Context, f domain.ValuationFilter) (*domain.ValuationReport, error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	return s.repo.ListValuationReport(ctx, f)
}

func (s *Service) ListCostAdjustments(ctx context.Context, outletScope *int, limit int) ([]domain.CostAdjustmentRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.repo.ListCostAdjustments(ctx, outletScope, limit)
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
		if _, err := s.repo.GetBatch(ctx, tx, id); err != nil {
			return "", err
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
	if err := s.repo.InsertAudit(ctx, tx, "COST_ADJUSTMENT", id, "POSTED", &outletID, actorID, trimmedPtr(req.Notes),
		nil, map[string]any{
			"item_type":   itemType,
			"item_id":     itemID,
			"batch_id":    batchID,
			"amount":      req.Amount,
			"per_unit":    perUnit,
			"total_layer": total,
			"adjustment":  req.AdjustmentType,
		}); err != nil {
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

func (s *Service) ListSerialNumbers(ctx context.Context, f domain.SerialNumberFilter, outletScope *int) (*PageResult[domain.SerialNumberRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListSerialNumbers(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.SerialNumberRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) CreateSerialNumber(ctx context.Context, req domain.SerialNumberCreateRequest, actorID string, outletScope *int) (*domain.SerialNumberRow, error) {
	if req.ProductID <= 0 || strings.TrimSpace(req.SerialNumber) == "" {
		return nil, fmt.Errorf("%w: produk dan nomor seri wajib diisi", ErrInvalidRequest)
	}
	outletID := req.OutletID
	if outletID == nil {
		outletID = outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repo.ItemExists(ctx, tx, "PRODUCT", &req.ProductID, nil); err != nil {
		return nil, err
	}
	var batchID *string
	if req.BatchID != nil && strings.TrimSpace(*req.BatchID) != "" {
		id := strings.TrimSpace(*req.BatchID)
		batch, err := s.repo.GetBatch(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if batch.ItemType != "PRODUCT" || batch.ProductID == nil || *batch.ProductID != req.ProductID {
			return nil, fmt.Errorf("%w: batch tidak sesuai dengan produk", ErrInvalidRequest)
		}
		batchID = &id
	}
	id, err := s.repo.InsertSerialNumber(ctx, tx, req.ProductID, req.SerialNumber, batchID, outletID,
		datePtr(req.WarrantyStart), datePtr(req.WarrantyEnd))
	if err != nil {
		return nil, err
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_SERIAL", id, "CREATED", outletID, actorID, nil,
		nil, map[string]any{"serial_number": req.SerialNumber, "product_id": req.ProductID, "status": "IN_STOCK"}); err != nil {
		return nil, err
	}
	result, err := s.repo.GetSerialNumber(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit registrasi nomor seri: %w", err)
	}
	return result, nil
}

func (s *Service) UpdateSerialNumber(ctx context.Context, id string, req domain.SerialNumberUpdateRequest, actorID string) (*domain.SerialNumberRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	before, err := s.repo.GetSerialNumber(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	var status *string
	if req.Status != nil {
		v := strings.ToUpper(strings.TrimSpace(*req.Status))
		status = &v
	}
	if err := s.repo.UpdateSerialNumber(ctx, tx, id, status, req.OutletID, datePtr(req.BatchID),
		datePtr(req.WarrantyStart), datePtr(req.WarrantyEnd)); err != nil {
		return nil, err
	}
	oldValues := map[string]any{"status": before.Status, "warranty_end": before.WarrantyEnd}
	newValues := map[string]any{"status": req.Status, "warranty_end": req.WarrantyEnd, "serial_number": before.SerialNumber}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_SERIAL", id, "UPDATED", before.OutletID, actorID, nil, oldValues, newValues); err != nil {
		return nil, err
	}
	result, err := s.repo.GetSerialNumber(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pembaruan nomor seri: %w", err)
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Idempotent offline delta sync
// ---------------------------------------------------------------------------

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
