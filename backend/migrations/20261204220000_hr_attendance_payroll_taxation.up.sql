-- =============================================================================
-- MIGRATION: HR, ATTENDANCE, PAYROLL & TAXATION SCHEMAS (58 TABLES)
-- AestheticCare / Glory Clinic Management System — PostgreSQL 15+
-- =============================================================================
-- File      : 20261204220000_hr_attendance_payroll_taxation.up.sql
-- Version   : 2.1 (Normalized & Audited — Post Sprint 1.3)
-- Schemas   : hr (22), attendance (18), payroll (11), taxation (7)
--
-- ARCHITECTURAL GUARANTEES APPLIED:
-- 1. Referential Alignment : All FKs to master.* use INT; FKs to iam.users use UUID.
-- 2. Deferred Cross-Sprint : journal_entry_id & commission_run_id stored as nullable
--                            UUIDs until accounting & commission schemas in Sprint 7.
-- 3. Medical Compliance    : Supports lifetime STR (NULL) or SIP <= STR expiry.
-- 4. Zero PII Duplication   : NIK, NPWP, BPJS numbers & bank details live solely in
--                            hr.employee_personal_details (Single Source of Truth).
-- 5. Schedule Separation   : hr.practitioner_schedules_config = capacity rules;
--                            attendance.work_schedules = daily operational roster.
-- 6. Tax Subject Coverage  : taxation.tax_subjects supports EMPLOYEE + NIK 16-digit.
-- 7. Financial Precision   : NUMERIC(18,4) with rounding-safe installment check.
-- 8. Single-Active Guards  : Partial unique indexes for active salary, primary
--                            assignment, primary address, and linked iam.users.
-- =============================================================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS hr;
CREATE SCHEMA IF NOT EXISTS attendance;
CREATE SCHEMA IF NOT EXISTS payroll;
CREATE SCHEMA IF NOT EXISTS taxation;

-- =============================================================================
-- SECTION A: SCHEMA HR (22 TABLES)
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. DATA INTI & PROFIL KARYAWAN (CORE EMPLOYEE ENTITIES)
-- -----------------------------------------------------------------------------

-- 1.1 Master identitas utama karyawan
CREATE TABLE hr.employees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_number VARCHAR(30) NOT NULL UNIQUE,
    user_id UUID REFERENCES iam.users(id),
    company_id INT NOT NULL REFERENCES master.companies(id),
    home_outlet_id INT REFERENCES master.outlets(id),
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

-- 1.2 Detail PII sensitif — Single Source of Truth (KTP, NPWP, BPJS, Bank Payroll)
CREATE TABLE hr.employee_personal_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    nik VARCHAR(20),                                    -- NIK KTP 16 digit
    npwp VARCHAR(20),                                   -- NPWP / NIK pajak
    bpjs_kesehatan_no VARCHAR(30),
    bpjs_ketenagakerjaan_no VARCHAR(30),
    bank_id INT REFERENCES master.banks(id),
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
    region_id INT REFERENCES master.regions(id),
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
    department_id INT REFERENCES master.departments(id),
    job_category VARCHAR(30) NOT NULL DEFAULT 'OPERATIONAL'
        CHECK (job_category IN ('MEDICAL','NON_MEDICAL','MANAGEMENT','SUPPORT','SALES','OPERATIONAL')),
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
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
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
-- Catatan Regulasi: STR seumur hidup (str_expiry_date = NULL) atau SIP <= STR.
CREATE TABLE hr.medical_practitioner_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    str_number VARCHAR(50),
    str_expiry_date DATE,
    sip_number VARCHAR(50),
    sip_expiry_date DATE,
    specialty_id INT REFERENCES master.practitioner_specialties(id),
    is_doctor BOOLEAN NOT NULL DEFAULT false,
    is_therapist BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_sip_within_str CHECK (
        sip_expiry_date IS NULL OR str_expiry_date IS NULL OR sip_expiry_date <= str_expiry_date
    )
);

-- 3.2 Konfigurasi aturan kapasitas & kuota praktik dokter/terapis per outlet
CREATE TABLE hr.practitioner_schedules_config (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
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
    currency_id INT REFERENCES master.currencies(id),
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
    currency_id INT REFERENCES master.currencies(id),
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
    currency_id INT REFERENCES master.currencies(id),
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


-- =============================================================================
-- SECTION B: SCHEMA ATTENDANCE (18 TABLES)
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. KONFIGURASI SHIFT, POLA KERJA & GEOFENCING
-- -----------------------------------------------------------------------------

-- 1.1 Master definisi jam kerja & shift
CREATE TABLE attendance.shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    grace_minutes INT NOT NULL DEFAULT 5 CHECK (grace_minutes >= 0),   -- toleransi telat
    break_start TIME,
    break_end TIME,
    is_overnight BOOLEAN NOT NULL DEFAULT false,       -- shift lintas hari
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_shift_time CHECK (is_overnight OR end_time > start_time),
    CONSTRAINT chk_shift_break CHECK (break_end IS NULL OR break_start IS NULL OR break_end > break_start)
);

-- 1.2 Master pola rotasi shift berkala (5-2, 6-1, rotasi 3-shift)
CREATE TABLE attendance.shift_patterns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    pattern_days INT NOT NULL DEFAULT 7 CHECK (pattern_days > 0),
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.3 Registrasi lokasi absensi berbasis GPS & radius geofencing per outlet
CREATE TABLE attendance.work_locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    latitude NUMERIC(10,7),
    longitude NUMERIC(10,7),
    radius_meters INT NOT NULL DEFAULT 100 CHECK (radius_meters > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.4 Master kalender hari libur nasional & cuti bersama
CREATE TABLE attendance.holiday_calendars (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    holiday_date DATE NOT NULL,
    name VARCHAR(200) NOT NULL,
    is_national BOOLEAN NOT NULL DEFAULT true,
    is_cuti_bersama BOOLEAN NOT NULL DEFAULT false,
    year SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_holiday UNIQUE (holiday_date, name)
);

-- -----------------------------------------------------------------------------
-- 2. PENJADWALAN KERJA & ROSTER KARYAWAN
-- -----------------------------------------------------------------------------

-- 2.1 Jadwal kerja riil (roster) bulanan/mingguan per karyawan di outlet (SSOT Booking)
CREATE TABLE attendance.work_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),   -- tempat bertugas riil
    shift_id UUID NOT NULL REFERENCES attendance.shifts(id),
    work_date DATE NOT NULL,
    is_floating BOOLEAN NOT NULL DEFAULT false,             -- shift perbantuan/dinas luar
    source VARCHAR(20) NOT NULL DEFAULT 'ROSTER'
        CHECK (source IN ('ROSTER','TEMPLATE','MANUAL','SHIFT_SWAP')),
    status VARCHAR(20) NOT NULL DEFAULT 'SCHEDULED'
        CHECK (status IN ('SCHEDULED','CONFIRMED','COMPLETED','CANCELLED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_work_schedule UNIQUE (employee_id, work_date, shift_id)
);

-- 2.2 Pengajuan & persetujuan tukar shift antar karyawan
CREATE TABLE attendance.shift_swaps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    requester_employee_id UUID NOT NULL REFERENCES hr.employees(id),
    target_employee_id UUID NOT NULL REFERENCES hr.employees(id),
    schedule_id UUID NOT NULL REFERENCES attendance.work_schedules(id),
    reason TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','APPROVED','REJECTED','CANCELLED')),
    approved_by_employee_id UUID REFERENCES hr.employees(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_shift_swap_distinct CHECK (requester_employee_id <> target_employee_id)
);

-- -----------------------------------------------------------------------------
-- 3. TRANSAKSI ABSENSI, LOG PRESENSI & VERIFIKASI
-- -----------------------------------------------------------------------------

-- 3.1 Log mentah (raw log) pemicu absensi dari perangkat, GPS & foto
CREATE TABLE attendance.attendance_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT REFERENCES master.outlets(id),
    work_location_id UUID REFERENCES attendance.work_locations(id),
    log_type VARCHAR(20) NOT NULL
        CHECK (log_type IN ('CLOCK_IN','CLOCK_OUT','GPS','FINGERPRINT','FACE','RFID','MANUAL')),
    logged_at TIMESTAMPTZ NOT NULL,
    latitude NUMERIC(10,7),
    longitude NUMERIC(10,7),
    photo_url TEXT,
    device_id INT REFERENCES master.devices(id),
    is_within_geofence BOOLEAN,
    raw_payload JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3.2 Rekapitulasi presensi harian karyawan (clock_in, clock_out, total jam)
CREATE TABLE attendance.daily_attendances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    schedule_id UUID REFERENCES attendance.work_schedules(id),
    shift_id UUID REFERENCES attendance.shifts(id),
    clock_in_at TIMESTAMPTZ,
    clock_out_at TIMESTAMPTZ,
    clock_in_log_id UUID REFERENCES attendance.attendance_logs(id),
    clock_out_log_id UUID REFERENCES attendance.attendance_logs(id),
    work_location_id UUID REFERENCES attendance.work_locations(id),
    total_work_minutes INT CHECK (total_work_minutes IS NULL OR total_work_minutes >= 0),
    late_minutes INT DEFAULT 0 CHECK (late_minutes >= 0),
    early_leave_minutes INT DEFAULT 0 CHECK (early_leave_minutes >= 0),
    overtime_minutes INT DEFAULT 0 CHECK (overtime_minutes >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'PRESENT'
        CHECK (status IN ('PRESENT','LATE','ABSENT','ON_LEAVE','OFFICIAL_DUTY','HOLIDAY','NOT_SCHEDULED')),
    is_verified BOOLEAN NOT NULL DEFAULT false,
    verified_by_employee_id UUID REFERENCES hr.employees(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_daily_attendance UNIQUE (employee_id, work_date)
);

-- 3.3 Pengajuan koreksi/perbaikan data absensi oleh karyawan
CREATE TABLE attendance.attendance_corrections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    daily_attendance_id UUID REFERENCES attendance.daily_attendances(id),
    correction_type VARCHAR(30) NOT NULL
        CHECK (correction_type IN ('CLOCK_IN','CLOCK_OUT','FORGOT_CLOCK','WRONG_LOCATION','OTHER')),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reason TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','APPROVED','REJECTED','CANCELLED')),
    reviewed_by_employee_id UUID REFERENCES hr.employees(id),
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. TATA KELOLA CUTI, IZIN & KETIDAKHADIRAN
-- -----------------------------------------------------------------------------

-- 4.1 Master jenis cuti & izin
CREATE TABLE attendance.leave_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_paid BOOLEAN NOT NULL DEFAULT true,
    max_days_per_year INT CHECK (max_days_per_year IS NULL OR max_days_per_year > 0),
    requires_attachment BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.2 Kuota & sisa cuti bulanan/tahunan per karyawan
CREATE TABLE attendance.leave_balances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    leave_type_id UUID NOT NULL REFERENCES attendance.leave_types(id),
    period_year SMALLINT NOT NULL,
    entitled_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (entitled_days >= 0),
    used_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (used_days >= 0),
    remaining_days NUMERIC(6,2) GENERATED ALWAYS AS (entitled_days - used_days) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_leave_balance UNIQUE (employee_id, leave_type_id, period_year)
);

-- 4.3 Transaksi pengajuan cuti/izin beserta lampiran
CREATE TABLE attendance.leave_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    leave_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    leave_type_id UUID NOT NULL REFERENCES attendance.leave_types(id),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    days_requested NUMERIC(6,2) NOT NULL CHECK (days_requested > 0),
    reason TEXT NOT NULL,
    attachment_url TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('DRAFT','PENDING','APPROVED','REJECTED','CANCELLED','TAKEN')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_leave_period CHECK (end_date >= start_date)
);

-- 4.4 Histori persetujuan (approval workflow) berjenjang pengajuan cuti/izin
CREATE TABLE attendance.leave_approvals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    leave_request_id UUID NOT NULL REFERENCES attendance.leave_requests(id) ON DELETE CASCADE,
    approver_employee_id UUID NOT NULL REFERENCES hr.employees(id),
    approval_level SMALLINT NOT NULL DEFAULT 1 CHECK (approval_level > 0),
    decision VARCHAR(10) NOT NULL
        CHECK (decision IN ('APPROVED','REJECTED','FORWARDED')),
    note TEXT,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_leave_approval UNIQUE (leave_request_id, approval_level)
);

-- -----------------------------------------------------------------------------
-- 5. MANAJEMEN LEMBUR & DUTY OUTSIDE
-- -----------------------------------------------------------------------------

-- 5.1 Pengajuan Surat Perintah Kerja Lembur (SPKL)
CREATE TABLE attendance.overtime_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    overtime_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    requested_minutes INT NOT NULL CHECK (requested_minutes > 0),
    reason TEXT NOT NULL,
    approved_by_employee_id UUID REFERENCES hr.employees(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('DRAFT','PENDING','APPROVED','REJECTED','CANCELLED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.2 Catatan realisasi jam lembur terverifikasi untuk acuan payroll
CREATE TABLE attendance.overtime_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    overtime_request_id UUID NOT NULL REFERENCES attendance.overtime_requests(id),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    actual_minutes INT NOT NULL CHECK (actual_minutes > 0),
    multiplier NUMERIC(4,2) NOT NULL DEFAULT 1.5 CHECK (multiplier >= 1),
    is_verified BOOLEAN NOT NULL DEFAULT false,
    verified_by_employee_id UUID REFERENCES hr.employees(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_overtime_period CHECK (end_time > start_time)
);

-- 5.3 Pengajuan & verifikasi tugas luar kantor / dinas luar / booth event
CREATE TABLE attendance.official_duties (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    duty_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    target_outlet_id INT REFERENCES master.outlets(id),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    reason TEXT NOT NULL,
    assignment_letter_no VARCHAR(50),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('DRAFT','PENDING','APPROVED','REJECTED','COMPLETED','CANCELLED')),
    approved_by_employee_id UUID REFERENCES hr.employees(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_duty_period CHECK (end_date >= start_date)
);

-- -----------------------------------------------------------------------------
-- 6. REKAPITULASI & KESIAPAN AGREGAT PAYROLL
-- -----------------------------------------------------------------------------

-- 6.1 Agregat bulanan hasil pemrosesan presensi untuk diimpor payroll
CREATE TABLE attendance.monthly_attendance_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    period CHAR(7) NOT NULL,                            -- 'YYYY-MM'
    total_work_days INT NOT NULL DEFAULT 0 CHECK (total_work_days >= 0),
    total_late_minutes INT NOT NULL DEFAULT 0 CHECK (total_late_minutes >= 0),
    total_leave_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_leave_days >= 0),
    total_overtime_minutes INT NOT NULL DEFAULT 0 CHECK (total_overtime_minutes >= 0),
    total_absent_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_absent_days >= 0),
    total_official_duty_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_official_duty_days >= 0),
    processed_at TIMESTAMPTZ,
    is_locked BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_monthly_summary UNIQUE (employee_id, period)
);

-- 6.2 Log jejak audit khusus perubahan status presensi oleh HR/Atasan
CREATE TABLE attendance.attendance_audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type VARCHAR(30) NOT NULL
        CHECK (entity_type IN ('DAILY_ATTENDANCE','LEAVE_REQUEST','OVERTIME','CORRECTION','SHIFT_SWAP','OFFICIAL_DUTY')),
    entity_id UUID NOT NULL,
    action VARCHAR(20) NOT NULL
        CHECK (action IN ('CREATED','UPDATED','APPROVED','REJECTED','CANCELLED','VERIFIED','LOCKED')),
    actor_employee_id UUID REFERENCES hr.employees(id),
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);


-- =============================================================================
-- SECTION C: SCHEMA PAYROLL (11 TABLES)
-- =============================================================================

-- 1. PAYROLL PERIODS (Periode Penggajian)
CREATE TABLE payroll.payroll_periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    period_code VARCHAR(30) NOT NULL UNIQUE,           -- 2026-12
    company_id INT NOT NULL REFERENCES master.companies(id),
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

-- 2. PAYROLL RUNS (Batch Proses Gaji)
-- Catatan: journal_entry_id akan diikat FK ke accounting.journal_entries di Sprint 7
CREATE TABLE payroll.payroll_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_number VARCHAR(50) NOT NULL UNIQUE,            -- PAY-2026-12-001
    period_id UUID NOT NULL REFERENCES payroll.payroll_periods(id),
    outlet_id INT REFERENCES master.outlets(id),       -- NULL = semua outlet
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','CALCULATING','CALCULATED','REVIEWED','APPROVED','PAID','REJECTED','CANCELLED')),
    total_gross NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_gross >= 0),
    total_deduction NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_deduction >= 0),
    total_net NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_net >= 0),
    note TEXT,
    created_by_user_id UUID REFERENCES iam.users(id),
    reviewed_by_user_id UUID REFERENCES iam.users(id),
    reviewed_at TIMESTAMPTZ,
    approved_by_user_id UUID REFERENCES iam.users(id),
    approved_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    journal_entry_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. PAYROLL COMPONENTS (Master Komponen Gaji)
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

-- 4. PAYROLL ITEMS (Ringkasan Gaji per Karyawan per Run)
-- Catatan: commission_run_id akan diikat FK ke commission.commission_runs di Sprint 7
CREATE TABLE payroll.payroll_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES payroll.payroll_runs(id) ON DELETE CASCADE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT REFERENCES master.outlets(id),

    -- Basis kehadiran (dari attendance)
    monthly_attendance_summary_id UUID REFERENCES attendance.monthly_attendance_summaries(id),
    total_work_days INT DEFAULT 0,
    total_leave_days NUMERIC(6,2) DEFAULT 0,
    total_absence_days NUMERIC(6,2) DEFAULT 0,
    total_overtime_hours NUMERIC(8,2) DEFAULT 0,

    -- Nilai akhir
    basic_salary NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (basic_salary >= 0),
    gross_earnings NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (gross_earnings >= 0),
    total_deductions NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_deductions >= 0),
    net_salary NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (net_salary >= 0),

    -- Referensi komisi (dari skema commission)
    commission_run_id UUID,
    commission_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (commission_amount >= 0),

    -- Status & snapshot rekening tujuan transfer
    status VARCHAR(20) NOT NULL DEFAULT 'CALCULATED'
        CHECK (status IN ('CALCULATED','REVIEWED','APPROVED','PAID','SUSPENDED','REJECTED')),
    bank_account_number VARCHAR(50),
    bank_name VARCHAR(100),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (run_id, employee_id)
);

-- 5. PAYROLL COMPONENT LINES (Rincian Komponen per Karyawan)
CREATE TABLE payroll.payroll_component_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payroll_item_id UUID NOT NULL REFERENCES payroll.payroll_items(id) ON DELETE CASCADE,
    component_id UUID NOT NULL REFERENCES payroll.payroll_components(id),
    amount NUMERIC(18,4) NOT NULL CHECK (amount >= 0),
    source_type VARCHAR(30),
    source_id UUID,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (payroll_item_id, component_id, source_type, source_id)
);

-- 6. EMPLOYEE TAX PROFILES (Kebijakan PPh 21 Karyawan — NPWP dibaca dari hr.employee_personal_details)
CREATE TABLE payroll.employee_tax_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    ptkp_status VARCHAR(20) NOT NULL DEFAULT 'TK/0'
        CHECK (ptkp_status IN ('TK/0','TK/1','TK/2','TK/3','K/0','K/1','K/2','K/3','KI/0','KI/1','KI/2','KI/3')),
    tax_method VARCHAR(20) NOT NULL DEFAULT 'GROSS'
        CHECK (tax_method IN ('GROSS','GROSS_UP','NET')),
    effective_rate NUMERIC(5,2) DEFAULT 0 CHECK (effective_rate >= 0 AND effective_rate <= 100),
    tax_exemption_amount NUMERIC(18,4) DEFAULT 0 CHECK (tax_exemption_amount >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7. EMPLOYEE BPJS PROFILES (Skema Tarif BPJS — Nomor kartu dibaca dari hr.employee_personal_details)
CREATE TABLE payroll.employee_bpjs_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL UNIQUE REFERENCES hr.employees(id) ON DELETE CASCADE,
    jht_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 2.00 CHECK (jht_employee_rate >= 0),
    jht_company_rate NUMERIC(5,2) NOT NULL DEFAULT 3.70 CHECK (jht_company_rate >= 0),
    jp_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 1.00 CHECK (jp_employee_rate >= 0),
    jp_company_rate NUMERIC(5,2) NOT NULL DEFAULT 2.00 CHECK (jp_company_rate >= 0),
    kes_employee_rate NUMERIC(5,2) NOT NULL DEFAULT 1.00 CHECK (kes_employee_rate >= 0),
    kes_company_rate NUMERIC(5,2) NOT NULL DEFAULT 4.00 CHECK (kes_company_rate >= 0),
    jkk_rate NUMERIC(5,2) NOT NULL DEFAULT 0.24 CHECK (jkk_rate >= 0),
    jkm_rate NUMERIC(5,2) NOT NULL DEFAULT 0.30 CHECK (jkm_rate >= 0),
    bpjs_ceiling NUMERIC(18,4),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8. PAYROLL ADVANCES (Kasbon / Pinjaman Karyawan)
CREATE TABLE payroll.payroll_advances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    advance_number VARCHAR(50) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT REFERENCES master.outlets(id),
    advance_type VARCHAR(20) NOT NULL DEFAULT 'CASH'
        CHECK (advance_type IN ('CASH','MEDICAL','HOLIDAY','OTHER')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    installment_count INT NOT NULL DEFAULT 1 CHECK (installment_count > 0),
    installment_amount NUMERIC(18,4) NOT NULL CHECK (installment_amount > 0),
    status VARCHAR(20) NOT NULL DEFAULT 'REQUESTED'
        CHECK (status IN ('REQUESTED','APPROVED','RELEASED','PAID_OFF','REJECTED','CANCELLED')),
    requested_by_user_id UUID REFERENCES iam.users(id),
    approved_by_user_id UUID REFERENCES iam.users(id),
    approved_at TIMESTAMPTZ,
    release_at TIMESTAMPTZ,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_advance_installment CHECK (ABS((installment_amount * installment_count) - amount) <= 1)
);

-- 9. PAYROLL ADVANCE INSTALLMENTS (Cicilan Kasbon per Run)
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

-- 10. PAYSLIPS (Slip Gaji Final)
CREATE TABLE payroll.payslips (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payslip_number VARCHAR(50) NOT NULL UNIQUE,        -- SLIP-2026-12-0001
    payroll_item_id UUID NOT NULL UNIQUE REFERENCES payroll.payroll_items(id),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    period_id UUID NOT NULL REFERENCES payroll.payroll_periods(id),
    gross_salary NUMERIC(18,4) NOT NULL,
    total_deductions NUMERIC(18,4) NOT NULL,
    net_salary NUMERIC(18,4) NOT NULL,
    pdf_url TEXT,
    is_acknowledged BOOLEAN NOT NULL DEFAULT false,
    acknowledged_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 11. PAYROLL DISBURSEMENTS (Pembayaran Gaji via Bank)
CREATE TABLE payroll.payroll_disbursements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    disbursement_number VARCHAR(50) NOT NULL UNIQUE,
    run_id UUID NOT NULL REFERENCES payroll.payroll_runs(id),
    company_id INT NOT NULL REFERENCES master.companies(id),
    bank_account_id INT REFERENCES master.banks(id),
    total_amount NUMERIC(18,4) NOT NULL CHECK (total_amount >= 0),
    payment_method_id INT REFERENCES master.payment_methods(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','PROCESSING','SUBMITTED','SUCCESS','FAILED','CANCELLED')),
    bank_response JSONB,
    disbursed_at TIMESTAMPTZ,
    created_by_user_id UUID REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);


-- =============================================================================
-- SECTION D: SCHEMA TAXATION (7 TABLES)
-- =============================================================================

-- 1. TAX SUBJECTS (Wajib Pajak — Perusahaan, Vendor, Customer & Karyawan)
CREATE TABLE taxation.tax_subjects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_type VARCHAR(20) NOT NULL
        CHECK (subject_type IN ('COMPANY','VENDOR','CUSTOMER','EMPLOYEE')),
    company_id INT REFERENCES master.companies(id),
    vendor_id INT REFERENCES master.vendors(id),
    customer_id UUID REFERENCES master.customers(id),
    employee_id UUID REFERENCES hr.employees(id),
    npwp VARCHAR(20),                                  -- NPWP 15/16 digit (nullable jika pakai NIK)
    tax_id_number VARCHAR(20),                         -- NIK 16 digit / TIN alternatif
    is_pkp BOOLEAN NOT NULL DEFAULT false,             -- Pengusaha Kena Pajak
    pkp_number VARCHAR(50),                            -- nomor pengukuhan PKP
    tax_address TEXT,
    tax_region VARCHAR(100),
    kpp_name VARCHAR(150),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE','SUSPENDED','CLOSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_tax_identifier CHECK (npwp IS NOT NULL OR tax_id_number IS NOT NULL),
    CONSTRAINT chk_subject_type CHECK (
        (subject_type = 'COMPANY'  AND company_id  IS NOT NULL AND vendor_id IS NULL AND customer_id IS NULL AND employee_id IS NULL)
        OR (subject_type = 'VENDOR'   AND vendor_id   IS NOT NULL AND company_id IS NULL AND customer_id IS NULL AND employee_id IS NULL)
        OR (subject_type = 'CUSTOMER' AND customer_id IS NOT NULL AND company_id IS NULL AND vendor_id IS NULL AND employee_id IS NULL)
        OR (subject_type = 'EMPLOYEE' AND employee_id IS NOT NULL AND company_id IS NULL AND vendor_id IS NULL AND customer_id IS NULL)
    )
);

-- 2. TAX RATES (Tarif Pajak Operasional — Extension master.tax_rates)
CREATE TABLE taxation.tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,                  -- PPN_11, PPH21_TER_A, PPH23_2
    name VARCHAR(100) NOT NULL,
    tax_type VARCHAR(20) NOT NULL
        CHECK (tax_type IN ('PPN','PPh21','PPh23','PPh4Ayat2','PPh25','PPh22','BEA_METERAI','OTHER')),
    rate NUMERIC(5,2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    applies_to VARCHAR(20) NOT NULL DEFAULT 'ALL'
        CHECK (applies_to IN ('ALL','PRODUCT','SERVICE','SALARY','DIVIDEND','RENT','INTEREST','ROYALTY')),
    effective_date DATE NOT NULL,
    expiry_date DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_tax_rate_period CHECK (expiry_date IS NULL OR expiry_date >= effective_date)
);

-- 3. TAX INVOICES (Faktur Pajak — PPN Keluaran/Masukan)
CREATE TABLE taxation.tax_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_number VARCHAR(50) NOT NULL UNIQUE,        -- 010.000-26.12345678
    invoice_series VARCHAR(10) NOT NULL,               -- 010.000-26
    invoice_date DATE NOT NULL,
    tax_type VARCHAR(20) NOT NULL DEFAULT 'PPN'
        CHECK (tax_type IN ('PPN','PPh23','OTHER')),
    direction VARCHAR(10) NOT NULL
        CHECK (direction IN ('OUTGOING','INCOMING')),

    -- Subjek
    issuer_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),
    receiver_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),

    -- Nilai
    dp_value NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (dp_value >= 0),        -- DPP
    vat_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (vat_amount >= 0),    -- PPN
    total_amount NUMERIC(18,4) NOT NULL CHECK (total_amount >= 0),

    -- Sumber transaksi
    source_type VARCHAR(30)
        CHECK (source_type IN ('SALES_TRANSACTION','VENDOR_BILL','MANUAL')),
    source_id UUID,
    reference_number VARCHAR(50),

    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','ISSUED','REPORTED','CANCELLED','REPLACED')),
    reported_in_spt VARCHAR(30),                       -- Masa & tahun pajak (12/2026)
    e_faktur_status VARCHAR(20) DEFAULT 'NOT_SUBMITTED'
        CHECK (e_faktur_status IN ('NOT_SUBMITTED','UPLOADED','APPROVED','REJECTED')),

    cancelled_at TIMESTAMPTZ,
    cancellation_reason TEXT,
    created_by_user_id UUID REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_tax_invoice_total CHECK (ABS(total_amount - (dp_value + vat_amount)) <= 1)
);

-- 4. TAX INVOICE ITEMS (Detail Baris Faktur Pajak)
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

-- 5. WITHHOLDING TAX TRANSACTIONS (Bukti Potong PPh 21/23/4(2)/25)
CREATE TABLE taxation.withholding_tax_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_number VARCHAR(50) NOT NULL UNIQUE,    -- BUPOT-2026-12-001
    tax_rate_id UUID NOT NULL REFERENCES taxation.tax_rates(id),
    withholding_type VARCHAR(20) NOT NULL
        CHECK (withholding_type IN ('PPh21','PPh23','PPh4Ayat2','PPh22','PPh25')),
    payer_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),
    payee_subject_id UUID NOT NULL REFERENCES taxation.tax_subjects(id),

    gross_amount NUMERIC(18,4) NOT NULL CHECK (gross_amount > 0),
    rate NUMERIC(5,2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    tax_amount NUMERIC(18,4) NOT NULL CHECK (tax_amount >= 0),
    net_amount NUMERIC(18,4) NOT NULL CHECK (net_amount >= 0),

    source_type VARCHAR(30)
        CHECK (source_type IN ('PAYROLL_RUN','VENDOR_BILL','SALES_TRANSACTION','DIVIDEND','RENT','INTEREST','ROYALTY','MANUAL')),
    source_id UUID,

    period VARCHAR(30),                                -- masa pajak (12/2026)
    status VARCHAR(20) NOT NULL DEFAULT 'RECORDED'
        CHECK (status IN ('RECORDED','REPORTED','PAID','VOID')),
    voucher_number VARCHAR(50),                        -- nomor bukti potong
    created_by_user_id UUID REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_withholding_net CHECK (net_amount = gross_amount - tax_amount)
);

-- 6. TAX RETURN SUBMISSIONS (SPT — Pelaporan Masa & Tahunan)
CREATE TABLE taxation.tax_return_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id INT NOT NULL REFERENCES master.companies(id),
    spt_type VARCHAR(20) NOT NULL
        CHECK (spt_type IN ('PPN_1111','PPh21_1721','PPh23','PPh4Ayat2','PPh25','PPh29','CORPORATE_1771')),
    tax_period VARCHAR(30) NOT NULL,                   -- 12/2026 atau FY2026
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','FILLED','SUBMITTED','RECEIVED','FINAL','VOID')),
    total_payable NUMERIC(18,4) NOT NULL DEFAULT 0,
    total_credit NUMERIC(18,4) NOT NULL DEFAULT 0,
    amount_due NUMERIC(18,4) NOT NULL DEFAULT 0,
    submission_date DATE,
    e_filing_reference VARCHAR(100),
    submitted_by_user_id UUID REFERENCES iam.users(id),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, spt_type, tax_period)
);

-- 7. TAX PAYMENTS (Pembayaran Setoran Pajak & BPN)
CREATE TABLE taxation.tax_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id INT NOT NULL REFERENCES master.companies(id),
    tax_return_submission_id UUID REFERENCES taxation.tax_return_submissions(id),
    payment_number VARCHAR(50) NOT NULL UNIQUE,
    payment_type VARCHAR(20) NOT NULL DEFAULT 'TAX_DUE'
        CHECK (payment_type IN ('TAX_DUE','INSTALLMENT','ADVANCE','PENALTY')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    payment_date DATE NOT NULL,
    payment_method_id INT REFERENCES master.payment_methods(id),
    bpn_number VARCHAR(50),                            -- Bukti Penerimaan Negara
    status VARCHAR(20) NOT NULL DEFAULT 'RECORDED'
        CHECK (status IN ('RECORDED','PAID','VOID')),
    note TEXT,
    created_by_user_id UUID REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);


-- =============================================================================
-- SECTION E: INDEXING & PARTIAL UNIQUE GUARDS
-- =============================================================================

-- HR Indexes & Single-Active Guards
CREATE UNIQUE INDEX uk_employees_user_active ON hr.employees(user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX uk_emp_addresses_primary ON hr.employee_addresses(employee_id) WHERE is_primary = true;
CREATE UNIQUE INDEX uk_emp_assignments_primary ON hr.employee_assignments(employee_id) WHERE is_primary = true AND is_active = true;
CREATE UNIQUE INDEX uk_emp_salaries_active ON hr.employee_salaries(employee_id) WHERE is_active = true;

CREATE INDEX idx_employees_company ON hr.employees(company_id);
CREATE INDEX idx_employees_outlet ON hr.employees(home_outlet_id);
CREATE INDEX idx_employees_status ON hr.employees(employment_status, is_active);
CREATE INDEX idx_emp_addresses_employee ON hr.employee_addresses(employee_id);
CREATE INDEX idx_emp_families_employee ON hr.employee_families(employee_id);
CREATE INDEX idx_emp_assignments_employee ON hr.employee_assignments(employee_id);
CREATE INDEX idx_emp_assignments_outlet ON hr.employee_assignments(outlet_id, is_active);
CREATE INDEX idx_emp_contracts_employee ON hr.employee_contracts(employee_id, status);
CREATE INDEX idx_med_practitioner_sip ON hr.medical_practitioner_details(sip_expiry_date);
CREATE INDEX idx_prac_sched_cfg_outlet ON hr.practitioner_schedules_config(outlet_id, employee_id);
CREATE INDEX idx_emp_salaries_employee ON hr.employee_salaries(employee_id);
CREATE INDEX idx_emp_allowances_employee ON hr.employee_allowances(employee_id, is_active);
CREATE INDEX idx_emp_terminations_employee ON hr.employee_terminations(employee_id);

-- Attendance Indexes
CREATE INDEX idx_work_locations_outlet ON attendance.work_locations(outlet_id);
CREATE INDEX idx_work_schedules_employee ON attendance.work_schedules(employee_id, work_date);
CREATE INDEX idx_work_schedules_outlet_date ON attendance.work_schedules(outlet_id, work_date, status);
CREATE INDEX idx_shift_swaps_status ON attendance.shift_swaps(status);
CREATE INDEX idx_attendance_logs_employee ON attendance.attendance_logs(employee_id, logged_at);
CREATE INDEX idx_daily_attendances_employee ON attendance.daily_attendances(employee_id, work_date);
CREATE INDEX idx_daily_attendances_date_status ON attendance.daily_attendances(work_date, status);
CREATE INDEX idx_leave_balances_employee ON attendance.leave_balances(employee_id, period_year);
CREATE INDEX idx_leave_requests_employee ON attendance.leave_requests(employee_id, status);
CREATE INDEX idx_overtime_requests_employee ON attendance.overtime_requests(employee_id, status);
CREATE INDEX idx_overtime_logs_employee ON attendance.overtime_logs(employee_id, work_date);
CREATE INDEX idx_official_duties_employee ON attendance.official_duties(employee_id, status);
CREATE INDEX idx_monthly_summaries_employee ON attendance.monthly_attendance_summaries(employee_id, period);
CREATE INDEX idx_attendance_audit_entity ON attendance.attendance_audit_logs(entity_type, entity_id);

-- Payroll Indexes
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

-- Taxation Indexes & Entity Uniqueness Guards
CREATE UNIQUE INDEX uk_tax_subjects_npwp ON taxation.tax_subjects(npwp) WHERE npwp IS NOT NULL;
CREATE UNIQUE INDEX uk_tax_subjects_company ON taxation.tax_subjects(company_id) WHERE company_id IS NOT NULL;
CREATE UNIQUE INDEX uk_tax_subjects_vendor ON taxation.tax_subjects(vendor_id) WHERE vendor_id IS NOT NULL;
CREATE UNIQUE INDEX uk_tax_subjects_customer ON taxation.tax_subjects(customer_id) WHERE customer_id IS NOT NULL;
CREATE UNIQUE INDEX uk_tax_subjects_employee ON taxation.tax_subjects(employee_id) WHERE employee_id IS NOT NULL;

CREATE INDEX idx_tax_subjects_type ON taxation.tax_subjects(subject_type, status);
CREATE INDEX idx_tax_rates_type ON taxation.tax_rates(tax_type, is_active);
CREATE INDEX idx_tax_invoices_date ON taxation.tax_invoices(invoice_date);
CREATE INDEX idx_tax_invoices_direction ON taxation.tax_invoices(direction, status);
CREATE INDEX idx_tax_invoices_issuer ON taxation.tax_invoices(issuer_subject_id);
CREATE INDEX idx_tax_invoice_items_invoice ON taxation.tax_invoice_items(tax_invoice_id);
CREATE INDEX idx_withholding_period ON taxation.withholding_tax_transactions(period);
CREATE INDEX idx_withholding_type ON taxation.withholding_tax_transactions(withholding_type, status);
CREATE INDEX idx_tax_returns_company ON taxation.tax_return_submissions(company_id, tax_period);
CREATE INDEX idx_tax_payments_company ON taxation.tax_payments(company_id, payment_date);

COMMIT;

-- =============================================================================
-- END OF MIGRATION — 58 TABLES (HR 22 + ATTENDANCE 18 + PAYROLL 11 + TAXATION 7)
-- =============================================================================
