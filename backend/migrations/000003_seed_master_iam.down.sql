-- =============================================================================
-- MIGRATION: 000003_seed_master_iam.down.sql
-- ROLLBACK SEED DATA AWAL SPRINT 1
-- =============================================================================

DELETE FROM iam.role_permissions
WHERE role_id IN (SELECT id FROM iam.roles WHERE code = 'SUPER_ADMIN');

DELETE FROM iam.permissions
WHERE code IN (
    'iam:user:create', 'iam:user:read', 'iam:user:update', 'iam:user:revoke_session',
    'iam:role:read', 'iam:role:update',
    'master:company:read', 'master:outlet:create', 'master:outlet:read', 'master:outlet:update'
);

DELETE FROM iam.roles
WHERE code IN ('SUPER_ADMIN', 'BRANCH_MGR', 'CASHIER', 'DOCTOR');

DELETE FROM master.outlets WHERE code = 'HQ';
DELETE FROM master.companies WHERE code = 'GLORY';
DELETE FROM master.countries WHERE iso_code = 'ID';
DELETE FROM master.currencies WHERE code = 'IDR';
