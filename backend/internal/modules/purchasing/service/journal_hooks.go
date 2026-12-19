package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

type journalAmount struct {
	ItemType   string
	DeviceType string
}

func todayDate() string { return time.Now().Format("2006-01-02") }

func normalizedOptionalDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return todayDate()
	}
	return value
}

func deviceTypeValue(raw *string) string {
	if raw == nil {
		return ""
	}
	return strings.ToUpper(strings.TrimSpace(*raw))
}

func sortedAmountKeys(amounts map[string]decimal.Decimal) []string {
	keys := make([]string, 0, len(amounts))
	for key := range amounts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// postGoodsReceiptJournal records the GRN_POST entry. Inventory (or fixed
// assets for DEVICE) are debited at accepted net cost and GR/IR clearing is
// credited inside the same transaction as the goods receipt posting.
func (s *Service) postGoodsReceiptJournal(ctx context.Context, tx repository.DBTX, receipt *domain.GoodsReceiptRow,
	order *domain.PurchaseOrderRow, amounts map[journalAmount]decimal.Decimal, actorID string) error {
	if len(amounts) == 0 {
		return nil
	}
	keys := make([]journalAmount, 0, len(amounts))
	for key := range amounts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ItemType != keys[j].ItemType {
			return keys[i].ItemType < keys[j].ItemType
		}
		return keys[i].DeviceType < keys[j].DeviceType
	})
	outletID := receipt.DestinationOutletID
	vendorID := order.VendorID
	lines := make([]accountingdomain.JournalLineInput, 0, len(keys)+1)
	total := decimal.Zero
	for _, key := range keys {
		amount := amounts[key].Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		mappingKey := "INVENTORY_ASSET"
		filter := &accountingdomain.MappingFilter{
			CompanyID:  order.BuyerCompanyID,
			MappingKey: mappingKey,
			ItemType:   key.ItemType,
		}
		refType := key.ItemType
		if key.ItemType == "DEVICE" {
			mappingKey = "FIXED_ASSET_DEVICE"
			filter = &accountingdomain.MappingFilter{
				CompanyID:  order.BuyerCompanyID,
				MappingKey: mappingKey,
				DeviceType: key.DeviceType,
			}
		}
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:        mappingKey,
			Mapping:           filter,
			OutletID:          &outletID,
			DebitAmount:       amount,
			VendorID:          &vendorID,
			ReferenceItemType: &refType,
		})
		total = total.Add(amount)
	}
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	lines = append(lines, accountingdomain.JournalLineInput{
		MappingKey: "GRIR_CLEARING",
		Mapping: &accountingdomain.MappingFilter{
			CompanyID:  order.BuyerCompanyID,
			MappingKey: "GRIR_CLEARING",
		},
		OutletID:     &outletID,
		CreditAmount: total,
		VendorID:     &vendorID,
	})
	transactionDate := todayDate()
	if !receipt.ReceivedAt.IsZero() {
		transactionDate = receipt.ReceivedAt.Format("2006-01-02")
	}
	docType := "GOODS_RECEIPT"
	docNumber := receipt.GoodsReceiptNumber
	docID := receipt.ID
	_, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            order.BuyerCompanyID,
		TransactionDate:      transactionDate,
		PostingDate:          todayDate(),
		EntryType:            "AUTO",
		SourceModule:         "PURCHASING",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &docID,
		SourceDocumentNumber: &docNumber,
		EventType:            "GRN_POST",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Posting penerimaan barang %s", receipt.GoodsReceiptNumber),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return wrapAccountingError(err)
	}
	return nil
}

// postVendorBillJournal records VENDOR_BILL_POST at bill creation: GR/IR
// clearing (goods + shipping) and VAT input are debited, AP vendor credited.
func (s *Service) postVendorBillJournal(ctx context.Context, tx repository.DBTX, billID, number string,
	companyID, outletID, vendorID int, billDate string, subtotal, shippingFee, tax, total decimal.Decimal, actorID string) error {
	total = total.Round(4)
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	base := subtotal.Add(shippingFee).Round(4)
	tax = tax.Round(4)
	lines := make([]accountingdomain.JournalLineInput, 0, 3)
	if base.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "GRIR_CLEARING",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "GRIR_CLEARING",
			},
			OutletID:    &outletID,
			DebitAmount: base,
			VendorID:    &vendorID,
		})
	}
	if tax.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "VAT_INPUT",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "VAT_INPUT",
			},
			OutletID:    &outletID,
			DebitAmount: tax,
			VendorID:    &vendorID,
		})
	}
	lines = append(lines, accountingdomain.JournalLineInput{
		MappingKey: "AP_VENDOR",
		Mapping: &accountingdomain.MappingFilter{
			CompanyID:  companyID,
			MappingKey: "AP_VENDOR",
		},
		OutletID:     &outletID,
		CreditAmount: total,
		VendorID:     &vendorID,
	})
	docType := "VENDOR_BILL"
	_, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            companyID,
		TransactionDate:      normalizedOptionalDate(billDate),
		PostingDate:          todayDate(),
		EntryType:            "AUTO",
		SourceModule:         "PURCHASING",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &billID,
		SourceDocumentNumber: &number,
		EventType:            "VENDOR_BILL_POST",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Pencatatan faktur pemasok %s", number),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return wrapAccountingError(err)
	}
	return nil
}

type debitNoteJournalData struct {
	ID               string
	Number           string
	CompanyID        int
	OutletID         int
	VendorID         int
	VendorBillID     *string
	TaxAmount        decimal.Decimal
	ItemAmounts      map[string]decimal.Decimal
	FallbackSubtotal decimal.Decimal
	TransactionDate  string
}

// postDebitNoteJournal records DEBIT_NOTE_ISSUE: AP vendor (or GR/IR when no
// bill is linked) is debited, while inventory/fixed asset and VAT input are
// credited for the returned value.
func (s *Service) postDebitNoteJournal(ctx context.Context, tx repository.DBTX, data debitNoteJournalData, actorID string) error {
	amounts := make(map[string]decimal.Decimal, len(data.ItemAmounts))
	subtotal := decimal.Zero
	for key, value := range data.ItemAmounts {
		rounded := value.Round(4)
		if !rounded.GreaterThan(decimal.Zero) {
			continue
		}
		amounts[strings.ToUpper(strings.TrimSpace(key))] = rounded
		subtotal = subtotal.Add(rounded)
	}
	if !subtotal.GreaterThan(decimal.Zero) && data.FallbackSubtotal.GreaterThan(decimal.Zero) {
		fallback := data.FallbackSubtotal.Round(4)
		amounts[""] = fallback
		subtotal = fallback
	}
	tax := data.TaxAmount.Round(4)
	if tax.LessThan(decimal.Zero) {
		tax = decimal.Zero
	}
	total := subtotal.Add(tax).Round(4)
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	outletID := data.OutletID
	vendorID := data.VendorID
	debitKey := "GRIR_CLEARING"
	if data.VendorBillID != nil && strings.TrimSpace(*data.VendorBillID) != "" {
		debitKey = "AP_VENDOR"
	}
	lines := []accountingdomain.JournalLineInput{
		{
			MappingKey: debitKey,
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  data.CompanyID,
				MappingKey: debitKey,
			},
			OutletID:    &outletID,
			DebitAmount: total,
			VendorID:    &vendorID,
		},
	}
	for _, key := range sortedAmountKeys(amounts) {
		amount := amounts[key].Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		mappingKey := "INVENTORY_ASSET"
		filter := &accountingdomain.MappingFilter{
			CompanyID:  data.CompanyID,
			MappingKey: mappingKey,
			ItemType:   key,
		}
		if key == "DEVICE" {
			mappingKey = "FIXED_ASSET_DEVICE"
			filter = &accountingdomain.MappingFilter{
				CompanyID:  data.CompanyID,
				MappingKey: mappingKey,
			}
		}
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey:   mappingKey,
			Mapping:      filter,
			OutletID:     &outletID,
			CreditAmount: amount,
			VendorID:     &vendorID,
		})
	}
	if tax.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "VAT_INPUT",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  data.CompanyID,
				MappingKey: "VAT_INPUT",
			},
			OutletID:     &outletID,
			CreditAmount: tax,
			VendorID:     &vendorID,
		})
	}
	docType := "DEBIT_NOTE"
	docID := data.ID
	docNumber := data.Number
	_, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            data.CompanyID,
		TransactionDate:      normalizedOptionalDate(data.TransactionDate),
		PostingDate:          todayDate(),
		EntryType:            "AUTO",
		SourceModule:         "PURCHASING",
		SourceDocumentType:   &docType,
		SourceDocumentID:     &docID,
		SourceDocumentNumber: &docNumber,
		EventType:            "DEBIT_NOTE_ISSUE",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          fmt.Sprintf("Penerbitan nota debit %s", data.Number),
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return wrapAccountingError(err)
	}
	return nil
}
