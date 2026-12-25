-- =============================================================================
-- GELOMBANG 2: SIKLUS HULU-HILIR PERANGKAT (DEVICE) END-TO-END
-- =============================================================================
-- 1. Perluas master.devices: tipe MEDICAL, identitas pabrikan, ruangan,
--    status operasional, tanggal perolehan/garansi, biaya perolehan, dan
--    tautan dokumen asal (item request, purchase order, goods receipt).
-- 2. Tambah metadata perangkat pada seluruh baris item dokumen hulu-hilir
--    (item request, purchase request, purchase order, goods receipt,
--    debit note) dan izinkan item_type DEVICE.
-- 3. Tambah nomor seri per unit + daftar perangkat hasil registrasi pada
--    purchasing.goods_receipt_items.
-- 4. Izinkan perpindahan perangkat (DEVICE) pada stock transfer dan
--    shipment dengan penautan device_id.
--
-- Migrasi bersifat idempoten dan reversible.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER.DEVICES
-- -----------------------------------------------------------------------------
ALTER TABLE master.devices
    ADD COLUMN IF NOT EXISTS brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS model_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS room_id INT,
    ADD COLUMN IF NOT EXISTS operational_status VARCHAR(30) NOT NULL DEFAULT 'AVAILABLE',
    ADD COLUMN IF NOT EXISTS purchase_date DATE,
    ADD COLUMN IF NOT EXISTS warranty_expires_at DATE,
    ADD COLUMN IF NOT EXISTS acquisition_cost NUMERIC(18,4),
    ADD COLUMN IF NOT EXISTS item_request_id UUID,
    ADD COLUMN IF NOT EXISTS purchase_order_id UUID,
    ADD COLUMN IF NOT EXISTS goods_receipt_id UUID;

-- Tipe perangkat: tambahkan MEDICAL untuk alat kesehatan klinik.
ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_device_type_check;
ALTER TABLE master.devices
    ADD CONSTRAINT devices_device_type_check CHECK (
        device_type IN (
            'POS', 'EDC', 'SCANNER', 'RFID', 'PRINTER', 'MEDICAL', 'OTHER'
        )
    );

ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_operational_status_check;
ALTER TABLE master.devices
    ADD CONSTRAINT devices_operational_status_check CHECK (
        operational_status IN (
            'AVAILABLE', 'IN_TRANSIT', 'IN_USE', 'MAINTENANCE', 'RETIRED'
        )
    );

ALTER TABLE master.devices
    DROP CONSTRAINT IF EXISTS devices_acquisition_cost_check;
ALTER TABLE master.devices
    ADD CONSTRAINT devices_acquisition_cost_check CHECK (
        acquisition_cost IS NULL OR acquisition_cost >= 0
    );

-- Nomor seri harus unik lintas perangkat (partial index agar perangkat tanpa
-- nomor seri lama tetap valid).
CREATE UNIQUE INDEX IF NOT EXISTS devices_serial_number_unique_idx
    ON master.devices (serial_number)
    WHERE serial_number IS NOT NULL AND serial_number <> '';

CREATE INDEX IF NOT EXISTS idx_devices_outlet_status
    ON master.devices (outlet_id, operational_status, device_type);
CREATE INDEX IF NOT EXISTS idx_devices_item_request
    ON master.devices (item_request_id);
CREATE INDEX IF NOT EXISTS idx_devices_purchase_order
    ON master.devices (purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_devices_goods_receipt
    ON master.devices (goods_receipt_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'devices_room_id_fkey') THEN
        ALTER TABLE master.devices
            ADD CONSTRAINT devices_room_id_fkey
            FOREIGN KEY (room_id) REFERENCES master.rooms(id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'devices_item_request_id_fkey') THEN
        ALTER TABLE master.devices
            ADD CONSTRAINT devices_item_request_id_fkey
            FOREIGN KEY (item_request_id) REFERENCES inventory.item_requests(id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'devices_purchase_order_id_fkey') THEN
        ALTER TABLE master.devices
            ADD CONSTRAINT devices_purchase_order_id_fkey
            FOREIGN KEY (purchase_order_id) REFERENCES purchasing.purchase_orders(id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'devices_goods_receipt_id_fkey') THEN
        ALTER TABLE master.devices
            ADD CONSTRAINT devices_goods_receipt_id_fkey
            FOREIGN KEY (goods_receipt_id) REFERENCES purchasing.goods_receipts(id) ON DELETE SET NULL;
    END IF;
END $$;

-- -----------------------------------------------------------------------------
-- 2. METADATA PERANGKAT PADA BARIS ITEM DOKUMEN
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.item_request_items
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150),
    ADD COLUMN IF NOT EXISTS reference_device_id INT;

ALTER TABLE purchasing.purchase_request_items
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150),
    ADD COLUMN IF NOT EXISTS reference_device_id INT;

ALTER TABLE purchasing.purchase_order_items
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150),
    ADD COLUMN IF NOT EXISTS reference_device_id INT;

ALTER TABLE purchasing.goods_receipt_items
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150),
    ADD COLUMN IF NOT EXISTS reference_device_id INT,
    ADD COLUMN IF NOT EXISTS device_serial_numbers JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS created_device_ids INT[] NOT NULL DEFAULT '{}';

ALTER TABLE purchasing.debit_note_items
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150),
    ADD COLUMN IF NOT EXISTS reference_device_id INT;

-- FK reference_device_id -> master.devices untuk tiap tabel item.
DO $$
DECLARE
    tbl RECORD;
    cname TEXT;
BEGIN
    FOR tbl IN
        SELECT * FROM (VALUES
            ('inventory',  'item_request_items'),
            ('purchasing', 'purchase_request_items'),
            ('purchasing', 'purchase_order_items'),
            ('purchasing', 'goods_receipt_items'),
            ('purchasing', 'debit_note_items')
        ) AS v(schema_name, table_name)
    LOOP
        cname := tbl.table_name || '_reference_device_id_fkey';
        IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = cname) THEN
            EXECUTE format(
                'ALTER TABLE %I.%I ADD CONSTRAINT %I FOREIGN KEY (reference_device_id) REFERENCES master.devices(id) ON DELETE SET NULL',
                tbl.schema_name, tbl.table_name, cname
            );
        END IF;
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 3. IZINKAN ITEM_TYPE DEVICE + PERBARUI CHECK REFERENSI ITEM
-- -----------------------------------------------------------------------------
-- 3a. Tabel item dokumen dengan metadata perangkat.
DO $$
DECLARE
    tbl RECORD;
BEGIN
    FOR tbl IN
        SELECT * FROM (VALUES
            ('inventory',  'item_request_items',        'item_request_items_item_type_check',        'chk_item_request_items_item_reference'),
            ('purchasing', 'purchase_request_items',    'purchase_request_items_item_type_check',    'chk_purchase_request_items_item_reference'),
            ('purchasing', 'purchase_order_items',      'purchase_order_items_item_type_check',      'chk_purchase_order_items_item_reference'),
            ('purchasing', 'goods_receipt_items',       'goods_receipt_items_item_type_check',       'chk_goods_receipt_items_item_reference'),
            ('purchasing', 'debit_note_items',          'debit_note_items_item_type_check',          'chk_debit_note_items_item_reference')
        ) AS v(schema_name, table_name, type_check_name, ref_check_name)
    LOOP
        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT IF EXISTS %I',
            tbl.schema_name, tbl.table_name, tbl.type_check_name);
        EXECUTE format(
            'ALTER TABLE %I.%I ADD CONSTRAINT %I CHECK (item_type IN (''PRODUCT'', ''INGREDIENT'', ''DEVICE''))',
            tbl.schema_name, tbl.table_name, tbl.type_check_name);

        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT IF EXISTS %I',
            tbl.schema_name, tbl.table_name, tbl.ref_check_name);
        EXECUTE format(
            'ALTER TABLE %I.%I ADD CONSTRAINT %I CHECK (
                (item_type = ''PRODUCT''    AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
                (item_type = ''INGREDIENT'' AND ingredient_id IS NOT NULL AND product_id IS NULL) OR
                (item_type = ''DEVICE''     AND product_id IS NULL AND ingredient_id IS NULL AND device_name IS NOT NULL)
            )',
            tbl.schema_name, tbl.table_name, tbl.ref_check_name);
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 4. PERPINDAHAN PERANGKAT (STOCK TRANSFER & SHIPMENT)
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_transfer_items
    ADD COLUMN IF NOT EXISTS device_id INT,
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150);

ALTER TABLE delivery.shipment_items
    ADD COLUMN IF NOT EXISTS device_id INT,
    ADD COLUMN IF NOT EXISTS device_name VARCHAR(150),
    ADD COLUMN IF NOT EXISTS device_type VARCHAR(30),
    ADD COLUMN IF NOT EXISTS device_brand VARCHAR(100),
    ADD COLUMN IF NOT EXISTS device_model VARCHAR(150);

DO $$
DECLARE
    tbl RECORD;
    cname TEXT;
BEGIN
    FOR tbl IN
        SELECT * FROM (VALUES
            ('inventory', 'stock_transfer_items'),
            ('delivery',  'shipment_items')
        ) AS v(schema_name, table_name)
    LOOP
        cname := tbl.table_name || '_device_id_fkey';
        IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = cname) THEN
            EXECUTE format(
                'ALTER TABLE %I.%I ADD CONSTRAINT %I FOREIGN KEY (device_id) REFERENCES master.devices(id) ON DELETE SET NULL',
                tbl.schema_name, tbl.table_name, cname
            );
        END IF;
    END LOOP;
END $$;

DO $$
BEGIN
    ALTER TABLE inventory.stock_transfer_items
        DROP CONSTRAINT IF EXISTS stock_transfer_items_item_type_check;
    ALTER TABLE inventory.stock_transfer_items
        ADD CONSTRAINT stock_transfer_items_item_type_check
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE'));

    ALTER TABLE inventory.stock_transfer_items
        DROP CONSTRAINT IF EXISTS chk_transfer_item_ref;
    ALTER TABLE inventory.stock_transfer_items
        ADD CONSTRAINT chk_transfer_item_ref CHECK (
            (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL) OR
            (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL) OR
            (item_type = 'DEVICE'     AND product_id IS NULL AND ingredient_id IS NULL AND device_id IS NOT NULL)
        );

    ALTER TABLE delivery.shipment_items
        DROP CONSTRAINT IF EXISTS shipment_items_item_type_check;
    ALTER TABLE delivery.shipment_items
        ADD CONSTRAINT shipment_items_item_type_check
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE'));

    ALTER TABLE delivery.shipment_items
        DROP CONSTRAINT IF EXISTS chk_shipment_items_item_reference;
    ALTER TABLE delivery.shipment_items
        ADD CONSTRAINT chk_shipment_items_item_reference CHECK (
            (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL) OR
            (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL) OR
            (item_type = 'DEVICE'     AND product_id IS NULL AND ingredient_id IS NULL AND device_id IS NOT NULL)
        );
END $$;

CREATE INDEX IF NOT EXISTS idx_stock_transfer_items_device
    ON inventory.stock_transfer_items (device_id) WHERE device_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_shipment_items_device
    ON delivery.shipment_items (device_id) WHERE device_id IS NOT NULL;

COMMIT;
