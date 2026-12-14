-- =============================================================================
-- Sprint 3.1.1 — Tambah entity_type audit untuk konversi satuan item
-- =============================================================================

BEGIN;

ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_entity_type_check;

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_entity_type_check
    CHECK (entity_type IN (
        'PRODUCT_STOCK', 'ITEM_BATCH', 'STOCK_RESERVATION', 'STOCK_MOVEMENT',
        'STOCK_TRANSFER', 'STOCK_COUNT', 'STOCK_ADJUSTMENT', 'COST_ADJUSTMENT',
        'ITEM_UOM'
    ));

COMMIT;
