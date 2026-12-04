-- =============================================================================
-- MIGRATION: 20261204150000_sprint_1_3_master_catalog.down.sql
-- ROLLBACK SPRINT 1.3 — MASTER CATALOG & AUDIT LOGS
--
-- Urutan drop mengikuti dependensi foreign key (anak -> induk).
-- =============================================================================

-- Trigger & fungsi audit
DROP TRIGGER IF EXISTS trg_treatment_ingredients_history ON master.treatment_ingredients;
DROP TRIGGER IF EXISTS trg_catalog_prices_history ON master.catalog_prices;
DROP FUNCTION IF EXISTS logs.fn_log_treatment_ingredient_change() CASCADE;
DROP FUNCTION IF EXISTS logs.fn_log_catalog_price_change() CASCADE;

-- Audit logs
DROP TABLE IF EXISTS logs.treatment_ingredient_histories CASCADE;
DROP TABLE IF EXISTS logs.catalog_price_histories CASCADE;

-- Harga
DROP TABLE IF EXISTS master.catalog_prices CASCADE;

-- Membership
DROP TABLE IF EXISTS master.membership_benefit_items CASCADE;
DROP TABLE IF EXISTS master.membership_benefits CASCADE;
DROP TABLE IF EXISTS master.memberships CASCADE;

-- Package
DROP TABLE IF EXISTS master.package_benefit_items CASCADE;
DROP TABLE IF EXISTS master.package_benefits CASCADE;
DROP TABLE IF EXISTS master.packages CASCADE;

-- Administration fee
DROP TABLE IF EXISTS master.administration_fees CASCADE;

-- Treatment & BOM
DROP TABLE IF EXISTS master.treatment_ingredients CASCADE;
DROP TABLE IF EXISTS master.treatments CASCADE;

-- Ingredients & Products
DROP TABLE IF EXISTS master.ingredients CASCADE;
DROP TABLE IF EXISTS master.products CASCADE;

-- Klasifikasi & satuan
DROP TABLE IF EXISTS master.unit_conversions CASCADE;
DROP TABLE IF EXISTS master.brands CASCADE;
DROP TABLE IF EXISTS master.catalog_categories CASCADE;
DROP TABLE IF EXISTS master.units CASCADE;

DROP SCHEMA IF EXISTS logs CASCADE;
