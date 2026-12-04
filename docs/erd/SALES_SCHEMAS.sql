-- =============================================================================
-- SKEMA SALES — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Transaksi POS offline-first, payment & split payment, shift kasir, retur,
-- refund, promo & point redemption, hold order, fulfillment.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS sales;

-- -----------------------------------------------------------------------------
-- 1. TRANSAKSI PENJUALAN (HEADER & DETAIL)
-- -----------------------------------------------------------------------------

-- 1.1 Header utama transaksi penjualan (UUID client-generated utk offline-first)
CREATE TABLE sales.transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),      -- client-generated UUID v4
    transaction_number VARCHAR(50) NOT NULL UNIQUE,
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    cashier_user_id UUID NOT NULL REFERENCES master.users(id),
    customer_id UUID REFERENCES master.customers(id),
    shift_id UUID REFERENCES sales.shifts(id),
    transaction_type VARCHAR(20) NOT NULL DEFAULT 'SALE'
        CHECK (transaction_type IN ('SALE','RETURN','PRE_ORDER','SERVICE','COMPLEMENTARY','VOID')),
    subtotal NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (subtotal >= 0),
    discount_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    tax_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    surcharge_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (surcharge_amount >= 0),
    grand_total NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (grand_total >= 0),
    paid_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    change_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (change_amount >= 0),
    payment_status VARCHAR(20) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID','PARTIALLY_PAID','PAID','REFUNDED','VOID')),
    status VARCHAR(20) NOT NULL DEFAULT 'COMPLETED'
        CHECK (status IN ('DRAFT','PENDING','COMPLETED','CANCELLED','VOID')),
    notes TEXT,
    -- Metadata sinkronisasi offline-first
    device_id UUID REFERENCES master.devices(id),
    sync_status VARCHAR(20) NOT NULL DEFAULT 'SYNCED'
        CHECK (sync_status IN ('PENDING','SYNCED','CONFLICT','FAILED')),
    created_at_local TIMESTAMPTZ,                       -- timestamp asal perangkat
    synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.2 Detail baris/item produk yang dibeli per transaksi
CREATE TABLE sales.transaction_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    line_number SMALLINT NOT NULL CHECK (line_number > 0),
    product_id UUID REFERENCES master.products(id),
    service_id UUID REFERENCES master.services(id),
    unit_id UUID REFERENCES master.units(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(18,4) NOT NULL CHECK (unit_price >= 0),
    cost_price NUMERIC(18,4),                           -- HPP saat itu
    discount_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    subtotal NUMERIC(18,4) NOT NULL CHECK (subtotal >= 0),
    is_recipe_deducted BOOLEAN NOT NULL DEFAULT false,   -- sudah potong bahan BOM
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_tx_item_line UNIQUE (transaction_id, line_number),
    CONSTRAINT chk_tx_item_source CHECK (product_id IS NOT NULL OR service_id IS NOT NULL)
);

-- 1.3 Varian/topping/kustomisasi spesifik per item (gula/es, ukuran, layanan tambahan)
CREATE TABLE sales.transaction_item_modifiers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_item_id UUID NOT NULL REFERENCES sales.transaction_items(id) ON DELETE CASCADE,
    modifier_name VARCHAR(150) NOT NULL,
    modifier_value VARCHAR(150),
    additional_price NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (additional_price >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 2. PEMBAYARAN, PAJAK & BIAYA TAMBAHAN
-- -----------------------------------------------------------------------------

-- 2.1 Metode pembayaran per transaksi (mendukung split payment)
CREATE TABLE sales.payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),      -- client-generated UUID
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    payment_method_id UUID NOT NULL REFERENCES master.payment_methods(id),
    payment_type VARCHAR(20) NOT NULL DEFAULT 'FULL'
        CHECK (payment_type IN ('FULL','DOWN_PAYMENT','SETTLEMENT','REFUND','STORE_CREDIT')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    payment_gateway_id UUID REFERENCES master.payment_gateways(id),
    gateway_reference VARCHAR(100),
    payment_data JSONB,                                 -- payload respons gateway
    paid_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_payment_tx_method UNIQUE (transaction_id, payment_method_id, payment_type, amount)
);

-- 2.2 Breakdown pajak yang dikenakan pada transaksi
CREATE TABLE sales.transaction_taxes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    tax_rate_id UUID NOT NULL REFERENCES master.tax_rates(id),
    tax_base_amount NUMERIC(18,4) NOT NULL CHECK (tax_base_amount >= 0),
    tax_amount NUMERIC(18,4) NOT NULL CHECK (tax_amount >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.3 Biaya tambahan di luar produk (service charge, ongkir, MDR, admin)
CREATE TABLE sales.transaction_surcharges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    surcharge_type VARCHAR(30) NOT NULL
        CHECK (surcharge_type IN ('SERVICE_CHARGE','DELIVERY_FEE','MDR_FEE','ADMIN_FEE','OTHER')),
    name VARCHAR(150) NOT NULL,
    amount NUMERIC(18,4) NOT NULL CHECK (amount >= 0),
    is_taxable BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. SHIFT KASIR, DENOMINASI & CASH DROP
-- -----------------------------------------------------------------------------

-- 3.1 Sesi kasir/register dari buka hingga tutup kasir
CREATE TABLE sales.shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    cashier_user_id UUID NOT NULL REFERENCES master.users(id),
    device_id UUID REFERENCES master.devices(id),
    opened_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    closed_at TIMESTAMPTZ,
    opening_balance NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (opening_balance >= 0),
    expected_balance NUMERIC(18,4),
    closing_balance NUMERIC(18,4),
    variance NUMERIC(18,4),
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN'
        CHECK (status IN ('OPEN','CLOSED','RECONCILED','DISPUTED')),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3.2 Rincian lembaran/koin pecahan uang tunai saat cash count akhir shift
CREATE TABLE sales.shift_denominations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shift_id UUID NOT NULL REFERENCES sales.shifts(id) ON DELETE CASCADE,
    denomination_value NUMERIC(18,4) NOT NULL CHECK (denomination_value > 0),
    quantity INT NOT NULL CHECK (quantity >= 0),
    subtotal NUMERIC(18,4) GENERATED ALWAYS AS (denomination_value * quantity) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3.3 Arus kas manual di luar transaksi reguler (petty cash, setoran tengah shift)
CREATE TABLE sales.cash_drops (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shift_id UUID NOT NULL REFERENCES sales.shifts(id) ON DELETE CASCADE,
    cashier_user_id UUID NOT NULL REFERENCES master.users(id),
    drop_type VARCHAR(20) NOT NULL DEFAULT 'PICKUP'
        CHECK (drop_type IN ('PICKUP','PETTY_CASH_OUT','LOAN_IN','OTHER')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. PROMOSI, POIN & LOYALTY
-- -----------------------------------------------------------------------------

-- 4.1 Voucher/kupon/promo sistem yang diterapkan pada transaksi
CREATE TABLE sales.transaction_promotions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    promotion_code VARCHAR(50) NOT NULL,
    promotion_name VARCHAR(150),
    discount_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.2 Penukaran poin loyalty member sebagai potongan harga transaksi
CREATE TABLE sales.point_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES master.customers(id),
    points_used INT NOT NULL CHECK (points_used > 0),
    value_amount NUMERIC(18,4) NOT NULL CHECK (value_amount >= 0),
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. RETUR, REFUND & TRANSAKSI TERTUNDA
-- -----------------------------------------------------------------------------

-- 5.1 Header retur/pengembalian barang oleh pelanggan
CREATE TABLE sales.returns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    return_number VARCHAR(50) NOT NULL UNIQUE,
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id),
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    returned_by_user_id UUID NOT NULL REFERENCES master.users(id),
    return_date TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reason VARCHAR(30) NOT NULL
        CHECK (reason IN ('DAMAGED','WRONG_ITEM','EXPIRED','CUSTOMER_CHANGE','OTHER')),
    total_refund_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_refund_amount >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSED'
        CHECK (status IN ('DRAFT','PROCESSED','REFUNDED','REJECTED','CANCELLED')),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.2 Rincian barang yang dikembalikan beserta kondisi stok masuk kembali
CREATE TABLE sales.return_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    return_id UUID NOT NULL REFERENCES sales.returns(id) ON DELETE CASCADE,
    transaction_item_id UUID NOT NULL REFERENCES sales.transaction_items(id),
    product_id UUID REFERENCES master.products(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(18,4) NOT NULL CHECK (unit_price >= 0),
    refund_amount NUMERIC(18,4) NOT NULL CHECK (refund_amount >= 0),
    restock_quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (restock_quantity >= 0),
    condition VARCHAR(20) NOT NULL DEFAULT 'SELLABLE'
        CHECK (condition IN ('SELLABLE','DAMAGED','EXPIRED','QUARANTINE')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.3 Pengeluaran dana refund (tunai, batas kartu, store credit/voucher)
CREATE TABLE sales.refunds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    return_id UUID NOT NULL REFERENCES sales.returns(id) ON DELETE CASCADE,
    refund_method VARCHAR(20) NOT NULL DEFAULT 'CASH'
        CHECK (refund_method IN ('CASH','CARD_REVERSAL','STORE_CREDIT','TRANSFER','EWALLET')),
    amount NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    reference_number VARCHAR(100),
    refunded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    refunded_by_user_id UUID NOT NULL REFERENCES master.users(id)
);

-- 5.4 Penampung transaksi ditahan / keranjang sementara (Hold Order / Open Tab)
CREATE TABLE sales.pending_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    cashier_user_id UUID NOT NULL REFERENCES master.users(id),
    customer_id UUID REFERENCES master.customers(id),
    hold_type VARCHAR(20) NOT NULL DEFAULT 'HOLD_ORDER'
        CHECK (hold_type IN ('HOLD_ORDER','OPEN_TAB','TABLE_ORDER')),
    items_snapshot JSONB NOT NULL,                      -- keranjang tersimpan
    total_amount NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    hold_until TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'ON_HOLD'
        CHECK (status IN ('ON_HOLD','RESUMED','EXPIRED','CANCELLED','CONVERTED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. FULFILLMENT (PRE-ORDER, DELIVERY, CLICK & COLLECT)
-- -----------------------------------------------------------------------------

-- 6.1 Status pengiriman/pengambilan untuk Pre-Order, Delivery, Click & Collect
CREATE TABLE sales.fulfillment_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fulfillment_number VARCHAR(50) NOT NULL UNIQUE,
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id),
    fulfillment_type VARCHAR(20) NOT NULL DEFAULT 'PICKUP'
        CHECK (fulfillment_type IN ('PICKUP','DELIVERY','PRE_ORDER','CLICK_COLLECT')),
    courier_id UUID REFERENCES master.couriers(id),
    tracking_number VARCHAR(100),
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','PROCESSING','READY','OUT_FOR_DELIVERY','DELIVERED',
                          'PICKED_UP','COMPLETED','CANCELLED','RETURNED')),
    estimated_date DATE,
    delivered_at TIMESTAMPTZ,
    recipient_name VARCHAR(200),
    recipient_phone VARCHAR(30),
    shipping_address TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- INDEX
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_tx_outlet ON sales.transactions(outlet_id, created_at);
CREATE INDEX IF NOT EXISTS idx_tx_cashier ON sales.transactions(cashier_user_id);
CREATE INDEX IF NOT EXISTS idx_tx_customer ON sales.transactions(customer_id);
CREATE INDEX IF NOT EXISTS idx_tx_status ON sales.transactions(status);
CREATE INDEX IF NOT EXISTS idx_tx_sync ON sales.transactions(sync_status);
CREATE INDEX IF NOT EXISTS idx_tx_items_tx ON sales.transaction_items(transaction_id);
CREATE INDEX IF NOT EXISTS idx_tx_items_product ON sales.transaction_items(product_id);
CREATE INDEX IF NOT EXISTS idx_payments_tx ON sales.payments(transaction_id);
CREATE INDEX IF NOT EXISTS idx_shifts_outlet ON sales.shifts(outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_returns_tx ON sales.returns(transaction_id);
CREATE INDEX IF NOT EXISTS idx_fulfillment_tx ON sales.fulfillment_orders(transaction_id);
CREATE INDEX IF NOT EXISTS idx_fulfillment_status ON sales.fulfillment_orders(status);

-- =============================================================================
-- END OF SKEMA SALES — 16 TABEL
-- =============================================================================
