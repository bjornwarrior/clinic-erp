-- =============================================================================
-- MIGRATION: 000002_init_iam_schema.down.sql
-- ROLLBACK SKEMA IAM & RBAC
-- =============================================================================

DROP TABLE IF EXISTS iam.user_sessions CASCADE;
DROP TABLE IF EXISTS iam.role_permissions CASCADE;
DROP TABLE IF EXISTS iam.user_roles CASCADE;
DROP TABLE IF EXISTS iam.permissions CASCADE;
DROP TABLE IF EXISTS iam.roles CASCADE;
DROP TABLE IF EXISTS iam.users CASCADE;

DROP SCHEMA IF EXISTS iam CASCADE;
