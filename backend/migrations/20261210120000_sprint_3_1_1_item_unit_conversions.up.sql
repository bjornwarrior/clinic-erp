-- =============================================================================
-- Sprint 3.1.1 — Multi-UoM Conversion per Item (master.item_unit_conversions)
-- Idempoten: aman dijalankan ulang (IF NOT EXISTS / DO blocks).
--
-- CATATAN TIPE DATA (mengikuti skema aktual proyek):
--   master.products(id), master.ingredients(id), master.units(id) -> INT IDENTITY
--   inventory.*                                                   -> UUID
--   audit logs                                                    -> BIGINT IDENTITY
--
-- Prinsip single base unit:
--   master.products.unit_id / master.ingredients.unit_id tetap menjadi Satuan
--   Dasar Stok. Tabel ini hanya menyimpan rasio kemasan alternatif terhadap
--   satuan dasar (mis. 1 Box = 10 Vial).
-- =============================================================================

BEGIN;

CREATE TABLE IF NOT EXISTS master.item_unit_conversions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id) ON DELETE CASCADE,
    ingredient_id INT REFERENCES master.ingredients(id) ON DELETE CASCADE,
    from_unit_id INT NOT NULL REFERENCES master.units(id),
    to_unit_id INT NOT NULL REFERENCES master.units(id),
    conversion_factor NUMERIC(18,4) NOT NULL CHECK (conversion_factor > 0),
    is_default_purchase BOOLEAN NOT NULL DEFAULT false,
    is_default_sales BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- CHECK eksklusif product_id / ingredient_id sesuai item_type.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_item_uom_ref'
    ) THEN
        ALTER TABLE master.item_unit_conversions
            ADD CONSTRAINT chk_item_uom_ref CHECK (
                (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
                (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
            );
    END IF;
END $$;

-- Satuan asal dan tujuan tidak boleh sama.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_distinct_item_units'
    ) THEN
        ALTER TABLE master.item_unit_conversions
            ADD CONSTRAINT chk_distinct_item_units CHECK (from_unit_id <> to_unit_id);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uk_item_uom_product
    ON master.item_unit_conversions (product_id, from_unit_id)
    WHERE product_id IS NOT NULL AND is_active = true;

CREATE UNIQUE INDEX IF NOT EXISTS uk_item_uom_ingredient
    ON master.item_unit_conversions (ingredient_id, from_unit_id)
    WHERE ingredient_id IS NOT NULL AND is_active = true;

CREATE INDEX IF NOT EXISTS idx_item_uom_lookup
    ON master.item_unit_conversions (item_type, product_id, ingredient_id)
    WHERE is_active = true;

COMMIT;
