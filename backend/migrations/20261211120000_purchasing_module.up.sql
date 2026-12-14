-- =============================================================================
-- MODUL PENGADAAN & PENERIMAAN BARANG (`purchasing`) — MVP-1
-- PostgreSQL 15+ | Hybrid ID:
--   master.*          -> INT GENERATED ALWAYS AS IDENTITY
--   iam.users(id)     -> UUID (skema aktual proyek)
--   purchasing.*      -> UUID DEFAULT gen_random_uuid()
--   purchasing.purchasing_audit_logs -> BIGINT GENERATED ALWAYS AS IDENTITY
--
-- Idempoten: aman dijalankan ulang (IF NOT EXISTS / DO blocks / ON CONFLICT).
-- =============================================================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS purchasing;

-- -----------------------------------------------------------------------------
-- 0. PENYELARASAN MASTER DATA (DIMENSI FISIK ITEM & DETAIL KURIR)
-- -----------------------------------------------------------------------------
ALTER TABLE master.couriers
    ADD COLUMN IF NOT EXISTS contact_person_name VARCHAR(100),
    ADD COLUMN IF NOT EXISTS phone_number VARCHAR(30),
    ADD COLUMN IF NOT EXISTS email_address VARCHAR(100);

-- Lepaskan constraint lama, selaraskan nilai, lalu pasang kamus tipe kurir baru.
ALTER TABLE master.couriers DROP CONSTRAINT IF EXISTS couriers_courier_type_check;

UPDATE master.couriers
   SET courier_type = CASE
        WHEN courier_type IN ('EXPRESS', 'REGULER', 'SAME_DAY', 'INSTANT') THEN '3PL_EXPRESS'
        WHEN courier_type = 'INTERNAL' THEN 'INTERNAL_DRIVER'
        WHEN courier_type NOT IN ('3PL_EXPRESS', 'FREIGHT_FORWARDER', 'INTERNAL_DRIVER', 'VENDOR_SELF_DELIVERY') THEN '3PL_EXPRESS'
        ELSE courier_type
       END
 WHERE courier_type IS NULL
    OR courier_type NOT IN ('3PL_EXPRESS', 'FREIGHT_FORWARDER', 'INTERNAL_DRIVER', 'VENDOR_SELF_DELIVERY');

ALTER TABLE master.couriers ALTER COLUMN courier_type SET DEFAULT '3PL_EXPRESS';
ALTER TABLE master.couriers
    ADD CONSTRAINT couriers_courier_type_check
    CHECK (courier_type IN ('3PL_EXPRESS', 'FREIGHT_FORWARDER', 'INTERNAL_DRIVER', 'VENDOR_SELF_DELIVERY'));

ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    ADD COLUMN IF NOT EXISTS volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0);

ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    ADD COLUMN IF NOT EXISTS volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0);

-- -----------------------------------------------------------------------------
-- 1. PURCHASE REQUESTS (Header Permintaan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.purchase_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_request_number VARCHAR(50) NOT NULL UNIQUE,

    requested_by_user_id UUID NOT NULL REFERENCES iam.users(id),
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

    approval_level_1_by_user_id UUID REFERENCES iam.users(id),
    approval_level_1_at TIMESTAMPTZ,
    approval_level_2_by_user_id UUID REFERENCES iam.users(id),
    approval_level_2_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. PURCHASE REQUEST ITEMS (Detail Item Permintaan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.purchase_request_items (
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
-- 3. PURCHASE ORDERS (Header Pesanan Pembelian ke Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.purchase_orders (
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
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    approved_by_user_id UUID REFERENCES iam.users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. PURCHASE ORDER ITEMS (Detail Item Pesanan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.purchase_order_items (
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
-- 5. GOODS RECEIPTS (Header Penerimaan Barang di Gudang)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.goods_receipts (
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

    received_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL', 'CANCELLED')),

    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. GOODS RECEIPT ITEMS (Detail Penerimaan Fisik, Kontrol Kualitas & Batch)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.goods_receipt_items (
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
    serial_numbers JSONB NOT NULL DEFAULT '[]'::jsonb,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_goods_receipt_items_quantity_balance CHECK (quantity_accepted + quantity_rejected = quantity_received),
    CONSTRAINT chk_goods_receipt_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 7. VENDOR BILLS (Faktur Tagihan dari Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.vendor_bills (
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
    credited_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (credited_amount >= 0),

    payment_status VARCHAR(30) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'CANCELLED')),

    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 8. THREE-WAY MATCHES (Pencocokan Pesanan, Penerimaan & Faktur Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.three_way_matches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_bill_id UUID NOT NULL UNIQUE REFERENCES purchasing.vendor_bills(id) ON DELETE CASCADE,
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id),
    goods_receipt_id UUID REFERENCES purchasing.goods_receipts(id),

    is_quantity_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_price_matched BOOLEAN NOT NULL DEFAULT FALSE,
    is_tax_matched BOOLEAN NOT NULL DEFAULT FALSE,

    match_status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (match_status IN ('PENDING', 'MATCHED', 'DISCREPANCY', 'FORCE_APPROVED', 'REJECTED')),

    price_variance_amount NUMERIC(18, 4) NOT NULL DEFAULT 0,
    quantity_variance NUMERIC(18, 4) NOT NULL DEFAULT 0,
    discrepancy_notes TEXT,
    verified_by_user_id UUID REFERENCES iam.users(id),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 9. DEBIT NOTES (Nota Debit / Retur Pembelian ke Pemasok)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.debit_notes (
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
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 10. DEBIT NOTE ITEMS (Detail Item Retur Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.debit_note_items (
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
CREATE TABLE IF NOT EXISTS purchasing.purchasing_audit_logs (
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
-- INDEKS QUERY, FILTER & SORTING SERVER-SIDE
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_purchase_requests_status_created ON purchasing.purchase_requests(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_purchase_requests_outlet ON purchasing.purchase_requests(destination_outlet_id);
CREATE INDEX IF NOT EXISTS idx_purchase_requests_department ON purchasing.purchase_requests(requesting_department_id);
CREATE INDEX IF NOT EXISTS idx_purchase_request_items_request_id ON purchasing.purchase_request_items(purchase_request_id);

CREATE INDEX IF NOT EXISTS idx_purchase_orders_status_created ON purchasing.purchase_orders(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_vendor ON purchasing.purchase_orders(vendor_id);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_outlet ON purchasing.purchase_orders(destination_outlet_id);
CREATE INDEX IF NOT EXISTS idx_purchase_order_items_order_id ON purchasing.purchase_order_items(purchase_order_id);

CREATE INDEX IF NOT EXISTS idx_goods_receipts_order_id ON purchasing.goods_receipts(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_goods_receipts_outlet_received ON purchasing.goods_receipts(destination_outlet_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_goods_receipt_items_receipt_id ON purchasing.goods_receipt_items(goods_receipt_id);

CREATE INDEX IF NOT EXISTS idx_vendor_bills_order_id ON purchasing.vendor_bills(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_vendor_bills_vendor_status ON purchasing.vendor_bills(vendor_id, payment_status);
CREATE INDEX IF NOT EXISTS idx_three_way_matches_status ON purchasing.three_way_matches(match_status);
CREATE INDEX IF NOT EXISTS idx_debit_notes_vendor_status ON purchasing.debit_notes(vendor_id, status);
CREATE INDEX IF NOT EXISTS idx_purchasing_audit_logs_entity ON purchasing.purchasing_audit_logs(entity_type, entity_id, created_at DESC);

-- -----------------------------------------------------------------------------
-- RBAC: IZIN MODUL PENGADAAN
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('purchasing:request:read',        'purchasing', 'request', 'read',           'Lihat Permintaan Pembelian',        'Melihat daftar dan detail permintaan pembelian (PR)'),
    ('purchasing:request:create',      'purchasing', 'request', 'create',         'Buat Permintaan Pembelian',         'Membuat, mengubah, dan mengajukan permintaan pembelian'),
    ('purchasing:request:approve_l1',  'purchasing', 'request', 'approve_l1',     'Setujui PR Level 1',                'Menyetujui atau menolak PR pada tingkat persetujuan pertama'),
    ('purchasing:request:approve_l2',  'purchasing', 'request', 'approve_l2',     'Setujui PR Level 2',                'Menyetujui PR pada tingkat persetujuan kedua (final)'),
    ('purchasing:order:read',          'purchasing', 'order',   'read',           'Lihat Pesanan Pembelian',           'Melihat daftar dan detail pesanan pembelian (PO)'),
    ('purchasing:order:create',        'purchasing', 'order',   'create',         'Buat Pesanan Pembelian',            'Membuat PO langsung atau konversi dari PR yang disetujui'),
    ('purchasing:order:approve',       'purchasing', 'order',   'approve',        'Setujui Pesanan Pembelian',         'Menyetujui, membatalkan, dan menutup pesanan pembelian'),
    ('purchasing:receipt:read',        'purchasing', 'receipt', 'read',           'Lihat Penerimaan Barang',           'Melihat daftar dan detail penerimaan barang (GRN)'),
    ('purchasing:receipt:create',      'purchasing', 'receipt', 'create',         'Buat Penerimaan Barang',            'Membuat draf penerimaan fisik dan kontrol kualitas'),
    ('purchasing:receipt:post',        'purchasing', 'receipt', 'post',           'Posting Penerimaan Barang',         'Memposting GRN secara atomik ke batch, saldo, valuasi, dan serial'),
    ('purchasing:bill:read',           'purchasing', 'bill',    'read',           'Lihat Faktur Pemasok',              'Melihat daftar dan detail faktur pemasok'),
    ('purchasing:bill:create',         'purchasing', 'bill',    'create',         'Catat Faktur Pemasok',              'Mencatat faktur pemasok dan menjalankan three-way matching'),
    ('purchasing:bill:force_approve',  'purchasing', 'bill',    'force_approve',  'Setujui Paksa Faktur Selisih',      'Menyetujui paksa faktur dengan selisih disertai catatan'),
    ('purchasing:return:read',         'purchasing', 'return',  'read',           'Lihat Nota Debit',                  'Melihat daftar dan detail retur pembelian'),
    ('purchasing:return:create',       'purchasing', 'return',  'create',         'Buat Nota Debit',                   'Membuat draf nota debit retur pembelian'),
    ('purchasing:return:approve',      'purchasing', 'return',  'approve',        'Terbitkan Nota Debit',              'Menerbitkan nota debit dan memotong stok/tagihan secara atomik'),
    ('purchasing:audit:read',          'purchasing', 'audit',   'read',           'Lihat Audit Pengadaan',             'Melihat jejak audit pengadaan dalam Bahasa Indonesia')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Peran tambahan yang dirujuk matriks RBAC PRD-015.
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description) VALUES
    ('PROCUREMENT_MGR', 'Manajer Pengadaan', 'GLOBAL', NULL, false,
     'Mengelola permintaan, pesanan pembelian, dan penerimaan barang lintas cabang'),
    ('FINANCE_MGR', 'Manajer Keuangan', 'GLOBAL', NULL, false,
     'Menyetujui pesanan pembelian, faktur pemasok, dan nota debit'),
    ('APOTEKER', 'Apoteker Penanggung Jawab', 'OUTLET', NULL, false,
     'Mengelola kebutuhan bahan baku klinis dan penerimaan barang cabang')
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    data_scope = EXCLUDED.data_scope,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- SUPER_ADMIN & HO_MANAGER: seluruh izin purchasing.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'HO_MANAGER')
  AND p.module = 'purchasing'
ON CONFLICT DO NOTHING;

-- PROCUREMENT_MGR: baca PR + setujui L2, seluruh PO, baca GRN/bill, seluruh retur.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'PROCUREMENT_MGR'
  AND p.code IN (
    'purchasing:request:read', 'purchasing:request:approve_l2',
    'purchasing:order:read', 'purchasing:order:create', 'purchasing:order:approve',
    'purchasing:receipt:read',
    'purchasing:bill:read',
    'purchasing:return:read', 'purchasing:return:create', 'purchasing:return:approve',
    'purchasing:audit:read',
    'inventory:stock:read'
  )
ON CONFLICT DO NOTHING;

-- FINANCE_MGR: baca PR/GRN, setujui PO, seluruh bill & force approve, retur baca+accept.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'FINANCE_MGR'
  AND p.code IN (
    'purchasing:request:read',
    'purchasing:order:read', 'purchasing:order:approve',
    'purchasing:receipt:read',
    'purchasing:bill:read', 'purchasing:bill:create', 'purchasing:bill:force_approve',
    'purchasing:return:read', 'purchasing:return:approve',
    'purchasing:audit:read',
    'inventory:stock:read'
  )
ON CONFLICT DO NOTHING;

-- INVENTORY_MGR & APOTEKER: buat PR + setujui L1, baca PO, buat & posting GRN, buat/terbitkan retur.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('INVENTORY_MGR', 'APOTEKER')
  AND p.code IN (
    'purchasing:request:read', 'purchasing:request:create', 'purchasing:request:approve_l1',
    'purchasing:order:read',
    'purchasing:receipt:read', 'purchasing:receipt:create', 'purchasing:receipt:post',
    'purchasing:bill:read',
    'purchasing:return:read', 'purchasing:return:create', 'purchasing:return:approve',
    'purchasing:audit:read',
    'inventory:stock:read'
  )
ON CONFLICT DO NOTHING;

-- BRANCH_MGR: buat PR + setujui L1, baca PO, buat & posting GRN, baca bill, buat retur.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
    'purchasing:request:read', 'purchasing:request:create', 'purchasing:request:approve_l1',
    'purchasing:order:read',
    'purchasing:receipt:read', 'purchasing:receipt:create', 'purchasing:receipt:post',
    'purchasing:bill:read',
    'purchasing:return:read', 'purchasing:return:create',
    'purchasing:audit:read',
    'inventory:stock:read'
  )
ON CONFLICT DO NOTHING;

COMMIT;
