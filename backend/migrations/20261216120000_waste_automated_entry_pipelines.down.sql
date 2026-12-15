-- =============================================================================
-- ROLLBACK SPRINT 3.5: PIPA ENTRI OTOMATIS LIMBAH
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 4. GRN: hapus kuantitas ditolak yang sudah diselesaikan
-- -----------------------------------------------------------------------------
ALTER TABLE purchasing.goods_receipt_items
    DROP CONSTRAINT IF EXISTS goods_receipt_items_rejected_resolved_quantity_check;
ALTER TABLE purchasing.goods_receipt_items
    DROP COLUMN IF EXISTS rejected_resolved_quantity;

-- -----------------------------------------------------------------------------
-- 3. POD: hapus foto bukti kerusakan
-- -----------------------------------------------------------------------------
ALTER TABLE delivery.proof_of_deliveries
    DROP COLUMN IF EXISTS damage_evidence_photo_url;

-- -----------------------------------------------------------------------------
-- 2. OPNAME: hapus pemisahan kuantitas fisik
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_expired_quantity_check;
ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_damaged_quantity_check;
ALTER TABLE inventory.stock_count_items
    DROP CONSTRAINT IF EXISTS stock_count_items_good_quantity_check;
ALTER TABLE inventory.stock_count_items
    DROP COLUMN IF EXISTS expired_quantity;
ALTER TABLE inventory.stock_count_items
    DROP COLUMN IF EXISTS damaged_quantity;
ALTER TABLE inventory.stock_count_items
    DROP COLUMN IF EXISTS good_quantity;

-- -----------------------------------------------------------------------------
-- 1. HEADER PEMUSNAHAN STOK
-- -----------------------------------------------------------------------------
-- Pemusnahan non-stok tidak memiliki batch; hapus lebih dulu agar batch_id
-- dapat dikembalikan menjadi NOT NULL.
DELETE FROM waste.stock_write_offs WHERE deducts_inventory = FALSE;

ALTER TABLE waste.stock_write_off_items
    ALTER COLUMN batch_id SET NOT NULL;

DROP INDEX IF EXISTS idx_stock_write_offs_source;

ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_settlement_scheme_check;
ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_source_type_check;
ALTER TABLE waste.stock_write_offs
    DROP CONSTRAINT IF EXISTS stock_write_offs_write_off_reason_check;
ALTER TABLE waste.stock_write_offs
    ADD CONSTRAINT stock_write_offs_write_off_reason_check CHECK (
        write_off_reason IN (
            'EXPIRED', 'DAMAGED_IN_STORAGE', 'CONTAMINATED', 'OPENED_VIAL_LEFTOVER',
            'RECALLED_NON_RETURNABLE', 'OTHER'
        )
    );

ALTER TABLE waste.stock_write_offs
    DROP COLUMN IF EXISTS settlement_scheme,
    DROP COLUMN IF EXISTS source_document_number,
    DROP COLUMN IF EXISTS source_document_id,
    DROP COLUMN IF EXISTS source_type,
    DROP COLUMN IF EXISTS deducts_inventory;

-- -----------------------------------------------------------------------------
-- 8. KEMBALIKAN AKSI AUDIT KE DAFTAR SEBELUMNYA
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
        'TRIAGED_TO_TRANSFER'
    ));
