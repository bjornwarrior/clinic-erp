-- Rollback Track IAM: hapus role Auditor Eksternal, cakupan role, dan masa berlaku akun.

DELETE FROM iam.roles WHERE code = 'EXTERNAL_AUDITOR';

ALTER TABLE documents.template_signatories
    DROP CONSTRAINT IF EXISTS template_signatories_signer_source_check;

ALTER TABLE documents.template_signatories
    ADD CONSTRAINT template_signatories_signer_source_check
        CHECK (signer_source IN (
            'CREATOR', 'APPROVER', 'VENDOR', 'COURIER', 'RECEIVER', 'EMPLOYEE',
            'SUPERVISOR', 'HRD', 'WITNESS', 'PATIENT', 'MANUAL'
        ));

ALTER TABLE iam.users
    DROP COLUMN IF EXISTS access_expires_at;

ALTER TABLE iam.roles
    DROP CONSTRAINT IF EXISTS chk_iam_roles_role_scope,
    DROP CONSTRAINT IF EXISTS chk_iam_roles_role_scope_values;

ALTER TABLE iam.roles
    DROP COLUMN IF EXISTS role_scope;
