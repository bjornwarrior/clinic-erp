package repository

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// AutoDraftDistributionLine is the flat projection of one auto-draft transfer
// item, enriched with the current fulfilment link and the remaining capacity of
// the originating item-request line.
type AutoDraftDistributionLine struct {
	TransferID           string
	TransferNumber       string
	PriorityRank         int
	ItemRequestID        string
	ItemRequestNumber    string
	RequestingOutletID   int
	RequestingOutletName string
	TransferItemID       string
	ItemRequestItemID    string
	ItemType             string
	ProductID            *int
	IngredientID         *int
	ItemCode             string
	ItemName             string
	UnitID               int
	UnitName             string
	QuantityAllocated    decimal.Decimal
	MaximumQuantity      decimal.Decimal
}

// AutoDraftPurchaseOrderContext resolves the purchase order header used by the
// re-prioritisation panel.
func (r *Repository) AutoDraftPurchaseOrderContext(ctx context.Context, exec DBTX, purchaseOrderID string) (string, int, string, error) {
	var number, outletName string
	var outletID int
	err := exec.QueryRow(ctx, `SELECT po.purchase_order_number, po.destination_outlet_id, o.name
		FROM purchasing.purchase_orders po
		JOIN master.outlets o ON o.id = po.destination_outlet_id
		WHERE po.id = $1::uuid`, purchaseOrderID).Scan(&number, &outletID, &outletName)
	if err != nil {
		return "", 0, "", fmt.Errorf("%w: pesanan pembelian tidak ditemukan", ErrNotFound)
	}
	return number, outletID, outletName, nil
}

// AutoDraftDistributionLines lists every still-draft auto transfer of the
// purchase order, ordered by its current FIFO priority.
func (r *Repository) AutoDraftDistributionLines(ctx context.Context, exec DBTX, purchaseOrderID string) ([]AutoDraftDistributionLine, error) {
	rows, err := exec.Query(ctx, `SELECT st.id::text, st.transfer_number, COALESCE(st.priority_rank, 0),
		ir.id::text, ir.item_request_number, ir.requesting_outlet_id, o.name,
		sti.id::text, iri.id::text, sti.item_type, sti.product_id, sti.ingredient_id,
		COALESCE(p.sku, i.code, ''), COALESCE(p.name, i.name, ''),
		f.unit_id, u.name,
		sti.quantity_requested::text,
		(iri.quantity_requested - iri.quantity_transferred - iri.quantity_purchased + sti.quantity_requested)::text
		FROM inventory.stock_transfers st
		JOIN inventory.item_requests ir ON ir.id = st.item_request_id
		JOIN master.outlets o ON o.id = ir.requesting_outlet_id
		JOIN inventory.stock_transfer_items sti ON sti.stock_transfer_id = st.id
		JOIN inventory.item_request_fulfillments f ON f.stock_transfer_item_id = sti.id
		JOIN inventory.item_request_items iri ON iri.id = f.item_request_item_id
		JOIN master.units u ON u.id = f.unit_id
		LEFT JOIN master.products p ON p.id = sti.product_id
		LEFT JOIN master.ingredients i ON i.id = sti.ingredient_id
		WHERE st.source_purchase_order_id = $1::uuid
		  AND st.status IN ('DRAFT', 'REQUESTED')
		ORDER BY COALESCE(st.priority_rank, 0), st.created_at, sti.created_at`, purchaseOrderID)
	if err != nil {
		return nil, fmt.Errorf("ambil distribusi draf otomatis: %w", err)
	}
	defer rows.Close()
	out := make([]AutoDraftDistributionLine, 0)
	for rows.Next() {
		var line AutoDraftDistributionLine
		var allocated, maximum string
		if err := rows.Scan(&line.TransferID, &line.TransferNumber, &line.PriorityRank,
			&line.ItemRequestID, &line.ItemRequestNumber, &line.RequestingOutletID, &line.RequestingOutletName,
			&line.TransferItemID, &line.ItemRequestItemID, &line.ItemType, &line.ProductID, &line.IngredientID,
			&line.ItemCode, &line.ItemName, &line.UnitID, &line.UnitName, &allocated, &maximum); err != nil {
			return nil, err
		}
		line.QuantityAllocated = dec(allocated)
		line.MaximumQuantity = dec(maximum)
		out = append(out, line)
	}
	return out, rows.Err()
}

// ReleaseAutoDraftReservations releases every active stock lock of a draft
// transfer and returns the reserved stock to the central warehouse pool.
func (r *Repository) ReleaseAutoDraftReservations(ctx context.Context, exec DBTX, transferID string) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.product_stocks ps
		SET reserved_quantity = GREATEST(0, ps.reserved_quantity - x.quantity), updated_at = NOW()
		FROM (
			SELECT COALESCE(product_id, ingredient_id) AS item_id,
			       (product_id IS NOT NULL) AS is_product,
			       SUM(quantity) AS quantity
			FROM inventory.stock_reservations
			WHERE source_id = $1::uuid AND status = 'ACTIVE'
			GROUP BY 1, 2
		) x
		WHERE ps.outlet_id = (SELECT source_outlet_id FROM inventory.stock_transfers WHERE id = $1::uuid)
		  AND ps.location_code = 'MAIN'
		  AND ((x.is_product AND ps.product_id = x.item_id) OR (NOT x.is_product AND ps.ingredient_id = x.item_id))`,
		transferID); err != nil {
		return fmt.Errorf("lepas reservasi draf otomatis: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.stock_reservations
		SET status = 'RELEASED', updated_at = NOW()
		WHERE source_id = $1::uuid AND status = 'ACTIVE'`, transferID); err != nil {
		return fmt.Errorf("tandai reservasi draf otomatis: %w", err)
	}
	return nil
}

// ClearAutoDraftTransferItems removes the current allocation lines and restores
// the transferred progress on the item-request lines.
func (r *Repository) ClearAutoDraftTransferItems(ctx context.Context, exec DBTX, transferID string) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_request_items iri
		SET quantity_transferred = GREATEST(0, iri.quantity_transferred - x.quantity)
		FROM (
			SELECT item_request_item_id, SUM(allocated_quantity) AS quantity
			FROM inventory.item_request_fulfillments
			WHERE stock_transfer_id = $1::uuid
			GROUP BY item_request_item_id
		) x
		WHERE iri.id = x.item_request_item_id`, transferID); err != nil {
		return fmt.Errorf("kembalikan progres permintaan: %w", err)
	}
	if _, err := exec.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments
		WHERE stock_transfer_id = $1::uuid`, transferID); err != nil {
		return fmt.Errorf("hapus pemenuhan draf otomatis: %w", err)
	}
	if _, err := exec.Exec(ctx, `DELETE FROM inventory.stock_transfer_items
		WHERE stock_transfer_id = $1::uuid`, transferID); err != nil {
		return fmt.Errorf("hapus item draf otomatis: %w", err)
	}
	return nil
}

// AdjustItemRequestTransferred applies the difference between the previous and
// the new allocation without recomputing the whole request line.
func (r *Repository) AdjustItemRequestTransferred(ctx context.Context, exec DBTX, itemRequestItemID string,
	delta decimal.Decimal) error {
	if delta.IsZero() {
		return nil
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_request_items
		SET quantity_transferred = GREATEST(0, quantity_transferred + $2)
		WHERE id = $1::uuid`, itemRequestItemID, delta); err != nil {
		return fmt.Errorf("sesuaikan kuantitas transfer permintaan: %w", err)
	}
	return nil
}

// SetAutoDraftPriority updates the branch priority of one draft transfer.
func (r *Repository) SetAutoDraftPriority(ctx context.Context, exec DBTX, transferID string, priority int) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.stock_transfers
		SET priority_rank = $2, updated_at = NOW()
		WHERE id = $1::uuid`, transferID, priority); err != nil {
		return fmt.Errorf("ubah prioritas draf transfer: %w", err)
	}
	return nil
}

// DeleteAutoDraftTransfer removes a draft transfer that lost its whole quota.
func (r *Repository) DeleteAutoDraftTransfer(ctx context.Context, exec DBTX, transferID string) error {
	if _, err := exec.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID); err != nil {
		return fmt.Errorf("hapus draf transfer kosong: %w", err)
	}
	return nil
}
