-- =============================================================================
-- MIGRATION: 000001_init_master_schema.down.sql
-- ROLLBACK SKEMA MASTER — GLORY CLINIC MANAGEMENT SYSTEM
-- =============================================================================

DROP TABLE IF EXISTS master.couriers CASCADE;
DROP TABLE IF EXISTS master.waste_types CASCADE;
DROP TABLE IF EXISTS master.equity_types CASCADE;
DROP TABLE IF EXISTS master.asset_categories CASCADE;
DROP TABLE IF EXISTS master.system_parameters CASCADE;
DROP TABLE IF EXISTS master.integration_endpoints CASCADE;
DROP TABLE IF EXISTS master.sequence_numbers CASCADE;
DROP TABLE IF EXISTS master.document_types CASCADE;
DROP TABLE IF EXISTS master.tax_rates CASCADE;
DROP TABLE IF EXISTS master.banks CASCADE;
DROP TABLE IF EXISTS master.payment_gateways CASCADE;
DROP TABLE IF EXISTS master.payment_methods CASCADE;
DROP TABLE IF EXISTS master.chart_of_accounts CASCADE;
DROP TABLE IF EXISTS master.consent_templates CASCADE;
DROP TABLE IF EXISTS master.medical_icd10 CASCADE;
DROP TABLE IF EXISTS master.practitioner_specialties CASCADE;
DROP TABLE IF EXISTS master.bundles CASCADE;
DROP TABLE IF EXISTS master.services CASCADE;
DROP TABLE IF EXISTS master.service_categories CASCADE;
DROP TABLE IF EXISTS master.products CASCADE;
DROP TABLE IF EXISTS master.unit_conversions CASCADE;
DROP TABLE IF EXISTS master.units CASCADE;
DROP TABLE IF EXISTS master.product_brands CASCADE;
DROP TABLE IF EXISTS master.product_categories CASCADE;
DROP TABLE IF EXISTS master.vendor_categories CASCADE;
DROP TABLE IF EXISTS master.vendors CASCADE;
DROP TABLE IF EXISTS master.customer_groups CASCADE;
DROP TABLE IF EXISTS master.customers CASCADE;
DROP TABLE IF EXISTS master.devices CASCADE;
DROP TABLE IF EXISTS master.rooms CASCADE;
DROP TABLE IF EXISTS master.outlets CASCADE;
DROP TABLE IF EXISTS master.departments CASCADE;
DROP TABLE IF EXISTS master.divisions CASCADE;
DROP TABLE IF EXISTS master.companies CASCADE;
DROP TABLE IF EXISTS master.regions CASCADE;
DROP TABLE IF EXISTS master.countries CASCADE;
DROP TABLE IF EXISTS master.currencies CASCADE;

DROP SCHEMA IF EXISTS master CASCADE;
