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

const vendorBillOutletExpr = `COALESCE(po.destination_outlet_id,
	(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
	 FROM purchasing.vendor_bill_shipments vbs
	 JOIN delivery.shipments s ON s.id = vbs.shipment_id
	 WHERE vbs.vendor_bill_id = vb.id AND vbs.is_active = TRUE
	 ORDER BY vbs.created_at LIMIT 1),
	(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
	 FROM purchasing.vendor_bill_shipments vbs
	 JOIN delivery.shipments s ON s.id = vbs.shipment_id
	 WHERE vbs.vendor_bill_id = vb.id
	 ORDER BY vbs.created_at DESC LIMIT 1), 1)`

const vendorBillMatchExpr = `CASE WHEN vb.bill_type = 'FREIGHT' THEN 'FREIGHT' ELSE COALESCE(twm.match_status, 'PENDING') END`

const vendorBillRemainingExpr = `CASE WHEN vb.payment_status = 'CANCELLED' THEN 0::numeric
	ELSE GREATEST(vb.total_amount - vb.credited_amount - vb.paid_amount, 0) END`

var vendorBillSortColumns = map[string]string{
	"vendor_bill_number": "vb.vendor_bill_number",
	"bill_date":          "vb.bill_date",
	"due_date":           "vb.due_date",
	"vendor_name":        "v.name",
	"total_amount":       "vb.total_amount",
	"payment_status":     "vb.payment_status",
	"paid_amount":        "vb.paid_amount",
	"remaining_amount":   vendorBillRemainingExpr,
	"match_status":       vendorBillMatchExpr,
}

const vendorBillBase = `
FROM purchasing.vendor_bills vb
LEFT JOIN purchasing.purchase_orders po ON po.id = vb.purchase_order_id
LEFT JOIN purchasing.three_way_matches twm ON twm.vendor_bill_id = vb.id
JOIN master.vendors v ON v.id = vb.vendor_id
JOIN master.companies c ON c.id = vb.buyer_company_id
LEFT JOIN master.outlets o ON o.id = ` + vendorBillOutletExpr + `
LEFT JOIN purchasing.goods_receipts gr ON gr.id = twm.goods_receipt_id
LEFT JOIN iam.users cu ON cu.id = vb.created_by_user_id
LEFT JOIN iam.users vu ON vu.id = twm.verified_by_user_id`

const vendorBillHeaderColumns = `SELECT vb.id::text, vb.vendor_bill_number, vb.vendor_invoice_number,
	COALESCE(vb.bill_type, 'GOODS'),
	COALESCE(vb.purchase_order_id::text, ''), COALESCE(po.purchase_order_number, ''),
	vb.vendor_id, v.name, vb.buyer_company_id, c.name,
	` + vendorBillOutletExpr + `, COALESCE(o.name, ''),
	twm.goods_receipt_id::text, gr.goods_receipt_number,
	vb.bill_date::text, vb.due_date::text,
	vb.subtotal_amount::text, vb.tax_amount::text, vb.shipping_fee_amount::text,
	vb.total_amount::text, vb.credited_amount::text, vb.paid_amount::text,
	` + vendorBillRemainingExpr + `::text, vb.payment_status,
	` + vendorBillMatchExpr + `,
	COALESCE(twm.is_quantity_matched, false), COALESCE(twm.is_price_matched, false), COALESCE(twm.is_tax_matched, false),
	COALESCE(twm.price_variance_amount, 0)::text, COALESCE(twm.quantity_variance, 0)::text,
	(SELECT COALESCE(SUM(poi.quantity_ordered), 0)::text
		FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = vb.purchase_order_id),
	(SELECT COALESCE(SUM(gri.quantity_accepted), 0)::text
		FROM purchasing.goods_receipt_items gri
		JOIN purchasing.goods_receipts gre ON gre.id = gri.goods_receipt_id
		WHERE gre.purchase_order_id = vb.purchase_order_id
		  AND gre.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')),
	twm.discrepancy_notes, twm.verified_by_user_id::text, vu.full_name, twm.verified_at,
	vb.created_by_user_id::text, cu.full_name, vb.created_at, vb.updated_at
	` + vendorBillBase

func vendorBillConditions(f domain.VendorBillFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("("+vendorBillOutletExpr+") = %s", *f.OutletID)
	} else if outletScope != nil {
		add("("+vendorBillOutletExpr+") = %s", *outletScope)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.BillType)); v != "" {
		add("vb.bill_type = %s", v)
	}
	if f.VendorID != nil {
		add("vb.vendor_id = %s", *f.VendorID)
	}
	if f.BuyerCompanyID != nil {
		add("vb.buyer_company_id = %s", *f.BuyerCompanyID)
	}
	if v := strings.TrimSpace(f.PaymentStatus); v != "" {
		add("vb.payment_status = %s", v)
	}
	if v := strings.TrimSpace(f.MatchStatus); v != "" {
		add("("+vendorBillMatchExpr+") = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("vb.bill_date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("vb.bill_date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(vb.vendor_bill_number ILIKE %s OR vb.vendor_invoice_number ILIKE %s
			  OR COALESCE(po.purchase_order_number, '') ILIKE %s OR v.name ILIKE %s
			  OR EXISTS (
				SELECT 1 FROM purchasing.vendor_bill_shipments vbs2
				JOIN delivery.shipments s2 ON s2.id = vbs2.shipment_id
				WHERE vbs2.vendor_bill_id = vb.id AND s2.shipment_number ILIKE %s))`,
			argument(idx), argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) ListVendorBills(ctx context.Context, f domain.VendorBillFilter, outletScope *int) ([]domain.VendorBillRow,
	int64, *domain.VendorBillSummary, error) {
	where, args := vendorBillConditions(f, outletScope)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+vendorBillBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung faktur pemasok: %w", err)
	}
	summary := &domain.VendorBillSummary{}
	var payable, paidThisMonth string
	summarySQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE vb.payment_status IN ('UNPAID', 'PARTIALLY_PAID')),
		COUNT(*) FILTER (WHERE (` + vendorBillMatchExpr + `) IN ('DISCREPANCY', 'PENDING')),
		COUNT(*) FILTER (WHERE vb.payment_status IN ('UNPAID', 'PARTIALLY_PAID')
			AND vb.due_date <= CURRENT_DATE + 7),
		COALESCE(SUM((` + vendorBillRemainingExpr + `))
			FILTER (WHERE vb.payment_status IN ('UNPAID', 'PARTIALLY_PAID')), 0)::text,
		COALESCE(SUM((
			SELECT COALESCE(SUM(vbp.amount), 0)
			FROM purchasing.vendor_bill_payments vbp
			WHERE vbp.vendor_bill_id = vb.id
			  AND vbp.status = 'POSTED'
			  AND vbp.payment_date >= date_trunc('month', CURRENT_DATE)::date
			  AND vbp.payment_date < (date_trunc('month', CURRENT_DATE) + INTERVAL '1 month')::date
		)), 0)::text
		` + vendorBillBase + " " + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&summary.TotalBills, &summary.UnpaidBillCount,
		&summary.DiscrepancyOrPendingCount, &summary.OverdueOrDueSoonCount, &payable, &paidThisMonth); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan faktur pemasok: %w", err)
	}
	summary.TotalPayableAmount = dec(payable)
	summary.TotalPaidThisMonthAmount = dec(paidThisMonth)

	query := vendorBillHeaderColumns + " " + where + " ORDER BY " +
		sortedClause(f.SortBy, f.SortDir, vendorBillSortColumns, "vb.bill_date DESC, vb.created_at DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar faktur pemasok: %w", err)
	}
	defer rows.Close()
	out := make([]domain.VendorBillRow, 0)
	for rows.Next() {
		row, err := scanVendorBillHeader(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, *row)
	}
	return out, total, summary, rows.Err()
}

func scanVendorBillHeader(row rowScanner) (*domain.VendorBillRow, error) {
	var out domain.VendorBillRow
	var subtotal, tax, shipping, total, credited, paid, remaining, priceVariance, quantityVariance, qtyOrdered, qtyAccepted string
	if err := row.Scan(&out.ID, &out.VendorBillNumber, &out.VendorInvoiceNumber, &out.BillType,
		&out.PurchaseOrderID, &out.PurchaseOrderNumber, &out.VendorID, &out.VendorName,
		&out.BuyerCompanyID, &out.CompanyName, &out.DestinationOutletID, &out.OutletName,
		&out.GoodsReceiptID, &out.GoodsReceiptNumber, &out.BillDate, &out.DueDate,
		&subtotal, &tax, &shipping, &total, &credited, &paid, &remaining, &out.PaymentStatus, &out.MatchStatus,
		&out.IsQuantityMatched, &out.IsPriceMatched, &out.IsTaxMatched,
		&priceVariance, &quantityVariance, &qtyOrdered, &qtyAccepted,
		&out.DiscrepancyNotes, &out.VerifiedByUserID, &out.VerifiedByName, &out.VerifiedAt,
		&out.CreatedByUserID, &out.CreatedByName, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	out.SubtotalAmount = dec(subtotal)
	out.GrossAmount = out.SubtotalAmount
	out.TaxAmount = dec(tax)
	out.ShippingFeeAmount = dec(shipping)
	out.TotalAmount = dec(total)
	out.CreditedAmount = dec(credited)
	out.PaidAmount = dec(paid)
	out.RemainingAmount = dec(remaining)
	out.PriceVarianceAmount = dec(priceVariance)
	out.QuantityVariance = dec(quantityVariance)
	out.QuantityOrdered = dec(qtyOrdered)
	out.QuantityAccepted = dec(qtyAccepted)
	return &out, nil
}

func (r *Repository) GetVendorBill(ctx context.Context, exec DBTX, id string) (*domain.VendorBillRow, error) {
	return r.getVendorBillTx(ctx, exec, id)
}

func (r *Repository) LockVendorBill(ctx context.Context, exec DBTX, id string) (*domain.VendorBillRow, error) {
	if _, err := exec.Exec(ctx, `SELECT 1 FROM purchasing.vendor_bills WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("kunci faktur pemasok: %w", err)
	}
	return r.getVendorBillTx(ctx, exec, id)
}

func (r *Repository) getVendorBillTx(ctx context.Context, exec DBTX, id string) (*domain.VendorBillRow, error) {
	row, err := scanVendorBillHeader(exec.QueryRow(ctx, vendorBillHeaderColumns+` WHERE vb.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil faktur pemasok: %w", err)
	}
	if row.BillType != "FREIGHT" {
		row.Items, err = r.vendorBillItems(ctx, exec, id, row.SubtotalAmount)
		if err != nil {
			return nil, err
		}
		gross := decimal.Zero
		for _, item := range row.Items {
			gross = gross.Add(item.LineSubtotal.Add(item.DiscountAmount))
		}
		row.GrossAmount = gross.Round(4)
		row.DiscountAmount = row.GrossAmount.Sub(row.SubtotalAmount).Round(4)
		if row.DiscountAmount.LessThan(decimal.Zero) {
			row.DiscountAmount = decimal.Zero
		}
	} else {
		row.GrossAmount = row.SubtotalAmount
		row.DiscountAmount = decimal.Zero
	}
	row.Shipments, err = r.vendorBillShipments(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	return row, nil
}

// vendorBillItems builds the side-by-side PO vs GRN vs Bill comparison. Since
// the vendor bill stores only header amounts, its subtotal is allocated to
// lines proportionally to the ordered line value (last line absorbs rounding).
func (r *Repository) vendorBillItems(ctx context.Context, exec DBTX, billID string, billSubtotal decimal.Decimal) ([]domain.VendorBillItemComparison, error) {
	rows, err := exec.Query(ctx, `SELECT poi.item_type, poi.product_id, poi.ingredient_id,
		COALESCE(p.sku, i.code, CASE WHEN poi.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, poi.device_name),
		poi.unit_id, u.code, u.name,
		poi.quantity_ordered::text, poi.unit_price::text, poi.discount_amount::text, poi.tax_rate::text,
		COALESCE((SELECT SUM(gri.quantity_accepted)
			FROM purchasing.goods_receipt_items gri
			JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
			WHERE gri.purchase_order_item_id = poi.id
			  AND gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')), 0)::text
		FROM purchasing.purchase_order_items poi
		JOIN master.units u ON u.id = poi.unit_id
		LEFT JOIN master.products p ON p.id = poi.product_id
		LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
		WHERE poi.purchase_order_id = (
			SELECT purchase_order_id FROM purchasing.vendor_bills WHERE id = $1
		)
		ORDER BY COALESCE(p.name, i.name, poi.device_name)`, billID)
	if err != nil {
		return nil, fmt.Errorf("ambil perbandingan item faktur: %w", err)
	}
	defer rows.Close()

	type line struct {
		item       domain.VendorBillItemComparison
		netOrdered decimal.Decimal
	}
	lines := make([]line, 0)
	totalNet := decimal.Zero
	for rows.Next() {
		var l line
		var qty, price, discount, taxRate, accepted string
		if err := rows.Scan(&l.item.ItemType, &l.item.ProductID, &l.item.IngredientID,
			&l.item.ItemCode, &l.item.ItemName, &l.item.UnitID, &l.item.UnitCode, &l.item.UnitName,
			&qty, &price, &discount, &taxRate, &accepted); err != nil {
			return nil, err
		}
		l.item.QuantityOrdered = dec(qty)
		l.item.UnitPrice = dec(price)
		l.item.GrossUnitPrice = l.item.UnitPrice
		l.item.DiscountAmount = dec(discount)
		l.item.TaxRate = dec(taxRate)
		l.item.QuantityAccepted = dec(accepted)
		l.netOrdered = l.item.QuantityOrdered.Mul(l.item.UnitPrice).Sub(dec(discount)).Round(4)
		if l.item.QuantityOrdered.GreaterThan(decimal.Zero) {
			l.item.NetUnitPrice = l.netOrdered.Div(l.item.QuantityOrdered).Round(4)
		}
		l.item.PurchaseOrderValue = l.netOrdered
		l.item.QuantityBilled = l.item.QuantityOrdered
		totalNet = totalNet.Add(l.netOrdered)
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	totalReceived := decimal.Zero
	for i := range lines {
		ratio := decimal.Zero
		if lines[i].item.QuantityOrdered.GreaterThan(decimal.Zero) {
			ratio = lines[i].item.QuantityAccepted.Div(lines[i].item.QuantityOrdered)
		}
		lines[i].item.ReceivedValue = lines[i].netOrdered.Mul(ratio).Round(4)
		lines[i].item.ExpectedTax = lines[i].item.ReceivedValue.Mul(lines[i].item.TaxRate).Div(decimal.NewFromInt(100)).Round(4)
		totalReceived = totalReceived.Add(lines[i].item.ReceivedValue)
	}

	// Allocate the header subtotal proportionally to the value actually received
	// so per-line variances sum back to the header price variance. When nothing
	// has been received yet, fall back to the ordered line value.
	billedSoFar := decimal.Zero
	out := make([]domain.VendorBillItemComparison, 0, len(lines))
	for i := range lines {
		l := lines[i]
		if i == len(lines)-1 {
			l.item.BilledValue = billSubtotal.Sub(billedSoFar).Round(4)
		} else if totalReceived.GreaterThan(decimal.Zero) {
			l.item.BilledValue = billSubtotal.Mul(l.item.ReceivedValue).Div(totalReceived).Round(4)
			billedSoFar = billedSoFar.Add(l.item.BilledValue)
		} else if totalNet.GreaterThan(decimal.Zero) {
			l.item.BilledValue = billSubtotal.Mul(l.netOrdered).Div(totalNet).Round(4)
			billedSoFar = billedSoFar.Add(l.item.BilledValue)
		}
		l.item.ValueVariance = l.item.BilledValue.Sub(l.item.ReceivedValue).Round(4)
		// The bill stores header amounts only, so the billed quantity mirrors
		// the accepted quantity once goods exist; before any receipt the full
		// ordered quantity is what the vendor is claiming.
		if totalReceived.GreaterThan(decimal.Zero) {
			l.item.QuantityBilled = l.item.QuantityAccepted
		}
		if l.item.QuantityBilled.GreaterThan(decimal.Zero) {
			l.item.NetUnitPrice = l.item.BilledValue.Div(l.item.QuantityBilled).Round(4)
		}
		l.item.LineSubtotal = l.item.BilledValue
		l.item.DiscountAmount = l.item.QuantityBilled.Mul(l.item.GrossUnitPrice).Sub(l.item.BilledValue).Round(4)
		if l.item.DiscountAmount.LessThan(decimal.Zero) {
			l.item.DiscountAmount = decimal.Zero
		}
		grossLine := l.item.QuantityBilled.Mul(l.item.GrossUnitPrice)
		if grossLine.GreaterThan(decimal.Zero) {
			l.item.DiscountPercent = l.item.DiscountAmount.Mul(decimal.NewFromInt(100)).Div(grossLine).Round(2)
		}
		l.item.TaxAmount = l.item.LineSubtotal.Mul(l.item.TaxRate).Div(decimal.NewFromInt(100)).Round(4)
		l.item.LineTotal = l.item.LineSubtotal.Add(l.item.TaxAmount).Round(4)
		out = append(out, l.item)
	}
	return out, nil
}

func (r *Repository) CreateVendorBill(ctx context.Context, exec DBTX, input domain.VendorBillInput, number, actorID string,
	total decimal.Decimal) (string, error) {
	billType := strings.ToUpper(strings.TrimSpace(input.BillType))
	if billType == "" {
		billType = "GOODS"
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.vendor_bills
		(vendor_bill_number, vendor_invoice_number, bill_type, purchase_order_id, vendor_id, buyer_company_id,
		 bill_date, due_date, subtotal_amount, tax_amount, shipping_fee_amount, total_amount, created_by_user_id)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7::date, $8::date, $9, $10, $11, $12, $13::uuid)
		RETURNING id::text`,
		number, input.VendorInvoiceNumber, billType, input.PurchaseOrderID, input.VendorID, input.BuyerCompanyID,
		input.BillDate, input.DueDate, input.SubtotalAmount, input.TaxAmount, input.ShippingFeeAmount,
		total, actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan faktur pemasok: %w", err)
	}
	return id, nil
}

func (r *Repository) VendorInvoiceExists(ctx context.Context, exec DBTX, vendorID int, invoiceNumber string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM purchasing.vendor_bills
		WHERE vendor_id = $1 AND LOWER(vendor_invoice_number) = LOWER($2)
	)`, vendorID, strings.TrimSpace(invoiceNumber)).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa nomor faktur pemasok: %w", err)
	}
	return exists, nil
}

func (r *Repository) UpsertThreeWayMatch(ctx context.Context, exec DBTX, billID, orderID string, ev domain.ThreeWayMatchEvaluation) error {
	_, err := exec.Exec(ctx, `INSERT INTO purchasing.three_way_matches
		(vendor_bill_id, purchase_order_id, goods_receipt_id,
		 is_quantity_matched, is_price_matched, is_tax_matched, match_status,
		 price_variance_amount, quantity_variance)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (vendor_bill_id) DO UPDATE SET
			purchase_order_id = EXCLUDED.purchase_order_id,
			goods_receipt_id = EXCLUDED.goods_receipt_id,
			is_quantity_matched = EXCLUDED.is_quantity_matched,
			is_price_matched = EXCLUDED.is_price_matched,
			is_tax_matched = EXCLUDED.is_tax_matched,
			match_status = EXCLUDED.match_status,
			price_variance_amount = EXCLUDED.price_variance_amount,
			quantity_variance = EXCLUDED.quantity_variance`,
		billID, orderID, ev.GoodsReceiptID, ev.IsQuantityMatched, ev.IsPriceMatched, ev.IsTaxMatched,
		ev.MatchStatus, ev.PriceVarianceAmount, ev.QuantityVariance)
	if err != nil {
		return fmt.Errorf("simpan hasil three-way matching: %w", err)
	}
	return nil
}

func (r *Repository) ForceApproveMatch(ctx context.Context, exec DBTX, billID, notes, actorID string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.three_way_matches
		SET match_status = 'FORCE_APPROVED', discrepancy_notes = $2,
			verified_by_user_id = $3::uuid, verified_at = NOW()
		WHERE vendor_bill_id = $1::uuid AND match_status = 'DISCREPANCY'`, billID, notes, actorID)
	if err != nil {
		return fmt.Errorf("setujui paksa faktur: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// LoadPurchaseOrderMatchContext reads the PO lines and the eligible accepted
// receipt quantity used by the Three-Way Matching engine.
func (r *Repository) LoadPurchaseOrderMatchContext(ctx context.Context, exec DBTX, orderID string) (*domain.PurchaseOrderMatchContext, error) {
	out := &domain.PurchaseOrderMatchContext{OrderID: orderID, Lines: []domain.PurchaseOrderMatchLine{}}
	err := exec.QueryRow(ctx, `SELECT po.id::text, po.purchase_order_number, po.vendor_id, v.name,
		po.buyer_company_id, po.destination_outlet_id
		FROM purchasing.purchase_orders po
		JOIN master.vendors v ON v.id = po.vendor_id
		WHERE po.id = $1`, orderID).Scan(&out.OrderID, &out.OrderNumber, &out.VendorID, &out.VendorName,
		&out.BuyerCompanyID, &out.DestinationOutletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil konteks pesanan pembelian: %w", err)
	}

	var receiptID *string
	if err := exec.QueryRow(ctx, `SELECT gr.id::text
		FROM purchasing.goods_receipts gr
		WHERE gr.purchase_order_id = $1
		  AND gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')
		ORDER BY gr.received_at DESC LIMIT 1`, orderID).Scan(&receiptID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("ambil penerimaan terakhir: %w", err)
	}
	out.LatestReceiptID = receiptID

	rows, err := exec.Query(ctx, `SELECT poi.id::text, poi.item_type, poi.product_id, poi.ingredient_id,
		poi.device_type, poi.device_name, poi.device_brand, poi.device_model, poi.reference_device_id,
		COALESCE(p.sku, i.code, CASE WHEN poi.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, poi.device_name),
		poi.unit_id, u.code, u.name,
		poi.quantity_ordered::text, poi.unit_price::text, poi.discount_amount::text, poi.tax_rate::text,
		COALESCE((SELECT SUM(gri.quantity_accepted)
			FROM purchasing.goods_receipt_items gri
			JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
			WHERE gri.purchase_order_item_id = poi.id
			  AND gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')), 0)::text
		FROM purchasing.purchase_order_items poi
		JOIN master.units u ON u.id = poi.unit_id
		LEFT JOIN master.products p ON p.id = poi.product_id
		LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
		WHERE poi.purchase_order_id = $1
		ORDER BY COALESCE(p.name, i.name, poi.device_name)`, orderID)
	if err != nil {
		return nil, fmt.Errorf("ambil item pesanan untuk pencocokan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l domain.PurchaseOrderMatchLine
		var qty, price, discount, taxRate, accepted string
		if err := rows.Scan(&l.ID, &l.ItemType, &l.ProductID, &l.IngredientID,
			&l.DeviceType, &l.DeviceName, &l.DeviceBrand, &l.DeviceModel, &l.ReferenceDeviceID,
			&l.ItemCode, &l.ItemName, &l.UnitID, &l.UnitCode, &l.UnitName,
			&qty, &price, &discount, &taxRate, &accepted); err != nil {
			return nil, err
		}
		l.QuantityOrdered = dec(qty)
		l.UnitPrice = dec(price)
		l.DiscountAmount = dec(discount)
		l.TaxRate = dec(taxRate)
		l.QuantityAccepted = dec(accepted)
		out.Lines = append(out.Lines, l)
	}
	return out, rows.Err()
}

func (r *Repository) ListBillingOrders(ctx context.Context, outletScope *int, search string, limit int) ([]domain.BillingOrderOption, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	conditions := []string{"po.status IN ('APPROVED', 'PARTIALLY_RECEIVED', 'RECEIVED')"}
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
				SELECT 1 FROM purchasing.goods_receipts gr
				WHERE gr.purchase_order_id = po.id AND gr.goods_receipt_number ILIKE $%d ESCAPE '\'
			)
		)`, idx, idx, idx, idx))
		args = append(args, pattern)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")
	args = append(args, limit)
	limitPlaceholder := fmt.Sprintf("$%d", idx)

	rows, err := r.db.Query(ctx, `SELECT po.id::text, po.purchase_order_number, po.vendor_id, v.name,
		po.buyer_company_id, c.name, po.destination_outlet_id, o.name, po.status,
		(SELECT COUNT(*)::int FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
		po.subtotal_amount::text, po.tax_amount::text, po.total_amount::text,
		(SELECT COUNT(*)::int FROM purchasing.goods_receipts gr
			WHERE gr.purchase_order_id = po.id
			  AND gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')),
		po.payment_terms, po.normal_payment_term_days, po.discount_payment_term_days,
		po.early_payment_discount_percentage::text, po.created_at
		FROM purchasing.purchase_orders po
		JOIN master.vendors v ON v.id = po.vendor_id
		JOIN master.companies c ON c.id = po.buyer_company_id
		JOIN master.outlets o ON o.id = po.destination_outlet_id
		`+where+` ORDER BY po.created_at DESC LIMIT `+limitPlaceholder, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar pesanan siap ditagih: %w", err)
	}
	defer rows.Close()
	out := make([]domain.BillingOrderOption, 0)
	for rows.Next() {
		var row domain.BillingOrderOption
		var subtotal, tax, total, earlyPct string
		if err := rows.Scan(&row.PurchaseOrderID, &row.PurchaseOrderNumber, &row.VendorID, &row.VendorName,
			&row.BuyerCompanyID, &row.CompanyName, &row.DestinationOutletID, &row.OutletName, &row.Status,
			&row.ItemCount, &subtotal, &tax, &total, &row.GoodsReceiptCount,
			&row.PaymentTerms, &row.NormalPaymentTermDays, &row.DiscountPaymentTermDays,
			&earlyPct, &row.CreatedAt); err != nil {
			return nil, err
		}
		row.StatusLabel = purchaseOrderStatusLabel(row.Status)
		row.GRNCount = row.GoodsReceiptCount
		row.SubtotalAmount = dec(subtotal)
		row.TaxAmount = dec(tax)
		row.TotalAmount = dec(total)
		row.EarlyPaymentDiscountPercentage = dec(earlyPct)
		out = append(out, row)
	}
	return out, rows.Err()
}

// BillableReceivedValue aggregates the accepted value of a PO so the UI can
// prefill a new invoice from the physical goods already received.
func (r *Repository) BillableReceivedValue(ctx context.Context, exec DBTX, orderID string) (decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	ctxData, err := r.LoadPurchaseOrderMatchContext(ctx, exec, orderID)
	if err != nil {
		return decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, err
	}
	totalOrdered, totalAccepted, receivedValue, expectedTax := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	for _, line := range ctxData.Lines {
		totalOrdered = totalOrdered.Add(line.QuantityOrdered)
		totalAccepted = totalAccepted.Add(line.QuantityAccepted)
		netOrdered := line.QuantityOrdered.Mul(line.UnitPrice).Sub(line.DiscountAmount).Round(4)
		ratio := decimal.Zero
		if line.QuantityOrdered.GreaterThan(decimal.Zero) {
			ratio = line.QuantityAccepted.Div(line.QuantityOrdered)
		}
		lineReceived := netOrdered.Mul(ratio).Round(4)
		receivedValue = receivedValue.Add(lineReceived)
		expectedTax = expectedTax.Add(lineReceived.Mul(line.TaxRate).Div(decimal.NewFromInt(100)).Round(4))
	}
	return totalOrdered, totalAccepted, receivedValue.Round(4), expectedTax.Round(4), nil
}
