package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// VendorDiscountRuleRow is one purchasing discount rule. The four categories
// cover item-line, quantity tier, order threshold, and early payment term.
type VendorDiscountRuleRow struct {
	ID                       string          `json:"id"`
	RuleCode                 string          `json:"rule_code"`
	RuleName                 string          `json:"rule_name"`
	VendorID                 int             `json:"vendor_id"`
	VendorName               string          `json:"vendor_name"`
	DiscountCategory         string          `json:"discount_category"`
	ItemType                 *string         `json:"item_type"`
	ProductID                *int            `json:"product_id"`
	IngredientID             *int            `json:"ingredient_id"`
	ItemName                 *string         `json:"item_name"`
	UnitID                   *int            `json:"unit_id"`
	UnitName                 *string         `json:"unit_name"`
	MinimumQuantity          decimal.Decimal `json:"minimum_quantity"`
	MinimumOrderAmount       decimal.Decimal `json:"minimum_order_amount"`
	DiscountValueType        string          `json:"discount_value_type"`
	DiscountPercentage       decimal.Decimal `json:"discount_percentage"`
	DiscountFixedAmount      decimal.Decimal `json:"discount_fixed_amount"`
	NormalPaymentTermDays    int             `json:"normal_payment_term_days"`
	DiscountPaymentTermDays  int             `json:"discount_payment_term_days"`
	ValidFrom                string          `json:"valid_from"`
	ValidUntil               *string         `json:"valid_until"`
	IsActive                 bool            `json:"is_active"`
	Notes                    *string         `json:"notes"`
	CreatedByName            *string         `json:"created_by_name"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

type VendorDiscountRuleInput struct {
	RuleCode                string          `json:"rule_code"`
	RuleName                string          `json:"rule_name"`
	VendorID                int             `json:"vendor_id"`
	DiscountCategory        string          `json:"discount_category"`
	ItemType                *string         `json:"item_type"`
	ProductID               *int            `json:"product_id"`
	IngredientID            *int            `json:"ingredient_id"`
	UnitID                  *int            `json:"unit_id"`
	MinimumQuantity         decimal.Decimal `json:"minimum_quantity"`
	MinimumOrderAmount      decimal.Decimal `json:"minimum_order_amount"`
	DiscountValueType       string          `json:"discount_value_type"`
	DiscountPercentage      decimal.Decimal `json:"discount_percentage"`
	DiscountFixedAmount     decimal.Decimal `json:"discount_fixed_amount"`
	NormalPaymentTermDays   int             `json:"normal_payment_term_days"`
	DiscountPaymentTermDays int             `json:"discount_payment_term_days"`
	ValidFrom               string          `json:"valid_from"`
	ValidUntil              *string         `json:"valid_until"`
	IsActive                *bool           `json:"is_active"`
	Notes                   *string         `json:"notes"`
}

type VendorDiscountRuleFilter struct {
	Search           string `query:"search"`
	VendorID         *int   `query:"vendor_id"`
	DiscountCategory string `query:"discount_category"`
	ActiveOnly       bool   `query:"active_only"`
	Page             int    `query:"page"`
	Limit            int    `query:"limit"`
	SortBy           string `query:"sort_by"`
	SortDir          string `query:"sort_dir"`
}

type VendorDiscountRuleSummary struct {
	TotalRules         int64 `json:"total_rules"`
	ActiveRules        int64 `json:"active_rules"`
	ItemLevelRules     int64 `json:"item_level_rules"`
	EarlyPaymentRules  int64 `json:"early_payment_rules"`
}

type VendorDiscountOptions struct {
	Vendors     []Option     `json:"vendors"`
	Units       []UnitOption `json:"units"`
	Products    []Option     `json:"products"`
	Ingredients []Option     `json:"ingredients"`
}

// AppliedDiscountInput is a discount line produced by the pricing engine and
// persisted in purchasing.purchase_order_applied_discounts.
type AppliedDiscountInput struct {
	PurchaseOrderItemIndex int             `json:"-"`
	VendorDiscountRuleID   *string         `json:"vendor_discount_rule_id"`
	DiscountCategory       string          `json:"discount_category"`
	DiscountSource         string          `json:"discount_source"`
	AppliedPercentage      decimal.Decimal `json:"applied_percentage"`
	AppliedAmount          decimal.Decimal `json:"applied_amount"`
}

type AppliedDiscountRow struct {
	ID                   string          `json:"id"`
	PurchaseOrderID      string          `json:"purchase_order_id"`
	PurchaseOrderItemID  *string         `json:"purchase_order_item_id"`
	VendorDiscountRuleID *string         `json:"vendor_discount_rule_id"`
	RuleCode             *string         `json:"rule_code"`
	RuleName             *string         `json:"rule_name"`
	DiscountCategory     string          `json:"discount_category"`
	DiscountSource       string          `json:"discount_source"`
	AppliedPercentage    decimal.Decimal `json:"applied_percentage"`
	AppliedAmount        decimal.Decimal `json:"applied_amount"`
	CreatedAt            time.Time       `json:"created_at"`
}
