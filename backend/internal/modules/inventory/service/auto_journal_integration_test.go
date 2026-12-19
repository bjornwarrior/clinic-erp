package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

func deleteInventoryJournals(t *testing.T, pool *pgxpool.Pool, sourceIDs ...string) {
	t.Helper()
	ctx := context.Background()
	ids := make([]string, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		id = strings.TrimSpace(id)
		if id != "" && id != "00000000-0000-0000-0000-000000000000" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	rows, err := pool.Query(ctx, `SELECT id::text FROM accounting.journal_entries WHERE source_document_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return
	}
	var journalIDs []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			journalIDs = append(journalIDs, id)
		}
	}
	rows.Close()
	if len(journalIDs) == 0 {
		return
	}
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id = ANY($1::uuid[])`, journalIDs)
	_, _ = pool.Exec(ctx, `UPDATE accounting.journal_entries SET reversal_of_entry_id = NULL WHERE reversal_of_entry_id = ANY($1::uuid[])`, journalIDs)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.accounting_audit_logs WHERE entity_type = 'JOURNAL_ENTRY' AND entity_id = ANY($1::text[])`, journalIDs)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entries WHERE id = ANY($1::uuid[])`, journalIDs)
}

// TestStockTransferCompleteAutoJournal proves an internal transfer moving
// PRODUCT/INGREDIENT stock between outlets posts STOCK_TRANSFER_COMPLETE only
// when COMPLETED, debiting destination inventory and crediting source
// inventory with identical totals so the company-wide net is zero.
func TestStockTransferCompleteAutoJournal(t *testing.T) {
	pool := inventoryTestDB(t)
	ctx := context.Background()
	svc := New(repository.New(pool))
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())

	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	var sourceOutlet, targetOutlet int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&sourceOutlet); err != nil {
		t.Fatalf("cari cabang asal: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, sourceOutlet).Scan(&targetOutlet); err != nil {
		t.Fatalf("cari cabang tujuan: %v", err)
	}
	var unitID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}
	var ingredientID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.ingredients
		(code, name, ingredient_type, unit_id, weight_gram, is_active)
		VALUES ($1, $2, 'DISPOSABLE', $3, 100, true) RETURNING id`,
		"E2E-TRF-"+stamp, "Bahan Uji Transfer "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji transfer: %v", err)
	}
	var batchID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, ingredient_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('INGREDIENT', $1, $2, CURRENT_DATE + INTERVAL '60 days', 10, true)
		RETURNING id::text`, ingredientID, "BT-TRF-"+stamp).Scan(&batchID); err != nil {
		t.Fatalf("buat batch transfer: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
		VALUES ($1::uuid, $2, 10, 10)`, batchID, sourceOutlet); err != nil {
		t.Fatalf("saldo batch asal: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.product_stocks
		(item_type, ingredient_id, outlet_id, location_code, quantity, reserved_quantity)
		VALUES ('INGREDIENT', $1, $2, 'MAIN', 10, 0)`, ingredientID, sourceOutlet); err != nil {
		t.Fatalf("saldo bahan asal: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
		VALUES ('INGREDIENT', $1, $2, $3::uuid, 10, 5000, 'FIFO')`, ingredientID, sourceOutlet, batchID); err != nil {
		t.Fatalf("lapisan valuasi transfer: %v", err)
	}
	var transferID, transferNumber string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		deleteInventoryJournals(t, pool, transferID)
		if transferNumber != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_movements WHERE reference_number = $1`, transferNumber)
		}
		if transferID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_reservations WHERE source_id = $1::uuid`, transferID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.valuation_layers WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.batch_stocks WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.product_stocks WHERE ingredient_id = $1`, ingredientID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.item_batches WHERE id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM master.ingredients WHERE id = $1`, ingredientID)
	})

	transfer, err := svc.CreateTransfer(ctx, domain.TransferCreateRequest{
		SourceOutletID: &sourceOutlet,
		TargetOutletID: targetOutlet,
		Notes:          strPtr("Uji transfer bahan " + stamp),
		Items: []domain.TransferItemRequest{{
			ItemType:     "INGREDIENT",
			IngredientID: &ingredientID,
			Quantity:     4,
			BatchID:      &batchID,
		}},
	}, userID, nil)
	if err != nil {
		t.Fatalf("buat transfer bahan: %v", err)
	}
	transferID = transfer.ID
	transferNumber = transfer.TransferNumber
	itemID := transfer.Items[0].ID
	if _, err := svc.ApproveTransfer(ctx, transferID, userID); err != nil {
		t.Fatalf("setujui transfer bahan: %v", err)
	}
	if _, err := svc.ShipTransfer(ctx, transferID, domain.TransferShipRequest{
		Items: []domain.TransferShipItem{{ID: itemID, QuantitySent: 4}},
	}, userID); err != nil {
		t.Fatalf("kirim transfer bahan: %v", err)
	}
	// Partial receipt must not post the completion journal yet.
	if _, err := svc.ReceiveTransfer(ctx, transferID, domain.TransferReceiveRequest{
		Items: []domain.TransferReceiveItem{{ID: itemID, QuantityReceived: 2}},
	}, userID); err != nil {
		t.Fatalf("terima sebagian transfer bahan: %v", err)
	}
	var partialCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE source_document_type = 'STOCK_TRANSFER' AND source_document_id = $1::uuid`, transferID).Scan(&partialCount); err != nil {
		t.Fatalf("hitung jurnal transfer parsial: %v", err)
	}
	if partialCount != 0 {
		t.Fatalf("transfer belum selesai tidak boleh menjurnal, dapat %d", partialCount)
	}
	if _, err := svc.ReceiveTransfer(ctx, transferID, domain.TransferReceiveRequest{
		Items: []domain.TransferReceiveItem{{ID: itemID, QuantityReceived: 2}},
	}, userID); err != nil {
		t.Fatalf("terima pelunasan transfer bahan: %v", err)
	}

	rows, err := pool.Query(ctx, `SELECT coa.account_code, l.debit_amount::text, l.credit_amount::text, l.outlet_id
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'STOCK_TRANSFER' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'STOCK_TRANSFER_COMPLETE'`, transferID)
	if err != nil {
		t.Fatalf("baca jurnal transfer: %v", err)
	}
	defer rows.Close()
	debitFound, creditFound := false, false
	for rows.Next() {
		var code, debit, credit string
		var outletID *int
		if err := rows.Scan(&code, &debit, &credit, &outletID); err != nil {
			t.Fatalf("scan jurnal transfer: %v", err)
		}
		if code != "1102" || outletID == nil {
			t.Fatalf("baris jurnal transfer harus akun 1102 dengan cabang, dapat %s/%v", code, outletID)
		}
		if debit == "20000.0000" && credit == "0.0000" && *outletID == targetOutlet {
			debitFound = true
		}
		if credit == "20000.0000" && debit == "0.0000" && *outletID == sourceOutlet {
			creditFound = true
		}
	}
	if !debitFound || !creditFound {
		t.Fatalf("jurnal transfer harus debit 1102 tujuan dan kredit 1102 asal sebesar 20000 (debit=%v kredit=%v)", debitFound, creditFound)
	}
}
