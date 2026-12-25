package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/modules/waste/repository"
)

func journalToday() string { return time.Now().Format("2006-01-02") }

func mapJournalError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, accountingsvc.ErrUnbalanced), errors.Is(err, accountingsvc.ErrInvalidInput):
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	case errors.Is(err, accountingsvc.ErrMappingNotFound), errors.Is(err, accountingsvc.ErrPeriodClosed),
		errors.Is(err, accountingsvc.ErrInvalidState), errors.Is(err, accountingsvc.ErrAlreadyReversed):
		return fmt.Errorf("%w: %w", ErrInvalidState, err)
	default:
		return err
	}
}

// postWriteOffJournal records WRITE_OFF_APPROVE when an approved write-off
// deducts inventory, or when a delivered-in-transit device (DELIVERY_POD) is
// retired from the fixed-asset register. GRN QC rejection destroy-on-site stays
// journal-free because goods never entered inventory. Write-off expense is
// debited and inventory/fixed asset is credited per item type inside the
// caller's transaction.
func (s *Service) postWriteOffJournal(ctx context.Context, tx repository.DBTX, row *domain.StockWriteOffRow,
	lossByType map[string]decimal.Decimal, totalLoss decimal.Decimal, actorID string) error {
	if !row.DeductsInventory && row.SourceType != "DELIVERY_POD" {
		return nil
	}
	totalLoss = totalLoss.Round(4)
	if !totalLoss.GreaterThan(decimal.Zero) {
		return nil
	}
	keys := make([]string, 0, len(lossByType))
	sum := decimal.Zero
	for key, value := range lossByType {
		if value.Round(4).GreaterThan(decimal.Zero) {
			keys = append(keys, key)
			sum = sum.Add(value.Round(4))
		}
	}
	sort.Strings(keys)
	outletID := row.OutletID
	lines := make([]accountingdomain.JournalLineInput, 0, len(keys)+1)
	lines = append(lines, accountingdomain.JournalLineInput{
		MappingKey: "WRITE_OFF_EXPENSE",
		Mapping: &accountingdomain.MappingFilter{
			CompanyID:  row.CompanyID,
			MappingKey: "WRITE_OFF_EXPENSE",
		},
		OutletID:    &outletID,
		DebitAmount: totalLoss,
	})
	creditTotal := decimal.Zero
	for _, key := range keys {
		amount := lossByType[key].Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		mappingKey := "INVENTORY_ASSET"
		filter := &accountingdomain.MappingFilter{
			CompanyID:  row.CompanyID,
			MappingKey: mappingKey,
			ItemType:   key,
		}
		if key == "DEVICE" {
			mappingKey = "FIXED_ASSET_DEVICE"
			filter = &accountingdomain.MappingFilter{
				CompanyID:  row.CompanyID,
				MappingKey: mappingKey,
			}
		}
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:   mappingKey,
			Mapping:      filter,
			OutletID:     &outletID,
			CreditAmount: amount,
		})
		creditTotal = creditTotal.Add(amount)
	}
	if !creditTotal.Equal(totalLoss) {
		// Fallback when per-line losses were unavailable: credit the general
		// inventory account for the recognized total loss so the entry balances.
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "INVENTORY_ASSET",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  row.CompanyID,
				MappingKey: "INVENTORY_ASSET",
			},
			OutletID:     &outletID,
			CreditAmount: totalLoss.Sub(creditTotal),
		})
	}
	docType := "STOCK_WRITE_OFF"
	docID := row.ID
	docNumber := row.WriteOffNumber
	_, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            row.CompanyID,
		TransactionDate:      journalToday(),
		PostingDate:          journalToday(),
		EntryType:            "AUTO",
		SourceModule:         "WASTE",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &docID,
		SourceDocumentNumber: &docNumber,
		EventType:            "WRITE_OFF_APPROVE",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Pemusnahan stok %s", row.WriteOffNumber),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return mapJournalError(err)
	}
	return nil
}
