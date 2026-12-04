-- =============================================================================
-- ROLLBACK MIGRATION: master.service_categories
-- Generated at : 2026-12-04T13:41:47+07:00
-- Purpose      : Menghapus tabel, trigger/fungsi audit terkait, serta membersihkan
--                registrasi permission IAM bawaan hasil backend/gen.
-- =============================================================================

-- +goose Up
-- +goose StatementBegin

-- 1. Hapus Trigger & Fungsi Audit Trail (jika ada)
DROP TRIGGER IF EXISTS trg_service_categories_history ON master.service_categories;
DROP FUNCTION IF EXISTS master.fn_log_service_category_change() CASCADE;

-- 2. Hapus Tabel Utama beserta relasi dependent (CASCADE)
DROP TABLE IF EXISTS master.service_categories CASCADE;

-- 3. Bersihkan Permission IAM di database (jika tabel iam.permissions tersedia)
DO $$
BEGIN
    IF to_regclass('iam.role_permissions') IS NOT NULL AND to_regclass('iam.permissions') IS NOT NULL THEN
        DELETE FROM iam.role_permissions
        WHERE permission_id IN (
            SELECT id FROM iam.permissions
            WHERE code LIKE 'master:service_category:%'
        );
    END IF;

    IF to_regclass('iam.permissions') IS NOT NULL THEN
        DELETE FROM iam.permissions
        WHERE code LIKE 'master:service_category:%';
    END IF;
END $$;

-- +goose StatementEnd
