package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
)

func deleteDeliveryJournals(t *testing.T, pool *pgxpool.Pool, shipmentID string) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT id::text FROM accounting.journal_entries WHERE source_document_id = $1::uuid`, shipmentID)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id = ANY($1::uuid[])`, ids)
	_, _ = pool.Exec(ctx, `UPDATE accounting.journal_entries SET reversal_of_entry_id = NULL WHERE reversal_of_entry_id = ANY($1::uuid[])`, ids)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.accounting_audit_logs WHERE entity_type = 'JOURNAL_ENTRY' AND entity_id = ANY($1::text[])`, ids)
	_, _ = pool.Exec(ctx, `DELETE FROM accounting.journal_entries WHERE id = ANY($1::uuid[])`, ids)
}

// TestDeliveryFreightAllocateAutoJournal proves landed-cost allocation posts a
// balanced FREIGHT_ALLOCATE entry against FREIGHT_ACCRUAL using the receiving
// outlet of the shipment.
func TestDeliveryFreightAllocateAutoJournal(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()
	userID := testUserID(t, pool)
	courierID := internalCourierID(t, pool)

	var poID, poNumber string
	var poStatus string
	var vendorID, targetOutlet, companyID int
	if err := pool.QueryRow(ctx, `SELECT po.id::text, po.purchase_order_number, po.status,
		po.vendor_id, po.destination_outlet_id, po.buyer_company_id
		FROM purchasing.purchase_orders po
		WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED') AND po.shipment_id IS NULL
		  AND EXISTS (SELECT 1 FROM purchasing.purchase_order_items poi
			WHERE poi.purchase_order_id = po.id AND poi.quantity_received < poi.quantity_ordered)
		ORDER BY po.created_at DESC LIMIT 1`).
		Scan(&poID, &poNumber, &poStatus, &vendorID, &targetOutlet, &companyID); err != nil {
		t.Fatalf("cari PO siap kirim: %v", err)
	}
	detail, err := svc.GetReferenceDetail(ctx, "PURCHASE_ORDER", poID)
	if err != nil {
		t.Fatalf("rincian PO: %v", err)
	}
	items := shipmentItemsFromReference(detail.Items)
	if len(items) == 0 {
		t.Fatalf("PO %s tidak memiliki sisa item", poNumber)
	}
	sourceOutlet := 1
	input := domain.ShipmentInput{
		ReferenceType:      "PURCHASE_ORDER",
		ReferenceID:        poID,
		ShipmentScope:      "EXTERNAL_INBOUND",
		CourierID:          courierID,
		CompanyID:          companyID,
		SourceOutletID:     &sourceOutlet,
		OriginAddress:      "Gudang Vendor",
		DestinationAddress: "Cabang Penerima",
		TotalPackages:      1,
		Items:              items,
	}
	shipmentID, err := svc.CreateShipment(ctx, input, userID, nil)
	if err != nil {
		t.Fatalf("buat surat jalan inbound: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM delivery.cost_allocations WHERE shipment_id = $1::uuid`, shipmentID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM inventory.cost_adjustments WHERE source_document_id = $1::uuid`, shipmentID)
		deleteDeliveryJournals(t, pool, shipmentID)
		cleanupShipment(t, pool, shipmentID)
	})
	saved, err := svc.GetShipment(ctx, shipmentID)
	if err != nil {
		t.Fatalf("baca surat jalan: %v", err)
	}
	if saved.TargetOutletID == nil || *saved.TargetOutletID != targetOutlet {
		t.Fatalf("cabang tujuan harus %d, dapat %v", targetOutlet, saved.TargetOutletID)
	}
	if saved.SourceOutletID != nil {
		t.Fatalf("pengiriman masuk tidak boleh memiliki cabang asal: %v", *saved.SourceOutletID)
	}
	freight := decimal.NewFromInt(50000)
	result, err := svc.ApplyAllocation(ctx, shipmentID, domain.AllocationRequest{
		Method:        "BY_QUANTITY",
		FreightAmount: freight,
	}, userID)
	if err != nil {
		t.Fatalf("alokasi ongkos kirim: %v", err)
	}
	if len(result.Lines) == 0 {
		t.Fatal("alokasi harus menghasilkan baris biaya")
	}
	var event, debitTotal, creditTotal string
	if err := pool.QueryRow(ctx, `SELECT event_type, total_debit_amount::text, total_credit_amount::text
		FROM accounting.journal_entries
		WHERE source_document_type = 'SHIPMENT' AND source_document_id = $1::uuid
		  AND event_type = 'FREIGHT_ALLOCATE'`, shipmentID).Scan(&event, &debitTotal, &creditTotal); err != nil {
		t.Fatalf("baca jurnal alokasi ongkir: %v", err)
	}
	if event != "FREIGHT_ALLOCATE" || debitTotal != "50000.0000" || creditTotal != "50000.0000" {
		t.Fatalf("jurnal alokasi ongkir salah: event=%s debit=%s kredit=%s", event, debitTotal, creditTotal)
	}
	rows, err := pool.Query(ctx, `SELECT coa.account_code, l.debit_amount::text, l.credit_amount::text, l.outlet_id
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		JOIN master.chart_of_accounts coa ON coa.id = l.account_id
		WHERE je.source_document_type = 'SHIPMENT' AND je.source_document_id = $1::uuid
		  AND je.event_type = 'FREIGHT_ALLOCATE'`, shipmentID)
	if err != nil {
		t.Fatalf("baca baris jurnal alokasi ongkir: %v", err)
	}
	defer rows.Close()
	debitFound, creditFound := false, false
	for rows.Next() {
		var code, debit, credit string
		var outletID *int
		if err := rows.Scan(&code, &debit, &credit, &outletID); err != nil {
			t.Fatalf("scan baris jurnal alokasi ongkir: %v", err)
		}
		if outletID == nil || *outletID != targetOutlet {
			t.Fatalf("dimensi cabang jurnal harus cabang tujuan %d, dapat %v", targetOutlet, outletID)
		}
		if strings.HasPrefix(code, "11") || code == "1200" {
			if debit != "0.0000" && credit == "0.0000" {
				debitFound = true
			}
		}
		if code == "2110" && credit == "50000.0000" && debit == "0.0000" {
			creditFound = true
		}
	}
	if !debitFound || !creditFound {
		t.Fatalf("jurnal alokasi ongkir harus mendebit aset (1101/1102/1200) dan mengkredit 2110, dapat debit=%v kredit=%v", debitFound, creditFound)
	}
}
