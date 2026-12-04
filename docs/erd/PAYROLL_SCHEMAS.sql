-- =============================================================================
-- SKEMA PAYROLL — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Penggajian lengkap: periode, run, komponen gaji (pokok/tunjangan/lembur/
-- komisi/potongan), BPJS, PPh 21, kasbon, slip gaji, dan pembayaran bank.
-- Disesuaikan dengan arsitektur 30 skema:
--   • hr.employee_salaries / hr.allowance_types / hr.employee_allowances
--   • attendance.overtime_logs & monthly_attendance_summaries (lembur/absen)
--   • commission.commission_runs & results (komisi masuk payroll)
--   • accounting.journal_entries (posting jurnal gaji)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS payroll;

-- -----------------------------------------------------------------------------
-- 1. PAYROLL PERIODS (Periode Penggajian)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_code VARCHAR(30) NOT NULL UNIQUE,           -- 2026-08
    company_id UUID NOT NULL REFERENCES master.companies(id),
    period_type VARCHAR(20) NOT NULL DEFAULT 'MONTHLY'
        CHECK (period_type IN ('MONTHLY','SEMI_MONTHLY','WEEKLY','DAILY')),
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    pay_date DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN'
        CHECK (status IN ('OPEN','LOCKED','PROCESSED','PAID','CLOSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_period_dates CHECK (period_end >= period_start)
);

-- -----------------------------------------------------------------------------
-- 2. PAYROLL RUNS (Batch Proses Gaji)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_number VARCHAR(50) NOT NULL UNIQUE,            -- PAY-2026-08-001
    period_id UUID NOT NULL REFERENCES payroll.payroll_periods(id),
    outlet_id UUID REFERENCES master.outlets(id),      -- NULL = semua outlet
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','CALCULATING','CALCULATED','REVIEWED','APPROVED','PAID','REJECTED','CANCELLED')),
    total_gross NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_gross >= 0),
    total_deduction NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_deduction >= 0),
    total_net NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_net >= 0),
    note TEXT,
    created_by_user_id UUID REFERENCES master.users(id),
    reviewed_by_user_id UUID REFERENCES master.users(id),
    reviewed_at TIMESTAMPTZ,
    approved_by_user_id UUID REFERENCES master.users(id),
    approved_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    journal_entry_id UUID REFERENCES accounting.journal_entries(id), -- jurnal beban gaji
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. PAYROLL COMPONENTS (Master Komponen Gaji)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,                  -- BASIC_SALARY, OVERTIME, COMMISSION...
    name VARCHAR(100) NOT NULL,
    component_type VARCHAR(20) NOT NULL
        CHECK (component_type IN ('EARNING','DEDUCTION')),
    category VARCHAR(30) NOT NULL
        CHECK (category IN ('BASIC','ALLOWANCE','OVERTIME','COMMISSION','BONUS','THR',
                            'BPJS_EMPLOYEE','BPJS_COMPANY','PPh21','ADVANCE','MEAL','TRANSPORT','OTHER')),
    is_taxable BOOLEAN NOT NULL DEFAULT true,          -- masuk objek PPh21
    is_bpjs_subject BOOLEAN NOT NULL DEFAULT true,     -- dasar perhitungan BPJS
    default_amount NUMERIC(18,4),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. PAYROLL ITEMS (Ringkasan Gaji per Karyawan per Run)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES payroll.payroll_runs(id) ON DELETE CASCADE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    company_id UUID NOT NULL REFERENCES master.companies(id),
    outlet_id UUID REFERENCES master.outlets(id),

    -- Basis kehadiran (dari attendance)
    monthly_attendance_summary_id UUID REFERENCES attendance.monthly_attendance_summaries(id),
    total_work_days INT DEFAULT 0,
    total_leave_days INT DEFAULT 0,
    total_absence_days INT DEFAULT 0,
    total_overtime_hours NUMERIC(8,2) DEFAULT 0,

    -- Nilai akhir
    basic_salary NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (basic_salary >= 0),
    gross_earnings NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (gross_earnings >= 0),
    total_deductions NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_deductions >= 0),
    net_salary NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (net_salary >= 0),

    -- Referensi komisi (dari skema commission)
    commission_run_id UUID REFERENCES commission.commission_runs(id),
    commission_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (commission_amount >= 0),

    -- Status per karyawan
    status VARCHAR(20) NOT NULL DEFAULT 'CALCULATED'
        CHECK (status IN ('CALCULATED','REVIEWED','APPROVED','PAID','SUSPENDED','REJECTED')),
    bank_account_number VARCHAR(50),
    bank_name VARCHAR(100),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (run_id, employee_id)
);

-- -----------------------------------------------------------------------------
-- 5. PAYROLL COMPONENT LINES (Rincian Komponen per Karyawan)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_component_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payroll_item_id UUID NOT NULL REFERENCES payroll.payroll_items(id) ON DELETE CASCADE,
    component_id UUID NOT NULL REFERENCES payroll.payroll_components(id),
    amount NUMERIC(18,4) NOT NULL CHECK (amount >= 0),
    -- Sumber nilai (lembur dari attendance, komisi dari commission, dsb)
    source_type VARCHAR(30),
    source_id UUID,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (payroll_item_id, component_id, source_type, source_id)
);

-- -----------------------------------------------------------------------------
-- 6. EMPLOYEE TAX PROFILES (Profil PPh 21 Karyawan)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.employee_tax_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id),
    npwp VARCHAR(20),                                  -- nomor NPWP
    ptkp_status VARCHAR(20) NOT NULL DEFAULT 'TK/0'
        CHECK (ptkp_status IN ('TK/0','TK/1','TK/2','TK/3','K/0','K/1','K/2','K/3','KI/0','KI/1','KI/2','KI/3')),
    tax_method VARCHAR(20) NOT NULL DEFAULT 'GROSS'
        CHECK (tax_method IN ('GROSS','GROSS_UP','NET')),
    -- Tarif efektif PPh21 (TER) untuk metode baru
    effective_rate NUMERIC(5,2) DEFAULT 0,             -- mis. 5.00 / 15.00
    tax_exemption_amount NUMERIC(18,4) DEFAULT 0,      -- PTKP tahunan / 12
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 7. EMPLOYEE BPJS PROFILES (Profil BPJS Karyawan)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.employee_bpjs_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id),
    bpjs_kesehatan_number VARCHAR(30),
    bpjs_ketenagakerjaan_number VARCHAR(30),
    -- Iuran (persen dari gaji) — bisa dikonfigurasi per karyawan
    jht_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 2.00,   -- JHT 2%
    jht_company_rate NUMERIC(5,2) NOT NULL DEFAULT 3.70,
    jp_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 1.00,    -- Jaminan Pensiun 1%
    jp_company_rate NUMERIC(5,2) NOT NULL DEFAULT 2.00,
    kes_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 1.00,   -- Kesehatan 1% (4% total)
    kes_company_rate NUMERIC(5,2) NOT NULL DEFAULT 4.00,
    jkk_rate NUMERIC(5,2) NOT NULL DEFAULT 0.24,            -- JKK 0.24% (company)
    jkm_rate NUMERIC(5,2) NOT NULL DEFAULT 0.30,            -- JKM 0.3% (company)
    bpjs_ceiling NUMERIC(18,4),                             -- batas atas gaji BPJS (mis. 12.000.000)
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 8. PAYROLL ADVANCES (Kasbon / Pinjaman Karyawan)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_advances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    advance_number VARCHAR(50) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id UUID REFERENCES master.outlets(id),
    advance_type VARCHAR(20) NOT NULL DEFAULT 'CASH'
        CHECK (advance_type IN ('CASH','MEDICAL','HOLIDAY','OTHER')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    installment_count INT NOT NULL DEFAULT 1 CHECK (installment_count > 0),
    installment_amount NUMERIC(18,4) NOT NULL CHECK (installment_amount > 0),
    status VARCHAR(20) NOT NULL DEFAULT 'APPROVED'
        CHECK (status IN ('REQUESTED','APPROVED','RELEASED','PAID_OFF','REJECTED','CANCELLED')),
    requested_by_user_id UUID REFERENCES master.users(id),
    approved_by_user_id UUID REFERENCES master.users(id),
    approved_at TIMESTAMPTZ,
    release_at TIMESTAMPTZ,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_advance_installment CHECK (installment_amount * installment_count = amount)
);

-- -----------------------------------------------------------------------------
-- 9. PAYROLL ADVANCE INSTALLMENTS (Cicilan Kasbon per Run)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_advance_installments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    advance_id UUID NOT NULL REFERENCES payroll.payroll_advances(id) ON DELETE CASCADE,
    payroll_item_id UUID NOT NULL REFERENCES payroll.payroll_items(id),
    installment_no INT NOT NULL CHECK (installment_no > 0),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    is_paid BOOLEAN NOT NULL DEFAULT false,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (advance_id, installment_no)
);

-- -----------------------------------------------------------------------------
-- 10. PAYSLIPS (Slip Gaji Final)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payslips (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payslip_number VARCHAR(50) NOT NULL UNIQUE,        -- SLIP-2026-08-0001
    payroll_item_id UUID NOT NULL UNIQUE REFERENCES payroll.payroll_items(id),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    period_id UUID NOT NULL REFERENCES payroll.payroll_periods(id),
    gross_salary NUMERIC(18,4) NOT NULL,
    total_deductions NUMERIC(18,4) NOT NULL,
    net_salary NUMERIC(18,4) NOT NULL,
    pdf_url TEXT,                                      -- file slip
    is_acknowledged BOOLEAN NOT NULL DEFAULT false,    -- karyawan sudah terima/konfirmasi
    acknowledged_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 11. PAYROLL DISBURSEMENTS (Pembayaran Gaji via Bank)
-- -----------------------------------------------------------------------------
CREATE TABLE payroll.payroll_disbursements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    disbursement_number VARCHAR(50) NOT NULL UNIQUE,
    run_id UUID NOT NULL REFERENCES payroll.payroll_runs(id),
    company_id UUID NOT NULL REFERENCES master.companies(id),
    bank_account_id UUID REFERENCES master.banks(id),
    total_amount NUMERIC(18,4) NOT NULL CHECK (total_amount >= 0),
    payment_method_id UUID REFERENCES master.payment_methods(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','PROCESSING','SUBMITTED','SUCCESS','FAILED','CANCELLED')),
    bank_response JSONB,
    disbursed_at TIMESTAMPTZ,
    created_by_user_id UUID REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- INDEXING
-- =============================================================================
CREATE INDEX idx_payroll_periods_company ON payroll.payroll_periods(company_id, status);
CREATE INDEX idx_payroll_runs_period ON payroll.payroll_runs(period_id);
CREATE INDEX idx_payroll_runs_status ON payroll.payroll_runs(status);
CREATE INDEX idx_payroll_items_run ON payroll.payroll_items(run_id);
CREATE INDEX idx_payroll_items_employee ON payroll.payroll_items(employee_id);
CREATE INDEX idx_payroll_component_lines_item ON payroll.payroll_component_lines(payroll_item_id);
CREATE INDEX idx_tax_profiles_active ON payroll.employee_tax_profiles(is_active);
CREATE INDEX idx_bpjs_profiles_active ON payroll.employee_bpjs_profiles(is_active);
CREATE INDEX idx_payroll_advances_employee ON payroll.payroll_advances(employee_id, status);
CREATE INDEX idx_advance_installments_advance ON payroll.payroll_advance_installments(advance_id);
CREATE INDEX idx_payslips_employee ON payroll.payslips(employee_id);
CREATE INDEX idx_payslips_period ON payroll.payslips(period_id);
CREATE INDEX idx_disbursements_run ON payroll.payroll_disbursements(run_id);
CREATE INDEX idx_disbursements_status ON payroll.payroll_disbursements(status);

-- =============================================================================
-- END OF SCRIPT — GLORY PAYROLL SCHEMA
-- =============================================================================