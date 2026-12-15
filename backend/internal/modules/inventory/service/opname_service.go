package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func (s *Service) ListStockCounts(ctx context.Context, f domain.StockCountFilter, outletScope *int) (*PageResult[domain.StockCountRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListStockCounts(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.StockCountRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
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
	countValues := auditIdentity(map[string]any{
		"count_number": number,
		"count_type":   req.CountType,
		"line_count":   len(batches),
		"status":       "IN_PROGRESS",
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", countID, "CREATED", &outletID, actorID, trimmedPtr(req.Notes),
		nil, countValues); err != nil {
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
		good, damaged, expired := raw.GoodQuantity, raw.DamagedQuantity, raw.ExpiredQuantity
		// Backward compatibility: an older client only sends physical_qty.
		if good == 0 && damaged == 0 && expired == 0 && raw.PhysicalQty > 0 {
			good = raw.PhysicalQty
		}
		if good < 0 || damaged < 0 || expired < 0 {
			return nil, fmt.Errorf("%w: hitung fisik tidak boleh negatif", ErrInvalidRequest)
		}
		if err := applyInputUnit(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, raw.InputUnitID, &good, nil); err != nil {
			return nil, err
		}
		if err := applyInputUnit(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, raw.InputUnitID, &damaged, nil); err != nil {
			return nil, err
		}
		if err := applyInputUnit(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, raw.InputUnitID, &expired, nil); err != nil {
			return nil, err
		}
		physical := good + damaged + expired
		if err := s.repo.UpdateStockCountItemQuantities(ctx, tx, raw.ID, good, damaged, expired, trimmedPtr(raw.Note)); err != nil {
			return nil, err
		}
		updated = append(updated, map[string]any{
			"id": raw.ID, "good_quantity": good, "damaged_quantity": damaged,
			"expired_quantity": expired, "physical_qty": physical, "system_qty": line.SystemQty,
		})
	}
	updatedValues := auditIdentity(map[string]any{"updated_lines": updated}, count.CountNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "UPDATED", &count.OutletID, actorID, nil,
		map[string]any{"status": count.Status, "count_number": count.CountNumber}, updatedValues); err != nil {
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
			map[string]any{"status": count.Status, "count_number": count.CountNumber},
			auditIdentity(map[string]any{"status": "RECONCILED", "variance_lines": 0},
				count.CountNumber, "", "", "")); err != nil {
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
		approvedValues := auditIdentity(map[string]any{
			"status":            "DIFFERENCE_FOUND",
			"adjustment_number": number,
			"variance_lines":    len(variances),
		}, count.CountNumber, "", "", "")
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "APPROVED", &count.OutletID, actorID, nil,
			map[string]any{"status": count.Status, "count_number": count.CountNumber},
			approvedValues); err != nil {
			return nil, err
		}
		adjustmentValues := auditIdentity(map[string]any{
			"adjustment_number": number,
			"adjustment_type":   "OPNAME_VARIANCE",
			"stock_count_id":    id,
		}, number, "", "", "")
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", adjustmentID, "CREATED", &count.OutletID, actorID, nil,
			nil, adjustmentValues); err != nil {
			return nil, err
		}
	}

	writeOffs, err := s.createOpnameWriteOffs(ctx, tx, count, actorID)
	if err != nil {
		return nil, err
	}
	if len(writeOffs) > 0 {
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_COUNT", id, "WRITE_OFF_CREATED", &count.OutletID, actorID,
			nil, nil, auditIdentity(map[string]any{
				"status":      "SUBMITTED",
				"write_offs":  writeOffs,
			}, count.CountNumber, "", "", "")); err != nil {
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

// createOpnameWriteOffs turns damaged and expired opname lines into SUBMITTED
// write-offs, one document per reason, and reserves the affected batches so the
// Real ATP drops immediately. Batches fully damaged/expired are quarantined.
func (s *Service) createOpnameWriteOffs(ctx context.Context, tx repository.DBTX, count *domain.StockCountRow, actorID string) ([]map[string]any, error) {
	if s.writeOffs == nil {
		return nil, nil
	}
	type bucket struct {
		reason string
		items  []wastedomain.AutomatedWriteOffItem
	}
	buckets := map[string]*bucket{
		"DAMAGED_IN_STORAGE": {reason: "DAMAGED_IN_STORAGE"},
		"EXPIRED":            {reason: "EXPIRED"},
	}
	quarantine := map[string]bool{}
	for _, it := range count.Items {
		if it.BatchID == nil || strings.TrimSpace(*it.BatchID) == "" {
			continue
		}
		weightGram := s.repo.ItemWeightGram(ctx, tx, it.ItemType, it.ProductID, it.IngredientID)
		if it.DamagedQuantity > 0 {
			b := buckets["DAMAGED_IN_STORAGE"]
			b.items = append(b.items, wastedomain.AutomatedWriteOffItem{
				ItemType: it.ItemType, ProductID: it.ProductID, IngredientID: it.IngredientID,
				BatchID: *it.BatchID, Quantity: decimal.NewFromFloat(it.DamagedQuantity),
				EstimatedWeight: decimal.NewFromFloat(it.DamagedQuantity * weightGram / 1000),
			})
		}
		if it.ExpiredQuantity > 0 {
			b := buckets["EXPIRED"]
			b.items = append(b.items, wastedomain.AutomatedWriteOffItem{
				ItemType: it.ItemType, ProductID: it.ProductID, IngredientID: it.IngredientID,
				BatchID: *it.BatchID, Quantity: decimal.NewFromFloat(it.ExpiredQuantity),
				EstimatedWeight: decimal.NewFromFloat(it.ExpiredQuantity * weightGram / 1000),
			})
		}
		if it.GoodQuantity <= 0 && (it.DamagedQuantity+it.ExpiredQuantity) > 0 && it.PhysicalQty > 0 {
			quarantine[*it.BatchID] = true
		}
	}
	if len(buckets["DAMAGED_IN_STORAGE"].items) == 0 && len(buckets["EXPIRED"].items) == 0 {
		return nil, nil
	}
	companyID, err := s.repo.OutletCompanyID(ctx, tx, count.OutletID)
	if err != nil {
		return nil, err
	}
	created := make([]map[string]any, 0, 2)
	for _, key := range []string{"DAMAGED_IN_STORAGE", "EXPIRED"} {
		b := buckets[key]
		if len(b.items) == 0 {
			continue
		}
		notes := fmt.Sprintf("Temuan opname %s: %d baris %s", count.CountNumber, len(b.items), writeOffReasonText(key))
		res, err := s.writeOffs.CreateAutomatedWriteOff(ctx, tx, wastedomain.AutomatedWriteOffInput{
			CompanyID:            companyID,
			OutletID:             count.OutletID,
			WriteOffReason:       b.reason,
			ReasonNotes:          notes,
			SourceType:           "STOCK_OPNAME",
			SourceDocumentID:     count.ID,
			SourceDocumentNumber: count.CountNumber,
			Items:                b.items,
		}, actorID)
		if err != nil {
			return nil, err
		}
		created = append(created, map[string]any{
			"write_off_id": res.ID, "write_off_number": res.Number,
			"write_off_reason": key, "line_count": len(b.items),
		})
	}
	for batchID := range quarantine {
		if err := s.repo.SetBatchActive(ctx, tx, batchID, false); err != nil {
			return nil, err
		}
	}
	return created, nil
}

func writeOffReasonText(reason string) string {
	switch reason {
	case "DAMAGED_IN_STORAGE":
		return "barang rusak"
	case "EXPIRED":
		return "barang kedaluwarsa"
	default:
		return "barang tidak layak"
	}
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
	firstItemName, firstItemCode, firstBatchNumber := "", "", ""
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
		if firstItemName == "" {
			firstItemName, firstItemCode = s.itemAuditIdentity(ctx, tx, itemType, item.ProductID, item.IngredientID)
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
			if firstBatchNumber == "" {
				firstBatchNumber = batch.BatchNumber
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
	adjustmentValues := auditIdentity(map[string]any{
		"adjustment_number": number,
		"adjustment_type":   adjType,
		"line_count":        len(req.Items),
	}, number, firstBatchNumber, firstItemName, firstItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", adjID, "CREATED", &outletID, actorID, &req.Reason,
		nil, adjustmentValues); err != nil {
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
	postedItemName, postedItemCode, postedBatchNumber := "", "", ""
	if len(adj.Items) > 0 {
		postedItemName = adj.Items[0].ItemName
		postedItemCode = adj.Items[0].ItemCode
		if adj.Items[0].BatchNumber != nil {
			postedBatchNumber = *adj.Items[0].BatchNumber
		}
	}
	newValues := auditIdentity(map[string]any{
		"status":                "POSTED",
		"adjustment_number":     adj.AdjustmentNumber,
		"value_before":          beforeValue,
		"value_after":           afterValue,
		"net_value_change":      afterValue - beforeValue,
		"movement_number":       movementNumber("ADJP"),
		"stock_count_reference": adj.StockCountID,
	}, adj.AdjustmentNumber, postedBatchNumber, postedItemName, postedItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_ADJUSTMENT", id, "POSTED", &adj.OutletID, actorID, &adj.Reason,
		map[string]any{"status": adj.Status, "adjustment_number": adj.AdjustmentNumber}, newValues); err != nil {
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
