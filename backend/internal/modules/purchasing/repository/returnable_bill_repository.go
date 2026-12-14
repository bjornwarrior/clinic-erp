package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// SearchReturnableBills finds vendor bills that still have a creditable
// balance and match the search terms and optional vendor / GRN filters.
func (r *Repository) SearchReturnableBills(ctx context.Context, query string, vendorID *int,
	goodsReceiptID *string, limit int) ([]domain.ReturnableBillOption, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	conditions := []string{
		"vb.payment_status NOT IN ('PAID', 'CANCELLED')",
		"vb.total_amount > vb.credited_amount",
	}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + q + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(vb.vendor_bill_number ILIKE %s OR vb.vendor_invoice_number ILIKE %s
			  OR po.purchase_order_number ILIKE %s OR v.name ILIKE %s)`,
			argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	if vendorID != nil && *vendorID > 0 {
		add("vb.vendor_id = %s", *vendorID)
	}
	if goodsReceiptID != nil && strings.TrimSpace(*goodsReceiptID) != "" {
		add(`EXISTS (SELECT 1 FROM purchasing.three_way_matches twm2
			WHERE twm2.vendor_bill_id = vb.id AND twm2.goods_receipt_id = %s::uuid)`, strings.TrimSpace(*goodsReceiptID))
	}
	args = append(args, limit)
	querySQL := fmt.Sprintf(`SELECT vb.id::text, vb.vendor_bill_number, vb.vendor_invoice_number, v.name,
		po.purchase_order_number, vb.bill_date::text, vb.due_date::text,
		vb.total_amount::text, vb.credited_amount::text,
		COALESCE(twm.match_status, 'PENDING'), twm.goods_receipt_id::text, gr.goods_receipt_number
		FROM purchasing.vendor_bills vb
		JOIN purchasing.purchase_orders po ON po.id = vb.purchase_order_id
		JOIN master.vendors v ON v.id = vb.vendor_id
		LEFT JOIN purchasing.three_way_matches twm ON twm.vendor_bill_id = vb.id
		LEFT JOIN purchasing.goods_receipts gr ON gr.id = twm.goods_receipt_id
		WHERE %s
		ORDER BY vb.bill_date DESC, vb.created_at DESC
		LIMIT $%d`, strings.Join(conditions, " AND "), idx)
	rows, err := r.db.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, fmt.Errorf("cari faktur pemasok untuk retur: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ReturnableBillOption, 0)
	for rows.Next() {
		var it domain.ReturnableBillOption
		var totalRaw, creditedRaw string
		if err := rows.Scan(&it.BillID, &it.VendorBillNumber, &it.VendorInvoiceNumber, &it.VendorName,
			&it.PurchaseOrderNumber, &it.BillDate, &it.DueDate,
			&totalRaw, &creditedRaw, &it.MatchStatus, &it.GoodsReceiptID, &it.GoodsReceiptNumber); err != nil {
			return nil, err
		}
		it.TotalAmount = dec(totalRaw)
		it.CreditedAmount = dec(creditedRaw)
		remaining := it.TotalAmount.Sub(it.CreditedAmount)
		if remaining.LessThan(dec("0")) {
			remaining = dec("0")
		}
		it.RemainingCreditableAmount = remaining
		out = append(out, it)
	}
	return out, rows.Err()
}
