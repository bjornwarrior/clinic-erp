-- =============================================================================
-- Rollback Sprint 3.1 — Modul Inventory & Penyempurnaan Master Catalog BOM
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. Hapus role & permission inventory
-- -----------------------------------------------------------------------------
DELETE FROM iam.role_permissions rp
 USING iam.permissions p
 WHERE rp.permission_id = p.id AND p.module = 'inventory';

DELETE FROM iam.role_permissions rp
 USING iam.roles r
 WHERE rp.role_id = r.id AND r.code = 'HO_MANAGER';

DELETE FROM iam.permissions WHERE module = 'inventory';

DELETE FROM iam.roles WHERE code = 'HO_MANAGER' AND is_system = false;

-- -----------------------------------------------------------------------------
-- 2. Hapus skema inventory
-- -----------------------------------------------------------------------------
DROP SCHEMA IF EXISTS inventory CASCADE;

-- -----------------------------------------------------------------------------
-- 3. Hapus histori formula racikan & komposisi BOM produk
-- -----------------------------------------------------------------------------
DROP TABLE IF EXISTS logs.product_recipe_histories;
DROP TABLE IF EXISTS master.product_recipe_items;

-- -----------------------------------------------------------------------------
-- 4. Kembalikan master.treatment_ingredients ke mode INGREDIENT saja
-- -----------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION logs.fn_log_treatment_ingredient_change()
RETURNS TRIGGER AS $$
DECLARE
    v_next_bom INT;
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE master.treatments
           SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
         WHERE id = NEW.treatment_id
         RETURNING bom_version INTO v_next_bom;

        INSERT INTO logs.treatment_ingredient_histories (
            treatment_ingredient_id, treatment_id, ingredient_id, bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NEW.id, NEW.treatment_id, NEW.ingredient_id, v_next_bom, 'ADD',
            NULL, NEW.unit_id, NULL, NEW.standard_quantity,
            NULL, NEW.is_mandatory, NULL, NEW.is_billable_extra,
            NULL, NEW.is_active, NEW.change_reason, NEW.updated_by_user_id
        );
        RETURN NEW;

    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD.unit_id IS DISTINCT FROM NEW.unit_id
           OR OLD.standard_quantity IS DISTINCT FROM NEW.standard_quantity
           OR OLD.is_mandatory IS DISTINCT FROM NEW.is_mandatory
           OR OLD.is_billable_extra IS DISTINCT FROM NEW.is_billable_extra
           OR OLD.is_active IS DISTINCT FROM NEW.is_active THEN
            UPDATE master.treatments
               SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
             WHERE id = NEW.treatment_id
             RETURNING bom_version INTO v_next_bom;

            INSERT INTO logs.treatment_ingredient_histories (
                treatment_ingredient_id, treatment_id, ingredient_id, bom_version, action_type,
                old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
                old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
                old_is_active, new_is_active, change_reason, changed_by_user_id
            ) VALUES (
                NEW.id, NEW.treatment_id, NEW.ingredient_id, v_next_bom,
                CASE WHEN OLD.is_active = true AND NEW.is_active = false THEN 'REMOVE' ELSE 'UPDATE' END,
                OLD.unit_id, NEW.unit_id, OLD.standard_quantity, NEW.standard_quantity,
                OLD.is_mandatory, NEW.is_mandatory, OLD.is_billable_extra, NEW.is_billable_extra,
                OLD.is_active, NEW.is_active, NEW.change_reason, NEW.updated_by_user_id
            );
        END IF;
        RETURN NEW;

    ELSIF TG_OP = 'DELETE' THEN
        UPDATE master.treatments
           SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
         WHERE id = OLD.treatment_id
         RETURNING bom_version INTO v_next_bom;

        INSERT INTO logs.treatment_ingredient_histories (
            treatment_ingredient_id, treatment_id, ingredient_id, bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NULL, OLD.treatment_id, OLD.ingredient_id, v_next_bom, 'REMOVE',
            OLD.unit_id, NULL, OLD.standard_quantity, NULL,
            OLD.is_mandatory, NULL, OLD.is_billable_extra, NULL,
            OLD.is_active, false, OLD.change_reason, OLD.updated_by_user_id
        );
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

ALTER TABLE logs.treatment_ingredient_histories
    DROP COLUMN IF EXISTS product_id,
    DROP COLUMN IF EXISTS item_type;

DELETE FROM master.treatment_ingredients WHERE item_type = 'PRODUCT' OR product_id IS NOT NULL;

DROP INDEX IF EXISTS master.uk_treatment_bom_product;
DROP INDEX IF EXISTS master.uk_treatment_bom_ingredient;

ALTER TABLE master.treatment_ingredients DROP CONSTRAINT IF EXISTS chk_treatment_bom_item_ref;
ALTER TABLE master.treatment_ingredients DROP CONSTRAINT IF EXISTS treatment_ingredients_item_type_check;

ALTER TABLE master.treatment_ingredients DROP COLUMN IF EXISTS product_id;
ALTER TABLE master.treatment_ingredients DROP COLUMN IF EXISTS item_type;

ALTER TABLE master.treatment_ingredients
    ADD CONSTRAINT uk_treatment_ingredient UNIQUE (treatment_id, ingredient_id);

ALTER TABLE master.treatment_ingredients ALTER COLUMN ingredient_id SET NOT NULL;

-- -----------------------------------------------------------------------------
-- 5. Kembalikan master.products
-- -----------------------------------------------------------------------------
DROP INDEX IF EXISTS master.idx_products_sellable;

ALTER TABLE master.products DROP CONSTRAINT IF EXISTS products_product_type_check;
ALTER TABLE master.products
    ADD CONSTRAINT products_product_type_check
    CHECK (product_type IN ('RETAIL', 'PHARMACY', 'COMPOUND_RECIPE', 'DEVICE_RETAIL'));

ALTER TABLE master.products
    DROP COLUMN IF EXISTS recipe_version,
    DROP COLUMN IF EXISTS is_sellable;

COMMIT;
