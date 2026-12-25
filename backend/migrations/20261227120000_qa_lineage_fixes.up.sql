BEGIN;

ALTER TABLE purchasing.debit_notes
    ADD COLUMN IF NOT EXISTS dispute_reason TEXT,
    ADD COLUMN IF NOT EXISTS dispute_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS rejection_reason TEXT,
    ADD COLUMN IF NOT EXISTS rejected_at TIMESTAMPTZ;

ALTER TABLE purchasing.debit_notes DROP CONSTRAINT IF EXISTS debit_notes_status_check;
ALTER TABLE purchasing.debit_notes ADD CONSTRAINT debit_notes_status_check
    CHECK (status IN (
        'DRAFT',
        'ISSUED_TO_VENDOR',
        'DISPUTED',
        'ACCEPTED_BY_VENDOR',
        'REJECTED_BY_VENDOR',
        'REFUNDED',
        'CANCELLED'
    ));

ALTER TABLE purchasing.goods_receipts
    ADD COLUMN IF NOT EXISTS shipment_id UUID REFERENCES delivery.shipments(id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_goods_receipts_active_shipment
    ON purchasing.goods_receipts (shipment_id)
    WHERE shipment_id IS NOT NULL AND status <> 'CANCELLED';

CREATE INDEX IF NOT EXISTS idx_goods_receipts_shipment_id
    ON purchasing.goods_receipts (shipment_id);

COMMIT;
