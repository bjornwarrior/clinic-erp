-- Rollback PRD-019 Fase 2B: hapus aksi audit SIGNATURE_IMAGE_VIEW.
-- Kembalikan CHECK ke keadaan Fase 2A (SIGNATURE_RECORD & SIGNER_ASSIGNED tetap utuh).

DELETE FROM documents.document_access_logs WHERE action = 'SIGNATURE_IMAGE_VIEW';

ALTER TABLE documents.document_access_logs
    DROP CONSTRAINT IF EXISTS document_access_logs_action_check;

ALTER TABLE documents.document_access_logs
    ADD CONSTRAINT document_access_logs_action_check CHECK (action IN (
        'PREVIEW', 'PRINT', 'DOWNLOAD_PDF', 'COPY_TEXT',
        'PUBLIC_VERIFY_VALID', 'PUBLIC_VERIFY_REVOKED',
        'TEMPLATE_CREATE', 'TEMPLATE_DUPLICATE', 'TEMPLATE_UPDATE', 'TEMPLATE_DELETE',
        'SIGNATURE_RECORD', 'SIGNER_ASSIGNED'
    ));
