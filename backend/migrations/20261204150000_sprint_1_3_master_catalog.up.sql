-- =============================================================================
-- MIGRATION: 20261204150000_sprint_1_3_master_catalog.up.sql
-- SPRINT 1.3 — MASTER CATALOG & AUDIT LOGS
-- PostgreSQL 15+ Enterprise Ready
--
-- Source of truth:
--   docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md
--
-- Catatan integrasi (ambiguitas PRD yang disesuaikan dengan arsitektur nyata):
--   1. PRD menyebut FK ke master.users(id). Repository ini menggunakan
--      iam.users(id) bertipe UUID sebagai SSOT identitas pengguna. Kolom audit
--      updated_by_user_id / changed_by_user_id karena itu bertipe UUID dan
--      mereferensikan iam.users(id) agar referential integrity tetap terjaga.
--   2. logs.treatment_ingredient_histories.ingredient_id pada PRD tertulis
--      NOT NULL sekaligus ON DELETE SET NULL (kontradiktif). Kolom dibuat
--      nullable agar ON DELETE SET NULL dapat bekerja.
--   3. master.units & master.unit_conversions ikut dibuat ulang di migrasi ini
--      karena draft katalog sebelumnya sudah di-rollback dari database.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS master;
CREATE SCHEMA IF NOT EXISTS logs;

-- =============================================================================
-- BAGIAN 1: KLASIFIKASI, MEREK & SATUAN UKUR (UOM)
-- =============================================================================

CREATE TABLE master.units (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,                   -- PCS, BOX, VIAL, ML, CC, GR, SESI, VOUCHER
    name VARCHAR(100) NOT NULL,
    symbol VARCHAR(15),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.catalog_categories (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id INT REFERENCES master.catalog_categories(id),
    domain_type VARCHAR(20) NOT NULL DEFAULT 'ALL'
        CHECK (domain_type IN ('ALL', 'PRODUCT', 'INGREDIENT', 'TREATMENT', 'ADMIN_FEE', 'PACKAGE', 'MEMBERSHIP')),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.brands (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.unit_conversions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    from_unit_id INT NOT NULL REFERENCES master.units(id),
    to_unit_id INT NOT NULL REFERENCES master.units(id),
    factor NUMERIC(18,4) NOT NULL CHECK (factor > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_unit_conversion UNIQUE (from_unit_id, to_unit_id),
    CONSTRAINT chk_unit_conversion_diff CHECK (from_unit_id <> to_unit_id)
);

-- =============================================================================
-- BAGIAN 2: PRODUCTS (BARANG DIJUAL + PRE-ORDER) & INGREDIENTS (BAHAN BAKU)
-- =============================================================================

CREATE TABLE master.products (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku VARCHAR(50) NOT NULL UNIQUE,
    barcode VARCHAR(100) UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    product_type VARCHAR(30) NOT NULL DEFAULT 'RETAIL'
        CHECK (product_type IN ('RETAIL', 'PHARMACY', 'COMPOUND_RECIPE', 'DEVICE_RETAIL')),
    category_id INT REFERENCES master.catalog_categories(id),
    brand_id INT REFERENCES master.brands(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    is_tracked_serial BOOLEAN NOT NULL DEFAULT false,
    is_tracked_batch BOOLEAN NOT NULL DEFAULT true,
    is_recipe BOOLEAN NOT NULL DEFAULT false,
    requires_prescription BOOLEAN NOT NULL DEFAULT false,
    is_preorder BOOLEAN NOT NULL DEFAULT false,
    preorder_lead_time_days INT,
    min_stock_alert NUMERIC(12,4) NOT NULL DEFAULT 0 CHECK (min_stock_alert >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_product_preorder_lead_time CHECK (
        (is_preorder = true AND preorder_lead_time_days IS NOT NULL AND preorder_lead_time_days > 0)
        OR (is_preorder = false AND preorder_lead_time_days IS NULL)
    )
);

CREATE TABLE master.ingredients (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,
    barcode VARCHAR(100) UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    ingredient_type VARCHAR(30) NOT NULL DEFAULT 'DISPOSABLE'
        CHECK (ingredient_type IN ('INJECTABLE', 'TOPICAL', 'SURGICAL', 'DISPOSABLE', 'RAW_MATERIAL', 'LABORATORY')),
    category_id INT REFERENCES master.catalog_categories(id),
    brand_id INT REFERENCES master.brands(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    is_tracked_batch BOOLEAN NOT NULL DEFAULT true,
    is_tracked_expiry BOOLEAN NOT NULL DEFAULT true,
    requires_cold_chain BOOLEAN NOT NULL DEFAULT false,
    requires_doctor_approval BOOLEAN NOT NULL DEFAULT false,
    min_stock_alert NUMERIC(12,4) NOT NULL DEFAULT 0 CHECK (min_stock_alert >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- BAGIAN 3: TREATMENTS (TINDAKAN MEDIS) & FORMULARIUM BAHAN (SERVICE BOM)
-- =============================================================================

CREATE TABLE master.treatments (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    category_id INT REFERENCES master.catalog_categories(id),
    duration_minutes INT NOT NULL DEFAULT 30 CHECK (duration_minutes > 0),
    validity_months INT DEFAULT 12 CHECK (validity_months IS NULL OR validity_months > 0),
    bom_version INT NOT NULL DEFAULT 1 CHECK (bom_version > 0),
    requires_doctor BOOLEAN NOT NULL DEFAULT false,
    requires_consent BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.treatment_ingredients (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    treatment_id INT NOT NULL REFERENCES master.treatments(id) ON DELETE CASCADE,
    ingredient_id INT NOT NULL REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    standard_quantity NUMERIC(12,4) NOT NULL CHECK (standard_quantity > 0),
    is_mandatory BOOLEAN NOT NULL DEFAULT true,
    is_billable_extra BOOLEAN NOT NULL DEFAULT false,
    notes TEXT,
    change_reason TEXT,
    updated_by_user_id UUID REFERENCES iam.users(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_treatment_ingredient UNIQUE (treatment_id, ingredient_id)
);

-- =============================================================================
-- BAGIAN 4: ADMINISTRATION FEES
-- =============================================================================

CREATE TABLE master.administration_fees (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    fee_type VARCHAR(30) NOT NULL
        CHECK (fee_type IN ('CONSULTATION', 'BOOKING_FEE', 'REGISTRATION', 'PAID_VOUCHER')),
    category_id INT REFERENCES master.catalog_categories(id),
    is_deductible_on_billing BOOLEAN NOT NULL DEFAULT false,
    voucher_face_value NUMERIC(18,4) CHECK (voucher_face_value IS NULL OR voucher_face_value > 0),
    validity_months INT DEFAULT 12 CHECK (validity_months IS NULL OR validity_months > 0),
    requires_doctor BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_admin_fee_voucher CHECK (
        (fee_type = 'PAID_VOUCHER' AND voucher_face_value IS NOT NULL)
        OR (fee_type <> 'PAID_VOUCHER')
    )
);

-- =============================================================================
-- BAGIAN 5: PACKAGES / BUNDLES (CHOICE-BASED BENEFIT POOL)
-- =============================================================================

CREATE TABLE master.packages (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    category_id INT REFERENCES master.catalog_categories(id),
    validity_months INT DEFAULT 12 CHECK (validity_months IS NULL OR validity_months > 0),
    is_shareable BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.package_benefits (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    package_id INT NOT NULL REFERENCES master.packages(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    quota_quantity NUMERIC(12,4) NOT NULL CHECK (quota_quantity > 0),
    unit_id INT NOT NULL REFERENCES master.units(id),
    allocated_price_per_quota NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (allocated_price_per_quota >= 0),
    sort_order SMALLINT NOT NULL DEFAULT 1,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_package_benefit_code UNIQUE (package_id, code)
);

CREATE TABLE master.package_benefit_items (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    package_benefit_id INT NOT NULL REFERENCES master.package_benefits(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('TREATMENT', 'PRODUCT')),
    treatment_id INT REFERENCES master.treatments(id),
    product_id INT REFERENCES master.products(id),
    quota_weight NUMERIC(12,4) NOT NULL DEFAULT 1 CHECK (quota_weight > 0),
    override_allocated_price NUMERIC(18,4) CHECK (override_allocated_price >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_pkg_benefit_item_target CHECK (
        (item_type = 'TREATMENT' AND treatment_id IS NOT NULL AND product_id IS NULL)
        OR (item_type = 'PRODUCT' AND product_id IS NOT NULL AND treatment_id IS NULL)
    )
);

CREATE UNIQUE INDEX uk_pkg_benefit_unique_option
    ON master.package_benefit_items (
        package_benefit_id,
        item_type,
        COALESCE(treatment_id, 0),
        COALESCE(product_id, 0)
    );

-- =============================================================================
-- BAGIAN 6: MEMBERSHIPS (LANGGANAN BERKALA / CHAINED CYCLES)
-- =============================================================================

CREATE TABLE master.memberships (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    category_id INT REFERENCES master.catalog_categories(id),
    duration_months INT NOT NULL DEFAULT 1 CHECK (duration_months > 0),
    cycle_length_months INT NOT NULL DEFAULT 1 CHECK (
        cycle_length_months > 0 AND duration_months % cycle_length_months = 0
    ),
    is_quota_rollover BOOLEAN NOT NULL DEFAULT false,
    grace_period_days INT NOT NULL DEFAULT 7 CHECK (grace_period_days >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE master.membership_benefits (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    membership_id INT NOT NULL REFERENCES master.memberships(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    cycle_number INT CHECK (cycle_number IS NULL OR cycle_number > 0),
    quota_per_cycle NUMERIC(12,4) NOT NULL CHECK (quota_per_cycle > 0),
    unit_id INT NOT NULL REFERENCES master.units(id),
    allocated_price_per_quota NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (allocated_price_per_quota >= 0),
    sort_order SMALLINT NOT NULL DEFAULT 1,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX uk_membership_benefit_code
    ON master.membership_benefits (membership_id, code, COALESCE(cycle_number, 0));

CREATE TABLE master.membership_benefit_items (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    membership_benefit_id INT NOT NULL REFERENCES master.membership_benefits(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('TREATMENT', 'PRODUCT')),
    treatment_id INT REFERENCES master.treatments(id),
    product_id INT REFERENCES master.products(id),
    quota_weight NUMERIC(12,4) NOT NULL DEFAULT 1 CHECK (quota_weight > 0),
    override_allocated_price NUMERIC(18,4) CHECK (override_allocated_price >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_mem_benefit_item_target CHECK (
        (item_type = 'TREATMENT' AND treatment_id IS NOT NULL AND product_id IS NULL)
        OR (item_type = 'PRODUCT' AND product_id IS NOT NULL AND treatment_id IS NULL)
    )
);

CREATE UNIQUE INDEX uk_mem_benefit_unique_option
    ON master.membership_benefit_items (
        membership_benefit_id,
        item_type,
        COALESCE(treatment_id, 0),
        COALESCE(product_id, 0)
    );

-- =============================================================================
-- BAGIAN 7: MASTER HARGA TERPADU (REGULAR & NETT/BOTTOM PRICE)
-- =============================================================================

CREATE TABLE master.catalog_prices (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'TREATMENT', 'ADMIN_FEE', 'PACKAGE', 'MEMBERSHIP')),
    product_id INT REFERENCES master.products(id) ON DELETE CASCADE,
    treatment_id INT REFERENCES master.treatments(id) ON DELETE CASCADE,
    administration_fee_id INT REFERENCES master.administration_fees(id) ON DELETE CASCADE,
    package_id INT REFERENCES master.packages(id) ON DELETE CASCADE,
    membership_id INT REFERENCES master.memberships(id) ON DELETE CASCADE,
    outlet_id INT REFERENCES master.outlets(id) ON DELETE CASCADE,
    currency_id INT NOT NULL REFERENCES master.currencies(id),
    tax_rate_id INT REFERENCES master.tax_rates(id),
    is_tax_inclusive BOOLEAN NOT NULL DEFAULT false,
    regular_price NUMERIC(18,4) NOT NULL CHECK (regular_price >= 0),
    bottom_price NUMERIC(18,4) NOT NULL CHECK (bottom_price >= 0),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    effective_to TIMESTAMPTZ,
    change_reason TEXT,
    updated_by_user_id UUID REFERENCES iam.users(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_catalog_price_target CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND treatment_id IS NULL AND administration_fee_id IS NULL AND package_id IS NULL AND membership_id IS NULL)
        OR (item_type = 'TREATMENT' AND treatment_id IS NOT NULL AND product_id IS NULL AND administration_fee_id IS NULL AND package_id IS NULL AND membership_id IS NULL)
        OR (item_type = 'ADMIN_FEE' AND administration_fee_id IS NOT NULL AND product_id IS NULL AND treatment_id IS NULL AND package_id IS NULL AND membership_id IS NULL)
        OR (item_type = 'PACKAGE' AND package_id IS NOT NULL AND product_id IS NULL AND treatment_id IS NULL AND administration_fee_id IS NULL AND membership_id IS NULL)
        OR (item_type = 'MEMBERSHIP' AND membership_id IS NOT NULL AND product_id IS NULL AND treatment_id IS NULL AND administration_fee_id IS NULL AND package_id IS NULL)
    ),
    CONSTRAINT chk_catalog_bottom_price CHECK (bottom_price <= regular_price),
    CONSTRAINT chk_catalog_effective_range CHECK (effective_to IS NULL OR effective_to > effective_from)
);

CREATE UNIQUE INDEX uk_catalog_price_active_item
    ON master.catalog_prices (
        item_type,
        COALESCE(product_id, 0),
        COALESCE(treatment_id, 0),
        COALESCE(administration_fee_id, 0),
        COALESCE(package_id, 0),
        COALESCE(membership_id, 0),
        COALESCE(outlet_id, 0)
    )
    WHERE is_active = true;

-- =============================================================================
-- BAGIAN 8: SCHEMA LOGS (AUDIT TRAIL APPEND-ONLY & TRIGGERS)
-- =============================================================================

CREATE TABLE logs.catalog_price_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    catalog_price_id INT NOT NULL,
    item_type VARCHAR(20) NOT NULL,
    product_id INT REFERENCES master.products(id) ON DELETE SET NULL,
    treatment_id INT REFERENCES master.treatments(id) ON DELETE SET NULL,
    administration_fee_id INT REFERENCES master.administration_fees(id) ON DELETE SET NULL,
    package_id INT REFERENCES master.packages(id) ON DELETE SET NULL,
    membership_id INT REFERENCES master.memberships(id) ON DELETE SET NULL,
    outlet_id INT REFERENCES master.outlets(id) ON DELETE SET NULL,
    action_type VARCHAR(20) NOT NULL CHECK (action_type IN ('CREATE', 'UPDATE', 'DEACTIVATE')),
    old_regular_price NUMERIC(18,4),
    new_regular_price NUMERIC(18,4) NOT NULL,
    old_bottom_price NUMERIC(18,4),
    new_bottom_price NUMERIC(18,4) NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    change_reason TEXT,
    changed_by_user_id UUID REFERENCES iam.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE logs.treatment_ingredient_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    treatment_ingredient_id INT,
    treatment_id INT NOT NULL REFERENCES master.treatments(id) ON DELETE CASCADE,
    ingredient_id INT REFERENCES master.ingredients(id) ON DELETE SET NULL,
    bom_version INT NOT NULL,
    action_type VARCHAR(20) NOT NULL CHECK (action_type IN ('ADD', 'UPDATE', 'REMOVE')),
    old_unit_id INT REFERENCES master.units(id) ON DELETE SET NULL,
    new_unit_id INT REFERENCES master.units(id) ON DELETE SET NULL,
    old_standard_quantity NUMERIC(12,4),
    new_standard_quantity NUMERIC(12,4),
    old_is_mandatory BOOLEAN,
    new_is_mandatory BOOLEAN,
    old_is_billable_extra BOOLEAN,
    new_is_billable_extra BOOLEAN,
    old_is_active BOOLEAN,
    new_is_active BOOLEAN,
    change_reason TEXT,
    changed_by_user_id UUID REFERENCES iam.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Trigger Audit Harga
CREATE OR REPLACE FUNCTION logs.fn_log_catalog_price_change()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO logs.catalog_price_histories (
            catalog_price_id, item_type, product_id, treatment_id, administration_fee_id,
            package_id, membership_id, outlet_id, action_type,
            old_regular_price, new_regular_price, old_bottom_price, new_bottom_price,
            effective_from, change_reason, changed_by_user_id
        ) VALUES (
            NEW.id, NEW.item_type, NEW.product_id, NEW.treatment_id, NEW.administration_fee_id,
            NEW.package_id, NEW.membership_id, NEW.outlet_id, 'CREATE',
            NULL, NEW.regular_price, NULL, NEW.bottom_price,
            NEW.effective_from, NEW.change_reason, NEW.updated_by_user_id
        );
        RETURN NEW;

    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD.regular_price IS DISTINCT FROM NEW.regular_price
           OR OLD.bottom_price IS DISTINCT FROM NEW.bottom_price
           OR OLD.is_active IS DISTINCT FROM NEW.is_active THEN
            INSERT INTO logs.catalog_price_histories (
                catalog_price_id, item_type, product_id, treatment_id, administration_fee_id,
                package_id, membership_id, outlet_id, action_type,
                old_regular_price, new_regular_price, old_bottom_price, new_bottom_price,
                effective_from, change_reason, changed_by_user_id
            ) VALUES (
                NEW.id, NEW.item_type, NEW.product_id, NEW.treatment_id, NEW.administration_fee_id,
                NEW.package_id, NEW.membership_id, NEW.outlet_id,
                CASE WHEN OLD.is_active = true AND NEW.is_active = false THEN 'DEACTIVATE' ELSE 'UPDATE' END,
                OLD.regular_price, NEW.regular_price, OLD.bottom_price, NEW.bottom_price,
                NEW.effective_from, NEW.change_reason, NEW.updated_by_user_id
            );
        END IF;
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_catalog_prices_history
    AFTER INSERT OR UPDATE ON master.catalog_prices
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_price_change();

-- Trigger Audit Bahan Treatment (Service BOM)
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

CREATE TRIGGER trg_treatment_ingredients_history
    AFTER INSERT OR UPDATE OR DELETE ON master.treatment_ingredients
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_treatment_ingredient_change();

-- =============================================================================
-- INDEXING
-- =============================================================================
CREATE INDEX idx_products_active ON master.products(category_id, brand_id, is_active);
CREATE INDEX idx_products_preorder ON master.products(is_preorder, is_active) WHERE is_preorder = true;
CREATE INDEX idx_ingredients_active ON master.ingredients(ingredient_type, category_id, is_active);
CREATE INDEX idx_treatments_active ON master.treatments(category_id, is_active);
CREATE INDEX idx_treatment_ingredients_treatment ON master.treatment_ingredients(treatment_id, is_active);
CREATE INDEX idx_admin_fees_type ON master.administration_fees(fee_type, is_active);
CREATE INDEX idx_package_benefits_pkg ON master.package_benefits(package_id, is_active);
CREATE INDEX idx_package_benefit_items_ben ON master.package_benefit_items(package_benefit_id, is_active);
CREATE INDEX idx_membership_benefits_mem ON master.membership_benefits(membership_id, is_active);
CREATE INDEX idx_membership_benefit_items_ben ON master.membership_benefit_items(membership_benefit_id, is_active);
CREATE INDEX idx_catalog_prices_lookup ON master.catalog_prices(item_type, outlet_id, is_active);
CREATE INDEX idx_logs_price_histories_lookup ON logs.catalog_price_histories(item_type, changed_at DESC);
CREATE INDEX idx_logs_treatment_ing_histories ON logs.treatment_ingredient_histories(treatment_id, changed_at DESC);
