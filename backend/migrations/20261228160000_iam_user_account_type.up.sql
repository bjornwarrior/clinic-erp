-- Track IAM: tipe akun INTERNAL/EXTERNAL pada iam.users.
-- Relasi 1:1 karyawan tetap memakai hr.employees.user_id sebagai satu-satunya sumber kebenaran.
-- Indeks unik parsial yang setara sudah tersedia: hr.employees.uk_employees_user_active
--   ON hr.employees(user_id) WHERE user_id IS NOT NULL
-- sehingga migrasi ini tidak membuat indeks duplikat.

ALTER TABLE iam.users
    ADD COLUMN IF NOT EXISTS user_type           VARCHAR(20) NOT NULL DEFAULT 'INTERNAL',
    ADD COLUMN IF NOT EXISTS external_party_type VARCHAR(30) NULL,
    ADD COLUMN IF NOT EXISTS external_party_ref  VARCHAR(64) NULL;

ALTER TABLE iam.users
    DROP CONSTRAINT IF EXISTS chk_iam_users_type,
    DROP CONSTRAINT IF EXISTS chk_iam_users_external_party_type,
    DROP CONSTRAINT IF EXISTS chk_iam_users_internal_external_consistency;

ALTER TABLE iam.users
    ADD CONSTRAINT chk_iam_users_type
        CHECK (user_type IN ('INTERNAL', 'EXTERNAL')),
    ADD CONSTRAINT chk_iam_users_external_party_type
        CHECK (
            external_party_type IS NULL
            OR external_party_type IN ('VENDOR', 'COURIER', 'AUDITOR', 'PATIENT', 'OTHER')
        ),
    ADD CONSTRAINT chk_iam_users_internal_external_consistency
        CHECK (
            (user_type = 'INTERNAL' AND external_party_type IS NULL AND external_party_ref IS NULL)
            OR (user_type = 'EXTERNAL')
        );

-- Seluruh akun lama otomatis menjadi INTERNAL melalui DEFAULT 'INTERNAL'.
-- Tidak ada penautan karyawan otomatis berdasarkan nama.
