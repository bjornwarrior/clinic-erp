-- =============================================================================
-- Migration : 20261208130000_create_attendance_module
-- Module    : attendance (18 tabel) + IAM RBAC permissions
-- Standar   : Hybrid ID -> INT (master), UUID (inti/transaksi), BIGINT (audit)
-- Catatan   : Skema attendance legacy (master UUID) diganti total agar konsisten
--             dengan standar hybrid ID. Seluruh kalkulasi bisnis (Haversine,
--             late_minutes, total_work_minutes, agregasi bulanan) berada di Go
--             service layer — TIDAK ADA stored procedure / trigger kalkulasi.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 0. BERSIHKAN SKEMA LEGACY (master UUID -> INT IDENTITY)
-- -----------------------------------------------------------------------------
-- Lepas FK payroll ke rekap bulanan lebih dulu agar constraint bisa dipasang ulang.
ALTER TABLE IF EXISTS payroll.payroll_items
    DROP CONSTRAINT IF EXISTS payroll_items_monthly_attendance_summary_id_fkey;

DROP SCHEMA IF EXISTS attendance CASCADE;
CREATE SCHEMA attendance;

-- -----------------------------------------------------------------------------
-- 1. MASTER / LOOKUP (INT GENERATED ALWAYS AS IDENTITY)
-- -----------------------------------------------------------------------------
CREATE TABLE attendance.shifts (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    grace_minutes INT NOT NULL DEFAULT 5 CHECK (grace_minutes >= 0),
    break_start TIME,
    break_end TIME,
    is_overnight BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_shift_time CHECK (is_overnight OR end_time > start_time),
    CONSTRAINT chk_shift_break CHECK (break_end IS NULL OR break_start IS NULL OR break_end > break_start)
);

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

-- -----------------------------------------------------------------------------
-- 2. PENJADWALAN & ROSTER (UUID)
-- -----------------------------------------------------------------------------
CREATE TABLE attendance.work_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    shift_id INT NOT NULL REFERENCES attendance.shifts(id),
    work_date DATE NOT NULL,
    is_floating BOOLEAN NOT NULL DEFAULT false,
    source VARCHAR(20) NOT NULL DEFAULT 'ROSTER'
        CHECK (source IN ('ROSTER','TEMPLATE','MANUAL','SHIFT_SWAP')),
    status VARCHAR(20) NOT NULL DEFAULT 'SCHEDULED'
        CHECK (status IN ('SCHEDULED','CONFIRMED','COMPLETED','CANCELLED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_work_schedule UNIQUE (employee_id, work_date, shift_id)
);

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
-- 3. TRANSAKSI ABSENSI, LOG & VERIFIKASI (UUID)
-- -----------------------------------------------------------------------------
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
    distance_meters NUMERIC(12,2),
    photo_url TEXT,
    device_id INT REFERENCES master.devices(id),
    is_within_geofence BOOLEAN,
    raw_payload JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE attendance.daily_attendances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    schedule_id UUID REFERENCES attendance.work_schedules(id),
    shift_id INT REFERENCES attendance.shifts(id),
    outlet_id INT REFERENCES master.outlets(id),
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
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_daily_attendance UNIQUE (employee_id, work_date)
);

CREATE TABLE attendance.attendance_corrections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    daily_attendance_id UUID REFERENCES attendance.daily_attendances(id),
    correction_type VARCHAR(30) NOT NULL
        CHECK (correction_type IN ('CLOCK_IN','CLOCK_OUT','FORGOT_CLOCK','WRONG_LOCATION','OTHER')),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    proposed_clock_in_at TIMESTAMPTZ,
    proposed_clock_out_at TIMESTAMPTZ,
    reason TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','APPROVED','REJECTED','CANCELLED')),
    reviewed_by_employee_id UUID REFERENCES hr.employees(id),
    reviewed_at TIMESTAMPTZ,
    review_note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. CUTI / IZIN / SAKIT
-- -----------------------------------------------------------------------------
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
-- 5. LEMBUR & DINAS LUAR
-- -----------------------------------------------------------------------------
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
-- 6. REKAP BULANAN & AUDIT TRAIL
-- -----------------------------------------------------------------------------
CREATE TABLE attendance.monthly_attendance_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    period CHAR(7) NOT NULL,
    total_work_days INT NOT NULL DEFAULT 0 CHECK (total_work_days >= 0),
    total_late_minutes INT NOT NULL DEFAULT 0 CHECK (total_late_minutes >= 0),
    total_leave_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_leave_days >= 0),
    total_overtime_minutes INT NOT NULL DEFAULT 0 CHECK (total_overtime_minutes >= 0),
    total_absent_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_absent_days >= 0),
    total_official_duty_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_official_duty_days >= 0),
    processed_at TIMESTAMPTZ,
    is_locked BOOLEAN NOT NULL DEFAULT false,
    locked_at TIMESTAMPTZ,
    locked_by_employee_id UUID REFERENCES hr.employees(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_monthly_summary UNIQUE (employee_id, period)
);

CREATE TABLE attendance.attendance_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(30) NOT NULL
        CHECK (entity_type IN (
            'WORK_SCHEDULE',
            'DAILY_ATTENDANCE',
            'LEAVE_REQUEST',
            'OVERTIME',
            'CORRECTION',
            'SHIFT_SWAP',
            'OFFICIAL_DUTY',
            'MONTHLY_SUMMARY',
            'SHIFT',
            'SHIFT_PATTERN',
            'WORK_LOCATION',
            'HOLIDAY_CALENDAR',
            'LEAVE_TYPE'
        )),
    entity_id UUID NOT NULL,
    action VARCHAR(20) NOT NULL
        CHECK (action IN (
            'CREATED',
            'UPDATED',
            'SHIFT_CHANGED',
            'APPROVED',
            'REJECTED',
            'CANCELLED',
            'VERIFIED',
            'LOCKED',
            'UNLOCKED'
        )),
    employee_id UUID REFERENCES hr.employees(id),
    actor_employee_id UUID REFERENCES hr.employees(id),
    actor_user_id UUID REFERENCES iam.users(id),
    outlet_id INT REFERENCES master.outlets(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 7. INDEX
-- -----------------------------------------------------------------------------
CREATE INDEX idx_work_locations_outlet ON attendance.work_locations(outlet_id);
CREATE INDEX idx_work_schedules_employee ON attendance.work_schedules(employee_id, work_date);
CREATE INDEX idx_work_schedules_outlet_date ON attendance.work_schedules(outlet_id, work_date, status);
CREATE INDEX idx_shift_swaps_status ON attendance.shift_swaps(status);
CREATE INDEX idx_attendance_logs_employee ON attendance.attendance_logs(employee_id, logged_at DESC);
CREATE INDEX idx_attendance_logs_logged_at ON attendance.attendance_logs(logged_at DESC);
CREATE INDEX idx_daily_attendances_employee ON attendance.daily_attendances(employee_id, work_date DESC);
CREATE INDEX idx_daily_attendances_date_status ON attendance.daily_attendances(work_date, status);
CREATE INDEX idx_daily_attendances_outlet ON attendance.daily_attendances(outlet_id, work_date);
CREATE INDEX idx_leave_balances_employee ON attendance.leave_balances(employee_id, period_year);
CREATE INDEX idx_leave_requests_employee ON attendance.leave_requests(employee_id, status);
CREATE INDEX idx_leave_requests_period ON attendance.leave_requests(start_date, end_date);
CREATE INDEX idx_overtime_requests_employee ON attendance.overtime_requests(employee_id, status);
CREATE INDEX idx_overtime_logs_employee ON attendance.overtime_logs(employee_id, work_date);
CREATE INDEX idx_official_duties_employee ON attendance.official_duties(employee_id, status);
CREATE INDEX idx_monthly_summaries_employee ON attendance.monthly_attendance_summaries(employee_id, period);
CREATE INDEX idx_monthly_summaries_period ON attendance.monthly_attendance_summaries(period, is_locked);
CREATE INDEX idx_attendance_audit_logs_entity ON attendance.attendance_audit_logs(entity_type, entity_id, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_action_date ON attendance.attendance_audit_logs(action, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_actor ON attendance.attendance_audit_logs(actor_employee_id, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_employee ON attendance.attendance_audit_logs(employee_id, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_created ON attendance.attendance_audit_logs(created_at DESC);

-- Pulihkan FK payroll -> rekap bulanan (kolom UUID tidak berubah).
ALTER TABLE payroll.payroll_items
    ADD CONSTRAINT payroll_items_monthly_attendance_summary_id_fkey
    FOREIGN KEY (monthly_attendance_summary_id)
    REFERENCES attendance.monthly_attendance_summaries(id);

-- -----------------------------------------------------------------------------
-- 8. SEED PERMISSION IAM (IDEMPOTEN)
-- -----------------------------------------------------------------------------
-- Bersihkan kode permission legacy (sudah tidak dipakai modul attendance baru).
DELETE FROM iam.permissions WHERE code IN (
    'attendance:schedule:read',
    'attendance:schedule:create',
    'attendance:schedule:update',
    'attendance:clock:read',
    'attendance:clock:create',
    'attendance:clock:approve'
);

INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('attendance:self:clock',          'attendance', 'self',       'clock',          'Absensi Mandiri (Clock-In/Out)', 'Melakukan clock-in & clock-out berbasis GPS dan foto'),
    ('attendance:self:read',           'attendance', 'self',       'read',           'Lihat Kehadiran Pribadi',        'Melihat jadwal, kehadiran, dan kuota cuti pribadi'),
    ('attendance:leave:request',       'attendance', 'leave',      'request',        'Ajukan Cuti / Izin / Sakit',     'Mengajukan permohonan cuti, izin, atau sakit beserta lampiran'),
    ('attendance:correction:request',  'attendance', 'correction', 'request',        'Ajukan Koreksi Absensi',         'Mengajukan perbaikan data kehadiran (lupa clock-in/out)'),
    ('attendance:outlet:read',         'attendance', 'outlet',     'read',           'Pantau Kehadiran Cabang',        'Melihat rekap kehadiran karyawan pada cabang yang dikelola'),
    ('attendance:daily:edit_shift',    'attendance', 'daily',      'edit_shift',     'Ubah Shift di Rekap Harian',      'Mengubah shift karyawan langsung dari Summary Daily beserta rekalkulasi otomatis'),
    ('attendance:leave:approve',       'attendance', 'leave',      'approve',        'Setujui Cuti / Izin / Sakit',    'Menyetujui atau menolak pengajuan cuti, izin, dan sakit'),
    ('attendance:correction:approve',  'attendance', 'correction', 'approve',        'Setujui Koreksi Absensi',        'Menyetujui atau menolak koreksi data kehadiran'),
    ('attendance:master:manage',       'attendance', 'master',     'manage',         'Kelola Master Data Attendance',  'Mengelola master shift, pola shift, geofencing, kalender libur, dan jenis cuti'),
    ('attendance:roster:manage',       'attendance', 'roster',     'manage',         'Kelola Roster Kerja',            'Menyusun, mengubah, dan meng-generate roster kerja karyawan'),
    ('attendance:monthly:lock',        'attendance', 'monthly',    'lock',           'Kunci Rekap Payroll Bulanan',    'Mengunci atau membuka kembali rekap kehadiran bulanan'),
    ('attendance:monthly:read',        'attendance', 'monthly',    'read',           'Lihat Rekap Bulanan',            'Melihat matriks rekap kehadiran bulanan siap payroll'),
    ('attendance:audit:read',          'attendance', 'audit',      'read',           'Lihat Audit Attendance',         'Melihat jejak audit perubahan jadwal, shift, approval, dan penguncian periode')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Super Admin: seluruh permission attendance.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'SUPER_ADMIN' AND p.module = 'attendance'
ON CONFLICT DO NOTHING;

-- Kepala Cabang (OM): monitoring cabang, edit shift harian, approval cuti & koreksi.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
    'attendance:self:clock', 'attendance:self:read', 'attendance:leave:request',
    'attendance:correction:request', 'attendance:outlet:read', 'attendance:daily:edit_shift',
    'attendance:leave:approve', 'attendance:correction:approve', 'attendance:monthly:read'
  )
ON CONFLICT DO NOTHING;

-- Staf klinis (Dokter, Front Office, Kasir): self service.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('DOCTOR', 'FO', 'CASHIER')
  AND p.code IN (
    'attendance:self:clock', 'attendance:self:read',
    'attendance:leave:request', 'attendance:correction:request'
  )
ON CONFLICT DO NOTHING;

COMMIT;
