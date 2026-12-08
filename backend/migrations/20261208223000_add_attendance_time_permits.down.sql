-- =============================================================================
-- Down Migration : 20261208223000_add_attendance_time_permits.down.sql
-- =============================================================================

BEGIN;

-- 1. Hapus role_permissions & 2 permission IAM baru
DELETE FROM iam.role_permissions
WHERE permission_id IN (
    SELECT id FROM iam.permissions
    WHERE code IN ('attendance:permit:request', 'attendance:permit:approve')
);

DELETE FROM iam.permissions
WHERE code IN ('attendance:permit:request', 'attendance:permit:approve');

-- 2. Kembalikan CHECK constraint attendance_audit_logs ke daftar awal
DELETE FROM attendance.attendance_audit_logs
WHERE entity_type = 'ATTENDANCE_PERMIT';

ALTER TABLE attendance.attendance_audit_logs
    DROP CONSTRAINT IF EXISTS attendance_audit_logs_entity_type_check;

ALTER TABLE attendance.attendance_audit_logs
    ADD CONSTRAINT attendance_audit_logs_entity_type_check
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
    ));

-- 3. Hapus kolom tambahan pada Rekap Bulanan & Rekap Harian
ALTER TABLE attendance.monthly_attendance_summaries
    DROP COLUMN IF EXISTS total_time_permit_count,
    DROP COLUMN IF EXISTS total_excused_early_leave_minutes,
    DROP COLUMN IF EXISTS total_excused_late_minutes,
    DROP COLUMN IF EXISTS total_early_leave_minutes;

ALTER TABLE attendance.daily_attendances
    DROP COLUMN IF EXISTS early_leave_permit_id,
    DROP COLUMN IF EXISTS late_permit_id,
    DROP COLUMN IF EXISTS excused_early_leave_minutes,
    DROP COLUMN IF EXISTS excused_late_minutes;

-- 4. Hapus tabel attendance_permits
DROP TABLE IF EXISTS attendance.attendance_permits;

COMMIT;
