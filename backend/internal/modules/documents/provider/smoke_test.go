package provider

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
)

func TestSmokeAllProviders(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("no db")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil { t.Fatal(err) }
	defer pool.Close()
	queries := map[string]string{
		"ITEM_REQUEST": "SELECT id::text FROM inventory.item_requests ORDER BY created_at DESC LIMIT 1",
		"STOCK_TRANSFER": "SELECT id::text FROM inventory.stock_transfers ORDER BY created_at DESC LIMIT 1",
		"PURCHASE_REQUEST": "SELECT id::text FROM purchasing.purchase_requests ORDER BY created_at DESC LIMIT 1",
		"PURCHASE_ORDER": "SELECT id::text FROM purchasing.purchase_orders ORDER BY created_at DESC LIMIT 1",
		"GOODS_RECEIPT": "SELECT id::text FROM purchasing.goods_receipts ORDER BY created_at DESC LIMIT 1",
		"VENDOR_BILL_GOODS": "SELECT id::text FROM purchasing.vendor_bills WHERE COALESCE(bill_type,'GOODS')='GOODS' ORDER BY created_at DESC LIMIT 1",
		"VENDOR_BILL_FREIGHT": "SELECT id::text FROM purchasing.vendor_bills WHERE bill_type='FREIGHT' ORDER BY created_at DESC LIMIT 1",
		"VENDOR_BILL_PAYMENT": "SELECT id::text FROM purchasing.vendor_bill_payments ORDER BY created_at DESC LIMIT 1",
		"DEBIT_NOTE": "SELECT id::text FROM purchasing.debit_notes ORDER BY created_at DESC LIMIT 1",
		"DELIVERY_SHIPMENT": "SELECT id::text FROM delivery.shipments ORDER BY created_at DESC LIMIT 1",
		"STOCK_WRITE_OFF": "SELECT id::text FROM waste.stock_write_offs ORDER BY created_at DESC LIMIT 1",
		"JOURNAL_ENTRY": "SELECT id::text FROM accounting.journal_entries ORDER BY created_at DESC LIMIT 1",
		"CATALOG_SKU_SHEET": "SELECT 'PRODUCT:' || id::text FROM master.products ORDER BY id LIMIT 1",
		"CATALOG_PRICE_LIST": "SELECT 'ALL'",
		"LEAVE_REQUEST": "SELECT id::text FROM attendance.leave_requests ORDER BY created_at DESC LIMIT 1",
		"ATTENDANCE_PERMIT": "SELECT id::text FROM attendance.attendance_permits ORDER BY created_at DESC LIMIT 1",
		"EMPLOYEE_PROFILE": "SELECT id::text FROM hr.employees ORDER BY created_at DESC LIMIT 1",
		"EMPLOYEE_APPRAISAL": "SELECT id::text FROM hr.performance_appraisals ORDER BY created_at DESC LIMIT 1",
		"DISCIPLINARY_LETTER": "SELECT id::text FROM hr.disciplinary_actions ORDER BY created_at DESC LIMIT 1",
		"OFFBOARDING_CLEARANCE": "SELECT employee_id::text FROM hr.employee_terminations ORDER BY created_at DESC LIMIT 1",
		"TERMINATION_LETTER": "SELECT employee_id::text FROM hr.employee_terminations ORDER BY created_at DESC LIMIT 1",
		"EXPERIENCE_CERTIFICATE": "SELECT employee_id::text FROM hr.employee_terminations ORDER BY created_at DESC LIMIT 1",
	}
	reg := NewRegistry()
	actor := domain.ActorContext{IsFinance: true, CanReadPII: true}
	for docType, q := range queries {
		var ref string
		if err := pool.QueryRow(ctx, q).Scan(&ref); err != nil {
			t.Logf("SKIP %s: no source row (%v)", docType, err)
			continue
		}
		p, ok := reg.Get(docType)
		if !ok { t.Fatalf("no provider %s", docType) }
		data, err := p.FetchDocument(ctx, pool, ref, actor)
		if err != nil {
			t.Errorf("FAIL %s ref=%s: %v", docType, ref, err)
			continue
		}
		t.Logf("OK %s number=%s rows=%d sections=%d ph=%d meta=%d", docType, data.DocumentNumber, len(data.Rows), len(data.Sections), len(data.Placeholders), len(data.MetaFields))
	}
}
