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
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

var goodsReceiptSortColumns = map[string]string{
	"goods_receipt_number":  "gr.goods_receipt_number",
	"received_at":           "gr.received_at",
	"purchase_order_number": "po.purchase_order_number",
	"vendor_name":           "v.name",
	"outlet_name":           "o.name",
	"shipping_cost":         "gr.shipping_cost",
	"status":                "gr.status",
}

const goodsReceiptBase = `
FROM purchasing.goods_receipts gr
JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
JOIN master.vendors v ON v.id = po.vendor_id
JOIN master.outlets o ON o.id = gr.destination_outlet_id
JOIN master.companies c ON c.id = gr.receiver_company_id
LEFT JOIN master.couriers cr ON cr.id = gr.courier_id
LEFT JOIN iam.users ru ON ru.id = gr.received_by_user_id`

func goodsReceiptConditions(f domain.GoodsReceiptFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("gr.destination_outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("gr.destination_outlet_id = %s", *outletScope)
	}
	if f.VendorID != nil {
		add("po.vendor_id = %s", *f.VendorID)
	}
	if f.CourierID != nil {
		add("gr.courier_id = %s", *f.CourierID)
	}
	if v := strings.TrimSpace(f.CostAllocationMethod); v != "" {
		add("gr.cost_allocation_method = %s", v)
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		add("gr.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("gr.received_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("gr.received_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(gr.goods_receipt_number ILIKE %s OR po.purchase_order_number ILIKE %s OR COALESCE(gr.tracking_number, '') ILIKE %s
			  OR COALESCE(gr.shipping_carrier_name, '') ILIKE %s
			  OR EXISTS (SELECT 1 FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id AND gri.batch_number ILIKE %s))`,
			argument(idx), argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) ListGoodsReceipts(ctx context.Context, f domain.GoodsReceiptFilter, outletScope *int) ([]domain.GoodsReceiptRow,
	int64, *domain.GoodsReceiptSummary, error) {
	where, args := goodsReceiptConditions(f, outletScope)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+goodsReceiptBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung penerimaan barang: %w", err)
	}
	summary := &domain.GoodsReceiptSummary{}
	var shipping string
	summarySQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE gr.status = 'DRAFT'),
		COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id AND gri.quantity_rejected > 0)),
		COALESCE(SUM(gr.shipping_cost) FILTER (WHERE gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')
			AND gr.shipping_cost_paid_by IN ('BUYER', 'SHARED')), 0)::text
		` + goodsReceiptBase + " " + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&summary.TotalReceipts, &summary.DraftReceipts,
		&summary.ReceiptsWithReject, &shipping); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan penerimaan barang: %w", err)
	}
	summary.TotalShippingCost = dec(shipping)

	query := `SELECT gr.id::text, gr.goods_receipt_number, gr.shipment_id::text, gr.purchase_order_id::text, po.purchase_order_number,
		po.vendor_id, v.name, gr.receiver_company_id, c.name, gr.destination_outlet_id, o.name,
		gr.courier_id, cr.name, gr.shipping_carrier_name, gr.tracking_number,
		gr.shipping_cost::text, gr.shipping_cost_paid_by, gr.cost_allocation_method,
		gr.received_by_user_id::text, ru.full_name, gr.received_at, gr.status, gr.notes,
		(SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_accepted), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_rejected), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		gr.created_at, gr.updated_at
		` + goodsReceiptBase + " " + where + " ORDER BY " +
		sortedClause(f.SortBy, f.SortDir, goodsReceiptSortColumns, "gr.received_at DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar penerimaan barang: %w", err)
	}
	defer rows.Close()
	out := make([]domain.GoodsReceiptRow, 0)
	for rows.Next() {
		row, err := scanGoodsReceiptHeader(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, *row)
	}
	return out, total, summary, rows.Err()
}

func scanGoodsReceiptHeader(row rowScanner) (*domain.GoodsReceiptRow, error) {
	var out domain.GoodsReceiptRow
	var shipping, accepted, rejected string
	var receivedByName *string
	if err := row.Scan(&out.ID, &out.GoodsReceiptNumber, &out.ShipmentID, &out.PurchaseOrderID, &out.PurchaseOrderNumber,
		&out.VendorID, &out.VendorName, &out.ReceiverCompanyID, &out.CompanyName,
		&out.DestinationOutletID, &out.OutletName, &out.CourierID, &out.CourierName,
		&out.ShippingCarrierName, &out.TrackingNumber, &shipping, &out.ShippingCostPaidBy,
		&out.CostAllocationMethod, &out.ReceivedByUserID, &receivedByName, &out.ReceivedAt,
		&out.Status, &out.Notes, &out.ItemCount, &accepted, &rejected, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	out.ReceivedByName = receivedByName
	out.ShippingCost = dec(shipping)
	out.TotalAccepted = dec(accepted)
	out.TotalRejected = dec(rejected)
	return &out, nil
}

func (r *Repository) GetGoodsReceipt(ctx context.Context, exec DBTX, id string) (*domain.GoodsReceiptRow, error) {
	query := `SELECT gr.id::text, gr.goods_receipt_number, gr.shipment_id::text, gr.purchase_order_id::text, po.purchase_order_number,
		po.vendor_id, v.name, gr.receiver_company_id, c.name, gr.destination_outlet_id, o.name,
		gr.courier_id, cr.name, gr.shipping_carrier_name, gr.tracking_number,
		gr.shipping_cost::text, gr.shipping_cost_paid_by, gr.cost_allocation_method,
		gr.received_by_user_id::text, ru.full_name, gr.received_at, gr.status, gr.notes,
		(SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_accepted), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_rejected), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		gr.created_at, gr.updated_at
		` + goodsReceiptBase + ` WHERE gr.id = $1`
	row, err := scanGoodsReceiptHeader(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil penerimaan barang: %w", err)
	}
	row.Items, err = r.goodsReceiptItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	row.WriteOffs, err = r.goodsReceiptWriteOffs(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	// Unit perangkat terdaftar diikat lewat master.devices.goods_receipt_id
	// (diisi saat posting GRN); hanya relevan bila penerimaan punya baris.
	if len(row.Items) > 0 {
		devices, err := r.registeredDevices(ctx, exec, id)
		if err != nil {
			return nil, err
		}
		row.RegisteredDevices = devices
	}
	return row, nil
}

// registeredDevices lists every device unit registered from this receipt,
// including the originating item-request outlet when the unit was requested
// by another branch.
func (r *Repository) registeredDevices(ctx context.Context, exec DBTX, receiptID string) ([]domain.RegisteredDeviceRow, error) {
	rows, err := exec.Query(ctx, `SELECT d.id, d.device_code, d.device_name, d.device_type, d.serial_number,
		d.operational_status, d.outlet_id, o.name,
		d.item_request_id::text, ir.requesting_outlet_id, io.name
		FROM master.devices d
		JOIN master.outlets o ON o.id = d.outlet_id
		LEFT JOIN inventory.item_requests ir ON ir.id = d.item_request_id
		LEFT JOIN master.outlets io ON io.id = ir.requesting_outlet_id
		WHERE d.goods_receipt_id = $1::uuid
		ORDER BY d.device_code`, receiptID)
	if err != nil {
		return nil, fmt.Errorf("ambil perangkat terdaftar pada penerimaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.RegisteredDeviceRow, 0)
	for rows.Next() {
		var device domain.RegisteredDeviceRow
		if err := rows.Scan(&device.ID, &device.DeviceCode, &device.DeviceName, &device.DeviceType,
			&device.SerialNumber, &device.OperationalStatus, &device.CurrentOutletID, &device.CurrentOutletName,
			&device.ItemRequestID, &device.TargetIROutletID, &device.TargetIROutletName); err != nil {
			return nil, err
		}
		out = append(out, device)
	}
	return out, rows.Err()
}

// goodsReceiptWriteOffs lists destroy-on-site write-offs sourced from this GRN.
func (r *Repository) goodsReceiptWriteOffs(ctx context.Context, exec DBTX, id string) ([]domain.GoodsReceiptWriteOff, error) {
	rows, err := exec.Query(ctx, `SELECT id::text, write_off_number, status, COALESCE(settlement_scheme, '')
		FROM waste.stock_write_offs
		WHERE source_type = 'GOODS_RECEIPT_REJECTION' AND source_document_id = $1::uuid
		ORDER BY created_at`, id)
	if err != nil {
		return nil, fmt.Errorf("ambil pemusnahan penerimaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.GoodsReceiptWriteOff, 0)
	for rows.Next() {
		var w domain.GoodsReceiptWriteOff
		if err := rows.Scan(&w.ID, &w.WriteOffNumber, &w.Status, &w.SettlementScheme); err != nil {
			return nil, err
		}
		w.StatusLabel = goodsReceiptWriteOffStatusLabel(w.Status)
		w.SettlementSchemeLabel = goodsReceiptSettlementLabel(w.SettlementScheme)
		out = append(out, w)
	}
	return out, rows.Err()
}

func goodsReceiptWriteOffStatusLabel(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "DRAFT":
		return "Draf"
	case "SUBMITTED":
		return "Diajukan"
	case "APPROVED":
		return "Disetujui"
	case "REJECTED":
		return "Ditolak"
	case "CANCELLED":
		return "Dibatalkan"
	default:
		return "Pemusnahan"
	}
}

func goodsReceiptSettlementLabel(scheme string) string {
	switch strings.ToUpper(strings.TrimSpace(scheme)) {
	case "FINANCIAL_CREDIT":
		return "Kredit Finansial"
	case "REPLACEMENT":
		return "Penggantian Barang"
	case "INTERNAL_LOSS":
		return "Kerugian Internal"
	default:
		return ""
	}
}

// ActiveGoodsReceiptForShipment returns the number of the non-cancelled GRN
// already attached to a shipment, if any. It enforces the 1:1 shipment-to-GRN
// relation in addition to the partial unique index.
func (r *Repository) ActiveGoodsReceiptForShipment(ctx context.Context, exec DBTX, shipmentID string) (string, error) {
	var number string
	err := exec.QueryRow(ctx, `SELECT goods_receipt_number FROM purchasing.goods_receipts
		WHERE shipment_id = $1::uuid AND status <> 'CANCELLED'
		ORDER BY created_at DESC LIMIT 1`, shipmentID).Scan(&number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cek penerimaan barang untuk pengiriman: %w", err)
	}
	return number, nil
}

// IncrementRejectedResolvedQuantity atomically consumes rejected quantity so a
// line cannot be returned and destroyed twice.
func (r *Repository) IncrementRejectedResolvedQuantity(ctx context.Context, exec DBTX, itemID string, quantity decimal.Decimal) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipt_items
		SET rejected_resolved_quantity = rejected_resolved_quantity + $2
		WHERE id = $1::uuid
		  AND rejected_resolved_quantity + $2 <= quantity_rejected`, itemID, quantity)
	if err != nil {
		return fmt.Errorf("perbarui kuantitas ditolak terselesaikan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kuantitas ditolak yang tersisa tidak mencukupi", ErrInvalidInput)
	}
	return nil
}

func (r *Repository) goodsReceiptItems(ctx context.Context, exec DBTX, receiptID string) ([]domain.GoodsReceiptItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT gri.id::text, gri.goods_receipt_id::text, gri.purchase_order_item_id::text,
		gri.item_type, gri.product_id, gri.ingredient_id,
		gri.device_type, gri.device_name, gri.device_brand, gri.device_model, gri.reference_device_id,
		COALESCE(p.sku, i.code, CASE WHEN gri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, gri.device_name),
		gri.unit_id, u.code, u.name,
		gri.quantity_ordered::text, gri.quantity_received::text, gri.quantity_accepted::text, gri.quantity_rejected::text,
		gri.rejected_resolved_quantity::text,
		gri.batch_id::text, gri.batch_number, gri.expiry_date::text, gri.rejection_reason,
		COALESCE(gri.serial_numbers::text, '[]'),
		COALESCE(gri.device_serial_numbers::text, '[]'),
		gri.created_device_ids,
		(SELECT bs.quantity::text
			FROM inventory.batch_stocks bs
			JOIN purchasing.goods_receipts gr2 ON gr2.id = gri.goods_receipt_id
			WHERE bs.batch_id = gri.batch_id AND bs.outlet_id = gr2.destination_outlet_id
			LIMIT 1),
		COALESCE(p.weight_gram, i.weight_gram, 0)::text,
		COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::text,
		poi.unit_price::text, poi.discount_amount::text,
		gri.created_at
		FROM purchasing.goods_receipt_items gri
		JOIN purchasing.purchase_order_items poi ON poi.id = gri.purchase_order_item_id
		JOIN master.units u ON u.id = gri.unit_id
		LEFT JOIN master.products p ON p.id = gri.product_id
		LEFT JOIN master.ingredients i ON i.id = gri.ingredient_id
		WHERE gri.goods_receipt_id = $1
		ORDER BY COALESCE(p.name, i.name, gri.device_name)`, receiptID)
	if err != nil {
		return nil, fmt.Errorf("ambil item penerimaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.GoodsReceiptItemRow, 0)
	for rows.Next() {
		var item domain.GoodsReceiptItemRow
		var qtyOrdered, qtyReceived, qtyAccepted, qtyRejected, qtyResolved, weight, volume, price, discount string
		var serialRaw, deviceSerialRaw string
		var availableBatch *string
		if err := rows.Scan(&item.ID, &item.GoodsReceiptID, &item.PurchaseOrderItemID, &item.ItemType,
			&item.ProductID, &item.IngredientID,
			&item.DeviceType, &item.DeviceName, &item.DeviceBrand, &item.DeviceModel, &item.ReferenceDeviceID,
			&item.ItemCode, &item.ItemName,
			&item.UnitID, &item.UnitCode, &item.UnitName, &qtyOrdered, &qtyReceived, &qtyAccepted, &qtyRejected, &qtyResolved,
			&item.BatchID, &item.BatchNumber, &item.ExpiryDate, &item.RejectionReason, &serialRaw, &deviceSerialRaw,
			&item.CreatedDeviceIDs, &availableBatch,
			&weight, &volume, &price, &discount, &item.CreatedAt); err != nil {
			return nil, err
		}
		if availableBatch != nil {
			v := dec(*availableBatch)
			item.AvailableBatchQuantity = &v
		}
		item.QuantityOrdered = dec(qtyOrdered)
		item.QuantityReceived = dec(qtyReceived)
		item.QuantityAccepted = dec(qtyAccepted)
		item.QuantityRejected = dec(qtyRejected)
		item.RejectedResolvedQuantity = dec(qtyResolved)
		item.RejectedRemainingQuantity = item.QuantityRejected.Sub(item.RejectedResolvedQuantity)
		if item.RejectedRemainingQuantity.LessThan(decimal.Zero) {
			item.RejectedRemainingQuantity = decimal.Zero
		}
		item.WeightGram = dec(weight)
		item.VolumeCubicCentimeter = dec(volume)
		item.UnitPrice = dec(price)
		item.DiscountAmount = dec(discount)
		item.SerialNumbers = parseStringArray(serialRaw)
		item.DeviceUnits = parseDeviceUnits(deviceSerialRaw)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) GoodsReceiptsByOrder(ctx context.Context, exec DBTX, orderID string) ([]domain.GoodsReceiptRow, error) {
	rows, err := exec.Query(ctx, `SELECT gr.id::text, gr.goods_receipt_number, gr.shipment_id::text, gr.purchase_order_id::text, po.purchase_order_number,
		po.vendor_id, v.name, gr.receiver_company_id, c.name, gr.destination_outlet_id, o.name,
		gr.courier_id, cr.name, gr.shipping_carrier_name, gr.tracking_number,
		gr.shipping_cost::text, gr.shipping_cost_paid_by, gr.cost_allocation_method,
		gr.received_by_user_id::text, ru.full_name, gr.received_at, gr.status, gr.notes,
		(SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_accepted), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_rejected), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		gr.created_at, gr.updated_at
		`+goodsReceiptBase+` WHERE gr.purchase_order_id = $1 ORDER BY gr.received_at DESC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.GoodsReceiptRow, 0)
	for rows.Next() {
		row, err := scanGoodsReceiptHeader(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	return out, rows.Err()
}

func (r *Repository) CreateGoodsReceipt(ctx context.Context, exec DBTX, input domain.GoodsReceiptInput, number, actorID string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.goods_receipts
		(goods_receipt_number, shipment_id, purchase_order_id, receiver_company_id, destination_outlet_id, courier_id,
		 shipping_carrier_name, tracking_number, shipping_cost, shipping_cost_paid_by, cost_allocation_method,
		 received_by_user_id, status, notes)
		VALUES ($1, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12::uuid, 'DRAFT', $13)
		RETURNING id::text`,
		number, input.ShipmentID, input.PurchaseOrderID, input.ReceiverCompanyID, input.DestinationOutletID, input.CourierID,
		input.ShippingCarrierName, input.TrackingNumber, input.ShippingCost, input.ShippingCostPaidBy,
		input.CostAllocationMethod, actorID, input.Notes).Scan(&id); err != nil {
		return "", fmt.Errorf("buat penerimaan barang: %w", err)
	}
	for _, item := range input.Items {
		if _, err := exec.Exec(ctx, `INSERT INTO purchasing.goods_receipt_items
			(goods_receipt_id, purchase_order_item_id, item_type, product_id, ingredient_id,
			 device_type, device_name, device_brand, device_model, reference_device_id,
			 unit_id, quantity_ordered, quantity_received, quantity_accepted, quantity_rejected,
			 batch_number, expiry_date, rejection_reason, serial_numbers, device_serial_numbers)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10,
				$11,
				(SELECT quantity_ordered FROM purchasing.purchase_order_items WHERE id = $2::uuid),
				$12, $13, $14, $15, NULLIF($16, '')::date, $17, $18::jsonb, $19::jsonb)`,
			id, item.PurchaseOrderItemID, item.ItemType, item.ProductID, item.IngredientID,
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID,
			item.UnitID,
			item.QuantityReceived, item.QuantityAccepted, item.QuantityRejected,
			item.BatchNumber, stringPtrValue(item.ExpiryDate), item.RejectionReason,
			stringArrayJSON(item.SerialNumbers), deviceUnitsJSON(item.DeviceUnits)); err != nil {
			return "", fmt.Errorf("simpan item penerimaan: %w", err)
		}
	}
	return id, nil
}

// LockGoodsReceipt locks the GRN header and returns its full payload so posting
// can validate current status inside the transaction.
func (r *Repository) LockGoodsReceipt(ctx context.Context, exec DBTX, id string) (*domain.GoodsReceiptRow, error) {
	if _, err := exec.Exec(ctx, `SELECT 1 FROM purchasing.goods_receipts WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("kunci penerimaan barang: %w", err)
	}
	return r.getGoodsReceiptTx(ctx, exec, id)
}

func (r *Repository) getGoodsReceiptTx(ctx context.Context, exec DBTX, id string) (*domain.GoodsReceiptRow, error) {
	query := `SELECT gr.id::text, gr.goods_receipt_number, gr.shipment_id::text, gr.purchase_order_id::text, po.purchase_order_number,
		po.vendor_id, v.name, gr.receiver_company_id, c.name, gr.destination_outlet_id, o.name,
		gr.courier_id, cr.name, gr.shipping_carrier_name, gr.tracking_number,
		gr.shipping_cost::text, gr.shipping_cost_paid_by, gr.cost_allocation_method,
		gr.received_by_user_id::text, ru.full_name, gr.received_at, gr.status, gr.notes,
		(SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_accepted), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		(SELECT COALESCE(SUM(gri.quantity_rejected), 0)::text FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		gr.created_at, gr.updated_at
		` + goodsReceiptBase + ` WHERE gr.id = $1`
	row, err := scanGoodsReceiptHeader(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	row.Items, err = r.goodsReceiptItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	return row, nil
}

func (r *Repository) SetGoodsReceiptPosted(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipts
		SET status = 'RECEIVED', updated_at = NOW() WHERE id = $1 AND status = 'DRAFT'`, id)
	if err != nil {
		return fmt.Errorf("posting penerimaan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) SetGoodsReceiptCancelled(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipts
		SET status = 'CANCELLED', updated_at = NOW() WHERE id = $1 AND status = 'DRAFT'`, id)
	if err != nil {
		return fmt.Errorf("pembatalan penerimaan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) SetGoodsReceiptItemBatch(ctx context.Context, exec DBTX, id, batchID string) error {
	_, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipt_items SET batch_id = $2::uuid WHERE id = $1`, id, batchID)
	return err
}

// DeviceRegistration is the resolved payload used to create one master.devices
// row when a DEVICE line is posted at goods receipt.
type DeviceRegistration struct {
	OutletID          int
	DeviceCode        string
	DeviceName        string
	DeviceType        string
	SerialNumber      string
	Brand             *string
	ModelName         *string
	RoomID            *int
	OperationalStatus string
	PurchaseDate      *string
	WarrantyExpiresAt *string
	AcquisitionCost   decimal.Decimal
	ItemRequestID     *string
	PurchaseOrderID   *string
	GoodsReceiptID    *string
}

// NextDeviceCode allocates the next DEV-YYYYMM-XXXX serial code. The sequence
// is per month and independent from the numeric identity key.
func (r *Repository) NextDeviceCode(ctx context.Context, exec DBTX) (string, error) {
	prefix := "DEV-" + time.Now().Format("200601") + "-"
	var last string
	if err := exec.QueryRow(ctx, `SELECT COALESCE(MAX((regexp_match(device_code, '(\d{4})$'))[1]::int), 0)::text
		FROM master.devices WHERE device_code LIKE $1`, prefix+"%").Scan(&last); err != nil {
		return "", fmt.Errorf("nomor perangkat: %w", err)
	}
	n, _ := strconv.Atoi(last)
	return fmt.Sprintf("%s%04d", prefix, n+1), nil
}

// RegisterDevice inserts one physical device unit captured from a posted GRN.
func (r *Repository) RegisterDevice(ctx context.Context, exec DBTX, input DeviceRegistration) (int, error) {
	status := strings.ToUpper(strings.TrimSpace(input.OperationalStatus))
	if status == "" {
		status = "AVAILABLE"
	}
	var id int
	if err := exec.QueryRow(ctx, `INSERT INTO master.devices
		(outlet_id, device_code, device_name, device_type, serial_number, brand, model_name, room_id,
		 operational_status, purchase_date, warranty_expires_at, acquisition_cost,
		 item_request_id, purchase_order_id, goods_receipt_id, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::date, NULLIF($11, '')::date, $12,
		 NULLIF($13, '')::uuid, NULLIF($14, '')::uuid, NULLIF($15, '')::uuid, true)
		RETURNING id`,
		input.OutletID, input.DeviceCode, input.DeviceName, input.DeviceType, input.SerialNumber,
		input.Brand, input.ModelName, input.RoomID, status, stringPtrValue(input.PurchaseDate),
		stringPtrValue(input.WarrantyExpiresAt), input.AcquisitionCost,
		stringPtrValue(input.ItemRequestID), stringPtrValue(input.PurchaseOrderID),
		stringPtrValue(input.GoodsReceiptID)).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: nomor seri %s sudah terdaftar", ErrDuplicate, input.SerialNumber)
		}
		return 0, fmt.Errorf("registrasi perangkat: %w", err)
	}
	return id, nil
}

func (r *Repository) SetGoodsReceiptItemDevices(ctx context.Context, exec DBTX, itemID string, createdIDs []int) error {
	_, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipt_items
		SET created_device_ids = $2 WHERE id = $1`, itemID, intArrayEmpty(createdIDs))
	if err != nil {
		return fmt.Errorf("tautkan perangkat ke penerimaan: %w", err)
	}
	return nil
}

// ItemRequestIDForOrder walks PO -> PR to find the originating item request so
// registered devices keep a complete document lineage.
func (r *Repository) ItemRequestIDForOrder(ctx context.Context, exec DBTX, orderID string) (*string, error) {
	var id *string
	err := exec.QueryRow(ctx, `SELECT COALESCE(pr.item_request_id::text,
			(SELECT l.item_request_id::text
			 FROM inventory.item_request_purchase_request_links l
			 WHERE l.purchase_request_id = pr.id
			 ORDER BY l.created_at ASC, l.id ASC LIMIT 1))
		FROM purchasing.purchase_orders po
		JOIN purchasing.purchase_requests pr ON pr.id = po.purchase_request_id
		WHERE po.id = $1::uuid`, orderID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ambil permintaan barang asal: %w", err)
	}
	return id, nil
}

func (r *Repository) DeviceSerialInUse(ctx context.Context, exec DBTX, serial string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM master.devices WHERE serial_number = $1)`, serial).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa nomor seri perangkat: %w", err)
	}
	return exists, nil
}

func (r *Repository) UpsertInventoryBatch(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	batchNumber string, supplierID *int, expiryDate *string, initialQuantity decimal.Decimal) (string, error) {
	var id string
	var err error
	if itemType == "PRODUCT" {
		err = exec.QueryRow(ctx, `INSERT INTO inventory.item_batches
			(item_type, product_id, batch_number, supplier_id, expiry_date, initial_quantity)
			VALUES ('PRODUCT', $1, $2, $3, NULLIF($4, '')::date, $5)
			ON CONFLICT (product_id, batch_number) WHERE product_id IS NOT NULL
			DO UPDATE SET is_active = true,
				supplier_id = COALESCE(EXCLUDED.supplier_id, inventory.item_batches.supplier_id),
				expiry_date = COALESCE(EXCLUDED.expiry_date, inventory.item_batches.expiry_date)
			RETURNING id::text`, *productID, batchNumber, supplierID, stringPtrValue(expiryDate), initialQuantity).Scan(&id)
	} else {
		err = exec.QueryRow(ctx, `INSERT INTO inventory.item_batches
			(item_type, ingredient_id, batch_number, supplier_id, expiry_date, initial_quantity)
			VALUES ('INGREDIENT', $1, $2, $3, NULLIF($4, '')::date, $5)
			ON CONFLICT (ingredient_id, batch_number) WHERE ingredient_id IS NOT NULL
			DO UPDATE SET is_active = true,
				supplier_id = COALESCE(EXCLUDED.supplier_id, inventory.item_batches.supplier_id),
				expiry_date = COALESCE(EXCLUDED.expiry_date, inventory.item_batches.expiry_date)
			RETURNING id::text`, *ingredientID, batchNumber, supplierID, stringPtrValue(expiryDate), initialQuantity).Scan(&id)
	}
	if err != nil {
		return "", fmt.Errorf("buat/perbarui batch: %w", err)
	}
	return id, nil
}

func (r *Repository) AddInventoryBatchStock(ctx context.Context, exec DBTX, batchID string, outletID int, quantity decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
		VALUES ($1::uuid, $2, $3, $3)
		ON CONFLICT (batch_id, outlet_id) DO UPDATE SET
			quantity = inventory.batch_stocks.quantity + EXCLUDED.quantity,
			initial_quantity = inventory.batch_stocks.initial_quantity + EXCLUDED.initial_quantity,
			updated_at = NOW()`, batchID, outletID, quantity); err != nil {
		return fmt.Errorf("tambah saldo batch: %w", err)
	}
	return nil
}

func (r *Repository) EnsureInventoryStock(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int) error {
	var err error
	if itemType == "PRODUCT" {
		_, err = exec.Exec(ctx, `INSERT INTO inventory.product_stocks (item_type, product_id, outlet_id, location_code)
			VALUES ('PRODUCT', $1, $2, 'MAIN')
			ON CONFLICT (product_id, outlet_id, location_code) WHERE product_id IS NOT NULL DO NOTHING`, *productID, outletID)
	} else {
		_, err = exec.Exec(ctx, `INSERT INTO inventory.product_stocks (item_type, ingredient_id, outlet_id, location_code)
			VALUES ('INGREDIENT', $1, $2, 'MAIN')
			ON CONFLICT (ingredient_id, outlet_id, location_code) WHERE ingredient_id IS NOT NULL DO NOTHING`, *ingredientID, outletID)
	}
	if err != nil {
		return fmt.Errorf("siapkan saldo cabang: %w", err)
	}
	return nil
}

func (r *Repository) AddInventoryStock(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, outletID int, quantity decimal.Decimal) error {
	var err error
	if itemType == "PRODUCT" {
		_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET quantity = quantity + $1, updated_at = NOW()
			WHERE product_id = $2 AND outlet_id = $3 AND location_code = 'MAIN'`, quantity, *productID, outletID)
	} else {
		_, err = exec.Exec(ctx, `UPDATE inventory.product_stocks SET quantity = quantity + $1, updated_at = NOW()
			WHERE ingredient_id = $2 AND outlet_id = $3 AND location_code = 'MAIN'`, quantity, *ingredientID, outletID)
	}
	if err != nil {
		return fmt.Errorf("tambah saldo stok: %w", err)
	}
	return nil
}

func (r *Repository) InsertStockMovement(ctx context.Context, exec DBTX, number, idempotencyKey string, outletID int,
	referenceNumber string, actorID string, notes *string, receiptID string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, idempotency_key, outlet_id, movement_type, source_document_type, source_document_id, reference_number, created_by_user_id, notes)
		VALUES ($1, NULLIF($2, ''), $3, 'PURCHASE_RECEIPT', 'GOODS_RECEIPT', $4::uuid, $5, $6::uuid, $7)
		RETURNING id::text`, number, idempotencyKey, outletID, receiptID, referenceNumber, actorID, notes).Scan(&id); err != nil {
		return "", fmt.Errorf("catat mutasi stok: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertStockMovementDetail(ctx context.Context, exec DBTX, movementID, itemType string,
	productID, ingredientID *int, quantity, unitCost decimal.Decimal, batchID string) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, product_id, ingredient_id, quantity, unit_cost, batch_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)`,
		movementID, itemType, productID, ingredientID, quantity, unitCost, batchID); err != nil {
		return fmt.Errorf("catat rincian mutasi: %w", err)
	}
	return nil
}

// InsertStockMovementDeviceDetail records one non-stock DEVICE receipt line so
// the stock-card ledger can trace every registered unit back to its GRN.
func (r *Repository) InsertStockMovementDeviceDetail(ctx context.Context, exec DBTX, movementID string, deviceID int, unitCost decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, device_id, quantity, unit_cost)
		VALUES ($1::uuid, 'DEVICE', $2, 1, $3)`, movementID, deviceID, unitCost); err != nil {
		return fmt.Errorf("catat rincian mutasi perangkat: %w", err)
	}
	return nil
}

func (r *Repository) InsertValuationLayer(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, batchID string, quantity, unitCost decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, 'FIFO')`,
		itemType, productID, ingredientID, outletID, batchID, quantity, unitCost); err != nil {
		return fmt.Errorf("buat lapisan valuasi: %w", err)
	}
	return nil
}

func (r *Repository) IncreaseValuationLayerCost(ctx context.Context, exec DBTX, batchID string, outletID int,
	itemType string, productID, ingredientID *int, addedCost decimal.Decimal) error {
	col := "product_id"
	arg := productID
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
		arg = ingredientID
	}
	tag, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers
		SET unit_cost = unit_cost + $4
		WHERE id = (
			SELECT id FROM inventory.valuation_layers
			WHERE outlet_id = $1 AND batch_id = $2::uuid AND `+col+` = $3 AND quantity_remaining > 0
			ORDER BY received_at DESC, created_at DESC LIMIT 1
		)`, outletID, batchID, *arg, addedCost)
	if err != nil {
		return fmt.Errorf("naikkan HPP lapisan valuasi: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: lapisan valuasi tidak ditemukan", ErrInvalidInput)
	}
	return nil
}

func (r *Repository) InsertCostAdjustment(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, batchID string, amount decimal.Decimal, receiptID, actorID string, notes *string) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.cost_adjustments
		(item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
		 source_document_type, source_document_id, posted_by_user_id, notes)
		VALUES ($1, $2, $3, $4, $5::uuid, 'FREIGHT', $6, 'GOODS_RECEIPT', $7::uuid, $8::uuid, $9)`,
		itemType, productID, ingredientID, outletID, batchID, amount, receiptID, actorID, notes); err != nil {
		return fmt.Errorf("catat landed cost ongkir: %w", err)
	}
	return nil
}

func (r *Repository) UpsertSerialNumber(ctx context.Context, exec DBTX, productID *int, serialNumber string,
	batchID string, outletID int, warrantyStart, warrantyEnd *string) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.item_serial_numbers
		(product_id, serial_number, batch_id, outlet_id, status, warranty_start, warranty_end)
		VALUES ($1, $2, $3::uuid, $4, 'IN_STOCK', NULLIF($5, '')::date, NULLIF($6, '')::date)
		ON CONFLICT (product_id, serial_number) DO UPDATE SET
			batch_id = EXCLUDED.batch_id, outlet_id = EXCLUDED.outlet_id,
			status = 'IN_STOCK', warranty_start = COALESCE(EXCLUDED.warranty_start, inventory.item_serial_numbers.warranty_start),
			warranty_end = COALESCE(EXCLUDED.warranty_end, inventory.item_serial_numbers.warranty_end),
			updated_at = NOW()`,
		*productID, strings.TrimSpace(serialNumber), batchID, outletID, stringPtrValue(warrantyStart), stringPtrValue(warrantyEnd)); err != nil {
		return fmt.Errorf("registrasi nomor seri: %w", err)
	}
	return nil
}

func goodsReceiptStatusLabelID(status string) string {
	switch status {
	case "DRAFT":
		return "Draf"
	case "RECEIVED":
		return "Diterima"
	case "INSPECTED":
		return "Diperiksa"
	case "RETURNED_PARTIAL":
		return "Retur Sebagian"
	case "CANCELLED":
		return "Dibatalkan"
	default:
		return strings.ReplaceAll(status, "_", " ")
	}
}

// ListReturnableGoodsReceipts powers the AJAX GRN picker for Debit Notes,
// returning posted GRNs that still have returnable batch stock on hand.
func (r *Repository) ListReturnableGoodsReceipts(ctx context.Context, outletScope *int, search string, limit int) ([]domain.ReturnableGoodsReceiptOption, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	conditions := []string{
		"gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')",
		`EXISTS (
			SELECT 1
			FROM purchasing.goods_receipt_items gri
			JOIN inventory.batch_stocks bs ON bs.batch_id = gri.batch_id AND bs.outlet_id = gr.destination_outlet_id
			WHERE gri.goods_receipt_id = gr.id
			  AND bs.quantity > 0
		)`,
	}
	args := []any{}
	idx := 1
	if outletScope != nil {
		conditions = append(conditions, fmt.Sprintf("gr.destination_outlet_id = $%d", idx))
		args = append(args, *outletScope)
		idx++
	}
	if trimmed := strings.TrimSpace(search); trimmed != "" {
		escaped := queryutil.EscapeLikePattern(trimmed)
		pattern := "%" + escaped + "%"
		conditions = append(conditions, fmt.Sprintf(`(
			gr.goods_receipt_number ILIKE $%d ESCAPE '\'
			OR po.purchase_order_number ILIKE $%d ESCAPE '\'
			OR v.name ILIKE $%d ESCAPE '\'
			OR o.name ILIKE $%d ESCAPE '\'
		)`, idx, idx, idx, idx))
		args = append(args, pattern)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	args = append(args, limit)
	limitPlaceholder := fmt.Sprintf("$%d", idx)

	rows, err := r.db.Query(ctx, `
		SELECT gr.id::text, gr.goods_receipt_number, gr.purchase_order_id::text, po.purchase_order_number,
		       po.vendor_id, v.name, gr.receiver_company_id, c.name, gr.destination_outlet_id, o.name,
		       gr.status, gr.received_at,
		       (SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
		       (SELECT COALESCE(SUM(gri.quantity_accepted * COALESCE(poi.unit_price, 0)), 0)::text
		        FROM purchasing.goods_receipt_items gri
		        LEFT JOIN purchasing.purchase_order_items poi ON poi.id = gri.purchase_order_item_id
		        WHERE gri.goods_receipt_id = gr.id),
		       (SELECT vb.id::text FROM purchasing.vendor_bills vb
		        WHERE vb.purchase_order_id = gr.purchase_order_id
		        ORDER BY vb.created_at DESC LIMIT 1),
		       (SELECT vb.vendor_bill_number FROM purchasing.vendor_bills vb
		        WHERE vb.purchase_order_id = gr.purchase_order_id
		        ORDER BY vb.created_at DESC LIMIT 1)
		FROM purchasing.goods_receipts gr
		JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
		JOIN master.vendors v ON v.id = po.vendor_id
		JOIN master.outlets o ON o.id = gr.destination_outlet_id
		JOIN master.companies c ON c.id = gr.receiver_company_id
		`+where+`
		ORDER BY gr.received_at DESC
		LIMIT `+limitPlaceholder, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar penerimaan layak retur: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ReturnableGoodsReceiptOption, 0)
	for rows.Next() {
		var row domain.ReturnableGoodsReceiptOption
		var total string
		if err := rows.Scan(&row.ID, &row.GoodsReceiptNumber, &row.PurchaseOrderID, &row.PurchaseOrderNumber,
			&row.VendorID, &row.VendorName, &row.ReceiverCompanyID, &row.CompanyName, &row.OutletID, &row.OutletName,
			&row.Status, &row.ReceivedAt, &row.ItemCount, &total, &row.VendorBillID, &row.VendorBillNumber); err != nil {
			return nil, err
		}
		row.DestinationOutletID = row.OutletID
		row.StatusLabel = goodsReceiptStatusLabelID(row.Status)
		row.TotalAmount = dec(total)
		out = append(out, row)
	}
	return out, rows.Err()
}
