package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	purchasingdomain "github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	purchasingrepository "github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

// TestDebitNoteConsumesRemainingRejectedQuantity memastikan barang ditolak QC
// tidak dapat di-retur dua kali: nota debit fisik hanya boleh memakai sisa
// kuantitas ditolak yang belum dimusnahkan di tempat.
func TestDebitNoteConsumesRemainingRejectedQuantity(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	var companyID, outletID, unitID, vendorID int
	if err := pool.QueryRow(ctx, `SELECT o.id, o.company_id FROM master.outlets o
		WHERE o.is_active = true ORDER BY o.id LIMIT 1`).Scan(&outletID, &companyID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.vendors WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&vendorID); err != nil {
		t.Fatalf("cari pemasok: %v", err)
	}

	var ingredientID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.ingredients
		(code, name, ingredient_type, unit_id, weight_gram, is_active)
		VALUES ($1, $2, 'DISPOSABLE', $3, 100, true) RETURNING id`,
		"E2E-DNG-"+stamp, "Bahan Uji Nota Debit "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji: %v", err)
	}
	var poID, receiptID, receiptItemID string
	poNumber := "PO-E2E-DNG-" + stamp
	grnNumber := "GRN-E2E-DNG-" + stamp
	if err := pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_orders
		(purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id, status,
		 subtotal_amount, total_amount, created_by_user_id, exchange_rate)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 500000, 500000, $5::uuid, 1)
		RETURNING id::text`, poNumber, vendorID, companyID, outletID, userID).Scan(&poID); err != nil {
		t.Fatalf("buat pesanan uji: %v", err)
	}
	var poItemID string
	if err := pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_order_items
		(purchase_order_id, item_type, ingredient_id, unit_id, quantity_ordered, unit_price,
		 subtotal_amount, quantity_received, buyer_company_id)
		VALUES ($1::uuid, 'INGREDIENT', $2, $3, 10, 50000, 500000, 10, $4)
		RETURNING id::text`, poID, ingredientID, unitID, companyID).Scan(&poItemID); err != nil {
		t.Fatalf("buat baris pesanan uji: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO purchasing.goods_receipts
		(goods_receipt_number, purchase_order_id, receiver_company_id, destination_outlet_id,
		 received_by_user_id, status, received_at)
		VALUES ($1, $2::uuid, $3, $4, $5::uuid, 'RECEIVED', NOW())
		RETURNING id::text`, grnNumber, poID, companyID, outletID, userID).Scan(&receiptID); err != nil {
		t.Fatalf("buat penerimaan uji: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO purchasing.goods_receipt_items
		(goods_receipt_id, purchase_order_item_id, item_type, ingredient_id, unit_id,
		 quantity_ordered, quantity_received, quantity_accepted, quantity_rejected, rejection_reason)
		VALUES ($1::uuid, $2::uuid, 'INGREDIENT', $3, $4, 10, 10, 7, 3, 'Kemasan penyok')
		RETURNING id::text`, receiptID, poItemID, ingredientID, unitID).Scan(&receiptItemID); err != nil {
		t.Fatalf("buat baris penerimaan uji: %v", err)
	}
	var categoryID string
	if err := pool.QueryRow(ctx, `INSERT INTO waste.waste_categories
		(category_code, category_name, hazard_classification, max_storage_days, default_unit_code, is_active)
		VALUES ('A337-2', 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'PHARMACEUTICAL', 90, 'KG', true)
		ON CONFLICT (category_code) DO UPDATE SET category_name = EXCLUDED.category_name
		RETURNING id::text`).Scan(&categoryID); err != nil {
		t.Fatalf("siapkan kategori limbah: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.debit_note_items
			WHERE debit_note_id IN (SELECT id FROM purchasing.debit_notes WHERE goods_receipt_id = $1::uuid)`, receiptID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.debit_notes WHERE goods_receipt_id = $1::uuid`, receiptID)
		rows, err := pool.Query(cleanupCtx, `SELECT id::text FROM waste.stock_write_offs
			WHERE source_type = 'GOODS_RECEIPT_REJECTION' AND source_document_id = $1::uuid`, receiptID)
		if err == nil {
			var wofIDs []string
			for rows.Next() {
				var id string
				if rows.Scan(&id) == nil {
					wofIDs = append(wofIDs, id)
				}
			}
			rows.Close()
			for _, id := range wofIDs {
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_manifest_items WHERE stock_write_off_id = $1::uuid`, id)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.clinical_waste_logs WHERE source_document_id = $1::uuid`, id)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_audit_logs WHERE entity_id = $1::uuid`, id)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid`, id)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_offs WHERE id = $1::uuid`, id)
			}
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, receiptID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, poID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.goods_receipts WHERE id = $1::uuid`, receiptID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, poID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_orders WHERE id = $1::uuid`, poID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM master.ingredients WHERE id = $1`, ingredientID)
	})

	adapter := &financialIssuerAdapter{}
	wasteSvc := wasteservice.New(wasterepository.New(pool), adapter)
	purchasingSvc := New(purchasingrepository.New(pool), wasteSvc)
	adapter.svc = purchasingSvc

	// 2 of the 3 rejected units are destroyed on site, leaving exactly 1 unit.
	if _, err := purchasingSvc.DestroyOnSite(ctx, receiptID, purchasingdomain.DestroyOnSiteInput{
		SettlementScheme: "INTERNAL_LOSS",
		EvidencePhotoURL: "https://evidence.test/qc-destroy.jpg",
		Notes:            "Dua unit dimusnahkan di tempat.",
		Items: []purchasingdomain.DestroyOnSiteItemInput{{
			GoodsReceiptItemID:      receiptItemID,
			QuantityToDestroy:       decimal.NewFromInt(2),
			WasteCategoryID:         categoryID,
			EstimatedWeightKilogram: decimal.RequireFromString("0.2"),
		}},
	}, userID, nil); err != nil {
		t.Fatalf("musnahkan di tempat: %v", err)
	}

	receiptIDCopy := receiptID
	toPtr := func(v string) *string { return &v }
	base := purchasingdomain.DebitNoteInput{
		GoodsReceiptID: toPtr(receiptIDCopy),
		ReturnReason:   "DAMAGED_GOODS",
		Items: []purchasingdomain.DebitNoteItemInput{{
			ItemType:         "INGREDIENT",
			IngredientID:     &ingredientID,
			UnitID:           unitID,
			QuantityReturned: decimal.NewFromInt(2),
			UnitPrice:        decimal.NewFromInt(50000),
		}},
	}
	if _, err := purchasingSvc.CreateDebitNote(ctx, base, userID, nil); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "melebihi sisa barang ditolak") {
		t.Fatalf("retur 2 unit melebihi sisa 1 unit harus ditolak, dapat: %v", err)
	}

	base.Items[0].QuantityReturned = decimal.NewFromInt(1)
	if _, err := purchasingSvc.CreateDebitNote(ctx, base, userID, nil); err != nil {
		t.Fatalf("retur sisa 1 unit harus diterima: %v", err)
	}
	var resolved string
	if err := pool.QueryRow(ctx, `SELECT rejected_resolved_quantity::text
		FROM purchasing.goods_receipt_items WHERE id = $1::uuid`, receiptItemID).Scan(&resolved); err != nil {
		t.Fatalf("baca kuantitas terselesaikan: %v", err)
	}
	if !decimal.RequireFromString(resolved).Equal(decimal.NewFromInt(3)) {
		t.Fatalf("seluruh 3 unit ditolak harus terselesaikan, dapat %s", resolved)
	}

	// Nothing is left to return or destroy.
	if _, err := purchasingSvc.CreateDebitNote(ctx, base, userID, nil); err == nil {
		t.Fatalf("tidak boleh ada sisa barang ditolak untuk di-retur lagi")
	}
	if _, err := purchasingSvc.DestroyOnSite(ctx, receiptID, purchasingdomain.DestroyOnSiteInput{
		SettlementScheme: "INTERNAL_LOSS",
		EvidencePhotoURL: "https://evidence.test/qc-destroy-2.jpg",
		Items: []purchasingdomain.DestroyOnSiteItemInput{{
			GoodsReceiptItemID:      receiptItemID,
			QuantityToDestroy:       decimal.NewFromInt(1),
			WasteCategoryID:         categoryID,
			EstimatedWeightKilogram: decimal.RequireFromString("0.1"),
		}},
	}, userID, nil); err == nil {
		t.Fatalf("tidak boleh ada sisa barang ditolak untuk dimusnahkan lagi")
	}
}
