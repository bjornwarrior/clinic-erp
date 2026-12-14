-- =============================================================================
-- PEMBALIK PENYEMPURNAAN ALUR RANTAI PASOK
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 0. Lepaskan penautan item surat jalan ke item transfer
-- -----------------------------------------------------------------------------
DROP INDEX IF EXISTS delivery.idx_shipment_items_transfer_item;
ALTER TABLE delivery.shipment_items
    DROP COLUMN IF EXISTS stock_transfer_item_id;

-- -----------------------------------------------------------------------------
-- 1. Pulihkan tabel surat jalan transfer lama (struktur) dan salin kembali data
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.stock_transfer_shipments (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL UNIQUE REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    courier_id        INTEGER REFERENCES master.couriers(id),
    tracking_number   VARCHAR(100),
    shipped_at        TIMESTAMPTZ,
    estimated_arrival DATE,
    received_at       TIMESTAMPTZ,
    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    shipping_cost     NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0)
);

INSERT INTO inventory.stock_transfer_shipments
    (stock_transfer_id, courier_id, tracking_number, shipped_at, estimated_arrival,
     received_at, notes, created_at, updated_at)
SELECT st.id, s.courier_id, s.tracking_number, s.shipped_at, s.estimated_arrival_at::date,
       s.delivered_at, s.notes, s.created_at, s.updated_at
FROM delivery.shipments s
JOIN inventory.stock_transfers st ON st.id = s.reference_id
WHERE s.reference_type = 'STOCK_TRANSFER'
ON CONFLICT (stock_transfer_id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 2. Hapus tabel penghubung M:N
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS inventory.item_request_transfer_links;
DROP TABLE IF EXISTS inventory.item_request_purchase_request_links;

-- -----------------------------------------------------------------------------
-- 3. Hapus kuantitas fisik diterima
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_request_items
    DROP CONSTRAINT IF EXISTS item_request_items_quantity_delivered_check;
ALTER TABLE inventory.item_request_items
    DROP COLUMN IF EXISTS quantity_delivered;

-- -----------------------------------------------------------------------------
-- 3b. Pulihkan daftar aksi audit semula
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_action_check;

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_action_check CHECK (action IN (
        'CREATED',
        'UPDATED',
        'APPROVED',
        'REJECTED',
        'SHIPPED',
        'RECEIVED',
        'POSTED',
        'CANCELLED',
        'RESERVED',
        'RELEASED',
        'SUBMITTED',
        'VALIDATED',
        'FORWARDED',
        'FULFILLED',
        'AUTO_DRAFTED'
    ));

-- -----------------------------------------------------------------------------
-- 4. Pulihkan siklus status (PROCESSING dikembalikan menjadi APPROVED)
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_requests
    DROP CONSTRAINT IF EXISTS item_requests_status_check;

UPDATE inventory.item_requests SET status = 'APPROVED' WHERE status = 'PROCESSING';

ALTER TABLE inventory.item_requests
    ADD CONSTRAINT item_requests_status_check CHECK (status IN (
        'DRAFT',
        'SUBMITTED',
        'VALIDATED_BY_MANAGER',
        'APPROVED',
        'PARTIALLY_FULFILLED',
        'FULFILLED',
        'REJECTED',
        'CANCELLED'
    ));

-- -----------------------------------------------------------------------------
-- 5. Pulihkan enum tujuan permintaan barang lama
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_requests
    DROP CONSTRAINT IF EXISTS item_requests_purpose_check;

UPDATE inventory.item_requests SET purpose = 'TREATMENT_DEMAND' WHERE purpose = 'CLINICAL_SERVICE';
UPDATE inventory.item_requests SET purpose = 'EMERGENCY_STOCK'  WHERE purpose = 'URGENT_SHORTAGE';
UPDATE inventory.item_requests SET purpose = 'NEW_CAMPAIGN'     WHERE purpose = 'CAMPAIGN_EVENT';
UPDATE inventory.item_requests
   SET purpose = 'OTHER'
 WHERE purpose NOT IN ('OUTLET_REPLENISHMENT', 'TREATMENT_DEMAND', 'EMERGENCY_STOCK', 'NEW_CAMPAIGN', 'OTHER');

ALTER TABLE inventory.item_requests
    ADD CONSTRAINT item_requests_purpose_check CHECK (purpose IN (
        'OUTLET_REPLENISHMENT',
        'TREATMENT_DEMAND',
        'NEW_CAMPAIGN',
        'EMERGENCY_STOCK',
        'OTHER'
    ));

-- -----------------------------------------------------------------------------
-- 6. Hapus cabang sumber acuan
-- -----------------------------------------------------------------------------
DROP INDEX IF EXISTS master.idx_outlets_default_source;
ALTER TABLE master.outlets
    DROP CONSTRAINT IF EXISTS outlets_default_source_outlet_id_fkey;
ALTER TABLE master.outlets
    DROP COLUMN IF EXISTS default_source_outlet_id;

COMMIT;
