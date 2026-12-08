-- =============================================================================
-- Seeder Idempoten : Modul Attendance & Time Management
-- Dijalankan berulang kali tanpa menggandakan data (ON CONFLICT / NOT EXISTS).
-- Seluruh perhitungan bisnis tetap berada di Go service layer; seeder ini hanya
-- menyiapkan data referensi dan data demo yang konsisten.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 0. Bersihkan sisa skema yang tidak dipakai (tidak ada; placeholder dokumentasi)
-- -----------------------------------------------------------------------------

-- -----------------------------------------------------------------------------
-- 1. MASTER SHIFT
-- -----------------------------------------------------------------------------
INSERT INTO attendance.shifts (code, name, start_time, end_time, grace_minutes, break_start, break_end, is_overnight, is_active) VALUES
    ('REG',   'Shift Reguler (Pagi)',       '08:00', '17:00', 10, '12:00', '13:00', false, true),
    ('PAGI',  'Shift Pagi',                 '07:00', '15:00', 10, '11:00', '11:30', false, true),
    ('SIANG', 'Shift Siang',                '11:00', '19:00', 10, '14:00', '14:30', false, true),
    ('SORE',  'Shift Sore',                 '14:00', '22:00', 10, '17:30', '18:00', false, true),
    ('MALAM', 'Shift Malam (Lintas Hari)',  '22:00', '07:00', 15, '01:00', '01:30', true,  true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    start_time = EXCLUDED.start_time,
    end_time = EXCLUDED.end_time,
    grace_minutes = EXCLUDED.grace_minutes,
    break_start = EXCLUDED.break_start,
    break_end = EXCLUDED.break_end,
    is_overnight = EXCLUDED.is_overnight,
    is_active = EXCLUDED.is_active,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 2. POLA SHIFT
-- -----------------------------------------------------------------------------
INSERT INTO attendance.shift_patterns (code, name, pattern_days, description, is_active) VALUES
    ('P5H2', 'Pola 5 Hari Kerja 2 Hari Libur', 7, 'Senin-Jumat bekerja, Sabtu-Minggu libur untuk staf administrasi', true),
    ('P6H1', 'Pola 6 Hari Kerja 1 Hari Libur', 7, 'Rotasi 6 hari kerja dengan 1 hari libur untuk tim operasional klinik', true),
    ('FLX',  'Pola Fleksibel Shift',           7, 'Penjadwalan fleksibel mengikuti ketersediaan praktisi dan reservasi pasien', true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    pattern_days = EXCLUDED.pattern_days,
    description = EXCLUDED.description,
    is_active = EXCLUDED.is_active,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. GEOFENCING LOKASI KERJA (koordinat Jakarta Pusat)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.work_locations (outlet_id, code, name, latitude, longitude, radius_meters, is_active)
SELECT o.id, v.code, v.name, v.latitude, v.longitude, v.radius_meters, true
FROM master.outlets o
JOIN (VALUES
    ('HQ-UTAMA',   'Klinik Utama - Gedung Pusat',  -6.2087634, 106.8455990, 150),
    ('HQ-SATELLIT','Klinik Satelit - Lantai 2',    -6.2297460, 106.8295180, 200)
) AS v(code, name, latitude, longitude, radius_meters) ON true
WHERE o.code = 'HQ'
ON CONFLICT (code) DO UPDATE SET
    outlet_id = EXCLUDED.outlet_id,
    name = EXCLUDED.name,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    radius_meters = EXCLUDED.radius_meters,
    is_active = EXCLUDED.is_active,
    updated_at = CURRENT_TIMESTAMP;

-- Pastikan minimal satu lokasi tersedia untuk outlet pertama jika kode HQ berbeda.
INSERT INTO attendance.work_locations (outlet_id, code, name, latitude, longitude, radius_meters, is_active)
SELECT o.id, 'OUTLET-01', o.name || ' - Titik Utama', -6.2087634, 106.8455990, 150, true
FROM master.outlets o
WHERE o.id = (SELECT MIN(id) FROM master.outlets)
  AND NOT EXISTS (SELECT 1 FROM attendance.work_locations wl WHERE wl.outlet_id = o.id)
ON CONFLICT (code) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 4. KALENDER HARI LIBUR NASIONAL & CUTI BERSAMA
-- -----------------------------------------------------------------------------
INSERT INTO attendance.holiday_calendars (holiday_date, name, is_national, is_cuti_bersama, year) VALUES
    ('2026-01-01', 'Tahun Baru Masehi',                    true, false, 2026),
    ('2026-02-17', 'Tahun Baru Imlek',                     true, false, 2026),
    ('2026-03-19', 'Hari Suci Nyepi',                      true, false, 2026),
    ('2026-03-20', 'Idul Fitri 1447 H - Hari Pertama',     true, false, 2026),
    ('2026-03-21', 'Idul Fitri 1447 H - Hari Kedua',       true, false, 2026),
    ('2026-04-03', 'Wafat Isa Al Masih',                   true, false, 2026),
    ('2026-05-01', 'Hari Buruh Internasional',             true, false, 2026),
    ('2026-05-14', 'Kenaikan Isa Al Masih',                true, false, 2026),
    ('2026-05-27', 'Idul Adha 1447 H',                     true, false, 2026),
    ('2026-06-01', 'Hari Lahir Pancasila',                 true, false, 2026),
    ('2026-06-16', 'Tahun Baru Islam 1448 H',              true, false, 2026),
    ('2026-08-17', 'Hari Kemerdekaan Republik Indonesia',  true, false, 2026),
    ('2026-08-25', 'Maulid Nabi Muhammad SAW',             true, false, 2026),
    ('2026-12-25', 'Hari Raya Natal',                      true, false, 2026),
    ('2026-12-31', 'Cuti Bersama Akhir Tahun',             false, true, 2026)
ON CONFLICT (holiday_date, name) DO UPDATE SET
    is_national = EXCLUDED.is_national,
    is_cuti_bersama = EXCLUDED.is_cuti_bersama,
    year = EXCLUDED.year;

-- -----------------------------------------------------------------------------
-- 5. MASTER JENIS CUTI / IZIN / SAKIT
-- -----------------------------------------------------------------------------
INSERT INTO attendance.leave_types (code, name, is_paid, max_days_per_year, requires_attachment, is_active) VALUES
    ('CT',  'Cuti Tahunan',                          true,  12, false, true),
    ('SK',  'Sakit dengan Surat Keterangan Dokter',  true,  12, true,  true),
    ('IZ',  'Izin Keperluan Pribadi',                false,  6, false, true),
    ('CB',  'Cuti Bersama Perusahaan',               true,   3, false, true),
    ('MT',  'Cuti Melahirkan',                       true,  90, true,  true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    is_paid = EXCLUDED.is_paid,
    max_days_per_year = EXCLUDED.max_days_per_year,
    requires_attachment = EXCLUDED.requires_attachment,
    is_active = EXCLUDED.is_active,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 6. KONFIGURASI JADWAL KERJA KARYAWAN AKTIF
-- -----------------------------------------------------------------------------
INSERT INTO hr.employee_schedule_configs
    (employee_id, outlet_id, work_days_per_week, work_days, max_weekly_hours,
     default_start_time, default_end_time, is_flexible_shift, effective_from, is_active, notes)
SELECT e.id,
       COALESCE(e.home_outlet_id, (SELECT MIN(id) FROM master.outlets)),
       CASE WHEN (row_number() OVER (ORDER BY e.employee_number)) % 4 = 0 THEN 6 ELSE 5 END::smallint,
       CASE WHEN (row_number() OVER (ORDER BY e.employee_number)) % 4 = 0
            THEN ARRAY[1,2,3,4,5,6]::smallint[]
            ELSE ARRAY[1,2,3,4,5]::smallint[] END,
       CASE WHEN (row_number() OVER (ORDER BY e.employee_number)) % 4 = 0 THEN 48.00 ELSE 40.00 END,
       '08:00'::time, '17:00'::time, false, CURRENT_DATE - INTERVAL '6 months', true,
       'Konfigurasi jadwal demo modul attendance'
FROM hr.employees e
WHERE e.is_active = true
  AND e.employment_status NOT IN ('RESIGNED', 'TERMINATED', 'RETIRED')
  AND NOT EXISTS (
      SELECT 1 FROM hr.employee_schedule_configs c
      WHERE c.employee_id = e.id AND c.is_active = true
  );

-- -----------------------------------------------------------------------------
-- 7. KUOTA CUTI TAHUN BERJALAN & TAHUN BERIKUTNYA
-- -----------------------------------------------------------------------------
INSERT INTO attendance.leave_balances (employee_id, leave_type_id, period_year, entitled_days)
SELECT e.id, lt.id, y.year,
       CASE lt.code WHEN 'CT' THEN 12 WHEN 'SK' THEN 12 WHEN 'IZ' THEN 6 WHEN 'CB' THEN 3 ELSE 90 END
FROM hr.employees e
CROSS JOIN attendance.leave_types lt
CROSS JOIN (VALUES (EXTRACT(YEAR FROM CURRENT_DATE)::smallint),
                   (EXTRACT(YEAR FROM CURRENT_DATE)::smallint + 1)) AS y(year)
WHERE e.is_active = true
  AND e.employment_status NOT IN ('RESIGNED', 'TERMINATED', 'RETIRED')
  AND lt.code IN ('CT', 'SK', 'IZ')
ON CONFLICT (employee_id, leave_type_id, period_year) DO UPDATE SET
    entitled_days = EXCLUDED.entitled_days,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 8. ROSTER KERJA: BULAN LALU & BULAN BERJALAN
-- -----------------------------------------------------------------------------
WITH bounds AS (
    SELECT (date_trunc('month', CURRENT_DATE) - INTERVAL '1 month')::date AS start_date,
           (date_trunc('month', CURRENT_DATE) + INTERVAL '1 month')::date AS end_date
),
roster AS (
    SELECT e.id AS employee_id,
           COALESCE(c.outlet_id, e.home_outlet_id, (SELECT MIN(id) FROM master.outlets)) AS outlet_id,
           c.work_days,
           (row_number() OVER (ORDER BY e.employee_number))::int AS rn
    FROM hr.employees e
    JOIN hr.employee_schedule_configs c ON c.employee_id = e.id AND c.is_active = true
    WHERE e.is_active = true
      AND e.employment_status NOT IN ('RESIGNED', 'TERMINATED', 'RETIRED')
)
INSERT INTO attendance.work_schedules (employee_id, outlet_id, shift_id, work_date, is_floating, source, status)
SELECT r.employee_id,
       r.outlet_id,
       (SELECT s.id FROM attendance.shifts s
        WHERE s.is_active = true
          AND s.code = (ARRAY['REG','PAGI','SIANG','SORE'])[1 + (r.rn % 4)]
        LIMIT 1),
       d::date,
       false,
       'ROSTER',
       'SCHEDULED'
FROM roster r
CROSS JOIN bounds b
CROSS JOIN LATERAL generate_series(b.start_date, b.end_date - INTERVAL '1 day', INTERVAL '1 day') AS d
WHERE EXTRACT(DOW FROM d)::smallint = ANY(r.work_days)
  AND NOT EXISTS (
      SELECT 1 FROM attendance.holiday_calendars h WHERE h.holiday_date = d::date
  )
  AND NOT EXISTS (
      SELECT 1 FROM attendance.work_schedules ws
      WHERE ws.employee_id = r.employee_id AND ws.work_date = d::date
  );

-- -----------------------------------------------------------------------------
-- 9. LOG PRESENSI & REKAP HARIAN BULAN LALU (hanya hari kerja terjadwal)
-- -----------------------------------------------------------------------------
WITH last_month AS (
    SELECT (date_trunc('month', CURRENT_DATE) - INTERVAL '1 month')::date AS start_date,
           date_trunc('month', CURRENT_DATE)::date AS end_date
),
day_plan AS (
    SELECT ws.id AS schedule_id,
           ws.employee_id,
           ws.outlet_id,
           ws.shift_id,
           ws.work_date,
           s.start_time,
           s.end_time,
           s.grace_minutes,
           s.is_overnight,
           (EXTRACT(DAY FROM ws.work_date)::int % 9)  AS late_minutes,
           (EXTRACT(DAY FROM ws.work_date)::int % 7)  AS out_extra,
           (EXTRACT(DAY FROM ws.work_date)::int % 13) = 0 AS is_absent,
           (EXTRACT(DAY FROM ws.work_date)::int % 17) = 0 AS is_on_leave
    FROM attendance.work_schedules ws
    JOIN attendance.shifts s ON s.id = ws.shift_id
    CROSS JOIN last_month lm
    WHERE ws.work_date >= lm.start_date AND ws.work_date < lm.end_date
      AND ws.status <> 'CANCELLED'
)
INSERT INTO attendance.attendance_logs
    (id, employee_id, outlet_id, work_location_id, log_type, logged_at, latitude, longitude,
     distance_meters, photo_url, is_within_geofence)
SELECT (md5('attendance-ci-' || p.employee_id::text || p.work_date::text))::uuid,
       p.employee_id, p.outlet_id,
       (SELECT wl.id FROM attendance.work_locations wl WHERE wl.outlet_id = p.outlet_id ORDER BY wl.id LIMIT 1),
       'CLOCK_IN',
       ((p.work_date + p.start_time + make_interval(mins => p.late_minutes)) AT TIME ZONE 'Asia/Jakarta'),
       -6.2087634, 106.8455990, 42.50, NULL, true
FROM day_plan p
WHERE NOT p.is_absent AND NOT p.is_on_leave
ON CONFLICT (id) DO NOTHING;

WITH last_month AS (
    SELECT (date_trunc('month', CURRENT_DATE) - INTERVAL '1 month')::date AS start_date,
           date_trunc('month', CURRENT_DATE)::date AS end_date
),
day_plan AS (
    SELECT ws.id AS schedule_id,
           ws.employee_id,
           ws.outlet_id,
           ws.shift_id,
           ws.work_date,
           s.start_time,
           s.end_time,
           (EXTRACT(DAY FROM ws.work_date)::int % 9) AS late_minutes,
           (EXTRACT(DAY FROM ws.work_date)::int % 7) AS out_extra,
           (EXTRACT(DAY FROM ws.work_date)::int % 13) = 0 AS is_absent,
           (EXTRACT(DAY FROM ws.work_date)::int % 17) = 0 AS is_on_leave
    FROM attendance.work_schedules ws
    JOIN attendance.shifts s ON s.id = ws.shift_id
    CROSS JOIN last_month lm
    WHERE ws.work_date >= lm.start_date AND ws.work_date < lm.end_date
      AND ws.status <> 'CANCELLED'
)
INSERT INTO attendance.attendance_logs
    (id, employee_id, outlet_id, work_location_id, log_type, logged_at, latitude, longitude,
     distance_meters, photo_url, is_within_geofence)
SELECT (md5('attendance-co-' || p.employee_id::text || p.work_date::text))::uuid,
       p.employee_id, p.outlet_id,
       (SELECT wl.id FROM attendance.work_locations wl WHERE wl.outlet_id = p.outlet_id ORDER BY wl.id LIMIT 1),
       'CLOCK_OUT',
       ((p.work_date + p.end_time + make_interval(mins => p.out_extra)) AT TIME ZONE 'Asia/Jakarta'),
       -6.2087634, 106.8455990, 55.00, NULL, true
FROM day_plan p
WHERE NOT p.is_absent AND NOT p.is_on_leave
ON CONFLICT (id) DO NOTHING;

WITH last_month AS (
    SELECT (date_trunc('month', CURRENT_DATE) - INTERVAL '1 month')::date AS start_date,
           date_trunc('month', CURRENT_DATE)::date AS end_date
),
day_plan AS (
    SELECT ws.id AS schedule_id,
           ws.employee_id,
           ws.outlet_id,
           ws.shift_id,
           ws.work_date,
           s.start_time,
           s.end_time,
           s.grace_minutes,
           ((EXTRACT(DAY FROM ws.work_date)::int % 9)) AS late_minutes,
           (EXTRACT(DAY FROM ws.work_date)::int % 7) AS out_extra,
           (EXTRACT(DAY FROM ws.work_date)::int % 13) = 0 AS is_absent,
           (EXTRACT(DAY FROM ws.work_date)::int % 17) = 0 AS is_on_leave
    FROM attendance.work_schedules ws
    JOIN attendance.shifts s ON s.id = ws.shift_id
    CROSS JOIN last_month lm
    WHERE ws.work_date >= lm.start_date AND ws.work_date < lm.end_date
      AND ws.status <> 'CANCELLED'
)
INSERT INTO attendance.daily_attendances
    (employee_id, work_date, schedule_id, shift_id, outlet_id,
     clock_in_at, clock_out_at, clock_in_log_id, clock_out_log_id, work_location_id,
     total_work_minutes, late_minutes, early_leave_minutes, overtime_minutes, status,
     is_verified, verified_by_employee_id, verified_at)
SELECT p.employee_id,
       p.work_date,
       p.schedule_id,
       p.shift_id,
       p.outlet_id,
       CASE WHEN p.is_absent OR p.is_on_leave THEN NULL
            ELSE ((p.work_date + p.start_time + make_interval(mins => p.late_minutes)) AT TIME ZONE 'Asia/Jakarta') END,
       CASE WHEN p.is_absent OR p.is_on_leave THEN NULL
            ELSE ((p.work_date + p.end_time + make_interval(mins => p.out_extra)) AT TIME ZONE 'Asia/Jakarta') END,
       CASE WHEN p.is_absent OR p.is_on_leave THEN NULL
            ELSE (md5('attendance-ci-' || p.employee_id::text || p.work_date::text))::uuid END,
       CASE WHEN p.is_absent OR p.is_on_leave THEN NULL
            ELSE (md5('attendance-co-' || p.employee_id::text || p.work_date::text))::uuid END,
       (SELECT wl.id FROM attendance.work_locations wl WHERE wl.outlet_id = p.outlet_id ORDER BY wl.id LIMIT 1),
       CASE WHEN p.is_absent OR p.is_on_leave THEN NULL
            ELSE 540 + p.out_extra - p.late_minutes END,
       CASE WHEN p.is_absent OR p.is_on_leave THEN 0
            WHEN p.late_minutes > 10 THEN p.late_minutes ELSE 0 END,
       0,
       0,
       CASE WHEN p.is_absent THEN 'ABSENT'
            WHEN p.is_on_leave THEN 'ON_LEAVE'
            WHEN p.late_minutes > 10 THEN 'LATE'
            ELSE 'PRESENT' END,
       true,
       (SELECT e2.id FROM hr.employees e2 WHERE e2.user_id IS NOT NULL ORDER BY e2.employee_number LIMIT 1),
       ((p.work_date + time '18:00') AT TIME ZONE 'Asia/Jakarta')
FROM day_plan p
ON CONFLICT (employee_id, work_date) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 10. PENGAJUAN CUTI CONTOH + RIWAYAT PERSETUJUAN
-- -----------------------------------------------------------------------------
INSERT INTO attendance.leave_requests
    (leave_number, employee_id, leave_type_id, start_date, end_date, days_requested, reason, status, created_at, updated_at)
SELECT v.leave_number, e.id, lt.id, v.start_date::date, v.end_date::date, v.days, v.reason, v.status,
       (v.start_date::date - INTERVAL '7 days') AT TIME ZONE 'Asia/Jakarta',
       (v.start_date::date - INTERVAL '5 days') AT TIME ZONE 'Asia/Jakarta'
FROM (VALUES
    ('LV-DEMO-0001', 'EMP-2024-002', 'CT', (CURRENT_DATE - INTERVAL '20 days')::text, (CURRENT_DATE - INTERVAL '19 days')::text, 2.0, 'Acara keluarga di luar kota', 'APPROVED'),
    ('LV-DEMO-0002', 'EMP-2024-005', 'SK', (CURRENT_DATE - INTERVAL '10 days')::text, (CURRENT_DATE - INTERVAL '10 days')::text, 1.0, 'Demam dan flu, disertai surat keterangan dokter', 'APPROVED'),
    ('LV-DEMO-0003', 'EMP-2025-006', 'CT', (CURRENT_DATE + INTERVAL '6 days')::text,  (CURRENT_DATE + INTERVAL '8 days')::text,  3.0, 'Liburan keluarga yang sudah direncanakan', 'PENDING'),
    ('LV-DEMO-0004', 'EMP-2026-008', 'IZ', (CURRENT_DATE + INTERVAL '3 days')::text,  (CURRENT_DATE + INTERVAL '3 days')::text,  1.0, 'Mengurus dokumen kependudukan di kelurahan', 'PENDING'),
    ('LV-DEMO-0005', 'EMP-2022-009', 'CT', (CURRENT_DATE - INTERVAL '40 days')::text, (CURRENT_DATE - INTERVAL '39 days')::text, 2.0, 'Keperluan keluarga mendadak', 'REJECTED')
) AS v(leave_number, employee_number, type_code, start_date, end_date, days, reason, status)
JOIN hr.employees e ON e.employee_number = v.employee_number AND e.is_active = true
JOIN attendance.leave_types lt ON lt.code = v.type_code
ON CONFLICT (leave_number) DO UPDATE SET
    status = EXCLUDED.status,
    reason = EXCLUDED.reason,
    updated_at = EXCLUDED.updated_at;

INSERT INTO attendance.leave_approvals
    (leave_request_id, approver_employee_id, approval_level, decision, note, decided_at)
SELECT lr.id, ap.id, 1, lr.status,
       CASE lr.status WHEN 'APPROVED' THEN 'Disetujui, selamat beristirahat.' ELSE 'Ditolak karena kebutuhan operasional klinik.' END,
       lr.updated_at
FROM attendance.leave_requests lr
JOIN LATERAL (
    SELECT e.id FROM hr.employees e WHERE e.user_id IS NOT NULL ORDER BY e.employee_number LIMIT 1
) ap ON true
WHERE lr.leave_number LIKE 'LV-DEMO-%'
  AND lr.status IN ('APPROVED', 'REJECTED')
  AND NOT EXISTS (
      SELECT 1 FROM attendance.leave_approvals la WHERE la.leave_request_id = lr.id
  );

-- Sinkronkan pemakaian kuota cuti dengan total pengajuan yang disetujui.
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
WHERE EXISTS (
    SELECT 1 FROM attendance.leave_requests lr
    WHERE lr.employee_id = b.employee_id AND lr.status IN ('APPROVED', 'TAKEN')
);

-- Tandai rekap harian pada periode cuti yang disetujui sebagai ON_LEAVE.
UPDATE attendance.daily_attendances d
SET status = 'ON_LEAVE', updated_at = CURRENT_TIMESTAMP
FROM attendance.leave_requests lr
WHERE lr.status = 'APPROVED'
  AND lr.employee_id = d.employee_id
  AND d.work_date BETWEEN lr.start_date AND lr.end_date
  AND d.clock_in_at IS NULL;

INSERT INTO attendance.daily_attendances (employee_id, work_date, schedule_id, shift_id, outlet_id, status)
SELECT lr.employee_id, gs::date, NULL, NULL, e.home_outlet_id, 'ON_LEAVE'
FROM attendance.leave_requests lr
JOIN hr.employees e ON e.id = lr.employee_id
CROSS JOIN LATERAL generate_series(lr.start_date, lr.end_date, INTERVAL '1 day') AS gs
WHERE lr.status = 'APPROVED'
ON CONFLICT (employee_id, work_date) DO UPDATE SET
    status = EXCLUDED.status,
    updated_at = CURRENT_TIMESTAMP
WHERE attendance.daily_attendances.clock_in_at IS NULL
  AND attendance.daily_attendances.status <> 'ON_LEAVE';

-- -----------------------------------------------------------------------------
-- 11. PENGAJUAN KOREKSI ABSENSI CONTOH
-- -----------------------------------------------------------------------------
INSERT INTO attendance.attendance_corrections
    (employee_id, daily_attendance_id, correction_type, proposed_clock_in_at, proposed_clock_out_at,
     reason, status, created_at, updated_at)
SELECT d.employee_id, d.id, v.correction_type,
       CASE WHEN v.correction_type IN ('CLOCK_IN', 'FORGOT_CLOCK')
            THEN ((d.work_date + time '08:00') AT TIME ZONE 'Asia/Jakarta') END,
       CASE WHEN v.correction_type IN ('CLOCK_OUT', 'FORGOT_CLOCK')
            THEN ((d.work_date + time '17:00') AT TIME ZONE 'Asia/Jakarta') END,
       v.reason, 'PENDING',
       (d.work_date + INTERVAL '1 day') AT TIME ZONE 'Asia/Jakarta',
       (d.work_date + INTERVAL '1 day') AT TIME ZONE 'Asia/Jakarta'
FROM (VALUES
    ('EMP-2024-002', 'FORGOT_CLOCK', 'Lupa melakukan clock-out karena menangani pasien terakhir'),
    ('EMP-2025-006', 'CLOCK_IN',     'Mesin fingerprint bermasalah saat jam masuk')
) AS v(employee_number, correction_type, reason)
JOIN hr.employees e ON e.employee_number = v.employee_number
JOIN LATERAL (
    SELECT da.id, da.employee_id, da.work_date
    FROM attendance.daily_attendances da
    WHERE da.employee_id = e.id AND da.status IN ('PRESENT', 'LATE')
    ORDER BY da.work_date DESC LIMIT 1
) d ON true
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_corrections c
    WHERE c.employee_id = d.employee_id AND c.reason = v.reason
);

-- -----------------------------------------------------------------------------
-- 12. REKAP BULANAN BULAN LALU (agregasi data demo)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.monthly_attendance_summaries
    (employee_id, period, total_work_days, total_late_minutes, total_leave_days,
     total_overtime_minutes, total_absent_days, total_official_duty_days, processed_at)
SELECT d.employee_id,
       to_char((date_trunc('month', CURRENT_DATE) - INTERVAL '1 month'), 'YYYY-MM'),
       COUNT(*) FILTER (WHERE d.status IN ('PRESENT', 'LATE')),
       COALESCE(SUM(d.late_minutes) FILTER (WHERE d.status IN ('PRESENT', 'LATE')), 0),
       COUNT(*) FILTER (WHERE d.status = 'ON_LEAVE'),
       COALESCE(SUM(d.overtime_minutes), 0),
       COUNT(*) FILTER (WHERE d.status = 'ABSENT'),
       COUNT(*) FILTER (WHERE d.status = 'OFFICIAL_DUTY'),
       CURRENT_TIMESTAMP
FROM attendance.daily_attendances d
WHERE d.work_date >= (date_trunc('month', CURRENT_DATE) - INTERVAL '1 month')::date
  AND d.work_date < date_trunc('month', CURRENT_DATE)::date
GROUP BY d.employee_id
ON CONFLICT (employee_id, period) DO UPDATE SET
    total_work_days = EXCLUDED.total_work_days,
    total_late_minutes = EXCLUDED.total_late_minutes,
    total_leave_days = EXCLUDED.total_leave_days,
    total_overtime_minutes = EXCLUDED.total_overtime_minutes,
    total_absent_days = EXCLUDED.total_absent_days,
    total_official_duty_days = EXCLUDED.total_official_duty_days,
    processed_at = EXCLUDED.processed_at,
    updated_at = CURRENT_TIMESTAMP
WHERE attendance.monthly_attendance_summaries.is_locked = false;

-- -----------------------------------------------------------------------------
-- 13. AUDIT TRAIL AWAL (agar halaman Audit Logs langsung informatif)
-- -----------------------------------------------------------------------------
INSERT INTO attendance.attendance_audit_logs
    (entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id, outlet_id, reason, old_values, new_values)
SELECT v.entity_type, v.entity_id::uuid, v.action, NULL, actor.id, actor.user_id,
       (SELECT MIN(id) FROM master.outlets), v.reason, NULL, v.new_values::jsonb
FROM (VALUES
    ('SHIFT',            (md5('audit-shift-reg')::uuid)::text,      'CREATED', 'Inisialisasi master shift reguler',        '{"shift_name":"Shift Reguler (Pagi)","start_time":"08:00","end_time":"17:00"}'),
    ('SHIFT',            (md5('audit-shift-malam')::uuid)::text,    'CREATED', 'Penambahan shift malam untuk layanan 24 jam','{"shift_name":"Shift Malam (Lintas Hari)","is_overnight":true}'),
    ('WORK_LOCATION',    (md5('audit-loc-hq')::uuid)::text,         'CREATED', 'Registrasi titik geofencing klinik pusat',  '{"work_location_name":"Klinik Utama - Gedung Pusat","radius_meters":150}'),
    ('LEAVE_TYPE',       (md5('audit-leave-ct')::uuid)::text,       'CREATED', 'Penetapan jenis cuti tahunan',              '{"leave_type_name":"Cuti Tahunan","max_days_per_year":12}'),
    ('HOLIDAY_CALENDAR', (md5('audit-holiday-natal')::uuid)::text,  'CREATED', 'Penetapan kalender libur nasional',         '{"holiday_name":"Hari Raya Natal","holiday_date":"2026-12-25"}'),
    ('MONTHLY_SUMMARY',  (md5('audit-monthly-period')::uuid)::text, 'UPDATED', 'Perhitungan ulang rekap bulanan siap payroll','{"period":"bulan lalu","total_rows":0}')
) AS v(entity_type, entity_id, action, reason, new_values)
CROSS JOIN LATERAL (
    SELECT e.id, e.user_id FROM hr.employees e WHERE e.user_id IS NOT NULL ORDER BY e.employee_number LIMIT 1
) actor
WHERE NOT EXISTS (
    SELECT 1 FROM attendance.attendance_audit_logs l
    WHERE l.entity_id = v.entity_id::uuid AND l.action = v.action
);

COMMIT;

-- -----------------------------------------------------------------------------
-- Verifikasi cepat (dicetak saat seeder dijalankan manual)
-- -----------------------------------------------------------------------------
SELECT 'shifts' AS tabel, COUNT(*) AS jumlah FROM attendance.shifts
UNION ALL SELECT 'shift_patterns', COUNT(*) FROM attendance.shift_patterns
UNION ALL SELECT 'work_locations', COUNT(*) FROM attendance.work_locations
UNION ALL SELECT 'holiday_calendars', COUNT(*) FROM attendance.holiday_calendars
UNION ALL SELECT 'leave_types', COUNT(*) FROM attendance.leave_types
UNION ALL SELECT 'work_schedules', COUNT(*) FROM attendance.work_schedules
UNION ALL SELECT 'attendance_logs', COUNT(*) FROM attendance.attendance_logs
UNION ALL SELECT 'daily_attendances', COUNT(*) FROM attendance.daily_attendances
UNION ALL SELECT 'leave_balances', COUNT(*) FROM attendance.leave_balances
UNION ALL SELECT 'leave_requests', COUNT(*) FROM attendance.leave_requests
UNION ALL SELECT 'leave_approvals', COUNT(*) FROM attendance.leave_approvals
UNION ALL SELECT 'attendance_corrections', COUNT(*) FROM attendance.attendance_corrections
UNION ALL SELECT 'monthly_attendance_summaries', COUNT(*) FROM attendance.monthly_attendance_summaries
UNION ALL SELECT 'attendance_audit_logs', COUNT(*) FROM attendance.attendance_audit_logs;
