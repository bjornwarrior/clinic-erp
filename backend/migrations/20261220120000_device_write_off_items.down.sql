-- Rollback pemusnahan perangkat pada buku pemusnahan.

DROP INDEX IF EXISTS waste.idx_stock_write_off_items_device;

DELETE FROM waste.stock_write_off_items WHERE item_type = 'DEVICE';

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS chk_stock_write_off_items_item_reference;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT chk_stock_write_off_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL)
        OR (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    );

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_item_type_check;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT stock_write_off_items_item_type_check
    CHECK (item_type IN ('PRODUCT', 'INGREDIENT'));

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_device_id_fkey;
ALTER TABLE waste.stock_write_off_items
    DROP COLUMN IF EXISTS device_id;

DELETE FROM iam.role_permissions rp
USING iam.roles r, iam.permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND p.code = 'master:device:read'
  AND r.code IN ('INVENTORY_MGR', 'HO_MANAGER', 'BRANCH_MGR');
