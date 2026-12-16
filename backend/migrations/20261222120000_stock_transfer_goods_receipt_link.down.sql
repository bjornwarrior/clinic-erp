-- Rollback tautan distribusi pasca-GRN pada transfer antar-cabang.

DROP INDEX IF EXISTS inventory.idx_stock_transfers_goods_receipt;

ALTER TABLE inventory.stock_transfers
    DROP CONSTRAINT IF EXISTS stock_transfers_goods_receipt_id_fkey;

ALTER TABLE inventory.stock_transfers
    DROP COLUMN IF EXISTS goods_receipt_id;
