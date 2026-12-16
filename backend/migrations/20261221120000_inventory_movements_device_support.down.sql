-- Rollback dukungan perangkat pada buku mutasi stok.

DROP INDEX IF EXISTS inventory.idx_stock_movement_details_device;

DELETE FROM inventory.stock_movement_details WHERE item_type = 'DEVICE';

ALTER TABLE inventory.stock_movement_details
    DROP CONSTRAINT IF EXISTS chk_movement_detail_item_ref;
ALTER TABLE inventory.stock_movement_details
    ADD CONSTRAINT chk_movement_detail_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL)
        OR (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    );

ALTER TABLE inventory.stock_movement_details
    DROP CONSTRAINT IF EXISTS stock_movement_details_item_type_check;
ALTER TABLE inventory.stock_movement_details
    ADD CONSTRAINT stock_movement_details_item_type_check
    CHECK (item_type IN ('PRODUCT', 'INGREDIENT'));

ALTER TABLE inventory.stock_movement_details
    DROP CONSTRAINT IF EXISTS stock_movement_details_device_id_fkey;
ALTER TABLE inventory.stock_movement_details
    DROP COLUMN IF EXISTS device_id;

-- Header mutasi dengan tipe aksi perangkat murni tidak dapat dipertahankan
-- setelah detail perangkat dihapus, sehingga ikut dibersihkan.
DELETE FROM inventory.stock_movements
WHERE movement_type IN ('ROOM_RELOCATION', 'MAINTENANCE_OUT', 'MAINTENANCE_IN', 'ADJUSTMENT_IN');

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
        'OPNAME'
    ));
