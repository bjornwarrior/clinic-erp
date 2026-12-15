package service

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	lineagedomain "github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	lineagerepository "github.com/username/project-erp/backend/internal/modules/supplychain/repository"
	lineageservice "github.com/username/project-erp/backend/internal/modules/supplychain/service"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

// TestStockOpnameDamageAndExpiryCreateWriteOff verifies the opname pipeline:
// a split physical count (good/damaged/expired) only opens an adjustment when
// the total differs, auto-creates one SUBMITTED write-off per reason, locks the
// Real ATP, quarantines a fully damaged batch, and exposes lineage.
func TestStockOpnameDamageAndExpiryCreateWriteOff(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users WHERE username = 'superadmin' LIMIT 1`).Scan(&userID); err != nil {
		if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&userID); err != nil {
			t.Fatalf("cari pengguna: %v", err)
		}
	}
	var outletID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&outletID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	var unitID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}

	var ingredientID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.ingredients
		(code, name, ingredient_type, unit_id, weight_gram, is_active)
		VALUES ($1, $2, 'DISPOSABLE', $3, 100, true) RETURNING id`,
		"E2E-OPN-"+stamp, "Bahan Uji Opname "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji: %v", err)
	}
	batchNumber := "BT-OPN-" + stamp
	var batchID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, ingredient_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('INGREDIENT', $1, $2, CURRENT_DATE + INTERVAL '45 days', 20, true)
		RETURNING id::text`, ingredientID, batchNumber).Scan(&batchID); err != nil {
		t.Fatalf("buat batch uji: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity)
		VALUES ($1::uuid, $2, 20)`, batchID, outletID); err != nil {
		t.Fatalf("saldo batch uji: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.product_stocks
		(item_type, ingredient_id, outlet_id, location_code, quantity, reserved_quantity)
		VALUES ('INGREDIENT', $1, $2, 'MAIN', 20, 0)`, ingredientID, outletID); err != nil {
		t.Fatalf("saldo bahan uji: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
		VALUES ('INGREDIENT', $1, $2, $3::uuid, 20, 5000, 'FIFO')`, ingredientID, outletID, batchID); err != nil {
		t.Fatalf("lapisan valuasi uji: %v", err)
	}
	var categoryID string
	if err := pool.QueryRow(ctx, `INSERT INTO waste.waste_categories
		(category_code, category_name, hazard_classification, max_storage_days, default_unit_code, is_active)
		VALUES ('A337-2', 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'PHARMACEUTICAL', 90, 'KG', true)
		ON CONFLICT (category_code) DO UPDATE SET category_name = EXCLUDED.category_name
		RETURNING id::text`).Scan(&categoryID); err != nil {
		t.Fatalf("siapkan kategori limbah: %v", err)
	}

	var countID string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		var wofIDs []string
		rows, err := pool.Query(cleanupCtx, `SELECT id::text FROM waste.stock_write_offs
			WHERE source_type = 'STOCK_OPNAME' AND source_document_id = $1::uuid`, countID)
		if err == nil {
			for rows.Next() {
				var id string
				if rows.Scan(&id) == nil {
					wofIDs = append(wofIDs, id)
				}
			}
			rows.Close()
		}
		for _, wofID := range wofIDs {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_manifest_items WHERE stock_write_off_id = $1::uuid`, wofID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.clinical_waste_logs WHERE source_document_id = $1::uuid`, wofID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_audit_logs WHERE entity_id = $1::uuid`, wofID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid`, wofID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_offs WHERE id = $1::uuid`, wofID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_reservations WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_adjustment_items
			WHERE stock_adjustment_id IN (SELECT id FROM inventory.stock_adjustments WHERE stock_count_id = $1::uuid)`, countID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_adjustments WHERE stock_count_id = $1::uuid`, countID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, countID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_counts WHERE id = $1::uuid`, countID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.valuation_layers WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.batch_stocks WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.product_stocks WHERE ingredient_id = $1`, ingredientID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.item_batches WHERE id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM master.ingredients WHERE id = $1`, ingredientID)
	})

	wasteSvc := wasteservice.New(wasterepository.New(pool))
	invSvc := New(inventoryrepository.New(pool), wasteSvc)

	count, err := invSvc.CreateStockCount(ctx, inventorydomain.StockCountCreateRequest{
		OutletID:      &outletID,
		CountType:     "FULL",
		ScheduledDate: time.Now().Format("2006-01-02"),
		ItemType:      "INGREDIENT",
	}, userID, nil)
	if err != nil {
		t.Fatalf("buat sesi opname: %v", err)
	}
	countID = count.ID
	var targetItem inventorydomain.StockCountItem
	for _, item := range count.Items {
		if item.BatchID != nil && *item.BatchID == batchID {
			targetItem = item
			break
		}
	}
	if targetItem.ID == "" {
		t.Fatalf("batch uji tidak muncul pada snapshot opname")
	}
	if targetItem.GoodQuantity != 20 || targetItem.DamagedQuantity != 0 || targetItem.ExpiredQuantity != 0 {
		t.Fatalf("snapshot awal harus good=20, dapat good=%v damaged=%v expired=%v",
			targetItem.GoodQuantity, targetItem.DamagedQuantity, targetItem.ExpiredQuantity)
	}

	updated, err := invSvc.UpdateStockCountItems(ctx, countID, inventorydomain.StockCountUpdateRequest{
		Items: []inventorydomain.StockCountItemUpdate{{
			ID:              targetItem.ID,
			GoodQuantity:    0,
			DamagedQuantity: 17,
			ExpiredQuantity: 2,
		}},
	}, userID)
	if err != nil {
		t.Fatalf("simpan hitung fisik terpisah: %v", err)
	}
	if updated.Items[0].PhysicalQty == 0 {
		t.Fatalf("total fisik harus dihitung dari good+damaged+expired")
	}

	submitted, err := invSvc.SubmitStockCount(ctx, countID, userID)
	if err != nil {
		t.Fatalf("finalisasi opname: %v", err)
	}
	if submitted.Status != "DIFFERENCE_FOUND" {
		t.Fatalf("status opname harus DIFFERENCE_FOUND, dapat %s", submitted.Status)
	}
	if len(submitted.WriteOffs) != 2 {
		t.Fatalf("opname harus membuat 2 dokumen pemusnahan, dapat %d", len(submitted.WriteOffs))
	}

	expected := map[string]decimal.Decimal{
		"DAMAGED_IN_STORAGE": decimal.NewFromInt(17),
		"EXPIRED":            decimal.NewFromInt(2),
	}
	for _, wof := range submitted.WriteOffs {
		want, ok := expected[wof.WriteOffReason]
		if !ok {
			t.Fatalf("alasan pemusnahan tidak terduga: %s", wof.WriteOffReason)
		}
		var deducts bool
		var sourceType, status string
		var sourceID string
		var quantity string
		if err := pool.QueryRow(ctx, `SELECT deducts_inventory, source_type, status, source_document_id::text,
			(SELECT quantity_written_off::text FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid LIMIT 1)
			FROM waste.stock_write_offs WHERE id = $1::uuid`, wof.ID).
			Scan(&deducts, &sourceType, &status, &sourceID, &quantity); err != nil {
			t.Fatalf("baca pemusnahan %s: %v", wof.WriteOffNumber, err)
		}
		if !deducts {
			t.Fatalf("pemusnahan opname harus memotong stok")
		}
		if sourceType != "STOCK_OPNAME" || sourceID != countID {
			t.Fatalf("sumber pemusnahan harus STOCK_OPNAME/%s, dapat %s/%s", countID, sourceType, sourceID)
		}
		if status != "SUBMITTED" {
			t.Fatalf("pemusnahan harus SUBMITTED, dapat %s", status)
		}
		if parsed := decimal.RequireFromString(quantity); !parsed.Equal(want) {
			t.Fatalf("kuantitas %s harus %s, dapat %s", wof.WriteOffReason, want, parsed)
		}
	}

	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM inventory.item_batches WHERE id = $1::uuid`, batchID).Scan(&active); err != nil {
		t.Fatalf("baca status batch: %v", err)
	}
	if active {
		t.Fatalf("batch yang seluruhnya rusak/kedaluwarsa harus dikarantina (is_active=false)")
	}
	var reserved string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity), 0)::text FROM inventory.stock_reservations
		WHERE batch_id = $1::uuid AND status = 'ACTIVE'`, batchID).Scan(&reserved); err != nil {
		t.Fatalf("baca reservasi: %v", err)
	}
	if decimal.RequireFromString(reserved).LessThan(decimal.NewFromInt(19)) {
		t.Fatalf("seluruh temuan (19) harus terkunci reservasi, dapat %s", reserved)
	}

	lineageSvc := lineageservice.New(lineagerepository.New(pool))
	graph, err := lineageSvc.Lineage(ctx, lineagedomain.LineageFilter{DocumentType: "STOCK_OPNAME", DocumentID: countID})
	if err != nil {
		t.Fatalf("lineage opname: %v", err)
	}
	linked := 0
	for _, node := range graph.Nodes {
		if node.DocumentType == "STOCK_WRITE_OFF" {
			linked++
		}
	}
	if linked != 2 {
		t.Fatalf("lineage opname harus menautkan 2 pemusnahan, dapat %d", linked)
	}
}
