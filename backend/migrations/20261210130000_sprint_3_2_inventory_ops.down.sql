-- =============================================================================
-- Rollback Sprint 3.2 — Operasional Inventory Lanjutan
-- Aman dijalankan berulang (IF EXISTS).
-- =============================================================================

BEGIN;

-- Permission Sprint 3.2 (role_permissions ikut terhapus via ON DELETE CASCADE).
DELETE FROM iam.permissions
WHERE code IN (
    'inventory:reservation:manage',
    'inventory:transfer:read', 'inventory:transfer:request', 'inventory:transfer:approve',
    'inventory:opname:approve',
    'inventory:valuation:read', 'inventory:valuation:adjust'
);

DROP INDEX IF EXISTS inventory.idx_valuation_layers_batch;
DROP INDEX IF EXISTS inventory.idx_stock_count_items_parent;
DROP INDEX IF EXISTS inventory.idx_stock_transfer_items_parent;
DROP INDEX IF EXISTS inventory.idx_stock_reservations_expiry;

-- Kembalikan constraint audit ke daftar entitas Sprint 3.1.
ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_entity_type_check;

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_entity_type_check
    CHECK (entity_type IN ('PRODUCT_STOCK', 'ITEM_BATCH', 'STOCK_RESERVATION', 'STOCK_MOVEMENT',
                           'STOCK_TRANSFER', 'STOCK_COUNT', 'STOCK_ADJUSTMENT', 'COST_ADJUSTMENT',
                           'ITEM_UOM'));

DROP TABLE IF EXISTS inventory.stock_adjustment_items;

ALTER TABLE inventory.stock_counts
    DROP COLUMN IF EXISTS location_code;

ALTER TABLE inventory.stock_reservations
    DROP COLUMN IF EXISTS notes,
    DROP COLUMN IF EXISTS reference_number;

COMMIT;
