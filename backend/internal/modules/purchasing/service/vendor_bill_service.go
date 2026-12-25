package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

func (s *Service) ListVendorBills(ctx context.Context, f domain.VendorBillFilter, outletScope *int) (*PageResult[domain.VendorBillRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListVendorBills(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.VendorBillRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetVendorBill(ctx context.Context, id string) (*domain.VendorBillRow, error) {
	return s.repo.GetVendorBill(ctx, s.repo.DB(), id)
}

func (s *Service) BillingOptions(ctx context.Context, outletScope *int, search string, limit int) ([]domain.BillingOrderOption, error) {
	orders, err := s.repo.ListBillingOrders(ctx, outletScope, search, limit)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		ordered, accepted, received, tax, err := s.repo.BillableReceivedValue(ctx, s.repo.DB(), orders[i].PurchaseOrderID)
		if err != nil {
			return nil, err
		}
		orders[i].QuantityOrdered = ordered
		orders[i].QuantityAccepted = accepted
		orders[i].ReceivedValue = received
		orders[i].ExpectedTax = tax
	}
	return orders, nil
}

// evaluateThreeWayMatch compares the vendor bill header against the ordered
// quantity and the accepted quantity/value of every posted GRN.
func evaluateThreeWayMatch(subtotal, tax decimal.Decimal, match *domain.PurchaseOrderMatchContext) domain.ThreeWayMatchEvaluation {
	zero := decimal.Zero
	totalOrdered, totalAccepted := zero, zero
	receivedValue, expectedTax := zero, zero
	for _, line := range match.Lines {
		totalOrdered = totalOrdered.Add(line.QuantityOrdered)
		totalAccepted = totalAccepted.Add(line.QuantityAccepted)

		netOrdered := line.QuantityOrdered.Mul(line.UnitPrice).Sub(line.DiscountAmount).Round(4)
		ratio := zero
		if line.QuantityOrdered.GreaterThan(zero) {
			ratio = line.QuantityAccepted.Div(line.QuantityOrdered)
		}
		lineReceived := netOrdered.Mul(ratio).Round(4)
		receivedValue = receivedValue.Add(lineReceived)
		expectedTax = expectedTax.Add(lineReceived.Mul(line.TaxRate).Div(decimal.NewFromInt(100)).Round(4))
	}

	priceVariance := subtotal.Sub(receivedValue).Round(4)
	quantityVariance := totalOrdered.Sub(totalAccepted).Round(4)
	taxVariance := tax.Sub(expectedTax).Round(4)

	isQuantity := quantityVariance.IsZero()
	isPrice := priceVariance.IsZero()
	isTax := taxVariance.IsZero()
	status := "DISCREPANCY"
	if isQuantity && isPrice && isTax {
		status = "MATCHED"
	}
	return domain.ThreeWayMatchEvaluation{
		GoodsReceiptID:      match.LatestReceiptID,
		IsQuantityMatched:   isQuantity,
		IsPriceMatched:      isPrice,
		IsTaxMatched:        isTax,
		MatchStatus:         status,
		PriceVarianceAmount: priceVariance,
		QuantityVariance:    quantityVariance,
	}
}

func (s *Service) CreateVendorBill(ctx context.Context, input domain.VendorBillInput, actorID string) (string, error) {
	input.VendorInvoiceNumber = strings.TrimSpace(input.VendorInvoiceNumber)
	input.BillType = strings.ToUpper(strings.TrimSpace(input.BillType))
	if input.BillType == "" {
		input.BillType = "GOODS"
	}
	if input.BillType != "GOODS" && input.BillType != "FREIGHT" {
		return "", fmt.Errorf("%w: jenis faktur harus GOODS atau FREIGHT", ErrInvalidInput)
	}
	input.PurchaseOrderID = strings.TrimSpace(input.PurchaseOrderID)
	if input.VendorInvoiceNumber == "" {
		return "", fmt.Errorf("%w: nomor faktur asli pemasok wajib diisi", ErrInvalidInput)
	}
	if input.BillType == "GOODS" && input.PurchaseOrderID == "" {
		return "", fmt.Errorf("%w: pesanan pembelian wajib dipilih", ErrInvalidInput)
	}
	if !nonNegative(input.SubtotalAmount) || !nonNegative(input.TaxAmount) || !nonNegative(input.ShippingFeeAmount) {
		return "", fmt.Errorf("%w: nilai faktur, pajak, dan ongkos kirim tidak boleh negatif", ErrInvalidInput)
	}
	input.SubtotalAmount = round4(input.SubtotalAmount)
	input.TaxAmount = round4(input.TaxAmount)
	input.ShippingFeeAmount = round4(input.ShippingFeeAmount)
	if input.BillType == "FREIGHT" {
		input.ShippingFeeAmount = decimal.Zero
	}

	input.BillDate = strings.TrimSpace(input.BillDate)
	if input.BillDate == "" {
		input.BillDate = time.Now().Format("2006-01-02")
	}
	input.DueDate = strings.TrimSpace(input.DueDate)
	if input.DueDate == "" {
		billDate, err := time.Parse("2006-01-02", input.BillDate)
		if err != nil {
			return "", fmt.Errorf("%w: tanggal faktur tidak valid", ErrInvalidInput)
		}
		input.DueDate = billDate.AddDate(0, 0, 30).Format("2006-01-02")
	}
	billDate, err := time.Parse("2006-01-02", input.BillDate)
	if err != nil {
		return "", fmt.Errorf("%w: tanggal faktur tidak valid", ErrInvalidInput)
	}
	dueDate, err := time.Parse("2006-01-02", input.DueDate)
	if err != nil {
		return "", fmt.Errorf("%w: tanggal jatuh tempo tidak valid", ErrInvalidInput)
	}
	if dueDate.Before(billDate) {
		return "", fmt.Errorf("%w: jatuh tempo tidak boleh lebih awal dari tanggal faktur", ErrInvalidInput)
	}
	if input.BillType == "FREIGHT" {
		return s.createFreightVendorBill(ctx, input, actorID, input.BillDate)
	}
	input.TotalAmount = round4(input.SubtotalAmount.Add(input.TaxAmount).Add(input.ShippingFeeAmount))

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	match, err := s.repo.LoadPurchaseOrderMatchContext(ctx, tx, input.PurchaseOrderID)
	if err != nil {
		return "", err
	}
	if input.VendorID == 0 {
		input.VendorID = match.VendorID
	} else if input.VendorID != match.VendorID {
		return "", fmt.Errorf("%w: pemasok faktur tidak sesuai dengan pesanan pembelian", ErrInvalidInput)
	}
	if input.BuyerCompanyID == 0 {
		input.BuyerCompanyID = match.BuyerCompanyID
	} else if input.BuyerCompanyID != match.BuyerCompanyID {
		return "", fmt.Errorf("%w: PT pembayar faktur tidak sesuai dengan pesanan pembelian", ErrInvalidInput)
	}
	exists, err := s.repo.VendorInvoiceExists(ctx, tx, input.VendorID, input.VendorInvoiceNumber)
	if err != nil {
		return "", err
	}
	if exists {
		return "", fmt.Errorf("%w: nomor faktur pemasok tersebut sudah pernah dicatat", ErrDuplicate)
	}

	// Consume the remaining freight accrual (2110) of the linked shipment
	// before posting the journal so the goods bill journal can split between
	// the accrual and the 5400 freight expense/variance account.
	freightAccrual := decimal.Zero
	freightAccrualByOutlet := map[int]decimal.Decimal{}
	shipmentID := ""
	if input.ShippingFeeAmount.GreaterThan(decimal.Zero) {
		shipmentID, err = s.repo.ResolvePurchaseOrderShipmentID(ctx, tx, input.PurchaseOrderID)
		if err != nil {
			return "", err
		}
		if shipmentID != "" {
			if err := s.repo.LockShipmentFreightClaims(ctx, tx, shipmentID); err != nil {
				return "", err
			}
			hasClaim, err := s.repo.ActiveShipmentClaimExists(ctx, tx, shipmentID)
			if err != nil {
				return "", err
			}
			if !hasClaim {
				remaining, err := s.remainingShipmentAccrual(ctx, tx, input.BuyerCompanyID, shipmentID)
				if err != nil {
					return "", err
				}
				freightAccrual = remaining
				byOutlet, err := s.accrualByOutletForShipment(ctx, tx, input.BuyerCompanyID, shipmentID, match.DestinationOutletID, remaining)
				if err != nil {
					return "", err
				}
				freightAccrualByOutlet = byOutlet
			}
		}
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.vendor_bills", "vendor_bill_number", "BILL")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateVendorBill(ctx, tx, input, number, actorID, input.TotalAmount)
	if err != nil {
		return "", err
	}
	if freightAccrual.GreaterThan(decimal.Zero) && shipmentID != "" {
		if err := s.repo.InsertVendorBillShipment(ctx, tx, id, shipmentID, freightAccrual, input.ShippingFeeAmount); err != nil {
			return "", err
		}
	}
	if rule, ruleErr := s.repo.PurchaseOrderEarlyPaymentRule(ctx, tx, input.PurchaseOrderID); ruleErr == nil && rule != nil {
		deadline := billDate.AddDate(0, 0, rule.DiscountPaymentTermDays).Format("2006-01-02")
		if err := s.repo.ApplyVendorBillEarlyPayment(ctx, tx, id, rule.NormalPaymentTermDays,
			rule.DiscountPaymentTermDays, rule.DiscountPercentage, deadline); err != nil {
			return "", err
		}
	} else if ruleErr != nil && !errors.Is(ruleErr, repository.ErrNotFound) {
		return "", ruleErr
	}
	evaluation := evaluateThreeWayMatch(input.SubtotalAmount, input.TaxAmount, match)
	if err := s.repo.UpsertThreeWayMatch(ctx, tx, id, input.PurchaseOrderID, evaluation); err != nil {
		return "", err
	}
	if err := s.postVendorBillJournal(ctx, tx, id, number, input.BuyerCompanyID, match.DestinationOutletID, input.VendorID,
		input.BillDate, input.SubtotalAmount, input.ShippingFeeAmount, input.TaxAmount, input.TotalAmount, freightAccrualByOutlet, actorID); err != nil {
		return "", err
	}

	newValues := auditIdentity(map[string]any{
		"status":                "UNPAID",
		"bill_type":             "GOODS",
		"match_status":          evaluation.MatchStatus,
		"vendor_name":           match.VendorName,
		"purchase_order_number": match.OrderNumber,
		"subtotal_amount":       input.SubtotalAmount,
		"tax_amount":            input.TaxAmount,
		"shipping_fee_amount":   input.ShippingFeeAmount,
		"total_amount":          input.TotalAmount,
		"price_variance_amount": evaluation.PriceVarianceAmount,
		"quantity_variance":     evaluation.QuantityVariance,
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", id, "CREATED", actorID, &match.DestinationOutletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit faktur pemasok: %w", err)
	}
	return id, nil
}

func (s *Service) RematchVendorBill(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	bill, err := s.repo.LockVendorBill(ctx, tx, id)
	if err != nil {
		return err
	}
	if bill.BillType == "FREIGHT" {
		return fmt.Errorf("%w: faktur ekspedisi tidak melalui pencocokan tiga arah", ErrInvalidState)
	}
	if bill.PaymentStatus == "CANCELLED" || bill.PaymentStatus == "PAID" {
		return fmt.Errorf("%w: faktur yang dibatalkan atau sudah lunas tidak dapat dicocokkan ulang", ErrInvalidState)
	}
	if bill.MatchStatus == "FORCE_APPROVED" {
		return fmt.Errorf("%w: faktur yang sudah disetujui paksa tidak dapat dicocokkan ulang", ErrInvalidState)
	}
	match, err := s.repo.LoadPurchaseOrderMatchContext(ctx, tx, bill.PurchaseOrderID)
	if err != nil {
		return err
	}
	evaluation := evaluateThreeWayMatch(bill.SubtotalAmount, bill.TaxAmount, match)
	if err := s.repo.UpsertThreeWayMatch(ctx, tx, bill.ID, bill.PurchaseOrderID, evaluation); err != nil {
		return err
	}
	oldValues := map[string]any{"match_status": bill.MatchStatus}
	newValues := auditIdentity(map[string]any{
		"match_status":          evaluation.MatchStatus,
		"vendor_name":           bill.VendorName,
		"purchase_order_number": bill.PurchaseOrderNumber,
		"price_variance_amount": evaluation.PriceVarianceAmount,
		"quantity_variance":     evaluation.QuantityVariance,
	}, bill.VendorBillNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", bill.ID, "REMATCHED", actorID, &bill.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ForceApproveVendorBill(ctx context.Context, id, actorID string, input domain.ForceApproveInput) error {
	notes, err := validateReason(&input.DiscrepancyNotes, "catatan selisih")
	if err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	bill, err := s.repo.LockVendorBill(ctx, tx, id)
	if err != nil {
		return err
	}
	if bill.BillType == "FREIGHT" {
		return fmt.Errorf("%w: faktur ekspedisi tidak melalui persetujuan paksa", ErrInvalidState)
	}
	if bill.PaymentStatus == "CANCELLED" || bill.PaymentStatus == "PAID" {
		return fmt.Errorf("%w: faktur yang dibatalkan atau sudah lunas tidak dapat disetujui", ErrInvalidState)
	}
	if bill.MatchStatus != "DISCREPANCY" {
		return fmt.Errorf("%w: hanya faktur berstatus Selisih yang dapat disetujui paksa", ErrInvalidState)
	}
	if err := s.repo.ForceApproveMatch(ctx, tx, bill.ID, notes, actorID); err != nil {
		return err
	}
	oldValues := map[string]any{"match_status": bill.MatchStatus}
	newValues := auditIdentity(map[string]any{
		"match_status":          "FORCE_APPROVED",
		"vendor_name":           bill.VendorName,
		"purchase_order_number": bill.PurchaseOrderNumber,
		"discrepancy_notes":     notes,
	}, bill.VendorBillNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", bill.ID, "FORCE_APPROVED", actorID, &bill.DestinationOutletID, &notes, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
