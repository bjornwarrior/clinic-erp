package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// TestPurchaseOrderDiscountCategoriesAndCostOfGoodsSold memverifikasi empat
// kategori aturan diskon vendor: diskon baris item, diskon bertingkat kuantitas,
// diskon nilai pesanan minimum, dan diskon pembayaran cepat. Tiga kategori
// pertama harus memotong harga perolehan sehingga HPP penerimaan barang ikut
// turun; diskon pembayaran cepat bersifat informasi termin pada pesanan.
func TestPurchaseOrderDiscountCategoriesAndCostOfGoodsSold(t *testing.T) {
	h := newPurchasingHarness(t)
	ensureBoxConversion(t, h.pool, h.fix)
	ctx := context.Background()

	productID := h.fix.ProductID
	itemType := "PRODUCT"
	validFrom := time.Now().Format("2006-01-02")
	ruleIDs := make([]string, 0, 4)
	t.Cleanup(func() {
		for _, id := range ruleIDs {
			_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, id)
			_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_discount_rules WHERE id = $1::uuid`, id)
		}
	})

	createRule := func(input domain.VendorDiscountRuleInput) {
		t.Helper()
		id, err := h.svc.CreateVendorDiscountRule(ctx, input, h.fix.UserID)
		if err != nil {
			t.Fatalf("buat aturan diskon %s: %v", input.RuleCode, err)
		}
		ruleIDs = append(ruleIDs, id)
	}

	percentage := decimal.NewFromInt
	createRule(domain.VendorDiscountRuleInput{
		RuleCode: "IT-DISC-" + h.stamp, RuleName: "Diskon Baris Produk",
		VendorID: h.fix.VendorID, DiscountCategory: "ITEM_LINE_DISCOUNT",
		ItemType: &itemType, ProductID: &productID,
		DiscountValueType: "PERCENTAGE", DiscountPercentage: percentage(10),
		ValidFrom: validFrom,
	})
	createRule(domain.VendorDiscountRuleInput{
		RuleCode: "TQ-DISC-" + h.stamp, RuleName: "Diskon Tier Kuantitas",
		VendorID: h.fix.VendorID, DiscountCategory: "MINIMUM_QUANTITY_TIER",
		ItemType: &itemType, ProductID: &productID,
		MinimumQuantity:   decimal.NewFromInt(5),
		DiscountValueType: "PERCENTAGE", DiscountPercentage: percentage(5),
		ValidFrom: validFrom,
	})
	createRule(domain.VendorDiscountRuleInput{
		RuleCode: "AM-DISC-" + h.stamp, RuleName: "Diskon Nilai Pesanan",
		VendorID: h.fix.VendorID, DiscountCategory: "MINIMUM_ORDER_AMOUNT",
		MinimumOrderAmount: decimal.NewFromInt(1000000),
		DiscountValueType:  "PERCENTAGE", DiscountPercentage: percentage(2),
		ValidFrom: validFrom,
	})
	createRule(domain.VendorDiscountRuleInput{
		RuleCode: "EP-DISC-" + h.stamp, RuleName: "Diskon Pembayaran Cepat",
		VendorID: h.fix.VendorID, DiscountCategory: "EARLY_PAYMENT_TERM",
		DiscountValueType:       "PERCENTAGE",
		DiscountPercentage:      percentage(4),
		NormalPaymentTermDays:   30,
		DiscountPaymentTermDays: 10,
		ValidFrom:               validFrom,
	})

	quantity := decimal.NewFromInt(10)
	unitPrice := decimal.NewFromInt(200000)
	batchNumber := "TST-DISC-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	var orderID, receiptID string
	t.Cleanup(func() { h.cleanup(t, requestID, orderID, receiptID, batchNumber) })
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BoxUnitID, unitPrice)

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}

	// Bruto 2.000.000; diskon item 200.000; tier 5% x bruto 100.000;
	// diskon pesanan 2% x 1.700.000 = 34.000. Total diskon 334.000.
	if got := order.DiscountAmount.StringFixed(4); got != "334000.0000" {
		t.Fatalf("total diskon PO harus 334000, dapat %s", got)
	}
	if got := order.SubtotalAmount.StringFixed(4); got != "1666000.0000" {
		t.Fatalf("subtotal bersih PO harus 1666000, dapat %s", got)
	}
	if got := order.TotalAmount.StringFixed(4); got != "1666000.0000" {
		t.Fatalf("total PO harus 1666000, dapat %s", got)
	}
	if order.EarlyPaymentDiscountPercentage.StringFixed(4) != "4.0000" {
		t.Fatalf("persentase diskon pembayaran cepat harus 4, dapat %s", order.EarlyPaymentDiscountPercentage)
	}
	if order.NormalPaymentTermDays != 30 || order.DiscountPaymentTermDays != 10 {
		t.Fatalf("termin pembayaran cepat harus 10/30 hari, dapat %d/%d", order.DiscountPaymentTermDays, order.NormalPaymentTermDays)
	}
	if order.EarlyPaymentRuleID == nil {
		t.Fatal("PO harus menyimpan aturan diskon pembayaran cepat")
	}

	applied, err := h.repo.PurchaseOrderAppliedDiscounts(ctx, h.pool, orderID)
	if err != nil {
		t.Fatalf("baca diskon terterap: %v", err)
	}
	categories := map[string]bool{}
	for _, row := range applied {
		categories[row.DiscountCategory] = true
	}
	for _, expected := range []string{"ITEM_LINE_DISCOUNT", "MINIMUM_QUANTITY_TIER", "MINIMUM_ORDER_AMOUNT"} {
		if !categories[expected] {
			t.Fatalf("kategori diskon %s harus tercatat pada pesanan", expected)
		}
	}

	// Diskon harus menurunkan harga pokok penerimaan: (200.000 - 33.400) / 12.
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BoxUnitID, batchNumber)
	var layerCost string
	if err := h.pool.QueryRow(ctx, `SELECT vl.unit_cost::text
		FROM inventory.valuation_layers vl
		JOIN inventory.item_batches b ON b.id = vl.batch_id
		WHERE b.batch_number = $1`, batchNumber).Scan(&layerCost); err != nil {
		t.Fatalf("baca lapisan valuasi: %v", err)
	}
	if layerCost != "13883.3333" {
		t.Fatalf("HPP per unit dasar harus 13883.3333 setelah diskon, dapat %s", layerCost)
	}
}
