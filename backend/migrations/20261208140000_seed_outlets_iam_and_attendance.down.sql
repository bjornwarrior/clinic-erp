-- =============================================================================
-- Down Migration : 20261208140000_seed_outlets_iam_and_attendance
-- Menghapus SELURUH data yang disisipkan migrasi seed secara berurutan dari
-- tabel anak/audit -> transaksi attendance -> master attendance -> IAM ->
-- karyawan -> device -> outlet, sehingga rollback bersih tanpa melanggar FK.
-- Data outlet, karyawan, dan akun yang sudah ada sebelumnya TIDAK disentuh.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 18. AUDIT TRAIL ATTENDANCE
-- -----------------------------------------------------------------------------
DELETE FROM attendance.attendance_audit_logs
WHERE employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
   OR actor_employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
   OR outlet_id IN (
        SELECT id FROM master.outlets
        WHERE code IN ('OUT-JKT-01', 'OUT-JKT-02', 'OUT-BKS-01')
      )
   OR actor_user_id IN (
        SELECT id FROM iam.users WHERE username IN (
            'maya.anggraini', 'andini.prameswari', 'bagas.wicaksono', 'citra.halimah',
            'dwi.ramadhan', 'eka.suryani', 'farhan.maulana', 'gita.permata',
            'hendro.wibowo', 'indah.kusuma', 'joko.santoso', 'kartika.dewi', 'lukman.hakim'
        )
      );

-- -----------------------------------------------------------------------------
-- 17. REKAP BULANAN
-- -----------------------------------------------------------------------------
DELETE FROM attendance.monthly_attendance_summaries
WHERE period IN ('2026-11', '2026-12')
  AND employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

-- -----------------------------------------------------------------------------
-- 16. DINAS LUAR, LEMBUR, KOREKSI, TUKAR SHIFT
-- -----------------------------------------------------------------------------
DELETE FROM attendance.official_duties
WHERE duty_number LIKE 'OD-2026-1%';

DELETE FROM attendance.overtime_logs
WHERE overtime_request_id IN (
    SELECT id FROM attendance.overtime_requests WHERE overtime_number LIKE 'OT-2026-1%'
);

DELETE FROM attendance.overtime_requests
WHERE overtime_number LIKE 'OT-2026-1%';

DELETE FROM attendance.attendance_corrections
WHERE id IN (
    'aaaaaaaa-2026-4000-8000-000000000001',
    'aaaaaaaa-2026-4000-8000-000000000002',
    'aaaaaaaa-2026-4000-8000-000000000003',
    'aaaaaaaa-2026-4000-8000-000000000004',
    'aaaaaaaa-2026-4000-8000-000000000005'
);

DELETE FROM attendance.shift_swaps
WHERE id IN (
    'bbbbbbbb-2026-4000-8000-000000000001',
    'bbbbbbbb-2026-4000-8000-000000000002',
    'bbbbbbbb-2026-4000-8000-000000000003'
);

-- -----------------------------------------------------------------------------
-- 15. CUTI / IZIN / SAKIT & SALDO KUOTA
-- -----------------------------------------------------------------------------
DELETE FROM attendance.leave_approvals
WHERE leave_request_id IN (
    SELECT id FROM attendance.leave_requests WHERE leave_number LIKE 'LV-2026-1%'
);

DELETE FROM attendance.leave_requests
WHERE leave_number LIKE 'LV-2026-1%';

DELETE FROM attendance.leave_balances
WHERE period_year = 2026
  AND employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

-- -----------------------------------------------------------------------------
-- 14. REKAP HARIAN & LOG MENTAH GPS
-- -----------------------------------------------------------------------------
DELETE FROM attendance.daily_attendances
WHERE employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
  AND work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-31';

DELETE FROM attendance.attendance_logs
WHERE employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

-- -----------------------------------------------------------------------------
-- 13. ROSTER / JADWAL KERJA (November & Desember 2026)
-- -----------------------------------------------------------------------------
DELETE FROM attendance.work_schedules
WHERE work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-31'
  AND employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

-- -----------------------------------------------------------------------------
-- 12. MASTER ATTENDANCE YANG DISISIPKAN MIGRASI INI
-- -----------------------------------------------------------------------------
DELETE FROM attendance.work_locations
WHERE code IN ('WL-JKT-01', 'WL-JKT-02', 'WL-BKS-01');

DELETE FROM attendance.shifts
WHERE code IN ('SHIFT-PAGI', 'SHIFT-SIANG', 'SHIFT-FULL', 'SHIFT-DOKTER');

DELETE FROM attendance.shift_patterns
WHERE code IN ('PAT-5-2', 'PAT-6-1', 'PAT-ROTASI');

DELETE FROM attendance.leave_types
WHERE code IN ('CUTI-TAHUNAN', 'SAKIT-SURAT', 'IZIN-KHUSUS', 'IZIN-POTONG', 'CUTI-MELAHIRKAN');

-- Hanya hari libur baru yang ditambahkan migrasi ini.
DELETE FROM attendance.holiday_calendars
WHERE holiday_date = DATE '2026-12-24'
  AND name = 'Cuti Bersama Hari Raya Natal';

-- -----------------------------------------------------------------------------
-- 11. KARYAWAN SEED (konfigurasi & penempatan lebih dulu)
-- -----------------------------------------------------------------------------
DELETE FROM hr.employee_schedule_configs
WHERE employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

DELETE FROM hr.employee_assignments
WHERE employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

DELETE FROM hr.employees
WHERE employee_number IN (
    'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
    'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
    'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
);

-- -----------------------------------------------------------------------------
-- 10. AKUN IAM SEED, ROLE & PENUGASANNYA
-- -----------------------------------------------------------------------------
DELETE FROM iam.user_roles
WHERE user_id IN (
        SELECT id FROM iam.users WHERE username IN (
            'maya.anggraini', 'andini.prameswari', 'bagas.wicaksono', 'citra.halimah',
            'dwi.ramadhan', 'eka.suryani', 'farhan.maulana', 'gita.permata',
            'hendro.wibowo', 'indah.kusuma', 'joko.santoso', 'kartika.dewi', 'lukman.hakim'
        )
      )
   OR role_id IN (SELECT id FROM iam.roles WHERE code IN ('HR_MGR', 'THERAPIST'));

DELETE FROM iam.user_sessions
WHERE user_id IN (
        SELECT id FROM iam.users WHERE username IN (
            'maya.anggraini', 'andini.prameswari', 'bagas.wicaksono', 'citra.halimah',
            'dwi.ramadhan', 'eka.suryani', 'farhan.maulana', 'gita.permata',
            'hendro.wibowo', 'indah.kusuma', 'joko.santoso', 'kartika.dewi', 'lukman.hakim'
        )
      );

DELETE FROM iam.users
WHERE username IN (
    'maya.anggraini', 'andini.prameswari', 'bagas.wicaksono', 'citra.halimah',
    'dwi.ramadhan', 'eka.suryani', 'farhan.maulana', 'gita.permata',
    'hendro.wibowo', 'indah.kusuma', 'joko.santoso', 'kartika.dewi', 'lukman.hakim'
);

DELETE FROM iam.role_permissions
WHERE role_id IN (SELECT id FROM iam.roles WHERE code IN ('HR_MGR', 'THERAPIST'));

DELETE FROM iam.roles
WHERE code IN ('HR_MGR', 'THERAPIST');

-- -----------------------------------------------------------------------------
-- 9. DEVICE & OUTLET SEED
-- -----------------------------------------------------------------------------
DELETE FROM master.devices
WHERE device_code IN (
    'DEV-JKT01-FO01', 'POS-JKT01-01',
    'DEV-JKT02-FO01', 'POS-JKT02-01',
    'DEV-BKS01-FO01', 'POS-BKS01-01'
);

DELETE FROM master.outlets
WHERE code IN ('OUT-JKT-01', 'OUT-JKT-02', 'OUT-BKS-01');

COMMIT;
