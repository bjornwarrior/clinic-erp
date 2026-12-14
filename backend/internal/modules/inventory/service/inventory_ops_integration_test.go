package service

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

func inventoryTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

func pickStockItem(t *testing.T, pool *pgxpool.Pool) (itemType string, itemID, outletID int) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT ps.item_type, COALESCE(ps.product_id, ps.ingredient_id), ps.outlet_id
		FROM inventory.product_stocks ps
		WHERE ps.location_code = 'MAIN' AND ps.is_active = true AND ps.available_quantity >= 1
		ORDER BY ps.quantity DESC LIMIT 20`)
	if err != nil {
		t.Fatalf("gagal mencari item stok: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&itemType, &itemID, &outletID); err != nil {
			t.Fatalf("scan item stok: %v", err)
		}
		return itemType, itemID, outletID
	}
	t.Fatal("tidak ada saldo stok aktif untuk pengujian")
	return "", 0, 0
}

func pickUserID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("gagal mencari pengguna: %v", err)
	}
	return id
}

// TestInventorySprint32ReservationLifecycle verifies that a manual lock raises
// reserved_quantity (lowering Real ATP) and that releasing it restores the
// balance exactly. The test removes its own rows afterwards.
func TestInventorySprint32ReservationLifecycle(t *testing.T) {
	pool := inventoryTestDB(t)
	ctx := context.Background()
	repo := repository.New(pool)
	svc := New(repo)

	itemType, itemID, outletID := pickStockItem(t, pool)
	actor := pickUserID(t, pool)

	readReserved := func() float64 {
		col := "product_id"
		if itemType == "INGREDIENT" {
			col = "ingredient_id"
		}
		var reserved float64
		if err := pool.QueryRow(ctx, `SELECT reserved_quantity::float8 FROM inventory.product_stocks
			WHERE outlet_id = $1 AND location_code = 'MAIN' AND `+col+` = $2`, outletID, itemID).Scan(&reserved); err != nil {
			t.Fatalf("baca reserved_quantity: %v", err)
		}
		return reserved
	}

	before := readReserved()
	ref := "UJI-S32-" + time.Now().Format("20060102150405.000000")
	productID, ingredientID := (*int)(nil), (*int)(nil)
	if itemType == "PRODUCT" {
		productID = &itemID
	} else {
		ingredientID = &itemID
	}

	res, err := svc.CreateReservation(ctx, domain.ReservationCreateRequest{
		ItemType:        itemType,
		ProductID:       productID,
		IngredientID:    ingredientID,
		OutletID:        &outletID,
		Quantity:        1,
		ReservationType: "HOLD",
		SourceType:      "MANUAL",
		ReferenceNumber: &ref,
	}, actor, &outletID)
	if err != nil {
		t.Fatalf("buat reservasi gagal: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM inventory.stock_reservations WHERE id = $1::uuid`, res.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, res.ID)
	})

	if res.ExpiresAt == nil {
		t.Fatal("reservasi HOLD seharusnya memiliki batas waktu otomatis")
	}
	if res.Status != "ACTIVE" || res.ReferenceNumber == nil || *res.ReferenceNumber != ref {
		t.Fatalf("reservasi tidak sesuai: %+v", res)
	}
	if after := readReserved(); math.Abs(after-(before+1)) > 1e-6 {
		t.Fatalf("reserved_quantity seharusnya %.4f, dapat %.4f", before+1, after)
	}
	atp, err := repo.EffectiveATP(ctx, nil, itemType, itemID, outletID)
	if err != nil {
		t.Fatalf("hitung ATP: %v", err)
	}
	if atp < 0 {
		t.Fatalf("ATP tidak boleh negatif: %.4f", atp)
	}

	if err := svc.ReleaseReservation(ctx, res.ID, "Pengujian", actor); err != nil {
		t.Fatalf("lepas reservasi gagal: %v", err)
	}
	if after := readReserved(); math.Abs(after-before) > 1e-6 {
		t.Fatalf("reserved_quantity seharusnya kembali %.4f, dapat %.4f", before, after)
	}
}

// TestInventorySprint32FIFOAndIdempotency uses a rollback transaction so no
// balances are persisted while still exercising the real SQL paths.
func TestInventorySprint32FIFOAndIdempotency(t *testing.T) {
	pool := inventoryTestDB(t)
	ctx := context.Background()
	repo := repository.New(pool)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("buka transaksi: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	itemType, itemID, outletID := pickStockItem(t, pool)
	productID, ingredientID := (*int)(nil), (*int)(nil)
	if itemType == "PRODUCT" {
		productID = &itemID
	} else {
		ingredientID = &itemID
	}

	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)
	// Zero any backfilled layers for this item so only the two test layers below
	// participate in the FIFO calculation (the whole transaction is rolled back).
	if _, err := tx.Exec(ctx, `UPDATE inventory.valuation_layers SET quantity_remaining = 0
		WHERE outlet_id = $1 AND COALESCE(product_id, ingredient_id) = $2`, outletID, itemID); err != nil {
		t.Fatalf("bersihkan layer lama: %v", err)
	}
	if err := repo.InsertValuationLayer(ctx, tx, itemType, productID, ingredientID, outletID, nil, 2, 100, "FIFO", &older); err != nil {
		t.Fatalf("insert layer lama: %v", err)
	}
	if err := repo.InsertValuationLayer(ctx, tx, itemType, productID, ingredientID, outletID, nil, 2, 200, "FIFO", &newer); err != nil {
		t.Fatalf("insert layer baru: %v", err)
	}
	cost, err := repo.ConsumeValuationLayers(ctx, tx, itemType, itemID, outletID, 3, "FIFO")
	if err != nil {
		t.Fatalf("konsumsi layer: %v", err)
	}
	expected := (2*100.0 + 1*200.0) / 3.0
	if math.Abs(cost-expected) > 0.01 {
		t.Fatalf("HPP FIFO seharusnya %.4f, dapat %.4f", expected, cost)
	}

	syncBatch := "UJI-SYNC-" + time.Now().Format("20060102150405.000000")
	sourceID := uuid.NewString()
	fresh, err := repo.InsertSyncDelta(ctx, tx, syncBatch, sourceID, itemType, productID, ingredientID, outletID, 1, "ADJUSTMENT", nil)
	if err != nil || !fresh {
		t.Fatalf("delta pertama seharusnya baru: fresh=%v err=%v", fresh, err)
	}
	fresh, err = repo.InsertSyncDelta(ctx, tx, syncBatch, sourceID, itemType, productID, ingredientID, outletID, 1, "ADJUSTMENT", nil)
	if err != nil {
		t.Fatalf("delta kedua error: %v", err)
	}
	if fresh {
		t.Fatal("delta kedua seharusnya terdeteksi ALREADY_APPLIED")
	}
}

func TestDefaultReservationExpiry(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"HOLD":      2 * time.Hour,
		"ORDER":     2 * time.Hour,
		"TREATMENT": 24 * time.Hour,
		"TRANSFER":  48 * time.Hour,
	}
	for kind, want := range cases {
		got := defaultReservationExpiry(kind, now)
		if got == nil || !got.Equal(now.Add(want)) {
			t.Fatalf("kedaluwarsa %s seharusnya %v, dapat %v", kind, now.Add(want), got)
		}
	}
	if defaultReservationExpiry("MANUAL", now) != nil {
		t.Fatal("MANUAL tanpa input seharusnya tanpa batas waktu")
	}
}

func TestDeterministicSourceID(t *testing.T) {
	a := deterministicSourceID("batch-1", "SALE", "PRODUCT", 7)
	b := deterministicSourceID("batch-1", "SALE", "PRODUCT", 7)
	c := deterministicSourceID("batch-1", "SALE", "PRODUCT", 8)
	if a != b {
		t.Fatal("source id deterministik harus stabil")
	}
	if a == c {
		t.Fatal("source id harus berbeda untuk item berbeda")
	}
}
