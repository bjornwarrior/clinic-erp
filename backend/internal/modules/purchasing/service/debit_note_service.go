package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

var validReturnReasons = map[string]bool{
	"DAMAGED_GOODS": true, "WRONG_ITEM": true, "OVER_BILLED": true, "EXPIRED": true, "OTHER": true,
}

func (s *Service) ListDebitNotes(ctx context.Context, f domain.DebitNoteFilter, outletScope *int) (*PageResult[domain.DebitNoteRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListDebitNotes(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.DebitNoteRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetDebitNote(ctx context.Context, id string) (*domain.DebitNoteRow, error) {
	return s.repo.GetDebitNote(ctx, s.repo.DB(), id)
}

func (s *Service) ReturnableGoodsReceipts(ctx context.Context, outletScope *int, search string, limit int) ([]domain.ReturnableGoodsReceiptOption, error) {
	return s.repo.ListReturnableGoodsReceipts(ctx, outletScope, search, limit)
}

func normalizeOptionalID(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func trimmedPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateReturnReason(reason string) (string, error) {
	reason = strings.ToUpper(strings.TrimSpace(reason))
	if !validReturnReasons[reason] {
		return "", fmt.Errorf("%w: alasan retur tidak dikenal", ErrInvalidInput)
	}
	return reason, nil
}

// CreateDebitNote stores a DRAFT return. Physical lines may reference an
// inventory batch; the stock is only reduced when the note is issued.
func (s *Service) CreateDebitNote(ctx context.Context, input domain.DebitNoteInput, actorID string, outletScope *int) (string, error) {
	reason, err := validateReturnReason(input.ReturnReason)
	if err != nil {
		return "", err
	}
	input.ReturnReason = reason
	input.GoodsReceiptID = normalizeOptionalID(input.GoodsReceiptID)
	input.VendorBillID = normalizeOptionalID(input.VendorBillID)
	input.Notes = trimmedPtr(input.Notes)
	if input.GoodsReceiptID == nil && input.VendorBillID == nil {
		return "", fmt.Errorf("%w: nota debit wajib merujuk penerimaan barang dan/atau faktur pemasok", ErrInvalidInput)
	}
	if !nonNegative(input.TaxAmount) {
		return "", fmt.Errorf("%w: nilai pajak retur tidak boleh negatif", ErrInvalidInput)
	}
	input.TaxAmount = round4(input.TaxAmount)
	if input.OutletID <= 0 && outletScope != nil {
		input.OutletID = *outletScope
	}
	if len(input.Items) == 0 {
		return "", fmt.Errorf("%w: nota debit minimal memiliki satu item", ErrInvalidInput)
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var receiptNumber, billNumber, vendorName string
	var receiptRow *domain.GoodsReceiptRow
	if input.GoodsReceiptID != nil {
		receipt, err := s.repo.GetGoodsReceipt(ctx, tx, *input.GoodsReceiptID)
		if err != nil {
			return "", err
		}
		receiptRow = receipt
		switch receipt.Status {
		case "RECEIVED", "INSPECTED", "RETURNED_PARTIAL":
		default:
			return "", fmt.Errorf("%w: retur hanya untuk penerimaan yang sudah diposting", ErrInvalidState)
		}
		if outletScope != nil && receipt.DestinationOutletID != *outletScope {
			return "", ErrNotFound
		}
		if input.OutletID != 0 && input.OutletID != receipt.DestinationOutletID {
			return "", fmt.Errorf("%w: cabang retur tidak sesuai cabang penerimaan", ErrInvalidInput)
		}
		input.OutletID = receipt.DestinationOutletID
		if input.VendorID != 0 && input.VendorID != receipt.VendorID {
			return "", fmt.Errorf("%w: pemasok retur tidak sesuai penerimaan barang", ErrInvalidInput)
		}
		input.VendorID = receipt.VendorID
		if input.BuyerCompanyID != 0 && input.BuyerCompanyID != receipt.ReceiverCompanyID {
			return "", fmt.Errorf("%w: PT pembeli retur tidak sesuai penerimaan barang", ErrInvalidInput)
		}
		input.BuyerCompanyID = receipt.ReceiverCompanyID
		receiptNumber = receipt.GoodsReceiptNumber
		vendorName = receipt.VendorName
	}
	if input.VendorBillID != nil {
		bill, err := s.repo.GetVendorBill(ctx, tx, *input.VendorBillID)
		if err != nil {
			return "", err
		}
		if outletScope != nil && bill.DestinationOutletID != *outletScope {
			return "", ErrNotFound
		}
		if input.OutletID != 0 && input.OutletID != bill.DestinationOutletID {
			return "", fmt.Errorf("%w: cabang retur tidak sesuai cabang faktur", ErrInvalidInput)
		}
		input.OutletID = bill.DestinationOutletID
		if input.VendorID != 0 && input.VendorID != bill.VendorID {
			return "", fmt.Errorf("%w: pemasok retur tidak sesuai faktur pemasok", ErrInvalidInput)
		}
		input.VendorID = bill.VendorID
		if input.BuyerCompanyID != 0 && input.BuyerCompanyID != bill.BuyerCompanyID {
			return "", fmt.Errorf("%w: PT pembeli retur tidak sesuai faktur pemasok", ErrInvalidInput)
		}
		input.BuyerCompanyID = bill.BuyerCompanyID
		billNumber = bill.VendorBillNumber
		vendorName = bill.VendorName
	}
	if input.VendorID <= 0 || input.BuyerCompanyID <= 0 || input.OutletID <= 0 {
		return "", fmt.Errorf("%w: pemasok, PT pembeli, dan cabang retur wajib ditentukan", ErrInvalidInput)
	}

	subtotal := decimal.Zero
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		if err := validateItemReference(item.ItemType, item.ProductID, item.IngredientID); err != nil {
			return "", err
		}
		if item.UnitID <= 0 {
			return "", fmt.Errorf("%w: satuan item retur wajib dipilih", ErrInvalidInput)
		}
		if !positive(item.QuantityReturned) {
			return "", fmt.Errorf("%w: kuantitas retur harus lebih dari 0", ErrInvalidInput)
		}
		if !nonNegative(item.UnitPrice) {
			return "", fmt.Errorf("%w: harga satuan retur tidak boleh negatif", ErrInvalidInput)
		}
		item.QuantityReturned = round4(item.QuantityReturned)
		item.UnitPrice = round4(item.UnitPrice)
		item.BatchID = normalizeOptionalID(item.BatchID)
		item.BatchNumber = trimmedPtr(item.BatchNumber)
		item.Notes = trimmedPtr(item.Notes)
		if item.BatchID != nil {
			batchNumber, batchType, batchProduct, batchIngredient, _, err := s.repo.LockBatchInventory(ctx, tx, *item.BatchID, input.OutletID)
			if err != nil {
				return "", err
			}
			if !sameItemRef(item.ItemType, item.ProductID, item.IngredientID, batchType, batchProduct, batchIngredient) {
				return "", fmt.Errorf("%w: batch tidak sesuai dengan item retur", ErrInvalidInput)
			}
			if item.BatchNumber == nil {
				item.BatchNumber = strPtr(batchNumber)
			}
		}
		subtotal = subtotal.Add(item.QuantityReturned.Mul(item.UnitPrice))
	}
	subtotal = round4(subtotal)
	total := round4(subtotal.Add(input.TaxAmount))

	// Rejected goods never enter stock, so a non-stock return line must consume
	// the remaining rejected quantity and can never be handled twice (returned
	// and destroyed on site).
	if receiptRow != nil {
		if err := s.consumeRejectedQuantities(ctx, tx, receiptRow, input.Items); err != nil {
			return "", err
		}
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.debit_notes", "debit_note_number", "DN")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateDebitNote(ctx, tx, input, number, actorID, subtotal, total)
	if err != nil {
		return "", err
	}
	newValues := auditIdentity(map[string]any{
		"status":               "DRAFT",
		"return_reason":        input.ReturnReason,
		"vendor_name":          vendorName,
		"goods_receipt_number": receiptNumber,
		"vendor_bill_number":   billNumber,
		"subtotal_amount":      subtotal,
		"tax_amount":           input.TaxAmount,
		"total_amount":         total,
		"item_count":           len(input.Items),
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "DEBIT_NOTE", id, "CREATED", actorID, &input.OutletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit nota debit: %w", err)
	}
	return id, nil
}

// IssueDebitNote moves DRAFT to ISSUED_TO_VENDOR. Every physical line reduces
// the batch balance, the outlet stock balance, and consumes FIFO valuation
// layers atomically before a PURCHASE_RETURN movement is written.
func (s *Service) IssueDebitNote(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	note, err := s.repo.LockDebitNote(ctx, tx, id)
	if err != nil {
		return err
	}
	if note.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya draf nota debit yang dapat diterbitkan", ErrInvalidState)
	}

	type movementLine struct {
		itemType     string
		productID    *int
		ingredientID *int
		quantity     decimal.Decimal
		unitCost     decimal.Decimal
		batchID      string
	}
	lines := make([]movementLine, 0, len(note.Items))
	physicalItemCount := 0

	for _, item := range note.Items {
		if item.BatchID == nil || strings.TrimSpace(*item.BatchID) == "" {
			continue
		}
		factor, err := s.repo.ItemConversionFactor(ctx, tx, item.ItemType, item.ProductID, item.IngredientID, item.UnitID)
		if err != nil {
			return err
		}
		if !positive(factor) {
			return fmt.Errorf("%w: rasio konversi satuan item retur tidak valid", ErrInvalidInput)
		}
		baseQty := round4(item.QuantityReturned.Mul(factor))
		if !positive(baseQty) {
			return fmt.Errorf("%w: kuantitas dasar retur harus lebih dari 0", ErrInvalidInput)
		}
		_, batchType, batchProduct, batchIngredient, available, err := s.repo.LockBatchInventory(ctx, tx, *item.BatchID, note.OutletID)
		if err != nil {
			return err
		}
		if !sameItemRef(item.ItemType, item.ProductID, item.IngredientID, batchType, batchProduct, batchIngredient) {
			return fmt.Errorf("%w: batch tidak sesuai dengan item retur %s", ErrInvalidInput, item.ItemName)
		}
		if baseQty.GreaterThan(available) {
			return fmt.Errorf("%w: kuantitas retur %s melebihi saldo batch tersedia", ErrInvalidInput, item.ItemName)
		}
		if err := s.repo.DecreaseBatchStock(ctx, tx, *item.BatchID, note.OutletID, baseQty); err != nil {
			return err
		}
		if err := s.repo.DecreaseProductStock(ctx, tx, item.ItemType, item.ProductID, item.IngredientID, note.OutletID, baseQty); err != nil {
			return err
		}
		unitCost, err := s.repo.ConsumeValuationLayersForReturn(ctx, tx, item.ItemType, item.ProductID, item.IngredientID,
			note.OutletID, *item.BatchID, baseQty)
		if err != nil {
			return err
		}
		lines = append(lines, movementLine{
			itemType: item.ItemType, productID: item.ProductID, ingredientID: item.IngredientID,
			quantity: baseQty, unitCost: unitCost, batchID: *item.BatchID,
		})
		physicalItemCount++
	}

	if len(lines) > 0 {
		movementID, err := s.repo.InsertReturnStockMovement(ctx, tx, note.DebitNoteNumber,
			"purchasing-dn-"+note.ID, note.OutletID, note.ID, note.DebitNoteNumber, actorID, note.Notes)
		if err != nil {
			return err
		}
		for _, line := range lines {
			if err := s.repo.InsertStockMovementDetail(ctx, tx, movementID, line.itemType, line.productID, line.ingredientID,
				line.quantity, line.unitCost, line.batchID); err != nil {
				return err
			}
		}
	}

	if note.GoodsReceiptID != nil && strings.TrimSpace(*note.GoodsReceiptID) != "" {
		if err := s.repo.MarkGoodsReceiptReturnedPartial(ctx, tx, *note.GoodsReceiptID); err != nil {
			return err
		}
	}

	if err := s.repo.SetDebitNoteStatus(ctx, tx, note.ID, "DRAFT", "ISSUED_TO_VENDOR"); err != nil {
		return err
	}
	journalLines := make([]debitNoteJournalLine, 0, len(note.Items))
	for _, item := range note.Items {
		amount := item.SubtotalAmount
		if !amount.GreaterThan(decimal.Zero) {
			amount = round4(item.QuantityReturned.Mul(item.UnitPrice))
		}
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		journalLines = append(journalLines, debitNoteJournalLine{
			ItemType: item.ItemType,
			Amount:   round4(amount),
			Rejected: item.BatchID == nil || strings.TrimSpace(*item.BatchID) == "",
		})
	}
	transactionDate := todayDate()
	if !note.CreatedAt.IsZero() {
		transactionDate = note.CreatedAt.Format("2006-01-02")
	}
	if err := s.postDebitNoteJournal(ctx, tx, debitNoteJournalData{
		ID:              note.ID,
		Number:          note.DebitNoteNumber,
		CompanyID:       note.BuyerCompanyID,
		OutletID:        note.OutletID,
		VendorID:        note.VendorID,
		VendorBillID:    note.VendorBillID,
		GoodsReceiptID:  note.GoodsReceiptID,
		TaxAmount:       note.TaxAmount,
		Lines:           journalLines,
		TransactionDate: transactionDate,
	}, actorID); err != nil {
		return err
	}
	newValues := auditIdentity(map[string]any{
		"status":         "ISSUED_TO_VENDOR",
		"return_reason":  note.ReturnReason,
		"vendor_name":    note.VendorName,
		"total_amount":   note.TotalAmount,
		"physical_items": physicalItemCount,
		"stock_reduced":  len(lines) > 0,
	}, note.DebitNoteNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "DEBIT_NOTE", note.ID, "ISSUED_TO_VENDOR", actorID,
		&note.OutletID, nil, map[string]any{"status": note.Status}, newValues); err != nil {
		return err
	}
	for _, item := range note.Items {
		if item.BatchID == nil || strings.TrimSpace(*item.BatchID) == "" {
			continue
		}
		batchNumber := ""
		if item.BatchNumber != nil {
			batchNumber = *item.BatchNumber
		}
		payload := auditIdentity(map[string]any{
			"status":            "ISSUED_TO_VENDOR",
			"quantity_returned": item.QuantityReturned,
			"subtotal_amount":   item.SubtotalAmount,
			"item_type":         item.ItemType,
		}, note.DebitNoteNumber, batchNumber, item.ItemName, item.ItemCode)
		if err := s.repo.InsertAudit(ctx, tx, "DEBIT_NOTE", note.ID, "ISSUED_TO_VENDOR", actorID,
			&note.OutletID, nil, nil, payload); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit penerbitan nota debit: %w", err)
	}
	return nil
}

// AcceptDebitNote confirms the vendor agreed to the return and reduces the
// linked bill's payable amount.
func (s *Service) AcceptDebitNote(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	note, err := s.repo.LockDebitNote(ctx, tx, id)
	if err != nil {
		return err
	}
	if note.Status != "ISSUED_TO_VENDOR" {
		return fmt.Errorf("%w: hanya nota debit yang sudah diterbitkan yang dapat disetujui vendor", ErrInvalidState)
	}
	billCredited := false
	if note.VendorBillID != nil && strings.TrimSpace(*note.VendorBillID) != "" {
		if err := s.repo.CreditVendorBill(ctx, tx, *note.VendorBillID, note.TotalAmount); err != nil {
			return err
		}
		billCredited = true
	}
	if err := s.repo.SetDebitNoteStatus(ctx, tx, note.ID, "ISSUED_TO_VENDOR", "ACCEPTED_BY_VENDOR"); err != nil {
		return err
	}
	newValues := auditIdentity(map[string]any{
		"status":             "ACCEPTED_BY_VENDOR",
		"vendor_name":        note.VendorName,
		"vendor_bill_number": stringValue(note.VendorBillNumber),
		"total_amount":       note.TotalAmount,
		"bill_credited":      billCredited,
	}, note.DebitNoteNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "DEBIT_NOTE", note.ID, "ACCEPTED_BY_VENDOR", actorID,
		&note.OutletID, nil, map[string]any{"status": note.Status}, newValues); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit persetujuan nota debit: %w", err)
	}
	return nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// consumeRejectedQuantities validates and marks rejected GRN quantities as
// resolved for every non-stock (no batch) return line. Batched lines are
// physical accepted goods and follow the inventory return path instead.
func (s *Service) consumeRejectedQuantities(ctx context.Context, tx repository.DBTX,
	receipt *domain.GoodsReceiptRow, items []domain.DebitNoteItemInput) error {
	pending := make([]struct {
		id        string
		remaining decimal.Decimal
	}, 0, len(receipt.Items))
	for _, gri := range receipt.Items {
		remaining := gri.QuantityRejected.Sub(gri.RejectedResolvedQuantity)
		if remaining.GreaterThan(decimal.Zero) {
			pending = append(pending, struct {
				id        string
				remaining decimal.Decimal
			}{id: gri.ID, remaining: remaining})
		}
	}
	if len(pending) == 0 {
		// Every non-stock return line must consume a remaining rejected
		// quantity. When nothing is left, the loop below rejects the line.
		for idx, item := range items {
			if item.BatchID != nil || item.QuantityReturned.LessThanOrEqual(decimal.Zero) {
				continue
			}
			return fmt.Errorf("%w: kuantitas retur baris %d melebihi sisa barang ditolak", ErrInvalidInput, idx+1)
		}
		return nil
	}
	for idx, item := range items {
		if item.BatchID != nil {
			continue
		}
		need := item.QuantityReturned
		if need.LessThanOrEqual(decimal.Zero) {
			continue
		}
		for i := range pending {
			if need.LessThanOrEqual(decimal.Zero) {
				break
			}
			line := receipt.Items[i] // reference only; matching below uses pending order
			_ = line
			if pending[i].remaining.LessThanOrEqual(decimal.Zero) {
				continue
			}
			match := false
			for _, gri := range receipt.Items {
				if gri.ID != pending[i].id {
					continue
				}
				match = strings.EqualFold(gri.ItemType, item.ItemType) &&
					equalIntPtr(gri.ProductID, item.ProductID) &&
					equalIntPtr(gri.IngredientID, item.IngredientID) &&
					gri.UnitID == item.UnitID
				break
			}
			if !match {
				continue
			}
			take := need
			if take.GreaterThan(pending[i].remaining) {
				take = pending[i].remaining
			}
			if err := s.repo.IncrementRejectedResolvedQuantity(ctx, tx, pending[i].id, take); err != nil {
				return err
			}
			pending[i].remaining = pending[i].remaining.Sub(take)
			need = need.Sub(take)
		}
		if need.GreaterThan(decimal.Zero) {
			return fmt.Errorf("%w: kuantitas retur baris %d melebihi sisa barang ditolak", ErrInvalidInput, idx+1)
		}
	}
	return nil
}

func equalIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
