-- Down migration for HR master ID UUID->INT conversion is intentionally not automatic.
-- Reverting would require regenerating UUIDs and remapping all FK references safely.
-- Perform a manual, reviewed rollback if needed.
BEGIN;
RAISE EXCEPTION 'Down migration not supported automatically for convert_hr_master_ids_to_int; restore from backup or write a reviewed manual rollback.';
COMMIT;
