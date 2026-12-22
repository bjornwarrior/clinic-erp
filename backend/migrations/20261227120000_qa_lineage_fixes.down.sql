BEGIN;

UPDATE purchasing.debit_notes
SET status = 'ISSUED_TO_VENDOR'
WHERE status IN ('DISPUTED', 'REJECTED_BY_VENDOR');

ALTER TABLE purchasing.debit_notes DROP CONSTRAINT IF EXISTS debit_notes_status_check;
ALTER TABLE purchasing.debit_notes ADD CONSTRAINT debit_notes_status_check
    CHECK (status IN (
        'DRAFT',
        'ISSUED_TO_VENDOR',
        'ACCEPTED_BY_VENDOR',
        'REFUNDED',
        'CANCELLED'
    ));

ALTER TABLE purchasing.debit_notes
    DROP COLUMN IF EXISTS dispute_reason,
    DROP COLUMN IF EXISTS dispute_at,
    DROP COLUMN IF EXISTS rejection_reason,
    DROP COLUMN IF EXISTS rejected_at;

DROP INDEX IF EXISTS purchasing.idx_goods_receipts_shipment_id;
DROP INDEX IF EXISTS purchasing.uq_goods_receipts_active_shipment;
ALTER TABLE purchasing.goods_receipts DROP COLUMN IF EXISTS shipment_id;

COMMIT;
