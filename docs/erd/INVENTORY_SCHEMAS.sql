-- =============================================================================
-- SKEMA INVENTORY — GLORY CLINIC ERP (19 TABEL: 18 CORE + 1 AUDIT TRAIL)
-- PostgreSQL 15+ | Hybrid ID (INT Master / UUID Core / BIGINT Audit)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS inventory;

-- -----------------------------------------------------------------------------
-- 1. IDENTITAS BATCH, SALDO BATCH & NOMOR SERI (DIBUAT PERTAMA UNTUK REFERENSI FK)
-- -----------------------------------------------------------------------------

-- 1.1 Identitas lot/batch number, supplier origin & expiry date (FEFO)
CREATE TABLE inventory.item_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
    batch_number VARCHAR(100) NOT NULL,
    supplier_id UUID REFERENCES master.vendors(id),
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

CREATE UNIQUE INDEX uk_item_batch_product
    ON inventory.item_batches (product_id, batch_number) WHERE product_id IS NOT NULL;
CREATE UNIQUE INDEX uk_item_batch_ingredient
    ON inventory.item_batches (ingredient_id, batch_number) WHERE ingredient_id IS NOT NULL;

-- 1.2 Saldo stok agregat berbasis lot/batch per outlet/gudang
CREATE TABLE inventory.batch_stocks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES inventory.item_batches(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_batch_stock UNIQUE (batch_id, outlet_id)
);

-- 1.3 Nomor seri unik (Serial Number / IMEI) per unit perangkat ritel/klinik
CREATE TABLE inventory.item_serial_numbers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID NOT NULL REFERENCES master.products(id),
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

-- -----------------------------------------------------------------------------
-- 2. SALDO STOK REAL-TIME, DELTA BUFFERING & RESERVASI
-- -----------------------------------------------------------------------------

-- 2.1 Saldo stok real-time per item/outlet/lokasi rak (read-heavy)
CREATE TABLE inventory.product_stocks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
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

CREATE UNIQUE INDEX uk_product_stock_prod
    ON inventory.product_stocks (product_id, outlet_id, location_code) WHERE product_id IS NOT NULL;
CREATE UNIQUE INDEX uk_product_stock_ing
    ON inventory.product_stocks (ingredient_id, outlet_id, location_code) WHERE ingredient_id IS NOT NULL;

-- 2.2 Delta Buffering: perubahan stok relatif (+/-) & antrean sync offline
CREATE TABLE inventory.stock_deltas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    delta_quantity NUMERIC(18,4) NOT NULL,
    source_type VARCHAR(30) NOT NULL
        CHECK (source_type IN ('SALE', 'RETURN', 'PURCHASE', 'TRANSFER_OUT', 'TRANSFER_IN',
                               'ADJUSTMENT', 'RECIPE_DEDUCT', 'BOM_DEDUCT', 'WASTE', 'OPNAME')),
    source_id UUID,                                     -- referensi dokumen asal (tanpa FK lintas skema hilir)
    batch_id UUID REFERENCES inventory.item_batches(id),
    sync_batch_id VARCHAR(50),                          -- idempotency key utk sync offline
    is_applied BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_delta_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE UNIQUE INDEX uk_stock_delta_idempotent
    ON inventory.stock_deltas (sync_batch_id, source_id, COALESCE(product_id, ingredient_id))
    WHERE sync_batch_id IS NOT NULL;

-- 2.3 Reservasi stok untuk pesanan pending, hold order, pre-order, transfer
CREATE TABLE inventory.stock_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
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

-- -----------------------------------------------------------------------------
-- 3. LEDGER MUTASI STOK (BUKU BESAR PERSEDIAAN)
-- -----------------------------------------------------------------------------

-- 3.1 Header buku besar mutasi persediaan
CREATE TABLE inventory.stock_movements (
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

-- 3.2 Rincian item, delta mutasi, unit cost & referensi batch
CREATE TABLE inventory.stock_movement_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_movement_id UUID NOT NULL REFERENCES inventory.stock_movements(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
    quantity NUMERIC(18,4) NOT NULL,                    -- +/- kuantitas mutasi
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    batch_id UUID REFERENCES inventory.item_batches(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_movement_detail_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 4. TRANSFER ANTAR CABANG (IN-TRANSIT INVENTORY)
-- -----------------------------------------------------------------------------

-- 4.1 Header dokumen permintaan/pengiriman mutasi barang antar-outlet
CREATE TABLE inventory.stock_transfers (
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

-- 4.2 Rincian item & kuantitas diminta/dikirim/diterima
CREATE TABLE inventory.stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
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

-- 4.3 Logistik & ekspedisi pengiriman transfer (tanpa FK ke master.couriers yang tidak ada)
CREATE TABLE inventory.stock_transfer_shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL UNIQUE REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    courier_id INT REFERENCES master.couriers(id), -- sesuaikan ke UUID jika master.couriers(id) bertipe UUID
    tracking_number VARCHAR(100),
    shipped_at TIMESTAMPTZ,
    estimated_arrival DATE,
    received_at TIMESTAMPTZ,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. OPNAME (STOCK COUNT) & PENYESUAIAN
-- -----------------------------------------------------------------------------

-- 5.1 Header pelaksanaan stock opname periodik / cycle count
CREATE TABLE inventory.stock_counts (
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

-- 5.2 Rincian hasil penghitungan fisik vs sistem (variance)
CREATE TABLE inventory.stock_count_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_count_id UUID NOT NULL REFERENCES inventory.stock_counts(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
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

-- 5.3 Otorisasi penyesuaian stok resmi
CREATE TABLE inventory.stock_adjustments (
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

-- -----------------------------------------------------------------------------
-- 6. VALUATION HPP/COGS (FIFO / MOVING AVERAGE) & COST ADJUSTMENT
-- -----------------------------------------------------------------------------

-- 6.1 Lapisan persediaan berbasis metode penilaian (FIFO/LIFO/Moving Average)
CREATE TABLE inventory.valuation_layers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity_remaining NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity_remaining >= 0),
    unit_cost NUMERIC(18,4) NOT NULL CHECK (unit_cost >= 0),
    valuation_method VARCHAR(20) NOT NULL DEFAULT 'FIFO'
        CHECK (valuation_method IN ('FIFO', 'LIFO', 'MOVING_AVERAGE')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_valuation_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 6.2 Penyesuaian nilai HPP akibat fluktuasi biaya (freight, bea cukai, handling)
CREATE TABLE inventory.cost_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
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

-- -----------------------------------------------------------------------------
-- 7. RESEP / BOM OBAT RACIKAN (AUTO-DEDUCTION)
-- -----------------------------------------------------------------------------

-- 7.1 Header formula/resep produk racikan klinik
CREATE TABLE inventory.recipes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID NOT NULL UNIQUE REFERENCES master.products(id),
    recipe_code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    output_quantity NUMERIC(18,4) NOT NULL DEFAULT 1 CHECK (output_quantity > 0),
    unit_id INT REFERENCES master.units(id),
    version INT NOT NULL DEFAULT 1,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7.2 Rincian bahan baku (ingredients) yang dipotong otomatis saat produk racikan terjual
CREATE TABLE inventory.recipe_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    recipe_id UUID NOT NULL REFERENCES inventory.recipes(id) ON DELETE CASCADE,
    ingredient_id UUID NOT NULL REFERENCES master.ingredients(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    unit_id INT REFERENCES master.units(id),
    wastage_percent NUMERIC(6,4) NOT NULL DEFAULT 0 CHECK (wastage_percent >= 0),
    line_number SMALLINT NOT NULL DEFAULT 1 CHECK (line_number > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_recipe_item UNIQUE (recipe_id, ingredient_id)
);

-- -----------------------------------------------------------------------------
-- 8. AUDIT TRAIL GRANULAR INVENTORY (BIGINT IDENTITY — SAME-TX ATOMICITY)
-- -----------------------------------------------------------------------------

CREATE TABLE inventory.inventory_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(30) NOT NULL
        CHECK (entity_type IN ('PRODUCT_STOCK', 'ITEM_BATCH', 'STOCK_RESERVATION', 'STOCK_MOVEMENT',
                               'STOCK_TRANSFER', 'STOCK_COUNT', 'STOCK_ADJUSTMENT', 'COST_ADJUSTMENT', 'RECIPE')),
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

-- -----------------------------------------------------------------------------
-- INDEXES
-- -----------------------------------------------------------------------------
CREATE INDEX idx_item_batches_expiry ON inventory.item_batches(expiry_date) WHERE is_active = true;
CREATE INDEX idx_batch_stocks_outlet ON inventory.batch_stocks(outlet_id, batch_id);
CREATE INDEX idx_serial_numbers_product ON inventory.item_serial_numbers(product_id, status);
CREATE INDEX idx_product_stocks_outlet ON inventory.product_stocks(outlet_id, item_type);
CREATE INDEX idx_stock_deltas_outlet ON inventory.stock_deltas(outlet_id, created_at DESC);
CREATE INDEX idx_stock_deltas_source ON inventory.stock_deltas(source_id);
CREATE INDEX idx_stock_reservations_outlet ON inventory.stock_reservations(outlet_id, status);
CREATE INDEX idx_stock_movements_outlet ON inventory.stock_movements(outlet_id, posted_at DESC);
CREATE INDEX idx_stock_movement_details_movement ON inventory.stock_movement_details(stock_movement_id);
CREATE INDEX idx_stock_transfers_source ON inventory.stock_transfers(source_outlet_id, target_outlet_id, status);
CREATE INDEX idx_stock_transfer_items_transfer ON inventory.stock_transfer_items(stock_transfer_id);
CREATE INDEX idx_stock_counts_outlet ON inventory.stock_counts(outlet_id, status);
CREATE INDEX idx_stock_count_items_count ON inventory.stock_count_items(stock_count_id);
CREATE INDEX idx_valuation_layers_fifo ON inventory.valuation_layers(outlet_id, received_at ASC) WHERE quantity_remaining > 0;
CREATE INDEX idx_cost_adjustments_outlet ON inventory.cost_adjustments(outlet_id, posted_at DESC);
CREATE INDEX idx_recipe_items_recipe ON inventory.recipe_items(recipe_id);
CREATE INDEX idx_inventory_audit_entity ON inventory.inventory_audit_logs(entity_type, entity_id, created_at DESC);