package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

// TestStockTransferLandedCostFreight proves freight on a delivery shipment
// linked to a stock transfer is capitalized into the destination valuation
// layer and included in STOCK_TRANSFER_COMPLETE so inventory and GL stay equal.
func TestStockTransferLandedCostFreight(t *testing.T) {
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
	var companyID int
	if err := pool.QueryRow(ctx, `SELECT company_id FROM master.outlets WHERE id = $1`, targetOutlet).Scan(&companyID); err != nil {
		t.Fatalf("cari perusahaan cabang tujuan: %v", err)
	}
	var courierID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.couriers ORDER BY id LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("cari kurir: %v", err)
	}
	var unitID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}
	var ingredientID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.ingredients
		(code, name, ingredient_type, unit_id, weight_gram, is_active)
		VALUES ($1, $2, 'DISPOSABLE', $3, 100, true) RETURNING id`,
		"E2E-TRFL-"+stamp, "Bahan Uji Landed Transfer "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji: %v", err)
	}
	var batchID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, ingredient_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('INGREDIENT', $1, $2, CURRENT_DATE + INTERVAL '60 days', 10, true)
		RETURNING id::text`, ingredientID, "BT-TRFL-"+stamp).Scan(&batchID); err != nil {
		t.Fatalf("buat batch uji: %v", err)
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
		t.Fatalf("lapisan valuasi asal: %v", err)
	}
	var transferID, transferNumber, shipmentID string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		deleteInventoryJournals(t, pool, transferID)
		if shipmentID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.freight_costs WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
		}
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
		Notes:          strPtr("Uji landed cost transfer " + stamp),
		Items: []domain.TransferItemRequest{{
			ItemType:     "INGREDIENT",
			IngredientID: &ingredientID,
			Quantity:     4,
			BatchID:      &batchID,
		}},
	}, userID, nil)
	if err != nil {
		t.Fatalf("buat transfer: %v", err)
	}
	transferID = transfer.ID
	transferNumber = transfer.TransferNumber

	if err := pool.QueryRow(ctx, `INSERT INTO delivery.shipments
		(shipment_number, company_id, reference_type, reference_id, shipment_scope, courier_id,
		 source_outlet_id, target_outlet_id, origin_address, destination_address, status, created_by_user_id)
		VALUES ($1, $2, 'STOCK_TRANSFER', $3::uuid, 'INTERNAL_TRANSFER', $4, $5, $6, 'Gudang Asal', 'Gudang Tujuan', 'IN_TRANSIT', $7::uuid)
		RETURNING id::text`, "SHP-TRFL-"+stamp, companyID, transferID, courierID, sourceOutlet, targetOutlet, userID).Scan(&shipmentID); err != nil {
		t.Fatalf("buat surat jalan transfer: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO delivery.freight_costs
		(shipment_id, company_id, cost_type, amount, payment_bearer, payment_status)
		VALUES ($1::uuid, $2, 'BASE_FREIGHT', 4000, 'BUYER', 'UNPAID')`, shipmentID, companyID); err != nil {
		t.Fatalf("catat ongkos kirim transfer: %v", err)
	}

	itemID := transfer.Items[0].ID
	if _, err := svc.ApproveTransfer(ctx, transferID, userID); err != nil {
		t.Fatalf("setujui transfer: %v", err)
	}
	if _, err := svc.ShipTransfer(ctx, transferID, domain.TransferShipRequest{
		Items: []domain.TransferShipItem{{ID: itemID, QuantitySent: 4}},
	}, userID); err != nil {
		t.Fatalf("kirim transfer: %v", err)
	}
	if _, err := svc.ReceiveTransfer(ctx, transferID, domain.TransferReceiveRequest{
		Items: []domain.TransferReceiveItem{{ID: itemID, QuantityReceived: 4}},
	}, userID); err != nil {
		t.Fatalf("terima transfer: %v", err)
	}

	var layerQty, layerCost string
	if err := pool.QueryRow(ctx, `SELECT quantity_remaining::text, unit_cost::text
		FROM inventory.valuation_layers
		WHERE batch_id = $1::uuid AND outlet_id = $2`, batchID, targetOutlet).Scan(&layerQty, &layerCost); err != nil {
		t.Fatalf("baca lapisan valuasi tujuan: %v", err)
	}
	if layerQty != "4.0000" || layerCost != "6000.0000" {
		t.Fatalf("lapisan valuasi tujuan harus qty 4 unit cost 6000 (5000 + freight 1000/unit), dapat qty %s cost %s", layerQty, layerCost)
	}
	var adjCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.cost_adjustments
		WHERE source_document_id = $1::uuid AND amount = 4000`, transferID).Scan(&adjCount); err != nil {
		t.Fatalf("hitung penyesuaian biaya transfer: %v", err)
	}
	if adjCount != 1 {
		t.Fatalf("harus ada 1 penyesuaian biaya ongkir transfer 4000, dapat %d", adjCount)
	}

	rows, err := pool.Query(ctx, `SELECT l.outlet_id, l.debit_amount::text, l.credit_amount::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		WHERE je.source_document_type = 'STOCK_TRANSFER' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'STOCK_TRANSFER_COMPLETE'`, transferID)
	if err != nil {
		t.Fatalf("baca jurnal transfer: %v", err)
	}
	defer rows.Close()
	var debitTarget, creditSource string
	for rows.Next() {
		var outletID int
		var debit, credit string
		if err := rows.Scan(&outletID, &debit, &credit); err != nil {
			t.Fatalf("scan jurnal transfer: %v", err)
		}
		if outletID == targetOutlet && debit == "24000.0000" && credit == "0.0000" {
			debitTarget = debit
		}
		if outletID == sourceOutlet && credit == "24000.0000" && debit == "0.0000" {
			creditSource = credit
		}
	}
	if debitTarget == "" || creditSource == "" {
		t.Fatalf("jurnal STOCK_TRANSFER_COMPLETE harus memasukkan ongkir: debit tujuan 24000 (dapat %q) dan kredit asal 24000 (dapat %q)", debitTarget, creditSource)
	}
}
