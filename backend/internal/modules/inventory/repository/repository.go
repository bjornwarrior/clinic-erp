package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var (
	ErrNotFound          = errors.New("data inventory tidak ditemukan")
	ErrDuplicate         = errors.New("data inventory sudah terdaftar (duplikat)")
	ErrInsufficientStock = errors.New("stok tersedia tidak mencukupi")
	ErrInvalidState      = errors.New("status dokumen tidak mengizinkan aksi ini")
	// ErrInsufficientDeviceUnits is raised when the source outlet cannot cover
	// the requested perangkat units with spec-matching spare units.
	ErrInsufficientDeviceUnits = errors.New("Unit perangkat dengan spesifikasi sesuai tidak mencukupi di cabang sumber")
	// ErrInvalidDeviceUnit is raised when an explicitly picked perangkat unit
	// is not available at the source outlet or is already locked by a transfer.
	ErrInvalidDeviceUnit = errors.New("Unit perangkat terpilih tidak tersedia di cabang sumber atau sudah dikunci transfer lain")
)

// DBTX is the minimal executor contract so stock balances, ledger entries, and
// audit rows can be committed inside one transaction.
type DBTX = dbtx.DBTX

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

// DB exposes the pool through the DBTX contract so read paths share the same
// repository helpers used inside transactions.
func (r *Repository) DB() DBTX { return r.db }

func (r *Repository) ListStocks(ctx context.Context, f domain.StockFilter, outletScope *int) ([]domain.StockRow, int64, error) {
	conditions := []string{"s.is_active = true"}
	var args []any
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "s.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "s.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.ItemType) != "" {
		conditions = append(conditions, "s.item_type = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.ItemType))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	if f.LowStock {
		conditions = append(conditions, "s.available_quantity <= GREATEST(s.reorder_point, COALESCE(p.min_stock_alert, i.min_stock_alert, 0))")
	}
	if condition := expiryUrgencyCondition(f.ExpiryUrgency, true); condition != "" {
		conditions = append(conditions, condition)
	}

	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.product_stocks s
JOIN master.outlets o ON o.id = s.outlet_id
LEFT JOIN master.products p ON p.id = s.product_id
LEFT JOIN master.ingredients i ON i.id = s.ingredient_id
LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)`

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+base+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count stocks: %w", err)
	}

	inner := `SELECT s.id::text, s.item_type, s.product_id, s.ingredient_id,
		COALESCE(p.sku, i.code) AS item_code, COALESCE(p.name, i.name) AS item_name,
		s.outlet_id, o.name AS outlet_name, s.location_code,
		s.quantity::float8 AS quantity, s.reserved_quantity::float8 AS reserved_quantity,
		s.available_quantity::float8 AS available_quantity,
		` + unavailableBatchExpression("s", "s") + ` AS unavailable_batch_qty,
		GREATEST(0, s.quantity - s.reserved_quantity - (` + unavailableBatchExpression("s", "s") + `))::float8 AS effective_available_quantity,
		s.reorder_point::float8 AS reorder_point,
		COALESCE(p.min_stock_alert, i.min_stock_alert, 0)::float8 AS min_stock_alert,
		(s.available_quantity <= GREATEST(s.reorder_point, COALESCE(p.min_stock_alert, i.min_stock_alert, 0))) AS is_low_stock,
		(SELECT MIN(b.expiry_date)::text FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS nearest_expiry,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS expired_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + 30
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS critical_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date > CURRENT_DATE + 30 AND b.expiry_date <= CURRENT_DATE + 90
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS near_batch_count,
		COALESCE(u.code, '') AS unit_code, COALESCE(u.name, '') AS unit_name,
		COALESCE(p.unit_id, i.unit_id) AS base_unit_id
		` + base + ` ` + where

	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	priorityExpr := `CASE
		WHEN q.available_quantity <= 0 OR q.quantity <= 0 THEN 1
		WHEN q.expired_batch_count > 0 THEN 2
		WHEN q.critical_batch_count > 0 THEN 3
		WHEN q.reorder_point > 0 AND q.available_quantity <= q.reorder_point THEN 4
		WHEN q.near_batch_count > 0 THEN 5
		ELSE 6 END`
	query := `SELECT q.*, ` + priorityExpr + ` AS status_priority FROM (` + inner + `) q ORDER BY ` +
		stockOrderClause(f, true) + fmt.Sprintf(" LIMIT %s OFFSET %s", limitIdx, offsetIdx)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list stocks: %w", err)
	}
	defer rows.Close()

	items := make([]domain.StockRow, 0)
	for rows.Next() {
		var it domain.StockRow
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.LocationCode, &it.Quantity, &it.ReservedQty, &it.AvailableQty,
			&it.UnavailableBatchQty, &it.EffectiveAvailableQty,
			&it.ReorderPoint, &it.MinStockAlert, &it.IsLowStock, &it.NearestExpiry, &it.BatchCount,
			&it.ExpiredBatchCount, &it.CriticalBatchCount, &it.NearBatchCount, &it.UnitCode, &it.UnitName,
			&it.BaseUnitID, &it.StatusPriority); err != nil {
			return nil, 0, err
		}
		applyStockStatus(&it)
		it.Batches = []domain.StockBatch{}
		it.OutletBreakdowns = []domain.StockOutletBreakdown{}
		items = append(items, it)
	}
	if err := r.loadStockBatches(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, rows.Err()
}

// unavailableBatchExpression returns the SQL that computes the quantity held in
// quarantined or expired batches, net of the active reservations already tied to
// those batches (so the same units are never deducted twice from Real ATP).
func unavailableBatchExpression(stockAlias, reservationAlias string) string {
	return `GREATEST(0,
		COALESCE((SELECT SUM(bs.quantity) FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = ` + stockAlias + `.outlet_id AND bs.quantity > 0
			  AND (b.is_active = false OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))
			  AND ((` + stockAlias + `.product_id IS NOT NULL AND b.product_id = ` + stockAlias + `.product_id)
			       OR (` + stockAlias + `.ingredient_id IS NOT NULL AND b.ingredient_id = ` + stockAlias + `.ingredient_id))), 0)
		- COALESCE((SELECT SUM(r.quantity) FROM inventory.stock_reservations r
			JOIN inventory.item_batches b ON b.id = r.batch_id
			WHERE r.status = 'ACTIVE' AND r.batch_id IS NOT NULL AND r.outlet_id = ` + reservationAlias + `.outlet_id
			  AND (b.is_active = false OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))
			  AND ((` + stockAlias + `.product_id IS NOT NULL AND r.product_id = ` + stockAlias + `.product_id)
			       OR (` + stockAlias + `.ingredient_id IS NOT NULL AND r.ingredient_id = ` + stockAlias + `.ingredient_id))), 0))`
}

// expiryUrgencyCondition builds a whitelisted EXISTS predicate for the
// expiry_urgency filter. Invalid values are ignored (no predicate).
func expiryUrgencyCondition(value string, scopedToOutlet bool) string {
	scope := ""
	if scopedToOutlet {
		scope = " AND bs.outlet_id = s.outlet_id"
	}
	base := `EXISTS (SELECT 1 FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		WHERE bs.quantity > 0 AND b.is_active = true` + scope + `
		  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
		       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))
		  AND `
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "EXPIRED":
		return base + "b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE)"
	case "CRITICAL_30":
		return base + "b.expiry_date IS NOT NULL AND b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + 30)"
	case "WARNING_60":
		return base + "b.expiry_date IS NOT NULL AND b.expiry_date > CURRENT_DATE + 30 AND b.expiry_date <= CURRENT_DATE + 60)"
	case "NOTICE_90":
		return base + "b.expiry_date IS NOT NULL AND b.expiry_date > CURRENT_DATE + 60 AND b.expiry_date <= CURRENT_DATE + 90)"
	case "SAFE_OR_NONE":
		return "NOT " + base + "b.expiry_date IS NOT NULL AND b.expiry_date <= CURRENT_DATE + 90)"
	default:
		return ""
	}
}

// stockOrderClause applies the strict sort whitelist. The default order keeps
// the most urgent statuses first; expiry columns always push NULLS LAST.
func stockOrderClause(f domain.StockFilter, includeOutlet bool) string {
	sorts := map[string]string{
		"item_name":           "item_name",
		"item_type":           "item_type",
		"quantity":            "quantity",
		"available_quantity":  "available_quantity",
		"reorder_point":       "reorder_point",
		"nearest_expiry_date": "nearest_expiry",
		"batch_count":         "batch_count",
		"status_priority":     "status_priority",
	}
	if includeOutlet {
		sorts["outlet_name"] = "outlet_name"
	}
	col, ok := sorts[strings.ToLower(strings.TrimSpace(f.SortBy))]
	if !ok {
		return "status_priority ASC, nearest_expiry ASC NULLS LAST, item_name ASC"
	}
	dir := "ASC"
	dirValue := strings.TrimSpace(f.SortDir)
	if dirValue == "" {
		dirValue = strings.TrimSpace(f.SortOrder)
	}
	if strings.EqualFold(dirValue, "desc") {
		dir = "DESC"
	}
	if col == "status_priority" {
		// Sorted by the computed alias, not a column of the inner subquery.
		return fmt.Sprintf("%s %s", col, dir)
	}
	return fmt.Sprintf("q.%s %s NULLS LAST", col, dir)
}

func applyStockStatus(it *domain.StockRow) {
	it.SecondaryStatusNote = nil
	switch it.StatusPriority {
	case 1:
		it.StatusCode = "OUT_OF_STOCK"
		it.StatusLabel = "Stok Habis"
	case 2:
		it.StatusCode = "HAS_EXPIRED"
		it.StatusLabel = "Ada Batch Kedaluwarsa"
	case 3:
		it.StatusCode = "CRITICAL_EXPIRY"
		it.StatusLabel = "Batch Kritis ED"
	case 4:
		it.StatusCode = "LOW_STOCK"
		it.StatusLabel = "Stok Menipis"
	case 5:
		it.StatusCode = "NEAR_EXPIRY"
		it.StatusLabel = "Mendekati ED"
	default:
		it.StatusCode = "SAFE"
		it.StatusLabel = "Aman"
		it.StatusPriority = 6
	}
	// The most urgent status wins; a lower-priority condition (low stock) is
	// surfaced as a tooltip instead of a second badge.
	if it.StatusPriority != 4 && it.ReorderPoint > 0 && it.AvailableQty <= it.ReorderPoint {
		note := "Stok juga di bawah batas minimum"
		it.SecondaryStatusNote = &note
	}
}

// loadStockBatches attaches the active FEFO-ordered lots for each stock row.
func (r *Repository) loadStockBatches(ctx context.Context, items []domain.StockRow) error {
	if len(items) == 0 {
		return nil
	}
	outletSet := map[int]struct{}{}
	productSet := map[int]struct{}{}
	ingredientSet := map[int]struct{}{}
	for _, it := range items {
		outletSet[it.OutletID] = struct{}{}
		if it.ProductID != nil {
			productSet[*it.ProductID] = struct{}{}
		}
		if it.IngredientID != nil {
			ingredientSet[*it.IngredientID] = struct{}{}
		}
	}
	outlets := keysToSlice(outletSet)
	products := keysToSlice(productSet)
	ingredients := keysToSlice(ingredientSet)

	rows, err := r.db.Query(ctx, `SELECT bs.outlet_id, b.item_type, b.product_id, b.ingredient_id,
		b.id::text, b.batch_number, bs.quantity::float8, b.expiry_date::text,
		CASE WHEN b.expiry_date IS NULL THEN 'NO_EXPIRY'
		     WHEN b.expiry_date < CURRENT_DATE THEN 'EXPIRED'
		     WHEN b.expiry_date <= CURRENT_DATE + 30 THEN 'CRITICAL'
		     WHEN b.expiry_date <= CURRENT_DATE + 60 THEN 'WARNING'
		     WHEN b.expiry_date <= CURRENT_DATE + 90 THEN 'NEAR'
		     ELSE 'SAFE' END
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		WHERE bs.quantity > 0 AND b.is_active = true
		  AND bs.outlet_id = ANY($1::int[])
		  AND (b.product_id = ANY($2::int[]) OR b.ingredient_id = ANY($3::int[]))
		ORDER BY b.expiry_date ASC NULLS LAST, b.created_at ASC`,
		int32Slice(outlets), int32Slice(products), int32Slice(ingredients))
	if err != nil {
		return fmt.Errorf("load stock batches: %w", err)
	}
	defer rows.Close()

	type key struct {
		itemType string
		itemID   int
		outletID int
	}
	batches := map[key][]domain.StockBatch{}
	for rows.Next() {
		var outletID int
		var itemType string
		var productID, ingredientID *int
		var batchID, batchNumber, expiryStatus string
		var qty float64
		var expiryDate *string
		if err := rows.Scan(&outletID, &itemType, &productID, &ingredientID, &batchID, &batchNumber, &qty, &expiryDate, &expiryStatus); err != nil {
			return err
		}
		itemID := 0
		if productID != nil {
			itemID = *productID
		} else if ingredientID != nil {
			itemID = *ingredientID
		}
		k := key{itemType: itemType, itemID: itemID, outletID: outletID}
		batches[k] = append(batches[k], domain.StockBatch{
			BatchID: batchID, BatchNumber: batchNumber, Quantity: qty,
			ExpiryDate: expiryDate, ExpiryStatus: expiryStatus, Priority: len(batches[k]) + 1,
		})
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
		k := key{itemType: items[i].ItemType, itemID: itemID, outletID: items[i].OutletID}
		if list, ok := batches[k]; ok {
			items[i].Batches = list
		}
	}
	return nil
}

// ListConsolidatedStocks aggregates every outlet into one row per unique item.
func (r *Repository) ListConsolidatedStocks(ctx context.Context, f domain.StockFilter) ([]domain.StockRow, int64, error) {
	conditions := []string{"s.is_active = true"}
	var args []any
	idx := 1
	if strings.TrimSpace(f.ItemType) != "" {
		conditions = append(conditions, "s.item_type = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.ItemType))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	if condition := expiryUrgencyCondition(f.ExpiryUrgency, false); condition != "" {
		conditions = append(conditions, condition)
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.product_stocks s
LEFT JOIN master.products p ON p.id = s.product_id
LEFT JOIN master.ingredients i ON i.id = s.ingredient_id
LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)`

	groupBy := " GROUP BY s.item_type, s.product_id, s.ingredient_id, p.sku, i.code, p.name, i.name, u.code, u.name, p.unit_id, i.unit_id"
	having := ""
	if f.LowStock {
		having = " HAVING SUM(s.available_quantity) <= SUM(GREATEST(s.reorder_point, COALESCE(p.min_stock_alert, i.min_stock_alert, 0)))"
	}

	countQuery := `SELECT COUNT(*) FROM (SELECT s.item_type ` + base + ` ` + where + groupBy + having + `) x`
	var total int64
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count consolidated stocks: %w", err)
	}

	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	inner := `SELECT 'CONS-' || s.item_type || '-' || COALESCE(s.product_id, s.ingredient_id)::text AS id,
		s.item_type, s.product_id, s.ingredient_id,
		COALESCE(p.sku, i.code) AS item_code, COALESCE(p.name, i.name) AS item_name,
		0 AS outlet_id, ''::text AS outlet_name, 'ALL'::text AS location_code,
		SUM(s.quantity)::float8 AS quantity, SUM(s.reserved_quantity)::float8 AS reserved_quantity,
		SUM(s.available_quantity)::float8 AS available_quantity,
		SUM(` + unavailableBatchExpression("s", "s") + `)::float8 AS unavailable_batch_qty,
		SUM(GREATEST(0, s.quantity - s.reserved_quantity - (` + unavailableBatchExpression("s", "s") + `)))::float8 AS effective_available_quantity,
		SUM(s.reorder_point)::float8 AS reorder_point,
		SUM(COALESCE(p.min_stock_alert, i.min_stock_alert, 0))::float8 AS min_stock_alert,
		(SUM(s.available_quantity) <= SUM(GREATEST(s.reorder_point, COALESCE(p.min_stock_alert, i.min_stock_alert, 0)))) AS is_low_stock,
		(SELECT MIN(b.expiry_date)::text FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS nearest_expiry,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS expired_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + 30
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS critical_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date > CURRENT_DATE + 30 AND b.expiry_date <= CURRENT_DATE + 90
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS near_batch_count,
		COALESCE(u.code, '') AS unit_code, COALESCE(u.name, '') AS unit_name,
		COALESCE(p.unit_id, i.unit_id) AS base_unit_id
		` + base + ` ` + where + groupBy + having

	priorityExpr := `CASE
		WHEN q.available_quantity <= 0 OR q.quantity <= 0 THEN 1
		WHEN q.expired_batch_count > 0 THEN 2
		WHEN q.critical_batch_count > 0 THEN 3
		WHEN q.reorder_point > 0 AND q.available_quantity <= q.reorder_point THEN 4
		WHEN q.near_batch_count > 0 THEN 5
		ELSE 6 END`
	query := `SELECT q.*, ` + priorityExpr + ` AS status_priority FROM (` + inner + `) q ORDER BY ` +
		stockOrderClause(f, false) + fmt.Sprintf(" LIMIT %s OFFSET %s", limitIdx, offsetIdx)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list consolidated stocks: %w", err)
	}
	defer rows.Close()
	items := make([]domain.StockRow, 0)
	for rows.Next() {
		var it domain.StockRow
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.LocationCode, &it.Quantity, &it.ReservedQty, &it.AvailableQty,
			&it.UnavailableBatchQty, &it.EffectiveAvailableQty,
			&it.ReorderPoint, &it.MinStockAlert, &it.IsLowStock, &it.NearestExpiry, &it.BatchCount,
			&it.ExpiredBatchCount, &it.CriticalBatchCount, &it.NearBatchCount, &it.UnitCode, &it.UnitName,
			&it.BaseUnitID, &it.StatusPriority); err != nil {
			return nil, 0, err
		}
		applyStockStatus(&it)
		it.Consolidated = true
		it.Batches = []domain.StockBatch{}
		it.OutletBreakdowns = []domain.StockOutletBreakdown{}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.loadOutletBreakdowns(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) loadOutletBreakdowns(ctx context.Context, items []domain.StockRow) error {
	if len(items) == 0 {
		return nil
	}
	productSet := map[int]struct{}{}
	ingredientSet := map[int]struct{}{}
	for _, it := range items {
		if it.ProductID != nil {
			productSet[*it.ProductID] = struct{}{}
		}
		if it.IngredientID != nil {
			ingredientSet[*it.IngredientID] = struct{}{}
		}
	}
	rows, err := r.db.Query(ctx, `SELECT s.id::text, s.item_type, s.product_id, s.ingredient_id,
		s.outlet_id, o.name, s.location_code,
		s.quantity::float8, s.reserved_quantity::float8, s.available_quantity::float8,
		`+unavailableBatchExpression("s", "s")+`::float8,
		GREATEST(0, s.quantity - s.reserved_quantity - (`+unavailableBatchExpression("s", "s")+`))::float8,
		s.reorder_point::float8, COALESCE(p.min_stock_alert, i.min_stock_alert, 0)::float8,
		(s.available_quantity <= GREATEST(s.reorder_point, COALESCE(p.min_stock_alert, i.min_stock_alert, 0))) AS is_low_stock,
		(SELECT MIN(b.expiry_date)::text FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS nearest_expiry,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS expired_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + 30
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS critical_batch_count,
		(SELECT COUNT(*)::int FROM inventory.batch_stocks bs
			JOIN inventory.item_batches b ON b.id = bs.batch_id
			WHERE bs.outlet_id = s.outlet_id AND bs.quantity > 0 AND b.is_active = true
			  AND b.expiry_date IS NOT NULL AND b.expiry_date > CURRENT_DATE + 30 AND b.expiry_date <= CURRENT_DATE + 90
			  AND ((s.product_id IS NOT NULL AND b.product_id = s.product_id)
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS near_batch_count
		FROM inventory.product_stocks s
		JOIN master.outlets o ON o.id = s.outlet_id
		LEFT JOIN master.products p ON p.id = s.product_id
		LEFT JOIN master.ingredients i ON i.id = s.ingredient_id
		WHERE s.is_active = true
		  AND (s.product_id = ANY($1::int[]) OR s.ingredient_id = ANY($2::int[]))
		ORDER BY o.name ASC, s.location_code ASC`,
		int32Slice(keysToSlice(productSet)), int32Slice(keysToSlice(ingredientSet)))
	if err != nil {
		return fmt.Errorf("load outlet breakdowns: %w", err)
	}
	defer rows.Close()

	type key struct {
		itemType string
		itemID   int
	}
	grouped := map[key][]domain.StockOutletBreakdown{}
	for rows.Next() {
		var b domain.StockOutletBreakdown
		var itemType string
		var productID, ingredientID *int
		if err := rows.Scan(&b.StockID, &itemType, &productID, &ingredientID,
			&b.OutletID, &b.OutletName, &b.LocationCode, &b.Quantity, &b.ReservedQty, &b.AvailableQty,
			&b.UnavailableBatchQty, &b.EffectiveAvailableQty,
			&b.ReorderPoint, &b.MinStockAlert, &b.IsLowStock, &b.NearestExpiry, &b.BatchCount,
			&b.ExpiredBatchCount, &b.CriticalBatchCount, &b.NearBatchCount); err != nil {
			return err
		}
		itemID := 0
		if productID != nil {
			itemID = *productID
		} else if ingredientID != nil {
			itemID = *ingredientID
		}
		k := key{itemType: itemType, itemID: itemID}
		grouped[k] = append(grouped[k], b)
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
		k := key{itemType: items[i].ItemType, itemID: itemID}
		if list, ok := grouped[k]; ok {
			items[i].OutletBreakdowns = list
		}
	}
	return nil
}

func keysToSlice(set map[int]struct{}) []int {
	out := make([]int, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

func int32Slice(in []int) []int32 {
	out := make([]int32, 0, len(in))
	for _, v := range in {
		out = append(out, int32(v))
	}
	if len(out) == 0 {
		// Guard ANY() against an empty array while still matching nothing.
		return []int32{-1}
	}
	return out
}

func (r *Repository) ListBatches(ctx context.Context, f domain.BatchFilter, outletScope *int) ([]domain.BatchRow, int64, error) {
	conditions := []string{"1=1"}
	var args []any
	idx := 1
	if !f.IncludeInactive {
		conditions = append(conditions, "b.is_active = true")
	}
	if f.OutletID != nil {
		conditions = append(conditions, "bs.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "bs.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.ItemType) != "" {
		conditions = append(conditions, "b.item_type = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.ItemType))
		idx++
	}
	if f.ProductID != nil {
		conditions = append(conditions, "b.product_id = $"+strconv.Itoa(idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.IngredientID != nil {
		conditions = append(conditions, "b.ingredient_id = $"+strconv.Itoa(idx))
		args = append(args, *f.IngredientID)
		idx++
	}
	switch strings.ToUpper(strings.TrimSpace(f.ExpiryStatus)) {
	case "EXPIRED":
		conditions = append(conditions, "b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE")
	case "CRITICAL":
		conditions = append(conditions, "b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + 30")
	case "WARNING":
		conditions = append(conditions, "b.expiry_date > CURRENT_DATE + 30 AND b.expiry_date <= CURRENT_DATE + 60")
	case "NEAR":
		conditions = append(conditions, "b.expiry_date > CURRENT_DATE + 60 AND b.expiry_date <= CURRENT_DATE + 90")
	case "SAFE":
		conditions = append(conditions, "(b.expiry_date IS NULL OR b.expiry_date > CURRENT_DATE + 90)")
	case "NO_EXPIRY":
		conditions = append(conditions, "b.expiry_date IS NULL")
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%' OR b.batch_number ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.item_batches b
JOIN inventory.batch_stocks bs ON bs.batch_id = b.id
JOIN master.outlets o ON o.id = bs.outlet_id
LEFT JOIN master.products p ON p.id = b.product_id
LEFT JOIN master.ingredients i ON i.id = b.ingredient_id
LEFT JOIN master.vendors v ON v.id = b.supplier_id`

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+base+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count batches: %w", err)
	}

	sorts := map[string]string{
		"item_name":    "COALESCE(p.name, i.name)",
		"batch_number": "b.batch_number",
		"expiry_date":  "b.expiry_date",
		"quantity":     "bs.quantity",
	}
	sortCol := "b.expiry_date"
	if v, ok := sorts[f.SortBy]; ok {
		sortCol = v
	}
	dir := "ASC"
	if strings.EqualFold(f.SortOrder, "desc") {
		dir = "DESC"
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	query := `SELECT b.id::text, b.item_type, b.product_id, b.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), b.batch_number,
		b.supplier_id, v.name, b.manufactured_date::text, b.expiry_date::text,
		bs.initial_quantity::float8, b.initial_quantity::float8, bs.quantity::float8, bs.outlet_id, o.name, b.is_active,
		CASE WHEN b.expiry_date IS NULL THEN NULL ELSE (b.expiry_date - CURRENT_DATE) END,
		CASE WHEN b.expiry_date IS NULL THEN 'NO_EXPIRY'
		     WHEN b.expiry_date < CURRENT_DATE THEN 'EXPIRED'
		     WHEN b.expiry_date <= CURRENT_DATE + 30 THEN 'CRITICAL'
		     WHEN b.expiry_date <= CURRENT_DATE + 60 THEN 'WARNING'
		     WHEN b.expiry_date <= CURRENT_DATE + 90 THEN 'NEAR'
		     ELSE 'SAFE' END
		` + base + ` ` + where + fmt.Sprintf(" ORDER BY %s %s NULLS LAST, b.batch_number ASC LIMIT %s OFFSET %s", sortCol, dir, limitIdx, offsetIdx)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list batches: %w", err)
	}
	defer rows.Close()
	items := make([]domain.BatchRow, 0)
	for rows.Next() {
		var it domain.BatchRow
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.BatchNumber, &it.SupplierID, &it.SupplierName, &it.ManufacturedDate, &it.ExpiryDate,
			&it.InitialQuantity, &it.GlobalInitialQuantity, &it.Quantity, &it.OutletID, &it.OutletName, &it.IsActive,
			&it.DaysToExpiry, &it.ExpiryStatus); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func (r *Repository) ListMovements(ctx context.Context, f domain.MovementFilter, outletScope *int) ([]domain.MovementRow, int64, error) {
	conditions := []string{"1=1"}
	var args []any
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "m.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "m.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.MovementType) != "" {
		conditions = append(conditions, "m.movement_type = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.MovementType))
		idx++
	}
	if itemType := strings.ToUpper(strings.TrimSpace(f.ItemType)); itemType != "" {
		conditions = append(conditions, "EXISTS (SELECT 1 FROM inventory.stock_movement_details md WHERE md.stock_movement_id = m.id AND md.item_type = $"+strconv.Itoa(idx)+")")
		args = append(args, itemType)
		idx++
	}
	if strings.TrimSpace(f.StartDate) != "" {
		conditions = append(conditions, "m.posted_at >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.StartDate))
		idx++
	}
	if strings.TrimSpace(f.EndDate) != "" {
		conditions = append(conditions, "m.posted_at < ($"+strconv.Itoa(idx)+"::date + INTERVAL '1 day')")
		args = append(args, strings.TrimSpace(f.EndDate))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(m.movement_number ILIKE '%' || "+p+" || '%' OR m.reference_number ILIKE '%' || "+p+" || '%' OR m.notes ILIKE '%' || "+p+" || '%' OR EXISTS (SELECT 1 FROM inventory.stock_movement_details md LEFT JOIN master.devices dv ON dv.id = md.device_id WHERE md.stock_movement_id = m.id AND (dv.device_code ILIKE '%' || "+p+" || '%' OR dv.device_name ILIKE '%' || "+p+" || '%' OR dv.serial_number ILIKE '%' || "+p+" || '%')))")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.stock_movements m
JOIN master.outlets o ON o.id = m.outlet_id
LEFT JOIN iam.users u ON u.id = m.created_by_user_id`

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+base+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count movements: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	query := `SELECT m.id::text, m.movement_number, m.idempotency_key, m.outlet_id, o.name,
		m.movement_type, m.source_document_type, m.reference_number, m.created_by_user_id::text, u.full_name,
		m.posted_at, m.notes ` + base + ` ` + where + fmt.Sprintf(" ORDER BY m.posted_at DESC, m.id DESC LIMIT %s OFFSET %s", limitIdx, offsetIdx)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list movements: %w", err)
	}
	defer rows.Close()
	items := make([]domain.MovementRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var it domain.MovementRow
		if err := rows.Scan(&it.ID, &it.MovementNumber, &it.IdempotencyKey, &it.OutletID, &it.OutletName,
			&it.MovementType, &it.SourceDocumentType, &it.ReferenceNumber, &it.CreatedByUserID, &it.CreatedByName,
			&it.PostedAt, &it.Notes); err != nil {
			return nil, 0, err
		}
		it.Details = []domain.MovementDetail{}
		items = append(items, it)
		ids = append(ids, it.ID)
	}
	if len(ids) == 0 {
		return items, total, nil
	}
	details, err := r.listMovementDetails(ctx, r.db, ids)
	if err != nil {
		return nil, 0, err
	}
	byMovement := make(map[string][]domain.MovementDetail)
	for _, d := range details {
		byMovement[d.movementID] = append(byMovement[d.movementID], d.detail)
	}
	for i := range items {
		if d, ok := byMovement[items[i].ID]; ok {
			items[i].Details = d
		}
	}
	return items, total, rows.Err()
}

type movementDetailRow struct {
	movementID string
	detail     domain.MovementDetail
}

func (r *Repository) listMovementDetails(ctx context.Context, exec DBTX, movementIDs []string) ([]movementDetailRow, error) {
	rows, err := exec.Query(ctx, `SELECT d.stock_movement_id::text, d.id::text, d.item_type, d.product_id, d.ingredient_id,
		COALESCE(p.sku, i.code, dv.device_code), COALESCE(p.name, i.name, dv.device_name), d.quantity::float8, d.unit_cost::float8,
		d.batch_id::text, b.batch_number, b.expiry_date::text,
		d.device_id, dv.device_code, dv.device_name, dv.device_type, dv.serial_number, rm.name
		FROM inventory.stock_movement_details d
		LEFT JOIN master.products p ON p.id = d.product_id
		LEFT JOIN master.ingredients i ON i.id = d.ingredient_id
		LEFT JOIN master.devices dv ON dv.id = d.device_id
		LEFT JOIN master.rooms rm ON rm.id = dv.room_id
		LEFT JOIN inventory.item_batches b ON b.id = d.batch_id
		WHERE d.stock_movement_id = ANY($1::uuid[])
		ORDER BY d.created_at ASC, d.id ASC`, movementIDs)
	if err != nil {
		return nil, fmt.Errorf("list movement details: %w", err)
	}
	defer rows.Close()
	out := make([]movementDetailRow, 0)
	for rows.Next() {
		var mvID string
		var d domain.MovementDetail
		if err := rows.Scan(&mvID, &d.ID, &d.ItemType, &d.ProductID, &d.IngredientID, &d.ItemCode, &d.ItemName,
			&d.Quantity, &d.UnitCost, &d.BatchID, &d.BatchNumber, &d.ExpiryDate,
			&d.DeviceID, &d.DeviceCode, &d.DeviceName, &d.DeviceType, &d.SerialNumber, &d.RoomName); err != nil {
			return nil, err
		}
		out = append(out, movementDetailRow{movementID: mvID, detail: d})
	}
	return out, rows.Err()
}

func (r *Repository) GetMovement(ctx context.Context, exec DBTX, id string) (*domain.MovementRow, error) {
	if exec == nil {
		exec = r.db
	}
	var it domain.MovementRow
	err := exec.QueryRow(ctx, `SELECT m.id::text, m.movement_number, m.idempotency_key, m.outlet_id, o.name,
		m.movement_type, m.source_document_type, m.reference_number, m.created_by_user_id::text, u.full_name,
		m.posted_at, m.notes
		FROM inventory.stock_movements m
		JOIN master.outlets o ON o.id = m.outlet_id
		LEFT JOIN iam.users u ON u.id = m.created_by_user_id
		WHERE m.id = $1::uuid`, id).Scan(&it.ID, &it.MovementNumber, &it.IdempotencyKey, &it.OutletID, &it.OutletName,
		&it.MovementType, &it.SourceDocumentType, &it.ReferenceNumber, &it.CreatedByUserID, &it.CreatedByName,
		&it.PostedAt, &it.Notes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get movement: %w", err)
	}
	details, err := r.listMovementDetails(ctx, exec, []string{id})
	if err != nil {
		return nil, err
	}
	it.Details = make([]domain.MovementDetail, 0, len(details))
	for _, d := range details {
		it.Details = append(it.Details, d.detail)
	}
	return &it, nil
}

func (r *Repository) FindMovementByIdempotencyKey(ctx context.Context, exec DBTX, key string) (string, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM inventory.stock_movements WHERE idempotency_key = $1`, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find movement by idempotency: %w", err)
	}
	return id, nil
}

// Audit payloads are free-form JSONB. These expressions resolve the
// human-readable identifiers recorded by the services so the Audit Inventory
// page can render document/batch badges and an item title without opening the
// raw payload. The COALESCE chain also keeps legacy rows readable when only the
// entity-specific key (transfer_number, count_number, ...) was stored.
const (
	auditDocumentExpr = `NULLIF(COALESCE(
		a.new_values->>'document_number', a.old_values->>'document_number',
		a.new_values->>'transfer_number', a.old_values->>'transfer_number',
		a.new_values->>'count_number', a.old_values->>'count_number',
		a.new_values->>'adjustment_number', a.old_values->>'adjustment_number',
		a.new_values->>'movement_number', a.old_values->>'movement_number',
		a.new_values->>'reference_number', a.old_values->>'reference_number',
		a.new_values->>'serial_number', a.old_values->>'serial_number'
	), '')`
	auditBatchExpr = `NULLIF(COALESCE(
		a.new_values->>'batch_number', a.old_values->>'batch_number'
	), '')`
	auditItemNameExpr = `NULLIF(COALESCE(
		a.new_values->>'item_name', a.old_values->>'item_name',
		a.new_values->>'product_name', a.old_values->>'product_name',
		a.new_values->>'ingredient_name', a.old_values->>'ingredient_name'
	), '')`
	auditItemCodeExpr = `NULLIF(COALESCE(
		a.new_values->>'item_code', a.old_values->>'item_code',
		a.new_values->>'sku', a.old_values->>'sku'
	), '')`
)

func (r *Repository) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) ([]domain.AuditRow, int64, error) {
	conditions := []string{"1=1"}
	var args []any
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
	if strings.TrimSpace(f.EntityType) != "" {
		conditions = append(conditions, "a.entity_type = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.EntityType))
		idx++
	}
	if strings.TrimSpace(f.Action) != "" {
		conditions = append(conditions, "a.action = $"+strconv.Itoa(idx))
		args = append(args, strings.TrimSpace(f.Action))
		idx++
	}
	if strings.TrimSpace(f.StartDate) != "" {
		conditions = append(conditions, "a.created_at >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.StartDate))
		idx++
	}
	if strings.TrimSpace(f.EndDate) != "" {
		conditions = append(conditions, "a.created_at < ($"+strconv.Itoa(idx)+"::date + INTERVAL '1 day')")
		args = append(args, strings.TrimSpace(f.EndDate))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, `(u.full_name ILIKE '%' || `+p+` || '%'
			OR a.reason ILIKE '%' || `+p+` || '%'
			OR o.name ILIKE '%' || `+p+` || '%'
			OR `+auditDocumentExpr+` ILIKE '%' || `+p+` || '%'
			OR `+auditBatchExpr+` ILIKE '%' || `+p+` || '%'
			OR `+auditItemNameExpr+` ILIKE '%' || `+p+` || '%'
			OR `+auditItemCodeExpr+` ILIKE '%' || `+p+` || '%'
			OR a.new_values::text ILIKE '%' || `+p+` || '%'
			OR a.old_values::text ILIKE '%' || `+p+` || '%')`)
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.inventory_audit_logs a
LEFT JOIN master.outlets o ON o.id = a.outlet_id
LEFT JOIN iam.users u ON u.id = a.actor_user_id`

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+base+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	query := `SELECT a.id, a.entity_type, a.entity_id::text, a.action, a.outlet_id, o.name,
		a.actor_user_id::text, u.full_name, a.reason,
		` + auditDocumentExpr + `, ` + auditBatchExpr + `, ` + auditItemNameExpr + `, ` + auditItemCodeExpr + `,
		COALESCE(a.old_values, 'null'::jsonb)::text, COALESCE(a.new_values, 'null'::jsonb)::text, a.created_at
		` + base + ` ` + where + fmt.Sprintf(" ORDER BY a.created_at DESC, a.id DESC LIMIT %s OFFSET %s", limitIdx, offsetIdx)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()
	items := make([]domain.AuditRow, 0)
	for rows.Next() {
		var it domain.AuditRow
		var oldRaw, newRaw string
		if err := rows.Scan(&it.ID, &it.EntityType, &it.EntityID, &it.Action, &it.OutletID, &it.OutletName,
			&it.ActorUserID, &it.ActorName, &it.Reason, &it.DocumentNumber, &it.BatchNumber,
			&it.ItemName, &it.ItemCode, &oldRaw, &newRaw, &it.CreatedAt); err != nil {
			return nil, 0, err
		}
		it.OldValues = rawJSON(oldRaw)
		it.NewValues = rawJSON(newRaw)
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func rawJSON(s string) any {
	if strings.TrimSpace(s) == "" || s == "null" {
		return nil
	}
	return json.RawMessage(s)
}

func (r *Repository) Options(ctx context.Context) (*domain.Options, error) {
	out := &domain.Options{}
	rows, err := r.db.Query(ctx, `SELECT id, code, name FROM master.outlets WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o domain.Option
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Outlets = append(out.Outlets, o)
	}
	rows.Close()

	prows, err := r.db.Query(ctx, `SELECT p.id, p.sku, p.name, COALESCE(u.name, ''), p.min_stock_alert::float8, p.is_sellable
		FROM master.products p LEFT JOIN master.units u ON u.id = p.unit_id
		WHERE p.is_active = true ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	for prows.Next() {
		var o domain.Option
		var unitName string
		if err := prows.Scan(&o.ID, &o.Code, &o.Name, &unitName, &o.MinStock, &o.IsSellable); err != nil {
			prows.Close()
			return nil, err
		}
		o.ItemType = "PRODUCT"
		if strings.TrimSpace(unitName) != "" {
			o.UnitName = &unitName
		}
		out.Products = append(out.Products, o)
	}
	prows.Close()

	irows, err := r.db.Query(ctx, `SELECT i.id, i.code, i.name, COALESCE(u.name, ''), i.min_stock_alert::float8
		FROM master.ingredients i LEFT JOIN master.units u ON u.id = i.unit_id
		WHERE i.is_active = true ORDER BY i.name`)
	if err != nil {
		return nil, err
	}
	for irows.Next() {
		var o domain.Option
		var unitName string
		if err := irows.Scan(&o.ID, &o.Code, &o.Name, &unitName, &o.MinStock); err != nil {
			irows.Close()
			return nil, err
		}
		o.ItemType = "INGREDIENT"
		if strings.TrimSpace(unitName) != "" {
			o.UnitName = &unitName
		}
		out.Ingredients = append(out.Ingredients, o)
	}
	irows.Close()
	return out, irows.Err()
}

// --- Mutations --------------------------------------------------------------

// SearchItems powers the AJAX debounced item picker. It searches both catalog
// tables by name/code and returns the active packaging conversions plus the
// current balance at the requested outlet.
func (r *Repository) SearchItems(ctx context.Context, f domain.ItemSearchFilter) ([]domain.SearchItem, error) {
	limit := f.Limit
	if limit < 1 || limit > 50 {
		limit = 20
	}
	outletID := 0
	if f.OutletID != nil {
		outletID = *f.OutletID
	}
	q := strings.TrimSpace(f.Query)
	pattern := "%"
	if q != "" {
		pattern = "%" + q + "%"
	}
	itemType := strings.ToUpper(strings.TrimSpace(f.ItemType))
	if itemType != "PRODUCT" && itemType != "INGREDIENT" {
		itemType = ""
	}

	query := `SELECT * FROM (
		SELECT 'PRODUCT' AS item_type, p.id AS product_id, NULL::int AS ingredient_id,
			p.sku AS item_code, p.name AS item_name, u.id AS unit_id, u.code AS unit_code, u.name AS unit_name,
			COALESCE(s.quantity, 0)::float8 AS quantity, COALESCE(s.available_quantity, 0)::float8 AS available_quantity
		FROM master.products p
		JOIN master.units u ON u.id = p.unit_id
		LEFT JOIN inventory.product_stocks s ON s.product_id = p.id AND s.outlet_id = $2 AND s.location_code = 'MAIN'
		WHERE p.is_active = true AND ($1 = '%' OR p.sku ILIKE $1 OR p.name ILIKE $1)
		  AND ($3 = '' OR $3 = 'PRODUCT')
		UNION ALL
		SELECT 'INGREDIENT' AS item_type, NULL::int AS product_id, i.id AS ingredient_id,
			i.code AS item_code, i.name AS item_name, u.id AS unit_id, u.code AS unit_code, u.name AS unit_name,
			COALESCE(s.quantity, 0)::float8 AS quantity, COALESCE(s.available_quantity, 0)::float8 AS available_quantity
		FROM master.ingredients i
		JOIN master.units u ON u.id = i.unit_id
		LEFT JOIN inventory.product_stocks s ON s.ingredient_id = i.id AND s.outlet_id = $2 AND s.location_code = 'MAIN'
		WHERE i.is_active = true AND ($1 = '%' OR i.code ILIKE $1 OR i.name ILIKE $1)
		  AND ($3 = '' OR $3 = 'INGREDIENT')
	) t ORDER BY t.item_name ASC LIMIT $4`

	rows, err := r.db.Query(ctx, query, pattern, outletID, itemType, limit)
	if err != nil {
		return nil, fmt.Errorf("search items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.SearchItem, 0)
	productSet := map[int]struct{}{}
	ingredientSet := map[int]struct{}{}
	for rows.Next() {
		var it domain.SearchItem
		if err := rows.Scan(&it.ItemType, &it.ProductID, &it.IngredientID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.UnitName,
			&it.Quantity, &it.AvailableQty); err != nil {
			return nil, err
		}
		it.Conversions = []domain.ItemUnitOption{{
			UnitID: it.UnitID, UnitCode: it.UnitCode, UnitName: it.UnitName,
			ConversionFactor: 1, IsBase: true,
		}}
		if it.ProductID != nil {
			productSet[*it.ProductID] = struct{}{}
		}
		if it.IngredientID != nil {
			ingredientSet[*it.IngredientID] = struct{}{}
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	type key struct {
		itemType string
		itemID   int
	}
	convs := map[key][]domain.ItemUnitOption{}
	crows, err := r.db.Query(ctx, `SELECT c.product_id, c.ingredient_id, c.from_unit_id,
		uf.code, uf.name, c.conversion_factor::float8, c.is_default_purchase, c.is_default_sales
		FROM master.item_unit_conversions c
		JOIN master.units uf ON uf.id = c.from_unit_id
		WHERE c.is_active = true
		  AND (c.product_id = ANY($1::int[]) OR c.ingredient_id = ANY($2::int[]))
		ORDER BY uf.name ASC`,
		int32Slice(keysToSlice(productSet)), int32Slice(keysToSlice(ingredientSet)))
	if err != nil {
		return nil, fmt.Errorf("search item conversions: %w", err)
	}
	defer crows.Close()
	for crows.Next() {
		var productID, ingredientID *int
		var opt domain.ItemUnitOption
		if err := crows.Scan(&productID, &ingredientID, &opt.UnitID, &opt.UnitCode, &opt.UnitName,
			&opt.ConversionFactor, &opt.IsDefaultPurchase, &opt.IsDefaultSales); err != nil {
			return nil, err
		}
		if productID != nil {
			k := key{itemType: "PRODUCT", itemID: *productID}
			convs[k] = append(convs[k], opt)
		} else if ingredientID != nil {
			k := key{itemType: "INGREDIENT", itemID: *ingredientID}
			convs[k] = append(convs[k], opt)
		}
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		itemID := 0
		if items[i].ProductID != nil {
			itemID = *items[i].ProductID
		} else if items[i].IngredientID != nil {
			itemID = *items[i].IngredientID
		}
		if list, ok := convs[key{itemType: items[i].ItemType, itemID: itemID}]; ok {
			items[i].Conversions = append(items[i].Conversions, list...)
		}
	}
	return items, nil
}

// GetStockRow loads one stock balance by row id using the supplied executor.
func (r *Repository) GetStockRow(ctx context.Context, exec DBTX, id string) (*domain.StockRow, error) {
	var it domain.StockRow
	err := exec.QueryRow(ctx, `SELECT s.id::text, s.item_type, s.product_id, s.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name),
		s.outlet_id, o.name, s.location_code,
		s.quantity::float8, s.reserved_quantity::float8, s.available_quantity::float8,
		s.reorder_point::float8, COALESCE(p.min_stock_alert, i.min_stock_alert, 0)::float8,
		COALESCE(u.code, ''), COALESCE(u.name, '')
		FROM inventory.product_stocks s
		JOIN master.outlets o ON o.id = s.outlet_id
		LEFT JOIN master.products p ON p.id = s.product_id
		LEFT JOIN master.ingredients i ON i.id = s.ingredient_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
		WHERE s.id = $1::uuid FOR UPDATE OF s`, id).
		Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.LocationCode, &it.Quantity, &it.ReservedQty, &it.AvailableQty,
			&it.ReorderPoint, &it.MinStockAlert, &it.UnitCode, &it.UnitName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get stock row: %w", err)
	}
	return &it, nil
}

func (r *Repository) UpdateReorderPoint(ctx context.Context, exec DBTX, id string, value float64) error {
	tag, err := exec.Exec(ctx, `UPDATE inventory.product_stocks
		SET reorder_point = $1, updated_at = NOW() WHERE id = $2::uuid`, value, id)
	if err != nil {
		return fmt.Errorf("update reorder point: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ItemExists(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) error {
	var id int
	var err error
	if itemType == "PRODUCT" {
		if productID == nil {
			return ErrNotFound
		}
		err = exec.QueryRow(ctx, `SELECT id FROM master.products WHERE id = $1 AND is_active = true`, *productID).Scan(&id)
	} else {
		if ingredientID == nil {
			return ErrNotFound
		}
		err = exec.QueryRow(ctx, `SELECT id FROM master.ingredients WHERE id = $1 AND is_active = true`, *ingredientID).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ItemIdentity is the human-readable name and code of a catalog item. Audit
// payloads embed it so the Audit Inventory page can show a real title instead
// of numeric IDs.
type ItemIdentity struct {
	Name string
	Code string
}

// GetItemIdentity resolves the name/code of a product or ingredient. Callers
// treat it as best-effort enrichment: when the row is missing the audit entry
// is still written without an item title.
func (r *Repository) GetItemIdentity(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) (*ItemIdentity, error) {
	if exec == nil {
		exec = r.db
	}
	out := &ItemIdentity{}
	if itemType == "PRODUCT" {
		if productID == nil {
			return out, nil
		}
		err := exec.QueryRow(ctx, `SELECT name, sku FROM master.products WHERE id = $1`, *productID).Scan(&out.Name, &out.Code)
		if err != nil {
			return out, err
		}
		return out, nil
	}
	if ingredientID == nil {
		return out, nil
	}
	err := exec.QueryRow(ctx, `SELECT name, code FROM master.ingredients WHERE id = $1`, *ingredientID).Scan(&out.Name, &out.Code)
	if err != nil {
		return out, err
	}
	return out, nil
}

func (r *Repository) EnsureStockRow(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, location string, reorderPoint *float64) error {
	if strings.TrimSpace(location) == "" {
		location = "MAIN"
	}
	var err error
	if itemType == "PRODUCT" {
		_, err = exec.Exec(ctx, `INSERT INTO inventory.product_stocks (item_type, product_id, outlet_id, location_code, reorder_point)
			VALUES ('PRODUCT', $1, $2, $3, COALESCE($4, 0))
			ON CONFLICT (product_id, outlet_id, location_code) WHERE product_id IS NOT NULL DO NOTHING`, *productID, outletID, location, reorderPoint)
	} else {
		_, err = exec.Exec(ctx, `INSERT INTO inventory.product_stocks (item_type, ingredient_id, outlet_id, location_code, reorder_point)
			VALUES ('INGREDIENT', $1, $2, $3, COALESCE($4, 0))
			ON CONFLICT (ingredient_id, outlet_id, location_code) WHERE ingredient_id IS NOT NULL DO NOTHING`, *ingredientID, outletID, location, reorderPoint)
	}
	if err != nil {
		return fmt.Errorf("ensure stock row: %w", err)
	}
	if reorderPoint != nil {
		if itemType == "PRODUCT" {
			_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET reorder_point = $1, updated_at = NOW()
				WHERE product_id = $2 AND outlet_id = $3 AND location_code = $4`, *reorderPoint, *productID, outletID, location)
		} else {
			_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET reorder_point = $1, updated_at = NOW()
				WHERE ingredient_id = $2 AND outlet_id = $3 AND location_code = $4`, *reorderPoint, *ingredientID, outletID, location)
		}
	}
	return err
}

func (r *Repository) GetStockForUpdate(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, location string) (float64, error) {
	if strings.TrimSpace(location) == "" {
		location = "MAIN"
	}
	var qty float64
	var err error
	if itemType == "PRODUCT" {
		err = exec.QueryRow(ctx, `SELECT quantity::float8 FROM inventory.product_stocks
			WHERE product_id = $1 AND outlet_id = $2 AND location_code = $3 FOR UPDATE`, *productID, outletID, location).Scan(&qty)
	} else {
		err = exec.QueryRow(ctx, `SELECT quantity::float8 FROM inventory.product_stocks
			WHERE ingredient_id = $1 AND outlet_id = $2 AND location_code = $3 FOR UPDATE`, *ingredientID, outletID, location).Scan(&qty)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("lock stock row: %w", err)
	}
	return qty, nil
}

func (r *Repository) AddStock(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, location string, delta float64) error {
	if strings.TrimSpace(location) == "" {
		location = "MAIN"
	}
	var err error
	if itemType == "PRODUCT" {
		_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET quantity = quantity + $1, updated_at = NOW()
			WHERE product_id = $2 AND outlet_id = $3 AND location_code = $4`, delta, *productID, outletID, location)
	} else {
		_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET quantity = quantity + $1, updated_at = NOW()
			WHERE ingredient_id = $2 AND outlet_id = $3 AND location_code = $4`, delta, *ingredientID, outletID, location)
	}
	if err != nil {
		return fmt.Errorf("update stock balance: %w", err)
	}
	return nil
}

// UpsertBatch returns the batch id, creating the batch when the number is new.
func (r *Repository) UpsertBatch(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, batchNumber string, supplierID *int, manufacturedDate, expiryDate *string, initialQuantity float64) (string, error) {
	var id string
	var err error
	if itemType == "PRODUCT" {
		err = exec.QueryRow(ctx, `INSERT INTO inventory.item_batches
			(item_type, product_id, batch_number, supplier_id, manufactured_date, expiry_date, initial_quantity)
			VALUES ('PRODUCT', $1, $2, $3, $4::date, $5::date, $6)
			ON CONFLICT (product_id, batch_number) WHERE product_id IS NOT NULL
			DO UPDATE SET is_active = true,
				supplier_id = COALESCE(EXCLUDED.supplier_id, inventory.item_batches.supplier_id),
				manufactured_date = COALESCE(EXCLUDED.manufactured_date, inventory.item_batches.manufactured_date),
				expiry_date = COALESCE(EXCLUDED.expiry_date, inventory.item_batches.expiry_date)
			RETURNING id::text`, *productID, batchNumber, supplierID, manufacturedDate, expiryDate, initialQuantity).Scan(&id)
	} else {
		err = exec.QueryRow(ctx, `INSERT INTO inventory.item_batches
			(item_type, ingredient_id, batch_number, supplier_id, manufactured_date, expiry_date, initial_quantity)
			VALUES ('INGREDIENT', $1, $2, $3, $4::date, $5::date, $6)
			ON CONFLICT (ingredient_id, batch_number) WHERE ingredient_id IS NOT NULL
			DO UPDATE SET is_active = true,
				supplier_id = COALESCE(EXCLUDED.supplier_id, inventory.item_batches.supplier_id),
				manufactured_date = COALESCE(EXCLUDED.manufactured_date, inventory.item_batches.manufactured_date),
				expiry_date = COALESCE(EXCLUDED.expiry_date, inventory.item_batches.expiry_date)
			RETURNING id::text`, *ingredientID, batchNumber, supplierID, manufacturedDate, expiryDate, initialQuantity).Scan(&id)
	}
	if err != nil {
		return "", fmt.Errorf("upsert batch: %w", err)
	}
	return id, nil
}

func (r *Repository) AddBatchStock(ctx context.Context, exec DBTX, batchID string, outletID int, delta float64) error {
	if delta < 0 {
		tag, err := exec.Exec(ctx, `UPDATE inventory.batch_stocks SET quantity = quantity + $1, updated_at = NOW()
			WHERE batch_id = $2::uuid AND outlet_id = $3`, delta, batchID, outletID)
		if err != nil {
			return fmt.Errorf("deduct batch stock: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	}
	_, err := exec.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
		VALUES ($1::uuid, $2, $3, $3)
		ON CONFLICT (batch_id, outlet_id) DO UPDATE SET
			quantity = inventory.batch_stocks.quantity + EXCLUDED.quantity,
			initial_quantity = inventory.batch_stocks.initial_quantity + EXCLUDED.initial_quantity,
			updated_at = NOW()`,
		batchID, outletID, delta)
	if err != nil {
		return fmt.Errorf("update batch stock: %w", err)
	}
	return nil
}

type FEFOLot struct {
	BatchID     string
	BatchNumber string
	ExpiryDate  *string
	Quantity    float64
}

func (r *Repository) LockFEFOLots(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, location string) ([]FEFOLot, error) {
	if strings.TrimSpace(location) == "" {
		location = "MAIN"
	}
	var itemClause string
	var itemArg any
	if itemType == "PRODUCT" {
		itemClause = "b.product_id = $1"
		itemArg = *productID
	} else {
		itemClause = "b.ingredient_id = $1"
		itemArg = *ingredientID
	}
	rows, err := exec.Query(ctx, `SELECT b.id::text, b.batch_number, b.expiry_date::text, bs.quantity::float8
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		JOIN inventory.product_stocks s ON s.outlet_id = bs.outlet_id AND s.location_code = $3
			AND ((s.product_id IS NOT NULL AND s.product_id = b.product_id) OR (s.ingredient_id IS NOT NULL AND s.ingredient_id = b.ingredient_id))
		WHERE `+itemClause+` AND bs.outlet_id = $2 AND bs.quantity > 0 AND b.is_active = true
		ORDER BY b.expiry_date ASC NULLS LAST, b.created_at ASC
		FOR UPDATE OF bs`, itemArg, outletID, location)
	if err != nil {
		return nil, fmt.Errorf("lock FEFO batches: %w", err)
	}
	defer rows.Close()
	lots := make([]FEFOLot, 0)
	for rows.Next() {
		var lot FEFOLot
		if err := rows.Scan(&lot.BatchID, &lot.BatchNumber, &lot.ExpiryDate, &lot.Quantity); err != nil {
			return nil, err
		}
		lots = append(lots, lot)
	}
	return lots, rows.Err()
}

func (r *Repository) LockBatchStock(ctx context.Context, exec DBTX, batchID string, outletID int) (float64, error) {
	var qty float64
	err := exec.QueryRow(ctx, `SELECT quantity::float8 FROM inventory.batch_stocks
		WHERE batch_id = $1::uuid AND outlet_id = $2 FOR UPDATE`, batchID, outletID).Scan(&qty)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock batch stock: %w", err)
	}
	return qty, nil
}

func (r *Repository) InsertMovement(ctx context.Context, exec DBTX, number string, idempotencyKey *string, outletID int, movementType string, sourceDocType, reference, notes *string, actorID string) (string, error) {
	var out string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, idempotency_key, outlet_id, movement_type, source_document_type, reference_number, created_by_user_id, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8)
		RETURNING id::text`, number, idempotencyKey, outletID, movementType, sourceDocType, reference, actorID, notes).Scan(&out)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("insert movement: %w", err)
	}
	return out, nil
}

func (r *Repository) InsertMovementDetail(ctx context.Context, exec DBTX, movementID, itemType string, productID, ingredientID *int, quantity float64, unitCost *float64, batchID *string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, product_id, ingredient_id, quantity, unit_cost, batch_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)`,
		movementID, itemType, productID, ingredientID, quantity, unitCost, batchID)
	if err != nil {
		return fmt.Errorf("insert movement detail: %w", err)
	}
	return nil
}

// InsertDeviceMovementDetail posts one non-stock DEVICE movement line. Devices
// are tracked one unit per row and never touch batch or product stock.
func (r *Repository) InsertDeviceMovementDetail(ctx context.Context, exec DBTX, movementID string, deviceID int, unitCost *float64) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, device_id, quantity, unit_cost)
		VALUES ($1::uuid, 'DEVICE', $2, 1, $3)`, movementID, deviceID, unitCost)
	if err != nil {
		return fmt.Errorf("insert device movement detail: %w", err)
	}
	return nil
}

// GetMovementDevice loads the device identity used to validate a manual
// movement action.
func (r *Repository) GetMovementDevice(ctx context.Context, exec DBTX, deviceID int) (*domain.MovementDevice, error) {
	if exec == nil {
		exec = r.db
	}
	var d domain.MovementDevice
	err := exec.QueryRow(ctx, `SELECT dv.id, dv.device_code, dv.device_name, dv.device_type, dv.serial_number,
		dv.outlet_id, dv.room_id, rm.name, dv.operational_status, dv.acquisition_cost::float8
		FROM master.devices dv
		LEFT JOIN master.rooms rm ON rm.id = dv.room_id
		WHERE dv.id = $1`, deviceID).Scan(&d.ID, &d.DeviceCode, &d.DeviceName, &d.DeviceType, &d.SerialNumber,
		&d.OutletID, &d.RoomID, &d.RoomName, &d.OperationalStatus, &d.AcquisitionCost)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil perangkat untuk mutasi: %w", err)
	}
	return &d, nil
}

// UpdateDeviceRoom relocates a device to another room within the same outlet.
func (r *Repository) UpdateDeviceRoom(ctx context.Context, exec DBTX, deviceID, roomID int) error {
	if _, err := exec.Exec(ctx, `UPDATE master.devices SET room_id = $2, updated_at = NOW() WHERE id = $1`, deviceID, roomID); err != nil {
		return fmt.Errorf("pindahkan perangkat ke ruangan: %w", err)
	}
	return nil
}

// UpdateDeviceOperationalStatus changes only the operational status.
func (r *Repository) UpdateDeviceOperationalStatus(ctx context.Context, exec DBTX, deviceID int, status string) error {
	if _, err := exec.Exec(ctx, `UPDATE master.devices SET operational_status = $2, updated_at = NOW() WHERE id = $1`, deviceID, status); err != nil {
		return fmt.Errorf("ubah status operasional perangkat: %w", err)
	}
	return nil
}

// RoomBelongsToOutlet validates the destination room for a room relocation.
func (r *Repository) RoomBelongsToOutlet(ctx context.Context, exec DBTX, roomID, outletID int) (bool, error) {
	if exec == nil {
		exec = r.db
	}
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM master.rooms WHERE id = $1 AND outlet_id = $2)`,
		roomID, outletID).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa ruangan cabang: %w", err)
	}
	return exists, nil
}

func (r *Repository) InsertDelta(ctx context.Context, exec DBTX, movementID, itemType string, productID, ingredientID *int, outletID int, delta float64, sourceType string, batchID *string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_deltas
		(item_type, product_id, ingredient_id, outlet_id, delta_quantity, source_type, source_id, batch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8::uuid)`,
		itemType, productID, ingredientID, outletID, delta, sourceType, movementID, batchID)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("insert stock delta: %w", err)
	}
	return nil
}

func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, entityType, entityID, action string, outletID *int, actorID string, reason *string, oldValues, newValues any) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.inventory_audit_logs
		(entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
		VALUES ($1, $2::uuid, $3, $4, $5::uuid, $6, $7::jsonb, $8::jsonb)`,
		entityType, entityID, action, outletID, actorID, reason, jsonString(oldValues), jsonString(newValues))
	if err != nil {
		return fmt.Errorf("insert inventory audit: %w", err)
	}
	return nil
}

func (r *Repository) SetBatchActive(ctx context.Context, exec DBTX, batchID string, active bool) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.item_batches SET is_active = $1 WHERE id = $2::uuid`, active, batchID)
	if err != nil {
		return fmt.Errorf("set batch active: %w", err)
	}
	return nil
}

// BatchRef is a minimal batch identity used for audit payloads.
type BatchRef struct {
	ID           string
	ItemType     string
	ProductID    *int
	IngredientID *int
	BatchNumber  string
	IsActive     bool
}

func (r *Repository) GetBatch(ctx context.Context, exec DBTX, batchID string) (*BatchRef, error) {
	var b BatchRef
	err := exec.QueryRow(ctx, `SELECT id::text, item_type, product_id, ingredient_id, batch_number, is_active
		FROM inventory.item_batches WHERE id = $1::uuid`, batchID).
		Scan(&b.ID, &b.ItemType, &b.ProductID, &b.IngredientID, &b.BatchNumber, &b.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get batch: %w", err)
	}
	return &b, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func jsonString(v any) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
