-- =============================================================================
-- SKEMA MASTER — GLORY CLINIC MANAGEMENT SYSTEM
-- PostgreSQL 15+ Enterprise Ready (Hybrid INT / BIGINT & UUID)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS master;

-- -----------------------------------------------------------------------------
-- 1. REFERENSI MATA UANG, WILAYAH & GEOGRAFI
-- (Ditempatkan di awal karena direferensikan oleh master.outlets)
-- -----------------------------------------------------------------------------

-- 1.1 Master standar mata uang global
CREATE TABLE master.currencies (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(3) NOT NULL UNIQUE,                    -- IDR, USD
    name VARCHAR(100) NOT NULL,
    symbol VARCHAR(5),
    decimal_places SMALLINT NOT NULL DEFAULT 2 CHECK (decimal_places BETWEEN 0 AND 6),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.2 Master data negara untuk kepatuhan pajak & kewarganegaraan
CREATE TABLE master.countries (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    iso_code CHAR(2) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    phone_code VARCHAR(10),
    currency_id INT REFERENCES master.currencies(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.3 Master hirarki wilayah administratif (provinsi → kota → kecamatan → kodepos)
CREATE TABLE master.regions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id INT REFERENCES master.regions(id),
    region_type VARCHAR(20) NOT NULL
        CHECK (region_type IN ('PROVINCE','CITY','DISTRICT','SUB_DISTRICT','VILLAGE','POSTAL_CODE')),
    code VARCHAR(20) UNIQUE,
    name VARCHAR(150) NOT NULL,
    postal_code VARCHAR(10),
    country_id INT NOT NULL REFERENCES master.countries(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_region_parent CHECK (parent_id IS NULL OR parent_id <> id)
);

-- -----------------------------------------------------------------------------
-- 2. ENTITAS BISNIS, STRUKTUR ORGANISASI & LOKASI FISIK
-- -----------------------------------------------------------------------------

-- 2.1 Master entitas badan hukum (holding, PT, anak perusahaan)
CREATE TABLE master.companies (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    legal_name VARCHAR(200),
    tax_id_number VARCHAR(30),                          -- NPWP
    company_type VARCHAR(30) NOT NULL DEFAULT 'PT'
        CHECK (company_type IN ('PT','CV','FIRMA','YAYASAN','PERORANGAN','OTHER')),
    parent_company_id INT REFERENCES master.companies(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.2 Master divisi operasional perusahaan
CREATE TABLE master.divisions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id INT NOT NULL REFERENCES master.companies(id),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    head_employee_id INT,                               -- soft link ke hr.employees (INT)
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.3 Master departemen di bawah divisi
CREATE TABLE master.departments (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id INT NOT NULL REFERENCES master.companies(id),
    division_id INT REFERENCES master.divisions(id),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    cost_center_code VARCHAR(20),                       -- kode pusat biaya
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.4 Master cabang fisik & kantor pusat (klinik, toko, gudang, booth, HQ)
CREATE TABLE master.outlets (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id INT NOT NULL REFERENCES master.companies(id),
    code VARCHAR(20) NOT NULL UNIQUE,                   -- e.g., HQ, JKT-SEL, BDG-01
    name VARCHAR(200) NOT NULL,
    outlet_type VARCHAR(30) NOT NULL DEFAULT 'CLINIC'
        CHECK (outlet_type IN ('CLINIC','STORE','WAREHOUSE','BOOTH','OFFICE','OTHER')),
    region_id INT REFERENCES master.regions(id),
    address TEXT,
    phone VARCHAR(30),
    email VARCHAR(150),
    timezone VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    is_headquarters BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.5 Master ruang tindakan/perawatan/konsultasi
CREATE TABLE master.rooms (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    room_type VARCHAR(30) NOT NULL DEFAULT 'TREATMENT'
        CHECK (room_type IN ('TREATMENT','CONSULTATION','STERILIZATION','STORAGE','OTHER')),
    capacity SMALLINT NOT NULL DEFAULT 1 CHECK (capacity > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2.6 Master perangkat hardware (POS, EDC, scanner, RFID)
CREATE TABLE master.devices (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    device_code VARCHAR(50) NOT NULL UNIQUE,
    device_name VARCHAR(150) NOT NULL,
    device_type VARCHAR(30) NOT NULL DEFAULT 'POS'
        CHECK (device_type IN ('POS','EDC','SCANNER','RFID','PRINTER','OTHER')),
    serial_number VARCHAR(100),
    is_active BOOLEAN NOT NULL DEFAULT true,
    last_seen_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 4. STAKEHOLDER INTI (PARTIES)
-- -----------------------------------------------------------------------------

-- 4.1 Master profil pelanggan/pasien (UUID untuk keamanan PII & anti-IDOR)
CREATE TABLE master.customers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_code VARCHAR(30) NOT NULL UNIQUE,
    full_name VARCHAR(200) NOT NULL,
    nickname VARCHAR(100),
    birth_date DATE,
    gender VARCHAR(10) CHECK (gender IN ('MALE','FEMALE','OTHER')),
    phone VARCHAR(30) UNIQUE,
    email VARCHAR(150) UNIQUE,
    nik VARCHAR(20),                                    -- Nomor Induk Kependudukan
    is_verified BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.2 Master klasifikasi kelompok pelanggan
CREATE TABLE master.customer_groups (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.3 Master pemasok/distributor/kontraktor eksternal
CREATE TABLE master.vendors (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    vendor_code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    vendor_type VARCHAR(30) NOT NULL DEFAULT 'SUPPLIER'
        CHECK (vendor_type IN ('SUPPLIER','DISTRIBUTOR','CONTRACTOR','SERVICE','OTHER')),
    tax_id_number VARCHAR(30),                          -- NPWP
    phone VARCHAR(30),
    email VARCHAR(150),
    address TEXT,
    payment_terms_days INT NOT NULL DEFAULT 30 CHECK (payment_terms_days >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4.4 Master kategorisasi jenis vendor
CREATE TABLE master.vendor_categories (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 5. KATALOG PRODUK, TINDAKAN MEDIS & FORMULARIUM
-- -----------------------------------------------------------------------------

-- 5.1 Master hirarki kategori produk/bahan baku
CREATE TABLE master.product_categories (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id INT REFERENCES master.product_categories(id),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.2 Master merek produk
CREATE TABLE master.product_brands (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.3 Master satuan ukur dasar (UOM)
CREATE TABLE master.units (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,                   -- PCS, BOX, ML, GR, JAM
    name VARCHAR(100) NOT NULL,
    symbol VARCHAR(10),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.4 Master aturan konversi antar satuan (UOM)
CREATE TABLE master.unit_conversions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    from_unit_id INT NOT NULL REFERENCES master.units(id),
    to_unit_id INT NOT NULL REFERENCES master.units(id),
    factor NUMERIC(18,4) NOT NULL CHECK (factor > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_unit_conversion UNIQUE (from_unit_id, to_unit_id)
);

-- 5.5 Katalog produk jadi/obat/skincare/bahan baku (SKU)
CREATE TABLE master.products (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku VARCHAR(50) NOT NULL UNIQUE,
    barcode VARCHAR(100) UNIQUE,
    name VARCHAR(200) NOT NULL,
    product_type VARCHAR(30) NOT NULL DEFAULT 'GOODS'
        CHECK (product_type IN ('GOODS','RAW_MATERIAL','SEMI_FINISHED','SERVICE_ITEM','ASSET')),
    category_id INT REFERENCES master.product_categories(id),
    brand_id INT REFERENCES master.product_brands(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    is_tracked_serial BOOLEAN NOT NULL DEFAULT false,
    is_tracked_batch BOOLEAN NOT NULL DEFAULT false,
    is_recipe BOOLEAN NOT NULL DEFAULT false,           -- produk rakitan (BOM)
    requires_prescription BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.6 Master kategorisasi tindakan/layanan medis
CREATE TABLE master.service_categories (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id INT REFERENCES master.service_categories(id),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.7 Katalog tindakan medis, konsultasi & perawatan
CREATE TABLE master.services (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    service_category_id INT REFERENCES master.service_categories(id),
    default_duration_minutes INT NOT NULL DEFAULT 30 CHECK (default_duration_minutes > 0),
    requires_doctor BOOLEAN NOT NULL DEFAULT false,
    requires_consent BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.8 Master paket/racikan gabungan produk & tindakan
CREATE TABLE master.bundles (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    total_sessions INT NOT NULL DEFAULT 1 CHECK (total_sessions > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. TATA KELOLA MEDIS, LEGAL & REGISTRASI SPESIALIS
-- -----------------------------------------------------------------------------

-- 6.1 Master spesialisasi profesi medis & praktisi
CREATE TABLE master.practitioner_specialties (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6.2 Master acuan diagnosis medis internasional (ICD-10)
CREATE TABLE master.medical_icd10 (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    icd_code VARCHAR(10) NOT NULL UNIQUE,
    description VARCHAR(300) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6.3 Master template dokumen persetujuan medis (informed consent)
CREATE TABLE master.consent_templates (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    title VARCHAR(200) NOT NULL,
    body_text TEXT NOT NULL,
    version INT NOT NULL DEFAULT 1,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 7. KONFIGURASI KEUANGAN, AKUNTANSI & PERPAJAKAN
-- -----------------------------------------------------------------------------

-- 7.1 Bagan Akun Standar (COA) untuk otomatisasi jurnal ERP
CREATE TABLE master.chart_of_accounts (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_code VARCHAR(30) NOT NULL UNIQUE,
    account_name VARCHAR(200) NOT NULL,
    account_type VARCHAR(30) NOT NULL
        CHECK (account_type IN ('ASSET','LIABILITY','EQUITY','REVENUE','EXPENSE')),
    is_posting BOOLEAN NOT NULL DEFAULT true,
    parent_id INT REFERENCES master.chart_of_accounts(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7.2 Master metode pembayaran transaksi
CREATE TABLE master.payment_methods (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,                   -- CASH, QRIS, EDC_MANDIRI, ...
    name VARCHAR(100) NOT NULL,
    method_type VARCHAR(30) NOT NULL DEFAULT 'CASH'
        CHECK (method_type IN ('CASH','EDC','QRIS','TRANSFER','EWALLET','VOUCHER','CREDIT','OTHER')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7.3 Master penyedia EDC & gateway pembayaran
CREATE TABLE master.payment_gateways (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    provider_type VARCHAR(30) NOT NULL DEFAULT 'EDC'
        CHECK (provider_type IN ('EDC','QRIS','EWALLET','BANK_TRANSFER','OTHER')),
    config JSONB,                                       -- konfigurasi endpoint/merchant
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7.4 Master daftar bank resmi untuk payroll & rekening
CREATE TABLE master.banks (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bank_code VARCHAR(10) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    swift_code VARCHAR(20),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7.5 Master acuan tarif perpajakan resmi
CREATE TABLE master.tax_rates (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tax_code VARCHAR(20) NOT NULL UNIQUE,               -- PPN, PPH21, PPH23, PPH4(2)
    name VARCHAR(100) NOT NULL,
    rate NUMERIC(6,4) NOT NULL CHECK (rate >= 0),       -- 0.11 = 11%
    effective_from DATE NOT NULL,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_tax_effective CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

-- -----------------------------------------------------------------------------
-- 8. INTEGRASI, SISTEM & DOKUMEN GOVERNANCE
-- -----------------------------------------------------------------------------

-- 8.1 Master lookup jenis & label dokumen sistem
CREATE TABLE master.document_types (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    prefix VARCHAR(10),                                 -- INVC, RCPT, PO, GRN, ...
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8.2 Master generator & pengatur penomoran otomatis dokumen
CREATE TABLE master.sequence_numbers (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_type_id INT NOT NULL REFERENCES master.document_types(id),
    outlet_id INT REFERENCES master.outlets(id),        -- NULL = global
    period CHAR(7) NOT NULL,                            -- 'YYYY-MM'
    last_number BIGINT NOT NULL DEFAULT 0 CHECK (last_number >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_sequence UNIQUE NULLS NOT DISTINCT (document_type_id, outlet_id, period)
);

-- 8.3 Master registrasi URL, kredensial & API endpoint eksternal
CREATE TABLE master.integration_endpoints (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    endpoint_url TEXT NOT NULL,
    auth_type VARCHAR(20) NOT NULL DEFAULT 'NONE'
        CHECK (auth_type IN ('NONE','API_KEY','OAUTH2','BASIC','JWT')),
    credentials JSONB,                                  -- encrypted payload
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8.4 Master konfigurasi global aplikasi (Key-Value Store)
CREATE TABLE master.system_parameters (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    param_key VARCHAR(100) NOT NULL UNIQUE,
    param_value TEXT,
    data_type VARCHAR(20) NOT NULL DEFAULT 'STRING'
        CHECK (data_type IN ('STRING','INTEGER','NUMERIC','BOOLEAN','JSON','DATE')),
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 9. KLASIFIKASI ASET, EKUITAS, LIMBAH & LOGISTIK
-- -----------------------------------------------------------------------------

-- 9.1 Master klasifikasi aset tetap & estimasi masa manfaat
CREATE TABLE master.asset_categories (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    useful_life_months INT CHECK (useful_life_months > 0),
    depreciation_method VARCHAR(20) NOT NULL DEFAULT 'STRAIGHT_LINE'
        CHECK (depreciation_method IN ('STRAIGHT_LINE','DOUBLE_DECLINING','SUM_OF_YEARS')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 9.2 Master jenis instrumen modal/saham untuk Cap Table
CREATE TABLE master.equity_types (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 9.3 Master klasifikasi limbah operasional & medis (B3)
CREATE TABLE master.waste_types (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    waste_class VARCHAR(20) NOT NULL DEFAULT 'NON_B3'
        CHECK (waste_class IN ('NON_B3','B3','MEDICAL','SHARP','LIQUID','OTHER')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 9.4 Master penyedia layanan kurir & ekspedisi pengiriman
CREATE TABLE master.couriers (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    courier_type VARCHAR(20) NOT NULL DEFAULT 'EXPRESS'
        CHECK (courier_type IN ('EXPRESS','REGULER','SAME_DAY','INSTANT','INTERNAL','OTHER')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- INDEX (FK Hot-Path & Active Sessions)
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_regions_parent ON master.regions(parent_id);
CREATE INDEX IF NOT EXISTS idx_regions_country ON master.regions(country_id);
CREATE INDEX IF NOT EXISTS idx_companies_parent ON master.companies(parent_company_id);
CREATE INDEX IF NOT EXISTS idx_divisions_company ON master.divisions(company_id);
CREATE INDEX IF NOT EXISTS idx_departments_company ON master.departments(company_id);
CREATE INDEX IF NOT EXISTS idx_departments_division ON master.departments(division_id);
CREATE INDEX IF NOT EXISTS idx_outlets_company ON master.outlets(company_id);
CREATE INDEX IF NOT EXISTS idx_outlets_region ON master.outlets(region_id);
CREATE INDEX IF NOT EXISTS idx_rooms_outlet ON master.rooms(outlet_id);
CREATE INDEX IF NOT EXISTS idx_devices_outlet ON master.devices(outlet_id);
CREATE INDEX IF NOT EXISTS idx_products_category ON master.products(category_id);
CREATE INDEX IF NOT EXISTS idx_products_brand ON master.products(brand_id);
CREATE INDEX IF NOT EXISTS idx_products_unit ON master.products(unit_id);
CREATE INDEX IF NOT EXISTS idx_services_category ON master.services(service_category_id);
CREATE INDEX IF NOT EXISTS idx_coa_parent ON master.chart_of_accounts(parent_id);
CREATE INDEX IF NOT EXISTS idx_sequence_doc ON master.sequence_numbers(document_type_id);
CREATE INDEX IF NOT EXISTS idx_sequence_outlet ON master.sequence_numbers(outlet_id) WHERE outlet_id IS NOT NULL;

-- =============================================================================
-- END OF SKEMA MASTER — 43 TABEL
-- =============================================================================