-- =============================================================================
-- PENYEMPURNAAN ALUR RANTAI PASOK: PERMINTAAN BARANG, TRIAGE, TRANSFER &
-- PENGIRIMAN (idempoten, dapat dibalik)
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. Cabang sumber acuan (mendukung lebih dari satu gudang pusat)
-- -----------------------------------------------------------------------------
ALTER TABLE master.outlets
    ADD COLUMN IF NOT EXISTS default_source_outlet_id INTEGER;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'outlets_default_source_outlet_id_fkey'
    ) THEN
        ALTER TABLE master.outlets
            ADD CONSTRAINT outlets_default_source_outlet_id_fkey
            FOREIGN KEY (default_source_outlet_id) REFERENCES master.outlets(id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_outlets_default_source
    ON master.outlets (default_source_outlet_id)
    WHERE default_source_outlet_id IS NOT NULL;

-- -----------------------------------------------------------------------------
-- 1b. Aksi audit untuk triage permintaan barang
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
        'AUTO_DRAFTED',
        'TRIAGED_TO_PURCHASE_REQUEST',
        'TRIAGED_TO_TRANSFER'
    ));

-- -----------------------------------------------------------------------------
-- 2. Penyelarasan enum tujuan permintaan barang
--    (OUTLET_REPLENISHMENT, CLINICAL_SERVICE, URGENT_SHORTAGE,
--     CAMPAIGN_EVENT, OTHER)
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_requests
    DROP CONSTRAINT IF EXISTS item_requests_purpose_check;

UPDATE inventory.item_requests SET purpose = 'CLINICAL_SERVICE' WHERE purpose = 'TREATMENT_DEMAND';
UPDATE inventory.item_requests SET purpose = 'URGENT_SHORTAGE'  WHERE purpose = 'EMERGENCY_STOCK';
UPDATE inventory.item_requests SET purpose = 'CAMPAIGN_EVENT'   WHERE purpose = 'NEW_CAMPAIGN';
UPDATE inventory.item_requests
   SET purpose = 'OTHER'
 WHERE purpose NOT IN ('OUTLET_REPLENISHMENT', 'CLINICAL_SERVICE', 'URGENT_SHORTAGE', 'CAMPAIGN_EVENT', 'OTHER');

ALTER TABLE inventory.item_requests
    ADD CONSTRAINT item_requests_purpose_check CHECK (purpose IN (
        'OUTLET_REPLENISHMENT',
        'CLINICAL_SERVICE',
        'URGENT_SHORTAGE',
        'CAMPAIGN_EVENT',
        'OTHER'
    ));

-- -----------------------------------------------------------------------------
-- 3. Siklus status permintaan barang: tambahkan PROCESSING
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_requests
    DROP CONSTRAINT IF EXISTS item_requests_status_check;

ALTER TABLE inventory.item_requests
    ADD CONSTRAINT item_requests_status_check CHECK (status IN (
        'DRAFT',
        'SUBMITTED',
        'VALIDATED_BY_MANAGER',
        'APPROVED',
        'PROCESSING',
        'PARTIALLY_FULFILLED',
        'FULFILLED',
        'REJECTED',
        'CANCELLED'
    ));

-- -----------------------------------------------------------------------------
-- 4. Kuantitas fisik yang sudah diterima cabang peminta
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_request_items
    ADD COLUMN IF NOT EXISTS quantity_delivered NUMERIC(18,4) NOT NULL DEFAULT 0;

ALTER TABLE inventory.item_request_items
    DROP CONSTRAINT IF EXISTS item_request_items_quantity_delivered_check;
ALTER TABLE inventory.item_request_items
    ADD CONSTRAINT item_request_items_quantity_delivered_check CHECK (quantity_delivered >= 0);

-- -----------------------------------------------------------------------------
-- 5. Tabel penghubung M:N permintaan barang -> PR / transfer (triage massal)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.item_request_purchase_request_links (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id         UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,
    item_request_item_id    UUID REFERENCES inventory.item_request_items(id) ON DELETE CASCADE,
    purchase_request_id     UUID NOT NULL REFERENCES purchasing.purchase_requests(id) ON DELETE CASCADE,
    purchase_request_item_id UUID REFERENCES purchasing.purchase_request_items(id) ON DELETE SET NULL,
    quantity                NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    status                  VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
                            CHECK (status IN ('ACTIVE', 'REJECTED', 'CANCELLED', 'FULFILLED')),
    created_by_user_id      UUID REFERENCES iam.users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_ir_pr_links_request
    ON inventory.item_request_purchase_request_links (item_request_id);
CREATE INDEX IF NOT EXISTS idx_ir_pr_links_item
    ON inventory.item_request_purchase_request_links (item_request_item_id);
CREATE INDEX IF NOT EXISTS idx_ir_pr_links_pr
    ON inventory.item_request_purchase_request_links (purchase_request_id);

CREATE TABLE IF NOT EXISTS inventory.item_request_transfer_links (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id         UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,
    item_request_item_id    UUID REFERENCES inventory.item_request_items(id) ON DELETE CASCADE,
    stock_transfer_id       UUID NOT NULL REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    stock_transfer_item_id  UUID REFERENCES inventory.stock_transfer_items(id) ON DELETE SET NULL,
    quantity                NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    status                  VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
                            CHECK (status IN ('ACTIVE', 'REJECTED', 'CANCELLED', 'FULFILLED')),
    created_by_user_id      UUID REFERENCES iam.users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_ir_transfer_links_request
    ON inventory.item_request_transfer_links (item_request_id);
CREATE INDEX IF NOT EXISTS idx_ir_transfer_links_item
    ON inventory.item_request_transfer_links (item_request_item_id);
CREATE INDEX IF NOT EXISTS idx_ir_transfer_links_transfer
    ON inventory.item_request_transfer_links (stock_transfer_id);

-- -----------------------------------------------------------------------------
-- 6. Migrasi surat jalan transfer lama -> modul delivery (SSOT)
--    Data historis disalin dahulu, lalu tabel lama dihapus.
--    Tabel lama dibuat ulang bila belum ada agar skrip tetap idempoten.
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

ALTER TABLE delivery.shipment_items
    ADD COLUMN IF NOT EXISTS stock_transfer_item_id UUID
    REFERENCES inventory.stock_transfer_items(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_shipment_items_transfer_item
    ON delivery.shipment_items (stock_transfer_item_id)
    WHERE stock_transfer_item_id IS NOT NULL;

UPDATE delivery.shipment_items si
   SET stock_transfer_item_id = sti.id
  FROM delivery.shipments s
  JOIN inventory.stock_transfer_items sti ON sti.stock_transfer_id = s.reference_id
 WHERE s.id = si.shipment_id
   AND s.reference_type = 'STOCK_TRANSFER'
   AND si.stock_transfer_item_id IS NULL
   AND sti.item_type = si.item_type
   AND sti.product_id IS NOT DISTINCT FROM si.product_id
   AND sti.ingredient_id IS NOT DISTINCT FROM si.ingredient_id
   AND sti.batch_id IS NOT DISTINCT FROM si.batch_id;

INSERT INTO delivery.shipments
    (shipment_number, tracking_number, company_id, reference_type, reference_id,
     courier_id, source_outlet_id, target_outlet_id, origin_address, origin_city,
     destination_address, destination_city, status, shipped_at, estimated_arrival_at,
     delivered_at, total_weight_gram, total_volume_cubic_centimeter, total_packages,
     notes, created_by_user_id, created_at, updated_at)
SELECT
    'SHP-MIG-' || regexp_replace(st.transfer_number, '[^A-Za-z0-9]', '', 'g'),
    ts.tracking_number,
    src.company_id,
    'STOCK_TRANSFER',
    st.id,
    COALESCE(ts.courier_id, (SELECT id FROM master.couriers ORDER BY id LIMIT 1)),
    st.source_outlet_id,
    st.target_outlet_id,
    COALESCE(src.address, src.name),
    NULL,
    COALESCE(dst.address, dst.name),
    NULL,
    CASE
        WHEN st.status = 'COMPLETED' THEN 'DELIVERED'
        WHEN st.status IN ('IN_TRANSIT', 'PARTIALLY_RECEIVED') THEN 'IN_TRANSIT'
        WHEN st.status IN ('CANCELLED', 'REJECTED') THEN 'CANCELLED'
        ELSE 'DRAFT'
    END,
    ts.shipped_at,
    ts.estimated_arrival::timestamptz,
    ts.received_at,
    0, 0, 1,
    ts.notes,
    st.requested_by_user_id,
    ts.created_at,
    ts.updated_at
FROM inventory.stock_transfer_shipments ts
JOIN inventory.stock_transfers st ON st.id = ts.stock_transfer_id
JOIN master.outlets src ON src.id = st.source_outlet_id
JOIN master.outlets dst ON dst.id = st.target_outlet_id
WHERE (ts.courier_id IS NOT NULL
   OR EXISTS (SELECT 1 FROM master.couriers))
  AND NOT EXISTS (
      SELECT 1 FROM delivery.shipments existing
      WHERE existing.reference_type = 'STOCK_TRANSFER' AND existing.reference_id = st.id
  )
ON CONFLICT (shipment_number) DO NOTHING;

INSERT INTO delivery.shipment_items
    (shipment_id, item_type, product_id, ingredient_id, unit_id, batch_id,
     quantity_shipped, quantity_received, quantity_damaged, unit_value_amount,
     weight_gram, volume_cubic_centimeter)
SELECT
    s.id,
    sti.item_type,
    sti.product_id,
    sti.ingredient_id,
    COALESCE(
        (SELECT iuc.to_unit_id FROM master.item_unit_conversions iuc
          WHERE iuc.item_type = sti.item_type AND iuc.product_id IS NOT DISTINCT FROM sti.product_id
            AND iuc.ingredient_id IS NOT DISTINCT FROM sti.ingredient_id AND iuc.is_active
          ORDER BY iuc.conversion_factor ASC LIMIT 1),
        (SELECT id FROM master.units ORDER BY id LIMIT 1)
    ),
    sti.batch_id,
    GREATEST(sti.quantity_sent, sti.quantity_requested, 0.0001),
    sti.quantity_received,
    sti.quantity_damaged,
    COALESCE(sti.unit_cost, 0),
    0, 0
FROM inventory.stock_transfer_shipments ts
JOIN inventory.stock_transfers st ON st.id = ts.stock_transfer_id
JOIN delivery.shipments s ON s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = st.id
JOIN inventory.stock_transfer_items sti ON sti.stock_transfer_id = st.id
WHERE NOT EXISTS (
    SELECT 1 FROM delivery.shipment_items existing
    WHERE existing.shipment_id = s.id
      AND existing.item_type = sti.item_type
      AND existing.product_id IS NOT DISTINCT FROM sti.product_id
      AND existing.ingredient_id IS NOT DISTINCT FROM sti.ingredient_id
      AND existing.batch_id IS NOT DISTINCT FROM sti.batch_id
);

UPDATE inventory.stock_transfers st
   SET shipment_id = s.id
  FROM delivery.shipments s
 WHERE s.reference_type = 'STOCK_TRANSFER'
   AND s.reference_id = st.id
   AND st.shipment_id IS NULL;

DROP TABLE IF EXISTS inventory.stock_transfer_shipments;

COMMIT;
