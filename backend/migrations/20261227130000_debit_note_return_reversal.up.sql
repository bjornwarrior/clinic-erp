BEGIN;

ALTER TABLE inventory.stock_movements DROP CONSTRAINT IF EXISTS stock_movements_movement_type_check;
ALTER TABLE inventory.stock_movements ADD CONSTRAINT stock_movements_movement_type_check
    CHECK (movement_type IN (
        'SALE', 'PURCHASE_RECEIPT', 'PURCHASE_RETURN', 'PURCHASE_RETURN_REVERSAL',
        'TRANSFER_IN', 'TRANSFER_OUT', 'ADJUSTMENT', 'RETURN_IN', 'WASTE',
        'RECIPE_DEDUCT', 'BOM_DEDUCT', 'OPNAME', 'ROOM_RELOCATION',
        'MAINTENANCE_OUT', 'MAINTENANCE_IN', 'ADJUSTMENT_IN'
    ));

COMMIT;
