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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
)

var (
	ErrNotFound     = errors.New("data pengiriman tidak ditemukan")
	ErrDuplicate    = errors.New("data pengiriman sudah terdaftar (duplikat)")
	ErrInvalidState = errors.New("status pengiriman tidak mengizinkan aksi ini")
	ErrInvalidInput = errors.New("data pengiriman tidak valid")
)

// DBTX is the minimal executor contract so shipment, POD, landed cost, and
// audit rows commit in one transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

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
LEFT JOIN iam.users cu ON cu.id = s.created_by_user_id
LEFT JOIN inventory.stock_transfers st ON s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
LEFT JOIN purchasing.purchase_orders po ON s.reference_type = 'PURCHASE_ORDER' AND po.id = s.reference_id
LEFT JOIN purchasing.goods_receipts gr ON s.reference_type = 'GOODS_RECEIPT' AND gr.id = s.reference_id`

const shipmentReferenceExpr = `CASE s.reference_type
	WHEN 'STOCK_TRANSFER' THEN COALESCE(st.transfer_number, s.reference_id::text)
	WHEN 'PURCHASE_ORDER' THEN COALESCE(po.purchase_order_number, s.reference_id::text)
	WHEN 'GOODS_RECEIPT' THEN COALESCE(gr.goods_receipt_number, s.reference_id::text)
	ELSE s.reference_id::text END`

const shipmentFreightExpr = `COALESCE((SELECT SUM(fc.amount * fc.exchange_rate)
	FROM delivery.freight_costs fc WHERE fc.shipment_id = s.id AND fc.payment_bearer = 'BUYER'), 0)::text`

const shipmentSelect = `SELECT s.id::text, s.shipment_number, s.tracking_number, s.company_id, c.name,
	s.reference_type, s.reference_id::text, ` + shipmentReferenceExpr + `,
	s.courier_id, cr.name, s.driver_name, s.vehicle_plate_number,
	s.source_outlet_id, so.name, s.target_outlet_id, to2.name,
	s.origin_address, s.origin_city, s.destination_address, s.destination_city,
	s.status, s.shipped_at, s.estimated_arrival_at, s.delivered_at,
	s.total_weight_gram::text, s.total_volume_cubic_centimeter::text, s.total_packages,
	s.notes, s.created_by_user_id::text, cu.full_name, s.created_at, s.updated_at,
	` + shipmentFreightExpr + `,
	(SELECT COUNT(*)::int FROM delivery.shipment_items si WHERE si.shipment_id = s.id)
	` + shipmentBase

var shipmentSortColumns = map[string]string{
	"shipment_number":     "s.shipment_number",
	"reference_number":    shipmentReferenceExpr,
	"courier_name":        "cr.name",
	"origin_city":         "s.origin_city",
	"destination_city":    "s.destination_city",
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
	if v := strings.TrimSpace(f.Search); v != "" {
		p := argument(idx)
		conditions = append(conditions, fmt.Sprintf(
			`(s.shipment_number ILIKE '%%' || %s || '%%' OR COALESCE(s.tracking_number,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(s.vehicle_plate_number,'') ILIKE '%%' || %s || '%%'
			  OR COALESCE(s.driver_name,'') ILIKE '%%' || %s || '%%'
			  OR `+shipmentReferenceExpr+` ILIKE '%%' || %s || '%%')`,
			p, p, p, p, p))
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
	if err := row.Scan(&s.ID, &s.ShipmentNumber, &s.TrackingNumber, &s.CompanyID, &s.CompanyName,
		&s.ReferenceType, &s.ReferenceID, &s.ReferenceNumber,
		&s.CourierID, &s.CourierName, &s.DriverName, &s.VehiclePlateNumber,
		&s.SourceOutletID, &s.SourceOutletName, &s.TargetOutletID, &s.TargetOutletName,
		&s.OriginAddress, &s.OriginCity, &s.DestinationAddress, &s.DestinationCity,
		&s.Status, &s.ShippedAt, &s.EstimatedArrivalAt, &s.DeliveredAt,
		&weight, &volume, &s.TotalPackages, &s.Notes, &s.CreatedByUserID, &s.CreatedByName,
		&s.CreatedAt, &s.UpdatedAt, &freight, &s.ItemCount); err != nil {
		return nil, err
	}
	s.TotalWeightGram = dec(weight)
	s.TotalVolumeCubicCentimeter = dec(volume)
	s.TotalShippingCost = dec(freight)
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
	return row, nil
}

func (r *Repository) listShipmentItems(ctx context.Context, exec DBTX, shipmentID string) ([]domain.ShipmentItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT si.id::text, si.shipment_id::text, si.stock_transfer_item_id::text,
		si.item_type, si.product_id, si.ingredient_id,
		COALESCE(p.sku, i.code), COALESCE(p.name, i.name), si.unit_id, u.code, si.batch_id::text, ib.batch_number,
		si.quantity_shipped::text, si.quantity_received::text, si.quantity_damaged::text,
		si.unit_value_amount::text,
		COALESCE(NULLIF(si.weight_gram, 0), p.weight_gram, i.weight_gram, 0)::text,
		COALESCE(NULLIF(si.volume_cubic_centimeter, 0), p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::text,
		si.created_at
		FROM delivery.shipment_items si
		JOIN master.units u ON u.id = si.unit_id
		LEFT JOIN master.products p ON p.id = si.product_id
		LEFT JOIN master.ingredients i ON i.id = si.ingredient_id
		LEFT JOIN inventory.item_batches ib ON ib.id = si.batch_id
		WHERE si.shipment_id = $1 ORDER BY COALESCE(p.name, i.name)`, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("ambil item pengiriman: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ShipmentItemRow, 0)
	for rows.Next() {
		var it domain.ShipmentItemRow
		var qty, received, damaged, value, weight, volume string
		if err := rows.Scan(&it.ID, &it.ShipmentID, &it.StockTransferItemID, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.BatchID, &it.BatchNumber,
			&qty, &received, &damaged, &value, &weight, &volume, &it.CreatedAt); err != nil {
			return nil, err
		}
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
		currency_code, exchange_rate::text, payment_bearer, payment_status, notes, created_at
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
			&f.CurrencyCode, &rate, &f.PaymentBearer, &f.PaymentStatus, &f.Notes, &f.CreatedAt); err != nil {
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
		recipient_relation, signature_image_url, photo_proof_url, latitude::text, longitude::text, notes, created_at
		FROM delivery.proof_of_deliveries WHERE shipment_id = $1 ORDER BY received_at DESC LIMIT 1`, shipmentID).
		Scan(&p.ID, &p.ShipmentID, &p.ReceivedByName, &p.ReceivedAt, &p.RecipientRelation,
			&p.SignatureImageURL, &p.PhotoProofURL, &lat, &lng, &p.Notes, &p.CreatedAt)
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
		(shipment_number, tracking_number, company_id, reference_type, reference_id, courier_id,
		 driver_name, vehicle_plate_number, source_outlet_id, target_outlet_id,
		 origin_address, origin_city, destination_address, destination_city,
		 status, estimated_arrival_at, total_weight_gram, total_volume_cubic_centimeter,
		 total_packages, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		 'DRAFT', NULLIF($15, '')::timestamptz, $16, $17, $18, $19, $20::uuid)
		RETURNING id::text`,
		number, input.TrackingNumber, input.CompanyID, input.ReferenceType, input.ReferenceID,
		input.CourierID, input.DriverName, input.VehiclePlateNumber, input.SourceOutletID, input.TargetOutletID,
		input.OriginAddress, input.OriginCity, input.DestinationAddress, input.DestinationCity,
		stringPtrValue(input.EstimatedArrivalAt), totalWeight, totalVolume, input.TotalPackages,
		input.Notes, actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("buat surat jalan: %w", err)
	}
	for _, item := range input.Items {
		if _, err := exec.Exec(ctx, `INSERT INTO delivery.shipment_items
			(shipment_id, item_type, product_id, ingredient_id, unit_id, batch_id,
			 quantity_shipped, unit_value_amount, weight_gram, volume_cubic_centimeter)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid, $7, $8, $9, $10)`,
			id, item.ItemType, item.ProductID, item.IngredientID, item.UnitID, item.BatchID,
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
		 latitude, longitude, notes)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`,
		id, input.ReceivedByName, input.RecipientRelation, input.SignatureImageURL, input.PhotoProofURL,
		input.Latitude, input.Longitude, input.Notes); err != nil {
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

	rows, err = r.db.Query(ctx, `SELECT id, COALESCE(code,''), name FROM master.couriers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.OptionItem
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Couriers = append(out.Couriers, it)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `
		SELECT st.id::text, st.transfer_number, 'STOCK_TRANSFER', st.status, st.source_outlet_id, o.name
		FROM inventory.stock_transfers st JOIN master.outlets o ON o.id = st.source_outlet_id
		WHERE st.status IN ('APPROVED','IN_TRANSIT')
		UNION ALL
		SELECT po.id::text, po.purchase_order_number, 'PURCHASE_ORDER', po.status, po.destination_outlet_id, o.name
		FROM purchasing.purchase_orders po JOIN master.outlets o ON o.id = po.destination_outlet_id
		WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED')
		UNION ALL
		SELECT gr.id::text, gr.goods_receipt_number, 'GOODS_RECEIPT', gr.status, gr.destination_outlet_id, o.name
		FROM purchasing.goods_receipts gr JOIN master.outlets o ON o.id = gr.destination_outlet_id
		WHERE gr.status IN ('RECEIVED','INSPECTED')
		ORDER BY 2 DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.ReferenceOption
		if err := rows.Scan(&it.ID, &it.Number, &it.ReferenceType, &it.Status, &it.OutletID, &it.OutletName); err != nil {
			rows.Close()
			return nil, err
		}
		out.References = append(out.References, it)
	}
	rows.Close()
	return out, rows.Err()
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
