-- =============================================================================
-- PENYELARASAN MASTER COURIER, TRANSFER STOK & SURAT JALAN
--  1. master.couriers: atribut armada internal (pengemudi, telepon, nomor
--     polisi, jenis kendaraan, cabang asal) + enum INTERNAL/EXTERNAL.
--  2. delivery.shipments: cakupan pengiriman (INTERNAL_TRANSFER,
--     EXTERNAL_INBOUND, EXTERNAL_OUTBOUND), relasi vendor/pihak eksternal,
--     serta kolom pengemudi tambahan.
--
-- Idempoten: seluruh DDL memakai IF NOT EXISTS / DO block / ON CONFLICT.
-- Dapat dibalik lewat file .down.sql pasangannya.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER COURIER: ATRIBUT ARMADA INTERNAL
-- -----------------------------------------------------------------------------
ALTER TABLE master.couriers
    ADD COLUMN IF NOT EXISTS driver_name VARCHAR(100),
    ADD COLUMN IF NOT EXISTS driver_phone VARCHAR(30),
    ADD COLUMN IF NOT EXISTS vehicle_plate_number VARCHAR(20),
    ADD COLUMN IF NOT EXISTS vehicle_type VARCHAR(50),
    ADD COLUMN IF NOT EXISTS outlet_id INTEGER;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'couriers_outlet_id_fkey'
    ) THEN
        ALTER TABLE master.couriers
            ADD CONSTRAINT couriers_outlet_id_fkey
            FOREIGN KEY (outlet_id) REFERENCES master.outlets(id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_couriers_outlet
    ON master.couriers (outlet_id)
    WHERE outlet_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_couriers_type_active
    ON master.couriers (courier_type, is_active);

-- Normalisasi nilai lama ke enum baru INTERNAL/EXTERNAL.
ALTER TABLE master.couriers
    DROP CONSTRAINT IF EXISTS couriers_courier_type_check;

UPDATE master.couriers
   SET courier_type = CASE
        WHEN courier_type IN ('INTERNAL', 'INTERNAL_DRIVER') THEN 'INTERNAL'
        ELSE 'EXTERNAL'
   END
 WHERE courier_type IS NULL
    OR courier_type NOT IN ('INTERNAL', 'EXTERNAL');

ALTER TABLE master.couriers
    ALTER COLUMN courier_type SET DEFAULT 'EXTERNAL';

ALTER TABLE master.couriers
    ADD CONSTRAINT couriers_courier_type_check
    CHECK (courier_type IN ('INTERNAL', 'EXTERNAL'));

-- -----------------------------------------------------------------------------
-- 2. DELIVERY SHIPMENTS: CAKUPAN & PIHAK EKSTERNAL
-- -----------------------------------------------------------------------------
ALTER TABLE delivery.shipments
    ADD COLUMN IF NOT EXISTS shipment_scope VARCHAR(30),
    ADD COLUMN IF NOT EXISTS vendor_id INTEGER,
    ADD COLUMN IF NOT EXISTS external_party_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS external_party_address TEXT,
    ADD COLUMN IF NOT EXISTS external_party_phone VARCHAR(30),
    ADD COLUMN IF NOT EXISTS driver_phone VARCHAR(30),
    ADD COLUMN IF NOT EXISTS vehicle_type VARCHAR(50);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'shipments_vendor_id_fkey'
    ) THEN
        ALTER TABLE delivery.shipments
            ADD CONSTRAINT shipments_vendor_id_fkey
            FOREIGN KEY (vendor_id) REFERENCES master.vendors(id);
    END IF;
END $$;

-- Cabang asal/tujuan memang boleh kosong untuk pengiriman inbound/outbound.
ALTER TABLE delivery.shipments
    ALTER COLUMN source_outlet_id DROP NOT NULL,
    ALTER COLUMN target_outlet_id DROP NOT NULL;

-- Perluas jenis referensi agar debit note (retur ke vendor) dan dokumen
-- manual dapat diterbitkan sebagai surat jalan keluar.
ALTER TABLE delivery.shipments
    DROP CONSTRAINT IF EXISTS shipments_reference_type_check;

ALTER TABLE delivery.shipments
    ADD CONSTRAINT shipments_reference_type_check
    CHECK (reference_type IN (
        'PURCHASE_ORDER',
        'GOODS_RECEIPT',
        'SALES_ORDER',
        'STOCK_TRANSFER',
        'FULFILLMENT_ORDER',
        'DEBIT_NOTE',
        'MANUAL'
    ));

ALTER TABLE delivery.shipments
    DROP CONSTRAINT IF EXISTS shipments_shipment_scope_check;

ALTER TABLE delivery.shipments
    ADD CONSTRAINT shipments_shipment_scope_check
    CHECK (shipment_scope IN (
        'INTERNAL_TRANSFER',
        'EXTERNAL_INBOUND',
        'EXTERNAL_OUTBOUND'
    ));

-- Backfill cakupan dokumen lama berdasarkan jenis referensinya.
UPDATE delivery.shipments
   SET shipment_scope = CASE
        WHEN reference_type = 'STOCK_TRANSFER' THEN 'INTERNAL_TRANSFER'
        WHEN reference_type IN ('PURCHASE_ORDER', 'GOODS_RECEIPT') THEN 'EXTERNAL_INBOUND'
        ELSE 'EXTERNAL_OUTBOUND'
   END
 WHERE shipment_scope IS NULL
    OR shipment_scope NOT IN ('INTERNAL_TRANSFER', 'EXTERNAL_INBOUND', 'EXTERNAL_OUTBOUND');

ALTER TABLE delivery.shipments
    ALTER COLUMN shipment_scope SET DEFAULT 'INTERNAL_TRANSFER';

ALTER TABLE delivery.shipments
    ALTER COLUMN shipment_scope SET NOT NULL;

-- Lengkapi vendor pada dokumen inbound lama yang belum punya vendor_id.
UPDATE delivery.shipments s
   SET vendor_id = po.vendor_id
  FROM purchasing.purchase_orders po
 WHERE s.vendor_id IS NULL
   AND s.reference_type = 'PURCHASE_ORDER'
   AND po.id = s.reference_id;

UPDATE delivery.shipments s
   SET vendor_id = po.vendor_id
  FROM purchasing.goods_receipts gr
  JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
 WHERE s.vendor_id IS NULL
   AND s.reference_type = 'GOODS_RECEIPT'
   AND gr.id = s.reference_id;

CREATE INDEX IF NOT EXISTS idx_shipments_scope_status
    ON delivery.shipments (shipment_scope, status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_shipments_vendor
    ON delivery.shipments (vendor_id)
    WHERE vendor_id IS NOT NULL;

COMMIT;
