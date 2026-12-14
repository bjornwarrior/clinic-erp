package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

const discountRuleSelect = `SELECT d.id::text, d.rule_code, d.rule_name, d.vendor_id, v.name,
	d.discount_category, d.item_type, d.product_id, d.ingredient_id,
	COALESCE(p.name, i.name), d.unit_id, u.name,
	d.minimum_quantity::text, d.minimum_order_amount::text,
	d.discount_value_type, d.discount_percentage::text, d.discount_fixed_amount::text,
	d.normal_payment_term_days, d.discount_payment_term_days,
	d.valid_from::text, d.valid_until::text, d.is_active, d.notes,
	cu.full_name, d.created_at, d.updated_at
	FROM purchasing.vendor_discount_rules d
	JOIN master.vendors v ON v.id = d.vendor_id
	LEFT JOIN master.products p ON p.id = d.product_id
	LEFT JOIN master.ingredients i ON i.id = d.ingredient_id
	LEFT JOIN master.units u ON u.id = d.unit_id
	LEFT JOIN iam.users cu ON cu.id = d.created_by_user_id`

var discountSortColumns = map[string]string{
	"rule_code":            "d.rule_code",
	"rule_name":            "d.rule_name",
	"vendor_name":          "v.name",
	"discount_category":    "d.discount_category",
	"discount_percentage":  "d.discount_percentage",
	"minimum_quantity":     "d.minimum_quantity",
	"minimum_order_amount": "d.minimum_order_amount",
	"valid_from":           "d.valid_from",
	"valid_until":          "d.valid_until",
	"is_active":            "d.is_active",
	"created_at":           "d.created_at",
}

func discountConditions(f domain.VendorDiscountRuleFilter) (string, []any) {
	conditions := []string{"1 = 1"}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.VendorID != nil {
		add("d.vendor_id = %s", *f.VendorID)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.DiscountCategory)); v != "" {
		add("d.discount_category = %s", v)
	}
	if f.ActiveOnly {
		conditions = append(conditions, "d.is_active = TRUE")
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		p := argument(idx)
		conditions = append(conditions, "(d.rule_code ILIKE '%' || "+p+" || '%' OR d.rule_name ILIKE '%' || "+p+" || '%' OR v.name ILIKE '%' || "+p+" || '%')")
		args = append(args, v)
		idx++
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func discountOrderBy(sortBy, sortDir string) string {
	expr, ok := discountSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY d.created_at DESC, d.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, d.id DESC"
}

func scanDiscountRule(row rowScanner) (*domain.VendorDiscountRuleRow, error) {
	var out domain.VendorDiscountRuleRow
	var minQty, minAmount, pct, fixed string
	if err := row.Scan(&out.ID, &out.RuleCode, &out.RuleName, &out.VendorID, &out.VendorName,
		&out.DiscountCategory, &out.ItemType, &out.ProductID, &out.IngredientID,
		&out.ItemName, &out.UnitID, &out.UnitName,
		&minQty, &minAmount, &out.DiscountValueType, &pct, &fixed,
		&out.NormalPaymentTermDays, &out.DiscountPaymentTermDays,
		&out.ValidFrom, &out.ValidUntil, &out.IsActive, &out.Notes,
		&out.CreatedByName, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	out.MinimumQuantity = dec(minQty)
	out.MinimumOrderAmount = dec(minAmount)
	out.DiscountPercentage = dec(pct)
	out.DiscountFixedAmount = dec(fixed)
	return &out, nil
}

func (r *Repository) ListVendorDiscountRules(ctx context.Context, f domain.VendorDiscountRuleFilter) ([]domain.VendorDiscountRuleRow, int64, *domain.VendorDiscountRuleSummary, error) {
	where, args := discountConditions(f)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM purchasing.vendor_discount_rules d JOIN master.vendors v ON v.id = d.vendor_id "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung aturan diskon: %w", err)
	}
	summary := &domain.VendorDiscountRuleSummary{}
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE d.is_active),
		COUNT(*) FILTER (WHERE d.discount_category IN ('ITEM_LINE_DISCOUNT','MINIMUM_QUANTITY_TIER')),
		COUNT(*) FILTER (WHERE d.discount_category = 'EARLY_PAYMENT_TERM')
		FROM purchasing.vendor_discount_rules d JOIN master.vendors v ON v.id = d.vendor_id `+where, args...).
		Scan(&summary.TotalRules, &summary.ActiveRules, &summary.ItemLevelRules, &summary.EarlyPaymentRules); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan aturan diskon: %w", err)
	}
	query := discountRuleSelect + where + discountOrderBy(f.SortBy, f.SortDir) +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	rows, err := r.db.Query(ctx, query, append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar aturan diskon: %w", err)
	}
	defer rows.Close()
	items := make([]domain.VendorDiscountRuleRow, 0)
	for rows.Next() {
		row, err := scanDiscountRule(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, *row)
	}
	return items, total, summary, rows.Err()
}

func (r *Repository) GetVendorDiscountRule(ctx context.Context, exec DBTX, id string) (*domain.VendorDiscountRuleRow, error) {
	row, err := scanDiscountRule(exec.QueryRow(ctx, discountRuleSelect+" WHERE d.id = $1::uuid", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil aturan diskon: %w", err)
	}
	return row, nil
}

func (r *Repository) ListApplicableDiscountRules(ctx context.Context, exec DBTX, vendorID int) ([]domain.VendorDiscountRuleRow, error) {
	rows, err := exec.Query(ctx, discountRuleSelect+` WHERE d.vendor_id = $1 AND d.is_active = TRUE
		AND d.valid_from <= CURRENT_DATE AND (d.valid_until IS NULL OR d.valid_until >= CURRENT_DATE)
		ORDER BY d.discount_percentage DESC, d.created_at`, vendorID)
	if err != nil {
		return nil, fmt.Errorf("ambil aturan diskon berlaku: %w", err)
	}
	defer rows.Close()
	out := make([]domain.VendorDiscountRuleRow, 0)
	for rows.Next() {
		row, err := scanDiscountRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	return out, rows.Err()
}

func (r *Repository) CreateVendorDiscountRule(ctx context.Context, exec DBTX, input domain.VendorDiscountRuleInput, actorID string) (string, error) {
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id string
	validFrom := strings.TrimSpace(input.ValidFrom)
	if validFrom == "" {
		validFrom = "CURRENT_DATE"
	}
	query := `INSERT INTO purchasing.vendor_discount_rules
		(rule_code, rule_name, vendor_id, discount_category, item_type, product_id, ingredient_id, unit_id,
		 minimum_quantity, minimum_order_amount, discount_value_type, discount_percentage, discount_fixed_amount,
		 normal_payment_term_days, discount_payment_term_days, valid_from, valid_until, is_active, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
		 NULLIF($16, '')::date, NULLIF($17, '')::date, $18, $19, $20::uuid)
		RETURNING id::text`
	if err := exec.QueryRow(ctx, query, input.RuleCode, input.RuleName, input.VendorID, input.DiscountCategory,
		input.ItemType, input.ProductID, input.IngredientID, input.UnitID, input.MinimumQuantity,
		input.MinimumOrderAmount, input.DiscountValueType, input.DiscountPercentage, input.DiscountFixedAmount,
		input.NormalPaymentTermDays, input.DiscountPaymentTermDays, input.ValidFrom, stringPtrValue(input.ValidUntil),
		isActive, input.Notes, actorID).Scan(&id); err != nil {
		if discountUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat aturan diskon: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateVendorDiscountRule(ctx context.Context, exec DBTX, id string, input domain.VendorDiscountRuleInput) error {
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	tag, err := exec.Exec(ctx, `UPDATE purchasing.vendor_discount_rules SET
		rule_code = $2, rule_name = $3, vendor_id = $4, discount_category = $5, item_type = $6,
		product_id = $7, ingredient_id = $8, unit_id = $9, minimum_quantity = $10,
		minimum_order_amount = $11, discount_value_type = $12, discount_percentage = $13,
		discount_fixed_amount = $14, normal_payment_term_days = $15, discount_payment_term_days = $16,
		valid_from = COALESCE(NULLIF($17, '')::date, valid_from), valid_until = NULLIF($18, '')::date,
		is_active = $19, notes = $20, updated_at = NOW()
		WHERE id = $1::uuid`,
		id, input.RuleCode, input.RuleName, input.VendorID, input.DiscountCategory, input.ItemType,
		input.ProductID, input.IngredientID, input.UnitID, input.MinimumQuantity,
		input.MinimumOrderAmount, input.DiscountValueType, input.DiscountPercentage,
		input.DiscountFixedAmount, input.NormalPaymentTermDays, input.DiscountPaymentTermDays,
		input.ValidFrom, stringPtrValue(input.ValidUntil), isActive, input.Notes)
	if err != nil {
		if discountUniqueViolation(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("ubah aturan diskon: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ToggleVendorDiscountRule(ctx context.Context, exec DBTX, id string, isActive bool) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.vendor_discount_rules SET is_active = $2, updated_at = NOW() WHERE id = $1::uuid`, id, isActive)
	if err != nil {
		return fmt.Errorf("ubah status aturan diskon: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) VendorDiscountOptions(ctx context.Context) (*domain.VendorDiscountOptions, error) {
	out := &domain.VendorDiscountOptions{}
	rows, err := r.db.Query(ctx, `SELECT id, vendor_code, name FROM master.vendors WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.Option
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Vendors = append(out.Vendors, it)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, code, name, COALESCE(symbol, code) FROM master.units WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.UnitOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.Symbol); err != nil {
			rows.Close()
			return nil, err
		}
		out.Units = append(out.Units, it)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, sku, name FROM master.products WHERE is_active = true ORDER BY name LIMIT 500`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.Option
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Products = append(out.Products, it)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, code, name FROM master.ingredients WHERE is_active = true ORDER BY name LIMIT 500`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.Option
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Ingredients = append(out.Ingredients, it)
	}
	rows.Close()
	return out, rows.Err()
}

// ReplacePurchaseOrderAppliedDiscounts rewrites the audit children of one PO.
func (r *Repository) ReplacePurchaseOrderAppliedDiscounts(ctx context.Context, exec DBTX, orderID string,
	itemIDs []string, discounts []domain.AppliedDiscountInput) error {
	if _, err := exec.Exec(ctx, `DELETE FROM purchasing.purchase_order_applied_discounts WHERE purchase_order_id = $1::uuid`, orderID); err != nil {
		return fmt.Errorf("hapus diskon pesanan: %w", err)
	}
	for _, discount := range discounts {
		var itemID *string
		if discount.PurchaseOrderItemIndex >= 0 && discount.PurchaseOrderItemIndex < len(itemIDs) {
			candidate := itemIDs[discount.PurchaseOrderItemIndex]
			itemID = &candidate
		}
		if _, err := exec.Exec(ctx, `INSERT INTO purchasing.purchase_order_applied_discounts
			(purchase_order_id, purchase_order_item_id, vendor_discount_rule_id, discount_category, discount_source,
			 applied_percentage, applied_amount)
			VALUES ($1::uuid, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, $6, $7)`,
			orderID, stringPtrValue(itemID), stringPtrValue(discount.VendorDiscountRuleID),
			discount.DiscountCategory, discount.DiscountSource, discount.AppliedPercentage, discount.AppliedAmount); err != nil {
			return fmt.Errorf("simpan diskon pesanan: %w", err)
		}
	}
	return nil
}

func (r *Repository) UpdatePurchaseOrderDiscountMeta(ctx context.Context, exec DBTX, orderID string,
	input domain.PurchaseOrderInput, orderDiscountAmount, orderDiscountPercentage decimal.Decimal) error {
	_, err := exec.Exec(ctx, `UPDATE purchasing.purchase_orders SET
		order_discount_rule_id = NULLIF($2, '')::uuid,
		order_discount_percentage = $3,
		order_discount_amount = $4,
		early_payment_rule_id = NULLIF($5, '')::uuid,
		normal_payment_term_days = $6,
		discount_payment_term_days = $7,
		early_payment_discount_percentage = $8,
		shipment_id = shipment_id
		WHERE id = $1::uuid`,
		orderID, stringPtrValue(input.OrderDiscountRuleID), orderDiscountPercentage, orderDiscountAmount,
		stringPtrValue(input.EarlyPaymentRuleID), input.NormalPaymentTermDays,
		input.DiscountPaymentTermDays, input.EarlyPaymentDiscountPercentage)
	if err != nil {
		return fmt.Errorf("perbarui metadata diskon pesanan: %w", err)
	}
	return nil
}

func (r *Repository) PurchaseOrderAppliedDiscounts(ctx context.Context, exec DBTX, orderID string) ([]domain.AppliedDiscountRow, error) {
	rows, err := exec.Query(ctx, `SELECT d.id::text, d.purchase_order_id::text, d.purchase_order_item_id::text,
		d.vendor_discount_rule_id::text, r.rule_code, r.rule_name, d.discount_category, d.discount_source,
		d.applied_percentage::text, d.applied_amount::text, d.created_at
		FROM purchasing.purchase_order_applied_discounts d
		LEFT JOIN purchasing.vendor_discount_rules r ON r.id = d.vendor_discount_rule_id
		WHERE d.purchase_order_id = $1::uuid ORDER BY d.created_at, d.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("ambil diskon pesanan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.AppliedDiscountRow, 0)
	for rows.Next() {
		var row domain.AppliedDiscountRow
		var pct, amount string
		if err := rows.Scan(&row.ID, &row.PurchaseOrderID, &row.PurchaseOrderItemID, &row.VendorDiscountRuleID,
			&row.RuleCode, &row.RuleName, &row.DiscountCategory, &row.DiscountSource,
			&pct, &amount, &row.CreatedAt); err != nil {
			return nil, err
		}
		row.AppliedPercentage = dec(pct)
		row.AppliedAmount = dec(amount)
		out = append(out, row)
	}
	return out, rows.Err()
}

// PurchaseOrderEarlyPaymentRule resolves the active early-payment rule of the
// PO vendor, used when creating a vendor bill.
func (r *Repository) PurchaseOrderEarlyPaymentRule(ctx context.Context, exec DBTX, orderID string) (*domain.VendorDiscountRuleRow, error) {
	var ruleID *string
	if err := exec.QueryRow(ctx, `SELECT early_payment_rule_id::text FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID).Scan(&ruleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if ruleID == nil || strings.TrimSpace(*ruleID) == "" {
		return nil, nil
	}
	return r.GetVendorDiscountRule(ctx, exec, *ruleID)
}

func (r *Repository) ApplyVendorBillEarlyPayment(ctx context.Context, exec DBTX, billID string, normalDays, discountDays int,
	percentage decimal.Decimal, deadline string) error {
	_, err := exec.Exec(ctx, `UPDATE purchasing.vendor_bills SET
		normal_payment_term_days = $2, discount_payment_term_days = $3,
		early_payment_discount_percentage = $4, early_payment_deadline_date = NULLIF($5, '')::date
		WHERE id = $1::uuid`, billID, normalDays, discountDays, percentage, deadline)
	if err != nil {
		return fmt.Errorf("terapkan diskon termin faktur: %w", err)
	}
	return nil
}

var decimalZero = dec("0")

func discountUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
