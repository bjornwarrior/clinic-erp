package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

func (r *Repository) InsertValuationLayer(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, batchID *string, quantity, unitCost float64, method string, receivedAt *time.Time) error {
	if strings.TrimSpace(method) == "" {
		method = "FIFO"
	}
	_, err := exec.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method, received_at)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, COALESCE($9::timestamptz, NOW()))`,
		itemType, productID, ingredientID, outletID, batchID, quantity, unitCost, method, receivedAt)
	if err != nil {
		return fmt.Errorf("buat lapisan valuasi: %w", err)
	}
	return nil
}

// ConsumeValuationLayers consumes quantity from active layers (FIFO or moving
// average) and returns the weighted actual cost per base unit.
func (r *Repository) ConsumeValuationLayers(ctx context.Context, exec DBTX, itemType string, itemID, outletID int, quantity float64, method string) (float64, error) {
	if quantity <= 0 {
		return 0, nil
	}
	col := "product_id"
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
	}
	rows, err := exec.Query(ctx, `SELECT id::text, quantity_remaining::float8, unit_cost::float8
		FROM inventory.valuation_layers
		WHERE outlet_id = $1 AND `+col+` = $2 AND quantity_remaining > 0
		ORDER BY received_at ASC, created_at ASC FOR UPDATE`, outletID, itemID)
	if err != nil {
		return 0, fmt.Errorf("ambil lapisan valuasi: %w", err)
	}
	type layer struct {
		id   string
		qty  float64
		cost float64
	}
	layers := make([]layer, 0)
	totalQty := 0.0
	totalValue := decimal.Zero
	for rows.Next() {
		var l layer
		if err := rows.Scan(&l.id, &l.qty, &l.cost); err != nil {
			rows.Close()
			return 0, err
		}
		layers = append(layers, l)
		totalQty += l.qty
		totalValue = totalValue.Add(decimal.NewFromFloat(l.qty).Mul(decimal.NewFromFloat(l.cost)))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(layers) == 0 || totalQty <= 0 {
		return 0, nil
	}

	consume := quantity
	if consume > totalQty {
		consume = totalQty
	}
	avg := totalValue.Div(decimal.NewFromFloat(totalQty))

	if strings.EqualFold(method, "MOVING_AVERAGE") {
		ratio := decimal.NewFromFloat(consume).Div(decimal.NewFromFloat(totalQty))
		for _, l := range layers {
			reduction := decimal.NewFromFloat(l.qty).Mul(ratio)
			next := decimal.NewFromFloat(l.qty).Sub(reduction)
			if next.IsNegative() {
				next = decimal.Zero
			}
			if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers SET quantity_remaining = $1 WHERE id = $2::uuid`, next, l.id); err != nil {
				return 0, fmt.Errorf("konsumsi lapisan (rata-rata): %w", err)
			}
		}
		return avg.InexactFloat64(), nil
	}

	remaining := consume
	for _, l := range layers {
		if remaining <= 1e-9 {
			break
		}
		take := l.qty
		if take > remaining {
			take = remaining
		}
		if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers SET quantity_remaining = quantity_remaining - $1 WHERE id = $2::uuid`, take, l.id); err != nil {
			return 0, fmt.Errorf("konsumsi lapisan FIFO: %w", err)
		}
		remaining -= take
	}
	// FIFO cost of the consumed portion.
	remaining = consume
	costValue := decimal.Zero
	for _, l := range layers {
		if remaining <= 1e-9 {
			break
		}
		take := l.qty
		if take > remaining {
			take = remaining
		}
		costValue = costValue.Add(decimal.NewFromFloat(take).Mul(decimal.NewFromFloat(l.cost)))
		remaining -= take
	}
	if consume > 0 {
		return costValue.Div(decimal.NewFromFloat(consume)).InexactFloat64(), nil
	}
	return 0, nil
}

func (r *Repository) AverageCostForBatch(ctx context.Context, exec DBTX, batchID string, outletID int) (float64, error) {
	var avg float64
	err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining * unit_cost) / NULLIF(SUM(quantity_remaining), 0), 0)::float8
		FROM inventory.valuation_layers WHERE batch_id = $1::uuid AND outlet_id = $2 AND quantity_remaining > 0`,
		batchID, outletID).Scan(&avg)
	if err != nil {
		return 0, fmt.Errorf("hitung HPP batch: %w", err)
	}
	return avg, nil
}

// ---------------------------------------------------------------------------
// Transfers
// ---------------------------------------------------------------------------

func (r *Repository) ListValuationReport(ctx context.Context, f domain.ValuationFilter) (*domain.ValuationReport, error) {
	conditions := []string{"v.quantity_remaining > 0"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "v.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	}
	if strings.TrimSpace(f.ItemType) != "" {
		conditions = append(conditions, "v.item_type = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.ItemType)))
		idx++
	}
	if strings.TrimSpace(f.Method) != "" {
		conditions = append(conditions, "v.valuation_method = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Method)))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.valuation_layers v
		JOIN master.outlets o ON o.id = v.outlet_id
		LEFT JOIN master.products p ON p.id = v.product_id
		LEFT JOIN master.ingredients i ON i.id = v.ingredient_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)`
	group := ` GROUP BY v.item_type, v.product_id, v.ingredient_id, COALESCE(p.sku, i.code), COALESCE(p.name, i.name),
		v.outlet_id, o.name, COALESCE(u.code, '')`
	filterArgs := append([]any{}, args...)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM (SELECT 1"+base+where+group+") x", filterArgs...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count valuasi: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	query := `SELECT v.item_type, v.product_id, v.ingredient_id, COALESCE(p.sku, i.code), COALESCE(p.name, i.name),
		v.outlet_id, o.name, COALESCE(u.code, ''),
		SUM(v.quantity_remaining)::float8, SUM(v.quantity_remaining * v.unit_cost)::float8,
		COALESCE(SUM(v.quantity_remaining * v.unit_cost) / NULLIF(SUM(v.quantity_remaining), 0), 0)::float8,
		MAX(v.valuation_method)` + base + where + group +
		` ORDER BY SUM(v.quantity_remaining * v.unit_cost) DESC, COALESCE(p.name, i.name) ASC LIMIT ` + limitIdx + ` OFFSET ` + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("laporan valuasi: %w", err)
	}
	defer rows.Close()
	items := make([]domain.ValuationRow, 0)
	for rows.Next() {
		var it domain.ValuationRow
		if err := rows.Scan(&it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.UnitCode, &it.TotalQuantity, &it.TotalValue, &it.AverageCost,
			&it.ValuationMethod); err != nil {
			return nil, err
		}
		it.Layers = []domain.ValuationLayerRow{}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.loadValuationLayers(ctx, items); err != nil {
		return nil, err
	}

	var totalValue, landedThisMonth, landedPeriod float64
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(v.quantity_remaining * v.unit_cost), 0)::float8`+base+where, filterArgs...).Scan(&totalValue); err != nil {
		return nil, err
	}

	periodLabel, periodFrom, periodTo := resolveLandedPeriod(f.LandedPeriod, f.LandedFrom, f.LandedTo, time.Now())
	landedConditions := []string{"1=1"}
	landedArgs := []any{}
	li := 1
	if f.OutletID != nil {
		landedConditions = append(landedConditions, "c.outlet_id = $"+strconv.Itoa(li))
		landedArgs = append(landedArgs, *f.OutletID)
		li++
	}
	if strings.TrimSpace(f.ItemType) != "" {
		landedConditions = append(landedConditions, "c.item_type = $"+strconv.Itoa(li))
		landedArgs = append(landedArgs, strings.ToUpper(strings.TrimSpace(f.ItemType)))
		li++
	}
	landedConditions = append(landedConditions, "c.posted_at >= $"+strconv.Itoa(li)+" AND c.posted_at < $"+strconv.Itoa(li+1))
	landedArgs = append(landedArgs, periodFrom, periodTo)
	landedWhere := " WHERE " + strings.Join(landedConditions, " AND ")
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(c.amount), 0)::float8
		FROM inventory.cost_adjustments c`+landedWhere, landedArgs...).Scan(&landedPeriod); err != nil {
		return nil, err
	}
	// The legacy KPI keeps its meaning (current calendar month) while the new
	// period KPI follows the selected landed-cost period.
	monthFrom := time.Date(time.Now().Year(), time.Now().Month(), 1, 0, 0, 0, 0, time.UTC)
	monthTo := monthFrom.AddDate(0, 1, 0)
	monthArgs := append([]any{}, landedArgs[:len(landedArgs)-2]...)
	monthArgs = append(monthArgs, monthFrom, monthTo)
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(c.amount), 0)::float8
		FROM inventory.cost_adjustments c`+landedWhere, monthArgs...).Scan(&landedThisMonth); err != nil {
		return nil, err
	}
	return &domain.ValuationReport{
		Items: items, TotalValue: roundQty(totalValue), TotalSKU: total,
		LandedCostThisMonth: roundQty(landedThisMonth), LandedCostPeriodTotal: roundQty(landedPeriod),
		LandedPeriod: periodLabel, Page: f.Page, Limit: f.Limit, Total: total,
	}, nil
}

// resolveLandedPeriod turns a period keyword or explicit date range into a
// half-open [from, to) window plus a human-readable label.
func resolveLandedPeriod(period, from, to string, now time.Time) (string, time.Time, time.Time) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if strings.ToLower(strings.TrimSpace(period)) == "custom" || from != "" || to != "" {
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		end := today.AddDate(0, 0, 1)
		start := today.AddDate(0, 0, -29)
		if parsed, err := time.Parse("2006-01-02", from); err == nil {
			start = parsed
		}
		if parsed, err := time.Parse("2006-01-02", to); err == nil {
			end = parsed.AddDate(0, 0, 1)
		}
		return "custom", start, end
	}
	days := 30
	label := "1m"
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "1w":
		days, label = 7, "1w"
	case "2w":
		days, label = 14, "2w"
	case "3m":
		days, label = 90, "3m"
	case "6m":
		days, label = 180, "6m"
	case "1y":
		days, label = 365, "1y"
	default:
		days, label = 30, "1m"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return label, today.AddDate(0, 0, -(days - 1)), today.AddDate(0, 0, 1)
}

func (r *Repository) loadValuationLayers(ctx context.Context, items []domain.ValuationRow) error {
	if len(items) == 0 {
		return nil
	}
	outlets := map[int]struct{}{}
	for _, it := range items {
		outlets[it.OutletID] = struct{}{}
	}
	rows, err := r.db.Query(ctx, `SELECT v.outlet_id, v.item_type, v.product_id, v.ingredient_id,
		v.id::text, v.batch_id::text, b.batch_number, v.quantity_remaining::float8, v.unit_cost::float8,
		v.valuation_method, v.received_at,
		(v.quantity_remaining * v.unit_cost)::float8
		FROM inventory.valuation_layers v
		LEFT JOIN inventory.item_batches b ON b.id = v.batch_id
		WHERE v.quantity_remaining > 0 AND v.outlet_id = ANY($1::int[])
		ORDER BY v.received_at ASC, v.created_at ASC`, int32Slice(keysToSlice(outlets)))
	if err != nil {
		return fmt.Errorf("lapisan valuasi: %w", err)
	}
	defer rows.Close()
	type key struct {
		itemType string
		itemID   int
		outletID int
	}
	byKey := map[key][]domain.ValuationLayerRow{}
	for rows.Next() {
		var outletID int
		var itemType string
		var productID, ingredientID *int
		var l domain.ValuationLayerRow
		var receivedAt time.Time
		if err := rows.Scan(&outletID, &itemType, &productID, &ingredientID, &l.ID, &l.BatchID, &l.BatchNumber,
			&l.QuantityRemaining, &l.UnitCost, &l.ValuationMethod, &receivedAt, &l.Subtotal); err != nil {
			return err
		}
		l.ReceivedAt = receivedAt.Format(time.RFC3339)
		itemID := 0
		if productID != nil {
			itemID = *productID
		} else if ingredientID != nil {
			itemID = *ingredientID
		}
		k := key{itemType: itemType, itemID: itemID, outletID: outletID}
		byKey[k] = append(byKey[k], l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		itemID := 0
		if items[i].ProductID != nil {
			itemID = *items[i].ProductID
		} else if items[i].IngredientID != nil {
			itemID = *items[i].IngredientID
		}
		if list, ok := byKey[key{itemType: items[i].ItemType, itemID: itemID, outletID: items[i].OutletID}]; ok {
			items[i].Layers = list
		}
	}
	return nil
}

// costAdjustmentSortColumns is a strict whitelist of pre-approved expressions.
var costAdjustmentSortColumns = map[string]string{
	"item_name":       "COALESCE(p.name, i.name)",
	"outlet_name":     "o.name",
	"batch_number":    "b.batch_number",
	"adjustment_type": "c.adjustment_type",
	"amount":          "c.amount",
	"notes":           "c.notes",
	"posted_by_name":  "u.full_name",
	"posted_at":       "c.posted_at",
}

func costAdjustmentOrderBy(sortBy, sortDir string) string {
	expr, ok := costAdjustmentSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY c.posted_at DESC, c.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, c.id DESC"
}

func (r *Repository) ListCostAdjustments(ctx context.Context, f domain.CostAdjustmentFilter, outletScope *int) ([]domain.CostAdjustmentRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "c.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "c.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.AdjustmentType) != "" {
		conditions = append(conditions, "c.adjustment_type = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.AdjustmentType)))
		idx++
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		conditions = append(conditions, "c.posted_at::date >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateFrom))
		idx++
	}
	if strings.TrimSpace(f.DateTo) != "" {
		conditions = append(conditions, "c.posted_at::date <= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateTo))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%' OR b.batch_number ILIKE '%' || "+p+" || '%' OR c.notes ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.cost_adjustments c
		JOIN master.outlets o ON o.id = c.outlet_id
		LEFT JOIN master.products p ON p.id = c.product_id
		LEFT JOIN master.ingredients i ON i.id = c.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = c.batch_id
		LEFT JOIN iam.users u ON u.id = c.posted_by_user_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count landed cost: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	queryArgs := append(append([]any{}, args...), f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	queryArgs = append(queryArgs, (f.Page-1)*f.Limit)
	query := `SELECT c.id::text, c.item_type, c.product_id, c.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), c.outlet_id, o.name, c.batch_id::text, b.batch_number,
		c.adjustment_type, c.amount::float8, c.notes, u.full_name, c.posted_at, c.source_document_type` + base + where +
		costAdjustmentOrderBy(f.SortBy, f.SortDir) + " LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list landed cost: %w", err)
	}
	defer rows.Close()
	out := make([]domain.CostAdjustmentRow, 0)
	for rows.Next() {
		var it domain.CostAdjustmentRow
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.BatchID, &it.BatchNumber, &it.AdjustmentType, &it.Amount,
			&it.Notes, &it.PostedByName, &it.PostedAt, &it.SourceDocumentType); err != nil {
			return nil, 0, err
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}

func (r *Repository) InsertCostAdjustment(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, batchID *string, adjustmentType string, amount float64, notes *string, actorID string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.cost_adjustments
		(item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount, notes, posted_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, $9::uuid) RETURNING id::text`,
		itemType, productID, ingredientID, outletID, batchID, adjustmentType, amount, notes, actorID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("simpan landed cost: %w", err)
	}
	return id, nil
}

// DistributeLandedCost spreads amount proportionally across the active layers of
// one item (optionally limited to a batch) and returns the total remaining qty.
func (r *Repository) DistributeLandedCost(ctx context.Context, exec DBTX, itemType string, itemID, outletID int, batchID *string, amount float64) (float64, error) {
	col := "product_id"
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
	}
	var total float64
	err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining), 0)::float8 FROM inventory.valuation_layers
		WHERE outlet_id = $1 AND `+col+` = $2 AND quantity_remaining > 0
		  AND ($3::uuid IS NULL OR batch_id = $3::uuid)`, outletID, itemID, batchID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("total lapisan landed cost: %w", err)
	}
	if total <= 0 {
		return 0, ErrNotFound
	}
	perUnit := amount / total
	if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers
		SET unit_cost = unit_cost + $1
		WHERE outlet_id = $2 AND `+col+` = $3 AND quantity_remaining > 0
		  AND ($4::uuid IS NULL OR batch_id = $4::uuid)`, perUnit, outletID, itemID, batchID); err != nil {
		return 0, fmt.Errorf("distribusi landed cost: %w", err)
	}
	return total, nil
}

// ---------------------------------------------------------------------------
// Serial numbers
// ---------------------------------------------------------------------------
