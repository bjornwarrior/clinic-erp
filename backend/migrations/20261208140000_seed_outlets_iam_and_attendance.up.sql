-- =============================================================================
-- Migration : 20261208140000_seed_outlets_iam_and_attendance
-- Modul      : master.outlets, master.devices, hr.employees, iam.*
--              dan SELURUH 18 tabel skema attendance
-- Periode    : November 2026 (bulan lalu, terkunci) & Desember 2026 (bulan ini)
-- Sifat      : IDEMPOTEN (ON CONFLICT / NOT EXISTS) dan REVERSIBLE
-- Catatan    : Tidak ada logika bisnis baru di SQL. late_minutes, total_work_minutes,
--              status, serta agregat bulanan dihitung mengikuti rumus Go service
--              layer (LateMinutes, TotalWorkMinutes, AttendanceStatus) agar data
--              seed 100% konsisten dengan hasil rekalkulasi aplikasi.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER OUTLETS — 3 cabang klinik aktif (idempoten, outlet lama dipertahankan)
-- -----------------------------------------------------------------------------
INSERT INTO master.outlets (company_id, code, name, outlet_type, address, phone, email, timezone, is_headquarters, is_active)
SELECT c.id, v.code, v.name, 'CLINIC', v.address, v.phone, v.email, 'Asia/Jakarta', false, true
FROM master.companies c
CROSS JOIN (VALUES
    ('OUT-JKT-01', 'Glory Clinic Pusat Sudirman',
     'Jl. Jenderal Sudirman Kav. 21, Karet Semangat, Jakarta Pusat 12920',
     '021-57901234', 'sudirman@gloryclinic.local'),
    ('OUT-JKT-02', 'Glory Clinic Kemang',
     'Jl. Kemang Raya No. 8, Bangka, Jakarta Selatan 12730',
     '021-71902345', 'kemang@gloryclinic.local'),
    ('OUT-BKS-01', 'Glory Clinic Bekasi Summarecon',
     'Jl. Bulevar Summarecon Bekasi No. 12, Bekasi Utara 17142',
     '021-88905678', 'bekasi@gloryclinic.local')
) AS v(code, name, address, phone, email)
WHERE c.code = 'GLORY'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    outlet_type = EXCLUDED.outlet_type,
    address = EXCLUDED.address,
    phone = EXCLUDED.phone,
    email = EXCLUDED.email,
    timezone = EXCLUDED.timezone,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 2. MASTER DEVICES — tablet absensi front office + mesin kasir per cabang
-- -----------------------------------------------------------------------------
INSERT INTO master.devices (outlet_id, device_code, device_name, device_type, serial_number, is_active, last_seen_at)
SELECT o.id, v.device_code, v.device_name, v.device_type, v.serial_number, true,
       TIMESTAMPTZ '2026-12-08 08:05:00+07'
FROM master.outlets o
JOIN (VALUES
    ('OUT-JKT-01', 'DEV-JKT01-FO01', 'Tablet Absensi Front Office Sudirman', 'OTHER', 'SN-JKT01-FO01'),
    ('OUT-JKT-01', 'POS-JKT01-01',   'Mesin Kasir Sudirman',                  'POS',   'SN-JKT01-POS01'),
    ('OUT-JKT-02', 'DEV-JKT02-FO01', 'Tablet Absensi Front Office Kemang',    'OTHER', 'SN-JKT02-FO01'),
    ('OUT-JKT-02', 'POS-JKT02-01',   'Mesin Kasir Kemang',                    'POS',   'SN-JKT02-POS01'),
    ('OUT-BKS-01', 'DEV-BKS01-FO01', 'Tablet Absensi Front Office Bekasi',    'OTHER', 'SN-BKS01-FO01'),
    ('OUT-BKS-01', 'POS-BKS01-01',   'Mesin Kasir Bekasi Summarecon',         'POS',   'SN-BKS01-POS01')
) AS v(outlet_code, device_code, device_name, device_type, serial_number)
  ON v.outlet_code = o.code
ON CONFLICT (device_code) DO UPDATE SET
    outlet_id = EXCLUDED.outlet_id,
    device_name = EXCLUDED.device_name,
    device_type = EXCLUDED.device_type,
    serial_number = EXCLUDED.serial_number,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. KARYAWAN LINTAS CABANG (13 orang: HR + OM/Dokter/Terapis/Kasir per cabang)
-- -----------------------------------------------------------------------------
INSERT INTO hr.employees (
    id, employee_number, company_id, home_outlet_id, full_name, legal_name, nickname,
    birth_date, gender, marital_status, employment_status, joined_at, is_active,
    email, phone_number)
SELECT v.id::uuid, v.employee_number, c.id, o.id, v.full_name, v.full_name, v.nickname,
       v.birth_date::date, v.gender, v.marital_status, 'ACTIVE', v.joined_at::date, true,
       v.email, v.phone
FROM (VALUES
    -- Kantor Pusat / HR
    ('11111111-2026-4000-8000-000000000100', 'EMP-2026-100', 'HQ',
     'Maya Anggraini', 'Maya', '1990-04-12', 'FEMALE', 'MARRIED', '2022-01-10',
     'maya.anggraini@gloryclinic.local', '0812-1000-0100'),
    -- Cabang Sudirman
    ('11111111-2026-4000-8000-000000000101', 'EMP-2026-101', 'OUT-JKT-01',
     'Andini Prameswari', 'Andini', '1991-06-23', 'FEMALE', 'MARRIED', '2023-02-01',
     'andini.prameswari@gloryclinic.local', '0812-1000-0101'),
    ('11111111-2026-4000-8000-000000000102', 'EMP-2026-102', 'OUT-JKT-01',
     'dr. Bagas Wicaksono', 'Bagas', '1988-09-14', 'MALE', 'MARRIED', '2023-03-15',
     'bagas.wicaksono@gloryclinic.local', '0812-1000-0102'),
    ('11111111-2026-4000-8000-000000000103', 'EMP-2026-103', 'OUT-JKT-01',
     'Ns. Citra Halimah, S.Kep', 'Citra', '1994-01-30', 'FEMALE', 'SINGLE', '2024-01-08',
     'citra.halimah@gloryclinic.local', '0812-1000-0103'),
    ('11111111-2026-4000-8000-000000000104', 'EMP-2026-104', 'OUT-JKT-01',
     'Dwi Ramadhan', 'Dwi', '1997-11-05', 'MALE', 'SINGLE', '2024-07-01',
     'dwi.ramadhan@gloryclinic.local', '0812-1000-0104'),
    -- Cabang Kemang
    ('11111111-2026-4000-8000-000000000111', 'EMP-2026-111', 'OUT-JKT-02',
     'Eka Suryani', 'Eka', '1989-12-02', 'FEMALE', 'MARRIED', '2022-08-15',
     'eka.suryani@gloryclinic.local', '0812-1000-0111'),
    ('11111111-2026-4000-8000-000000000112', 'EMP-2026-112', 'OUT-JKT-02',
     'dr. Farhan Maulana', 'Farhan', '1987-03-19', 'MALE', 'MARRIED', '2023-05-02',
     'farhan.maulana@gloryclinic.local', '0812-1000-0112'),
    ('11111111-2026-4000-8000-000000000113', 'EMP-2026-113', 'OUT-JKT-02',
     'Gita Permata Sari', 'Gita', '1995-07-27', 'FEMALE', 'SINGLE', '2024-02-12',
     'gita.permata@gloryclinic.local', '0812-1000-0113'),
    ('11111111-2026-4000-8000-000000000114', 'EMP-2026-114', 'OUT-JKT-02',
     'Hendro Wibowo', 'Hendro', '1996-05-16', 'MALE', 'SINGLE', '2024-09-09',
     'hendro.wibowo@gloryclinic.local', '0812-1000-0114'),
    -- Cabang Bekasi Summarecon
    ('11111111-2026-4000-8000-000000000121', 'EMP-2026-121', 'OUT-BKS-01',
     'Indah Kusumaningrum', 'Indah', '1992-02-11', 'FEMALE', 'MARRIED', '2022-11-21',
     'indah.kusuma@gloryclinic.local', '0812-1000-0121'),
    ('11111111-2026-4000-8000-000000000122', 'EMP-2026-122', 'OUT-BKS-01',
     'dr. Joko Santoso', 'Joko', '1986-10-08', 'MALE', 'MARRIED', '2023-01-09',
     'joko.santoso@gloryclinic.local', '0812-1000-0122'),
    ('11111111-2026-4000-8000-000000000123', 'EMP-2026-123', 'OUT-BKS-01',
     'Kartika Dewi', 'Kartika', '1998-04-04', 'FEMALE', 'SINGLE', '2024-04-15',
     'kartika.dewi@gloryclinic.local', '0812-1000-0123'),
    ('11111111-2026-4000-8000-000000000124', 'EMP-2026-124', 'OUT-BKS-01',
     'Lukman Hakim', 'Lukman', '1997-08-22', 'MALE', 'SINGLE', '2024-10-01',
     'lukman.hakim@gloryclinic.local', '0812-1000-0124')
) AS v(id, employee_number, outlet_code, full_name, nickname, birth_date, gender,
       marital_status, joined_at, email, phone)
JOIN master.companies c ON c.code = 'GLORY'
JOIN master.outlets o ON o.code = v.outlet_code
ON CONFLICT (employee_number) DO UPDATE SET
    home_outlet_id = EXCLUDED.home_outlet_id,
    full_name = EXCLUDED.full_name,
    legal_name = EXCLUDED.legal_name,
    nickname = EXCLUDED.nickname,
    birth_date = EXCLUDED.birth_date,
    gender = EXCLUDED.gender,
    marital_status = EXCLUDED.marital_status,
    employment_status = 'ACTIVE',
    joined_at = EXCLUDED.joined_at,
    is_active = true,
    email = EXCLUDED.email,
    phone_number = EXCLUDED.phone_number,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3.1 Penempatan (1 primary aktif per karyawan) + konfigurasi pola jadwal
-- -----------------------------------------------------------------------------
INSERT INTO hr.employee_assignments (
    employee_id, outlet_id, is_primary, effective_from, is_active, job_level_id, position_id)
SELECT e.id, e.home_outlet_id, true, e.joined_at, true, jl.id, jp.id
FROM (VALUES
    ('EMP-2026-100', 'POS-HRM', 'LVL-MGR'),
    ('EMP-2026-101', 'POS-BM',  'LVL-MGR'),
    ('EMP-2026-102', 'POS-DOC', 'LVL-SR'),
    ('EMP-2026-103', 'POS-THR', 'LVL-SR'),
    ('EMP-2026-104', 'POS-CSH', 'LVL-JR'),
    ('EMP-2026-111', 'POS-BM',  'LVL-MGR'),
    ('EMP-2026-112', 'POS-DOC', 'LVL-SR'),
    ('EMP-2026-113', 'POS-THR', 'LVL-SR'),
    ('EMP-2026-114', 'POS-CSH', 'LVL-JR'),
    ('EMP-2026-121', 'POS-BM',  'LVL-MGR'),
    ('EMP-2026-122', 'POS-DOC', 'LVL-SR'),
    ('EMP-2026-123', 'POS-THR', 'LVL-SR'),
    ('EMP-2026-124', 'POS-CSH', 'LVL-JR')
) AS v(employee_number, position_code, level_code)
JOIN hr.employees e ON e.employee_number = v.employee_number
JOIN hr.job_positions jp ON jp.code = v.position_code
JOIN hr.job_levels jl ON jl.code = v.level_code
WHERE NOT EXISTS (
    SELECT 1 FROM hr.employee_assignments a
    WHERE a.employee_id = e.id AND a.is_primary = true AND a.is_active = true
);

INSERT INTO hr.employee_schedule_configs (
    employee_id, outlet_id, work_days_per_week, work_days, max_weekly_hours,
    default_start_time, default_end_time, is_flexible_shift, effective_from, is_active, notes)
SELECT e.id, e.home_outlet_id,
       CASE WHEN v.six_days THEN 6::smallint ELSE 5::smallint END,
       CASE WHEN v.six_days THEN ARRAY[1,2,3,4,5,6]::smallint[]
            ELSE ARRAY[1,2,3,4,5]::smallint[] END,
       CASE WHEN v.six_days THEN 48.00 ELSE 40.00 END,
       CASE WHEN v.six_days THEN '09:00'::time ELSE '08:00'::time END,
       CASE WHEN v.six_days THEN '17:00'::time ELSE '17:00'::time END,
       v.six_days,
       GREATEST(e.joined_at, DATE '2026-01-01'), true,
       'Pola jadwal seed modul attendance (Nov-Des 2026)'
FROM (VALUES
    ('EMP-2026-100', false),
    ('EMP-2026-101', false),
    ('EMP-2026-102', true),
    ('EMP-2026-103', true),
    ('EMP-2026-104', false),
    ('EMP-2026-111', false),
    ('EMP-2026-112', true),
    ('EMP-2026-113', true),
    ('EMP-2026-114', false),
    ('EMP-2026-121', false),
    ('EMP-2026-122', true),
    ('EMP-2026-123', true),
    ('EMP-2026-124', false)
) AS v(employee_number, six_days)
JOIN hr.employees e ON e.employee_number = v.employee_number
WHERE NOT EXISTS (
    SELECT 1 FROM hr.employee_schedule_configs c
    WHERE c.employee_id = e.id AND c.is_active = true
);

-- -----------------------------------------------------------------------------
-- 4. IAM — ROLE TAMBAHAN (HR Manager & Terapis / Perawat)
-- -----------------------------------------------------------------------------
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description) VALUES
    ('HR_MGR',    'HR Manager',          'GLOBAL', NULL, false, 'Mengelola seluruh data kehadiran lintas cabang, roster, master, penguncian periode, dan audit'),
    ('THERAPIST', 'Terapis / Perawat',   'SELF',   3,    false, 'Terapis estetika dan perawat klinik dengan akses self service kehadiran')
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    data_scope = EXCLUDED.data_scope,
    max_active_sessions = EXCLUDED.max_active_sessions,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 4.1 Permission modul attendance (idempoten, jaga kompatibilitas migrasi awal)
-- -----------------------------------------------------------------------------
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

-- Super Admin & HR Manager: seluruh permission attendance.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'HR_MGR') AND p.module = 'attendance'
ON CONFLICT DO NOTHING;

-- HR Manager juga perlu membaca direktori pengguna & role untuk halaman IAM.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'HR_MGR' AND p.code IN ('iam:user:read', 'iam:role:read')
ON CONFLICT DO NOTHING;

-- Outlet Manager: monitoring cabang, edit shift harian, approval cuti & koreksi.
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

-- Staf klinis (Dokter, Terapis/Perawat, Front Office, Kasir): self service.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('DOCTOR', 'FO', 'CASHIER', 'THERAPIST')
  AND p.code IN (
    'attendance:self:clock', 'attendance:self:read',
    'attendance:leave:request', 'attendance:correction:request'
  )
ON CONFLICT DO NOTHING;

-- -----------------------------------------------------------------------------
-- 4.2 Akun login karyawan (password standar uji: Glory@2026, bcrypt cost 10)
-- -----------------------------------------------------------------------------
INSERT INTO iam.users (username, email, phone, password_hash, full_name, is_active, must_change_password)
SELECT v.username, v.email, v.phone,
       '$2a$10$0T75Q.lv0zfHRdOU2kv26.YU.yd1X3D2lwbRCYePDRTmXMyOK6hMS',
       v.full_name, true, false
FROM (VALUES
    ('maya.anggraini',      'maya.anggraini@gloryclinic.local',      '0812-1000-0100', 'Maya Anggraini'),
    ('andini.prameswari',   'andini.prameswari@gloryclinic.local',   '0812-1000-0101', 'Andini Prameswari'),
    ('bagas.wicaksono',     'bagas.wicaksono@gloryclinic.local',     '0812-1000-0102', 'dr. Bagas Wicaksono'),
    ('citra.halimah',       'citra.halimah@gloryclinic.local',       '0812-1000-0103', 'Ns. Citra Halimah, S.Kep'),
    ('dwi.ramadhan',        'dwi.ramadhan@gloryclinic.local',        '0812-1000-0104', 'Dwi Ramadhan'),
    ('eka.suryani',         'eka.suryani@gloryclinic.local',         '0812-1000-0111', 'Eka Suryani'),
    ('farhan.maulana',      'farhan.maulana@gloryclinic.local',      '0812-1000-0112', 'dr. Farhan Maulana'),
    ('gita.permata',        'gita.permata@gloryclinic.local',        '0812-1000-0113', 'Gita Permata Sari'),
    ('hendro.wibowo',       'hendro.wibowo@gloryclinic.local',       '0812-1000-0114', 'Hendro Wibowo'),
    ('indah.kusuma',        'indah.kusuma@gloryclinic.local',        '0812-1000-0121', 'Indah Kusumaningrum'),
    ('joko.santoso',        'joko.santoso@gloryclinic.local',        '0812-1000-0122', 'dr. Joko Santoso'),
    ('kartika.dewi',        'kartika.dewi@gloryclinic.local',        '0812-1000-0123', 'Kartika Dewi'),
    ('lukman.hakim',        'lukman.hakim@gloryclinic.local',        '0812-1000-0124', 'Lukman Hakim')
) AS v(username, email, phone, full_name)
ON CONFLICT (username) DO UPDATE SET
    email = EXCLUDED.email,
    phone = EXCLUDED.phone,
    password_hash = EXCLUDED.password_hash,
    full_name = EXCLUDED.full_name,
    is_active = true,
    must_change_password = false,
    updated_at = CURRENT_TIMESTAMP;

-- Tautkan akun login ke data karyawan (sumber kebenaran: hr.employees.user_id).
UPDATE hr.employees e
SET user_id = u.id,
    updated_at = CURRENT_TIMESTAMP
FROM iam.users u
WHERE u.email = e.email
  AND e.employee_number IN (
    'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
    'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
    'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
  );

-- Penugasan role + cakupan outlet (NULL = global/HQ).
INSERT INTO iam.user_roles (user_id, role_id, outlet_id)
SELECT u.id, r.id, o.id
FROM (VALUES
    ('maya.anggraini', 'HR_MGR',    NULL),
    ('andini.prameswari', 'BRANCH_MGR', 'OUT-JKT-01'),
    ('bagas.wicaksono', 'DOCTOR',   'OUT-JKT-01'),
    ('citra.halimah',   'THERAPIST', 'OUT-JKT-01'),
    ('dwi.ramadhan',    'CASHIER',  'OUT-JKT-01'),
    ('eka.suryani',     'BRANCH_MGR', 'OUT-JKT-02'),
    ('farhan.maulana',  'DOCTOR',   'OUT-JKT-02'),
    ('gita.permata',    'THERAPIST', 'OUT-JKT-02'),
    ('hendro.wibowo',   'CASHIER',  'OUT-JKT-02'),
    ('indah.kusuma',    'BRANCH_MGR', 'OUT-BKS-01'),
    ('joko.santoso',    'DOCTOR',   'OUT-BKS-01'),
    ('kartika.dewi',    'THERAPIST', 'OUT-BKS-01'),
    ('lukman.hakim',    'CASHIER',  'OUT-BKS-01')
) AS v(username, role_code, outlet_code)
JOIN iam.users u ON u.username = v.username
JOIN iam.roles r ON r.code = v.role_code
LEFT JOIN master.outlets o ON o.code = v.outlet_code
ON CONFLICT DO NOTHING;

-- -----------------------------------------------------------------------------
-- 5. MASTER ATTENDANCE — shift, pola shift, geofencing, libur, jenis cuti
-- -----------------------------------------------------------------------------
INSERT INTO attendance.shifts (code, name, start_time, end_time, grace_minutes, break_start, break_end, is_overnight, is_active) VALUES
    ('SHIFT-PAGI',   'Shift Pagi Klinik',    '08:00', '16:00',  5, '12:00', '12:30', false, true),
    ('SHIFT-SIANG',  'Shift Siang Klinik',   '13:00', '21:00',  5, '17:00', '17:30', false, true),
    ('SHIFT-FULL',   'Shift Penuh (Office)', '09:00', '18:00', 10, '12:00', '13:00', false, true),
    ('SHIFT-DOKTER', 'Shift Dokter Estetika','10:00', '17:00', 10, '12:30', '13:00', false, true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    start_time = EXCLUDED.start_time,
    end_time = EXCLUDED.end_time,
    grace_minutes = EXCLUDED.grace_minutes,
    break_start = EXCLUDED.break_start,
    break_end = EXCLUDED.break_end,
    is_overnight = EXCLUDED.is_overnight,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO attendance.shift_patterns (code, name, pattern_days, description, is_active) VALUES
    ('PAT-5-2',   '5 Hari Kerja 2 Hari Libur', 7, 'Senin-Jumat bekerja, Sabtu-Minggu libur untuk tim administrasi & front office', true),
    ('PAT-6-1',   '6 Hari Kerja 1 Hari Libur', 7, 'Senin-Sabtu bekerja untuk dokter dan terapis mengikuti jam operasional klinik', true),
    ('PAT-ROTASI','Rotasi Pagi-Siang',         7, 'Rotasi shift pagi dan siang bergantian untuk terapis dan kasir', true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    pattern_days = EXCLUDED.pattern_days,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO attendance.work_locations (outlet_id, code, name, latitude, longitude, radius_meters, is_active)
SELECT o.id, v.code, v.name, v.latitude, v.longitude, 100, true
FROM master.outlets o
JOIN (VALUES
    ('OUT-JKT-01', 'WL-JKT-01', 'Glory Clinic Pusat Sudirman - Lobby Utama',      -6.2246000, 106.8227000),
    ('OUT-JKT-02', 'WL-JKT-02', 'Glory Clinic Kemang - Lantai 1',                 -6.2606000, 106.8135000),
    ('OUT-BKS-01', 'WL-BKS-01', 'Glory Clinic Bekasi Summarecon - Lantai 2',      -6.2249000, 107.0010000)
) AS v(outlet_code, code, name, latitude, longitude)
  ON v.outlet_code = o.code
ON CONFLICT (code) DO UPDATE SET
    outlet_id = EXCLUDED.outlet_id,
    name = EXCLUDED.name,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    radius_meters = EXCLUDED.radius_meters,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO attendance.holiday_calendars (holiday_date, name, is_national, is_cuti_bersama, year) VALUES
    ('2026-01-01', 'Tahun Baru Masehi',                    true,  false, 2026),
    ('2026-02-17', 'Tahun Baru Imlek',                     true,  false, 2026),
    ('2026-03-19', 'Hari Suci Nyepi',                      true,  false, 2026),
    ('2026-03-20', 'Idul Fitri 1447 H - Hari Pertama',     true,  false, 2026),
    ('2026-03-21', 'Idul Fitri 1447 H - Hari Kedua',       true,  false, 2026),
    ('2026-04-03', 'Wafat Isa Al Masih',                   true,  false, 2026),
    ('2026-05-01', 'Hari Buruh Internasional',             true,  false, 2026),
    ('2026-05-14', 'Kenaikan Isa Al Masih',                true,  false, 2026),
    ('2026-05-27', 'Idul Adha 1447 H',                     true,  false, 2026),
    ('2026-06-01', 'Hari Lahir Pancasila',                 true,  false, 2026),
    ('2026-06-16', 'Tahun Baru Islam 1448 H',              true,  false, 2026),
    ('2026-08-17', 'Hari Kemerdekaan Republik Indonesia',  true,  false, 2026),
    ('2026-08-25', 'Maulid Nabi Muhammad SAW',             true,  false, 2026),
    ('2026-12-24', 'Cuti Bersama Hari Raya Natal',         false, true,  2026),
    ('2026-12-25', 'Hari Raya Natal',                      true,  false, 2026),
    ('2026-12-31', 'Cuti Bersama Akhir Tahun',             false, true,  2026)
ON CONFLICT (holiday_date, name) DO UPDATE SET
    is_national = EXCLUDED.is_national,
    is_cuti_bersama = EXCLUDED.is_cuti_bersama,
    year = EXCLUDED.year;

INSERT INTO attendance.leave_types (code, name, is_paid, max_days_per_year, requires_attachment, is_active) VALUES
    ('CUTI-TAHUNAN',    'Cuti Tahunan',                               true,  12, false, true),
    ('SAKIT-SURAT',     'Sakit dengan Surat Keterangan Dokter',       true,  12, true,  true),
    ('IZIN-KHUSUS',     'Izin Keperluan Khusus',                      true,   3, false, true),
    ('IZIN-POTONG',     'Izin Potong Gaji (Tidak Berbayar)',          false, NULL, false, true),
    ('CUTI-MELAHIRKAN', 'Cuti Melahirkan',                            true,  90, true,  true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    is_paid = EXCLUDED.is_paid,
    max_days_per_year = EXCLUDED.max_days_per_year,
    requires_attachment = EXCLUDED.requires_attachment,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 6. ROSTER KERJA November 2026 & Desember 2026 (termasuk jadwal floating)
-- -----------------------------------------------------------------------------
WITH seeded AS (
    SELECT e.id AS employee_id,
           e.employee_number,
           e.home_outlet_id AS outlet_id,
           jp.code AS position_code
    FROM hr.employees e
    JOIN LATERAL (
        SELECT asg.position_id
        FROM hr.employee_assignments asg
        WHERE asg.employee_id = e.id AND asg.is_active = true
        ORDER BY asg.is_primary DESC, asg.effective_from DESC
        LIMIT 1
    ) asg ON true
    JOIN hr.job_positions jp ON jp.id = asg.position_id
    WHERE e.employee_number IN (
        'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
        'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
        'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
    )
),
calendar AS (
    SELECT d::date AS work_date, EXTRACT(DOW FROM d)::int AS dow
    FROM generate_series(DATE '2026-11-01', DATE '2026-12-31', INTERVAL '1 day') AS d
    WHERE NOT EXISTS (
        SELECT 1 FROM attendance.holiday_calendars h WHERE h.holiday_date = d::date
    )
),
floating AS (
    SELECT v.employee_number, v.work_date, o.id AS outlet_id
    FROM (VALUES
        ('EMP-2026-103', DATE '2026-12-15', 'OUT-JKT-02'),
        ('EMP-2026-103', DATE '2026-12-16', 'OUT-JKT-02'),
        ('EMP-2026-113', DATE '2026-11-24', 'OUT-JKT-01'),
        ('EMP-2026-123', DATE '2026-12-22', 'OUT-JKT-01')
    ) AS v(employee_number, work_date, outlet_code)
    JOIN master.outlets o ON o.code = v.outlet_code
)
INSERT INTO attendance.work_schedules (
    employee_id, outlet_id, shift_id, work_date, is_floating, source, status)
SELECT s.employee_id,
       COALESCE(f.outlet_id, s.outlet_id),
       sh.id,
       c.work_date,
       (f.outlet_id IS NOT NULL),
       'ROSTER',
       CASE WHEN c.work_date <= DATE '2026-12-08' THEN 'COMPLETED'
            WHEN c.work_date <= DATE '2026-12-15' THEN 'CONFIRMED'
            ELSE 'SCHEDULED' END
FROM seeded s
CROSS JOIN calendar c
LEFT JOIN floating f
       ON f.employee_number = s.employee_number AND f.work_date = c.work_date
JOIN attendance.shifts sh
  ON sh.code = CASE
        WHEN s.position_code = 'POS-DOC' THEN 'SHIFT-DOKTER'
        WHEN s.position_code IN ('POS-BM', 'POS-HRM') THEN 'SHIFT-FULL'
        WHEN (EXTRACT(DAY FROM c.work_date)::int % 2) = 0 THEN 'SHIFT-PAGI'
        ELSE 'SHIFT-SIANG'
     END
WHERE (s.position_code IN ('POS-BM', 'POS-CSH', 'POS-HRM') AND c.dow BETWEEN 1 AND 5)
   OR (s.position_code IN ('POS-DOC', 'POS-THR', 'POS-NRS'))
ON CONFLICT (employee_id, work_date, shift_id) DO UPDATE SET
    outlet_id = EXCLUDED.outlet_id,
    is_floating = EXCLUDED.is_floating,
    source = EXCLUDED.source,
    status = EXCLUDED.status,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 7. CUTI / IZIN / SAKIT — November (TAKEN) & Desember (APPROVED/PENDING/REJECTED)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.leave_requests (
    leave_number, employee_id, leave_type_id, start_date, end_date, days_requested,
    reason, attachment_url, status, created_at, updated_at)
SELECT v.leave_number, e.id, lt.id, v.start_date, v.end_date, v.days,
       v.reason, v.attachment_url, v.status, v.created_at::timestamptz, v.updated_at::timestamptz
FROM (VALUES
    ('LV-2026-1001', 'EMP-2026-102', 'CUTI-TAHUNAN', DATE '2026-11-09', DATE '2026-11-10', 2.0,
     'Acara keluarga di luar kota yang sudah direncanakan', NULL, 'TAKEN',
     '2026-10-28 09:12:00+07', '2026-11-11 08:30:00+07'),
    ('LV-2026-1002', 'EMP-2026-113', 'SAKIT-SURAT', DATE '2026-11-16', DATE '2026-11-16', 1.0,
     'Demam dan nyeri tenggorokan, disertai surat keterangan dokter', '/uploads/attendance/attachments/surat-dokter-gita-20261116.pdf', 'TAKEN',
     '2026-11-16 07:05:00+07', '2026-11-17 09:00:00+07'),
    ('LV-2026-1003', 'EMP-2026-124', 'CUTI-TAHUNAN', DATE '2026-12-14', DATE '2026-12-15', 2.0,
     'Mengurus administrasi pernikahan keluarga', NULL, 'APPROVED',
     '2026-12-02 10:20:00+07', '2026-12-03 09:15:00+07'),
    ('LV-2026-1004', 'EMP-2026-103', 'CUTI-TAHUNAN', DATE '2026-12-21', DATE '2026-12-23', 3.0,
     'Liburan akhir tahun bersama keluarga', NULL, 'PENDING',
     '2026-12-05 13:40:00+07', '2026-12-05 13:40:00+07'),
    ('LV-2026-1005', 'EMP-2026-112', 'IZIN-POTONG', DATE '2026-12-10', DATE '2026-12-10', 1.0,
     'Keperluan pribadi mendadak di luar kota', NULL, 'REJECTED',
     '2026-12-04 16:10:00+07', '2026-12-05 10:05:00+07'),
    ('LV-2026-1006', 'EMP-2026-114', 'IZIN-KHUSUS', DATE '2026-11-23', DATE '2026-11-23', 1.0,
     'Mengurus dokumen kependudukan di kelurahan', NULL, 'TAKEN',
     '2026-11-19 11:25:00+07', '2026-11-24 08:45:00+07'),
    ('LV-2026-1007', 'EMP-2026-123', 'CUTI-TAHUNAN', DATE '2026-12-28', DATE '2026-12-30', 3.0,
     'Menghadiri acara keluarga di luar kota', NULL, 'PENDING',
     '2026-12-06 09:30:00+07', '2026-12-06 09:30:00+07')
) AS v(leave_number, employee_number, type_code, start_date, end_date, days, reason,
       attachment_url, status, created_at, updated_at)
JOIN hr.employees e ON e.employee_number = v.employee_number
JOIN attendance.leave_types lt ON lt.code = v.type_code
ON CONFLICT (leave_number) DO UPDATE SET
    employee_id = EXCLUDED.employee_id,
    leave_type_id = EXCLUDED.leave_type_id,
    start_date = EXCLUDED.start_date,
    end_date = EXCLUDED.end_date,
    days_requested = EXCLUDED.days_requested,
    reason = EXCLUDED.reason,
    attachment_url = EXCLUDED.attachment_url,
    status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at;

INSERT INTO attendance.leave_approvals (
    leave_request_id, approver_employee_id, approval_level, decision, note, decided_at)
SELECT lr.id, ap.id, 1, v.decision, v.note, v.decided_at::timestamptz
FROM (VALUES
    ('LV-2026-1001', 'EMP-2026-101', 'APPROVED', 'Disetujui, pastikan serah terima pasien sudah lengkap.', '2026-11-02 10:00:00+07'),
    ('LV-2026-1002', 'EMP-2026-111', 'APPROVED', 'Disetujui dengan surat keterangan dokter terlampir.', '2026-11-16 08:15:00+07'),
    ('LV-2026-1003', 'EMP-2026-121', 'APPROVED', 'Disetujui, jadwal kasir pengganti sudah diatur.', '2026-12-03 09:00:00+07'),
    ('LV-2026-1005', 'EMP-2026-111', 'REJECTED', 'Ditolak karena bertepatan dengan jadwal tindakan pasien VIP.', '2026-12-05 10:00:00+07'),
    ('LV-2026-1006', 'EMP-2026-111', 'APPROVED', 'Disetujui, izin keperluan khusus maksimal 3 hari per tahun.', '2026-11-20 09:30:00+07')
) AS v(leave_number, approver_number, decision, note, decided_at)
JOIN attendance.leave_requests lr ON lr.leave_number = v.leave_number
JOIN hr.employees ap ON ap.employee_number = v.approver_number
ON CONFLICT (leave_request_id, approval_level) DO UPDATE SET
    approver_employee_id = EXCLUDED.approver_employee_id,
    decision = EXCLUDED.decision,
    note = EXCLUDED.note,
    decided_at = EXCLUDED.decided_at;

-- -----------------------------------------------------------------------------
-- 8. LEMBUR (SPKL) — November & Desember 2026 + realisasi terverifikasi
-- -----------------------------------------------------------------------------
INSERT INTO attendance.overtime_requests (
    overtime_number, employee_id, work_date, requested_minutes, reason,
    approved_by_employee_id, status, created_at, updated_at)
SELECT v.overtime_number, e.id, v.work_date, v.requested_minutes, v.reason,
       ap.id, v.status, v.created_at::timestamptz, v.updated_at::timestamptz
FROM (VALUES
    ('OT-2026-1101', 'EMP-2026-103', DATE '2026-11-18', 120,
     'Penyelesaian laporan tindakan dan sterilisasi alat treatment', 'EMP-2026-101', 'APPROVED',
     '2026-11-16 14:00:00+07', '2026-11-17 09:10:00+07'),
    ('OT-2026-1102', 'EMP-2026-112', DATE '2026-11-25', 90,
     'Konsultasi tambahan pasien pasca tindakan laser', 'EMP-2026-111', 'APPROVED',
     '2026-11-23 16:30:00+07', '2026-11-24 08:50:00+07'),
    ('OT-2026-1201', 'EMP-2026-113', DATE '2026-12-03', 60,
     'Stock opname bahan treatment dan inventaris ruang tindakan', 'EMP-2026-111', 'APPROVED',
     '2026-12-02 15:00:00+07', '2026-12-02 16:20:00+07'),
    ('OT-2026-1202', 'EMP-2026-121', DATE '2026-12-19', 120,
     'Closing laporan keuangan cabang akhir periode', 'EMP-2026-100', 'PENDING',
     '2026-12-07 17:30:00+07', '2026-12-07 17:30:00+07'),
    ('OT-2026-1203', 'EMP-2026-102', DATE '2026-12-07', 120,
     'Tindakan lanjutan pasien VIP di luar jam praktik', 'EMP-2026-101', 'APPROVED',
     '2026-12-06 18:10:00+07', '2026-12-07 08:40:00+07')
) AS v(overtime_number, employee_number, work_date, requested_minutes, reason,
       approver_number, status, created_at, updated_at)
JOIN hr.employees e ON e.employee_number = v.employee_number
LEFT JOIN hr.employees ap ON ap.employee_number = v.approver_number
ON CONFLICT (overtime_number) DO UPDATE SET
    employee_id = EXCLUDED.employee_id,
    work_date = EXCLUDED.work_date,
    requested_minutes = EXCLUDED.requested_minutes,
    reason = EXCLUDED.reason,
    approved_by_employee_id = EXCLUDED.approved_by_employee_id,
    status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at;

INSERT INTO attendance.overtime_logs (
    overtime_request_id, employee_id, work_date, start_time, end_time,
    actual_minutes, multiplier, is_verified, verified_by_employee_id)
SELECT r.id, r.employee_id, r.work_date,
       ((ws.work_date + sh.end_time) AT TIME ZONE 'Asia/Jakarta'),
       ((ws.work_date + sh.end_time + make_interval(mins => v.actual_minutes)) AT TIME ZONE 'Asia/Jakarta'),
       v.actual_minutes, 1.5, true, ap.id
FROM (VALUES
    ('OT-2026-1101', 120, 'EMP-2026-101'),
    ('OT-2026-1102', 90,  'EMP-2026-111'),
    ('OT-2026-1201', 60,  'EMP-2026-111'),
    ('OT-2026-1203', 120, 'EMP-2026-101')
) AS v(overtime_number, actual_minutes, verifier_number)
JOIN attendance.overtime_requests r ON r.overtime_number = v.overtime_number
JOIN attendance.work_schedules ws
  ON ws.employee_id = r.employee_id AND ws.work_date = r.work_date
JOIN attendance.shifts sh ON sh.id = ws.shift_id
JOIN hr.employees ap ON ap.employee_number = v.verifier_number
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.overtime_logs ol
    WHERE ol.overtime_request_id = r.id AND ol.work_date = r.work_date
);

-- -----------------------------------------------------------------------------
-- 9. DINAS LUAR / PERBANTUAN ANTAR-CABANG
-- -----------------------------------------------------------------------------
INSERT INTO attendance.official_duties (
    duty_number, employee_id, target_outlet_id, start_date, end_date, reason,
    assignment_letter_no, status, approved_by_employee_id, approved_at, created_at, updated_at)
SELECT v.duty_number, e.id, o.id, v.start_date, v.end_date, v.reason,
       v.assignment_letter_no, v.status, ap.id, v.approved_at::timestamptz,
       v.created_at::timestamptz, v.updated_at::timestamptz
FROM (VALUES
    ('OD-2026-1001', 'EMP-2026-103', 'OUT-JKT-02', DATE '2026-11-23', DATE '2026-11-24',
     'Perbantuan terapis senior untuk program treatment baru cabang Kemang',
     'SK-DIR/2026/11/0231', 'COMPLETED', 'EMP-2026-101', '2026-11-18 13:00:00+07',
     '2026-11-17 10:15:00+07', '2026-11-25 09:00:00+07'),
    ('OD-2026-1002', 'EMP-2026-124', 'OUT-JKT-01', DATE '2026-12-02', DATE '2026-12-03',
     'Perbantuan kasir selama audit kas cabang Sudirman',
     'SK-DIR/2026/12/0312', 'APPROVED', 'EMP-2026-121', '2026-11-29 11:00:00+07',
     '2026-11-28 14:20:00+07', '2026-11-29 11:00:00+07'),
    ('OD-2026-1003', 'EMP-2026-112', 'OUT-BKS-01', DATE '2026-12-21', DATE '2026-12-22',
     'Pendampingan dokter baru cabang Bekasi Summarecon',
     'SK-DIR/2026/12/0327', 'PENDING', NULL, NULL,
     '2026-12-07 15:45:00+07', '2026-12-07 15:45:00+07')
) AS v(duty_number, employee_number, target_outlet_code, start_date, end_date, reason,
       assignment_letter_no, status, approver_number, approved_at, created_at, updated_at)
JOIN hr.employees e ON e.employee_number = v.employee_number
JOIN master.outlets o ON o.code = v.target_outlet_code
LEFT JOIN hr.employees ap ON ap.employee_number = v.approver_number
ON CONFLICT (duty_number) DO UPDATE SET
    employee_id = EXCLUDED.employee_id,
    target_outlet_id = EXCLUDED.target_outlet_id,
    start_date = EXCLUDED.start_date,
    end_date = EXCLUDED.end_date,
    reason = EXCLUDED.reason,
    assignment_letter_no = EXCLUDED.assignment_letter_no,
    status = EXCLUDED.status,
    approved_by_employee_id = EXCLUDED.approved_by_employee_id,
    approved_at = EXCLUDED.approved_at,
    updated_at = EXCLUDED.updated_at;

-- -----------------------------------------------------------------------------
-- 10. REKAP HARIAN (100% sinkron dengan roster, cuti, dinas luar, dan lembur)
-- -----------------------------------------------------------------------------
WITH seeded AS (
    SELECT id, employee_number FROM hr.employees
    WHERE employee_number IN (
        'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
        'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
        'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
    )
),
leave_days AS (
    SELECT lr.employee_id, gs::date AS work_date
    FROM attendance.leave_requests lr
    CROSS JOIN LATERAL generate_series(
        lr.start_date::timestamp, lr.end_date::timestamp, INTERVAL '1 day') AS gs
    WHERE lr.leave_number LIKE 'LV-2026-1%' AND lr.status IN ('APPROVED', 'TAKEN')
),
duty_days AS (
    SELECT od.employee_id, gs::date AS work_date
    FROM attendance.official_duties od
    CROSS JOIN LATERAL generate_series(
        od.start_date::timestamp, od.end_date::timestamp, INTERVAL '1 day') AS gs
    WHERE od.duty_number LIKE 'OD-2026-1%' AND od.status IN ('APPROVED', 'COMPLETED')
),
overtime AS (
    SELECT r.employee_id, r.work_date, SUM(ol.actual_minutes)::int AS minutes
    FROM attendance.overtime_logs ol
    JOIN attendance.overtime_requests r ON r.id = ol.overtime_request_id
    WHERE r.overtime_number LIKE 'OT-2026-1%' AND r.status = 'APPROVED'
    GROUP BY r.employee_id, r.work_date
),
forgot_clock_out AS (
    SELECT e.id AS employee_id, v.work_date
    FROM (VALUES
        ('EMP-2026-112', DATE '2026-11-18'),
        ('EMP-2026-114', DATE '2026-11-12')
    ) AS v(employee_number, work_date)
    JOIN hr.employees e ON e.employee_number = v.employee_number
),
plan AS (
    SELECT ws.id AS schedule_id,
           ws.employee_id,
           ws.outlet_id,
           ws.shift_id,
           ws.work_date,
           sh.start_time,
           sh.end_time,
           abs(hashtext(ws.employee_id::text || ws.work_date::text)::bigint) AS h,
           (ld.work_date IS NOT NULL) AS on_leave,
           (dd.work_date IS NOT NULL) AS on_duty,
           COALESCE(ot.minutes, 0) AS overtime_minutes,
           (fo.work_date IS NOT NULL) AS forgot_clock_out
    FROM attendance.work_schedules ws
    JOIN seeded s ON s.id = ws.employee_id
    JOIN attendance.shifts sh ON sh.id = ws.shift_id
    LEFT JOIN leave_days ld ON ld.employee_id = ws.employee_id AND ld.work_date = ws.work_date
    LEFT JOIN duty_days dd ON dd.employee_id = ws.employee_id AND dd.work_date = ws.work_date
    LEFT JOIN overtime ot ON ot.employee_id = ws.employee_id AND ot.work_date = ws.work_date
    LEFT JOIN forgot_clock_out fo ON fo.employee_id = ws.employee_id AND fo.work_date = ws.work_date
    WHERE ws.work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-08'
      AND ws.status = 'COMPLETED'
),
scoped AS (
    SELECT p.*,
           (p.h % 29 = 0 AND NOT p.on_leave AND NOT p.on_duty) AS is_absent,
           CASE WHEN p.on_leave OR p.on_duty OR p.h % 29 = 0 THEN 0
                WHEN p.h % 11 = 0 THEN (12 + (p.h % 19))::int
                ELSE 0 END AS late_minutes,
           CASE WHEN p.forgot_clock_out OR p.overtime_minutes > 0 THEN 0
                ELSE (p.h % 6)::int END AS out_extra
    FROM plan p
),
timed AS (
    SELECT s.*,
           ((s.work_date + s.start_time + make_interval(mins => s.late_minutes)) AT TIME ZONE 'Asia/Jakarta') AS clock_in_at,
           ((s.work_date + s.end_time + make_interval(mins => s.out_extra + s.overtime_minutes)) AT TIME ZONE 'Asia/Jakarta') AS clock_out_at
    FROM scoped s
)
INSERT INTO attendance.daily_attendances (
    id, employee_id, work_date, schedule_id, shift_id, outlet_id,
    clock_in_at, clock_out_at, work_location_id, total_work_minutes,
    late_minutes, early_leave_minutes, overtime_minutes, status,
    is_verified, verified_by_employee_id, verified_at, created_at, updated_at)
SELECT (md5('attendance-daily-' || t.employee_id::text || t.work_date::text))::uuid,
       t.employee_id,
       t.work_date,
       t.schedule_id,
       t.shift_id,
       t.outlet_id,
       CASE WHEN t.is_absent OR t.on_leave OR t.on_duty THEN NULL ELSE t.clock_in_at END,
       CASE WHEN t.is_absent OR t.on_leave OR t.on_duty OR t.forgot_clock_out THEN NULL ELSE t.clock_out_at END,
       (SELECT wl.id FROM attendance.work_locations wl
        WHERE wl.outlet_id = t.outlet_id ORDER BY wl.id LIMIT 1),
       CASE WHEN t.is_absent OR t.on_leave OR t.on_duty OR t.forgot_clock_out THEN NULL
            ELSE (EXTRACT(EPOCH FROM (t.clock_out_at - t.clock_in_at)) / 60)::int END,
       t.late_minutes,
       0,
       CASE WHEN t.is_absent OR t.on_leave OR t.on_duty THEN 0 ELSE t.overtime_minutes END,
       CASE WHEN t.on_leave THEN 'ON_LEAVE'
            WHEN t.on_duty THEN 'OFFICIAL_DUTY'
            WHEN t.is_absent THEN 'ABSENT'
            WHEN t.late_minutes > 0 THEN 'LATE'
            ELSE 'PRESENT' END,
       CASE WHEN t.work_date < DATE '2026-12-01' THEN true ELSE (t.h % 3 <> 0) END,
       CASE WHEN t.work_date < DATE '2026-12-01' OR t.h % 3 <> 0 THEN (
            SELECT asg.employee_id
            FROM hr.employee_assignments asg
            JOIN hr.job_positions jp ON jp.id = asg.position_id
            WHERE asg.outlet_id = t.outlet_id AND asg.is_active = true AND jp.code = 'POS-BM'
            ORDER BY asg.effective_from
            LIMIT 1) ELSE NULL END,
       CASE WHEN t.work_date < DATE '2026-12-01' OR t.h % 3 <> 0
            THEN ((t.work_date + 1) + time '10:00') AT TIME ZONE 'Asia/Jakarta'
            ELSE NULL END,
       CURRENT_TIMESTAMP,
       CURRENT_TIMESTAMP
FROM timed t
ON CONFLICT (employee_id, work_date) DO UPDATE SET
    schedule_id = EXCLUDED.schedule_id,
    shift_id = EXCLUDED.shift_id,
    outlet_id = EXCLUDED.outlet_id,
    clock_in_at = EXCLUDED.clock_in_at,
    clock_out_at = EXCLUDED.clock_out_at,
    work_location_id = EXCLUDED.work_location_id,
    total_work_minutes = EXCLUDED.total_work_minutes,
    late_minutes = EXCLUDED.late_minutes,
    early_leave_minutes = EXCLUDED.early_leave_minutes,
    overtime_minutes = EXCLUDED.overtime_minutes,
    status = EXCLUDED.status,
    is_verified = EXCLUDED.is_verified,
    verified_by_employee_id = EXCLUDED.verified_by_employee_id,
    verified_at = EXCLUDED.verified_at,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 10.1 LOG MENTAH GPS — pasangan CLOCK_IN/CLOCK_OUT untuk setiap hari hadir
-- -----------------------------------------------------------------------------
INSERT INTO attendance.attendance_logs (
    id, employee_id, outlet_id, work_location_id, log_type, logged_at,
    latitude, longitude, distance_meters, photo_url, device_id,
    is_within_geofence, raw_payload)
SELECT (md5('attendance-log-' || x.log_type || '-' || d.employee_id::text || d.work_date::text))::uuid,
       d.employee_id,
       d.outlet_id,
       d.work_location_id,
       x.log_type,
       x.logged_at,
       wl.latitude + CASE WHEN geo.outside THEN 0.0093000 ELSE 0.0000700 END,
       wl.longitude + CASE WHEN geo.outside THEN 0.0061000 ELSE 0.0000400 END,
       CASE WHEN geo.outside THEN 1215.60 ELSE 18.50 + (geo.h % 55) END,
       NULL,
       (SELECT dv.id FROM master.devices dv
        WHERE dv.outlet_id = d.outlet_id ORDER BY dv.id LIMIT 1),
       NOT geo.outside,
       jsonb_build_object(
           'source', 'WEB_CLOCK',
           'channel', 'FRONT_OFFICE_TABLET',
           'work_date', d.work_date,
           'geofence_radius_meters', 100)
FROM attendance.daily_attendances d
JOIN attendance.work_locations wl ON wl.id = d.work_location_id
CROSS JOIN LATERAL (
    SELECT abs(hashtext(d.employee_id::text || d.work_date::text)::bigint) AS h
) AS g
CROSS JOIN LATERAL (
    SELECT g.h AS h, (g.h % 37 = 0) AS outside
) AS geo
CROSS JOIN LATERAL (VALUES
    ('CLOCK_IN',  d.clock_in_at),
    ('CLOCK_OUT', d.clock_out_at)
) AS x(log_type, logged_at)
WHERE d.employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
  AND d.work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-08'
  AND d.status IN ('PRESENT', 'LATE')
  AND x.logged_at IS NOT NULL
ON CONFLICT (id) DO UPDATE SET
    logged_at = EXCLUDED.logged_at,
    outlet_id = EXCLUDED.outlet_id,
    work_location_id = EXCLUDED.work_location_id,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    distance_meters = EXCLUDED.distance_meters,
    device_id = EXCLUDED.device_id,
    is_within_geofence = EXCLUDED.is_within_geofence,
    raw_payload = EXCLUDED.raw_payload;

-- Tautkan rekap harian ke log mentah yang baru dibuat.
UPDATE attendance.daily_attendances d
SET clock_in_log_id = (md5('attendance-log-CLOCK_IN-' || d.employee_id::text || d.work_date::text))::uuid,
    clock_out_log_id = CASE WHEN d.clock_out_at IS NULL THEN NULL
                            ELSE (md5('attendance-log-CLOCK_OUT-' || d.employee_id::text || d.work_date::text))::uuid END,
    updated_at = CURRENT_TIMESTAMP
WHERE d.employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
  AND d.work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-08'
  AND d.status IN ('PRESENT', 'LATE')
  AND d.clock_in_at IS NOT NULL;

-- -----------------------------------------------------------------------------
-- 11. KOREKSI ABSENSI (APPROVED November, PENDING & REJECTED Desember)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.attendance_corrections (
    id, employee_id, daily_attendance_id, correction_type, requested_at,
    proposed_clock_in_at, proposed_clock_out_at, reason, status,
    reviewed_by_employee_id, reviewed_at, review_note, created_at, updated_at)
SELECT v.id::uuid, e.id, d.id, v.correction_type, v.requested_at::timestamptz,
       CASE WHEN v.proposed_in IS NULL THEN NULL
            ELSE ((v.work_date + v.proposed_in::time) AT TIME ZONE 'Asia/Jakarta') END,
       CASE WHEN v.proposed_out IS NULL THEN NULL
            ELSE ((v.work_date + v.proposed_out::time) AT TIME ZONE 'Asia/Jakarta') END,
       v.reason, v.status, rv.id,
       CASE WHEN v.reviewed_at IS NULL THEN NULL ELSE v.reviewed_at::timestamptz END,
       v.review_note, v.requested_at::timestamptz, v.requested_at::timestamptz
FROM (VALUES
    ('aaaaaaaa-2026-4000-8000-000000000001', 'EMP-2026-112', DATE '2026-11-18', 'FORGOT_CLOCK',
     NULL, '17:00', 'Lupa melakukan clock-out karena mendampingi pasien terakhir', 'APPROVED',
     'EMP-2026-111', '2026-11-19 09:10:00+07', 'Diverifikasi melalui rekaman CCTV ruang tindakan',
     '2026-11-19 07:45:00+07'),
    ('aaaaaaaa-2026-4000-8000-000000000002', 'EMP-2026-114', DATE '2026-11-12', 'CLOCK_OUT',
     NULL, '21:05', 'Mesin absensi front office restart saat jam pulang', 'APPROVED',
     'EMP-2026-111', '2026-11-13 08:40:00+07', 'Disesuaikan dengan log perangkat kasir',
     '2026-11-13 07:20:00+07'),
    ('aaaaaaaa-2026-4000-8000-000000000003', 'EMP-2026-102', DATE '2026-12-04', 'WRONG_LOCATION',
     '10:15', '17:10', 'Clock-in tercatat di luar radius karena GPS ponsel tidak akurat', 'PENDING',
     NULL, NULL, NULL, '2026-12-05 08:05:00+07'),
    ('aaaaaaaa-2026-4000-8000-000000000004', 'EMP-2026-104', DATE '2026-12-02', 'CLOCK_IN',
     '08:00', NULL, 'Ingin menyesuaikan jam masuk karena antrean pasien pagi', 'REJECTED',
     'EMP-2026-101', '2026-12-03 09:25:00+07', 'Ditolak, jam masuk sudah sesuai log perangkat',
     '2026-12-02 16:40:00+07'),
    ('aaaaaaaa-2026-4000-8000-000000000005', 'EMP-2026-123', DATE '2026-12-07', 'OTHER',
     NULL, NULL, 'Perlu penyesuaian status kehadiran karena pendampingan pasien di luar ruang', 'PENDING',
     NULL, NULL, NULL, '2026-12-08 07:55:00+07')
) AS v(id, employee_number, work_date, correction_type, proposed_in, proposed_out,
       reason, status, reviewer_number, reviewed_at, review_note, requested_at)
JOIN hr.employees e ON e.employee_number = v.employee_number
JOIN attendance.daily_attendances d ON d.employee_id = e.id AND d.work_date = v.work_date
LEFT JOIN hr.employees rv ON rv.employee_number = v.reviewer_number
ON CONFLICT (id) DO UPDATE SET
    daily_attendance_id = EXCLUDED.daily_attendance_id,
    correction_type = EXCLUDED.correction_type,
    proposed_clock_in_at = EXCLUDED.proposed_clock_in_at,
    proposed_clock_out_at = EXCLUDED.proposed_clock_out_at,
    reason = EXCLUDED.reason,
    status = EXCLUDED.status,
    reviewed_by_employee_id = EXCLUDED.reviewed_by_employee_id,
    reviewed_at = EXCLUDED.reviewed_at,
    review_note = EXCLUDED.review_note,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 12. TUKAR SHIFT (APPROVED November, PENDING & REJECTED Desember)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.shift_swaps (
    id, requester_employee_id, target_employee_id, schedule_id, reason, status,
    approved_by_employee_id, approved_at, created_at, updated_at)
SELECT v.id::uuid, req.id, tgt.id, ws.id, v.reason, v.status, ap.id,
       CASE WHEN v.approved_at IS NULL THEN NULL ELSE v.approved_at::timestamptz END,
       v.created_at::timestamptz, v.created_at::timestamptz
FROM (VALUES
    ('bbbbbbbb-2026-4000-8000-000000000001', 'EMP-2026-103', 'EMP-2026-113', DATE '2026-11-25',
     'Keperluan keluarga, mohon ditukar dengan rekan terapis cabang Kemang', 'APPROVED',
     'EMP-2026-101', '2026-11-20 10:30:00+07', '2026-11-19 14:10:00+07'),
    ('bbbbbbbb-2026-4000-8000-000000000002', 'EMP-2026-114', 'EMP-2026-124', DATE '2026-12-14',
     'Menyesuaikan jadwal pribadi dengan rekan kasir cabang Bekasi', 'PENDING',
     NULL, NULL, '2026-12-08 08:20:00+07'),
    ('bbbbbbbb-2026-4000-8000-000000000003', 'EMP-2026-122', 'EMP-2026-102', DATE '2026-12-10',
     'Ingin bertukar jadwal praktik dengan dokter cabang Sudirman', 'REJECTED',
     'EMP-2026-121', '2026-12-06 13:45:00+07', '2026-12-05 16:05:00+07')
) AS v(id, requester_number, target_number, schedule_date, reason, status,
       approver_number, approved_at, created_at)
JOIN hr.employees req ON req.employee_number = v.requester_number
JOIN hr.employees tgt ON tgt.employee_number = v.target_number
JOIN LATERAL (
    SELECT wsx.id FROM attendance.work_schedules wsx
    WHERE wsx.employee_id = req.id AND wsx.work_date = v.schedule_date
    ORDER BY wsx.created_at
    LIMIT 1
) AS ws ON true
LEFT JOIN hr.employees ap ON ap.employee_number = v.approver_number
ON CONFLICT (id) DO UPDATE SET
    requester_employee_id = EXCLUDED.requester_employee_id,
    target_employee_id = EXCLUDED.target_employee_id,
    schedule_id = EXCLUDED.schedule_id,
    reason = EXCLUDED.reason,
    status = EXCLUDED.status,
    approved_by_employee_id = EXCLUDED.approved_by_employee_id,
    approved_at = EXCLUDED.approved_at,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 13. SALDO CUTI 2026 — kuota tahunan + pemakaian yang konsisten
-- -----------------------------------------------------------------------------
INSERT INTO attendance.leave_balances (employee_id, leave_type_id, period_year, entitled_days, used_days)
SELECT e.id, lt.id, 2026,
       CASE lt.code
            WHEN 'CUTI-TAHUNAN' THEN 12
            WHEN 'SAKIT-SURAT' THEN 12
            WHEN 'IZIN-KHUSUS' THEN 3
            WHEN 'IZIN-POTONG' THEN 0
            WHEN 'CUTI-MELAHIRKAN' THEN 90
            ELSE 0 END,
       0
FROM hr.employees e
CROSS JOIN attendance.leave_types lt
WHERE e.employee_number IN (
        'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
        'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
        'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
      )
  AND lt.code IN ('CUTI-TAHUNAN', 'SAKIT-SURAT', 'IZIN-KHUSUS', 'IZIN-POTONG', 'CUTI-MELAHIRKAN')
ON CONFLICT (employee_id, leave_type_id, period_year) DO UPDATE SET
    entitled_days = EXCLUDED.entitled_days,
    updated_at = CURRENT_TIMESTAMP;

UPDATE attendance.leave_balances b
SET used_days = COALESCE((
        SELECT SUM(lr.days_requested)
        FROM attendance.leave_requests lr
        WHERE lr.employee_id = b.employee_id
          AND lr.leave_type_id = b.leave_type_id
          AND lr.status IN ('APPROVED', 'TAKEN')
          AND EXTRACT(YEAR FROM lr.start_date) = b.period_year
    ), 0),
    updated_at = CURRENT_TIMESTAMP
WHERE b.period_year = 2026
  AND b.employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      );

-- -----------------------------------------------------------------------------
-- 14. REKAP BULANAN — November terkunci, Desember berjalan (belum terkunci)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.monthly_attendance_summaries (
    employee_id, period, total_work_days, total_late_minutes, total_leave_days,
    total_overtime_minutes, total_absent_days, total_official_duty_days,
    processed_at, is_locked, locked_at, locked_by_employee_id, created_at, updated_at)
SELECT d.employee_id,
       to_char(d.work_date, 'YYYY-MM'),
       COUNT(*) FILTER (WHERE d.status IN ('PRESENT', 'LATE'))::int,
       COALESCE(SUM(d.late_minutes) FILTER (WHERE d.status IN ('PRESENT', 'LATE')), 0)::int,
       COUNT(*) FILTER (WHERE d.status = 'ON_LEAVE')::numeric,
       COALESCE(SUM(d.overtime_minutes), 0)::int,
       COUNT(*) FILTER (WHERE d.status = 'ABSENT')::numeric,
       COUNT(*) FILTER (WHERE d.status = 'OFFICIAL_DUTY')::numeric,
       CURRENT_TIMESTAMP,
       (to_char(d.work_date, 'YYYY-MM') = '2026-11'),
       CASE WHEN to_char(d.work_date, 'YYYY-MM') = '2026-11'
            THEN TIMESTAMPTZ '2026-12-01 09:00:00+07' END,
       CASE WHEN to_char(d.work_date, 'YYYY-MM') = '2026-11'
            THEN (SELECT id FROM hr.employees WHERE employee_number = 'EMP-2026-100') END,
       CURRENT_TIMESTAMP,
       CURRENT_TIMESTAMP
FROM attendance.daily_attendances d
WHERE d.employee_id IN (
        SELECT id FROM hr.employees WHERE employee_number IN (
            'EMP-2026-100', 'EMP-2026-101', 'EMP-2026-102', 'EMP-2026-103', 'EMP-2026-104',
            'EMP-2026-111', 'EMP-2026-112', 'EMP-2026-113', 'EMP-2026-114',
            'EMP-2026-121', 'EMP-2026-122', 'EMP-2026-123', 'EMP-2026-124'
        )
      )
  AND d.work_date BETWEEN DATE '2026-11-01' AND DATE '2026-12-08'
GROUP BY d.employee_id, to_char(d.work_date, 'YYYY-MM')
ON CONFLICT (employee_id, period) DO UPDATE SET
    total_work_days = EXCLUDED.total_work_days,
    total_late_minutes = EXCLUDED.total_late_minutes,
    total_leave_days = EXCLUDED.total_leave_days,
    total_overtime_minutes = EXCLUDED.total_overtime_minutes,
    total_absent_days = EXCLUDED.total_absent_days,
    total_official_duty_days = EXCLUDED.total_official_duty_days,
    processed_at = EXCLUDED.processed_at,
    is_locked = EXCLUDED.is_locked,
    locked_at = EXCLUDED.locked_at,
    locked_by_employee_id = EXCLUDED.locked_by_employee_id,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 15. AUDIT TRAIL ATTENDANCE (20 entri lintas cabang)
-- -----------------------------------------------------------------------------
-- 15.1 Pembuatan jadwal roster Desember 2026
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'WORK_SCHEDULE', ws.id, 'CREATED', ws.employee_id, actor.id, u.id, ws.outlet_id,
       v.reason, NULL,
       jsonb_build_object('work_date', ws.work_date, 'shift_code', sh.code,
                          'shift_name', sh.name, 'status', ws.status),
       v.created_at::timestamptz
FROM (VALUES
    ('EMP-2026-101', DATE '2026-12-10', 'EMP-2026-101', 'Penyusunan roster 09-31 Desember 2026 cabang Sudirman', '2026-12-08 09:15:00+07'),
    ('EMP-2026-111', DATE '2026-12-11', 'EMP-2026-111', 'Penyusunan roster 09-31 Desember 2026 cabang Kemang', '2026-12-08 09:22:00+07'),
    ('EMP-2026-121', DATE '2026-12-14', 'EMP-2026-121', 'Penyusunan roster 09-31 Desember 2026 cabang Bekasi', '2026-12-08 09:31:00+07')
) AS v(employee_number, work_date, actor_number, reason, created_at)
JOIN hr.employees tgt ON tgt.employee_number = v.employee_number
JOIN attendance.work_schedules ws ON ws.employee_id = tgt.id AND ws.work_date = v.work_date
JOIN attendance.shifts sh ON sh.id = ws.shift_id
JOIN hr.employees actor ON actor.employee_number = v.actor_number
JOIN iam.users u ON u.id = actor.user_id
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = 'WORK_SCHEDULE' AND l.entity_id = ws.id
      AND l.action = 'CREATED' AND l.reason = v.reason
);

-- 15.2 Perubahan shift pada rekap harian (beserta alasan operasional)
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'DAILY_ATTENDANCE', d.id, 'SHIFT_CHANGED', d.employee_id, actor.id, u.id, d.outlet_id,
       v.reason,
       jsonb_build_object('shift_code', old_sh.code, 'shift_name', old_sh.name, 'late_minutes', d.late_minutes),
       jsonb_build_object('shift_code', new_sh.code, 'shift_name', new_sh.name, 'late_minutes', d.late_minutes),
       v.created_at::timestamptz
FROM (VALUES
    ('EMP-2026-102', DATE '2026-11-11', 'EMP-2026-101', 'SHIFT-FULL', 'SHIFT-DOKTER',
     'Penyesuaian jadwal praktik dokter mengikuti reservasi pasien', '2026-11-11 07:50:00+07'),
    ('EMP-2026-113', DATE '2026-11-19', 'EMP-2026-111', 'SHIFT-PAGI', 'SHIFT-SIANG',
     'Rotasi shift terapis menyesuaikan kepadatan pasien sore', '2026-11-19 12:10:00+07')
) AS v(employee_number, work_date, actor_number, old_shift_code, new_shift_code, reason, created_at)
JOIN hr.employees tgt ON tgt.employee_number = v.employee_number
JOIN attendance.daily_attendances d ON d.employee_id = tgt.id AND d.work_date = v.work_date
JOIN attendance.shifts old_sh ON old_sh.code = v.old_shift_code
JOIN attendance.shifts new_sh ON new_sh.code = v.new_shift_code
JOIN hr.employees actor ON actor.employee_number = v.actor_number
JOIN iam.users u ON u.id = actor.user_id
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = 'DAILY_ATTENDANCE' AND l.entity_id = d.id
      AND l.action = 'SHIFT_CHANGED'
);

-- 15.3 Verifikasi rekap harian oleh Outlet Manager
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'DAILY_ATTENDANCE', d.id, 'VERIFIED', d.employee_id, actor.id, u.id, d.outlet_id,
       v.reason,
       jsonb_build_object('is_verified', false),
       jsonb_build_object('is_verified', true, 'status', d.status, 'late_minutes', d.late_minutes),
       v.created_at::timestamptz
FROM (VALUES
    ('EMP-2026-101', DATE '2026-11-30', 'EMP-2026-101', 'Verifikasi rekap harian akhir bulan November', '2026-11-30 18:30:00+07'),
    ('EMP-2026-111', DATE '2026-12-04', 'EMP-2026-111', 'Verifikasi rekap harian cabang Kemang pekan pertama Desember', '2026-12-04 18:15:00+07'),
    ('EMP-2026-121', DATE '2026-12-07', 'EMP-2026-121', 'Verifikasi rekap harian cabang Bekasi pekan pertama Desember', '2026-12-07 18:40:00+07')
) AS v(employee_number, work_date, actor_number, reason, created_at)
JOIN hr.employees tgt ON tgt.employee_number = v.employee_number
JOIN attendance.daily_attendances d ON d.employee_id = tgt.id AND d.work_date = v.work_date
JOIN hr.employees actor ON actor.employee_number = v.actor_number
JOIN iam.users u ON u.id = actor.user_id
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = 'DAILY_ATTENDANCE' AND l.entity_id = d.id
      AND l.action = 'VERIFIED'
);

-- 15.4 Persetujuan & penolakan cuti
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'LEAVE_REQUEST', lr.id, v.action, lr.employee_id, actor.id, u.id, e.home_outlet_id,
       v.reason,
       jsonb_build_object('status', 'PENDING'),
       jsonb_build_object('status', lr.status, 'leave_number', lr.leave_number,
                          'days_requested', lr.days_requested,
                          'start_date', lr.start_date, 'end_date', lr.end_date),
       v.created_at::timestamptz
FROM (VALUES
    ('LV-2026-1001', 'APPROVED', 'EMP-2026-101', 'Cuti tahunan disetujui Kepala Cabang Sudirman', '2026-11-02 10:05:00+07'),
    ('LV-2026-1002', 'APPROVED', 'EMP-2026-111', 'Cuti sakit disetujui dengan surat keterangan dokter', '2026-11-16 08:20:00+07'),
    ('LV-2026-1006', 'APPROVED', 'EMP-2026-111', 'Izin keperluan khusus disetujui Kepala Cabang Kemang', '2026-11-20 09:35:00+07'),
    ('LV-2026-1005', 'REJECTED', 'EMP-2026-111', 'Izin potong gaji ditolak karena benturan jadwal pasien VIP', '2026-12-05 10:10:00+07')
) AS v(leave_number, action, actor_number, reason, created_at)
JOIN attendance.leave_requests lr ON lr.leave_number = v.leave_number
JOIN hr.employees e ON e.id = lr.employee_id
JOIN hr.employees actor ON actor.employee_number = v.actor_number
JOIN iam.users u ON u.id = actor.user_id
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = 'LEAVE_REQUEST' AND l.entity_id = lr.id
      AND l.action = v.action
);

-- 15.5 Persetujuan koreksi absensi
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'CORRECTION', c.id, 'APPROVED', c.employee_id, actor.id, u.id, e.home_outlet_id,
       v.reason,
       jsonb_build_object('status', 'PENDING', 'correction_type', c.correction_type),
       jsonb_build_object('status', 'APPROVED', 'review_note', c.review_note),
       v.created_at::timestamptz
FROM (VALUES
    ('aaaaaaaa-2026-4000-8000-000000000001', 'EMP-2026-111', 'Koreksi lupa clock-out disetujui setelah verifikasi CCTV', '2026-11-19 09:15:00+07'),
    ('aaaaaaaa-2026-4000-8000-000000000002', 'EMP-2026-111', 'Koreksi clock-out disetujui sesuai log perangkat kasir', '2026-11-13 08:45:00+07')
) AS v(correction_id, actor_number, reason, created_at)
JOIN attendance.attendance_corrections c ON c.id = v.correction_id::uuid
JOIN hr.employees e ON e.id = c.employee_id
JOIN hr.employees actor ON actor.employee_number = v.actor_number
JOIN iam.users u ON u.id = actor.user_id
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = 'CORRECTION' AND l.entity_id = c.id AND l.action = 'APPROVED'
);

-- 15.6 Penguncian rekap bulanan November 2026
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT 'MONTHLY_SUMMARY', m.id, 'LOCKED', m.employee_id, actor.id, u.id, e.home_outlet_id,
       'Penguncian rekap kehadiran November 2026 siap dikonsumsi modul payroll',
       jsonb_build_object('is_locked', false),
       jsonb_build_object('is_locked', true, 'period', m.period,
                          'total_work_days', m.total_work_days,
                          'total_late_minutes', m.total_late_minutes),
       TIMESTAMPTZ '2026-12-01 09:05:00+07'
FROM attendance.monthly_attendance_summaries m
JOIN hr.employees e ON e.id = m.employee_id
JOIN hr.employees actor ON actor.employee_number = 'EMP-2026-100'
JOIN iam.users u ON u.id = actor.user_id
WHERE m.period = '2026-11'
  AND e.employee_number = 'EMP-2026-100'
  AND NOT EXISTS (
      SELECT 1 FROM attendance.attendance_audit_logs l
      WHERE l.entity_type = 'MONTHLY_SUMMARY' AND l.entity_id = m.id AND l.action = 'LOCKED'
  );

-- 15.7 Dinas luar & tukar shift
INSERT INTO attendance.attendance_audit_logs (
    entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id,
    outlet_id, reason, old_values, new_values, created_at)
SELECT q.entity_type, q.entity_id, q.action, q.employee_id, q.actor_employee_id,
       q.actor_user_id, q.outlet_id, q.reason, NULL, q.new_values, q.created_at
FROM (
    SELECT v.entity_type,
           CASE WHEN v.entity_type = 'OFFICIAL_DUTY' THEN od.id
                ELSE v.entity_ref::uuid END AS entity_id,
           v.action,
           tgt.id AS employee_id,
           actor.id AS actor_employee_id,
           u.id AS actor_user_id,
           o.id AS outlet_id,
           v.reason,
           v.new_values::jsonb AS new_values,
           v.created_at::timestamptz AS created_at
    FROM (VALUES
        ('OFFICIAL_DUTY',
         'OD-2026-1001',
         'APPROVED',
         'EMP-2026-103',
         'EMP-2026-101',
         'OUT-JKT-01',
         'Perbantuan terapis ke cabang Kemang disetujui',
         '{"duty_number":"OD-2026-1001","target_outlet":"OUT-JKT-02","status":"APPROVED"}',
         '2026-11-18 13:05:00+07'),
        ('OFFICIAL_DUTY',
         'OD-2026-1002',
         'APPROVED',
         'EMP-2026-124',
         'EMP-2026-121',
         'OUT-BKS-01',
         'Perbantuan kasir ke cabang Sudirman disetujui',
         '{"duty_number":"OD-2026-1002","target_outlet":"OUT-JKT-01","status":"APPROVED"}',
         '2026-11-29 11:05:00+07'),
        ('SHIFT_SWAP',
         'bbbbbbbb-2026-4000-8000-000000000001',
         'APPROVED',
         'EMP-2026-103',
         'EMP-2026-101',
         'OUT-JKT-01',
         'Tukar shift terapis antar cabang disetujui',
         '{"status":"APPROVED","schedule_date":"2026-11-25"}',
         '2026-11-20 10:35:00+07'),
        ('SHIFT_SWAP',
         'bbbbbbbb-2026-4000-8000-000000000003',
         'REJECTED',
         'EMP-2026-122',
         'EMP-2026-121',
         'OUT-BKS-01',
         'Tukar shift dokter ditolak karena jadwal pasien cabang Bekasi padat',
         '{"status":"REJECTED","schedule_date":"2026-12-10"}',
         '2026-12-06 13:50:00+07')
    ) AS v(entity_type, entity_ref, action, employee_number, actor_number,
           outlet_code, reason, new_values, created_at)
    JOIN hr.employees tgt ON tgt.employee_number = v.employee_number
    JOIN hr.employees actor ON actor.employee_number = v.actor_number
    JOIN iam.users u ON u.id = actor.user_id
    JOIN master.outlets o ON o.code = v.outlet_code
    LEFT JOIN attendance.official_duties od ON od.duty_number = v.entity_ref
) AS q
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_type = q.entity_type
      AND l.entity_id = q.entity_id
      AND l.action = q.action
      AND l.reason = q.reason
);

COMMIT;
