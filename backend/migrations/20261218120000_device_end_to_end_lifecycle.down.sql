-- =============================================================================
-- ROLLBACK: SIKLUS HULU-HILIR PERANGKAT (DEVICE)
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. BERSIHKAN DATA DEVICE AGAR CHECK LAMA DAPAT DIPULIHKAN
-- -----------------------------------------------------------------------------
DELETE FROM inventory.stock_transfer_items WHERE item_type = 'DEVICE';
DELETE FROM delivery.shipment_items WHERE item_type = 'DEVICE';
DELETE FROM purchasing.debit_note_items WHERE item_type = 'DEVICE';
DELETE FROM purchasing.goods_receipt_items WHERE item_type = 'DEVICE';
DELETE FROM purchasing.purchase_order_items WHERE item_type = 'DEVICE';
DELETE FROM purchasing.purchase_request_items WHERE item_type = 'DEVICE';
DELETE FROM inventory.item_request_items WHERE item_type = 'DEVICE';

-- Perangkat yang lahir dari penerimaan barang (bukan seed/manual).
DELETE FROM master.devices WHERE goods_receipt_id IS NOT NULL;

-- -----------------------------------------------------------------------------
-- 2. PULIHKAN CHECK ITEM_TYPE & REFERENSI LAMA (PRODUCT + INGREDIENT)
-- -----------------------------------------------------------------------------
DO $$
DECLARE
    tbl RECORD;
BEGIN
    FOR tbl IN
        SELECT * FROM (VALUES
            ('inventory',  'item_request_items',     'item_request_items_item_type_check',     'chk_item_request_items_item_reference'),
            ('purchasing', 'purchase_request_items', 'purchase_request_items_item_type_check', 'chk_purchase_request_items_item_reference'),
            ('purchasing', 'purchase_order_items',   'purchase_order_items_item_type_check',   'chk_purchase_order_items_item_reference'),
            ('purchasing', 'goods_receipt_items',    'goods_receipt_items_item_type_check',    'chk_goods_receipt_items_item_reference'),
            ('purchasing', 'debit_note_items',       'debit_note_items_item_type_check',       'chk_debit_note_items_item_reference')
        ) AS v(schema_name, table_name, type_check_name, ref_check_name)
    LOOP
        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT IF EXISTS %I',
            tbl.schema_name, tbl.table_name, tbl.type_check_name);
        EXECUTE format(
            'ALTER TABLE %I.%I ADD CONSTRAINT %I CHECK (item_type IN (''PRODUCT'', ''INGREDIENT''))',
            tbl.schema_name, tbl.table_name, tbl.type_check_name);

        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT IF EXISTS %I',
            tbl.schema_name, tbl.table_name, tbl.ref_check_name);
        EXECUTE format(
            'ALTER TABLE %I.%I ADD CONSTRAINT %I CHECK (
                (item_type = ''PRODUCT''    AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
                (item_type = ''INGREDIENT'' AND ingredient_id IS NOT NULL AND product_id IS NULL)
            )',
            tbl.schema_name, tbl.table_name, tbl.ref_check_name);
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 3. PULIHKAN CHECK TRANSFER & SHIPMENT
-- -----------------------------------------------------------------------------
DO $$
BEGIN
    ALTER TABLE inventory.stock_transfer_items
        DROP CONSTRAINT IF EXISTS stock_transfer_items_item_type_check;
    ALTER TABLE inventory.stock_transfer_items
        ADD CONSTRAINT stock_transfer_items_item_type_check
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT'));

    ALTER TABLE inventory.stock_transfer_items
        DROP CONSTRAINT IF EXISTS chk_transfer_item_ref;
    ALTER TABLE inventory.stock_transfer_items
        ADD CONSTRAINT chk_transfer_item_ref CHECK (
            (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
            (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
        );

    ALTER TABLE delivery.shipment_items
        DROP CONSTRAINT IF EXISTS shipment_items_item_type_check;
    ALTER TABLE delivery.shipment_items
        ADD CONSTRAINT shipment_items_item_type_check
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT'));

    ALTER TABLE delivery.shipment_items
        DROP CONSTRAINT IF EXISTS chk_shipment_items_item_reference;
    ALTER TABLE delivery.shipment_items
        ADD CONSTRAINT chk_shipment_items_item_reference CHECK (
            (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
            (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
        );
END $$;

-- -----------------------------------------------------------------------------
-- 4. LEPAS FK & KOLOM PERANGKAT PADA TABEL ITEM
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_request_items
    DROP CONSTRAINT IF EXISTS item_request_items_reference_device_id_fkey,
    DROP COLUMN IF EXISTS reference_device_id,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_type;

ALTER TABLE purchasing.purchase_request_items
    DROP CONSTRAINT IF EXISTS purchase_request_items_reference_device_id_fkey,
    DROP COLUMN IF EXISTS reference_device_id,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_type;

ALTER TABLE purchasing.purchase_order_items
    DROP CONSTRAINT IF EXISTS purchase_order_items_reference_device_id_fkey,
    DROP COLUMN IF EXISTS reference_device_id,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_type;

ALTER TABLE purchasing.goods_receipt_items
    DROP CONSTRAINT IF EXISTS goods_receipt_items_reference_device_id_fkey,
    DROP COLUMN IF EXISTS created_device_ids,
    DROP COLUMN IF EXISTS device_serial_numbers,
    DROP COLUMN IF EXISTS reference_device_id,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_type;

ALTER TABLE purchasing.debit_note_items
    DROP CONSTRAINT IF EXISTS debit_note_items_reference_device_id_fkey,
    DROP COLUMN IF EXISTS reference_device_id,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_type;

ALTER TABLE inventory.stock_transfer_items
    DROP CONSTRAINT IF EXISTS stock_transfer_items_device_id_fkey,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_type,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_id;

ALTER TABLE delivery.shipment_items
    DROP CONSTRAINT IF EXISTS shipment_items_device_id_fkey,
    DROP COLUMN IF EXISTS device_model,
    DROP COLUMN IF EXISTS device_brand,
    DROP COLUMN IF EXISTS device_type,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_id;

DROP INDEX IF EXISTS idx_stock_transfer_items_device;
DROP INDEX IF EXISTS idx_shipment_items_device;

-- -----------------------------------------------------------------------------
-- 5. PULIHKAN MASTER.DEVICES
-- -----------------------------------------------------------------------------
ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_item_request_id_fkey,
    DROP CONSTRAINT IF EXISTS devices_purchase_order_id_fkey,
    DROP CONSTRAINT IF EXISTS devices_goods_receipt_id_fkey,
    DROP CONSTRAINT IF EXISTS devices_room_id_fkey;

DROP INDEX IF EXISTS devices_serial_number_unique_idx;
DROP INDEX IF EXISTS idx_devices_outlet_status;
DROP INDEX IF EXISTS idx_devices_item_request;
DROP INDEX IF EXISTS idx_devices_purchase_order;
DROP INDEX IF EXISTS idx_devices_goods_receipt;

ALTER TABLE master.devices
    DROP COLUMN IF EXISTS goods_receipt_id,
    DROP COLUMN IF EXISTS purchase_order_id,
    DROP COLUMN IF EXISTS item_request_id,
    DROP COLUMN IF EXISTS acquisition_cost,
    DROP COLUMN IF EXISTS warranty_expires_at,
    DROP COLUMN IF EXISTS purchase_date,
    DROP COLUMN IF EXISTS operational_status,
    DROP COLUMN IF EXISTS room_id,
    DROP COLUMN IF EXISTS model_name,
    DROP COLUMN IF EXISTS brand;

ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_device_type_check;
ALTER TABLE master.devices
    ADD CONSTRAINT devices_device_type_check CHECK (
        device_type IN ('POS', 'EDC', 'SCANNER', 'RFID', 'PRINTER', 'OTHER')
    );

ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_operational_status_check;
ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_acquisition_cost_check;

COMMIT;
