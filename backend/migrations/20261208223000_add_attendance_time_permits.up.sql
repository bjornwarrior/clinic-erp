-- =============================================================================
-- Migration : 20261208223000_add_attendance_time_permits.up.sql
-- Purpose   : Menambahkan fitur Izin Datang Terlambat (LATE_ARRIVAL) &
--             Izin Pulang Cepat (EARLY_LEAVE) pada modul Attendance beserta
--             kolom excused/unexcused di rekap harian & bulanan serta
--             2 permission IAM baru.
-- =============================================================================

BEGIN;

-- 1. Tabel Transaksi Izin Datang Terlambat & Izin Pulang Cepat (CORE -> UUID)
CREATE TABLE IF NOT EXISTS attendance.attendance_permits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    permit_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    permit_type VARCHAR(20) NOT NULL
        CHECK (permit_type IN ('LATE_ARRIVAL', 'EARLY_LEAVE')),
    permitted_time TIME NOT NULL,
    approved_minutes INT NOT NULL DEFAULT 0 CHECK (approved_minutes >= 0),
    reason TEXT NOT NULL,
    attachment_url TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    decided_by_employee_id UUID REFERENCES hr.employees(id),
    decided_at TIMESTAMPTZ,
    decision_note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Mencegah duplikasi pengajuan aktif (PENDING/APPROVED) untuk tipe & tanggal yang sama
CREATE UNIQUE INDEX IF NOT EXISTS uk_attendance_permit_active
    ON attendance.attendance_permits (employee_id, work_date, permit_type)
    WHERE status IN ('PENDING', 'APPROVED');

CREATE INDEX IF NOT EXISTS idx_attendance_permits_employee_date
    ON attendance.attendance_permits (employee_id, work_date DESC);

CREATE INDEX IF NOT EXISTS idx_attendance_permits_status
    ON attendance.attendance_permits (status, work_date DESC);

-- 2. Tambahan kolom menit terizin & FK izin pada Rekap Harian
ALTER TABLE attendance.daily_attendances
    ADD COLUMN IF NOT EXISTS excused_late_minutes INT NOT NULL DEFAULT 0 CHECK (excused_late_minutes >= 0),
    ADD COLUMN IF NOT EXISTS excused_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (excused_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS late_permit_id UUID REFERENCES attendance.attendance_permits(id),
    ADD COLUMN IF NOT EXISTS early_leave_permit_id UUID REFERENCES attendance.attendance_permits(id);

-- 3. Tambahan kolom agregat pulang cepat & izin waktu pada Rekap Bulanan (Siap-Payroll)
ALTER TABLE attendance.monthly_attendance_summaries
    ADD COLUMN IF NOT EXISTS total_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (total_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_excused_late_minutes INT NOT NULL DEFAULT 0 CHECK (total_excused_late_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_excused_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (total_excused_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_time_permit_count INT NOT NULL DEFAULT 0 CHECK (total_time_permit_count >= 0);

-- 4. Perbarui CHECK constraint entity_type pada attendance_audit_logs agar menerima ATTENDANCE_PERMIT
ALTER TABLE attendance.attendance_audit_logs
    DROP CONSTRAINT IF EXISTS attendance_audit_logs_entity_type_check;

ALTER TABLE attendance.attendance_audit_logs
    ADD CONSTRAINT attendance_audit_logs_entity_type_check
    CHECK (entity_type IN (
        'WORK_SCHEDULE',
        'DAILY_ATTENDANCE',
        'LEAVE_REQUEST',
        'ATTENDANCE_PERMIT',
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
    ));

-- 5. Seeding idempoten 2 permission IAM baru untuk izin terlambat / pulang cepat
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('attendance:permit:request', 'attendance', 'permit', 'request', 'Ajukan Izin Terlambat / Pulang Cepat', 'Mengajukan dan membatalkan permohonan izin datang terlambat atau pulang cepat'),
    ('attendance:permit:approve', 'attendance', 'permit', 'approve', 'Setujui Izin Terlambat / Pulang Cepat', 'Meninjau serta menyetujui atau menolak pengajuan izin datang terlambat atau pulang cepat')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Berikan attendance:permit:request kepada peran karyawan standar dan peran yang memiliki izin presensi pribadi
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code = 'attendance:permit:request'
WHERE r.code IN ('SUPER_ADMIN', 'HR_MGR', 'BRANCH_MGR', 'DOCTOR', 'FO', 'CASHIER', 'THERAPIST')
   OR EXISTS (
       SELECT 1
       FROM iam.role_permissions rp
       JOIN iam.permissions ep ON ep.id = rp.permission_id
       WHERE rp.role_id = r.id
         AND ep.code IN ('attendance:self:read', 'attendance:leave:request')
   )
ON CONFLICT DO NOTHING;

-- Berikan attendance:permit:approve kepada Super Admin, HR Manager, Outlet Manager, dan peran approver cuti
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code = 'attendance:permit:approve'
WHERE r.code IN ('SUPER_ADMIN', 'HR_MGR', 'BRANCH_MGR')
   OR EXISTS (
       SELECT 1
       FROM iam.role_permissions rp
       JOIN iam.permissions ep ON ep.id = rp.permission_id
       WHERE rp.role_id = r.id
         AND ep.code = 'attendance:leave:approve'
   )
ON CONFLICT DO NOTHING;

COMMIT;
