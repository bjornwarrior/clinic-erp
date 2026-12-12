-- =============================================================================
-- MIGRASI TERPADU SPRINT 3.3
--   1. Skema DELIVERY (6 tabel) + integrasi Item Transit / Purchase Order
--   2. Perluasan INVENTORY: Item Request (3 tabel), substitusi, flag Gudang Pusat
--   3. Perluasan PURCHASING: 4 jenis diskon (vendor_discount_rules), relasi M:N PR-PO
--   4. RBAC: delivery, inventory:item_request, purchasing:discount, supply_chain:lineage
--
-- Hybrid ID:
--   master.*             -> INT GENERATED ALWAYS AS IDENTITY
--   iam.users            -> UUID (skema aktual proyek)
--   delivery/inventory/purchasing -> UUID DEFAULT gen_random_uuid()
--   *_audit_logs         -> BIGINT GENERATED ALWAYS AS IDENTITY
--
-- Idempoten: seluruh DDL memakai IF NOT EXISTS / DO block / ON CONFLICT.
-- =============================================================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS delivery;

-- -----------------------------------------------------------------------------
-- BAGIAN A: PENYELARASAN MASTER DATA (PENANDA GUDANG PUSAT)
-- -----------------------------------------------------------------------------
ALTER TABLE master.outlets
    ADD COLUMN IF NOT EXISTS is_central_warehouse BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE master.outlets
SET is_central_warehouse = TRUE
WHERE id = (SELECT id FROM master.outlets ORDER BY id ASC LIMIT 1)
  AND NOT EXISTS (SELECT 1 FROM master.outlets WHERE is_central_warehouse = TRUE);

CREATE INDEX IF NOT EXISTS idx_outlets_central_warehouse
    ON master.outlets(is_central_warehouse) WHERE is_central_warehouse = TRUE;

-- -----------------------------------------------------------------------------
-- BAGIAN B: SKEMA DELIVERY (6 TABEL)
-- -----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS delivery.shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_number VARCHAR(50) NOT NULL UNIQUE,
    tracking_number VARCHAR(100),
    company_id INT NOT NULL REFERENCES master.companies(id),

    reference_type VARCHAR(30) NOT NULL
        CHECK (reference_type IN ('PURCHASE_ORDER', 'GOODS_RECEIPT', 'SALES_ORDER', 'STOCK_TRANSFER', 'FULFILLMENT_ORDER')),
    reference_id UUID NOT NULL,

    courier_id INT NOT NULL REFERENCES master.couriers(id) ON DELETE RESTRICT,
    driver_name VARCHAR(100),
    vehicle_plate_number VARCHAR(20),

    source_outlet_id INT REFERENCES master.outlets(id),
    target_outlet_id INT REFERENCES master.outlets(id),
    origin_address TEXT NOT NULL,
    origin_city VARCHAR(100),
    destination_address TEXT NOT NULL,
    destination_city VARCHAR(100),

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'MANIFESTED', 'IN_TRANSIT', 'DELIVERED', 'RETURNED', 'CANCELLED')),
    shipped_at TIMESTAMPTZ,
    estimated_arrival_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,

    total_weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_weight_gram >= 0),
    total_volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_volume_cubic_centimeter >= 0),
    total_packages INT NOT NULL DEFAULT 1 CHECK (total_packages >= 1),
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS delivery.shipment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    batch_id UUID REFERENCES inventory.item_batches(id),

    quantity_shipped NUMERIC(18, 4) NOT NULL CHECK (quantity_shipped > 0),
    quantity_received NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),
    quantity_damaged NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_damaged >= 0),
    unit_value_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_value_amount >= 0),
    weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_shipment_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS delivery.freight_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    company_id INT NOT NULL REFERENCES master.companies(id),

    cost_type VARCHAR(40) NOT NULL
        CHECK (cost_type IN ('BASE_FREIGHT', 'FUEL_SURCHARGE', 'INSURANCE', 'LOADING_UNLOADING', 'CUSTOMS_DUTY', 'PACKING_FEE', 'OTHER')),
    amount NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency_code VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate NUMERIC(18, 4) NOT NULL DEFAULT 1.0000 CHECK (exchange_rate > 0),

    payment_bearer VARCHAR(20) NOT NULL
        CHECK (payment_bearer IN ('BUYER', 'SELLER', 'CUSTOMER')),
    payment_status VARCHAR(20) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'INCLUDED_IN_BILL')),
    vendor_bill_id UUID REFERENCES purchasing.vendor_bills(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS delivery.cost_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    shipment_item_id UUID NOT NULL REFERENCES delivery.shipment_items(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_id UUID REFERENCES inventory.item_batches(id),

    allocation_method VARCHAR(20) NOT NULL
        CHECK (allocation_method IN ('BY_VOLUME', 'BY_WEIGHT', 'BY_QUANTITY', 'BY_VALUE')),
    allocated_cost_amount NUMERIC(18, 4) NOT NULL CHECK (allocated_cost_amount >= 0),

    valuation_layer_id UUID REFERENCES inventory.valuation_layers(id),
    cost_adjustment_id UUID REFERENCES inventory.cost_adjustments(id),
    is_applied_to_cost_of_goods_sold BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_cost_allocations_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS delivery.proof_of_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    received_by_name VARCHAR(100) NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    recipient_relation VARCHAR(50),
    signature_image_url TEXT,
    photo_proof_url TEXT,
    latitude NUMERIC(10, 8),
    longitude NUMERIC(11, 8),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS delivery.delivery_audit_logs (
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
-- BAGIAN C: PERLUASAN INVENTORY (ITEM REQUEST + SUBSTITUSI + INTEGRASI SHIPMENT)
-- -----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS inventory.item_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_number VARCHAR(50) NOT NULL UNIQUE,

    requesting_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    requesting_department_id INT NOT NULL REFERENCES master.departments(id),
    requested_by_user_id UUID NOT NULL REFERENCES iam.users(id),

    purpose VARCHAR(40) NOT NULL DEFAULT 'OUTLET_REPLENISHMENT'
        CHECK (purpose IN ('OUTLET_REPLENISHMENT', 'TREATMENT_DEMAND', 'NEW_CAMPAIGN', 'EMERGENCY_STOCK', 'OTHER')),
    urgency VARCHAR(20) NOT NULL DEFAULT 'NORMAL'
        CHECK (urgency IN ('NORMAL', 'URGENT', 'EMERGENCY')),
    needed_by_date DATE,
    notes TEXT,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'VALIDATED_BY_MANAGER', 'APPROVED',
                          'PARTIALLY_FULFILLED', 'FULFILLED', 'REJECTED', 'CANCELLED')),

    validated_by_manager_user_id UUID REFERENCES iam.users(id),
    validated_by_manager_at TIMESTAMPTZ,
    approved_by_head_office_user_id UUID REFERENCES iam.users(id),
    approved_by_head_office_at TIMESTAMPTZ,
    rejection_reason TEXT,

    forwarded_to_purchasing_at TIMESTAMPTZ,
    forwarded_by_user_id UUID REFERENCES iam.users(id),
    forward_notes TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS inventory.item_request_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    quantity_requested NUMERIC(18, 4) NOT NULL CHECK (quantity_requested > 0),
    quantity_transferred NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_transferred >= 0),
    quantity_purchased NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_purchased >= 0),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_item_request_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS inventory.item_request_fulfillments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,
    item_request_item_id UUID NOT NULL REFERENCES inventory.item_request_items(id) ON DELETE CASCADE,

    fulfillment_channel VARCHAR(30) NOT NULL
        CHECK (fulfillment_channel IN ('STOCK_TRANSFER', 'PURCHASE_REQUEST')),
    source_outlet_id INT REFERENCES master.outlets(id),
    stock_transfer_id UUID REFERENCES inventory.stock_transfers(id),
    stock_transfer_item_id UUID REFERENCES inventory.stock_transfer_items(id),
    purchase_request_id UUID REFERENCES purchasing.purchase_requests(id),
    purchase_request_item_id UUID REFERENCES purchasing.purchase_request_items(id),

    requested_item_type VARCHAR(20) NOT NULL
        CHECK (requested_item_type IN ('PRODUCT', 'INGREDIENT')),
    requested_product_id INT REFERENCES master.products(id),
    requested_ingredient_id INT REFERENCES master.ingredients(id),

    fulfilled_item_type VARCHAR(20) NOT NULL
        CHECK (fulfilled_item_type IN ('PRODUCT', 'INGREDIENT')),
    fulfilled_product_id INT REFERENCES master.products(id),
    fulfilled_ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    allocated_quantity NUMERIC(18, 4) NOT NULL CHECK (allocated_quantity > 0),
    is_substituted BOOLEAN NOT NULL DEFAULT FALSE,
    substitution_reason TEXT,

    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_item_request_fulfillments_requested_ref CHECK (
        (requested_item_type = 'PRODUCT' AND requested_product_id IS NOT NULL AND requested_ingredient_id IS NULL) OR
        (requested_item_type = 'INGREDIENT' AND requested_ingredient_id IS NOT NULL AND requested_product_id IS NULL)
    ),
    CONSTRAINT chk_item_request_fulfillments_fulfilled_ref CHECK (
        (fulfilled_item_type = 'PRODUCT' AND fulfilled_product_id IS NOT NULL AND fulfilled_ingredient_id IS NULL) OR
        (fulfilled_item_type = 'INGREDIENT' AND fulfilled_ingredient_id IS NOT NULL AND fulfilled_product_id IS NULL)
    )
);

-- Tautkan transfer antar-cabang ke delivery.shipments & metadata auto-draft dari PO pusat.
ALTER TABLE inventory.stock_transfers
    ADD COLUMN IF NOT EXISTS shipment_id UUID REFERENCES delivery.shipments(id),
    ADD COLUMN IF NOT EXISTS source_purchase_order_id UUID REFERENCES purchasing.purchase_orders(id),
    ADD COLUMN IF NOT EXISTS item_request_id UUID REFERENCES inventory.item_requests(id),
    ADD COLUMN IF NOT EXISTS priority_rank INT NOT NULL DEFAULT 100;

-- -----------------------------------------------------------------------------
-- BAGIAN D: PERLUASAN PURCHASING (4 JENIS DISKON & RELASI M:N PR-PO)
-- -----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS purchasing.vendor_discount_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_code VARCHAR(50) NOT NULL UNIQUE,
    rule_name VARCHAR(150) NOT NULL,
    vendor_id INT NOT NULL REFERENCES master.vendors(id),

    discount_category VARCHAR(30) NOT NULL
        CHECK (discount_category IN (
            'ITEM_LINE_DISCOUNT',
            'MINIMUM_QUANTITY_TIER',
            'MINIMUM_ORDER_AMOUNT',
            'EARLY_PAYMENT_TERM'
        )),

    item_type VARCHAR(20)
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT REFERENCES master.units(id),

    minimum_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (minimum_quantity >= 0),
    minimum_order_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (minimum_order_amount >= 0),

    discount_value_type VARCHAR(20) NOT NULL DEFAULT 'PERCENTAGE'
        CHECK (discount_value_type IN ('PERCENTAGE', 'FIXED_AMOUNT')),
    discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (discount_percentage >= 0 AND discount_percentage <= 100),
    discount_fixed_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_fixed_amount >= 0),

    normal_payment_term_days INT NOT NULL DEFAULT 30 CHECK (normal_payment_term_days >= 0),
    discount_payment_term_days INT NOT NULL DEFAULT 0 CHECK (discount_payment_term_days >= 0),

    valid_from DATE NOT NULL DEFAULT CURRENT_DATE,
    valid_until DATE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_vendor_discount_rules_item_reference CHECK (
        item_type IS NULL OR
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS purchasing.purchase_request_order_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_request_id UUID NOT NULL REFERENCES purchasing.purchase_requests(id) ON DELETE CASCADE,
    purchase_request_item_id UUID NOT NULL REFERENCES purchasing.purchase_request_items(id) ON DELETE CASCADE,
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id) ON DELETE CASCADE,
    purchase_order_item_id UUID NOT NULL REFERENCES purchasing.purchase_order_items(id) ON DELETE CASCADE,
    linked_quantity NUMERIC(18, 4) NOT NULL CHECK (linked_quantity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS purchasing.purchase_order_applied_discounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id) ON DELETE CASCADE,
    purchase_order_item_id UUID REFERENCES purchasing.purchase_order_items(id) ON DELETE CASCADE,
    vendor_discount_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    discount_category VARCHAR(30) NOT NULL
        CHECK (discount_category IN ('ITEM_LINE_DISCOUNT', 'MINIMUM_QUANTITY_TIER', 'MINIMUM_ORDER_AMOUNT', 'EARLY_PAYMENT_TERM')),
    discount_source VARCHAR(20) NOT NULL DEFAULT 'RULE'
        CHECK (discount_source IN ('RULE', 'MANUAL')),
    applied_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0,
    applied_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (applied_amount >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE purchasing.purchase_orders
    ADD COLUMN IF NOT EXISTS shipment_id UUID REFERENCES delivery.shipments(id),
    ADD COLUMN IF NOT EXISTS order_discount_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS order_discount_type VARCHAR(20) NOT NULL DEFAULT 'FIXED_AMOUNT'
        CHECK (order_discount_type IN ('PERCENTAGE', 'FIXED_AMOUNT')),
    ADD COLUMN IF NOT EXISTS order_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (order_discount_percentage >= 0),
    ADD COLUMN IF NOT EXISTS order_discount_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (order_discount_amount >= 0),
    ADD COLUMN IF NOT EXISTS early_payment_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS normal_payment_term_days INT NOT NULL DEFAULT 30,
    ADD COLUMN IF NOT EXISTS discount_payment_term_days INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0;

ALTER TABLE purchasing.purchase_order_items
    ADD COLUMN IF NOT EXISTS discount_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS discount_source VARCHAR(30) NOT NULL DEFAULT 'MANUAL'
        CHECK (discount_source IN ('MANUAL', 'ITEM_LINE_DISCOUNT', 'MINIMUM_QUANTITY_TIER')),
    ADD COLUMN IF NOT EXISTS discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (discount_percentage >= 0);

ALTER TABLE purchasing.purchase_requests
    ADD COLUMN IF NOT EXISTS item_request_id UUID REFERENCES inventory.item_requests(id);

ALTER TABLE purchasing.vendor_bills
    ADD COLUMN IF NOT EXISTS normal_payment_term_days INT NOT NULL DEFAULT 30,
    ADD COLUMN IF NOT EXISTS discount_payment_term_days INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_deadline_date DATE,
    ADD COLUMN IF NOT EXISTS early_payment_discount_taken_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (early_payment_discount_taken_amount >= 0);

-- -----------------------------------------------------------------------------
-- BAGIAN E: INDEKS PERFORMA QUERY, FILTER & SORTING SERVER-SIDE
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_shipments_reference ON delivery.shipments(reference_type, reference_id);
CREATE INDEX IF NOT EXISTS idx_shipments_status_created ON delivery.shipments(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_shipments_outlets ON delivery.shipments(source_outlet_id, target_outlet_id);
CREATE INDEX IF NOT EXISTS idx_shipments_tracking ON delivery.shipments(tracking_number);
CREATE INDEX IF NOT EXISTS idx_shipment_items_shipment ON delivery.shipment_items(shipment_id);
CREATE INDEX IF NOT EXISTS idx_freight_costs_shipment ON delivery.freight_costs(shipment_id);
CREATE INDEX IF NOT EXISTS idx_cost_allocations_shipment_item ON delivery.cost_allocations(shipment_item_id);
CREATE INDEX IF NOT EXISTS idx_cost_allocations_valuation_layer ON delivery.cost_allocations(valuation_layer_id);
CREATE INDEX IF NOT EXISTS idx_delivery_audit_logs_entity ON delivery.delivery_audit_logs(entity_type, entity_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_item_requests_status_created ON inventory.item_requests(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_item_requests_outlet ON inventory.item_requests(requesting_outlet_id);
CREATE INDEX IF NOT EXISTS idx_item_request_items_request ON inventory.item_request_items(item_request_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_request ON inventory.item_request_fulfillments(item_request_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_transfer ON inventory.item_request_fulfillments(stock_transfer_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_pr ON inventory.item_request_fulfillments(purchase_request_id);

CREATE INDEX IF NOT EXISTS idx_vendor_discount_rules_vendor ON purchasing.vendor_discount_rules(vendor_id, is_active);
CREATE INDEX IF NOT EXISTS idx_pr_po_links_pr ON purchasing.purchase_request_order_links(purchase_request_id);
CREATE INDEX IF NOT EXISTS idx_pr_po_links_po ON purchasing.purchase_request_order_links(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_po_applied_discounts_po ON purchasing.purchase_order_applied_discounts(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_stock_transfers_item_request ON inventory.stock_transfers(item_request_id);

-- -----------------------------------------------------------------------------
-- BAGIAN F: RBAC IZIN BARU & PEMETAAN ROLE
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('delivery:shipment:read',              'delivery', 'shipment', 'read',              'Lihat Pengiriman & Surat Jalan', 'Melihat daftar, detail, dan jejak pengiriman'),
    ('delivery:shipment:create',            'delivery', 'shipment', 'create',            'Buat Pengiriman & Surat Jalan', 'Membuat draf surat jalan dan rincian biaya pengiriman'),
    ('delivery:shipment:manifest',          'delivery', 'shipment', 'manifest',          'Manifest Pengiriman',           'Menandai pengiriman siap berangkat (manifest)'),
    ('delivery:shipment:dispatch',          'delivery', 'shipment', 'dispatch',          'Kirim Pengiriman',              'Memberangkatkan pengiriman dan mencatat waktu kirim'),
    ('delivery:shipment:deliver',           'delivery', 'shipment', 'deliver',           'Konfirmasi Bukti Terima',       'Mencatat Proof of Delivery, penerima, foto, dan koordinat'),
    ('delivery:shipment:cancel',            'delivery', 'shipment', 'cancel',            'Batalkan Pengiriman',           'Membatalkan pengiriman yang belum berangkat'),
    ('delivery:freight:manage',             'delivery', 'freight',  'manage',            'Kelola Biaya Pengiriman',       'Menambah atau mengubah komponen ongkos kirim'),
    ('delivery:allocation:manage',          'delivery', 'allocation', 'manage',          'Kelola Alokasi Landed Cost',    'Menjalankan alokasi 4 metode ke lapisan valuasi'),
    ('delivery:audit:read',                 'delivery', 'audit',    'read',              'Lihat Audit Pengiriman',        'Melihat jejak audit modul pengiriman'),
    ('inventory:item_request:read',         'inventory', 'item_request', 'read',          'Lihat Permintaan Barang',       'Melihat daftar dan detail permintaan barang cabang (IR)'),
    ('inventory:item_request:create',       'inventory', 'item_request', 'create',        'Buat Permintaan Barang',        'Membuat, mengubah, dan mengajukan permintaan barang cabang'),
    ('inventory:item_request:validate',     'inventory', 'item_request', 'validate',      'Validasi BM Permintaan Barang', 'Memvalidasi atau menolak permintaan barang pada Level 1 (BM)'),
    ('inventory:item_request:approve',      'inventory', 'item_request', 'approve',       'Setujui HO Permintaan Barang',  'Menyetujui atau menolak permintaan barang pada Level 2 (Head Office)'),
    ('inventory:item_request:fulfill_transfer', 'inventory', 'item_request', 'fulfill_transfer', 'Proses ke Item Transit', 'Memproses permintaan barang menjadi transfer antar-cabang'),
    ('inventory:item_request:forward',      'inventory', 'item_request', 'forward',       'Teruskan ke Purchasing',        'Menandai kekurangan permintaan barang untuk diteruskan ke Purchasing'),
    ('inventory:item_request:triage',       'inventory', 'item_request', 'triage',        'Triage Permintaan Barang',      'Melihat Real ATP dan mengalokasikan permintaan ke transfer/pembelian'),
    ('purchasing:discount:read',            'purchasing', 'discount', 'read',             'Lihat Aturan Diskon Vendor',    'Melihat aturan 4 jenis diskon pembelian'),
    ('purchasing:discount:create',          'purchasing', 'discount', 'create',           'Buat Aturan Diskon Vendor',     'Membuat dan mengubah aturan diskon vendor'),
    ('purchasing:discount:toggle',          'purchasing', 'discount', 'toggle',           'Aktifkan/Nonaktifkan Diskon',   'Mengaktifkan atau menonaktifkan aturan diskon vendor'),
    ('purchasing:request:fulfill_full',     'purchasing', 'request',  'fulfill_full',     'Proses Penuh Permintaan Barang', 'Memproses permintaan barang ke Item Transit maupun Purchase Request'),
    ('supply_chain:lineage:read',           'supply_chain', 'lineage', 'read',            'Lihat Alur Dokumen',            'Menelusuri graf alur dokumen rantai pasok dua arah')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Peran tambahan yang dirujuk matriks RBAC PRD-016.
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description) VALUES
    ('PERAWAT', 'Perawat Klinik', 'OUTLET', NULL, false,
     'Mengajukan permintaan barang cabang dan mengelola kebutuhan klinis harian')
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    data_scope = EXCLUDED.data_scope,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- SUPER_ADMIN & HO_MANAGER: seluruh izin baru.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'HO_MANAGER')
  AND (p.code LIKE 'delivery:%' OR p.code LIKE 'inventory:item_request:%'
       OR p.code LIKE 'purchasing:discount:%' OR p.code = 'purchasing:request:fulfill_full'
       OR p.code = 'supply_chain:lineage:read')
ON CONFLICT DO NOTHING;

-- INVENTORY_MGR: pengiriman penuh, item request triage/transfer, diskon baca, lineage.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'INVENTORY_MGR'
  AND p.code IN (
    'delivery:shipment:read', 'delivery:shipment:create', 'delivery:shipment:manifest',
    'delivery:shipment:dispatch', 'delivery:shipment:deliver', 'delivery:shipment:cancel',
    'delivery:freight:manage', 'delivery:allocation:manage', 'delivery:audit:read',
    'inventory:item_request:read', 'inventory:item_request:create',
    'inventory:item_request:validate', 'inventory:item_request:approve',
    'inventory:item_request:fulfill_transfer', 'inventory:item_request:forward',
    'inventory:item_request:triage',
    'purchasing:discount:read', 'supply_chain:lineage:read'
  )
ON CONFLICT DO NOTHING;

-- PROCUREMENT_MGR: pengiriman baca/kelola, item request triage penuh, diskon penuh, lineage.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'PROCUREMENT_MGR'
  AND p.code IN (
    'delivery:shipment:read', 'delivery:shipment:create', 'delivery:shipment:manifest',
    'delivery:shipment:dispatch', 'delivery:shipment:deliver',
    'delivery:freight:manage', 'delivery:allocation:manage', 'delivery:audit:read',
    'inventory:item_request:read', 'inventory:item_request:triage',
    'inventory:item_request:fulfill_transfer', 'inventory:item_request:forward',
    'purchasing:request:fulfill_full',
    'purchasing:discount:read', 'purchasing:discount:create', 'purchasing:discount:toggle',
    'supply_chain:lineage:read'
  )
ON CONFLICT DO NOTHING;

-- FINANCE_MGR: pengiriman baca, diskon baca, lineage.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'FINANCE_MGR'
  AND p.code IN (
    'delivery:shipment:read', 'delivery:audit:read',
    'purchasing:discount:read', 'supply_chain:lineage:read'
  )
ON CONFLICT DO NOTHING;

-- BRANCH_MGR: buat/validasi IR, pengiriman baca + POD, lineage.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
    'delivery:shipment:read', 'delivery:shipment:deliver', 'delivery:audit:read',
    'inventory:item_request:read', 'inventory:item_request:create',
    'inventory:item_request:validate',
    'supply_chain:lineage:read'
  )
ON CONFLICT DO NOTHING;

-- APOTEKER & PERAWAT: buat/baca item request, pengiriman baca + POD.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('APOTEKER', 'PERAWAT')
  AND p.code IN (
    'delivery:shipment:read', 'delivery:shipment:deliver',
    'inventory:item_request:read', 'inventory:item_request:create',
    'supply_chain:lineage:read'
  )
ON CONFLICT DO NOTHING;

COMMIT;
