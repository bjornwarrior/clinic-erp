package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// roundQty normalises a base-unit quantity to four decimals (the NUMERIC(18,4)
// scale used across inventory) before it is formatted or summed.
func roundQty(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func formatQty(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// buildUnitVariance renders per-base-unit variance lines such as
// "+2 VIAL, -1 BOX" and returns the surplus/deficit/net totals used for sorting.
func buildUnitVariance(sums map[string]float64) (summary string, surplus, deficit, net float64) {
	units := make([]string, 0, len(sums))
	for u := range sums {
		units = append(units, u)
	}
	sort.Strings(units)
	parts := make([]string, 0, len(units))
	for _, u := range units {
		qty := roundQty(sums[u])
		if qty == 0 {
			continue
		}
		if qty > 0 {
			parts = append(parts, "+"+formatQty(qty)+" "+u)
			surplus += qty
		} else {
			parts = append(parts, formatQty(qty)+" "+u)
			deficit += -qty
		}
	}
	if len(parts) == 0 {
		return "0 (Sesuai)", 0, 0, 0
	}
	return strings.Join(parts, ", "), roundQty(surplus), roundQty(deficit), roundQty(surplus - deficit)
}

// stockCountSortColumns is a strict whitelist: user input never reaches the SQL
// string, only these pre-approved expressions.
var stockCountSortColumns = map[string]string{
	"count_number":         "c.count_number",
	"outlet_name":          "o.name",
	"count_type":           "c.count_type",
	"scheduled_date":       "c.scheduled_date",
	"counted_at":           "c.counted_at",
	"status":               "c.status",
	"created_at":           "c.created_at",
	"item_count":           "(SELECT COUNT(*) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)",
	"variance_lines":       "(SELECT COUNT(*) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id AND sci.physical_qty <> sci.system_qty)",
	"variance_value":       "(SELECT COALESCE(SUM(sci.variance_value), 0) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)",
	"total_variance_value": "(SELECT COALESCE(SUM(sci.variance_value), 0) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)",
	"net_variance_qty":     "(SELECT COALESCE(SUM(sci.variance_qty), 0) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)",
}

func stockCountOrderBy(sortBy, sortDir string) string {
	expr, ok := stockCountSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY c.created_at DESC, c.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, c.id DESC"
}

const stockCountSelect = `SELECT c.id::text, c.count_number, c.outlet_id, o.name, c.count_type, c.location_code,
	c.scheduled_date::text, c.counted_at, c.status, cu.full_name, au.full_name, c.notes, c.created_at
	FROM inventory.stock_counts c
	JOIN master.outlets o ON o.id = c.outlet_id
	LEFT JOIN iam.users cu ON cu.id = c.counted_by_user_id
	LEFT JOIN iam.users au ON au.id = c.approved_by_user_id`

func scanStockCount(row pgx.Row) (*domain.StockCountRow, error) {
	var it domain.StockCountRow
	if err := row.Scan(&it.ID, &it.CountNumber, &it.OutletID, &it.OutletName, &it.CountType, &it.LocationCode,
		&it.ScheduledDate, &it.CountedAt, &it.Status, &it.CountedByName, &it.ApprovedByName, &it.Notes, &it.CreatedAt); err != nil {
		return nil, err
	}
	it.Items = []domain.StockCountItem{}
	return &it, nil
}

func (r *Repository) ListStockCounts(ctx context.Context, f domain.StockCountFilter, outletScope *int) ([]domain.StockCountRow, int64, *domain.OpnameSummary, error) {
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
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "c.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.CountType) != "" {
		conditions = append(conditions, "c.count_type = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.CountType)))
		idx++
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		conditions = append(conditions, "c.scheduled_date >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateFrom))
		idx++
	}
	if strings.TrimSpace(f.DateTo) != "" {
		conditions = append(conditions, "c.scheduled_date <= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateTo))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(c.count_number ILIKE '%' || "+p+" || '%' OR c.notes ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.stock_counts c
		JOIN master.outlets o ON o.id = c.outlet_id
		LEFT JOIN iam.users cu ON cu.id = c.counted_by_user_id
		LEFT JOIN iam.users au ON au.id = c.approved_by_user_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("count opname: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	queryArgs := append(append([]any{}, args...), f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	queryArgs = append(queryArgs, (f.Page-1)*f.Limit)
	query := stockCountSelect + where + stockCountOrderBy(f.SortBy, f.SortDir) + " LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("list opname: %w", err)
	}
	defer rows.Close()
	items := make([]domain.StockCountRow, 0)
	for rows.Next() {
		it, err := scanStockCount(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, *it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}
	if err := r.loadStockCountSummaries(ctx, items); err != nil {
		return nil, 0, nil, err
	}
	summary, err := r.opnameSummary(ctx, base, where, args)
	if err != nil {
		return nil, 0, nil, err
	}
	return items, total, summary, nil
}

func (r *Repository) opnameSummary(ctx context.Context, base, where string, args []any) (*domain.OpnameSummary, error) {
	var s domain.OpnameSummary
	err := r.db.QueryRow(ctx, `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE c.status IN ('DRAFT', 'IN_PROGRESS')),
		COUNT(*) FILTER (WHERE c.status = 'DIFFERENCE_FOUND'),
		COALESCE(SUM((SELECT COALESCE(SUM(sci.variance_value), 0)
			FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)), 0)::float8`+base+where, args...).
		Scan(&s.TotalSessions, &s.InProgressCount, &s.DifferenceFoundCount, &s.TotalVarianceValue)
	if err != nil {
		return nil, fmt.Errorf("ringkasan opname: %w", err)
	}
	return &s, nil
}

func (r *Repository) loadStockCountSummaries(ctx context.Context, items []domain.StockCountRow) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	rows, err := r.db.Query(ctx, `SELECT stock_count_id::text,
		COUNT(*)::int,
		COUNT(*) FILTER (WHERE physical_qty <> system_qty)::int,
		COALESCE(SUM(variance_value), 0)::float8
		FROM inventory.stock_count_items WHERE stock_count_id = ANY($1::uuid[]) GROUP BY stock_count_id`, ids)
	if err != nil {
		return fmt.Errorf("ringkasan opname: %w", err)
	}
	defer rows.Close()
	type summary struct {
		items int64
		lines int
		value float64
	}
	m := map[string]summary{}
	for rows.Next() {
		var id string
		var s summary
		if err := rows.Scan(&id, &s.items, &s.lines, &s.value); err != nil {
			return err
		}
		m[id] = s
	}
	if err := rows.Err(); err != nil {
		return err
	}

	unitRows, err := r.db.Query(ctx, `SELECT ci.stock_count_id::text, COALESCE(u.code, ''), SUM(ci.variance_qty)::float8
		FROM inventory.stock_count_items ci
		LEFT JOIN master.products p ON p.id = ci.product_id
		LEFT JOIN master.ingredients i ON i.id = ci.ingredient_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
		WHERE ci.stock_count_id = ANY($1::uuid[])
		GROUP BY ci.stock_count_id, COALESCE(u.code, '')`, ids)
	if err != nil {
		return fmt.Errorf("selisih satuan opname: %w", err)
	}
	defer unitRows.Close()
	unitsByParent := map[string]map[string]float64{}
	for unitRows.Next() {
		var id, unit string
		var qty float64
		if err := unitRows.Scan(&id, &unit, &qty); err != nil {
			return err
		}
		if unit == "" {
			unit = "-"
		}
		if unitsByParent[id] == nil {
			unitsByParent[id] = map[string]float64{}
		}
		unitsByParent[id][unit] += qty
	}
	if err := unitRows.Err(); err != nil {
		return err
	}

	for i := range items {
		if s, ok := m[items[i].ID]; ok {
			items[i].ItemCount = s.items
			items[i].VarianceLines = s.lines
			items[i].VarianceValue = roundQty(s.value)
			items[i].TotalVarianceValue = roundQty(s.value)
		}
		summaryText, surplus, deficit, net := buildUnitVariance(unitsByParent[items[i].ID])
		items[i].UnitVarianceSummary = summaryText
		items[i].SurplusQty = surplus
		items[i].DeficitQty = deficit
		items[i].NetVarianceQty = net
	}
	return nil
}

func (r *Repository) GetStockCount(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.StockCountRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := stockCountSelect + " WHERE c.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF c"
	}
	it, err := scanStockCount(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil opname: %w", err)
	}
	items, err := r.ListStockCountItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	it.Items = items
	writeOffs, err := r.ListStockCountWriteOffs(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	it.WriteOffs = writeOffs
	return it, nil
}

// ListStockCountWriteOffs returns the write-offs generated by an opname session
// so the detail page can badge and link them.
func (r *Repository) ListStockCountWriteOffs(ctx context.Context, exec DBTX, countID string) ([]domain.StockCountWriteOff, error) {
	rows, err := exec.Query(ctx, `SELECT w.id::text, w.write_off_number, w.write_off_reason, w.status
		FROM waste.stock_write_offs w
		WHERE w.source_type = 'STOCK_OPNAME' AND w.source_document_id = $1::uuid
		ORDER BY w.created_at`, countID)
	if err != nil {
		return nil, fmt.Errorf("pemusnahan hasil opname: %w", err)
	}
	defer rows.Close()
	out := make([]domain.StockCountWriteOff, 0)
	for rows.Next() {
		var w domain.StockCountWriteOff
		if err := rows.Scan(&w.ID, &w.WriteOffNumber, &w.WriteOffReason, &w.Status); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *Repository) ListStockCountItems(ctx context.Context, exec DBTX, countID string) ([]domain.StockCountItem, error) {
	rows, err := exec.Query(ctx, `SELECT ci.id::text, ci.item_type, ci.product_id, ci.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), ci.batch_id::text, b.batch_number,
		ci.system_qty::float8, ci.good_quantity::float8, ci.damaged_quantity::float8, ci.expired_quantity::float8,
		ci.physical_qty::float8, ci.variance_qty::float8, ci.unit_cost::float8,
		ci.variance_value::float8, COALESCE(u.code, ''), ci.note
		FROM inventory.stock_count_items ci
		LEFT JOIN master.products p ON p.id = ci.product_id
		LEFT JOIN master.ingredients i ON i.id = ci.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = ci.batch_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
		WHERE ci.stock_count_id = $1::uuid ORDER BY COALESCE(p.name, i.name), b.expiry_date ASC NULLS LAST`, countID)
	if err != nil {
		return nil, fmt.Errorf("item opname: %w", err)
	}
	defer rows.Close()
	out := make([]domain.StockCountItem, 0)
	for rows.Next() {
		var it domain.StockCountItem
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.BatchID, &it.BatchNumber, &it.SystemQty, &it.GoodQuantity, &it.DamagedQuantity, &it.ExpiredQuantity,
			&it.PhysicalQty, &it.VarianceQty, &it.UnitCost,
			&it.VarianceValue, &it.UnitCode, &it.Note); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) InsertStockCount(ctx context.Context, exec DBTX, number string, outletID int, countType string, locationCode *string, scheduledDate string, actorID, notes *string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_counts
		(count_number, outlet_id, count_type, location_code, scheduled_date, status, counted_by_user_id, notes)
		VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5, ''), CURRENT_DATE::text)::date, 'IN_PROGRESS', $6::uuid, $7)
		RETURNING id::text`, number, outletID, countType, locationCode, scheduledDate, actorID, notes).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat opname: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertStockCountItem(ctx context.Context, exec DBTX, countID, itemType string, productID, ingredientID *int, batchID *string, systemQty, unitCost float64) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_count_items
		(stock_count_id, item_type, product_id, ingredient_id, batch_id, system_qty, physical_qty, good_quantity, unit_cost)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $6, $6, $7)`,
		countID, itemType, productID, ingredientID, batchID, systemQty, unitCost)
	if err != nil {
		return fmt.Errorf("snapshot item opname: %w", err)
	}
	return nil
}

// SnapshotBatch is one frozen batch row captured when an opname session starts.
type SnapshotBatch struct {
	BatchID      string
	ItemType     string
	ProductID    *int
	IngredientID *int
	Quantity     float64
	UnitCost     float64
}

func (r *Repository) SnapshotBatches(ctx context.Context, exec DBTX, outletID int, itemType, locationCode string) ([]SnapshotBatch, error) {
	query := `SELECT b.id::text, b.item_type, b.product_id, b.ingredient_id, bs.quantity::float8,
		COALESCE((SELECT SUM(v.quantity_remaining * v.unit_cost) / NULLIF(SUM(v.quantity_remaining), 0)
			FROM inventory.valuation_layers v WHERE v.batch_id = b.id AND v.outlet_id = bs.outlet_id), 0)::float8
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		JOIN inventory.product_stocks s ON s.outlet_id = bs.outlet_id AND s.is_active = true
			AND ((s.product_id IS NOT NULL AND s.product_id = b.product_id)
			     OR (s.ingredient_id IS NOT NULL AND s.ingredient_id = b.ingredient_id))
		WHERE bs.outlet_id = $1 AND bs.quantity > 0 AND b.is_active = true
		  AND ($2 = '' OR b.item_type = $2)
		  AND ($3 = '' OR s.location_code = $3)
		ORDER BY b.item_type, COALESCE(b.product_id, b.ingredient_id), b.expiry_date ASC NULLS LAST`
	rows, err := exec.Query(ctx, query, outletID, strings.ToUpper(strings.TrimSpace(itemType)), strings.ToUpper(strings.TrimSpace(locationCode)))
	if err != nil {
		return nil, fmt.Errorf("snapshot batch opname: %w", err)
	}
	defer rows.Close()
	out := make([]SnapshotBatch, 0)
	for rows.Next() {
		var s SnapshotBatch
		if err := rows.Scan(&s.BatchID, &s.ItemType, &s.ProductID, &s.IngredientID, &s.Quantity, &s.UnitCost); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) UpdateStockCountItemPhysical(ctx context.Context, exec DBTX, itemID string, physical float64, note *string) (float64, error) {
	var delta int64
	var err error
	if note != nil {
		cmd, e := exec.Exec(ctx, `UPDATE inventory.stock_count_items SET physical_qty = $1, note = $2 WHERE id = $3::uuid`, physical, *note, itemID)
		delta, err = cmd.RowsAffected(), e
	} else {
		cmd, e := exec.Exec(ctx, `UPDATE inventory.stock_count_items SET physical_qty = $1 WHERE id = $2::uuid`, physical, itemID)
		delta, err = cmd.RowsAffected(), e
	}
	if err != nil {
		return 0, fmt.Errorf("simpan hitung fisik: %w", err)
	}
	if delta == 0 {
		return 0, ErrNotFound
	}
	return physical, nil
}

func (r *Repository) UpdateStockCountItemQuantities(ctx context.Context, exec DBTX, itemID string, good, damaged, expired float64, note *string) error {
	cmd, err := exec.Exec(ctx, `UPDATE inventory.stock_count_items
		SET good_quantity = $1, damaged_quantity = $2, expired_quantity = $3,
		    physical_qty = $1::numeric + $2::numeric + $3::numeric, note = COALESCE($4, note)
		WHERE id = $5::uuid`, good, damaged, expired, note, itemID)
	if err != nil {
		return fmt.Errorf("simpan hitung fisik: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// OutletCompanyID resolves the owning company of an outlet, used to stamp the
// generated write-off header.
func (r *Repository) OutletCompanyID(ctx context.Context, exec DBTX, outletID int) (int, error) {
	var companyID int
	if err := exec.QueryRow(ctx, `SELECT company_id FROM master.outlets WHERE id = $1`, outletID).Scan(&companyID); err != nil {
		return 0, fmt.Errorf("ambil perusahaan cabang: %w", err)
	}
	return companyID, nil
}

// ItemWeightGram returns the master weight of a product/ingredient for the
// estimated waste weight. Missing weights resolve to zero instead of failing.
func (r *Repository) ItemWeightGram(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) float64 {
	var weight float64
	if itemType == "PRODUCT" && productID != nil {
		_ = exec.QueryRow(ctx, `SELECT COALESCE(weight_gram, 0)::float8 FROM master.products WHERE id = $1`, *productID).Scan(&weight)
	}
	if itemType == "INGREDIENT" && ingredientID != nil {
		_ = exec.QueryRow(ctx, `SELECT COALESCE(weight_gram, 0)::float8 FROM master.ingredients WHERE id = $1`, *ingredientID).Scan(&weight)
	}
	return weight
}

func (r *Repository) SetStockCountStatus(ctx context.Context, exec DBTX, id, status string, approvedBy *string) error {
	query := `UPDATE inventory.stock_counts SET status = $1, updated_at = NOW()`
	args := []any{status, id}
	if status == "DIFFERENCE_FOUND" || status == "RECONCILED" {
		query += `, counted_at = COALESCE(counted_at, NOW())`
	}
	if approvedBy != nil {
		query += `, approved_by_user_id = $3::uuid`
		args = append(args, *approvedBy)
	}
	query += ` WHERE id = $2::uuid`
	if _, err := exec.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("ubah status opname: %w", err)
	}
	return nil
}

// CountVariance is one differing opname line used to seed an adjustment doc.
type CountVariance struct {
	ItemType     string
	ProductID    *int
	IngredientID *int
	BatchID      *string
	VarianceQty  float64
	UnitCost     *float64
}

func (r *Repository) ListCountVariances(ctx context.Context, exec DBTX, countID string) ([]CountVariance, error) {
	rows, err := exec.Query(ctx, `SELECT item_type, product_id, ingredient_id, batch_id::text, variance_qty::float8, unit_cost::float8
		FROM inventory.stock_count_items WHERE stock_count_id = $1::uuid AND variance_qty <> 0`, countID)
	if err != nil {
		return nil, fmt.Errorf("selisih opname: %w", err)
	}
	defer rows.Close()
	out := make([]CountVariance, 0)
	for rows.Next() {
		var v CountVariance
		if err := rows.Scan(&v.ItemType, &v.ProductID, &v.IngredientID, &v.BatchID, &v.VarianceQty, &v.UnitCost); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Adjustments
// ---------------------------------------------------------------------------

const adjustmentSelect = `SELECT a.id::text, a.adjustment_number, a.outlet_id, o.name, a.adjustment_type,
	a.stock_count_id::text, a.status, au.full_name, a.approved_at, a.reason, cu.full_name, a.created_at
	FROM inventory.stock_adjustments a
	JOIN master.outlets o ON o.id = a.outlet_id
	LEFT JOIN iam.users au ON au.id = a.approved_by_user_id
	LEFT JOIN iam.users cu ON cu.id = a.created_by_user_id`

func scanAdjustment(row pgx.Row) (*domain.AdjustmentRow, error) {
	var it domain.AdjustmentRow
	if err := row.Scan(&it.ID, &it.AdjustmentNumber, &it.OutletID, &it.OutletName, &it.AdjustmentType,
		&it.StockCountID, &it.Status, &it.ApprovedByName, &it.ApprovedAt, &it.Reason, &it.CreatedByName, &it.CreatedAt); err != nil {
		return nil, err
	}
	it.Items = []domain.AdjustmentItem{}
	return &it, nil
}

// adjustmentSortColumns is a strict whitelist of pre-approved expressions.
var adjustmentSortColumns = map[string]string{
	"adjustment_number":    "a.adjustment_number",
	"outlet_name":          "o.name",
	"adjustment_type":      "a.adjustment_type",
	"status":               "a.status",
	"approved_at":          "a.approved_at",
	"created_at":           "a.created_at",
	"item_count":           "(SELECT COUNT(*) FROM inventory.stock_adjustment_items ai WHERE ai.stock_adjustment_id = a.id)",
	"total_variance_value": "(SELECT COALESCE(SUM(ai.quantity_delta * COALESCE(ai.unit_cost, 0)), 0) FROM inventory.stock_adjustment_items ai WHERE ai.stock_adjustment_id = a.id)",
	"net_variance_qty":     "(SELECT COALESCE(SUM(ai.quantity_delta), 0) FROM inventory.stock_adjustment_items ai WHERE ai.stock_adjustment_id = a.id)",
}

func adjustmentOrderBy(sortBy, sortDir string) string {
	expr, ok := adjustmentSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY a.created_at DESC, a.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, a.id DESC"
}

func (r *Repository) ListAdjustments(ctx context.Context, f domain.AdjustmentFilter, outletScope *int) ([]domain.AdjustmentRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "a.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "a.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "a.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.AdjustmentType) != "" {
		conditions = append(conditions, "a.adjustment_type = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.AdjustmentType)))
		idx++
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		conditions = append(conditions, "a.created_at::date >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateFrom))
		idx++
	}
	if strings.TrimSpace(f.DateTo) != "" {
		conditions = append(conditions, "a.created_at::date <= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateTo))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(a.adjustment_number ILIKE '%' || "+p+" || '%' OR a.reason ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.stock_adjustments a
		JOIN master.outlets o ON o.id = a.outlet_id
		LEFT JOIN iam.users au ON au.id = a.approved_by_user_id
		LEFT JOIN iam.users cu ON cu.id = a.created_by_user_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count penyesuaian: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	queryArgs := append(append([]any{}, args...), f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	queryArgs = append(queryArgs, (f.Page-1)*f.Limit)
	query := adjustmentSelect + where + adjustmentOrderBy(f.SortBy, f.SortDir) + " LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list penyesuaian: %w", err)
	}
	defer rows.Close()
	items := make([]domain.AdjustmentRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		it, err := scanAdjustment(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *it)
		ids = append(ids, it.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.loadAdjustmentItems(ctx, r.db, items, ids); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) loadAdjustmentItems(ctx context.Context, exec DBTX, items []domain.AdjustmentRow, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := exec.Query(ctx, `SELECT ai.stock_adjustment_id::text, ai.id::text, ai.item_type, ai.product_id, ai.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), ai.batch_id::text, b.batch_number,
		ai.quantity_delta::float8, ai.unit_cost::float8, COALESCE(u.code, ''), ai.note
		FROM inventory.stock_adjustment_items ai
		LEFT JOIN master.products p ON p.id = ai.product_id
		LEFT JOIN master.ingredients i ON i.id = ai.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = ai.batch_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
		WHERE ai.stock_adjustment_id = ANY($1::uuid[]) ORDER BY COALESCE(p.name, i.name)`, ids)
	if err != nil {
		return fmt.Errorf("item penyesuaian: %w", err)
	}
	defer rows.Close()
	byParent := map[string][]domain.AdjustmentItem{}
	for rows.Next() {
		var parent string
		var it domain.AdjustmentItem
		if err := rows.Scan(&parent, &it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.BatchID, &it.BatchNumber, &it.QuantityDelta, &it.UnitCost, &it.UnitCode, &it.Note); err != nil {
			return err
		}
		byParent[parent] = append(byParent[parent], it)
	}
	for i := range items {
		list := byParent[items[i].ID]
		if list == nil {
			list = []domain.AdjustmentItem{}
		}
		items[i].Items = list
		totalValue := 0.0
		sums := map[string]float64{}
		for _, it := range list {
			unitCost := 0.0
			if it.UnitCost != nil {
				unitCost = *it.UnitCost
			}
			totalValue += it.QuantityDelta * unitCost
			unit := it.UnitCode
			if unit == "" {
				unit = "-"
			}
			sums[unit] += it.QuantityDelta
		}
		summaryText, surplus, deficit, net := buildUnitVariance(sums)
		items[i].ItemCount = int64(len(list))
		items[i].TotalVarianceValue = roundQty(totalValue)
		items[i].UnitVarianceSummary = summaryText
		items[i].SurplusQty = surplus
		items[i].DeficitQty = deficit
		items[i].NetVarianceQty = net
	}
	return rows.Err()
}

func (r *Repository) GetAdjustment(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.AdjustmentRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := adjustmentSelect + " WHERE a.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF a"
	}
	it, err := scanAdjustment(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil penyesuaian: %w", err)
	}
	list := []domain.AdjustmentRow{*it}
	if err := r.loadAdjustmentItems(ctx, exec, list, []string{id}); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (r *Repository) InsertAdjustment(ctx context.Context, exec DBTX, number string, outletID int, adjustmentType string, stockCountID *string, reason string, createdBy string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_adjustments
		(adjustment_number, outlet_id, adjustment_type, stock_count_id, status, reason, created_by_user_id)
		VALUES ($1, $2, $3, $4::uuid, 'DRAFT', $5, $6::uuid) RETURNING id::text`,
		number, outletID, adjustmentType, stockCountID, reason, createdBy).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat penyesuaian: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertAdjustmentItem(ctx context.Context, exec DBTX, adjustmentID, itemType string, productID, ingredientID *int, batchID *string, delta float64, unitCost *float64, note *string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_adjustment_items
		(stock_adjustment_id, item_type, product_id, ingredient_id, batch_id, quantity_delta, unit_cost, note)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $7, $8)`,
		adjustmentID, itemType, productID, ingredientID, batchID, delta, unitCost, note)
	if err != nil {
		return fmt.Errorf("simpan item penyesuaian: %w", err)
	}
	return nil
}

func (r *Repository) SetAdjustmentPosted(ctx context.Context, exec DBTX, id, approvedBy string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_adjustments
		SET status = 'POSTED', approved_by_user_id = $1::uuid, approved_at = NOW(), updated_at = NOW()
		WHERE id = $2::uuid`, approvedBy, id)
	if err != nil {
		return fmt.Errorf("posting penyesuaian: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Valuation report & cost adjustments
// ---------------------------------------------------------------------------

// CountStockCount returns the number of snapshot lines for a session.
func (r *Repository) CountStockCountItems(ctx context.Context, exec DBTX, countID string) (int64, error) {
	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.stock_count_items WHERE stock_count_id = $1::uuid`, countID).Scan(&total); err != nil {
		return 0, fmt.Errorf("hitung item opname: %w", err)
	}
	return total, nil
}

// CountAdjustmentItems returns the number of lines for an adjustment document.
func (r *Repository) CountAdjustmentItems(ctx context.Context, exec DBTX, adjustmentID string) (int64, error) {
	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.stock_adjustment_items WHERE stock_adjustment_id = $1::uuid`, adjustmentID).Scan(&total); err != nil {
		return 0, fmt.Errorf("hitung item penyesuaian: %w", err)
	}
	return total, nil
}

// GetAdjustmentItem locks one adjustment line before it is posted.
func (r *Repository) GetAdjustmentItem(ctx context.Context, exec DBTX, id string) (*domain.AdjustmentItem, error) {
	var it domain.AdjustmentItem
	err := exec.QueryRow(ctx, `SELECT id::text, item_type, product_id, ingredient_id, batch_id::text,
		quantity_delta::float8, unit_cost::float8, note
		FROM inventory.stock_adjustment_items WHERE id = $1::uuid FOR UPDATE`, id).
		Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.BatchID, &it.QuantityDelta, &it.UnitCost, &it.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil item penyesuaian: %w", err)
	}
	return &it, nil
}
