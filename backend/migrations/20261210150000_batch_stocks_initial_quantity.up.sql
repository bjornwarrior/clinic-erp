-- Tracks how much quantity entered each batch at a specific outlet, so the
-- Batches page can show "Sisa / Awal" per branch instead of the global batch
-- initial quantity. Idempotent: safe to re-run.

ALTER TABLE inventory.batch_stocks
    ADD COLUMN IF NOT EXISTS initial_quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (initial_quantity >= 0);

WITH inbound_per_outlet AS (
    SELECT
        smd.batch_id,
        sm.outlet_id,
        SUM(smd.quantity) AS total_in
    FROM inventory.stock_movement_details smd
    JOIN inventory.stock_movements sm ON sm.id = smd.stock_movement_id
    WHERE smd.batch_id IS NOT NULL
      AND smd.quantity > 0
    GROUP BY smd.batch_id, sm.outlet_id
)
UPDATE inventory.batch_stocks bs
SET initial_quantity = GREATEST(COALESCE(ipo.total_in, 0), bs.quantity)
FROM inbound_per_outlet ipo
WHERE bs.batch_id = ipo.batch_id
  AND bs.outlet_id = ipo.outlet_id
  AND bs.initial_quantity = 0;

-- Batches that never had a positive movement detail still need a sensible
-- baseline: whatever stock remains at that outlet is its recorded inbound.
UPDATE inventory.batch_stocks
SET initial_quantity = quantity
WHERE initial_quantity = 0
  AND quantity > 0;
