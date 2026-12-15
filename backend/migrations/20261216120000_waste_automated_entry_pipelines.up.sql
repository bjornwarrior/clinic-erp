-- =============================================================================
-- SPRINT 3.5: PIPA ENTRI OTOMATIS LIMBAH (OPNAME, POD, QC GRN)
-- =============================================================================
-- Tiga alur masuk otomatis ke modul limbah:
--   1. Stock Opname  -> barang rusak/kedaluwarsa menjadi WOF SUBMITTED.
--   2. Delivery POD  -> barang rusak dalam perjalanan menjadi WOF SUBMITTED.
--   3. QC GRN        -> barang ditolak dimusnahkan di tempat (non-stok / WOF).
--
-- Migrasi ini idempoten: seluruh DDL memakai IF NOT EXISTS, dan backfill hanya
-- menyentuh baris yang belum pernah terisi.
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. HEADER PEMUSNAHAN STOK: SUMBER DOKUMEN & SKEMA PENYELESAIAN VENDOR
-- -----------------------------------------------------------------------------
ALTER TABLE waste.stock_write_offs
    ADD COLUMN IF NOT EXISTS deducts_inventory BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS source_type VARCHAR(40) NOT NULL DEFAULT 'MANUAL',
    ADD COLUMN IF NOT EXISTS source_document_id UUID,
    ADD COLUMN IF NOT EXISTS source_document_number VARCHAR(60),
    ADD COLUMN IF NOT EXISTS settlement_scheme VARCHAR(30);

ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_write_off_reason_check;
ALTER TABLE waste.stock_write_offs
    ADD CONSTRAINT stock_write_offs_write_off_reason_check CHECK (
        write_off_reason IN (
            'EXPIRED', 'DAMAGED_IN_STORAGE', 'CONTAMINATED', 'OPENED_VIAL_LEFTOVER',
            'RECALLED_NON_RETURNABLE', 'DAMAGED_IN_TRANSIT', 'QC_REJECTED_DESTROY_ON_SITE', 'OTHER'
        )
    );

ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_source_type_check;
ALTER TABLE waste.stock_write_offs
    ADD CONSTRAINT stock_write_offs_source_type_check CHECK (
        source_type IN ('MANUAL', 'STOCK_OPNAME', 'DELIVERY_POD', 'GOODS_RECEIPT_REJECTION')
    );

ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_settlement_scheme_check;
ALTER TABLE waste.stock_write_offs
    ADD CONSTRAINT stock_write_offs_settlement_scheme_check CHECK (
        settlement_scheme IS NULL OR settlement_scheme IN ('FINANCIAL_CREDIT', 'REPLACEMENT', 'INTERNAL_LOSS')
    );

CREATE INDEX IF NOT EXISTS idx_stock_write_offs_source
    ON waste.stock_write_offs (source_type, source_document_id);

-- Barang yang dimusnahkan di tempat (reject QC) tidak selalu memiliki batch di
-- gudang, sehingga batch_id pada rincian pemusnahan wajib boleh kosong.
ALTER TABLE waste.stock_write_off_items
    ALTER COLUMN batch_id DROP NOT NULL;

-- -----------------------------------------------------------------------------
-- 2. OPNAME: PEMISAHAN KUANTITAS FISIK BAIK / RUSAK / KEDALUWARSA
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_count_items
    ADD COLUMN IF NOT EXISTS good_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS damaged_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS expired_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0;

ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_good_quantity_check;
ALTER TABLE inventory.stock_count_items
    ADD CONSTRAINT stock_count_items_good_quantity_check CHECK (good_quantity >= 0);
ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_damaged_quantity_check;
ALTER TABLE inventory.stock_count_items
    ADD CONSTRAINT stock_count_items_damaged_quantity_check CHECK (damaged_quantity >= 0);
ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_expired_quantity_check;
ALTER TABLE inventory.stock_count_items
    ADD CONSTRAINT stock_count_items_expired_quantity_check CHECK (expired_quantity >= 0);

-- Backfill: baris lama dianggap seluruhnya barang baik.
UPDATE inventory.stock_count_items
SET good_quantity = physical_qty
WHERE good_quantity = 0 AND damaged_quantity = 0 AND expired_quantity = 0 AND physical_qty > 0;

-- -----------------------------------------------------------------------------
-- 3. BUKTI TERIMA (POD): FOTO BUKTI KERUSAKAN
-- -----------------------------------------------------------------------------
ALTER TABLE delivery.proof_of_deliveries
    ADD COLUMN IF NOT EXISTS damage_evidence_photo_url TEXT;

-- -----------------------------------------------------------------------------
-- 4. GRN: KUANTITAS DITOLAK YANG SUDAH DISELESAIKAN (RETUR / MUSNAH DI TEMPAT)
-- -----------------------------------------------------------------------------
ALTER TABLE purchasing.goods_receipt_items
    ADD COLUMN IF NOT EXISTS rejected_resolved_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0;

ALTER TABLE purchasing.goods_receipt_items
    DROP CONSTRAINT IF EXISTS goods_receipt_items_rejected_resolved_quantity_check;
ALTER TABLE purchasing.goods_receipt_items
    ADD CONSTRAINT goods_receipt_items_rejected_resolved_quantity_check CHECK (
        rejected_resolved_quantity >= 0 AND rejected_resolved_quantity <= quantity_rejected
    );

-- Backfill dari nota debit yang sudah diterbitkan untuk GRN yang sama.
WITH resolved AS (
    SELECT gri.id, SUM(dni.quantity_returned) AS resolved_quantity
    FROM purchasing.goods_receipt_items gri
    JOIN purchasing.debit_notes dn
        ON dn.goods_receipt_id = gri.goods_receipt_id
       AND dn.status <> 'CANCELLED'
    JOIN purchasing.debit_note_items dni
        ON dni.debit_note_id = dn.id
       AND dni.item_type = gri.item_type
       AND COALESCE(dni.product_id, 0) = COALESCE(gri.product_id, 0)
       AND COALESCE(dni.ingredient_id, 0) = COALESCE(gri.ingredient_id, 0)
       AND dni.unit_id = gri.unit_id
    GROUP BY gri.id
)
UPDATE purchasing.goods_receipt_items gri
SET rejected_resolved_quantity = LEAST(gri.quantity_rejected, resolved.resolved_quantity)
FROM resolved
WHERE gri.id = resolved.id
  AND gri.rejected_resolved_quantity = 0;

-- -----------------------------------------------------------------------------
-- 8. AKSI AUDIT OPNAME YANG MEMBENTUK PEMUSNAHAN
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_action_check;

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
        'RELEASED',
        'SUBMITTED',
        'VALIDATED',
        'FORWARDED',
        'FULFILLED',
        'AUTO_DRAFTED',
        'TRIAGED_TO_PURCHASE_REQUEST',
        'TRIAGED_TO_TRANSFER',
        'WRITE_OFF_CREATED',
        'DAMAGE_WRITE_OFF'
    ));
