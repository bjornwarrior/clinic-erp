# Product Requirements Document (PRD) — Sprint 3.2

## Modul Inventory Lanjutan: Transfer Antar-Cabang, Stock Opname, Valuasi HPP & Reservasi Stok (Real ATP)

| Metadata Dokumen | Detail Spesifikasi |
| :--- | :--- |
| **Kode & Versi Dokumen** | `PRD-012` · **v1.0 (Sprint 3.2 Execution Blueprint)** |
| **Tanggal** | 10 Desember 2026 |
| **Tracking Point** | `iam`, `master`, `logs`, `hr`, `attendance`, **Sprint 3.1, 3.1.1, & 3.1.2 (12/12 E2E PASS)** **SELESAI ✅** → **Target Aktif: Sprint 3.2** |
| **Skema Database Terdampak** | `inventory` (melengkapi seluruh tabel operasional Sprint 3.2: `stock_reservations`, `stock_transfers`, `stock_transfer_items`, `stock_transfer_shipments`, `stock_counts`, `stock_count_items`, `stock_adjustments`, `valuation_layers`, `cost_adjustments`, `item_serial_numbers`) |
| **Arsitektur & Standar** | Go Echo + PostgreSQL 15+ + React TypeScript · Hybrid ID (`master.*` = **`INT`**, `inventory.*` = **`UUID`**, audit = **`BIGINT IDENTITY`**) · `NUMERIC(18,4)` / `shopspring/decimal` · Same-Transaction `DBTX` · `DESIGN.md` Compliant |

---

## 1. Tujuan & Ruang Lingkup Sprint 3.2

Sprint 3.2 menuntaskan seluruh siklus kendali persediaan operasional di **Glory Clinic ERP** di atas fondasi saldo stok, batch FEFO, dan multi-satuan (UoM) yang telah selesai di Sprint 3.1–3.1.2.

### Lima Kapabilitas Utama Sprint 3.2
1. **Real Available-to-Promise (ATP) & Mesin Reservasi Stok:** Memisahkan secara tegas antara **Saldo Fisik** dan **Stok Tersedia** layak pakai/jual dengan memperhitungkan stok terkunci transaksi (`stock_reservations`) serta batch yang sedang dikarantina atau kedaluwarsa, lengkap dengan *auto-release* berbasis batas waktu.
2. **Transfer Stok Antar-Cabang & Pelacakan *In-Transit*:** Alur distribusi stok lintas cabang (`DRAFT` → `REQUESTED` → `APPROVED` → `IN_TRANSIT` → `PARTIALLY_RECEIVED` / `COMPLETED`) dengan penguncian stok otomatis saat disetujui, pengiriman via kurir (`master.couriers`), pewarisan nomor batch & tanggal kedaluwarsa di cabang tujuan, serta rekonsiliasi barang rusak di perjalanan.
3. **Stock Opname & Berita Acara Penyesuaian Berjenjang:** Sesi hitung fisik (`FULL`, `CYCLE`, `SPOT`, `RECOUNT`) berbasis batch, pembekuan snapshot saldo sistem, kalkulasi selisih kuantitas & nilai rupiah otomatis, serta pemisahan wewenang (*segregation of duties*) untuk persetujuan penyesuaian stok.
4. **Valuasi Persediaan (`FIFO` & `Moving Average`) & *Landed Cost*:** Pencatatan lapisan nilai perolehan HPP (`valuation_layers`) pada setiap mutasi masuk/keluar, pembebanan biaya tambahan (`FREIGHT`, `DUTY_IMPORT`, `HANDLING`, `LANDED_COST`), dan laporan nilai aset persediaan lintas cabang.
5. **Pelacakan Nomor Seri & Garansi + Idempotent Offline Delta Sync:** Registrasi dan pelacakan nomor seri perangkat kecantikan ritel (`item_serial_numbers`) dari stok masuk hingga terjual bergaransi, serta endpoint sinkronisasi delta `POST /inventory/sync/deltas` yang idempoten.

---

## 2. Spesifikasi Fungsional Mendalam

### 2.1 Real Available-to-Promise (ATP) & Mesin Reservasi Stok
1. **Formula Real ATP:**
   - **Saldo Fisik (`quantity`):** Total seluruh unit fisik yang ada di rak cabang (termasuk batch karantina/kedaluwarsa agar tetap akurat saat pencocokan fisik *Stock Opname*).
   - **Stok Terkunci (`reserved_quantity`):** Total unit yang sedang dikunci oleh dokumen `inventory.stock_reservations` berstatus `ACTIVE`.
   - **Stok Tidak Layak Pakai (`unavailable_batch_qty`):** Total sisa unit pada `inventory.batch_stocks` milik batch yang dinonaktifkan/karantina (`item_batches.is_active = false`) atau telah melewati tanggal kedaluwarsa (`expiry_date < CURRENT_DATE`), dikurangi porsi yang sudah terhitung di `reserved_quantity` pada batch tersebut agar tidak terjadi pengurangan ganda.
   - **Stok Tersedia / Real ATP (`effective_available_quantity`):**
     $$\text{Stok Tersedia (ATP)} = \max\Big(0,\; \text{Saldo Fisik} - \text{Stok Terkunci} - \text{Stok Karantina/Kedaluwarsa}\Big)$$
   - Seluruh validasi ketersediaan stok (Transfer Cabang, Reservasi Baru, maupun Mutasi Keluar) wajib menggunakan **Stok Tersedia (ATP)** ini.
2. **Transparansi Stok Terkunci di `/inventory/stocks`:**
   - Pada kolom **Tersedia** di tabel `/inventory/stocks`, jika `reserved_quantity > 0` atau `unavailable_batch_qty > 0`, tampilkan indikator sekunder interaktif tepat di bawah angka tersedia (contoh: **`5 Vial Terkunci`** dan/atau **`2 Vial Karantina/ED`**).
   - Mengklik indikator tersebut membuka **Modal / Popover Rincian Pengunci Stok** yang menampilkan daftar dokumen pengunci aktif: Nomor Referensi Dokumen (mis. `#TRF-2026-004`), Jenis Kunci (*Transfer Cabang*, *Hold Kasir*, *Antrean Tindakan*, *Pre-Order*, *Kunci Manual*), Kuantitas Terkunci, Sisa Waktu Kedaluwarsa Kunci, serta tombol **Lepas Kunci** (khusus reservasi manual / bagi role berwenang).
3. **Kebijakan Auto-Release Kedaluwarsa Kunci:**
   - Saat reservasi dibuat tanpa `expires_at` eksplisit, backend menetapkan batas waktu kedaluwarsa otomatis berdasarkan `reservation_type`:
     - `HOLD` / `ORDER` (Kasir POS): **`+2 jam`**
     - `TREATMENT` (Antrean Tindakan Medis): **`+24 jam`**
     - `TRANSFER` (Transfer Antar-Cabang berstatus `APPROVED`): **`+48 jam`**
     - `PRE_ORDER` / `MANUAL`: sesuai input pengguna (opsional tanpa batas waktu jika tidak diisi).
   - **Mekanisme Pelepasan Ganda:**
     1. *Lazy Release:* Dieksekusi secara atomik sebelum pengecekan ketersediaan stok atau pembuatan reservasi baru pada item & cabang terkait.
     2. *Background Ticker Worker (Go):* Berjalan setiap **5 menit** di server untuk mengubah status reservasi dengan `status = 'ACTIVE' AND expires_at <= NOW()` menjadi `'EXPIRED'`, mengurangi `product_stocks.reserved_quantity`, dan menulis jejak ke `inventory.inventory_audit_logs` (`action = 'RELEASED'`).

---

### 2.2 Transfer Stok Antar-Cabang & Logistik *In-Transit* (`/inventory/transfers`)
1. **Siklus Status Dokumen:**
   `DRAFT` → `REQUESTED` → `APPROVED` → `IN_TRANSIT` → `PARTIALLY_RECEIVED` / `COMPLETED` (serta cabang terminasi `REJECTED` dan `CANCELLED`).
2. **Aturan Transisi & Pergerakan Stok:**
   - **Pengajuan (`DRAFT` → `REQUESTED`):** Cabang tujuan (`target_outlet_id`) atau admin pusat membuat permintaan pengiriman dari cabang pengirim (`source_outlet_id`). Mendukung pemilihan item via `DebouncedItemSelect` dan input satuan kemasan via `UnitInput` (`input_unit_id` dikonversi ke Satuan Dasar).
   - **Persetujuan (`REQUESTED` → `APPROVED`):** Membutuhkan permission `inventory:transfer:approve`. Sistem memvalidasi **Real ATP** di `source_outlet_id`; jika mencukupi, sistem membuat baris `inventory.stock_reservations` (`reservation_type = 'TRANSFER'`, `expires_at = NOW() + 48 hours`) dan menaikkan `reserved_quantity` di cabang pengirim.
   - **Pengiriman (`APPROVED` → `IN_TRANSIT`):** Operator gudang cabang pengirim mengisi data logistik di `inventory.stock_transfer_shipments` (`courier_id` dari `master.couriers`, `tracking_number`, `estimated_arrival`, `notes`) serta `quantity_sent` per item. Dalam **1 transaksi `DBTX`**:
     1. Mengubah status reservasi transfer menjadi `CONSUMED` dan menurunkan `reserved_quantity` cabang pengirim.
     2. Memotong `batch_stocks` dan `product_stocks` cabang pengirim menggunakan **FEFO Engine** (`expiry_date ASC NULLS LAST, created_at ASC`), mencatat rincian `batch_id` dan `unit_cost` yang dikirim, serta menerbitkan mutasi `TRANSFER_OUT`.
     3. Jika item memiliki nomor seri yang dipilih (`item_serial_numbers`), mengubah status nomor seri tersebut menjadi `IN_TRANSIT`.
   - **Penerimaan Barang (`IN_TRANSIT` → `PARTIALLY_RECEIVED` / `COMPLETED`):** Operator cabang penerima (`target_outlet_id`) memverifikasi setiap baris item: mengisi `quantity_received` (kondisi baik) dan `quantity_damaged` (rusak/pecah selama pengiriman), dengan validasi `total_received + total_damaged <= quantity_sent`. Dalam **1 transaksi `DBTX`**:
     1. **Barang Baik (`quantity_received > 0`):** Melakukan upsert ke `inventory.item_batches` (mewarisi `batch_number`, `manufactured_date`, dan `expiry_date` persis dari batch pengirim) dan menambah saldo `batch_stocks` + `product_stocks` cabang penerima, membuat lapisan baru di `inventory.valuation_layers` dengan `unit_cost` asal pengiriman, serta menerbitkan mutasi `TRANSFER_IN`. Jika ada nomor seri, memindahkan `outlet_id` ke cabang tujuan dengan status `IN_STOCK`.
     2. **Barang Rusak di Jalan (`quantity_damaged > 0`):** Mencatat mutasi `WASTE` dengan referensi dokumen transfer terkait sehingga selisih pengiriman *in-transit* tertutup bersih dan tercatat sebagai kerugian logistik.
     3. Status transfer otomatis menjadi `COMPLETED` apabila seluruh `quantity_sent` telah dipertanggungjawabkan (`received + damaged == sent`), atau `PARTIALLY_RECEIVED` jika masih ada sisa dalam pengiriman susulan.
   - **Penolakan / Pembatalan (`REJECTED` / `CANCELLED`):** Hanya diizinkan sebelum status `IN_TRANSIT`; otomatis melepas seluruh reservasi aktif (`status = 'RELEASED'`) di cabang pengirim.

---

### 2.3 *Stock Opname* & Berita Acara Penyesuaian (`/inventory/opname`)
1. **Tipe & Cakupan Opname (`inventory.stock_counts`):**
   - Mendukung 4 jenis sesi: **`FULL`** (seluruh item aktif di cabang), **`CYCLE`** (berdasarkan tipe item `PRODUCT`/`INGREDIENT` atau lokasi rak `location_code`), **`SPOT`** (item pilihan spesifik untuk audit mendadak), dan **`RECOUNT`** (hitung ulang khusus item yang memiliki selisih dari sesi sebelumnya).
2. **Alur Kerja Opname:**
   - **Inisiasi & Pembekuan Snapshot (`DRAFT` → `IN_PROGRESS`):** Sistem menarik seluruh baris batch aktif (`batch_stocks` dengan `quantity > 0`, atau item dengan `product_stocks` aktif) sesuai cakupan sesi, membekukan `system_qty` dan `unit_cost` saat sesi dimulai ke dalam `inventory.stock_count_items`.
   - **Pencatatan Hitung Fisik (`physical_qty`):** Tim gudang menginput hasil perhitungan fisik per batch (mendukung bantuan konversi satuan kemasan di UI via `UnitInput`). Kolom turunan `variance_qty` (`physical_qty - system_qty`) dan `variance_value` (`variance_qty * unit_cost`) terhitung otomatis.
   - **Penyelesaian Penghitungan (`Submit Count`):**
     - Jika seluruh baris memiliki `variance_qty == 0`, status dokumen langsung berubah menjadi **`RECONCILED`** (selesai tanpa perubahan saldo).
     - Jika terdapat minimal 1 baris dengan `variance_qty != 0`, status berubah menjadi **`DIFFERENCE_FOUND`** dan sistem otomatis menerbitkan draf **Berita Acara Penyesuaian (`inventory.stock_adjustments`)** bertipe `OPNAME_VARIANCE` (`status = 'DRAFT'`).
3. **Otorisasi Penyesuaian Stok (`inventory.stock_adjustments`):**
   - Mendukung penyesuaian hasil opname (`OPNAME_VARIANCE`) maupun penyesuaian insidental non-opname (`DAMAGED`, `EXPIRED`, `FOUND`, `LOST`, `OTHER`).
   - **Pemisahan Tugas (*Segregation of Duties*):** Eksekusi **Approve & Post (`DRAFT` → `POSTED`)** memerlukan permission `inventory:opname:approve`.
   - Saat di-`POSTED` dalam **1 transaksi `DBTX`**:
     - Untuk `variance_qty > 0` (selisih lebih): Menambah `batch_stocks` & `product_stocks`, membuat lapisan `valuation_layers` baru, dan mencatat mutasi `OPNAME` (`+`).
     - Untuk `variance_qty < 0` (selisih kurang): Memotong `batch_stocks` & `product_stocks` pada batch terkait (validasi saldo cukup), mengonsumsi `valuation_layers`, dan mencatat mutasi `OPNAME` (`-`).
     - Memperbarui status dokumen opname induk menjadi **`RECONCILED`** dan mencatat perbandingan *Sebelum → Sesudah* ke `inventory.inventory_audit_logs`.

---

### 2.4 Valuasi Persediaan (`FIFO` / `Moving Average`) & *Landed Cost* (`/inventory/valuation`)
1. **Mekanisme Lapisan Valuasi (`inventory.valuation_layers`):**
   - Setiap transaksi penambahan stok (Saldo Awal, Mutasi Masuk, Transfer Masuk, Opname Surplus) wajib membentuk baris lapisan baru di `valuation_layers` (`quantity_remaining`, `unit_cost`, `valuation_method`).
   - Setiap transaksi pengurangan stok (Mutasi Keluar, Transfer Keluar, Opname Defisit) mengonsumsi lapisan aktif dan mencatat HPP aktual ke `stock_movement_details.unit_cost` (`NUMERIC(18,4)`):
     - **Mode `FIFO` (Default):** Mengonsumsi `valuation_layers` dengan `quantity_remaining > 0` berdasarkan `received_at ASC, created_at ASC`.
     - **Mode `MOVING_AVERAGE`:** Menghitung rata-rata tertimbang $\frac{\sum (\text{quantity\_remaining} \times \text{unit\_cost})}{\sum \text{quantity\_remaining}}$ per item per cabang dan mengurangi `quantity_remaining` secara proporsional.
2. **Penyesuaian Biaya Tambahan / *Landed Cost* (`inventory.cost_adjustments`):**
   - Memungkinkan pembebanan biaya tambahan setelah barang masuk: **`FREIGHT`** (ongkos kirim), **`DUTY_IMPORT`** (bea cukai), **`HANDLING`** (biaya penanganan/cold-chain), **`LANDED_COST`**, atau **`OTHER`**.
   - Saat diposting, sistem mendistribusikan `amount` secara proporsional terhadap `quantity_remaining` pada `valuation_layers` aktif untuk item/batch terkait (memperbarui `unit_cost = unit_cost + (amount / total_remaining_qty)`), serta mencatat log audit `COST_ADJUSTMENT`.
3. **Laporan Valuasi Aset Persediaan (`/inventory/valuation`):**
   - Menampilkan KPI total nilai aset stok (Rupiah) per cabang dan nasional, rincian nilai per item beserta HPP rata-rata & lapisan FIFO aktif, serta log & modal input *Landed Cost*.

---

### 2.5 Pelacakan Nomor Seri & Garansi + Idempotent Offline Delta Sync
1. **Nomor Seri & Kartu Garansi (`inventory.item_serial_numbers`):**
   - Terintegrasi sebagai tab **Nomor Seri & Garansi** di halaman `/inventory/batches`:
     - Pendaftaran daftar nomor seri unik per produk (`IN_STOCK`) yang terhubung ke `batch_id` dan `outlet_id`.
     - Pencarian cepat berdasarkan nomor seri atau nama produk, serta pembaruan status (`IN_STOCK`, `RESERVED`, `SOLD`, `RETURNED`, `SCRAPPED`, `IN_TRANSIT`) dan masa garansi (`warranty_start` – `warranty_end`).
2. **Idempotent Offline Delta Sync (`POST /api/v1/inventory/sync/deltas`):**
   - Menerima payload batch perubahan stok dari klien cabang (`sync_batch_id`, `outlet_id`, daftar delta item dengan `source_type`, `source_id`, `delta_quantity`).
   - Memanfaatkan `UNIQUE INDEX uk_stock_delta_idempotent` sehingga pengiriman ulang paket dengan `sync_batch_id` + `source_id` + item yang sama mengembalikan status `ALREADY_APPLIED` tanpa memotong saldo dua kali.

---

## 3. Pembaruan & Sinkronisasi Skema Database (`inventory`)

> **Koreksi Penting terhadap Draft DDL PRD-009:** Berdasarkan skema aktual yang telah diverifikasi pada Sprint 3.1–3.1.2, **seluruh tabel di skema `master.*` menggunakan Primary Key bertipe `INT`** (`products`, `ingredients`, `outlets`, `units`, `vendors`, `couriers`). Oleh karena itu, migrasi Sprint 3.2 wajib memastikan seluruh kolom FK ke `master.*` (`product_id`, `ingredient_id`, `outlet_id`, `courier_id`) bertipe **`INT`**, sedangkan ID entitas `inventory.*` bertipe **`UUID`** dan `iam.users(id)` bertipe **`UUID`**.

```sql
-- =============================================================================
-- MIGRASI SPRINT 3.2 — TRANSFER, OPNAME, VALUATION, RESERVATIONS & SERIALS
-- =============================================================================
CREATE SCHEMA IF NOT EXISTS inventory;

-- 1. RESERVASI STOK (AUTO-RELEASE & REAL ATP)
CREATE TABLE IF NOT EXISTS inventory.stock_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity NUMERIC(18,4) NOT NULL CHECK (quantity > 0),
    reservation_type VARCHAR(20) NOT NULL DEFAULT 'ORDER'
        CHECK (reservation_type IN ('ORDER', 'HOLD', 'PRE_ORDER', 'TRANSFER', 'TREATMENT')),
    source_type VARCHAR(25) NOT NULL
        CHECK (source_type IN ('PENDING_TX', 'FULFILLMENT', 'TRANSFER', 'TREATMENT', 'MANUAL')),
    source_id UUID,
    reference_number VARCHAR(60),
    expires_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'CONSUMED', 'RELEASED', 'EXPIRED')),
    notes TEXT,
    created_by_user_id UUID NOT NULL REFERENCES iam.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_reservation_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 2. TRANSFER ANTAR-CABANG & PENGIRIMAN IN-TRANSIT
CREATE TABLE IF NOT EXISTS inventory.stock_transfers (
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

CREATE TABLE IF NOT EXISTS inventory.stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL REFERENCES inventory.stock_transfers(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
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

CREATE TABLE IF NOT EXISTS inventory.stock_transfer_shipments (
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

-- 3. STOCK OPNAME & PENYESUAIAN STOK
CREATE TABLE IF NOT EXISTS inventory.stock_counts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    count_number VARCHAR(50) NOT NULL UNIQUE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    count_type VARCHAR(20) NOT NULL DEFAULT 'FULL'
        CHECK (count_type IN ('FULL', 'CYCLE', 'SPOT', 'RECOUNT')),
    location_code VARCHAR(50),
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

CREATE TABLE IF NOT EXISTS inventory.stock_count_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_count_id UUID NOT NULL REFERENCES inventory.stock_counts(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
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

CREATE TABLE IF NOT EXISTS inventory.stock_adjustments (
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

-- 4. VALUATION HPP/COGS & COST ADJUSTMENTS
CREATE TABLE IF NOT EXISTS inventory.valuation_layers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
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

CREATE TABLE IF NOT EXISTS inventory.cost_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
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

-- 5. NOMOR SERI & KARTU GARANSI
CREATE TABLE IF NOT EXISTS inventory.item_serial_numbers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id INT NOT NULL REFERENCES master.products(id),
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

-- INDEXES
CREATE INDEX IF NOT EXISTS idx_stock_reservations_outlet ON inventory.stock_reservations(outlet_id, status, expires_at);
CREATE INDEX IF NOT EXISTS idx_stock_transfers_source ON inventory.stock_transfers(source_outlet_id, target_outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_stock_counts_outlet ON inventory.stock_counts(outlet_id, status);
CREATE INDEX IF NOT EXISTS idx_valuation_layers_fifo ON inventory.valuation_layers(outlet_id, received_at ASC) WHERE quantity_remaining > 0;
CREATE INDEX IF NOT EXISTS idx_serial_numbers_product ON inventory.item_serial_numbers(product_id, status);
```

---

## 4. Kontrak API & Matriks RBAC Sprint 3.2

### 4.1 Daftar Endpoint API Baru

| Method | Endpoint | Permission | Fungsi Utama |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/inventory/reservations` | `inventory:stock:read` | Daftar kunci stok aktif/riwayat (filter per item/outlet) |
| `POST` | `/api/v1/inventory/reservations` | `inventory:reservation:manage` | Buat penguncian stok manual/transaksi (auto-set `expires_at`) |
| `POST` | `/api/v1/inventory/reservations/:id/release` | `inventory:reservation:manage` | Lepas kunci stok secara manual + audit log |
| `GET` | `/api/v1/inventory/transfers` | `inventory:transfer:read` | Daftar transfer antar-cabang + filter status/cabang |
| `GET` | `/api/v1/inventory/transfers/:id` | `inventory:transfer:read` | Detail dokumen transfer, item, dan informasi pengiriman |
| `POST` | `/api/v1/inventory/transfers` | `inventory:transfer:request` | Buat pengajuan transfer antar-cabang (`DRAFT`/`REQUESTED`) |
| `POST` | `/api/v1/inventory/transfers/:id/approve` | `inventory:transfer:approve` | Setujui transfer & kunci stok otomatis (`48h` auto-release) |
| `POST` | `/api/v1/inventory/transfers/:id/ship` | `inventory:transfer:request` | Input kurir/resi, potong FEFO cabang asal (`IN_TRANSIT`) |
| `POST` | `/api/v1/inventory/transfers/:id/receive` | `inventory:transfer:request` | Verifikasi penerimaan baik & rusak di cabang tujuan |
| `POST` | `/api/v1/inventory/transfers/:id/cancel` | `inventory:transfer:request` | Tolak/batalkan transfer & lepas reservasi aktif |
| `GET` | `/api/v1/inventory/opname` | `inventory:opname:manage` | Daftar sesi *Stock Opname* & filter status/tipe |
| `GET` | `/api/v1/inventory/opname/:id` | `inventory:opname:manage` | Detail kertas kerja hitung fisik & selisih kuantitas/rupiah |
| `POST` | `/api/v1/inventory/opname` | `inventory:opname:manage` | Buat sesi opname & bekukan snapshot `system_qty` |
| `PUT` | `/api/v1/inventory/opname/:id/items` | `inventory:opname:manage` | Simpan/perbarui input `physical_qty` hasil hitung fisik |
| `POST` | `/api/v1/inventory/opname/:id/submit` | `inventory:opname:manage` | Finalisasi hitung (`RECONCILED` atau terbitkan draf `stock_adjustments`) |
| `GET` | `/api/v1/inventory/adjustments` | `inventory:opname:manage` | Daftar berita acara penyesuaian stok |
| `POST` | `/api/v1/inventory/adjustments` | `inventory:opname:manage` | Buat berita acara penyesuaian insidental (`DAMAGED`/`EXPIRED`/dll.) |
| `POST` | `/api/v1/inventory/adjustments/:id/post` | `inventory:opname:approve` | Setujui & posting penyesuaian ke saldo stok + valuasi |
| `GET` | `/api/v1/inventory/valuation` | `inventory:valuation:read` | Laporan valuasi aset stok (`FIFO`/`Moving Average`) & *layers* |
| `GET` | `/api/v1/inventory/cost-adjustments` | `inventory:valuation:read` | Daftar riwayat penyesuaian *Landed Cost* |
| `POST` | `/api/v1/inventory/cost-adjustments` | `inventory:valuation:adjust` | Posting biaya tambahan (`FREIGHT`/`HANDLING`/dll.) ke lapisan valuasi |
| `GET` | `/api/v1/inventory/serial-numbers` | `inventory:batch:read` | Daftar nomor seri & status garansi produk ritel |
| `POST` | `/api/v1/inventory/serial-numbers` | `inventory:batch:manage` | Registrasi nomor seri baru saat penerimaan perangkat |
| `PATCH` | `/api/v1/inventory/serial-numbers/:id` | `inventory:batch:manage` | Perbarui status nomor seri & periode garansi |
| `POST` | `/api/v1/inventory/sync/deltas` | `inventory:movement:create` | Sinkronisasi batch delta stok *offline-first* yang idempoten |

### 4.2 Pembaruan Permission RBAC (`iam.permissions`)
- Tambahkan dan kaitkan permission baru berikut ke role **`INVENTORY_MGR`** dan **`HO_MANAGER`** (serta permission baca/ajukan ke **`BRANCH_MGR`**):
  - `inventory:reservation:manage`
  - `inventory:transfer:read`, `inventory:transfer:request`, `inventory:transfer:approve`
  - `inventory:opname:manage`, `inventory:opname:approve`
  - `inventory:valuation:read`, `inventory:valuation:adjust`

---

## 5. Rancangan Antarmuka Pengguna (UI/UX — `DESIGN.md` Compliant)

Seluruh halaman mengikuti prinsip desain **Glory Clinic ERP**: Bahasa Indonesia baku, 0 underscore (`_`), 0 UUID mentah, 0 dump JSON, format Rupiah (`Rp 1.250.000`), tanggal Indonesia (`31 Jan 2027`), grid filter **12-kolom seragam**, serta komponen `DebouncedItemSelect` dan `UnitInput`.

| Rute / Halaman | Komponen & Fitur Utama UI |
| :--- | :--- |
| **`/inventory/stocks`** *(Upgrade)* | • Kolom **Tersedia** menampilkan angka **Real ATP** (`quantity - reserved - quarantined/expired`).<br>• Indikator klikable **`N [Satuan] Terkunci`** & **`M [Satuan] Karantina/ED`** di bawah angka Tersedia → membuka modal daftar pengunci stok aktif & tombol *Lepas Kunci*. |
| **`/inventory/transfers`** *(Baru)* | • KPI cards (*Menunggu Persetujuan*, *Sedang Dikirim / In-Transit*, *Selesai Bulan Ini*).<br>• Grid filter 12-kolom (Cabang Asal, Cabang Tujuan, Status, Pencarian Nomor Transfer).<br>• Modal **Buat Pengajuan Transfer** (`DebouncedItemSelect` + `UnitInput`), Drawer **Detail & Aksi Transfer** (Setujui, Input Kurir & Resi Kirim, Form Verifikasi Penerimaan Baik vs Rusak). |
| **`/inventory/opname`** *(Baru)* | • Tab ganda: **Sesi Stock Opname** & **Berita Acara Penyesuaian**.<br>• Modal **Mulai Sesi Opname** (pilih cabang, tipe `Full / Cycle / Spot / Recount`, lokasi rak).<br>• Kertas kerja hitung fisik dengan kolom *Stok Sistem (Frozen)*, *Input Hitung Fisik* (multi-satuan), *Selisih Kuantitas*, dan *Selisih Nilai (Rp)* otomatis, serta tombol **Setujui & Posting Penyesuaian**. |
| **`/inventory/valuation`** *(Baru)* | • KPI *Total Nilai Aset Persediaan*, *Total Item Tervaluasi*, *Penyesuaian Landed Cost Bulan Ini*.<br>• Tabel valuasi aset per item & cabang dengan ekspansi rincian **Lapisan Valuasi (`FIFO` / `Moving Average`)**.<br>• Modal **Catat Landed Cost** (pilih cabang, item/batch, jenis biaya ongkir/bea/handling, nominal Rupiah). |
| **`/inventory/batches`** *(Upgrade)* | • Tambah tab kedua: **Nomor Seri & Garansi** untuk mendaftarkan dan melacak status perangkat ritel (`Tersedia`, `Terkunci`, `Dalam Pengiriman`, `Terjual`, `Rusak/Afir`) beserta masa berlaku garansinya. |

---

## 6. Rencana Eksekusi & Checklist Tugas (6 Fase)

### Fase 1: Migrasi Database, Backfill Valuasi & RBAC Seed
- [x] Buat file migrasi `*.up.sql` dan `*.down.sql` untuk melengkapi seluruh tabel Sprint 3.2 (`stock_reservations`, `stock_transfers`, `stock_transfer_items`, `stock_transfer_shipments`, `stock_counts`, `stock_count_items`, `stock_adjustments`, `valuation_layers`, `cost_adjustments`, `item_serial_numbers`) dengan FK `master.*` bertipe `INT`.
- [x] Jalankan siklus `.up.sql` → `.down.sql` → `.up.sql` dan backfill lapisan valuasi awal dari data `batch_stocks` Sprint 3.1 yang sudah ada.
- [x] Tambahkan seed permission baru Sprint 3.2 ke role `INVENTORY_MGR`, `HO_MANAGER`, dan `BRANCH_MGR`.

### Fase 2: Backend Core (Real ATP, Reservations + Ticker Worker, Transfers & In-Transit)
- [x] Perbarui perhitungan `GET /api/v1/inventory/stocks` untuk mengembalikan **Real ATP** (`quantity - reserved - quarantined/expired`), rincian `quarantined_expired_qty`, dan endpoint daftar pengunci stok aktif (`GET /api/v1/inventory/reservations`).
- [x] Implementasikan mesin reservasi (`POST /reservations`, `POST /reservations/:id/release`), *lazy auto-release*, dan *background ticker worker* (setiap 5 menit) di Go.
- [x] Implementasikan seluruh state machine **Transfer Antar-Cabang** (`create`, `approve` + reservasi 48 jam, `ship` + FEFO deduction + resi kurir, `receive` + pewarisan batch & pencatatan barang rusak `WASTE`, `cancel`).

### Fase 3: Backend Lanjutan (Stock Opname, Adjustments, Valuation, Landed Cost, Serials, Delta Sync)
- [x] Implementasikan endpoint **Stock Opname** (`create` dengan snapshot frozen, `update items`, `submit` otomatis menjadi `RECONCILED` atau draf `stock_adjustments`).
- [x] Implementasikan endpoint **Berita Acara Penyesuaian** (`create`, `post` dengan permission `inventory:opname:approve` yang atomik memperbarui `batch_stocks`, `product_stocks`, `valuation_layers`, dan audit log).
- [x] Implementasikan mesin **Valuasi (`FIFO` & `Moving Average`)** yang terintegrasi ke seluruh mutasi masuk/keluar, serta endpoint **Landed Cost** (`POST /cost-adjustments`).
- [x] Implementasikan CRUD **Nomor Seri & Garansi** dan endpoint **Idempotent Delta Sync** (`POST /inventory/sync/deltas`).
- [x] Verifikasi `go build ./... && go vet ./...` serta seluruh unit/integration test lulus 100%.

### Fase 4: Seeder Data Demo Sprint 3.2
- [x] Perbarui/tambahkan skrip seed idempoten untuk:
  - 1 reservasi aktif pada `ING-FILLER-HA` untuk menguji tampilan Real ATP & stok terkunci.
  - 2 dokumen transfer antar-cabang (1 berstatus `APPROVED`, 1 berstatus `IN_TRANSIT` lengkap dengan kurir & nomor resi).
  - 1 sesi *Stock Opname* berstatus `DIFFERENCE_FOUND` beserta draf penyesuaiannya.
  - Lapisan valuasi awal (`valuation_layers`) dan 3 nomor seri perangkat kecantikan (`item_serial_numbers`).

### Fase 5: Frontend Implementation (`DESIGN.md` Compliant)
- [x] **Upgrade `/inventory/stocks`:** Tampilkan **Real ATP** pada kolom *Tersedia*, indikator klikable **`N [Unit] Terkunci`** & **`M [Unit] Karantina/ED`**, serta modal rincian pengunci stok & tombol *Lepas Kunci*.
- [x] **Halaman Baru `/inventory/transfers`:** KPI cards, grid filter 12-kolom, modal pengajuan transfer (`DebouncedItemSelect` + `UnitInput`), drawer detail & aksi approval, input kurir/resi pengiriman, serta form verifikasi penerimaan baik vs rusak.
- [x] **Halaman Baru `/inventory/opname`:** Tab *Sesi Stock Opname* & *Berita Acara Penyesuaian*, kertas kerja hitung fisik dengan selisih kuantitas & nilai Rupiah otomatis, serta tombol *Setujui & Posting Penyesuaian*.
- [x] **Halaman Baru `/inventory/valuation`:** KPI nilai aset persediaan, tabel valuasi dengan ekspansi rincian lapisan harga (`FIFO`/`Moving Average`), dan modal *Catat Landed Cost*.
- [x] **Upgrade `/inventory/batches`:** Tab **Nomor Seri & Garansi** untuk registrasi dan pembaruan status nomor seri perangkat.
- [x] Daftarkan seluruh rute dan menu sidebar baru sesuai RBAC, lalu pastikan `npm run -s build` lulus tanpa error.

### Fase 6: Playwright E2E Testing & Dokumentasi
- [ ] Tambahkan skenario E2E di `frontend/e2e/inventory-module.spec.ts` yang menguji:
  1. **Real ATP & Reservasi:** Verifikasi angka *Tersedia* berkurang saat ada stok terkunci/karantina, klik indikator terkunci menampilkan rincian dokumen pengunci, dan *Lepas Kunci* memulihkan *Tersedia*.
  2. **Transfer Antar-Cabang End-to-End:** Buat pengajuan transfer → Setujui (stok terkunci) → Kirim dengan kurir & resi (`IN_TRANSIT`, stok cabang asal terpotong FEFO) → Terima di cabang tujuan dengan sebagian barang rusak (`COMPLETED`, batch & ED terwarisi di cabang tujuan, barang rusak tercatat `WASTE`).
  3. **Stock Opname & Penyesuaian:** Buat sesi opname → input selisih fisik → submit (`DIFFERENCE_FOUND`) → Setujui & Posting penyesuaian → saldo stok & kartu stok terbarui.
  4. **Valuasi & Landed Cost:** Catat *Landed Cost* ongkos kirim dan verifikasi nilai aset persediaan & HPP per unit meningkat.
  5. **Nomor Seri & Garansi:** Registrasi nomor seri baru dan ubah statusnya.
- [ ] Buat dokumentasi teknis `docs/modules/INVENTORY_SPRINT_3_2.md`, perbarui `./MEMORY.md` dan `./CONTEXT.md` (tetap <= 80 baris).