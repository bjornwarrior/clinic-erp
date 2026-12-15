-- =============================================================================
-- KONSOLIDASI MASTER LIMBAH B3 KE SCHEMA MASTER (HYBRID INT ID)
-- =============================================================================
-- Gelombang 1:
--   1. Perluas master.waste_types dengan klasifikasi bahaya, masa simpan,
--      satuan default, dan instruksi penanganan.
--   2. Salin/sinkronkan waste.waste_categories (UUID) -> master.waste_types (INT).
--   3. Buat master.waste_container_types (INT IDENTITY) + seed dasar.
--   4. Pindahkan FK limbah dari UUID ke INT (stock_write_off_items,
--      clinical_waste_logs, products, ingredients).
--   5. Rekonsiliasi kode kemasan TPS dan hapus waste.waste_categories.
--
-- Idempoten dan aman dijalankan pada database dengan data demo yang sudah ada.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. PERLUASAN MASTER.WASTE_TYPES
-- -----------------------------------------------------------------------------
ALTER TABLE master.waste_types
    ADD COLUMN IF NOT EXISTS hazard_classification VARCHAR(40) NOT NULL DEFAULT 'GENERAL_MEDICAL',
    ADD COLUMN IF NOT EXISTS max_storage_days INT NOT NULL DEFAULT 90,
    ADD COLUMN IF NOT EXISTS default_unit_code VARCHAR(20) NOT NULL DEFAULT 'KG',
    ADD COLUMN IF NOT EXISTS handling_instructions TEXT;

ALTER TABLE master.waste_types
    DROP CONSTRAINT IF EXISTS waste_types_hazard_classification_check;
ALTER TABLE master.waste_types
    ADD CONSTRAINT waste_types_hazard_classification_check CHECK (
        hazard_classification IN (
            'INFECTIOUS', 'SHARPS', 'PHARMACEUTICAL', 'CONTAMINATED_PACKAGING',
            'CHEMICAL', 'GENERAL_MEDICAL'
        )
    );

ALTER TABLE master.waste_types
    DROP CONSTRAINT IF EXISTS waste_types_max_storage_days_check;
ALTER TABLE master.waste_types
    ADD CONSTRAINT waste_types_max_storage_days_check CHECK (max_storage_days >= 1);

-- -----------------------------------------------------------------------------
-- 2. SALIN/SINKRONKAN waste.waste_categories -> master.waste_types
-- -----------------------------------------------------------------------------
DO $$
BEGIN
    IF to_regclass('waste.waste_categories') IS NOT NULL THEN
        INSERT INTO master.waste_types
            (code, name, waste_class, hazard_classification, max_storage_days,
             default_unit_code, handling_instructions, is_active, created_at, updated_at)
        SELECT wc.category_code,
               wc.category_name,
               CASE wc.hazard_classification
                   WHEN 'INFECTIOUS' THEN 'MEDICAL'
                   WHEN 'SHARPS' THEN 'SHARP'
                   WHEN 'CHEMICAL' THEN 'LIQUID'
                   WHEN 'GENERAL_MEDICAL' THEN 'OTHER'
                   ELSE 'B3'
               END,
               wc.hazard_classification,
               wc.max_storage_days,
               wc.default_unit_code,
               wc.handling_instructions,
               wc.is_active,
               wc.created_at,
               wc.updated_at
        FROM waste.waste_categories wc
        ON CONFLICT (code) DO UPDATE SET
            name = EXCLUDED.name,
            waste_class = EXCLUDED.waste_class,
            hazard_classification = EXCLUDED.hazard_classification,
            max_storage_days = EXCLUDED.max_storage_days,
            default_unit_code = EXCLUDED.default_unit_code,
            handling_instructions = EXCLUDED.handling_instructions,
            is_active = EXCLUDED.is_active,
            updated_at = CURRENT_TIMESTAMP;
    END IF;
END $$;

-- -----------------------------------------------------------------------------
-- 3. MASTER.WASTE_CONTAINER_TYPES (INT IDENTITY) + SEED DASAR
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS master.waste_container_types (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(40) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO master.waste_container_types (code, name, description, is_active) VALUES
    ('KANTONG_KUNING', 'Kantong Plastik Kuning Medis', 'Kantong biohazard kuning untuk limbah infeksius lunak.', TRUE),
    ('SAFETY_BOX', 'Safety Box Benda Tajam', 'Wadah tahan tusuk untuk jarum suntik dan benda tajam medis.', TRUE),
    ('JERIGEN_KIMIA', 'Jerigen Limbah Kimia', 'Jerigen kedap untuk reagen dan bahan kimia medis.', TRUE),
    ('KONTAINER_TERTUTUP', 'Kontainer Tertutup Vials', 'Kontainer tertutup untuk vial dan kemasan bekas injeksi.', TRUE)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    is_active = TRUE,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 4. DEFAULT WASTE TYPE PADA PRODUK & BAHAN
-- -----------------------------------------------------------------------------
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS default_waste_type_id INT REFERENCES master.waste_types(id);
ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS default_waste_type_id INT REFERENCES master.waste_types(id);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'master' AND table_name = 'products'
          AND column_name = 'default_waste_category_code'
    ) THEN
        UPDATE master.products p
        SET default_waste_type_id = wt.id
        FROM master.waste_types wt
        WHERE p.default_waste_type_id IS NULL
          AND p.default_waste_category_code = wt.code;
        ALTER TABLE master.products DROP COLUMN default_waste_category_code;
    END IF;

    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'master' AND table_name = 'ingredients'
          AND column_name = 'default_waste_category_code'
    ) THEN
        UPDATE master.ingredients i
        SET default_waste_type_id = wt.id
        FROM master.waste_types wt
        WHERE i.default_waste_type_id IS NULL
          AND i.default_waste_category_code = wt.code;
        ALTER TABLE master.ingredients DROP COLUMN default_waste_category_code;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_products_default_waste_type ON master.products(default_waste_type_id);
CREATE INDEX IF NOT EXISTS idx_ingredients_default_waste_type ON master.ingredients(default_waste_type_id);

-- -----------------------------------------------------------------------------
-- 5. MIGRASI FK UUID -> INT PADA TABEL LIMBAH
-- -----------------------------------------------------------------------------
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'waste' AND table_name = 'stock_write_off_items'
          AND column_name = 'waste_category_id'
    ) THEN
        ALTER TABLE waste.stock_write_off_items
            ADD COLUMN IF NOT EXISTS waste_type_id INT;

        UPDATE waste.stock_write_off_items i
        SET waste_type_id = wt.id
        FROM waste.waste_categories wc
        JOIN master.waste_types wt ON wt.code = wc.category_code
        WHERE i.waste_category_id = wc.id
          AND i.waste_type_id IS NULL;

        ALTER TABLE waste.stock_write_off_items
            ALTER COLUMN waste_type_id SET NOT NULL;
        ALTER TABLE waste.stock_write_off_items
            DROP COLUMN waste_category_id;
    END IF;
END $$;

ALTER TABLE waste.stock_write_off_items
    DROP CONSTRAINT IF EXISTS stock_write_off_items_waste_type_id_fkey;
ALTER TABLE waste.stock_write_off_items
    ADD CONSTRAINT stock_write_off_items_waste_type_id_fkey
    FOREIGN KEY (waste_type_id) REFERENCES master.waste_types(id);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'waste' AND table_name = 'clinical_waste_logs'
          AND column_name = 'waste_category_id'
    ) THEN
        ALTER TABLE waste.clinical_waste_logs
            ADD COLUMN IF NOT EXISTS waste_type_id INT;

        UPDATE waste.clinical_waste_logs l
        SET waste_type_id = wt.id
        FROM waste.waste_categories wc
        JOIN master.waste_types wt ON wt.code = wc.category_code
        WHERE l.waste_category_id = wc.id
          AND l.waste_type_id IS NULL;

        ALTER TABLE waste.clinical_waste_logs
            ALTER COLUMN waste_type_id SET NOT NULL;
        ALTER TABLE waste.clinical_waste_logs
            DROP COLUMN waste_category_id;
    END IF;
END $$;

ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_waste_type_id_fkey;
ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_waste_type_id_fkey
    FOREIGN KEY (waste_type_id) REFERENCES master.waste_types(id);

CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_waste_type ON waste.stock_write_off_items(waste_type_id);
CREATE INDEX IF NOT EXISTS idx_clinical_waste_logs_waste_type ON waste.clinical_waste_logs(waste_type_id);
CREATE INDEX IF NOT EXISTS idx_clinical_waste_logs_outlet_type_date
    ON waste.clinical_waste_logs(outlet_id, waste_type_id, generated_at DESC);

-- -----------------------------------------------------------------------------
-- 6. REKONSILIASI KODE KEMASAN TPS -> MASTER.WASTE_CONTAINER_TYPES
-- -----------------------------------------------------------------------------
ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_container_type_check;

UPDATE waste.clinical_waste_logs
SET container_type = CASE container_type
    WHEN 'YELLOW_BIOHAZARD_BAG' THEN 'KANTONG_KUNING'
    WHEN 'BROWN_PHARMA_BAG' THEN 'KONTAINER_TERTUTUP'
    WHEN 'RIGID_DRUM' THEN 'JERIGEN_KIMIA'
    WHEN 'OTHER' THEN 'KONTAINER_TERTUTUP'
    ELSE container_type
END
WHERE container_type IN ('YELLOW_BIOHAZARD_BAG', 'BROWN_PHARMA_BAG', 'RIGID_DRUM', 'OTHER');

ALTER TABLE waste.clinical_waste_logs
    ALTER COLUMN container_type SET DEFAULT 'KANTONG_KUNING';

ALTER TABLE waste.clinical_waste_logs
    DROP CONSTRAINT IF EXISTS clinical_waste_logs_container_type_fkey;
ALTER TABLE waste.clinical_waste_logs
    ADD CONSTRAINT clinical_waste_logs_container_type_fkey
    FOREIGN KEY (container_type) REFERENCES master.waste_container_types(code)
    ON UPDATE CASCADE;

-- -----------------------------------------------------------------------------
-- 7. AUDIT LIMBAH: ENTITY_ID TEXT AGAR MENERIMA ID INT MASTER
-- -----------------------------------------------------------------------------
ALTER TABLE waste.waste_audit_logs
    ALTER COLUMN entity_id TYPE TEXT USING entity_id::text;

UPDATE waste.waste_audit_logs
SET entity_type = 'WASTE_TYPE'
WHERE entity_type = 'WASTE_CATEGORY';

-- -----------------------------------------------------------------------------
-- 8. HAPUS TABEL REDUNDAN
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS waste.waste_categories;

COMMIT;
