package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

var (
	ErrNotFound     = errors.New("data pengiriman tidak ditemukan")
	ErrDuplicate    = errors.New("data pengiriman sudah terdaftar (duplikat)")
	ErrInvalidState = errors.New("status pengiriman tidak mengizinkan aksi ini")
	ErrInvalidInput = errors.New("data pengiriman tidak valid")
)

// DBTX is the minimal executor contract so shipment, POD, landed cost, and
// audit rows commit in one transaction.
type DBTX = dbtx.DBTX

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() *pgxpool.Pool                         { return r.db }
func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

func argument(index int) string { return "$" + strconv.Itoa(index) }

func dec(raw string) decimal.Decimal {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return value
}

func decPtr(value decimal.Decimal) *decimal.Decimal { return &value }

const shipmentBase = `
FROM delivery.shipments s
JOIN master.companies c ON c.id = s.company_id
JOIN master.couriers cr ON cr.id = s.courier_id
LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
LEFT JOIN master.outlets to2 ON to2.id = s.target_outlet_id
LEFT JOIN master.vendors v ON v.id = s.vendor_id
LEFT JOIN iam.users cu ON cu.id = s.created_by_user_id
LEFT JOIN inventory.stock_transfers st ON s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
LEFT JOIN purchasing.purchase_orders po ON s.reference_type = 'PURCHASE_ORDER' AND po.id = s.reference_id
LEFT JOIN purchasing.purchase_orders po_ship ON po_ship.shipment_id = s.id
LEFT JOIN purchasing.goods_receipts gr ON s.reference_type = 'GOODS_RECEIPT' AND gr.id = s.reference_id
LEFT JOIN purchasing.debit_notes dn ON s.reference_type = 'DEBIT_NOTE' AND dn.id = s.reference_id`

const shipmentReferenceExpr = `CASE s.reference_type
	WHEN 'STOCK_TRANSFER' THEN COALESCE(st.transfer_number, 'Transfer antar-cabang tidak tersedia')
	WHEN 'PURCHASE_ORDER' THEN COALESCE(po.purchase_order_number, 'Pesanan pembelian tidak tersedia')
	WHEN 'GOODS_RECEIPT' THEN COALESCE(gr.goods_receipt_number, 'Penerimaan barang tidak tersedia')
	WHEN 'DEBIT_NOTE' THEN COALESCE(dn.debit_note_number, 'Nota debit tidak tersedia')
	ELSE 'Dokumen referensi tidak tersedia' END`

const shipmentFreightExpr = `COALESCE((SELECT SUM(fc.amount * fc.exchange_rate)
	FROM delivery.freight_costs fc WHERE fc.shipment_id = s.id AND fc.payment_bearer = 'BUYER'), 0)::text`

const shipmentActiveClaimExpr = `EXISTS (
	SELECT 1 FROM purchasing.vendor_bill_shipments vbs
	JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
	WHERE vbs.shipment_id = s.id
	  AND vbs.is_active = TRUE
	  AND vb.payment_status <> 'CANCELLED')`

const shipmentBillingBillIDExpr = `(SELECT vb.id::text FROM purchasing.vendor_bill_shipments vbs
	JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
	WHERE vbs.shipment_id = s.id AND vbs.is_active = TRUE AND vb.payment_status <> 'CANCELLED'
	ORDER BY vbs.created_at DESC LIMIT 1)`

const shipmentBillingBillNumberExpr = `(SELECT vb.vendor_bill_number FROM purchasing.vendor_bill_shipments vbs
	JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
	WHERE vbs.shipment_id = s.id AND vbs.is_active = TRUE AND vb.payment_status <> 'CANCELLED'
	ORDER BY vbs.created_at DESC LIMIT 1)`

const shipmentActiveGRNIDExpr = `(SELECT gr2.id::text FROM purchasing.goods_receipts gr2
	WHERE gr2.shipment_id = s.id AND gr2.status <> 'CANCELLED'
	ORDER BY gr2.created_at DESC LIMIT 1)`

const shipmentActiveGRNNumberExpr = `(SELECT gr2.goods_receipt_number FROM purchasing.goods_receipts gr2
	WHERE gr2.shipment_id = s.id AND gr2.status <> 'CANCELLED'
	ORDER BY gr2.created_at DESC LIMIT 1)`

const shipmentActiveGRNExistExpr = `EXISTS (SELECT 1 FROM purchasing.goods_receipts gr2
	WHERE gr2.shipment_id = s.id AND gr2.status <> 'CANCELLED')`

const shipmentRelatedPOIDExpr = `COALESCE(po.id, po_ship.id)`

const shipmentPOOrderedQtyExpr = `COALESCE((SELECT SUM(poi.quantity_ordered)
	FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = ` + shipmentRelatedPOIDExpr + `), 0)`

const shipmentPOReceivedQtyExpr = `COALESCE((SELECT SUM(COALESCE((
	SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri
	JOIN purchasing.goods_receipts grx ON grx.id = gri.goods_receipt_id
	WHERE gri.purchase_order_item_id = poi.id AND grx.status NOT IN ('DRAFT', 'CANCELLED')), 0))
	FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = ` + shipmentRelatedPOIDExpr + `), 0)`

const shipmentPORemainingQtyExpr = `COALESCE((SELECT SUM(GREATEST(
	poi.quantity_ordered
	- COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri
		JOIN purchasing.goods_receipts grx ON grx.id = gri.goods_receipt_id
		WHERE gri.purchase_order_item_id = poi.id AND grx.status NOT IN ('DRAFT', 'CANCELLED')), 0)
	- LEAST(
		COALESCE((SELECT SUM(dni.quantity_returned) FROM purchasing.debit_note_items dni
			JOIN purchasing.debit_notes dnx ON dnx.id = dni.debit_note_id
			JOIN purchasing.goods_receipts grx ON grx.id = dnx.goods_receipt_id
			WHERE grx.purchase_order_id = ` + shipmentRelatedPOIDExpr + ` AND grx.status <> 'CANCELLED'
			  AND dnx.status NOT IN ('DRAFT', 'REJECTED_BY_VENDOR', 'CANCELLED') AND dni.batch_id IS NULL
			  AND dni.item_type = poi.item_type
			  AND COALESCE(dni.product_id, 0) = COALESCE(poi.product_id, 0)
			  AND COALESCE(dni.ingredient_id, 0) = COALESCE(poi.ingredient_id, 0)), 0),
		COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri
			JOIN purchasing.goods_receipts grx ON grx.id = gri.goods_receipt_id
			WHERE gri.purchase_order_item_id = poi.id AND grx.status NOT IN ('DRAFT', 'CANCELLED')), 0)
	),
	0))
	FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = ` + shipmentRelatedPOIDExpr + `), 0)`

const shipmentSelect = `SELECT s.id::text, s.shipment_number, s.tracking_number, s.company_id, c.name,
	s.reference_type, s.reference_id::text, ` + shipmentReferenceExpr + `, s.shipment_scope,
	s.courier_id, cr.name, cr.courier_type, s.driver_name, s.driver_phone, s.vehicle_plate_number, s.vehicle_type,
	s.source_outlet_id, so.name, s.target_outlet_id, to2.name,
	s.vendor_id, v.name, s.external_party_name, s.external_party_address, s.external_party_phone,
	s.origin_address, s.origin_city, s.destination_address, s.destination_city,
	s.status, s.shipped_at, s.estimated_arrival_at, s.delivered_at,
	s.total_weight_gram::text, s.total_volume_cubic_centimeter::text, s.total_packages,
	s.notes, s.created_by_user_id::text, cu.full_name, s.created_at, s.updated_at,
	` + shipmentFreightExpr + `,
	(SELECT COUNT(*)::int FROM delivery.shipment_items si WHERE si.shipment_id = s.id),
	` + shipmentActiveClaimExpr + `, ` + shipmentBillingBillIDExpr + `, ` + shipmentBillingBillNumberExpr + `,
	` + shipmentActiveGRNExistExpr + `, ` + shipmentActiveGRNIDExpr + `, ` + shipmentActiveGRNNumberExpr + `,
	` + shipmentPOOrderedQtyExpr + `::text, ` + shipmentPOReceivedQtyExpr + `::text, ` + shipmentPORemainingQtyExpr + `::text
	` + shipmentBase

var shipmentSortColumns = map[string]string{
	"shipment_number":     "s.shipment_number",
	"reference_number":    shipmentReferenceExpr,
	"shipment_scope":      "s.shipment_scope",
	"courier_name":        "cr.name",
	"origin_city":         "s.origin_city",
	"destination_city":    "s.destination_city",
	"vendor_name":         "v.name",
	"external_party_name": "s.external_party_name",
	"total_shipping_cost": shipmentFreightExpr,
	"status":              "s.status",
	"shipped_at":          "s.shipped_at",
	"created_at":          "s.created_at",
}

func shipmentConditions(f domain.ShipmentFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		p := argument(idx)
		conditions = append(conditions, "(s.source_outlet_id = "+p+" OR s.target_outlet_id = "+p+")")
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		p := argument(idx)
		conditions = append(conditions, "(s.source_outlet_id = "+p+" OR s.target_outlet_id = "+p+")")
		args = append(args, *outletScope)
		idx++
	}
	if f.SourceOutletID != nil {
		add("s.source_outlet_id = %s", *f.SourceOutletID)
	}
	if f.TargetOutletID != nil {
		add("s.target_outlet_id = %s", *f.TargetOutletID)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.ReferenceType)); v != "" {
		add("s.reference_type = %s", v)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.ShipmentScope)); v != "" {
		add("s.shipment_scope = %s", v)
	}
	if f.CourierID != nil {
		add("s.courier_id = %s", *f.CourierID)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.Status)); v != "" {
		add("s.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("s.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("s.created_at::date <= %s::date", v)
	}
	if f.UnbilledFreight {
		conditions = append(conditions, `UPPER(COALESCE(cr.courier_type, '')) <> 'INTERNAL'
			AND s.status <> 'CANCELLED'
			AND NOT `+shipmentActiveClaimExpr+`
			AND EXISTS (
				SELECT 1 FROM delivery.freight_costs fc
				WHERE fc.shipment_id = s.id
				  AND fc.payment_bearer = 'BUYER'
				  AND (fc.amount * fc.exchange_rate) > 0
			)`)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		p := argument(idx)
		conditions = append(conditions, fmt.Sprintf(
			`(s.shipment_number ILIKE '%%' || %s || '%%' OR COALESCE(s.tracking_number,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(s.vehicle_plate_number,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(s.driver_name,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(s.external_party_name,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(v.name,'') ILIKE '%%' || %s || '%%'
			  OR `+shipmentReferenceExpr+` ILIKE '%%' || %s || '%%')`,
			p, p, p, p, p, p, p))
		args = append(args, v)
		idx++
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func shipmentOrderBy(sortBy, sortDir string) string {
	expr, ok := shipmentSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY s.created_at DESC, s.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, s.id DESC"
}

func scanShipment(row pgx.Row) (*domain.ShipmentRow, error) {
	var s domain.ShipmentRow
	var weight, volume, freight string
	var billed bool
	var orderedQty, receivedQty, remainingQty string
	if err := row.Scan(&s.ID, &s.ShipmentNumber, &s.TrackingNumber, &s.CompanyID, &s.CompanyName,
		&s.ReferenceType, &s.ReferenceID, &s.ReferenceNumber, &s.ShipmentScope,
		&s.CourierID, &s.CourierName, &s.CourierType, &s.DriverName, &s.DriverPhone, &s.VehiclePlateNumber, &s.VehicleType,
		&s.SourceOutletID, &s.SourceOutletName, &s.TargetOutletID, &s.TargetOutletName,
		&s.VendorID, &s.VendorName, &s.ExternalPartyName, &s.ExternalPartyAddress, &s.ExternalPartyPhone,
		&s.OriginAddress, &s.OriginCity, &s.DestinationAddress, &s.DestinationCity,
		&s.Status, &s.ShippedAt, &s.EstimatedArrivalAt, &s.DeliveredAt,
		&weight, &volume, &s.TotalPackages, &s.Notes, &s.CreatedByUserID, &s.CreatedByName,
		&s.CreatedAt, &s.UpdatedAt, &freight, &s.ItemCount,
		&billed, &s.FreightBillID, &s.FreightBillNumber,
		&s.HasActiveGRN, &s.GRNID, &s.GRNNumber,
		&orderedQty, &receivedQty, &remainingQty); err != nil {
		return nil, err
	}
	s.TotalWeightGram = dec(weight)
	s.TotalVolumeCubicCentimeter = dec(volume)
	s.TotalShippingCost = dec(freight)
	s.TotalOrderedQty = dec(orderedQty)
	s.TotalReceivedQty = dec(receivedQty)
	s.TotalRemainingQty = dec(remainingQty)
	if billed {
		s.BillingStatus = "BILLED"
		s.BillingStatusLabel = "Sudah Ditagih"
	} else {
		s.BillingStatus = "UNBILLED"
		s.BillingStatusLabel = "Belum Ditagih"
	}
	return &s, nil
}

func (r *Repository) ListShipments(ctx context.Context, f domain.ShipmentFilter, outletScope *int) ([]domain.ShipmentRow, int64, *domain.ShipmentSummary, error) {
	where, args := shipmentConditions(f, outletScope)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+shipmentBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung pengiriman: %w", err)
	}
	summary := &domain.ShipmentSummary{}
	var freight string
	summarySQL := `SELECT COUNT(*) FILTER (WHERE s.status IN ('DRAFT','MANIFESTED')),
		COUNT(*) FILTER (WHERE s.status = 'IN_TRANSIT'),
		COUNT(*) FILTER (WHERE s.status = 'DELIVERED' AND s.delivered_at >= date_trunc('month', CURRENT_DATE)),
		COALESCE(SUM((SELECT SUM(fc.amount * fc.exchange_rate) FROM delivery.freight_costs fc
			WHERE fc.shipment_id = s.id AND fc.payment_bearer = 'BUYER')), 0)::text
		` + shipmentBase + " " + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&summary.ReadyToShip, &summary.InTransit, &summary.DeliveredThisMonth, &freight); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan pengiriman: %w", err)
	}
	summary.TotalFreightCost = dec(freight)

	query := shipmentSelect + where + shipmentOrderBy(f.SortBy, f.SortDir) +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	queryArgs := append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar pengiriman: %w", err)
	}
	defer rows.Close()
	items := make([]domain.ShipmentRow, 0)
	for rows.Next() {
		s, err := scanShipment(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, *s)
	}
	return items, total, summary, rows.Err()
}

func (r *Repository) GetShipment(ctx context.Context, exec DBTX, id string) (*domain.ShipmentRow, error) {
	row, err := scanShipment(exec.QueryRow(ctx, shipmentSelect+" WHERE s.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pengiriman: %w", err)
	}
	if row.Items, err = r.listShipmentItems(ctx, exec, id); err != nil {
		return nil, err
	}
	if row.FreightCosts, err = r.listFreightCosts(ctx, exec, id); err != nil {
		return nil, err
	}
	if row.Allocations, err = r.listCostAllocations(ctx, exec, id); err != nil {
		return nil, err
	}
	if row.ProofOfDelivery, err = r.getProofOfDelivery(ctx, exec, id); err != nil {
		return nil, err
	}
	if row.WriteOffs, err = r.listWriteOffs(ctx, exec, id); err != nil {
		return nil, err
	}
	return row, nil
}

// listWriteOffs returns write-offs created from this shipment's proof of
// delivery so the workspace can link the destruction document.
func (r *Repository) listWriteOffs(ctx context.Context, exec DBTX, shipmentID string) ([]domain.ShipmentWriteOff, error) {
	rows, err := exec.Query(ctx, `SELECT w.id::text, w.write_off_number, w.status
		FROM waste.stock_write_offs w
		WHERE w.source_type = 'DELIVERY_POD' AND w.source_document_id = $1::uuid
		ORDER BY w.created_at`, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("ambil pemusnahan pengiriman: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ShipmentWriteOff, 0)
	for rows.Next() {
		var w domain.ShipmentWriteOff
		if err := rows.Scan(&w.ID, &w.WriteOffNumber, &w.Status); err != nil {
			return nil, err
		}
		w.StatusLabel = writeOffStatusLabel(w.Status)
		out = append(out, w)
	}
	return out, rows.Err()
}

func writeOffStatusLabel(status string) string {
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

func (r *Repository) listShipmentItems(ctx context.Context, exec DBTX, shipmentID string) ([]domain.ShipmentItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT si.id::text, si.shipment_id::text, si.stock_transfer_item_id::text,
		si.item_type, si.product_id, si.ingredient_id, si.device_id,
		COALESCE(dv.device_name, si.device_name),
		COALESCE(dv.device_type, si.device_type),
		dv.serial_number,
		CASE WHEN si.item_type = 'DEVICE' THEN COALESCE(dv.device_code, 'DEV')
			ELSE COALESCE(p.sku, i.code, '') END,
		CASE WHEN si.item_type = 'DEVICE' THEN COALESCE(dv.device_name, si.device_name, 'Perangkat')
			ELSE COALESCE(p.name, i.name, '') END,
		si.unit_id, u.code, si.batch_id::text, ib.batch_number,
		si.quantity_shipped::text, si.quantity_received::text, si.quantity_damaged::text,
		si.unit_value_amount::text,
		COALESCE(NULLIF(si.weight_gram, 0), p.weight_gram, i.weight_gram, 0)::text,
		COALESCE(NULLIF(si.volume_cubic_centimeter, 0), p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::text,
		si.created_at
		FROM delivery.shipment_items si
		JOIN master.units u ON u.id = si.unit_id
		LEFT JOIN master.products p ON p.id = si.product_id
		LEFT JOIN master.ingredients i ON i.id = si.ingredient_id
		LEFT JOIN master.devices dv ON dv.id = si.device_id
		LEFT JOIN inventory.item_batches ib ON ib.id = si.batch_id
		WHERE si.shipment_id = $1
		ORDER BY CASE WHEN si.item_type = 'DEVICE' THEN COALESCE(dv.device_name, si.device_name, 'Perangkat')
			ELSE COALESCE(p.name, i.name, '') END`, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("ambil item pengiriman: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ShipmentItemRow, 0)
	for rows.Next() {
		var it domain.ShipmentItemRow
		var qty, received, damaged, value, weight, volume string
		if err := rows.Scan(&it.ID, &it.ShipmentID, &it.StockTransferItemID, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.DeviceID, &it.DeviceName, &it.DeviceType, &it.SerialNumber,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.BatchID, &it.BatchNumber,
			&qty, &received, &damaged, &value, &weight, &volume, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.DeviceSerialNumber = it.SerialNumber
		it.QuantityShipped = dec(qty)
		it.QuantityReceived = dec(received)
		it.QuantityDamaged = dec(damaged)
		it.UnitValueAmount = dec(value)
		it.WeightGram = dec(weight)
		it.VolumeCubicCentimeter = dec(volume)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) listFreightCosts(ctx context.Context, exec DBTX, shipmentID string) ([]domain.FreightCostRow, error) {
	rows, err := exec.Query(ctx, `SELECT id::text, shipment_id::text, company_id, cost_type, amount::text,
		currency_code, exchange_rate::text, payment_bearer, payment_status, vendor_bill_id::text, notes, created_at
		FROM delivery.freight_costs WHERE shipment_id = $1 ORDER BY created_at, id`, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("ambil ongkos kirim: %w", err)
	}
	defer rows.Close()
	out := make([]domain.FreightCostRow, 0)
	for rows.Next() {
		var f domain.FreightCostRow
		var amount, rate string
		if err := rows.Scan(&f.ID, &f.ShipmentID, &f.CompanyID, &f.CostType, &amount,
			&f.CurrencyCode, &rate, &f.PaymentBearer, &f.PaymentStatus, &f.VendorBillID, &f.Notes, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Amount = dec(amount)
		f.ExchangeRate = dec(rate)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repository) listCostAllocations(ctx context.Context, exec DBTX, shipmentID string) ([]domain.CostAllocationRow, error) {
	rows, err := exec.Query(ctx, `SELECT ca.id::text, ca.shipment_id::text, ca.shipment_item_id::text,
		ca.item_type, ca.product_id, ca.ingredient_id, COALESCE(p.sku, i.code), COALESCE(p.name, i.name),
		ca.batch_id::text, ca.allocation_method, ca.allocated_cost_amount::text,
		ca.valuation_layer_id::text, ca.cost_adjustment_id::text, ca.is_applied_to_cost_of_goods_sold, ca.created_at
		FROM delivery.cost_allocations ca
		LEFT JOIN master.products p ON p.id = ca.product_id
		LEFT JOIN master.ingredients i ON i.id = ca.ingredient_id
		WHERE ca.shipment_id = $1 ORDER BY ca.created_at, ca.id`, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("ambil alokasi biaya: %w", err)
	}
	defer rows.Close()
	out := make([]domain.CostAllocationRow, 0)
	for rows.Next() {
		var a domain.CostAllocationRow
		var amount string
		if err := rows.Scan(&a.ID, &a.ShipmentID, &a.ShipmentItemID, &a.ItemType, &a.ProductID, &a.IngredientID,
			&a.ItemCode, &a.ItemName, &a.BatchID, &a.AllocationMethod, &amount,
			&a.ValuationLayerID, &a.CostAdjustmentID, &a.IsAppliedToCostOfGoodsSold, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.AllocatedCostAmount = dec(amount)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repository) getProofOfDelivery(ctx context.Context, exec DBTX, shipmentID string) (*domain.ProofOfDeliveryRow, error) {
	var p domain.ProofOfDeliveryRow
	var lat, lng *string
	err := exec.QueryRow(ctx, `SELECT id::text, shipment_id::text, received_by_name, received_at,
		recipient_relation, signature_image_url, photo_proof_url, damage_evidence_photo_url, latitude::text, longitude::text, notes, created_at
		FROM delivery.proof_of_deliveries WHERE shipment_id = $1 ORDER BY received_at DESC LIMIT 1`, shipmentID).
		Scan(&p.ID, &p.ShipmentID, &p.ReceivedByName, &p.ReceivedAt, &p.RecipientRelation,
			&p.SignatureImageURL, &p.PhotoProofURL, &p.DamageEvidencePhotoURL, &lat, &lng, &p.Notes, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ambil bukti terima: %w", err)
	}
	if lat != nil {
		value := dec(*lat)
		p.Latitude = decPtr(value)
	}
	if lng != nil {
		value := dec(*lng)
		p.Longitude = decPtr(value)
	}
	return &p, nil
}

func (r *Repository) NextShipmentNumber(ctx context.Context, exec DBTX) (string, error) {
	prefix := "SHP-" + timeNow().Format("200601") + "-"
	var last string
	err := exec.QueryRow(ctx, `SELECT COALESCE(MAX((regexp_match(shipment_number, '(\d{4})$'))[1]::int), 0)::text
		FROM delivery.shipments WHERE shipment_number LIKE $1`, prefix+"%").Scan(&last)
	if err != nil {
		return "", fmt.Errorf("nomor surat jalan: %w", err)
	}
	n, _ := strconv.Atoi(last)
	return fmt.Sprintf("%s%04d", prefix, n+1), nil
}

func (r *Repository) CreateShipment(ctx context.Context, exec DBTX, input domain.ShipmentInput, number, actorID string,
	totalWeight, totalVolume decimal.Decimal) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO delivery.shipments
		(shipment_number, tracking_number, company_id, reference_type, reference_id, shipment_scope, courier_id,
		 driver_name, driver_phone, vehicle_plate_number, vehicle_type,
		 source_outlet_id, target_outlet_id, vendor_id,
		 external_party_name, external_party_address, external_party_phone,
		 origin_address, origin_city, destination_address, destination_city,
		 status, estimated_arrival_at, total_weight_gram, total_volume_cubic_centimeter,
		 total_packages, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17,
			$18, $19, $20, $21, 'DRAFT', NULLIF($22, '')::timestamptz, $23, $24, $25, $26, $27::uuid)
		RETURNING id::text`,
		number, input.TrackingNumber, input.CompanyID, input.ReferenceType, input.ReferenceID,
		input.ShipmentScope, input.CourierID, input.DriverName, input.DriverPhone, input.VehiclePlateNumber, input.VehicleType,
		input.SourceOutletID, input.TargetOutletID, input.VendorID,
		input.ExternalPartyName, input.ExternalPartyAddress, input.ExternalPartyPhone,
		input.OriginAddress, input.OriginCity, input.DestinationAddress, input.DestinationCity,
		stringPtrValue(input.EstimatedArrivalAt), totalWeight, totalVolume, input.TotalPackages,
		input.Notes, actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("buat surat jalan: %w", err)
	}
	for _, item := range input.Items {
		if _, err := exec.Exec(ctx, `INSERT INTO delivery.shipment_items
			(shipment_id, item_type, product_id, ingredient_id, device_id, device_name, device_type,
			 unit_id, batch_id, quantity_shipped, unit_value_amount, weight_gram, volume_cubic_centimeter)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::uuid, $10, $11, $12, $13)`,
			id, item.ItemType, item.ProductID, item.IngredientID, item.DeviceID, item.DeviceName, item.DeviceType,
			item.UnitID, item.BatchID,
			item.QuantityShipped, item.UnitValueAmount, item.WeightGram, item.VolumeCubicCentimeter); err != nil {
			return "", fmt.Errorf("simpan item surat jalan: %w", err)
		}
	}
	for _, cost := range input.FreightCosts {
		if _, err := exec.Exec(ctx, `INSERT INTO delivery.freight_costs
			(shipment_id, company_id, cost_type, amount, currency_code, exchange_rate, payment_bearer, notes)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`,
			id, input.CompanyID, cost.CostType, cost.Amount, cost.CurrencyCode, cost.ExchangeRate, cost.PaymentBearer, cost.Notes); err != nil {
			return "", fmt.Errorf("simpan ongkos kirim: %w", err)
		}
	}
	if input.ReferenceType == "STOCK_TRANSFER" {
		if _, err := exec.Exec(ctx, `UPDATE inventory.stock_transfers SET shipment_id = $2::uuid, updated_at = NOW() WHERE id = $1::uuid`, input.ReferenceID, id); err != nil {
			return "", fmt.Errorf("tautkan surat jalan ke transfer: %w", err)
		}
		// Tautkan setiap baris surat jalan ke baris transfer yang sesuai agar
		// penerimaan fisik dapat disinkronkan tanpa menebak item.
		if _, err := exec.Exec(ctx, `UPDATE delivery.shipment_items si
			SET stock_transfer_item_id = matched.id
			FROM inventory.stock_transfer_items matched
			WHERE si.shipment_id = $2::uuid
			  AND matched.stock_transfer_id = $1::uuid
			  AND si.stock_transfer_item_id IS NULL
			  AND matched.item_type = si.item_type
			  AND matched.product_id IS NOT DISTINCT FROM si.product_id
			  AND matched.ingredient_id IS NOT DISTINCT FROM si.ingredient_id
			  AND matched.device_id IS NOT DISTINCT FROM si.device_id
			  AND matched.batch_id IS NOT DISTINCT FROM si.batch_id`, input.ReferenceID, id); err != nil {
			return "", fmt.Errorf("tautkan item surat jalan ke item transfer: %w", err)
		}
	}
	if input.ReferenceType == "PURCHASE_ORDER" {
		if _, err := exec.Exec(ctx, `UPDATE purchasing.purchase_orders SET shipment_id = $2::uuid, updated_at = NOW() WHERE id = $1::uuid`, input.ReferenceID, id); err != nil {
			return "", fmt.Errorf("tautkan surat jalan ke PO: %w", err)
		}
	}
	return id, nil
}

func (r *Repository) AddFreightCost(ctx context.Context, exec DBTX, shipmentID string, companyID int, input domain.FreightCostInput) error {
	if _, err := exec.Exec(ctx, `INSERT INTO delivery.freight_costs
		(shipment_id, company_id, cost_type, amount, currency_code, exchange_rate, payment_bearer, notes)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`,
		shipmentID, companyID, input.CostType, input.Amount, input.CurrencyCode, input.ExchangeRate, input.PaymentBearer, input.Notes); err != nil {
		return fmt.Errorf("tambah ongkos kirim: %w", err)
	}
	return nil
}

func (r *Repository) SetShipmentStatus(ctx context.Context, exec DBTX, id, fromA, fromB, toStatus string) error {
	args := []any{id, toStatus}
	query := `UPDATE delivery.shipments SET status = $2, updated_at = NOW()`
	if toStatus == "MANIFESTED" {
		query += `, shipped_at = NULL`
	}
	query += ` WHERE id = $1::uuid AND status = $3`
	args = append(args, fromA)
	tag, err := exec.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("ubah status pengiriman: %w", err)
	}
	if tag.RowsAffected() == 0 && fromB != "" {
		tag, err = exec.Exec(ctx, `UPDATE delivery.shipments SET status = $2, updated_at = NOW()
			WHERE id = $1::uuid AND status = $3`, id, toStatus, fromB)
		if err != nil {
			return fmt.Errorf("ubah status pengiriman: %w", err)
		}
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) DispatchShipment(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `UPDATE delivery.shipments
		SET status = 'IN_TRANSIT', shipped_at = COALESCE(shipped_at, NOW()), updated_at = NOW()
		WHERE id = $1::uuid AND status IN ('DRAFT', 'MANIFESTED')`, id)
	if err != nil {
		return fmt.Errorf("berangkatkan pengiriman: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) CompleteShipment(ctx context.Context, exec DBTX, id string, input domain.DeliverInput) error {
	if _, err := exec.Exec(ctx, `INSERT INTO delivery.proof_of_deliveries
		(shipment_id, received_by_name, recipient_relation, signature_image_url, photo_proof_url,
		 damage_evidence_photo_url, latitude, longitude, notes)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, input.ReceivedByName, input.RecipientRelation, input.SignatureImageURL, input.PhotoProofURL,
		input.DamageEvidencePhotoURL, input.Latitude, input.Longitude, input.Notes); err != nil {
		return fmt.Errorf("simpan bukti terima: %w", err)
	}
	tag, err := exec.Exec(ctx, `UPDATE delivery.shipments
		SET status = 'DELIVERED', delivered_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid AND status IN ('IN_TRANSIT', 'MANIFESTED')`, id)
	if err != nil {
		return fmt.Errorf("selesaikan pengiriman: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	if len(input.Items) > 0 {
		for _, item := range input.Items {
			if strings.TrimSpace(item.ID) == "" {
				continue
			}
			if _, err := exec.Exec(ctx, `UPDATE delivery.shipment_items
				SET quantity_received = $2, quantity_damaged = $3
				WHERE id = $1::uuid AND shipment_id = $4::uuid`,
				item.ID, item.QuantityReceived, item.QuantityDamaged, id); err != nil {
				return fmt.Errorf("perbarui kuantitas diterima: %w", err)
			}
		}
	} else {
		if _, err := exec.Exec(ctx, `UPDATE delivery.shipment_items
			SET quantity_received = quantity_shipped WHERE shipment_id = $1::uuid`, id); err != nil {
			return fmt.Errorf("perbarui kuantitas diterima: %w", err)
		}
	}
	return nil
}

func (r *Repository) CancelShipment(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `UPDATE delivery.shipments SET status = 'CANCELLED', updated_at = NOW()
		WHERE id = $1::uuid AND status IN ('DRAFT', 'MANIFESTED')`, id)
	if err != nil {
		return fmt.Errorf("batalkan pengiriman: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, entityType, entityID, action, actorID string,
	outletID *int, reason *string, oldValues, newValues map[string]any) error {
	var oldJSON, newJSON any
	if oldValues != nil {
		raw, _ := json.Marshal(oldValues)
		oldJSON = string(raw)
	}
	if newValues != nil {
		raw, _ := json.Marshal(newValues)
		newJSON = string(raw)
	}
	if _, err := exec.Exec(ctx, `INSERT INTO delivery.delivery_audit_logs
		(entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
		VALUES ($1, $2::uuid, $3, $4::uuid, (SELECT full_name FROM iam.users WHERE id = $4::uuid), $5, $6, $7::jsonb, $8::jsonb)`,
		entityType, entityID, action, actorID, outletID, reason, oldJSON, newJSON); err != nil {
		return fmt.Errorf("simpan audit pengiriman: %w", err)
	}
	return nil
}

func (r *Repository) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) ([]domain.AuditLogRow, int64, error) {
	conditions := []string{"1 = 1"}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("l.outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("l.outlet_id = %s", *outletScope)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.EntityType)); v != "" {
		add("l.entity_type = %s", v)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.Action)); v != "" {
		add("l.action = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("l.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("l.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		p := argument(idx)
		conditions = append(conditions, `(COALESCE(l.new_values->>'shipment_number','') ILIKE '%' || `+p+` || '%'
			OR COALESCE(l.old_values->>'shipment_number','') ILIKE '%' || `+p+` || '%'
			OR COALESCE(l.actor_name,'') ILIKE '%' || `+p+` || '%'
			OR COALESCE(l.reason,'') ILIKE '%' || `+p+` || '%')`)
		args = append(args, v)
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM delivery.delivery_audit_logs l`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("hitung audit pengiriman: %w", err)
	}
	query := `SELECT l.id, l.entity_type, l.entity_id::text,
		COALESCE(l.new_values->>'shipment_number', l.old_values->>'shipment_number', ''),
		l.action, l.actor_user_id::text, l.actor_name, l.outlet_id, o.name, l.reason,
		l.old_values, l.new_values, l.created_at
		FROM delivery.delivery_audit_logs l
		LEFT JOIN master.outlets o ON o.id = l.outlet_id` + where +
		` ORDER BY l.created_at DESC, l.id DESC` +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("daftar audit pengiriman: %w", err)
	}
	defer rows.Close()
	out := make([]domain.AuditLogRow, 0)
	for rows.Next() {
		var a domain.AuditLogRow
		var oldRaw, newRaw []byte
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.DocumentNumber, &a.Action,
			&a.ActorUserID, &a.ActorName, &a.OutletID, &a.OutletName, &a.Reason,
			&oldRaw, &newRaw, &a.CreatedAt); err != nil {
			return nil, 0, err
		}
		a.OldValues = decodeJSONMap(oldRaw)
		a.NewValues = decodeJSONMap(newRaw)
		out = append(out, a)
	}
	return out, total, rows.Err()
}

func decodeJSONMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

func (r *Repository) Options(ctx context.Context) (*domain.Options, error) {
	out := &domain.Options{}
	rows, err := r.db.Query(ctx, `SELECT id, code, name FROM master.companies ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.OptionItem
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Companies = append(out.Companies, it)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT id, code, name, COALESCE(address,''), COALESCE(address,''), is_central_warehouse
		FROM master.outlets WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.OutletOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.City, &it.Address, &it.IsCentralWarehouse); err != nil {
			rows.Close()
			return nil, err
		}
		out.Outlets = append(out.Outlets, it)
		if it.IsCentralWarehouse && out.CentralWarehouse == nil {
			copied := it
			out.CentralWarehouse = &copied
		}
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT id, vendor_code, name FROM master.vendors WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.OptionItem
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Vendors = append(out.Vendors, it)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT id, COALESCE(code,''), name, courier_type,
		driver_name, driver_phone, vehicle_plate_number, vehicle_type, outlet_id
		FROM master.couriers WHERE is_active = true ORDER BY courier_type, name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.CourierOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.CourierType,
			&it.DriverName, &it.DriverPhone, &it.VehiclePlateNumber, &it.VehicleType, &it.OutletID); err != nil {
			rows.Close()
			return nil, err
		}
		out.Couriers = append(out.Couriers, it)
	}
	rows.Close()

	refs, err := r.SearchReferences(ctx, domain.ReferenceSearchFilter{Scope: "ALL", Limit: 50})
	if err != nil {
		return nil, err
	}
	out.References = refs
	return out, nil
}

// CourierFleet loads the internal fleet attributes for one active courier so the
// shipment service can auto-fill driver, phone, plate and vehicle type.
// FindDevice loads the canonical master.devices row for a physical device
// shipment line and resolves the base unit (PCS) used for unit-count items.
func (r *Repository) FindDevice(ctx context.Context, exec DBTX, deviceID int) (*domain.DeviceSnapshot, error) {
	var d domain.DeviceSnapshot
	err := exec.QueryRow(ctx, `SELECT d.id, d.device_code, d.device_name, d.device_type, d.serial_number,
		COALESCE((SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1), 0)
		FROM master.devices d WHERE d.id = $1`, deviceID).
		Scan(&d.ID, &d.Code, &d.Name, &d.DeviceType, &d.SerialNumber, &d.UnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: perangkat tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repository) CourierFleet(ctx context.Context, exec DBTX, courierID int) (*domain.CourierFleet, error) {
	var f domain.CourierFleet
	err := exec.QueryRow(ctx, `SELECT id, name, courier_type, driver_name, driver_phone,
		vehicle_plate_number, vehicle_type, outlet_id
		FROM master.couriers WHERE id = $1 AND is_active = true`, courierID).
		Scan(&f.ID, &f.Name, &f.CourierType, &f.DriverName, &f.DriverPhone,
			&f.VehiclePlateNumber, &f.VehicleType, &f.OutletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: kurir tidak ditemukan atau sudah nonaktif", ErrInvalidInput)
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func referenceTypeLabel(refType string) string {
	switch refType {
	case "STOCK_TRANSFER":
		return "Transfer Stok"
	case "PURCHASE_ORDER":
		return "Pesanan Pembelian"
	case "GOODS_RECEIPT":
		return "Penerimaan Barang"
	case "DEBIT_NOTE":
		return "Nota Debit / Retur"
	default:
		return "Input Manual"
	}
}

func referenceStatusLabel(status string) string {
	switch status {
	case "APPROVED":
		return "Disetujui"
	case "PARTIALLY_RECEIVED":
		return "Diterima Sebagian"
	case "RECEIVED":
		return "Diterima"
	case "INSPECTED":
		return "Diperiksa"
	case "ISSUED_TO_VENDOR":
		return "Diterbitkan ke Pemasok"
	case "ACCEPTED_BY_VENDOR":
		return "Disetujui Pemasok"
	case "IN_TRANSIT":
		return "Dalam Perjalanan"
	default:
		return strings.ReplaceAll(status, "_", " ")
	}
}

// SearchReferences powers the AJAX reference picker across all shippable documents
// (or scoped to one explicit shipment scope) with ILIKE wildcard escaping.
func (r *Repository) SearchReferences(ctx context.Context, filter domain.ReferenceSearchFilter) ([]domain.ReferenceOption, error) {
	scope := strings.ToUpper(strings.TrimSpace(filter.Scope))
	if scope == "" {
		scope = "ALL"
	}
	search := queryutil.EscapeLikePattern(strings.TrimSpace(filter.Search))
	limit := filter.Limit
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	pattern := "%"
	if search != "" {
		pattern = "%" + search + "%"
	}

	const unifiedRefs = `
		SELECT d.id::text, d.number, d.reference_type, d.inferred_scope, d.status,
			d.outlet_id, d.outlet_name,
			d.source_outlet_id, d.source_outlet_name,
			d.target_outlet_id, d.target_outlet_name,
			d.vendor_id, d.vendor_name, d.partner_name, d.partner_address, d.partner_phone,
			d.document_date, d.item_count, d.total_amount
		FROM (
			SELECT st.id, st.transfer_number AS number, 'STOCK_TRANSFER'::varchar AS reference_type,
				'INTERNAL_TRANSFER'::varchar AS inferred_scope, st.status,
				st.source_outlet_id AS outlet_id, so.name AS outlet_name,
				st.source_outlet_id, so.name AS source_outlet_name,
				st.target_outlet_id, to2.name AS target_outlet_name,
				NULL::int AS vendor_id, NULL::varchar AS vendor_name,
				NULL::varchar AS partner_name, NULL::text AS partner_address, NULL::varchar AS partner_phone,
				st.requested_at::text AS document_date,
				(SELECT COUNT(*)::int FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = st.id) AS item_count,
				(SELECT NULLIF(SUM(sti.quantity_requested * COALESCE(sti.unit_cost, 0)), 0)::float8
					FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = st.id) AS total_amount,
				st.requested_at AS sort_at
			FROM inventory.stock_transfers st
			JOIN master.outlets so ON so.id = st.source_outlet_id
			JOIN master.outlets to2 ON to2.id = st.target_outlet_id
			WHERE st.status = 'APPROVED'
			UNION ALL
			SELECT po.id, po.purchase_order_number, 'PURCHASE_ORDER'::varchar,
				'EXTERNAL_INBOUND'::varchar, po.status,
				po.destination_outlet_id, o.name,
				NULL::int, NULL::varchar,
				po.destination_outlet_id, o.name,
				po.vendor_id, v.name, v.name, v.address, v.phone,
				po.created_at::text,
				(SELECT COUNT(*)::int FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
				po.total_amount::float8,
				po.created_at
			FROM purchasing.purchase_orders po
			JOIN master.outlets o ON o.id = po.destination_outlet_id
			LEFT JOIN master.vendors v ON v.id = po.vendor_id
			WHERE po.status IN ('APPROVED', 'PARTIALLY_RECEIVED')
			UNION ALL
			SELECT gr.id, gr.goods_receipt_number, 'GOODS_RECEIPT'::varchar,
				'EXTERNAL_INBOUND'::varchar, gr.status,
				gr.destination_outlet_id, o.name,
				NULL::int, NULL::varchar,
				gr.destination_outlet_id, o.name,
				po.vendor_id, v.name, v.name, v.address, v.phone,
				gr.received_at::text,
				(SELECT COUNT(*)::int FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
				(SELECT COALESCE(SUM(gri.quantity_accepted * COALESCE(poi.unit_price, 0)), 0)::float8
					FROM purchasing.goods_receipt_items gri
					LEFT JOIN purchasing.purchase_order_items poi ON poi.id = gri.purchase_order_item_id
					WHERE gri.goods_receipt_id = gr.id),
				gr.received_at
			FROM purchasing.goods_receipts gr
			JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
			JOIN master.outlets o ON o.id = gr.destination_outlet_id
			LEFT JOIN master.vendors v ON v.id = po.vendor_id
			WHERE gr.status IN ('RECEIVED', 'INSPECTED')
			UNION ALL
			SELECT dn.id, dn.debit_note_number, 'DEBIT_NOTE'::varchar,
				'EXTERNAL_OUTBOUND'::varchar, dn.status,
				dn.outlet_id, o.name,
				dn.outlet_id, o.name,
				NULL::int, NULL::varchar,
				dn.vendor_id, v.name, v.name, v.address, v.phone,
				dn.created_at::text,
				(SELECT COUNT(*)::int FROM purchasing.debit_note_items dni WHERE dni.debit_note_id = dn.id),
				dn.total_amount::float8,
				dn.created_at
			FROM purchasing.debit_notes dn
			JOIN master.outlets o ON o.id = dn.outlet_id
			LEFT JOIN master.vendors v ON v.id = dn.vendor_id
			WHERE dn.status IN ('ISSUED_TO_VENDOR', 'ACCEPTED_BY_VENDOR')
		) d
		WHERE ($1::text = 'ALL' OR d.inferred_scope = $1::text)
		  AND (d.number ILIKE $2 ESCAPE '\'
		       OR COALESCE(d.vendor_name, '') ILIKE $2 ESCAPE '\'
		       OR COALESCE(d.source_outlet_name, '') ILIKE $2 ESCAPE '\'
		       OR COALESCE(d.target_outlet_name, '') ILIKE $2 ESCAPE '\'
		       OR COALESCE(d.outlet_name, '') ILIKE $2 ESCAPE '\')
		ORDER BY d.sort_at DESC
		LIMIT $3
	`

	switch scope {
	case "ALL", "INTERNAL_TRANSFER", "EXTERNAL_INBOUND", "EXTERNAL_OUTBOUND":
	default:
		return nil, fmt.Errorf("%w: cakupan referensi pengiriman tidak dikenal", ErrInvalidInput)
	}

	rows, err := r.db.Query(ctx, unifiedRefs, scope, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.ReferenceOption, 0)
	for rows.Next() {
		var it domain.ReferenceOption
		if err := rows.Scan(&it.ID, &it.Number, &it.ReferenceType, &it.InferredShipmentScope, &it.Status,
			&it.OutletID, &it.OutletName,
			&it.SourceOutletID, &it.SourceOutletName, &it.TargetOutletID, &it.TargetOutletName,
			&it.VendorID, &it.VendorName, &it.PartnerName, &it.PartnerAddress, &it.PartnerPhone,
			&it.DocumentDate, &it.ItemCount, &it.TotalAmount); err != nil {
			return nil, err
		}
		it.ReferenceID = it.ID
		it.DocumentNumber = it.Number
		it.ReferenceTypeLabel = referenceTypeLabel(it.ReferenceType)
		it.StatusLabel = referenceStatusLabel(it.Status)
		it.DestinationOutletID = it.TargetOutletID
		it.DestinationOutletName = it.TargetOutletName
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetReferenceDetail returns the header + item lines of a shipping reference so
// the form can show product identity, batch, shelf life, remaining quantity and
// unit value without extra round-trips.
func (r *Repository) GetReferenceDetail(ctx context.Context, referenceType, referenceID string) (*domain.ReferenceDetail, error) {
	refType := strings.ToUpper(strings.TrimSpace(referenceType))
	detail := &domain.ReferenceDetail{ReferenceType: refType, ReferenceID: referenceID}
	var itemQuery string
	const deviceCodeExpr = `CASE WHEN %s.item_type = 'DEVICE' THEN COALESCE(d.device_code, 'DEV') ELSE COALESCE(p.sku, i.code, '') END`
	const deviceNameExpr = `CASE WHEN %s.item_type = 'DEVICE' THEN COALESCE(d.device_name, NULLIF(%s.device_name, ''), 'Perangkat') ELSE COALESCE(p.name, i.name, '') END`
	switch refType {
	case "PURCHASE_ORDER":
		detail.Scope = "EXTERNAL_INBOUND"
		var vendorID *int
		var vendorName, vendorAddress, vendorPhone *string
		var outletID, companyID int
		var outletName string
		err := r.db.QueryRow(ctx, `SELECT po.purchase_order_number, po.status,
			po.vendor_id, v.name, v.address, v.phone, po.destination_outlet_id, o.name, po.buyer_company_id
			FROM purchasing.purchase_orders po
			JOIN master.outlets o ON o.id = po.destination_outlet_id
			LEFT JOIN master.vendors v ON v.id = po.vendor_id
			WHERE po.id = $1::uuid`, referenceID).
			Scan(&detail.Number, &detail.Status, &vendorID, &vendorName, &vendorAddress, &vendorPhone, &outletID, &outletName, &companyID)
		if err != nil {
			return nil, mapReferenceError(err)
		}
		detail.VendorID, detail.VendorName = vendorID, vendorName
		detail.PartnerName, detail.PartnerAddress, detail.PartnerPhone = vendorName, vendorAddress, vendorPhone
		detail.TargetOutletID, detail.TargetOutletName = &outletID, &outletName
		detail.CompanyID = &companyID
		itemQuery = `SELECT poi.id::text, poi.item_type, poi.product_id, poi.ingredient_id,
			CASE WHEN poi.item_type = 'DEVICE' THEN d.id END,
			CASE WHEN poi.item_type = 'DEVICE' THEN COALESCE(d.device_name, NULLIF(poi.device_name, ''), 'Perangkat') END,
			CASE WHEN poi.item_type = 'DEVICE' THEN COALESCE(d.device_type, NULLIF(poi.device_type, '')) END,
			CASE WHEN poi.item_type = 'DEVICE' THEN d.serial_number END,
			` + fmt.Sprintf(deviceCodeExpr, "poi") + `,
			` + fmt.Sprintf(deviceNameExpr, "poi", "poi") + `,
			poi.unit_id, COALESCE(u.code, ''),
			NULL::text, NULL::varchar, NULL::text,
			poi.quantity_ordered::float8,
			COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri
				JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
				WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)::float8,
			GREATEST(
				poi.quantity_ordered
				- COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri
					JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
					WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)
				- LEAST(
					COALESCE((SELECT SUM(dni.quantity_returned) FROM purchasing.debit_note_items dni
						JOIN purchasing.debit_notes dn ON dn.id = dni.debit_note_id
						JOIN purchasing.goods_receipts gr ON gr.id = dn.goods_receipt_id
						WHERE gr.purchase_order_id = poi.purchase_order_id AND gr.status <> 'CANCELLED'
						  AND dn.status NOT IN ('DRAFT', 'REJECTED_BY_VENDOR', 'CANCELLED') AND dni.batch_id IS NULL
						  AND dni.item_type = poi.item_type
						  AND COALESCE(dni.product_id, 0) = COALESCE(poi.product_id, 0)
						  AND COALESCE(dni.ingredient_id, 0) = COALESCE(poi.ingredient_id, 0)), 0),
					COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri
						JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
						WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)
				),
				0
			)::float8,
			(CASE WHEN poi.quantity_ordered > 0
				THEN GREATEST(poi.quantity_ordered * poi.unit_price - poi.discount_amount, 0) / poi.quantity_ordered
				ELSE poi.unit_price END)::float8,
			COALESCE(p.weight_gram, i.weight_gram, 0)::float8,
			COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::float8
			FROM purchasing.purchase_order_items poi
			LEFT JOIN master.products p ON p.id = poi.product_id
			LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
			LEFT JOIN master.units u ON u.id = poi.unit_id
			LEFT JOIN master.devices d ON d.id = poi.reference_device_id
			WHERE poi.purchase_order_id = $1::uuid
			ORDER BY poi.created_at ASC, poi.id ASC`
	case "GOODS_RECEIPT":
		detail.Scope = "EXTERNAL_INBOUND"
		var vendorID *int
		var vendorName, vendorAddress, vendorPhone *string
		var outletID, companyID int
		var outletName string
		err := r.db.QueryRow(ctx, `SELECT gr.goods_receipt_number, gr.status,
			po.vendor_id, v.name, v.address, v.phone, gr.destination_outlet_id, o.name, po.buyer_company_id
			FROM purchasing.goods_receipts gr
			JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
			JOIN master.outlets o ON o.id = gr.destination_outlet_id
			LEFT JOIN master.vendors v ON v.id = po.vendor_id
			WHERE gr.id = $1::uuid`, referenceID).
			Scan(&detail.Number, &detail.Status, &vendorID, &vendorName, &vendorAddress, &vendorPhone, &outletID, &outletName, &companyID)
		if err != nil {
			return nil, mapReferenceError(err)
		}
		detail.VendorID, detail.VendorName = vendorID, vendorName
		detail.PartnerName, detail.PartnerAddress, detail.PartnerPhone = vendorName, vendorAddress, vendorPhone
		detail.TargetOutletID, detail.TargetOutletName = &outletID, &outletName
		detail.CompanyID = &companyID
		itemQuery = `SELECT gri.id::text, gri.item_type, gri.product_id, gri.ingredient_id,
			CASE WHEN gri.item_type = 'DEVICE' THEN d.id END,
			CASE WHEN gri.item_type = 'DEVICE' THEN COALESCE(d.device_name, NULLIF(gri.device_name, ''), 'Perangkat') END,
			CASE WHEN gri.item_type = 'DEVICE' THEN COALESCE(d.device_type, NULLIF(gri.device_type, '')) END,
			CASE WHEN gri.item_type = 'DEVICE' THEN d.serial_number END,
			` + fmt.Sprintf(deviceCodeExpr, "gri") + `,
			` + fmt.Sprintf(deviceNameExpr, "gri", "gri") + `,
			gri.unit_id, COALESCE(u.code, ''),
			gri.batch_id::text, gri.batch_number, gri.expiry_date::text,
			gri.quantity_received::float8, gri.quantity_accepted::float8,
			GREATEST(gri.quantity_received - gri.quantity_accepted, 0)::float8,
			(CASE WHEN poi.quantity_ordered > 0
				THEN GREATEST(poi.quantity_ordered * poi.unit_price - poi.discount_amount, 0) / poi.quantity_ordered
				ELSE COALESCE(poi.unit_price, 0) END)::float8,
			COALESCE(p.weight_gram, i.weight_gram, 0)::float8,
			COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::float8
			FROM purchasing.goods_receipt_items gri
			LEFT JOIN purchasing.purchase_order_items poi ON poi.id = gri.purchase_order_item_id
			LEFT JOIN master.products p ON p.id = gri.product_id
			LEFT JOIN master.ingredients i ON i.id = gri.ingredient_id
			LEFT JOIN master.units u ON u.id = gri.unit_id
			LEFT JOIN master.devices d ON d.id = COALESCE(gri.created_device_ids[1], gri.reference_device_id)
			WHERE gri.goods_receipt_id = $1::uuid
			ORDER BY gri.created_at ASC, gri.id ASC`
	case "STOCK_TRANSFER":
		detail.Scope = "INTERNAL_TRANSFER"
		var sourceID, targetID, companyID int
		var sourceName, targetName string
		err := r.db.QueryRow(ctx, `SELECT st.transfer_number, st.status,
			st.source_outlet_id, so.name, st.target_outlet_id, to2.name, so.company_id
			FROM inventory.stock_transfers st
			JOIN master.outlets so ON so.id = st.source_outlet_id
			JOIN master.outlets to2 ON to2.id = st.target_outlet_id
			WHERE st.id = $1::uuid`, referenceID).
			Scan(&detail.Number, &detail.Status, &sourceID, &sourceName, &targetID, &targetName, &companyID)
		if err != nil {
			return nil, mapReferenceError(err)
		}
		detail.SourceOutletID, detail.SourceOutletName = &sourceID, &sourceName
		detail.TargetOutletID, detail.TargetOutletName = &targetID, &targetName
		detail.CompanyID = &companyID
		itemQuery = `SELECT sti.id::text, sti.item_type, sti.product_id, sti.ingredient_id,
			CASE WHEN sti.item_type = 'DEVICE' THEN sti.device_id END,
			CASE WHEN sti.item_type = 'DEVICE' THEN COALESCE(d.device_name, NULLIF(sti.device_name, ''), 'Perangkat') END,
			CASE WHEN sti.item_type = 'DEVICE' THEN COALESCE(d.device_type, NULLIF(sti.device_type, '')) END,
			CASE WHEN sti.item_type = 'DEVICE' THEN d.serial_number END,
			` + fmt.Sprintf(deviceCodeExpr, "sti") + `,
			` + fmt.Sprintf(deviceNameExpr, "sti", "sti") + `,
			COALESCE(p.unit_id, i.unit_id, (SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1)),
			COALESCE(u.code, CASE WHEN sti.item_type = 'DEVICE' THEN 'PCS' ELSE '' END),
			sti.batch_id::text, b.batch_number, b.expiry_date::text,
			CASE WHEN sti.item_type = 'DEVICE' THEN 1::float8 ELSE sti.quantity_requested::float8 END,
			sti.quantity_sent::float8,
			CASE WHEN sti.item_type = 'DEVICE' THEN
				CASE WHEN EXISTS (
					SELECT 1 FROM delivery.shipment_items si
					JOIN delivery.shipments s ON s.id = si.shipment_id
					WHERE s.status NOT IN ('CANCELLED', 'RETURNED')
					  AND (si.stock_transfer_item_id = sti.id
					       OR (si.device_id = sti.device_id
					           AND s.reference_type = 'STOCK_TRANSFER'
					           AND s.reference_id = sti.stock_transfer_id))
				) THEN 0::float8 ELSE 1::float8 END
			ELSE GREATEST(sti.quantity_requested - sti.quantity_sent, 0)::float8 END,
			COALESCE(sti.unit_cost, 0)::float8,
			COALESCE(p.weight_gram, i.weight_gram, 0)::float8,
			COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::float8
			FROM inventory.stock_transfer_items sti
			LEFT JOIN master.products p ON p.id = sti.product_id
			LEFT JOIN master.ingredients i ON i.id = sti.ingredient_id
			LEFT JOIN master.devices d ON d.id = sti.device_id
			LEFT JOIN inventory.item_batches b ON b.id = sti.batch_id
			LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, i.unit_id)
			WHERE sti.stock_transfer_id = $1::uuid
			ORDER BY sti.created_at ASC, sti.id ASC`
	case "DEBIT_NOTE":
		detail.Scope = "EXTERNAL_OUTBOUND"
		var vendorID *int
		var vendorName, vendorAddress, vendorPhone *string
		var outletID, companyID int
		var outletName string
		err := r.db.QueryRow(ctx, `SELECT dn.debit_note_number, dn.status,
			dn.vendor_id, v.name, v.address, v.phone, dn.outlet_id, o.name, o.company_id
			FROM purchasing.debit_notes dn
			JOIN master.outlets o ON o.id = dn.outlet_id
			LEFT JOIN master.vendors v ON v.id = dn.vendor_id
			WHERE dn.id = $1::uuid`, referenceID).
			Scan(&detail.Number, &detail.Status, &vendorID, &vendorName, &vendorAddress, &vendorPhone, &outletID, &outletName, &companyID)
		if err != nil {
			return nil, mapReferenceError(err)
		}
		detail.VendorID, detail.VendorName = vendorID, vendorName
		detail.PartnerName, detail.PartnerAddress, detail.PartnerPhone = vendorName, vendorAddress, vendorPhone
		detail.SourceOutletID, detail.SourceOutletName = &outletID, &outletName
		detail.CompanyID = &companyID
		itemQuery = `SELECT dni.id::text, dni.item_type, dni.product_id, dni.ingredient_id,
			CASE WHEN dni.item_type = 'DEVICE' THEN d.id END,
			CASE WHEN dni.item_type = 'DEVICE' THEN COALESCE(d.device_name, NULLIF(dni.device_name, ''), 'Perangkat') END,
			CASE WHEN dni.item_type = 'DEVICE' THEN COALESCE(d.device_type, NULLIF(dni.device_type, '')) END,
			CASE WHEN dni.item_type = 'DEVICE' THEN d.serial_number END,
			` + fmt.Sprintf(deviceCodeExpr, "dni") + `,
			` + fmt.Sprintf(deviceNameExpr, "dni", "dni") + `,
			dni.unit_id, COALESCE(u.code, ''),
			dni.batch_id::text, COALESCE(dni.batch_number, b.batch_number), b.expiry_date::text,
			dni.quantity_returned::float8, 0::float8, dni.quantity_returned::float8,
			dni.unit_price::float8,
			COALESCE(p.weight_gram, i.weight_gram, 0)::float8,
			COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::float8
			FROM purchasing.debit_note_items dni
			LEFT JOIN inventory.item_batches b ON b.id = dni.batch_id
			LEFT JOIN master.products p ON p.id = dni.product_id
			LEFT JOIN master.ingredients i ON i.id = dni.ingredient_id
			LEFT JOIN master.units u ON u.id = dni.unit_id
			LEFT JOIN master.devices d ON d.id = dni.reference_device_id
			WHERE dni.debit_note_id = $1::uuid
			ORDER BY dni.created_at ASC, dni.id ASC`
	default:
		return nil, fmt.Errorf("%w: jenis referensi pengiriman tidak dikenal", ErrInvalidInput)
	}
	rows, err := r.db.Query(ctx, itemQuery, referenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	detail.Items = make([]domain.ReferenceItem, 0)
	for rows.Next() {
		var it domain.ReferenceItem
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.DeviceID, &it.DeviceName, &it.DeviceType, &it.SerialNumber,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode,
			&it.BatchID, &it.BatchNumber, &it.ExpiryDate,
			&it.QuantityReference, &it.QuantityShipped, &it.RemainingQuantity,
			&it.UnitValueAmount, &it.WeightGram, &it.VolumeCubicCentimeter); err != nil {
			return nil, err
		}
		it.DeviceSerialNumber = it.SerialNumber
		detail.Items = append(detail.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return detail, nil
}

func mapReferenceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: dokumen referensi tidak ditemukan", ErrNotFound)
	}
	return err
}

// --- Landed cost allocation persistence ------------------------------------

func (r *Repository) InsertCostAllocation(ctx context.Context, exec DBTX, shipmentID, shipmentItemID string,
	line domain.AllocationLine, method, costAdjustmentID string, valuationLayerID *string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO delivery.cost_allocations
		(shipment_id, shipment_item_id, item_type, product_id, ingredient_id, batch_id,
		 allocation_method, allocated_cost_amount, valuation_layer_id, cost_adjustment_id, is_applied_to_cost_of_goods_sold)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::uuid, $7, $8, $9::uuid, $10::uuid, TRUE)
		RETURNING id::text`,
		shipmentID, shipmentItemID, line.ItemType, line.ProductID, line.IngredientID, line.BatchID,
		method, line.AllocatedAmount, valuationLayerID, costAdjustmentID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan alokasi biaya: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertCostAdjustment(ctx context.Context, exec DBTX, shipment domain.ShipmentRow,
	line domain.AllocationLine, adjustmentType, actorID, note string) (string, error) {
	outletID := 1
	if shipment.SourceOutletID != nil {
		outletID = *shipment.SourceOutletID
	} else if shipment.TargetOutletID != nil {
		outletID = *shipment.TargetOutletID
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.cost_adjustments
		(item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
		 source_document_type, source_document_id, posted_by_user_id, notes)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, 'DELIVERY_SHIPMENT', $8::uuid, $9::uuid, $10)
		RETURNING id::text`,
		line.ItemType, line.ProductID, line.IngredientID, outletID, line.BatchID,
		adjustmentType, line.AllocatedAmount, shipment.ID, actorID, note).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan penyesuaian biaya: %w", err)
	}
	return id, nil
}

func (r *Repository) FindValuationLayer(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, batchID *string) (*string, error) {
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM inventory.valuation_layers
		WHERE item_type = $1 AND outlet_id = $2
		  AND (($3::int IS NULL AND product_id IS NULL) OR product_id = $3)
		  AND (($4::int IS NULL AND ingredient_id IS NULL) OR ingredient_id = $4)
		  AND (($5::uuid IS NULL AND batch_id IS NULL) OR batch_id = $5::uuid)
		ORDER BY received_at ASC LIMIT 1`,
		itemType, outletID, productID, ingredientID, batchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (r *Repository) IncreaseValuationLayerCost(ctx context.Context, exec DBTX, layerID string, increase decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers SET unit_cost = unit_cost + $2 WHERE id = $1::uuid`, layerID, increase); err != nil {
		return fmt.Errorf("perbarui HPP lapisan valuasi: %w", err)
	}
	return nil
}

func (r *Repository) MarkFreightCostsApplied(ctx context.Context, exec DBTX, shipmentID string) error {
	if _, err := exec.Exec(ctx, `UPDATE delivery.freight_costs SET payment_status = 'INCLUDED_IN_BILL', updated_at = NOW()
		WHERE shipment_id = $1::uuid AND payment_bearer = 'BUYER'`, shipmentID); err != nil {
		return fmt.Errorf("tandai ongkos kirim teralokasi: %w", err)
	}
	return nil
}

func (r *Repository) BuyerFreightTotal(ctx context.Context, exec DBTX, shipmentID string) (decimal.Decimal, error) {
	var raw string
	if err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(amount * exchange_rate), 0)::text
		FROM delivery.freight_costs WHERE shipment_id = $1::uuid AND payment_bearer = 'BUYER'`, shipmentID).Scan(&raw); err != nil {
		return decimal.Zero, err
	}
	return dec(raw), nil
}

// MarkTransferInTransit mirrors a delivery dispatch onto its source transfer so
// Item Transit stays consistent with the logistics document.
func (r *Repository) MarkTransferInTransit(ctx context.Context, exec DBTX, shipmentID string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_transfers st SET status = 'IN_TRANSIT', updated_at = NOW()
		FROM delivery.shipments s
		WHERE s.id = $1::uuid AND s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
		  AND st.status = 'APPROVED'`, shipmentID)
	if err != nil {
		return fmt.Errorf("selaraskan status transfer: %w", err)
	}
	return nil
}

func (r *Repository) MarkTransferCompleted(ctx context.Context, exec DBTX, shipmentID string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.stock_transfers st SET status = 'COMPLETED', received_at = NOW(), updated_at = NOW()
		FROM delivery.shipments s
		WHERE s.id = $1::uuid AND s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
		  AND st.status IN ('IN_TRANSIT','PARTIALLY_RECEIVED')`, shipmentID)
	if err != nil {
		return fmt.Errorf("selaraskan penyelesaian transfer: %w", err)
	}
	return nil
}

func stringPtrValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func timeNow() time.Time { return time.Now() }
