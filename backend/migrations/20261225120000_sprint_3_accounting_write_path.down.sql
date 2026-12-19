-- =============================================================================
-- ROLLBACK PRD-018 — FONDASI AKUNTANSI & PEMBAYARAN FAKTUR VENDOR
-- =============================================================================

BEGIN;

DROP VIEW IF EXISTS accounting.v_balance_sheet;
DROP VIEW IF EXISTS accounting.v_income_statement;
DROP VIEW IF EXISTS accounting.v_trial_balance;
DROP VIEW IF EXISTS accounting.v_general_ledger;

DROP TABLE IF EXISTS purchasing.vendor_bill_payments;
ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_paid_amount;
ALTER TABLE purchasing.vendor_bills
    DROP COLUMN IF EXISTS paid_amount;

DROP TABLE IF EXISTS accounting.accounting_audit_logs;
DROP TABLE IF EXISTS accounting.journal_entry_lines;
DROP INDEX IF EXISTS accounting.uq_journal_entries_source_event;
DROP INDEX IF EXISTS accounting.uq_journal_entries_reversal_of;
DROP TABLE IF EXISTS accounting.journal_entries;
DROP TABLE IF EXISTS accounting.account_mappings;
DROP TABLE IF EXISTS accounting.accounting_periods;
DROP TABLE IF EXISTS accounting.fiscal_years;
DROP SCHEMA IF EXISTS accounting;

ALTER TABLE master.chart_of_accounts
    DROP CONSTRAINT IF EXISTS chk_chart_of_accounts_normal_balance;
ALTER TABLE master.chart_of_accounts
    DROP COLUMN IF EXISTS is_system_account,
    DROP COLUMN IF EXISTS account_subtype,
    DROP COLUMN IF EXISTS normal_balance;

DELETE FROM iam.role_permissions
WHERE permission_id IN (
    SELECT id FROM iam.permissions
    WHERE code IN ('accounting:journal:read', 'purchasing:bill_payment:create', 'purchasing:bill_payment:void')
);
DELETE FROM iam.permissions
WHERE code IN ('accounting:journal:read', 'purchasing:bill_payment:create', 'purchasing:bill_payment:void');

COMMIT;
