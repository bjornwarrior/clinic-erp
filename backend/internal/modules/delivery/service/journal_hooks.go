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
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
)

func todayDate() string { return time.Now().Format("2006-01-02") }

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

// postFreightAllocationJournal records FREIGHT_ALLOCATE inside the same
// transaction as the landed cost posting: asset accounts are debited and the
// freight accrual liability is credited.
func (s *Service) postFreightAllocationJournal(ctx context.Context, tx repository.DBTX,
	shipment *domain.ShipmentRow, preview *domain.AllocationResult, actorID string) error {
	amounts := make(map[string]decimal.Decimal)
	total := decimal.Zero
	for _, line := range preview.Lines {
		allocated := line.AllocatedAmount.Round(4)
		if !allocated.GreaterThan(decimal.Zero) {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line.ItemType))
		amounts[key] = amounts[key].Add(allocated)
		total = total.Add(allocated)
	}
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	keys := make([]string, 0, len(amounts))
	for key := range amounts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	outletID := 1
	if shipment.SourceOutletID != nil {
		outletID = *shipment.SourceOutletID
	} else if shipment.TargetOutletID != nil {
		outletID = *shipment.TargetOutletID
	}
	lines := make([]accountingdomain.JournalLineInput, 0, len(keys)+1)
	for _, key := range keys {
		amount := amounts[key].Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		mappingKey := "INVENTORY_ASSET"
		filter := &accountingdomain.MappingFilter{
			CompanyID:  shipment.CompanyID,
			MappingKey: mappingKey,
			ItemType:   key,
		}
		if key == "DEVICE" {
			mappingKey = "FIXED_ASSET_DEVICE"
			filter = &accountingdomain.MappingFilter{
				CompanyID:  shipment.CompanyID,
				MappingKey: mappingKey,
			}
		}
		refType := key
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:        mappingKey,
			Mapping:           filter,
			OutletID:          &outletID,
			DebitAmount:       amount,
			VendorID:          shipment.VendorID,
			ReferenceItemType: &refType,
		})
	}
	lines = append(lines, accountingdomain.JournalLineInput{
		MappingKey: "FREIGHT_ACCRUAL",
		Mapping: &accountingdomain.MappingFilter{
			CompanyID:  shipment.CompanyID,
			MappingKey: "FREIGHT_ACCRUAL",
		},
		OutletID:     &outletID,
		CreditAmount: total,
		VendorID:     shipment.VendorID,
	})
	docType := "SHIPMENT"
	docID := shipment.ID
	docNumber := shipment.ShipmentNumber
	_, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            shipment.CompanyID,
		TransactionDate:      todayDate(),
		PostingDate:          todayDate(),
		EntryType:            "AUTO",
		SourceModule:         "DELIVERY",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &docID,
		SourceDocumentNumber: &docNumber,
		EventType:            "FREIGHT_ALLOCATE",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Alokasi ongkos kirim surat jalan %s", shipment.ShipmentNumber),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return mapJournalError(err)
	}
	return nil
}
