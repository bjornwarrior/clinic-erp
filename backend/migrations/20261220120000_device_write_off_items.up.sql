-- GELOMBANG 2 (lanjutan): pemusnahan perangkat (e-waste) pada buku pemusnahan.
-- Perangkat bukan stok batch, sehingga baris pemusnahan perangkat ditautkan
-- langsung ke master.devices dan tidak memotong saldo/valuasi inventori.

ALTER TABLE waste.stock_write_off_items
    ADD COLUMN IF NOT EXISTS device_id INT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_write_off_items_device_id_fkey') THEN
        ALTER TABLE waste.stock_write_off_items
            ADD CONSTRAINT stock_write_off_items_device_id_fkey
            FOREIGN KEY (device_id) REFERENCES master.devices(id);
    END IF;
END $$;

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_item_type_check;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT stock_write_off_items_item_type_check
    CHECK (item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE'));

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS chk_stock_write_off_items_item_reference;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT chk_stock_write_off_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL)
        OR (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL)
        OR (item_type = 'DEVICE' AND device_id IS NOT NULL AND product_id IS NULL AND ingredient_id IS NULL)
    );

CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_device
    ON waste.stock_write_off_items (device_id);

-- Triage & permintaan barang perangkat membutuhkan akses baca registri perangkat.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code = 'master:device:read'
WHERE r.code IN ('INVENTORY_MGR', 'HO_MANAGER', 'BRANCH_MGR')
ON CONFLICT DO NOTHING;
