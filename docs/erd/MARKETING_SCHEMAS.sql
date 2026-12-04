-- =============================================================================
-- SKEMA MARKETING — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================
-- Campaign & loyalty: segmentasi customer, program loyalty (poin & tier),
-- voucher & kupon, campaign multi-channel, reward redemption, dan atribusi
-- hasil campaign. Terhubung erat dengan customer_accounts, sales, dan
-- analytics (untuk evaluasi campaign).
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS marketing;

-- -----------------------------------------------------------------------------
-- 1. SEGMENTASI & PROGRAM LOYALTY
-- -----------------------------------------------------------------------------

-- 1.1 Segmentasi customer untuk targeting campaign
CREATE TABLE marketing.customer_segments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    criteria JSONB NOT NULL DEFAULT '{}'::jsonb,         -- rule segment (birthday, spend, tier, dll.)
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.2 Program loyalty (poin, tier, cashback) — dasar dari customer_accounts
CREATE TABLE marketing.loyalty_programs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    program_type VARCHAR(20) NOT NULL DEFAULT 'POINTS'
        CHECK (program_type IN ('POINTS','TIER','CASHBACK','MIXED')),
    points_per_currency NUMERIC(12,4) NOT NULL DEFAULT 1 CHECK (points_per_currency > 0),
    expiry_months INT DEFAULT 12 CHECK (expiry_months IS NULL OR expiry_months > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.3 Tier membership (SILVER/GOLD/PLATINUM/DIAMOND) — sinkron dengan customer_accounts
CREATE TABLE marketing.membership_tiers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    loyalty_program_id UUID NOT NULL REFERENCES marketing.loyalty_programs(id),
    tier_code VARCHAR(30) NOT NULL,                     -- SILVER, GOLD, PLATINUM, DIAMOND
    tier_name VARCHAR(100) NOT NULL,
    min_spend NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (min_spend >= 0),
    points_multiplier NUMERIC(6,4) NOT NULL DEFAULT 1 CHECK (points_multiplier > 0),
    benefits JSONB NOT NULL DEFAULT '{}'::jsonb,         -- diskon, free service, priority booking
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_membership_tier UNIQUE (loyalty_program_id, tier_code)
);

-- -----------------------------------------------------------------------------
-- 2. VOUCHER & KUPON
-- -----------------------------------------------------------------------------

-- 2.1 Definisi voucher/kupon (dasar: sales.transaction_promotions)
CREATE TABLE marketing.vouchers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    voucher_type VARCHAR(20) NOT NULL DEFAULT 'DISCOUNT'
        CHECK (voucher_type IN ('DISCOUNT_PERCENT','DISCOUNT_FIXED','CASHBACK','FREE_ITEM','FREE_SERVICE')),
    discount_percent NUMERIC(6,4) CHECK (discount_percent IS NULL OR discount_percent BETWEEN 0 AND 1),
    discount_amount NUMERIC(18,4) CHECK (discount_amount IS NULL OR discount_amount >= 0),
    min_purchase NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (min_purchase >= 0),
    max_discount NUMERIC(18,4) CHECK (max_discount IS NULL OR max_discount >= 0),
    valid_from TIMESTAMPTZ NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    usage_limit INT CHECK (usage_limit IS NULL OR usage_limit > 0),
    per_customer_limit INT DEFAULT 1 CHECK (per_customer_limit > 0),
    applicable_outlet_ids UUID[],                        -- NULL = semua outlet
    applicable_product_ids UUID[],
    applicable_service_ids UUID[],
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_voucher_validity CHECK (valid_until > valid_from),
    CONSTRAINT chk_voucher_discount CHECK (discount_percent IS NOT NULL OR discount_amount IS NOT NULL)
);

-- 2.2 Voucher individual yang di-assign ke customer (perlu redemption tracking)
CREATE TABLE marketing.customer_vouchers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    voucher_id UUID NOT NULL REFERENCES marketing.vouchers(id),
    customer_id UUID NOT NULL REFERENCES master.customers(id),
    voucher_code VARCHAR(50) NOT NULL UNIQUE,            -- kode unik per penerima
    issued_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE','USED','EXPIRED','VOIDED')),
    used_at TIMESTAMPTZ,
    used_transaction_id UUID REFERENCES sales.transactions(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_customer_voucher UNIQUE (voucher_id, customer_id, voucher_code)
);

-- -----------------------------------------------------------------------------
-- 3. CAMPAIGN MULTI-CHANNEL
-- -----------------------------------------------------------------------------

-- 3.1 Header campaign (promo, loyalty push, re-engagement)
CREATE TABLE marketing.campaigns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    campaign_type VARCHAR(30) NOT NULL
        CHECK (campaign_type IN ('PROMO','LOYALTY_PUSH','RE_ENGAGEMENT','NEW_CUSTOMER','EVENT','BIRTHDAY','OTHER')),
    start_date TIMESTAMPTZ NOT NULL,
    end_date TIMESTAMPTZ NOT NULL,
    budget NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (budget >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','SCHEDULED','RUNNING','PAUSED','COMPLETED','CANCELLED')),
    created_by_user_id UUID NOT NULL REFERENCES master.users(id),
    approved_by_user_id UUID REFERENCES master.users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_campaign_period CHECK (end_date > start_date)
);

-- 3.2 Outlet cakupan campaign (bisa sebagian outlet)
CREATE TABLE marketing.campaign_outlets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES marketing.campaigns(id) ON DELETE CASCADE,
    outlet_id UUID NOT NULL REFERENCES master.outlets(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_campaign_outlet UNIQUE (campaign_id, outlet_id)
);

-- 3.3 Channel komunikasi campaign (WhatsApp, Instagram, email, SMS, in-app)
CREATE TABLE marketing.campaign_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES marketing.campaigns(id) ON DELETE CASCADE,
    channel_type VARCHAR(20) NOT NULL
        CHECK (channel_type IN ('WHATSAPP','INSTAGRAM','EMAIL','SMS','IN_APP','WEBSITE','OUTLET')),
    audience_segment_id UUID REFERENCES marketing.customer_segments(id),
    template_text TEXT,
    scheduled_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT','SCHEDULED','SENT','PARTIAL','FAILED','CANCELLED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. REDEMPTION & ATRIBUSI HASIL CAMPAIGN
-- -----------------------------------------------------------------------------

-- 4.1 Redemption reward loyalty (penukaran poin → voucher/barang/diskon)
CREATE TABLE marketing.reward_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL REFERENCES master.customers(id),
    loyalty_program_id UUID REFERENCES marketing.loyalty_programs(id),
    points_spent INT NOT NULL CHECK (points_spent > 0),
    reward_type VARCHAR(20) NOT NULL
        CHECK (reward_type IN ('VOUCHER','PRODUCT','SERVICE','CASHBACK','OTHER')),
    reward_value NUMERIC(18,4) NOT NULL CHECK (reward_value >= 0),
    voucher_id UUID REFERENCES marketing.vouchers(id),
    transaction_id UUID REFERENCES sales.transactions(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING','FULFILLED','CANCELLED','EXPIRED')),
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.3 Atribusi penjualan ke campaign (tracking efektivitas)
CREATE TABLE marketing.campaign_attributions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES marketing.campaigns(id),
    customer_id UUID REFERENCES master.customers(id),
    transaction_id UUID NOT NULL REFERENCES sales.transactions(id),
    attribution_type VARCHAR(20) NOT NULL DEFAULT 'VOUCHER'
        CHECK (attribution_type IN ('VOUCHER','CAMPAIGN_CODE','DIRECT','REFERRAL','BIRTHDAY','OTHER')),
    revenue_attributed NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (revenue_attributed >= 0),
    attributed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_campaign_attribution UNIQUE (transaction_id, campaign_id)
);

-- 4.4 Riwayat aktivitas campaign per customer (event log)
CREATE TABLE marketing.campaign_activity_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES marketing.campaigns(id),
    customer_id UUID NOT NULL REFERENCES master.customers(id),
    activity_type VARCHAR(20) NOT NULL
        CHECK (activity_type IN ('DELIVERED','OPENED','CLICKED','REDEEMED','CONVERTED','UNSUBSCRIBED')),
    channel_type VARCHAR(20),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. LOYALTY LEDGER (PENJUALAN POIN — SINKRON CUSTOMER_ACCOUNTS)
-- -----------------------------------------------------------------------------

-- 5.1 Ledger poin loyalty: transparan, auditable, idempotent
CREATE TABLE marketing.loyalty_point_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL REFERENCES master.customers(id),
    loyalty_program_id UUID NOT NULL REFERENCES marketing.loyalty_programs(id),
    transaction_id UUID REFERENCES sales.transactions(id),
    points_change INT NOT NULL,                          -- +earn / -redeem / -expire
    balance_after INT NOT NULL CHECK (balance_after >= 0),
    reason VARCHAR(30) NOT NULL
        CHECK (reason IN ('EARN','REDEEM','EXPIRE','ADJUSTMENT','REFUND_REVERSAL','BONUS')),
    reference_id UUID,                                   -- reward_redemptions.id / adjustment
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_loyalty_ledger_idempotent UNIQUE (customer_id, transaction_id, reason, points_change)
);

-- -----------------------------------------------------------------------------
-- INDEX
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_loyalty_programs_active ON marketing.loyalty_programs(is_active);
CREATE INDEX IF NOT EXISTS idx_vouchers_validity ON marketing.vouchers(valid_from, valid_until);
CREATE INDEX IF NOT EXISTS idx_customer_vouchers_customer ON marketing.customer_vouchers(customer_id, status);
CREATE INDEX IF NOT EXISTS idx_campaigns_status ON marketing.campaigns(status, start_date);
CREATE INDEX IF NOT EXISTS idx_campaign_outlets_campaign ON marketing.campaign_outlets(campaign_id);
CREATE INDEX IF NOT EXISTS idx_campaign_channels_campaign ON marketing.campaign_channels(campaign_id);
CREATE INDEX IF NOT EXISTS idx_reward_redemptions_customer ON marketing.reward_redemptions(customer_id, status);
CREATE INDEX IF NOT EXISTS idx_campaign_attributions_campaign ON marketing.campaign_attributions(campaign_id);
CREATE INDEX IF NOT EXISTS idx_campaign_activity_logs_campaign ON marketing.campaign_activity_logs(campaign_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_loyalty_ledger_customer ON marketing.loyalty_point_ledger(customer_id, created_at);

-- =============================================================================
-- END OF SKEMA MARKETING — 12 TABEL
-- =============================================================================
