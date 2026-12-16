-- Distribusi pasca-GRN: setiap transfer yang lahir dari pintasan penerimaan
-- barang menyimpan GRN asalnya sehingga alur dokumen dapat ditelusuri dua arah
-- (GOODS_RECEIPT <-> STOCK_TRANSFER) dan ditempatkan pada Lajur 7.

ALTER TABLE inventory.stock_transfers
    ADD COLUMN IF NOT EXISTS goods_receipt_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_transfers_goods_receipt_id_fkey') THEN
        ALTER TABLE inventory.stock_transfers
            ADD CONSTRAINT stock_transfers_goods_receipt_id_fkey
            FOREIGN KEY (goods_receipt_id) REFERENCES purchasing.goods_receipts(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_stock_transfers_goods_receipt
    ON inventory.stock_transfers (goods_receipt_id);

-- Backfill transfer perangkat yang sudah ada dari unit fisik yang tertaut GRN.
UPDATE inventory.stock_transfers st
SET goods_receipt_id = src.goods_receipt_id
FROM (
    SELECT DISTINCT ON (sti.stock_transfer_id) sti.stock_transfer_id, d.goods_receipt_id
    FROM inventory.stock_transfer_items sti
    JOIN master.devices d ON d.id = sti.device_id
    WHERE d.goods_receipt_id IS NOT NULL
    ORDER BY sti.stock_transfer_id, d.goods_receipt_id
) src
WHERE src.stock_transfer_id = st.id AND st.goods_receipt_id IS NULL;
