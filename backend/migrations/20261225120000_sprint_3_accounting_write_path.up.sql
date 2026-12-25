-- =============================================================================
-- PRD-018 FINALISASI SPRINT 3 — FONDASI AKUNTANSI (WRITE PATH) & PEMBAYARAN FAKTUR
-- =============================================================================
-- 1. Penyesuaian aditif master.chart_of_accounts (normal_balance/subtype/system).
-- 2. Skema accounting (fiscal_years, accounting_periods, account_mappings,
--    journal_entries, journal_entry_lines, accounting_audit_logs).
-- 3. purchasing.vendor_bills.paid_amount + purchasing.vendor_bill_payments.
-- 4. Izin RBAC accounting:journal:read & purchasing:bill_payment:{create,void}.
-- 5. Empat PostgreSQL VIEW pelaporan: Buku Besar, Neraca Saldo, Laba Rugi, Neraca.
--
-- Migrasi idempoten dan reversible. Hybrid ID: master/accounting config INT,
-- transaksi jurnal/pembayaran UUID, audit BIGINT.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER.CHART_OF_ACCOUNTS (ADITIF)
-- -----------------------------------------------------------------------------
ALTER TABLE master.chart_of_accounts
    ADD COLUMN IF NOT EXISTS normal_balance VARCHAR(10),
    ADD COLUMN IF NOT EXISTS account_subtype VARCHAR(40),
    ADD COLUMN IF NOT EXISTS is_system_account BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE master.chart_of_accounts
   SET normal_balance = CASE
        WHEN account_type IN ('ASSET', 'EXPENSE') THEN 'DEBIT'
        ELSE 'CREDIT'
   END
 WHERE normal_balance IS NULL;

ALTER TABLE master.chart_of_accounts
    ALTER COLUMN normal_balance SET NOT NULL;

ALTER TABLE master.chart_of_accounts
    DROP CONSTRAINT IF EXISTS chk_chart_of_accounts_normal_balance;
ALTER TABLE master.chart_of_accounts
    ADD CONSTRAINT chk_chart_of_accounts_normal_balance
        CHECK (normal_balance IN ('DEBIT', 'CREDIT'));

-- -----------------------------------------------------------------------------
-- 2. SKEMA ACCOUNTING
-- -----------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS accounting;

CREATE TABLE IF NOT EXISTS accounting.fiscal_years (
    id                INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id        INT NOT NULL REFERENCES master.companies(id),
    year_number       INT NOT NULL CHECK (year_number BETWEEN 2000 AND 2100),
    start_date        DATE NOT NULL,
    end_date          DATE NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'OPEN'
                      CHECK (status IN ('OPEN', 'CLOSED')),
    closed_at         TIMESTAMPTZ,
    closed_by_user_id UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_fiscal_years_date_range CHECK (end_date >= start_date),
    CONSTRAINT uq_fiscal_years_company_year UNIQUE (company_id, year_number),
    CONSTRAINT uq_fiscal_years_id_company UNIQUE (id, company_id)
);

CREATE TABLE IF NOT EXISTS accounting.accounting_periods (
    id                INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    fiscal_year_id    INT NOT NULL,
    company_id        INT NOT NULL REFERENCES master.companies(id),
    period_month      INT NOT NULL CHECK (period_month BETWEEN 1 AND 12),
    start_date        DATE NOT NULL,
    end_date          DATE NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'OPEN'
                      CHECK (status IN ('OPEN', 'SOFT_CLOSED', 'HARD_CLOSED')),
    closed_at         TIMESTAMPTZ,
    closed_by_user_id UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_accounting_periods_date_range CHECK (end_date >= start_date),
    CONSTRAINT uq_accounting_periods_year_month UNIQUE (fiscal_year_id, period_month),
    CONSTRAINT uq_accounting_periods_id_company UNIQUE (id, company_id),
    CONSTRAINT fk_accounting_periods_fiscal_year_company
        FOREIGN KEY (fiscal_year_id, company_id)
        REFERENCES accounting.fiscal_years(id, company_id)
);

CREATE TABLE IF NOT EXISTS accounting.account_mappings (
    id                  INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id          INT REFERENCES master.companies(id),
    mapping_key         VARCHAR(80) NOT NULL,
    item_type           VARCHAR(20)
                        CHECK (item_type IS NULL OR item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE', 'TREATMENT', 'PACKAGE')),
    device_type         VARCHAR(30),
    payment_method_id   INT REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    tax_rate_id         INT REFERENCES master.tax_rates(id),
    account_id          INT NOT NULL REFERENCES master.chart_of_accounts(id),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_account_mappings_scope
ON accounting.account_mappings (
    COALESCE(company_id, 0),
    mapping_key,
    COALESCE(item_type, ''),
    COALESCE(device_type, ''),
    COALESCE(payment_method_id, 0),
    COALESCE(payment_gateway_id, 0),
    COALESCE(bank_id, 0),
    COALESCE(tax_rate_id, 0)
);

CREATE INDEX IF NOT EXISTS idx_account_mappings_key
ON accounting.account_mappings (mapping_key)
WHERE is_active = TRUE;

CREATE TABLE IF NOT EXISTS accounting.journal_entries (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id             INT NOT NULL REFERENCES master.companies(id),
    period_id              INT NOT NULL,
    journal_number         VARCHAR(50) NOT NULL,
    transaction_date       DATE NOT NULL,
    posting_date           DATE NOT NULL,
    entry_type             VARCHAR(25) NOT NULL DEFAULT 'AUTO'
                           CHECK (entry_type IN ('AUTO', 'MANUAL', 'REVERSAL', 'OPENING_BALANCE', 'CLOSING')),
    status                 VARCHAR(15) NOT NULL DEFAULT 'DRAFT'
                           CHECK (status IN ('DRAFT', 'POSTED')),
    is_reversed            BOOLEAN NOT NULL DEFAULT FALSE,
    reversal_of_entry_id   UUID REFERENCES accounting.journal_entries(id),
    reversal_reason        TEXT,
    source_module          VARCHAR(30) NOT NULL
                           CHECK (source_module IN ('PURCHASING', 'INVENTORY', 'DELIVERY', 'WASTE', 'CRM', 'POS', 'MANUAL')),
    source_document_type   VARCHAR(50),
    source_document_id     UUID,
    source_document_number VARCHAR(60),
    event_type             VARCHAR(50) NOT NULL DEFAULT 'POST',
    currency_code          VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate          NUMERIC(18,6) NOT NULL DEFAULT 1 CHECK (exchange_rate > 0),
    total_debit_amount     NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_debit_amount >= 0),
    total_credit_amount    NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_credit_amount >= 0),
    description            TEXT NOT NULL,
    posted_at              TIMESTAMPTZ,
    posted_by_user_id      UUID,
    created_by_user_id     UUID NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_journal_entries_company_number UNIQUE (company_id, journal_number),
    CONSTRAINT fk_journal_entries_period_company
        FOREIGN KEY (period_id, company_id) REFERENCES accounting.accounting_periods(id, company_id),
    CONSTRAINT chk_journal_entries_posted_balanced CHECK (
        status <> 'POSTED' OR (
            total_debit_amount > 0
            AND total_debit_amount = total_credit_amount
            AND posted_at IS NOT NULL
        )
    ),
    CONSTRAINT chk_journal_entries_reversal_link CHECK (
        (entry_type = 'REVERSAL' AND reversal_of_entry_id IS NOT NULL)
        OR (entry_type <> 'REVERSAL' AND reversal_of_entry_id IS NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_journal_entries_source_event
ON accounting.journal_entries (company_id, source_module, source_document_type, source_document_id, event_type)
WHERE source_document_id IS NOT NULL AND entry_type <> 'REVERSAL';

CREATE UNIQUE INDEX IF NOT EXISTS uq_journal_entries_reversal_of
ON accounting.journal_entries (reversal_of_entry_id)
WHERE reversal_of_entry_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_journal_entries_company_posting_date
ON accounting.journal_entries (company_id, posting_date)
WHERE status = 'POSTED';

CREATE INDEX IF NOT EXISTS idx_journal_entries_source_doc
ON accounting.journal_entries (source_document_type, source_document_id)
WHERE source_document_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS accounting.journal_entry_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    journal_entry_id    UUID NOT NULL REFERENCES accounting.journal_entries(id) ON DELETE RESTRICT,
    line_number         INT NOT NULL CHECK (line_number >= 1),
    account_id          INT NOT NULL REFERENCES master.chart_of_accounts(id),
    outlet_id           INT REFERENCES master.outlets(id),
    debit_amount        NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (debit_amount >= 0),
    credit_amount       NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (credit_amount >= 0),
    vendor_id           INT REFERENCES master.vendors(id),
    device_id           INT REFERENCES master.devices(id),
    customer_account_id UUID,
    payment_method_id   INT REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    tax_rate_id         INT REFERENCES master.tax_rates(id),
    reference_item_type VARCHAR(20),
    memo                TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_journal_entry_lines_order UNIQUE (journal_entry_id, line_number),
    CONSTRAINT chk_journal_entry_lines_one_sided CHECK (
        (debit_amount > 0 AND credit_amount = 0)
        OR (credit_amount > 0 AND debit_amount = 0)
    )
);

CREATE INDEX IF NOT EXISTS idx_journal_entry_lines_entry
ON accounting.journal_entry_lines (journal_entry_id);

CREATE INDEX IF NOT EXISTS idx_journal_entry_lines_account_outlet
ON accounting.journal_entry_lines (account_id, outlet_id);

CREATE TABLE IF NOT EXISTS accounting.accounting_audit_logs (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id      INT NOT NULL REFERENCES master.companies(id),
    entity_type     VARCHAR(40) NOT NULL,
    entity_id       VARCHAR(64) NOT NULL,
    document_number VARCHAR(60),
    action          VARCHAR(30) NOT NULL,
    actor_user_id   UUID,
    old_values      JSONB,
    new_values      JSONB,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_accounting_audit_logs_entity
ON accounting.accounting_audit_logs (entity_type, entity_id);

-- -----------------------------------------------------------------------------
-- 3. PEMBAYARAN FAKTUR VENDOR
-- -----------------------------------------------------------------------------
ALTER TABLE purchasing.vendor_bills
    ADD COLUMN IF NOT EXISTS paid_amount NUMERIC(18,4) NOT NULL DEFAULT 0;

ALTER TABLE purchasing.vendor_bills
    DROP CONSTRAINT IF EXISTS chk_vendor_bills_paid_amount;
ALTER TABLE purchasing.vendor_bills
    ADD CONSTRAINT chk_vendor_bills_paid_amount CHECK (paid_amount >= 0);

CREATE TABLE IF NOT EXISTS purchasing.vendor_bill_payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_number      VARCHAR(50) NOT NULL UNIQUE,
    vendor_bill_id      UUID NOT NULL REFERENCES purchasing.vendor_bills(id),
    company_id          INT NOT NULL REFERENCES master.companies(id),
    outlet_id           INT REFERENCES master.outlets(id),
    vendor_id           INT NOT NULL REFERENCES master.vendors(id),
    payment_date        DATE NOT NULL,
    amount              NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    payment_method_id   INT NOT NULL REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    reference_number    VARCHAR(100),
    notes               TEXT,
    status              VARCHAR(20) NOT NULL DEFAULT 'POSTED'
                        CHECK (status IN ('POSTED', 'VOIDED')),
    void_reason         TEXT,
    voided_at           TIMESTAMPTZ,
    voided_by_user_id   UUID,
    created_by_user_id  UUID NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_vendor_bill_payments_bill
ON purchasing.vendor_bill_payments (vendor_bill_id, status);

-- -----------------------------------------------------------------------------
-- 4. IZIN RBAC (registry sinkron saat boot; migrasi memastikan role mapping awal)
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('accounting:journal:read', 'accounting', 'journal', 'read',
     'Lihat Jurnal Akuntansi', 'Melihat detail jurnal akuntansi pada dokumen referensi (khusus Finance & Super Admin)'),
    ('purchasing:bill_payment:create', 'purchasing', 'bill_payment', 'create',
     'Catat Pembayaran Faktur Vendor', 'Mencatat pelunasan penuh atau sebagian faktur pemasok'),
    ('purchasing:bill_payment:void', 'purchasing', 'bill_payment', 'void',
     'Batalkan Pembayaran Faktur Vendor', 'Membatalkan pembayaran faktur pemasok dan membalik jurnalnya')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN (
    'accounting:journal:read',
    'purchasing:bill_payment:create',
    'purchasing:bill_payment:void'
)
WHERE r.code IN ('SUPER_ADMIN', 'FINANCE_MGR')
ON CONFLICT DO NOTHING;

-- -----------------------------------------------------------------------------
-- 5. DATABASE VIEWS PELAPORAN (READ-ONLY, TANPA DUPLIKASI DATA)
-- -----------------------------------------------------------------------------

-- 5.1 Buku Besar (General Ledger) dengan running_balance sesuai normal_balance.
CREATE OR REPLACE VIEW accounting.v_general_ledger AS
SELECT
    je.company_id,
    c.name AS company_name,
    je.period_id,
    je.id AS journal_entry_id,
    je.journal_number,
    je.transaction_date,
    je.posting_date,
    je.entry_type,
    je.status,
    je.is_reversed,
    je.source_module,
    je.source_document_type,
    je.source_document_id,
    je.source_document_number,
    je.event_type,
    jel.id AS journal_line_id,
    jel.line_number,
    jel.account_id,
    coa.account_code,
    coa.account_name,
    coa.account_type,
    coa.normal_balance,
    coa.account_subtype,
    jel.outlet_id,
    o.name AS outlet_name,
    jel.debit_amount,
    jel.credit_amount,
    (jel.debit_amount - jel.credit_amount) AS signed_amount,
    SUM(CASE WHEN coa.normal_balance = 'DEBIT'
             THEN jel.debit_amount - jel.credit_amount
             ELSE jel.credit_amount - jel.debit_amount END)
        OVER (
            PARTITION BY je.company_id, jel.account_id, jel.outlet_id
            ORDER BY je.posting_date, je.created_at, je.journal_number, jel.line_number
            ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
        ) AS running_balance,
    jel.memo
FROM accounting.journal_entry_lines jel
JOIN accounting.journal_entries je ON je.id = jel.journal_entry_id
JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
JOIN master.companies c ON c.id = je.company_id
LEFT JOIN master.outlets o ON o.id = jel.outlet_id
WHERE je.status = 'POSTED';

-- 5.2 Neraca Saldo (Trial Balance) per PT, periode, dan akun.
CREATE OR REPLACE VIEW accounting.v_trial_balance AS
SELECT
    je.company_id,
    c.name AS company_name,
    je.period_id,
    jel.account_id,
    coa.account_code,
    coa.account_name,
    coa.account_type,
    coa.normal_balance,
    SUM(jel.debit_amount) AS total_debit,
    SUM(jel.credit_amount) AS total_credit,
    CASE WHEN coa.normal_balance = 'DEBIT'
         THEN SUM(jel.debit_amount) - SUM(jel.credit_amount)
         ELSE SUM(jel.credit_amount) - SUM(jel.debit_amount) END AS ending_balance
FROM accounting.journal_entry_lines jel
JOIN accounting.journal_entries je ON je.id = jel.journal_entry_id
JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
JOIN master.companies c ON c.id = je.company_id
WHERE je.status = 'POSTED'
GROUP BY je.company_id, c.name, je.period_id, jel.account_id,
         coa.account_code, coa.account_name, coa.account_type, coa.normal_balance;

-- 5.3 Laporan Laba Rugi (Income Statement) per PT, periode, dan cabang.
CREATE OR REPLACE VIEW accounting.v_income_statement AS
SELECT
    je.company_id,
    c.name AS company_name,
    je.period_id,
    ap.start_date AS period_start_date,
    ap.end_date AS period_end_date,
    jel.outlet_id,
    o.name AS outlet_name,
    jel.account_id,
    coa.account_code,
    coa.account_name,
    coa.account_type,
    coa.account_subtype,
    CASE WHEN coa.account_type = 'REVENUE'
         THEN SUM(jel.credit_amount) - SUM(jel.debit_amount)
         ELSE SUM(jel.debit_amount) - SUM(jel.credit_amount) END AS net_amount
FROM accounting.journal_entry_lines jel
JOIN accounting.journal_entries je ON je.id = jel.journal_entry_id
JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
JOIN master.companies c ON c.id = je.company_id
JOIN accounting.accounting_periods ap ON ap.id = je.period_id
LEFT JOIN master.outlets o ON o.id = jel.outlet_id
WHERE je.status = 'POSTED'
  AND coa.account_type IN ('REVENUE', 'EXPENSE')
GROUP BY je.company_id, c.name, je.period_id, ap.start_date, ap.end_date,
         jel.outlet_id, o.name, jel.account_id, coa.account_code,
         coa.account_name, coa.account_type, coa.account_subtype;

-- 5.4 Neraca (Balance Sheet) per PT, periode, dan akun.
CREATE OR REPLACE VIEW accounting.v_balance_sheet AS
SELECT
    je.company_id,
    c.name AS company_name,
    je.period_id,
    jel.account_id,
    coa.account_code,
    coa.account_name,
    coa.account_type,
    coa.account_subtype,
    coa.normal_balance,
    CASE WHEN coa.normal_balance = 'DEBIT'
         THEN SUM(jel.debit_amount) - SUM(jel.credit_amount)
         ELSE SUM(jel.credit_amount) - SUM(jel.debit_amount) END AS balance_amount
FROM accounting.journal_entry_lines jel
JOIN accounting.journal_entries je ON je.id = jel.journal_entry_id
JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
JOIN master.companies c ON c.id = je.company_id
WHERE je.status = 'POSTED'
  AND coa.account_type IN ('ASSET', 'LIABILITY', 'EQUITY')
GROUP BY je.company_id, c.name, je.period_id, jel.account_id,
         coa.account_code, coa.account_name, coa.account_type,
         coa.account_subtype, coa.normal_balance;

COMMIT;
