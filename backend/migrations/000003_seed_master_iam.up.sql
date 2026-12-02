-- =============================================================================
-- MIGRATION: 000003_seed_master_iam.up.sql
-- SEED DATA AWAL SPRINT 1 (MASTER DASAR, ROLES & IAM PERMISSIONS)
-- =============================================================================

-- 1. Mata Uang & Negara Dasar (Schema: master)
INSERT INTO master.currencies (code, name, symbol, decimal_places, is_active)
VALUES ('IDR', 'Indonesian Rupiah', 'Rp', 2, true)
ON CONFLICT (code) DO NOTHING;

INSERT INTO master.countries (iso_code, name, phone_code, currency_id, is_active)
SELECT 'ID', 'Indonesia', '+62', c.id, true
FROM master.currencies c
WHERE c.code = 'IDR'
ON CONFLICT (iso_code) DO NOTHING;

-- 2. Entitas Perusahaan & Kantor Pusat (Schema: master)
INSERT INTO master.companies (code, name, legal_name, company_type, is_active)
VALUES ('GLORY', 'Glory Aesthetic Clinic', 'PT Glory Estetika Indonesia', 'PT', true)
ON CONFLICT (code) DO NOTHING;

INSERT INTO master.outlets (company_id, code, name, outlet_type, timezone, is_headquarters, is_active)
SELECT comp.id, 'HQ', 'Kantor Pusat (Headquarters)', 'OFFICE', 'Asia/Jakarta', true, true
FROM master.companies comp
WHERE comp.code = 'GLORY'
ON CONFLICT (code) DO NOTHING;

-- 3. Master Roles Sistem (Schema: iam)
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description) VALUES
('SUPER_ADMIN', 'Super Administrator', 'GLOBAL', NULL, true, 'Akses penuh seluruh sistem dan lintas cabang'),
('BRANCH_MGR', 'Kepala Cabang', 'OUTLET', 3, true, 'Mengelola operasional dan laporan pada cabang yang ditugaskan'),
('CASHIER', 'Kasir / Front Office', 'OUTLET', 1, true, 'Mengelola booking, POS, dan pembayaran pada 1 perangkat aktif'),
('DOCTOR', 'Dokter Estetika', 'SELF', 3, true, 'Mengakses jadwal pasien dan rekam medis tindakan sendiri')
ON CONFLICT (code) DO NOTHING;

-- 4. Master Permissions Granular (Schema: iam)
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
('iam:user:create', 'iam', 'user', 'create', 'Buat Akun Pengguna', 'Membuat kredensial akun baru untuk staf'),
('iam:user:read', 'iam', 'user', 'read', 'Lihat Daftar Pengguna', 'Melihat daftar dan detail akun pengguna'),
('iam:user:update', 'iam', 'user', 'update', 'Ubah Data & Role Pengguna', 'Memperbarui profil, status aktif, dan penugasan role pengguna'),
('iam:user:revoke_session', 'iam', 'user', 'revoke_session', 'Putus Paksa Sesi Login', 'Mencabut token sesi aktif pengguna dari perangkat tertentu atau semua perangkat'),
('iam:role:read', 'iam', 'role', 'read', 'Lihat Daftar Role & Hak Akses', 'Melihat daftar peran beserta matriks izinnya'),
('iam:role:update', 'iam', 'role', 'update', 'Atur Matriks Permission Role', 'Menambah atau mencabut hak akses pada peran'),
('master:company:read', 'master', 'company', 'read', 'Lihat Data Perusahaan', 'Melihat profil badan hukum perusahaan'),
('master:outlet:create', 'master', 'outlet', 'create', 'Tambah Cabang Klinik', 'Mendaftarkan cabang klinik, gudang, atau kantor baru'),
('master:outlet:read', 'master', 'outlet', 'read', 'Lihat Daftar Cabang Klinik', 'Melihat daftar cabang klinik'),
('master:outlet:update', 'master', 'outlet', 'update', 'Ubah Data Cabang Klinik', 'Memperbarui informasi cabang klinik')
ON CONFLICT (code) DO NOTHING;

-- 5. Mapping Seluruh Permission Awal ke SUPER_ADMIN (Schema: iam)
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'SUPER_ADMIN'
ON CONFLICT DO NOTHING;
