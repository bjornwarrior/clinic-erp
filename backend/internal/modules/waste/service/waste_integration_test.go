package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/modules/waste/repository"
)

func ptr(value string) *string { return &value }

func wasteTestDB(t *testing.T) *pgxpool.Pool {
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

type wasteFixture struct {
	UserID        string
	OutletID      int
	CompanyID     int
	ProductID     int
	ProductName   string
	UnitID        int
	UnitCode      string
	BatchID       string
	BatchNumber   string
	WasteTypeID   int
	WasteTypeCode string
	VendorID      int
}

type wasteHarness struct {
	pool  *pgxpool.Pool
	svc   *Service
	fix   wasteFixture
	stamp string

	stockExisted       bool
	prevStockQty       string
	prevStockReserved  string
	prevProductFlagged bool
	prevProductType    *int
	prevVendorFlagged  bool
	prevVendorLicense  *string
	ownedProduct       bool
}

func newWasteHarness(t *testing.T) *wasteHarness {
	t.Helper()
	pool := wasteTestDB(t)
	ctx := context.Background()
	h := &wasteHarness{
		pool:  pool,
		svc:   New(repository.New(pool)),
		stamp: fmt.Sprintf("%d", time.Now().UnixNano()),
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users WHERE username = 'superadmin' LIMIT 1`).Scan(&h.fix.UserID); err != nil {
		if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&h.fix.UserID); err != nil {
			t.Fatalf("cari pengguna: %v", err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT o.id, o.company_id FROM master.outlets o
		WHERE o.is_active = true ORDER BY o.id LIMIT 1`).Scan(&h.fix.OutletID, &h.fix.CompanyID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	// Buat produk khusus per harness agar saldo product_stocks tidak bertabrakan
	// dengan paket uji lain yang berjalan paralel dan memakai produk pertama.
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&h.fix.UnitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}
	h.fix.ProductName = "Produk Uji Pemusnahan " + h.stamp
	if err := pool.QueryRow(ctx, `INSERT INTO master.products
		(sku, name, unit_id, product_type, is_active, is_tracked_batch, requires_empty_container_return)
		VALUES ($1, $2, $3, 'RETAIL', true, true, false)
		RETURNING id`,
		"TST-WOF-"+h.stamp, h.fix.ProductName, h.fix.UnitID).Scan(&h.fix.ProductID); err != nil {
		t.Fatalf("buat produk uji: %v", err)
	}
	h.ownedProduct = true
	if err := pool.QueryRow(ctx, `SELECT code FROM master.units WHERE id = $1`, h.fix.UnitID).Scan(&h.fix.UnitCode); err != nil {
		t.Fatalf("baca kode satuan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, vendor_code FROM master.vendors
		WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&h.fix.VendorID, new(string)); err != nil {
		t.Fatalf("cari pemasok: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_hazardous_waste_transporter, environmental_license_number
		FROM master.vendors WHERE id = $1`, h.fix.VendorID).
		Scan(&h.prevVendorFlagged, &h.prevVendorLicense); err != nil {
		t.Fatalf("baca flag transporter: %v", err)
	}

	// Jenis limbah farmasi dipakai sebagai default.
	h.fix.WasteTypeCode = "A337-2"
	if err := pool.QueryRow(ctx, `INSERT INTO master.waste_types
		(code, name, waste_class, hazard_classification, max_storage_days, default_unit_code, is_active)
		VALUES ($1, 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'B3', 'PHARMACEUTICAL', 90, 'KG', true)
		ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, h.fix.WasteTypeCode).Scan(&h.fix.WasteTypeID); err != nil {
		t.Fatalf("siapkan jenis limbah: %v", err)
	}

	// Ambil snapshot saldo cabang agar cleanup dapat memulihkan keadaan awal.
	err := pool.QueryRow(ctx, `SELECT quantity::text, reserved_quantity::text FROM inventory.product_stocks
		WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&h.prevStockQty, &h.prevStockReserved)
	if err == nil {
		h.stockExisted = true
	} else {
		if _, err := pool.Exec(ctx, `INSERT INTO inventory.product_stocks
			(item_type, product_id, outlet_id, location_code, quantity, reserved_quantity)
			VALUES ('PRODUCT', $1, $2, 'MAIN', 0, 0)`, h.fix.ProductID, h.fix.OutletID); err != nil {
			t.Fatalf("buat saldo cabang uji: %v", err)
		}
		h.fix.UnitCode = ""
		h.prevStockQty = "0"
		h.prevStockReserved = "0"
	}

	h.fix.BatchNumber = "BT-WOF-" + h.stamp
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, product_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('PRODUCT', $1, $2, CURRENT_DATE + INTERVAL '30 days', 10, true)
		RETURNING id::text`, h.fix.ProductID, h.fix.BatchNumber).Scan(&h.fix.BatchID); err != nil {
		t.Fatalf("buat batch uji: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
		VALUES ($1::uuid, $2, 10, 10)`, h.fix.BatchID, h.fix.OutletID); err != nil {
		t.Fatalf("buat stok batch uji: %v", err)
	}
	// Dua lapisan valuasi untuk menguji konsumsi FIFO: 4 @ 100.000 lalu 6 @ 150.000.
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, product_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method, received_at)
		VALUES ('PRODUCT', $1, $2, $3::uuid, 4, 100000, 'FIFO', NOW() - INTERVAL '2 days'),
		       ('PRODUCT', $1, $2, $3::uuid, 6, 150000, 'FIFO', NOW() - INTERVAL '1 day')`,
		h.fix.ProductID, h.fix.OutletID, h.fix.BatchID); err != nil {
		t.Fatalf("buat lapisan valuasi: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inventory.product_stocks
		SET quantity = quantity + 10, updated_at = NOW()
		WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID); err != nil {
		t.Fatalf("tambah saldo cabang uji: %v", err)
	}

	t.Cleanup(func() { h.cleanup(t) })
	return h
}

func (h *wasteHarness) plateNumber() string {
	suffix := h.stamp
	if len(suffix) > 8 {
		suffix = suffix[len(suffix)-8:]
	}
	return "B UJI-" + suffix
}

func (h *wasteHarness) cleanup(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	plate := h.plateNumber()
	wofSub := `SELECT id FROM waste.stock_write_offs WHERE reason_notes LIKE '%' || $1 || '%'`
	manifestSub := `SELECT id FROM waste.waste_manifests WHERE vehicle_plate_number = $2`
	logSub := `SELECT id FROM waste.clinical_waste_logs WHERE notes LIKE '%' || $1 || '%'
		OR (source_type = 'STOCK_WRITE_OFF' AND source_document_id IN (` + wofSub + `))`
	rekSub := `SELECT id FROM waste.empty_container_reconciliations WHERE discrepancy_notes LIKE '%' || $1 || '%'`

	journalRows, journalErr := h.pool.Query(ctx, `SELECT id::text FROM accounting.journal_entries
		WHERE source_document_type = 'STOCK_WRITE_OFF' AND source_document_id IN (`+wofSub+`)`, h.stamp)
	if journalErr == nil {
		var journalIDs []string
		for journalRows.Next() {
			var id string
			if journalRows.Scan(&id) == nil {
				journalIDs = append(journalIDs, id)
			}
		}
		journalRows.Close()
		if len(journalIDs) > 0 {
			_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id = ANY($1::uuid[])`, journalIDs)
			_, _ = h.pool.Exec(ctx, `UPDATE accounting.journal_entries SET reversal_of_entry_id = NULL WHERE reversal_of_entry_id = ANY($1::uuid[])`, journalIDs)
			_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.accounting_audit_logs WHERE entity_type = 'JOURNAL_ENTRY' AND entity_id = ANY($1::text[])`, journalIDs)
			_, _ = h.pool.Exec(ctx, `DELETE FROM accounting.journal_entries WHERE id = ANY($1::uuid[])`, journalIDs)
		}
	}
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.waste_audit_logs WHERE entity_id IN (`+wofSub+`)
		OR entity_id IN (`+manifestSub+`) OR entity_id IN (`+logSub+`) OR entity_id IN (`+rekSub+`)`, h.stamp, plate)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.waste_manifest_items WHERE waste_manifest_id IN (`+manifestSub+`)`, h.stamp, plate)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.waste_manifests WHERE vehicle_plate_number = $1`, plate)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE id IN (
		SELECT stock_movement_id FROM inventory.stock_movement_details WHERE batch_id = $1::uuid)`, h.fix.BatchID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE source_document_id IN (`+wofSub+`)`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE movement_number LIKE 'TST-REC-%'`)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.clinical_waste_logs WHERE ID IN (`+logSub+`)`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id IN (`+wofSub+`)`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_reservations WHERE source_id IN (`+wofSub+`)`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.stock_write_offs WHERE id IN (`+wofSub+`)`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM waste.empty_container_reconciliations WHERE discrepancy_notes LIKE '%' || $1 || '%'`, h.stamp)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.valuation_layers WHERE batch_id = $1::uuid`, h.fix.BatchID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.batch_stocks WHERE batch_id = $1::uuid`, h.fix.BatchID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_batches WHERE id = $1::uuid`, h.fix.BatchID)
	if h.stockExisted {
		_, _ = h.pool.Exec(ctx, `UPDATE inventory.product_stocks
			SET quantity = $3::numeric, reserved_quantity = $4::numeric, updated_at = NOW()
			WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
			h.fix.ProductID, h.fix.OutletID, h.prevStockQty, h.prevStockReserved)
	} else {
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.product_stocks
			WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
			h.fix.ProductID, h.fix.OutletID)
	}
	if h.ownedProduct {
		_, _ = h.pool.Exec(ctx, `DELETE FROM master.products WHERE id = $1`, h.fix.ProductID)
	} else {
		_, _ = h.pool.Exec(ctx, `UPDATE master.products
			SET requires_empty_container_return = $2, default_waste_type_id = $3, updated_at = NOW()
			WHERE id = $1`, h.fix.ProductID, h.prevProductFlagged, h.prevProductType)
	}
	_, _ = h.pool.Exec(ctx, `UPDATE master.vendors
		SET is_hazardous_waste_transporter = $2, environmental_license_number = $3, updated_at = NOW()
		WHERE id = $1`, h.fix.VendorID, h.prevVendorFlagged, h.prevVendorLicense)
}

func (h *wasteHarness) writeOffInput(quantity string) domain.StockWriteOffInput {
	productID := h.fix.ProductID
	return domain.StockWriteOffInput{
		OutletID:       h.fix.OutletID,
		WriteOffReason: "EXPIRED",
		ReasonNotes:    "Uji integrasi pemusnahan stok " + h.stamp,
		Items: []domain.StockWriteOffItemInput{{
			ItemType:           "PRODUCT",
			ProductID:          &productID,
			UnitID:             h.fix.UnitID,
			BatchID:            h.fix.BatchID,
			WasteTypeID:        &h.fix.WasteTypeID,
			QuantityWrittenOff: decimal.RequireFromString(quantity),
			EstimatedWeight:    decimal.RequireFromString("0.7500"),
		}},
	}
}

func TestWriteOffLifecycleLocksRealATPAndConsumesFIFOValuation(t *testing.T) {
	h := newWasteHarness(t)
	ctx := context.Background()

	batchOptions, err := h.svc.BatchOptions(ctx, h.fix.OutletID, h.fix.BatchNumber, 15)
	if err != nil {
		t.Fatalf("cari batch pemusnahan: %v", err)
	}
	if len(batchOptions) != 1 {
		t.Fatalf("harus menemukan 1 batch uji, dapat %d", len(batchOptions))
	}
	if batchOptions[0].AvailableQuantity.String() != "10" {
		t.Fatalf("Real ATP awal harus 10, dapat %s", batchOptions[0].AvailableQuantity)
	}
	if batchOptions[0].UnitCostOfGoodsSold.String() != "130000" {
		t.Fatalf("HPP rata-rata batch harus 130000, dapat %s", batchOptions[0].UnitCostOfGoodsSold)
	}

	wofID, err := h.svc.CreateWriteOff(ctx, h.writeOffInput("5"), h.fix.UserID)
	if err != nil {
		t.Fatalf("buat draf pemusnahan: %v", err)
	}
	claim, err := h.svc.GetWriteOff(ctx, wofID)
	if err != nil {
		t.Fatalf("ambil pemusnahan: %v", err)
	}
	if claim.Status != "DRAFT" {
		t.Fatalf("status draf harus DRAFT, dapat %s", claim.Status)
	}
	if claim.TotalLoss.String() != "650000" {
		t.Fatalf("estimasi kerugian harus 650000 (5 x 130000), dapat %s", claim.TotalLoss)
	}
	if len(claim.Items) != 1 || claim.Items[0].BatchNumber != h.fix.BatchNumber {
		t.Fatalf("rincian pemusnahan tidak sesuai: %+v", claim.Items)
	}

	if err := h.svc.SubmitWriteOff(ctx, wofID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan pemusnahan: %v", err)
	}
	claim, err = h.svc.GetWriteOff(ctx, wofID)
	if err != nil {
		t.Fatalf("ambil pemusnahan setelah ajukan: %v", err)
	}
	if claim.Status != "SUBMITTED" || claim.Items[0].StockReservationID == nil {
		t.Fatalf("status harus SUBMITTED dengan reservasi aktif, dapat %s (%v)", claim.Status, claim.Items[0].StockReservationID)
	}

	var reservationStatus, reservationQty string
	if err := h.pool.QueryRow(ctx, `SELECT status, quantity::text FROM inventory.stock_reservations WHERE id = $1::uuid`,
		*claim.Items[0].StockReservationID).Scan(&reservationStatus, &reservationQty); err != nil {
		t.Fatalf("baca reservasi: %v", err)
	}
	if reservationStatus != "ACTIVE" || reservationQty != "5.0000" {
		t.Fatalf("reservasi harus ACTIVE 5, dapat %s %s", reservationStatus, reservationQty)
	}

	batchOptions, err = h.svc.BatchOptions(ctx, h.fix.OutletID, h.fix.BatchNumber, 15)
	if err != nil {
		t.Fatalf("cari batch setelah ajukan: %v", err)
	}
	if batchOptions[0].AvailableQuantity.String() != "5" || batchOptions[0].ReservedQuantity.String() != "5" {
		t.Fatalf("Real ATP harus turun menjadi 5 dan terkunci 5, dapat ATP=%s terkunci=%s",
			batchOptions[0].AvailableQuantity, batchOptions[0].ReservedQuantity)
	}
	if err := h.svc.SubmitWriteOff(ctx, wofID, h.fix.UserID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("pengajuan ulang harus ErrInvalidState, dapat %v", err)
	}

	if err := h.svc.ApproveWriteOff(ctx, wofID, h.fix.UserID); err != nil {
		t.Fatalf("setujui pemusnahan: %v", err)
	}
	claim, err = h.svc.GetWriteOff(ctx, wofID)
	if err != nil {
		t.Fatalf("ambil pemusnahan setelah setujui: %v", err)
	}
	if claim.Status != "APPROVED" {
		t.Fatalf("status harus APPROVED, dapat %s", claim.Status)
	}
	if claim.TotalLoss.String() != "550000" {
		t.Fatalf("kerugian final harus 550000 (FIFO 4x100.000 + 1x150.000), dapat %s", claim.TotalLoss)
	}
	var wofDebitAcc, wofCreditAcc, wofDebit, wofCredit string
	if err := h.pool.QueryRow(ctx, `SELECT da.account_code, ca.account_code, dl.debit_amount::text, cl.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines dl ON dl.journal_entry_id = je.id AND dl.debit_amount > 0
		JOIN master.chart_of_accounts da ON da.id = dl.account_id
		JOIN accounting.journal_entry_lines cl ON cl.journal_entry_id = je.id AND cl.credit_amount > 0
		JOIN master.chart_of_accounts ca ON ca.id = cl.account_id
		WHERE je.source_document_type = 'STOCK_WRITE_OFF' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'WRITE_OFF_APPROVE'`, wofID).Scan(&wofDebitAcc, &wofCreditAcc, &wofDebit, &wofCredit); err != nil {
		t.Fatalf("baca jurnal pemusnahan: %v", err)
	}
	if wofDebitAcc != "5100" || wofCreditAcc != "1101" || wofDebit != "550000.0000" || wofCredit != "550000.0000" {
		t.Fatalf("jurnal pemusnahan salah: debit %s %s, kredit %s %s", wofDebitAcc, wofDebit, wofCreditAcc, wofCredit)
	}

	var batchQty string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.batch_stocks WHERE batch_id = $1::uuid AND outlet_id = $2`,
		h.fix.BatchID, h.fix.OutletID).Scan(&batchQty); err != nil {
		t.Fatalf("baca saldo batch: %v", err)
	}
	if batchQty != "5.0000" {
		t.Fatalf("saldo batch harus terpotong menjadi 5, dapat %s", batchQty)
	}

	var reserved, available string
	if err := h.pool.QueryRow(ctx, `SELECT reserved_quantity::text, (quantity - reserved_quantity)::text
		FROM inventory.product_stocks WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&reserved, &available); err != nil {
		t.Fatalf("baca saldo cabang: %v", err)
	}
	prevQty := decimal.RequireFromString(h.prevStockQty)
	prevReserved := decimal.RequireFromString(h.prevStockReserved)
	if decimal.RequireFromString(reserved).String() != prevReserved.String() {
		t.Fatalf("reservasi cabang harus kembali ke %s, dapat %s", prevReserved, reserved)
	}
	expectedAvailable := prevQty.Add(decimal.NewFromInt(5))
	if decimal.RequireFromString(available).String() != expectedAvailable.String() {
		t.Fatalf("saldo tersedia cabang harus %s setelah pemusnahan, dapat %s", expectedAvailable, available)
	}

	var remainingLayers string
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_remaining), 0)::text FROM inventory.valuation_layers
		WHERE batch_id = $1::uuid AND outlet_id = $2`, h.fix.BatchID, h.fix.OutletID).Scan(&remainingLayers); err != nil {
		t.Fatalf("baca lapisan valuasi: %v", err)
	}
	if remainingLayers != "5.0000" {
		t.Fatalf("sisa lapisan valuasi harus 5, dapat %s", remainingLayers)
	}

	var movementType, movementRef, detailQty, detailCost string
	if err := h.pool.QueryRow(ctx, `SELECT m.movement_type, m.reference_number, d.quantity::text, d.unit_cost::text
		FROM inventory.stock_movements m
		JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
		WHERE m.source_document_id = $1::uuid AND m.movement_type = 'WASTE'`, wofID).
		Scan(&movementType, &movementRef, &detailQty, &detailCost); err != nil {
		t.Fatalf("baca mutasi WASTE: %v", err)
	}
	if movementRef != claim.WriteOffNumber ||
		decimal.RequireFromString(detailQty).String() != "5" ||
		decimal.RequireFromString(detailCost).String() != "110000" {
		t.Fatalf("mutasi WASTE tidak sesuai: ref=%s qty=%s cost=%s", movementRef, detailQty, detailCost)
	}

	var logCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM waste.clinical_waste_logs
		WHERE source_type = 'STOCK_WRITE_OFF' AND source_document_id = $1::uuid`, wofID).Scan(&logCount); err != nil {
		t.Fatalf("cek timbulan otomatis: %v", err)
	}
	if logCount != 1 {
		t.Fatalf("persetujuan harus membuat 1 timbulan TPS otomatis, dapat %d", logCount)
	}

	audit, err := h.svc.ListAuditLogs(ctx, domain.AuditLogFilter{
		OutletID:   &h.fix.OutletID,
		EntityType: "STOCK_WRITE_OFF",
		Search:     h.fix.BatchNumber,
		Page:       1,
		Limit:      20,
	})
	if err != nil {
		t.Fatalf("baca audit limbah: %v", err)
	}
	if audit.Total == 0 {
		t.Fatal("audit pemusnahan dengan metadata batch harus tersimpan")
	}
	foundBatchMeta := false
	for _, row := range audit.Items {
		if row.BatchNumber != nil && *row.BatchNumber == h.fix.BatchNumber {
			foundBatchMeta = true
			break
		}
	}
	if !foundBatchMeta {
		t.Fatal("audit persetujuan harus memuat metadata batch_number")
	}
}

func TestWriteOffRejectReleasesReservationAndRequiresReason(t *testing.T) {
	h := newWasteHarness(t)
	ctx := context.Background()

	wofID, err := h.svc.CreateWriteOff(ctx, h.writeOffInput("3"), h.fix.UserID)
	if err != nil {
		t.Fatalf("buat draf pemusnahan: %v", err)
	}
	if err := h.svc.SubmitWriteOff(ctx, wofID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan pemusnahan: %v", err)
	}
	claim, err := h.svc.GetWriteOff(ctx, wofID)
	if err != nil {
		t.Fatalf("ambil pemusnahan: %v", err)
	}
	reservationID := *claim.Items[0].StockReservationID

	if err := h.svc.RejectWriteOff(ctx, wofID, h.fix.UserID, "   "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("penolakan tanpa alasan harus ErrInvalidInput, dapat %v", err)
	}

	if err := h.svc.RejectWriteOff(ctx, wofID, h.fix.UserID, "Salah pilih batch, stok masih layak pakai."); err != nil {
		t.Fatalf("tolak pemusnahan: %v", err)
	}
	claim, err = h.svc.GetWriteOff(ctx, wofID)
	if err != nil {
		t.Fatalf("ambil pemusnahan setelah tolak: %v", err)
	}
	if claim.Status != "REJECTED" || claim.RejectionReason == nil {
		t.Fatalf("status harus REJECTED dengan alasan, dapat %s", claim.Status)
	}

	var reservationStatus string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM inventory.stock_reservations WHERE id = $1::uuid`,
		reservationID).Scan(&reservationStatus); err != nil {
		t.Fatalf("baca reservasi: %v", err)
	}
	if reservationStatus != "RELEASED" {
		t.Fatalf("reservasi harus RELEASED, dapat %s", reservationStatus)
	}

	var batchQty, reserved string
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.batch_stocks WHERE batch_id = $1::uuid AND outlet_id = $2`,
		h.fix.BatchID, h.fix.OutletID).Scan(&batchQty); err != nil {
		t.Fatalf("baca saldo batch: %v", err)
	}
	if batchQty != "10.0000" {
		t.Fatalf("penolakan tidak boleh memotong saldo batch, dapat %s", batchQty)
	}
	if err := h.pool.QueryRow(ctx, `SELECT reserved_quantity::text FROM inventory.product_stocks
		WHERE item_type = 'PRODUCT' AND product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&reserved); err != nil {
		t.Fatalf("baca saldo cabang: %v", err)
	}
	prevReserved := decimal.RequireFromString(h.prevStockReserved)
	if decimal.RequireFromString(reserved).String() != prevReserved.String() {
		t.Fatalf("kunci cabang harus kembali ke %s, dapat %s", prevReserved, reserved)
	}
}

func TestClinicalWasteLogAndManifestStateTransitions(t *testing.T) {
	h := newWasteHarness(t)
	ctx := context.Background()

	if _, err := h.pool.Exec(ctx, `UPDATE master.vendors
		SET is_hazardous_waste_transporter = true, environmental_license_number = 'KLHK-UJI-' || $2, updated_at = NOW()
		WHERE id = $1`, h.fix.VendorID, h.stamp); err != nil {
		t.Fatalf("tandai transporter B3: %v", err)
	}

	logID, err := h.svc.CreateClinicalLog(ctx, domain.ClinicalWasteLogInput{
		OutletID:       h.fix.OutletID,
		WasteTypeID:    h.fix.WasteTypeID,
		SourceType:     "MANUAL_TPS_ENTRY",
		WeightKilogram: decimal.RequireFromString("2.5000"),
		ContainerCount: 2,
		ContainerType:  "SAFETY_BOX",
		Notes:          ptr("Uji timbulan TPS " + h.stamp),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat timbulan TPS: %v", err)
	}
	logRow, err := h.svc.GetClinicalLog(ctx, logID)
	if err != nil {
		t.Fatalf("ambil timbulan TPS: %v", err)
	}
	if logRow.Status != "STORED_IN_TPS" || logRow.DaysRemaining <= 0 {
		t.Fatalf("timbulan harus tersimpan di TPS dengan hitung mundur, dapat %s (%d hari)", logRow.Status, logRow.DaysRemaining)
	}

	available, err := h.svc.AvailableLogs(ctx, h.fix.OutletID)
	if err != nil {
		t.Fatalf("ambil timbulan siap angkut: %v", err)
	}
	found := false
	for _, row := range available {
		if row.ID == logID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("timbulan baru harus tersedia untuk manifest")
	}

	manifestID, err := h.svc.CreateManifest(ctx, domain.WasteManifestInput{
		OutletID:            h.fix.OutletID,
		TransporterVendorID: h.fix.VendorID,
		VehiclePlateNumber:  h.plateNumber(),
		DriverName:          "Pengemudi Uji",
		InternalWitnessName: "Apoteker Uji",
		ClinicalWasteLogIDs: []string{logID},
		Notes:               ptr("Manifest uji " + h.stamp),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("buat manifest B3: %v", err)
	}
	manifest, err := h.svc.GetManifest(ctx, manifestID)
	if err != nil {
		t.Fatalf("ambil manifest B3: %v", err)
	}
	if manifest.Status != "DRAFT" || manifest.TotalWeightKilogram.String() != "2.5" || len(manifest.Items) != 1 {
		t.Fatalf("manifest draf tidak sesuai: status=%s berat=%s items=%d", manifest.Status, manifest.TotalWeightKilogram, len(manifest.Items))
	}
	logRow, err = h.svc.GetClinicalLog(ctx, logID)
	if err != nil {
		t.Fatalf("ambil timbulan setelah manifest: %v", err)
	}
	if logRow.Status != "SCHEDULED_FOR_PICKUP" {
		t.Fatalf("timbulan harus SCHEDULED_FOR_PICKUP, dapat %s", logRow.Status)
	}

	if err := h.svc.HandoverManifest(ctx, manifestID, domain.WasteManifestHandoverInput{
		FestronikManifestNumber: ptr("FESTRONIK-UJI-" + h.stamp),
		VehiclePlateNumber:      h.plateNumber(),
		DriverName:              "Pengemudi Uji",
		InternalWitnessName:     "Apoteker Uji",
	}, h.fix.UserID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("serah terima tanpa foto harus ErrInvalidInput, dapat %v", err)
	}
	if err := h.svc.HandoverManifest(ctx, manifestID, domain.WasteManifestHandoverInput{
		FestronikManifestNumber: ptr("FESTRONIK-UJI-" + h.stamp),
		VehiclePlateNumber:      h.plateNumber(),
		DriverName:              "Pengemudi Uji",
		InternalWitnessName:     "Apoteker Uji",
		HandoverPhotoURL:        ptr("https://storage.example.test/handover-" + h.stamp + ".jpg"),
	}, h.fix.UserID); err != nil {
		t.Fatalf("catat serah terima: %v", err)
	}
	manifest, err = h.svc.GetManifest(ctx, manifestID)
	if err != nil {
		t.Fatalf("ambil manifest setelah serah terima: %v", err)
	}
	if manifest.Status != "HANDED_OVER" {
		t.Fatalf("status manifest harus HANDED_OVER, dapat %s", manifest.Status)
	}
	logRow, err = h.svc.GetClinicalLog(ctx, logID)
	if err != nil {
		t.Fatalf("ambil timbulan setelah serah terima: %v", err)
	}
	if logRow.Status != "HANDED_OVER" {
		t.Fatalf("timbulan harus HANDED_OVER, dapat %s", logRow.Status)
	}

	if err := h.svc.CertifyManifest(ctx, manifestID, domain.WasteManifestCertifyInput{
		DestructionCertificateNumber: "CERT-UJI-" + h.stamp,
	}, h.fix.UserID); err != nil {
		t.Fatalf("catat sertifikat pemusnahan: %v", err)
	}
	manifest, err = h.svc.GetManifest(ctx, manifestID)
	if err != nil {
		t.Fatalf("ambil manifest setelah sertifikat: %v", err)
	}
	if manifest.Status != "CERTIFIED_DESTROYED" {
		t.Fatalf("status manifest harus CERTIFIED_DESTROYED, dapat %s", manifest.Status)
	}
	logRow, err = h.svc.GetClinicalLog(ctx, logID)
	if err != nil {
		t.Fatalf("ambil timbulan setelah sertifikat: %v", err)
	}
	if logRow.Status != "CERTIFIED_DESTROYED" {
		t.Fatalf("timbulan harus CERTIFIED_DESTROYED, dapat %s", logRow.Status)
	}
}

func TestEmptyContainerReconciliationComputesExpectedAndRequiresNotes(t *testing.T) {
	h := newWasteHarness(t)
	ctx := context.Background()

	if _, err := h.pool.Exec(ctx, `UPDATE master.products
		SET requires_empty_container_return = true,
		    default_waste_type_id = (SELECT id FROM master.waste_types WHERE code = 'B104d'),
		    updated_at = NOW()
		WHERE id = $1`, h.fix.ProductID); err != nil {
		t.Fatalf("tandai produk wajib kembali kemasan: %v", err)
	}
	today := time.Now().Format("2006-01-02")
	movementID := "00000000-0000-0000-0000-000000000000"
	movementNumber := "TST-REC-" + h.stamp
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, outlet_id, movement_type, created_by_user_id, posted_at)
		VALUES ($1, $2, 'SALE', $3::uuid, NOW()) RETURNING id::text`,
		movementNumber, h.fix.OutletID, h.fix.UserID).Scan(&movementID); err != nil {
		t.Fatalf("buat mutasi pemakaian: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, product_id, quantity, batch_id)
		VALUES ($1::uuid, 'PRODUCT', $2, 4, $3::uuid)`,
		movementID, h.fix.ProductID, h.fix.BatchID); err != nil {
		t.Fatalf("buat rincian pemakaian: %v", err)
	}

	preview, err := h.svc.PreviewExpectedConsumption(ctx, domain.EmptyContainerReconciliationInput{
		OutletID:        h.fix.OutletID,
		ItemType:        "PRODUCT",
		ProductID:       &h.fix.ProductID,
		PeriodStartDate: today,
		PeriodEndDate:   today,
	})
	if err != nil {
		t.Fatalf("hitung pemakaian seharusnya: %v", err)
	}
	if preview.ExpectedConsumedQuantity.String() != "4" {
		t.Fatalf("pemakaian seharusnya harus 4, dapat %s", preview.ExpectedConsumedQuantity)
	}

	input := domain.EmptyContainerReconciliationInput{
		OutletID:                 h.fix.OutletID,
		ReconciliationDate:       today,
		PeriodStartDate:          today,
		PeriodEndDate:            today,
		ItemType:                 "PRODUCT",
		ProductID:                &h.fix.ProductID,
		UnitID:                   h.fix.UnitID,
		ExpectedConsumedQuantity: decimal.RequireFromString("4"),
		ReturnedEmptyQuantity:    decimal.RequireFromString("3"),
	}
	if _, err := h.svc.CreateReconciliation(ctx, input, h.fix.UserID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("rekonsiliasi berselisih tanpa catatan harus ErrInvalidInput, dapat %v", err)
	}

	input.DiscrepancyNotes = ptr("Satu vial pecah saat penanganan dan dicatat pada berita acara insiden " + h.stamp)
	rekID, err := h.svc.CreateReconciliation(ctx, input, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat rekonsiliasi vial: %v", err)
	}
	row, err := h.svc.GetReconciliation(ctx, rekID)
	if err != nil {
		t.Fatalf("ambil rekonsiliasi vial: %v", err)
	}
	if row.ExpectedConsumedQuantity.String() != "4" || row.VarianceQuantity.String() != "1" {
		t.Fatalf("rekonsiliasi harus mencatat seharusnya 4 dan selisih 1, dapat %s/%s",
			row.ExpectedConsumedQuantity, row.VarianceQuantity)
	}
}
