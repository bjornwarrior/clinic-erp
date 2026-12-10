package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

func stockItemMatch(alias, itemType string) string {
	if itemType == "PRODUCT" {
		return alias + ".product_id = $2"
	}
	return alias + ".ingredient_id = $2"
}

// EffectiveATP computes the real available-to-promise quantity:
//
//	max(0, quantity - reserved - unavailable_quarantined_or_expired_net)
func (r *Repository) EffectiveATP(ctx context.Context, exec DBTX, itemType string, itemID, outletID int) (float64, error) {
	if exec == nil {
		exec = r.db
	}
	query := `SELECT
		COALESCE((SELECT (s.quantity - s.reserved_quantity)::float8 FROM inventory.product_stocks s
			WHERE s.outlet_id = $1 AND s.location_code = 'MAIN' AND s.is_active = true
			  AND ` + stockItemMatch("s", itemType) + `), 0)
		- GREATEST(0,
			COALESCE((SELECT SUM(bs.quantity)::float8 FROM inventory.batch_stocks bs
				JOIN inventory.item_batches b ON b.id = bs.batch_id
				WHERE bs.outlet_id = $1 AND bs.quantity > 0
				  AND (b.is_active = false OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))
				  AND ((($3 = 'PRODUCT') AND b.product_id = $2) OR (($3 = 'INGREDIENT') AND b.ingredient_id = $2))), 0)
			- COALESCE((SELECT SUM(r.quantity)::float8 FROM inventory.stock_reservations r
				JOIN inventory.item_batches b ON b.id = r.batch_id
				WHERE r.status = 'ACTIVE' AND r.batch_id IS NOT NULL AND r.outlet_id = $1
				  AND (b.is_active = false OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))
				  AND ((($3 = 'PRODUCT') AND r.product_id = $2) OR (($3 = 'INGREDIENT') AND r.ingredient_id = $2))), 0))`
	var atp float64
	if err := exec.QueryRow(ctx, query, outletID, itemID, itemType).Scan(&atp); err != nil {
		return 0, fmt.Errorf("hitung ATP: %w", err)
	}
	if atp < 0 {
		atp = 0
	}
	return atp, nil
}

func (r *Repository) LockStockBalance(ctx context.Context, exec DBTX, itemType string, itemID, outletID int) (float64, float64, error) {
	if exec == nil {
		exec = r.db
	}
	var qty, reserved float64
	query := `SELECT quantity::float8, reserved_quantity::float8 FROM inventory.product_stocks
		WHERE outlet_id = $1 AND location_code = 'MAIN' AND is_active = true AND ` + stockItemMatch("inventory.product_stocks", itemType) + ` FOR UPDATE`
	err := exec.QueryRow(ctx, query, outletID, itemID).Scan(&qty, &reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("kunci saldo stok: %w", err)
	}
	return qty, reserved, nil
}

func (r *Repository) AddReservedQuantity(ctx context.Context, exec DBTX, itemType string, itemID, outletID int, delta float64) error {
	if exec == nil {
		exec = r.db
	}
	col := "product_id"
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
	}
	query := `UPDATE inventory.product_stocks SET reserved_quantity = GREATEST(0, reserved_quantity + $1), updated_at = NOW()
		WHERE outlet_id = $2 AND location_code = 'MAIN' AND ` + col + ` = $3`
	if _, err := exec.Exec(ctx, query, delta, outletID, itemID); err != nil {
		return fmt.Errorf("perbarui kuantitas terkunci: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Reservations
// ---------------------------------------------------------------------------

const reservationSelect = `SELECT r.id::text, r.item_type, r.product_id, r.ingredient_id,
	COALESCE(p.sku, i.code), COALESCE(p.name, i.name), r.outlet_id, o.name,
	r.batch_id::text, b.batch_number, r.quantity::float8, r.reservation_type, r.source_type,
	r.source_id::text, r.reference_number, r.expires_at, r.status, r.notes,
	r.created_by_user_id::text, u.full_name, r.created_at,
	CASE WHEN r.expires_at IS NULL THEN NULL ELSE GREATEST(0, EXTRACT(EPOCH FROM (r.expires_at - NOW()))::bigint) END
	FROM inventory.stock_reservations r
	JOIN master.outlets o ON o.id = r.outlet_id
	JOIN iam.users u ON u.id = r.created_by_user_id
	LEFT JOIN master.products p ON p.id = r.product_id
	LEFT JOIN master.ingredients i ON i.id = r.ingredient_id
	LEFT JOIN inventory.item_batches b ON b.id = r.batch_id`

func scanReservation(row pgx.Row) (*domain.ReservationRow, error) {
	var it domain.ReservationRow
	err := row.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
		&it.OutletID, &it.OutletName, &it.BatchID, &it.BatchNumber, &it.Quantity, &it.ReservationType,
		&it.SourceType, &it.SourceID, &it.ReferenceNumber, &it.ExpiresAt, &it.Status, &it.Notes,
		&it.CreatedByUserID, &it.CreatedByName, &it.CreatedAt, &it.SecondsLeft)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (r *Repository) ListReservations(ctx context.Context, f domain.ReservationFilter, outletScope *int) ([]domain.ReservationRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "r.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "r.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "r.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.ItemType) != "" {
		conditions = append(conditions, "r.item_type = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.ItemType)))
		idx++
	}
	if f.ProductID != nil {
		conditions = append(conditions, "r.product_id = $"+strconv.Itoa(idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.IngredientID != nil {
		conditions = append(conditions, "r.ingredient_id = $"+strconv.Itoa(idx))
		args = append(args, *f.IngredientID)
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name) ILIKE '%' || "+p+" || '%' OR r.reference_number ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.stock_reservations r
		JOIN master.outlets o ON o.id = r.outlet_id
		JOIN iam.users u ON u.id = r.created_by_user_id
		LEFT JOIN master.products p ON p.id = r.product_id
		LEFT JOIN master.ingredients i ON i.id = r.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = r.batch_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count reservasi: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)

	query := strings.Replace(reservationSelect, "FROM inventory.stock_reservations r", "FROM inventory.stock_reservations r", 1) + where +
		" ORDER BY CASE r.status WHEN 'ACTIVE' THEN 0 ELSE 1 END, r.created_at DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list reservasi: %w", err)
	}
	defer rows.Close()
	items := make([]domain.ReservationRow, 0)
	for rows.Next() {
		it, err := scanReservation(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *it)
	}
	return items, total, rows.Err()
}

func (r *Repository) GetReservation(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.ReservationRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := reservationSelect + " WHERE r.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF r"
	}
	it, err := scanReservation(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil reservasi: %w", err)
	}
	return it, nil
}

func (r *Repository) InsertReservation(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, batchID *string, quantity float64, reservationType, sourceType string, sourceID, referenceNumber *string, expiresAt *time.Time, notes *string, actorID string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_reservations
		(item_type, product_id, ingredient_id, outlet_id, batch_id, quantity, reservation_type, source_type,
		 source_id, reference_number, expires_at, status, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, $9::uuid, $10, $11, 'ACTIVE', $12, $13::uuid)
		RETURNING id::text`,
		itemType, productID, ingredientID, outletID, batchID, quantity, reservationType, sourceType,
		sourceID, referenceNumber, expiresAt, notes, actorID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("buat reservasi: %w", err)
	}
	return id, nil
}

func (r *Repository) SetReservationStatus(ctx context.Context, exec DBTX, id, status string) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.stock_reservations SET status = $1, updated_at = NOW() WHERE id = $2::uuid`, status, id); err != nil {
		return fmt.Errorf("ubah status reservasi: %w", err)
	}
	return nil
}

func (r *Repository) ReduceReservationQuantity(ctx context.Context, exec DBTX, id string, quantity float64) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.stock_reservations SET quantity = $1, updated_at = NOW() WHERE id = $2::uuid`, quantity, id); err != nil {
		return fmt.Errorf("kurangi kuantitas reservasi: %w", err)
	}
	return nil
}

// ExpiredReservation is a minimal reservation projection for auto-release.
type ExpiredReservation struct {
	ID       string
	ItemType string
	ItemID   int
	OutletID int
	Quantity float64
	ActorID  string
}

func (r *Repository) ListExpiredReservations(ctx context.Context, exec DBTX, outletID *int, itemType string, itemID int) ([]ExpiredReservation, error) {
	if exec == nil {
		exec = r.db
	}
	conditions := []string{"status = 'ACTIVE'", "expires_at IS NOT NULL", "expires_at <= NOW()"}
	args := []any{}
	idx := 1
	if outletID != nil {
		conditions = append(conditions, fmt.Sprintf("outlet_id = $%d", idx))
		args = append(args, *outletID)
		idx++
	}
	if itemType == "PRODUCT" || itemType == "INGREDIENT" {
		col := "product_id"
		if itemType == "INGREDIENT" {
			col = "ingredient_id"
		}
		conditions = append(conditions, fmt.Sprintf("%s = $%d", col, idx))
		args = append(args, itemID)
		idx++
	}
	query := `SELECT id::text, item_type, COALESCE(product_id, ingredient_id), outlet_id, quantity::float8, created_by_user_id::text
		FROM inventory.stock_reservations WHERE ` + strings.Join(conditions, " AND ") + ` FOR UPDATE SKIP LOCKED`
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("cari reservasi kedaluwarsa: %w", err)
	}
	defer rows.Close()
	out := make([]ExpiredReservation, 0)
	for rows.Next() {
		var e ExpiredReservation
		if err := rows.Scan(&e.ID, &e.ItemType, &e.ItemID, &e.OutletID, &e.Quantity, &e.ActorID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) ListActiveReservationsForSource(ctx context.Context, exec DBTX, sourceID, itemType string, itemID, outletID int) ([]domain.ReservationRow, error) {
	col := "product_id"
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
	}
	query := reservationSelect + ` WHERE r.status = 'ACTIVE' AND r.source_id = $1::uuid AND r.outlet_id = $2 AND r.` + col + ` = $3
		ORDER BY r.created_at ASC FOR UPDATE OF r`
	rows, err := exec.Query(ctx, query, sourceID, outletID, itemID)
	if err != nil {
		return nil, fmt.Errorf("ambil reservasi sumber: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ReservationRow, 0)
	for rows.Next() {
		it, err := scanReservation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Valuation layers
// ---------------------------------------------------------------------------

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

const transferSelect = `SELECT t.id::text, t.transfer_number, t.source_outlet_id, so.name, t.target_outlet_id, to2.name,
	t.status, t.requested_by_user_id::text, ru.full_name, au.full_name, t.requested_at, t.approved_at,
	t.received_at, t.notes
	FROM inventory.stock_transfers t
	JOIN master.outlets so ON so.id = t.source_outlet_id
	JOIN master.outlets to2 ON to2.id = t.target_outlet_id
	LEFT JOIN iam.users ru ON ru.id = t.requested_by_user_id
	LEFT JOIN iam.users au ON au.id = t.approved_by_user_id`

func scanTransferHeader(row pgx.Row) (*domain.TransferRow, error) {
	var it domain.TransferRow
	if err := row.Scan(&it.ID, &it.TransferNumber, &it.SourceOutletID, &it.SourceOutletName,
		&it.TargetOutletID, &it.TargetOutletName, &it.Status, &it.RequestedByUserID, &it.RequestedByName,
		&it.ApprovedByName, &it.RequestedAt, &it.ApprovedAt, &it.ReceivedAt, &it.Notes); err != nil {
		return nil, err
	}
	it.Items = []domain.TransferItem{}
	return &it, nil
}

func (r *Repository) ListTransfers(ctx context.Context, f domain.TransferFilter) ([]domain.TransferRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.SourceOutletID != nil {
		conditions = append(conditions, "t.source_outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.SourceOutletID)
		idx++
	}
	if f.TargetOutletID != nil {
		conditions = append(conditions, "t.target_outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.TargetOutletID)
		idx++
	}
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "t.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(t.transfer_number ILIKE '%' || "+p+" || '%' OR t.notes ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.stock_transfers t
		JOIN master.outlets so ON so.id = t.source_outlet_id
		JOIN master.outlets to2 ON to2.id = t.target_outlet_id
		LEFT JOIN iam.users ru ON ru.id = t.requested_by_user_id
		LEFT JOIN iam.users au ON au.id = t.approved_by_user_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count transfer: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)
	query := transferSelect + where + " ORDER BY t.requested_at DESC, t.id DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list transfer: %w", err)
	}
	defer rows.Close()
	items := make([]domain.TransferRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		it, err := scanTransferHeader(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *it)
		ids = append(ids, it.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.loadTransferChildren(ctx, r.db, items, ids); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) loadTransferChildren(ctx context.Context, exec DBTX, items []domain.TransferRow, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := exec.Query(ctx, `SELECT ti.id::text, ti.stock_transfer_id::text, ti.item_type, ti.product_id, ti.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), ti.batch_id::text, b.batch_number, b.expiry_date::text,
		ti.quantity_requested::float8, ti.quantity_sent::float8, ti.quantity_received::float8, ti.quantity_damaged::float8,
		ti.unit_cost::float8, COALESCE(u.code, '')
		FROM inventory.stock_transfer_items ti
		LEFT JOIN master.products p ON p.id = ti.product_id
		LEFT JOIN master.ingredients i ON i.id = ti.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = ti.batch_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
		WHERE ti.stock_transfer_id = ANY($1::uuid[])
		ORDER BY ti.created_at ASC, ti.id ASC`, ids)
	if err != nil {
		return fmt.Errorf("ambil item transfer: %w", err)
	}
	defer rows.Close()
	byTransfer := map[string][]domain.TransferItem{}
	for rows.Next() {
		var parent string
		var it domain.TransferItem
		if err := rows.Scan(&it.ID, &parent, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.BatchID, &it.BatchNumber, &it.ExpiryDate, &it.QuantityRequested, &it.QuantitySent,
			&it.QuantityReceived, &it.QuantityDamaged, &it.UnitCost, &it.UnitCode); err != nil {
			return err
		}
		byTransfer[parent] = append(byTransfer[parent], it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	srows, err := exec.Query(ctx, `SELECT s.stock_transfer_id::text, s.id::text, s.courier_id, c.name, s.tracking_number,
		s.shipped_at::text, s.estimated_arrival::text, s.received_at::text, s.notes
		FROM inventory.stock_transfer_shipments s
		LEFT JOIN master.couriers c ON c.id = s.courier_id
		WHERE s.stock_transfer_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return fmt.Errorf("ambil pengiriman transfer: %w", err)
	}
	defer srows.Close()
	shipments := map[string]*domain.TransferShipment{}
	for srows.Next() {
		var parent string
		var sh domain.TransferShipment
		if err := srows.Scan(&parent, &sh.ID, &sh.CourierID, &sh.CourierName, &sh.TrackingNumber,
			&sh.ShippedAt, &sh.EstimatedArrival, &sh.ReceivedAt, &sh.Notes); err != nil {
			return err
		}
		shipments[parent] = &sh
	}
	for i := range items {
		if list, ok := byTransfer[items[i].ID]; ok {
			items[i].Items = list
		}
		items[i].Shipment = shipments[items[i].ID]
	}
	return srows.Err()
}

func (r *Repository) GetTransfer(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.TransferRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := transferSelect + " WHERE t.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF t"
	}
	it, err := scanTransferHeader(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil transfer: %w", err)
	}
	list := []domain.TransferRow{*it}
	if err := r.loadTransferChildren(ctx, exec, list, []string{id}); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (r *Repository) InsertTransfer(ctx context.Context, exec DBTX, number string, sourceOutletID, targetOutletID int, requestedBy, status string, notes *string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, notes)
		VALUES ($1, $2, $3, $4::uuid, $5, $6) RETURNING id::text`,
		number, sourceOutletID, targetOutletID, requestedBy, status, notes).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat transfer: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertTransferItem(ctx context.Context, exec DBTX, transferID, itemType string, productID, ingredientID *int, batchID *string, quantityRequested, quantitySent float64, unitCost *float64) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, ingredient_id, batch_id, quantity_requested, quantity_sent, unit_cost)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $7, $8) RETURNING id::text`,
		transferID, itemType, productID, ingredientID, batchID, quantityRequested, quantitySent, unitCost).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("buat item transfer: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateTransferItemShipped(ctx context.Context, exec DBTX, id string, quantitySent, unitCost float64, batchID *string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_transfer_items
		SET quantity_sent = $1, unit_cost = $2, batch_id = COALESCE($3::uuid, batch_id) WHERE id = $4::uuid`,
		quantitySent, unitCost, batchID, id)
	if err != nil {
		return fmt.Errorf("perbarui item kirim: %w", err)
	}
	return nil
}

func (r *Repository) UpdateTransferItemReceived(ctx context.Context, exec DBTX, id string, received, damaged float64) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_transfer_items
		SET quantity_received = quantity_received + $1, quantity_damaged = quantity_damaged + $2 WHERE id = $3::uuid`,
		received, damaged, id)
	if err != nil {
		return fmt.Errorf("perbarui item terima: %w", err)
	}
	return nil
}

func (r *Repository) SetTransferStatus(ctx context.Context, exec DBTX, id, status string, approvedBy *string) error {
	query := `UPDATE inventory.stock_transfers SET status = $1, updated_at = NOW()`
	args := []any{status, id}
	if approvedBy != nil {
		query += `, approved_by_user_id = $3::uuid, approved_at = NOW()`
		args = append(args, *approvedBy)
	}
	if status == "COMPLETED" || status == "PARTIALLY_RECEIVED" {
		query += `, received_at = COALESCE(received_at, NOW())`
	}
	query += ` WHERE id = $2::uuid`
	if _, err := exec.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("ubah status transfer: %w", err)
	}
	return nil
}

func (r *Repository) UpsertShipment(ctx context.Context, exec DBTX, transferID string, courierID *int, trackingNumber *string, estimatedArrival *string, notes *string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.stock_transfer_shipments
		(stock_transfer_id, courier_id, tracking_number, shipped_at, estimated_arrival, notes)
		VALUES ($1::uuid, $2, $3, NOW(), $4::date, $5)
		ON CONFLICT (stock_transfer_id) DO UPDATE SET
			courier_id = EXCLUDED.courier_id, tracking_number = EXCLUDED.tracking_number,
			shipped_at = NOW(), estimated_arrival = EXCLUDED.estimated_arrival,
			notes = EXCLUDED.notes, updated_at = NOW()`,
		transferID, courierID, trackingNumber, estimatedArrival, notes)
	if err != nil {
		return fmt.Errorf("simpan pengiriman: %w", err)
	}
	return nil
}

func (r *Repository) MarkShipmentReceived(ctx context.Context, exec DBTX, transferID string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_transfer_shipments SET received_at = COALESCE(received_at, NOW()), updated_at = NOW()
		WHERE stock_transfer_id = $1::uuid`, transferID)
	if err != nil {
		return fmt.Errorf("tandai pengiriman diterima: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Stock counts (opname)
// ---------------------------------------------------------------------------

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

func (r *Repository) ListStockCounts(ctx context.Context, f domain.StockCountFilter, outletScope *int) ([]domain.StockCountRow, int64, error) {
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
		return nil, 0, fmt.Errorf("count opname: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)
	query := stockCountSelect + where + " ORDER BY c.created_at DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list opname: %w", err)
	}
	defer rows.Close()
	items := make([]domain.StockCountRow, 0)
	for rows.Next() {
		it, err := scanStockCount(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.loadStockCountSummaries(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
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
		COUNT(*) FILTER (WHERE physical_qty <> system_qty)::int,
		COALESCE(SUM(variance_value), 0)::float8
		FROM inventory.stock_count_items WHERE stock_count_id = ANY($1::uuid[]) GROUP BY stock_count_id`, ids)
	if err != nil {
		return fmt.Errorf("ringkasan opname: %w", err)
	}
	defer rows.Close()
	type summary struct {
		lines int
		value float64
	}
	m := map[string]summary{}
	for rows.Next() {
		var id string
		var s summary
		if err := rows.Scan(&id, &s.lines, &s.value); err != nil {
			return err
		}
		m[id] = s
	}
	for i := range items {
		if s, ok := m[items[i].ID]; ok {
			items[i].VarianceLines = s.lines
			items[i].VarianceValue = s.value
		}
	}
	return rows.Err()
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
	return it, nil
}

func (r *Repository) ListStockCountItems(ctx context.Context, exec DBTX, countID string) ([]domain.StockCountItem, error) {
	rows, err := exec.Query(ctx, `SELECT ci.id::text, ci.item_type, ci.product_id, ci.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), ci.batch_id::text, b.batch_number,
		ci.system_qty::float8, ci.physical_qty::float8, ci.variance_qty::float8, ci.unit_cost::float8,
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
			&it.BatchID, &it.BatchNumber, &it.SystemQty, &it.PhysicalQty, &it.VarianceQty, &it.UnitCost,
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
		(stock_count_id, item_type, product_id, ingredient_id, batch_id, system_qty, physical_qty, unit_cost)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $6, $7)`,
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
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)
	query := adjustmentSelect + where + " ORDER BY a.created_at DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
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
		if list, ok := byParent[items[i].ID]; ok {
			items[i].Items = list
		}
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
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM (SELECT 1"+base+where+group+") x", args...).Scan(&total); err != nil {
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

	var totalValue, landed float64
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::float8
		FROM inventory.valuation_layers WHERE quantity_remaining > 0`).Scan(&totalValue); err != nil {
		return nil, err
	}
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::float8 FROM inventory.cost_adjustments
		WHERE date_trunc('month', posted_at) = date_trunc('month', NOW())`).Scan(&landed); err != nil {
		return nil, err
	}
	return &domain.ValuationReport{
		Items: items, TotalValue: totalValue, TotalSKU: total,
		LandedCostThisMonth: landed, Page: f.Page, Limit: f.Limit, Total: total,
	}, nil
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

func (r *Repository) ListCostAdjustments(ctx context.Context, outletScope *int, limit int) ([]domain.CostAdjustmentRow, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if outletScope != nil {
		conditions = append(conditions, "c.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, limit)
	rows, err := r.db.Query(ctx, `SELECT c.id::text, c.item_type, c.product_id, c.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), c.outlet_id, o.name, c.batch_id::text, b.batch_number,
		c.adjustment_type, c.amount::float8, c.notes, u.full_name, c.posted_at
		FROM inventory.cost_adjustments c
		JOIN master.outlets o ON o.id = c.outlet_id
		LEFT JOIN master.products p ON p.id = c.product_id
		LEFT JOIN master.ingredients i ON i.id = c.ingredient_id
		LEFT JOIN inventory.item_batches b ON b.id = c.batch_id
		LEFT JOIN iam.users u ON u.id = c.posted_by_user_id`+where+` ORDER BY c.posted_at DESC LIMIT `+limitIdx, args...)
	if err != nil {
		return nil, fmt.Errorf("list landed cost: %w", err)
	}
	defer rows.Close()
	out := make([]domain.CostAdjustmentRow, 0)
	for rows.Next() {
		var it domain.CostAdjustmentRow
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.ItemCode, &it.ItemName,
			&it.OutletID, &it.OutletName, &it.BatchID, &it.BatchNumber, &it.AdjustmentType, &it.Amount,
			&it.Notes, &it.PostedByName, &it.PostedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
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

const serialSelect = `SELECT s.id::text, s.product_id, p.sku, p.name, s.serial_number, s.batch_id::text, b.batch_number,
	s.outlet_id, o.name, s.status, s.warranty_start::text, s.warranty_end::text,
	CASE WHEN s.warranty_end IS NULL THEN 'NONE'
	     WHEN s.warranty_end < CURRENT_DATE THEN 'EXPIRED'
	     WHEN s.warranty_end <= CURRENT_DATE + 30 THEN 'ENDING'
	     ELSE 'ACTIVE' END,
	s.created_at, s.updated_at
	FROM inventory.item_serial_numbers s
	JOIN master.products p ON p.id = s.product_id
	LEFT JOIN inventory.item_batches b ON b.id = s.batch_id
	LEFT JOIN master.outlets o ON o.id = s.outlet_id`

func scanSerial(row pgx.Row) (*domain.SerialNumberRow, error) {
	var it domain.SerialNumberRow
	if err := row.Scan(&it.ID, &it.ProductID, &it.ProductCode, &it.ProductName, &it.SerialNumber, &it.BatchID,
		&it.BatchNumber, &it.OutletID, &it.OutletName, &it.Status, &it.WarrantyStart, &it.WarrantyEnd,
		&it.WarrantyState, &it.CreatedAt, &it.UpdatedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

func (r *Repository) ListSerialNumbers(ctx context.Context, f domain.SerialNumberFilter, outletScope *int) ([]domain.SerialNumberRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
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
	if f.ProductID != nil {
		conditions = append(conditions, "s.product_id = $"+strconv.Itoa(idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "s.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(s.serial_number ILIKE '%' || "+p+" || '%' OR p.name ILIKE '%' || "+p+" || '%' OR p.sku ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.item_serial_numbers s
		JOIN master.products p ON p.id = s.product_id
		LEFT JOIN inventory.item_batches b ON b.id = s.batch_id
		LEFT JOIN master.outlets o ON o.id = s.outlet_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count nomor seri: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)
	query := serialSelect + where + " ORDER BY s.created_at DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list nomor seri: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SerialNumberRow, 0)
	for rows.Next() {
		it, err := scanSerial(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *it)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetSerialNumber(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.SerialNumberRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := serialSelect + " WHERE s.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF s"
	}
	it, err := scanSerial(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil nomor seri: %w", err)
	}
	return it, nil
}

func (r *Repository) InsertSerialNumber(ctx context.Context, exec DBTX, productID int, serialNumber string, batchID *string, outletID *int, warrantyStart, warrantyEnd *string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.item_serial_numbers
		(product_id, serial_number, batch_id, outlet_id, status, warranty_start, warranty_end)
		VALUES ($1, $2, $3::uuid, $4, 'IN_STOCK', $5::date, $6::date) RETURNING id::text`,
		productID, strings.ToUpper(strings.TrimSpace(serialNumber)), batchID, outletID, warrantyStart, warrantyEnd).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("registrasi nomor seri: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateSerialNumber(ctx context.Context, exec DBTX, id string, status *string, outletID *int, batchID, warrantyStart, warrantyEnd *string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.item_serial_numbers SET
		status = COALESCE($1, status),
		outlet_id = COALESCE($2, outlet_id),
		batch_id = COALESCE($3::uuid, batch_id),
		warranty_start = COALESCE($4::date, warranty_start),
		warranty_end = COALESCE($5::date, warranty_end),
		updated_at = NOW() WHERE id = $6::uuid`,
		status, outletID, batchID, warrantyStart, warrantyEnd, id)
	if err != nil {
		return fmt.Errorf("perbarui nomor seri: %w", err)
	}
	return nil
}

func (r *Repository) MoveSerials(ctx context.Context, exec DBTX, ids []string, outletID int, status string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_serial_numbers
		SET outlet_id = $1, status = $2, updated_at = NOW() WHERE id = ANY($3::uuid[])`, outletID, status, ids); err != nil {
		return fmt.Errorf("pindahkan nomor seri: %w", err)
	}
	return nil
}

func (r *Repository) ListCouriers(ctx context.Context) ([]domain.CourierOption, error) {
	rows, err := r.db.Query(ctx, `SELECT id, code, name FROM master.couriers WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("daftar kurir: %w", err)
	}
	defer rows.Close()
	out := make([]domain.CourierOption, 0)
	for rows.Next() {
		var c domain.CourierOption
		if err := rows.Scan(&c.ID, &c.Code, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Idempotent offline delta sync
// ---------------------------------------------------------------------------

// InsertSyncDelta returns true when the delta was inserted for the first time.
func (r *Repository) InsertSyncDelta(ctx context.Context, exec DBTX, syncBatchID, sourceID, itemType string, productID, ingredientID *int, outletID int, delta float64, sourceType string, batchID *string) (bool, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_deltas
		(item_type, product_id, ingredient_id, outlet_id, delta_quantity, source_type, source_id, batch_id, sync_batch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8::uuid, $9)
		ON CONFLICT (sync_batch_id, source_id, COALESCE(product_id, ingredient_id)) WHERE sync_batch_id IS NOT NULL
		DO NOTHING RETURNING id::text`,
		itemType, productID, ingredientID, outletID, delta, sourceType, sourceID, batchID, syncBatchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("simpan delta offline: %w", err)
	}
	return true, nil
}

func (r *Repository) BatchExists(ctx context.Context, exec DBTX, batchID string) error {
	var id int
	err := exec.QueryRow(ctx, `SELECT 1 FROM inventory.item_batches WHERE id = $1::uuid`, batchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
