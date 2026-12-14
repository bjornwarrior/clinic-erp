-- =============================================================================
-- MIGRASI SPRINT 3.4: MODUL LIMBAH MEDIS B3 & PEMUSNAHAN STOK (waste)
-- Standar: PostgreSQL 15+ | Hybrid ID (master=INT, transaksi=UUID, audit=BIGINT)
-- Catatan: skema aktual proyek memakai iam.users(id) UUID sebagai referensi
-- pengguna (tidak ada master.users), sehingga kolom pengguna memakai UUID.
-- =============================================================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS waste;

-- -----------------------------------------------------------------------------
-- BAGIAN A: PERLUASAN MASTER DATA (VIAL KEMBALI & TRANSPORTER B3)
-- -----------------------------------------------------------------------------
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS requires_empty_container_return BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);

ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS requires_empty_container_return BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);

ALTER TABLE master.vendors
    ADD COLUMN IF NOT EXISTS is_hazardous_waste_transporter BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS environmental_license_number VARCHAR(100);

-- -----------------------------------------------------------------------------
-- BAGIAN B: 8 TABEL UTAMA SKEMA WASTE
-- -----------------------------------------------------------------------------

-- 1. MASTER KLASIFIKASI LIMBAH MEDIS B3 (KLHK)
CREATE TABLE IF NOT EXISTS waste.waste_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category_code VARCHAR(30) NOT NULL UNIQUE,
    category_name VARCHAR(150) NOT NULL,
    hazard_classification VARCHAR(40) NOT NULL
        CHECK (hazard_classification IN ('INFECTIOUS', 'SHARPS', 'PHARMACEUTICAL', 'CONTAMINATED_PACKAGING', 'CHEMICAL', 'GENERAL_MEDICAL')),
    max_storage_days INT NOT NULL DEFAULT 90 CHECK (max_storage_days >= 1),
    default_unit_code VARCHAR(20) NOT NULL DEFAULT 'KG',
    handling_instructions TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. HEADER PEMUSNAHAN STOK (STOCK WRITE-OFF)
CREATE TABLE IF NOT EXISTS waste.stock_write_offs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    write_off_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),

    write_off_reason VARCHAR(40) NOT NULL
        CHECK (write_off_reason IN ('EXPIRED', 'DAMAGED_IN_STORAGE', 'CONTAMINATED', 'OPENED_VIAL_LEFTOVER', 'RECALLED_NON_RETURNABLE', 'OTHER')),
    reason_notes TEXT NOT NULL,
    evidence_photo_url TEXT,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED', 'CANCELLED')),
    total_cost_of_goods_sold_loss NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_cost_of_goods_sold_loss >= 0),
    total_estimated_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_estimated_weight_kilogram >= 0),

    requested_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    submitted_at TIMESTAMPTZ,
    approved_by_user_id UUID REFERENCES iam.users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. DETAIL BATCH ITEM PEMUSNAHAN STOK
CREATE TABLE IF NOT EXISTS waste.stock_write_off_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_write_off_id UUID NOT NULL REFERENCES waste.stock_write_offs(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    batch_id UUID NOT NULL REFERENCES inventory.item_batches(id),

    waste_category_id UUID NOT NULL REFERENCES waste.waste_categories(id),
    quantity_written_off NUMERIC(18, 4) NOT NULL CHECK (quantity_written_off > 0),
    unit_cost_of_goods_sold NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost_of_goods_sold >= 0),
    total_cost_of_goods_sold_loss NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_cost_of_goods_sold_loss >= 0),
    estimated_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (estimated_weight_kilogram >= 0),
    stock_reservation_id UUID REFERENCES inventory.stock_reservations(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_stock_write_off_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 4. BUKU CATATAN TIMBULAN TPS LIMBAH B3 CABANG
CREATE TABLE IF NOT EXISTS waste.clinical_waste_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    waste_log_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    waste_category_id UUID NOT NULL REFERENCES waste.waste_categories(id),

    source_type VARCHAR(30) NOT NULL
        CHECK (source_type IN ('STOCK_WRITE_OFF', 'CLINICAL_TREATMENT', 'MANUAL_TPS_ENTRY', 'EMPTY_VIAL_COLLECTION')),
    source_document_id UUID,
    source_document_number VARCHAR(60),

    weight_kilogram NUMERIC(18, 4) NOT NULL CHECK (weight_kilogram > 0),
    container_count INT NOT NULL DEFAULT 1 CHECK (container_count >= 1),
    container_type VARCHAR(40) NOT NULL DEFAULT 'SAFETY_BOX'
        CHECK (container_type IN ('SAFETY_BOX', 'YELLOW_BIOHAZARD_BAG', 'BROWN_PHARMA_BAG', 'RIGID_DRUM', 'OTHER')),
    storage_location_code VARCHAR(60),

    generated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    storage_deadline_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(30) NOT NULL DEFAULT 'STORED_IN_TPS'
        CHECK (status IN ('STORED_IN_TPS', 'SCHEDULED_FOR_PICKUP', 'HANDED_OVER', 'CERTIFIED_DESTROYED')),

    recorded_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. MANIFEST PENGANGKUTAN LIMBAH B3 (FESTRONIK KLHK)
CREATE TABLE IF NOT EXISTS waste.waste_manifests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    manifest_number VARCHAR(50) NOT NULL UNIQUE,
    festronik_manifest_number VARCHAR(100),
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    transporter_vendor_id INT NOT NULL REFERENCES master.vendors(id),

    vehicle_plate_number VARCHAR(30) NOT NULL,
    driver_name VARCHAR(120) NOT NULL,
    driver_license_number VARCHAR(60),
    internal_witness_name VARCHAR(120) NOT NULL,

    pickup_scheduled_at TIMESTAMPTZ,
    handed_over_at TIMESTAMPTZ,
    total_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_weight_kilogram >= 0),
    total_containers INT NOT NULL DEFAULT 0 CHECK (total_containers >= 0),

    handover_photo_url TEXT,
    destruction_certificate_number VARCHAR(100),
    destruction_certificate_url TEXT,
    certified_destroyed_at TIMESTAMPTZ,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'HANDED_OVER', 'CERTIFIED_DESTROYED', 'CANCELLED')),
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6. RINCIAN TIMBULAN TPS PADA MANIFEST PENGANGKUTAN
CREATE TABLE IF NOT EXISTS waste.waste_manifest_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    waste_manifest_id UUID NOT NULL REFERENCES waste.waste_manifests(id) ON DELETE CASCADE,
    clinical_waste_log_id UUID NOT NULL UNIQUE REFERENCES waste.clinical_waste_logs(id),
    weight_kilogram NUMERIC(18, 4) NOT NULL CHECK (weight_kilogram > 0),
    container_count INT NOT NULL DEFAULT 1 CHECK (container_count >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7. REKONSILIASI VIAL / KEMASAN BEKAS INJEKSI CABANG
CREATE TABLE IF NOT EXISTS waste.empty_container_reconciliations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reconciliation_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    reconciliation_date DATE NOT NULL DEFAULT CURRENT_DATE,

    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    expected_consumed_quantity NUMERIC(18, 4) NOT NULL CHECK (expected_consumed_quantity >= 0),
    returned_empty_quantity NUMERIC(18, 4) NOT NULL CHECK (returned_empty_quantity >= 0),
    variance_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0,
    discrepancy_notes TEXT,

    verified_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_empty_container_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 8. AUDIT LOG MODUL WASTE (BIGINT IDENTITY)
CREATE TABLE IF NOT EXISTS waste.waste_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    action VARCHAR(40) NOT NULL,
    actor_user_id UUID REFERENCES iam.users(id),
    actor_name VARCHAR(150),
    outlet_id INT REFERENCES master.outlets(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- BAGIAN C: PERLUASAN RESERVASI STOK UNTUK PEMUSNAHAN (WRITE_OFF)
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_reservation_type_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_reservation_type_check CHECK (
        reservation_type IN ('ORDER', 'HOLD', 'PRE_ORDER', 'TRANSFER', 'TREATMENT', 'WRITE_OFF')
    );

ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_source_type_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_source_type_check CHECK (
        source_type IN ('PENDING_TX', 'FULFILLMENT', 'TRANSFER', 'TREATMENT', 'MANUAL', 'WRITE_OFF')
    );

ALTER TABLE inventory.stock_reservations
    DROP CONSTRAINT IF EXISTS stock_reservations_status_check;
ALTER TABLE inventory.stock_reservations
    ADD CONSTRAINT stock_reservations_status_check CHECK (
        status IN ('ACTIVE', 'CONSUMED', 'RELEASED', 'EXPIRED', 'FULFILLED')
    );

-- -----------------------------------------------------------------------------
-- BAGIAN D: INDEKS PERFORMA & FILTER SERVER-SIDE
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_stock_write_offs_outlet_status ON waste.stock_write_offs(outlet_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_parent ON waste.stock_write_off_items(stock_write_off_id);
CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_batch ON waste.stock_write_off_items(batch_id);
CREATE INDEX IF NOT EXISTS idx_clinical_waste_logs_outlet_status ON waste.clinical_waste_logs(outlet_id, status, storage_deadline_at ASC);
CREATE INDEX IF NOT EXISTS idx_waste_manifests_outlet_status ON waste.waste_manifests(outlet_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_empty_container_recon_outlet_date ON waste.empty_container_reconciliations(outlet_id, reconciliation_date DESC);
CREATE INDEX IF NOT EXISTS idx_waste_audit_logs_entity ON waste.waste_audit_logs(entity_type, entity_id, created_at DESC);

-- -----------------------------------------------------------------------------
-- BAGIAN E: RBAC IZIN BARU & PEMETAAN ROLE
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('waste:category:read',          'waste', 'category',       'read',      'Lihat Kategori Limbah B3',        'Melihat master klasifikasi limbah medis B3'),
    ('waste:category:manage',        'waste', 'category',       'manage',    'Kelola Kategori Limbah B3',       'Membuat dan mengubah klasifikasi limbah medis B3'),
    ('waste:write_off:read',         'waste', 'write_off',      'read',      'Lihat Pemusnahan Stok',           'Melihat daftar dan detail pemusnahan stok (WOF)'),
    ('waste:write_off:create',       'waste', 'write_off',      'create',    'Buat Pemusnahan Stok',            'Membuat draf dan mengajukan pemusnahan stok'),
    ('waste:write_off:approve',      'waste', 'write_off',      'approve',   'Setujui Pemusnahan Stok',         'Menyetujui atau menolak pemusnahan stok'),
    ('waste:log:read',               'waste', 'log',            'read',      'Lihat Buku TPS Limbah',           'Melihat buku catatan timbulan limbah TPS cabang'),
    ('waste:log:create',             'waste', 'log',            'create',    'Catat Timbulan Limbah TPS',       'Mencatat timbulan limbah medis B3 ke TPS cabang'),
    ('waste:manifest:read',          'waste', 'manifest',       'read',      'Lihat Manifest Pengangkutan B3',  'Melihat manifest pengangkutan limbah B3'),
    ('waste:manifest:create',        'waste', 'manifest',       'create',    'Buat Manifest Pengangkutan B3',   'Membuat draf manifest pengangkutan limbah B3'),
    ('waste:manifest:handover',      'waste', 'manifest',       'handover',  'Serah Terima Manifest B3',        'Mencatat serah terima limbah ke transporter berizin'),
    ('waste:manifest:certify',       'waste', 'manifest',       'certify',   'Unggah Sertifikat Pemusnahan',    'Mengunggah sertifikat pemusnahan akhir B3'),
    ('waste:reconciliation:read',    'waste', 'reconciliation', 'read',      'Lihat Rekonsiliasi Vial Bekas',   'Melihat rekonsiliasi vial dan kemasan bekas'),
    ('waste:reconciliation:create',  'waste', 'reconciliation', 'create',    'Buat Rekonsiliasi Vial Bekas',    'Mencatat rekonsiliasi vial dan kemasan bekas'),
    ('waste:audit:read',             'waste', 'audit',          'read',      'Lihat Audit Limbah Medis',        'Melihat jejak audit modul limbah medis')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- SUPER_ADMIN & HO_MANAGER: seluruh izin modul waste.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'HO_MANAGER')
  AND p.code LIKE 'waste:%'
ON CONFLICT DO NOTHING;

-- INVENTORY_MGR & APOTEKER: pengelolaan operasional penuh.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('INVENTORY_MGR', 'APOTEKER')
  AND p.code LIKE 'waste:%'
ON CONFLICT DO NOTHING;

-- BRANCH_MGR: pengajuan pemusnahan, buku TPS, manifest baca, rekonsiliasi, audit.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
    'waste:category:read', 'waste:write_off:read', 'waste:write_off:create',
    'waste:log:read', 'waste:log:create', 'waste:manifest:read',
    'waste:reconciliation:read', 'waste:reconciliation:create', 'waste:audit:read'
  )
ON CONFLICT DO NOTHING;

-- PERAWAT: pencatatan timbulan TPS & rekonsiliasi vial bekas.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'PERAWAT'
  AND p.code IN (
    'waste:category:read', 'waste:log:read', 'waste:log:create',
    'waste:manifest:read', 'waste:reconciliation:read',
    'waste:reconciliation:create', 'waste:audit:read'
  )
ON CONFLICT DO NOTHING;

-- FINANCE_MGR: visibilitas kerugian HPP & audit.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'FINANCE_MGR'
  AND p.code IN ('waste:category:read', 'waste:write_off:read', 'waste:audit:read')
ON CONFLICT DO NOTHING;

COMMIT;
