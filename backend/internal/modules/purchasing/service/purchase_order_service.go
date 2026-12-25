package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

var purchaseOrderSortLimits = map[string]bool{}

func (s *Service) ListPurchaseOrders(ctx context.Context, f domain.PurchaseOrderFilter, outletScope *int) (*PageResult[domain.PurchaseOrderRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListPurchaseOrders(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.PurchaseOrderRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetPurchaseOrder(ctx context.Context, id string) (*domain.PurchaseOrderRow, error) {
	return s.repo.GetPurchaseOrder(ctx, s.repo.DB(), id)
}

func (s *Service) validateAndPricePurchaseOrder(ctx context.Context, exec repository.DBTX, input *domain.PurchaseOrderInput) (decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	zero := decimal.Zero
	if input.VendorID <= 0 || input.BuyerCompanyID <= 0 || input.DestinationOutletID <= 0 {
		return zero, zero, zero, zero, fmt.Errorf("%w: pemasok, PT pembeli, dan cabang tujuan wajib dipilih", ErrInvalidInput)
	}
	input.CurrencyCode = strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	if input.CurrencyCode == "" {
		input.CurrencyCode = "IDR"
	}
	if !positive(input.ExchangeRate) {
		input.ExchangeRate = decimal.NewFromInt(1)
	}
	if len(input.Items) == 0 {
		return zero, zero, zero, zero, fmt.Errorf("%w: pesanan pembelian minimal memiliki satu item", ErrInvalidInput)
	}

	prRows := make(map[string]*domain.PurchaseRequestItemRow)
	selectedRequests := make([]string, 0, len(input.PurchaseRequestIDs))
	seen := map[string]bool{}
	for _, id := range input.PurchaseRequestIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		selectedRequests = append(selectedRequests, id)
		request, err := s.repo.GetPurchaseRequest(ctx, exec, id)
		if err != nil {
			return zero, zero, zero, zero, err
		}
		if request.Status != "APPROVED" && request.Status != "PARTIALLY_ORDERED" {
			return zero, zero, zero, zero, fmt.Errorf("%w: hanya PR berstatus Disetujui atau Dipesan Sebagian yang dapat dikonversi", ErrInvalidInput)
		}
		for i := range request.Items {
			item := request.Items[i]
			prRows[item.ID] = &item
		}
	}
	input.PurchaseRequestIDs = selectedRequests
	if len(selectedRequests) == 0 {
		input.PurchaseRequestIDs = nil
	}

	rules, err := s.repo.ListApplicableDiscountRules(ctx, exec, input.VendorID)
	if err != nil {
		return zero, zero, zero, zero, err
	}
	input.AppliedDiscounts = nil
	lineDiscountBase := make([]decimal.Decimal, len(input.Items))

	reserved := map[string]decimal.Decimal{}
	subtotal, discount, tax, total := zero, zero, zero, zero
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		if err := validateItemReference(item.ItemType, item.ProductID, item.IngredientID); err != nil {
			return zero, zero, zero, zero, err
		}
		// Resolve the linked PR line before normalizing device metadata so a
		// conversion is allowed to inherit the specification captured in the PR.
		var ref *domain.PurchaseRequestItemRow
		if item.PurchaseRequestItemID != nil && strings.TrimSpace(*item.PurchaseRequestItemID) != "" {
			refID := strings.TrimSpace(*item.PurchaseRequestItemID)
			found, ok := prRows[refID]
			if !ok {
				return zero, zero, zero, zero, fmt.Errorf("%w: item PR tidak termasuk PR yang dipilih", ErrInvalidInput)
			}
			if !sameItemRef(item.ItemType, item.ProductID, item.IngredientID, found.ItemType, found.ProductID, found.IngredientID) {
				return zero, zero, zero, zero, fmt.Errorf("%w: item PO tidak sesuai dengan item PR", ErrInvalidInput)
			}
			ref = found
		}
		// Konversi perangkat tanpa tautan eksplisit (misalnya payload triase
		// permintaan barang) diselesaikan ke baris PR yang tepat. Hanya
		// dipasangkan bila tepat satu kandidat cocok; jika nol atau lebih dari
		// satu, baris dibiarkan tidak tertaut dan PO tetap dibuat.
		if item.ItemType == "DEVICE" && ref == nil && len(input.PurchaseRequestIDs) > 0 {
			if candidate := matchDeviceRequestLine(item, prRows); candidate != nil {
				item.PurchaseRequestItemID = &candidate.ID
				ref = candidate
			}
		}
		if item.ItemType == "DEVICE" && ref != nil {
			inheritDeviceMetadataFromRequest(item, ref)
		}
		if err := normalizeDeviceMetadata(item.ItemType, &item.DeviceType, &item.DeviceName, &item.DeviceBrand, &item.DeviceModel); err != nil {
			return zero, zero, zero, zero, err
		}
		if item.UnitID <= 0 || !positive(item.QuantityOrdered) {
			return zero, zero, zero, zero, fmt.Errorf("%w: satuan dan kuantitas pesanan wajib valid", ErrInvalidInput)
		}
		if item.UnitPrice.LessThan(zero) || item.DiscountAmount.LessThan(zero) {
			return zero, zero, zero, zero, fmt.Errorf("%w: harga satuan dan diskon tidak boleh negatif", ErrInvalidInput)
		}
		if item.TaxRate.LessThan(zero) || item.TaxRate.GreaterThan(decimal.NewFromInt(100)) {
			return zero, zero, zero, zero, fmt.Errorf("%w: tarif pajak harus antara 0 dan 100 persen", ErrInvalidInput)
		}
		if item.BuyerCompanyID <= 0 {
			item.BuyerCompanyID = input.BuyerCompanyID
		}
		gross := round4(item.QuantityOrdered.Mul(item.UnitPrice))
		lineDiscountBase[i] = gross

		// Rule-based line and quantity-tier discounts stack on top of any manual
		// discount the buyer typed, but never exceed the gross line value.
		for _, rule := range rules {
			if rule.DiscountCategory != "ITEM_LINE_DISCOUNT" && rule.DiscountCategory != "MINIMUM_QUANTITY_TIER" {
				continue
			}
			if !discountRuleMatchesItem(rule, item) {
				continue
			}
			if rule.DiscountCategory == "MINIMUM_QUANTITY_TIER" && rule.MinimumQuantity.GreaterThan(item.QuantityOrdered) {
				continue
			}
			ruleAmount := discountRuleAmount(rule, gross)
			if !ruleAmount.GreaterThan(zero) {
				continue
			}
			remaining := gross.Sub(item.DiscountAmount)
			if ruleAmount.GreaterThan(remaining) {
				ruleAmount = remaining
			}
			if !ruleAmount.GreaterThan(zero) {
				continue
			}
			item.DiscountAmount = item.DiscountAmount.Add(ruleAmount)
			input.AppliedDiscounts = append(input.AppliedDiscounts, domain.AppliedDiscountInput{
				PurchaseOrderItemIndex: i,
				VendorDiscountRuleID:   &rule.ID,
				DiscountCategory:       rule.DiscountCategory,
				DiscountSource:         "RULE",
				AppliedPercentage:      appliedRulePercentage(rule, gross, ruleAmount),
				AppliedAmount:          round4(ruleAmount),
			})
		}
		if item.DiscountAmount.GreaterThan(gross) {
			return zero, zero, zero, zero, fmt.Errorf("%w: diskon baris melebihi nilai bruto", ErrInvalidInput)
		}
		lineNet := round4(gross.Sub(item.DiscountAmount))
		lineTax := round4(lineNet.Mul(item.TaxRate).Div(decimal.NewFromInt(100)))
		item.SubtotalAmount = lineNet
		item.TaxAmount = lineTax

		if ref != nil {
			if item.ItemType == "DEVICE" && !deviceNameMatches(item.DeviceName, ref.DeviceName) {
				return zero, zero, zero, zero, fmt.Errorf("%w: nama perangkat PO tidak sesuai dengan item PR", ErrInvalidInput)
			}
			refID := strings.TrimSpace(*item.PurchaseRequestItemID)
			used := reserved[refID]
			if used.Add(item.QuantityOrdered).GreaterThan(ref.RemainingQuantity) {
				return zero, zero, zero, zero, fmt.Errorf("%w: kuantitas melebihi sisa PR %s", ErrInvalidInput, ref.ItemName)
			}
			reserved[refID] = used.Add(item.QuantityOrdered)
		}

		subtotal = subtotal.Add(lineNet)
		discount = discount.Add(item.DiscountAmount)
		tax = tax.Add(lineTax)
	}

	// Order-threshold discount: computed after line discounts, then propagated
	// proportionally by net value so inventory valuation (HPP) reflects it.
	var bestOrderRule *domain.VendorDiscountRuleRow
	bestOrderAmount := zero
	for idx := range rules {
		rule := &rules[idx]
		if rule.DiscountCategory != "MINIMUM_ORDER_AMOUNT" || !rule.MinimumOrderAmount.GreaterThan(zero) {
			continue
		}
		if subtotal.LessThan(rule.MinimumOrderAmount) {
			continue
		}
		candidate := discountRuleAmount(*rule, subtotal)
		if candidate.GreaterThan(bestOrderAmount) {
			bestOrderRule = rule
			bestOrderAmount = candidate
		}
	}
	if bestOrderRule != nil && bestOrderAmount.GreaterThan(zero) {
		if bestOrderAmount.GreaterThan(subtotal) {
			bestOrderAmount = subtotal
		}
		netBases := make([]decimal.Decimal, len(input.Items))
		for i := range input.Items {
			netBases[i] = input.Items[i].SubtotalAmount
		}
		allocated := zero
		for i := range input.Items {
			item := &input.Items[i]
			var share decimal.Decimal
			if i == len(input.Items)-1 {
				share = round4(bestOrderAmount.Sub(allocated))
				if share.LessThan(zero) {
					share = zero
				}
			} else if subtotal.GreaterThan(zero) {
				share = round4(bestOrderAmount.Mul(netBases[i]).Div(subtotal))
			}
			allocated = allocated.Add(share)
			item.DiscountAmount = item.DiscountAmount.Add(share)
			gross := lineDiscountBase[i]
			if item.DiscountAmount.GreaterThan(gross) {
				item.DiscountAmount = gross
			}
			item.SubtotalAmount = round4(gross.Sub(item.DiscountAmount))
			item.TaxAmount = round4(item.SubtotalAmount.Mul(item.TaxRate).Div(decimal.NewFromInt(100)))
		}
		input.OrderDiscountRuleID = &bestOrderRule.ID
		input.OrderDiscountAmount = round4(bestOrderAmount)
		if subtotal.GreaterThan(zero) {
			input.OrderDiscountPercentage = round4(bestOrderAmount.Mul(decimal.NewFromInt(100)).Div(subtotal))
		}
		input.AppliedDiscounts = append(input.AppliedDiscounts, domain.AppliedDiscountInput{
			PurchaseOrderItemIndex: -1,
			VendorDiscountRuleID:   &bestOrderRule.ID,
			DiscountCategory:       "MINIMUM_ORDER_AMOUNT",
			DiscountSource:         "RULE",
			AppliedPercentage:      appliedRulePercentage(*bestOrderRule, subtotal, bestOrderAmount),
			AppliedAmount:          round4(bestOrderAmount),
		})
		// Recompute aggregates from the adjusted lines.
		subtotal, discount, tax = zero, zero, zero
		for i := range input.Items {
			subtotal = subtotal.Add(input.Items[i].SubtotalAmount)
			discount = discount.Add(input.Items[i].DiscountAmount)
			tax = tax.Add(input.Items[i].TaxAmount)
		}
	}

	// Early-payment term is informational on the PO; the actual cash discount is
	// applied when Finance pays the vendor bill before the deadline.
	for idx := range rules {
		rule := &rules[idx]
		if rule.DiscountCategory != "EARLY_PAYMENT_TERM" {
			continue
		}
		input.EarlyPaymentRuleID = &rule.ID
		input.NormalPaymentTermDays = rule.NormalPaymentTermDays
		input.DiscountPaymentTermDays = rule.DiscountPaymentTermDays
		input.EarlyPaymentDiscountPercentage = rule.DiscountPercentage
		if input.PaymentTerms == nil || strings.TrimSpace(*input.PaymentTerms) == "" {
			label := fmt.Sprintf("%s/%d n/%d", rule.DiscountPercentage.StringFixed(2), rule.DiscountPaymentTermDays, rule.NormalPaymentTermDays)
			input.PaymentTerms = &label
		}
		break
	}
	if input.NormalPaymentTermDays <= 0 {
		input.NormalPaymentTermDays = 30
	}

	total = subtotal.Add(tax)
	return round4(subtotal), round4(discount), round4(tax), round4(total), nil
}

func discountRuleMatchesItem(rule domain.VendorDiscountRuleRow, item *domain.PurchaseOrderItemInput) bool {
	if rule.ItemType == nil || strings.TrimSpace(*rule.ItemType) == "" {
		return true
	}
	if !strings.EqualFold(strings.TrimSpace(*rule.ItemType), item.ItemType) {
		return false
	}
	if item.ItemType == "PRODUCT" {
		return rule.ProductID != nil && item.ProductID != nil && *rule.ProductID == *item.ProductID
	}
	return rule.IngredientID != nil && item.IngredientID != nil && *rule.IngredientID == *item.IngredientID
}

func discountRuleAmount(rule domain.VendorDiscountRuleRow, base decimal.Decimal) decimal.Decimal {
	if strings.EqualFold(rule.DiscountValueType, "FIXED_AMOUNT") {
		return round4(rule.DiscountFixedAmount)
	}
	return round4(base.Mul(rule.DiscountPercentage).Div(decimal.NewFromInt(100)))
}

func appliedRulePercentage(rule domain.VendorDiscountRuleRow, base, amount decimal.Decimal) decimal.Decimal {
	if strings.EqualFold(rule.DiscountValueType, "FIXED_AMOUNT") {
		if base.GreaterThan(decimal.Zero) {
			return round4(amount.Mul(decimal.NewFromInt(100)).Div(base))
		}
		return decimal.Zero
	}
	return rule.DiscountPercentage
}

func (s *Service) CreatePurchaseOrder(ctx context.Context, input domain.PurchaseOrderInput, actorID string, outletScope *int) (string, error) {
	if outletScope != nil {
		input.DestinationOutletID = *outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	subtotal, discount, tax, total, err := s.validateAndPricePurchaseOrder(ctx, tx, &input)
	if err != nil {
		return "", err
	}
	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.purchase_orders", "purchase_order_number", "PO")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreatePurchaseOrder(ctx, tx, input, number, actorID, subtotal, discount, tax, total)
	if err != nil {
		return "", err
	}
	newValues := auditIdentity(map[string]any{
		"status":       "DRAFT",
		"total_amount": total,
		"vendor_id":    input.VendorID,
		"item_count":   len(input.Items),
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", id, "CREATED", actorID, &input.DestinationOutletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit pesanan pembelian: %w", err)
	}
	return id, nil
}

func (s *Service) UpdatePurchaseOrder(ctx context.Context, id string, input domain.PurchaseOrderInput, actorID string, outletScope *int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old, err := s.repo.GetPurchaseOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	if outletScope != nil && old.DestinationOutletID != *outletScope {
		return ErrNotFound
	}
	if old.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya draf PO yang dapat diubah", ErrInvalidState)
	}
	if outletScope != nil {
		input.DestinationOutletID = *outletScope
	}
	subtotal, discount, tax, total, err := s.validateAndPricePurchaseOrder(ctx, tx, &input)
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePurchaseOrder(ctx, tx, id, input, subtotal, discount, tax, total); err != nil {
		return err
	}
	oldValues := map[string]any{"status": old.Status, "total_amount": old.TotalAmount}
	newValues := auditIdentity(map[string]any{"status": "DRAFT", "total_amount": total, "item_count": len(input.Items)},
		old.PurchaseOrderNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", id, "UPDATED", actorID, &old.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) SubmitPurchaseOrder(ctx context.Context, id, actorID string) error {
	return s.poTransition(ctx, id, actorID, "SUBMITTED", []string{"DRAFT"}, "SUBMITTED", nil)
}

func (s *Service) CancelPurchaseOrder(ctx context.Context, id, actorID string, reason *string) error {
	return s.poTransition(ctx, id, actorID, "CANCELLED", []string{"DRAFT", "SUBMITTED"}, "CANCELLED", reason)
}

func (s *Service) ClosePurchaseOrder(ctx context.Context, id, actorID string) error {
	return s.poTransition(ctx, id, actorID, "CLOSED", []string{"RECEIVED"}, "CLOSED", nil)
}

func (s *Service) poTransition(ctx context.Context, id, actorID, toStatus string, from []string, action string, reason *string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	order, err := s.repo.GetPurchaseOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePurchaseOrderStatus(ctx, tx, id, from, toStatus); err != nil {
		return err
	}
	oldValues := map[string]any{"status": order.Status}
	newValues := auditIdentity(map[string]any{"status": toStatus}, order.PurchaseOrderNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", id, action, actorID, &order.DestinationOutletID, reason, oldValues, newValues); err != nil {
		return err
	}
	if toStatus == "CANCELLED" {
		reasonText := "Pembatalan pesanan pembelian"
		if reason != nil && strings.TrimSpace(*reason) != "" {
			reasonText = strings.TrimSpace(*reason)
		}
		if err := s.revokeSnapshot(ctx, tx, "PURCHASE_ORDER", id, reasonText, actorID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ApprovePurchaseOrder moves a submitted PO to APPROVED and, in the same
// transaction, raises quantity_ordered on every linked PR line then recomputes
// each source PR status to PARTIALLY_ORDERED / ORDERED.
func (s *Service) ApprovePurchaseOrder(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	order, err := s.repo.GetPurchaseOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err := s.repo.LockPurchaseOrderStatus(ctx, tx, id); err != nil {
		return err
	}
	if order.Status != "SUBMITTED" {
		return fmt.Errorf("%w: hanya PO berstatus Diajukan yang dapat disetujui", ErrInvalidState)
	}
	if err := s.repo.ApprovePurchaseOrder(ctx, tx, id, actorID); err != nil {
		return err
	}
	lines, err := s.repo.PurchaseOrderItemsForApproval(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if line.PurchaseRequestItemID == nil || strings.TrimSpace(*line.PurchaseRequestItemID) == "" {
			continue
		}
		if err := s.repo.AddOrderedQuantity(ctx, tx, *line.PurchaseRequestItemID, line.QuantityOrdered); err != nil {
			return err
		}
	}
	requestIDs, err := s.repo.PurchaseRequestIDsForOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.RefreshPurchaseRequestOrderStatus(ctx, tx, requestIDs); err != nil {
		return err
	}
	oldValues := map[string]any{"status": order.Status}
	newValues := auditIdentity(map[string]any{
		"status": "APPROVED", "total_amount": order.TotalAmount, "purchase_request_count": len(requestIDs),
	}, order.PurchaseOrderNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", id, "APPROVED", actorID, &order.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) PurchaseOrderOptions(ctx context.Context, outletScope *int, search string, limit int) ([]domain.PurchaseOrderRow, error) {
	return s.repo.PurchaseOrderOptions(ctx, outletScope, search, limit)
}

// matchDeviceRequestLine finds the single DEVICE line among the selected
// purchase requests that a conversion line refers to when the client did not
// send an explicit purchase_request_item_id. It returns nil when zero or more
// than one candidate matches so the order stays unlinked instead of guessing.
func matchDeviceRequestLine(item *domain.PurchaseOrderItemInput, prRows map[string]*domain.PurchaseRequestItemRow) *domain.PurchaseRequestItemRow {
	var match *domain.PurchaseRequestItemRow
	for _, candidate := range prRows {
		if !strings.EqualFold(strings.TrimSpace(candidate.ItemType), "DEVICE") {
			continue
		}
		if !deviceNameMatches(item.DeviceName, candidate.DeviceName) {
			continue
		}
		if !deviceOptionalFieldMatches(item.DeviceBrand, candidate.DeviceBrand) ||
			!deviceOptionalFieldMatches(item.DeviceModel, candidate.DeviceModel) {
			continue
		}
		if match != nil {
			return nil
		}
		match = candidate
	}
	return match
}

// deviceOptionalFieldMatches compares an optional PO field against the source
// PR line. An empty PO value means "tidak dispesifikasikan" and matches any
// source value; a specified value must equal the source (case-insensitive,
// trimmed).
func deviceOptionalFieldMatches(value, source *string) bool {
	specified := strings.TrimSpace(stringValueOrEmpty(value))
	if specified == "" {
		return true
	}
	return strings.EqualFold(specified, strings.TrimSpace(stringValueOrEmpty(source)))
}

func stringValueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
