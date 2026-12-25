package service

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// cleanupDevicePurchaseDocuments removes the PR/PO documents created by the
// procurement form tests so the shared development database stays clean.
func cleanupDevicePurchaseDocuments(t *testing.T, h *purchasingHarness, requestID, orderID string) {
	t.Helper()
	ctx := context.Background()
	if orderID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, orderID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_orders WHERE id = $1::uuid`, orderID)
	}
	if requestID != "" {
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id = $1::uuid`, requestID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM purchasing.purchase_requests WHERE id = $1::uuid`, requestID)
	}
}

func createApprovedDevicePurchaseRequest(t *testing.T, h *purchasingHarness, pcsUnitID int, quantity int,
	deviceType, deviceName, brand, model string) (string, string) {
	t.Helper()
	ctx := context.Background()
	created, err := h.svc.CreatePurchaseRequest(ctx, domain.PurchaseRequestInput{
		RequestingDepartmentID: h.fix.DepartmentID,
		DestinationOutletID:    h.fix.OutletID,
		BuyerCompanyID:         h.fix.CompanyID,
		Purpose:                "STOCK_REPLENISHMENT",
		Urgency:                "NORMAL",
		Priority:               "MEDIUM",
		Items: []domain.PurchaseRequestItemInput{{
			ItemType:          "DEVICE",
			DeviceType:        &deviceType,
			DeviceName:        &deviceName,
			DeviceBrand:       &brand,
			DeviceModel:       &model,
			UnitID:            pcsUnitID,
			QuantityRequested: decimal.NewFromInt(int64(quantity)),
			BuyerCompanyID:    h.fix.CompanyID,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PR perangkat: %v", err)
	}
	requestID := created
	if err := h.svc.SubmitPurchaseRequest(ctx, requestID, h.fix.UserID); err != nil {
		t.Fatalf("ajukan PR perangkat: %v", err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel1(ctx, requestID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR perangkat L1: %v", err)
	}
	if err := h.svc.ApprovePurchaseRequestLevel2(ctx, requestID, h.fix.UserID); err != nil {
		t.Fatalf("setujui PR perangkat L2: %v", err)
	}
	request, err := h.svc.GetPurchaseRequest(ctx, requestID)
	if err != nil {
		t.Fatalf("ambil PR perangkat: %v", err)
	}
	if len(request.Items) != 1 {
		t.Fatalf("PR perangkat harus punya satu baris, dapat %d", len(request.Items))
	}
	item := request.Items[0]
	if item.DeviceName == nil || *item.DeviceName != deviceName {
		t.Fatalf("nama perangkat PR harus %s, dapat %v", deviceName, item.DeviceName)
	}
	return requestID, item.ID
}

// TestDevicePurchaseRequestToOrderInheritsSpecification reproduces the reported
// "data pengadaan tidak valid: nama perangkat wajib diisi" failure: converting an
// approved DEVICE purchase request into a purchase order without re-typing the
// specification must inherit the PR metadata instead of rejecting the payload.
func TestDevicePurchaseRequestToOrderInheritsSpecification(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)

	requestID, requestItemID := createApprovedDevicePurchaseRequest(t, h, f.PCSUnitID, 2,
		"MEDICAL", "USG Portable", "GE Healthcare", "Voluson P8")
	var orderID string
	t.Cleanup(func() { cleanupDevicePurchaseDocuments(t, h, requestID, orderID) })

	// The conversion payload mirrors the UI: only the identity of the linked PR
	// line is sent, the device metadata fields stay empty.
	orderID, err := h.svc.CreatePurchaseOrder(ctx, domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: h.fix.OutletID,
		PurchaseRequestIDs:  []string{requestID},
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			PurchaseRequestItemID: &requestItemID,
			ItemType:              "DEVICE",
			UnitID:                f.PCSUnitID,
			QuantityOrdered:       decimal.NewFromInt(2),
			UnitPrice:             decimal.NewFromInt(65000000),
			BuyerCompanyID:        h.fix.CompanyID,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("konversi PR perangkat ke PO harus mewarisi spesifikasi: %v", err)
	}

	var itemType, deviceType, deviceName, brand, model string
	var productID, ingredientID *int
	var linkedRequestItem *string
	if err := h.pool.QueryRow(ctx, `SELECT item_type, COALESCE(device_type, ''), COALESCE(device_name, ''),
		COALESCE(device_brand, ''), COALESCE(device_model, ''), product_id, ingredient_id,
		purchase_request_item_id::text
		FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID).
		Scan(&itemType, &deviceType, &deviceName, &brand, &model, &productID, &ingredientID, &linkedRequestItem); err != nil {
		t.Fatalf("baca baris PO perangkat: %v", err)
	}
	if itemType != "DEVICE" {
		t.Fatalf("jenis item PO harus DEVICE, dapat %s", itemType)
	}
	if deviceType != "MEDICAL" || deviceName != "USG Portable" || brand != "GE Healthcare" || model != "Voluson P8" {
		t.Fatalf("spesifikasi PO harus disalin dari PR, dapat %s/%s/%s/%s", deviceType, deviceName, brand, model)
	}
	if productID != nil || ingredientID != nil {
		t.Fatalf("baris perangkat tidak boleh memakai produk/bahan: %v/%v", productID, ingredientID)
	}
	if linkedRequestItem == nil || *linkedRequestItem != requestItemID {
		t.Fatalf("PO harus tetap tertaut ke baris PR %s, dapat %v", requestItemID, linkedRequestItem)
	}

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO perangkat: %v", err)
	}
	if len(order.Items) != 1 || order.Items[0].DeviceName == nil || *order.Items[0].DeviceName != "USG Portable" {
		t.Fatalf("detail PO harus memuat nama perangkat, dapat %+v", order.Items)
	}
}

// TestDeviceDirectPurchaseOrderStoresSpecification proves a direct PO (no PR)
// keeps the specification typed by the buyer and rejects an empty name.
func TestDeviceDirectPurchaseOrderStoresSpecification(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	f := loadDeviceFixture(t, h)

	deviceType, deviceName, brand, model := "POS", "Kasir Kasirta", "Epson", "TM-T82"
	var orderID string
	t.Cleanup(func() { cleanupDevicePurchaseDocuments(t, h, "", orderID) })

	orderID, err := h.svc.CreatePurchaseOrder(ctx, domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: h.fix.OutletID,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			ItemType:        "DEVICE",
			DeviceType:      &deviceType,
			DeviceName:      &deviceName,
			DeviceBrand:     &brand,
			DeviceModel:     &model,
			UnitID:          f.PCSUnitID,
			QuantityOrdered: decimal.NewFromInt(3),
			UnitPrice:       decimal.NewFromInt(4500000),
			BuyerCompanyID:  h.fix.CompanyID,
		}},
	}, h.fix.UserID, nil)
	if err != nil {
		t.Fatalf("buat PO perangkat langsung: %v", err)
	}

	var storedType, storedName, storedBrand, storedModel string
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE(device_type, ''), COALESCE(device_name, ''),
		COALESCE(device_brand, ''), COALESCE(device_model, '')
		FROM purchasing.purchase_order_items WHERE purchase_order_id = $1::uuid`, orderID).
		Scan(&storedType, &storedName, &storedBrand, &storedModel); err != nil {
		t.Fatalf("baca spesifikasi PO perangkat: %v", err)
	}
	if storedType != "POS" || storedName != "Kasir Kasirta" || storedBrand != "Epson" || storedModel != "TM-T82" {
		t.Fatalf("spesifikasi PO langsung tidak tersimpan: %s/%s/%s/%s", storedType, storedName, storedBrand, storedModel)
	}

	// A device line without a name and without a PR reference must be rejected
	// with the human-readable validation message surfaced by the UI.
	blank, unknownType := "   ", "OTHER"
	_, err = h.svc.CreatePurchaseOrder(ctx, domain.PurchaseOrderInput{
		VendorID:            h.fix.VendorID,
		BuyerCompanyID:      h.fix.CompanyID,
		DestinationOutletID: h.fix.OutletID,
		CurrencyCode:        "IDR",
		ExchangeRate:        decimal.NewFromInt(1),
		Items: []domain.PurchaseOrderItemInput{{
			ItemType:        "DEVICE",
			DeviceType:      &unknownType,
			DeviceName:      &blank,
			UnitID:          f.PCSUnitID,
			QuantityOrdered: decimal.NewFromInt(1),
			UnitPrice:       decimal.NewFromInt(1000000),
			BuyerCompanyID:  h.fix.CompanyID,
		}},
	}, h.fix.UserID, nil)
	if err == nil {
		t.Fatal("PO perangkat tanpa nama harus ditolak")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "nama perangkat wajib diisi") {
		t.Fatalf("pesan kesalahan harus menyebut nama perangkat, dapat %v", err)
	}
}
