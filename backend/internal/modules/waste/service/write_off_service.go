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
	if strings.TrimSpace(row.SourceType) == "" {
		row.SourceType = "MANUAL"
	}
	row.SourceTypeLabel = labelOr(sourceTypeLabels, row.SourceType, row.SourceType)
	if row.SettlementScheme != nil && strings.TrimSpace(*row.SettlementScheme) != "" {
		row.SettlementSchemeLabel = labelOr(settlementSchemeLabels, *row.SettlementScheme, *row.SettlementScheme)
	}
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

		wasteTypeID, err := s.resolveWasteType(ctx, exec, raw.WasteTypeID, itemType, batch.ProductID, batch.IngredientID)
		if err != nil {
			return nil, fmt.Errorf("%w: jenis limbah baris %d tidak ditemukan", ErrInvalidInput, idx+1)
		}

		preparedItem := raw
		preparedItem.ItemType = batch.ItemType
		preparedItem.ProductID = batch.ProductID
		preparedItem.IngredientID = batch.IngredientID
		preparedItem.UnitID = batch.UnitID
		preparedItem.BatchID = batch.BatchID
		resolvedWasteTypeID := wasteTypeID
		preparedItem.WasteTypeID = &resolvedWasteTypeID

		unitCost, err := s.repo.PreviewBatchUnitCost(ctx, exec, preparedItem, input.OutletID, false)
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
				"document_number":                 number,
				"status":                          "DRAFT",
				"write_off_reason":                labelOr(writeOffReasonLabels, input.WriteOffReason, input.WriteOffReason),
				"reason_notes":                    input.ReasonNotes,
				"item_count":                      len(prepared.items),
				"total_cost_of_goods_sold_loss":   prepared.totalLoss.String(),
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
				"document_number":                 row.WriteOffNumber,
				"status":                          "DRAFT",
				"write_off_reason":                labelOr(writeOffReasonLabels, input.WriteOffReason, input.WriteOffReason),
				"reason_notes":                    input.ReasonNotes,
				"item_count":                      len(prepared.items),
				"total_cost_of_goods_sold_loss":   prepared.totalLoss.String(),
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
				"document_number":               row.WriteOffNumber,
				"status":                        labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
				"item_count":                    len(row.Items),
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
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "REJECT", actorID, &row.OutletID, &reason,
			map[string]any{"status": labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED")},
			map[string]any{
				"document_number":  row.WriteOffNumber,
				"status":           labelOr(writeOffStatusLabels, "REJECTED", "REJECTED"),
				"rejection_reason": reason,
			}); err != nil {
			return err
		}
		return s.revokeSnapshot(ctx, tx, "STOCK_WRITE_OFF", id, reason, actorID)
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
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "CANCEL", actorID, &row.OutletID, nil,
			map[string]any{"status": labelOr(writeOffStatusLabels, "DRAFT", "DRAFT")},
			map[string]any{"document_number": row.WriteOffNumber, "status": labelOr(writeOffStatusLabels, "CANCELLED", "CANCELLED")}); err != nil {
			return err
		}
		return s.revokeSnapshot(ctx, tx, "STOCK_WRITE_OFF", id, "Pembatalan berita acara pemusnahan", actorID)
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

		totalLoss := decimal.Zero
		totalWeight := decimal.Zero
		movementNumber := ""
		movementID := ""
		batchUsage := map[string]decimal.Decimal{}
		lossByType := map[string]decimal.Decimal{}
		firstBatch := ""
		firstItemName := ""
		firstItemCode := ""

		if row.DeductsInventory {
			movementNumber, err = s.repo.NextDocumentNumber(ctx, tx, "inventory.stock_movements", "movement_number", "MOV")
			if err != nil {
				return err
			}
			movementID, err = s.repo.InsertWasteMovement(ctx, tx, movementNumber, "waste-wof-"+row.ID,
				row.OutletID, row.ID, row.WriteOffNumber, actorID, &row.ReasonNotes)
			if err != nil {
				return err
			}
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
				unitCost, loss, err := s.repo.ConsumeWriteOffValuation(ctx, tx, it, row.OutletID, row.SourceType == "DELIVERY_POD")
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
				itemTypeKey := strings.ToUpper(strings.TrimSpace(it.ItemType))
				lossByType[itemTypeKey] = lossByType[itemTypeKey].Add(loss)
				totalWeight = totalWeight.Add(it.EstimatedWeight)
				if firstBatch == "" {
					firstBatch = it.BatchNumber
					firstItemName = it.ItemName
					firstItemCode = it.ItemCode
				}
			}
		} else {
			// Non-stock destruction (QC reject at reception). Stock was never
			// received, so only the informational loss from the GRN unit price
			// is accumulated. Any active reservation is released defensively.
			for i := range row.Items {
				it := row.Items[i]
				if it.StockReservationID != nil && *it.StockReservationID != "" {
					if err := s.repo.ReleaseReservation(ctx, tx, *it.StockReservationID, row.OutletID, "FULFILLED"); err != nil {
						return err
					}
				}
				loss := it.TotalLoss
				totalLoss = totalLoss.Add(loss)
				itemTypeKey := strings.ToUpper(strings.TrimSpace(it.ItemType))
				lossByType[itemTypeKey] = lossByType[itemTypeKey].Add(loss)
				totalWeight = totalWeight.Add(it.EstimatedWeight)
				if firstItemName == "" {
					firstItemName = it.ItemName
					firstItemCode = it.ItemCode
				}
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
		if err := s.postWriteOffJournal(ctx, tx, row, lossByType, totalLoss, actorID); err != nil {
			return err
		}

		var firstWasteTypeID *int
		for i := range row.Items {
			if row.Items[i].WasteTypeID > 0 {
				value := row.Items[i].WasteTypeID
				firstWasteTypeID = &value
				break
			}
		}
		wasteTypeID, err := s.resolveWasteType(ctx, tx, firstWasteTypeID, row.Items[0].ItemType, row.Items[0].ProductID, row.Items[0].IngredientID)
		if err != nil {
			return fmt.Errorf("%w: jenis limbah untuk timbulan TPS belum tersedia", ErrInvalidInput)
		}
		storageLocation := "TPS-" + strings.ReplaceAll(strings.ToUpper(fmt.Sprintf("%d", row.OutletID)), " ", "")
		logNotes := "Timbulan otomatis dari pemusnahan stok " + row.WriteOffNumber
		logID, logNumber, _, err := s.repo.UpsertClinicalLog(ctx, tx, domain.ClinicalWasteLogInput{
			CompanyID:            row.CompanyID,
			OutletID:             row.OutletID,
			WasteTypeID:          wasteTypeID,
			SourceType:           "STOCK_WRITE_OFF",
			SourceDocumentID:     &row.ID,
			SourceDocumentNumber: &row.WriteOffNumber,
			WeightKilogram:       totalWeight,
			ContainerCount:       1,
			ContainerType:        "KONTAINER_TERTUTUP",
			StorageLocationCode:  &storageLocation,
			Notes:                &logNotes,
		}, actorID)
		if err != nil {
			return err
		}

		debitNoteNumber := ""
		if !row.DeductsInventory && row.SettlementScheme != nil && *row.SettlementScheme == "FINANCIAL_CREDIT" {
			if s.financialDebitNotes == nil {
				return fmt.Errorf("%w: layanan nota debit finansial belum tersedia", ErrInvalidInput)
			}
			if row.SourceDocumentID == nil || strings.TrimSpace(*row.SourceDocumentID) == "" {
				return fmt.Errorf("%w: pemusnahan non-stok tanpa dokumen penerimaan tidak dapat dikreditkan", ErrInvalidInput)
			}
			items := make([]domain.FinancialDebitNoteItem, 0, len(row.Items))
			for _, it := range row.Items {
				items = append(items, domain.FinancialDebitNoteItem{
					ItemType:     it.ItemType,
					ProductID:    it.ProductID,
					IngredientID: it.IngredientID,
					UnitID:       it.UnitID,
					Quantity:     it.QuantityWrittenOff,
					UnitPrice:    it.UnitCostOfGoodsSold,
				})
			}
			dnSubtotal := decimal.Zero
			for _, it := range items {
				dnSubtotal = dnSubtotal.Add(it.Quantity.Mul(it.UnitPrice))
			}
			dnSubtotal = roundValue(dnSubtotal, 4)
			dnTax := decimal.Zero
			var billID *string
			supplierBill, err := s.repo.SupplierBillForGoodsReceipt(ctx, tx, *row.SourceDocumentID)
			if err != nil {
				return err
			}
			if supplierBill != nil {
				billID = &supplierBill.ID
				if supplierBill.TaxAmount.GreaterThan(decimal.Zero) && supplierBill.SubtotalAmount.GreaterThan(decimal.Zero) {
					dnTax = roundValue(supplierBill.TaxAmount.Mul(dnSubtotal).Div(supplierBill.SubtotalAmount), 4)
					if dnTax.GreaterThan(supplierBill.RemainingTax) {
						dnTax = supplierBill.RemainingTax
					}
					remainingValue := supplierBill.RemainingValue
					if remainingValue.LessThan(decimal.Zero) {
						remainingValue = decimal.Zero
					}
					maxTaxForValue := remainingValue.Sub(dnSubtotal)
					if dnTax.GreaterThan(maxTaxForValue) {
						dnTax = maxTaxForValue
					}
					if dnTax.LessThan(decimal.Zero) {
						dnTax = decimal.Zero
					}
				}
			}
			result, err := s.financialDebitNotes.CreateFinancialDebitNote(ctx, tx, domain.FinancialDebitNoteInput{
				GoodsReceiptID: *row.SourceDocumentID,
				VendorBillID:   billID,
				ReturnReason:   "DAMAGED_GOODS",
				Notes:          "Kredit finansial atas pemusnahan di tempat " + row.WriteOffNumber,
				TaxAmount:      dnTax,
				Items:          items,
			}, actorID)
			if err != nil {
				return err
			}
			debitNoteNumber = result.Number
		}

		return s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", row.ID, "APPROVE", actorID, &row.OutletID, &row.ReasonNotes,
			map[string]any{"status": labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
				"total_cost_of_goods_sold_loss": row.TotalLoss.String()},
			map[string]any{
				"document_number":                 row.WriteOffNumber,
				"batch_number":                    firstBatch,
				"item_name":                       firstItemName,
				"item_code":                       firstItemCode,
				"status":                          labelOr(writeOffStatusLabels, "APPROVED", "APPROVED"),
				"total_cost_of_goods_sold_loss":   totalLoss.String(),
				"total_estimated_weight_kilogram": totalWeight.String(),
				"stock_movement_number":           movementNumber,
				"clinical_waste_log_number":       logNumber,
				"clinical_waste_log_id":           logID,
				"source_type":                     labelOr(sourceTypeLabels, row.SourceType, row.SourceType),
				"settlement_scheme":               settlementSchemeText(row.SettlementScheme),
				"financial_debit_note_number":     debitNoteNumber,
			})
	})
}

func settlementSchemeText(scheme *string) string {
	if scheme == nil || strings.TrimSpace(*scheme) == "" {
		return ""
	}
	return labelOr(settlementSchemeLabels, *scheme, *scheme)
}

// CreateAutomatedWriteOff records a SUBMITTED write-off produced by an upstream
// pipeline and locks the Real ATP with WRITE_OFF reservations. It must run in
// the caller's transaction so the source document and the write-off commit
// atomically.
func (s *Service) CreateAutomatedWriteOff(ctx context.Context, tx repository.DBTX, input domain.AutomatedWriteOffInput, actorID string) (*domain.SystemWriteOffResult, error) {
	if input.CompanyID <= 0 || input.OutletID <= 0 {
		return nil, fmt.Errorf("%w: perusahaan dan cabang pemusnahan wajib diisi", ErrInvalidInput)
	}
	reason := strings.ToUpper(strings.TrimSpace(input.WriteOffReason))
	if _, ok := writeOffReasonLabels[reason]; !ok {
		return nil, fmt.Errorf("%w: alasan pemusnahan tidak dikenali", ErrInvalidInput)
	}
	input.WriteOffReason = reason
	input.SourceType = strings.ToUpper(strings.TrimSpace(input.SourceType))
	switch input.SourceType {
	case "STOCK_OPNAME", "DELIVERY_POD":
	default:
		return nil, fmt.Errorf("%w: sumber pemusnahan otomatis tidak dikenali", ErrInvalidInput)
	}
	if strings.TrimSpace(input.SourceDocumentID) == "" || strings.TrimSpace(input.SourceDocumentNumber) == "" {
		return nil, fmt.Errorf("%w: dokumen sumber pemusnahan wajib diisi", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu baris rusak atau kedaluwarsa wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ReasonNotes) == "" {
		input.ReasonNotes = "Pemusnahan otomatis dari " + labelOr(sourceTypeLabels, input.SourceType, input.SourceType) + " " + input.SourceDocumentNumber
	}

	prepared := make([]domain.AutomatedWriteOffItem, 0, len(input.Items))
	wasteTypeIDs := make([]int, 0, len(input.Items))
	unitCosts := make([]decimal.Decimal, 0, len(input.Items))
	losses := make([]decimal.Decimal, 0, len(input.Items))
	totalLoss := decimal.Zero
	totalWeight := decimal.Zero
	batchUsage := map[string]decimal.Decimal{}
	deviceCount := 0

	for idx, raw := range input.Items {
		itemType := strings.ToUpper(strings.TrimSpace(raw.ItemType))
		if itemType != "PRODUCT" && itemType != "INGREDIENT" && itemType != "DEVICE" {
			return nil, fmt.Errorf("%w: jenis item baris %d tidak valid", ErrInvalidInput, idx+1)
		}
		if raw.Quantity.LessThanOrEqual(decimal.Zero) {
			return nil, fmt.Errorf("%w: kuantitas baris %d harus lebih dari nol", ErrInvalidInput, idx+1)
		}
		if raw.EstimatedWeight.LessThan(decimal.Zero) {
			return nil, fmt.Errorf("%w: perkiraan berat baris %d tidak boleh negatif", ErrInvalidInput, idx+1)
		}
		if itemType == "DEVICE" {
			if raw.DeviceID == nil || *raw.DeviceID <= 0 {
				return nil, fmt.Errorf("%w: perangkat baris %d belum dipilih", ErrInvalidInput, idx+1)
			}
			device, err := s.repo.DeviceForWriteOff(ctx, tx, *raw.DeviceID, input.OutletID)
			if err != nil {
				return nil, err
			}
			wasteTypeID, err := s.resolveWasteType(ctx, tx, raw.WasteTypeID, itemType, nil, nil)
			if err != nil {
				return nil, err
			}
			preparedItem := domain.AutomatedWriteOffItem{
				ItemType:        "DEVICE",
				DeviceID:        raw.DeviceID,
				UnitID:          device.UnitID,
				WasteTypeID:     &wasteTypeID,
				Quantity:        raw.Quantity,
				EstimatedWeight: raw.EstimatedWeight,
			}
			loss := roundValue(device.AcquisitionCost.Mul(preparedItem.Quantity), 4)
			prepared = append(prepared, preparedItem)
			wasteTypeIDs = append(wasteTypeIDs, wasteTypeID)
			unitCosts = append(unitCosts, device.AcquisitionCost)
			losses = append(losses, loss)
			totalLoss = totalLoss.Add(loss)
			totalWeight = totalWeight.Add(preparedItem.EstimatedWeight)
			deviceCount++
			continue
		}
		batch, err := s.repo.BatchForWriteOff(ctx, tx, raw.BatchID, input.OutletID)
		if err != nil {
			return nil, err
		}
		if batch.ItemType != itemType {
			return nil, fmt.Errorf("%w: jenis item baris %d tidak sesuai batch", ErrInvalidInput, idx+1)
		}
		used := batchUsage[batch.BatchID].Add(raw.Quantity)
		if used.GreaterThan(batch.AvailableQuantity.Add(batch.ReservedQuantity)) {
			return nil, fmt.Errorf("%w: kuantitas %s melebihi saldo fisik batch %s", ErrInvalidInput, batch.ItemName, batch.BatchNumber)
		}
		batchUsage[batch.BatchID] = used

		wasteTypeID, err := s.resolveWasteType(ctx, tx, raw.WasteTypeID, itemType, batch.ProductID, batch.IngredientID)
		if err != nil {
			return nil, err
		}

		preparedItem := domain.AutomatedWriteOffItem{
			ItemType:        batch.ItemType,
			ProductID:       batch.ProductID,
			IngredientID:    batch.IngredientID,
			UnitID:          batch.UnitID,
			BatchID:         batch.BatchID,
			WasteTypeID:     &wasteTypeID,
			Quantity:        raw.Quantity,
			EstimatedWeight: raw.EstimatedWeight,
		}
		unitCost, err := s.repo.PreviewBatchUnitCost(ctx, tx, domain.StockWriteOffItemInput{
			ItemType: itemType, ProductID: batch.ProductID, IngredientID: batch.IngredientID, BatchID: batch.BatchID,
		}, input.OutletID, input.SourceType == "DELIVERY_POD")
		if err != nil {
			return nil, err
		}
		loss := roundValue(unitCost.Mul(preparedItem.Quantity), 4)
		prepared = append(prepared, preparedItem)
		wasteTypeIDs = append(wasteTypeIDs, wasteTypeID)
		unitCosts = append(unitCosts, unitCost)
		losses = append(losses, loss)
		totalLoss = totalLoss.Add(loss)
		totalWeight = totalWeight.Add(preparedItem.EstimatedWeight)
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.stock_write_offs", "write_off_number", "WOF")
	if err != nil {
		return nil, err
	}
	var id string
	if deviceCount == len(prepared) {
		id, err = s.repo.CreateAutomatedDeviceWriteOff(ctx, tx, number, input, actorID, totalLoss, totalWeight)
	} else {
		id, err = s.repo.CreateAutomatedWriteOff(ctx, tx, number, input, actorID, totalLoss, totalWeight)
	}
	if err != nil {
		return nil, err
	}
	for idx, item := range prepared {
		itemID, err := s.repo.InsertAutomatedWriteOffItem(ctx, tx, id, item, wasteTypeIDs[idx], unitCosts[idx], losses[idx])
		if err != nil {
			return nil, err
		}
		if item.ItemType == "DEVICE" {
			continue
		}
		line := domain.StockWriteOffItem{
			ID: itemID, ItemType: item.ItemType, ProductID: item.ProductID, IngredientID: item.IngredientID,
			UnitID: item.UnitID, BatchID: item.BatchID, QuantityWrittenOff: item.Quantity,
		}
		if err := s.reserveAutomatedLine(ctx, tx, id, number, input.OutletID, line, actorID); err != nil {
			return nil, err
		}
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "CREATE", actorID, &input.OutletID, nil, nil,
		map[string]any{
			"document_number":                 number,
			"status":                          labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
			"write_off_reason":                labelOr(writeOffReasonLabels, input.WriteOffReason, input.WriteOffReason),
			"source_type":                     labelOr(sourceTypeLabels, input.SourceType, input.SourceType),
			"source_document_number":          input.SourceDocumentNumber,
			"item_count":                      len(prepared),
			"total_cost_of_goods_sold_loss":   totalLoss.String(),
			"total_estimated_weight_kilogram": totalWeight.String(),
		}); err != nil {
		return nil, err
	}
	return &domain.SystemWriteOffResult{ID: id, Number: number}, nil
}

func (s *Service) reserveAutomatedLine(ctx context.Context, tx repository.DBTX, writeOffID, number string,
	outletID int, line domain.StockWriteOffItem, actorID string) error {
	physical, err := s.repo.BatchStockForUpdate(ctx, tx, line.BatchID, outletID)
	if err != nil {
		return err
	}
	if physical.LessThan(line.QuantityWrittenOff) {
		return fmt.Errorf("%w: kuantitas %s melebihi saldo fisik batch %s", ErrInvalidInput, line.ItemType, line.BatchID)
	}
	available, err := s.repo.AvailableStockForUpdate(ctx, tx, line, outletID)
	if err != nil {
		return err
	}
	if available.LessThan(line.QuantityWrittenOff) {
		return fmt.Errorf("%w: Real ATP tidak mencukupi untuk mengunci %s", ErrInvalidInput, line.QuantityWrittenOff.String())
	}
	_, err = s.repo.ReserveBatchStock(ctx, tx, writeOffID, number, actorID, line, outletID)
	return err
}

func (s *Service) resolveWasteType(ctx context.Context, tx repository.DBTX, requested *int, itemType string, productID, ingredientID *int) (int, error) {
	if requested != nil && *requested > 0 {
		if _, err := s.repo.WasteTypeByID(ctx, tx, *requested); err != nil {
			return 0, fmt.Errorf("%w: jenis limbah tidak ditemukan", ErrInvalidInput)
		}
		return *requested, nil
	}
	if itemType == "PRODUCT" || itemType == "INGREDIENT" {
		if _, _, defaultID, err := s.repo.ProductIdentity(ctx, tx, itemType, productID, ingredientID); err == nil && defaultID != nil && *defaultID > 0 {
			if _, err := s.repo.WasteTypeByID(ctx, tx, *defaultID); err == nil {
				return *defaultID, nil
			}
		}
	}
	defaultType, err := s.repo.WasteTypeByCode(ctx, tx, "A337-2")
	if err == nil {
		return defaultType.ID, nil
	}
	types, listErr := s.repo.WasteTypes(ctx, tx)
	if listErr == nil && len(types) > 0 {
		return types[0].ID, nil
	}
	return 0, fmt.Errorf("%w: jenis limbah default belum tersedia", ErrInvalidInput)
}

// CreateDestroyOnSiteWriteOff records rejected GRN goods destroyed on site. The
// inventory is not deducted because the goods never entered stock.
func (s *Service) CreateDestroyOnSiteWriteOff(ctx context.Context, tx repository.DBTX, input domain.DestroyOnSiteInput, actorID string) (*domain.SystemWriteOffResult, error) {
	if input.CompanyID <= 0 || input.OutletID <= 0 {
		return nil, fmt.Errorf("%w: perusahaan dan cabang wajib diisi", ErrInvalidInput)
	}
	if strings.TrimSpace(input.GoodsReceiptID) == "" || strings.TrimSpace(input.GoodsReceiptNumber) == "" {
		return nil, fmt.Errorf("%w: dokumen penerimaan barang wajib diisi", ErrInvalidInput)
	}
	input.SettlementScheme = strings.ToUpper(strings.TrimSpace(input.SettlementScheme))
	if _, ok := settlementSchemeLabels[input.SettlementScheme]; !ok {
		return nil, fmt.Errorf("%w: skema penyelesaian vendor tidak dikenali", ErrInvalidInput)
	}
	input.EvidencePhotoURL = strings.TrimSpace(input.EvidencePhotoURL)
	if input.EvidencePhotoURL == "" {
		return nil, fmt.Errorf("%w: foto bukti pemusnahan di tempat wajib diunggah", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu barang ditolak wajib dipilih", ErrInvalidInput)
	}
	if strings.TrimSpace(input.Notes) == "" {
		input.Notes = "Barang ditolak QC pada penerimaan barang " + input.GoodsReceiptNumber + " dimusnahkan di tempat."
	}

	wasteTypeIDs := make([]int, 0, len(input.Items))
	totalLoss := decimal.Zero
	totalWeight := decimal.Zero
	for idx, item := range input.Items {
		if item.Quantity.LessThanOrEqual(decimal.Zero) {
			return nil, fmt.Errorf("%w: kuantitas musnah baris %d harus lebih dari nol", ErrInvalidInput, idx+1)
		}
		wasteTypeID, err := s.resolveWasteType(ctx, tx, item.WasteTypeID, strings.ToUpper(strings.TrimSpace(item.ItemType)), item.ProductID, item.IngredientID)
		if err != nil {
			return nil, err
		}
		wasteTypeIDs = append(wasteTypeIDs, wasteTypeID)
		totalLoss = totalLoss.Add(roundValue(item.Quantity.Mul(item.UnitPrice), 4))
		totalWeight = totalWeight.Add(item.EstimatedWeight)
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.stock_write_offs", "write_off_number", "WOF")
	if err != nil {
		return nil, err
	}
	id, err := s.repo.CreateDestroyOnSiteWriteOff(ctx, tx, number, input, actorID, totalLoss, totalWeight)
	if err != nil {
		return nil, err
	}
	for idx, item := range input.Items {
		if err := s.repo.InsertDestroyOnSiteItem(ctx, tx, id, item, wasteTypeIDs[idx]); err != nil {
			return nil, err
		}
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_WRITE_OFF", id, "CREATE", actorID, &input.OutletID, nil, nil,
		map[string]any{
			"document_number":                 number,
			"status":                          labelOr(writeOffStatusLabels, "SUBMITTED", "SUBMITTED"),
			"write_off_reason":                labelOr(writeOffReasonLabels, "QC_REJECTED_DESTROY_ON_SITE", "QC_REJECTED_DESTROY_ON_SITE"),
			"source_type":                     labelOr(sourceTypeLabels, "GOODS_RECEIPT_REJECTION", "GOODS_RECEIPT_REJECTION"),
			"source_document_number":          input.GoodsReceiptNumber,
			"settlement_scheme":               settlementSchemeText(&input.SettlementScheme),
			"item_count":                      len(input.Items),
			"total_cost_of_goods_sold_loss":   totalLoss.String(),
			"total_estimated_weight_kilogram": totalWeight.String(),
		}); err != nil {
		return nil, err
	}
	return &domain.SystemWriteOffResult{ID: id, Number: number}, nil
}

// RecordClinicalWaste is the internal contract consumed by the EMR module in
// Sprint 4. It must be called inside the caller's transaction so EMR usage and
// TPS generation commit atomically.
func (s *Service) RecordClinicalWaste(ctx context.Context, tx repository.DBTX, input domain.ClinicalWasteLogInput, actorID string) (string, error) {
	if input.CompanyID <= 0 || input.OutletID <= 0 {
		return "", fmt.Errorf("%w: perusahaan dan cabang wajib diisi", ErrInvalidInput)
	}
	if input.WasteTypeID <= 0 {
		return "", fmt.Errorf("%w: jenis limbah wajib diisi", ErrInvalidInput)
	}
	if input.WeightKilogram.LessThanOrEqual(decimal.Zero) {
		return "", fmt.Errorf("%w: berat timbulan harus lebih dari nol", ErrInvalidInput)
	}
	if input.ContainerCount <= 0 {
		input.ContainerCount = 1
	}
	if strings.TrimSpace(input.ContainerType) == "" {
		input.ContainerType = "KANTONG_KUNING"
	}
	if strings.TrimSpace(input.SourceType) == "" {
		input.SourceType = "MANUAL_TPS_ENTRY"
	}
	id, number, merged, err := s.repo.UpsertClinicalLog(ctx, tx, input, actorID)
	if err != nil {
		return "", err
	}
	action := "CREATE"
	if merged {
		action = "UPDATE"
	}
	if err := s.repo.InsertAudit(ctx, tx, "CLINICAL_WASTE_LOG", id, action, actorID, &input.OutletID, nil, nil,
		map[string]any{
			"document_number": number,
			"weight_kilogram": input.WeightKilogram.String(),
			"container_count": input.ContainerCount,
			"waste_type_id":   input.WasteTypeID,
			"source_type":     labelOr(sourceTypeLabels, input.SourceType, input.SourceType),
		}); err != nil {
		return "", err
	}
	return id, nil
}
