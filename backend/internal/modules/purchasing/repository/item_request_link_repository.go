package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// PendingItemRequestLine is one approved but not-yet-fulfilled request line at
// a branch other than the receiving warehouse.
type PendingItemRequestLine struct {
	ItemRequestItemID  string
	ItemRequestID      string
	ItemRequestNumber  string
	RequestingOutletID int
	ItemType           string
	ProductID          *int
	IngredientID       *int
	UnitID             int
	RemainingQuantity  decimal.Decimal
}

func (r *Repository) PendingItemRequestLines(ctx context.Context, exec DBTX, itemType string,
	productID, ingredientID *int, excludeOutletID int) ([]PendingItemRequestLine, error) {
	rows, err := exec.Query(ctx, `SELECT iri.id::text, ir.id::text, ir.item_request_number, ir.requesting_outlet_id,
		iri.item_type, iri.product_id, iri.ingredient_id, iri.unit_id,
		(iri.quantity_requested - iri.quantity_transferred - iri.quantity_purchased)::text
		FROM inventory.item_request_items iri
		JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		WHERE ir.status IN ('APPROVED', 'PARTIALLY_FULFILLED')
		  AND ir.requesting_outlet_id <> $1
		  AND iri.item_type = $2
		  AND (($3::int IS NULL AND iri.product_id IS NULL) OR iri.product_id = $3)
		  AND (($4::int IS NULL AND iri.ingredient_id IS NULL) OR iri.ingredient_id = $4)
		  AND (iri.quantity_requested - iri.quantity_transferred - iri.quantity_purchased) > 0
		ORDER BY CASE ir.urgency WHEN 'EMERGENCY' THEN 0 WHEN 'URGENT' THEN 1 ELSE 2 END,
		         ir.needed_by_date ASC NULLS LAST, ir.created_at ASC, iri.created_at ASC`,
		excludeOutletID, itemType, productID, ingredientID)
	if err != nil {
		return nil, fmt.Errorf("ambil permintaan barang menunggu: %w", err)
	}
	defer rows.Close()
	out := make([]PendingItemRequestLine, 0)
	for rows.Next() {
		var line PendingItemRequestLine
		var remaining string
		if err := rows.Scan(&line.ItemRequestItemID, &line.ItemRequestID, &line.ItemRequestNumber,
			&line.RequestingOutletID, &line.ItemType, &line.ProductID, &line.IngredientID, &line.UnitID,
			&remaining); err != nil {
			return nil, err
		}
		line.RemainingQuantity = dec(remaining)
		out = append(out, line)
	}
	return out, rows.Err()
}

func (r *Repository) NextTransferNumber(ctx context.Context, exec DBTX) (string, error) {
	prefix := "TRF-" + time.Now().Format("20060102") + "-"
	var last string
	if err := exec.QueryRow(ctx, `SELECT COALESCE(MAX((regexp_match(transfer_number, '(\d{6})$'))[1]::int), 0)::text
		FROM inventory.stock_transfers WHERE transfer_number LIKE $1`, prefix+"%").Scan(&last); err != nil {
		return "", fmt.Errorf("nomor transfer otomatis: %w", err)
	}
	var n int
	_, _ = fmt.Sscanf(last, "%d", &n)
	if n == 0 {
		n = int(time.Now().UnixNano() % 1000000)
	}
	return fmt.Sprintf("%s%06d", prefix, n+1), nil
}

func (r *Repository) CreateAutoDraftTransfer(ctx context.Context, exec DBTX, number string, sourceOutletID, targetOutletID int,
	purchaseOrderID, itemRequestID, actorID, notes string, priorityRank int) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, notes,
		 requested_at, source_purchase_order_id, item_request_id, priority_rank)
		VALUES ($1, $2, $3, $4::uuid, 'DRAFT', $5, NOW(), $6::uuid, $7::uuid, $8)
		RETURNING id::text`,
		number, sourceOutletID, targetOutletID, actorID, notes, purchaseOrderID, itemRequestID, priorityRank).Scan(&id); err != nil {
		return "", fmt.Errorf("buat draf transfer otomatis: %w", err)
	}
	return id, nil
}

func (r *Repository) AddAutoDraftTransferItem(ctx context.Context, exec DBTX, transferID, itemType string,
	productID, ingredientID *int, quantity decimal.Decimal) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, ingredient_id, quantity_requested)
		VALUES ($1::uuid, $2, $3, $4, $5) RETURNING id::text`,
		transferID, itemType, productID, ingredientID, quantity).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan item draf transfer otomatis: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertAutoDraftFulfillment(ctx context.Context, exec DBTX, itemRequestID, itemRequestItemID,
	transferID, transferItemID, itemType string, productID, ingredientID *int, unitID int,
	quantity decimal.Decimal, sourceOutletID int, actorID string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.item_request_fulfillments
		(item_request_id, item_request_item_id, fulfillment_channel, source_outlet_id,
		 stock_transfer_id, stock_transfer_item_id,
		 requested_item_type, requested_product_id, requested_ingredient_id,
		 fulfilled_item_type, fulfilled_product_id, fulfilled_ingredient_id,
		 unit_id, allocated_quantity, is_substituted, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, 'STOCK_TRANSFER', $3, $4::uuid, $5::uuid,
		 $6, $7, $8, $6, $7, $8, $9, $10, FALSE, $11::uuid)`,
		itemRequestID, itemRequestItemID, sourceOutletID, transferID, transferItemID,
		itemType, productID, ingredientID, unitID, quantity, actorID)
	if err != nil {
		return fmt.Errorf("simpan pemenuhan otomatis: %w", err)
	}
	return nil
}

func (r *Repository) IncrementItemRequestTransferred(ctx context.Context, exec DBTX, itemRequestItemID string,
	quantity decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_request_items
		SET quantity_transferred = quantity_transferred + $2 WHERE id = $1::uuid`, itemRequestItemID, quantity); err != nil {
		return fmt.Errorf("perbarui kuantitas transfer permintaan: %w", err)
	}
	return nil
}

func (r *Repository) RefreshItemRequestStatus(ctx context.Context, exec DBTX, itemRequestID string) error {
	var remaining int
	if err := exec.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.item_request_items
		WHERE item_request_id = $1::uuid AND quantity_requested > (quantity_transferred + quantity_purchased)`, itemRequestID).Scan(&remaining); err != nil {
		return err
	}
	status := "FULFILLED"
	if remaining > 0 {
		var progress int
		if err := exec.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.item_request_items
			WHERE item_request_id = $1::uuid AND (quantity_transferred + quantity_purchased) > 0`, itemRequestID).Scan(&progress); err != nil {
			return err
		}
		status = "APPROVED"
		if progress > 0 {
			status = "PARTIALLY_FULFILLED"
		}
	}
	_, err := exec.Exec(ctx, `UPDATE inventory.item_requests SET status = $2, updated_at = NOW()
		WHERE id = $1::uuid AND status IN ('APPROVED', 'PARTIALLY_FULFILLED', 'FULFILLED')`, itemRequestID, status)
	return err
}

// ItemBaseUnitFactor returns how many base units one requested unit contains.
// A zero/invalid factor falls back to 1 so a misconfigured master never blocks
// a goods receipt posting.
func ItemBaseUnitFactor(factor decimal.Decimal) decimal.Decimal {
	if !factor.GreaterThan(decimal.Zero) {
		return decimal.NewFromInt(1)
	}
	return factor
}

// NormalizeAutoDraftNote keeps notes human-friendly and free of raw UUIDs.
func NormalizeAutoDraftNote(orderNumber, requestNumber string) string {
	return strings.TrimSpace(fmt.Sprintf("Draf otomatis FIFO dari penerimaan %s untuk %s.", orderNumber, requestNumber))
}

// InsertAutoDraftReservation locks central-warehouse stock as soon as the FIFO
// auto-draft transfer is created, so no other transaction can consume the
// quantity promised to the requesting branch. The lock expires automatically
// after 48 hours, mirroring the manual transfer approval lifecycle.
func (r *Repository) InsertAutoDraftReservation(ctx context.Context, exec DBTX, transferID, transferNumber,
	itemType string, productID, ingredientID *int, outletID int, quantity decimal.Decimal, actorID string) error {
	if !quantity.GreaterThan(decimal.Zero) {
		return nil
	}
	expiresAt := time.Now().Add(48 * time.Hour)
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.stock_reservations
		(item_type, product_id, ingredient_id, outlet_id, quantity, reservation_type, source_type,
		 source_id, reference_number, expires_at, status, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, 'TRANSFER', 'TRANSFER', $6::uuid, $7, $8, 'ACTIVE', $9::uuid)`,
		itemType, productID, ingredientID, outletID, quantity, transferID, transferNumber, expiresAt, actorID); err != nil {
		return fmt.Errorf("simpan reservasi draf transfer otomatis: %w", err)
	}
	column := "product_id"
	itemID := productID
	if itemType == "INGREDIENT" {
		column = "ingredient_id"
		itemID = ingredientID
	}
	if itemID == nil {
		return nil
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.product_stocks
		SET reserved_quantity = reserved_quantity + $1, updated_at = NOW()
		WHERE outlet_id = $2 AND location_code = 'MAIN' AND `+column+` = $3`,
		quantity, outletID, *itemID); err != nil {
		return fmt.Errorf("kunci stok pusat: %w", err)
	}
	return nil
}
