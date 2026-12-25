-- PRD-019 Fase 1A: Manajemen Dokumen Digital (schema documents)
-- Catatan keputusan: UNIQUE snapshot memakai (document_type_code, source_document_ref,
-- template_id, template_version) agar dua template kustom berbeda pada versi 1 tidak
-- saling bertabrakan saat keduanya menerbitkan snapshot untuk dokumen yang sama.

CREATE SCHEMA IF NOT EXISTS documents;

-- 1. Registry resmi jenis dokumen (diisi lewat seed)
CREATE TABLE documents.document_types (
    id                      INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code                    VARCHAR(50) NOT NULL UNIQUE,
    name                    VARCHAR(120) NOT NULL,
    module                  VARCHAR(40) NOT NULL,
    required_permission     VARCHAR(100) NOT NULL,
    default_render_mode     VARCHAR(20) NOT NULL DEFAULT 'SNAPSHOT'
                            CHECK (default_render_mode IN ('LIVE', 'SNAPSHOT')),
    is_public_verifiable    BOOLEAN NOT NULL DEFAULT FALSE,
    public_masking_policy   VARCHAR(30) NOT NULL DEFAULT 'NONE'
                            CHECK (public_masking_policy IN ('NONE', 'STANDARD', 'MINIMAL_LETTER', 'VENDOR_BILL_SUMMARY')),
    available_placeholders  JSONB NOT NULL DEFAULT '[]'::jsonb,
    available_columns       JSONB NOT NULL DEFAULT '[]'::jsonb,
    supports_copy_text      BOOLEAN NOT NULL DEFAULT TRUE,
    is_system               BOOLEAN NOT NULL DEFAULT FALSE,
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. Master format penulisan dokumen (editable via UI Master)
CREATE TABLE documents.document_templates (
    id                          INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_type_id            INT NOT NULL REFERENCES documents.document_types(id),
    source_system_template_id   INT NULL REFERENCES documents.document_templates(id),
    company_id                  INT NULL REFERENCES master.companies(id),
    outlet_id                   INT NULL REFERENCES master.outlets(id),
    template_code               VARCHAR(60) NOT NULL,
    name                        VARCHAR(150) NOT NULL,
    version                     INT NOT NULL DEFAULT 1,
    header_text                 TEXT,
    title_template              VARCHAR(200) NOT NULL,
    subtitle_template           VARCHAR(250),
    body_intro_text             TEXT,
    body_closing_text           TEXT,
    is_need_consent             BOOLEAN NOT NULL DEFAULT FALSE,
    consent_title               VARCHAR(180),
    consent_text                TEXT,
    footer_text                 TEXT,
    end_note_text               TEXT,
    is_need_sign                BOOLEAN NOT NULL DEFAULT TRUE,
    layout_config               JSONB NOT NULL DEFAULT '{
        "paper_size": "A4",
        "orientation": "portrait",
        "margin_mm": {"top": 12, "right": 12, "bottom": 12, "left": 12},
        "show_logo": true,
        "show_company_header": true,
        "show_qr_verification": true,
        "show_page_number": true,
        "show_printed_meta": true,
        "show_copy_watermark": true
    }'::jsonb,
    columns_config              JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_system                   BOOLEAN NOT NULL DEFAULT FALSE,
    is_default                  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active                   BOOLEAN NOT NULL DEFAULT TRUE,
    effective_from              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by                  UUID,
    updated_by                  UUID,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_outlet_requires_company CHECK (outlet_id IS NULL OR company_id IS NOT NULL),
    CONSTRAINT chk_system_template_global CHECK (is_system = FALSE OR (company_id IS NULL AND outlet_id IS NULL))
);

-- Hanya boleh ada 1 template default aktif per scope (type + company + outlet)
CREATE UNIQUE INDEX uq_active_default_template
ON documents.document_templates (
    document_type_id,
    COALESCE(company_id, 0),
    COALESCE(outlet_id, 0)
)
WHERE is_default = TRUE AND is_active = TRUE;

-- Satu template bawaan sistem per jenis dokumen (menjaga idempotensi seed)
CREATE UNIQUE INDEX uq_system_template_per_type
ON documents.document_templates (document_type_id)
WHERE is_system = TRUE;

-- 3. Daftar slot tanda tangan per template (dinamis 1..N kotak)
CREATE TABLE documents.template_signatories (
    id              INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    template_id     INT NOT NULL REFERENCES documents.document_templates(id) ON DELETE CASCADE,
    slot_key        VARCHAR(40) NOT NULL,
    label           VARCHAR(100) NOT NULL,
    role_hint       VARCHAR(100),
    signer_source   VARCHAR(30) NOT NULL DEFAULT 'MANUAL'
                    CHECK (signer_source IN (
                        'CREATOR', 'APPROVER', 'VENDOR', 'COURIER', 'RECEIVER',
                        'EMPLOYEE', 'SUPERVISOR', 'HRD', 'WITNESS',
                        'PATIENT', 'MANUAL'
                    )),
    is_required     BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order      INT NOT NULL DEFAULT 1,
    UNIQUE (template_id, slot_key)
);

-- 4. Arsip/snapshot dokumen resmi + token verifikasi QR publik
CREATE TABLE documents.document_snapshots (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_type_code   VARCHAR(50) NOT NULL REFERENCES documents.document_types(code),
    source_document_ref  VARCHAR(64) NOT NULL,
    document_number      VARCHAR(80) NOT NULL,
    template_id          INT NOT NULL REFERENCES documents.document_templates(id),
    template_version     INT NOT NULL,
    rendered_template    JSONB NOT NULL,
    rendered_data        JSONB NOT NULL,
    content_sha256       CHAR(64) NOT NULL,
    verification_token   CHAR(43) UNIQUE,
    verification_status  VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
                         CHECK (verification_status IN ('ACTIVE', 'REVOKED', 'SUPERSEDED')),
    revoked_reason       TEXT,
    revoked_at           TIMESTAMPTZ,
    revoked_by_user_id   UUID,
    pdf_storage_key      TEXT,
    print_count          INT NOT NULL DEFAULT 0,
    last_printed_at      TIMESTAMPTZ,
    issued_by            UUID,
    issued_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (document_type_code, source_document_ref, template_id, template_version),
    CONSTRAINT chk_verification_token_format CHECK (
        verification_token IS NULL OR verification_token ~ '^[A-Za-z0-9_-]{43}$'
    )
);

CREATE INDEX idx_document_snapshots_source
ON documents.document_snapshots (document_type_code, source_document_ref);

CREATE UNIQUE INDEX uq_document_snapshots_verification_token
ON documents.document_snapshots (verification_token)
WHERE verification_token IS NOT NULL;

-- 5. Bukti tanda tangan/persetujuan aktual
CREATE TABLE documents.document_signatures (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    snapshot_id          UUID NOT NULL REFERENCES documents.document_snapshots(id) ON DELETE CASCADE,
    slot_key             VARCHAR(40) NOT NULL,
    signer_user_id       UUID,
    signer_name          VARCHAR(150) NOT NULL,
    signer_role          VARCHAR(100),
    signature_status     VARCHAR(25) NOT NULL DEFAULT 'SIGNED'
                         CHECK (signature_status IN ('SIGNED', 'REFUSED_TO_SIGN', 'PENDING')),
    consent_accepted     BOOLEAN NOT NULL DEFAULT TRUE,
    signature_image_key  TEXT,
    notes                TEXT,
    signed_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (snapshot_id, slot_key)
);

-- 6. Audit akses cetak/unduh/salin/verifikasi QR/perubahan template
CREATE TABLE documents.document_access_logs (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_type_code   VARCHAR(50) NOT NULL,
    source_document_ref  VARCHAR(64),
    snapshot_id          UUID REFERENCES documents.document_snapshots(id),
    template_id          INT REFERENCES documents.document_templates(id) ON DELETE SET NULL,
    action               VARCHAR(30) NOT NULL
                         CHECK (action IN (
                             'PREVIEW', 'PRINT', 'DOWNLOAD_PDF', 'COPY_TEXT',
                             'PUBLIC_VERIFY_VALID', 'PUBLIC_VERIFY_REVOKED',
                             'TEMPLATE_CREATE', 'TEMPLATE_DUPLICATE', 'TEMPLATE_UPDATE', 'TEMPLATE_DELETE'
                         )),
    is_copy              BOOLEAN NOT NULL DEFAULT FALSE,
    actor_user_id        UUID,
    actor_ip_hash        CHAR(64),
    user_agent           TEXT,
    notes                TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_document_access_logs_source
ON documents.document_access_logs (document_type_code, source_document_ref);
