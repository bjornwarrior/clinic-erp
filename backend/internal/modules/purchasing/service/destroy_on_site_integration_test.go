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
	lineagedomain "github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	lineagerepository "github.com/username/project-erp/backend/internal/modules/supplychain/repository"
	lineageservice "github.com/username/project-erp/backend/internal/modules/supplychain/service"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

type financialIssuerAdapter struct {
	svc *Service
}

func (a *financialIssuerAdapter) CreateFinancialDebitNote(ctx context.Context, tx wasterepository.DBTX,
	input wastedomain.FinancialDebitNoteInput, actorID string) (wastedomain.FinancialDebitNoteResult, error) {
	return a.svc.CreateFinancialDebitNote(ctx, tx, input, actorID)
}

// TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote memastikan barang ditolak
// QC dapat dimusnahkan di tempat: kuantitas ditolak terselesaikan, pemusnahan
// non-stok dibuat, dan skema kredit finansial menerbitkan nota debit otomatis
// saat pemusnahan disetujui.
func TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote(t *testing.T) {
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
		"E2E-QC-"+stamp, "Bahan Uji Tolak QC "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji: %v", err)
	}
	var poID, poItemID, receiptID, receiptItemID string
	poNumber := "PO-E2E-" + stamp
	grnNumber := "GRN-E2E-" + stamp
	if err := pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_orders
		(purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id, status,
		 subtotal_amount, total_amount, created_by_user_id, exchange_rate)
		VALUES ($1, $2, $3, $4, 'RECEIVED', 500000, 500000, $5::uuid, 1)
		RETURNING id::text`, poNumber, vendorID, companyID, outletID, userID).Scan(&poID); err != nil {
		t.Fatalf("buat pesanan uji: %v", err)
	}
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
		VALUES ($1::uuid, $2::uuid, 'INGREDIENT', $3, $4, 10, 10, 7, 3, 'Kemasan rusak saat diterima')
		RETURNING id::text`, receiptID, poItemID, ingredientID, unitID).Scan(&receiptItemID); err != nil {
		t.Fatalf("buat baris penerimaan uji: %v", err)
	}
	var wasteTypeID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.waste_types
		(code, name, waste_class, hazard_classification, max_storage_days, default_unit_code, is_active)
		VALUES ('A337-2', 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'B3', 'PHARMACEUTICAL', 90, 'KG', true)
		ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`).Scan(&wasteTypeID); err != nil {
		t.Fatalf("siapkan jenis limbah: %v", err)
	}

	var wofID, billID string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		var debitIDs []string
		if debitRows, err := pool.Query(cleanupCtx, `SELECT id::text FROM purchasing.debit_notes WHERE goods_receipt_id = $1::uuid`, receiptID); err == nil {
			for debitRows.Next() {
				var id string
				if debitRows.Scan(&id) == nil {
					debitIDs = append(debitIDs, id)
				}
			}
			debitRows.Close()
		}
		deleteJournalsForSourceIDs(t, pool, append([]string{billID}, append(debitIDs, receiptID, poID)...)...)
		if billID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, billID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID)
		}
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
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_audit_logs WHERE entity_id = $1::text`, id)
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

	// Build the circular service wiring used in production: purchasing creates
	// write-offs, waste asks purchasing to issue financial debit notes.
	adapter := &financialIssuerAdapter{}
	wasteSvc := wasteservice.New(wasterepository.New(pool), adapter)
	purchasingSvc := New(purchasingrepository.New(pool), wasteSvc)
	adapter.svc = purchasingSvc

	// A full vendor bill must be posted before QC-rejected goods can be
	// credited back to GR/IR clearing (2100).
	billID, err = purchasingSvc.CreateVendorBill(ctx, purchasingdomain.VendorBillInput{
		VendorInvoiceNumber: "INV-E2E-DESTROY-" + stamp,
		PurchaseOrderID:     poID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      decimal.NewFromInt(500000),
		TaxAmount:           decimal.NewFromInt(55000),
		ShippingFeeAmount:   decimal.Zero,
	}, userID)
	if err != nil {
		t.Fatalf("catat faktur penuh untuk pemusnahan: %v", err)
	}

	baseInput := purchasingdomain.DestroyOnSiteInput{
		SettlementScheme: "FINANCIAL_CREDIT",
		EvidencePhotoURL: "https://evidence.test/destroy-on-site.jpg",
		Notes:            "Dimusnahkan disaksikan apoteker penanggung jawab.",
		Items: []purchasingdomain.DestroyOnSiteItemInput{{
			GoodsReceiptItemID:      receiptItemID,
			QuantityToDestroy:       decimal.NewFromInt(3),
			WasteTypeID:             wasteTypeID,
			EstimatedWeightKilogram: decimal.RequireFromString("0.3"),
		}},
	}
	over := baseInput
	over.Items = []purchasingdomain.DestroyOnSiteItemInput{{
		GoodsReceiptItemID:      receiptItemID,
		QuantityToDestroy:       decimal.NewFromInt(4),
		WasteTypeID:             wasteTypeID,
		EstimatedWeightKilogram: decimal.RequireFromString("0.4"),
	}}
	if _, err := purchasingSvc.DestroyOnSite(ctx, receiptID, over, userID, nil); err == nil {
		t.Fatalf("pemusnahan melebihi sisa barang ditolak harus gagal")
	}

	result, err := purchasingSvc.DestroyOnSite(ctx, receiptID, baseInput, userID, nil)
	if err != nil {
		t.Fatalf("musnahkan di tempat: %v", err)
	}
	wofID = result.WriteOffID
	if !strings.HasPrefix(result.WriteOffNumber, "WOF-") {
		t.Fatalf("nomor pemusnahan tidak valid: %s", result.WriteOffNumber)
	}

	var deducts bool
	var resolvedQty string
	if err := pool.QueryRow(ctx, `SELECT rejected_resolved_quantity::text FROM purchasing.goods_receipt_items
		WHERE id = $1::uuid`, receiptItemID).Scan(&resolvedQty); err != nil {
		t.Fatalf("baca kuantitas terselesaikan: %v", err)
	}
	if !decimal.RequireFromString(resolvedQty).Equal(decimal.NewFromInt(3)) {
		t.Fatalf("kuantitas ditolak terselesaikan harus 3, dapat %s", resolvedQty)
	}
	var sourceType, status, settlement, evidence string
	if err := pool.QueryRow(ctx, `SELECT deducts_inventory, source_type, status,
		COALESCE(settlement_scheme, ''), COALESCE(evidence_photo_url, '')
		FROM waste.stock_write_offs WHERE id = $1::uuid`, wofID).
		Scan(&deducts, &sourceType, &status, &settlement, &evidence); err != nil {
		t.Fatalf("baca pemusnahan: %v", err)
	}
	if deducts || sourceType != "GOODS_RECEIPT_REJECTION" || status != "SUBMITTED" ||
		settlement != "FINANCIAL_CREDIT" || evidence != baseInput.EvidencePhotoURL {
		t.Fatalf("header pemusnahan tidak sesuai: deducts=%v source=%s status=%s scheme=%s evidence=%s",
			deducts, sourceType, status, settlement, evidence)
	}
	var batchNullable *string
	if err := pool.QueryRow(ctx, `SELECT batch_id::text FROM waste.stock_write_off_items
		WHERE stock_write_off_id = $1::uuid LIMIT 1`, wofID).Scan(&batchNullable); err != nil {
		t.Fatalf("baca baris pemusnahan: %v", err)
	}
	if batchNullable != nil {
		t.Fatalf("pemusnahan non-stok harus tanpa batch")
	}

	if err := wasteSvc.ApproveWriteOff(ctx, wofID, userID); err != nil {
		t.Fatalf("setujui pemusnahan di tempat: %v", err)
	}
	var debitID, debitNumber, debitStatus string
	if err := pool.QueryRow(ctx, `SELECT id::text, debit_note_number, status FROM purchasing.debit_notes
		WHERE goods_receipt_id = $1::uuid ORDER BY created_at DESC LIMIT 1`, receiptID).
		Scan(&debitID, &debitNumber, &debitStatus); err != nil {
		t.Fatalf("nota debit finansial harus dibuat otomatis: %v", err)
	}
	if !strings.HasPrefix(debitNumber, "DN-") || debitStatus != "ISSUED_TO_VENDOR" {
		t.Fatalf("nota debit otomatis tidak valid: %s/%s", debitNumber, debitStatus)
	}
	var debitQty, dnSubtotal, dnTax, dnTotal string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(dni.quantity_returned), 0)::text,
		COALESCE(SUM(dni.subtotal_amount), 0)::text, dn.tax_amount::text, dn.total_amount::text
		FROM purchasing.debit_notes dn
		LEFT JOIN purchasing.debit_note_items dni ON dni.debit_note_id = dn.id
		WHERE dn.id = $1::uuid
		GROUP BY dn.id`, debitID).Scan(&debitQty, &dnSubtotal, &dnTax, &dnTotal); err != nil {
		t.Fatalf("baca baris nota debit: %v", err)
	}
	if !decimal.RequireFromString(debitQty).Equal(decimal.NewFromInt(3)) {
		t.Fatalf("nota debit harus mengkredit 3 unit, dapat %s", debitQty)
	}
	if !decimal.RequireFromString(dnSubtotal).Equal(decimal.NewFromInt(150000)) ||
		!decimal.RequireFromString(dnTax).Equal(decimal.NewFromInt(16500)) ||
		!decimal.RequireFromString(dnTotal).Equal(decimal.NewFromInt(166500)) {
		t.Fatalf("nilai nota debit ber-PPN proporsional salah: subtotal=%s tax=%s total=%s", dnSubtotal, dnTax, dnTotal)
	}
	var wofJournalCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE source_document_type = 'STOCK_WRITE_OFF' AND source_document_id = $1::uuid
		  AND event_type = 'WRITE_OFF_APPROVE'`, wofID).Scan(&wofJournalCount); err != nil {
		t.Fatalf("hitung jurnal pemusnahan non-stok: %v", err)
	}
	if wofJournalCount != 0 {
		t.Fatalf("pemusnahan non-stok tidak boleh menjurnal WRITE_OFF_APPROVE, dapat %d", wofJournalCount)
	}
	var dnEvent string
	if err := pool.QueryRow(ctx, `SELECT event_type FROM accounting.journal_entries
		WHERE source_document_type = 'DEBIT_NOTE' AND source_document_id = $1::uuid
		  AND event_type = 'DEBIT_NOTE_ISSUE' LIMIT 1`, debitID).Scan(&dnEvent); err != nil {
		t.Fatalf("baca header jurnal nota debit finansial: %v", err)
	}
	if dnEvent != "DEBIT_NOTE_ISSUE" {
		t.Fatalf("event jurnal nota debit salah: %s", dnEvent)
	}
	var dnAPDebit, dnGrirCredit, dnVatCredit string
	if err := pool.QueryRow(ctx, `SELECT
		COALESCE(SUM(l.debit_amount) FILTER (WHERE coa.account_code = '2000'), 0)::text,
		COALESCE(SUM(l.credit_amount) FILTER (WHERE coa.account_code = '2100'), 0)::text,
		COALESCE(SUM(l.credit_amount) FILTER (WHERE coa.account_code = '1300'), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'DEBIT_NOTE' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'DEBIT_NOTE_ISSUE'`, debitID).
		Scan(&dnAPDebit, &dnGrirCredit, &dnVatCredit); err != nil {
		t.Fatalf("baca agregat jurnal nota debit finansial: %v", err)
	}
	if dnAPDebit != "166500.0000" || dnGrirCredit != "150000.0000" || dnVatCredit != "16500.0000" {
		t.Fatalf("jurnal nota debit finansial ber-PPN salah: AP=%s GRIR=%s PPN=%s", dnAPDebit, dnGrirCredit, dnVatCredit)
	}
	var logCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM waste.clinical_waste_logs
		WHERE source_document_id = $1::uuid`, wofID).Scan(&logCount); err != nil {
		t.Fatalf("baca buku limbah: %v", err)
	}
	if logCount == 0 {
		t.Fatalf("pemusnahan di tempat harus membuat timbulan limbah")
	}

	lineageSvc := lineageservice.New(lineagerepository.New(pool))
	graph, err := lineageSvc.Lineage(ctx, lineagedomain.LineageFilter{DocumentType: "GOODS_RECEIPT", DocumentID: receiptID})
	if err != nil {
		t.Fatalf("lineage penerimaan: %v", err)
	}
	linkedWriteOff, linkedDebit := false, false
	for _, node := range graph.Nodes {
		if node.DocumentType == "STOCK_WRITE_OFF" && node.DocumentID == wofID {
			linkedWriteOff = true
		}
		if node.DocumentType == "DEBIT_NOTE" && node.DocumentID == debitID {
			linkedDebit = true
		}
	}
	if !linkedWriteOff || !linkedDebit {
		t.Fatalf("lineage penerimaan harus menautkan pemusnahan dan nota debit (wof=%v debit=%v)",
			linkedWriteOff, linkedDebit)
	}
}
