-- =============================================================================
-- ROLLBACK: PENYELARASAN MASTER COURIER, TRANSFER STOK & SURAT JALAN
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. DELIVERY SHIPMENTS
-- -----------------------------------------------------------------------------
DROP INDEX IF EXISTS delivery.idx_shipments_vendor;
DROP INDEX IF EXISTS delivery.idx_shipments_scope_status;

ALTER TABLE delivery.shipments
    DROP CONSTRAINT IF EXISTS shipments_shipment_scope_check;

ALTER TABLE delivery.shipments
    DROP CONSTRAINT IF EXISTS shipments_vendor_id_fkey;

-- Kembalikan dokumen yang memakai jenis referensi baru ke nilai lama yang
-- masih diterima oleh constraint versi sebelumnya.
UPDATE delivery.shipments
   SET reference_type = 'SALES_ORDER'
 WHERE reference_type IN ('DEBIT_NOTE', 'MANUAL');

ALTER TABLE delivery.shipments
    DROP CONSTRAINT IF EXISTS shipments_reference_type_check;

ALTER TABLE delivery.shipments
    ADD CONSTRAINT shipments_reference_type_check
    CHECK (reference_type IN (
        'PURCHASE_ORDER',
        'GOODS_RECEIPT',
        'SALES_ORDER',
        'STOCK_TRANSFER',
        'FULFILLMENT_ORDER'
    ));

ALTER TABLE delivery.shipments
    DROP COLUMN IF EXISTS shipment_scope,
    DROP COLUMN IF EXISTS vendor_id,
    DROP COLUMN IF EXISTS external_party_name,
    DROP COLUMN IF EXISTS external_party_address,
    DROP COLUMN IF EXISTS external_party_phone,
    DROP COLUMN IF EXISTS driver_phone,
    DROP COLUMN IF EXISTS vehicle_type;

-- -----------------------------------------------------------------------------
-- 2. MASTER COURIER
-- -----------------------------------------------------------------------------
DROP INDEX IF EXISTS master.idx_couriers_type_active;
DROP INDEX IF EXISTS master.idx_couriers_outlet;

ALTER TABLE master.couriers
    DROP CONSTRAINT IF EXISTS couriers_courier_type_check;

UPDATE master.couriers
   SET courier_type = CASE
        WHEN courier_type = 'INTERNAL' THEN 'INTERNAL_DRIVER'
        WHEN courier_type = 'EXTERNAL' THEN '3PL_EXPRESS'
        ELSE courier_type
   END
 WHERE courier_type IN ('INTERNAL', 'EXTERNAL');

ALTER TABLE master.couriers
    ALTER COLUMN courier_type SET DEFAULT '3PL_EXPRESS';

ALTER TABLE master.couriers
    ADD CONSTRAINT couriers_courier_type_check
    CHECK (courier_type IN (
        '3PL_EXPRESS',
        'FREIGHT_FORWARDER',
        'INTERNAL_DRIVER',
        'VENDOR_SELF_DELIVERY'
    ));

ALTER TABLE master.couriers
    DROP CONSTRAINT IF EXISTS couriers_outlet_id_fkey;

ALTER TABLE master.couriers
    DROP COLUMN IF EXISTS driver_name,
    DROP COLUMN IF EXISTS driver_phone,
    DROP COLUMN IF EXISTS vehicle_plate_number,
    DROP COLUMN IF EXISTS vehicle_type,
    DROP COLUMN IF EXISTS outlet_id;

COMMIT;
