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

// postVendorBillJournal records VENDOR_BILL_POST for a GOODS bill: GR/IR
// clearing is debited for the goods subtotal, freight uses the 2110 accrual
// first and books any difference to 5400, VAT input is debited, and AP vendor
// is credited for the grand total.
func (s *Service) postVendorBillJournal(ctx context.Context, tx repository.DBTX, billID, number string,
	companyID, outletID, vendorID int, billDate string, subtotal, shippingFee, tax, total decimal.Decimal,
	freightAccrualByOutlet map[int]decimal.Decimal, actorID string) error {
	total = total.Round(4)
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	subtotal = subtotal.Round(4)
	shippingFee = shippingFee.Round(4)
	tax = tax.Round(4)
	freightAccrual := decimal.Zero
	outletKeys := make([]int, 0, len(freightAccrualByOutlet))
	for key, value := range freightAccrualByOutlet {
		value = value.Round(4)
		if value.GreaterThan(decimal.Zero) {
			freightAccrualByOutlet[key] = value
			outletKeys = append(outletKeys, key)
			freightAccrual = freightAccrual.Add(value)
		}
	}
	sort.Ints(outletKeys)
	lines := make([]accountingdomain.JournalLineInput, 0, 6)
	if subtotal.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "GRIR_CLEARING",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "GRIR_CLEARING",
			},
			OutletID:    &outletID,
			DebitAmount: subtotal,
			VendorID:    &vendorID,
		})
	}
	if shippingFee.GreaterThan(decimal.Zero) || freightAccrual.GreaterThan(decimal.Zero) {
		for _, accrualOutletID := range outletKeys {
			accrualOutlet := accrualOutletID
			lines = append(lines, accountingdomain.JournalLineInput{
				MappingKey: "FREIGHT_ACCRUAL",
				Mapping: &accountingdomain.MappingFilter{
					CompanyID:  companyID,
					MappingKey: "FREIGHT_ACCRUAL",
				},
				OutletID:    &accrualOutlet,
				DebitAmount: freightAccrualByOutlet[accrualOutletID],
				VendorID:    &vendorID,
			})
		}
		diff := shippingFee.Sub(freightAccrual).Round(4)
		if diff.GreaterThan(decimal.Zero) {
			lines = append(lines, accountingdomain.JournalLineInput{
				MappingKey: "FREIGHT_EXPENSE",
				Mapping: &accountingdomain.MappingFilter{
					CompanyID:  companyID,
					MappingKey: "FREIGHT_EXPENSE",
				},
				OutletID:    &outletID,
				DebitAmount: diff,
				VendorID:    &vendorID,
			})
		} else if diff.LessThan(decimal.Zero) {
			lines = append(lines, accountingdomain.JournalLineInput{
				MappingKey: "FREIGHT_EXPENSE",
				Mapping: &accountingdomain.MappingFilter{
					CompanyID:  companyID,
					MappingKey: "FREIGHT_EXPENSE",
				},
				OutletID:     &outletID,
				CreditAmount: diff.Abs(),
				VendorID:     &vendorID,
			})
		}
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
	return s.postVendorBillEntry(ctx, tx, billID, number, companyID, billDate, actorID, lines, "Pencatatan faktur pemasok "+number)
}

// postFreightVendorBillJournal records VENDOR_BILL_POST for a standalone
// FREIGHT bill: the accrued freight on 2110 is cleared, any variance between
// the expedition invoice and the accrual goes to 5400, VAT input is debited and
// AP vendor is credited for the total invoice amount.
func (s *Service) postFreightVendorBillJournal(ctx context.Context, tx repository.DBTX, billID, number string,
	companyID, outletID, vendorID int, billDate string, subtotal, tax, total decimal.Decimal,
	totalAccruedByOutlet map[int]decimal.Decimal, actorID string) error {
	total = total.Round(4)
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	subtotal = subtotal.Round(4)
	tax = tax.Round(4)
	totalAccrued := decimal.Zero
	outletKeys := make([]int, 0, len(totalAccruedByOutlet))
	for key, value := range totalAccruedByOutlet {
		value = value.Round(4)
		if value.GreaterThan(decimal.Zero) {
			totalAccruedByOutlet[key] = value
			outletKeys = append(outletKeys, key)
			totalAccrued = totalAccrued.Add(value)
		}
	}
	sort.Ints(outletKeys)
	lines := make([]accountingdomain.JournalLineInput, 0, len(outletKeys)+4)
	for _, accrualOutletID := range outletKeys {
		accrualOutlet := accrualOutletID
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "FREIGHT_ACCRUAL",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "FREIGHT_ACCRUAL",
			},
			OutletID:    &accrualOutlet,
			DebitAmount: totalAccruedByOutlet[accrualOutletID],
			VendorID:    &vendorID,
		})
	}
	variance := subtotal.Sub(totalAccrued).Round(4)
	if variance.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "FREIGHT_EXPENSE",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "FREIGHT_EXPENSE",
			},
			OutletID:    &outletID,
			DebitAmount: variance,
			VendorID:    &vendorID,
		})
	} else if variance.LessThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "FREIGHT_EXPENSE",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  companyID,
				MappingKey: "FREIGHT_EXPENSE",
			},
			OutletID:     &outletID,
			CreditAmount: variance.Abs(),
			VendorID:     &vendorID,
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
	return s.postVendorBillEntry(ctx, tx, billID, number, companyID, billDate, actorID, lines, "Pencatatan faktur ekspedisi "+number)
}

func (s *Service) postVendorBillEntry(ctx context.Context, tx repository.DBTX, billID, number string,
	companyID int, billDate, actorID string, lines []accountingdomain.JournalLineInput, description string) error {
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
		Description:          description,
		ActorUserID:          actorID,
		Lines:                lines,
	})
	if err != nil {
		return wrapAccountingError(err)
	}
	return nil
}

type debitNoteJournalLine struct {
	ItemType string
	Amount   decimal.Decimal
	Rejected bool
}

type debitNoteJournalData struct {
	ID               string
	Number           string
	CompanyID        int
	OutletID         int
	VendorID         int
	VendorBillID     *string
	GoodsReceiptID   *string
	TaxAmount        decimal.Decimal
	Lines            []debitNoteJournalLine
	FallbackSubtotal decimal.Decimal
	TransactionDate  string
}

// grirNetDebit returns the outstanding debit balance of GR/IR clearing for a
// company and outlet. A full vendor bill debits GR/IR before rejected QC goods
// are credited back, so the clearing account must carry enough debit balance
// before a QC-rejected debit note may credit it.
func (s *Service) grirNetDebit(ctx context.Context, tx repository.DBTX, companyID, outletID int) (decimal.Decimal, error) {
	accountID, err := accountingsvc.ResolveAccount(ctx, tx, accountingdomain.MappingFilter{
		CompanyID:  companyID,
		MappingKey: "GRIR_CLEARING",
	})
	if err != nil {
		return decimal.Zero, err
	}
	var raw string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(l.debit_amount - l.credit_amount), 0)::text
		FROM accounting.journal_entry_lines l
		JOIN accounting.journal_entries je ON je.id = l.journal_entry_id
		WHERE je.company_id = $1
		  AND je.status = 'POSTED'
		  AND l.account_id = $2
		  AND l.outlet_id = $3`, companyID, accountID, outletID).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("cek saldo debit GR/IR: %w", err)
	}
	balance, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero, fmt.Errorf("parse saldo debit GR/IR: %w", err)
	}
	return balance, nil
}

// grirChainNetDebit returns the net GR/IR debit posted for one receipt/bill
// chain (GRN accepted value credited, full vendor bill debited, prior debit
// notes credited). It makes the full-bill check independent from unrelated
// clearing balances of the same company/outlet.
func (s *Service) grirChainNetDebit(ctx context.Context, tx repository.DBTX, companyID, outletID int,
	billID, receiptID string) (decimal.Decimal, error) {
	accountID, err := accountingsvc.ResolveAccount(ctx, tx, accountingdomain.MappingFilter{
		CompanyID:  companyID,
		MappingKey: "GRIR_CLEARING",
	})
	if err != nil {
		return decimal.Zero, err
	}
	var raw string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(l.debit_amount - l.credit_amount), 0)::text
		FROM accounting.journal_entry_lines l
		JOIN accounting.journal_entries je ON je.id = l.journal_entry_id
		WHERE je.company_id = $1
		  AND je.status = 'POSTED'
		  AND l.account_id = $2
		  AND l.outlet_id = $3
		  AND (
		    (je.source_document_type = 'VENDOR_BILL' AND je.source_document_id = $4::uuid
		      AND je.event_type = 'VENDOR_BILL_POST')
		    OR (je.source_document_type = 'GOODS_RECEIPT' AND je.source_document_id = $5::uuid
		      AND je.event_type = 'GRN_POST')
		    OR (je.source_document_type = 'DEBIT_NOTE' AND je.event_type = 'DEBIT_NOTE_ISSUE'
		      AND je.source_document_id IN (
		        SELECT id FROM purchasing.debit_notes WHERE goods_receipt_id = $5::uuid))
		  )`, companyID, accountID, outletID, billID, receiptID).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("cek rantai saldo debit GR/IR: %w", err)
	}
	balance, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero, fmt.Errorf("parse rantai saldo debit GR/IR: %w", err)
	}
	return balance, nil
}

// postDebitNoteJournal records DEBIT_NOTE_ISSUE per line type:
//   - active stock returns debit AP vendor (or GR/IR when no bill is linked)
//     and credit inventory/fixed asset per item type;
//   - QC-rejected lines (never entered stock) debit AP vendor and credit
//     GR/IR clearing instead of inventory;
//   - VAT input is credited on the credit side for both line types.
func (s *Service) postDebitNoteJournal(ctx context.Context, tx repository.DBTX, data debitNoteJournalData, actorID string) error {
	stockAmounts := make(map[string]decimal.Decimal, len(data.Lines))
	stockSubtotal := decimal.Zero
	rejectedSubtotal := decimal.Zero
	for _, line := range data.Lines {
		amount := line.Amount.Round(4)
		if !amount.GreaterThan(decimal.Zero) {
			continue
		}
		if line.Rejected {
			rejectedSubtotal = rejectedSubtotal.Add(amount)
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line.ItemType))
		stockAmounts[key] = stockAmounts[key].Add(amount)
		stockSubtotal = stockSubtotal.Add(amount)
	}
	if !stockSubtotal.GreaterThan(decimal.Zero) && !rejectedSubtotal.GreaterThan(decimal.Zero) && data.FallbackSubtotal.GreaterThan(decimal.Zero) {
		fallback := data.FallbackSubtotal.Round(4)
		stockAmounts[""] = fallback
		stockSubtotal = fallback
	}
	tax := data.TaxAmount.Round(4)
	if tax.LessThan(decimal.Zero) {
		tax = decimal.Zero
	}
	subtotal := stockSubtotal.Add(rejectedSubtotal)
	total := subtotal.Add(tax).Round(4)
	if !total.GreaterThan(decimal.Zero) {
		return nil
	}
	outletID := data.OutletID
	vendorID := data.VendorID
	hasBill := data.VendorBillID != nil && strings.TrimSpace(*data.VendorBillID) != ""
	hasReceipt := data.GoodsReceiptID != nil && strings.TrimSpace(*data.GoodsReceiptID) != ""
	if rejectedSubtotal.GreaterThan(decimal.Zero) {
		if !hasBill {
			return fmt.Errorf("%w: nota debit barang ditolak QC wajib terhubung faktur pemasok penuh", ErrInvalidInput)
		}
		if !hasReceipt {
			return fmt.Errorf("%w: nota debit barang ditolak QC wajib merujuk penerimaan barang", ErrInvalidInput)
		}
		available, err := s.grirNetDebit(ctx, tx, data.CompanyID, outletID)
		if err != nil {
			if errors.Is(err, accountingsvc.ErrMappingNotFound) {
				return wrapAccountingError(err)
			}
			return err
		}
		if available.LessThan(rejectedSubtotal) {
			return fmt.Errorf("%w: saldo debit GR/IR (2100) tidak cukup untuk mengkredit barang ditolak QC; faktur pemasok penuh belum dicatat", ErrInvalidInput)
		}
		chainAvailable, err := s.grirChainNetDebit(ctx, tx, data.CompanyID, outletID,
			strings.TrimSpace(*data.VendorBillID), strings.TrimSpace(*data.GoodsReceiptID))
		if err != nil {
			if errors.Is(err, accountingsvc.ErrMappingNotFound) {
				return wrapAccountingError(err)
			}
			return err
		}
		if chainAvailable.LessThan(rejectedSubtotal) {
			return fmt.Errorf("%w: saldo debit GR/IR (2100) rantai penerimaan-faktur tidak cukup untuk mengkredit barang ditolak QC; faktur pemasok penuh belum dicatat", ErrInvalidInput)
		}
	}
	debitKey := "GRIR_CLEARING"
	if hasBill {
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
	for _, key := range sortedAmountKeys(stockAmounts) {
		amount := stockAmounts[key].Round(4)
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
	if rejectedSubtotal.GreaterThan(decimal.Zero) {
		lines = append(lines, accountingdomain.JournalLineInput{
			MappingKey: "GRIR_CLEARING",
			Mapping: &accountingdomain.MappingFilter{
				CompanyID:  data.CompanyID,
				MappingKey: "GRIR_CLEARING",
			},
			OutletID:     &outletID,
			CreditAmount: rejectedSubtotal,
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
