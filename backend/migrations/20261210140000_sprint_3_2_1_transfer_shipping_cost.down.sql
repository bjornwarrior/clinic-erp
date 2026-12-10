-- =============================================================================
-- Rollback Sprint 3.2.1 — hapus kolom biaya ongkos kirim pengiriman transfer.
-- =============================================================================

BEGIN;

ALTER TABLE inventory.stock_transfer_shipments
    DROP COLUMN IF EXISTS shipping_cost;

COMMIT;
