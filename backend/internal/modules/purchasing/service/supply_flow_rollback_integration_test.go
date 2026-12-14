package service

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
)

type supplyFlowFixture struct {
	CentralID    int
	RequesterA   int
	RequesterB   int
	DepartmentID int
	ProductID    int
	UnitID       int
	UserID       string
}

func loadSupplyFlowFixture(t *testing.T, pool *pgxpool.Pool) supplyFlowFixture {
	t.Helper()
	ctx := context.Background()
	f := supplyFlowFixture{}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&f.UserID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active AND is_central_warehouse ORDER BY id LIMIT 1`).
		Scan(&f.CentralID); err != nil {
		t.Fatalf("cari gudang pusat: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT id FROM master.outlets
		WHERE is_active AND NOT is_central_warehouse ORDER BY id LIMIT 2`)
	if err != nil {
		t.Fatalf("cari cabang peminta: %v", err)
	}
	defer rows.Close()
	outlets := make([]int, 0, 2)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan cabang: %v", err)
		}
		outlets = append(outlets, id)
	}
	if len(outlets) < 2 {
		t.Skip("butuh minimal dua cabang non-gudang pusat untuk pengujian triage massal")
	}
	f.RequesterA, f.RequesterB = outlets[0], outlets[1]
	if err := pool.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active ORDER BY id LIMIT 1`).Scan(&f.DepartmentID); err != nil {
		t.Fatalf("cari departemen: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE is_active ORDER BY id LIMIT 1`).
		Scan(&f.ProductID, &f.UnitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	return f
}

// createApprovedItemRequest inserts one approved request line directly so the
// test focuses on the triage/rollback contract rather than the approval flow.
func createApprovedItemRequest(t *testing.T, pool *pgxpool.Pool, f supplyFlowFixture, number string, outletID int, quantity int) (string, string) {
	t.Helper()
	ctx := context.Background()
	var requestID, lineID string
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, status, needed_by_date)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'URGENT', 'APPROVED', CURRENT_DATE)
		RETURNING id::text`, number, outletID, f.DepartmentID, f.UserID).Scan(&requestID); err != nil {
		t.Fatalf("buat permintaan barang %s: %v", number, err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, product_id, unit_id, quantity_requested)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, $4) RETURNING id::text`,
		requestID, f.ProductID, f.UnitID, quantity).Scan(&lineID); err != nil {
		t.Fatalf("buat baris permintaan %s: %v", number, err)
	}
	return requestID, lineID
}

func readRequestProgress(t *testing.T, pool *pgxpool.Pool, requestID string) (status string, purchased, transferred int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT ir.status,
		COALESCE(SUM(iri.quantity_purchased), 0)::int,
		COALESCE(SUM(iri.quantity_transferred), 0)::int
		FROM inventory.item_requests ir
		JOIN inventory.item_request_items iri ON iri.item_request_id = ir.id
		WHERE ir.id = $1::uuid GROUP BY ir.status`, requestID).Scan(&status, &purchased, &transferred); err != nil {
		t.Fatalf("baca progres permintaan %s: %v", requestID, err)
	}
	return status, purchased, transferred
}

func cleanupSupplyFlow(t *testing.T, pool *pgxpool.Pool, requestIDs, purchaseRequestIDs, transferIDs []string) {
	t.Helper()
	ctx := context.Background()
	for _, id := range requestIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, id)
	}
	for _, id := range purchaseRequestIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_purchase_request_links WHERE purchase_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests WHERE id = $1::uuid`, id)
	}
	for _, id := range transferIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.stock_transfers WHERE id = $1::uuid`, id)
	}
	for _, id := range requestIDs {
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, id)
	}
}

func TestBulkTriageCombinedPurchaseRequestRollback(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadSupplyFlowFixture(t, h.pool)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	stamp := time.Now().Format("20060102150405000000")

	requestA, lineA := createApprovedItemRequest(t, h.pool, f, "IR-UJI-PR-A-"+stamp, f.RequesterA, 5)
	requestB, lineB := createApprovedItemRequest(t, h.pool, f, "IR-UJI-PR-B-"+stamp, f.RequesterB, 3)
	requestIDs := []string{requestA, requestB}
	purchaseRequestIDs := []string{}
	transferIDs := []string{}
	t.Cleanup(func() { cleanupSupplyFlow(t, h.pool, requestIDs, purchaseRequestIDs, transferIDs) })

	bulk := func() *inventorydomain.BulkTriageResult {
		t.Helper()
		res, err := invSvc.BulkTriagePurchaseRequests(ctx, inventorydomain.BulkPurchaseRequestInput{
			LineIDs:             []string{lineA, lineB},
			DestinationOutletID: f.CentralID,
			Notes:               strPtr("Uji triage gabungan"),
		}, f.UserID, nil)
		if err != nil {
			t.Fatalf("triage gabungan ke permintaan pembelian: %v", err)
		}
		purchaseRequestIDs = append(purchaseRequestIDs, res.PurchaseRequestID)
		return res
	}

	first := bulk()
	if first.LineCount != 2 {
		t.Fatalf("satu permintaan pembelian harus memuat 2 baris, dapat %d", first.LineCount)
	}
	var prCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM purchasing.purchase_requests WHERE purchase_request_number = $1`, first.PurchaseRequestNumber).Scan(&prCount); err != nil {
		t.Fatalf("hitung permintaan pembelian: %v", err)
	}
	if prCount != 1 {
		t.Fatalf("dua baris dari dua permintaan barang harus bergabung ke 1 permintaan pembelian, dapat %d", prCount)
	}
	for _, requestID := range requestIDs {
		status, purchased, _ := readRequestProgress(t, h.pool, requestID)
		if status != "PROCESSING" || purchased == 0 {
			t.Fatalf("setelah triage status harus PROCESSING dengan quantity_purchased terisi, dapat %s/%d", status, purchased)
		}
	}

	reason := "Vendor tidak dapat memenuhi"
	if err := h.svc.RejectPurchaseRequest(ctx, first.PurchaseRequestID, f.UserID, &reason); err != nil {
		t.Fatalf("tolak permintaan pembelian: %v", err)
	}
	for _, requestID := range requestIDs {
		status, purchased, _ := readRequestProgress(t, h.pool, requestID)
		if status != "APPROVED" || purchased != 0 {
			t.Fatalf("setelah penolakan status harus kembali APPROVED tanpa alokasi, dapat %s/%d", status, purchased)
		}
	}
	var rejectedLinks int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.item_request_purchase_request_links
		WHERE purchase_request_id = $1::uuid AND status = 'REJECTED'`, first.PurchaseRequestID).Scan(&rejectedLinks); err != nil {
		t.Fatalf("hitung tautan ditolak: %v", err)
	}
	if rejectedLinks != 2 {
		t.Fatalf("kedua tautan harus ditandai REJECTED, dapat %d", rejectedLinks)
	}

	second := bulk()
	if err := h.svc.CancelPurchaseRequest(ctx, second.PurchaseRequestID, f.UserID, strPtr("Dibatalkan pemohon")); err != nil {
		t.Fatalf("batalkan permintaan pembelian: %v", err)
	}
	for _, requestID := range requestIDs {
		status, purchased, _ := readRequestProgress(t, h.pool, requestID)
		if status != "APPROVED" || purchased != 0 {
			t.Fatalf("setelah pembatalan status harus kembali APPROVED tanpa alokasi, dapat %s/%d", status, purchased)
		}
	}
	var cancelledLinks int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.item_request_purchase_request_links
		WHERE purchase_request_id = $1::uuid AND status = 'CANCELLED'`, second.PurchaseRequestID).Scan(&cancelledLinks); err != nil {
		t.Fatalf("hitung tautan dibatalkan: %v", err)
	}
	if cancelledLinks != 2 {
		t.Fatalf("kedua tautan harus ditandai CANCELLED, dapat %d", cancelledLinks)
	}
}

func TestBulkTriagePurchaseRequestNormalizesPriorityAndDate(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadSupplyFlowFixture(t, h.pool)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	stamp := time.Now().Format("20060102150405000000")

	var requestID, lineID string
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, status, needed_by_date)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'EMERGENCY', 'APPROVED', CURRENT_DATE - 5)
		RETURNING id::text`, "IR-UJI-PR-PAST-"+stamp, f.RequesterA, f.DepartmentID, f.UserID).Scan(&requestID); err != nil {
		t.Fatalf("buat permintaan barang lewat tenggat: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
		(item_request_id, item_type, product_id, unit_id, quantity_requested)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, 2) RETURNING id::text`,
		requestID, f.ProductID, f.UnitID).Scan(&lineID); err != nil {
		t.Fatalf("buat baris permintaan: %v", err)
	}
	requestIDs := []string{requestID}
	purchaseRequestIDs := []string{}
	t.Cleanup(func() { cleanupSupplyFlow(t, h.pool, requestIDs, purchaseRequestIDs, nil) })

	res, err := invSvc.BulkTriagePurchaseRequests(ctx, inventorydomain.BulkPurchaseRequestInput{
		LineIDs:             []string{lineID},
		DestinationOutletID: f.CentralID,
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("triage dengan tanggal lampau: %v", err)
	}
	purchaseRequestIDs = append(purchaseRequestIDs, res.PurchaseRequestID)

	var status, priority, urgency, purpose, expected string
	if err := h.pool.QueryRow(ctx, `SELECT status, priority, urgency, purpose, to_char(expected_delivery_date,'YYYY-MM-DD')
		FROM purchasing.purchase_requests WHERE id = $1::uuid`, res.PurchaseRequestID).
		Scan(&status, &priority, &urgency, &purpose, &expected); err != nil {
		t.Fatalf("baca permintaan pembelian: %v", err)
	}
	if status != "SUBMITTED" || priority != "CRITICAL" || urgency != "EMERGENCY" || purpose != "OUTLET_REQUISITION" {
		t.Fatalf("atribut permintaan pembelian tidak sesuai: status=%s priority=%s urgency=%s purpose=%s", status, priority, urgency, purpose)
	}
	today := time.Now().Format("2006-01-02")
	if expected != today {
		t.Fatalf("tanggal perlu tiba harus hari ini (%s), dapat %s", today, expected)
	}
	irStatus, purchased, _ := readRequestProgress(t, h.pool, requestID)
	if irStatus != "PROCESSING" || purchased != 2 {
		t.Fatalf("permintaan barang harus PROCESSING dengan pembelian 2, dapat %s/%d", irStatus, purchased)
	}
	var linkCount, linkQty int
	var linkStatus string
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int, MIN(status), COALESCE(SUM(quantity),0)::int
		FROM inventory.item_request_purchase_request_links WHERE purchase_request_id = $1::uuid`, res.PurchaseRequestID).
		Scan(&linkCount, &linkStatus, &linkQty); err != nil {
		t.Fatalf("baca tautan permintaan pembelian: %v", err)
	}
	if linkCount != 1 || linkStatus != "ACTIVE" || linkQty != 2 {
		t.Fatalf("tautan permintaan pembelian tidak sesuai: %d/%s/%d", linkCount, linkStatus, linkQty)
	}
}

func TestBulkTriageTransfersGroupedPerOutletAndRollback(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadSupplyFlowFixture(t, h.pool)
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))
	stamp := time.Now().Format("20060102150405000000")

	requestA, lineA := createApprovedItemRequest(t, h.pool, f, "IR-UJI-TRF-A-"+stamp, f.RequesterA, 4)
	requestB, lineB := createApprovedItemRequest(t, h.pool, f, "IR-UJI-TRF-B-"+stamp, f.RequesterB, 6)
	requestIDs := []string{requestA, requestB}
	purchaseRequestIDs := []string{}
	transferIDs := []string{}
	t.Cleanup(func() { cleanupSupplyFlow(t, h.pool, requestIDs, purchaseRequestIDs, transferIDs) })

	res, err := invSvc.BulkTriageTransfers(ctx, inventorydomain.BulkTransferInput{
		LineIDs: []string{lineA, lineB},
		Notes:   strPtr("Uji transfer massal"),
	}, f.UserID, nil)
	if err != nil {
		t.Fatalf("triage massal ke transfer: %v", err)
	}
	transferIDs = append(transferIDs, res.TransferIDs...)
	if len(res.TransferIDs) != 2 {
		t.Fatalf("dua cabang peminta harus menghasilkan 2 transfer, dapat %d", len(res.TransferIDs))
	}

	targets := map[int]string{}
	for _, id := range res.TransferIDs {
		var source, target int
		if err := h.pool.QueryRow(ctx, `SELECT source_outlet_id, target_outlet_id FROM inventory.stock_transfers WHERE id = $1::uuid`, id).
			Scan(&source, &target); err != nil {
			t.Fatalf("baca transfer %s: %v", id, err)
		}
		if source != f.CentralID {
			t.Fatalf("sumber transfer harus gudang pusat acuan %d, dapat %d", f.CentralID, source)
		}
		targets[target] = id
	}
	if targets[f.RequesterA] == "" || targets[f.RequesterB] == "" {
		t.Fatalf("setiap cabang peminta harus memiliki satu transfer sendiri, dapat %v", targets)
	}
	for _, requestID := range requestIDs {
		status, _, transferred := readRequestProgress(t, h.pool, requestID)
		if status != "PROCESSING" || transferred == 0 {
			t.Fatalf("setelah transfer dibuat status harus PROCESSING dengan quantity_transferred, dapat %s/%d", status, transferred)
		}
	}

	transferA := targets[f.RequesterA]
	if _, err := invSvc.RejectTransfer(ctx, transferA, "Stok gudang pusat tidak mencukupi", f.UserID); err != nil {
		t.Fatalf("tolak transfer: %v", err)
	}
	statusA, _, transferredA := readRequestProgress(t, h.pool, requestA)
	if statusA != "APPROVED" || transferredA != 0 {
		t.Fatalf("setelah penolakan transfer permintaan A harus APPROVED tanpa alokasi, dapat %s/%d", statusA, transferredA)
	}
	var linkStatus string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid LIMIT 1`, transferA).Scan(&linkStatus); err != nil {
		t.Fatalf("baca tautan transfer ditolak: %v", err)
	}
	if linkStatus != "REJECTED" {
		t.Fatalf("tautan transfer harus REJECTED, dapat %s", linkStatus)
	}
	statusB, _, _ := readRequestProgress(t, h.pool, requestB)
	if statusB != "PROCESSING" {
		t.Fatalf("permintaan B tidak boleh terpengaruh penolakan A, dapat %s", statusB)
	}

	transferB := targets[f.RequesterB]
	if _, err := invSvc.CancelTransfer(ctx, transferB, "Dibatalkan oleh gudang pusat", f.UserID); err != nil {
		t.Fatalf("batalkan transfer: %v", err)
	}
	statusB, _, transferredB := readRequestProgress(t, h.pool, requestB)
	if statusB != "APPROVED" || transferredB != 0 {
		t.Fatalf("setelah pembatalan transfer permintaan B harus APPROVED tanpa alokasi, dapat %s/%d", statusB, transferredB)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM inventory.item_request_transfer_links WHERE stock_transfer_id = $1::uuid LIMIT 1`, transferB).Scan(&linkStatus); err != nil {
		t.Fatalf("baca tautan transfer dibatalkan: %v", err)
	}
	if linkStatus != "CANCELLED" {
		t.Fatalf("tautan transfer harus CANCELLED, dapat %s", linkStatus)
	}
}
