-- =============================================================================
-- SKEMA PURCHASING & DELIVERY — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Disesuaikan dengan arsitektur 30 skema yang sudah ada:
--   • master.vendors (bukan suppliers) — konsisten dengan MASTER_TABLE (42 tabel)
--   • master.companies, master.outlets, master.users, master.units, master.products
--   • inventory.valuation_layers — landed cost allocation ke HPP
--   • sales.fulfillment_orders — fulfill outbound delivery
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS purchasing;
CREATE SCHEMA IF NOT EXISTS delivery;

-- =============================================================================
-- === SECTION A: PURCHASING ===
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. PURCHASE REQUEST HEADER (Permintaan Pembelian — Awal Rantai Pengadaan)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pr_number VARCHAR(50) NOT NULL UNIQUE,

    requested_by_user_id UUID NOT NULL REFERENCES master.users(id),
    requesting_department_id UUID NOT NULL REFERENCES master.departments(id),
    destination_outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    buyer_company_id UUID NOT NULL REFERENCES master.companies(id),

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

    -- Approval 2 level (struktur PT multi-level)
    approval_level_1_by_user_id UUID REFERENCES master.users(id),
    approval_level_1_at TIMESTAMPTZ,
    approval_level_2_by_user_id UUID REFERENCES master.users(id),
    approval_level_2_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. PURCHASE REQUEST ITEMS (Detail Item yang Diminta)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.pr_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pr_id UUID NOT NULL REFERENCES purchasing.purchase_requests(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES master.products(id),
    unit_id UUID NOT NULL REFERENCES master.units(id),

    quantity_requested NUMERIC(12, 4) NOT NULL CHECK (quantity_requested > 0),
    buyer_company_id UUID NOT NULL REFERENCES master.companies(id),

    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. PURCHASE ORDER HEADER
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.purchase_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_number VARCHAR(50) NOT NULL UNIQUE,
    vendor_id UUID NOT NULL,                       -- master.vendors (pemasok)
    buyer_company_id UUID NOT NULL,                -- PT pemesan (alokasi biaya)
    destination_outlet_id UUID NOT NULL,           -- cabang/gudang tujuan barang
    pr_from_request_id UUID,                       -- OPSIONAL: asal PR (batch PR -> PO)
    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate NUMERIC(12, 4) DEFAULT 1.0000,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_RECEIVED',
                          'RECEIVED', 'CANCELLED', 'CLOSED')),

    expected_delivery_date DATE,
    terms VARCHAR(200),                            -- incoterm / syarat pembayaran
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES master.users(id),
    approved_by_user_id UUID,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_po_pr FOREIGN KEY (pr_from_request_id) REFERENCES purchasing.purchase_requests(id)
);

-- -----------------------------------------------------------------------------
-- 4. DETAIL ITEM PURCHASE ORDER (PO Items)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.po_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES master.products(id),
    unit_id UUID NOT NULL REFERENCES master.units(id), -- PCS, Box, Carton, dll
    pr_item_id UUID REFERENCES purchasing.pr_items(id), -- OPSIONAL: PR item yang dikonversi

    quantity_ordered NUMERIC(12, 4) NOT NULL CHECK (quantity_ordered > 0),
    unit_price NUMERIC(18, 4) NOT NULL CHECK (unit_price >= 0),
    discount_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_rate NUMERIC(5, 2) NOT NULL DEFAULT 0 CHECK (tax_rate >= 0), -- misal 11
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    subtotal NUMERIC(18, 4) NOT NULL CHECK (subtotal >= 0),

    quantity_received NUMERIC(12, 4) NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),

    -- Multi-PT Detail Allocation
    buyer_company_id UUID NOT NULL REFERENCES master.companies(id), -- PT penanggung biaya item

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. GOODS RECEIPT NOTES / GRN HEADER (Penerimaan & Delivery Logistics)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.goods_receipts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grn_number VARCHAR(50) NOT NULL UNIQUE,
    po_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),

    company_id UUID NOT NULL REFERENCES master.companies(id),        -- PT penerima
    destination_outlet_id UUID NOT NULL REFERENCES master.outlets(id), -- cabang/gudang

    -- Informasi Logistik & Delivery Tracking
    shipping_carrier VARCHAR(100),   -- vendor logistik/ekspedisi (JNE, Internal Fleet, dll)
    tracking_number VARCHAR(100),    -- nomor resi / surat jalan vendor
    shipping_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0),
    shipping_cost_paid_by VARCHAR(20) NOT NULL DEFAULT 'BUYER'
        CHECK (shipping_cost_paid_by IN ('BUYER','SUPPLIER','SHARED')),

    received_by_user_id UUID NOT NULL REFERENCES master.users(id), -- staf gudang/cabang
    received_date TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    status VARCHAR(30) NOT NULL DEFAULT 'RECEIVED'
        CHECK (status IN ('DRAFT','RECEIVED','INSPECTED','RETURNED_PARTIAL','CANCELLED')),

    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. GOODS RECEIPT ITEMS (Detail Penerimaan Fisik & Quality Check)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.gr_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    goods_receipt_id UUID NOT NULL REFERENCES purchasing.goods_receipts(id) ON DELETE CASCADE,
    po_item_id UUID NOT NULL REFERENCES purchasing.po_items(id),
    product_id UUID NOT NULL REFERENCES master.products(id),

    quantity_ordered NUMERIC(12, 4) NOT NULL CHECK (quantity_ordered > 0),
    quantity_received NUMERIC(12, 4) NOT NULL CHECK (quantity_received >= 0), -- fisik tiba
    quantity_accepted NUMERIC(12, 4) NOT NULL CHECK (quantity_accepted >= 0), -- lolos QC
    quantity_rejected NUMERIC(12, 4) NOT NULL DEFAULT 0 CHECK (quantity_rejected >= 0), -- rusak/defect

    -- Tracking Batch & Expired (krusial F&B / Medical / Retail)
    batch_number VARCHAR(100),
    expired_date DATE,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_gri_qty_accepted CHECK (quantity_accepted <= quantity_received)
);

-- -----------------------------------------------------------------------------
-- 7. VENDOR BILLS (Faktur Tagihan dari Supplier)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.vendor_bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bill_number VARCHAR(50) NOT NULL UNIQUE,        -- nomor bill internal
    vendor_invoice_number VARCHAR(100) NOT NULL,   -- faktur asli supplier

    po_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),
    vendor_id UUID NOT NULL REFERENCES master.vendors(id),
    buyer_company_id UUID NOT NULL REFERENCES master.companies(id), -- PT WAJIB bayar

    bill_date DATE NOT NULL,
    due_date DATE NOT NULL,

    subtotal NUMERIC(18, 4) NOT NULL CHECK (subtotal >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    shipping_fee NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (shipping_fee >= 0),
    total_amount NUMERIC(18, 4) NOT NULL CHECK (total_amount >= 0),

    payment_status VARCHAR(30) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID','PARTIALLY_PAID','PAID','CANCELLED')),

    created_by_user_id UUID NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 8. THREE-WAY MATCHING LOG (PO vs GRN vs Bill)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.three_way_matches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_bill_id UUID NOT NULL UNIQUE REFERENCES purchasing.vendor_bills(id) ON DELETE CASCADE,
    po_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),
    goods_receipt_id UUID NOT NULL REFERENCES purchasing.goods_receipts(id),

    is_qty_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_price_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_tax_matched BOOLEAN NOT NULL DEFAULT FALSE,

    match_status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (match_status IN ('PENDING','MATCHED','DISCREPANCY','FORCE_APPROVED','REJECTED')),

    price_variance_amount NUMERIC(18, 4) NOT NULL DEFAULT 0,
    qty_variance_amount NUMERIC(12, 4) NOT NULL DEFAULT 0,
    discrepancy_notes TEXT,
    verified_by_user_id UUID REFERENCES master.users(id),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 9. DEBIT NOTES / PURCHASE RETURN (Retur Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.debit_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_number VARCHAR(50) NOT NULL UNIQUE,

    vendor_id UUID NOT NULL REFERENCES master.vendors(id),
    buyer_company_id UUID NOT NULL REFERENCES master.companies(id),
    goods_receipt_id UUID REFERENCES purchasing.goods_receipts(id), -- asal barang rusak
    vendor_bill_id UUID REFERENCES purchasing.vendor_bills(id),       -- potong utang

    reason VARCHAR(50) NOT NULL
        CHECK (reason IN ('DAMAGED_GOODS','WRONG_ITEM','OVER_BILLED','EXPIRED','OTHER')),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','ISSUED_TO_VENDOR','ACCEPTED_BY_VENDOR','REFUNDED','CANCELLED')),

    total_amount NUMERIC(18, 4) NOT NULL CHECK (total_amount >= 0),
    tax_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 10. DEBIT NOTE ITEMS (Detail Barang Diretur)
-- -----------------------------------------------------------------------------
CREATE TABLE purchasing.debit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_id UUID NOT NULL REFERENCES purchasing.debit_notes(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES master.products(id),
    unit_id UUID NOT NULL REFERENCES master.units(id),

    quantity_returned NUMERIC(12, 4) NOT NULL CHECK (quantity_returned > 0),
    unit_price NUMERIC(18, 4) NOT NULL CHECK (unit_price >= 0),
    subtotal NUMERIC(18, 4) NOT NULL CHECK (subtotal >= 0),
    batch_number VARCHAR(100),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- SECTION B: DELIVERY
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 1. MASTER KURIR / EKSPEDISI / ARMADA LOGISTIK
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.couriers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    courier_code VARCHAR(30) NOT NULL UNIQUE,  -- JNE, JNT, INTERNAL_FLEET, POS_LOGISTICS
    name VARCHAR(100) NOT NULL,
    type VARCHAR(30) NOT NULL
        CHECK (type IN ('3PL_EXPRESS','FREIGHT_FORWARDER','INTERNAL_DRIVER','VENDOR_SELF_DELIVERY')),
    contact_person VARCHAR(100),
    phone VARCHAR(30),
    email VARCHAR(100),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. HEADER SHIPMENT (Inbound, Outbound, Inter-Outlet)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_number VARCHAR(50) NOT NULL UNIQUE,
    tracking_number VARCHAR(100),
    company_id UUID NOT NULL REFERENCES master.companies(id),

    -- Polymorphic Reference ke dokumen sumber
    reference_type VARCHAR(30) NOT NULL
        CHECK (reference_type IN ('PURCHASE_ORDER','GOODS_RECEIPT','SALES_ORDER','STOCK_TRANSFER','FULFILLMENT_ORDER')),
    reference_id UUID NOT NULL,

    courier_id UUID NOT NULL REFERENCES delivery.couriers(id) ON DELETE RESTRICT,
    driver_name VARCHAR(100),
    vehicle_plate_number VARCHAR(20),

    origin_address TEXT NOT NULL,
    origin_city VARCHAR(100),
    destination_address TEXT NOT NULL,
    destination_city VARCHAR(100),

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','MANIFESTED','IN_TRANSIT','DELIVERED','RETURNED','CANCELLED')),
    shipped_at TIMESTAMPTZ,
    estimated_arrival TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,

    total_weight_kg NUMERIC(12, 3) DEFAULT 0.000,
    total_volume_cbm NUMERIC(12, 4) DEFAULT 0.0000,
    total_packages INT DEFAULT 1,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. DETAIL ITEM PENGIRIMAN
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.shipment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES master.products(id),
    unit_id UUID NOT NULL REFERENCES master.units(id),
    quantity_shipped NUMERIC(12, 4) NOT NULL CHECK (quantity_shipped > 0),
    quantity_received NUMERIC(12, 4) DEFAULT 0 CHECK (quantity_received >= 0),
    weight_kg NUMERIC(12, 3) DEFAULT 0,
    volume_cbm NUMERIC(12, 4) DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. BREAKDOWN BIAYA ONGKOS / FREIGHT COSTS
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.freight_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    company_id UUID NOT NULL REFERENCES master.companies(id), -- PT pemikul biaya

    cost_type VARCHAR(40) NOT NULL
        CHECK (cost_type IN ('BASE_FREIGHT','FUEL_SURCHARGE','INSURANCE','LOADING_UNLOADING','CUSTOMS_DUTY','PACKING_FEE','OTHER')),
    amount NUMERIC(15, 2) NOT NULL CHECK (amount >= 0),
    currency VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate NUMERIC(12, 4) DEFAULT 1.0000,

    payment_bearer VARCHAR(20) NOT NULL
        CHECK (payment_bearer IN ('BUYER','SELLER','CUSTOMER')),
    payment_status VARCHAR(20) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID','PARTIALLY_PAID','PAID','INCLUDED_IN_BILL')),
    vendor_bill_id UUID REFERENCES purchasing.vendor_bills(id), -- tagihan ekspedisi terpisah
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. ALOKASI LANDED COST KE HPP (Landed Cost Allocation)
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.cost_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    shipment_item_id UUID NOT NULL REFERENCES delivery.shipment_items(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES master.products(id),

    allocation_method VARCHAR(20) NOT NULL
        CHECK (allocation_method IN ('BY_WEIGHT','BY_VOLUME','BY_VALUE','EQUAL_SPLIT')),
    allocated_cost_amount NUMERIC(15, 2) NOT NULL CHECK (allocated_cost_amount >= 0),

    -- Sinkronisasi HPP / Landed Cost ke Inventory
    valuation_layer_id UUID REFERENCES inventory.valuation_layers(id), -- tambah HPP
    is_applied_to_cogs BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. PROOF OF DELIVERY (POD) & LOG TRACKING
-- -----------------------------------------------------------------------------
CREATE TABLE delivery.proof_of_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    received_by_name VARCHAR(100) NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    recipient_relation VARCHAR(50),  -- YANG_BERSANGKUTAN, SATPAM, KARYAWAN_GUDANG
    signature_image_url TEXT,
    photo_proof_url TEXT,
    latitude NUMERIC(10, 8),
    longitude NUMERIC(11, 8),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- INDEXING UNTUK OPTIMASI QUERY LOGISTIK & VERIFIKASI FINANCE
-- =============================================================================
CREATE INDEX idx_purchase_requests_status ON purchasing.purchase_requests(status);
CREATE INDEX idx_purchase_requests_department ON purchasing.purchase_requests(requesting_department_id);
CREATE INDEX idx_pr_items_pr_id ON purchasing.pr_items(pr_id);
CREATE INDEX idx_po_items_po_id ON purchasing.po_items(po_id);
CREATE INDEX idx_goods_receipts_po_id ON purchasing.goods_receipts(po_id);
CREATE INDEX idx_gr_items_gr_id ON purchasing.gr_items(goods_receipt_id);
CREATE INDEX idx_vendor_bills_po_id ON purchasing.vendor_bills(po_id);
CREATE INDEX idx_three_way_matches_status ON purchasing.three_way_matches(match_status);
CREATE INDEX idx_debit_notes_vendor ON purchasing.debit_notes(vendor_id);
CREATE INDEX idx_couriers_active ON delivery.couriers(is_active);
CREATE INDEX idx_shipments_reference ON delivery.shipments(reference_type, reference_id);
CREATE INDEX idx_shipments_company ON delivery.shipments(company_id);
CREATE INDEX idx_shipments_tracking ON delivery.shipments(tracking_number);
CREATE INDEX idx_shipment_items_product ON delivery.shipment_items(product_id);
CREATE INDEX idx_freight_costs_shipment ON delivery.freight_costs(shipment_id);
CREATE INDEX idx_cost_allocations_item ON delivery.cost_allocations(shipment_item_id);
CREATE INDEX idx_cost_allocations_layer ON delivery.cost_allocations(valuation_layer_id);

-- =============================================================================
-- END OF SCRIPT — GLORY PURCHASING & DELIVERY SCHEMAS
-- =============================================================================