-- -----------------------------------------------------------------------------
-- Rollback: hapus mutasi retur pembelian lebih dulu agar constraint lama valid.
-- -----------------------------------------------------------------------------
DELETE FROM inventory.stock_movement_details
 WHERE stock_movement_id IN (
    SELECT id FROM inventory.stock_movements WHERE movement_type = 'PURCHASE_RETURN'
 );

DELETE FROM inventory.stock_movements WHERE movement_type = 'PURCHASE_RETURN';

ALTER TABLE inventory.stock_movements
    DROP CONSTRAINT IF EXISTS stock_movements_movement_type_check;

ALTER TABLE inventory.stock_movements
    ADD CONSTRAINT stock_movements_movement_type_check
    CHECK (movement_type IN ('SALE', 'PURCHASE_RECEIPT', 'TRANSFER_IN', 'TRANSFER_OUT',
                             'ADJUSTMENT', 'RETURN_IN', 'WASTE', 'RECIPE_DEDUCT',
                             'BOM_DEDUCT', 'OPNAME'));
