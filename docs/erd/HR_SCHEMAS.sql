-- =============================================================================
-- SKEMA HR — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Data inti karyawan, struktur jabatan & kontrak, kepatuhan medis, kompensasi
-- dasar, hingga offboarding. Terikat ke master.users, master.companies,
-- master.outlets, master.regions.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS hr;

-- -----------------------------------------------------------------------------
-- 1. DATA INTI & PROFIL KARYAWAN (CORE EMPLOYEE ENTITIES)
-- -----------------------------------------------------------------------------

-- 1.1 Master identitas utama karyawan
CREATE TABLE hr.employees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_number VARCHAR(30) NOT NULL UNIQUE,
    user_id UUID REFERENCES master.users(id),
    company_id UUID NOT NULL REFERENCES master.companies(id),
    home_outlet_id UUID REFERENCES master.outlets(id),
    full_name VARCHAR(200) NOT NULL,
    legal_name VARCHAR(200),
    nickname VARCHAR(100),
    birth_date DATE,
    gender VARCHAR(10) CHECK (gender IN ('MALE','FEMALE','OTHER')),
    marital_status VARCHAR(20) DEFAULT 'SINGLE'
        CHECK (marital_status IN ('SINGLE','MARRIED','DIVORCED','WIDOWED')),
    photo_url TEXT,
    employment_status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE'
        CHECK (employment_status IN ('ACTIVE','PROBATION','RESIGNED','TERMINATED','RETIRED','ON_LEAVE')),
    joined_at DATE,
    resigned_at DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.2 Detail PII sensitif (KTP, NPWP, BPJS, rekening bank payroll)
CREATE TABLE hr.employee_personal_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    nik VARCHAR(20),                                    -- Nomor Induk Kependudukan
    npwp VARCHAR(20),
    bpjs_kesehatan_no VARCHAR(30),
    bpjs_ketenagakerjaan_no VARCHAR(30),
    bank_id UUID REFERENCES master.banks(id),
    bank_account_number VARCHAR(30),
    bank_account_name VARCHAR(200),
    emergency_contact_name VARCHAR(200),
    emergency_contact_phone VARCHAR(30),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.3 Alamat domisili & KTP karyawan
CREATE TABLE hr.employee_addresses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    address_type VARCHAR(20) NOT NULL DEFAULT 'DOMICILE'
        CHECK (address_type IN ('DOMICILE','KTP','OTHER')),
    region_id UUID REFERENCES master.regions(id),
    address TEXT NOT NULL,
    postal_code VARCHAR(10),
    is_primary BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.4 Data keluarga/tanggungan untuk kalkulasi PTKP PPh 21
CREATE TABLE hr.employee_families (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    relation VARCHAR(20) NOT NULL
        CHECK (relation IN ('SPOUSE','CHILD','PARENT','SIBLING','OTHER')),
    full_name VARCHAR(200) NOT NULL,
    birth_date DATE,
    nik VARCHAR(20),
    is_tax_dependent BOOLEAN NOT NULL DEFAULT true,     -- masuk hitungan PTKP
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. STRUKTUR JABATAN, KARIR & KONTRAK KERJA
-- -----------------------------------------------------------------------------

-- 2.1 Katalog posisi/jabatan (Aesthetic Doctor, Nurse, Cashier, Manager)
CREATE TABLE hr.job_positions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    department_id UUID REFERENCES master.departments(id),
    job_category VARCHAR(30) NOT NULL DEFAULT 'OPERATIONAL'
        CHECK (job_category IN ('MEDICAL','NON_MEDICAL','MANAGEMENT','SUPPORT','SALES')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.2 Jenjang/grade kepangkatan (Junior, Senior, Lead, Managerial)
CREATE TABLE hr.job_levels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    level_order SMALLINT NOT NULL UNIQUE CHECK (level_order > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.3 Jenis ikatan kerja (Permanent/PKWTT, Contract/PKWT, Dokter Mitra)
CREATE TABLE hr.employment_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    is_contract_based BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.4 Histori penempatan, transfer cabang & jabatan ganda
CREATE TABLE hr.employee_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    position_id UUID NOT NULL REFERENCES hr.job_positions(id),
    job_level_id UUID REFERENCES hr.job_levels(id),
    is_primary BOOLEAN NOT NULL DEFAULT true,
    effective_from DATE NOT NULL,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_assignment_period CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

-- 2.5 Rekam kontrak kerja legal & masa berlakunya
CREATE TABLE hr.employee_contracts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    employment_type_id UUID NOT NULL REFERENCES hr.employment_types(id),
    contract_number VARCHAR(50) UNIQUE,
    start_date DATE NOT NULL,
    end_date DATE,
    renewal_count INT NOT NULL DEFAULT 0 CHECK (renewal_count >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE','EXPIRED','TERMINATED','RENEWED','DRAFT')),
    document_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_contract_period CHECK (end_date IS NULL OR end_date >= start_date)
);

-- -----------------------------------------------------------------------------
-- 3. KEPATUHAN MEDIS, LISENSI & SPESIALISASI
-- -----------------------------------------------------------------------------

-- 3.1 Data khusus tenaga medis (No. STR/SIP, masa berlaku, spesialisasi)
CREATE TABLE hr.medical_practitioner_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    str_number VARCHAR(50),
    str_expiry_date DATE,
    sip_number VARCHAR(50),
    sip_expiry_date DATE,
    specialty_id UUID REFERENCES master.practitioner_specialties(id),
    is_doctor BOOLEAN NOT NULL DEFAULT false,
    is_therapist BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_sip_expiry CHECK (sip_expiry_date IS NULL OR str_expiry_date IS NULL OR sip_expiry_date >= str_expiry_date)
);

-- 3.2 Konfigurasi kuota & alokasi jam praktik dokter/terapis
CREATE TABLE hr.practitioner_schedules_config (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    max_daily_slots INT NOT NULL DEFAULT 10 CHECK (max_daily_slots > 0),
    max_weekly_hours NUMERIC(6,2) CHECK (max_weekly_hours > 0),
    day_of_week SMALLINT CHECK (day_of_week BETWEEN 0 AND 6),
    start_time TIME,
    end_time TIME,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_prac_schedule_time CHECK (end_time IS NULL OR start_time IS NULL OR end_time > start_time)
);

-- 3.3 Rekam sertifikat keahlian spesifik (Laser Operator, Botox Injection)
CREATE TABLE hr.employee_certifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    certificate_name VARCHAR(200) NOT NULL,
    issuer VARCHAR(200),
    certificate_number VARCHAR(100),
    issued_at DATE,
    expiry_date DATE,
    document_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_cert_expiry CHECK (expiry_date IS NULL OR issued_at IS NULL OR expiry_date >= issued_at)
);

-- 3.4 Riwayat pendidikan formal karyawan
CREATE TABLE hr.employee_educations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    institution_name VARCHAR(200) NOT NULL,
    degree VARCHAR(100),
    major VARCHAR(150),
    start_year SMALLINT,
    end_year SMALLINT,
    is_graduated BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_education_year CHECK (end_year IS NULL OR start_year IS NULL OR end_year >= start_year)
);

-- -----------------------------------------------------------------------------
-- 4. TATA KELOLA KOMPENSASI DASAR, BENEFIT & TUNJANGAN
-- -----------------------------------------------------------------------------

-- 4.1 Matriks rentang gaji pokok berdasarkan posisi & level
CREATE TABLE hr.salary_grades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    position_id UUID REFERENCES hr.job_positions(id),
    job_level_id UUID REFERENCES hr.job_levels(id),
    min_salary NUMERIC(18,4) NOT NULL CHECK (min_salary >= 0),
    max_salary NUMERIC(18,4) NOT NULL CHECK (max_salary >= min_salary),
    currency_id UUID REFERENCES master.currencies(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.2 Mapping gaji pokok individual karyawan aktif saat ini
CREATE TABLE hr.employee_salaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    salary_grade_id UUID REFERENCES hr.salary_grades(id),
    basic_salary NUMERIC(18,4) NOT NULL CHECK (basic_salary >= 0),
    currency_id UUID REFERENCES master.currencies(id),
    effective_from DATE NOT NULL,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_salary_period CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

-- 4.3 Master jenis tunjangan tetap/tidak tetap
CREATE TABLE hr.allowance_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    allowance_category VARCHAR(20) NOT NULL DEFAULT 'FIXED'
        CHECK (allowance_category IN ('FIXED','VARIABLE','REIMBURSEMENT')),
    is_taxable BOOLEAN NOT NULL DEFAULT true,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.4 Mapping tunjangan aktif per karyawan
CREATE TABLE hr.employee_allowances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    allowance_type_id UUID NOT NULL REFERENCES hr.allowance_types(id),
    amount NUMERIC(18,4) NOT NULL CHECK (amount >= 0),
    currency_id UUID REFERENCES master.currencies(id),
    effective_from DATE NOT NULL,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_allowance_period CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

-- 4.5 Aturan dasar kelayakan karyawan menerima komisi/insentif
CREATE TABLE hr.commission_eligibility_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    role_type VARCHAR(30) NOT NULL
        CHECK (role_type IN ('BC','OM','DOCTOR','THERAPIST','NURSE','HOS','HOD','NEW_STAR_CUSTOMER')),
    position_id UUID REFERENCES hr.job_positions(id),
    min_tenure_months INT NOT NULL DEFAULT 0 CHECK (min_tenure_months >= 0),
    min_target_amount NUMERIC(18,4) DEFAULT 0 CHECK (min_target_amount >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. PERFORMA, SANKSI & TERMINATION (OFFBOARDING & GOVERNANCE)
-- -----------------------------------------------------------------------------

-- 5.1 Catatan evaluasi kinerja tahunan/berkala (KPI)
CREATE TABLE hr.performance_appraisals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    reviewer_employee_id UUID REFERENCES hr.employees(id),
    appraisal_period VARCHAR(20) NOT NULL,              -- '2026-H1', '2026-H2'
    score NUMERIC(5,2) CHECK (score BETWEEN 0 AND 100),
    rating VARCHAR(20)
        CHECK (rating IN ('A','B','C','D','E','OUTSTANDING','GOOD','FAIR','POOR')),
    notes TEXT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.2 Catatan Surat Peringatan (SP1, SP2, SP3) & sanksi kedisiplinan
CREATE TABLE hr.disciplinary_actions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    action_type VARCHAR(20) NOT NULL
        CHECK (action_type IN ('SP1','SP2','SP3','SUSPENSION','FINE','WARNING','OTHER')),
    reason TEXT NOT NULL,
    action_date DATE NOT NULL,
    issued_by_employee_id UUID REFERENCES hr.employees(id),
    document_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.3 Master alasan pemberhentian/resign
CREATE TABLE hr.termination_reasons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    reason_category VARCHAR(30) NOT NULL
        CHECK (reason_category IN ('RESIGNATION','TERMINATION','RETIREMENT','MUTUAL','OTHER')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.4 Catatan offboarding / pemutusan hubungan kerja (PHK/Resign/Pension)
CREATE TABLE hr.employee_terminations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    termination_reason_id UUID NOT NULL REFERENCES hr.termination_reasons(id),
    termination_date DATE NOT NULL,
    last_working_date DATE NOT NULL,
    severance_amount NUMERIC(18,4) DEFAULT 0 CHECK (severance_amount >= 0),
    handover_notes TEXT,
    exit_clearance_status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (exit_clearance_status IN ('PENDING','IN_PROGRESS','CLEARED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_termination_dates CHECK (last_working_date >= termination_date)
);

-- -----------------------------------------------------------------------------
-- INDEX
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_employees_user ON hr.employees(user_id);
CREATE INDEX IF NOT EXISTS idx_employees_company ON hr.employees(company_id);
CREATE INDEX IF NOT EXISTS idx_employees_outlet ON hr.employees(home_outlet_id);
CREATE INDEX IF NOT EXISTS idx_emp_addresses_employee ON hr.employee_addresses(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_families_employee ON hr.employee_families(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_assignments_employee ON hr.employee_assignments(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_assignments_outlet ON hr.employee_assignments(outlet_id);
CREATE INDEX IF NOT EXISTS idx_emp_contracts_employee ON hr.employee_contracts(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_salaries_employee ON hr.employee_salaries(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_allowances_employee ON hr.employee_allowances(employee_id);
CREATE INDEX IF NOT EXISTS idx_emp_terminations_employee ON hr.employee_terminations(employee_id);

-- =============================================================================
-- END OF SKEMA HR — 22 TABEL
-- =============================================================================
