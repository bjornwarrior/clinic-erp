package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// TestAutoDraftDistributionReprioritization memverifikasi panel distribusi
// alokasi FIFO: ketika penerimaan pusat parsial, kepala inventori dapat
// menggeser prioritas cabang sehingga kuota berpindah tanpa mengubah total
// stok terkunci dan tanpa meninggalkan draf transfer kosong.
func TestAutoDraftDistributionReprioritization(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	stamp := time.Now().Format("20060102150405000000")

	var centralID, firstOutletID, secondOutletID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.outlets
		WHERE is_active = true AND is_central_warehouse = true ORDER BY id LIMIT 1`).Scan(&centralID); err != nil {
		t.Fatalf("cari gudang pusat: %v", err)
	}
	rows, err := h.pool.Query(ctx, `SELECT id FROM master.outlets
		WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 2`, centralID)
	if err != nil {
		t.Fatalf("cari cabang peminta: %v", err)
	}
	outlets := make([]int, 0, 2)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatalf("baca cabang: %v", err)
		}
		outlets = append(outlets, id)
	}
	rows.Close()
	if len(outlets) < 2 {
		t.Fatal("butuh minimal dua cabang aktif untuk pengujian reprioritas")
	}
	firstOutletID, secondOutletID = outlets[0], outlets[1]

	productID := h.fix.ProductID
	createRequest := func(number string, outletID int, quantity int64) (string, string) {
		var requestID, itemID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
			(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
			 purpose, urgency, status, needed_by_date)
			VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', 'APPROVED', CURRENT_DATE)
			RETURNING id::text`,
			number, outletID, h.fix.DepartmentID, h.fix.UserID).Scan(&requestID); err != nil {
			t.Fatalf("buat permintaan %s: %v", number, err)
		}
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
			(item_request_id, item_type, product_id, unit_id, quantity_requested)
			VALUES ($1::uuid, 'PRODUCT', $2, $3, $4) RETURNING id::text`,
			requestID, productID, h.fix.BaseUnitID, decimal.NewFromInt(quantity)).Scan(&itemID); err != nil {
			t.Fatalf("buat baris permintaan %s: %v", number, err)
		}
		return requestID, itemID
	}
	firstRequestID, _ := createRequest("IR-PRIO-A-"+stamp, firstOutletID, 4)
	secondRequestID, _ := createRequest("IR-PRIO-B-"+stamp, secondOutletID, 6)

	orderInput := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: centralID,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			ItemType:        "PRODUCT",
			ProductID:       &productID,
			UnitID:          h.fix.BaseUnitID,
			QuantityOrdered: decimal.NewFromInt(10),
			UnitPrice:       decimal.NewFromInt(50000),
			BuyerCompanyID:  h.fix.CompanyID,
		}},
	}
	orderID, err := h.svc.CreatePurchaseOrder(ctx, orderInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO gudang pusat: %v", err)
	}
	if err := h.svc.SubmitPurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PO: %v", err)
	}
	if err := h.svc.ApprovePurchaseOrder(ctx, orderID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PO: %v", err)
	}

	batchNumber := "TST-PRIO-" + stamp
	var receiptID string
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `UPDATE inventory.product_stocks ps
			SET reserved_quantity = GREATEST(0, ps.reserved_quantity - x.quantity), updated_at = NOW()
			FROM (
				SELECT product_id AS item_id, SUM(quantity) AS quantity
				FROM inventory.stock_reservations
				WHERE status = 'ACTIVE' AND product_id IS NOT NULL
				  AND source_id IN (SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid)
				GROUP BY product_id
			) x
			WHERE ps.outlet_id = $2 AND ps.location_code = 'MAIN' AND ps.product_id = x.item_id`, orderID, centralID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_reservations
			WHERE source_id IN (SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid)`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items
			WHERE stock_transfer_id IN (SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid)`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments
			WHERE item_request_id IN ($1::uuid, $2::uuid)`, firstRequestID, secondRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items
			WHERE item_request_id IN ($1::uuid, $2::uuid)`, firstRequestID, secondRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id IN ($1::uuid, $2::uuid)`,
			firstRequestID, secondRequestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs
			WHERE entity_id IN ($1::uuid, $2::uuid)`, orderID, firstRequestID)
		h.cleanup(t, "00000000-0000-0000-0000-000000000000", orderID, receiptID, batchNumber)
	})

	// Terima 5 dari 10 unit: cabang pertama (FIFO) mendapat 4, sisanya 1.
	receiptID = h.createPostedReceipt(t, orderID, decimal.NewFromInt(5), h.fix.BaseUnitID, batchNumber)

	distribution, err := h.svc.GetAutoDraftDistribution(ctx, orderID)
	if err != nil {
		t.Fatalf("muat distribusi otomatis: %v", err)
	}
	if len(distribution.Transfers) != 2 {
		t.Fatalf("harus ada 2 draf transfer, dapat %d", len(distribution.Transfers))
	}
	firstTransfer := distribution.Transfers[0]
	secondTransfer := distribution.Transfers[1]
	if firstTransfer.ItemRequestID != firstRequestID {
		t.Fatalf("prioritas pertama harus permintaan awal, dapat %s", firstTransfer.ItemRequestNumber)
	}
	if qty := transferItemQuantity(t, h, firstTransfer.TransferID); !qty.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("kuota cabang pertama harus 4, dapat %s", qty)
	}
	if qty := transferItemQuantity(t, h, secondTransfer.TransferID); !qty.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("kuota cabang kedua harus 1, dapat %s", qty)
	}

	reprioritized, err := h.svc.ReprioritizeAutoDraftDistribution(ctx, orderID,
		domain.AutoDraftReprioritizeInput{TransferIDs: []string{secondTransfer.TransferID, firstTransfer.TransferID}},
		h.fix.UserID)
	if err != nil {
		t.Fatalf("reprioritas distribusi: %v", err)
	}
	if len(reprioritized.Transfers) != 1 {
		t.Fatalf("draf transfer kosong harus dihapus, tersisa %d", len(reprioritized.Transfers))
	}
	winner := reprioritized.Transfers[0]
	if winner.ItemRequestID != secondRequestID || winner.PriorityRank != 1 {
		t.Fatalf("cabang kedua harus menjadi prioritas 1, dapat %s (rank %d)",
			winner.ItemRequestNumber, winner.PriorityRank)
	}
	if qty := transferItemQuantity(t, h, winner.TransferID); !qty.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("kuota cabang kedua setelah reprioritas harus 5, dapat %s", qty)
	}
	if count := scalarInt(t, h, `SELECT COUNT(*)::int FROM inventory.stock_transfers
		WHERE source_purchase_order_id = $1::uuid`, orderID); count != 1 {
		t.Fatalf("harus tersisa satu draf transfer, dapat %d", count)
	}

	var firstStatus string
	var firstTransferred string
	if err := h.pool.QueryRow(ctx, `SELECT ir.status, iri.quantity_transferred::text
		FROM inventory.item_requests ir JOIN inventory.item_request_items iri ON iri.item_request_id = ir.id
		WHERE ir.id = $1::uuid`, firstRequestID).Scan(&firstStatus, &firstTransferred); err != nil {
		t.Fatalf("baca status permintaan pertama: %v", err)
	}
	if firstStatus != "APPROVED" || firstTransferred != "0.0000" {
		t.Fatalf("permintaan pertama harus kembali APPROVED tanpa transfer, dapat %s / %s",
			firstStatus, firstTransferred)
	}
	var secondStatus, secondTransferred string
	if err := h.pool.QueryRow(ctx, `SELECT ir.status, iri.quantity_transferred::text
		FROM inventory.item_requests ir JOIN inventory.item_request_items iri ON iri.item_request_id = ir.id
		WHERE ir.id = $1::uuid`, secondRequestID).Scan(&secondStatus, &secondTransferred); err != nil {
		t.Fatalf("baca status permintaan kedua: %v", err)
	}
	if secondStatus != "PROCESSING" || secondTransferred != "5.0000" {
		t.Fatalf("permintaan kedua dengan alokasi belum diterima harus PROCESSING dengan 5 unit, dapat %s / %s",
			secondStatus, secondTransferred)
	}

	var activeReserved string
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity), 0)::text FROM inventory.stock_reservations
		WHERE source_id = $1::uuid AND status = 'ACTIVE'`, winner.TransferID).Scan(&activeReserved); err != nil {
		t.Fatalf("baca reservasi aktif: %v", err)
	}
	if activeReserved != "5.0000" {
		t.Fatalf("reservasi stok pusat setelah reprioritas harus 5, dapat %s", activeReserved)
	}
	if totalReserved := scalarInt(t, h, `SELECT COUNT(*)::int FROM inventory.stock_reservations
		WHERE status = 'ACTIVE' AND source_id IN (
			SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid)`, orderID); totalReserved != 1 {
		t.Fatalf("hanya boleh ada satu reservasi aktif, dapat %d", totalReserved)
	}
}

func transferItemQuantity(t *testing.T, h *purchasingHarness, transferID string) decimal.Decimal {
	t.Helper()
	var raw string
	if err := h.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(quantity_requested), 0)::text
		FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID).Scan(&raw); err != nil {
		t.Fatalf("baca kuantitas transfer: %v", err)
	}
	value, err := decimal.NewFromString(raw)
	if err != nil {
		t.Fatalf("urai kuantitas %q: %v", raw, err)
	}
	return value
}

func scalarInt(t *testing.T, h *purchasingHarness, query string, args ...any) int {
	t.Helper()
	var value int
	if err := h.pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("baca nilai skalar: %v", err)
	}
	return value
}
