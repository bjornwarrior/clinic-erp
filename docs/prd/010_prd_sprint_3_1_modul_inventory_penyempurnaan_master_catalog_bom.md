# Product Requirements Document (PRD) — Sprint 3.1 & 3.2

## Modul Inventory Multi-Cabang, Batch FEFO & Penyempurnaan Master Catalog BOM

| Metadata Dokumen | Detail Spesifikasi |
| :--- | :--- |
| **Kode & Versi Dokumen** | `PRD-009` · **v2.0 (Full Operational Features + Phased Sprint 3.1 & 3.2 Blueprint)** |
| **Tanggal** | 9 Desember 2026 |
| **Tracking Point** | `iam`, `master`, `logs`, `hr`, `attendance` **SELESAI ✅** → **Target Aktif: Sprint 3.1 & 3.2 (`inventory` + penyempurnaan `master` BOM)** |
| **Skema Database Terdampak** | `inventory` (19 tabel baru), `master` (`products`, `treatment_ingredients`, `product_recipe_items`), `logs` (`product_recipe_histories`) |
| **Arsitektur & Standar** | Go Echo + PostgreSQL 15+ + React TypeScript · Tanpa Stored Procedure/Trigger Kalkulasi · Hybrid ID (`INT` Master, `UUID` Core, `BIGINT` Audit) · Same-Transaction `DBTX` |

---

## 1. Tujuan & Visi Operasional Modul

Dokumen ini menetapkan spesifikasi lengkap **Modul Inventory (`inventory` — 19 Tabel)** sekaligus menyempurnakan integrasi formula produk racikan dan formularium tindakan di **Master Catalog (`master`)** untuk **Glory Clinic ERP**.

Modul ini memastikan setiap gram bahan baku medis (*botox, filler, serum tindakan, spuit, bahan racik*) dan setiap unit produk ritel (*skincare, perangkat kecantikan bergaransi*) terlacak secara akurat lintas cabang sejak saldo awal, penyimpanan rak, pengendalian tanggal kedaluwarsa (**FEFO**), transfer *in-transit*, *stock opname*, hingga valuasi HPP/COGS (`FIFO` / `Moving Average`).

### Prinsip Pemisahan Domain (`master` vs `inventory`)

1. **Master Catalog (`master`) sebagai Pusat Formula & Katalog:**
   * Menu pengelolaan resep/formula **tidak diletakkan terpisah di modul Inventory**, melainkan terintegrasi langsung di halaman **Master Products (`/master/products`, `/master/products/new`, `/master/products/:id`)** dengan filter tipe produk **`Recipes / Racikan`**.
   * Menambahkan kolom `is_sellable` pada `master.products` untuk membedakan item yang dijual ke pasien (`is_sellable = true`) versus produk racikan/internal (`is_sellable = false`) tanpa mematikan status aktif produk (`is_active = true`).
   * Memperluas tab **Formulations (BOM)** pada **Master Treatments (`/master/treatments/new`, `/master/treatments/:id`)** agar tindakan medis dapat menggunakan bahan baku (`master.ingredients`) maupun produk/racikan (`master.products`).
2. **Inventory (`inventory`) sebagai Pusat Operasional & Buku Besar Stok:**
   * Mengelola saldo fisik & reservasi per cabang/rak, nomor lot/batch & radar *near-expiry*, kartu stok mutasi (*write-through*), transfer antar-cabang dengan resi kurir (`master.couriers`), *stock opname*, valuasi HPP, nomor seri garansi, sinkronisasi delta *offline-first*, dan audit log granular.

---

## 2. Delapan Pilar Fitur Operasional (Pemetaan 19 Tabel DDL)

Seluruh 19 tabel di skema `inventory` diwujudkan menjadi **8 pilar fitur operasional** yang terukur:

### Pilar 1: Stock Command Center, Multi-Rak & Peringatan Stok Kritis (`product_stocks`)
* **Monitoring Saldo Real-Time Lintas Cabang:** Menampilkan `quantity` (stok fisik), `reserved_quantity` (stok terkunci), dan `available_quantity` (stok bebas siap pakai/jual) untuk `Product` maupun `Ingredient` per cabang dan kode rak (`location_code`, mis. `MAIN`, `CHILLER-01`, `RUANG-TINDAKAN`).
* **Konfigurasi *Reorder Point* & *Low Stock Alert*:** Admin gudang menetapkan batas minimum stok (`reorder_point`) per SKU per cabang; sistem otomatis menandai item di bawah batas aman sebagai kandidat pengadaan (*Purchase Request*).
* **Input Saldo Awal (*Opening Balance*):** Fitur pencatatan stok awal saat cabang baru beroperasi sebelum transaksi pembelian berjalan.

### Pilar 2: Manajemen Batch, Radar Kedaluwarsa (*Near-Expiry*) & Mesin FEFO (`item_batches`, `batch_stocks`)
* **Near-Expiry Radar (30 / 60 / 90 Hari):** Dashboard peringatan dini untuk obat injeksi, serum, dan skincare yang mendekati `expiry_date` per cabang agar manajemen dapat melakukan *promo bundling* atau relokasi ke cabang berpermintaan tinggi sebelum kedaluwarsa.
* **FEFO Auto-Allocation Engine (Go Service Layer):** Setiap pengeluaran barang (transfer keluar, penyesuaian keluar, atau *auto-deduct* BOM/Recipe) otomatis mengurutkan dan memotong `batch_stocks` aktif berdasarkan `expiry_date ASC NULLS LAST, created_at ASC` dengan penguncian baris `SELECT ... FOR UPDATE`.
* **Karantina / Blokir Batch (`is_active = false`):** Batch yang telah kedaluwarsa atau ditarik vendor (*recall*) dapat dinonaktifkan sehingga otomatis dikecualikan dari pemilihan transaksi dan pengiriman.

### Pilar 3: Kartu Stok (*Stock Card*) & Buku Besar Mutasi Persediaan (`stock_movements`, `stock_movement_details`)
* **Kartu Stok Digital per Item & per Batch:** Menampilkan riwayat kronologis mutasi masuk (`+`) dan keluar (`-`), nilai `unit_cost` pada saat kejadian, nomor dokumen sumber (`PO/GRN`, `Invoice`, `Transfer`, `Opname`, `BOM/Recipe`), dan user pelaku.
* **Mutasi Stok Manual Terkontrol (*Direct Stock In/Out*):** Pencatatan masuk/keluar operasional non-PO (misal sampel vendor, pemakaian pelatihan terapis, atau barang rusak/pecah) dalam satu transaksi atomik.

### Pilar 4: Mesin Reservasi Stok & *Auto-Release* (`stock_reservations`)
* **Penguncian Stok Sementara:** Menambah `reserved_quantity` pada `product_stocks` agar stok tidak terpakai transaksi lain saat terjadi pesanan **Pre-Order**, keranjang ditahan (**Hold Order**), **Transfer Cabang** yang sudah disetujui (`APPROVED`), atau jadwal tindakan tertentu (`TREATMENT`).
* **Pelepasan Otomatis / Manual (`RELEASED` / `EXPIRED`):** Mengembalikan `reserved_quantity` ke `available_quantity` saat transaksi dibatalkan atau melewati batas waktu `expires_at`.

### Pilar 5: Transfer Stok Antar-Cabang & Pelacakan *In-Transit* (`stock_transfers`, `stock_transfer_items`, `stock_transfer_shipments`)
* **Alur Permintaan & Distribusi Multi-Tahap:**
  1. Cabang mengajukan permintaan stok ke Gudang Pusat / cabang lain (`DRAFT` → `REQUESTED`).
  2. Manajer menyetujui (`APPROVED`) dan sistem otomatis membentuk reservasi stok di cabang pengirim.
  3. Gudang pengirim menginput kurir (`master.couriers`), nomor resi (`tracking_number`), dan estimasi tiba → stok cabang pengirim terpotong (`TRANSFER_OUT`) dan status berubah menjadi **`IN_TRANSIT`**.
* **Penerimaan Parsial & Rekonsiliasi Barang Rusak:** Cabang penerima mengonfirmasi jumlah barang baik (`quantity_received`) dan barang rusak di perjalanan (`quantity_damaged`). Barang baik langsung menambah `product_stocks` & `batch_stocks` cabang penerima (`TRANSFER_IN`), sedangkan selisih rusak dicatat sebagai berita acara kerugian (`WASTE`/`ADJUSTMENT`).

### Pilar 6: *Stock Opname* & Berita Acara Penyesuaian Stok (`stock_counts`, `stock_count_items`, `stock_adjustments`)
* **Sesi Hitung Fisik Fleksibel:** Mendukung **Full Opname**, **Cycle Count**, **Spot Check**, dan **Recount**.
* **Kalkulasi Selisih Kuantitas & Rupiah Otomatis:** Membekukan snapshot `system_qty`, membandingkannya dengan input fisik `physical_qty`, dan menghitung otomatis `variance_qty` serta `variance_value`.
* **Otorisasi Penyesuaian Resmi (`stock_adjustments`):** Selisih opname (`OPNAME_VARIANCE`), barang kedaluwarsa (`EXPIRED`), rusak (`DAMAGED`), ditemukan (`FOUND`), atau hilang (`LOST`) baru mengubah saldo stok setelah disetujui oleh Outlet Manager / Head Office (`APPROVED` → `POSTED`) dengan alasan wajib.

### Pilar 7: Valuasi Persediaan (FIFO / Moving Average) & *Landed Cost* (`valuation_layers`, `cost_adjustments`)
* **Lapisan Valuasi HPP Otomatis:** Setiap barang masuk membentuk *layer* harga perolehan (`unit_cost`); setiap barang keluar mengonsumsi lapisan tertua (`FIFO`) atau rata-rata bergerak (`MOVING_AVERAGE`) dengan presisi `NUMERIC(18,4)`.
* **Penyesuaian Biaya Tambahan (*Landed Cost*):** Membebankan biaya ongkir masuk (`FREIGHT`), bea cukai (`DUTY_IMPORT`), atau biaya penanganan (`HANDLING`) ke nilai HPP persediaan.
* **Laporan Valuasi Aset Stok:** Rekap nilai rupiah persediaan per cabang dan per kategori untuk kebutuhan akuntansi.

### Pilar 8: Nomor Seri Garansi, *Offline Delta Sync* & Audit Trail (`item_serial_numbers`, `stock_deltas`, `inventory_audit_logs`)
* **Tracking Serial Number & Kartu Garansi:** Melacak nomor seri unik perangkat kecantikan ritel (*home-use LED device*, *facial steamer*) dari stok masuk hingga terjual ke pasien beserta periode garansinya (`warranty_start` – `warranty_end`).
* **Idempotent Delta Sync (`POST /inventory/sync/deltas`):** Memproses antrean perubahan stok relatif (`+/-`) menggunakan `sync_batch_id` unik agar sinkronisasi transaksi cabang tidak menimbulkan duplikasi saldo.
* **Audit Trail Granular Persediaan:** Mencatat seluruh mutasi, approval opname, pengiriman transfer, dan penyesuaian biaya dalam Bahasa Indonesia bersih (`Sebelum → Sesudah`), tanpa JSON mentah atau UUID mentah.

---

## 3. Spesifikasi Fungsional Master Catalog BOM (`master` & `logs`)

### 3.1 Master Products (`/master/products`, `/master/products/new`, `/master/products/:id`)
1. **Kolom & Toggle `Dapat Dijual ke Customer (is_sellable)`:**
   * Ditambahkan pada `master.products` (`BOOLEAN NOT NULL DEFAULT true`) dan ditampilkan terpisah dari status aktif (`is_active`).
   * Digunakan untuk membedakan produk yang tampil di kasir POS (`is_sellable = true`) dengan produk racikan internal / bahan setengah jadi (`is_sellable = false`).
2. **Filter `Recipes / Racikan` pada List Produk (`/master/products`):**
   * Menambahkan filter jenis produk **`Recipes / Racikan`** serta filter status penjualan (`Dapat Dijual` / `Tidak Dijual`), disertai badge versi formula aktif (mis. `Formula v2`).
3. **Tab `Prescription / Recipes (BOM)` & `Riwayat Formula` (Kondisional):**
   * Muncul otomatis pada halaman `/master/products/new` dan `/master/products/:id` **ketika** tipe produk adalah `RECIPE` / `RECIPES` **dan** atribut *"Produk diracik dari bahan baku (BOM produk)"* aktif (`true`).
   * UX dan perilaku disamakan dengan tab Formulations & Histori di **Master Treatments**:
     * Pengelolaan daftar bahan baku (`master.ingredients`), takaran (`quantity`), satuan (`master.units`), susut timbang (`wastage_percent`), dan catatan.
     * Setiap penyimpanan perubahan komposisi mewajibkan alasan perubahan, menaikkan `master.products.recipe_version` (`+1`), dan menyisipkan jejak perubahan ke `logs.product_recipe_histories` dalam satu transaksi atomik.

### 3.2 Master Treatments (`/master/treatments/new`, `/master/treatments/:id`)
1. **Tab `Formulations (BOM)` Lintas Tipe Item:**
   * Pemilih item pada tab Formulations mendukung **2 kategori sumber**: **`Bahan Baku (Ingredients)`** dan **`Produk / Racikan (Products)`** (seperti *Sheet Mask Ritel*, *Soothing Gel*, atau krim racikan).
   * Mempertahankan atribut `quantity`, `unit_id`, `is_mandatory`, `is_billable_extra`, kenaikan `bom_version`, dan histori perubahan BOM yang sudah berjalan.

---

## 4. Pembaruan Skema Database (`master`, `logs`, dan `inventory`)

### 4.1 Migrasi Non-Destruktif `master` & `logs`

```sql
-- 1. Penyesuaian master.products (is_sellable & recipe_version)
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS is_sellable BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS recipe_version INT NOT NULL DEFAULT 1;

-- 2. Penyesuaian master.treatment_ingredients agar mendukung INGREDIENT & PRODUCT
ALTER TABLE master.treatment_ingredients
    ADD COLUMN IF NOT EXISTS item_type VARCHAR(20) NOT NULL DEFAULT 'INGREDIENT'
        CHECK (item_type IN ('INGREDIENT', 'PRODUCT')),
    ADD COLUMN IF NOT EXISTS product_id UUID REFERENCES master.products(id);

ALTER TABLE master.treatment_ingredients
    ALTER COLUMN ingredient_id DROP NOT NULL;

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

ALTER TABLE master.treatment_ingredients
    DROP CONSTRAINT IF EXISTS uk_treatment_ingredient;

CREATE UNIQUE INDEX IF NOT EXISTS uk_treatment_bom_ingredient
    ON master.treatment_ingredients (treatment_id, ingredient_id)
    WHERE ingredient_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uk_treatment_bom_product
    ON master.treatment_ingredients (treatment_id, product_id)
    WHERE product_id IS NOT NULL;

-- 3. Komposisi Bahan Racikan Produk (BOM Produk)
CREATE TABLE IF NOT EXISTS master.product_recipe_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID NOT NULL REFERENCES master.products(id) ON DELETE CASCADE,
    ingredient_id UUID NOT NULL REFERENCES master.ingredients(id),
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

-- 4. Histori Perubahan Formula Racikan (Audit Trail Versi BOM Produk)
CREATE TABLE IF NOT EXISTS logs.product_recipe_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id UUID NOT NULL REFERENCES master.products(id) ON DELETE CASCADE,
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
```

### 4.2 ERD Skema `inventory`

```mermaid
erDiagram
    MASTER_OUTLETS ||--o{ PRODUCT_STOCKS : "saldo_per_cabang"
    MASTER_OUTLETS ||--o{ BATCH_STOCKS : "saldo_batch_cabang"
    MASTER_PRODUCTS ||--o{ PRODUCT_STOCKS : "stok_produk"
    MASTER_INGREDIENTS ||--o{ PRODUCT_STOCKS : "stok_bahan_medis"

    ITEM_BATCHES ||--o{ BATCH_STOCKS : "distribusi_cabang"
    ITEM_BATCHES ||--o{ STOCK_MOVEMENT_DETAILS : "jejak_lot_FEFO"
    ITEM_BATCHES ||--o{ VALUATION_LAYERS : "lapisan_HPP"
    ITEM_BATCHES ||--o{ ITEM_SERIAL_NUMBERS : "nomor_seri"

    STOCK_MOVEMENTS ||--|{ STOCK_MOVEMENT_DETAILS : "rincian_mutasi"
    STOCK_TRANSFERS ||--|{ STOCK_TRANSFER_ITEMS : "item_transfer"
    STOCK_TRANSFERS ||--o| STOCK_TRANSFER_SHIPMENTS : "resi_kurir"

    STOCK_COUNTS ||--|{ STOCK_COUNT_ITEMS : "hasil_opname"
    STOCK_COUNTS ||--o{ STOCK_ADJUSTMENTS : "berita_acara_selisih"
```

### 4.3 DDL Skema `inventory` (19 Tabel Terkoreksi & Legacy-Aligned)

```sql
CREATE SCHEMA IF NOT EXISTS inventory;

-- 1. IDENTITAS BATCH, SALDO BATCH & NOMOR SERI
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

CREATE TABLE inventory.batch_stocks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES inventory.item_batches(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    quantity NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uk_batch_stock UNIQUE (batch_id, outlet_id)
);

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

-- 2. SALDO STOK REAL-TIME, DELTA BUFFERING & RESERVASI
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

CREATE UNIQUE INDEX uk_stock_delta_idempotent
    ON inventory.stock_deltas (sync_batch_id, source_id, COALESCE(product_id, ingredient_id))
    WHERE sync_batch_id IS NOT NULL;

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

-- 3. LEDGER MUTASI STOK (BUKU BESAR PERSEDIAAN)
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

CREATE TABLE inventory.stock_movement_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_movement_id UUID NOT NULL REFERENCES inventory.stock_movements(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id UUID REFERENCES master.products(id),
    ingredient_id UUID REFERENCES master.ingredients(id),
    quantity NUMERIC(18,4) NOT NULL,
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    batch_id UUID REFERENCES inventory.item_batches(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_movement_detail_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 4. TRANSFER ANTAR CABANG (IN-TRANSIT INVENTORY)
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

CREATE TABLE inventory.stock_transfer_shipments (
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

-- 5. STOCK OPNAME & PENYESUAIAN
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

-- 6. VALUATION HPP/COGS & COST ADJUSTMENT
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
        CHECK (valuation_method IN ('FIFO', 'MOVING_AVERAGE')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_valuation_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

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

-- 7. AUDIT TRAIL GRANULAR INVENTORY (BIGINT IDENTITY — SAME-TX ATOMICITY)
CREATE TABLE inventory.inventory_audit_logs (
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

-- INDEXES
CREATE INDEX idx_item_batches_expiry ON inventory.item_batches(expiry_date) WHERE is_active = true;
CREATE INDEX idx_batch_stocks_outlet ON inventory.batch_stocks(outlet_id, batch_id);
CREATE INDEX idx_serial_numbers_product ON inventory.item_serial_numbers(product_id, status);
CREATE INDEX idx_product_stocks_outlet ON inventory.product_stocks(outlet_id, item_type);
CREATE INDEX idx_stock_deltas_outlet ON inventory.stock_deltas(outlet_id, created_at DESC);
CREATE INDEX idx_stock_reservations_outlet ON inventory.stock_reservations(outlet_id, status);
CREATE INDEX idx_stock_movements_outlet ON inventory.stock_movements(outlet_id, posted_at DESC);
CREATE INDEX idx_stock_movement_details_movement ON inventory.stock_movement_details(stock_movement_id);
CREATE INDEX idx_stock_transfers_source ON inventory.stock_transfers(source_outlet_id, target_outlet_id, status);
CREATE INDEX idx_stock_counts_outlet ON inventory.stock_counts(outlet_id, status);
CREATE INDEX idx_valuation_layers_fifo ON inventory.valuation_layers(outlet_id, received_at ASC) WHERE quantity_remaining > 0;
CREATE INDEX idx_inventory_audit_entity ON inventory.inventory_audit_logs(entity_type, entity_id, created_at DESC);
```

---

## 5. Rancangan Antarmuka & Permission RBAC

### 5.1 Struktur Navigasi Sidebar

| Grup Sidebar | Submenu / Route | Pilar Fitur & Fungsi Utama |
| :--- | :--- | :--- |
| **Master Catalog** *(Update)* | `/master/products` & `:id` | Flag **`is_sellable`**, filter **`Recipes / Racikan`**, serta tab **`Prescription / Recipes (BOM)` + `Riwayat Formula`** *(tidak diletakkan di menu Inventory)*. |
| **Master Catalog** *(Update)* | `/master/treatments` & `:id` | Tab **`Formulations (BOM)`** mendukung bahan baku (`INGREDIENT`) maupun produk / racikan (`PRODUCT`). |
| **Inventory** *(Baru)* | `/inventory/stocks` | **Saldo Stok & Rak** (Stok fisik, terkunci, tersedia, *Low Stock Alert*, dan input Saldo Awal). |
| **Inventory** *(Baru)* | `/inventory/batches` | **Batch & Kedaluwarsa (FEFO)** (*Near-Expiry Radar* 30/60/90 hari, karantina batch, & pelacakan Serial Number). |
| **Inventory** *(Baru)* | `/inventory/movements` | **Kartu Stok & Mutasi** (Buku besar mutasi masuk/keluar, detail batch & HPP, serta Mutasi Manual). |
| **Inventory** *(Baru)* | `/inventory/transfers` | **Transfer Antar-Cabang** (Permintaan stok, approval, kurir & resi *In-Transit*, serta penerimaan baik/rusak). |
| **Inventory** *(Baru)* | `/inventory/opname` | **Stock Opname & Penyesuaian** (Kertas kerja hitung fisik, kalkulasi selisih rupiah, & approval penyesuaian). |
| **Inventory** *(Baru)* | `/inventory/valuation` | **Valuasi Stok & HPP** (Laporan nilai aset persediaan FIFO/Moving Average & penyesuaian *Landed Cost*). |
| **Inventory** *(Baru)* | `/inventory/audit-logs` | **Audit Log Inventory** (Riwayat transaksi & persetujuan stok *Sebelum → Sesudah* dalam Bahasa Indonesia bersih). |

### 5.2 Permission IAM Modul Inventory (9 Izin)
`inventory:stock:read`, `inventory:stock:adjust`, `inventory:batch:manage`, `inventory:reservation:manage`, `inventory:transfer:request`, `inventory:transfer:approve`, `inventory:opname:manage`, `inventory:opname:approve`, `inventory:audit:read`.

---

## 6. Pembagian Tahap Eksekusi (Sprint 3.1 & Sprint 3.2)

Untuk menjaga kualitas implementasi dan memastikan setiap siklus migrasi, pengujian Go, dan E2E Playwright tuntas tanpa terpotong di tengah jalan, pengerjaan dibagi menjadi **2 sub-sprint**:

### Sprint 3.1 — Pondasi Stok, Batch/FEFO, Kartu Stok & Master Catalog BOM
* **Database:** Migrasi penuh penyesuaian `master`/`logs` + 19 tabel skema `inventory` + seeding idempoten data awal.
* **Master Catalog (`master`):**
  * Kolom & toggle `is_sellable` di `master.products`, filter `Recipes / Racikan` di `/master/products`, serta tab **`Prescription / Recipes (BOM)` + `Riwayat Formula`** (`recipe_version` & `logs.product_recipe_histories`).
  * Dukungan item `INGREDIENT` & `PRODUCT` pada tab **`Formulations (BOM)`** di `/master/treatments`.
* **Inventory Core (`inventory`):**
  * **Pilar 1, 2, 3, & 8 (Inti):** Halaman & API untuk **Saldo Stok (`/inventory/stocks`)** (termasuk input Saldo Awal & *Low Stock Alert*), **Batch & Kedaluwarsa (`/inventory/batches`)** (*Near-Expiry Radar* & mesin alokasi **FEFO**), **Kartu Stok & Mutasi (`/inventory/movements`)** (*write-through* ledger & Mutasi Manual), serta **Audit Log Inventory (`/inventory/audit-logs`)**.

### Sprint 3.2 — Transfer Antar-Cabang, Stock Opname, Reservasi & Valuasi HPP
* **Inventory Lanjutan (`inventory`):**
  * **Pilar 4, 5, 6, & 7:** Halaman & API untuk **Transfer Antar-Cabang (`/inventory/transfers`)** (siklus `REQUESTED` → `APPROVED` → `IN_TRANSIT` + resi `master.couriers` → `COMPLETED` + rekonsiliasi barang rusak), **Stock Opname & Penyesuaian (`/inventory/opname`)** (perhitungan selisih kuantitas & nilai rupiah + approval), **Valuasi Stok & *Landed Cost* (`/inventory/valuation`)**, **Reservasi Stok**, pelacakan **Serial Number (`item_serial_numbers`)**, dan endpoint **Idempotent Delta Sync (`POST /inventory/sync/deltas`)**.

---

## 7. Definition of Done (DoD) & Gate Verifikasi

1. **Database & Migrasi:** Siklus `.up.sql` → `.down.sql` → `.up.sql` berjalan bersih tanpa pelanggaran *foreign key* maupun *constraint*.
2. **Backend Go (`go test`):**
   * `go build ./... && go vet ./...` lulus tanpa error.
   * Integration test menguji: (a) revisi formula racikan menaikkan `recipe_version` dan menulis `logs.product_recipe_histories`; (b) BOM treatment menerima `INGREDIENT` dan `PRODUCT`; (c) mesin FEFO memotong batch kedaluwarsa terdekat terlebih dahulu; (d) transfer *In-Transit*, *Stock Opname*, dan *Valuation Layer* berjalan atomik dalam 1 transaksi `DBTX`.
3. **Frontend & E2E Playwright (`DESIGN.md` Compliant):**
   * `npm run -s build` lulus bersih.
   * Seluruh UI mematuhi `DESIGN.md` (Bahasa Indonesia baku, 0 underscore `_`, 0 UUID mentah, filter ketat + AJAX debounce 350ms).
   * E2E Playwright memverifikasi seluruh alur Master Products/Treatments BOM dan 7 halaman workspace Inventory, serta memperbarui `DESIGN.md` dan `CONTEXT.md`.