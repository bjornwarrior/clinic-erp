-- Rollback Track IAM: hapus tipe akun INTERNAL/EXTERNAL pada iam.users.
-- Relasi 1:1 karyawan tetap aman karena tetap bersumber dari hr.employees.user_id.

ALTER TABLE iam.users
    DROP CONSTRAINT IF EXISTS chk_iam_users_internal_external_consistency,
    DROP CONSTRAINT IF EXISTS chk_iam_users_external_party_type,
    DROP CONSTRAINT IF EXISTS chk_iam_users_type;

ALTER TABLE iam.users
    DROP COLUMN IF EXISTS external_party_ref,
    DROP COLUMN IF EXISTS external_party_type,
    DROP COLUMN IF EXISTS user_type;
