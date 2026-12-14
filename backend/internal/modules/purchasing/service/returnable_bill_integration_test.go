package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// TestSearchBillsForReturnFiltersUnpaidAndMatchesDocumentNumbers ensures the
// debit note form receives only still-creditable bills, with vendor / GRN
// scoping, document numbers, and match status labels ready for display.
func TestSearchBillsForReturnFiltersUnpaidAndMatchesDocumentNumbers(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-RET-" + h.stamp
	invoiceNumber := "INV-RET-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		h.cleanupBill(t, billID)
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batchNumber)

	billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: invoiceNumber,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      quantity.Mul(unitPrice),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur: %v", err)
	}

	vendorID := h.fix.VendorID
	results, err := h.svc.SearchBillsForReturn(ctx, invoiceNumber, &vendorID, &receiptID, 15)
	if err != nil {
		t.Fatalf("cari faktur untuk retur: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("harus menemukan tepat 1 faktur, dapat %d", len(results))
	}
	option := results[0]
	if option.BillID != billID {
		t.Fatalf("faktur yang ditemukan harus %s, dapat %s", billID, option.BillID)
	}
	if option.VendorInvoiceNumber != invoiceNumber {
		t.Fatalf("nomor invoice harus %s, dapat %s", invoiceNumber, option.VendorInvoiceNumber)
	}
	if option.GoodsReceiptID == nil || *option.GoodsReceiptID != receiptID {
		t.Fatalf("faktur harus menautkan GRN %s", receiptID)
	}
	if option.MatchStatus != "MATCHED" || option.MatchStatusLabel != "Cocok" {
		t.Fatalf("status pencocokan harus MATCHED/Cocok, dapat %s/%s", option.MatchStatus, option.MatchStatusLabel)
	}
	if !option.RemainingCreditableAmount.Equal(decimal.NewFromInt(400000)) {
		t.Fatalf("sisa nilai kredit harus 400000, dapat %s", option.RemainingCreditableAmount)
	}

	// Pencarian nama pemasok dan nomor PO juga harus menemukan faktur yang sama.
	vendorResults, err := h.svc.SearchBillsForReturn(ctx, option.VendorName, &vendorID, nil, 15)
	if err != nil {
		t.Fatalf("cari faktur lewat nama pemasok: %v", err)
	}
	foundByVendor := false
	for _, row := range vendorResults {
		if row.BillID == billID {
			foundByVendor = true
			break
		}
	}
	if !foundByVendor {
		t.Fatal("pencarian nama pemasok harus menemukan faktur uji")
	}

	otherGRN := "00000000-0000-0000-0000-000000000001"
	empty, err := h.svc.SearchBillsForReturn(ctx, "", &vendorID, &otherGRN, 15)
	if err != nil {
		t.Fatalf("cari faktur dengan GRN lain: %v", err)
	}
	for _, row := range empty {
		if row.BillID == billID {
			t.Fatal("filter GRN lain tidak boleh mengembalikan faktur uji")
		}
	}

	if _, err := h.pool.Exec(ctx, `UPDATE purchasing.vendor_bills SET payment_status = 'PAID' WHERE id = $1::uuid`, billID); err != nil {
		t.Fatalf("tandai faktur lunas: %v", err)
	}
	paidResults, err := h.svc.SearchBillsForReturn(ctx, invoiceNumber, &vendorID, nil, 15)
	if err != nil {
		t.Fatalf("cari faktur setelah lunas: %v", err)
	}
	for _, row := range paidResults {
		if row.BillID == billID {
			t.Fatal("faktur lunas tidak boleh muncul pada pilihan retur")
		}
	}

	if _, err := h.pool.Exec(ctx, `UPDATE purchasing.vendor_bills SET payment_status = 'UNPAID', credited_amount = total_amount WHERE id = $1::uuid`, billID); err != nil {
		t.Fatalf("tandai faktur terkredit penuh: %v", err)
	}
	creditedResults, err := h.svc.SearchBillsForReturn(ctx, invoiceNumber, &vendorID, nil, 15)
	if err != nil {
		t.Fatalf("cari faktur setelah kredit penuh: %v", err)
	}
	for _, row := range creditedResults {
		if row.BillID == billID {
			t.Fatal("faktur yang nilainya sudah dikredit penuh tidak boleh muncul")
		}
	}
}
