-- =============================================================================
-- SKEMA ATTENDANCE — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready (Hybrid ID Standard: INT / UUID / BIGINT)
-- =============================================================================
-- Konfigurasi shift & geofencing, roster, transaksi absensi, cuti/izin,
-- lembur, dinas luar, hingga agregat bulanan siap-payroll.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS attendance;

-- -----------------------------------------------------------------------------
-- 1. KONFIGURASI SHIFT, POLA KERJA & GEOFENCING (MASTER / LOOKUP -> INT)
-- -----------------------------------------------------------------------------

-- 1.1 Master definisi jam kerja & shift
CREATE TABLE attendance.shifts (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    grace_minutes INT NOT NULL DEFAULT 5 CHECK (grace_minutes >= 0),   -- toleransi telat
    break_start TIME,
    break_end TIME,
    is_overnight BOOLEAN NOT NULL DEFAULT false,                       -- shift lintas hari
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_shift_time CHECK (is_overnight OR end_time > start_time),
    CONSTRAINT chk_shift_break CHECK (break_end IS NULL OR break_start IS NULL OR break_end > break_start)
);

-- 1.2 Master pola rotasi shift berkala (5-2, 6-1, rotasi 3-shift)
CREATE TABLE attendance.shift_patterns (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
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
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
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
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    holiday_date DATE NOT NULL,
    name VARCHAR(200) NOT NULL,
    is_national BOOLEAN NOT NULL DEFAULT true,
    is_cuti_bersama BOOLEAN NOT NULL DEFAULT false,
    year SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_holiday UNIQUE (holiday_date, name)
);

-- -----------------------------------------------------------------------------
-- 2. PENJADWALAN KERJA & ROSTER KARYAWAN (TRANSACTIONAL -> UUID)
-- -----------------------------------------------------------------------------

-- 2.1 Jadwal kerja riil (roster) bulanan/mingguan per karyawan di outlet
CREATE TABLE attendance.work_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),               -- tempat bertugas riil
    shift_id INT NOT NULL REFERENCES attendance.shifts(id),
    work_date DATE NOT NULL,
    is_floating BOOLEAN NOT NULL DEFAULT false,                        -- shift perbantuan/dinas luar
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
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. TRANSAKSI ABSENSI, LOG PRESENSI & VERIFIKASI (TRANSACTIONAL -> UUID)
-- -----------------------------------------------------------------------------

-- 3.1 Log mentah (raw log) pemicu absensi dari perangkat, GPS & foto
CREATE TABLE attendance.attendance_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT REFERENCES master.outlets(id),
    work_location_id INT REFERENCES attendance.work_locations(id),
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
    shift_id INT REFERENCES attendance.shifts(id),
    clock_in_at TIMESTAMPTZ,
    clock_out_at TIMESTAMPTZ,
    clock_in_log_id UUID REFERENCES attendance.attendance_logs(id),
    clock_out_log_id UUID REFERENCES attendance.attendance_logs(id),
    work_location_id INT REFERENCES attendance.work_locations(id),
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

-- 4.1 Master jenis cuti & izin (MASTER / LOOKUP -> INT)
CREATE TABLE attendance.leave_types (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_paid BOOLEAN NOT NULL DEFAULT true,
    max_days_per_year INT CHECK (max_days_per_year IS NULL OR max_days_per_year > 0),
    requires_attachment BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.2 Kuota & sisa cuti bulanan/tahunan per karyawan (CORE -> UUID)
CREATE TABLE attendance.leave_balances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    leave_type_id INT NOT NULL REFERENCES attendance.leave_types(id),
    period_year SMALLINT NOT NULL,
    entitled_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (entitled_days >= 0),
    used_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (used_days >= 0),
    remaining_days NUMERIC(6,2) GENERATED ALWAYS AS (entitled_days - used_days) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_leave_balance UNIQUE (employee_id, leave_type_id, period_year)
);

-- 4.3 Transaksi pengajuan cuti/izin beserta lampiran (TRANSACTIONAL -> UUID)
CREATE TABLE attendance.leave_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    leave_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    leave_type_id INT NOT NULL REFERENCES attendance.leave_types(id),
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
-- 5. MANAJEMEN LEMBUR & DUTY OUTSIDE (TRANSACTIONAL -> UUID)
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

-- 6.1 Agregat bulanan hasil pemrosesan presensi untuk diimpor payroll (CORE -> UUID)
CREATE TABLE attendance.monthly_attendance_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    period CHAR(7) NOT NULL,                                           -- 'YYYY-MM'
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

-- 6.2 Log jejak audit khusus perubahan status presensi oleh HR/Atasan (AUDIT -> BIGINT)
CREATE TABLE attendance.attendance_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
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

-- -----------------------------------------------------------------------------
-- INDEX
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_work_locations_outlet ON attendance.work_locations(outlet_id);
CREATE INDEX IF NOT EXISTS idx_work_schedules_employee ON attendance.work_schedules(employee_id);
CREATE INDEX IF NOT EXISTS idx_work_schedules_date ON attendance.work_schedules(work_date);
CREATE INDEX IF NOT EXISTS idx_attendance_logs_employee ON attendance.attendance_logs(employee_id, logged_at);
CREATE INDEX IF NOT EXISTS idx_daily_attendances_employee ON attendance.daily_attendances(employee_id, work_date);
CREATE INDEX IF NOT EXISTS idx_leave_requests_employee ON attendance.leave_requests(employee_id);
CREATE INDEX IF NOT EXISTS idx_leave_requests_status ON attendance.leave_requests(status);
CREATE INDEX IF NOT EXISTS idx_overtime_requests_employee ON attendance.overtime_requests(employee_id);
CREATE INDEX IF NOT EXISTS idx_official_duties_employee ON attendance.official_duties(employee_id);
CREATE INDEX IF NOT EXISTS idx_monthly_summaries_employee ON attendance.monthly_attendance_summaries(employee_id, period);
CREATE INDEX IF NOT EXISTS idx_attendance_audit_logs_entity ON attendance.attendance_audit_logs(entity_type, entity_id, created_at DESC);

-- =============================================================================
-- END OF SKEMA ATTENDANCE — 18 TABEL
-- =============================================================================