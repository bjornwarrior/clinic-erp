-- =============================================================================
-- Sprint 3.1 — Modul Inventory (19 tabel) & Penyempurnaan Master Catalog BOM
-- Idempoten: aman dijalankan ulang (IF NOT EXISTS / DO blocks / ON CONFLICT).
--
-- CATATAN TIPE DATA (mengikuti skema aktual proyek):
--   master.products(id), master.ingredients(id), master.outlets(id),
--   master.vendors(id), master.couriers(id), master.units(id),
--   master.treatments(id)  -> INT GENERATED ALWAYS AS IDENTITY
--   iam.users(id)          -> UUID
--   inventory.*            -> UUID DEFAULT gen_random_uuid()
--   audit logs             -> BIGINT GENERATED ALWAYS AS IDENTITY
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. PENYESUAIAN MASTER.PRODUCTS
-- -----------------------------------------------------------------------------
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS is_sellable BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS recipe_version INT NOT NULL DEFAULT 1;

-- Perluas tipe produk agar mendukung RECIPE / RECIPES (racikan).
ALTER TABLE master.products DROP CONSTRAINT IF EXISTS products_product_type_check;
ALTER TABLE master.products
    ADD CONSTRAINT products_product_type_check
    CHECK (product_type IN ('RETAIL', 'PHARMACY', 'COMPOUND_RECIPE', 'DEVICE_RETAIL', 'RECIPE', 'RECIPES'));

CREATE INDEX IF NOT EXISTS idx_products_sellable
    ON master.products (is_sellable, is_active);

-- -----------------------------------------------------------------------------
-- 2. PENYESUAIAN MASTER.TREATMENT_INGREDIENTS (INGREDIENT & PRODUCT)
-- -----------------------------------------------------------------------------
ALTER TABLE master.treatment_ingredients
    ADD COLUMN IF NOT EXISTS item_type VARCHAR(20) NOT NULL DEFAULT 'INGREDIENT',
    ADD COLUMN IF NOT EXISTS product_id INT REFERENCES master.products(id);

ALTER TABLE master.treatment_ingredients
    ALTER COLUMN ingredient_id DROP NOT NULL;

-- Pastikan nilai item_type valid sebelum constraint dipasang.
UPDATE master.treatment_ingredients
   SET item_type = 'INGREDIENT'
 WHERE item_type IS NULL OR item_type NOT IN ('INGREDIENT', 'PRODUCT');

ALTER TABLE master.treatment_ingredients DROP CONSTRAINT IF EXISTS treatment_ingredients_item_type_check;
ALTER TABLE master.treatment_ingredients
    ADD CONSTRAINT treatment_ingredients_item_type_check
    CHECK (item_type IN ('INGREDIENT', 'PRODUCT'));

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_treatment_bom_item_ref'
    ) THEN
        ALTER TABLE master.treatment_ingredients
            ADD CONSTRAINT chk_treatment_bom_item_ref CHECK (
                (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL) OR
                (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL)
            );
    END IF;
END $$;

ALTER TABLE master.treatment_ingredients DROP CONSTRAINT IF EXISTS uk_treatment_ingredient;

CREATE UNIQUE INDEX IF NOT EXISTS uk_treatment_bom_ingredient
    ON master.treatment_ingredients (treatment_id, ingredient_id)
    WHERE ingredient_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uk_treatment_bom_product
    ON master.treatment_ingredients (treatment_id, product_id)
    WHERE product_id IS NOT NULL;

-- 2.1 Histori BOM treatment mendukung item PRODUK juga (audit trail treatment)
ALTER TABLE logs.treatment_ingredient_histories
    ADD COLUMN IF NOT EXISTS item_type VARCHAR(20) NOT NULL DEFAULT 'INGREDIENT',
    ADD COLUMN IF NOT EXISTS product_id INT REFERENCES master.products(id) ON DELETE SET NULL;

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
            treatment_ingredient_id, treatment_id, ingredient_id, product_id, item_type,
            bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NEW.id, NEW.treatment_id, NEW.ingredient_id, NEW.product_id, NEW.item_type,
            v_next_bom, 'ADD',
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
           OR OLD.is_active IS DISTINCT FROM NEW.is_active
           OR OLD.ingredient_id IS DISTINCT FROM NEW.ingredient_id
           OR OLD.product_id IS DISTINCT FROM NEW.product_id THEN
            UPDATE master.treatments
               SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
             WHERE id = NEW.treatment_id
             RETURNING bom_version INTO v_next_bom;

            INSERT INTO logs.treatment_ingredient_histories (
                treatment_ingredient_id, treatment_id, ingredient_id, product_id, item_type,
                bom_version, action_type,
                old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
                old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
                old_is_active, new_is_active, change_reason, changed_by_user_id
            ) VALUES (
                NEW.id, NEW.treatment_id, NEW.ingredient_id, NEW.product_id, NEW.item_type,
                v_next_bom,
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
            treatment_ingredient_id, treatment_id, ingredient_id, product_id, item_type,
            bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NULL, OLD.treatment_id, OLD.ingredient_id, OLD.product_id, OLD.item_type,
            v_next_bom, 'REMOVE',
            OLD.unit_id, NULL, OLD.standard_quantity, NULL,
            OLD.is_mandatory, NULL, OLD.is_billable_extra, NULL,
            OLD.is_active, false, OLD.change_reason, OLD.updated_by_user_id
        );
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

-- -----------------------------------------------------------------------------
-- 3. KOMPOSISI BAHAN RACIKAN PRODUK (BOM PRODUK)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS master.product_recipe_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id INT NOT NULL REFERENCES master.products(id) ON DELETE CASCADE,
    ingredient_id INT NOT NULL REFERENCES master.ingredients(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    unit_id INT REFERENCES master.units(id),
    wastage_percent NUMERIC(6,4) NOT NULL DEFAULT 0 CHECK (wastage_percent >= 0),
    is_mandatory BOOLEAN NOT NULL DEFAULT true,
    notes TEXT,
    line_number SMALLINT NOT NULL DEFAULT 1 CHECK (line_number > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_product_recipe_item UNIQUE (product_id, ingredient_id)
);

CREATE INDEX IF NOT EXISTS idx_product_recipe_items_product
    ON master.product_recipe_items(product_id);

-- -----------------------------------------------------------------------------
-- 4. HISTORI PERUBAHAN FORMULA RACIKAN (AUDIT TRAIL VERSI BOM PRODUK)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS logs.product_recipe_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id INT NOT NULL REFERENCES master.products(id) ON DELETE CASCADE,
    recipe_version INT NOT NULL,
    action VARCHAR(30) NOT NULL CHECK (action IN ('CREATED', 'UPDATED', 'ITEM_ADDED', 'ITEM_UPDATED', 'ITEM_REMOVED')),
    changed_by_user_id UUID REFERENCES iam.users(id),
    reason TEXT,
    old_items JSONB,
    new_items JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_product_recipe_histories_product
    ON logs.product_recipe_histories(product_id, created_at DESC);

-- -----------------------------------------------------------------------------
-- 5. SKEMA INVENTORY — 19 TABEL
-- -----------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS inventory;

-- 5.1 Identitas batch, saldo batch & nomor seri -------------------------------
CREATE TABLE IF NOT EXISTS inventory.item_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_number VARCHAR(100) NOT NULL,
    supplier_id INT REFERENCES master.vendors(id),
    manufactured_date DATE,
    expiry_date DATE,
    initial_quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (initial_quantity >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_batch_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    ),
    CONSTRAINT chk_batch_expiry CHECK (expiry_date IS NULL OR manufactured_date IS NULL OR expiry_date >= manufactured_date)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_item_batch_product
    ON inventory.item_batches (product_id, batch_number) WHERE product_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_item_batch_ingredient
    ON inventory.item_batches (ingredient_id, batch_number) WHERE ingredient_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS inventory.batch_stocks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES inventory.item_batches(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_batch_stock UNIQUE (batch_id, outlet_id)
);

CREATE TABLE IF NOT EXISTS inventory.item_serial_numbers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id INT NOT NULL REFERENCES master.products(id),
    serial_number VARCHAR(100) NOT NULL,
    batch_id UUID REFERENCES inventory.item_batches(id),
    outlet_id INT REFERENCES master.outlets(id),
    status VARCHAR(20) NOT NULL DEFAULT 'IN_STOCK'
        CHECK (status IN ('IN_STOCK', 'RESERVED', 'SOLD', 'RETURNED', 'SCRAPPED', 'IN_TRANSIT')),
    warranty_start DATE,
    warranty_end DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_serial_number UNIQUE (product_id, serial_number)
);

-- 5.2 Saldo stok real-time, delta buffering & reservasi -----------------------
CREATE TABLE IF NOT EXISTS inventory.product_stocks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    location_code VARCHAR(50) NOT NULL DEFAULT 'MAIN',
    quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    reserved_quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (reserved_quantity >= 0),
    available_quantity NUMERIC(18,4) GENERATED ALWAYS AS (quantity - reserved_quantity) STORED,
    reorder_point NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (reorder_point >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_stock_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_product_stock_prod
    ON inventory.product_stocks (product_id, outlet_id, location_code) WHERE product_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_product_stock_ing
    ON inventory.product_stocks (ingredient_id, outlet_id, location_code) WHERE ingredient_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS inventory.stock_deltas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    delta_quantity NUMERIC(18,4) NOT NULL,
    source_type VARCHAR(30) NOT NULL
        CHECK (source_type IN ('SALE', 'RETURN', 'PURCHASE', 'TRANSFER_OUT', 'TRANSFER_IN',
                               'ADJUSTMENT', 'RECIPE_DEDUCT', 'BOM_DEDUCT', 'WASTE', 'OPNAME')),
    source_id UUID,
    batch_id UUID REFERENCES inventory.item_batches(id),
    sync_batch_id VARCHAR(50),
    is_applied BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_delta_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_stock_delta_idempotent
    ON inventory.stock_deltas (sync_batch_id, source_id, COALESCE(product_id, ingredient_id))
    WHERE sync_batch_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS inventory.stock_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    reservation_type VARCHAR(20) NOT NULL DEFAULT 'ORDER'
        CHECK (reservation_type IN ('ORDER', 'HOLD', 'PRE_ORDER', 'TRANSFER', 'TREATMENT')),
    source_type VARCHAR(25) NOT NULL
        CHECK (source_type IN ('PENDING_TX', 'FULFILLMENT', 'TRANSFER', 'TREATMENT', 'MANUAL')),
    source_id UUID,
    expires_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'CONSUMED', 'RELEASED', 'EXPIRED')),
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_reservation_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 5.3 Ledger mutasi stok ------------------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.stock_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_number VARCHAR(50) NOT NULL UNIQUE,
    idempotency_key VARCHAR(100) UNIQUE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    movement_type VARCHAR(30) NOT NULL
        CHECK (movement_type IN ('SALE', 'PURCHASE_RECEIPT', 'TRANSFER_IN', 'TRANSFER_OUT',
                                 'ADJUSTMENT', 'RETURN_IN', 'WASTE', 'RECIPE_DEDUCT', 'BOM_DEDUCT', 'OPNAME')),
    source_document_type VARCHAR(30),
    source_document_id UUID,
    reference_number VARCHAR(50),
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    posted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS inventory.stock_movement_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_movement_id UUID NOT NULL REFERENCES inventory.stock_movements(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    quantity NUMERIC(18,4) NOT NULL,
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    batch_id UUID REFERENCES inventory.item_batches(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_movement_detail_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 5.4 Transfer antar cabang ---------------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.stock_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_number VARCHAR(50) NOT NULL UNIQUE,
    source_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    target_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    requested_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    approved_by_user_id UUID REFERENCES iam.users(id),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    approved_at TIMESTAMPTZ,
    received_at TIMESTAMPTZ,
    status VARCHAR(25) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'REQUESTED', 'APPROVED', 'IN_TRANSIT', 'PARTIALLY_RECEIVED',
                          'COMPLETED', 'REJECTED', 'CANCELLED')),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_transfer_outlet CHECK (source_outlet_id <> target_outlet_id)
);

CREATE TABLE IF NOT EXISTS inventory.stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity_requested NUMERIC(18,4) NOT NULL CHECK (quantity_requested > 0),
    quantity_sent NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity_sent >= 0),
    quantity_received NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),
    quantity_damaged NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity_damaged >= 0),
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_transfer_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS inventory.stock_transfer_shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL UNIQUE REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    courier_id INT REFERENCES master.couriers(id),
    tracking_number VARCHAR(100),
    shipped_at TIMESTAMPTZ,
    estimated_arrival DATE,
    received_at TIMESTAMPTZ,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.5 Stock opname & penyesuaian ---------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.stock_counts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    count_number VARCHAR(50) NOT NULL UNIQUE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    count_type VARCHAR(20) NOT NULL DEFAULT 'FULL'
        CHECK (count_type IN ('FULL', 'CYCLE', 'SPOT', 'RECOUNT')),
    scheduled_date DATE NOT NULL,
    counted_at TIMESTAMPTZ,
    status VARCHAR(25) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'IN_PROGRESS', 'DIFFERENCE_FOUND', 'RECONCILED', 'CANCELLED')),
    counted_by_user_id UUID REFERENCES iam.users(id),
    approved_by_user_id UUID REFERENCES iam.users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS inventory.stock_count_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_count_id UUID NOT NULL REFERENCES inventory.stock_counts(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    system_qty NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (system_qty >= 0),
    physical_qty NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (physical_qty >= 0),
    variance_qty NUMERIC(18,4) GENERATED ALWAYS AS (physical_qty - system_qty) STORED,
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    variance_value NUMERIC(18,4) GENERATED ALWAYS AS ((physical_qty - system_qty) * COALESCE(unit_cost, 0)) STORED,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_count_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS inventory.stock_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    adjustment_number VARCHAR(50) NOT NULL UNIQUE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    adjustment_type VARCHAR(20) NOT NULL
        CHECK (adjustment_type IN ('OPNAME_VARIANCE', 'DAMAGED', 'EXPIRED', 'FOUND', 'LOST', 'OTHER')),
    stock_count_id UUID REFERENCES inventory.stock_counts(id),
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'APPROVED', 'POSTED', 'REJECTED', 'CANCELLED')),
    approved_by_user_id UUID REFERENCES iam.users(id),
    approved_at TIMESTAMPTZ,
    reason TEXT NOT NULL,
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.6 Valuasi HPP/COGS & cost adjustment --------------------------------------
CREATE TABLE IF NOT EXISTS inventory.valuation_layers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity_remaining NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity_remaining >= 0),
    unit_cost NUMERIC(18,4) NOT NULL CHECK (unit_cost >= 0),
    valuation_method VARCHAR(20) NOT NULL DEFAULT 'FIFO'
        CHECK (valuation_method IN ('FIFO', 'MOVING_AVERAGE')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_valuation_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS inventory.cost_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    adjustment_type VARCHAR(20) NOT NULL
        CHECK (adjustment_type IN ('FREIGHT', 'DUTY_IMPORT', 'HANDLING', 'LANDED_COST', 'OTHER')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount >= 0),
    source_document_type VARCHAR(30),
    source_document_id UUID,
    posted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    posted_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_cost_adj_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 5.7 Audit trail granular inventory -----------------------------------------
CREATE TABLE IF NOT EXISTS inventory.inventory_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(30) NOT NULL
        CHECK (entity_type IN ('PRODUCT_STOCK', 'ITEM_BATCH', 'STOCK_RESERVATION', 'STOCK_MOVEMENT',
                               'STOCK_TRANSFER', 'STOCK_COUNT', 'STOCK_ADJUSTMENT', 'COST_ADJUSTMENT')),
    entity_id UUID NOT NULL,
    action VARCHAR(30) NOT NULL
        CHECK (action IN ('CREATED', 'UPDATED', 'APPROVED', 'REJECTED', 'SHIPPED',
                          'RECEIVED', 'POSTED', 'CANCELLED', 'RESERVED', 'RELEASED')),
    outlet_id INT REFERENCES master.outlets(id),
    actor_user_id UUID NOT NULL REFERENCES iam.users(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.8 Indexes -----------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_item_batches_expiry ON inventory.item_batches(expiry_date) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_batch_stocks_outlet ON inventory.batch_stocks(outlet_id, batch_id);
CREATE INDEX IF NOT EXISTS idx_serial_numbers_product ON inventory.item_serial_numbers(product_id, status);
CREATE INDEX IF NOT EXISTS idx_product_stocks_outlet ON inventory.product_stocks(outlet_id, item_type);
CREATE INDEX IF NOT EXISTS idx_stock_deltas_outlet ON inventory.stock_deltas(outlet_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_reservations_outlet ON inventory.stock_reservations(outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_stock_movements_outlet ON inventory.stock_movements(outlet_id, posted_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_movement_details_movement ON inventory.stock_movement_details(stock_movement_id);
CREATE INDEX IF NOT EXISTS idx_stock_transfers_source ON inventory.stock_transfers(source_outlet_id, target_outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_stock_counts_outlet ON inventory.stock_counts(outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_valuation_layers_fifo ON inventory.valuation_layers(outlet_id, received_at ASC) WHERE quantity_remaining > 0;
CREATE INDEX IF NOT EXISTS idx_inventory_audit_entity ON inventory.inventory_audit_logs(entity_type, entity_id, created_at DESC);

-- -----------------------------------------------------------------------------
-- 6. RBAC PERMISSIONS (MODUL INVENTORY)
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('inventory:stock:read',        'inventory', 'stock',        'read',    'Lihat Saldo Stok',              'Melihat saldo stok per cabang, rak, dan status stok menipis'),
    ('inventory:stock:adjust',      'inventory', 'stock',        'adjust',  'Kelola Saldo Awal & Reorder Point', 'Input saldo awal, penyesuaian, dan batas minimum stok'),
    ('inventory:batch:read',        'inventory', 'batch',        'read',    'Lihat Batch & Kedaluwarsa',     'Melihat batch, radar kedaluwarsa, dan sisa stok per batch'),
    ('inventory:batch:manage',      'inventory', 'batch',        'manage',  'Kelola Batch & Karantina',      'Mengaktifkan atau mengarantina batch persediaan'),
    ('inventory:movement:read',     'inventory', 'movement',     'read',    'Lihat Kartu Stok',              'Melihat kartu stok dan rincian mutasi persediaan'),
    ('inventory:movement:create',   'inventory', 'movement',     'create',  'Catat Mutasi Stok Manual',      'Mencatat mutasi stok manual masuk/keluar secara atomik'),
    ('inventory:recipe:manage',     'inventory', 'recipe',       'manage',  'Kelola Formula Racikan',        'Mengelola formula resep produk racikan dan riwayat versinya'),
    ('inventory:audit:read',        'inventory', 'audit',        'read',    'Lihat Audit Inventory',         'Melihat jejak audit persediaan dalam Bahasa Indonesia'),
    ('inventory:transfer:manage',   'inventory', 'transfer',     'manage',  'Kelola Transfer Stok',          'Menyiapkan transfer antar cabang (Sprint 3.2)'),
    ('inventory:opname:manage',     'inventory', 'opname',       'manage',  'Kelola Stock Opname',           'Menyiapkan stock opname (Sprint 3.2)')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Role HO_MANAGER (Head Office Manager) untuk pengawasan lintas cabang.
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description) VALUES
    ('HO_MANAGER', 'Head Office Manager', 'GLOBAL', NULL, false,
     'Mengawasi operasional inventory, formula racikan, dan katalog lintas cabang')
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    data_scope = EXCLUDED.data_scope,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- SUPER_ADMIN & HO_MANAGER mendapat seluruh permission inventory.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'HO_MANAGER')
  AND p.module = 'inventory'
ON CONFLICT DO NOTHING;

-- BRANCH_MGR: baca stok, batch, kartu stok, dan catat mutasi manual di cabangnya.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
    'inventory:stock:read', 'inventory:stock:adjust',
    'inventory:batch:read', 'inventory:batch:manage',
    'inventory:movement:read', 'inventory:movement:create',
    'inventory:audit:read', 'inventory:recipe:manage'
  )
ON CONFLICT DO NOTHING;

COMMIT;
