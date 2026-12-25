package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// TestFifoAutoDraftTransferOnPartialCentralReceipt memverifikasi bahwa
// penerimaan sebagian di gudang pusat otomatis membuat draf transfer FIFO untuk
// permintaan barang cabang lain, lengkap dengan keterkaitan pesanan sumber,
// permintaan barang, dan catatan pemenuhannya.
func TestFifoAutoDraftTransferOnPartialCentralReceipt(t *testing.T) {
	h := newPurchasingHarness(t)
	ensureBoxConversion(t, h.pool, h.fix)
	ctx := context.Background()
	stamp := time.Now().Format("20060102150405000000")

	var centralID, requesterID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND is_central_warehouse = true ORDER BY id LIMIT 1`).
		Scan(&centralID); err != nil {
		t.Fatalf("cari gudang pusat: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, centralID).
		Scan(&requesterID); err != nil {
		t.Fatalf("cari cabang peminta: %v", err)
	}

	productID := h.fix.ProductID
	itemType := "PRODUCT"
	requestNumber := "IR-FIFO-" + stamp
	var requestID, requestItemID string
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, status, needed_by_date)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'URGENT', 'APPROVED', CURRENT_DATE)
		RETURNING id::text`,
		requestNumber, requesterID, h.fix.DepartmentID, h.fix.UserID).Scan(&requestID); err != nil {
		t.Fatalf("buat permintaan barang: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, product_id, unit_id, quantity_requested)
		VALUES ($1::uuid, $2, $3, $4, 10) RETURNING id::text`,
		requestID, itemType, productID, h.fix.BaseUnitID).Scan(&requestItemID); err != nil {
		t.Fatalf("buat baris permintaan barang: %v", err)
	}

	orderInput := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: centralID,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			ItemType:        itemType,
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

	batchNumber := "TST-FIFO-" + stamp
	var receiptID string
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `UPDATE inventory.product_stocks ps
			SET reserved_quantity = GREATEST(0, ps.reserved_quantity - x.quantity), updated_at = NOW()
			FROM (
				SELECT product_id AS item_id, SUM(quantity) AS quantity
				FROM inventory.stock_reservations
				WHERE status = 'ACTIVE' AND product_id IS NOT NULL
				  AND source_id IN (SELECT id FROM inventory.stock_transfers WHERE item_request_id = $1::uuid)
				GROUP BY product_id
			) x
			WHERE ps.outlet_id = $2 AND ps.location_code = 'MAIN' AND ps.product_id = x.item_id`, requestID, centralID)
		_, _ = h.pool.Exec(ctx, `UPDATE inventory.stock_reservations SET status = 'RELEASED'
			WHERE status = 'ACTIVE' AND source_id IN (SELECT id FROM inventory.stock_transfers WHERE item_request_id = $1::uuid)`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_reservations
			WHERE source_id IN (SELECT id FROM inventory.stock_transfers WHERE item_request_id = $1::uuid)`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id IN (SELECT id FROM inventory.stock_transfers WHERE item_request_id = $1::uuid)`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_type IN ('ITEM_REQUEST','STOCK_TRANSFER') AND (entity_id = $1::uuid OR entity_id IN (SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = $2::uuid))`, requestID, orderID)
		h.cleanup(t, "00000000-0000-0000-0000-000000000000", orderID, receiptID, batchNumber)
	})

	// Terima hanya 4 dari 10 unit: draf transfer harus mengikuti kuantitas fisik.
	receiptID = h.createPostedReceipt(t, orderID, decimal.NewFromInt(4), h.fix.BaseUnitID, batchNumber)

	var transferID, transferNumber, status, transferQty string
	var priorityRank int
	if err := h.pool.QueryRow(ctx, `SELECT st.id::text, st.transfer_number, st.status,
		COALESCE((SELECT SUM(sti.quantity_requested)::text FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = st.id), '0'),
		st.priority_rank
		FROM inventory.stock_transfers st
		WHERE st.source_purchase_order_id = $1::uuid AND st.item_request_id = $2::uuid`,
		orderID, requestID).Scan(&transferID, &transferNumber, &status, &transferQty, &priorityRank); err != nil {
		t.Fatalf("draf transfer otomatis FIFO tidak terbentuk: %v", err)
	}
	if status != "DRAFT" {
		t.Fatalf("status draf transfer otomatis harus DRAFT, dapat %s", status)
	}
	if transferQty != "4.0000" {
		t.Fatalf("kuantitas draf transfer harus 4 sesuai penerimaan sebagian, dapat %s", transferQty)
	}
	if priorityRank != 1 {
		t.Fatalf("peringkat prioritas FIFO pertama harus 1, dapat %d", priorityRank)
	}

	var channel string
	var isSubstituted bool
	var allocated string
	if err := h.pool.QueryRow(ctx, `SELECT fulfillment_channel, is_substituted, allocated_quantity::text
		FROM inventory.item_request_fulfillments
		WHERE item_request_id = $1::uuid AND stock_transfer_id = $2::uuid`, requestID, transferID).
		Scan(&channel, &isSubstituted, &allocated); err != nil {
		t.Fatalf("catatan pemenuhan otomatis tidak ditemukan: %v", err)
	}
	if channel != "STOCK_TRANSFER" {
		t.Fatalf("saluran pemenuhan otomatis harus STOCK_TRANSFER, dapat %s", channel)
	}
	if isSubstituted {
		t.Fatal("pemenuhan otomatis dengan item sama tidak boleh ditandai substitusi")
	}
	if allocated != "4.0000" {
		t.Fatalf("kuantitas pemenuhan otomatis harus 4, dapat %s", allocated)
	}

	var transferred string
	var requestStatus string
	if err := h.pool.QueryRow(ctx, `SELECT iri.quantity_transferred::text, ir.status
		FROM inventory.item_request_items iri
		JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		WHERE iri.id = $1::uuid`, requestItemID).Scan(&transferred, &requestStatus); err != nil {
		t.Fatalf("baca progres permintaan barang: %v", err)
	}
	if transferred != "4.0000" {
		t.Fatalf("kuantitas transfer tercatat harus 4, dapat %s", transferred)
	}
	if requestStatus != "PROCESSING" {
		t.Fatalf("status permintaan dengan alokasi belum diterima harus PROCESSING, dapat %s", requestStatus)
	}

	// Stok gudang pusat wajib terkunci aktif sebesar kuota yang dijanjikan,
	// sehingga transaksi lain tidak dapat memakai kuantitas yang sama.
	var reservationQty string
	var reservationStatus, reservationType, reservationSource string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text, status, reservation_type, source_type
		FROM inventory.stock_reservations
		WHERE source_id = $1::uuid ORDER BY created_at DESC LIMIT 1`, transferID).
		Scan(&reservationQty, &reservationStatus, &reservationType, &reservationSource); err != nil {
		t.Fatalf("reservasi stok pusat untuk draf transfer tidak ditemukan: %v", err)
	}
	if reservationQty != "4.0000" || reservationStatus != "ACTIVE" ||
		reservationType != "TRANSFER" || reservationSource != "TRANSFER" {
		t.Fatalf("reservasi stok pusat tidak sesuai: qty=%s status=%s type=%s source=%s",
			reservationQty, reservationStatus, reservationType, reservationSource)
	}

	// Menyetujui draf otomatis tidak boleh membuat reservasi ganda dan tidak
	// boleh gagal karena ATP-nya sendiri sudah terkunci.
	inventorySvc := inventoryservice.New(inventoryrepository.New(h.pool))
	approved, err := inventorySvc.ApproveTransfer(ctx, transferID, h.fix.UserID)
	if err != nil {
		t.Fatalf("setujui draf transfer otomatis: %v", err)
	}
	if approved.Status != "APPROVED" {
		t.Fatalf("status transfer setelah disetujui harus APPROVED, dapat %s", approved.Status)
	}
	var activeReservations int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_reservations
		WHERE source_id = $1::uuid AND status = 'ACTIVE'`, transferID).Scan(&activeReservations); err != nil {
		t.Fatalf("hitung reservasi aktif: %v", err)
	}
	if activeReservations != 1 {
		t.Fatalf("reservasi aktif setelah persetujuan harus tetap 1, dapat %d", activeReservations)
	}
}
