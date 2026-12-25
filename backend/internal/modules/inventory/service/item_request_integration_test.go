package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

type itemRequestFixture struct {
	UserID       string
	OutletID     int
	CentralID    int
	DepartmentID int
	ProductID    int
	SubstituteID int
	UnitID       int
}

func newItemRequestHarness(t *testing.T) (*Service, *pgxpool.Pool, itemRequestFixture) {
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

	var f itemRequestFixture
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&f.UserID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND is_central_warehouse = false ORDER BY id LIMIT 1`).Scan(&f.OutletID); err != nil {
		t.Fatalf("cari cabang peminta: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND is_central_warehouse = true ORDER BY id LIMIT 1`).Scan(&f.CentralID); err != nil {
		t.Fatalf("cari gudang pusat: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.DepartmentID); err != nil {
		t.Fatalf("cari departemen: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE is_active = true ORDER BY id LIMIT 1`).
		Scan(&f.ProductID, &f.UnitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.products WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, f.ProductID).
		Scan(&f.SubstituteID); err != nil {
		t.Fatalf("cari produk substitusi: %v", err)
	}
	return New(repository.New(pool)), pool, f
}

// TestItemRequestTriageSubstitutionAndRouting memverifikasi alur triage
// permintaan barang: substitusi item wajib tercatat, sebagian dipenuhi lewat
// transfer stok antar-cabang dan sisanya melalui permintaan pembelian otomatis,
// hingga status berubah menjadi selesai dipenuhi.
func TestItemRequestTriageSubstitutionAndRouting(t *testing.T) {
	svc, pool, f := newItemRequestHarness(t)
	ctx := context.Background()

	created, err := svc.CreateItemRequest(ctx, domain.ItemRequestInput{
		RequestingOutletID:     f.OutletID,
		RequestingDepartmentID: f.DepartmentID,
		Purpose:                "OUTLET_REPLENISHMENT",
		Urgency:                "URGENT",
		Items: []domain.ItemRequestItemInput{{
			ItemType:  "PRODUCT",
			ProductID: &f.ProductID,
			UnitID:    f.UnitID,
			Quantity:  decimal.NewFromInt(10),
		}},
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("buat permintaan barang: %v", err)
	}
	requestID := created.ID
	lineID := created.Items[0].ID
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id IN (SELECT id FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid)`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id IN (SELECT id FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid)`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id IN (SELECT id FROM inventory.stock_transfers WHERE notes LIKE $1)`, "%"+created.ItemRequestNumber+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE notes LIKE $1`, "%"+created.ItemRequestNumber+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid OR entity_id IN (SELECT id FROM inventory.stock_transfers WHERE notes LIKE $2)`, requestID, "%"+created.ItemRequestNumber+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, requestID)
	})

	if err := svc.SubmitItemRequest(ctx, requestID, f.UserID); err != nil {
		t.Fatalf("ajukan permintaan: %v", err)
	}
	if err := svc.ValidateItemRequest(ctx, requestID, f.UserID); err != nil {
		t.Fatalf("validasi permintaan: %v", err)
	}
	if err := svc.ApproveItemRequest(ctx, requestID, f.UserID); err != nil {
		t.Fatalf("setujui permintaan: %v", err)
	}

	triage, err := svc.ListTriageLines(ctx, domain.TriageFilter{Search: created.ItemRequestNumber, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("baca triage: %v", err)
	}
	if len(triage.Items) != 1 {
		t.Fatalf("triage harus memuat 1 baris, dapat %d", len(triage.Items))
	}

	// Pemenuhan pertama: 4 unit dengan produk substitusi melalui transfer stok.
	substituteReason := "Stok produk asli kosong, dipenuhi merek setara"
	first, err := svc.FulfillItemRequest(ctx, requestID, domain.FulfillInput{
		Allocations: []domain.FulfillAllocationInput{{
			ItemRequestItemID:  lineID,
			Channel:            "STOCK_TRANSFER",
			Quantity:           decimal.NewFromInt(4),
			SourceOutletID:     &f.CentralID,
			FulfilledItemType:  "PRODUCT",
			FulfilledProductID: &f.SubstituteID,
			UnitID:             f.UnitID,
			SubstitutionReason: &substituteReason,
		}},
	}, f.UserID)
	if err != nil {
		t.Fatalf("penuhi via transfer: %v", err)
	}
	// Triage membuat alokasi (transfer) tetapi belum ada barang yang dikirim,
	// sehingga status yang benar adalah PROCESSING, bukan PARTIALLY_FULFILLED.
	if first.Status != "PROCESSING" {
		t.Fatalf("status setelah triage sebagian harus PROCESSING, dapat %s", first.Status)
	}
	if len(first.Fulfillments) != 1 {
		t.Fatalf("harus ada 1 catatan pemenuhan, dapat %d", len(first.Fulfillments))
	}
	fulfillment := first.Fulfillments[0]
	if !fulfillment.IsSubstituted {
		t.Fatal("pemenuhan dengan produk berbeda harus ditandai substitusi")
	}
	if fulfillment.SubstitutionReason == nil || *fulfillment.SubstitutionReason != substituteReason {
		t.Fatalf("alasan substitusi harus tersimpan, dapat %v", fulfillment.SubstitutionReason)
	}
	if fulfillment.StockTransferNumber == nil || *fulfillment.StockTransferNumber == "" {
		t.Fatal("transfer stok otomatis harus dibuat dengan nomor valid")
	}

	// Pemenuhan kedua: sisa 6 unit melalui permintaan pembelian otomatis.
	second, err := svc.FulfillItemRequest(ctx, requestID, domain.FulfillInput{
		Allocations: []domain.FulfillAllocationInput{{
			ItemRequestItemID:  lineID,
			Channel:            "PURCHASE_REQUEST",
			Quantity:           decimal.NewFromInt(6),
			FulfilledItemType:  "PRODUCT",
			FulfilledProductID: &f.ProductID,
			UnitID:             f.UnitID,
		}},
	}, f.UserID)
	if err != nil {
		t.Fatalf("penuhi via permintaan pembelian: %v", err)
	}
	// Seluruh kuantitas sudah dialokasikan namun belum ada pengiriman fisik.
	if second.Status != "PROCESSING" {
		t.Fatalf("status setelah seluruh kuantitas dialokasikan harus PROCESSING, dapat %s", second.Status)
	}
	var purchaseNumber string
	if err := pool.QueryRow(ctx, `SELECT purchase_request_number FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid`, requestID).
		Scan(&purchaseNumber); err != nil {
		t.Fatalf("permintaan pembelian otomatis tidak terbentuk: %v", err)
	}
	if purchaseNumber == "" {
		t.Fatal("nomor permintaan pembelian otomatis harus terisi")
	}
	if purchaseNumber == "" || len(second.Fulfillments) != 2 {
		t.Fatalf("total catatan pemenuhan harus 2, dapat %d", len(second.Fulfillments))
	}

	// Baris tetap muncul di triage sampai barang fisik diterima di cabang peminta,
	// dengan perhitungan sisa kebutuhan riil = diminta - diterima baik.
	remaining, err := svc.ListTriageLines(ctx, domain.TriageFilter{Search: created.ItemRequestNumber, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("baca triage akhir: %v", err)
	}
	if len(remaining.Items) != 1 {
		t.Fatalf("triage harus tetap memuat 1 baris sampai diterima fisik, dapat %d baris", len(remaining.Items))
	}
	line := remaining.Items[0]
	if line.QuantityProcessed.String() != "10" || line.BelumDiproses.String() != "0" || line.SisaKebutuhan.String() != "10" {
		t.Fatalf("perhitungan triage salah: diproses=%s belum=%s sisa=%s", line.QuantityProcessed, line.BelumDiproses, line.SisaKebutuhan)
	}
	if line.QuantityTransferred.String() != "4" || line.QuantityPurchased.String() != "6" || !line.QuantityRemaining.IsZero() {
		t.Fatalf("pemisahan IT/PR salah: transfer=%s beli=%s kapasitas=%s", line.QuantityTransferred, line.QuantityPurchased, line.QuantityRemaining)
	}

	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, requestID).
		Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit: %v", err)
	}
	if auditCount == 0 {
		t.Fatal("perubahan status permintaan barang wajib meninggalkan jejak audit")
	}
}
