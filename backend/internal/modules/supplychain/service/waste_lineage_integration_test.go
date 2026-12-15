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

// TestWasteLineageConnectsWriteOffAndManifest verifies the lineage graph
// supports STOCK_WRITE_OFF and WASTE_MANIFEST nodes in both directions and via
// the global document search.
func TestWasteLineageConnectsWriteOffAndManifest(t *testing.T) {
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

	var userID, categoryID string
	var companyID, outletID, productID, unitID, vendorID int
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT o.id, o.company_id FROM master.outlets o
		WHERE o.is_active = true ORDER BY o.id LIMIT 1`).Scan(&outletID, &companyID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products
		WHERE is_active = true AND unit_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&productID, &unitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.vendors WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&vendorID); err != nil {
		t.Fatalf("cari pemasok: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO waste.waste_categories
		(category_code, category_name, hazard_classification, max_storage_days, default_unit_code, is_active)
		VALUES ('A337-2', 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'PHARMACEUTICAL', 90, 'KG', true)
		ON CONFLICT (category_code) DO UPDATE SET category_name = EXCLUDED.category_name
		RETURNING id::text`).Scan(&categoryID); err != nil {
		t.Fatalf("siapkan kategori limbah: %v", err)
	}

	stamp := time.Now().Format("20060102150405000000")
	wofNumber := "WOF-LIN-" + stamp
	manifestNumber := "MNF-LIN-" + stamp
	logNumber := "LOG-LIN-" + stamp
	batchNumber := "BT-LIN-" + stamp

	var batchID, wofID, logID, manifestID string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_manifest_items WHERE waste_manifest_id = $1::uuid`, manifestID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_manifests WHERE id = $1::uuid`, manifestID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.clinical_waste_logs WHERE id = $1::uuid`, logID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid`, wofID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_offs WHERE id = $1::uuid`, wofID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.item_batches WHERE id = $1::uuid`, batchID)
	})

	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, product_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('PRODUCT', $1, $2, CURRENT_DATE + INTERVAL '30 days', 0, true) RETURNING id::text`,
		productID, batchNumber).Scan(&batchID); err != nil {
		t.Fatalf("buat batch: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO waste.stock_write_offs
		(write_off_number, company_id, outlet_id, write_off_reason, reason_notes, status,
		 total_cost_of_goods_sold_loss, total_estimated_weight_kilogram, requested_by_user_id, approved_by_user_id, approved_at)
		VALUES ($1, $2, $3, 'EXPIRED', 'Uji alur dokumen limbah', 'APPROVED', 100000, 1, $4::uuid, $4::uuid, NOW())
		RETURNING id::text`, wofNumber, companyID, outletID, userID).Scan(&wofID); err != nil {
		t.Fatalf("buat pemusnahan: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO waste.stock_write_off_items
		(stock_write_off_id, item_type, product_id, unit_id, batch_id, waste_category_id,
		 quantity_written_off, unit_cost_of_goods_sold, total_cost_of_goods_sold_loss, estimated_weight_kilogram)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, $4::uuid, $5::uuid, 1, 100000, 100000, 1)`,
		wofID, productID, unitID, batchID, categoryID); err != nil {
		t.Fatalf("buat rincian pemusnahan: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO waste.clinical_waste_logs
		(waste_log_number, company_id, outlet_id, waste_category_id, source_type,
		 source_document_id, source_document_number, weight_kilogram, container_count, container_type,
		 generated_at, storage_deadline_at, status, recorded_by_user_id)
		VALUES ($1, $2, $3, $4::uuid, 'STOCK_WRITE_OFF', $5::uuid, $6, 1, 1, 'BROWN_PHARMA_BAG',
		 NOW(), NOW() + INTERVAL '90 days', 'HANDED_OVER', $7::uuid) RETURNING id::text`,
		logNumber, companyID, outletID, categoryID, wofID, wofNumber, userID).Scan(&logID); err != nil {
		t.Fatalf("buat timbulan: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO waste.waste_manifests
		(manifest_number, company_id, outlet_id, transporter_vendor_id, vehicle_plate_number,
		 driver_name, internal_witness_name, handed_over_at, total_weight_kilogram, total_containers,
		 status, created_by_user_id)
		VALUES ($1, $2, $3, $4, 'B 7777 LIN', 'Pengemudi Uji', 'Saksi Uji', NOW(), 1, 1, 'HANDED_OVER', $5::uuid)
		RETURNING id::text`, manifestNumber, companyID, outletID, vendorID, userID).Scan(&manifestID); err != nil {
		t.Fatalf("buat manifest: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO waste.waste_manifest_items
		(waste_manifest_id, clinical_waste_log_id, weight_kilogram, container_count)
		VALUES ($1::uuid, $2::uuid, 1, 1)`, manifestID, logID); err != nil {
		t.Fatalf("buat rincian manifest: %v", err)
	}

	svc := New(repository.New(pool))
	fromWriteOff, err := svc.Lineage(ctx, domain.LineageFilter{DocumentType: "STOCK_WRITE_OFF", DocumentID: wofID})
	if err != nil {
		t.Fatalf("telusuri alur dari pemusnahan: %v", err)
	}
	if fromWriteOff.Root.DocumentType != "STOCK_WRITE_OFF" || fromWriteOff.Root.DocumentNumber != wofNumber {
		t.Fatalf("akar alur harus pemusnahan %s, dapat %+v", wofNumber, fromWriteOff.Root)
	}
	foundManifest := false
	for _, node := range fromWriteOff.Nodes {
		if node.DocumentType == "WASTE_MANIFEST" && node.DocumentID == manifestID {
			foundManifest = true
			break
		}
	}
	if !foundManifest {
		t.Fatal("alur pemusnahan harus terhubung ke manifest pengangkutan B3")
	}

	fromManifest, err := svc.Lineage(ctx, domain.LineageFilter{DocumentType: "WASTE_MANIFEST", DocumentID: manifestID})
	if err != nil {
		t.Fatalf("telusuri alur dari manifest: %v", err)
	}
	foundWriteOff := false
	for _, node := range fromManifest.Nodes {
		if node.DocumentType == "STOCK_WRITE_OFF" && node.DocumentID == wofID {
			foundWriteOff = true
			break
		}
	}
	if !foundWriteOff {
		t.Fatal("alur manifest harus terhubung balik ke pemusnahan stok")
	}

	search, err := svc.SearchDocuments(ctx, wofNumber, 20)
	if err != nil {
		t.Fatalf("cari dokumen alur: %v", err)
	}
	if len(search) == 0 || search[0].DocumentType != "STOCK_WRITE_OFF" {
		t.Fatalf("pencarian dokumen harus menemukan pemusnahan %s, dapat %+v", wofNumber, search)
	}
	manifestSearch, err := svc.SearchDocuments(ctx, manifestNumber, 20)
	if err != nil {
		t.Fatalf("cari manifest pada pencarian dokumen: %v", err)
	}
	foundManifestSearch := false
	for _, row := range manifestSearch {
		if row.DocumentType == "WASTE_MANIFEST" && row.DocumentID == manifestID {
			foundManifestSearch = true
			break
		}
	}
	if !foundManifestSearch {
		t.Fatal("pencarian dokumen harus menemukan manifest pengangkutan B3")
	}
}
