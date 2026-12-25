-- =============================================================================
-- ROLLBACK — JENIS FAKTUR (GOODS/FREIGHT) & PENGALOKASIAN ONGKOS KIRIM
-- =============================================================================

BEGIN;

DROP INDEX IF EXISTS purchasing.idx_vendor_bill_shipments_bill;
DROP INDEX IF EXISTS purchasing.uq_vendor_bill_shipments_active_shipment;
DROP TABLE IF EXISTS purchasing.vendor_bill_shipments;

ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_purchase_order_required;
ALTER TABLE purchasing.vendor_bills
    ALTER COLUMN purchase_order_id SET NOT NULL;

ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_bill_type;
ALTER TABLE purchasing.vendor_bills
    DROP COLUMN IF EXISTS bill_type;

COMMIT;
