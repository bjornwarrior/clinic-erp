# Mini PRD — Sprint 3.1.1: Penyempurnaan Saldo Stok, Multi-Satuan Item & Standarisasi UI Filter Inventory

| Metadata Dokumen | Detail Spesifikasi |
| :--- | :--- |
| **Kode Dokumen** | `PRD-011` · **Sprint 3.1.1 (Refinement & Multi-UoM Patch — Sebelum Sprint 3.2)** |
| **Tanggal** | 10 Desember 2026 |
| **Status** | **READY FOR EXECUTION 🎯** *(Tahan eksekusi Sprint 3.2 hingga seluruh kriteria di PRD ini lulus)* |
| **Skema Terdampak** | `master` (`item_unit_conversions`), `inventory` (query/DTO penyempurnaan `stocks`, `batches`, `movements`), `logs` / `inventory_audit_logs` |
| **Standar UI & Kode** | `DESIGN.md` · Hybrid ID (`master.*` = `INT`, `inventory.*` = `UUID`, audit = `BIGINT IDENTITY`) · Bahasa Indonesia baku tanpa `_`, JSON, atau UUID mentah |

---

## 1. Tujuan & Latar Belakang

Sebelum melangkah ke **Sprint 3.2 (Transfer Antar-Cabang, Stock Opname, dan Valuasi HPP)**, dilakukan penyempurnaan terfokus (*hardening & UX polish*) atas hasil implementasi Sprint 3.1 pada empat aspek krusial:

1. **Kejelasan Operasional Halaman Saldo Stok (`/inventory/stocks`):** Mengubah tampilan angka mentah menjadi informasi lot/batch yang bisa di-*expand* langsung, menambahkan status ganda (kuantitas vs risiko kedaluwarsa), menyertakan singkatan satuan pada kolom saldo/tersedia, menyediakan aksi cepat harian per baris, serta mode konsolidasi nasional saat filter **"Semua Cabang"** dipilih.
2. **Dukungan Multi-Satuan per Item (`master.item_unit_conversions`):** Memungkinkan barang yang sama dibeli/diinput dalam satuan kemasan (mis. `Box`, `Botol`) dan otomatis dikonversi ke Satuan Dasar (`Base Unit`, mis. `Vial`, `ml`, `Pcs`) tanpa memecah SKU, lengkap dengan tab **"Konversi Satuan"** di halaman detail *Master Products* dan *Master Ingredients*.
3. **Standarisasi Grid & UI Filter Seluruh Halaman Inventory:** Merapikan layout filter di `/inventory/stocks`, `/inventory/batches`, `/inventory/movements`, dan `/inventory/audit-logs` menggunakan sistem grid 12 kolom yang seragam dan proporsional sesuai `DESIGN.md`.
4. **AJAX Debounced Item Picker pada Seluruh Form Inventory:** Mengganti dropdown statis pada modal/form pemilihan *Product* maupun *Ingredient* (seperti *Catat Saldo Awal*, *Catat Mutasi*, dan *Simulasi FEFO*) dengan komponen pencarian asinkron (*AJAX search* dengan *debounce* 350ms) agar tetap ringan saat katalog mencapai ribuan SKU.

---

## 2. Spesifikasi Fungsional Rinci

### 2.1 Penyempurnaan Halaman Saldo Stok (`/inventory/stocks`)

1. **Kejelasan Kolom Batch & Expandable Rincian Lot:**
   - Ubah badge angka polos (mis. `2`) menjadi teks deskriptif **`2 Batch Aktif`** (atau **`0 Batch`** jika kosong) disertai ikon ekspansi (`▸` / `▾`).
   - Klik pada baris atau badge **`2 Batch Aktif`** membuka panel ekspansi (*accordion row*) tepat di bawah baris tersebut yang menampilkan rincian lot aktif milik item tersebut di cabang terkait:
     - Nomor Batch / Lot (`LOT-001`)
     - Sisa Stok Batch + Singkatan Satuan (`10 Vial`)
     - Tanggal Kedaluwarsa (`Exp 31 Jan 2027`) + badge status kedaluwarsa (`Aman`, `Kritis < 30 Hari`, `Perhatian < 60 Hari`, `Kedaluwarsa`)
     - Urutan prioritas keluar (`Prioritas FEFO #1`, `#2`, dst.).
2. **Status Ganda (Kuantitas vs Kedaluwarsa):**
   - Kolom **Status** mengevaluasi dua dimensi sekaligus:
     - **Status Kuantitas:** `Habis` (`available_quantity <= 0`), `Menipis` (`available_quantity <= reorder_point`), atau `Aman` (`available_quantity > reorder_point`).
     - **Indikator Sekunder Kedaluwarsa:** Jika item memiliki minimal 1 batch aktif yang masuk kategori kedaluwarsa atau kritis (`<= 30 hari`), tampilkan badge peringatan sekunder di bawah/samping status utama, misalnya:
       - **`Aman`** + badge peringatan **`1 Batch Kritis ED`** (atau **`2 Batch Kedaluwarsa`**).
   - Dengan demikian, admin gudang tidak terkecoh oleh saldo total yang besar ketika mayoritas stoknya hampir kedaluwarsa.
3. **Kejelasan Kolom Saldo & Tersedia (Angka + Singkatan Unit):**
   - Format kolom **Saldo** dan **Tersedia** wajib menyertakan singkatan satuan dasar item dari `master.units` (mis. **`18 Vial`**, **`250 ml`**, **`12 Pcs`**), serta menampilkan indikator kecil bila ada stok terkunci (`Terkunci: 2 Vial`) jika `reserved_quantity > 0`.
4. **Aksi Cepat per Baris (*Row Actions*):**
   - Tambahkan kolom **Aksi** pada setiap baris tabel stok (di luar mode konsolidasi) dengan 3 tombol/menu cepat:
     1. **Edit Batas Minimum (`reorder_point`):** Popover/modal ringkas untuk mengubah nilai batas minimum stok cabang tersebut secara langsung tanpa meninggalkan halaman (mencatat audit log).
     2. **Lihat Kartu Stok:** Pintasan langsung menuju `/inventory/movements` dengan parameter filter `item_type`, `item_id`, dan `outlet_id` yang sudah terpasang otomatis.
     3. **Catat Mutasi Cepat:** Membuka dialog **Catat Mutasi** dengan cabang dan item tersebut sudah terisi otomatis (*pre-filled*).
5. **Perilaku Filter "Semua Cabang" (Head Office Consolidated View):**
   - Saat filter cabang disetel ke **Semua Cabang** (`outlet_id` kosong):
     - Tabel otomatis beralih ke **Mode Konsolidasi Nasional** (1 baris per item unik `Product` / `Ingredient`), menjumlahkan `Saldo Total`, `Tersedia Total`, total `Batch Aktif` lintas cabang, dan `Kedaluwarsa Terdekat` nasional.
     - Mengklik tombol ekspansi (`▸`) pada baris konsolidasi membuka rincian sebaran stok **per Cabang** (nama cabang, lokasi rak, saldo cabang, tersedia cabang, batas minimum cabang, jumlah batch, dan status cabang).
   - Saat filter cabang memilih **1 Cabang spesifik**: tabel menampilkan tampilan detail per cabang beserta rincian lot/batch saat di-expand.

---

### 2.2 Multi-Satuan Item (`master.item_unit_conversions`) & Tab Catalog

1. **Prinsip Single Base Unit:**
   - `unit_id` pada `master.products` dan `master.ingredients` tetap menjadi **Satuan Stok Dasar (`Base Unit`)** tempat seluruh saldo `inventory.*` disimpan.
   - Tabel baru `master.item_unit_conversions` menyimpan rasio kemasan alternatif terhadap *Base Unit* (contoh: `1 Box = 10 Vial`, `1 Botol = 30 ml`).
2. **Antarmuka Tab "Konversi Satuan" di Master Catalog:**
   - Tambahkan tab **"Konversi Satuan"** pada halaman detail **`/master/products/:id`** dan **`/master/ingredients/:id`** (tanpa mengubah struktur tab yang sudah ada):
     - Menampilkan kartu info **Satuan Dasar Stok (`Base Unit`)** yang terkunci sebagai acuan utama.
     - Tabel daftar satuan konversi aktif (Satuan Kemasan, Rasio Konversi, Penanda *Default Pembelian*, Penanda *Default Penjualan*, Status Aktif, dan tombol Hapus/Nonaktifkan).
     - Form tambah konversi satuan baru (pilih Satuan Kemasan dari `master.units`, input `conversion_factor` > 0, preview langsung *"1 [Satuan Kemasan] = [Rasio] [Satuan Dasar]"*, serta checkbox default pembelian/penjualan).
3. **Integrasi Multi-Satuan di Form Input Inventory & Validasi BOM:**
   - Pada form **Catat Saldo Awal (*Opening Balance*)** dan **Catat Mutasi**, setelah item dipilih, tampilkan dropdown **Satuan Input** (berisi *Base Unit* + daftar satuan konversi aktif milik item tersebut).
   - Jika pengguna memilih satuan kemasan (mis. `2 Box` dengan rasio `10`), tampilkan pratinjau konversi otomatis **`= 20 Vial (Satuan Dasar)`**, dan kirim nilai yang sudah terkonversi (atau `unit_id` + `quantity` untuk dikonversi presisi di Go Service menggunakan `shopspring/decimal`).
   - Pada penyimpanan BOM (`master.product_recipe_items` & `master.treatment_ingredients`), jika `unit_id` baris BOM berbeda dengan `Base Unit` item, validasi bahwa rasio konversi tersedia di `master.item_unit_conversions` atau `master.unit_conversions`.

---

### 2.3 Standarisasi Grid & UI Filter Seluruh Halaman Inventory

Perbaiki seluruh bilah filter pada 4 halaman Inventory (`/inventory/stocks`, `/inventory/batches`, `/inventory/movements`, `/inventory/audit-logs`) dengan standar komponen bersama (`InventoryFilterBar`) sesuai `DESIGN.md`:

- **Grid Responsif 12 Kolom:** Menggunakan `grid grid-cols-1 md:grid-cols-12 gap-3 items-end` di dalam container kartu filter yang rapi (`p-4 rounded-xl border bg-card`).
- **Proporsi Kolom Konsisten:**
  - Input Pencarian Utama: `md:col-span-4` (dengan tinggi seragam `h-10` dan ikon cari).
  - Dropdown Filter (Cabang, Jenis Item, Status, Jenis Mutasi, Rentang Tanggal): masing-masing `md:col-span-2` atau `md:col-span-3` dengan tinggi seragam `h-10` dan label di atas input (`text-xs font-medium text-muted-foreground`).
  - Baris Aksi Filter & Quick-Pills di bagian bawah grid:
    - Kiri: *Quick Filter Pills* (mis. `Semua`, `Stok Menipis`, `Batch Kritis ED` di Stocks; atau `Semua`, `Kedaluwarsa`, `<= 30 Hari`, `<= 60 Hari` di Batches).
    - Kanan: Tombol eksplisit **`Reset Filter`** (secondary/ghost) dan **`Terapkan Filter`** (primary) + indikator jumlah filter aktif.
- Tidak boleh ada elemen filter yang meluber keluar container, tinggi input yang tidak sejajar, atau label yang terpotong pada layar desktop (`1280px`–`1440px`) maupun tablet (`768px`).

---

### 2.4 AJAX Debounced Item Picker pada Seluruh Form Inventory

Ganti seluruh komponen `<select>` statis untuk pemilihan **Product / Ingredient** pada form-form Inventory:
1. Modal **Catat Saldo Awal (`/inventory/stocks`)**
2. Dialog **Catat Mutasi (`/inventory/movements`)**
3. Kartu **Simulasi Alokasi FEFO (`/inventory/movements`)**

**Spesifikasi Komponen `AsyncCatalogItemSelect`:**
- Memanggil endpoint pencarian ringan `GET /api/v1/inventory/items/search?q=<keyword>&outlet_id=<id>&item_type=<optional>&limit=20` dengan **debounce 350ms**.
- Menampilkan hasil dalam dropdown interaktif berisi: **Nama Item**, **Kode SKU**, badge jenis (**Produk** / **Bahan Baku**), **Singkatan Satuan Dasar**, dan **Sisa Stok di Cabang Terpilih**.
- Mendukung navigasi keyboard (`ArrowUp`, `ArrowDown`, `Enter`, `Escape`), state *loading spinner*, *empty state* Bahasa Indonesia (*"Tidak ada produk atau bahan baku yang cocok"*), dan tombol *clear* (`×`).

---

## 3. Perubahan Database & Kontrak API

### 3.1 Migrasi SQL (`master.item_unit_conversions`)

```sql
-- =============================================================================
-- MIGRASI SPRINT 3.1.1 — MULTI-UOM CONVERSION PER ITEM (MASTER)
-- =============================================================================

CREATE TABLE IF NOT EXISTS master.item_unit_conversions (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id) ON DELETE CASCADE,
    ingredient_id INT REFERENCES master.ingredients(id) ON DELETE CASCADE,
    from_unit_id INT NOT NULL REFERENCES master.units(id),
    to_unit_id INT NOT NULL REFERENCES master.units(id),
    conversion_factor NUMERIC(18,4) NOT NULL CHECK (conversion_factor > 0),
    is_default_purchase BOOLEAN NOT NULL DEFAULT false,
    is_default_sales BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_item_uom_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    ),
    CONSTRAINT chk_distinct_item_units CHECK (from_unit_id <> to_unit_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_item_uom_product
    ON master.item_unit_conversions (product_id, from_unit_id)
    WHERE product_id IS NOT NULL AND is_active = true;

CREATE UNIQUE INDEX IF NOT EXISTS uk_item_uom_ingredient
    ON master.item_unit_conversions (ingredient_id, from_unit_id)
    WHERE ingredient_id IS NOT NULL AND is_active = true;

CREATE INDEX IF NOT EXISTS idx_item_uom_lookup
    ON master.item_unit_conversions (item_type, product_id, ingredient_id)
    WHERE is_active = true;
```

### 3.2 Penambahan & Pembaruan Endpoint API

| Method | Endpoint | Permission | Keterangan |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/inventory/stocks` | `inventory:stock:read` | Mendukung parameter `consolidated=true` (saat `outlet_id` kosong), mengembalikan `unit_code`/`unit_name`, ringkasan `critical_batch_count`, `expired_batch_count`, serta array `batches[]` (rincian lot aktif) atau `outlets[]` (sebaran cabang). |
| `PATCH` | `/api/v1/inventory/stocks/:id/reorder-point` | `inventory:stock:adjust` | Mengubah batas minimum (`reorder_point`) per item/cabang secara inline dan mencatat perubahan ke `inventory.inventory_audit_logs`. |
| `GET` | `/api/v1/inventory/items/search` | `inventory:stock:read` | Pencarian AJAX cepat (`q`, `outlet_id`, `item_type`, `limit`) mengembalikan daftar item beserta `base_unit` dan daftar `unit_conversions` aktif. |
| `POST` | `/api/v1/inventory/stocks/opening-balance` | `inventory:stock:adjust` | Mendukung opsional `input_unit_id`; Go Service otomatis mengonversi `quantity` ke *Base Unit* dan membagi `unit_cost` dengan `conversion_factor` secara presisi (`shopspring/decimal`). |
| `POST` | `/api/v1/inventory/movements` | `inventory:movement:create` | Mendukung opsional `input_unit_id` untuk konversi otomatis ke *Base Unit* sebelum memotong FEFO / menambah saldo. |
| `GET` | `/api/v1/master/products/:id/unit-conversions` | `master:product:read` | Daftar konversi satuan milik produk beserta info *Base Unit*. |
| `POST` | `/api/v1/master/products/:id/unit-conversions` | `master:product:update` | Tambah konversi satuan kemasan untuk produk. |
| `DELETE` | `/api/v1/master/products/:id/unit-conversions/:convId` | `master:product:update` | Nonaktifkan/hapus konversi satuan produk. |
| `GET` | `/api/v1/master/ingredients/:id/unit-conversions` | `master:ingredient:read` | Daftar konversi satuan milik bahan baku beserta info *Base Unit*. |
| `POST` | `/api/v1/master/ingredients/:id/unit-conversions` | `master:ingredient:update` | Tambah konversi satuan kemasan untuk bahan baku. |
| `DELETE` | `/api/v1/master/ingredients/:id/unit-conversions/:convId` | `master:ingredient:update` | Nonaktifkan/hapus konversi satuan bahan baku. |

---

## 4. Rencana Eksekusi & Checklist Tugas

### Fase 1: Migrasi Database & Seeder Multi-Satuan
- [x] Buat file migrasi `*.up.sql` dan `*.down.sql` untuk tabel `master.item_unit_conversions`.
- [x] Jalankan siklus migrasi `.up.sql` → `.down.sql` → `.up.sql` di PostgreSQL.
- [x] Perbarui `backend/seeds/inventory_sprint_3_1_seed.sql` dengan contoh konversi satuan realistis (mis. `1 Box = 10 Vial` untuk `ING-FILLER-HA` dan `1 Botol = 30 ml` untuk serum) secara idempoten.

### Fase 2: Backend Go (Multi-UoM Service, Stocks Lot Expansion & Consolidated View, Async Item Search)
- [ ] Implementasikan repository, service, dan handler `item_unit_conversions` pada modul `master` (untuk `products` dan `ingredients`) + helper konversi `ConvertToBaseUnit` dengan `shopspring/decimal`.
- [ ] Perbarui endpoint `GET /api/v1/inventory/stocks` untuk menyertakan singkatan satuan (`unit_code`), hitungan batch kritis/kedaluwarsa, rincian `batches[]` per baris, serta mode konsolidasi lintas cabang saat filter `Semua Cabang` aktif.
- [ ] Implementasikan `PATCH /api/v1/inventory/stocks/:id/reorder-point` dengan audit log atomik.
- [ ] Implementasikan `GET /api/v1/inventory/items/search` dan dukung `input_unit_id` pada `opening-balance` serta `movements`.
- [ ] Verifikasi `go build ./... && go vet ./...` serta unit/integration test lulus 100%.

### Fase 3: Frontend React (Saldo Stok, Tab Konversi Satuan, Filter Grid 12-Kolom & AJAX Picker)
- [ ] **Halaman `/inventory/stocks`:**
  - [ ] Tampilkan **`X Batch Aktif`** dengan baris ekspansi rincian lot (Nomor Batch, Sisa Stok + Unit, Exp Date, Prioritas FEFO).
  - [ ] Tampilkan **Status Ganda** (Status Kuantitas + badge sekunder `X Batch Kritis ED` / `Kedaluwarsa`).
  - [ ] Format kolom **Saldo** dan **Tersedia** dengan angka + singkatan satuan (`18 Vial`).
  - [ ] Tambahkan **Aksi Cepat per Baris** (Edit Batas Minimum inline/modal, Pintasan Kartu Stok, Catat Mutasi Cepat).
  - [ ] Implementasikan **Mode Konsolidasi Nasional** saat filter **Semua Cabang** dipilih (dengan ekspansi sebaran per cabang).
- [ ] **Tab "Konversi Satuan" di Master Catalog:**
  - [ ] Tambahkan tab **Konversi Satuan** pada `/master/products/:id` dan `/master/ingredients/:id`.
- [ ] **Standarisasi UI Filter Inventory:**
  - [ ] Rapikan grid filter 12-kolom seragam di `/inventory/stocks`, `/inventory/batches`, `/inventory/movements`, dan `/inventory/audit-logs`.
- [ ] **Komponen `AsyncCatalogItemSelect` (AJAX Debounce 350ms):**
  - [ ] Terapkan pada modal **Catat Saldo Awal**, dialog **Catat Mutasi**, dan kartu **Simulasi Alokasi FEFO** beserta pilihan **Satuan Input** & preview konversi ke *Base Unit*.
- [ ] Verifikasi `npm run -s build` lulus tanpa error TypeScript.

### Fase 4: Verifikasi Playwright E2E & Dokumentasi
- [ ] Perbarui/tambahkan skenario E2E Playwright untuk menguji:
  1. Ekspansi **`2 Batch Aktif`** pada `ING-FILLER-HA` di `/inventory/stocks`, status ganda kedaluwarsa, singkatan satuan pada Saldo/Tersedia, Edit Batas Minimum per baris, dan tampilan konsolidasi **Semua Cabang**.
  2. Tambah konversi satuan (`1 Box = 10 Vial`) di tab **Konversi Satuan** halaman detail `ING-FILLER-HA`, lalu input Saldo Awal `1 Box` lewat AJAX item picker dan verifikasi saldo bertambah `+10 Vial`.
  3. Verifikasi kerapian grid filter di seluruh halaman Inventory tanpa error konsol maupun kebocoran UUID/underscore.
- [ ] Perbarui `docs/modules/INVENTORY_SPRINT_3_1.md`, `./CONTEXT.md`, dan `./MEMORY.md`.