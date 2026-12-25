package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
)

var validSettlementSchemes = map[string]bool{
	"FINANCIAL_CREDIT": true, "REPLACEMENT": true, "INTERNAL_LOSS": true,
}

// DestroyOnSite records rejected QC goods destroyed before they ever entered
// stock. The rejected quantity is resolved in the same transaction that creates
// the non-stock write-off, so the same goods can never be returned twice.
func (s *Service) DestroyOnSite(ctx context.Context, receiptID string, input domain.DestroyOnSiteInput, actorID string, outletScope *int) (*domain.DestroyOnSiteResult, error) {
	input.SettlementScheme = strings.ToUpper(strings.TrimSpace(input.SettlementScheme))
	if !validSettlementSchemes[input.SettlementScheme] {
		return nil, fmt.Errorf("%w: skema penyelesaian vendor tidak dikenali", ErrInvalidInput)
	}
	input.EvidencePhotoURL = strings.TrimSpace(input.EvidencePhotoURL)
	if input.EvidencePhotoURL == "" {
		return nil, fmt.Errorf("%w: foto bukti pemusnahan di tempat wajib diunggah", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu barang ditolak wajib dipilih", ErrInvalidInput)
	}
	if s.writeOffs == nil {
		return nil, fmt.Errorf("%w: layanan pemusnahan limbah belum tersedia", ErrInvalidInput)
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	receipt, err := s.repo.LockGoodsReceipt(ctx, tx, receiptID)
	if err != nil {
		return nil, err
	}
	switch receipt.Status {
	case "RECEIVED", "INSPECTED", "RETURNED_PARTIAL":
	default:
		return nil, fmt.Errorf("%w: pemusnahan di tempat hanya untuk penerimaan yang sudah diposting", ErrInvalidState)
	}
	if outletScope != nil && receipt.DestinationOutletID != *outletScope {
		return nil, ErrNotFound
	}
	order, err := s.repo.GetPurchaseOrder(ctx, tx, receipt.PurchaseOrderID)
	if err != nil {
		return nil, err
	}
	rate := order.ExchangeRate
	if rate.LessThanOrEqual(decimal.Zero) {
		rate = decimal.NewFromInt(1)
	}
	itemsByID := make(map[string]domain.GoodsReceiptItemRow, len(receipt.Items))
	for _, item := range receipt.Items {
		itemsByID[item.ID] = item
	}

	writeOffItems := make([]wastedomain.DestroyOnSiteItemInput, 0, len(input.Items))
	resolvedTotal := decimal.Zero
	for idx, raw := range input.Items {
		if strings.TrimSpace(raw.GoodsReceiptItemID) == "" {
			return nil, fmt.Errorf("%w: baris penerimaan %d wajib dipilih", ErrInvalidInput, idx+1)
		}
		line, ok := itemsByID[raw.GoodsReceiptItemID]
		if !ok {
			return nil, fmt.Errorf("%w: baris penerimaan %d tidak berasal dari dokumen ini", ErrInvalidInput, idx+1)
		}
		if !raw.QuantityToDestroy.GreaterThan(decimal.Zero) {
			return nil, fmt.Errorf("%w: kuantitas musnah %s harus lebih dari nol", ErrInvalidInput, line.ItemName)
		}
		remaining := line.QuantityRejected.Sub(line.RejectedResolvedQuantity)
		if remaining.LessThan(decimal.Zero) {
			remaining = decimal.Zero
		}
		if raw.QuantityToDestroy.GreaterThan(remaining) {
			return nil, fmt.Errorf("%w: kuantitas musnah %s melebihi sisa barang ditolak (%s)",
				ErrInvalidInput, line.ItemName, remaining.String())
		}
		if raw.WasteTypeID <= 0 {
			return nil, fmt.Errorf("%w: jenis limbah %s wajib dipilih", ErrInvalidInput, line.ItemName)
		}
		if raw.EstimatedWeightKilogram.LessThan(decimal.Zero) {
			return nil, fmt.Errorf("%w: perkiraan berat %s tidak boleh negatif", ErrInvalidInput, line.ItemName)
		}
		if err := s.repo.IncrementRejectedResolvedQuantity(ctx, tx, line.ID, raw.QuantityToDestroy); err != nil {
			return nil, err
		}
		unitPrice := line.UnitPrice
		if line.QuantityOrdered.GreaterThan(decimal.Zero) {
			unitPrice = unitPrice.Sub(line.DiscountAmount.Div(line.QuantityOrdered))
		}
		if unitPrice.LessThan(decimal.Zero) {
			unitPrice = decimal.Zero
		}
		unitPrice = round4(unitPrice.Mul(rate))
		wtID := raw.WasteTypeID
		writeOffItems = append(writeOffItems, wastedomain.DestroyOnSiteItemInput{
			GoodsReceiptItemID: line.ID,
			ItemType:           line.ItemType,
			ProductID:          line.ProductID,
			IngredientID:       line.IngredientID,
			UnitID:             line.UnitID,
			Quantity:           round4(raw.QuantityToDestroy),
			WasteTypeID:        &wtID,
			EstimatedWeight:    round4(raw.EstimatedWeightKilogram),
			UnitPrice:          unitPrice,
		})
		resolvedTotal = resolvedTotal.Add(raw.QuantityToDestroy)
	}

	result, err := s.writeOffs.CreateDestroyOnSiteWriteOff(ctx, tx, wastedomain.DestroyOnSiteInput{
		GoodsReceiptID:     receipt.ID,
		GoodsReceiptNumber: receipt.GoodsReceiptNumber,
		CompanyID:          receipt.ReceiverCompanyID,
		OutletID:           receipt.DestinationOutletID,
		SettlementScheme:   input.SettlementScheme,
		EvidencePhotoURL:   input.EvidencePhotoURL,
		Notes:              strings.TrimSpace(input.Notes),
		Items:              writeOffItems,
	}, actorID)
	if err != nil {
		return nil, err
	}

	newValues := auditIdentity(map[string]any{
		"status":             receipt.Status,
		"write_off_number":   result.Number,
		"settlement_scheme":  input.SettlementScheme,
		"resolved_quantity":  resolvedTotal,
		"item_count":         len(writeOffItems),
		"evidence_photo_url": input.EvidencePhotoURL,
	}, receipt.GoodsReceiptNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "GOODS_RECEIPT", receipt.ID, "DESTROYED_ON_SITE", actorID,
		&receipt.DestinationOutletID, strPtr(strings.TrimSpace(input.Notes)), nil, newValues); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pemusnahan di tempat: %w", err)
	}
	return &domain.DestroyOnSiteResult{
		WriteOffID:     result.ID,
		WriteOffNumber: result.Number,
		ResolvedTotal:  resolvedTotal,
	}, nil
}

// CreateFinancialDebitNote issues a debit note for a vendor credit settlement
// without touching stock, because the destroyed goods were never received.
func (s *Service) CreateFinancialDebitNote(ctx context.Context, tx repository.DBTX, input wastedomain.FinancialDebitNoteInput, actorID string) (wastedomain.FinancialDebitNoteResult, error) {
	var result wastedomain.FinancialDebitNoteResult
	if strings.TrimSpace(input.GoodsReceiptID) == "" {
		return result, fmt.Errorf("%w: nota debit finansial wajib merujuk penerimaan barang", ErrInvalidInput)
	}
	reason, err := validateReturnReason(input.ReturnReason)
	if err != nil {
		return result, err
	}
	if len(input.Items) == 0 {
		return result, fmt.Errorf("%w: nota debit finansial minimal memiliki satu item", ErrInvalidInput)
	}
	receipt, err := s.repo.GetGoodsReceipt(ctx, tx, input.GoodsReceiptID)
	if err != nil {
		return result, err
	}
	billID := input.VendorBillID
	if billID == nil {
		billID, err = s.repo.LatestVendorBillIDForOrder(ctx, tx, receipt.PurchaseOrderID)
		if err != nil {
			return result, err
		}
	}

	subtotal := decimal.Zero
	items := make([]domain.DebitNoteItemInput, 0, len(input.Items))
	for _, item := range input.Items {
		itemType := strings.ToUpper(strings.TrimSpace(item.ItemType))
		if err := validateItemReference(itemType, item.ProductID, item.IngredientID); err != nil {
			return result, err
		}
		if item.UnitID <= 0 || !positive(item.Quantity) {
			return result, fmt.Errorf("%w: item nota debit finansial tidak valid", ErrInvalidInput)
		}
		unitPrice := item.UnitPrice
		if unitPrice.LessThan(decimal.Zero) {
			unitPrice = decimal.Zero
		}
		items = append(items, domain.DebitNoteItemInput{
			ItemType:         itemType,
			ProductID:        item.ProductID,
			IngredientID:     item.IngredientID,
			UnitID:           item.UnitID,
			QuantityReturned: round4(item.Quantity),
			UnitPrice:        round4(unitPrice),
		})
		subtotal = subtotal.Add(item.Quantity.Mul(unitPrice))
	}
	subtotal = round4(subtotal)
	tax := round4(input.TaxAmount)
	if tax.LessThan(decimal.Zero) {
		return result, fmt.Errorf("%w: nilai pajak nota debit finansial tidak boleh negatif", ErrInvalidInput)
	}
	total := round4(subtotal.Add(tax))
	notes := strings.TrimSpace(input.Notes)
	if notes == "" {
		notes = "Kredit finansial otomatis untuk pemusnahan barang ditolak."
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.debit_notes", "debit_note_number", "DN")
	if err != nil {
		return result, err
	}
	id, err := s.repo.CreateDebitNote(ctx, tx, domain.DebitNoteInput{
		VendorID:       receipt.VendorID,
		BuyerCompanyID: receipt.ReceiverCompanyID,
		OutletID:       receipt.DestinationOutletID,
		GoodsReceiptID: &receipt.ID,
		VendorBillID:   billID,
		ReturnReason:   reason,
		TaxAmount:      tax,
		Notes:          strPtr(notes),
		Items:          items,
	}, number, actorID, subtotal, total)
	if err != nil {
		return result, err
	}
	if err := s.repo.SetDebitNoteStatus(ctx, tx, id, "DRAFT", "ISSUED_TO_VENDOR"); err != nil {
		return result, err
	}
	newValues := auditIdentity(map[string]any{
		"status":               "ISSUED_TO_VENDOR",
		"return_reason":        reason,
		"vendor_name":          receipt.VendorName,
		"goods_receipt_number": receipt.GoodsReceiptNumber,
		"subtotal_amount":      subtotal,
		"tax_amount":           tax,
		"total_amount":         total,
		"financial_only":       true,
		"stock_reduced":        false,
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "DEBIT_NOTE", id, "ISSUED_TO_VENDOR", actorID,
		&receipt.DestinationOutletID, strPtr(notes), nil, newValues); err != nil {
		return result, err
	}
	journalLines := make([]debitNoteJournalLine, 0, len(items))
	for _, item := range items {
		amount := round4(item.QuantityReturned.Mul(item.UnitPrice))
		if amount.GreaterThan(decimal.Zero) {
			journalLines = append(journalLines, debitNoteJournalLine{
				ItemType: item.ItemType,
				Amount:   amount,
				Rejected: true,
			})
		}
	}
	if err := s.postDebitNoteJournal(ctx, tx, debitNoteJournalData{
		ID:               id,
		Number:           number,
		CompanyID:        receipt.ReceiverCompanyID,
		OutletID:         receipt.DestinationOutletID,
		VendorID:         receipt.VendorID,
		VendorBillID:     billID,
		GoodsReceiptID:   &receipt.ID,
		TaxAmount:        tax,
		Lines:            journalLines,
		FallbackSubtotal: subtotal,
		TransactionDate:  todayDate(),
	}, actorID); err != nil {
		return result, err
	}
	return wastedomain.FinancialDebitNoteResult{ID: id, Number: number}, nil
}
