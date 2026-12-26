-- PRD-019 Fase 2A: dual-mode signature core, signer assignment & pending inbox.
-- Additive & idempotent migration. Existing Fase 1A/1B audit actions (including
-- SIGNATURE_RECORD) are preserved.

ALTER TABLE documents.document_signatures
    ADD COLUMN IF NOT EXISTS assigned_user_id UUID NULL,
    ADD COLUMN IF NOT EXISTS captured_by_user_id UUID NULL,
    ADD COLUMN IF NOT EXISTS signing_mode VARCHAR(20) NOT NULL DEFAULT 'SHARED_DEVICE',
    ADD COLUMN IF NOT EXISTS capture_method VARCHAR(20) NULL,
    ADD COLUMN IF NOT EXISTS signature_sha256 CHAR(64) NULL,
    ADD COLUMN IF NOT EXISTS actor_ip_hash CHAR(64) NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'document_signatures_signing_mode_check'
          AND conrelid = 'documents.document_signatures'::regclass
    ) THEN
        ALTER TABLE documents.document_signatures
            ADD CONSTRAINT document_signatures_signing_mode_check
            CHECK (signing_mode IN ('SELF_DEVICE', 'SHARED_DEVICE', 'SIGNING_LINK'));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'document_signatures_capture_method_check'
          AND conrelid = 'documents.document_signatures'::regclass
    ) THEN
        ALTER TABLE documents.document_signatures
            ADD CONSTRAINT document_signatures_capture_method_check
            CHECK (capture_method IN ('DRAW', 'UPLOAD', 'NONE'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_document_signatures_assigned_pending
    ON documents.document_signatures (assigned_user_id, signature_status)
    WHERE assigned_user_id IS NOT NULL AND signature_status = 'PENDING';

ALTER TABLE documents.document_access_logs
    DROP CONSTRAINT IF EXISTS document_access_logs_action_check;

ALTER TABLE documents.document_access_logs
    ADD CONSTRAINT document_access_logs_action_check CHECK (action IN (
        'PREVIEW', 'PRINT', 'DOWNLOAD_PDF', 'COPY_TEXT',
        'PUBLIC_VERIFY_VALID', 'PUBLIC_VERIFY_REVOKED',
        'TEMPLATE_CREATE', 'TEMPLATE_DUPLICATE', 'TEMPLATE_UPDATE', 'TEMPLATE_DELETE',
        'SIGNATURE_RECORD', 'SIGNER_ASSIGNED'
    ));
