-- =============================================================================
-- SKEMA PURCHASING & DELIVERY — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- Standar Penamaan: Nama lengkap tanpa singkatan (self-documenting schema)
-- Standar ID: Hybrid ID (master.* = INT, transaksi = UUID, audit = BIGINT IDENTITY)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS purchasing;
CREATE SCHEMA IF NOT EXISTS delivery;

-- =============================================================================
-- === SECTION 0: PENYELARASAN MASTER DATA (COURIERS & DIMENSI FISIK ITEM) ===
-- =============================================================================

ALTER TABLE master.couriers
    ADD COLUMN IF NOT EXISTS courier_type VARCHAR(30) NOT NULL DEFAULT '3PL_EXPRESS'
        CHECK (courier_type IN ('3PL_EXPRESS', 'FREIGHT_FORWARDER', 'INTERNAL_DRIVER', 'VENDOR_SELF_DELIVERY')),
    ADD COLUMN IF NOT EXISTS contact_person_name VARCHAR(100),
    ADD COLUMN IF NOT EXISTS phone_number VARCHAR(30),
    ADD COLUMN IF NOT EXISTS email_address VARCHAR(100);

ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    ADD COLUMN IF NOT EXISTS volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0);

ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    ADD COLUMN IF NOT EXISTS volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0);

-- =============================================================================
-- === SECTION A: PURCHASING ===
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. PURCHASE REQUEST HEADER (Permintaan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_request_number VARCHAR(50) NOT NULL UNIQUE,

    requested_by_user_id INT NOT NULL REFERENCES master.users(id),
    requesting_department_id INT NOT NULL REFERENCES master.departments(id),
    destination_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),

    purpose VARCHAR(40) NOT NULL
        CHECK (purpose IN ('STOCK_REPLENISHMENT', 'OUTLET_REQUISITION', 'PROJECT', 'MAINTENANCE', 'OTHER')),
    urgency VARCHAR(20) NOT NULL DEFAULT 'NORMAL'
        CHECK (urgency IN ('NORMAL', 'URGENT', 'EMERGENCY')),
    priority VARCHAR(20) NOT NULL DEFAULT 'MEDIUM'
        CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),

    expected_delivery_date DATE,
    notes TEXT,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_ORDERED', 'ORDERED', 'REJECTED', 'CANCELLED')),

    approval_level_1_by_user_id INT REFERENCES master.users(id),
    approval_level_1_at TIMESTAMPTZ,
    approval_level_2_by_user_id INT REFERENCES master.users(id),
    approval_level_2_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. PURCHASE REQUEST ITEMS (Detail Item Permintaan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_request_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_request_id UUID NOT NULL REFERENCES purchasing.purchase_requests(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    quantity_requested NUMERIC(18, 4) NOT NULL CHECK (quantity_requested > 0),
    quantity_ordered NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_ordered >= 0),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),

    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_purchase_request_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 3. PURCHASE ORDER HEADER (Pesanan Pembelian ke Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_number VARCHAR(50) NOT NULL UNIQUE,
    vendor_id INT NOT NULL REFERENCES master.vendors(id),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),
    destination_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    purchase_request_id UUID REFERENCES purchasing.purchase_requests(id),

    currency_code VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate NUMERIC(18, 4) NOT NULL DEFAULT 1.0000 CHECK (exchange_rate > 0),

    subtotal_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (subtotal_amount >= 0),
    discount_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    total_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_amount >= 0),

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_RECEIVED',
                          'RECEIVED', 'CANCELLED', 'CLOSED')),

    expected_delivery_date DATE,
    payment_terms VARCHAR(200),
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    approved_by_user_id INT REFERENCES master.users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. PURCHASE ORDER ITEMS (Detail Item Pesanan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id) ON DELETE CASCADE,
    purchase_request_item_id UUID REFERENCES purchasing.purchase_request_items(id),

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    quantity_ordered NUMERIC(18, 4) NOT NULL CHECK (quantity_ordered > 0),
    unit_price NUMERIC(18, 4) NOT NULL CHECK (unit_price >= 0),
    discount_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_rate NUMERIC(5, 2) NOT NULL DEFAULT 0 CHECK (tax_rate >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    subtotal_amount NUMERIC(18, 4) NOT NULL CHECK (subtotal_amount >= 0),

    quantity_received NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_purchase_order_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 5. GOODS RECEIPTS HEADER (Penerimaan Barang di Gudang)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.goods_receipts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    goods_receipt_number VARCHAR(50) NOT NULL UNIQUE,
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),

    receiver_company_id INT NOT NULL REFERENCES master.companies(id),
    destination_outlet_id INT NOT NULL REFERENCES master.outlets(id),

    courier_id INT REFERENCES master.couriers(id) ON DELETE RESTRICT,
    shipping_carrier_name VARCHAR(100),
    tracking_number VARCHAR(100),
    shipping_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0),
    shipping_cost_paid_by VARCHAR(20) NOT NULL DEFAULT 'BUYER'
        CHECK (shipping_cost_paid_by IN ('BUYER', 'SUPPLIER', 'SHARED')),
    cost_allocation_method VARCHAR(20) NOT NULL DEFAULT 'BY_VALUE'
        CHECK (cost_allocation_method IN ('BY_VOLUME', 'BY_WEIGHT', 'BY_QUANTITY', 'BY_VALUE')),

    received_by_user_id INT NOT NULL REFERENCES master.users(id),
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    status VARCHAR(30) NOT NULL DEFAULT 'RECEIVED'
        CHECK (status IN ('DRAFT', 'RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL', 'CANCELLED')),

    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. GOODS RECEIPT ITEMS (Detail Penerimaan Fisik, Kontrol Kualitas & Batch)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.goods_receipt_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    goods_receipt_id UUID NOT NULL REFERENCES purchasing.goods_receipts(id) ON DELETE CASCADE,
    purchase_order_item_id UUID NOT NULL REFERENCES purchasing.purchase_order_items(id),

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    quantity_ordered NUMERIC(18, 4) NOT NULL CHECK (quantity_ordered > 0),
    quantity_received NUMERIC(18, 4) NOT NULL CHECK (quantity_received >= 0),
    quantity_accepted NUMERIC(18, 4) NOT NULL CHECK (quantity_accepted >= 0),
    quantity_rejected NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_rejected >= 0),

    batch_id UUID REFERENCES inventory.item_batches(id),
    batch_number VARCHAR(100),
    expiry_date DATE,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_goods_receipt_items_quantity_accepted CHECK (quantity_accepted <= quantity_received),
    CONSTRAINT chk_goods_receipt_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 7. VENDOR BILLS (Faktur Tagihan dari Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.vendor_bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_bill_number VARCHAR(50) NOT NULL UNIQUE,
    vendor_invoice_number VARCHAR(100) NOT NULL,

    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),
    vendor_id INT NOT NULL REFERENCES master.vendors(id),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),

    bill_date DATE NOT NULL,
    due_date DATE NOT NULL,

    subtotal_amount NUMERIC(18, 4) NOT NULL CHECK (subtotal_amount >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    shipping_fee_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (shipping_fee_amount >= 0),
    total_amount NUMERIC(18, 4) NOT NULL CHECK (total_amount >= 0),

    payment_status VARCHAR(30) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'CANCELLED')),

    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 8. THREE-WAY MATCHES (Pencocokan Pesanan, Penerimaan & Faktur Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.three_way_matches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_bill_id UUID NOT NULL UNIQUE REFERENCES purchasing.vendor_bills(id) ON DELETE CASCADE,
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),
    goods_receipt_id UUID NOT NULL REFERENCES purchasing.goods_receipts(id),

    is_quantity_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_price_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_tax_matched BOOLEAN NOT NULL DEFAULT FALSE,

    match_status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (match_status IN ('PENDING', 'MATCHED', 'DISCREPANCY', 'FORCE_APPROVED', 'REJECTED')),

    price_variance_amount NUMERIC(18, 4) NOT NULL DEFAULT 0,
    quantity_variance NUMERIC(18, 4) NOT NULL DEFAULT 0,
    discrepancy_notes TEXT,
    verified_by_user_id INT REFERENCES master.users(id),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 9. DEBIT NOTES (Nota Debit / Retur Pembelian ke Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.debit_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_number VARCHAR(50) NOT NULL UNIQUE,

    vendor_id INT NOT NULL REFERENCES master.vendors(id),
    buyer_company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    goods_receipt_id UUID REFERENCES purchasing.goods_receipts(id),
    vendor_bill_id UUID REFERENCES purchasing.vendor_bills(id),

    return_reason VARCHAR(50) NOT NULL
        CHECK (return_reason IN ('DAMAGED_GOODS', 'WRONG_ITEM', 'OVER_BILLED', 'EXPIRED', 'OTHER')),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'ISSUED_TO_VENDOR', 'ACCEPTED_BY_VENDOR', 'REFUNDED', 'CANCELLED')),

    total_amount NUMERIC(18, 4) NOT NULL CHECK (total_amount >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 10. DEBIT NOTE ITEMS (Detail Item Retur Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.debit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_id UUID NOT NULL REFERENCES purchasing.debit_notes(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    batch_id UUID REFERENCES inventory.item_batches(id),

    quantity_returned NUMERIC(18, 4) NOT NULL CHECK (quantity_returned > 0),
    unit_price NUMERIC(18, 4) NOT NULL CHECK (unit_price >= 0),
    subtotal_amount NUMERIC(18, 4) NOT NULL CHECK (subtotal_amount >= 0),
    batch_number VARCHAR(100),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_debit_note_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 11. PURCHASING AUDIT LOGS (Jejak Audit Modul Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchasing_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    action VARCHAR(40) NOT NULL,
    actor_user_id INT REFERENCES master.users(id),
    actor_name VARCHAR(150),
    outlet_id INT REFERENCES master.outlets(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- === SECTION B: DELIVERY ===
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. SHIPMENTS HEADER (Pengiriman Masuk, Keluar & Antar-Cabang)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.shipments (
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

    total_weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0,
    total_volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0,
    total_packages INT NOT NULL DEFAULT 1 CHECK (total_packages >= 1),
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. SHIPMENT ITEMS (Detail Item Pengiriman)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.shipment_items (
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
    weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_shipment_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 3. FREIGHT COSTS (Rincian Komponen Biaya Pengiriman)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.freight_costs (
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

-- -----------------------------------------------------------------------------
-- 4. COST ALLOCATIONS (Alokasi Landed Cost ke HPP Persediaan)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.cost_allocations (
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

-- -----------------------------------------------------------------------------
-- 5. PROOF OF DELIVERIES (Bukti Serah Terima Pengiriman)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.proof_of_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    received_by_name VARCHAR(100) NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    recipient_relation VARCHAR(50),
    signature_image_url TEXT,
    photo_proof_url TEXT,
    latitude NUMERIC(10, 8),
    longitude NUMERIC(11, 8),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. DELIVERY AUDIT LOGS (Jejak Audit Modul Pengiriman)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.delivery_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    action VARCHAR(40) NOT NULL,
    actor_user_id INT REFERENCES master.users(id),
    actor_name VARCHAR(150),
    outlet_id INT REFERENCES master.outlets(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- INDEXING UNTUK OPTIMASI QUERY, FILTER & SORTING SERVER-SIDE
-- =============================================================================
CREATE INDEX idx_purchase_requests_status_created ON purchasing.purchase_requests(status, created_at DESC);
CREATE INDEX idx_purchase_requests_outlet ON purchasing.purchase_requests(destination_outlet_id);
CREATE INDEX idx_purchase_requests_department ON purchasing.purchase_requests(requesting_department_id);
CREATE INDEX idx_purchase_request_items_request_id ON purchasing.purchase_request_items(purchase_request_id);

CREATE INDEX idx_purchase_orders_status_created ON purchasing.purchase_orders(status, created_at DESC);
CREATE INDEX idx_purchase_orders_vendor ON purchasing.purchase_orders(vendor_id);
CREATE INDEX idx_purchase_orders_outlet ON purchasing.purchase_orders(destination_outlet_id);
CREATE INDEX idx_purchase_order_items_order_id ON purchasing.purchase_order_items(purchase_order_id);

CREATE INDEX idx_goods_receipts_order_id ON purchasing.goods_receipts(purchase_order_id);
CREATE INDEX idx_goods_receipts_outlet_received ON purchasing.goods_receipts(destination_outlet_id, received_at DESC);
CREATE INDEX idx_goods_receipt_items_receipt_id ON purchasing.goods_receipt_items(goods_receipt_id);

CREATE INDEX idx_vendor_bills_order_id ON purchasing.vendor_bills(purchase_order_id);
CREATE INDEX idx_vendor_bills_vendor_status ON purchasing.vendor_bills(vendor_id, payment_status);
CREATE INDEX idx_three_way_matches_status ON purchasing.three_way_matches(match_status);
CREATE INDEX idx_debit_notes_vendor_status ON purchasing.debit_notes(vendor_id, status);
CREATE INDEX idx_purchasing_audit_logs_entity ON purchasing.purchasing_audit_logs(entity_type, entity_id, created_at DESC);

CREATE INDEX idx_shipments_reference ON delivery.shipments(reference_type, reference_id);
CREATE INDEX idx_shipments_company_status ON delivery.shipments(company_id, status);
CREATE INDEX idx_shipments_outlets ON delivery.shipments(source_outlet_id, target_outlet_id);
CREATE INDEX idx_shipments_tracking ON delivery.shipments(tracking_number);
CREATE INDEX idx_shipment_items_shipment ON delivery.shipment_items(shipment_id);
CREATE INDEX idx_freight_costs_shipment ON delivery.freight_costs(shipment_id);
CREATE INDEX idx_cost_allocations_shipment_item ON delivery.cost_allocations(shipment_item_id);
CREATE INDEX idx_cost_allocations_valuation_layer ON delivery.cost_allocations(valuation_layer_id);
CREATE INDEX idx_delivery_audit_logs_entity ON delivery.delivery_audit_logs(entity_type, entity_id, created_at DESC);