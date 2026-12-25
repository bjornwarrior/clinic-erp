-- =============================================================================
-- FINALISASI SPRINT 3 — JENIS FAKTUR (GOODS/FREIGHT) & PENGALOKASIAN ONGKOS KIRIM
-- =============================================================================
-- 1. purchasing.vendor_bills.bill_type ('GOODS' | 'FREIGHT').
-- 2. purchase_order_id boleh NULL hanya untuk faktur FREIGHT.
-- 3. Tabel purchasing.vendor_bill_shipments (klaim tagihan ekspedisi per SHP).
-- 4. Partial unique index: satu SHP hanya boleh aktif pada satu faktur.
--
-- Migrasi idempoten dan reversible.
-- =============================================================================

BEGIN;

ALTER TABLE purchasing.vendor_bills
    ADD COLUMN IF NOT EXISTS bill_type VARCHAR(20) NOT NULL DEFAULT 'GOODS';

ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_bill_type;
ALTER TABLE purchasing.vendor_bills
    ADD CONSTRAINT chk_vendor_bills_bill_type
        CHECK (bill_type IN ('GOODS', 'FREIGHT'));

ALTER TABLE purchasing.vendor_bills
    ALTER COLUMN purchase_order_id DROP NOT NULL;

ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_purchase_order_required;
ALTER TABLE purchasing.vendor_bills
    ADD CONSTRAINT chk_vendor_bills_purchase_order_required
        CHECK (bill_type = 'FREIGHT' OR purchase_order_id IS NOT NULL);

CREATE TABLE IF NOT EXISTS purchasing.vendor_bill_shipments (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_bill_id  UUID NOT NULL REFERENCES purchasing.vendor_bills(id),
    shipment_id     UUID NOT NULL REFERENCES delivery.shipments(id),
    accrued_amount  NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (accrued_amount >= 0),
    billed_amount   NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (billed_amount >= 0),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_vendor_bill_shipments_active_shipment
ON purchasing.vendor_bill_shipments (shipment_id)
WHERE is_active = TRUE;

CREATE INDEX IF NOT EXISTS idx_vendor_bill_shipments_bill
ON purchasing.vendor_bill_shipments (vendor_bill_id)
WHERE is_active = TRUE;

COMMIT;
