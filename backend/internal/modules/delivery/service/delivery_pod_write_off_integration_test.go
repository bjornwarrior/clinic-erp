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

	deliverydomain "github.com/username/project-erp/backend/internal/modules/delivery/domain"
	deliveryrepository "github.com/username/project-erp/backend/internal/modules/delivery/repository"
	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	lineagedomain "github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	lineagerepository "github.com/username/project-erp/backend/internal/modules/supplychain/repository"
	lineageservice "github.com/username/project-erp/backend/internal/modules/supplychain/service"
	wasterepository "github.com/username/project-erp/backend/internal/modules/waste/repository"
	wasteservice "github.com/username/project-erp/backend/internal/modules/waste/service"
)

// TestDeliveryPodDamageCreatesWriteOff menjalankan alur penuh transfer internal:
// surat jalan diberangkatkan, POD mencatat barang rusak, unit rusak tetap masuk
// stok tujuan lalu otomatis dikunci sebagai pemusnahan, dan lineage menautkan
// surat jalan ke dokumen pemusnahan.
func TestDeliveryPodDamageCreatesWriteOff(t *testing.T) {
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
	var companyID int
	var sourceOutlet, targetOutlet int
	if err := pool.QueryRow(ctx, `SELECT o.id, o.company_id FROM master.outlets o
		WHERE o.is_active = true ORDER BY o.id LIMIT 1`).Scan(&sourceOutlet, &companyID); err != nil {
		t.Fatalf("cari cabang asal: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets
		WHERE is_active = true AND id <> $1 ORDER BY id LIMIT 1`, sourceOutlet).Scan(&targetOutlet); err != nil {
		t.Fatalf("cari cabang tujuan: %v", err)
	}
	var courierID, unitID int
	if err := pool.QueryRow(ctx, `SELECT id FROM master.couriers WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("cari kurir: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units ORDER BY id LIMIT 1`).Scan(&unitID); err != nil {
		t.Fatalf("cari satuan: %v", err)
	}

	var ingredientID int
	if err := pool.QueryRow(ctx, `INSERT INTO master.ingredients
		(code, name, ingredient_type, unit_id, weight_gram, is_active)
		VALUES ($1, $2, 'DISPOSABLE', $3, 100, true) RETURNING id`,
		"E2E-POD-"+stamp, "Bahan Uji POD "+stamp, unitID).Scan(&ingredientID); err != nil {
		t.Fatalf("buat bahan uji: %v", err)
	}
	batchNumber := "BT-POD-" + stamp
	var batchID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_batches
		(item_type, ingredient_id, batch_number, expiry_date, initial_quantity, is_active)
		VALUES ('INGREDIENT', $1, $2, CURRENT_DATE + INTERVAL '60 days', 20, true)
		RETURNING id::text`, ingredientID, batchNumber).Scan(&batchID); err != nil {
		t.Fatalf("buat batch uji: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity)
		VALUES ($1::uuid, $2, 20)`, batchID, sourceOutlet); err != nil {
		t.Fatalf("saldo batch asal: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.product_stocks
		(item_type, ingredient_id, outlet_id, location_code, quantity, reserved_quantity)
		VALUES ('INGREDIENT', $1, $2, 'MAIN', 20, 0)`, ingredientID, sourceOutlet); err != nil {
		t.Fatalf("saldo bahan asal: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
		VALUES ('INGREDIENT', $1, $2, $3::uuid, 20, 5000, 'FIFO')`, ingredientID, sourceOutlet, batchID); err != nil {
		t.Fatalf("lapisan valuasi asal: %v", err)
	}

	var transferID, shipmentID string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_movements
			WHERE id IN (SELECT stock_movement_id FROM inventory.stock_movement_details WHERE batch_id = $1::uuid)`, batchID)
		if shipmentID != "" {
			var wofIDs []string
			rows, err := pool.Query(cleanupCtx, `SELECT id::text FROM waste.stock_write_offs
				WHERE source_type = 'DELIVERY_POD' AND source_document_id = $1::uuid`, shipmentID)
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
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.waste_audit_logs WHERE entity_id = $1::text`, wofID)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid`, wofID)
				_, _ = pool.Exec(cleanupCtx, `DELETE FROM waste.stock_write_offs WHERE id = $1::uuid`, wofID)
			}
			_, _ = pool.Exec(cleanupCtx, `UPDATE inventory.stock_transfers SET shipment_id = NULL WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.delivery_audit_logs WHERE entity_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.cost_allocations WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.freight_costs WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.proof_of_deliveries WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.shipment_items WHERE shipment_id = $1::uuid`, shipmentID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
		}
		if transferID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, transferID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, transferID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_reservations WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.valuation_layers WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.batch_stocks WHERE batch_id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.product_stocks WHERE ingredient_id = $1`, ingredientID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.item_batches WHERE id = $1::uuid`, batchID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM master.ingredients WHERE id = $1`, ingredientID)
	})

	wasteSvc := wasteservice.New(wasterepository.New(pool))
	invSvc := inventoryservice.New(inventoryrepository.New(pool), wasteSvc)
	deliverySvc := New(deliveryrepository.New(pool), invSvc)

	transfer, err := invSvc.CreateTransfer(ctx, inventorydomain.TransferCreateRequest{
		SourceOutletID: &sourceOutlet,
		TargetOutletID: targetOutlet,
		Status:         "REQUESTED",
		Items: []inventorydomain.TransferItemRequest{{
			ItemType:     "INGREDIENT",
			IngredientID: &ingredientID,
			Quantity:     10,
			BatchID:      &batchID,
		}},
	}, userID, nil)
	if err != nil {
		t.Fatalf("buat transfer: %v", err)
	}
	transferID = transfer.ID
	if _, err := invSvc.ApproveTransfer(ctx, transfer.ID, userID); err != nil {
		t.Fatalf("setujui transfer: %v", err)
	}
	transferDetail, err := invSvc.GetTransfer(ctx, transfer.ID)
	if err != nil {
		t.Fatalf("baca transfer: %v", err)
	}
	if len(transferDetail.Items) != 1 {
		t.Fatalf("transfer harus memiliki 1 baris")
	}

	shipmentID, err = deliverySvc.CreateShipment(ctx, deliverydomain.ShipmentInput{
		ReferenceType:      "STOCK_TRANSFER",
		ReferenceID:        transfer.ID,
		ShipmentScope:      "INTERNAL_TRANSFER",
		CourierID:          courierID,
		CompanyID:          companyID,
		SourceOutletID:     &sourceOutlet,
		TargetOutletID:     &targetOutlet,
		OriginAddress:      "Gudang Asal Uji",
		DestinationAddress: "Cabang Tujuan Uji",
		TotalPackages:      1,
		Items: []deliverydomain.ShipmentItemInput{{
			ItemType:        "INGREDIENT",
			IngredientID:    &ingredientID,
			UnitID:          unitID,
			BatchID:         &batchID,
			QuantityShipped: decimal.NewFromInt(10),
			UnitValueAmount: decimal.NewFromInt(5000),
			WeightGram:      decimal.NewFromInt(100),
		}},
	}, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan: %v", err)
	}
	if err := deliverySvc.DispatchShipment(ctx, shipmentID, userID); err != nil {
		t.Fatalf("berangkatkan surat jalan: %v", err)
	}
	shipment, err := deliverySvc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan: %v", err)
	}
	if len(shipment.Items) != 1 {
		t.Fatalf("surat jalan harus memiliki 1 baris")
	}

	missingPhoto := deliverydomain.DeliverInput{
		ReceivedByName: "Penerima Uji",
		Items: []deliverydomain.DeliverItemInput{{
			ID:               shipment.Items[0].ID,
			QuantityReceived: decimal.NewFromInt(7),
			QuantityDamaged:  decimal.NewFromInt(3),
		}},
	}
	if err := deliverySvc.DeliverShipment(ctx, shipmentID, missingPhoto, userID); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "foto bukti kerusakan") {
		t.Fatalf("POD tanpa foto kerusakan harus ditolak, dapat: %v", err)
	}

	photo := "https://evidence.test/pod-damage.jpg"
	received := shipment.Items[0].QuantityShipped.Sub(decimal.NewFromInt(3))
	input := deliverydomain.DeliverInput{
		ReceivedByName:         "Penerima Uji",
		DamageEvidencePhotoURL: &photo,
		Items: []deliverydomain.DeliverItemInput{{
			ID:               shipment.Items[0].ID,
			QuantityReceived: received,
			QuantityDamaged:  decimal.NewFromInt(3),
		}},
	}
	if err := deliverySvc.DeliverShipment(ctx, shipmentID, input, userID); err != nil {
		t.Fatalf("catat bukti terima dengan kerusakan: %v", err)
	}

	delivered, err := deliverySvc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan terkirim: %v", err)
	}
	if delivered.Status != "DELIVERED" {
		t.Fatalf("surat jalan harus DELIVERED, dapat %s", delivered.Status)
	}
	if delivered.ProofOfDelivery == nil || delivered.ProofOfDelivery.DamageEvidencePhotoURL == nil ||
		*delivered.ProofOfDelivery.DamageEvidencePhotoURL != photo {
		t.Fatalf("foto bukti kerusakan harus tersimpan pada POD")
	}
	if len(delivered.WriteOffs) != 1 {
		t.Fatalf("surat jalan harus menautkan 1 pemusnahan, dapat %d", len(delivered.WriteOffs))
	}
	wof := delivered.WriteOffs[0]

	var deducts bool
	var sourceType, sourceNumber, status string
	var wofOutlet int
	if err := pool.QueryRow(ctx, `SELECT deducts_inventory, source_type, source_document_number, status, outlet_id
		FROM waste.stock_write_offs WHERE id = $1::uuid`, wof.ID).
		Scan(&deducts, &sourceType, &sourceNumber, &status, &wofOutlet); err != nil {
		t.Fatalf("baca pemusnahan pengiriman: %v", err)
	}
	if !deducts || sourceType != "DELIVERY_POD" || status != "SUBMITTED" {
		t.Fatalf("pemusnahan harus deducting/SUBMITTED/DELIVERY_POD, dapat %v/%s/%s", deducts, sourceType, status)
	}
	if sourceNumber != delivered.ShipmentNumber {
		t.Fatalf("nomor sumber harus %s, dapat %s", delivered.ShipmentNumber, sourceNumber)
	}
	if wofOutlet != targetOutlet {
		t.Fatalf("pemusnahan harus dibuat di cabang tujuan %d, dapat %d", targetOutlet, wofOutlet)
	}

	var stockQty, stockReserved, stockAvailable string
	if err := pool.QueryRow(ctx, `SELECT quantity::text, reserved_quantity::text, available_quantity::text
		FROM inventory.product_stocks WHERE ingredient_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		ingredientID, targetOutlet).Scan(&stockQty, &stockReserved, &stockAvailable); err != nil {
		t.Fatalf("baca saldo tujuan: %v", err)
	}
	if !decimal.RequireFromString(stockQty).Equal(decimal.NewFromInt(10)) {
		t.Fatalf("10 unit (baik + rusak) harus masuk stok tujuan, dapat %s", stockQty)
	}
	if !decimal.RequireFromString(stockReserved).Equal(decimal.NewFromInt(3)) {
		t.Fatalf("3 unit rusak harus terkunci reservasi, dapat %s", stockReserved)
	}
	if !decimal.RequireFromString(stockAvailable).Equal(decimal.NewFromInt(7)) {
		t.Fatalf("Real ATP tujuan hanya untuk unit baik (7), dapat %s", stockAvailable)
	}

	var wasteWeightBefore string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(weight_kilogram), 0)::text
		FROM waste.clinical_waste_logs
		WHERE outlet_id = $1 AND status = 'STORED_IN_TPS' AND generated_at::date = CURRENT_DATE`,
		targetOutlet).Scan(&wasteWeightBefore); err != nil {
		t.Fatalf("baca berat buku limbah sebelum persetujuan: %v", err)
	}
	if err := wasteSvc.ApproveWriteOff(ctx, wof.ID, userID); err != nil {
		t.Fatalf("setujui pemusnahan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT quantity::text, reserved_quantity::text
		FROM inventory.product_stocks WHERE ingredient_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		ingredientID, targetOutlet).Scan(&stockQty, &stockReserved); err != nil {
		t.Fatalf("baca saldo setelah persetujuan: %v", err)
	}
	if !decimal.RequireFromString(stockQty).Equal(decimal.NewFromInt(7)) || !decimal.RequireFromString(stockReserved).IsZero() {
		t.Fatalf("setelah persetujuan saldo harus 7 tanpa reservasi, dapat %s/%s", stockQty, stockReserved)
	}
	// Buku TPS memakai ember harian per cabang+jenis+tanpa tanggal, sehingga
	// persetujuan pada hari yang sama dapat bergabung ke ember yang sudah ada.
	// Pastikan berat timbulan bertambah, bukan mencari source_document_id baru.
	var wasteWeightAfter string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(weight_kilogram), 0)::text
		FROM waste.clinical_waste_logs
		WHERE outlet_id = $1 AND status = 'STORED_IN_TPS' AND generated_at::date = CURRENT_DATE`,
		targetOutlet).Scan(&wasteWeightAfter); err != nil {
		t.Fatalf("baca berat buku limbah setelah persetujuan: %v", err)
	}
	if !decimal.RequireFromString(wasteWeightAfter).GreaterThan(decimal.RequireFromString(wasteWeightBefore)) {
		t.Fatalf("persetujuan pemusnahan harus menambah timbulan limbah (sebelum %s, sesudah %s)", wasteWeightBefore, wasteWeightAfter)
	}

	// Approving a transit/POD damaged-stock write-off must post exactly one
	// atomic WRITE_OFF_APPROVE journal: debit expense 5100, credit inventory
	// 1102 for the actual landed cost of the 3 damaged ingredient units.
	var wofJournalCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM accounting.journal_entries
		WHERE source_document_type = 'STOCK_WRITE_OFF' AND source_document_id = $1::uuid
		  AND event_type = 'WRITE_OFF_APPROVE'`, wof.ID).Scan(&wofJournalCount); err != nil {
		t.Fatalf("hitung jurnal pemusnahan pengiriman: %v", err)
	}
	if wofJournalCount != 1 {
		t.Fatalf("pemusnahan barang rusak transit wajib menjurnal tepat 1 WRITE_OFF_APPROVE, dapat %d", wofJournalCount)
	}
	rows, err := pool.Query(ctx, `SELECT coa.account_code,
		COALESCE(SUM(l.debit_amount), 0)::text, COALESCE(SUM(l.credit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'STOCK_WRITE_OFF' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'WRITE_OFF_APPROVE'
		GROUP BY coa.account_code`, wof.ID)
	if err != nil {
		t.Fatalf("baca jurnal pemusnahan pengiriman: %v", err)
	}
	journalAmounts := map[string][2]decimal.Decimal{}
	for rows.Next() {
		var code, debit, credit string
		if err := rows.Scan(&code, &debit, &credit); err != nil {
			t.Fatalf("scan jurnal pemusnahan: %v", err)
		}
		journalAmounts[code] = [2]decimal.Decimal{decimal.RequireFromString(debit), decimal.RequireFromString(credit)}
	}
	rows.Close()
	expectedLoss := decimal.NewFromInt(15000)
	if got := journalAmounts["5100"]; !got[0].Equal(expectedLoss) || !got[1].IsZero() {
		t.Fatalf("debit beban pemusnahan 5100 harus %s, dapat %+v", expectedLoss, got)
	}
	if got := journalAmounts["1102"]; !got[0].IsZero() || !got[1].Equal(expectedLoss) {
		t.Fatalf("kredit persediaan bahan baku 1102 harus %s, dapat %+v", expectedLoss, got)
	}

	lineageSvc := lineageservice.New(lineagerepository.New(pool))
	graph, err := lineageSvc.Lineage(ctx, lineagedomain.LineageFilter{DocumentType: "SHIPMENT", DocumentID: shipmentID})
	if err != nil {
		t.Fatalf("lineage pengiriman: %v", err)
	}
	linked := false
	for _, node := range graph.Nodes {
		if node.DocumentType == "STOCK_WRITE_OFF" && node.DocumentID == wof.ID {
			linked = true
		}
	}
	if !linked {
		t.Fatalf("lineage surat jalan harus menautkan pemusnahan %s", wof.WriteOffNumber)
	}
}
