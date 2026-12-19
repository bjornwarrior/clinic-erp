package service

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

func purchasingTestDB(t *testing.T) *pgxpool.Pool {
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

type purchasingFixture struct {
	UserID       string
	OutletID     int
	CompanyID    int
	DepartmentID int
	VendorID     int
	ProductID    int
	BaseUnitID   int
	BoxUnitID    int
}

func loadPurchasingFixture(t *testing.T, pool *pgxpool.Pool) purchasingFixture {
	t.Helper()
	ctx := context.Background()
	f := purchasingFixture{}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users ORDER BY created_at LIMIT 1`).Scan(&f.UserID); err != nil {
		t.Fatalf("cari pengguna: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.outlets WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.OutletID); err != nil {
		t.Fatalf("cari cabang: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.companies WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.CompanyID); err != nil {
		t.Fatalf("cari perusahaan: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.departments WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.DepartmentID); err != nil {
		t.Fatalf("cari departemen: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.vendors WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&f.VendorID); err != nil {
		t.Fatalf("cari pemasok: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, unit_id FROM master.products WHERE weight_gram > 0 AND volume_cubic_centimeter > 0 ORDER BY id LIMIT 1`).
		Scan(&f.ProductID, &f.BaseUnitID); err != nil {
		t.Fatalf("cari produk: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM master.units WHERE code = 'BOX' LIMIT 1`).Scan(&f.BoxUnitID); err != nil {
		t.Fatalf("cari satuan BOX: %v", err)
	}
	if f.BoxUnitID == f.BaseUnitID {
		if err := pool.QueryRow(ctx, `SELECT id FROM master.units WHERE code = 'PACK' LIMIT 1`).Scan(&f.BoxUnitID); err != nil {
			t.Fatalf("cari satuan PACK: %v", err)
		}
	}
	return f
}

// ensureBoxConversion registers a temporary packaging ratio used by the
// multi-UoM receipt test.
func ensureBoxConversion(t *testing.T, pool *pgxpool.Pool, f purchasingFixture) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO master.item_unit_conversions
		(item_type, product_id, from_unit_id, to_unit_id, conversion_factor, is_default_purchase, is_default_sales, is_active)
		VALUES ('PRODUCT', $1, $2, $3, 12, true, false, true)
		ON CONFLICT (product_id, from_unit_id) WHERE product_id IS NOT NULL AND is_active = true
		DO UPDATE SET to_unit_id = EXCLUDED.to_unit_id, conversion_factor = 12, updated_at = NOW()`,
		f.ProductID, f.BoxUnitID, f.BaseUnitID); err != nil {
		t.Fatalf("siapkan konversi BOX: %v", err)
	}
}

type purchasingHarness struct {
	pool  *pgxpool.Pool
	repo  *repository.Repository
	svc   *Service
	fix   purchasingFixture
	stamp string
}

func newPurchasingHarness(t *testing.T) *purchasingHarness {
	pool := purchasingTestDB(t)
	return &purchasingHarness{
		pool:  pool,
		repo:  repository.New(pool),
		svc:   New(repository.New(pool)),
		fix:   loadPurchasingFixture(t, pool),
		stamp: time.Now().Format("20060102150405000000"),
	}
}

func (h *purchasingHarness) createApprovedPurchaseRequest(t *testing.T, quantity decimal.Decimal, unitID int) (requestID, requestItemID string) {
	t.Helper()
	ctx := context.Background()
	productID := h.fix.ProductID
	input := domain.PurchaseRequestInput{
		RequestingDepartmentID: h.fix.DepartmentID,
		DestinationOutletID:    h.fix.OutletID,
		BuyerCompanyID:         h.fix.CompanyID,
		Purpose:                "STOCK_REPLENISHMENT",
		Urgency:                "NORMAL",
		Priority:               "MEDIUM",
		Items: []domain.PurchaseRequestItemInput{{
			ItemType:          "PRODUCT",
			ProductID:         &productID,
			UnitID:            unitID,
			QuantityRequested: quantity,
			BuyerCompanyID:    h.fix.CompanyID,
		}},
	}
	id, err := h.svc.CreatePurchaseRequest(ctx, input, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PR: %v", err)
	}
	if err := h.svc.SubmitPurchaseRequest(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PR: %v", err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel1(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L1: %v", err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel2(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR L2: %v", err)
	}
	request, err := h.svc.GetPurchaseRequest(ctx, id)
	if err != nil {
		t.Fatalf("ambil PR: %v", err)
	}
	if request.Status != "APPROVED" {
		t.Fatalf("status PR harus APPROVED, dapat %s", request.Status)
	}
	return id, request.Items[0].ID
}

func (h *purchasingHarness) createApprovedPurchaseOrder(t *testing.T, requestID, requestItemID string, quantity decimal.Decimal, unitID int, unitPrice decimal.Decimal) string {
	t.Helper()
	ctx := context.Background()
	productID := h.fix.ProductID
	input := domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: h.fix.OutletID,
		PurchaseRequestIDs:  []string{requestID},
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			PurchaseRequestItemID: &requestItemID,
			ItemType:              "PRODUCT",
			ProductID:             &productID,
			UnitID:                unitID,
			QuantityOrdered:       quantity,
			UnitPrice:             unitPrice,
			BuyerCompanyID:        h.fix.CompanyID,
		}},
	}
	id, err := h.svc.CreatePurchaseOrder(ctx, input, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO: %v", err)
	}
	if err := h.svc.SubmitPurchaseOrder(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PO: %v", err)
	}
	if err := h.svc.ApprovePurchaseOrder(ctx, id, h.fix.UserID); err != nil {
		t.Fatalf("setujui PO: %v", err)
	}
	order, err := h.svc.GetPurchaseOrder(ctx, id)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	if order.Status != "APPROVED" {
		t.Fatalf("status PO harus APPROVED, dapat %s", order.Status)
	}
	return id
}

func (h *purchasingHarness) cleanup(t *testing.T, requestID, orderID, receiptID, batchNumber string) {
	t.Helper()
	ctx := context.Background()
	deleteJournalsForSourceIDs(t, h.pool, receiptID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.cost_adjustments WHERE source_document_id = $1::uuid`, receiptID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.valuation_layers WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batchNumber)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.stock_movements WHERE source_document_id = $1::uuid`, receiptID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.batch_stocks WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE batch_number = $1)`, batchNumber)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_batches WHERE batch_number = $1`, batchNumber)
	_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.product_stocks WHERE product_id = $1 AND outlet_id = $2 AND quantity = 0`, h.fix.ProductID, h.fix.OutletID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.goods_receipts WHERE id = $1::uuid`, receiptID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests WHERE id = $1::uuid`, requestID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id IN ($1::uuid, $2::uuid, $3::uuid)`, requestID, orderID, receiptID)
}

func TestPurchasingRequestOrderConversion(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(5)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	var orderID string
	t.Cleanup(func() { h.cleanup(t, requestID, orderID, "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp) })

	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BoxUnitID, decimal.NewFromInt(120000))

	var ordered string
	var status string
	if err := h.pool.QueryRow(ctx, `SELECT pri.quantity_ordered::text, pr.status
		FROM purchasing.purchase_request_items pri
		JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
		WHERE pri.id = $1::uuid`, requestItemID).Scan(&ordered, &status); err != nil {
		t.Fatalf("baca PR setelah konversi: %v", err)
	}
	if ordered != "5.0000" {
		t.Fatalf("quantity_ordered PR harus 5, dapat %s", ordered)
	}
	if status != "ORDERED" {
		t.Fatalf("status PR harus ORDERED, dapat %s", status)
	}

	var total string
	if err := h.pool.QueryRow(ctx, `SELECT total_amount::text FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID).Scan(&total); err != nil {
		t.Fatalf("baca total PO: %v", err)
	}
	if total != "600000.0000" {
		t.Fatalf("total PO harus 600000, dapat %s", total)
	}
}

func TestPurchasingMultiUnitReceiptPosting(t *testing.T) {
	h := newPurchasingHarness(t)
	ensureBoxConversion(t, h.pool, h.fix)
	ctx := context.Background()
	quantity := decimal.NewFromInt(5)
	unitPrice := decimal.NewFromInt(120000)
	batchNumber := "TST-GRN-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	var orderID, receiptID string
	t.Cleanup(func() { h.cleanup(t, requestID, orderID, receiptID, batchNumber) })
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BoxUnitID, unitPrice)

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	productID := h.fix.ProductID
	receiptInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.NewFromInt(120000),
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_WEIGHT",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BoxUnitID,
			QuantityReceived:    quantity,
			QuantityAccepted:    quantity,
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batchNumber,
		}},
	}

	preview, err := h.svc.PreviewGoodsReceiptAllocation(ctx, receiptInput)
	if err != nil {
		t.Fatalf("pratinjau alokasi: %v", err)
	}
	if len(preview.Lines) != 1 || preview.Lines[0].UnitCostIncrease.String() != "2000" {
		t.Fatalf("kenaikan HPP per unit harus 2000, dapat %+v", preview.Lines)
	}

	receiptID, err = h.svc.CreateGoodsReceipt(ctx, receiptInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN: %v", err)
	}

	var batchQty, stockQty, layerQty, layerCost string
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(SUM(bs.quantity), 0)::text
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		WHERE b.batch_number = $1`, batchNumber).Scan(&batchQty); err != nil {
		t.Fatalf("baca saldo batch: %v", err)
	}
	if batchQty != "60.0000" {
		t.Fatalf("saldo batch harus 60 unit dasar (5 BOX x 12), dapat %s", batchQty)
	}
	if err := h.pool.QueryRow(ctx, `SELECT quantity::text FROM inventory.product_stocks
		WHERE product_id = $1 AND outlet_id = $2 AND location_code = 'MAIN'`,
		h.fix.ProductID, h.fix.OutletID).Scan(&stockQty); err != nil {
		t.Fatalf("baca saldo cabang: %v", err)
	}
	var stockNumeric float64
	fmt.Sscanf(stockQty, "%f", &stockNumeric)
	if stockNumeric < 60 {
		t.Fatalf("saldo cabang minimal 60, dapat %s", stockQty)
	}
	if err := h.pool.QueryRow(ctx, `SELECT vl.quantity_remaining::text, vl.unit_cost::text
		FROM inventory.valuation_layers vl
		JOIN inventory.item_batches b ON b.id = vl.batch_id
		WHERE b.batch_number = $1`, batchNumber).Scan(&layerQty, &layerCost); err != nil {
		t.Fatalf("baca lapisan valuasi: %v", err)
	}
	if layerQty != "60.0000" {
		t.Fatalf("lapisan valuasi harus 60 unit dasar, dapat %s", layerQty)
	}
	if layerCost != "12000.0000" {
		t.Fatalf("HPP per unit dasar harus 12000 (10000 + ongkir 2000), dapat %s", layerCost)
	}

	var status string
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.goods_receipts WHERE id = $1::uuid`, receiptID).Scan(&status); err != nil {
		t.Fatalf("baca status GRN: %v", err)
	}
	if status != "RECEIVED" {
		t.Fatalf("status GRN harus RECEIVED, dapat %s", status)
	}
	if err := h.pool.QueryRow(ctx, `SELECT status FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID).Scan(&status); err != nil {
		t.Fatalf("baca status PO: %v", err)
	}
	if status != "RECEIVED" {
		t.Fatalf("status PO harus RECEIVED, dapat %s", status)
	}

	var movementCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM inventory.stock_movements
		WHERE movement_type = 'PURCHASE_RECEIPT' AND source_document_type = 'GOODS_RECEIPT' AND source_document_id = $1::uuid`,
		receiptID).Scan(&movementCount); err != nil {
		t.Fatalf("hitung mutasi stok: %v", err)
	}
	if movementCount != 1 {
		t.Fatalf("harus ada 1 mutasi PURCHASE_RECEIPT, dapat %d", movementCount)
	}
}

func TestCostAllocationMethodsPrecise(t *testing.T) {
	p1 := 1
	zero := decimal.Zero
	sources := []allocationSource{
		{ItemType: "PRODUCT", ProductID: &p1, ItemCode: "A", ItemName: "Item A",
			BaseQuantityAccepted: decimal.NewFromInt(10), BaseUnitCost: decimal.NewFromInt(1000),
			WeightGram: decimal.NewFromInt(100), VolumeCubicCentimeter: decimal.NewFromInt(50)},
		{ItemType: "PRODUCT", ProductID: &p1, ItemCode: "B", ItemName: "Item B",
			BaseQuantityAccepted: decimal.NewFromInt(30), BaseUnitCost: decimal.NewFromInt(2000),
			WeightGram: decimal.NewFromInt(300), VolumeCubicCentimeter: decimal.NewFromInt(100)},
		{ItemType: "PRODUCT", ProductID: &p1, ItemCode: "C", ItemName: "Item C",
			BaseQuantityAccepted: decimal.NewFromInt(60), BaseUnitCost: decimal.NewFromInt(500),
			WeightGram: decimal.NewFromInt(50), VolumeCubicCentimeter: decimal.NewFromInt(200)},
	}
	shipping := decimal.NewFromInt(1000000)

	cases := []struct {
		method string
		first  string
		second string
		third  string
	}{
		{"BY_QUANTITY", "100000", "300000", "600000"},
		{"BY_VALUE", "100000", "600000", "300000"},
		{"BY_WEIGHT", "76923.0769", "692307.6923", "230769.2308"},
		{"BY_VOLUME", "32258.0645", "193548.3871", "774193.5484"},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			result, err := calculateCostAllocation(sources, shipping, tc.method)
			if err != nil {
				t.Fatalf("alokasi %s gagal: %v", tc.method, err)
			}
			got := []string{
				result.Lines[0].AllocatedAmount.String(),
				result.Lines[1].AllocatedAmount.String(),
				result.Lines[2].AllocatedAmount.String(),
			}
			want := []string{tc.first, tc.second, tc.third}
			sum := zero
			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("alokasi %s baris %d harus %s, dapat %s", tc.method, i+1, want[i], got[i])
				}
				sum = sum.Add(result.Lines[i].AllocatedAmount)
			}
			if !sum.Equal(shipping) {
				t.Fatalf("total alokasi %s harus %s, dapat %s", tc.method, shipping, sum)
			}
		})
	}

	if _, err := calculateCostAllocation(sources, shipping, "BY_UNKNOWN"); err == nil {
		t.Fatal("metode alokasi tidak dikenal harus ditolak")
	}
	zeroDim := []allocationSource{{ItemType: "PRODUCT", ProductID: &p1, ItemName: "Tanpa Berat", BaseQuantityAccepted: decimal.NewFromInt(1)}}
	if _, err := calculateCostAllocation(zeroDim, shipping, "BY_WEIGHT"); err == nil {
		t.Fatal("BY_WEIGHT dengan berat 0 harus ditolak")
	}
	if _, err := calculateCostAllocation(zeroDim, shipping, "BY_VOLUME"); err == nil {
		t.Fatal("BY_VOLUME dengan volume 0 harus ditolak")
	}
}

func (h *purchasingHarness) createPostedReceipt(t *testing.T, orderID string, acceptedQuantity decimal.Decimal, unitID int, batchNumber string) string {
	t.Helper()
	ctx := context.Background()
	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	productID := h.fix.ProductID
	input := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    order.BuyerCompanyID,
		DestinationOutletID:  order.DestinationOutletID,
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_QUANTITY",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              unitID,
			QuantityReceived:    acceptedQuantity,
			QuantityAccepted:    acceptedQuantity,
			QuantityRejected:    decimal.Zero,
			BatchNumber:         &batchNumber,
		}},
	}
	receiptID, err := h.svc.CreateGoodsReceipt(ctx, input, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN: %v", err)
	}
	return receiptID
}

func (h *purchasingHarness) cleanupBill(t *testing.T, billID string) {
	t.Helper()
	ctx := context.Background()
	deleteJournalsForSourceIDs(t, h.pool, billID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, billID)
	_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.vendor_bills WHERE id = $1::uuid`, billID)
}

func TestThreeWayMatchingMatched(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-MATCH-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		h.cleanupBill(t, billID)
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, quantity, h.fix.BaseUnitID, batchNumber)

	billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-MATCHED-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      quantity.Mul(unitPrice),
		TaxAmount:           decimal.Zero,
		ShippingFeeAmount:   decimal.Zero,
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur: %v", err)
	}

	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur: %v", err)
	}
	if bill.MatchStatus != "MATCHED" {
		t.Fatalf("status pencocokan harus MATCHED, dapat %s", bill.MatchStatus)
	}
	if !bill.IsQuantityMatched || !bill.IsPriceMatched || !bill.IsTaxMatched {
		t.Fatalf("ketiga parameter harus cocok, dapat qty=%v price=%v tax=%v",
			bill.IsQuantityMatched, bill.IsPriceMatched, bill.IsTaxMatched)
	}
	if !bill.QuantityVariance.IsZero() || !bill.PriceVarianceAmount.IsZero() {
		t.Fatalf("selisih harus nol, dapat qty=%s price=%s", bill.QuantityVariance, bill.PriceVarianceAmount)
	}
	if len(bill.Items) != 1 || !bill.Items[0].ReceivedValue.Equal(decimal.NewFromInt(400000)) {
		t.Fatalf("nilai diterima per item harus 400000, dapat %+v", bill.Items)
	}
	if bill.GoodsReceiptID == nil || *bill.GoodsReceiptID != receiptID {
		t.Fatalf("faktur harus merujuk GRN terakhir %s", receiptID)
	}
}

func TestThreeWayMatchingDiscrepancyRematchForceApprove(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(5)
	accepted := decimal.NewFromInt(3)
	unitPrice := decimal.NewFromInt(100000)
	batchNumber := "TST-DISC-" + h.stamp

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BaseUnitID)
	var orderID, receiptID, billID string
	t.Cleanup(func() {
		h.cleanupBill(t, billID)
		h.cleanup(t, requestID, orderID, receiptID, batchNumber)
	})
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BaseUnitID, unitPrice)
	receiptID = h.createPostedReceipt(t, orderID, accepted, h.fix.BaseUnitID, batchNumber)

	billID, err := h.svc.CreateVendorBill(ctx, domain.VendorBillInput{
		VendorInvoiceNumber: "INV-DISC-" + h.stamp,
		PurchaseOrderID:     orderID,
		BillDate:            time.Now().Format("2006-01-02"),
		DueDate:             time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		SubtotalAmount:      accepted.Mul(unitPrice),
	}, h.fix.UserID)
	if err != nil {
		t.Fatalf("catat faktur: %v", err)
	}

	bill, err := h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur: %v", err)
	}
	if bill.MatchStatus != "DISCREPANCY" {
		t.Fatalf("status pencocokan harus DISCREPANCY, dapat %s", bill.MatchStatus)
	}
	if bill.IsQuantityMatched {
		t.Fatal("kuantitas seharusnya tidak cocok karena baru 3 dari 5 diterima")
	}
	if !bill.QuantityVariance.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("selisih kuantitas harus 2, dapat %s", bill.QuantityVariance)
	}
	if !bill.IsPriceMatched {
		t.Fatalf("harga barang diterima seharusnya cocok, selisih %s", bill.PriceVarianceAmount)
	}

	if err := h.svc.RematchVendorBill(ctx, billID, h.fix.UserID); err != nil {
		t.Fatalf("cocokkan ulang: %v", err)
	}
	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah rematch: %v", err)
	}
	if bill.MatchStatus != "DISCREPANCY" {
		t.Fatalf("rematch tanpa GRN susulan harus tetap DISCREPANCY, dapat %s", bill.MatchStatus)
	}

	if err := h.svc.ForceApproveVendorBill(ctx, billID, h.fix.UserID, domain.ForceApproveInput{}); err == nil {
		t.Fatal("persetujuan paksa tanpa catatan selisih harus ditolak")
	}
	notes := "Selisih kuantitas disetujui karena sisa barang tidak akan dikirim vendor."
	if err := h.svc.ForceApproveVendorBill(ctx, billID, h.fix.UserID, domain.ForceApproveInput{DiscrepancyNotes: notes}); err != nil {
		t.Fatalf("setujui paksa: %v", err)
	}
	bill, err = h.svc.GetVendorBill(ctx, billID)
	if err != nil {
		t.Fatalf("ambil faktur setelah force approve: %v", err)
	}
	if bill.MatchStatus != "FORCE_APPROVED" {
		t.Fatalf("status harus FORCE_APPROVED, dapat %s", bill.MatchStatus)
	}
	if bill.DiscrepancyNotes == nil || *bill.DiscrepancyNotes != notes {
		t.Fatalf("catatan selisih harus tersimpan, dapat %v", bill.DiscrepancyNotes)
	}
	if bill.VerifiedByUserID == nil || *bill.VerifiedByUserID != h.fix.UserID || bill.VerifiedAt == nil {
		t.Fatal("verifikator dan waktu persetujuan harus tercatat")
	}
	if err := h.svc.RematchVendorBill(ctx, billID, h.fix.UserID); err == nil {
		t.Fatal("rematch pada faktur FORCE_APPROVED harus ditolak")
	}

	var auditCount int
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM purchasing.purchasing_audit_logs
		WHERE entity_type = 'VENDOR_BILL' AND entity_id = $1::uuid
		  AND action IN ('CREATED', 'REMATCHED', 'FORCE_APPROVED')`, billID).Scan(&auditCount); err != nil {
		t.Fatalf("hitung audit faktur: %v", err)
	}
	if auditCount != 3 {
		t.Fatalf("harus ada 3 audit faktur (CREATED, REMATCHED, FORCE_APPROVED), dapat %d", auditCount)
	}
}
