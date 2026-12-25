package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	inventoryrepository "github.com/username/project-erp/backend/internal/modules/inventory/repository"
	inventoryservice "github.com/username/project-erp/backend/internal/modules/inventory/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/irflow"
)

func createIRTestProduct(t *testing.T, h *purchasingHarness, label string) int {
	t.Helper()
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	var productID int
	if err := h.pool.QueryRow(ctx, `INSERT INTO master.products
		(sku, name, description, unit_id, weight_gram, volume_cubic_centimeter, is_active)
		VALUES ($1, $2, $3, $4, 100, 100, true) RETURNING id`,
		"TST-IRP-"+label+"-"+stamp, "Produk Uji Triage "+label+" "+stamp,
		"Produk sementara integration test triage IR", h.fix.BaseUnitID).Scan(&productID); err != nil {
		t.Fatalf("buat produk uji triage: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `DELETE FROM master.products WHERE id = $1`, productID)
	})
	return productID
}

func TestIRTriageDerivedConsistencyCases(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	productID := createIRTestProduct(t, h, "CASES")
	unitID := h.fix.BaseUnitID

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	var createdIRs []string
	var createdPRs []string
	var createdPOs []string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.vendor_bills WHERE purchase_order_id = ANY($1::uuid[])`, createdPOs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.goods_receipts WHERE purchase_order_id = ANY($1::uuid[])`, createdPOs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_orders WHERE id = ANY($1::uuid[])`, createdPOs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_requests WHERE id = ANY($1::uuid[])`, createdPRs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_transfers WHERE item_request_id = ANY($1::uuid[])`, createdIRs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.item_requests WHERE id = ANY($1::uuid[])`, createdIRs)
	})

	insertIR := func(label string, status string) (string, string) {
		t.Helper()
		var irID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
			(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id, purpose, urgency, status)
			VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', $5) RETURNING id::text`,
			fmt.Sprintf("IR-UJI-TRIAGE-%s-%s", label, stamp), h.fix.OutletID, h.fix.DepartmentID, h.fix.UserID, status).Scan(&irID); err != nil {
			t.Fatalf("buat IR %s: %v", label, err)
		}
		createdIRs = append(createdIRs, irID)
		var lineID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_request_items
			(item_request_id, item_type, product_id, unit_id, quantity_requested)
			VALUES ($1::uuid, 'PRODUCT', $2, $3, 10) RETURNING id::text`,
			irID, productID, unitID).Scan(&lineID); err != nil {
			t.Fatalf("buat baris IR %s: %v", label, err)
		}
		return irID, lineID
	}

	insertPR := func(label, status string, quantity decimal.Decimal) (string, string) {
		t.Helper()
		var prID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_requests
			(purchase_request_number, requested_by_user_id, requesting_department_id, destination_outlet_id,
			 buyer_company_id, purpose, urgency, priority, status)
			VALUES ($1, $2::uuid, $3, $4, $5, 'OUTLET_REQUISITION', 'NORMAL', 'MEDIUM', $6) RETURNING id::text`,
			fmt.Sprintf("PR-UJI-TRIAGE-%s-%s", label, stamp), h.fix.UserID, h.fix.DepartmentID, h.fix.OutletID,
			h.fix.CompanyID, status).Scan(&prID); err != nil {
			t.Fatalf("buat PR %s: %v", label, err)
		}
		createdPRs = append(createdPRs, prID)
		var priID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_request_items
			(purchase_request_id, item_type, product_id, unit_id, quantity_requested, buyer_company_id)
			VALUES ($1::uuid, 'PRODUCT', $2, $3, $4, $5) RETURNING id::text`,
			prID, productID, unitID, quantity, h.fix.CompanyID).Scan(&priID); err != nil {
			t.Fatalf("buat item PR %s: %v", label, err)
		}
		return prID, priID
	}

	linkPR := func(irID, lineID, prID, priID string, quantity decimal.Decimal) {
		t.Helper()
		if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.item_request_purchase_request_links
			(item_request_id, item_request_item_id, purchase_request_id, purchase_request_item_id, quantity, status, created_by_user_id)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'ACTIVE', $6::uuid)`,
			irID, lineID, prID, priID, quantity, h.fix.UserID); err != nil {
			t.Fatalf("tautkan PR ke IR: %v", err)
		}
	}

	insertPOWithGRN := func(label string, priID string, ordered, accepted, rejected decimal.Decimal) (string, string) {
		t.Helper()
		var poID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_orders
			(purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id, status, created_by_user_id,
			 subtotal_amount, total_amount)
			VALUES ($1, $2, $3, $4, 'RECEIVED', $5::uuid, $6, $6) RETURNING id::text`,
			fmt.Sprintf("PO-UJI-TRIAGE-%s-%s", label, stamp), h.fix.VendorID, h.fix.CompanyID, h.fix.OutletID,
			h.fix.UserID, ordered.Mul(decimal.NewFromInt(1000))).Scan(&poID); err != nil {
			t.Fatalf("buat PO %s: %v", label, err)
		}
		createdPOs = append(createdPOs, poID)
		var poiID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO purchasing.purchase_order_items
			(purchase_order_id, purchase_request_item_id, item_type, product_id, unit_id, quantity_ordered,
			 unit_price, subtotal_amount, quantity_received, buyer_company_id)
			VALUES ($1::uuid, $2::uuid, 'PRODUCT', $3, $4, $5, 1000, $6, $5, $7) RETURNING id::text`,
			poID, priID, productID, unitID, ordered, ordered.Mul(decimal.NewFromInt(1000)), h.fix.CompanyID).Scan(&poiID); err != nil {
			t.Fatalf("buat item PO %s: %v", label, err)
		}
		var grID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO purchasing.goods_receipts
			(goods_receipt_number, purchase_order_id, receiver_company_id, destination_outlet_id,
			 shipping_cost, shipping_cost_paid_by, cost_allocation_method, received_by_user_id, status)
			VALUES ($1, $2::uuid, $3, $4, 0, 'BUYER', 'BY_QUANTITY', $5::uuid, 'RECEIVED') RETURNING id::text`,
			fmt.Sprintf("GRN-UJI-TRIAGE-%s-%s", label, stamp), poID, h.fix.CompanyID, h.fix.OutletID, h.fix.UserID).Scan(&grID); err != nil {
			t.Fatalf("buat GRN %s: %v", label, err)
		}
		if _, err := h.pool.Exec(ctx, `INSERT INTO purchasing.goods_receipt_items
			(goods_receipt_id, purchase_order_item_id, item_type, product_id, unit_id, quantity_ordered,
			 quantity_received, quantity_accepted, quantity_rejected)
			VALUES ($1::uuid, $2::uuid, 'PRODUCT', $3, $4, $5, $6, $7, $8)`,
			grID, poiID, productID, unitID, ordered, accepted.Add(rejected), accepted, rejected); err != nil {
			t.Fatalf("buat item GRN %s: %v", label, err)
		}
		return poID, grID
	}

	findLine := func(number string) (*inventoryrepository.TriageLineRow, error) {
		return findTriageLineByNumber(ctx, h, number)
	}

	assertNums := func(t *testing.T, label string, line *inventoryrepository.TriageLineRow,
		transfer, purchased, processed, belum, good, damaged, deficit, sisa, capacity string) {
		t.Helper()
		if line == nil {
			t.Fatalf("%s: baris triage tidak muncul", label)
		}
		checks := []struct {
			name string
			got  decimal.Decimal
			want string
		}{
			{"transfer", line.QuantityTransferred, transfer},
			{"pembelian", line.QuantityPurchased, purchased},
			{"diproses", line.QuantityProcessed, processed},
			{"belum", line.BelumDiproses, belum},
			{"baik", line.QuantityGood, good},
			{"rusak", line.QuantityDamaged, damaged},
			{"defisit", line.QuantityDeficit, deficit},
			{"sisa", line.SisaKebutuhan, sisa},
			{"kapasitas", line.QuantityRemaining, capacity},
		}
		for _, c := range checks {
			if !c.got.Equal(decimal.RequireFromString(c.want)) {
				t.Fatalf("%s: %s harus %s, dapat %s", label, c.name, c.want, c.got)
			}
		}
	}

	// Case 1: PR only — whole demand allocated to purchasing, still in PR stage.
	t.Run("PR only", func(t *testing.T) {
		irID, lineID := insertIR("PRONLY", "APPROVED")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_purchased = 10 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update alokasi PR: %v", err)
		}
		prID, priID := insertPR("PRONLY", "SUBMITTED", decimal.NewFromInt(10))
		linkPR(irID, lineID, prID, priID, decimal.NewFromInt(10))
		status, err := irflow.RecalculateStatus(ctx, h.pool, irID)
		if err != nil {
			t.Fatalf("hitung status PR only: %v", err)
		}
		if status != "PROCESSING" {
			t.Fatalf("status PR only harus PROCESSING, dapat %s", status)
		}
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-PRONLY-%s", stamp))
		if err != nil || line == nil {
			t.Fatalf("baca triage PR only: %v", err)
		}
		assertNums(t, "PR only", line, "0", "10", "10", "0", "0", "0", "0", "10", "0")
		if line.ProcurementStage != "PR_DIAJUKAN" {
			t.Fatalf("tahap PR only harus PR_DIAJUKAN, dapat %s", line.ProcurementStage)
		}
		if len(line.PurchaseRequestNumbers) != 1 {
			t.Fatalf("nomor PR harus tercatat, dapat %v", line.PurchaseRequestNumbers)
		}
	})

	// Case 2: PR + GRN + Faktur full — FULFILLED and leaves the triage queue.
	t.Run("PR GRN Faktur fulfilled", func(t *testing.T) {
		irID, lineID := insertIR("FULL", "APPROVED")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_purchased = 10 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update alokasi PR penuh: %v", err)
		}
		prID, priID := insertPR("FULL", "SUBMITTED", decimal.NewFromInt(10))
		linkPR(irID, lineID, prID, priID, decimal.NewFromInt(10))
		poID, _ := insertPOWithGRN("FULL", priID, decimal.NewFromInt(10), decimal.NewFromInt(10), decimal.Zero)
		if _, err := h.pool.Exec(ctx, `INSERT INTO purchasing.vendor_bills
			(vendor_bill_number, vendor_invoice_number, purchase_order_id, vendor_id, buyer_company_id,
			 bill_date, due_date, subtotal_amount, total_amount, created_by_user_id, payment_status)
			VALUES ($1, $2, $3::uuid, $4, $5, CURRENT_DATE, CURRENT_DATE + 14, 10000, 10000, $6::uuid, 'UNPAID')`,
			fmt.Sprintf("BILL-UJI-TRIAGE-FULL-%s", stamp), "INV-UJI-TRIAGE-FULL-"+stamp,
			poID, h.fix.VendorID, h.fix.CompanyID, h.fix.UserID); err != nil {
			t.Fatalf("catat faktur uji: %v", err)
		}
		status, err := irflow.RecalculateStatus(ctx, h.pool, irID)
		if err != nil {
			t.Fatalf("hitung status fulfilled: %v", err)
		}
		if status != "FULFILLED" {
			t.Fatalf("status PR+GRN+Faktur harus FULFILLED, dapat %s", status)
		}
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-FULL-%s", stamp))
		if err != nil {
			t.Fatalf("baca triage fulfilled: %v", err)
		}
		if line != nil {
			t.Fatalf("IR FULFILLED harus keluar antrean triage, masih muncul sebagai %s", line.ProcurementStage)
		}
	})

	// Pastikan helper SQL status membaca derived good dari GRN tanpa mutasi
	// quantity_delivered untuk baris lama.
	t.Run("derived good ignores stale delivered column", func(t *testing.T) {
		irID, lineID := insertIR("LEGACY", "PARTIALLY_FULFILLED")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_purchased = 10, quantity_delivered = 0 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update baris legacy: %v", err)
		}
		prID, priID := insertPR("LEGACY", "ORDERED", decimal.NewFromInt(10))
		linkPR(irID, lineID, prID, priID, decimal.NewFromInt(10))
		insertPOWithGRN("LEGACY", priID, decimal.NewFromInt(10), decimal.NewFromInt(6), decimal.NewFromInt(1))
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-LEGACY-%s", stamp))
		if err != nil || line == nil {
			t.Fatalf("baca baris legacy: %v", err)
		}
		assertNums(t, "legacy", line, "0", "10", "10", "0", "6", "1", "1", "4", "1")
	})

	// Case 3: transfer with transit damage — 4 good + 1 damaged of 5, deficit replacement allowed.
	t.Run("transfer damage deficit", func(t *testing.T) {
		irID, lineID := insertIR("DMG", "PROCESSING")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_transferred = 5 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update transfer rusak: %v", err)
		}
		var transferID, transferItemID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
			(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, item_request_id)
			VALUES ($1, $2, (SELECT id FROM master.outlets WHERE id <> $2 ORDER BY id LIMIT 1), $3::uuid, 'PARTIALLY_RECEIVED', $4::uuid) RETURNING id::text`,
			fmt.Sprintf("TRF-UJI-TRIAGE-DMG-%s", stamp), h.fix.OutletID,
			h.fix.UserID, irID).Scan(&transferID); err != nil {
			t.Fatalf("buat transfer rusak: %v", err)
		}
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
			(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent, quantity_received, quantity_damaged)
			VALUES ($1::uuid, 'PRODUCT', $2, 5, 5, 4, 1) RETURNING id::text`,
			transferID, productID).Scan(&transferItemID); err != nil {
			t.Fatalf("buat item transfer rusak: %v", err)
		}
		if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.item_request_transfer_links
			(item_request_id, item_request_item_id, stock_transfer_id, stock_transfer_item_id, quantity, status, created_by_user_id)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 5, 'ACTIVE', $5::uuid)`,
			irID, lineID, transferID, transferItemID, h.fix.UserID); err != nil {
			t.Fatalf("tautkan transfer rusak: %v", err)
		}
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-DMG-%s", stamp))
		if err != nil || line == nil {
			t.Fatalf("baca triage transfer rusak: %v", err)
		}
		assertNums(t, "transfer rusak", line, "5", "0", "5", "5", "4", "1", "1", "6", "6")
		if line.ProcurementStage != "DEFISIT_TRANSIT" {
			t.Fatalf("tahap transfer rusak harus DEFISIT_TRANSIT, dapat %s", line.ProcurementStage)
		}
		if len(line.TransferNumbers) != 1 {
			t.Fatalf("nomor transfer harus tercatat, dapat %v", line.TransferNumbers)
		}
	})

	// Case 4: hybrid transfer + PR with 1 transit deficit.
	t.Run("hybrid transfer PR deficit", func(t *testing.T) {
		irID, lineID := insertIR("HYBRID", "PROCESSING")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_transferred = 5, quantity_purchased = 5 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update alokasi hybrid: %v", err)
		}
		var targetOutlet int
		if err := h.pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE id <> $1 ORDER BY id LIMIT 1`, h.fix.OutletID).Scan(&targetOutlet); err != nil {
			t.Fatalf("cari cabang tujuan transfer hybrid: %v", err)
		}
		var transferID, transferItemID string
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
			(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, item_request_id)
			VALUES ($1, $2, $3, $4::uuid, 'PARTIALLY_RECEIVED', $5::uuid) RETURNING id::text`,
			fmt.Sprintf("TRF-UJI-TRIAGE-HYBRID-%s", stamp), targetOutlet, h.fix.OutletID, h.fix.UserID, irID).Scan(&transferID); err != nil {
			t.Fatalf("buat transfer hybrid: %v", err)
		}
		if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
			(stock_transfer_id, item_type, product_id, quantity_requested, quantity_sent, quantity_received, quantity_damaged)
			VALUES ($1::uuid, 'PRODUCT', $2, 5, 5, 4, 1) RETURNING id::text`,
			transferID, productID).Scan(&transferItemID); err != nil {
			t.Fatalf("buat item transfer hybrid: %v", err)
		}
		if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.item_request_transfer_links
			(item_request_id, item_request_item_id, stock_transfer_id, stock_transfer_item_id, quantity, status, created_by_user_id)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 5, 'ACTIVE', $5::uuid)`,
			irID, lineID, transferID, transferItemID, h.fix.UserID); err != nil {
			t.Fatalf("tautkan transfer hybrid: %v", err)
		}
		prID, priID := insertPR("HYBRID", "SUBMITTED", decimal.NewFromInt(5))
		linkPR(irID, lineID, prID, priID, decimal.NewFromInt(5))
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-HYBRID-%s", stamp))
		if err != nil || line == nil {
			t.Fatalf("baca triage hybrid: %v", err)
		}
		assertNums(t, "hybrid", line, "5", "5", "10", "0", "4", "1", "1", "6", "1")
		if line.ProcurementStage != "DEFISIT_TRANSIT" {
			t.Fatalf("tahap hybrid harus DEFISIT_TRANSIT, dapat %s", line.ProcurementStage)
		}
		if len(line.PurchaseRequestNumbers) != 1 || len(line.TransferNumbers) != 1 {
			t.Fatalf("dokumen PR dan transfer harus tercatat, dapat PR=%v TRF=%v", line.PurchaseRequestNumbers, line.TransferNumbers)
		}
	})

	// Case 5: partial GRN with QC rejection remains monitored with accepted-only good.
	t.Run("partial GRN QC reject monitored", func(t *testing.T) {
		irID, lineID := insertIR("QC", "PROCESSING")
		if _, err := h.pool.Exec(ctx, `UPDATE inventory.item_request_items SET quantity_purchased = 10 WHERE id = $1::uuid`, lineID); err != nil {
			t.Fatalf("update alokasi QC: %v", err)
		}
		prID, priID := insertPR("QC", "SUBMITTED", decimal.NewFromInt(10))
		linkPR(irID, lineID, prID, priID, decimal.NewFromInt(10))
		insertPOWithGRN("QC", priID, decimal.NewFromInt(10), decimal.NewFromInt(4), decimal.NewFromInt(2))
		line, err := findLine(fmt.Sprintf("IR-UJI-TRIAGE-QC-%s", stamp))
		if err != nil || line == nil {
			t.Fatalf("baca triage QC: %v", err)
		}
		assertNums(t, "QC reject", line, "0", "10", "10", "0", "4", "2", "2", "6", "2")
		if len(line.GoodsReceiptNumbers) != 1 || len(line.PurchaseOrderNumbers) != 1 {
			t.Fatalf("dokumen PO/GRN harus tercatat, dapat PO=%v GRN=%v", line.PurchaseOrderNumbers, line.GoodsReceiptNumbers)
		}
	})
}

func TestPRCancelRollbackAndGRNSyncStatuses(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	productID := createIRTestProduct(t, h, "FLOW")
	h.fix.ProductID = productID
	invSvc := inventoryservice.New(inventoryrepository.New(h.pool))

	created, err := invSvc.CreateItemRequest(ctx, inventorydomain.ItemRequestInput{
		RequestingOutletID:     h.fix.OutletID,
		RequestingDepartmentID: h.fix.DepartmentID,
		Purpose:                "OUTLET_REPLENISHMENT",
		Urgency:                "URGENT",
		Items: []inventorydomain.ItemRequestItemInput{{
			ItemType:  "PRODUCT",
			ProductID: &productID,
			UnitID:    h.fix.BaseUnitID,
			Quantity:  decimal.NewFromInt(10),
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat IR: %v", err)
	}
	irID := created.ID
	lineID := created.Items[0].ID
	batch1 := "TST-IR-SYNC-PART-" + h.stamp
	batch2 := "TST-IR-SYNC-FULL-" + h.stamp
	var orderIDs, receiptIDs, prIDs []string
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		deleteJournalsForSourceIDs(t, h.pool, receiptIDs...)
		for _, receiptID := range receiptIDs {
			_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.cost_adjustments WHERE source_document_id = $1::uuid`, receiptID)
			_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_movements WHERE source_document_id = $1::uuid`, receiptID)
		}
		for _, batch := range []string{batch1, batch2} {
			_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.valuation_layers WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batch)
			_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.batch_stocks WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batch)
			_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.item_batches WHERE batch_number = $1`, batch)
		}
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.goods_receipts WHERE purchase_order_id = ANY($1::uuid[])`, orderIDs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_orders WHERE id = ANY($1::uuid[])`, orderIDs)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, irID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid`, irID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.inventory_audit_logs WHERE entity_id = $1::uuid`, irID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, irID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.product_stocks WHERE product_id = $1`, productID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_movements WHERE id IN (SELECT stock_movement_id FROM inventory.stock_movement_details WHERE product_id = $1)`, productID)
		_, _ = h.pool.Exec(cleanupCtx, `DELETE FROM inventory.stock_movement_details WHERE product_id = $1`, productID)
	})

	if err := invSvc.SubmitItemRequest(ctx, irID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan IR: %v", err)
	}
	if err := invSvc.ValidateItemRequest(ctx, irID, h.fix.UserID); err != nil {
		t.Fatalf("validasi IR: %v", err)
	}
	if err := invSvc.ApproveItemRequest(ctx, irID, h.fix.UserID); err != nil {
		t.Fatalf("setujui IR: %v", err)
	}

	// Alokasikan 10 unit ke PR lalu batalkan PR: alokasi & status harus rollback.
	if _, err := invSvc.FulfillItemRequest(ctx, irID, inventorydomain.FulfillInput{
		Allocations: []inventorydomain.FulfillAllocationInput{{
			ItemRequestItemID:  lineID,
			Channel:            "PURCHASE_REQUEST",
			Quantity:           decimal.NewFromInt(10),
			FulfilledItemType:  "PRODUCT",
			FulfilledProductID: &productID,
			UnitID:             h.fix.BaseUnitID,
		}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("alokasi PR IR: %v", err)
	}
	var firstPRID, firstPRIID string
	if err := h.pool.QueryRow(ctx, `SELECT purchase_request_id::text, purchase_request_item_id::text
		FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid ORDER BY created_at DESC LIMIT 1`, irID).
		Scan(&firstPRID, &firstPRIID); err != nil {
		t.Fatalf("cari PR hasil pemenuhan: %v", err)
	}
	if firstPRID == "" || firstPRIID == "" {
		t.Fatal("PR hasil pemenuhan IR harus terbentuk")
	}
	prIDs = append(prIDs, firstPRID)
	var purchased decimal.Decimal
	if err := h.pool.QueryRow(ctx, `SELECT quantity_purchased::text FROM inventory.item_request_items WHERE id = $1::uuid`, lineID).Scan(&purchased); err != nil {
		t.Fatalf("baca quantity_purchased: %v", err)
	}
	if !purchased.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("quantity_purchased harus 10, dapat %s", purchased)
	}
	if err := h.svc.CancelPurchaseRequest(ctx, firstPRID, h.fix.UserID, strPtr("Uji rollback pembatalan PR")); err != nil {
		t.Fatalf("batalkan PR: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `SELECT quantity_purchased::text FROM inventory.item_request_items WHERE id = $1::uuid`, lineID).Scan(&purchased); err != nil {
		t.Fatalf("baca quantity_purchased pasca rollback: %v", err)
	}
	if !purchased.IsZero() {
		t.Fatalf("quantity_purchased harus kembali 0 setelah PR dibatalkan, dapat %s", purchased)
	}
	var afterCancelStatus string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM inventory.item_requests WHERE id = $1::uuid`, irID).Scan(&afterCancelStatus); err != nil {
		t.Fatalf("baca status IR pasca rollback: %v", err)
	}
	if afterCancelStatus != "APPROVED" {
		t.Fatalf("status IR setelah PR batal harus APPROVED, dapat %s", afterCancelStatus)
	}

	// Alokasikan ulang ke PR baru, setujui PR, buat PO, lalu posting GRN parsial
	// dengan 2 unit ditolak QC.
	if _, err := invSvc.FulfillItemRequest(ctx, irID, inventorydomain.FulfillInput{
		Allocations: []inventorydomain.FulfillAllocationInput{{
			ItemRequestItemID:  lineID,
			Channel:            "PURCHASE_REQUEST",
			Quantity:           decimal.NewFromInt(10),
			FulfilledItemType:  "PRODUCT",
			FulfilledProductID: &productID,
			UnitID:             h.fix.BaseUnitID,
		}},
	}, h.fix.UserID); err != nil {
		t.Fatalf("alokasi ulang PR IR: %v", err)
	}
	var prID, priID string
	if err := h.pool.QueryRow(ctx, `SELECT purchase_request_id::text, purchase_request_item_id::text
		FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid ORDER BY created_at DESC LIMIT 1`, irID).
		Scan(&prID, &priID); err != nil {
		t.Fatalf("cari PR pengganti: %v", err)
	}
	prIDs = append(prIDs, prID)
	if err := h.svc.ApprovePurchaseRequestLevel1(ctx, prID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L1: %v", err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel2(ctx, prID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L2: %v", err)
	}
	orderID := h.createApprovedPurchaseOrder(t, prID, priID, decimal.NewFromInt(10), h.fix.BaseUnitID, decimal.NewFromInt(1000))
	orderIDs = append(orderIDs, orderID)

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	poItemID := order.Items[0].ID
	rejectionReason := "Ditolak QC sebagian"
	partialInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: poItemID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(6),
			QuantityAccepted:    decimal.NewFromInt(4),
			QuantityRejected:    decimal.NewFromInt(2),
			RejectionReason:     &rejectionReason,
			BatchNumber:         &batch1,
		}},
	}
	partialReceiptID, err := h.svc.CreateGoodsReceipt(ctx, partialInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN parsial: %v", err)
	}
	receiptIDs = append(receiptIDs, partialReceiptID)
	if err := h.svc.PostGoodsReceipt(ctx, partialReceiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN parsial: %v", err)
	}
	var delivered decimal.Decimal
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT iri.quantity_delivered::text, ir.status
		FROM inventory.item_request_items iri JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		WHERE iri.id = $1::uuid`, lineID).Scan(&delivered, &status); err != nil {
		t.Fatalf("baca sinkronisasi GRN parsial: %v", err)
	}
	if !delivered.Equal(decimal.NewFromInt(4)) || status != "PARTIALLY_FULFILLED" {
		t.Fatalf("GRN parsial harus sync delivered=4 & status PARTIALLY_FULFILLED, dapat delivered=%s status=%s", delivered, status)
	}
	line, err := findTriageLineByNumber(ctx, h, created.ItemRequestNumber)
	if err != nil || line == nil {
		t.Fatalf("baris triage parsial harus tetap dipantau: %v", err)
	}
	if !line.QuantityGood.Equal(decimal.NewFromInt(4)) || !line.QuantityDamaged.Equal(decimal.NewFromInt(2)) ||
		!line.SisaKebutuhan.Equal(decimal.NewFromInt(6)) || !line.QuantityDeficit.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("triage parsial salah: good=%s damaged=%s sisa=%s defisit=%s",
			line.QuantityGood, line.QuantityDamaged, line.SisaKebutuhan, line.QuantityDeficit)
	}

	// GRN kedua melunasi sisa 6 unit diterima baik: delivery sync 10 & FULFILLED.
	fullInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: poItemID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BaseUnitID,
			QuantityReceived:    decimal.NewFromInt(6),
			QuantityAccepted:    decimal.NewFromInt(6),
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batch2,
		}},
	}
	fullReceiptID, err := h.svc.CreateGoodsReceipt(ctx, fullInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN pelunasan: %v", err)
	}
	receiptIDs = append(receiptIDs, fullReceiptID)
	if err := h.svc.PostGoodsReceipt(ctx, fullReceiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN pelunasan: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `SELECT iri.quantity_delivered::text, ir.status
		FROM inventory.item_request_items iri JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		WHERE iri.id = $1::uuid`, lineID).Scan(&delivered, &status); err != nil {
		t.Fatalf("baca sinkronisasi GRN penuh: %v", err)
	}
	if !delivered.Equal(decimal.NewFromInt(10)) || status != "FULFILLED" {
		t.Fatalf("GRN penuh harus sync delivered=10 & status FULFILLED, dapat delivered=%s status=%s", delivered, status)
	}
	if line, err := findTriageLineByNumber(ctx, h, created.ItemRequestNumber); err != nil || line != nil {
		t.Fatalf("IR FULFILLED harus keluar antrean triage, err=%v line=%+v", err, line)
	}
}

func findTriageLineByNumber(ctx context.Context, h *purchasingHarness, number string) (*inventoryrepository.TriageLineRow, error) {
	invRepo := inventoryrepository.New(h.pool)
	res, _, _, err := invRepo.ListTriageLines(ctx, inventorydomain.TriageFilter{Search: number, Page: 1, Limit: 20})
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, nil
	}
	return &res[0], nil
}
