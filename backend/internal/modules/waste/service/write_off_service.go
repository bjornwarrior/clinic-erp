package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/modules/waste/repository"
)

func (s *Service) ListWriteOffs(ctx context.Context, f domain.StockWriteOffFilter) (*domain.PageResult[domain.StockWriteOffRow], error) {
	items, total, summary, err := s.repo.ListWriteOffs(ctx, s.repo.DB(), f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		enrichWriteOff(&items[i])
	}
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return &domain.PageResult[domain.StockWriteOffRow]{Items: items, Total: total, Page: page, Limit: limit, Summary: summary}, nil
}

func (s *Service) GetWriteOff(ctx context.Context, id string) (*domain.StockWriteOffRow, error) {
	row, err := s.repo.GetWriteOff(ctx, s.repo.DB(), id)
	if err != nil {
		return nil, err
	}
	enrichWriteOff(row)
	return row, nil
}

func enrichWriteOff(row *domain.StockWriteOffRow) {
	row.ReasonLabel = labelOr(writeOffReasonLabels, row.WriteOffReason, row.WriteOffReason)
	row.StatusLabel = labelOr(writeOffStatusLabels, row.Status, row.Status)
}

func (s *Service) BatchOptions(ctx context.Context, outletID int, query string, limit int) ([]domain.BatchOption, error) {
	if outletID <= 0 {
		return nil, fmt.Errorf("%w: cabang pemusnahan wajib dipilih", ErrInvalidInput)
	}
	return s.repo.BatchOptions(ctx, s.repo.DB(), outletID, query, limit)
}

type preparedWriteOff struct {
	items       []domain.StockWriteOffItemInput
	unitCosts   []decimal.Decimal
	losses      []decimal.Decimal
	totalLoss   decimal.Decimal
	totalWeight decimal.Decimal
}

func (s *Service) prepareWriteOff(ctx context.Context, exec repository.DBTX, input domain.StockWriteOffInput) (*preparedWriteOff, error) {
	if input.OutletID <= 0 {
		return nil, fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ReasonNotes) == "" {
		return nil, fmt.Errorf("%w: catatan alasan pemusnahan wajib diisi", ErrInvalidInput)
	}
	if _, ok := writeOffReasonLabels[strings.ToUpper(strings.TrimSpace(input.WriteOffReason))]; !ok {
		return nil, fmt.Errorf("%w: alasan pemusnahan tidak dikenali", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu batch harus dipilih untuk dimusnahkan", ErrInvalidInput)
	}

	prepared := &preparedWriteOff{
		items:     make([]domain.StockWriteOffItemInput, 0, len(input.Items)),
		unitCosts: make([]decimal.Decimal, 0, len(input.Items)),
		losses:    make([]decimal.Decimal, 0, len(input.Items)),
	}
	batchUsage := map[string]decimal.Decimal{}
	for idx, raw := range input.Items {
		itemType := strings.ToUpper(strings.TrimSpace(raw.ItemType))
		if itemType != "PRODUCT" && itemType != "INGREDIENT" {
			return nil, fmt.Errorf("%w: jenis item baris %d tidak valid", ErrInvalidInput, idx+1)
		}
		if raw.QuantityWrittenOff.LessThanOrEqual(decimal.Zero) {
			return nil, fmt.Errorf("%w: kuantitas baris %d harus lebih dari nol", ErrInvalidInput, idx+1)
		}
		if raw.EstimatedWeight.LessThan(decimal.Zero) {
			return nil, fmt.Errorf("%w: perkiraan berat baris %d tidak boleh negatif", ErrInvalidInput, idx+1)
		}
		batch, err := s.repo.BatchForWriteOff(ctx, exec, raw.BatchID, input.OutletID)
		if err != nil {
			return nil, err
		}
		if batch.ItemType != itemType {
			return nil, fmt.Errorf("%w: jenis item baris %d tidak sesuai batch", ErrInvalidInput, idx+1)
		}
		used := batchUsage[batch.BatchID].Add(raw.QuantityWrittenOff)
		if used.GreaterThan(batch.AvailableQuantity.Add(batch.ReservedQuantity)) {
			return nil, fmt.Errorf("%w: kuantitas %s melebihi saldo fisik batch %s", ErrInvalidInput, batch.ItemName, batch.BatchNumber)
		}
		batchUsage[batch.BatchID] = used

		categoryID := strings.TrimSpace(raw.WasteCategoryID)
		if categoryID == "" {
			if _, _, code, err := s.repo.ProductIdentity(ctx, exec, itemType, batch.ProductID, batch.IngredientID); err == nil && code != "" {
				if cat, err := s.repo.CategoryByCode(ctx, exec, code); err == nil {
					categoryID = cat.ID
				}
			}
		}
		if categoryID == "" {
			cat, err := s.repo.CategoryByCode(ctx, exec, "A337-2")
			if err != nil {
				return nil, fmt.Errorf("%w: kategori limbah default belum tersedia", ErrInvalidInput)
			}
			categoryID = cat.ID
		}
		if _, err := s.repo.CategoryByID(ctx, exec, categoryID); err != nil {
			return nil, fmt.Errorf("%w: kategori limbah baris %d tidak ditemukan", ErrInvalidInput, idx+1)
		}

		preparedItem := raw
		preparedItem.ItemType = batch.ItemType
		preparedItem.ProductID = batch.ProductID
		preparedItem.IngredientID = batch.IngredientID
		preparedItem.UnitID = batch.UnitID
		preparedItem.BatchID = batch.BatchID
		preparedItem.WasteCategoryID = categoryID

		unitCost, err := s.repo.PreviewBatchUnitCost(ctx, exec, preparedItem, input.OutletID)
		if err != nil {
			return nil, err
		}
		loss := roundValue(unitCost.Mul(preparedItem.QuantityWrittenOff), 4)
		prepared.items = append(prepared.items, preparedItem)
		prepared.unitCosts = append(prepared.unitCosts, unitCost)
		prepared.losses = append(prepared.losses, loss)
		prepared.totalLoss = prepared.totalLoss.Add(loss)
		prepared.totalWeight = prepared.totalWeight.Add(preparedItem.EstimatedWeight)
	}
	return prepared, nil
}

func (s *Service) CreateWriteOff(ctx context.Context, input domain.StockWriteOffInput, actorID string) (string, error) {
	var newID string
	err := withTx(ctx, s.repo, func(tx pgx.Tx) error {
		prepared, err := s.prepareWriteOff(ctx, tx, input)
		if err != nil {
			return err
		}
		companyID, err := s.repo.OutletCompany(ctx, tx, input.OutletID)
		if err != nil {
			return err
		}
		input.CompanyID = companyID
		number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.stock_write_offs", "write_off_number", "WOF")
		if err != nil {
			return err
		}
		newID, err = s.repo.CreateWriteOff(ctx, tx, "", number, input, actorID, prepared.totalLoss, prepared.totalWeight)
		if err != nil {
			return err
		}
		if err := s.repo.ReplaceWriteOffItems(ctx, tx, newID, prepared.items, prepared.unitCosts, prepared.losses); err != nil {
			return err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", newID, "CREATE", actorID, &input.OutletID, nil,
			nil, map[string]any{
				"document_number": number,
				"status":          "DRAFT",
				"write_off_reason": labelOr(writeOffReasonLabels, input.WriteOffReason, input.WriteOffReason),
				"reason_notes":    input.ReasonNotes,
				"item_count":      len(prepared.items),
				"total_cost_of_goods_sold_loss": prepared.totalLoss.String(),
				"total_estimated_weight_kilogram": prepared.totalWeight.String(),
			}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return newID, nil
}

func (s *Service) UpdateWriteOff(ctx context.Context, id string, input domain.StockWriteOffInput, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetWriteOff(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "DRAFT" {
			return fmt.Errorf("%w: hanya draf pemusnahan yang dapat diubah", ErrInvalidState)
		}
		input.CompanyID = row.CompanyID
		input.OutletID = row.OutletID
		prepared, err := s.prepareWriteOff(ctx, tx, input)
		if err != nil {
			return err
		}
		if _, err := s.repo.CreateWriteOff(ctx, tx, id, row.WriteOffNumber, input, actorID, prepared.totalLoss, prepared.totalWeight); err != nil {
			return err
		}
		if err := s.repo.ReplaceWriteOffItems(ctx, tx, id, prepared.items, prepared.unitCosts, prepared.losses); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "UPDATE", actorID, &row.OutletID, nil,
			map[string]any{"status": "DRAFT", "write_off_reason": row.WriteOffReason, "reason_notes": row.ReasonNotes},
			map[string]any{
				"document_number": row.WriteOffNumber,
				"status":          "DRAFT",
				"write_off_reason": labelOr(writeOffReasonLabels, input.WriteOffReason, input.WriteOffReason),
				"reason_notes":    input.ReasonNotes,
				"item_count":      len(prepared.items),
				"total_cost_of_goods_sold_loss": prepared.totalLoss.String(),
				"total_estimated_weight_kilogram": prepared.totalWeight.String(),
			})
	})
}

func (s *Service) SubmitWriteOff(ctx context.Context, id, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetWriteOff(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "DRAFT" {
			return fmt.Errorf("%w: hanya draf yang dapat diajukan", ErrInvalidState)
		}
		if len(row.Items) == 0 {
			return fmt.Errorf("%w: pemusnahan tanpa rincian batch tidak dapat diajukan", ErrInvalidInput)
		}
		batchUsage := map[string]decimal.Decimal{}
		for i := range row.Items {
			it := row.Items[i]
			physical, err := s.repo.BatchStockForUpdate(ctx, tx, it.BatchID, row.OutletID)
			if err != nil {
				return err
			}
			used := batchUsage[it.BatchID].Add(it.QuantityWrittenOff)
			if used.GreaterThan(physical) {
				return fmt.Errorf("%w: kuantitas %s melebihi saldo fisik batch %s", ErrInvalidInput, it.ItemName, it.BatchNumber)
			}
			available, err := s.repo.AvailableStockForUpdate(ctx, tx, it, row.OutletID)
			if err != nil {
				return err
			}
			if available.LessThan(it.QuantityWrittenOff) {
				return fmt.Errorf("%w: Real ATP %s tidak mencukupi untuk mengunci %s", ErrInvalidInput, it.ItemName, it.QuantityWrittenOff.String())
			}
			batchUsage[it.BatchID] = used
			if _, err := s.repo.ReserveBatchStock(ctx, tx, row.ID, row.WriteOffNumber, actorID, it, row.OutletID); err != nil {
				return err
			}
		}
		if err := s.repo.SetWriteOffStatus(ctx, tx, id, "SUBMITTED", actorID, nil); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "SUBMIT", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(writeOffStatusLabels, "DRAFT", "DRAFT")},
			map[string]any{
				"document_number": row.WriteOffNumber,
				"status":          labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
				"item_count":      len(row.Items),
				"total_cost_of_goods_sold_loss": row.TotalLoss.String(),
			})
	})
}

func (s *Service) RejectWriteOff(ctx context.Context, id, actorID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("%w: alasan penolakan wajib diisi", ErrInvalidInput)
	}
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetWriteOff(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "SUBMITTED" {
			return fmt.Errorf("%w: hanya pengajuan yang menunggu persetujuan dapat ditolak", ErrInvalidState)
		}
		for _, it := range row.Items {
			if it.StockReservationID != nil && *it.StockReservationID != "" {
				if err := s.repo.ReleaseReservation(ctx, tx, *it.StockReservationID, row.OutletID, "RELEASED"); err != nil {
					return err
				}
			}
		}
		if err := s.repo.SetWriteOffStatus(ctx, tx, id, "REJECTED", actorID, &reason); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "REJECT", actorID, &row.OutletID, &reason,
			map[string]any{"status": labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED")},
			map[string]any{
				"document_number": row.WriteOffNumber,
				"status":          labelOr(writeOffStatusLabels, "REJECTED", "REJECTED"),
				"rejection_reason": reason,
			})
	})
}

func (s *Service) CancelWriteOff(ctx context.Context, id, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetWriteOff(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "DRAFT" {
			return fmt.Errorf("%w: hanya draf yang dapat dibatalkan", ErrInvalidState)
		}
		if err := s.repo.SetWriteOffStatus(ctx, tx, id, "CANCELLED", actorID, nil); err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "CANCEL", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(writeOffStatusLabels, "DRAFT", "DRAFT")},
			map[string]any{"document_number": row.WriteOffNumber, "status": labelOr(writeOffStatusLabels, "CANCELLED", "CANCELLED")})
	})
}

func (s *Service) ApproveWriteOff(ctx context.Context, id, actorID string) error {
	return withTx(ctx, s.repo, func(tx pgx.Tx) error {
		row, err := s.repo.GetWriteOff(ctx, tx, id)
		if err != nil {
			return err
		}
		if row.Status != "SUBMITTED" {
			return fmt.Errorf("%w: hanya pengajuan yang menunggu persetujuan dapat disetujui", ErrInvalidState)
		}
		if len(row.Items) == 0 {
			return fmt.Errorf("%w: pemusnahan tanpa rincian batch tidak dapat disetujui", ErrInvalidInput)
		}
		movementNumber, err := s.repo.NextDocumentNumber(ctx, tx, "inventory.stock_movements", "movement_number", "MOV")
		if err != nil {
			return err
		}
		movementID, err := s.repo.InsertWasteMovement(ctx, tx, movementNumber, "waste-wof-"+row.ID,
			row.OutletID, row.ID, row.WriteOffNumber, actorID, &row.ReasonNotes)
		if err != nil {
			return err
		}

		totalLoss := decimal.Zero
		totalWeight := row.TotalWeight
		batchUsage := map[string]decimal.Decimal{}
		firstBatch := ""
		firstItemName := ""
		firstItemCode := ""
		for i := range row.Items {
			it := row.Items[i]
			physical, err := s.repo.BatchStockForUpdate(ctx, tx, it.BatchID, row.OutletID)
			if err != nil {
				return err
			}
			used := batchUsage[it.BatchID].Add(it.QuantityWrittenOff)
			if used.GreaterThan(physical) {
				return fmt.Errorf("%w: saldo fisik batch %s tidak mencukupi", ErrInvalidInput, it.BatchNumber)
			}
			batchUsage[it.BatchID] = used

			if it.StockReservationID != nil && *it.StockReservationID != "" {
				if err := s.repo.ReleaseReservation(ctx, tx, *it.StockReservationID, row.OutletID, "FULFILLED"); err != nil {
					return err
				}
			}
			unitCost, loss, err := s.repo.ConsumeWriteOffValuation(ctx, tx, it, row.OutletID)
			if err != nil {
				return err
			}
			if err := s.repo.UpdateWriteOffItemCost(ctx, tx, it.ID, unitCost, loss); err != nil {
				return err
			}
			if err := s.repo.DecreasePhysicalStock(ctx, tx, it, row.OutletID); err != nil {
				return err
			}
			it.UnitCostOfGoodsSold = unitCost
			it.TotalLoss = loss
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, it, unitCost); err != nil {
				return err
			}
			totalLoss = totalLoss.Add(loss)
			if firstBatch == "" {
				firstBatch = it.BatchNumber
				firstItemName = it.ItemName
				firstItemCode = it.ItemCode
			}
		}

		if totalWeight.LessThanOrEqual(decimal.Zero) {
			for _, it := range row.Items {
				totalWeight = totalWeight.Add(it.EstimatedWeight)
			}
			if totalWeight.LessThanOrEqual(decimal.Zero) {
				totalWeight = decimal.NewFromFloat(0.0001)
			}
		}
		if err := s.repo.UpdateWriteOffTotals(ctx, tx, row.ID, totalLoss, totalWeight); err != nil {
			return err
		}
		if err := s.repo.SetWriteOffStatus(ctx, tx, row.ID, "APPROVED", actorID, nil); err != nil {
			return err
		}

		categoryCode := "A337-2"
		for _, it := range row.Items {
			if _, _, code, err := s.repo.ProductIdentity(ctx, tx, it.ItemType, it.ProductID, it.IngredientID); err == nil && code != "" {
				categoryCode = code
				break
			}
		}
		category, err := s.repo.CategoryByCode(ctx, tx, categoryCode)
		if err != nil {
			categories, listErr := s.repo.Categories(ctx, tx)
			if listErr != nil || len(categories) == 0 {
				return fmt.Errorf("%w: kategori limbah untuk timbulan TPS belum tersedia", ErrInvalidInput)
			}
			category = &categories[0]
		}
		logNumber, err := s.repo.NextDocumentNumber(ctx, tx, "waste.clinical_waste_logs", "waste_log_number", "LOG")
		if err != nil {
			return err
		}
		storageLocation := "TPS-" + strings.ReplaceAll(strings.ToUpper(fmt.Sprintf("%d", row.OutletID)), " ", "")
		logNotes := "Timbulan otomatis dari pemusnahan stok " + row.WriteOffNumber
		logID, err := s.repo.InsertClinicalLog(ctx, tx, "", logNumber, domain.ClinicalWasteLogInput{
			CompanyID:            row.CompanyID,
			OutletID:             row.OutletID,
			WasteCategoryID:      category.ID,
			SourceType:           "STOCK_WRITE_OFF",
			SourceDocumentID:     &row.ID,
			SourceDocumentNumber: &row.WriteOffNumber,
			WeightKilogram:       totalWeight,
			ContainerCount:       1,
			ContainerType:        "BROWN_PHARMA_BAG",
			StorageLocationCode:  &storageLocation,
			Notes:                &logNotes,
		}, actorID)
		if err != nil {
			return err
		}

		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", row.ID, "APPROVE", actorID, &row.OutletID, &row.ReasonNotes,
			map[string]any{"status": labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
				"total_cost_of_goods_sold_loss": row.TotalLoss.String()},
			map[string]any{
				"document_number": row.WriteOffNumber,
				"batch_number":    firstBatch,
				"item_name":       firstItemName,
				"item_code":       firstItemCode,
				"status":          labelOr(writeOffStatusLabels, "APPROVED", "APPROVED"),
				"total_cost_of_goods_sold_loss": totalLoss.String(),
				"total_estimated_weight_kilogram": totalWeight.String(),
				"stock_movement_number": movementNumber,
				"clinical_waste_log_number": logNumber,
				"clinical_waste_log_id": logID,
			})
	})
}

// RecordClinicalWaste is the internal contract consumed by the EMR module in
// Sprint 4. It must be called inside the caller's transaction so EMR usage and
// TPS generation commit atomically.
func (s *Service) RecordClinicalWaste(ctx context.Context, tx repository.DBTX, input domain.ClinicalWasteLogInput, actorID string) (string, error) {
	if input.CompanyID <= 0 || input.OutletID <= 0 {
		return "", fmt.Errorf("%w: perusahaan dan cabang wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.WasteCategoryID) == "" {
		return "", fmt.Errorf("%w: kategori limbah wajib diisi", ErrInvalidInput)
	}
	if input.WeightKilogram.LessThanOrEqual(decimal.Zero) {
		return "", fmt.Errorf("%w: berat timbulan harus lebih dari nol", ErrInvalidInput)
	}
	if input.ContainerCount <= 0 {
		input.ContainerCount = 1
	}
	if strings.TrimSpace(input.ContainerType) == "" {
		input.ContainerType = "YELLOW_BIOHAZARD_BAG"
	}
	if strings.TrimSpace(input.SourceType) == "" {
		input.SourceType = "MANUAL_TPS_ENTRY"
	}
	number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.clinical_waste_logs", "waste_log_number", "LOG")
	if err != nil {
		return "", err
	}
	id, err := s.repo.InsertClinicalLog(ctx, tx, "", number, input, actorID)
	if err != nil {
		return "", err
	}
	if err := s.repo.InsertAudit(ctx, tx, "CLINICAL_WASTE_LOG", id, "CREATE", actorID, &input.OutletID, nil, nil,
		map[string]any{
			"document_number": number,
			"weight_kilogram": input.WeightKilogram.String(),
			"container_count": input.ContainerCount,
			"source_type":     labelOr(sourceTypeLabels, input.SourceType, input.SourceType),
		}); err != nil {
		return "", err
	}
	return id, nil
}

