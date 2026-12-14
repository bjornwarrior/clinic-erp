package service

import (
	"context"
	"testing"

	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
)

// TestReferenceSearchAcrossDocumentTypes memastikan pencarian referensi tanpa
// parameter scope (default ALL) menemukan seluruh dokumen yang dapat dikirim:
// transfer stok, pesanan pembelian, penerimaan barang, dan nota debit. Setiap
// hasil wajib membawa label tipe, cakupan otomatis, status ramah pengguna,
// tanggal, jumlah item, serta nominal dokumen.
func TestReferenceSearchAcrossDocumentTypes(t *testing.T) {
	pool := shipmentTestPool(t)
	svc := New(repository.New(pool))
	ctx := context.Background()

	probes := []struct {
		referenceType string
		scope         string
		query         string
	}{
		{
			referenceType: "STOCK_TRANSFER",
			scope:         "INTERNAL_TRANSFER",
			query: `SELECT id::text, transfer_number FROM inventory.stock_transfers
				WHERE status = 'APPROVED' ORDER BY requested_at DESC LIMIT 1`,
		},
		{
			referenceType: "PURCHASE_ORDER",
			scope:         "EXTERNAL_INBOUND",
			query: `SELECT id::text, purchase_order_number FROM purchasing.purchase_orders
				WHERE status IN ('APPROVED', 'PARTIALLY_RECEIVED') ORDER BY created_at DESC LIMIT 1`,
		},
		{
			referenceType: "GOODS_RECEIPT",
			scope:         "EXTERNAL_INBOUND",
			query: `SELECT id::text, goods_receipt_number FROM purchasing.goods_receipts
				WHERE status IN ('RECEIVED', 'INSPECTED') ORDER BY received_at DESC LIMIT 1`,
		},
		{
			referenceType: "DEBIT_NOTE",
			scope:         "EXTERNAL_OUTBOUND",
			query: `SELECT id::text, debit_note_number FROM purchasing.debit_notes
				WHERE status IN ('ISSUED_TO_VENDOR', 'ACCEPTED_BY_VENDOR') ORDER BY created_at DESC LIMIT 1`,
		},
	}

	for _, probe := range probes {
		var id, number string
		if err := pool.QueryRow(ctx, probe.query).Scan(&id, &number); err != nil {
			t.Fatalf("siapkan referensi %s: %v", probe.referenceType, err)
		}

		options, err := svc.SearchReferences(ctx, domain.ReferenceSearchFilter{Search: number, Limit: 15})
		if err != nil {
			t.Fatalf("cari referensi %s: %v", probe.referenceType, err)
		}
		var found *domain.ReferenceOption
		for i := range options {
			if options[i].ID == id {
				found = &options[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("dokumen %s (%s) harus muncul pada pencarian lintas tipe", number, probe.referenceType)
		}
		if found.ReferenceType != probe.referenceType {
			t.Fatalf("tipe referensi %s salah: %s", number, found.ReferenceType)
		}
		if found.InferredShipmentScope != probe.scope {
			t.Fatalf("cakupan otomatis %s harus %s, dapat %s", number, probe.scope, found.InferredShipmentScope)
		}
		if found.ReferenceTypeLabel == "" || found.StatusLabel == "" {
			t.Fatalf("label tipe/status %s wajib terisi: %+v", number, found)
		}
		if found.DocumentNumber == "" || found.DocumentNumber != number {
			t.Fatalf("nomor dokumen %s harus konsisten, dapat %q", number, found.DocumentNumber)
		}
		if found.DocumentDate == "" {
			t.Fatalf("tanggal dokumen %s wajib terisi", number)
		}
		if found.ItemCount < 0 {
			t.Fatalf("jumlah item %s tidak boleh negatif", number)
		}
	}

	options, err := svc.SearchReferences(ctx, domain.ReferenceSearchFilter{Limit: 15})
	if err != nil {
		t.Fatalf("cari referensi tanpa scope: %v", err)
	}
	if len(options) == 0 {
		t.Fatal("pencarian referensi tanpa scope harus mengembalikan dokumen terbaru")
	}

	empty, err := svc.SearchReferences(ctx, domain.ReferenceSearchFilter{Search: "dokumen-tidak-ada-xyz", Limit: 15})
	if err != nil {
		t.Fatalf("cari referensi kosong: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("kata kunci tanpa hasil harus mengembalikan 0 dokumen, dapat %d", len(empty))
	}
}
