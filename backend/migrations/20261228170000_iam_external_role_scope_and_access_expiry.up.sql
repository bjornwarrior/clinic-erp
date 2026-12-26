-- Track IAM: cakupan role INTERNAL/EXTERNAL, masa berlaku akun, dan role
-- bawaan Auditor Eksternal yang hanya memiliki izin baca terverifikasi.

ALTER TABLE iam.roles
    ADD COLUMN IF NOT EXISTS role_scope VARCHAR(10) NOT NULL DEFAULT 'INTERNAL';

ALTER TABLE iam.roles
    DROP CONSTRAINT IF EXISTS chk_iam_roles_role_scope,
    DROP CONSTRAINT IF EXISTS chk_iam_roles_role_scope_values;

ALTER TABLE iam.roles
    ADD CONSTRAINT chk_iam_roles_role_scope
        CHECK (role_scope IN ('INTERNAL', 'EXTERNAL'));

ALTER TABLE iam.users
    ADD COLUMN IF NOT EXISTS access_expires_at TIMESTAMPTZ NULL;

-- Slot tanda tangan pihak eksternal dapat memakai sumber AUDITOR.
ALTER TABLE documents.template_signatories
    DROP CONSTRAINT IF EXISTS template_signatories_signer_source_check;

ALTER TABLE documents.template_signatories
    ADD CONSTRAINT template_signatories_signer_source_check
        CHECK (signer_source IN (
            'CREATOR', 'APPROVER', 'VENDOR', 'COURIER', 'RECEIVER', 'EMPLOYEE',
            'SUPERVISOR', 'HRD', 'WITNESS', 'PATIENT', 'AUDITOR', 'MANUAL'
        ));

-- Role bawaan Auditor Eksternal: dapat diedit administrator, bukan role sistem.
INSERT INTO iam.roles (
    code, name, data_scope, max_active_sessions, description,
    is_system, is_active, role_scope
)
VALUES (
    'EXTERNAL_AUDITOR',
    'Auditor Eksternal',
    'OUTLET',
    1,
    'Auditor eksternal dengan akses baca terverifikasi pada data klinik',
    FALSE,
    TRUE,
    'EXTERNAL'
)
ON CONFLICT (code) DO UPDATE SET
    role_scope = 'EXTERNAL',
    is_system = FALSE;

-- Hanya izin baca terverifikasi dari registry yang diberikan ke role eksternal.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.action = 'read'
WHERE r.code = 'EXTERNAL_AUDITOR'
ON CONFLICT DO NOTHING;
