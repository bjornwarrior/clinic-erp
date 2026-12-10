package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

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

func (r *Repository) BatchExists(ctx context.Context, exec DBTX, batchID string) error {
	var id int
	err := exec.QueryRow(ctx, `SELECT 1 FROM inventory.item_batches WHERE id = $1::uuid`, batchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// SumBatchQuantity returns the total physical quantity across active batches of
// one item at an outlet (used to validate manual batch locks).
func (r *Repository) SumBatchQuantity(ctx context.Context, exec DBTX, itemType string, itemID, outletID int) (float64, error) {
	col := "b.product_id"
	if itemType == "INGREDIENT" {
		col = "b.ingredient_id"
	}
	var total float64
	err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(bs.quantity), 0)::float8
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		WHERE bs.outlet_id = $1 AND b.is_active = true AND `+col+` = $2 AND bs.quantity > 0`, outletID, itemID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("total batch item: %w", err)
	}
	return total, nil
}
