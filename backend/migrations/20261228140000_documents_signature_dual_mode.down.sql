-- Rollback PRD-019 Fase 2A: hapus kolom dual-mode & aksi audit SIGNER_ASSIGNED.
-- Aksi SIGNATURE_RECORD dari Fase 1B tetap dipertahankan.

DELETE FROM documents.document_access_logs WHERE action = 'SIGNER_ASSIGNED';

ALTER TABLE documents.document_access_logs
    DROP CONSTRAINT IF EXISTS document_access_logs_action_check;

ALTER TABLE documents.document_access_logs
    ADD CONSTRAINT document_access_logs_action_check CHECK (action IN (
        'PREVIEW', 'PRINT', 'DOWNLOAD_PDF', 'COPY_TEXT',
        'PUBLIC_VERIFY_VALID', 'PUBLIC_VERIFY_REVOKED',
        'TEMPLATE_CREATE', 'TEMPLATE_DUPLICATE', 'TEMPLATE_UPDATE', 'TEMPLATE_DELETE',
        'SIGNATURE_RECORD'
    ));

DROP INDEX IF EXISTS documents.idx_document_signatures_assigned_pending;

ALTER TABLE documents.document_signatures
    DROP CONSTRAINT IF EXISTS document_signatures_capture_method_check,
    DROP CONSTRAINT IF EXISTS document_signatures_signing_mode_check;

ALTER TABLE documents.document_signatures
    DROP COLUMN IF EXISTS actor_ip_hash,
    DROP COLUMN IF EXISTS signature_sha256,
    DROP COLUMN IF EXISTS capture_method,
    DROP COLUMN IF EXISTS signing_mode,
    DROP COLUMN IF EXISTS captured_by_user_id,
    DROP COLUMN IF EXISTS assigned_user_id;
