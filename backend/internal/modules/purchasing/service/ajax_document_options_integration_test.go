package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func firstString(t *testing.T, h *purchasingHarness, query string, args ...any) string {
	t.Helper()
	var value string
	if err := h.pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

// TestPurchaseOrderDocumentOptionsPODPrefillAndFreightGuard memastikan opsi
// combobox PO dapat dicari lewat nomor PO, pemasok, cabang, dan nomor PR;
// metadata jumlah item, status, tautan surat jalan POD, serta total ongkos
// kirim modul pengiriman ikut terbawa; GRN menolak ongkos kirim ganda.
func TestPurchaseOrderDocumentOptionsPODPrefillAndFreightGuard(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(5)
	unitPrice := decimal.NewFromInt(120000)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	var orderID string
	t.Cleanup(func() { h.cleanup(t, requestID, orderID, "", "noop-ajax-"+h.stamp) })
	orderID = h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BoxUnitID, unitPrice)

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}
	if len(order.Items) == 0 {
		t.Fatal("PO uji harus memiliki item")
	}

	var courierID int
	if err := h.pool.QueryRow(ctx, `SELECT id FROM master.couriers WHERE is_active = true ORDER BY id LIMIT 1`).Scan(&courierID); err != nil {
		t.Fatalf("cari kurir: %v", err)
	}
	shipmentNumber := "TST-SHP-AJAX-" + h.stamp
	var shipmentID string
	if err := h.pool.QueryRow(ctx, `INSERT INTO delivery.shipments
		(shipment_number, company_id, reference_type, reference_id, courier_id,
		 source_outlet_id, target_outlet_id, origin_address, destination_address, status,
		 delivered_at, created_by_user_id, shipment_scope)
		VALUES ($1, $2, 'PURCHASE_ORDER', $3::uuid, $4, NULL, $5, 'Gudang Vendor', 'Cabang Penerima', 'DELIVERED',
		        NOW(), $6, 'EXTERNAL_INBOUND')
		RETURNING id::text`,
		shipmentNumber, h.fix.CompanyID, orderID, courierID, h.fix.OutletID, h.fix.UserID).Scan(&shipmentID); err != nil {
		t.Fatalf("buat surat jalan POD uji: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `DELETE FROM delivery.shipments WHERE id = $1::uuid`, shipmentID)
	})

	productID := h.fix.ProductID
	if _, err := h.pool.Exec(ctx, `INSERT INTO delivery.shipment_items
		(shipment_id, item_type, product_id, unit_id, quantity_shipped, quantity_received, quantity_damaged)
		VALUES ($1::uuid, 'PRODUCT', $2, $3, 5, 4, 1)`,
		shipmentID, productID, h.fix.BoxUnitID); err != nil {
		t.Fatalf("buat item POD uji: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO delivery.freight_costs
		(shipment_id, company_id, cost_type, amount, payment_bearer, payment_status)
		VALUES ($1::uuid, $2, 'BASE_FREIGHT', 25000, 'BUYER', 'UNPAID')`,
		shipmentID, h.fix.CompanyID); err != nil {
		t.Fatalf("buat ongkos kirim pengiriman uji: %v", err)
	}

	prNumber := firstString(t, h, `SELECT purchase_request_number FROM purchasing.purchase_requests WHERE id = $1::uuid`, requestID)
	vendorName := firstString(t, h, `SELECT name FROM master.vendors WHERE id = $1`, h.fix.VendorID)
	outletName := firstString(t, h, `SELECT name FROM master.outlets WHERE id = $1`, h.fix.OutletID)

	searches := []struct {
		label string
		query string
	}{
		{"nomor PO", order.PurchaseOrderNumber},
		{"nama pemasok", vendorName},
		{"nama cabang tujuan", outletName},
		{"nomor PR", prNumber},
	}
	for _, search := range searches {
		rows, err := h.svc.PurchaseOrderOptions(ctx, nil, search.query, 15)
		if err != nil {
			t.Fatalf("cari PO via %s: %v", search.label, err)
		}
		var found *domain.PurchaseOrderRow
		for i := range rows {
			if rows[i].ID == orderID {
				found = &rows[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("PO %s harus ditemukan lewat pencarian %s (%q)", order.PurchaseOrderNumber, search.label, search.query)
		}
		if found.StatusLabel == "" {
			t.Fatalf("label status PO %s wajib terisi", order.PurchaseOrderNumber)
		}
		if found.ItemCount != len(found.Items) || found.ItemCount == 0 {
			t.Fatalf("jumlah item PO harus %d, dapat %d", len(found.Items), found.ItemCount)
		}
		if !found.HasDeliveryFreight {
			t.Fatalf("PO %s harus mendeteksi ongkos kirim modul pengiriman", order.PurchaseOrderNumber)
		}
		if found.DeliveryFreightTotal.StringFixed(0) != "25000" {
			t.Fatalf("total ongkos kirim pengiriman harus 25000, dapat %s", found.DeliveryFreightTotal.StringFixed(0))
		}
		if len(found.LinkedShipments) != 1 || found.LinkedShipments[0].Status != "DELIVERED" {
			t.Fatalf("PO harus memiliki 1 surat jalan DELIVERED, dapat %+v", found.LinkedShipments)
		}
		podItems := found.LinkedShipments[0].Items
		if len(podItems) != 1 {
			t.Fatalf("surat jalan harus memiliki 1 item POD, dapat %d", len(podItems))
		}
		if podItems[0].QuantityReceived.StringFixed(0) != "4" || podItems[0].QuantityDamaged.StringFixed(0) != "1" {
			t.Fatalf("kuantitas POD harus diterima 4 dan rusak 1, dapat %s/%s",
				podItems[0].QuantityReceived.StringFixed(0), podItems[0].QuantityDamaged.StringFixed(0))
		}
	}

	receiptInput := domain.GoodsReceiptInput{
		PurchaseOrderID:      orderID,
		ReceiverCompanyID:    h.fix.CompanyID,
		DestinationOutletID:  h.fix.OutletID,
		ShippingCost:         decimal.NewFromInt(50000),
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_VALUE",
		Items: []domain.GoodsReceiptItemInput{{
			PurchaseOrderItemID: order.Items[0].ID,
			ItemType:            "PRODUCT",
			ProductID:           &productID,
			UnitID:              h.fix.BoxUnitID,
			QuantityReceived:    decimal.NewFromInt(4),
			QuantityAccepted:    decimal.NewFromInt(4),
			QuantityRejected:    decimal.Zero,
		}},
	}
	if _, err := h.svc.CreateGoodsReceipt(ctx, receiptInput, h.fix.UserID, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("GRN dengan ongkos kirim ganda harus ditolak ErrInvalidInput, dapat: %v", err)
	} else if !strings.Contains(err.Error(), "ongkos kirim sudah tercatat") {
		t.Fatalf("pesan penolakan ongkos kirim ganda harus jelas, dapat: %v", err)
	}
}

// TestBillingOptionsAndReturnableGRNSearch memastikan combobox faktur pemasok
// dapat mencari berdasarkan nomor GRN dan membawa metadata tagihan, sedangkan
// combobox retur menemukan GRN terposting yang stok batch-nya masih tersedia.
func TestBillingOptionsAndReturnableGRNSearch(t *testing.T) {
	h := newPurchasingHarness(t)
	ensureBoxConversion(t, h.pool, h.fix)
	ctx := context.Background()
	quantity := decimal.NewFromInt(5)
	unitPrice := decimal.NewFromInt(120000)
	batchNumber := "TST-AJAX-RET-" + h.stamp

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
		ShippingCost:         decimal.Zero,
		ShippingCostPaidBy:   "BUYER",
		CostAllocationMethod: "BY_VALUE",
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
	receiptID, err = h.svc.CreateGoodsReceipt(ctx, receiptInput, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat GRN uji: %v", err)
	}
	if err := h.svc.PostGoodsReceipt(ctx, receiptID, h.fix.UserID); err != nil {
		t.Fatalf("posting GRN uji: %v", err)
	}
	receipt, err := h.svc.GetGoodsReceipt(ctx, receiptID)
	if err != nil {
		t.Fatalf("ambil GRN uji: %v", err)
	}
	if len(receipt.Items) == 0 {
		t.Fatal("GRN uji harus memiliki item")
	}
	if receipt.Items[0].AvailableBatchQuantity == nil || !receipt.Items[0].AvailableBatchQuantity.GreaterThan(decimal.Zero) {
		t.Fatalf("kuantitas batch tersedia wajib terisi setelah posting, dapat %+v", receipt.Items[0].AvailableBatchQuantity)
	}

	vendorName := firstString(t, h, `SELECT name FROM master.vendors WHERE id = $1`, h.fix.VendorID)
	outletName := firstString(t, h, `SELECT name FROM master.outlets WHERE id = $1`, h.fix.OutletID)
	billingSearches := []struct {
		label string
		query string
	}{
		{"nomor PO", order.PurchaseOrderNumber},
		{"nama pemasok", vendorName},
		{"nama cabang tujuan", outletName},
		{"nomor GRN", receipt.GoodsReceiptNumber},
	}
	for _, search := range billingSearches {
		rows, err := h.svc.BillingOptions(ctx, nil, search.query, 15)
		if err != nil {
			t.Fatalf("cari opsi faktur via %s: %v", search.label, err)
		}
		var found *domain.BillingOrderOption
		for i := range rows {
			if rows[i].PurchaseOrderID == orderID {
				found = &rows[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("PO %s harus muncul pada opsi faktur lewat %s (%q)", order.PurchaseOrderNumber, search.label, search.query)
		}
		if found.StatusLabel == "" {
			t.Fatalf("label status PO pada opsi faktur wajib terisi")
		}
		if found.ItemCount == 0 || found.GRNCount < 1 {
			t.Fatalf("metadata item/GRN wajib terisi: item=%d grn=%d", found.ItemCount, found.GRNCount)
		}
		if !found.ReceivedValue.GreaterThan(decimal.Zero) || !found.TotalAmount.GreaterThan(decimal.Zero) {
			t.Fatalf("nilai diterima dan total PO harus positif: %s / %s", found.ReceivedValue, found.TotalAmount)
		}
	}

	returnable, err := h.svc.ReturnableGoodsReceipts(ctx, nil, receipt.GoodsReceiptNumber, 15)
	if err != nil {
		t.Fatalf("cari GRN layak retur: %v", err)
	}
	var foundReturnable *domain.ReturnableGoodsReceiptOption
	for i := range returnable {
		if returnable[i].ID == receiptID {
			foundReturnable = &returnable[i]
			break
		}
	}
	if foundReturnable == nil {
		t.Fatalf("GRN %s harus muncul pada pencarian GRN layak retur", receipt.GoodsReceiptNumber)
	}
	if foundReturnable.StatusLabel == "" || foundReturnable.ItemCount == 0 {
		t.Fatalf("metadata GRN layak retur tidak lengkap: %+v", foundReturnable)
	}
	if !foundReturnable.TotalAmount.GreaterThan(decimal.Zero) {
		t.Fatalf("nilai GRN layak retur harus positif, dapat %s", foundReturnable.TotalAmount)
	}
	if foundReturnable.VendorName != vendorName || foundReturnable.OutletName != outletName {
		t.Fatalf("vendor/cabang GRN layak retur salah: %s / %s", foundReturnable.VendorName, foundReturnable.OutletName)
	}
}
