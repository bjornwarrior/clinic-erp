package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

var (
	validDiscountCategories = map[string]bool{
		"ITEM_LINE_DISCOUNT": true, "MINIMUM_QUANTITY_TIER": true,
		"MINIMUM_ORDER_AMOUNT": true, "EARLY_PAYMENT_TERM": true,
	}
	validDiscountValueTypes = map[string]bool{"PERCENTAGE": true, "FIXED_AMOUNT": true}
)

func normalizeDiscountRule(input *domain.VendorDiscountRuleInput) error {
	input.RuleCode = strings.ToUpper(strings.TrimSpace(input.RuleCode))
	input.RuleName = strings.TrimSpace(input.RuleName)
	input.DiscountCategory = strings.ToUpper(strings.TrimSpace(input.DiscountCategory))
	input.DiscountValueType = strings.ToUpper(strings.TrimSpace(input.DiscountValueType))
	input.ValidFrom = strings.TrimSpace(input.ValidFrom)
	if input.RuleCode == "" || input.RuleName == "" {
		return fmt.Errorf("%w: kode dan nama aturan diskon wajib diisi", ErrInvalidInput)
	}
	if input.VendorID <= 0 {
		return fmt.Errorf("%w: pemasok wajib dipilih", ErrInvalidInput)
	}
	if !validDiscountCategories[input.DiscountCategory] {
		return fmt.Errorf("%w: kategori diskon tidak dikenal", ErrInvalidInput)
	}
	if input.DiscountValueType == "" {
		input.DiscountValueType = "PERCENTAGE"
	}
	if !validDiscountValueTypes[input.DiscountValueType] {
		return fmt.Errorf("%w: tipe nilai diskon harus Persentase atau Nominal", ErrInvalidInput)
	}
	if input.MinimumQuantity.LessThan(decimal.Zero) || input.MinimumOrderAmount.LessThan(decimal.Zero) {
		return fmt.Errorf("%w: ambang minimum tidak boleh negatif", ErrInvalidInput)
	}
	if input.DiscountPercentage.LessThan(decimal.Zero) || input.DiscountPercentage.GreaterThan(decimal.NewFromInt(100)) {
		return fmt.Errorf("%w: persentase diskon harus antara 0 dan 100", ErrInvalidInput)
	}
	if input.DiscountFixedAmount.LessThan(decimal.Zero) {
		return fmt.Errorf("%w: nominal diskon tidak boleh negatif", ErrInvalidInput)
	}
	if input.DiscountValueType == "PERCENTAGE" && !input.DiscountPercentage.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: persentase diskon harus lebih dari 0", ErrInvalidInput)
	}
	if input.DiscountValueType == "FIXED_AMOUNT" && !input.DiscountFixedAmount.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: nominal diskon harus lebih dari 0", ErrInvalidInput)
	}
	if input.NormalPaymentTermDays <= 0 {
		input.NormalPaymentTermDays = 30
	}
	isItemLevel := input.DiscountCategory == "ITEM_LINE_DISCOUNT" || input.DiscountCategory == "MINIMUM_QUANTITY_TIER"
	if isItemLevel {
		if input.ItemType == nil || (strings.ToUpper(strings.TrimSpace(*input.ItemType)) != "PRODUCT" && strings.ToUpper(strings.TrimSpace(*input.ItemType)) != "INGREDIENT") {
			return fmt.Errorf("%w: jenis item wajib dipilih untuk diskon item atau kuantitas", ErrInvalidInput)
		}
		normalized := strings.ToUpper(strings.TrimSpace(*input.ItemType))
		input.ItemType = &normalized
		if normalized == "PRODUCT" && (input.ProductID == nil || *input.ProductID <= 0) {
			return fmt.Errorf("%w: produk wajib dipilih", ErrInvalidInput)
		}
		if normalized == "PRODUCT" {
			input.IngredientID = nil
		}
		if normalized == "INGREDIENT" && (input.IngredientID == nil || *input.IngredientID <= 0) {
			return fmt.Errorf("%w: bahan baku wajib dipilih", ErrInvalidInput)
		}
		if normalized == "INGREDIENT" {
			input.ProductID = nil
		}
	} else {
		input.ItemType = nil
		input.ProductID = nil
		input.IngredientID = nil
		input.UnitID = nil
	}
	if input.DiscountCategory == "MINIMUM_QUANTITY_TIER" && !input.MinimumQuantity.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: ambang kuantitas minimum wajib lebih dari 0", ErrInvalidInput)
	}
	if input.DiscountCategory == "MINIMUM_ORDER_AMOUNT" && !input.MinimumOrderAmount.GreaterThan(decimal.Zero) {
		return fmt.Errorf("%w: ambang nilai belanja minimum wajib lebih dari 0", ErrInvalidInput)
	}
	if input.DiscountCategory == "EARLY_PAYMENT_TERM" {
		if input.DiscountPaymentTermDays <= 0 || input.DiscountPaymentTermDays >= input.NormalPaymentTermDays {
			return fmt.Errorf("%w: termin potongan harus lebih singkat dari termin normal", ErrInvalidInput)
		}
		if !input.DiscountPercentage.GreaterThan(decimal.Zero) {
			return fmt.Errorf("%w: persentase potongan termin wajib lebih dari 0", ErrInvalidInput)
		}
	}
	if input.ValidUntil != nil {
		trimmed := strings.TrimSpace(*input.ValidUntil)
		if trimmed == "" {
			input.ValidUntil = nil
		} else {
			input.ValidUntil = &trimmed
		}
	}
	return nil
}

func (s *Service) ListVendorDiscountRules(ctx context.Context, f domain.VendorDiscountRuleFilter) (*PageResult[domain.VendorDiscountRuleRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListVendorDiscountRules(ctx, f)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.VendorDiscountRuleRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetVendorDiscountRule(ctx context.Context, id string) (*domain.VendorDiscountRuleRow, error) {
	return s.repo.GetVendorDiscountRule(ctx, s.repo.DB(), id)
}

func (s *Service) VendorDiscountOptions(ctx context.Context) (*domain.VendorDiscountOptions, error) {
	return s.repo.VendorDiscountOptions(ctx)
}

func (s *Service) CreateVendorDiscountRule(ctx context.Context, input domain.VendorDiscountRuleInput, actorID string) (string, error) {
	if err := normalizeDiscountRule(&input); err != nil {
		return "", err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := s.repo.CreateVendorDiscountRule(ctx, tx, input, actorID)
	if err != nil {
		return "", err
	}
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_DISCOUNT_RULE", id, "CREATED", actorID, nil, nil, nil,
		auditIdentity(map[string]any{
			"rule_code": input.RuleCode, "rule_name": input.RuleName,
			"discount_category": input.DiscountCategory, "vendor_id": input.VendorID,
			"discount_percentage": input.DiscountPercentage, "discount_fixed_amount": input.DiscountFixedAmount,
		}, input.RuleCode, "", "", "")); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) UpdateVendorDiscountRule(ctx context.Context, id string, input domain.VendorDiscountRuleInput) error {
	if err := normalizeDiscountRule(&input); err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old, err := s.repo.GetVendorDiscountRule(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateVendorDiscountRule(ctx, tx, id, input); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_DISCOUNT_RULE", id, "UPDATED", "", nil, nil,
		auditIdentity(map[string]any{"rule_code": old.RuleCode, "rule_name": old.RuleName,
			"discount_percentage": old.DiscountPercentage, "is_active": old.IsActive}, old.RuleCode, "", "", ""),
		auditIdentity(map[string]any{"rule_code": input.RuleCode, "rule_name": input.RuleName,
			"discount_percentage": input.DiscountPercentage, "is_active": input.IsActive}, input.RuleCode, "", "", "")); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ToggleVendorDiscountRule(ctx context.Context, id, actorID string, isActive bool) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old, err := s.repo.GetVendorDiscountRule(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.ToggleVendorDiscountRule(ctx, tx, id, isActive); err != nil {
		return err
	}
	action := "DEACTIVATED"
	if isActive {
		action = "ACTIVATED"
	}
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_DISCOUNT_RULE", id, action, actorID, nil, nil,
		auditIdentity(map[string]any{"rule_code": old.RuleCode, "is_active": old.IsActive}, old.RuleCode, "", "", ""),
		auditIdentity(map[string]any{"rule_code": old.RuleCode, "is_active": isActive}, old.RuleCode, "", "", "")); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
