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
)

var (
	ErrNotFound          = errors.New("data inventory tidak ditemukan")
	ErrDuplicate         = errors.New("data inventory sudah terdaftar (duplikat)")
	ErrInsufficientStock = errors.New("stok tersedia tidak mencukupi")
)

// DBTX is the minimal executor contract so stock balances, ledger entries, and
// audit rows can be committed inside one transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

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

	where := "WHERE " + strings.Join(conditions, " AND ")
	base := `FROM inventory.product_stocks s
JOIN master.outlets o ON o.id = s.outlet_id
LEFT JOIN master.products p ON p.id = s.product_id
LEFT JOIN master.ingredients i ON i.id = s.ingredient_id`

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+base+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count stocks: %w", err)
	}

	sorts := map[string]string{
		"item_name":          "COALESCE(p.name, i.name)",
		"item_code":          "COALESCE(p.sku, i.code)",
		"quantity":           "s.quantity",
		"available_quantity": "s.available_quantity",
		"nearest_expiry":     "nearest_expiry",
		"updated_at":         "s.updated_at",
	}
	sortCol := "COALESCE(p.name, i.name)"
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

	query := `SELECT s.id::text, s.item_type, s.product_id, s.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name),
		s.outlet_id, o.name, s.location_code,
		s.quantity::float8, s.reserved_quantity::float8, s.available_quantity::float8,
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
			       OR (s.ingredient_id IS NOT NULL AND b.ingredient_id = s.ingredient_id))) AS batch_count
		` + base + ` ` + where + fmt.Sprintf(" ORDER BY %s %s NULLS LAST, COALESCE(p.name, i.name) ASC LIMIT %s OFFSET %s", sortCol, dir, limitIdx, offsetIdx)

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
			&it.ReorderPoint, &it.MinStockAlert, &it.IsLowStock, &it.NearestExpiry, &it.BatchCount); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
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
		b.initial_quantity::float8, bs.quantity::float8, bs.outlet_id, o.name, b.is_active,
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
			&it.InitialQuantity, &it.Quantity, &it.OutletID, &it.OutletName, &it.IsActive,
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
		conditions = append(conditions, "(m.movement_number ILIKE '%' || "+p+" || '%' OR m.reference_number ILIKE '%' || "+p+" || '%' OR m.notes ILIKE '%' || "+p+" || '%')")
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
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), d.quantity::float8, d.unit_cost::float8,
		d.batch_id::text, b.batch_number, b.expiry_date::text
		FROM inventory.stock_movement_details d
		LEFT JOIN master.products p ON p.id = d.product_id
		LEFT JOIN master.ingredients i ON i.id = d.ingredient_id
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
			&d.Quantity, &d.UnitCost, &d.BatchID, &d.BatchNumber, &d.ExpiryDate); err != nil {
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
		conditions = append(conditions, "(u.full_name ILIKE '%' || "+p+" || '%' OR a.reason ILIKE '%' || "+p+" || '%' OR o.name ILIKE '%' || "+p+" || '%')")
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
			&it.ActorUserID, &it.ActorName, &it.Reason, &oldRaw, &newRaw, &it.CreatedAt); err != nil {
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
	_, err := exec.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity)
		VALUES ($1::uuid, $2, $3)
		ON CONFLICT (batch_id, outlet_id) DO UPDATE SET quantity = inventory.batch_stocks.quantity + EXCLUDED.quantity, updated_at = NOW()`,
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
