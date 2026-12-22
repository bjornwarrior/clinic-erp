package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

const transferSelect = `SELECT t.id::text, t.transfer_number, t.source_outlet_id, so.name, t.target_outlet_id, to2.name,
	t.status, t.requested_by_user_id::text, ru.full_name, au.full_name, t.requested_at, t.approved_at,
	t.received_at, t.notes
	FROM inventory.stock_transfers t
	JOIN master.outlets so ON so.id = t.source_outlet_id
	JOIN master.outlets to2 ON to2.id = t.target_outlet_id
	LEFT JOIN iam.users ru ON ru.id = t.requested_by_user_id
	LEFT JOIN iam.users au ON au.id = t.approved_by_user_id
	LEFT JOIN LATERAL (
		SELECT s.id, s.estimated_arrival_at
		FROM delivery.shipments s
		WHERE s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = t.id
		  AND s.status <> 'CANCELLED'
		ORDER BY s.created_at DESC, s.id DESC LIMIT 1
	) s ON TRUE`

// transferSortColumns is a strict whitelist: user input never reaches the SQL
// string, only these pre-approved expressions.
var transferSortColumns = map[string]string{
	"transfer_number":    "t.transfer_number",
	"source_outlet_name": "so.name",
	"target_outlet_name": "to2.name",
	"item_count":         "(SELECT COUNT(*) FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = t.id)",
	"requested_at":       "t.requested_at",
	"estimated_arrival":  "s.estimated_arrival_at",
	"status":             "t.status",
}

func transferFilterWhere(f domain.TransferFilter) (string, []any) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(t.source_outlet_id = "+p+" OR t.target_outlet_id = "+p+")")
		args = append(args, *f.OutletID)
		idx++
	}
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
	if strings.TrimSpace(f.DateFrom) != "" {
		conditions = append(conditions, "t.requested_at::date >= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateFrom))
		idx++
	}
	if strings.TrimSpace(f.DateTo) != "" {
		conditions = append(conditions, "t.requested_at::date <= $"+strconv.Itoa(idx)+"::date")
		args = append(args, strings.TrimSpace(f.DateTo))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(t.transfer_number ILIKE '%' || "+p+" || '%' OR t.notes ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func transferOrderBy(sortBy, sortDir string) string {
	expr, ok := transferSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY t.requested_at DESC, t.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, t.id DESC"
}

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

func (r *Repository) ListTransfers(ctx context.Context, f domain.TransferFilter) ([]domain.TransferRow, int64, *domain.TransferSummary, error) {
	where, args := transferFilterWhere(f)
	base := ` FROM inventory.stock_transfers t
		JOIN master.outlets so ON so.id = t.source_outlet_id
		JOIN master.outlets to2 ON to2.id = t.target_outlet_id
		LEFT JOIN iam.users ru ON ru.id = t.requested_by_user_id
		LEFT JOIN iam.users au ON au.id = t.approved_by_user_id
		LEFT JOIN LATERAL (
			SELECT s.id, s.estimated_arrival_at
			FROM delivery.shipments s
			WHERE s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = t.id
			  AND s.status <> 'CANCELLED'
			ORDER BY s.created_at DESC, s.id DESC LIMIT 1
		) s ON TRUE`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("count transfer: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(len(args)+1)
	offsetIdx := "$" + strconv.Itoa(len(args)+2)
	queryArgs := append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)
	query := transferSelect + where + transferOrderBy(f.SortBy, f.SortDir) + " LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("list transfer: %w", err)
	}
	defer rows.Close()
	items := make([]domain.TransferRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		it, err := scanTransferHeader(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, *it)
		ids = append(ids, it.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}
	if err := r.loadTransferChildren(ctx, r.db, items, ids); err != nil {
		return nil, 0, nil, err
	}
	summary, err := r.transferSummary(ctx, base, where, args)
	if err != nil {
		return nil, 0, nil, err
	}
	return items, total, summary, nil
}

func (r *Repository) transferSummary(ctx context.Context, base, where string, args []any) (*domain.TransferSummary, error) {
	var s domain.TransferSummary
	err := r.db.QueryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE t.status IN ('DRAFT', 'REQUESTED')),
		COUNT(*) FILTER (WHERE t.status = 'IN_TRANSIT'),
		COUNT(*) FILTER (WHERE t.status = 'COMPLETED'
			AND t.received_at IS NOT NULL
			AND date_trunc('month', t.received_at) = date_trunc('month', NOW()))`+base+where, args...).
		Scan(&s.PendingApproval, &s.InTransit, &s.CompletedThisMonth)
	if err != nil {
		return nil, fmt.Errorf("ringkasan transfer: %w", err)
	}
	return &s, nil
}

func (r *Repository) loadTransferChildren(ctx context.Context, exec DBTX, items []domain.TransferRow, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := exec.Query(ctx, `SELECT ti.id::text, ti.stock_transfer_id::text, ti.item_type, ti.product_id, ti.ingredient_id,
		ti.device_id, dv.device_code, dv.device_name, dv.device_type, dv.serial_number,
		COALESCE(p.unit_id, i.unit_id, (SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1)),
		COALESCE(p.sku, i.code, CASE WHEN ti.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, dv.device_name), ti.batch_id::text, b.batch_number, b.expiry_date::text,
		ti.quantity_requested::float8, ti.quantity_sent::float8, ti.quantity_received::float8, ti.quantity_damaged::float8,
		ti.unit_cost::float8,
		COALESCE(u.code, CASE WHEN ti.item_type = 'DEVICE' THEN 'PCS' ELSE '' END)
		FROM inventory.stock_transfer_items ti
		LEFT JOIN master.products p ON p.id = ti.product_id
		LEFT JOIN master.ingredients i ON i.id = ti.ingredient_id
		LEFT JOIN master.devices dv ON dv.id = ti.device_id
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
		if err := rows.Scan(&it.ID, &parent, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.DeviceID, &it.DeviceCode, &it.DeviceName, &it.DeviceType, &it.DeviceSerialNumber,
			&it.UnitID, &it.ItemCode, &it.ItemName,
			&it.BatchID, &it.BatchNumber, &it.ExpiryDate, &it.QuantityRequested, &it.QuantitySent,
			&it.QuantityReceived, &it.QuantityDamaged, &it.UnitCost, &it.UnitCode); err != nil {
			return err
		}
		it.SerialNumber = it.DeviceSerialNumber
		byTransfer[parent] = append(byTransfer[parent], it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	srows, err := exec.Query(ctx, `SELECT s.reference_id::text, s.id::text, s.shipment_number, s.shipment_scope, s.status,
		s.courier_id, c.name, s.driver_name, s.vehicle_plate_number, s.tracking_number,
		s.shipped_at::text, s.estimated_arrival_at::text, s.delivered_at::text,
		COALESCE((SELECT SUM(fc.amount * fc.exchange_rate) FROM delivery.freight_costs fc WHERE fc.shipment_id = s.id), 0)::float8,
		s.notes
		FROM delivery.shipments s
		LEFT JOIN master.couriers c ON c.id = s.courier_id
		WHERE s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = ANY($1::uuid[])
		  AND s.status <> 'CANCELLED'
		ORDER BY s.created_at ASC, s.id ASC`, ids)
	if err != nil {
		return fmt.Errorf("ambil pengiriman transfer: %w", err)
	}
	defer srows.Close()
	shipments := map[string]*domain.TransferShipment{}
	for srows.Next() {
		var parent string
		var sh domain.TransferShipment
		if err := srows.Scan(&parent, &sh.ID, &sh.ShipmentNumber, &sh.ShipmentScope, &sh.ShipmentStatus,
			&sh.CourierID, &sh.CourierName, &sh.DriverName, &sh.VehiclePlateNumber, &sh.TrackingNumber,
			&sh.ShippedAt, &sh.EstimatedArrival, &sh.ReceivedAt, &sh.ShippingCost, &sh.Notes); err != nil {
			return err
		}
		if _, exists := shipments[parent]; !exists {
			shipments[parent] = &sh
		}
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

func (r *Repository) InsertTransfer(ctx context.Context, exec DBTX, number string, sourceOutletID, targetOutletID int, requestedBy, status string, notes *string, goodsReceiptID, itemRequestID *string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, notes,
		 goods_receipt_id, item_request_id)
		VALUES ($1, $2, $3, $4::uuid, $5, $6, $7::uuid, $8::uuid) RETURNING id::text`,
		number, sourceOutletID, targetOutletID, requestedBy, status, notes, goodsReceiptID, itemRequestID).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat transfer: %w", err)
	}
	return id, nil
}

// GoodsReceiptExists memeriksa keberadaan dokumen penerimaan barang untuk
// tautan distribusi pasca-GRN.
func (r *Repository) GoodsReceiptExists(ctx context.Context, exec DBTX, id string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchasing.goods_receipts WHERE id = $1::uuid)`, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa penerimaan barang: %w", err)
	}
	return exists, nil
}

// ItemRequestExists memeriksa keberadaan permintaan barang cabang sebagai
// asal transfer.
func (r *Repository) ItemRequestExists(ctx context.Context, exec DBTX, id string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory.item_requests WHERE id = $1::uuid)`, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa permintaan barang: %w", err)
	}
	return exists, nil
}

// DeviceGoodsReceiptID mengembalikan GRN asal satu unit perangkat agar
// transfer manual tetap tertaut ke penerimaan barangnya.
func (r *Repository) DeviceGoodsReceiptID(ctx context.Context, exec DBTX, deviceID int) (*string, error) {
	var goodsReceiptID *string
	if err := exec.QueryRow(ctx, `SELECT goods_receipt_id::text FROM master.devices WHERE id = $1`, deviceID).Scan(&goodsReceiptID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("ambil penerimaan barang perangkat: %w", err)
	}
	if goodsReceiptID != nil && strings.TrimSpace(*goodsReceiptID) == "" {
		return nil, nil
	}
	return goodsReceiptID, nil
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

// AllocateTransferDevices exposes the triage device allocator so manual
// transfers can also lock AVAILABLE units out of the source outlet.
func (r *Repository) AllocateTransferDevices(ctx context.Context, exec DBTX, transferID string, referenceDeviceID *int, quantity decimal.Decimal) ([]string, error) {
	return r.allocateTransferDevices(ctx, exec, transferID, referenceDeviceID, quantity)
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

// MoveDeviceOutlet transfers a device unit to the destination outlet and sets
// its operational status (AVAILABLE when received whole, MAINTENANCE when
// damaged in transit).
func (r *Repository) MoveDeviceOutlet(ctx context.Context, exec DBTX, deviceID, outletID int, status string) error {
	_, err := exec.Exec(ctx, `UPDATE master.devices
		SET outlet_id = $2, operational_status = $3, updated_at = NOW() WHERE id = $1`, deviceID, outletID, status)
	if err != nil {
		return fmt.Errorf("pindahkan perangkat antar cabang: %w", err)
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

// TransferFreightPosted reports whether the shipping cost of a transfer has
// already been distributed into landed cost, so a partial receive never charges
// the same freight twice.
func (r *Repository) TransferFreightPosted(ctx context.Context, exec DBTX, transferID string) (bool, error) {
	var exists bool
	err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM inventory.cost_adjustments
		WHERE source_document_type = 'STOCK_TRANSFER' AND source_document_id = $1::uuid)`, transferID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("periksa landed cost transfer: %w", err)
	}
	return exists, nil
}

// TransferFreightByItemType sums capitalized freight adjustments per item type
// for a transfer so STOCK_TRANSFER_COMPLETE moves landed cost with the goods.
func (r *Repository) TransferFreightByItemType(ctx context.Context, exec DBTX, transferID string) (map[string]decimal.Decimal, error) {
	rows, err := exec.Query(ctx, `SELECT item_type, COALESCE(SUM(amount), 0)::text
		FROM inventory.cost_adjustments
		WHERE source_document_type = 'STOCK_TRANSFER' AND source_document_id = $1::uuid
		GROUP BY item_type`, transferID)
	if err != nil {
		return nil, fmt.Errorf("ambil landed cost transfer per jenis item: %w", err)
	}
	defer rows.Close()
	out := map[string]decimal.Decimal{}
	for rows.Next() {
		var itemType, raw string
		if err := rows.Scan(&itemType, &raw); err != nil {
			return nil, err
		}
		value, parseErr := decimal.NewFromString(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("parsing landed cost transfer: %w", parseErr)
		}
		out[strings.ToUpper(strings.TrimSpace(itemType))] = out[strings.ToUpper(strings.TrimSpace(itemType))].Add(value)
	}
	return out, rows.Err()
}

// InsertTransferFreightAdjustment stores one allocated freight cost row tied to
// the source transfer document.
func (r *Repository) InsertTransferFreightAdjustment(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, batchID *string, amount float64, notes, actorID, transferID string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.cost_adjustments
		(item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
		 source_document_type, source_document_id, notes, posted_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, 'FREIGHT', $6, 'STOCK_TRANSFER', $7::uuid, $8, $9::uuid)
		RETURNING id::text`,
		itemType, productID, ingredientID, outletID, batchID, amount, transferID, notes, actorID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("simpan ongkos kirim transfer: %w", err)
	}
	return id, nil
}

// ---------------------------------------------------------------------------
// Stock counts (opname)
// ---------------------------------------------------------------------------

func (r *Repository) ListCouriers(ctx context.Context) ([]domain.CourierOption, error) {
	rows, err := r.db.Query(ctx, `SELECT id, code, name, courier_type,
		driver_name, driver_phone, vehicle_plate_number, vehicle_type, outlet_id
		FROM master.couriers WHERE is_active = true ORDER BY courier_type, name`)
	if err != nil {
		return nil, fmt.Errorf("daftar kurir: %w", err)
	}
	defer rows.Close()
	out := make([]domain.CourierOption, 0)
	for rows.Next() {
		var c domain.CourierOption
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.CourierType,
			&c.DriverName, &c.DriverPhone, &c.VehiclePlateNumber, &c.VehicleType, &c.OutletID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Idempotent offline delta sync
// ---------------------------------------------------------------------------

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
