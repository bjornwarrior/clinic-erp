-- -----------------------------------------------------------------------------
-- MVP-3: izinkan mutasi stok tipe PURCHASE_RETURN untuk Nota Debit / Retur
-- Pembelian yang diterbitkan ke pemasok (PRD-015 Epic 5).
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_movements
    DROP CONSTRAINT IF EXISTS stock_movements_movement_type_check;

ALTER TABLE inventory.stock_movements
    ADD CONSTRAINT stock_movements_movement_type_check
    CHECK (movement_type IN ('SALE', 'PURCHASE_RECEIPT', 'PURCHASE_RETURN',
                             'TRANSFER_IN', 'TRANSFER_OUT', 'ADJUSTMENT', 'RETURN_IN',
                             'WASTE', 'RECIPE_DEDUCT', 'BOM_DEDUCT', 'OPNAME'));
