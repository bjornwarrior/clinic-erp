package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/shared/irflow"
)

// --- Bulk triage helpers -----------------------------------------------------

var triageLineDetailSelect = `SELECT iri.id::text, ir.id::text, ir.item_request_number, ir.requesting_outlet_id, o.name,
	ir.requesting_department_id, d.name, ir.urgency, ir.needed_by_date::text, iri.item_type, iri.product_id, iri.ingredient_id,
	iri.device_type, iri.device_name, iri.device_brand, iri.device_model, iri.reference_device_id,
	COALESCE(p.sku, i.code, CASE WHEN iri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
	COALESCE(p.name, i.name, iri.device_name), iri.unit_id, u.code,
	iri.quantity_requested::text, iri.quantity_transferred::text, iri.quantity_purchased::text,
	iri.quantity_delivered::text, ` + irflow.DeliveredGoodExpr("iri") + `::text, ` + irflow.DamagedRejectedExpr("iri") + `::text,
	` + irflow.CapacityExpr("iri") + `::text,
	COALESCE(o.default_source_outlet_id,
		(SELECT id FROM master.outlets WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1)),
	ir.status, ir.created_at,
	` + irflow.PurchaseRequestNumbersExpr("iri") + `,
	` + irflow.PurchaseOrderNumbersExpr("iri") + `,
	` + irflow.GoodsReceiptNumbersExpr("iri") + `,
	` + irflow.VendorBillNumbersExpr("iri") + `,
	` + irflow.TransferNumbersExpr("iri") + `
	FROM inventory.item_request_items iri
	JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
	JOIN master.outlets o ON o.id = ir.requesting_outlet_id
	JOIN master.departments d ON d.id = ir.requesting_department_id
	JOIN master.units u ON u.id = iri.unit_id
	LEFT JOIN master.products p ON p.id = iri.product_id
	LEFT JOIN master.ingredients i ON i.id = iri.ingredient_id`

func scanTriageLineDetail(row interface {
	Scan(dest ...any) error
}) (TriageLineRow, error) {
	var it TriageLineRow
	var requested, transferred, purchased, delivered, good, damaged, remaining string
	if err := row.Scan(&it.ID, &it.ItemRequestID, &it.ItemRequestNumber, &it.RequestingOutletID, &it.RequestingOutletName,
		&it.RequestingDepartmentID, &it.DepartmentName, &it.Urgency, &it.NeededByDate, &it.ItemType, &it.ProductID, &it.IngredientID,
		&it.DeviceType, &it.DeviceName, &it.DeviceBrand, &it.DeviceModel, &it.ReferenceDeviceID,
		&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &requested, &transferred, &purchased, &delivered, &good, &damaged, &remaining,
		&it.DefaultSourceOutletID, &it.Status, &it.CreatedAt,
		&it.PurchaseRequestNumbers, &it.PurchaseOrderNumbers, &it.GoodsReceiptNumbers, &it.VendorBillNumbers, &it.TransferNumbers); err != nil {
		return it, err
	}
	it.QuantityRequested = irDecimal(requested)
	it.QuantityTransferred = irDecimal(transferred)
	it.QuantityPurchased = irDecimal(purchased)
	it.QuantityRemaining = irDecimal(remaining)
	it.QuantityDelivered = irDecimal(delivered)
	it.QuantityGood = irDecimal(good)
	it.QuantityDamaged = irDecimal(damaged)
	it.SourceOutletID = it.DefaultSourceOutletID
	fillTriageDerivedFields(&it)
	return it, nil
}

// TriageLinesByIDs loads the selected triage lines, ignoring lines that are no
// longer pending so a stale checkbox can never double-allocate.
func (r *Repository) TriageLinesByIDs(ctx context.Context, exec DBTX, ids []string) ([]TriageLineRow, error) {
	if len(ids) == 0 {
		return []TriageLineRow{}, nil
	}
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, triageLineDetailSelect+`
		WHERE iri.id = ANY($1::uuid[])
		  AND ir.status IN ('APPROVED', 'PROCESSING', 'PARTIALLY_FULFILLED')
		  AND (`+irflow.CapacityExpr("iri")+`) > 0
		ORDER BY ir.urgency DESC, ir.created_at ASC, iri.id ASC`, ids)
	if err != nil {
		return nil, fmt.Errorf("ambil baris triage terpilih: %w", err)
	}
	defer rows.Close()
	out := make([]TriageLineRow, 0, len(ids))
	for rows.Next() {
		line, err := scanTriageLineDetail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

func (r *Repository) CreateBulkPurchaseRequest(ctx context.Context, exec DBTX, number string, departmentID, destinationOutletID, companyID int,
	urgency, priority, expectedDate, notes, actorID string, itemRequestID *string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_requests
		(purchase_request_number, requested_by_user_id, requesting_department_id, destination_outlet_id,
		 buyer_company_id, purpose, urgency, priority, expected_delivery_date, notes, status, item_request_id)
		VALUES ($1, $2::uuid, $3, $4, $5, 'OUTLET_REQUISITION', $6, $7, NULLIF($8,'')::date, $9, 'SUBMITTED', $10::uuid)
		RETURNING id::text`,
		number, actorID, departmentID, destinationOutletID, companyID, urgency, priority, expectedDate, notes, itemRequestID).Scan(&id); err != nil {
		return "", fmt.Errorf("buat permintaan pembelian gabungan: %w", err)
	}
	return id, nil
}

func (r *Repository) AddPurchaseRequestItemRaw(ctx context.Context, exec DBTX, purchaseRequestID string, line TriageLineRow,
	unitID int, quantity decimal.Decimal, companyID int) (string, error) {
	spec, err := r.normalizePurchaseRequestItem(ctx, exec, purchaseRequestItemSpec{
		ItemType:          line.ItemType,
		ProductID:         line.ProductID,
		IngredientID:      line.IngredientID,
		DeviceType:        line.DeviceType,
		DeviceName:        line.DeviceName,
		DeviceBrand:       line.DeviceBrand,
		DeviceModel:       line.DeviceModel,
		ReferenceDeviceID: line.ReferenceDeviceID,
		UnitID:            unitID,
	})
	if err != nil {
		return "", err
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_request_items
		(purchase_request_id, item_type, product_id, ingredient_id, device_type, device_name, device_brand,
		 device_model, reference_device_id, unit_id, quantity_requested, buyer_company_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id::text`,
		purchaseRequestID, spec.ItemType, spec.ProductID, spec.IngredientID,
		spec.DeviceType, spec.DeviceName, spec.DeviceBrand, spec.DeviceModel, spec.ReferenceDeviceID,
		spec.UnitID, quantity, companyID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan item permintaan pembelian: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertPurchaseRequestLink(ctx context.Context, exec DBTX, itemRequestID, itemRequestItemID,
	purchaseRequestID, purchaseRequestItemID string, quantity decimal.Decimal, actorID string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.item_request_purchase_request_links
		(item_request_id, item_request_item_id, purchase_request_id, purchase_request_item_id, quantity, status, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'ACTIVE', $6::uuid)`,
		itemRequestID, itemRequestItemID, purchaseRequestID, purchaseRequestItemID, quantity, actorID)
	if err != nil {
		return fmt.Errorf("tautkan permintaan barang ke permintaan pembelian: %w", err)
	}
	return nil
}

func (r *Repository) InsertTransferLink(ctx context.Context, exec DBTX, itemRequestID, itemRequestItemID,
	stockTransferID, stockTransferItemID string, quantity decimal.Decimal, actorID string) error {
	_, err := exec.Exec(ctx, `INSERT INTO inventory.item_request_transfer_links
		(item_request_id, item_request_item_id, stock_transfer_id, stock_transfer_item_id, quantity, status, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'ACTIVE', $6::uuid)`,
		itemRequestID, itemRequestItemID, stockTransferID, stockTransferItemID, quantity, actorID)
	if err != nil {
		return fmt.Errorf("tautkan permintaan barang ke transfer: %w", err)
	}
	return nil
}

// AddStockTransferItemForLine inserts a transfer item straight from a triage
// line, keeping the requested unit implicit (base unit of the item). DEVICE
// lines are handed to the shared allocator together with the unit ids picked by
// the officer; an empty list makes the allocator choose spec-matching units.
func (r *Repository) AddStockTransferItemForLine(ctx context.Context, exec DBTX, transferID string, line TriageLineRow,
	quantity decimal.Decimal, deviceIDs []int) (string, error) {
	if line.ItemType == "DEVICE" {
		ids, err := r.AllocateTransferDevicesForLine(ctx, exec, transferID, line, quantity, deviceIDs)
		if err != nil {
			return "", err
		}
		return ids[0], nil
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, ingredient_id, quantity_requested)
		VALUES ($1::uuid, $2, $3, $4, $5) RETURNING id::text`,
		transferID, line.ItemType, line.ProductID, line.IngredientID, quantity).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan item transfer: %w", err)
	}
	return id, nil
}

// SyncItemRequestDeliveriesForTransfer increments the physically delivered
// quantity of every request line fulfilled by a transfer and recomputes each
// affected request status inside the same transaction.
func (r *Repository) SyncItemRequestDeliveriesForTransfer(ctx context.Context, exec DBTX, transferID string) error {
	if _, err := exec.Exec(ctx, `
		WITH alloc AS (
			SELECT item_request_item_id, stock_transfer_item_id, quantity
			FROM inventory.item_request_transfer_links
			WHERE stock_transfer_id = $1::uuid AND status = 'ACTIVE'
			UNION ALL
			SELECT f.item_request_item_id, f.stock_transfer_item_id, f.allocated_quantity
			FROM inventory.item_request_fulfillments f
			WHERE f.stock_transfer_id = $1::uuid AND f.stock_transfer_item_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM inventory.item_request_transfer_links l
			                  WHERE l.stock_transfer_id = $1::uuid)
		), received AS (
			SELECT sti.id, sti.quantity_sent, sti.quantity_received
			FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = $1::uuid
		), delta AS (
			SELECT a.item_request_item_id,
				SUM(CASE WHEN r.quantity_sent > 0 THEN a.quantity * (r.quantity_received / r.quantity_sent) ELSE r.quantity_received END) AS qty
			FROM alloc a JOIN received r ON r.id = a.stock_transfer_item_id
			GROUP BY a.item_request_item_id
		)
		UPDATE inventory.item_request_items iri
		SET quantity_delivered = LEAST(iri.quantity_requested, iri.quantity_delivered + d.qty)
		FROM delta d
		WHERE iri.id = d.item_request_item_id`, transferID); err != nil {
		return fmt.Errorf("sinkronkan kuantitas diterima permintaan: %w", err)
	}
	irRows, err := exec.Query(ctx, `
		SELECT DISTINCT item_request_id::text
		FROM (
			SELECT item_request_id FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid
			UNION
			SELECT item_request_id FROM inventory.item_request_fulfillments WHERE stock_transfer_id = $1::uuid
		) affected`, transferID)
	if err != nil {
		return err
	}
	defer irRows.Close()
	ids := make([]string, 0)
	for irRows.Next() {
		var id string
		if err := irRows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		if _, err := r.RecalculateItemRequestStatus(ctx, exec, id); err != nil {
			return err
		}
	}
	return nil
}

// RecalculateItemRequestStatuses refreshes several requests in one transaction.
func (r *Repository) RecalculateItemRequestStatuses(ctx context.Context, exec DBTX, ids []string) ([]string, error) {
	statuses := make([]string, 0, len(ids))
	for _, id := range ids {
		status, err := r.RecalculateItemRequestStatus(ctx, exec, id)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// RollbackTransferLinks marks every link of a rejected/cancelled transfer and
// removes its contribution to the request allocations, then recomputes status.
func (r *Repository) RollbackTransferLinks(ctx context.Context, exec DBTX, transferID, linkStatus string) ([]string, error) {
	linkStatus = strings.ToUpper(strings.TrimSpace(linkStatus))
	if linkStatus != "REJECTED" && linkStatus != "CANCELLED" {
		return nil, fmt.Errorf("status pembatalan tautan tidak dikenal: %s", linkStatus)
	}
	irRows, err := exec.Query(ctx, `SELECT DISTINCT item_request_id::text
		FROM (
			SELECT item_request_id FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid
			UNION
			SELECT item_request_id FROM inventory.item_request_fulfillments WHERE stock_transfer_id = $1::uuid
		) affected`, transferID)
	if err != nil {
		return nil, err
	}
	irIDs := make([]string, 0)
	for irRows.Next() {
		var id string
		if err := irRows.Scan(&id); err != nil {
			irRows.Close()
			return nil, err
		}
		irIDs = append(irIDs, id)
	}
	irRows.Close()

	if _, err := exec.Exec(ctx, `UPDATE inventory.item_request_transfer_links
		SET status = $2, updated_at = NOW()
		WHERE stock_transfer_id = $1::uuid AND status = 'ACTIVE'`, transferID, linkStatus); err != nil {
		return nil, fmt.Errorf("tandai tautan transfer: %w", err)
	}

	// Prefer explicit links; only fall back to legacy fulfilment rows when no
	// link exists, so a bulk triage line is never subtracted twice.
	if _, err := exec.Exec(ctx, `WITH alloc AS (
			SELECT item_request_item_id, quantity FROM inventory.item_request_transfer_links
			WHERE stock_transfer_id = $1::uuid AND status = $2
			UNION ALL
			SELECT f.item_request_item_id, f.allocated_quantity FROM inventory.item_request_fulfillments f
			WHERE f.stock_transfer_id = $1::uuid
			  AND NOT EXISTS (SELECT 1 FROM inventory.item_request_transfer_links l WHERE l.stock_transfer_id = $1::uuid)
		), delta AS (
			SELECT item_request_item_id, SUM(quantity) qty FROM alloc GROUP BY item_request_item_id
		)
		UPDATE inventory.item_request_items iri
		SET quantity_transferred = GREATEST(0, iri.quantity_transferred - d.qty)
		FROM delta d WHERE iri.id = d.item_request_item_id`, transferID, linkStatus); err != nil {
		return nil, fmt.Errorf("kembalikan alokasi transfer: %w", err)
	}
	for _, id := range irIDs {
		if _, err := r.RecalculateItemRequestStatus(ctx, exec, id); err != nil {
			return nil, err
		}
	}
	return irIDs, nil
}

// InsertPurchasingAudit records the purchasing-side trail for a purchase
// request created from triage. It uses the shared transaction so an audit
// failure still rolls the whole conversion back.
func (r *Repository) InsertPurchasingAudit(ctx context.Context, exec DBTX, entityType, entityID, action, actorID string, outletID *int, reason *string, oldValues, newValues any) error {
	_, err := exec.Exec(ctx, `INSERT INTO purchasing.purchasing_audit_logs
		(entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
		VALUES ($1, $2::uuid, $3, NULLIF($4, '')::uuid,
			(SELECT full_name FROM iam.users WHERE id = NULLIF($4, '')::uuid),
			$5, $6, $7::jsonb, $8::jsonb)`,
		entityType, entityID, action, actorID, outletID, reason, jsonString(oldValues), jsonString(newValues))
	if err != nil {
		return fmt.Errorf("catat audit pengadaan dari triage: %w", err)
	}
	return nil
}

// FirstActiveDepartmentID is the last-resort fallback when a converted request
// carries no department, keeping the purchasing foreign key non-null.
func (r *Repository) FirstActiveDepartmentID(ctx context.Context, exec DBTX) (int, error) {
	var id int
	if err := exec.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		return 0, fmt.Errorf("cari departemen aktif: %w", err)
	}
	return id, nil
}
