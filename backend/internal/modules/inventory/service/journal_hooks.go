package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

func transferJournalDate() string { return time.Now().Format("2006-01-02") }

func mapTransferJournalError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, accountingsvc.ErrUnbalanced), errors.Is(err, accountingsvc.ErrInvalidInput):
		return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	case errors.Is(err, accountingsvc.ErrMappingNotFound), errors.Is(err, accountingsvc.ErrPeriodClosed),
		errors.Is(err, accountingsvc.ErrInvalidState), errors.Is(err, accountingsvc.ErrAlreadyReversed):
		return fmt.Errorf("%w: %w", ErrInvalidState, err)
	default:
		return err
	}
}

// postTransferCompleteJournal records STOCK_TRANSFER_COMPLETE when an internal
// transfer reaches COMPLETED: destination outlet inventory is debited and source
// outlet inventory is credited for the cumulative received quantity value.
func (s *Service) postTransferCompleteJournal(ctx context.Context, tx repository.DBTX, transfer *domain.TransferRow,
	companyID int, actorID string) error {
	amounts := make(map[string]decimal.Decimal)
	total := decimal.Zero
	for _, item := range transfer.Items {
		quantity := item.QuantityReceived + item.QuantityDamaged
		if quantity <= 0 || item.UnitCost == nil {
			continue
		}
		unitCost := decimal.NewFromFloat(*item.UnitCost)
		if !unitCost.GreaterThan(decimal.Zero) {
			continue
		}
		amount := decimal.NewFromFloat(quantity).Mul(unitCost).Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		itemType := strings.ToUpper(strings.TrimSpace(item.ItemType))
		amounts[itemType] = amounts[itemType].Add(amount)
		total = total.Add(amount)
	}
	// Include freight capitalized into the destination valuation layers so the
	// inventory transfer journal moves the same landed cost as the stock ledger.
	freightByType, err := s.repo.TransferFreightByItemType(ctx, tx, transfer.ID)
	if err != nil {
		return err
	}
	for itemType, freight := range freightByType {
		freight = freight.Round(4)
		if !freight.GreaterThan(decimal.Zero) {
			continue
		}
		amounts[itemType] = amounts[itemType].Add(freight)
		total = total.Add(freight)
	}
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	keys := make([]string, 0, len(amounts))
	for key := range amounts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sourceOutlet := transfer.SourceOutletID
	targetOutlet := transfer.TargetOutletID
	lines := make([]accountingdomain.JournalLineInput, 0, len(keys)*2)
	for _, key := range keys {
		amount := amounts[key].Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		mappingKey := "INVENTORY_ASSET"
		filter := &accountingdomain.MappingFilter{
			CompanyID:  companyID,
			MappingKey: mappingKey,
			ItemType:   key,
		}
		refType := key
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:        mappingKey,
			Mapping:           filter,
			OutletID:          &targetOutlet,
			DebitAmount:       amount,
			ReferenceItemType: &refType,
		})
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:        mappingKey,
			Mapping:           filter,
			OutletID:          &sourceOutlet,
			CreditAmount:      amount,
			ReferenceItemType: &refType,
		})
	}
	docType := "STOCK_TRANSFER"
	docID := transfer.ID
	docNumber := transfer.TransferNumber
	_, err = accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            companyID,
		TransactionDate:      transferJournalDate(),
		PostingDate:          transferJournalDate(),
		EntryType:            "AUTO",
		SourceModule:         "INVENTORY",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &docID,
		SourceDocumentNumber: &docNumber,
		EventType:            "STOCK_TRANSFER_COMPLETE",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Penyelesaian transfer stok %s", transfer.TransferNumber),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return mapTransferJournalError(err)
	}
	return nil
}
