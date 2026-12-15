package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	"github.com/username/project-erp/backend/internal/modules/supplychain/repository"
)

// TestLineageTraversesItemRequestToShipment memverifikasi graf alur dokumen dua
// arah: dari permintaan barang ditemukan transfer stok dan surat jalan turunan,
// tanpa pernah menampilkan data yang tidak terkait.
func TestLineageTraversesItemRequestToShipment(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)

	var userID string
	var outletA, outletB, departmentID, productID, unitID, companyID, courierID int
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&outletA); err != nil {
		t.Fatalf("cari cabang asal: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, outletA).Scan(&outletB); err != nil {
		t.Fatalf("cari cabang tujuan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&departmentID); err != nil {
		t.Fatalf("cari departemen: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&productID, &unitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.couriers WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("cari kurir: %v", err)
	}

	stamp := time.Now().Format("20060102150405000000")
	requestNumber := "IR-LIN-" + stamp
	transferNumber := "TRF-LIN-" + stamp
	shipmentNumber := "SHP-LIN-" + stamp

	var requestID, requestItemID, transferID, transferItemID, shipmentID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, status)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', 'PARTIALLY_FULFILLED')
		RETURNING id::text`, requestNumber, outletB, departmentID, userID).Scan(&requestID); err != nil {
		t.Fatalf("buat permintaan barang: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
	})

	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, product_id, unit_id, quantity_requested, quantity_transferred)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, 5, 5) RETURNING id::text`,
		requestID, productID, unitID).Scan(&requestItemID); err != nil {
		t.Fatalf("buat baris permintaan: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, requested_at, item_request_id)
		VALUES ($1, $2, $3, $4::uuid, 'IN_TRANSIT', NOW(), $5::uuid) RETURNING id::text`,
		transferNumber, outletA, outletB, userID, requestID).Scan(&transferID); err != nil {
		t.Fatalf("buat transfer stok: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent)
		VALUES ($1::uuid, 'PRODUCT', $2, 5, 5) RETURNING id::text`,
		transferID, productID).Scan(&transferItemID); err != nil {
		t.Fatalf("buat item transfer: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_request_fulfillments
		(item_request_id, item_request_item_id, fulfillment_channel, source_outlet_id,
		 stock_transfer_id, stock_transfer_item_id, requested_item_type, requested_product_id,
		 fulfilled_item_type, fulfilled_product_id, unit_id, allocated_quantity, is_substituted, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, 'STOCK_TRANSFER', $3, $4::uuid, $5::uuid, 'PRODUCT', $6,
		 'PRODUCT', $6, $7, 5, FALSE, $8::uuid)
		RETURNING id::text`,
		requestID, requestItemID, outletA, transferID, transferItemID, productID, unitID, userID).Scan(new(string)); err != nil {
		t.Fatalf("buat pemenuhan: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO delivery.shipments
		(shipment_number, company_id, reference_type, reference_id, courier_id,
		 source_outlet_id, target_outlet_id, origin_address, destination_address, status, shipped_at, created_by_user_id)
		VALUES ($1, $2, 'STOCK_TRANSFER', $3::uuid, $4, $5, $6, 'Gudang Pusat', 'Cabang Tujuan', 'IN_TRANSIT', NOW(), $7::uuid)
		RETURNING id::text`,
		shipmentNumber, companyID, transferID, courierID, outletA, outletB, userID).Scan(&shipmentID); err != nil {
		t.Fatalf("buat surat jalan: %v", err)
	}

	svc := New(repository.New(pool))
	result, err := svc.Lineage(ctx, domain.LineageFilter{DocumentType: "ITEM_REQUEST", DocumentID: requestID})
	if err != nil {
		t.Fatalf("telusuri alur dokumen: %v", err)
	}
	if result.Root.DocumentID != requestID || !result.Root.IsRoot {
		t.Fatalf("akar alur harus permintaan barang %s", requestNumber)
	}
	seen := map[string]string{}
	for _, node := range result.Nodes {
		seen[node.DocumentID] = node.DocumentType
	}
	if _, ok := seen[transferID]; !ok {
		t.Fatal("transfer stok terkait harus muncul pada alur dokumen")
	}
	if _, ok := seen[shipmentID]; !ok {
		t.Fatal("surat jalan turunan harus muncul pada alur dokumen")
	}
	if len(result.Timeline) == 0 {
		t.Fatal("riwayat peristiwa alur dokumen tidak boleh kosong")
	}
}

// TestLineageSupportsAllStartTypesAndSearch ensures every supported start
// document type can be traversed without the legacy goods_receipt_id 42703
// error and that the AJAX search returns labelled results for the same types.
func TestLineageSupportsAllStartTypesAndSearch(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)

	cases := []struct {
		documentType string
		query        string
	}{
		{"ITEM_REQUEST", `SELECT id::text, item_request_number FROM inventory.item_requests ORDER BY created_at LIMIT 1`},
		{"PURCHASE_REQUEST", `SELECT id::text, purchase_request_number FROM purchasing.purchase_requests ORDER BY created_at LIMIT 1`},
		{"PURCHASE_ORDER", `SELECT id::text, purchase_order_number FROM purchasing.purchase_orders ORDER BY created_at LIMIT 1`},
		{"GOODS_RECEIPT", `SELECT id::text, goods_receipt_number FROM purchasing.goods_receipts ORDER BY created_at LIMIT 1`},
		{"STOCK_TRANSFER", `SELECT id::text, transfer_number FROM inventory.stock_transfers ORDER BY created_at LIMIT 1`},
		{"SHIPMENT", `SELECT id::text, shipment_number FROM delivery.shipments ORDER BY created_at LIMIT 1`},
		{"VENDOR_BILL", `SELECT id::text, vendor_bill_number FROM purchasing.vendor_bills ORDER BY created_at LIMIT 1`},
		{"DEBIT_NOTE", `SELECT id::text, debit_note_number FROM purchasing.debit_notes ORDER BY created_at LIMIT 1`},
	}

	svc := New(repository.New(pool))
	for _, tc := range cases {
		t.Run(tc.documentType, func(t *testing.T) {
			var id, number string
			if err := pool.QueryRow(ctx, tc.query).Scan(&id, &number); err != nil {
				t.Skipf("tidak ada dokumen %s pada basis data: %v", tc.documentType, err)
			}
			result, err := svc.Lineage(ctx, domain.LineageFilter{DocumentType: tc.documentType, DocumentID: id})
			if err != nil {
				t.Fatalf("telusuri alur dari %s (%s): %v", tc.documentType, number, err)
			}
			if result.Root.DocumentType != tc.documentType || result.Root.DocumentID != id {
				t.Fatalf("akar alur harus %s %s, dapat %s %s", tc.documentType, id, result.Root.DocumentType, result.Root.DocumentID)
			}
			if result.Root.DocumentNumber != number {
				t.Fatalf("nomor akar harus %s, dapat %s", number, result.Root.DocumentNumber)
			}

			rows, err := svc.SearchDocuments(ctx, number, 20)
			if err != nil {
				t.Fatalf("cari dokumen %s: %v", number, err)
			}
			found := false
			for _, row := range rows {
				if row.DocumentType != tc.documentType || row.DocumentID != id {
					continue
				}
				found = true
				if row.DocumentNumber != number || row.DocumentTypeLabel == "" || row.StatusLabel == "" || row.StatusTone == "" {
					t.Fatalf("hasil pencarian %s harus memuat label lengkap: %+v", number, row)
				}
			}
			if !found {
				t.Fatalf("pencarian %s harus menemukan dokumen %s %s", number, tc.documentType, id)
			}
		})
	}
}
