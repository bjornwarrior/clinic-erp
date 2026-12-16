-- GELOMBANG 2 (lanjutan): dukungan perangkat (DEVICE) pada buku mutasi stok.
-- Perangkat bukan item batch, sehingga baris mutasi perangkat ditautkan langsung
-- ke master.devices dan tidak memotong saldo batch/product_stocks.

ALTER TABLE inventory.stock_movements
    DROP CONSTRAINT IF EXISTS stock_movements_movement_type_check;
ALTER TABLE inventory.stock_movements
    ADD CONSTRAINT stock_movements_movement_type_check
    CHECK (movement_type IN (
        'SALE',
        'PURCHASE_RECEIPT',
        'PURCHASE_RETURN',
        'TRANSFER_IN',
        'TRANSFER_OUT',
        'ADJUSTMENT',
        'RETURN_IN',
        'WASTE',
        'RECIPE_DEDUCT',
        'BOM_DEDUCT',
        'OPNAME',
        'ROOM_RELOCATION',
        'MAINTENANCE_OUT',
        'MAINTENANCE_IN',
        'ADJUSTMENT_IN'
    ));

ALTER TABLE inventory.stock_movement_details
    ADD COLUMN IF NOT EXISTS device_id INT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_movement_details_device_id_fkey') THEN
        ALTER TABLE inventory.stock_movement_details
            ADD CONSTRAINT stock_movement_details_device_id_fkey
            FOREIGN KEY (device_id) REFERENCES master.devices(id);
    END IF;
END $$;

ALTER TABLE inventory.stock_movement_details
    DROP CONSTRAINT IF EXISTS stock_movement_details_item_type_check;
ALTER TABLE inventory.stock_movement_details
    ADD CONSTRAINT stock_movement_details_item_type_check
    CHECK (item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE'));

ALTER TABLE inventory.stock_movement_details
    DROP CONSTRAINT IF EXISTS chk_movement_detail_item_ref;
ALTER TABLE inventory.stock_movement_details
    ADD CONSTRAINT chk_movement_detail_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL)
        OR (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL)
        OR (item_type = 'DEVICE' AND device_id IS NOT NULL AND product_id IS NULL AND ingredient_id IS NULL)
    );

CREATE INDEX IF NOT EXISTS idx_stock_movement_details_device
    ON inventory.stock_movement_details (device_id);
