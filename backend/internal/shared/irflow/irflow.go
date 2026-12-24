// Package irflow centralises the derived calculations of Item Request (IR)
// fulfilment so the inventory triage screen, the purchasing GRN sync, and the
// status lifecycle all agree on the same numbers.
package irflow

import (
	"context"
	"fmt"

	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// TransferItemIDsSQL selects every stock-transfer item linked to one request
// line, either through a bulk-triage link or through a fulfilment record.
func TransferItemIDsSQL(alias string) string {
	return `SELECT f.stock_transfer_item_id
		FROM inventory.item_request_fulfillments f
		WHERE f.item_request_item_id = ` + alias + `.id AND f.stock_transfer_item_id IS NOT NULL
		UNION
		SELECT l.stock_transfer_item_id
		FROM inventory.item_request_transfer_links l
		WHERE l.item_request_item_id = ` + alias + `.id AND l.stock_transfer_item_id IS NOT NULL
		  AND l.status = 'ACTIVE'`
}

// TransferReceivedExpr sums the good quantity physically received for the
// transfers linked to one request line.
func TransferReceivedExpr(alias string) string {
	return `COALESCE((SELECT SUM(sti.quantity_received) FROM inventory.stock_transfer_items sti
		JOIN inventory.stock_transfers st ON st.id = sti.stock_transfer_id
		WHERE sti.id IN (` + TransferItemIDsSQL(alias) + `)
		  AND st.status NOT IN ('CANCELLED', 'REJECTED')), 0::numeric)`
}

// TransferDamagedExpr sums transit damage recorded on linked transfer items.
func TransferDamagedExpr(alias string) string {
	return `COALESCE((SELECT SUM(sti.quantity_damaged) FROM inventory.stock_transfer_items sti
		JOIN inventory.stock_transfers st ON st.id = sti.stock_transfer_id
		WHERE sti.id IN (` + TransferItemIDsSQL(alias) + `)
		  AND st.status NOT IN ('CANCELLED', 'REJECTED')), 0::numeric)`
}

// PurchaseItemIDsSQL resolves the purchase-request item ids that actively
// allocate this request line. Explicit links win; fulfilment rows are the
// fallback for legacy and manual fulfilment paths without link rows.
func PurchaseItemIDsSQL(alias string) string {
	return `SELECT l.purchase_request_item_id
		FROM inventory.item_request_purchase_request_links l
		JOIN purchasing.purchase_requests pr ON pr.id = l.purchase_request_id
		WHERE l.item_request_item_id = ` + alias + `.id
		  AND l.purchase_request_item_id IS NOT NULL
		  AND l.status = 'ACTIVE'
		  AND pr.status NOT IN ('CANCELLED', 'REJECTED')
		UNION
		SELECT f.purchase_request_item_id
		FROM inventory.item_request_fulfillments f
		JOIN purchasing.purchase_requests pr ON pr.id = f.purchase_request_id
		WHERE f.item_request_item_id = ` + alias + `.id
		  AND f.purchase_request_id IS NOT NULL
		  AND f.purchase_request_item_id IS NOT NULL
		  AND pr.status NOT IN ('CANCELLED', 'REJECTED')
		  AND NOT EXISTS (
			SELECT 1 FROM inventory.item_request_purchase_request_links l2
			WHERE l2.purchase_request_id = f.purchase_request_id
		  )`
}

func grnSumExpr(alias, column string) string {
	return `COALESCE((SELECT SUM(gri.` + column + `)
		FROM purchasing.purchase_request_items pri
		JOIN purchasing.purchase_order_items poi ON poi.purchase_request_item_id = pri.id
		JOIN purchasing.goods_receipt_items gri ON gri.purchase_order_item_id = poi.id
		JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
		WHERE pri.id IN (` + PurchaseItemIDsSQL(alias) + `)
		  AND gr.status NOT IN ('DRAFT', 'CANCELLED')), 0::numeric)`
}

// GrnAcceptedExpr sums accepted goods received on posted GRNs linked to this
// request line through its purchase request -> purchase order -> GRN chain.
func GrnAcceptedExpr(alias string) string {
	return grnSumExpr(alias, "quantity_accepted")
}

// GrnRejectedExpr sums QC-rejected goods received on posted GRNs linked to the
// line so the deficit replacement flow can count rejected units.
func GrnRejectedExpr(alias string) string {
	return grnSumExpr(alias, "quantity_rejected")
}

// DeliveredGoodExpr is the derived good quantity: transfer received plus
// posted-GRN accepted. Legacy GRNs that were posted before the sync existed are
// therefore still counted without mutating historical rows.
func DeliveredGoodExpr(alias string) string {
	return `(` + TransferReceivedExpr(alias) + ` + ` + GrnAcceptedExpr(alias) + `)`
}

// DamagedRejectedExpr is the derived damaged/rejected quantity: transit damage
// plus posted-GRN QC rejection.
func DamagedRejectedExpr(alias string) string {
	return `(` + TransferDamagedExpr(alias) + ` + ` + GrnRejectedExpr(alias) + `)`
}

// OutstandingExpr is the quantity still in flight (allocated but neither
// received good nor damaged/rejected).
func OutstandingExpr(alias string) string {
	return `GREATEST(0::numeric, ` + alias + `.quantity_transferred + ` + alias + `.quantity_purchased
		- ` + DeliveredGoodExpr(alias) + ` - ` + DamagedRejectedExpr(alias) + `)`
}

// CapacityExpr is the remaining quantity that may still be allocated: the
// real remaining need minus what is already in flight. It permits allocating a
// replacement for damaged/rejected units while blocking over-allocation of
// in-flight quantities.
func CapacityExpr(alias string) string {
	return `GREATEST(0::numeric, ` + alias + `.quantity_requested - ` + DeliveredGoodExpr(alias) + ` - ` + OutstandingExpr(alias) + `)`
}

// RealRemainingExpr is the real remaining need (requested minus good
// received). It includes in-flight quantities and deficit replacement units.
func RealRemainingExpr(alias string) string {
	return `GREATEST(0::numeric, ` + alias + `.quantity_requested - ` + DeliveredGoodExpr(alias) + `)`
}

// DeficitExpr returns the portion of the real remaining need caused by
// damaged/rejected units that is not yet covered by an active allocation.
func DeficitExpr(alias string) string {
	return `LEAST(` + DamagedRejectedExpr(alias) + `, ` + CapacityExpr(alias) + `)`
}

// PurchaseRequestNumbersExpr lists the non-cancelled purchase request numbers
// linked to one request line for the triage document trail.
func PurchaseRequestNumbersExpr(alias string) string {
	return `ARRAY(
		SELECT DISTINCT pr.purchase_request_number
		FROM purchasing.purchase_request_items pri
		JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
		WHERE pri.id IN (` + PurchaseItemIDsSQL(alias) + `)
		  AND pr.status NOT IN ('CANCELLED', 'REJECTED')
		ORDER BY pr.purchase_request_number)`
}

// PurchaseOrderNumbersExpr lists the non-cancelled purchase orders created
// from the request line's purchase requests.
func PurchaseOrderNumbersExpr(alias string) string {
	return `ARRAY(
		SELECT DISTINCT po.purchase_order_number
		FROM purchasing.purchase_order_items poi
		JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
		WHERE poi.purchase_request_item_id IN (` + PurchaseItemIDsSQL(alias) + `)
		  AND po.status <> 'CANCELLED'
		ORDER BY po.purchase_order_number)`
}

// GoodsReceiptNumbersExpr lists posted goods receipts covering the request
// line's purchase orders. Draft and cancelled receipts are excluded.
func GoodsReceiptNumbersExpr(alias string) string {
	return `ARRAY(
		SELECT DISTINCT gr.goods_receipt_number
		FROM purchasing.purchase_order_items poi
		JOIN purchasing.goods_receipt_items gri ON gri.purchase_order_item_id = poi.id
		JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
		WHERE poi.purchase_request_item_id IN (` + PurchaseItemIDsSQL(alias) + `)
		  AND gr.status NOT IN ('DRAFT', 'CANCELLED')
		ORDER BY gr.goods_receipt_number)`
}

// VendorBillNumbersExpr lists vendor bills (including freight bills) recorded
// for the purchase orders covering the request line.
func VendorBillNumbersExpr(alias string) string {
	return `ARRAY(
		SELECT DISTINCT vb.vendor_bill_number
		FROM purchasing.purchase_order_items poi
		JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
		JOIN purchasing.vendor_bills vb ON vb.purchase_order_id = po.id
		WHERE poi.purchase_request_item_id IN (` + PurchaseItemIDsSQL(alias) + `)
		  AND vb.payment_status <> 'CANCELLED'
		ORDER BY vb.vendor_bill_number)`
}

// TransferNumbersExpr lists non-cancelled transfer numbers linked to one
// request line.
func TransferNumbersExpr(alias string) string {
	return `ARRAY(
		SELECT DISTINCT st.transfer_number
		FROM inventory.stock_transfer_items sti
		JOIN inventory.stock_transfers st ON st.id = sti.stock_transfer_id
		WHERE sti.id IN (` + TransferItemIDsSQL(alias) + `)
		  AND st.status NOT IN ('CANCELLED', 'REJECTED')
		ORDER BY st.transfer_number)`
}

// RecalculateStatus recomputes one item request lifecycle from the derived good
// quantity. Drafts and terminal documents are never promoted.
func RecalculateStatus(ctx context.Context, exec dbtx.DBTX, id string) (string, error) {
	var status string
	if err := exec.QueryRow(ctx, `SELECT status FROM inventory.item_requests WHERE id = $1::uuid FOR UPDATE`, id).Scan(&status); err != nil {
		return "", err
	}
	switch status {
	case "APPROVED", "PROCESSING", "PARTIALLY_FULFILLED", "FULFILLED":
	default:
		return status, nil
	}
	good := DeliveredGoodExpr("iri")
	var total, fullyDelivered, anyDelivered, anyAllocated int
	if err := exec.QueryRow(ctx, `SELECT
		COUNT(*)::int,
		COUNT(*) FILTER (WHERE `+good+` >= iri.quantity_requested)::int,
		COUNT(*) FILTER (WHERE `+good+` > 0)::int,
		COUNT(*) FILTER (WHERE iri.quantity_transferred + iri.quantity_purchased > 0)::int
		FROM inventory.item_request_items iri
		WHERE iri.item_request_id = $1::uuid`, id).
		Scan(&total, &fullyDelivered, &anyDelivered, &anyAllocated); err != nil {
		return "", err
	}
	next := status
	switch {
	case total > 0 && fullyDelivered == total:
		next = "FULFILLED"
	case anyDelivered > 0:
		next = "PARTIALLY_FULFILLED"
	case anyAllocated > 0:
		next = "PROCESSING"
	default:
		next = "APPROVED"
	}
	if status != next {
		if _, err := exec.Exec(ctx, `UPDATE inventory.item_requests SET status = $2, updated_at = NOW() WHERE id = $1::uuid`, id, next); err != nil {
			return "", err
		}
	}
	return next, nil
}

// RecalculateStatuses loops over several request ids; empty ids are ignored.
func RecalculateStatuses(ctx context.Context, exec dbtx.DBTX, ids []string) ([]string, error) {
	statuses := make([]string, 0, len(ids))
	for _, id := range ids {
		status, err := RecalculateStatus(ctx, exec, id)
		if err != nil {
			return nil, fmt.Errorf("hitung ulang status permintaan barang: %w", err)
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}
