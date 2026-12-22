package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
)

var purchaseOrderSortColumns = map[string]string{
	"purchase_order_number":  "po.purchase_order_number",
	"created_at":             "po.created_at",
	"expected_delivery_date": "po.expected_delivery_date",
	"vendor_name":            "v.name",
	"outlet_name":            "o.name",
	"total_amount":           "po.total_amount",
	"status":                 "po.status",
	"approved_at":            "po.approved_at",
	"submitted_at":           "(SELECT MIN(al.created_at) FROM purchasing.purchasing_audit_logs al WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT'))",
	"cancelled_at":           "(SELECT MAX(al.created_at) FROM purchasing.purchasing_audit_logs al WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action = 'CANCELLED')",
	"created_by_name":        "cu.full_name",
	"approved_by_name":       "au.full_name",
}

const purchaseOrderBase = `
FROM purchasing.purchase_orders po
JOIN master.vendors v ON v.id = po.vendor_id
JOIN master.outlets o ON o.id = po.destination_outlet_id
JOIN master.companies c ON c.id = po.buyer_company_id
JOIN iam.users cu ON cu.id = po.created_by_user_id
LEFT JOIN iam.users au ON au.id = po.approved_by_user_id`

func purchaseOrderConditions(f domain.PurchaseOrderFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("po.destination_outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("po.destination_outlet_id = %s", *outletScope)
	}
	if f.VendorID != nil {
		add("po.vendor_id = %s", *f.VendorID)
	}
	if f.BuyerCompanyID != nil {
		add("po.buyer_company_id = %s", *f.BuyerCompanyID)
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		add("po.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("po.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("po.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(po.purchase_order_number ILIKE %s OR v.name ILIKE %s OR COALESCE(po.notes, '') ILIKE %s
			  OR EXISTS (SELECT 1 FROM purchasing.purchase_order_items poi
			             JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
			             JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
			             WHERE poi.purchase_order_id = po.id AND pr.purchase_request_number ILIKE %s))`,
			argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) ListPurchaseOrders(ctx context.Context, f domain.PurchaseOrderFilter, outletScope *int) ([]domain.PurchaseOrderRow,
	int64, *domain.PurchaseOrderSummary, error) {
	where, args := purchaseOrderConditions(f, outletScope)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+purchaseOrderBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung pesanan pembelian: %w", err)
	}
	summary := &domain.PurchaseOrderSummary{}
	var orderValue string
	summarySQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE po.status = 'SUBMITTED'),
		COUNT(*) FILTER (WHERE po.status IN ('APPROVED', 'PARTIALLY_RECEIVED')),
		COALESCE(SUM(po.total_amount) FILTER (WHERE po.status <> 'CANCELLED'), 0)::text
		` + purchaseOrderBase + " " + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&summary.TotalOrders, &summary.PendingApproval, &summary.PendingReceipt, &orderValue); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan pesanan pembelian: %w", err)
	}
	summary.TotalOrderValue = dec(orderValue)

	query := `SELECT po.id::text, po.purchase_order_number, po.vendor_id, v.name, po.buyer_company_id, c.name,
		po.destination_outlet_id, o.name, po.purchase_request_id::text,
		COALESCE((SELECT ARRAY_AGG(DISTINCT pr.purchase_request_number)
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
			JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
			WHERE poi.purchase_order_id = po.id), ARRAY[]::varchar[]),
		po.currency_code, po.exchange_rate::text, po.subtotal_amount::text, po.discount_amount::text,
		po.tax_amount::text, po.total_amount::text, po.status, po.shipment_id::text,
		EXISTS (SELECT 1 FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED'),
		(SELECT gr.id::text FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		(SELECT gr.goods_receipt_number FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		COALESCE(po.expected_delivery_date::text, ''),
		po.payment_terms, po.notes, po.created_by_user_id::text, cu.full_name,
		po.approved_by_user_id::text, au.full_name, po.approved_at,
		(SELECT MIN(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')),
		(SELECT COALESCE(al.actor_name, su.full_name) FROM purchasing.purchasing_audit_logs al
			LEFT JOIN iam.users su ON su.id = al.actor_user_id
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')
			ORDER BY al.created_at ASC LIMIT 1),
		(SELECT MAX(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action = 'CANCELLED'),
		(SELECT al.reason FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('REJECTED', 'CANCELLED')
			ORDER BY al.created_at DESC LIMIT 1),
		COALESCE((
			SELECT ARRAY_AGG(DISTINCT irs.number) FROM (
				SELECT ir.item_request_number AS number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
				JOIN inventory.item_request_purchase_request_links l ON l.purchase_request_id = pri.purchase_request_id
				JOIN inventory.item_requests ir ON ir.id = l.item_request_id
				WHERE poi.purchase_order_id = po.id
				UNION
				SELECT ir2.item_request_number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri2 ON pri2.id = poi.purchase_request_item_id
				JOIN purchasing.purchase_requests pr2 ON pr2.id = pri2.purchase_request_id
				JOIN inventory.item_requests ir2 ON ir2.id = pr2.item_request_id
				WHERE poi.purchase_order_id = po.id
			) irs
		), ARRAY[]::varchar[]),
		po.order_discount_amount::text, po.order_discount_percentage::text, po.early_payment_discount_percentage::text,
		(SELECT COUNT(*)::int FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(poi.quantity_ordered), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(GREATEST(poi.quantity_ordered - COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0) - LEAST(COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0), COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		po.created_at, po.updated_at
		` + purchaseOrderBase + " " + where + " ORDER BY " +
		sortedClause(f.SortBy, f.SortDir, purchaseOrderSortColumns, "po.created_at DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar pesanan pembelian: %w", err)
	}
	defer rows.Close()
	items := make([]domain.PurchaseOrderRow, 0)
	for rows.Next() {
		row, err := scanPurchaseOrderHeader(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, *row)
	}
	return items, total, summary, rows.Err()
}

func scanPurchaseOrderHeader(rows rowScanner) (*domain.PurchaseOrderRow, error) {
	var row domain.PurchaseOrderRow
	var expected string
	var rate, subtotal, discount, tax, total, qtyOrdered, qtyReceived, qtyRemaining string
	var createdName, approvedID, approvedName, submittedName *string
	var orderDiscount, orderDiscountPct, earlyDiscountPct string
	if err := rows.Scan(&row.ID, &row.PurchaseOrderNumber, &row.VendorID, &row.VendorName,
		&row.BuyerCompanyID, &row.CompanyName, &row.DestinationOutletID, &row.OutletName,
		&row.PurchaseRequestID, &row.PurchaseRequestNumbers, &row.CurrencyCode, &rate, &subtotal, &discount,
		&tax, &total, &row.Status, &row.ShipmentID, &row.HasActiveGRN, &row.GRNID, &row.GRNNumber,
		&expected, &row.PaymentTerms, &row.Notes,
		&row.CreatedByUserID, &createdName, &approvedID, &approvedName, &row.ApprovedAt,
		&row.SubmittedAt, &submittedName, &row.CancelledAt, &row.RejectedReason, &row.ItemRequestNumbers,
		&orderDiscount, &orderDiscountPct, &earlyDiscountPct,
		&row.ItemCount, &qtyOrdered, &qtyReceived, &qtyRemaining, &row.CreatedAt, &row.UpdatedAt); err != nil {
		return nil, err
	}
	if expected != "" {
		row.ExpectedDeliveryDate = &expected
	}
	row.CreatedByName = createdName
	row.ApprovedByUserID = approvedID
	row.ApprovedByName = approvedName
	row.SubmittedByName = submittedName
	row.OrderDiscountAmount = dec(orderDiscount)
	row.OrderDiscountPercentage = dec(orderDiscountPct)
	row.EarlyPaymentDiscountPercentage = dec(earlyDiscountPct)
	row.ExchangeRate = dec(rate)
	row.SubtotalAmount = dec(subtotal)
	row.DiscountAmount = dec(discount)
	row.TaxAmount = dec(tax)
	row.TotalAmount = dec(total)
	row.TotalQuantityOrdered = dec(qtyOrdered)
	row.TotalQuantityReceived = dec(qtyReceived)
	row.TotalOrderedQty = row.TotalQuantityOrdered
	row.TotalReceivedQty = row.TotalQuantityReceived
	row.TotalRemainingQty = dec(qtyRemaining)
	row.GrossAmount = row.SubtotalAmount.Add(row.DiscountAmount).Round(4)
	row.ItemDiscountAmount = row.DiscountAmount.Sub(row.OrderDiscountAmount).Round(4)
	if row.ItemDiscountAmount.LessThan(decimal.Zero) {
		row.ItemDiscountAmount = decimal.Zero
	}
	return &row, nil
}

func (r *Repository) GetPurchaseOrder(ctx context.Context, exec DBTX, id string) (*domain.PurchaseOrderRow, error) {
	query := `SELECT po.id::text, po.purchase_order_number, po.vendor_id, v.name, po.buyer_company_id, c.name,
		po.destination_outlet_id, o.name, po.purchase_request_id::text,
		COALESCE((SELECT ARRAY_AGG(DISTINCT pr.purchase_request_number)
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
			JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
			WHERE poi.purchase_order_id = po.id), ARRAY[]::varchar[]),
		po.currency_code, po.exchange_rate::text, po.subtotal_amount::text, po.discount_amount::text,
		po.tax_amount::text, po.total_amount::text, po.status, po.shipment_id::text,
		EXISTS (SELECT 1 FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED'),
		(SELECT gr.id::text FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		(SELECT gr.goods_receipt_number FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		COALESCE(po.expected_delivery_date::text, ''),
		po.payment_terms, po.notes, po.created_by_user_id::text, cu.full_name,
		po.approved_by_user_id::text, au.full_name, po.approved_at,
		(SELECT MIN(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')),
		(SELECT COALESCE(al.actor_name, su.full_name) FROM purchasing.purchasing_audit_logs al
			LEFT JOIN iam.users su ON su.id = al.actor_user_id
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')
			ORDER BY al.created_at ASC LIMIT 1),
		(SELECT MAX(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action = 'CANCELLED'),
		(SELECT al.reason FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('REJECTED', 'CANCELLED')
			ORDER BY al.created_at DESC LIMIT 1),
		COALESCE((
			SELECT ARRAY_AGG(DISTINCT irs.number) FROM (
				SELECT ir.item_request_number AS number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
				JOIN inventory.item_request_purchase_request_links l ON l.purchase_request_id = pri.purchase_request_id
				JOIN inventory.item_requests ir ON ir.id = l.item_request_id
				WHERE poi.purchase_order_id = po.id
				UNION
				SELECT ir2.item_request_number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri2 ON pri2.id = poi.purchase_request_item_id
				JOIN purchasing.purchase_requests pr2 ON pr2.id = pri2.purchase_request_id
				JOIN inventory.item_requests ir2 ON ir2.id = pr2.item_request_id
				WHERE poi.purchase_order_id = po.id
			) irs
		), ARRAY[]::varchar[]),
		po.order_discount_amount::text, po.order_discount_percentage::text, po.early_payment_discount_percentage::text,
		(SELECT COUNT(*)::int FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(poi.quantity_ordered), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(GREATEST(poi.quantity_ordered - COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0) - LEAST(COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0), COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		po.created_at, po.updated_at
		` + purchaseOrderBase + ` WHERE po.id = $1`
	row, err := scanPurchaseOrderHeader(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pesanan pembelian: %w", err)
	}
	row.Items, err = r.purchaseOrderItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	row.Receipts, err = r.GoodsReceiptsByOrder(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	var pct, amount, earlyPct string
	if err := exec.QueryRow(ctx, `SELECT order_discount_rule_id::text, order_discount_percentage::text,
		order_discount_amount::text, early_payment_rule_id::text, normal_payment_term_days,
		discount_payment_term_days, early_payment_discount_percentage::text
		FROM purchasing.purchase_orders WHERE id = $1::uuid`, id).
		Scan(&row.OrderDiscountRuleID, &pct, &amount, &row.EarlyPaymentRuleID,
			&row.NormalPaymentTermDays, &row.DiscountPaymentTermDays, &earlyPct); err == nil {
		row.OrderDiscountPercentage = dec(pct)
		row.OrderDiscountAmount = dec(amount)
		row.EarlyPaymentDiscountPercentage = dec(earlyPct)
	}
	row.AppliedDiscounts, err = r.PurchaseOrderAppliedDiscounts(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateOrderDeliveryInfo(ctx, exec, row); err != nil {
		return nil, err
	}
	row.StatusLabel = purchaseOrderStatusLabel(row.Status)
	return row, nil
}

func purchaseOrderStatusLabel(status string) string {
	switch status {
	case "DRAFT":
		return "Draf"
	case "SUBMITTED":
		return "Menunggu Persetujuan"
	case "APPROVED":
		return "Disetujui"
	case "PARTIALLY_RECEIVED":
		return "Diterima Sebagian"
	case "RECEIVED":
		return "Diterima Penuh"
	case "CLOSED":
		return "Ditutup"
	case "CANCELLED":
		return "Dibatalkan"
	default:
		return strings.ReplaceAll(status, "_", " ")
	}
}

func shipmentStatusLabelID(status string) string {
	switch status {
	case "DRAFT":
		return "Draf"
	case "MANIFESTED":
		return "Siap Kirim"
	case "IN_TRANSIT":
		return "Dalam Perjalanan"
	case "DELIVERED":
		return "Terkirim (POD)"
	case "RETURNED":
		return "Dikembalikan"
	case "CANCELLED":
		return "Dibatalkan"
	default:
		return strings.ReplaceAll(status, "_", " ")
	}
}

// CheckPurchaseOrderDeliveryFreight reports whether any non-cancelled delivery
// shipment tied to this PO already recorded positive shipping/freight costs.
func (r *Repository) CheckPurchaseOrderDeliveryFreight(ctx context.Context, exec DBTX, orderID string) (bool, decimal.Decimal, []string, error) {
	rows, err := exec.Query(ctx, `
		SELECT s.shipment_number,
		       COALESCE(SUM(fc.amount * fc.exchange_rate), 0)::text
		FROM delivery.shipments s
		JOIN delivery.freight_costs fc ON fc.shipment_id = s.id
		WHERE s.reference_type = 'PURCHASE_ORDER'
		  AND s.reference_id = $1::uuid
		  AND s.status <> 'CANCELLED'
		  AND fc.amount > 0
		GROUP BY s.id, s.shipment_number
		ORDER BY s.created_at ASC
	`, orderID)
	if err != nil {
		return false, decimal.Zero, nil, fmt.Errorf("periksa ongkos kirim modul pengiriman: %w", err)
	}
	defer rows.Close()
	total := decimal.Zero
	numbers := make([]string, 0)
	for rows.Next() {
		var num, amt string
		if err := rows.Scan(&num, &amt); err != nil {
			return false, decimal.Zero, nil, err
		}
		numbers = append(numbers, num)
		total = total.Add(dec(amt))
	}
	if err := rows.Err(); err != nil {
		return false, decimal.Zero, nil, err
	}
	return len(numbers) > 0 && total.GreaterThan(decimal.Zero), total, numbers, nil
}

func (r *Repository) hydrateOrderDeliveryInfo(ctx context.Context, exec DBTX, row *domain.PurchaseOrderRow) error {
	hasFreight, freightTotal, _, err := r.CheckPurchaseOrderDeliveryFreight(ctx, exec, row.ID)
	if err != nil {
		return err
	}
	row.HasDeliveryFreight = hasFreight
	row.DeliveryFreightTotal = freightTotal

	sRows, err := exec.Query(ctx, `
		SELECT s.id::text, s.shipment_number, s.status, s.courier_id, c.name,
		       s.tracking_number, s.delivered_at,
		       (SELECT pod.received_by_name FROM delivery.proof_of_deliveries pod
		        WHERE pod.shipment_id = s.id ORDER BY pod.received_at DESC LIMIT 1),
		       COALESCE((SELECT SUM(fc.amount * fc.exchange_rate) FROM delivery.freight_costs fc
		                 WHERE fc.shipment_id = s.id AND fc.amount > 0), 0)::text
		FROM delivery.shipments s
		JOIN master.couriers c ON c.id = s.courier_id
		WHERE s.reference_type = 'PURCHASE_ORDER'
		  AND s.reference_id = $1::uuid
		  AND s.status = 'DELIVERED'
		ORDER BY s.delivered_at DESC NULLS LAST, s.created_at DESC
	`, row.ID)
	if err != nil {
		return fmt.Errorf("ambil surat jalan POD terkait PO: %w", err)
	}
	shipments := make([]domain.LinkedDeliveryShipment, 0)
	for sRows.Next() {
		var sh domain.LinkedDeliveryShipment
		var ft string
		if err := sRows.Scan(&sh.ID, &sh.ShipmentNumber, &sh.Status, &sh.CourierID, &sh.CourierName,
			&sh.TrackingNumber, &sh.DeliveredAt, &sh.ReceivedByName, &ft); err != nil {
			sRows.Close()
			return err
		}
		sh.StatusLabel = shipmentStatusLabelID(sh.Status)
		sh.FreightTotal = dec(ft)
		shipments = append(shipments, sh)
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return err
	}
	sRows.Close()

	for i := range shipments {
		iRows, err := exec.Query(ctx, `
			SELECT si.item_type, si.product_id, si.ingredient_id, si.device_id, si.unit_id,
			       si.quantity_shipped::text, si.quantity_received::text, si.quantity_damaged::text
			FROM delivery.shipment_items si
			WHERE si.shipment_id = $1::uuid
			ORDER BY si.created_at ASC
		`, shipments[i].ID)
		if err != nil {
			return fmt.Errorf("ambil rincian item surat jalan POD: %w", err)
		}
		for iRows.Next() {
			var it domain.LinkedDeliveryShipmentItem
			var qs, qr, qd string
			if err := iRows.Scan(&it.ItemType, &it.ProductID, &it.IngredientID, &it.DeviceID, &it.UnitID, &qs, &qr, &qd); err != nil {
				iRows.Close()
				return err
			}
			it.QuantityShipped = dec(qs)
			it.QuantityReceived = dec(qr)
			it.QuantityDamaged = dec(qd)
			shipments[i].Items = append(shipments[i].Items, it)
		}
		if err := iRows.Err(); err != nil {
			iRows.Close()
			return err
		}
		iRows.Close()
	}
	row.LinkedShipments = shipments
	return nil
}

func (r *Repository) purchaseOrderItems(ctx context.Context, exec DBTX, orderID string) ([]domain.PurchaseOrderItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT poi.id::text, poi.purchase_order_id::text, poi.purchase_request_item_id::text,
		poi.item_type, poi.product_id, poi.ingredient_id,
		poi.device_type, poi.device_name, poi.device_brand, poi.device_model, poi.reference_device_id,
		COALESCE(p.sku, i.code, CASE WHEN poi.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, poi.device_name),
		poi.unit_id, u.code, u.name,
		poi.quantity_ordered::text, poi.unit_price::text, poi.discount_amount::text, poi.tax_rate::text,
		poi.tax_amount::text, poi.subtotal_amount::text,
		COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)::text,
		COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)::text,
		COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)::text,
		GREATEST(poi.quantity_ordered
			- COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)
			- LEAST(COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0),
			          COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)::text,
		poi.buyer_company_id,
		COALESCE(p.weight_gram, i.weight_gram, 0)::text,
		COALESCE(p.volume_cubic_centimeter, i.volume_cubic_centimeter, 0)::text,
		poi.created_at, poi.updated_at
		FROM purchasing.purchase_order_items poi
		JOIN master.units u ON u.id = poi.unit_id
		LEFT JOIN master.products p ON p.id = poi.product_id
		LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
		WHERE poi.purchase_order_id = $1
		ORDER BY COALESCE(p.name, i.name, poi.device_name)`, orderID)
	if err != nil {
		return nil, fmt.Errorf("ambil item pesanan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.PurchaseOrderItemRow, 0)
	for rows.Next() {
		var item domain.PurchaseOrderItemRow
		var qty, price, disc, rate, tax, subtotal, accepted, rejected, settled, remaining, weight, volume string
		if err := rows.Scan(&item.ID, &item.PurchaseOrderID, &item.PurchaseRequestItemID, &item.ItemType,
			&item.ProductID, &item.IngredientID,
			&item.DeviceType, &item.DeviceName, &item.DeviceBrand, &item.DeviceModel, &item.ReferenceDeviceID,
			&item.ItemCode, &item.ItemName,
			&item.UnitID, &item.UnitCode, &item.UnitName, &qty, &price, &disc, &rate, &tax, &subtotal,
			&accepted, &rejected, &settled, &remaining, &item.BuyerCompanyID, &weight, &volume, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.QuantityOrdered = dec(qty)
		item.UnitPrice = dec(price)
		item.DiscountAmount = dec(disc)
		item.TaxRate = dec(rate)
		item.TaxAmount = dec(tax)
		item.SubtotalAmount = dec(subtotal)
		item.QuantityAccepted = dec(accepted)
		item.GrossAmount = item.QuantityOrdered.Mul(item.UnitPrice).Round(4)
		if item.GrossAmount.GreaterThan(decimal.Zero) {
			item.DiscountPercent = item.DiscountAmount.Mul(decimal.NewFromInt(100)).Div(item.GrossAmount).Round(2)
		}
		item.LineTotal = item.SubtotalAmount.Add(item.TaxAmount).Round(4)
		item.QuantityReceived = item.QuantityAccepted
		item.QuantityRejected = dec(rejected)
		item.RejectedSettledQty = dec(settled)
		if item.RejectedSettledQty.GreaterThan(item.QuantityRejected) {
			item.RejectedSettledQty = item.QuantityRejected
		}
		item.RejectedUnsettledQty = item.QuantityRejected.Sub(item.RejectedSettledQty)
		item.RemainingQuantity = dec(remaining)
		item.WeightGram = dec(weight)
		item.VolumeCubicCentimeter = dec(volume)
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanPurchaseOrderRow(row rowScanner) (*domain.PurchaseOrderRow, error) {
	return scanPurchaseOrderHeader(row)
}

func (r *Repository) CreatePurchaseOrder(ctx context.Context, exec DBTX, input domain.PurchaseOrderInput, number, actorID string,
	subtotal, discount, tax, total decimal.Decimal) (string, error) {
	var id string
	primaryPR := ""
	if len(input.PurchaseRequestIDs) > 0 {
		primaryPR = input.PurchaseRequestIDs[0]
	}
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_orders
		(purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id, purchase_request_id,
		 currency_code, exchange_rate, subtotal_amount, discount_amount, tax_amount, total_amount,
		 status, expected_delivery_date, payment_terms, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6, $7, $8, $9, $10, $11, 'DRAFT',
		 NULLIF($12, '')::date, $13, $14, $15::uuid)
		RETURNING id::text`,
		number, input.VendorID, input.BuyerCompanyID, input.DestinationOutletID, primaryPR,
		strings.ToUpper(strings.TrimSpace(input.CurrencyCode)), input.ExchangeRate,
		subtotal, discount, tax, total, stringPtrValue(input.ExpectedDeliveryDate),
		input.PaymentTerms, input.Notes, actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("buat pesanan pembelian: %w", err)
	}
	itemIDs := make([]string, 0, len(input.Items))
	for _, item := range input.Items {
		var itemID string
		if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_order_items
			(purchase_order_id, purchase_request_item_id, item_type, product_id, ingredient_id,
			 device_type, device_name, device_brand, device_model, reference_device_id, unit_id,
			 quantity_ordered, unit_price, discount_amount, tax_rate, tax_amount, subtotal_amount, buyer_company_id)
			VALUES ($1, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			RETURNING id::text`,
			id, stringPtrValue(item.PurchaseRequestItemID), item.ItemType, item.ProductID, item.IngredientID,
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID,
			item.UnitID, item.QuantityOrdered, item.UnitPrice, item.DiscountAmount, item.TaxRate,
			item.TaxAmount, item.SubtotalAmount, item.BuyerCompanyID).Scan(&itemID); err != nil {
			return "", fmt.Errorf("simpan item pesanan: %w", err)
		}
		itemIDs = append(itemIDs, itemID)
	}
	if err := r.ReplacePurchaseOrderAppliedDiscounts(ctx, exec, id, itemIDs, input.AppliedDiscounts); err != nil {
		return "", err
	}
	if err := r.UpdatePurchaseOrderDiscountMeta(ctx, exec, id, input, input.OrderDiscountAmount, input.OrderDiscountPercentage); err != nil {
		return "", err
	}
	return id, nil
}

func (r *Repository) UpdatePurchaseOrder(ctx context.Context, exec DBTX, id string, input domain.PurchaseOrderInput,
	subtotal, discount, tax, total decimal.Decimal) error {
	primaryPR := ""
	if len(input.PurchaseRequestIDs) > 0 {
		primaryPR = input.PurchaseRequestIDs[0]
	}
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_orders
		SET vendor_id = $2, buyer_company_id = $3, destination_outlet_id = $4,
			purchase_request_id = NULLIF($5, '')::uuid, currency_code = $6, exchange_rate = $7,
			subtotal_amount = $8, discount_amount = $9, tax_amount = $10, total_amount = $11,
			expected_delivery_date = NULLIF($12, '')::date, payment_terms = $13, notes = $14, updated_at = NOW()
		WHERE id = $1 AND status = 'DRAFT'`,
		id, input.VendorID, input.BuyerCompanyID, input.DestinationOutletID, primaryPR,
		strings.ToUpper(strings.TrimSpace(input.CurrencyCode)), input.ExchangeRate, subtotal, discount, tax, total,
		stringPtrValue(input.ExpectedDeliveryDate), input.PaymentTerms, input.Notes)
	if err != nil {
		return fmt.Errorf("ubah pesanan pembelian: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	if _, err := exec.Exec(ctx, `DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id = $1`, id); err != nil {
		return fmt.Errorf("hapus item pesanan: %w", err)
	}
	itemIDs := make([]string, 0, len(input.Items))
	for _, item := range input.Items {
		var itemID string
		if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_order_items
			(purchase_order_id, purchase_request_item_id, item_type, product_id, ingredient_id,
			 device_type, device_name, device_brand, device_model, reference_device_id, unit_id,
			 quantity_ordered, unit_price, discount_amount, tax_rate, tax_amount, subtotal_amount, buyer_company_id)
			VALUES ($1, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			RETURNING id::text`,
			id, stringPtrValue(item.PurchaseRequestItemID), item.ItemType, item.ProductID, item.IngredientID,
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID,
			item.UnitID, item.QuantityOrdered, item.UnitPrice, item.DiscountAmount, item.TaxRate,
			item.TaxAmount, item.SubtotalAmount, item.BuyerCompanyID).Scan(&itemID); err != nil {
			return fmt.Errorf("simpan item pesanan: %w", err)
		}
		itemIDs = append(itemIDs, itemID)
	}
	if err := r.ReplacePurchaseOrderAppliedDiscounts(ctx, exec, id, itemIDs, input.AppliedDiscounts); err != nil {
		return err
	}
	if err := r.UpdatePurchaseOrderDiscountMeta(ctx, exec, id, input, input.OrderDiscountAmount, input.OrderDiscountPercentage); err != nil {
		return err
	}
	return nil
}

func (r *Repository) UpdatePurchaseOrderStatus(ctx context.Context, exec DBTX, id string, fromStatuses []string, toStatus string) error {
	placeholders := make([]string, len(fromStatuses))
	args := []any{id, toStatus}
	for i, status := range fromStatuses {
		placeholders[i] = argument(i + 3)
		args = append(args, status)
	}
	tag, err := exec.Exec(ctx, fmt.Sprintf(`UPDATE purchasing.purchase_orders SET status = $2, updated_at = NOW()
		WHERE id = $1 AND status IN (%s)`, strings.Join(placeholders, ", ")), args...)
	if err != nil {
		return fmt.Errorf("ubah status pesanan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) ApprovePurchaseOrder(ctx context.Context, exec DBTX, id, actorID string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_orders
		SET status = 'APPROVED', approved_by_user_id = $2::uuid, approved_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'SUBMITTED'`, id, actorID)
	if err != nil {
		return fmt.Errorf("setujui pesanan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// PurchaseOrderItemsForApproval returns lines with their PR reference so the
// service can raise quantity_ordered inside the same transaction.
type PurchaseOrderItemApproval struct {
	ID                    string
	PurchaseRequestItemID *string
	QuantityOrdered       decimal.Decimal
}

func (r *Repository) PurchaseOrderItemsForApproval(ctx context.Context, exec DBTX, orderID string) ([]PurchaseOrderItemApproval, error) {
	rows, err := exec.Query(ctx, `SELECT id::text, purchase_request_item_id::text, quantity_ordered::text
		FROM purchasing.purchase_order_items WHERE purchase_order_id = $1 ORDER BY created_at`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PurchaseOrderItemApproval, 0)
	for rows.Next() {
		var item PurchaseOrderItemApproval
		var qty string
		if err := rows.Scan(&item.ID, &item.PurchaseRequestItemID, &qty); err != nil {
			return nil, err
		}
		item.QuantityOrdered = dec(qty)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) PurchaseRequestIDsForOrder(ctx context.Context, exec DBTX, orderID string) ([]string, error) {
	rows, err := exec.Query(ctx, `SELECT DISTINCT pri.purchase_request_id::text
		FROM purchasing.purchase_order_items poi
		JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
		WHERE poi.purchase_order_id = $1`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) UpdatePurchaseOrderReceiptStatus(ctx context.Context, exec DBTX, orderID string) error {
	if _, err := exec.Exec(ctx, `UPDATE purchasing.purchase_orders po
		SET status = CASE
			WHEN NOT EXISTS (
				SELECT 1 FROM purchasing.purchase_order_items poi
				WHERE poi.purchase_order_id = po.id AND (
					poi.quantity_ordered
					- COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)
					- LEAST(COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0),
					          COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0))
				) > 0
			) THEN 'RECEIVED'
			ELSE 'PARTIALLY_RECEIVED' END,
			updated_at = NOW()
		WHERE po.id = $1 AND po.status IN ('APPROVED', 'PARTIALLY_RECEIVED')`, orderID); err != nil {
		return fmt.Errorf("perbarui status penerimaan PO: %w", err)
	}
	return nil
}

// AddReceivedQuantity raises quantity_received for one PO line with an
// over-receipt guard.
func (r *Repository) AddReceivedQuantity(ctx context.Context, exec DBTX, orderItemID string, quantity decimal.Decimal) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_order_items
		SET quantity_received = quantity_received + $2, updated_at = NOW()
		WHERE id = $1 AND quantity_received + $2 <= quantity_ordered`, orderItemID, quantity)
	if err != nil {
		return fmt.Errorf("perbarui kuantitas diterima: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kuantitas diterima melebihi sisa pesanan", ErrInvalidState)
	}
	return nil
}

// LockPurchaseOrderStatus locks the PO header for a state transition.
func (r *Repository) LockPurchaseOrderStatus(ctx context.Context, exec DBTX, id string) (string, error) {
	var status string
	err := exec.QueryRow(ctx, `SELECT status FROM purchasing.purchase_orders WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("kunci pesanan pembelian: %w", err)
	}
	return status, nil
}

func (r *Repository) PurchaseOrderOptions(ctx context.Context, outletScope *int, search string, limit int) ([]domain.PurchaseOrderRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	conditions := []string{"po.status IN ('APPROVED', 'PARTIALLY_RECEIVED')"}
	args := []any{}
	idx := 1
	if outletScope != nil {
		conditions = append(conditions, fmt.Sprintf("po.destination_outlet_id = $%d", idx))
		args = append(args, *outletScope)
		idx++
	}
	if trimmed := strings.TrimSpace(search); trimmed != "" {
		escaped := queryutil.EscapeLikePattern(trimmed)
		pattern := "%" + escaped + "%"
		conditions = append(conditions, fmt.Sprintf(`(
			po.purchase_order_number ILIKE $%d ESCAPE '\'
			OR v.name ILIKE $%d ESCAPE '\'
			OR o.name ILIKE $%d ESCAPE '\'
			OR EXISTS (
				SELECT 1 FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
				JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
				WHERE poi.purchase_order_id = po.id AND pr.purchase_request_number ILIKE $%d ESCAPE '\'
			)
		)`, idx, idx, idx, idx))
		args = append(args, pattern)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	args = append(args, limit)
	limitPlaceholder := fmt.Sprintf("$%d", idx)

	rows, err := r.db.Query(ctx, `SELECT po.id::text, po.purchase_order_number, po.vendor_id, v.name, po.buyer_company_id, c.name,
		po.destination_outlet_id, o.name, po.purchase_request_id::text, ARRAY[]::varchar[],
		po.currency_code, po.exchange_rate::text, po.subtotal_amount::text, po.discount_amount::text,
		po.tax_amount::text, po.total_amount::text, po.status, po.shipment_id::text,
		EXISTS (SELECT 1 FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED'),
		(SELECT gr.id::text FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		(SELECT gr.goods_receipt_number FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = po.id AND gr.status <> 'CANCELLED' ORDER BY gr.created_at DESC LIMIT 1),
		COALESCE(po.expected_delivery_date::text, ''),
		po.payment_terms, po.notes, po.created_by_user_id::text, cu.full_name,
		po.approved_by_user_id::text, au.full_name, po.approved_at,
		(SELECT MIN(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')),
		(SELECT COALESCE(al.actor_name, su.full_name) FROM purchasing.purchasing_audit_logs al
			LEFT JOIN iam.users su ON su.id = al.actor_user_id
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('SUBMITTED', 'SUBMIT')
			ORDER BY al.created_at ASC LIMIT 1),
		(SELECT MAX(al.created_at) FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action = 'CANCELLED'),
		(SELECT al.reason FROM purchasing.purchasing_audit_logs al
			WHERE al.entity_type = 'PURCHASE_ORDER' AND al.entity_id = po.id AND al.action IN ('REJECTED', 'CANCELLED')
			ORDER BY al.created_at DESC LIMIT 1),
		COALESCE((
			SELECT ARRAY_AGG(DISTINCT irs.number) FROM (
				SELECT ir.item_request_number AS number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
				JOIN inventory.item_request_purchase_request_links l ON l.purchase_request_id = pri.purchase_request_id
				JOIN inventory.item_requests ir ON ir.id = l.item_request_id
				WHERE poi.purchase_order_id = po.id
				UNION
				SELECT ir2.item_request_number
				FROM purchasing.purchase_order_items poi
				JOIN purchasing.purchase_request_items pri2 ON pri2.id = poi.purchase_request_item_id
				JOIN purchasing.purchase_requests pr2 ON pr2.id = pri2.purchase_request_id
				JOIN inventory.item_requests ir2 ON ir2.id = pr2.item_request_id
				WHERE poi.purchase_order_id = po.id
			) irs
		), ARRAY[]::varchar[]),
		po.order_discount_amount::text, po.order_discount_percentage::text, po.early_payment_discount_percentage::text,
		(SELECT COUNT(*)::int FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(poi.quantity_ordered), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		(SELECT COALESCE(SUM(GREATEST(poi.quantity_ordered - COALESCE((SELECT SUM(gri.quantity_accepted) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0) - LEAST(COALESCE((SELECT SUM(gri.rejected_resolved_quantity) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0), COALESCE((SELECT SUM(gri.quantity_rejected) FROM purchasing.goods_receipt_items gri JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id WHERE gri.purchase_order_item_id = poi.id AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0)), 0)), 0)::text FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		po.created_at, po.updated_at
		`+purchaseOrderBase+` `+where+` ORDER BY po.created_at DESC LIMIT `+limitPlaceholder, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar PO siap terima: %w", err)
	}
	defer rows.Close()
	out := make([]domain.PurchaseOrderRow, 0)
	for rows.Next() {
		row, err := scanPurchaseOrderHeader(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	for i := range out {
		items, err := r.purchaseOrderItems(ctx, r.db, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
		out[i].StatusLabel = purchaseOrderStatusLabel(out[i].Status)
		if err := r.hydrateOrderDeliveryInfo(ctx, r.db, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}
