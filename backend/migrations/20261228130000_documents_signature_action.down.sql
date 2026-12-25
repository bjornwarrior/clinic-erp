-- Rollback PRD-019 Fase 1B: hapus dukungan aksi audit SIGNATURE_RECORD
DELETE FROM documents.document_access_logs WHERE action = 'SIGNATURE_RECORD';

ALTER TABLE documents.document_access_logs
    DROP CONSTRAINT IF EXISTS document_access_logs_action_check;

ALTER TABLE documents.document_access_logs
    ADD CONSTRAINT document_access_logs_action_check CHECK (action IN (
        'PREVIEW', 'PRINT', 'DOWNLOAD_PDF', 'COPY_TEXT',
        'PUBLIC_VERIFY_VALID', 'PUBLIC_VERIFY_REVOKED',
        'TEMPLATE_CREATE', 'TEMPLATE_DUPLICATE', 'TEMPLATE_UPDATE', 'TEMPLATE_DELETE'
    ));
