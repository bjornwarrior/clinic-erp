-- Mengembalikan daftar jenis entitas dan aksi audit inventory ke kondisi semula.

ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_entity_type_check;
ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_action_check;

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_entity_type_check CHECK (entity_type IN (
        'PRODUCT_STOCK',
        'ITEM_BATCH',
        'STOCK_RESERVATION',
        'STOCK_MOVEMENT',
        'STOCK_TRANSFER',
        'STOCK_COUNT',
        'STOCK_ADJUSTMENT',
        'COST_ADJUSTMENT',
        'ITEM_UOM',
        'ITEM_SERIAL'
    ));

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_action_check CHECK (action IN (
        'CREATED',
        'UPDATED',
        'APPROVED',
        'REJECTED',
        'SHIPPED',
        'RECEIVED',
        'POSTED',
        'CANCELLED',
        'RESERVED',
        'RELEASED'
    ));
