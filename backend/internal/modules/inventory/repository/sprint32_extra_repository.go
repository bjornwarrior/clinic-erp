package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// BatchDetail carries the fields needed to inherit a batch across a transfer
// (number, supplier, manufacturing date, and expiry date).
type BatchDetail struct {
	ID               string
	ItemType         string
	ProductID        *int
	IngredientID     *int
	BatchNumber      string
	SupplierID       *int
	ManufacturedDate *string
	ExpiryDate       *string
	IsActive         bool
}

func (r *Repository) GetBatchDetail(ctx context.Context, exec DBTX, id string) (*BatchDetail, error) {
	if exec == nil {
		exec = r.db
	}
	var b BatchDetail
	err := exec.QueryRow(ctx, `SELECT id::text, item_type, product_id, ingredient_id, batch_number, supplier_id,
		manufactured_date::text, expiry_date::text, is_active
		FROM inventory.item_batches WHERE id = $1::uuid`, id).
		Scan(&b.ID, &b.ItemType, &b.ProductID, &b.IngredientID, &b.BatchNumber, &b.SupplierID,
			&b.ManufacturedDate, &b.ExpiryDate, &b.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil detail batch: %w", err)
	}
	return &b, nil
}

// ReservationRef is a minimal lock projection used to release or consume locks.
type ReservationRef struct {
	ID       string
	ItemType string
	ItemID   int
	OutletID int
	Quantity float64
}

// ListActiveReservationsBySource locks every active reservation tied to a
// document (for example a transfer).
func (r *Repository) ListActiveReservationsBySource(ctx context.Context, exec DBTX, sourceID string) ([]ReservationRef, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `SELECT id::text, item_type, COALESCE(product_id, ingredient_id), outlet_id, quantity::float8
		FROM inventory.stock_reservations
		WHERE status = 'ACTIVE' AND source_id = $1::uuid
		ORDER BY created_at ASC FOR UPDATE`, sourceID)
	if err != nil {
		return nil, fmt.Errorf("ambil reservasi dokumen: %w", err)
	}
	defer rows.Close()
	out := make([]ReservationRef, 0)
	for rows.Next() {
		var ref ReservationRef
		if err := rows.Scan(&ref.ID, &ref.ItemType, &ref.ItemID, &ref.OutletID, &ref.Quantity); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// ConsumeReservation takes quantity out of one active lock. When the lock is
// larger than the consumed amount it is reduced, otherwise it is consumed in
// full and the remaining over-consumption is returned to the caller.
func (r *Repository) ConsumeReservation(ctx context.Context, exec DBTX, ref ReservationRef, quantity float64) (float64, error) {
	if quantity+1e-9 >= ref.Quantity {
		if err := r.SetReservationStatus(ctx, exec, ref.ID, "CONSUMED"); err != nil {
			return 0, err
		}
		if err := r.AddReservedQuantity(ctx, exec, ref.ItemType, ref.ItemID, ref.OutletID, -ref.Quantity); err != nil {
			return 0, err
		}
		return quantity - ref.Quantity, nil
	}
	if err := r.ReduceReservationQuantity(ctx, exec, ref.ID, ref.Quantity-quantity); err != nil {
		return 0, err
	}
	if err := r.AddReservedQuantity(ctx, exec, ref.ItemType, ref.ItemID, ref.OutletID, -quantity); err != nil {
		return 0, err
	}
	return 0, nil
}

// ReleaseReservationsBySource releases every active lock tied to a document and
// returns the released locks so the service can audit them.
func (r *Repository) ReleaseReservationsBySource(ctx context.Context, exec DBTX, sourceID string) ([]ReservationRef, error) {
	refs, err := r.ListActiveReservationsBySource(ctx, exec, sourceID)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if err := r.SetReservationStatus(ctx, exec, ref.ID, "RELEASED"); err != nil {
			return nil, err
		}
		if err := r.AddReservedQuantity(ctx, exec, ref.ItemType, ref.ItemID, ref.OutletID, -ref.Quantity); err != nil {
			return nil, err
		}
	}
	return refs, nil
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
