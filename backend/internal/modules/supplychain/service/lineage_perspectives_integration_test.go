package service

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	"github.com/username/project-erp/backend/internal/modules/supplychain/repository"
)

// integrationEnv menyiapkan koneksi dan data referensi yang dipakai ulang oleh
// seluruh skenario perspektif alur dokumen.
type integrationEnv struct {
	ctx        context.Context
	pool       *pgxpool.Pool
	userID     string
	outletA    int
	outletB    int
	department int
	company    int
	vendor     int
	courier    int
	productIDs []int
	unitIDs    []int
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)

	env := &integrationEnv{ctx: ctx, pool: pool}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&env.userID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&env.outletA); err != nil {
		t.Fatalf("cari cabang asal: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, env.outletA).Scan(&env.outletB); err != nil {
		t.Fatalf("cari cabang tujuan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&env.department); err != nil {
		t.Fatalf("cari departemen: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&env.company); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.vendors WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&env.vendor); err != nil {
		t.Fatalf("cari vendor: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.couriers WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&env.courier); err != nil {
		t.Fatalf("cari kurir: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT id, unit_id FROM master.products WHERE is_active = true ORDER BY id LIMIT 4`)
	if err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID, unitID int
		if err := rows.Scan(&productID, &unitID); err != nil {
			t.Fatalf("pindai produk: %v", err)
		}
		env.productIDs = append(env.productIDs, productID)
		env.unitIDs = append(env.unitIDs, unitID)
	}
	if len(env.productIDs) < 2 {
		t.Fatal("butuh minimal dua produk aktif untuk skenario alur")
	}
	return env
}

// TestLineageItemRequestSplitsIntoTransitAndPurchaseRequest memastikan satu
// permintaan barang dapat bercabang ke transfer stok internal (tanpa PR) dan ke
// permintaan pembelian sekaligus, lalu tampil pada tahap yang tepat.
func TestLineageItemRequestSplitsIntoTransitAndPurchaseRequest(t *testing.T) {
	env := newIntegrationEnv(t)
	svc := New(repository.New(env.pool))

	var requestID string
	err := env.pool.QueryRow(env.ctx, `
		SELECT ir.id::text
		FROM inventory.item_requests ir
		WHERE EXISTS (SELECT 1 FROM inventory.item_request_fulfillments f
		              WHERE f.item_request_id = ir.id AND f.fulfillment_channel = 'STOCK_TRANSFER')
		  AND EXISTS (SELECT 1 FROM inventory.item_request_fulfillments f
		              WHERE f.item_request_id = ir.id AND f.fulfillment_channel = 'PURCHASE_REQUEST')
		ORDER BY ir.created_at DESC LIMIT 1`).Scan(&requestID)
	if err != nil {
		t.Skip("tidak ada permintaan barang dengan pemenuhan transfer dan pembelian")
	}

	result, err := svc.Lineage(env.ctx, domain.LineageFilter{DocumentType: "ITEM_REQUEST", DocumentID: requestID})
	if err != nil {
		t.Fatalf("telusuri alur permintaan barang: %v", err)
	}
	if len(result.Lanes) != 8 {
		t.Fatalf("alur harus memiliki 8 tahap, dapat %d", len(result.Lanes))
	}
	lane1 := laneByKey(result.Lanes, stageItemRequest)
	lane2 := laneByKey(result.Lanes, stageInternalTransit)
	lane3 := laneByKey(result.Lanes, stagePurchaseRequest)
	if countType(lane1, "ITEM_REQUEST") == 0 {
		t.Fatalf("tahap 1 harus memuat dokumen permintaan barang")
	}
	if countType(lane2, "STOCK_TRANSFER") == 0 {
		t.Fatalf("tahap 2 harus memuat transfer stok internal")
	}
	if countType(lane3, "PURCHASE_REQUEST") == 0 {
		t.Fatalf("tahap 3 harus memuat permintaan pembelian")
	}
	if !hasEdgeType(result.Edges, "INTERNAL_TRANSFER") {
		t.Fatalf("alur harus memiliki relasi transfer internal, dapat %+v", result.Edges)
	}

	foundSplit := false
	for _, item := range result.ItemMatrices.BranchFulfillmentItems {
		if item.FulfilledViaTransferQuantity.GreaterThan(decimal.Zero) && item.FulfilledViaPRQuantity.GreaterThan(decimal.Zero) {
			foundSplit = true
			break
		}
	}
	if !foundSplit {
		t.Fatalf("rincian pemenuhan cabang harus memuat item yang dipenuhi transfer dan pembelian")
	}
	if result.Summary.ConnectedDocumentsCount != len(result.Nodes) {
		t.Fatalf("jumlah dokumen terhubung harus sama dengan jumlah node: %d vs %d", result.Summary.ConnectedDocumentsCount, len(result.Nodes))
	}
}

// TestLineagePurchaseOrderConsolidatesRequestsReceiptsAndBill membangun satu PO
// yang mengonsolidasi dua PR, menerima dua DO/GRN, ditagih satu faktur, lalu
// mendistribusikan stok ke cabang lewat transfer pasca-GRN.
func TestLineagePurchaseOrderConsolidatesRequestsReceiptsAndBill(t *testing.T) {
	env := newIntegrationEnv(t)
	svc := New(repository.New(env.pool))
	stamp := time.Now().Format("20060102150405.000000")
	stamp = strings.ReplaceAll(stamp, ".", "")

	prNumbers := []string{"PR-LIN-" + stamp + "-A", "PR-LIN-" + stamp + "-B"}
	poNumber := "PO-LIN-" + stamp
	grnNumbers := []string{"GRN-LIN-" + stamp + "-1", "GRN-LIN-" + stamp + "-2"}
	shipmentNumbers := []string{"SHP-LIN-" + stamp + "-1", "SHP-LIN-" + stamp + "-2"}
	billNumber := "BILL-LIN-" + stamp
	transferNumber := "TRF-LIN-" + stamp

	var prIDs, prItemIDs []string
	for index, number := range prNumbers {
		var prID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.purchase_requests
			(purchase_request_number, requested_by_user_id, requesting_department_id,
			 destination_outlet_id, buyer_company_id, purpose, urgency, priority, status)
			VALUES ($1, $2::uuid, $3, $4, $5, 'STOCK_REPLENISHMENT', 'NORMAL', 'MEDIUM', 'APPROVED')
			RETURNING id::text`, number, env.userID, env.department, env.outletB, env.company).Scan(&prID); err != nil {
			t.Fatalf("buat permintaan pembelian %d: %v", index, err)
		}
		prIDs = append(prIDs, prID)
		var itemID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.purchase_request_items
			(purchase_request_id, item_type, product_id, unit_id, quantity_requested, buyer_company_id)
			VALUES ($1::uuid, 'PRODUCT', $2, $3, 4, $4) RETURNING id::text`,
			prID, env.productIDs[index], env.unitIDs[index], env.company).Scan(&itemID); err != nil {
			t.Fatalf("buat item permintaan pembelian %d: %v", index, err)
		}
		prItemIDs = append(prItemIDs, itemID)
	}

	var poID string
	totalAmount := 100000
	if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.purchase_orders
		(purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id,
		 subtotal_amount, total_amount, status, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $5, 'APPROVED', $6::uuid) RETURNING id::text`,
		poNumber, env.vendor, env.company, env.outletB, totalAmount, env.userID).Scan(&poID); err != nil {
		t.Fatalf("buat pesanan pembelian: %v", err)
	}

	poItemIDs := make([]string, 0, len(prItemIDs))
	for index, prItemID := range prItemIDs {
		var poItemID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.purchase_order_items
			(purchase_order_id, purchase_request_item_id, item_type, product_id, unit_id,
			 quantity_ordered, unit_price, subtotal_amount, quantity_received, buyer_company_id)
			VALUES ($1::uuid, $2::uuid, 'PRODUCT', $3, $4, 4, 25000, 100000, 4, $5) RETURNING id::text`,
			poID, prItemID, env.productIDs[index], env.unitIDs[index], env.company).Scan(&poItemID); err != nil {
			t.Fatalf("buat item pesanan pembelian %d: %v", index, err)
		}
		poItemIDs = append(poItemIDs, poItemID)
	}

	grnIDs := make([]string, 0, len(poItemIDs))
	shipmentIDs := make([]string, 0, len(poItemIDs))
	for index, poItemID := range poItemIDs {
		var grnID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.goods_receipts
			(goods_receipt_number, purchase_order_id, receiver_company_id, destination_outlet_id,
			 received_by_user_id, status, received_at)
			VALUES ($1, $2::uuid, $3, $4, $5::uuid, 'RECEIVED', NOW()) RETURNING id::text`,
			grnNumbers[index], poID, env.company, env.outletB, env.userID).Scan(&grnID); err != nil {
			t.Fatalf("buat penerimaan barang %d: %v", index, err)
		}
		grnIDs = append(grnIDs, grnID)
		if _, err := env.pool.Exec(env.ctx, `INSERT INTO purchasing.goods_receipt_items
			(goods_receipt_id, purchase_order_item_id, item_type, product_id, unit_id,
			 quantity_ordered, quantity_received, quantity_accepted)
			VALUES ($1::uuid, $2::uuid, 'PRODUCT', $3, $4, 4, 4, 4)`,
			grnID, poItemID, env.productIDs[index], env.unitIDs[index]); err != nil {
			t.Fatalf("buat item penerimaan barang %d: %v", index, err)
		}
		var shipmentID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO delivery.shipments
			(shipment_number, company_id, reference_type, reference_id, courier_id,
			 source_outlet_id, target_outlet_id, origin_address, destination_address,
			 status, shipped_at, created_by_user_id)
			VALUES ($1, $2, 'GOODS_RECEIPT', $3::uuid, $4, $5, $6, 'Gudang Pusat', 'Cabang Tujuan',
			 'DELIVERED', NOW(), $7::uuid) RETURNING id::text`,
			shipmentNumbers[index], env.company, grnID, env.courier, env.outletA, env.outletB, env.userID).Scan(&shipmentID); err != nil {
			t.Fatalf("buat surat jalan %d: %v", index, err)
		}
		shipmentIDs = append(shipmentIDs, shipmentID)
	}

	var billID string
	if err := env.pool.QueryRow(env.ctx, `INSERT INTO purchasing.vendor_bills
		(vendor_bill_number, vendor_invoice_number, purchase_order_id, vendor_id, buyer_company_id,
		 bill_date, due_date, subtotal_amount, total_amount, created_by_user_id)
		VALUES ($1, $2, $3::uuid, $4, $5, CURRENT_DATE, CURRENT_DATE + 30, 200000, 200000, $6::uuid)
		RETURNING id::text`, billNumber, "INV-LIN-"+stamp, poID, env.vendor, env.company, env.userID).Scan(&billID); err != nil {
		t.Fatalf("buat faktur pemasok: %v", err)
	}
	if _, err := env.pool.Exec(env.ctx, `INSERT INTO purchasing.three_way_matches
		(vendor_bill_id, purchase_order_id, goods_receipt_id, is_quantity_matched, is_price_matched,
		 is_tax_matched, match_status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, TRUE, TRUE, TRUE, 'MATCHED')`, billID, poID, grnIDs[0]); err != nil {
		t.Fatalf("buat pencocokan tiga arah: %v", err)
	}

	var transferID string
	if err := env.pool.QueryRow(env.ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status,
		 requested_at, source_purchase_order_id)
		VALUES ($1, $2, $3, $4::uuid, 'COMPLETED', NOW(), $5::uuid) RETURNING id::text`,
		transferNumber, env.outletA, env.outletB, env.userID, poID).Scan(&transferID); err != nil {
		t.Fatalf("buat transfer pasca-GRN: %v", err)
	}
	if _, err := env.pool.Exec(env.ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent, quantity_received)
		VALUES ($1::uuid, 'PRODUCT', $2, 2, 2, 2)`, transferID, env.productIDs[0]); err != nil {
		t.Fatalf("buat item transfer pasca-GRN: %v", err)
	}
	if _, err := env.pool.Exec(env.ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent, quantity_received)
		VALUES ($1::uuid, 'PRODUCT', $2, 2, 2, 2)`, transferID, env.productIDs[1]); err != nil {
		t.Fatalf("buat item transfer pasca-GRN kedua: %v", err)
	}

	t.Cleanup(func() {
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.three_way_matches WHERE vendor_bill_id = $1::uuid`, billID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID)
		for _, shipmentID := range shipmentIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
		}
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM delivery.shipments WHERE reference_type = 'STOCK_TRANSFER' AND reference_id = $1::uuid`, transferID)
		// Trigger penautan permintaan barang dapat membuat pemenuhan yang
		// menunjuk ke transfer; bersihkan sebelum transfer dihapus.
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.item_request_fulfillments WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		for _, grnID := range grnIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.goods_receipt_items WHERE goods_receipt_id = $1::uuid`, grnID)
		}
		for _, grnID := range grnIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.goods_receipts WHERE id = $1::uuid`, grnID)
		}
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, poID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.purchase_orders WHERE id = $1::uuid`, poID)
		for _, prID := range prIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id = $1::uuid`, prID)
		}
		for _, prID := range prIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM purchasing.purchase_requests WHERE id = $1::uuid`, prID)
		}
	})

	result, err := svc.Lineage(env.ctx, domain.LineageFilter{DocumentType: "PURCHASE_ORDER", DocumentID: poID})
	if err != nil {
		t.Fatalf("telusuri alur pesanan pembelian: %v", err)
	}
	if len(result.Lanes) != 8 {
		t.Fatalf("alur harus memiliki 8 tahap, dapat %d", len(result.Lanes))
	}
	poLane := laneByKey(result.Lanes, stagePurchaseOrder)
	if countType(poLane, "PURCHASE_ORDER") != 1 {
		t.Fatalf("tahap 4 harus memuat tepat satu PO, dapat %d", countType(poLane, "PURCHASE_ORDER"))
	}
	if !poLane.Documents[0].IsFocal {
		t.Fatalf("PO pada tahap 4 harus ditandai sebagai dokumen fokus")
	}
	receiptLane := laneByKey(result.Lanes, stageDeliveryReceipt)
	if countType(receiptLane, "GOODS_RECEIPT") != 2 {
		t.Fatalf("tahap 5 harus memuat dua GRN, dapat %d", countType(receiptLane, "GOODS_RECEIPT"))
	}
	if countType(receiptLane, "SHIPMENT") != 2 {
		t.Fatalf("tahap 5 harus memuat dua surat jalan, dapat %d", countType(receiptLane, "SHIPMENT"))
	}
	if countType(laneByKey(result.Lanes, stageBilling), "VENDOR_BILL") != 1 {
		t.Fatalf("tahap 6 harus memuat satu faktur pemasok")
	}
	if countType(laneByKey(result.Lanes, stagePostGRNDistribution), "STOCK_TRANSFER") != 1 {
		t.Fatalf("tahap 7 harus memuat transfer pasca-GRN")
	}
	if len(result.ThreeWayMatching.PurchaseOrderNumbers) != 1 || result.ThreeWayMatching.PurchaseOrderNumbers[0] != poNumber {
		t.Fatalf("jangkar PO tidak sesuai: %+v", result.ThreeWayMatching.PurchaseOrderNumbers)
	}
	if len(result.ThreeWayMatching.GoodsReceiptNumbers) != 2 {
		t.Fatalf("jangkar GRN harus dua, dapat %+v", result.ThreeWayMatching.GoodsReceiptNumbers)
	}
	if len(result.ThreeWayMatching.VendorBillNumbers) != 1 || result.ThreeWayMatching.VendorBillNumbers[0] != billNumber {
		t.Fatalf("jangkar faktur tidak sesuai: %+v", result.ThreeWayMatching.VendorBillNumbers)
	}
	if result.Summary.ThreeWayMatchStatus != "MATCHED" {
		t.Fatalf("status three-way harus MATCHED, dapat %s", result.Summary.ThreeWayMatchStatus)
	}
	if result.Summary.MatchPercentage != 100 {
		t.Fatalf("persentase kecocokan harus 100, dapat %d", result.Summary.MatchPercentage)
	}
	if result.Summary.BillingStatusLabel != "Faktur Belum Dibayar" {
		t.Fatalf("status penagihan tidak sesuai: %s", result.Summary.BillingStatusLabel)
	}
	if result.Summary.DestinationOutletsCount != 1 {
		t.Fatalf("jumlah cabang tujuan harus satu, dapat %d", result.Summary.DestinationOutletsCount)
	}
	if len(result.ItemMatrices.ThreeWayItems) != 2 {
		t.Fatalf("matriks three-way harus memuat dua item, dapat %d", len(result.ItemMatrices.ThreeWayItems))
	}
	for _, item := range result.ItemMatrices.ThreeWayItems {
		if item.MatchStatus != "MATCHED" {
			t.Fatalf("item %s harus MATCHED, dapat %s", item.ItemName, item.MatchStatus)
		}
		if len(item.PostGRNDestinations) == 0 {
			t.Fatalf("item %s harus memiliki distribusi pasca-GRN", item.ItemName)
		}
	}

	// Pencarian dengan filter jenis dokumen hanya mengembalikan jenis terkait.
	search, err := svc.SearchDocumentsFiltered(env.ctx, poNumber, "PURCHASE_ORDER", 15)
	if err != nil {
		t.Fatalf("cari pesanan pembelian: %v", err)
	}
	if len(search) != 1 || search[0].DocumentNumber != poNumber || search[0].DocumentType != "PURCHASE_ORDER" {
		t.Fatalf("pencarian filter PO tidak sesuai: %+v", search)
	}
	latest, err := svc.SearchDocumentsFiltered(env.ctx, "", "PURCHASE_ORDER", 15)
	if err != nil {
		t.Fatalf("cari dokumen terbaru: %v", err)
	}
	if len(latest) == 0 || len(latest) > 15 {
		t.Fatalf("pencarian kosong harus mengembalikan 1-15 dokumen terbaru, dapat %d", len(latest))
	}
	for _, row := range latest {
		if row.DocumentType != "PURCHASE_ORDER" {
			t.Fatalf("filter jenis tidak diterapkan, dapat %s", row.DocumentType)
		}
	}
	if _, err := svc.SearchDocumentsFiltered(env.ctx, "", "TIDAK_ADA", 15); err == nil {
		t.Fatalf("jenis dokumen tidak dikenal harus ditolak")
	}
}

// TestLineageStockTransferWithManyUpstreamRequests memastikan satu transfer stok
// dapat menjadi titik temu beberapa permintaan barang sekaligus.
func TestLineageStockTransferWithManyUpstreamRequests(t *testing.T) {
	env := newIntegrationEnv(t)
	svc := New(repository.New(env.pool))
	stamp := time.Now().Format("20060102150405.000000")
	stamp = strings.ReplaceAll(stamp, ".", "")

	requestNumbers := []string{"IR-MULTI-" + stamp + "-1", "IR-MULTI-" + stamp + "-2"}
	transferNumber := "TRF-MULTI-" + stamp
	var transferID string
	if err := env.pool.QueryRow(env.ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, requested_at)
		VALUES ($1, $2, $3, $4::uuid, 'IN_TRANSIT', NOW()) RETURNING id::text`,
		transferNumber, env.outletA, env.outletB, env.userID).Scan(&transferID); err != nil {
		t.Fatalf("buat transfer stok: %v", err)
	}
	var transferItemID string
	if err := env.pool.QueryRow(env.ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent)
		VALUES ($1::uuid, 'PRODUCT', $2, 3, 3) RETURNING id::text`,
		transferID, env.productIDs[0]).Scan(&transferItemID); err != nil {
		t.Fatalf("buat item transfer: %v", err)
	}

	requestIDs := make([]string, 0, len(requestNumbers))
	for index, number := range requestNumbers {
		var requestID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO inventory.item_requests
			(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
			 purpose, urgency, status)
			VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', 'SUBMITTED')
			RETURNING id::text`, number, env.outletB, env.department, env.userID).Scan(&requestID); err != nil {
			t.Fatalf("buat permintaan barang %d: %v", index, err)
		}
		requestIDs = append(requestIDs, requestID)
		var itemID string
		if err := env.pool.QueryRow(env.ctx, `INSERT INTO inventory.item_request_items
			(item_request_id, item_type, product_id, unit_id, quantity_requested, quantity_transferred)
			VALUES ($1::uuid, 'PRODUCT', $2, $3, 3, 3) RETURNING id::text`,
			requestID, env.productIDs[0], env.unitIDs[0]).Scan(&itemID); err != nil {
			t.Fatalf("buat item permintaan barang %d: %v", index, err)
		}
		if _, err := env.pool.Exec(env.ctx, `INSERT INTO inventory.item_request_fulfillments
			(item_request_id, item_request_item_id, fulfillment_channel, source_outlet_id,
			 stock_transfer_id, stock_transfer_item_id, requested_item_type, requested_product_id,
			 fulfilled_item_type, fulfilled_product_id, unit_id, allocated_quantity,
			 is_substituted, created_by_user_id)
			VALUES ($1::uuid, $2::uuid, 'STOCK_TRANSFER', $3, $4::uuid, $5::uuid,
			 'PRODUCT', $6, 'PRODUCT', $6, $7, 3, FALSE, $8::uuid)`,
			requestID, itemID, env.outletA, transferID, transferItemID, env.productIDs[0], env.unitIDs[0], env.userID); err != nil {
			t.Fatalf("buat pemenuhan %d: %v", index, err)
		}
	}

	t.Cleanup(func() {
		for _, requestID := range requestIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		}
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		for _, requestID := range requestIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		}
		for _, requestID := range requestIDs {
			_, _ = env.pool.Exec(env.ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
		}
	})

	result, err := svc.Lineage(env.ctx, domain.LineageFilter{DocumentType: "STOCK_TRANSFER", DocumentID: transferID})
	if err != nil {
		t.Fatalf("telusuri alur transfer stok: %v", err)
	}
	if got := countType(laneByKey(result.Lanes, stageItemRequest), "ITEM_REQUEST"); got != 2 {
		t.Fatalf("tahap 1 harus memuat dua permintaan barang, dapat %d", got)
	}
	incoming := 0
	for _, edge := range result.Edges {
		if strings.HasPrefix(edge.FromID, "ITEM_REQUEST:") && edge.ToID == "STOCK_TRANSFER:"+transferID {
			incoming++
		}
	}
	if incoming != 2 {
		t.Fatalf("harus ada dua relasi permintaan barang menuju transfer, dapat %d", incoming)
	}
}

// -----------------------------------------------------------------------------
// PEMBANTU
// -----------------------------------------------------------------------------

func laneByKey(lanes []domain.LineageLane, key string) domain.LineageLane {
	for _, lane := range lanes {
		if lane.StageKey == key {
			return lane
		}
	}
	return domain.LineageLane{StageKey: key}
}

func countType(lane domain.LineageLane, documentType string) int {
	count := 0
	for _, document := range lane.Documents {
		if document.DocumentType == documentType {
			count++
		}
	}
	return count
}

func hasEdgeType(edges []domain.Edge, relationType string) bool {
	for _, edge := range edges {
		if edge.RelationType == relationType {
			return true
		}
	}
	return false
}
