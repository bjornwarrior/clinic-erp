-- =============================================================================
-- ROLLBACK: KONSOLIDASI MASTER LIMBAH B3 KE SCHEMA MASTER
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. PULIHKAN TABEL waste.waste_categories (UUID) DARI master.waste_types
-- -----------------------------------------------------------------------------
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

INSERT INTO waste.waste_categories
    (category_code, category_name, hazard_classification, max_storage_days,
     default_unit_code, handling_instructions, is_active, created_at, updated_at)
SELECT wt.code, wt.name, wt.hazard_classification, wt.max_storage_days,
       wt.default_unit_code, wt.handling_instructions, wt.is_active, wt.created_at, wt.updated_at
FROM master.waste_types wt
ON CONFLICT (category_code) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 2. PULIHKAN FK UUID PADA TABEL LIMBAH
-- -----------------------------------------------------------------------------
ALTER TABLE waste.stock_write_off_items
    ADD COLUMN IF NOT EXISTS waste_category_id UUID;

UPDATE waste.stock_write_off_items i
SET waste_category_id = wc.id
FROM waste.waste_categories wc
JOIN master.waste_types wt ON wt.code = wc.category_code
WHERE i.waste_type_id = wt.id
  AND i.waste_category_id IS NULL;

ALTER TABLE waste.stock_write_off_items
    ALTER COLUMN waste_category_id SET NOT NULL;
ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_waste_category_id_fkey;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT stock_write_off_items_waste_category_id_fkey
    FOREIGN KEY (waste_category_id) REFERENCES waste.waste_categories(id);
ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_waste_type_id_fkey;
ALTER TABLE waste.stock_write_off_items
    DROP COLUMN IF EXISTS waste_type_id;

ALTER TABLE waste.clinical_waste_logs
    ADD COLUMN IF NOT EXISTS waste_category_id UUID;

UPDATE waste.clinical_waste_logs l
SET waste_category_id = wc.id
FROM waste.waste_categories wc
JOIN master.waste_types wt ON wt.code = wc.category_code
WHERE l.waste_type_id = wt.id
  AND l.waste_category_id IS NULL;

ALTER TABLE waste.clinical_waste_logs
    ALTER COLUMN waste_category_id SET NOT NULL;
ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_waste_category_id_fkey;
ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_waste_category_id_fkey
    FOREIGN KEY (waste_category_id) REFERENCES waste.waste_categories(id);
ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_waste_type_id_fkey;
ALTER TABLE waste.clinical_waste_logs
    DROP COLUMN IF EXISTS waste_type_id;

-- -----------------------------------------------------------------------------
-- 3. PULIHKAN KODE KEMASAN TPS LAMA
-- -----------------------------------------------------------------------------
ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_container_type_fkey;

UPDATE waste.clinical_waste_logs
SET container_type = CASE container_type
    WHEN 'KANTONG_KUNING' THEN 'YELLOW_BIOHAZARD_BAG'
    WHEN 'KONTAINER_TERTUTUP' THEN 'BROWN_PHARMA_BAG'
    WHEN 'JERIGEN_KIMIA' THEN 'RIGID_DRUM'
    ELSE container_type
END;

ALTER TABLE waste.clinical_waste_logs
    ALTER COLUMN container_type SET DEFAULT 'SAFETY_BOX';

ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_container_type_check;
ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_container_type_check CHECK (
        container_type IN ('SAFETY_BOX', 'YELLOW_BIOHAZARD_BAG', 'BROWN_PHARMA_BAG', 'RIGID_DRUM', 'OTHER')
    );

-- -----------------------------------------------------------------------------
-- 4. PULIHKAN KOLOM DEFAULT WASTE CATEGORY PADA PRODUK & BAHAN
-- -----------------------------------------------------------------------------
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);
ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);

UPDATE master.products p
SET default_waste_category_code = wt.code
FROM master.waste_types wt
WHERE p.default_waste_type_id = wt.id
  AND p.default_waste_category_code IS NULL;

UPDATE master.ingredients i
SET default_waste_category_code = wt.code
FROM master.waste_types wt
WHERE i.default_waste_type_id = wt.id
  AND i.default_waste_category_code IS NULL;

ALTER TABLE master.products DROP COLUMN IF EXISTS default_waste_type_id;
ALTER TABLE master.ingredients DROP COLUMN IF EXISTS default_waste_type_id;

-- -----------------------------------------------------------------------------
-- 5. PULIHKAN AUDIT LIMBAH KE UUID
-- -----------------------------------------------------------------------------
UPDATE waste.waste_audit_logs
SET entity_type = 'WASTE_CATEGORY'
WHERE entity_type = 'WASTE_TYPE';

UPDATE waste.waste_audit_logs
SET entity_id = gen_random_uuid()::text
WHERE entity_id !~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$';

ALTER TABLE waste.waste_audit_logs
    ALTER COLUMN entity_id TYPE UUID USING entity_id::uuid;

-- -----------------------------------------------------------------------------
-- 6. HAPUS MASTER KEMASAN & KOLOM TAMBAHAN WASTE TYPES
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS master.waste_container_types;

ALTER TABLE master.waste_types DROP COLUMN IF EXISTS handling_instructions;
ALTER TABLE master.waste_types DROP COLUMN IF EXISTS default_unit_code;
ALTER TABLE master.waste_types DROP COLUMN IF EXISTS max_storage_days;
ALTER TABLE master.waste_types DROP COLUMN IF EXISTS hazard_classification;

COMMIT;
