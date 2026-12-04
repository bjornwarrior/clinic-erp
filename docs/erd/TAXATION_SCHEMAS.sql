-- =============================================================================
-- SKEMA TAXATION — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Perpajakan Indonesia: NPWP/PKP entitas, tarif pajak, faktur pajak (PPN),
-- PPh 21/23/4(2)/25, credit note pajak, dan SPT/efaktur reporting.
-- Disesuaikan dengan arsitektur 30 skema:
--   • master.tax_rates (tarif pajak dasar) — dipakai sebagai acuan
--   • master.companies/vendors/customers — wajib pajak & lawan transaksi
--   • sales.transactions / purchasing.vendor_bills — sumber pajak
--   • payroll.employee_tax_profiles — PPh21 karyawan
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS taxation;

-- -----------------------------------------------------------------------------
-- 1. TAX SUBJECTS (Wajib Pajak — Perusahaan & Vendor PKP)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_subjects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_type VARCHAR(20) NOT NULL
        CHECK (subject_type IN ('COMPANY','VENDOR','CUSTOMER')),
    company_id UUID REFERENCES master.companies(id),
    vendor_id UUID REFERENCES master.vendors(id),
    customer_id UUID REFERENCES master.customers(id),
    npwp VARCHAR(20) NOT NULL UNIQUE,                  -- nomor NPWP
    tax_id_number VARCHAR(20),                         -- NIK/nomor lain
    is_pkp BOOLEAN NOT NULL DEFAULT false,             -- Pengusaha Kena Pajak
    pkp_number VARCHAR(50),                            -- nomor pengukuhan PKP
    -- Alamat pajak (harus sesuai data KPP)
    tax_address TEXT,
    tax_region VARCHAR(100),
    kpp_name VARCHAR(150),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE','SUSPENDED','CLOSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_subject_type CHECK (
        (subject_type = 'COMPANY' AND company_id IS NOT NULL AND vendor_id IS NULL AND customer_id IS NULL)
        OR (subject_type = 'VENDOR' AND vendor_id IS NOT NULL AND company_id IS NULL AND customer_id IS NULL)
        OR (subject_type = 'CUSTOMER' AND customer_id IS NOT NULL AND company_id IS NULL AND vendor_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 2. TAX RATES (Tarif Pajak Operasional — Extension master.tax_rates)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,                  -- PPN_11, PPH21_TER_A, PPH23_2
    name VARCHAR(100) NOT NULL,
    tax_type VARCHAR(20) NOT NULL
        CHECK (tax_type IN ('PPN','PPh21','PPh23','PPh4Ayat2','PPh25','PPh22','BEA_METERAI','OTHER')),
    rate NUMERIC(5,2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    -- Obyek (bisa per kategori produk/jasa)
    applies_to VARCHAR(20) NOT NULL DEFAULT 'ALL'
        CHECK (applies_to IN ('ALL','PRODUCT','SERVICE','SALARY','DIVIDEND','RENT','INTEREST','ROYALTY')),
    effective_date DATE NOT NULL,
    expiry_date DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. TAX INVOICES (Faktur Pajak — PPN Keluaran/Masukan)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_number VARCHAR(50) NOT NULL UNIQUE,        -- 010.000-22.12345678
    invoice_series VARCHAR(10) NOT NULL,               -- 010.000-22
    invoice_date DATE NOT NULL,
    tax_type VARCHAR(20) NOT NULL DEFAULT 'PPN'
        CHECK (tax_type IN ('PPN','PPh23','OTHER')),
    direction VARCHAR(10) NOT NULL
        CHECK (direction IN ('OUTGOING','INCOMING')),

    -- Subjek
    issuer_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),   -- penjual (PKP)
    receiver_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id), -- pembeli

    -- Nilai
    dp_value NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (dp_value >= 0),        -- DPP
    vat_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (vat_amount >= 0),    -- PPN
    total_amount NUMERIC(18,4) NOT NULL CHECK (total_amount >= 0),

    -- Sumber transaksi
    source_type VARCHAR(30)
        CHECK (source_type IN ('SALES_TRANSACTION','VENDOR_BILL','MANUAL')),
    source_id UUID,
    reference_number VARCHAR(50),                      -- no. invoice komersial

    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','ISSUED','REPORTED','CANCELLED','REPLACED')),
    reported_in_spt VARCHAR(30),                       -- Masa & tahun pajak (08/2026)
    e_faktur_status VARCHAR(20) DEFAULT 'NOT_SUBMITTED'
        CHECK (e_faktur_status IN ('NOT_SUBMITTED','UPLOADED','APPROVED','REJECTED')),

    cancelled_at TIMESTAMPTZ,
    cancellation_reason TEXT,
    created_by_user_id UUID REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. TAX INVOICE ITEMS (Detail Baris Faktur Pajak)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_invoice_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tax_invoice_id UUID NOT NULL REFERENCES taxation.tax_invoices(id) ON DELETE CASCADE,
    line_no INT NOT NULL CHECK (line_no > 0),
    description TEXT NOT NULL,
    quantity NUMERIC(12,4) NOT NULL DEFAULT 1 CHECK (quantity > 0),
    unit_price NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
    dp_value NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (dp_value >= 0),
    vat_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (vat_amount >= 0),
    tax_rate_id UUID REFERENCES taxation.tax_rates(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tax_invoice_id, line_no)
);

-- -----------------------------------------------------------------------------
-- 5. WITHHOLDING TAX TRANSACTIONS (PPh 21/23/4(2)/25 — Potongan)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.withholding_tax_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_number VARCHAR(50) NOT NULL UNIQUE,    -- BPN-2026-08-001
    tax_rate_id UUID NOT NULL REFERENCES taxation.tax_rates(id),
    withholding_type VARCHAR(20) NOT NULL
        CHECK (withholding_type IN ('PPh21','PPh23','PPh4Ayat2','PPh22','PPh25')),
    -- Lawan transaksi (siapa yang dipotong / memotong)
    payer_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),
    payee_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),

    gross_amount NUMERIC(18,4) NOT NULL CHECK (gross_amount > 0),
    rate NUMERIC(5,2) NOT NULL,
    tax_amount NUMERIC(18,4) NOT NULL CHECK (tax_amount >= 0),
    net_amount NUMERIC(18,4) NOT NULL CHECK (net_amount >= 0),

    -- Sumber
    source_type VARCHAR(30)
        CHECK (source_type IN ('PAYROLL_RUN','VENDOR_BILL','SALES_TRANSACTION','DIVIDEND','RENT','INTEREST','ROYALTY','MANUAL')),
    source_id UUID,

    period VARCHAR(30),                                -- masa pajak (08/2026)
    status VARCHAR(20) NOT NULL DEFAULT 'RECORDED'
        CHECK (status IN ('RECORDED','REPORTED','PAID','VOID')),
    voucher_number VARCHAR(50),                        -- bukti potong
    created_by_user_id UUID REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_withholding_net CHECK (net_amount = gross_amount - tax_amount)
);

-- -----------------------------------------------------------------------------
-- 6. TAX RETURN SUBMISSIONS (SPT — Pelaporan)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_return_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES master.companies(id),
    spt_type VARCHAR(20) NOT NULL
        CHECK (spt_type IN ('PPN_1111','PPh21_1721','PPh23','PPh4Ayat2','PPh25','PPh29','CORPORATE_1771')),
    tax_period VARCHAR(30) NOT NULL,                   -- 08/2026 atau FY2026
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','FILLED','SUBMITTED','RECEIVED','FINAL','VOID')),
    total_payable NUMERIC(18,4) NOT NULL DEFAULT 0,
    total_credit NUMERIC(18,4) NOT NULL DEFAULT 0,
    amount_due NUMERIC(18,4) NOT NULL DEFAULT 0,
    submission_date DATE,
    e_filing_reference VARCHAR(100),
    submitted_by_user_id UUID REFERENCES master.users(id),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, spt_type, tax_period)
);

-- -----------------------------------------------------------------------------
-- 7. TAX PAYMENTS (Pembayaran Setoran Pajak)
-- -----------------------------------------------------------------------------
CREATE TABLE taxation.tax_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES master.companies(id),
    tax_return_submission_id UUID REFERENCES taxation.tax_return_submissions(id),
    payment_number VARCHAR(50) NOT NULL UNIQUE,
    payment_type VARCHAR(20) NOT NULL DEFAULT 'TAX_DUE'
        CHECK (payment_type IN ('TAX_DUE','INSTALLMENT','ADVANCE','PENALTY')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    payment_date DATE NOT NULL,
    payment_method_id UUID REFERENCES master.payment_methods(id),
    bpn_number VARCHAR(50),                            -- Bukti Penerimaan Negara
    status VARCHAR(20) NOT NULL DEFAULT 'RECORDED'
        CHECK (status IN ('RECORDED','PAID','VOID')),
    note TEXT,
    created_by_user_id UUID REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- INDEXING
-- =============================================================================
CREATE INDEX idx_tax_subjects_npwp ON taxation.tax_subjects(npwp);
CREATE INDEX idx_tax_subjects_type ON taxation.tax_subjects(subject_type);
CREATE INDEX idx_tax_rates_type ON taxation.tax_rates(tax_type, is_active);
CREATE INDEX idx_tax_invoices_date ON taxation.tax_invoices(invoice_date);
CREATE INDEX idx_tax_invoices_direction ON taxation.tax_invoices(direction, status);
CREATE INDEX idx_tax_invoices_issuer ON taxation.tax_invoices(issuer_subject_id);
CREATE INDEX idx_tax_invoice_items_invoice ON taxation.tax_invoice_items(tax_invoice_id);
CREATE INDEX idx_withholding_period ON taxation.withholding_tax_transactions(period);
CREATE INDEX idx_withholding_type ON taxation.withholding_tax_transactions(withholding_type, status);
CREATE INDEX idx_tax_returns_company ON taxation.tax_return_submissions(company_id, tax_period);
CREATE INDEX idx_tax_payments_company ON taxation.tax_payments(company_id, payment_date);

-- =============================================================================
-- END OF SCRIPT — GLORY TAXATION SCHEMA
-- =============================================================================