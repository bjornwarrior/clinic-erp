# Product Requirements Document (PRD) & Final Database Design: Master Catalog

**Versi Dokumen:** 2.1 (Locked Final Baseline)
**Status Dokumen:** **LOCKED / FINAL BASELINE**
**Tema Modul:** Master Data — **Catalog**
**Skema Database:** PostgreSQL 15+ (`schema: master` untuk SSOT Katalog & Harga, `schema: logs` untuk Audit Trail Append-Only)

---

## 1. Latar Belakang & Tujuan Bisnis

Sistem klinik estetika dan medis membutuhkan arsitektur katalog yang memisahkan dengan tegas antara **item yang dijual langsung ke pasien** dan **bahan baku operasional internal**, sekaligus menyatukan seluruh kebijakan harga, batas diskon (*bottom price*), masa berlaku, fitur *pre-order*, durasi tindakan, serta paket berjenjang (*choice-based benefit*) ke dalam satu tema besar **Master Catalog**.

### Pilar Utama Desain (Locked Architecture)

1. **Pemisahan Entitas Produk Jual vs Bahan Baku (`Products` vs `Ingredients`):**
   * **Products (`master.products`):** Barang jadi/retail yang memiliki harga jual dan ditransaksikan di kasir (skincare, obat resep, homecare, alat kesehatan retail), lengkap dengan konfigurasi **Pre-Order** (`is_preorder` dan estimasi durasi tunggu `preorder_lead_time_days`).
   * **Ingredients (`master.ingredients`):** Bahan baku habis pakai/farmasi yang **tidak dijual langsung** di POS (botox vial, serum injeksi, spuit, kasa, alkohol, bahan racikan), namun digunakan untuk takaran resep tindakan (*Service BOM*) dan racikan obat.
2. **Treatments dengan Durasi Tindakan (`master.treatments`):**
   * Setiap jasa tindakan medis/estetika memiliki atribut **durasi standar pengerjaan** (`duration_minutes`, default 30 menit) sebagai acuan penjadwalan slot ruangan/dokter (*Appointment Scheduling*), masa berlaku paket/voucher tindakan (`validity_months`, default 12 bulan), serta resep bahan baku (`treatment_ingredients`).
3. **Dukungan Biaya Administrasi & Non-Fisik (`master.administration_fees`):**
   * Menangani pos tagihan non-tindakan dan non-barang fisik seperti **Biaya Konsultasi Dokter**, **Booking Fee / DP Reservasi**, **Biaya Registrasi Pasien Baru**, maupun **Voucher Berbayar / Gift Card**.
4. **Choice-Based Benefit Pool (`OR` Logic) pada Package & Membership:**
   * Satu **Package (Bundle)** maupun **Membership** dapat memiliki banyak **Benefit (Wadah Kuota)**, dan setiap Benefit dapat berisi beberapa pilihan Treatment/Produk (`OR` logic). Pemakaian salah satu pilihan akan memotong saldo kuota Benefit induknya.
5. **Membership Berbasis Siklus (`Chained Cycles`):**
   * Mendukung jatah rutin setiap bulan (`cycle_number IS NULL`) maupun jatah khusus bulan tertentu (`cycle_number = 1..N`), serta mekanisme perpanjangan tengah bulan melalui **Nota Baru** tanpa mengubah nota lama demi menjaga validitas tutup kasir (*cashier reconciliation*).
6. **Satu Mesin Harga & Proteksi Diskon (`master.catalog_prices`):**
   * Mengatur `regular_price` dan `bottom_price` (harga nett minimum) secara nasional maupun *override* per cabang untuk seluruh item yang dapat dijual (`PRODUCT`, `TREATMENT`, `PACKAGE`, `MEMBERSHIP`, `ADMIN_FEE`), **tanpa kolom HPP statis** (HPP dihitung dinamis dari modal batch persediaan + jasa medis).
7. **Audit Trail Lintas Skema (`schema: logs`):**
   * Setiap perubahan harga dan perubahan komposisi bahan tindakan tercatat otomatis ke `schema: logs` melalui PostgreSQL Trigger.

---

## 2. Daftar Entitas dalam Tema `Master Catalog`

| Sub-Kelompok | Nama Entitas | Tabel PostgreSQL | Dapat Dijual di POS? | Keterangan |
| :--- | :--- | :--- | :---: | :--- |
| **Klasifikasi & Satuan** | Kategori Katalog | `master.catalog_categories` | Tidak | Hierarki kategori bersama untuk Product, Ingredient, Treatment, Package, Membership, & Admin Fee. |
| | Merek / Prinsipal | `master.brands` | Tidak | Merek produk retail maupun bahan medis/farmasi. |
| | Satuan Ukur (UOM) | `master.units` | Tidak | Satuan dasar (`PCS`, `VIAL`, `ML`, `CC`, `GRAM`, `SESI`, `VOUCHER`). |
| | Konversi Satuan | `master.unit_conversions` | Tidak | Aturan konversi antar satuan (misal `1 BOX = 10 VIAL`, `1 VIAL = 2 ML`). |
| **Item Operasional** | **Products** (Barang Jual) | `master.products` | **Ya** | SKU retail/obat yang dijual ke pasien (`is_preorder`, `preorder_lead_time_days`, `is_recipe`). |
| | **Ingredients** (Bahan Baku) | `master.ingredients` | **Tidak** | Bahan habis pakai medis & bahan racikan (kontrol batch, expired, & cold-chain). |
| | **Treatments** (Tindakan) | `master.treatments` | **Ya** | Jasa tindakan medis/estetika (`duration_minutes`, `validity_months` default 12 bulan, `bom_version`). |
| | Formularium Bahan Tindakan | `master.treatment_ingredients` | Tidak | Resep standar (*Service BOM*) yang menghubungkan `treatments` $\leftrightarrow$ `ingredients`. |
| | **Administration Fees** | `master.administration_fees` | **Ya** | Biaya konsultasi, booking fee, registrasi pasien, & voucher berbayar. |
| **Paket & Langganan** | **Packages** (Bundles) | `master.packages` | **Ya** | Paket treatment/produk (`validity_months` default 12 bulan). |
| | Package Benefits | `master.package_benefits` | Tidak | Wadah kuota gabungan (*Shared Quota Pool*) di dalam sebuah paket. |
| | Package Benefit Options | `master.package_benefit_items` | Tidak | Pilihan Treatment atau Product (`OR` logic) dalam satu wadah benefit. |
| | **Memberships** (Langganan) | `master.memberships` | **Ya** | Program langganan berkala (`duration_months`, `cycle_length_months`, `is_quota_rollover`). |
| | Membership Benefits | `master.membership_benefits` | Tidak | Wadah kuota per siklus (`cycle_number = NULL` untuk rutin bulanan, atau `1..N`). |
| | Membership Benefit Options | `master.membership_benefit_items` | Tidak | Pilihan Treatment atau Product (`OR` logic) dalam satu benefit membership. |
| **Harga & Audit** | **Catalog Prices** | `master.catalog_prices` | Konfigurasi | Harga aktif (`regular_price`, `bottom_price`) global maupun *override* per cabang. |
| | Log Perubahan Harga | `logs.catalog_price_histories` | Audit Log | Rekaman *append-only* setiap pembuatan, perubahan, dan penonaktifan harga. |
| | Log Perubahan Bahan | `logs.treatment_ingredient_histories` | Audit Log | Rekaman *append-only* setiap perubahan takaran/bahan tindakan & kenaikan `bom_version`. |

---

## 3. Diagram Hubungan Entitas (ERD)

```mermaid
erDiagram
    %% Klasifikasi & Satuan
    catalog_categories ||--o{ catalog_categories : "parent_id"
    units ||--o{ unit_conversions : "from/to"

    %% Item Inti
    catalog_categories ||--o{ products : "kategori"
    brands ||--o{ products : "merek"
    units ||--o{ products : "satuan jual"

    catalog_categories ||--o{ ingredients : "kategori"
    brands ||--o{ ingredients : "merek"
    units ||--o{ ingredients : "satuan pakai"

    catalog_categories ||--o{ treatments : "kategori"
    treatments ||--o{ treatment_ingredients : "BOM standar"
    ingredients ||--o{ treatment_ingredients : "bahan terpakai"
    units ||--o{ treatment_ingredients : "satuan dosis"

    catalog_categories ||--o{ administration_fees : "kategori"

    %% Package & Membership (3-Level Choice Pool)
    packages ||--o{ package_benefits : "wadah kuota"
    package_benefits ||--o{ package_benefit_items : "opsi OR"
    treatments ||--o{ package_benefit_items : "opsi tindakan"
    products ||--o{ package_benefit_items : "opsi produk"

    memberships ||--o{ membership_benefits : "wadah kuota siklus"
    membership_benefits ||--o{ membership_benefit_items : "opsi OR"
    treatments ||--o{ membership_benefit_items : "opsi tindakan"
    products ||--o{ membership_benefit_items : "opsi produk"

    %% Harga & Audit Trail
    products ||--o{ catalog_prices : "harga product"
    treatments ||--o{ catalog_prices : "harga treatment"
    administration_fees ||--o{ catalog_prices : "harga admin fee"
    packages ||--o{ catalog_prices : "harga package"
    memberships ||--o{ catalog_prices : "harga membership"
    catalog_prices ||--o{ logs_catalog_price_histories : "trigger log"
    treatments ||--o{ logs_treatment_ingredient_histories : "trigger log BOM"
```

---

## 4. Spesifikasi Fungsional & Aturan Bisnis (Functional Requirements)

### FR-01: Pemisahan `Products` & `Ingredients` serta Fitur Pre-Order Produk

* **Products (`master.products`):**
  * Hanya menampilkan item yang layak dijual ke pasien di modul POS/Sales dan memiliki entri harga di `master.catalog_prices`.
  * **Konfigurasi Pre-Order:**
    * `is_preorder BOOLEAN NOT NULL DEFAULT false`: Menandakan apakah produk dapat dipesan secara *pre-order* ketika stok fisik di cabang sedang kosong atau untuk produk racikan/impor khusus.
    * `preorder_lead_time_days INT`: Menentukan estimasi lama waktu tunggu/pengerjaan pre-order dalam satuan **hari kalender** (misal `7` hari, `14` hari).
    * **Validasi Konsistensi:** Jika `is_preorder = true`, maka `preorder_lead_time_days` **wajib diisi (`> 0`)**. Jika `is_preorder = false`, maka `preorder_lead_time_days` wajib `NULL`.
* **Ingredients (`master.ingredients`):**
  * Tidak memiliki harga jual di `catalog_prices`. Nilai modalnya dikelola dinamis melalui *Purchasing (GRN)* $\rightarrow$ `inventory.valuation_layers` (FIFO / Moving Average).
  * `ingredient_type`: `INJECTABLE` (botox, filler, skin booster), `TOPICAL` (serum/krim tindakan), `SURGICAL` (benang tanam, jarum), `DISPOSABLE` (spuit, kasa, sarung tangan), `RAW_MATERIAL` (bahan racikan farmasi), `LABORATORY`.
  * `is_tracked_batch`, `is_tracked_expiry`, `requires_cold_chain`, dan `min_stock_alert`.

### FR-02: Durasi & Masa Berlaku Treatments (`master.treatments`)

* **`duration_minutes INT NOT NULL DEFAULT 30`:** Durasi estimasi pengerjaan tindakan dalam satuan **menit** (`> 0`). Digunakan oleh modul *Appointments* untuk memblokir slot kalender dokter/terapis dan ruangan tindakan secara akurat.
* **`validity_months INT DEFAULT 12`:** Masa berlaku default dalam satuan **bulan** (default 1 tahun) apabila tindakan dibeli di muka namun belum langsung dikerjakan. Jika diisi `NULL`, tindakan tidak memiliki batas kedaluwarsa.

### FR-03: Administration Fees (`master.administration_fees`)

* Menampung 4 jenis biaya non-fisik melalui kolom `fee_type`:
  1. `CONSULTATION`: Jasa konsultasi dokter umum/spesialis (bisa di-set Rp 0 untuk konsultasi gratis atau nominal tertentu).
  2. `BOOKING_FEE`: Biaya pengunci jadwal reservasi (`is_deductible_on_billing = true` jika nominal booking fee memotong total tagihan akhir saat pasien datang berobat).
  3. `REGISTRATION`: Biaya administrasi pendaftaran pasien baru / kartu member fisik.
  4. `PAID_VOUCHER`: Voucher nilai tunai berbayar atau *gift card* (`voucher_face_value` bisa lebih besar dari harga jualnya, misal bayar Rp 800.000 dapat nilai voucher Rp 1.000.000 dengan masa berlaku `validity_months`).

### FR-04: Package & Membership (`Choice-Based Benefit Pool`)

* **Package (`master.packages`):**
  * Terdiri dari `master.package_benefits` (wadah kuota, misal *Benefit A = 5 Sesi*) dan `master.package_benefit_items` (daftar pilihan treatment/produk dengan `quota_weight` default `1`).
  * Memiliki masa berlaku default `validity_months INT DEFAULT 12` (1 tahun sejak tanggal pembelian).
  * Saat pasien mengambil salah satu pilihan di Benefit A, saldo `remaining_quota` milik Benefit A berkurang sejumlah `quota_weight`, sehingga seluruh opsi lain dalam Benefit A otomatis ikut berkurang.
* **Membership (`master.memberships`):**
  * Menggunakan pola *Chained Cycles* dengan `duration_months` (total durasi langganan, misal 3 bulan) dan `cycle_length_months` (default 1 bulan).
  * `cycle_number = NULL` pada `master.membership_benefits` berarti kuota diberikan rutin setiap siklus/bulan; `cycle_number = 1..N` berarti bonus khusus di bulan ke-N saja.
  * **Perpanjangan Tengah Bulan:** Kasir wajib membuat **Nota Baru** (`invoice` baru) tanpa mengubah nota lama. Sistem menyambungkan siklus baru (`status = 'SCHEDULED'`) tepat setelah `period_end` siklus aktif terakhir agar rekonsiliasi kasir harian tetap 100% akurat.

### FR-05: Kebijakan Harga & Proteksi Diskon (`master.catalog_prices`)

* Satu tabel harga untuk 5 `item_type`: `'PRODUCT'`, `'TREATMENT'`, `'ADMIN_FEE'`, `'PACKAGE'`, `'MEMBERSHIP'`.
* Mendukung harga global (`outlet_id IS NULL`) dan harga spesifik cabang (`outlet_id IS NOT NULL`).
* Constraint `bottom_price <= regular_price` menjaga harga nett minimum setelah diskon.
* Setiap `INSERT` atau `UPDATE` harga otomatis memicu trigger ke `logs.catalog_price_histories`.

---

## 5. Final DDL Script (`schema: master` & `schema: logs`)

Script berikut dirancang untuk PostgreSQL 15+ dengan Primary Key `INT GENERATED ALWAYS AS IDENTITY` di schema `master` dan `BIGINT GENERATED ALWAYS AS IDENTITY` di schema `logs`.

```sql
-- =============================================================================
-- MASTER CATALOG & AUDIT LOGS — GLORY CLINIC ERP (LOCKED FINAL BASELINE v2.1)
-- PostgreSQL 15+ Enterprise Ready
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS master;
CREATE SCHEMA IF NOT EXISTS logs;

-- =============================================================================
-- BAGIAN 1: KLASIFIKASI, MEREK & SATUAN UKUR (UOM)
-- =============================================================================

-- 1.1 Kategori Katalog Terpadu (Hierarki)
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

-- 1.2 Merek / Prinsipal (Produk Retail & Bahan Medis)
CREATE TABLE master.brands (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.3 Satuan Ukur Dasar (UOM)
CREATE TABLE master.units (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(20) NOT NULL UNIQUE,                   -- PCS, BOX, VIAL, ML, CC, GR, SESI, VOUCHER
    name VARCHAR(100) NOT NULL,
    symbol VARCHAR(15),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 1.4 Aturan Konversi Antar Satuan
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

-- 2.1 Products: Katalog Produk Retail, Skincare & Obat yang Dijual ke Pasien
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
    is_recipe BOOLEAN NOT NULL DEFAULT false,           -- true jika produk racikan apotek (BOM di inventory.recipes)
    requires_prescription BOOLEAN NOT NULL DEFAULT false,
    is_preorder BOOLEAN NOT NULL DEFAULT false,         -- true jika produk dapat dipesan secara Pre-Order
    preorder_lead_time_days INT,                        -- estimasi lama pengerjaan/pengiriman pre-order (hari)
    min_stock_alert NUMERIC(12,4) NOT NULL DEFAULT 0 CHECK (min_stock_alert >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_product_preorder_lead_time CHECK (
        (is_preorder = true AND preorder_lead_time_days IS NOT NULL AND preorder_lead_time_days > 0)
        OR (is_preorder = false AND preorder_lead_time_days IS NULL)
    )
);

-- 2.2 Ingredients: Bahan Baku Medis, Consumables & Bahan Racikan (Tidak Dijual Langsung)
CREATE TABLE master.ingredients (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,                   -- contoh: ING-BTX-100, ING-SPUIT-1CC
    barcode VARCHAR(100) UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    ingredient_type VARCHAR(30) NOT NULL DEFAULT 'DISPOSABLE'
        CHECK (ingredient_type IN ('INJECTABLE', 'TOPICAL', 'SURGICAL', 'DISPOSABLE', 'RAW_MATERIAL', 'LABORATORY')),
    category_id INT REFERENCES master.catalog_categories(id),
    brand_id INT REFERENCES master.brands(id),
    unit_id INT NOT NULL REFERENCES master.units(id),   -- satuan pemakaian terkecil (ML, CC, PCS, GR)
    is_tracked_batch BOOLEAN NOT NULL DEFAULT true,
    is_tracked_expiry BOOLEAN NOT NULL DEFAULT true,
    requires_cold_chain BOOLEAN NOT NULL DEFAULT false, -- butuh penyimpanan kulkas medis
    requires_doctor_approval BOOLEAN NOT NULL DEFAULT false,
    min_stock_alert NUMERIC(12,4) NOT NULL DEFAULT 0 CHECK (min_stock_alert >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- BAGIAN 3: TREATMENTS (TINDAKAN MEDIS) & FORMULARIUM BAHAN (SERVICE BOM)
-- =============================================================================

-- 3.1 Treatments: Katalog Tindakan Medis, Estetika & Perawatan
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

-- 3.2 Treatment Ingredients: Takaran Standar Bahan Baku per Tindakan (Service BOM)
CREATE TABLE master.treatment_ingredients (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    treatment_id INT NOT NULL REFERENCES master.treatments(id) ON DELETE CASCADE,
    ingredient_id INT NOT NULL REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    standard_quantity NUMERIC(12,4) NOT NULL CHECK (standard_quantity > 0),
    is_mandatory BOOLEAN NOT NULL DEFAULT true,          -- wajib dipakai pada tindakan ini
    is_billable_extra BOOLEAN NOT NULL DEFAULT false,    -- true jika pemakaian berlebih ditagih ekstra ke pasien
    notes TEXT,
    change_reason TEXT,
    updated_by_user_id INT REFERENCES master.users(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_treatment_ingredient UNIQUE (treatment_id, ingredient_id)
);

-- =============================================================================
-- BAGIAN 4: ADMINISTRATION FEES (KONSULTASI, BOOKING FEE & VOUCHER BERBAYAR)
-- =============================================================================

CREATE TABLE master.administration_fees (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    fee_type VARCHAR(30) NOT NULL
        CHECK (fee_type IN ('CONSULTATION', 'BOOKING_FEE', 'REGISTRATION', 'PAID_VOUCHER')),
    category_id INT REFERENCES master.catalog_categories(id),
    is_deductible_on_billing BOOLEAN NOT NULL DEFAULT false, -- true untuk Booking Fee / Voucher yang memotong nota akhir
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

-- 5.1 Header Package / Paket Perawatan
CREATE TABLE master.packages (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    category_id INT REFERENCES master.catalog_categories(id),
    validity_months INT DEFAULT 12 CHECK (validity_months IS NULL OR validity_months > 0),
    is_shareable BOOLEAN NOT NULL DEFAULT false,         -- true jika paket boleh dipakai bersama keluarga/teman
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5.2 Wadah Kuota / Benefit di dalam Package (Shared Quota Pool)
CREATE TABLE master.package_benefits (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    package_id INT NOT NULL REFERENCES master.packages(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(150) NOT NULL,                         -- contoh: Pilihan Treatment Utama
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

-- 5.3 Pilihan Treatment atau Product per Benefit Package (Logika OR)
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

-- 6.1 Header Program Membership
CREATE TABLE master.memberships (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(200) NOT NULL,
    description TEXT,
    category_id INT REFERENCES master.catalog_categories(id),
    duration_months INT NOT NULL DEFAULT 1 CHECK (duration_months > 0),          -- Total durasi langganan (1, 3, 6, 12 bulan)
    cycle_length_months INT NOT NULL DEFAULT 1 CHECK (
        cycle_length_months > 0 AND duration_months % cycle_length_months = 0
    ),                                                                           -- Siklus reset kuota (tiap 1 bulan)
    is_quota_rollover BOOLEAN NOT NULL DEFAULT false,                            -- false = sisa kuota bulan ini hangus
    grace_period_days INT NOT NULL DEFAULT 7 CHECK (grace_period_days >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6.2 Wadah Benefit per Siklus Membership
-- cycle_number = NULL -> Berlaku rutin setiap bulan/siklus
-- cycle_number = 1..N -> Berlaku khusus di bulan/siklus ke-N saja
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

-- 6.3 Pilihan Treatment atau Product per Benefit Membership (Logika OR)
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
-- Hanya item yang dijual (PRODUCT, TREATMENT, ADMIN_FEE, PACKAGE, MEMBERSHIP)
-- yang masuk tabel ini. INGREDIENTS tidak memiliki harga jual.
CREATE TABLE master.catalog_prices (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'TREATMENT', 'ADMIN_FEE', 'PACKAGE', 'MEMBERSHIP')),
    product_id INT REFERENCES master.products(id) ON DELETE CASCADE,
    treatment_id INT REFERENCES master.treatments(id) ON DELETE CASCADE,
    administration_fee_id INT REFERENCES master.administration_fees(id) ON DELETE CASCADE,
    package_id INT REFERENCES master.packages(id) ON DELETE CASCADE,
    membership_id INT REFERENCES master.memberships(id) ON DELETE CASCADE,
    outlet_id INT REFERENCES master.outlets(id) ON DELETE CASCADE,   -- NULL = Harga Nasional, != NULL = Override Cabang
    currency_id INT NOT NULL REFERENCES master.currencies(id),
    tax_rate_id INT REFERENCES master.tax_rates(id),
    is_tax_inclusive BOOLEAN NOT NULL DEFAULT false,
    regular_price NUMERIC(18,4) NOT NULL CHECK (regular_price >= 0),
    bottom_price NUMERIC(18,4) NOT NULL CHECK (bottom_price >= 0),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    effective_to TIMESTAMPTZ,
    change_reason TEXT,
    updated_by_user_id INT REFERENCES master.users(id),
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

-- 8.1 Log Perubahan Harga Katalog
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
    changed_by_user_id INT REFERENCES master.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 8.2 Log Perubahan Bahan Pemakaian Treatment (Service BOM)
CREATE TABLE logs.treatment_ingredient_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    treatment_ingredient_id INT,
    treatment_id INT NOT NULL REFERENCES master.treatments(id) ON DELETE CASCADE,
    ingredient_id INT NOT NULL REFERENCES master.ingredients(id) ON DELETE SET NULL,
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
    changed_by_user_id INT REFERENCES master.users(id) ON DELETE SET NULL,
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
```

---

## 6. Rencana Navigasi Sidebar (`Master -> Catalog`)

Seluruh tabel di atas dikelompokkan ke dalam sub-grup **`Catalog`** di bawah header **`MASTER`** pada sidebar aplikasi:

* **Catalog**
  1. `Products` (`/master/products`)
  2. `Ingredients` (`/master/ingredients`)
  3. `Treatments` (`/master/treatments`)
  4. `Treatment Ingredients` (`/master/treatment-ingredients`)
  5. `Administration Fees` (`/master/administration-fees`)
  6. `Packages` (`/master/packages`)
  7. `Package Benefits` (`/master/package-benefits`)
  8. `Package Benefit Items` (`/master/package-benefit-items`)
  9. `Memberships` (`/master/memberships`)
  10. `Membership Benefits` (`/master/membership-benefits`)
  11. `Membership Benefit Items` (`/master/membership-benefit-items`)
  12. `Catalog Prices` (`/master/catalog-prices`)
  13. `Catalog Categories` (`/master/catalog-categories`)
  14. `Brands` (`/master/brands`)
  15. `Units` (`/master/units`)
  16. `Unit Conversions` (`/master/unit-conversions`)