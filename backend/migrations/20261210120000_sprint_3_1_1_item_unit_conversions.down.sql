-- =============================================================================
-- Rollback Sprint 3.1.1 — Multi-UoM Conversion per Item
-- =============================================================================

BEGIN;

DROP TABLE IF EXISTS master.item_unit_conversions;

COMMIT;
