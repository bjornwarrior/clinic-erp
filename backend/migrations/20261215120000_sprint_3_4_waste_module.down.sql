-- =============================================================================
-- ROLLBACK MIGRASI SPRINT 3.4: MODUL LIMBAH MEDIS B3 & PEMUSNAHAN STOK
-- Idempoten: seluruh DROP memakai IF EXISTS.
-- =============================================================================

BEGIN;

-- RBAC
DELETE FROM iam.role_permissions
 WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'waste:%');
DELETE FROM iam.permissions WHERE code LIKE 'waste:%';

-- Kembalikan constraint reservasi stok ke definisi Sprint 3.1/3.2.
ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_status_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_status_check CHECK (
        status IN ('ACTIVE', 'CONSUMED', 'RELEASED', 'EXPIRED')
    );

ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_source_type_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_source_type_check CHECK (
        source_type IN ('PENDING_TX', 'FULFILLMENT', 'TRANSFER', 'TREATMENT', 'MANUAL')
    );

ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_reservation_type_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_reservation_type_check CHECK (
        reservation_type IN ('ORDER', 'HOLD', 'PRE_ORDER', 'TRANSFER', 'TREATMENT')
    );

-- Tabel waste (urutan mengikuti foreign key).
DROP TABLE IF EXISTS waste.waste_audit_logs;
DROP TABLE IF EXISTS waste.waste_manifest_items;
DROP TABLE IF EXISTS waste.waste_manifests;
DROP TABLE IF EXISTS waste.empty_container_reconciliations;
DROP TABLE IF EXISTS waste.clinical_waste_logs;
DROP TABLE IF EXISTS waste.stock_write_off_items;
DROP TABLE IF EXISTS waste.stock_write_offs;
DROP TABLE IF EXISTS waste.waste_categories;
DROP SCHEMA IF EXISTS waste;

-- Perluasan master.
ALTER TABLE master.products
    DROP COLUMN IF EXISTS default_waste_category_code,
    DROP COLUMN IF EXISTS requires_empty_container_return;

ALTER TABLE master.ingredients
    DROP COLUMN IF EXISTS default_waste_category_code,
    DROP COLUMN IF EXISTS requires_empty_container_return;

ALTER TABLE master.vendors
    DROP COLUMN IF EXISTS environmental_license_number,
    DROP COLUMN IF EXISTS is_hazardous_waste_transporter;

COMMIT;
