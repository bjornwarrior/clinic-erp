package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// linkTriageItemRequest attaches a minimal item request to an existing PR so
// the approved-request picker exercises the triage lineage joins exactly like
// a PR created from the Item Request triage flow.
func (h *purchasingHarness) linkTriageItemRequest(t *testing.T, requestID, requestItemID, quantity string) string {
	t.Helper()
	ctx := context.Background()
	var itemRequestID string
	number := "IR-TST-" + h.stamp
	if err := h.pool.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, needed_by_date, status)
		VALUES ($1, $2, $3, $4::uuid, 'OUTLET_REPLENISHMENT', 'NORMAL', CURRENT_DATE, 'PROCESSING')
		RETURNING id::text`, number, h.fix.OutletID, h.fix.DepartmentID, h.fix.UserID).Scan(&itemRequestID); err != nil {
		t.Fatalf("buat item request uji: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `UPDATE purchasing.purchase_requests SET item_request_id = $2::uuid WHERE id = $1::uuid`,
		requestID, itemRequestID); err != nil {
		t.Fatalf("tautkan item request ke PR: %v", err)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO inventory.item_request_purchase_request_links
		(item_request_id, item_request_item_id, purchase_request_id, purchase_request_item_id, quantity, status)
		VALUES ($1::uuid, NULL, $2::uuid, $3::uuid, $4::numeric, 'ACTIVE')`,
		itemRequestID, requestID, requestItemID, quantity); err != nil {
		t.Fatalf("buat tautan item request: %v", err)
	}
	return itemRequestID
}

// TestApprovedPurchaseRequestsReadsManualAndTriageRows protects
// GET /purchasing/requests/approved from the column/scan mismatch that used to
// surface as HTTP 500, and verifies the item detail array is complete.
func TestApprovedPurchaseRequestsReadsManualAndTriageRows(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(4)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	itemRequestID := h.linkTriageItemRequest(t, requestID, requestItemID, "4")
	t.Cleanup(func() {
		h.cleanup(t, requestID, "00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp)
		_, _ = h.pool.Exec(ctx, `DELETE FROM inventory.item_requests WHERE id = $1::uuid`, itemRequestID)
	})

	rows, err := h.svc.ApprovedPurchaseRequests(ctx, &h.fix.OutletID)
	if err != nil {
		t.Fatalf("daftar PR disetujui: %v", err)
	}
	var found *domain.PurchaseRequestRow
	for i := range rows {
		if rows[i].ID == requestID {
			found = &rows[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("PR %s harus muncul pada daftar siap PO", requestID)
	}
	if found.BuyerCompanyID != h.fix.CompanyID {
		t.Fatalf("buyer_company_id harus %d, dapat %d", h.fix.CompanyID, found.BuyerCompanyID)
	}
	if len(found.Items) != 1 {
		t.Fatalf("PR harus memiliki 1 baris item, dapat %d", len(found.Items))
	}
	item := found.Items[0]
	if item.ItemName == "" || item.ItemCode == "" || item.UnitName == "" {
		t.Fatalf("rincian item harus lengkap, dapat %+v", item)
	}
	if item.RemainingQuantity.LessThanOrEqual(decimal.Zero) {
		t.Fatalf("sisa kuantitas harus > 0, dapat %s", item.RemainingQuantity)
	}
	if len(found.SourceItemRequestNumbers) != 1 || found.SourceItemRequestNumbers[0] != "IR-TST-"+h.stamp {
		t.Fatalf("nomor item request sumber harus terbaca, dapat %v", found.SourceItemRequestNumbers)
	}
}

// TestPurchaseOrderListExposesAuditTrail verifies GET /purchasing/orders ships
// the submission/approval chronology and accepts the new sort columns.
func TestPurchaseOrderListExposesAuditTrail(t *testing.T) {
	h := newPurchasingHarness(t)
	ctx := context.Background()
	quantity := decimal.NewFromInt(3)

	requestID, requestItemID := h.createApprovedPurchaseRequest(t, quantity, h.fix.BoxUnitID)
	orderID := h.createApprovedPurchaseOrder(t, requestID, requestItemID, quantity, h.fix.BoxUnitID, decimal.NewFromInt(150000))
	t.Cleanup(func() {
		h.cleanup(t, requestID, orderID, "00000000-0000-0000-0000-000000000000", "noop-"+h.stamp)
	})

	order, err := h.svc.GetPurchaseOrder(ctx, orderID)
	if err != nil {
		t.Fatalf("ambil PO: %v", err)
	}

	for _, sortBy := range []string{"created_at", "submitted_at", "approved_at"} {
		page, err := h.svc.ListPurchaseOrders(ctx, domain.PurchaseOrderFilter{
			OutletID: &h.fix.OutletID,
			Search:   order.PurchaseOrderNumber,
			Page:     1,
			Limit:    50,
			SortBy:   sortBy,
			SortDir:  "desc",
		}, &h.fix.OutletID)
		if err != nil {
			t.Fatalf("daftar PO urut %s: %v", sortBy, err)
		}
		if len(page.Items) == 0 {
			t.Fatalf("PO %s harus muncul saat urut %s", order.PurchaseOrderNumber, sortBy)
		}
		row := page.Items[0]
		if row.ID != orderID {
			t.Fatalf("baris pertama harus PO uji, dapat %s", row.ID)
		}
		if row.CreatedByName == nil || *row.CreatedByName == "" {
			t.Fatalf("created_by_name harus terisi")
		}
		if row.SubmittedAt == nil {
			t.Fatalf("submitted_at harus terisi dari audit SUBMITTED")
		}
		if row.SubmittedByName == nil || *row.SubmittedByName == "" {
			t.Fatalf("submitted_by_name harus terisi")
		}
		if row.ApprovedAt == nil {
			t.Fatalf("approved_at harus terisi")
		}
		if row.ApprovedByName == nil || *row.ApprovedByName == "" {
			t.Fatalf("approved_by_name harus terisi")
		}
		if row.CancelledAt != nil || row.RejectedReason != nil {
			t.Fatalf("PO aktif tidak boleh punya pembatalan")
		}
		if row.ItemCount != 1 {
			t.Fatalf("item_count harus 1, dapat %d", row.ItemCount)
		}
		if len(row.PurchaseRequestNumbers) != 1 {
			t.Fatalf("nomor PR sumber harus terisi, dapat %v", row.PurchaseRequestNumbers)
		}
		if row.ItemRequestNumbers == nil {
			t.Fatalf("item_request_numbers harus berupa array (bukan null)")
		}
		if !row.SubmittedAt.Before(*row.ApprovedAt) && !row.SubmittedAt.Equal(*row.ApprovedAt) {
			t.Fatalf("submitted_at harus sebelum approved_at")
		}
	}
}

// TestPurchaseOrderSortChronologyIsDescending ensures NULLS LAST + DESC order is
// applied for the audit timestamps rather than ignored.
func TestPurchaseOrderSortChronologyIsDescending(t *testing.T) {
	h := newPurchasingHarness(t)
	page, err := h.svc.ListPurchaseOrders(context.Background(), domain.PurchaseOrderFilter{
		OutletID: &h.fix.OutletID,
		Page:     1,
		Limit:    200,
		SortBy:   "submitted_at",
		SortDir:  "desc",
	}, &h.fix.OutletID)
	if err != nil {
		t.Fatalf("daftar PO urut submitted_at: %v", err)
	}
	var previous *time.Time
	for i := range page.Items {
		current := page.Items[i].SubmittedAt
		if current == nil {
			continue
		}
		if previous != nil && current.After(*previous) {
			t.Fatalf("urutan submitted_at harus menurun pada baris %d", i)
		}
		previous = current
	}
}
