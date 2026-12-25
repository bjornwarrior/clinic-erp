package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

func (s *Service) resolveFreightAccount(ctx context.Context, tx repository.DBTX, companyID int, mappingKey string) (int, error) {
	id, err := accountingsvc.ResolveAccount(ctx, tx, accountingdomain.MappingFilter{
		CompanyID:  companyID,
		MappingKey: mappingKey,
	})
	if err != nil {
		return 0, wrapAccountingError(err)
	}
	return id, nil
}

// remainingShipmentAccrual returns the still-unclaimed POSTED credit balance on
// the freight accrual account for one shipment, net of reversals and active
// claims of non-cancelled vendor bills. The caller must hold the shipment claim
// lock acquired through LockShipmentFreightClaims.
func (s *Service) remainingShipmentAccrual(ctx context.Context, tx repository.DBTX, companyID int, shipmentID string) (decimal.Decimal, error) {
	accountID, err := s.resolveFreightAccount(ctx, tx, companyID, "FREIGHT_ACCRUAL")
	if err != nil {
		return decimal.Zero, err
	}
	creditNet, err := s.repo.FreightAccrualCreditNet(ctx, tx, companyID, shipmentID, accountID)
	if err != nil {
		return decimal.Zero, err
	}
	claimed, err := s.repo.ClaimedFreightAccrual(ctx, tx, shipmentID)
	if err != nil {
		return decimal.Zero, err
	}
	remaining := creditNet.Sub(claimed).Round(4)
	if remaining.LessThan(decimal.Zero) {
		remaining = decimal.Zero
	}
	return remaining, nil
}

// accrualByOutletForShipment distributes a shipment's remaining 2110 accrual
// across the originating allocation outlets. The amounts are scaled to target
// so partial claims preserve the exact total while keeping branch balances
// clearable independently.
func (s *Service) accrualByOutletForShipment(ctx context.Context, tx repository.DBTX, companyID int, shipmentID string,
	fallbackOutletID int, target decimal.Decimal) (map[int]decimal.Decimal, error) {
	out := map[int]decimal.Decimal{}
	target = target.Round(4)
	if !target.GreaterThan(decimal.Zero) {
		return out, nil
	}
	accountID, err := s.resolveFreightAccount(ctx, tx, companyID, "FREIGHT_ACCRUAL")
	if err != nil {
		return nil, err
	}
	raw, err := s.repo.FreightAccrualCreditByOutlet(ctx, tx, companyID, shipmentID, accountID)
	if err != nil {
		return nil, err
	}
	weights := make(map[int]decimal.Decimal)
	totalWeight := decimal.Zero
	for outletID, value := range raw {
		if value.GreaterThan(decimal.Zero) {
			weights[outletID] = value
			totalWeight = totalWeight.Add(value)
		}
	}
	if totalWeight.LessThanOrEqual(decimal.Zero) {
		out[fallbackOutletID] = target
		return out, nil
	}
	outlets := make([]int, 0, len(weights))
	for outletID := range weights {
		outlets = append(outlets, outletID)
	}
	sort.Ints(outlets)
	running := decimal.Zero
	for idx, outletID := range outlets {
		if idx == len(outlets)-1 {
			out[outletID] = target.Sub(running).Round(4)
			break
		}
		share := target.Mul(weights[outletID]).Div(totalWeight).Round(4)
		out[outletID] = share
		running = running.Add(share)
	}
	return out, nil
}

func normalizeShipmentIDs(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" {
			continue
		}
		parsed, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("%w: identitas pengiriman tidak valid", ErrInvalidInput)
		}
		normalized := parsed.String()
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: minimal satu surat jalan wajib dipilih untuk faktur ekspedisi", ErrInvalidInput)
	}
	return out, nil
}

func allocateFreightBilled(subtotal decimal.Decimal, accrued, weights []decimal.Decimal) []decimal.Decimal {
	allocated := make([]decimal.Decimal, len(accrued))
	if len(accrued) == 0 {
		return allocated
	}
	use := make([]decimal.Decimal, len(accrued))
	total := decimal.Zero
	for i := range accrued {
		if accrued[i].GreaterThan(decimal.Zero) {
			use[i] = accrued[i]
			total = total.Add(use[i])
		}
	}
	if !total.GreaterThan(decimal.Zero) {
		for i := range weights {
			if weights[i].GreaterThan(decimal.Zero) {
				use[i] = weights[i]
				total = total.Add(use[i])
			}
		}
	}
	if !total.GreaterThan(decimal.Zero) {
		even := subtotal.Div(decimal.NewFromInt(int64(len(accrued))))
		assigned := decimal.Zero
		for i := range accrued {
			if i == len(accrued)-1 {
				allocated[i] = subtotal.Sub(assigned).Round(4)
			} else {
				allocated[i] = even.Round(4)
				assigned = assigned.Add(allocated[i])
			}
		}
		return allocated
	}
	assigned := decimal.Zero
	for i := range accrued {
		if i == len(accrued)-1 {
			allocated[i] = subtotal.Sub(assigned).Round(4)
			continue
		}
		allocated[i] = subtotal.Mul(use[i]).Div(total).Round(4)
		assigned = assigned.Add(allocated[i])
	}
	return allocated
}

func freightShipmentNumberList(lines []freightBillLine) string {
	numbers := make([]string, 0, len(lines))
	for _, line := range lines {
		numbers = append(numbers, line.shipment.ShipmentNumber)
	}
	return strings.Join(numbers, ", ")
}

type freightBillLine struct {
	shipment *domain.FreightShipmentContext
	accrued  decimal.Decimal
}

func (s *Service) createFreightVendorBill(ctx context.Context, input domain.VendorBillInput, actorID, billDate string) (string, error) {
	if input.VendorID <= 0 {
		return "", fmt.Errorf("%w: pemasok ekspedisi wajib dipilih", ErrInvalidInput)
	}
	if !input.SubtotalAmount.GreaterThan(decimal.Zero) {
		return "", fmt.Errorf("%w: nilai faktur ekspedisi harus lebih dari nol", ErrInvalidInput)
	}
	shipmentIDs, err := normalizeShipmentIDs(input.ShipmentIDs)
	if err != nil {
		return "", err
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lines := make([]freightBillLine, 0, len(shipmentIDs))
	accruedWeights := make([]decimal.Decimal, 0, len(shipmentIDs))
	buyerWeights := make([]decimal.Decimal, 0, len(shipmentIDs))
	totalAccrued := decimal.Zero
	totalBuyer := decimal.Zero
	accrualByOutlet := map[int]decimal.Decimal{}
	companyID := input.BuyerCompanyID
	for _, shipmentID := range shipmentIDs {
		if err := s.repo.LockShipmentFreightClaims(ctx, tx, shipmentID); err != nil {
			return "", err
		}
		shp, err := s.repo.FreightShipmentContext(ctx, tx, shipmentID)
		if err != nil {
			return "", err
		}
		if strings.EqualFold(strings.TrimSpace(shp.CourierType), "INTERNAL") {
			return "", fmt.Errorf("%w: armada internal tidak dapat dibuatkan faktur ekspedisi", ErrInvalidState)
		}
		if strings.EqualFold(strings.TrimSpace(shp.Status), "CANCELLED") {
			return "", fmt.Errorf("%w: pengiriman %s yang dibatalkan tidak dapat ditagihkan", ErrInvalidState, shp.ShipmentNumber)
		}
		if shp.ActiveBillID != nil && strings.TrimSpace(*shp.ActiveBillID) != "" {
			billLabel := ""
			if shp.ActiveBillNumber != nil {
				billLabel = *shp.ActiveBillNumber
			}
			if shp.ActiveBillType != nil && strings.EqualFold(strings.TrimSpace(*shp.ActiveBillType), "GOODS") {
				return "", fmt.Errorf("%w: akrual ongkos kirim pengiriman %s sudah diklaim faktur barang %s",
					ErrInvalidState, shp.ShipmentNumber, billLabel)
			}
			return "", fmt.Errorf("%w: pengiriman %s sudah ditagihkan pada faktur %s",
				ErrInvalidState, shp.ShipmentNumber, billLabel)
		}
		if companyID == 0 {
			companyID = shp.CompanyID
		} else if companyID != shp.CompanyID {
			return "", fmt.Errorf("%w: PT pembayar faktur harus sama untuk seluruh pengiriman", ErrInvalidInput)
		}
		remaining, err := s.remainingShipmentAccrual(ctx, tx, shp.CompanyID, shipmentID)
		if err != nil {
			return "", err
		}
		shipmentAccrualByOutlet, err := s.accrualByOutletForShipment(ctx, tx, shp.CompanyID, shipmentID, shp.OutletID, remaining)
		if err != nil {
			return "", err
		}
		for outletKey, amount := range shipmentAccrualByOutlet {
			accrualByOutlet[outletKey] = accrualByOutlet[outletKey].Add(amount)
		}
		totalAccrued = totalAccrued.Add(remaining)
		totalBuyer = totalBuyer.Add(shp.BuyerFreight)
		lines = append(lines, freightBillLine{shipment: shp, accrued: remaining})
		accruedWeights = append(accruedWeights, remaining)
		buyerWeights = append(buyerWeights, shp.BuyerFreight)
	}
	input.BuyerCompanyID = companyID
	input.BillType = "FREIGHT"
	input.PurchaseOrderID = ""
	input.ShippingFeeAmount = decimal.Zero
	input.BillDate = billDate
	input.TotalAmount = round4(input.SubtotalAmount.Add(input.TaxAmount))
	totalAccrued = round4(totalAccrued)

	exists, err := s.repo.VendorInvoiceExists(ctx, tx, input.VendorID, input.VendorInvoiceNumber)
	if err != nil {
		return "", err
	}
	if exists {
		return "", fmt.Errorf("%w: nomor faktur pemasok tersebut sudah pernah dicatat", ErrDuplicate)
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.vendor_bills", "vendor_bill_number", "BILL")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateVendorBill(ctx, tx, input, number, actorID, input.TotalAmount)
	if err != nil {
		return "", err
	}
	allocated := allocateFreightBilled(input.SubtotalAmount, accruedWeights, buyerWeights)
	for i, line := range lines {
		if err := s.repo.InsertVendorBillShipment(ctx, tx, id, line.shipment.ShipmentID, line.accrued, allocated[i]); err != nil {
			return "", err
		}
	}
	if err := s.repo.LinkFreightCostsToBill(ctx, tx, id, shipmentIDs); err != nil {
		return "", err
	}
	outletID := lines[0].shipment.OutletID
	if err := s.postFreightVendorBillJournal(ctx, tx, id, number, input.BuyerCompanyID, outletID, input.VendorID,
		input.BillDate, input.SubtotalAmount, input.TaxAmount, input.TotalAmount, accrualByOutlet, actorID); err != nil {
		return "", err
	}
	vendorName, err := s.repo.VendorNameByID(ctx, tx, input.VendorID)
	if err != nil {
		return "", err
	}
	newValues := auditIdentity(map[string]any{
		"status":               "UNPAID",
		"bill_type":            "FREIGHT",
		"match_status":         "FREIGHT",
		"vendor_name":          vendorName,
		"shipment_numbers":     freightShipmentNumberList(lines),
		"shipment_count":       len(lines),
		"total_accrued_amount": totalAccrued,
		"variance_amount":      round4(input.SubtotalAmount.Sub(totalAccrued)),
		"subtotal_amount":      input.SubtotalAmount,
		"tax_amount":           input.TaxAmount,
		"shipping_fee_amount":  decimal.Zero,
		"total_amount":         input.TotalAmount,
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", id, "CREATED", actorID, &outletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit faktur ekspedisi: %w", err)
	}
	return id, nil
}

// CancelVendorBill reverses the bill posting journal inside one transaction and
// releases its shipment claims so the 2110 freight accrual reopens for billing.
func (s *Service) CancelVendorBill(ctx context.Context, id string, input domain.CancelVendorBillInput, actorID string) error {
	id = strings.TrimSpace(id)
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("%w: identitas faktur pemasok tidak valid", ErrInvalidInput)
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		reason = strings.TrimSpace(input.VoidReason)
	}
	if reason == "" {
		return fmt.Errorf("%w: alasan pembatalan faktur wajib diisi", ErrInvalidInput)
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
	if bill.PaymentStatus == "CANCELLED" {
		return fmt.Errorf("%w: faktur pemasok sudah dibatalkan", ErrInvalidState)
	}
	if bill.PaidAmount.GreaterThan(decimal.Zero) || bill.CreditedAmount.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: faktur yang sudah memiliki pembayaran atau kredit tidak dapat dibatalkan", ErrInvalidState)
	}
	entry, err := accountingsvc.FindEntryBySource(ctx, tx, bill.BuyerCompanyID, "PURCHASING",
		"VENDOR_BILL", bill.ID, "VENDOR_BILL_POST")
	if err != nil {
		if errors.Is(err, accountingsvc.ErrNotFound) {
			return fmt.Errorf("%w: jurnal faktur pemasok tidak ditemukan", ErrInvalidState)
		}
		return wrapAccountingError(err)
	}
	if _, err := accountingsvc.ReverseJournal(ctx, tx, accountingdomain.ReverseJournalInput{
		OriginalEntryID: entry.ID,
		ReversalDate:    time.Now().Format("2006-01-02"),
		Reason:          reason,
		ActorUserID:     actorID,
	}); err != nil {
		return wrapAccountingError(err)
	}
	if err := s.repo.ReleaseVendorBillShipments(ctx, tx, bill.ID); err != nil {
		return err
	}
	if err := s.repo.UnlinkFreightCostsFromBill(ctx, tx, bill.ID); err != nil {
		return err
	}
	if err := s.repo.CancelVendorBill(ctx, tx, bill.ID); err != nil {
		return err
	}
	oldValues := auditIdentity(map[string]any{
		"status":           bill.PaymentStatus,
		"payment_status":   bill.PaymentStatus,
		"remaining_amount": bill.RemainingAmount,
	}, bill.VendorBillNumber, "", "", "")
	newValues := auditIdentity(map[string]any{
		"status":           "CANCELLED",
		"payment_status":   "CANCELLED",
		"bill_type":        bill.BillType,
		"vendor_name":      bill.VendorName,
		"cancel_reason":    reason,
		"remaining_amount": decimal.Zero,
	}, bill.VendorBillNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", bill.ID, "CANCELLED", actorID,
		&bill.DestinationOutletID, &reason, oldValues, newValues); err != nil {
		return err
	}
	docType := "VENDOR_BILL_GOODS"
	if strings.EqualFold(strings.TrimSpace(bill.BillType), "FREIGHT") {
		docType = "VENDOR_BILL_FREIGHT"
	}
	if err := s.revokeSnapshot(ctx, tx, docType, bill.ID, reason, actorID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit pembatalan faktur pemasok: %w", err)
	}
	return nil
}
