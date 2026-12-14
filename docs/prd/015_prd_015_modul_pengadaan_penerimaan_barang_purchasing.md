# PRD-015 — Modul Pengadaan & Penerimaan Barang (`purchasing` · Sprint 3.2)

| Atribut Dokumen | Keterangan | 
| ----- | ----- | 
| **Kode & Versi** | `PRD-015` · Versi 1.2 (Final Blueprint + MVP Phasing, KPI & Filter) | 
| **Modul & Skema** | `purchasing` (Sub-Sprint 3.2) + penyelarasan atribut fisik `master` | 
| **Acuan Induk** | `PRD-014` (Master PRD Sprint 3 — Supply Chain & Medical Waste) | 
| **Ketergantungan Hulu** | `master` (42 tabel, PK `INT`) & `inventory` (Sprint 3.1/3.2, PK `UUID`) | 
| **Ketergantungan Hilir** | `delivery` (Sprint 3.3), `waste` (Sprint 3.4), dan modul Finance / Account Payable | 

## 1. Ringkasan Eksekutif & Tujuan Bisnis

Modul **`purchasing`** mengelola seluruh siklus pengadaan barang dagang ritel (`PRODUCT`) maupun bahan baku serta alat medis habis pakai (`INGREDIENT`) untuk seluruh cabang **Glory Clinic** dan entitas perusahaan (`master.companies`). Modul ini menutup celah hulu rantai pasok dengan menghubungkan kebutuhan cabang ke pemasok resmi (`master.vendors`), memastikan setiap penerimaan barang mencetak nomor batch, tanggal kedaluwarsa, nomor seri, dan lapisan harga pokok penjualan (HPP) aktual di modul **`inventory`**, serta mengontrol tagihan pemasok melalui **Three-Way Matching** dan **Nota Debit (Retur Pembelian)**.

### Masalah Bisnis yang Diselesaikan

1. **Pengadaan Terkendali Multi-Cabang & Multi-PT:** Cabang dapat mengajukan permintaan barang (*Purchase Request*) dengan alur persetujuan berjenjang 2 tingkat, sementara tim pengadaan pusat tetap dapat menerbitkan *Purchase Order* langsung untuk kebutuhan mendesak atau pengadaan rutin tanpa terhambat birokrasi.

2. **Integritas Batch, Kedaluwarsa & HPP Aktual:** Setiap *Goods Receipt* yang diposting otomatis mengonversi satuan beli (mis. `Box` / `Carton`) ke satuan dasar (`Vial` / `Pcs`), membuat batch FEFO di `inventory.item_batches`, menambah saldo cabang, mencatat lapisan valuasi FIFO/Moving Average, serta membebankan ongkos kirim pembelian menggunakan **4 metode alokasi** (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`).

3. **Pencegahan Pembayaran Tagihan Tidak Sesuai:** Sistem membandingkan kuantitas, harga satuan, dan pajak antara **Purchase Order**, **Goods Receipt**, dan **Vendor Bill** (*Three-Way Matching*) sebelum faktur dinyatakan siap bayar.

4. **Akuntabilitas Retur Barang Rusak / Tidak Sesuai:** Barang yang ditolak saat inspeksi atau ditemukan cacat setelah diterima dapat dikembalikan ke pemasok melalui **Nota Debit (*Debit Note*)** yang otomatis memotong saldo stok batch dan mengurangi nilai utang pada faktur terkait.

## 2. Strategi Pemecahan MVP (*Minimum Viable Product* · 3 Fase Bertahap)

Agar implementasi oleh *coding agent* tetap terkendali, bebas dari konteks berlebih, dan setiap tahap dapat langsung diuji secara menyeluruh (`go test`, `npm run build`, dan Playwright E2E), pengiriman modul `purchasing` dibagi menjadi **3 fase MVP** yang berurutan:

### 2.1 Ringkasan Fase MVP

| Fase MVP | Ruang Lingkup Fungsional | Keluaran Terukur (*Deliverable*) | Status Target |
| :--- | :--- | :--- | :--- |
| **MVP-1: Fondasi Skema, PR, PO & Penerimaan Barang (GRN)** | • Migrasi SQL penuh (`purchasing` 11 tabel + penyelarasan `master`).<br>• Alur **Purchase Request** (Buat, Submit, Approval 2 Level, Tolak).<br>• Alur **Purchase Order** (Konversi dari PR maupun PO Langsung, Approval).<br>• Alur **Goods Receipt (GRN)** dengan QC (terima vs tolak), cetak batch FEFO otomatis, lapisan valuasi HPP, dan **alokasi ongkos kirim 4 metode** (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`) + pratinjau UI. | Siklus inti pengadaan dari permintaan cabang hingga barang masuk ke stok cabang dan HPP terhitung presisi sudah berjalan penuh. | **✅ SELESAI (MVP-1)** |
| **MVP-2: Faktur Pemasok (*Vendor Bill*) & *Three-Way Matching*** | • Pencatatan **Vendor Bill** (faktur supplier, jatuh tempo, pajak, ongkir).<br>• Mesin evaluasi otomatis **Three-Way Matching** (membandingkan kuantitas, harga satuan, dan pajak antara PO vs GRN vs Bill).<br>• Alur verifikasi ulang (`rematch`) dan persetujuan pengecualian (`force-approve` dengan catatan wajib). | Departemen Finance dapat memvalidasi tagihan pemasok terhadap fisik barang yang benar-benar lolos QC sebelum pembayaran dilakukan. | **Prioritas 2 (Finance Control)** |
| **MVP-3: Retur Pembelian (*Debit Note*) & Audit Pengadaan Lengkap** | • Pembuatan dan penerbitan **Debit Note** atas barang rusak, salah kirim, atau kedaluwarsa.<br>• Pemotongan stok batch (`PURCHASE_RETURN`) secara atomik saat diterbitkan (`ISSUED_TO_VENDOR`) dan pemotongan saldo utang faktur saat disetujui vendor (`ACCEPTED_BY_VENDOR`).<br>• Halaman **Audit Pengadaan** (`/purchasing/audit-logs`) dengan identitas dokumen & batch di kartu audit. | Siklus pengadaan tertutup 100% termasuk penanganan barang retur dan jejak audit lintas dokumen. | **Prioritas 3 (Closure & Audit)** |

### 2.2 Kriteria Kelulusan Setiap Fase MVP

* **Gerbang MVP-1:** Pengguna dapat membuat PR → menyetujui Level 1 & 2 → mengonversi ke PO (dan membuat PO langsung) → menyetujui PO → mencatat dan memposting GRN dengan nomor batch, tanggal kedaluwarsa, serta ongkos kirim metode `Massa / Berat` → batch baru dan kenaikan HPP langsung muncul di halaman `/inventory/batches` dan `/inventory/valuation`.
* **Gerbang MVP-2:** Pengguna dapat mencatat faktur vendor dari PO yang sudah diterima → sistem otomatis menandai `Sesuai (Three-Way Match)` bila kuantitas dan harga cocok, atau `Selisih Ditemukan` bila berbeda → Manajer Finance dapat menyetujui paksa (`FORCE_APPROVED`) dengan catatan selisih.
* **Gerbang MVP-3:** Pengguna dapat menerbitkan Nota Debit retur pembelian → saldo batch dan saldo stok cabang berkurang otomatis → tagihan vendor terkait terpotong sebesar nilai retur → seluruh riwayat tercatat di `/purchasing/audit-logs` tanpa underscore maupun UUID mentah.

## 3. Standar Arsitektur & Konvensi Wajib

Seluruh implementasi database, backend Go, dan frontend React/TypeScript pada modul `purchasing` wajib mematuhi aturan berikut:

1. **Pola Hybrid ID:**

   * Seluruh referensi ke tabel `master.*` (`users`, `departments`, `outlets`, `companies`, `products`, `ingredients`, `units`, `vendors`, `couriers`) bertipe **`INT`**.

   * Seluruh primary key dokumen operasional di `purchasing.*` bertipe **`UUID`** (`DEFAULT gen_random_uuid()`).

   * Tabel audit `purchasing.purchasing_audit_logs` bertipe **`BIGINT GENERATED ALWAYS AS IDENTITY`**.

2. **Dukungan Dual-Item (`PRODUCT` & `INGREDIENT`):**

   * Setiap baris item pada *Purchase Request*, *Purchase Order*, *Goods Receipt*, dan *Debit Note* wajib memiliki `item_type` (`'PRODUCT'` atau `'INGREDIENT'`), `product_id INT`, dan `ingredient_id INT` dengan *check constraint* eksklusif.

3. **Presisi Aritmatika Keuangan & Kuantitas:**

   * Seluruh kolom kuantitas, berat, volume, harga satuan, diskon, pajak, dan subtotal di PostgreSQL wajib memakai **`NUMERIC(18,4)`** dan diproses di Go menggunakan **`shopspring/decimal`** (dilarang menggunakan `float64` untuk kalkulasi uang/kuantitas).

   * Kolom *generated* pada skema `inventory` (`available_quantity`, `variance_qty`, `variance_value`) **tidak boleh** ditulis dalam perintah `INSERT` maupun `UPDATE`.

4. **Standar Penamaan Tanpa Singkatan (*Self-Documenting*):**

   * **Database:** Dilarang menyingkat nama tabel, kolom, maupun constraint (gunakan `purchase_requests`, `purchase_request_items`, `purchase_orders`, `purchase_order_items`, `goods_receipts`, `goods_receipt_items`, `vendor_bill_number`, `subtotal_amount`, `volume_cubic_centimeter` — hindari `pr_`, `po_`, `grn_`, `qty_`, `cbm`, `cogs`).

   * **File Kode:** Dilarang menamai file Go atau TypeScript berdasarkan nomor sprint (`sprint32_*`). Seluruh file wajib dinamai sesuai domain fiturnya (`purchase_request_*`, `purchase_order_*`, `goods_receipt_*`, `vendor_bill_*`, `three_way_match_*`, `debit_note_*`).

5. **Standar Antarmuka Pengguna (`DESIGN.md`):**

   * Bahasa Indonesia baku; **0 karakter underscore (`_`)**, **0 UUID mentah**, dan **0 dump JSON** tampil di layar.

   * Setiap halaman workspace wajib menginisialisasi filter cabang langsung dari cabang aktif pada render pertama (`useState<number | ''>(() => activeOutletId ?? '')`) serta menyinkronkannya lewat `useEffect` saat `activeOutletId` berubah.

## 4. Alur Kerja & State Machine

### 4.1 Alur Integrasi End-to-End Pengadaan

```mermaid
flowchart LR
    PR["1. Purchase Request\n(Cabang / Departemen)"] -->|Approval 2 Level| PO["2. Purchase Order\n(Ke Vendor Resmi)"]
    DIRECT["Input PO Langsung\n(Procurement Pusat)"] --> PO
    PO -->|Kirim ke Pemasok| GRN["3. Goods Receipt (GRN)\n(QC Fisik, Batch, ED & Ongkir)"]
    GRN -->|Posting Atomik DBTX| INV["4. Modul Inventory\n(Batch FEFO, Saldo, Valuasi & Serial)"]
    PO --> BILL["5. Vendor Bill\n(Faktur Pemasok)"]
    GRN --> TWM["6. Three-Way Matching\n(PO vs GRN vs Faktur)"]
    BILL --> TWM
    GRN -->|Barang Rusak / Salah| DN["7. Debit Note\n(Retur Stok & Potong Utang)"]
    DN -->|Posting Atomik DBTX| INV
```

### 4.2 Siklus Status Dokumen (*State Machine*)

```mermaid
stateDiagram-v2
    state "Purchase Request" as PR {
        [*] --> PR_DRAFT : Simpan Draf
        PR_DRAFT --> PR_SUBMITTED : Ajukan Persetujuan
        PR_SUBMITTED --> PR_APPROVED : Lolos Approval Level 1 & 2
        PR_SUBMITTED --> PR_REJECTED : Ditolak
        PR_APPROVED --> PR_PARTIALLY_ORDERED : Sebagian Dikonversi ke PO
        PR_PARTIALLY_ORDERED --> PR_ORDERED : Seluruh Item Dikonversi ke PO
        PR_APPROVED --> PR_ORDERED : Seluruh Item Dikonversi ke PO
        PR_DRAFT --> PR_CANCELLED : Batalkan
        PR_SUBMITTED --> PR_CANCELLED : Batalkan
    }

    state "Purchase Order" as PO {
        [*] --> PO_DRAFT : Buat PO
        PO_DRAFT --> PO_SUBMITTED : Ajukan PO
        PO_SUBMITTED --> PO_APPROVED : Setujui PO
        PO_APPROVED --> PO_PARTIALLY_RECEIVED : GRN Parsial Diposting
        PO_PARTIALLY_RECEIVED --> PO_RECEIVED : Seluruh Qty PO Diterima
        PO_APPROVED --> PO_RECEIVED : GRN Penuh Diposting
        PO_RECEIVED --> PO_CLOSED : Tagihan & Retur Selesai
        PO_DRAFT --> PO_CANCELLED : Batalkan
        PO_SUBMITTED --> PO_CANCELLED : Batalkan
    }

    state "Goods Receipt (GRN)" as GRN {
        [*] --> GRN_DRAFT : Buat Draf Penerimaan
        GRN_DRAFT --> GRN_RECEIVED : Posting GRN (Update Stok & HPP)
        GRN_RECEIVED --> GRN_INSPECTED : Verifikasi QC Selesai
        GRN_RECEIVED --> GRN_RETURNED_PARTIAL : Sebagian Diretur via Debit Note
        GRN_DRAFT --> GRN_CANCELLED : Batalkan Draf
    }
```

## 5. User Stories & Kriteria Penerimaan (*Acceptance Criteria*)

### Epic 1: Permintaan Pembelian (*Purchase Request* & Approval 2 Level — MVP-1)

* **`US-PUR-01` — Pengajuan Permintaan Pembelian Cabang:** Sebagai Kepala Cabang atau Staf Gudang, saya ingin membuat *Purchase Request* (`DRAFT` → `SUBMITTED`) yang memuat produk ritel maupun bahan baku klinis, satuan permintaan, cabang tujuan, PT penanggung biaya (`buyer_company_id`), tingkat urgensi, dan tanggal kebutuhan agar pengadaan cabang terdokumentasi resmi.

  * *Kriteria Penerimaan:* Nomor dokumen otomatis berformat `PR-YYYYMM-XXXX`; item dapat dicari dengan `DebouncedItemSelect` untuk jenis `Produk` maupun `Bahan Baku`; pengajuan tidak dapat dikirim jika daftar item kosong.

* **`US-PUR-02` — Persetujuan Berjenjang 2 Level:** Sebagai Kepala Departemen / Regional Manager (Level 1) dan Manajer Pusat / Procurement Manager (Level 2), saya ingin meninjau, menyetujui, atau menolak *Purchase Request* beserta alasan penolakan agar pengeluaran pengadaan terkontrol sesuai struktur perusahaan.

  * *Kriteria Penerimaan:* Persetujuan Level 1 mencatat `approval_level_1_by_user_id` dan `approval_level_1_at`; status berubah menjadi `APPROVED` setelah Level 2 menyetujui; penolakan pada level mana pun mewajibkan `rejection_reason` dan mengubah status menjadi `REJECTED`.

* **`US-PUR-03` — Pelacakan Sisa Kuantitas PR:** Sebagai Staf Procurement, saya ingin melihat berapa kuantitas pada setiap baris PR yang sudah dikonversi menjadi PO (`quantity_ordered`) dibandingkan `quantity_requested` sehingga satu PR dapat dipecah ke beberapa vendor/PO tanpa duplikasi pesanan.

### Epic 2: Pesanan Pembelian (*Purchase Order* — MVP-1)

* **`US-PUR-04` — Pembuatan PO dari PR maupun PO Langsung:** Sebagai Staf Procurement, saya ingin membuat *Purchase Order* baik dengan menarik item dari satu/beberapa *Purchase Request* berstatus `APPROVED` / `PARTIALLY_ORDERED`, maupun membuat PO langsung (tanpa PR) untuk vendor terpilih (`master.vendors`).

  * *Kriteria Penerimaan:* Mendukung harga satuan, diskon per baris, tarif pajak per baris (mis. PPN `11%`), mata uang, syarat pembayaran (`payment_terms`), dan alokasi `buyer_company_id` per baris item; kalkulasi `tax_amount`, `subtotal_amount`, dan `total_amount` dihitung presisi dengan `shopspring/decimal`.

* **`US-PUR-05` — Persetujuan & Penerbitan PO:** Sebagai Procurement Manager, saya ingin menyetujui PO (`SUBMITTED` → `APPROVED`) agar PO siap dikirim ke vendor dan dapat dijadikan dasar penerimaan fisik di gudang cabang.

  * *Kriteria Penerimaan:* PO yang sudah `APPROVED` mengunci perubahan harga dan kuantitas item; jika PO berasal dari PR, status PR otomatis diperbarui ke `PARTIALLY_ORDERED` atau `ORDERED`.

### Epic 3: Penerimaan Barang (*Goods Receipt*), Cetak Batch & Alokasi Ongkir 4 Metode (MVP-1)

* **`US-PUR-06` — Pencatatan Penerimaan Fisik & Kontrol Kualitas (QC):** Sebagai Staf Gudang Cabang, saya ingin mencatat *Goods Receipt* berdasarkan PO berstatus `APPROVED` atau `PARTIALLY_RECEIVED` dengan mengisi `quantity_received`, `quantity_accepted` (lolos QC), `quantity_rejected` (rusak/cacat), nomor batch pemasok, dan tanggal kedaluwarsa (`expiry_date`).

  * *Kriteria Penerimaan:* Sistem memvalidasi `quantity_accepted + quantity_rejected == quantity_received` dan menolak `quantity_rejected > 0` jika `rejection_reason` kosong.

* **`US-PUR-07` — Sinkronisasi Atomik ke Modul `inventory` saat Posting GRN:** Sebagai Sistem ERP, saat GRN diposting (`POST /goods-receipts/:id/post`), saya harus memperbarui seluruh catatan persediaan dalam satu transaksi database atomik (`DBTX`):

  * Mengonversi `quantity_accepted` dari satuan beli PO (`unit_id`) ke satuan dasar item menggunakan `inventory.item_uom_conversions`.

  * Membuat atau memperbarui baris di `inventory.item_batches` (berdasarkan `item_type`, item ID, `batch_number`, dan `expiry_date`).

  * Menambah saldo cabang di `inventory.batch_stocks` (`quantity` maupun `initial_quantity`) dan `inventory.product_stocks` (`quantity`).

  * Mencatat buku besar mutasi stok di `inventory.stock_movements` (`movement_type = 'PURCHASE_RECEIPT'`, `reference_type = 'GOODS_RECEIPT'`).

  * Membuat lapisan valuasi baru di `inventory.valuation_layers` dengan `unit_cost` dalam satuan dasar.

  * Meregistrasikan nomor seri perangkat medis (bila diisi untuk item perangkat) ke `inventory.item_serial_numbers` berstatus `IN_STOCK`.

  * Memperbarui `quantity_received` pada `purchase_order_items` dan mengubah status PO menjadi `PARTIALLY_RECEIVED` atau `RECEIVED`.

* **`US-PUR-08` — Alokasi Ongkos Kirim Pembelian (4 Metode):** Sebagai Staf Gudang / Procurement, ketika mencatat ongkos kirim pembelian (`shipping_cost > 0` dengan `shipping_cost_paid_by` bernilai `'BUYER'` atau `'SHARED'`), saya ingin memilih metode pembagian biaya (`Per Volume`, `Massa / Berat`, `Kuantitas`, atau `Valuasi`) dan melihat pratinjau pembagian HPP per item sebelum posting.

  * *Kriteria Penerimaan:* Jika metode `BY_VOLUME` atau `BY_WEIGHT` dipilih namun ada item diterima yang `volume_cubic_centimeter == 0` atau `weight_gram == 0`, sistem menampilkan peringatan dan memblokir posting (atau meminta kelengkapan atribut fisik master item); hasil alokasi dicatat ke `inventory.cost_adjustments` (`adjustment_type = 'FREIGHT'`, `source_document_type = 'GOODS_RECEIPT'`) dan menaikkan `unit_cost` lapisan valuasi yang baru dibuat.

### Epic 4: Faktur Pemasok (*Vendor Bill*) & *Three-Way Matching* (MVP-2)

* **`US-PUR-09` — Pencatatan Faktur Pemasok (*Vendor Bill*):** Sebagai Staf Finance / Accounting, saya ingin mencatat faktur tagihan dari vendor (`vendor_invoice_number`, `bill_date`, `due_date`, `subtotal_amount`, `tax_amount`, `shipping_fee_amount`, `total_amount`) yang terhubung ke `purchase_order_id`.

* **`US-PUR-10` — Eksekusi *Three-Way Matching* Otomatis:** Sebagai Staf Finance, saat faktur pemasok disimpan atau diverifikasi ulang terhadap PO dan GRN yang sudah diposting, sistem secara otomatis mengevaluasi 3 parameter:

  1. `is_quantity_matched`: Total kuantitas tertagih sama dengan total `quantity_accepted` pada GRN terkait.

  2. `is_price_matched`: Harga satuan dan diskon pada faktur sesuai dengan `purchase_order_items`.

  3. `is_tax_matched`: Nilai pajak sesuai perhitungan PO/GRN.

  * *Kriteria Penerimaan:* Jika ketiga flag bernilai `true`, `match_status` otomatis menjadi `MATCHED`; jika ada selisih, sistem menghitung `price_variance_amount` dan `quantity_variance`, menetapkan status `DISCREPANCY`, dan hanya Finance Manager yang memiliki izin `purchasing:bill:force_approve` yang dapat melakukan `FORCE_APPROVED` dengan catatan wajib (`discrepancy_notes`).

### Epic 5: Nota Debit / Retur Pembelian (*Debit Note* — MVP-3)

* **`US-PUR-11` — Pengajuan & Penerbitan Retur Pembelian:** Sebagai Kepala Gudang / Procurement, saya ingin membuat *Debit Note* atas barang yang rusak, salah kirim, kelebihan tagih, atau kedaluwarsa yang merujuk ke `goods_receipt_id` dan/atau `vendor_bill_id`.

  * *Kriteria Penerimaan:* Saat *Debit Note* diterbitkan (`ISSUED_TO_VENDOR`) untuk retur fisik barang, sistem dalam satu transaksi atomik mengurangi saldo `batch_stocks` dan `product_stocks`, mengonsumsi `valuation_layers` terkait, serta menulis mutasi `PURCHASE_RETURN` di `inventory.stock_movements`. Saat disetujui vendor (`ACCEPTED_BY_VENDOR`), sistem mencatat pengurangan saldo utang pada `vendor_bills` terkait.

## 6. Model Data & DDL Skema `purchasing` (PostgreSQL 15+)

### 6.1 Entity-Relationship Diagram

```mermaid
erDiagram
    master_users ||--o{ purchase_requests : "mengajukan & menyetujui"
    master_departments ||--o{ purchase_requests : "departemen peminta"
    master_outlets ||--o{ purchase_requests : "cabang tujuan"
    master_companies ||--o{ purchase_requests : "PT pembeli"
    purchase_requests ||--o{ purchase_request_items : "memiliki baris"

    purchase_requests ||--o{ purchase_orders : "dikonversi ke"
    master_vendors ||--o{ purchase_orders : "pemasok"
    purchase_orders ||--o{ purchase_order_items : "memiliki baris"
    purchase_request_items ||--o{ purchase_order_items : "realisasi item"

    purchase_orders ||--o{ goods_receipts : "diterima via"
    master_couriers ||--o{ goods_receipts : "ekspedisi"
    goods_receipts ||--o{ goods_receipt_items : "rincian fisik & QC"
    purchase_order_items ||--o{ goods_receipt_items : "penerimaan item"
    inventory_item_batches ||--o{ goods_receipt_items : "batch terbentuk"

    purchase_orders ||--o{ vendor_bills : "ditagih via"
    vendor_bills ||--|| three_way_matches : "diverifikasi 3 arah"
    goods_receipts ||--o{ three_way_matches : "pembanding fisik"

    master_vendors ||--o{ debit_notes : "retur ke vendor"
    goods_receipts ||--o{ debit_notes : "asal penerimaan"
    vendor_bills ||--o{ debit_notes : "potong faktur"
    debit_notes ||--o{ debit_note_items : "rincian retur"
```

### 6.2 Migrasi SQL Lengkap (Idempoten & Standar Penamaan Penuh)

```sql
-- =============================================================================
-- MIGRASI MODUL PURCHASING (SPRINT 3.2) — GLORY CLINIC ERP
-- PostgreSQL 15+ | Hybrid ID (master.* = INT, transaksi = UUID, audit = BIGINT)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS purchasing;

-- -----------------------------------------------------------------------------
-- 0. PENYELARASAN MASTER DATA (DIMENSI FISIK ITEM & DETAIL KURIR)
-- -----------------------------------------------------------------------------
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

-- -----------------------------------------------------------------------------
-- 1. PURCHASE REQUESTS (Header Permintaan Pembelian)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS purchasing.purchase_requests (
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
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    approved_by_user_id INT REFERENCES master.users(id),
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

    received_by_user_id INT NOT NULL REFERENCES master.users(id),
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

    created_by_user_id INT NOT NULL REFERENCES master.users(id),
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
    verified_by_user_id INT REFERENCES master.users(id),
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
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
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
    actor_user_id INT REFERENCES master.users(id),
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
```

## 7. Aturan Logika Bisnis & Integrasi Atomik (`DBTX`)

### 7.1 Rumus Konversi Satuan & HPP Dasar saat Posting GRN

1. **Konversi ke Satuan Dasar:** Jika item dipesan dalam satuan kemasan (`Box`, 1 `Box` = `10 Vial`), maka `base_quantity_accepted = quantity_accepted × conversion_factor` (diambil dari `inventory.item_uom_conversions`).

2. **HPP Satuan Dasar (`base_unit_cost`):**

   $$
   \text{Base Unit Cost} = \frac{(\text{Unit Price} - \text{Unit Discount}) \times \text{Exchange Rate}}{\text{Conversion Factor}}
   $$

   *(Catatan: PPN yang dapat dikreditkan tidak dimasukkan ke HPP kecuali entitas non-PKP; biaya pengiriman dimasukkan terpisah melalui alokasi Landed Cost di bawah).*

### 7.2 Mesin Alokasi Ongkos Kirim 4 Metode pada GRN

Apabila `shipping_cost > 0` dan `shipping_cost_paid_by` bernilai `'BUYER'` atau `'SHARED'`, sistem menghitung bobot $W_i$ untuk setiap baris barang yang `base_quantity_accepted > 0`:

* **`BY_VOLUME`:** $W_i = \text{base\_quantity\_accepted}_i \times \text{volume\_cubic\_centimeter}_i$

* **`BY_WEIGHT`:** $W_i = \text{base\_quantity\_accepted}_i \times \text{weight\_gram}_i$

* **`BY_QUANTITY`:** $W_i = \text{base\_quantity\_accepted}_i$

* **`BY_VALUE`:** $W_i = \text{base\_quantity\_accepted}_i \times \text{base\_unit\_cost}_i$

Alokasi rupiah untuk baris ke-$i$ adalah $\text{Allocated}_i = \text{round}\left(\text{ShippingCost} \times \frac{W_i}{\sum W_k}, 4\right)$, dengan selisih pembulatan dimasukkan ke baris terakhir agar $\sum \text{Allocated}_i = \text{ShippingCost}$ tepat hingga 4 desimal. Setiap baris kemudian menyisipkan catatan ke `inventory.cost_adjustments` (`adjustment_type = 'FREIGHT'`, `source_document_type = 'GOODS_RECEIPT'`, `source_document_id = goods_receipt.id`) dan menaikkan `unit_cost` pada `inventory.valuation_layers` sebesar $\frac{\text{Allocated}_i}{\text{base\_quantity\_accepted}_i}$.

## 8. Kontrak REST API (`/api/v1/purchasing/...`) & Matriks RBAC

Seluruh endpoint daftar (`GET`) wajib mendukung parameter standar: `outlet_id`, `status`, `date_from`, `date_to`, `search`, `sort_by`, `sort_dir` (`asc` | `desc`), `page`, dan `limit`, serta mengembalikan objek `summary` untuk KPI card yang terfilter sesuai klausa `WHERE` yang sama dengan daftar.

| Domain | Method & Endpoint | Permission | Keterangan Utama | 
| ----- | ----- | ----- | ----- | 
| **Opsi & Master** | `GET /purchasing/options` | `purchasing:request:read` | Daftar vendor, perusahaan (PT), departemen, cabang, kurir, dan satuan. | 
| **Purchase Request** | `GET /purchasing/requests`, `GET /purchasing/requests/:id` | `purchasing:request:read` | Daftar & detail PR beserta sisa kuantitas yang belum di-PO dan `summary`. | 
| **Purchase Request** | `POST /purchasing/requests`, `PUT /purchasing/requests/:id` | `purchasing:request:create` | Buat / ubah draf PR (`DRAFT`). | 
| **Purchase Request** | `POST /purchasing/requests/:id/submit` | `purchasing:request:create` | Ajukan PR (`DRAFT` → `SUBMITTED`). | 
| **Purchase Request** | `POST /purchasing/requests/:id/approve-level-1` | `purchasing:request:approve_l1` | Persetujuan Level 1. | 
| **Purchase Request** | `POST /purchasing/requests/:id/approve-level-2` | `purchasing:request:approve_l2` | Persetujuan Level 2 (`APPROVED`). | 
| **Purchase Request** | `POST /purchasing/requests/:id/reject`, `.../cancel` | `purchasing:request:approve_l1` | Tolak (wajib `rejection_reason`) atau batalkan PR. | 
| **Purchase Order** | `GET /purchasing/orders`, `GET /purchasing/orders/:id` | `purchasing:order:read` | Daftar & detail PO, riwayat GRN, status faktur terkait, dan `summary`. | 
| **Purchase Order** | `POST /purchasing/orders`, `PUT /purchasing/orders/:id` | `purchasing:order:create` | Buat PO langsung atau konversi dari 1/beberapa PR `APPROVED`. | 
| **Purchase Order** | `POST /purchasing/orders/:id/submit` | `purchasing:order:create` | Ajukan PO (`DRAFT` → `SUBMITTED`). | 
| **Purchase Order** | `POST /purchasing/orders/:id/approve` | `purchasing:order:approve` | Setujui PO (`APPROVED`). | 
| **Purchase Order** | `POST /purchasing/orders/:id/cancel`, `.../close` | `purchasing:order:approve` | Batalkan atau tutup PO. | 
| **Goods Receipt** | `GET /purchasing/receipts`, `GET /purchasing/receipts/:id` | `purchasing:receipt:read` | Daftar & detail penerimaan barang, alokasi landed cost, dan `summary`. | 
| **Goods Receipt** | `POST /purchasing/receipts` | `purchasing:receipt:create` | Simpan draf penerimaan dari PO `APPROVED` / `PARTIALLY_RECEIVED`. | 
| **Goods Receipt** | `POST /purchasing/receipts/:id/post` | `purchasing:receipt:post` | **Posting atomik:** cetak batch, tambah stok, lapis valuasi, & ongkir 4 metode. | 
| **Vendor Bill** | `GET /purchasing/bills`, `GET /purchasing/bills/:id` | `purchasing:bill:read` | Daftar & detail faktur pemasok, hasil Three-Way Matching, dan `summary`. | 
| **Vendor Bill** | `POST /purchasing/bills` | `purchasing:bill:create` | Catat faktur vendor & jalankan evaluasi Three-Way Matching otomatis. | 
| **Vendor Bill** | `POST /purchasing/bills/:id/rematch` | `purchasing:bill:create` | Evaluasi ulang pencocokan setelah GRN susulan diposting. | 
| **Vendor Bill** | `POST /purchasing/bills/:id/force-approve` | `purchasing:bill:force_approve` | Setujui paksa faktur berstatus `DISCREPANCY` (wajib catatan selisih). | 
| **Debit Note** | `GET /purchasing/returns`, `GET /purchasing/returns/:id` | `purchasing:return:read` | Daftar & detail Nota Debit / Retur Pembelian dan `summary`. | 
| **Debit Note** | `POST /purchasing/returns` | `purchasing:return:create` | Buat draf retur pembelian atas barang GRN / batch tertentu. | 
| **Debit Note** | `POST /purchasing/returns/:id/issue` | `purchasing:return:approve` | Terbitkan ke vendor (`ISSUED_TO_VENDOR`) & potong stok batch atomik. | 
| **Debit Note** | `POST /purchasing/returns/:id/accept` | `purchasing:return:approve` | Konfirmasi persetujuan vendor (`ACCEPTED_BY_VENDOR`) & potong utang bill. | 
| **Audit Log** | `GET /purchasing/audit-logs` | `purchasing:audit:read` | Jejak audit pengadaan dengan `document_number`, `batch_number`, `summary`, dan diff. | 

### Matriks Hak Akses (RBAC)

| Role | Purchase Request | Purchase Order | Goods Receipt | Vendor Bill & 3-Way Match | Debit Note | 
| ----- | ----- | ----- | ----- | ----- | ----- | 
| `SUPER_ADMIN` / `HO_MANAGER` | Semua | Semua | Semua | Semua | Semua | 
| `PROCUREMENT_MGR` | Baca + Approve L2 | Semua | Baca | Baca | Semua | 
| `FINANCE_MGR` | Baca | Baca + Approve | Baca | Semua (`force_approve`) | Baca + Accept | 
| `APOTEKER` / `INVENTORY_MGR` | Buat + Approve L1 | Baca | Buat + Post | Baca | Buat + Issue | 
| `BRANCH_MGR` | Buat + Approve L1 | Baca | Buat + Post | Baca | Buat | 

## 9. Spesifikasi Antarmuka, KPI Summary Cards & Filter per Halaman

### 9.1 Struktur File Domain-Based (Tanpa Prefiks Sprint)

* **Backend (`backend/internal/modules/purchasing/`):**
  * `domain/`: `purchase_request.go`, `purchase_order.go`, `goods_receipt.go`, `vendor_bill.go`, `three_way_match.go`, `debit_note.go`, `audit_log.go`.
  * `repository/`: `purchase_request_repository.go`, `purchase_order_repository.go`, `goods_receipt_repository.go`, `vendor_bill_repository.go`, `debit_note_repository.go`, `audit_log_repository.go`.
  * `service/`: `purchase_request_service.go`, `purchase_order_service.go`, `goods_receipt_service.go` (termasuk kalkulator alokasi 4 metode), `vendor_bill_service.go` (termasuk mesin Three-Way Matching), `debit_note_service.go`, `purchasing_integration_test.go`.
  * `handler/`: `purchase_request_handler.go`, `purchase_order_handler.go`, `goods_receipt_handler.go`, `vendor_bill_handler.go`, `debit_note_handler.go`, `audit_log_handler.go`, `routes.go`.
* **Frontend (`frontend/src/modules/purchasing/`):**
  * `types.ts`, `api.ts`, `format.ts`
  * `PurchaseRequestsPage.tsx` (`/purchasing/requests`)
  * `PurchaseOrdersPage.tsx` (`/purchasing/orders`)
  * `GoodsReceiptsPage.tsx` (`/purchasing/receipts`)
  * `VendorBillsPage.tsx` (`/purchasing/bills`)
  * `DebitNotesPage.tsx` (`/purchasing/returns`)
  * `PurchasingAuditLogsPage.tsx` (`/purchasing/audit-logs`)

### 9.2 Spesifikasi Detail KPI Summary Cards (`StatCard`)

Seluruh `StatCard` di bawah wajib dihitung oleh backend pada blok SQL yang menggunakan klausa `WHERE` yang sama dengan tabel daftar (termasuk `outlet_id`, rentang tanggal, status, dan pencarian) serta otomatis mengikuti perubahan `activeOutletId` di header:

| Halaman | Card 1 (`primary`) | Card 2 (`warning` / `info`) | Card 3 (`danger` / `warning`) | Card 4 (`success` / `neutral`) |
| :--- | :--- | :--- | :--- | :--- |
| **`/purchasing/requests`** | **Total Permintaan (PR)**<br>Jumlah seluruh dokumen PR sesuai filter aktif. | **Menunggu Persetujuan**<br>Jumlah PR berstatus `SUBMITTED` (menunggu L1 atau L2). | **Urgensi Tinggi / Darurat**<br>Jumlah PR aktif berlabel `URGENT` atau `EMERGENCY`. | **Siap Dijadikan PO**<br>Jumlah PR berstatus `APPROVED` atau `PARTIALLY_ORDERED`. |
| **`/purchasing/orders`** | **Total Pesanan (PO)**<br>Jumlah seluruh PO sesuai filter aktif. | **Menunggu Persetujuan**<br>Jumlah PO berstatus `SUBMITTED`. | **Menunggu Penerimaan**<br>Jumlah PO berstatus `APPROVED` atau `PARTIALLY_RECEIVED`. | **Total Nilai Pesanan**<br>Akumulasi Rupiah `total_amount` PO (non-`CANCELLED`). |
| **`/purchasing/receipts`** | **Total Penerimaan (GRN)**<br>Jumlah seluruh dokumen GRN sesuai filter aktif. | **Draf Belum Diposting**<br>Jumlah GRN berstatus `DRAFT` yang belum masuk stok. | **Ada Barang Ditolak QC**<br>Jumlah GRN dengan total `quantity_rejected > 0`. | **Total Ongkos Kirim**<br>Akumulasi Rupiah `shipping_cost` yang dialokasikan ke HPP. |
| **`/purchasing/bills`** | **Total Faktur Vendor**<br>Jumlah seluruh dokumen faktur sesuai filter aktif. | **Belum Lunas (`UNPAID`)**<br>Jumlah faktur dengan status `UNPAID` atau `PARTIALLY_PAID`. | **Selisih 3-Way Match**<br>Jumlah faktur dengan status pencocokan `DISCREPANCY`. | **Total Tagihan Aktif**<br>Akumulasi Rupiah `total_amount - credited_amount`. |
| **`/purchasing/returns`** | **Total Nota Debit**<br>Jumlah seluruh dokumen retur pembelian sesuai filter. | **Menunggu Konfirmasi Vendor**<br>Jumlah retur berstatus `ISSUED_TO_VENDOR`. | **Total Nilai Retur**<br>Akumulasi Rupiah `total_amount` retur aktif. | **Sudah Potong Tagihan**<br>Jumlah retur berstatus `ACCEPTED_BY_VENDOR` / `REFUNDED`. |
| **`/purchasing/audit-logs`** | **Total Catatan Audit**<br>Jumlah total jejak audit sesuai filter aktif. | **Aktor pada Halaman Ini**<br>Jumlah pengguna unik yang tercatat pada halaman aktif. | **Aksi Penolakan / Pembatalan**<br>Jumlah log `REJECTED`, `CANCELLED`, `FORCE_APPROVED`. | **Dokumen Terverifikasi**<br>Jumlah log `APPROVED`, `POSTED`, `MATCHED`. |

### 9.3 Matriks Grid Filter 12-Kolom & Whitelist Kolom *Sorting*

Setiap halaman wajib menyediakan tombol **Reset Filter** yang mengembalikan `outlet_id` ke `activeOutletId ?? ''`, mengosongkan filter dropdown/tanggal/pencarian, dan mereset halaman ke `1`.

| Halaman | Komponen Filter (Grid `lg:grid-cols-12`) | Whitelist Kolom *Sorting* (`sort_by`) |
| :--- | :--- | :--- |
| **`/purchasing/requests`** | • Cabang Tujuan (`outlet_id`, 3 col)<br>• Departemen (`department_id`, 2 col)<br>• Urgensi (`urgency`, 2 col)<br>• Status (`status`, 2 col)<br>• Dari Tanggal (`date_from`, 2 col) & Sampai Tanggal (`date_to`, 2 col)<br>• Cari Nomor PR / Peminta / Catatan (`search` 300ms, 5 col) + Reset Filter | `purchase_request_number`, `created_at`, `expected_delivery_date`, `department_name`, `outlet_name`, `urgency`, `status` |
| **`/purchasing/orders`** | • Cabang Tujuan (`outlet_id`, 3 col)<br>• Pemasok (`vendor_id`, 3 col)<br>• PT Pembeli (`buyer_company_id`, 2 col)<br>• Status (`status`, 2 col)<br>• Dari Tanggal (`date_from`, 2 col) & Sampai Tanggal (`date_to`, 2 col)<br>• Cari Nomor PO / Pemasok / Nomor PR (`search` 300ms, 5 col) + Reset Filter | `purchase_order_number`, `created_at`, `expected_delivery_date`, `vendor_name`, `outlet_name`, `total_amount`, `status` |
| **`/purchasing/receipts`** | • Cabang Penerima (`outlet_id`, 3 col)<br>• Pemasok (`vendor_id`, 3 col)<br>• Metode Alokasi Ongkir (`cost_allocation_method`, 2 col)<br>• Status (`status`, 2 col)<br>• Dari Tanggal (`date_from`, 2 col) & Sampai Tanggal (`date_to`, 2 col)<br>• Cari Nomor GRN / PO / Resi / Batch (`search` 300ms, 5 col) + Reset Filter | `goods_receipt_number`, `received_at`, `purchase_order_number`, `vendor_name`, `outlet_name`, `shipping_cost`, `status` |
| **`/purchasing/bills`** | • Pemasok (`vendor_id`, 3 col)<br>• PT Pembayar (`buyer_company_id`, 2 col)<br>• Status Bayar (`payment_status`, 2 col)<br>• Status 3-Way Match (`match_status`, 2 col)<br>• Dari Tanggal (`date_from`, 2 col) & Sampai Tanggal (`date_to`, 2 col)<br>• Cari Nomor Bill / Faktur Vendor / PO (`search` 300ms, 5 col) + Reset Filter | `vendor_bill_number`, `bill_date`, `due_date`, `vendor_name`, `total_amount`, `payment_status`, `match_status` |
| **`/purchasing/returns`** | • Cabang (`outlet_id`, 3 col)<br>• Pemasok (`vendor_id`, 3 col)<br>• Alasan Retur (`return_reason`, 2 col)<br>• Status (`status`, 2 col)<br>• Dari Tanggal (`date_from`, 2 col) & Sampai Tanggal (`date_to`, 2 col)<br>• Cari Nomor Nota Debit / GRN / Batch (`search` 300ms, 5 col) + Reset Filter | `debit_note_number`, `created_at`, `vendor_name`, `outlet_name`, `return_reason`, `total_amount`, `status` |
| **`/purchasing/audit-logs`** | • Cabang (`outlet_id`, 3 col)<br>• Entitas Dokumen (`entity_type`, 3 col)<br>• Jenis Aksi (`action`, 3 col)<br>• Cari Dokumen / Batch / Item / Pelaku (`search` 300ms, 3 col)<br>• Dari Tanggal (`date_from`, 3 col) & Sampai Tanggal (`date_to`, 3 col) + Buka/Tutup Semua & Reset Filter | `created_at` (urut kronologis terbaru dengan ekspansi tabel perbandingan *Sebelum → Sesudah*) |

### 9.4 Pratinjau Alokasi Ongkir pada Modal Goods Receipt

Saat staf gudang mengisi `Biaya Ongkos Kirim (Rp) > 0` dan memilih dropdown `Metode Pembagian Biaya` (`Per Volume`, `Massa / Berat`, `Kuantitas`, atau `Valuasi`), tabel pratinjau di bawah form langsung menghitung dan menampilkan: **Nama Item**, **Satuan Dasar & Qty Lolos QC**, **Bobot Dasar (Volume / Berat / Qty / Nilai)**, **Persentase Porsi (%)**, **Alokasi Ongkir (Rp)**, serta **Estimasi Kenaikan HPP per Satuan Dasar (Rp)** sebelum tombol **Posting Penerimaan** ditekan.

## 10. Rencana Pengujian & Kriteria Selesai (*Definition of Done*)

1. **Verifikasi Backend Go:**
   * `go build ./... && go vet ./...` lulus tanpa peringatan.
   * `go test -v ./internal/modules/purchasing/...` mencakup seluruh gerbang MVP-1 hingga MVP-3: konversi PR → PO parsial, posting GRN multi-satuan (`Box` → `Vial`) yang membentuk batch & lapisan valuasi baru di `inventory`, kalkulasi alokasi ongkos kirim 4 metode (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`) dengan pembulatan sen presisi, *Three-Way Matching* (`MATCHED` vs `DISCREPANCY` + `FORCE_APPROVED`), serta posting *Debit Note* yang memotong stok dan tagihan secara atomik.
2. **Verifikasi Frontend & Playwright E2E (`frontend/e2e/purchasing-module.spec.ts`):**
   * `npm run -s build` lulus dengan 0 error TypeScript.
   * Pengujian E2E end-to-end mencakup alur penuh MVP-1, MVP-2, dan MVP-3: Buat PR → Approve L1 & L2 → Konversi ke PO → Approve PO → Posting GRN dengan nomor batch, tanggal ED, dan ongkos kirim metode `Massa / Berat` → verifikasi batch & HPP baru muncul di `/inventory/batches` dan `/inventory/valuation` → Catat Vendor Bill & verifikasi status `Sesuai (Three-Way Match)` → Buat & terbitkan *Debit Note* retur barang rusak → verifikasi saldo batch berkurang, 4 KPI card + filter 12-kolom + sorting bekerja di semua halaman, dan kartu audit menampilkan badge **Dokumen** & **Batch** tanpa underscore/UUID mentah.

## 11. Status Implementasi & Checklist Penyempurnaan UI/UX

**Status keseluruhan: ✅ SELESAI** — diverifikasi 12 Desember 2026. Dokumentasi rinci: `docs/modules/purchasing_module_implementation.md`.

- [x] Migrasi & seeder idempoten untuk 11 tabel `purchasing` + permission `purchasing:*` + data demo lintas status.
- [x] Backend PR (2 tingkat persetujuan, dual item `PRODUCT`/`INGREDIENT`, anti-backdate), PO (langsung & konversi), GRN (QC, batch, ED, nomor seri, alokasi ongkir 4 metode), Vendor Bill + Three-Way Matching, Debit Note, dan Audit Logs.
- [x] Posting GRN & retur atomik ke `inventory` (`item_batches`, `batch_stocks`, `product_stocks`, `stock_movements`, `valuation_layers`) dalam satu `DBTX`.
- [x] Endpoint `POST /purchasing/receipts/:id/cancel` untuk pembatalan draf GRN beserta audit.
- [x] Modal detail bersih tanpa kartu atribut: `MetaList` 2/4 kolom, badge status inline di judul, total finansial pada `<tfoot>`, header/footer sticky, `max-w-5xl` untuk perbandingan **Pesanan PO / Penerimaan GRN / Faktur Vendor / Selisih**.
- [x] `ConfirmActionModal` untuk seluruh aksi krusial (PR, PO, GRN, Faktur, Nota Debit) dengan penjelasan dampak dan alasan/catatan wajib pada tolak, batal, serta force-approve.
- [x] `ToastNotification` melayang kanan atas, pesan sukses/gagal Bahasa Indonesia, auto-dismiss **2.500 ms**, tombol tutup manual; banner statis aksi dihapus.
- [x] Tombol **Ubah** PR mengambil detail `GET /purchasing/requests/:id` terlebih dahulu sehingga `items[]`, label item, satuan, dan kuantitas terisi benar.
- [x] Larangan tanggal perlu tiba mundur: `min` tanggal lokal + pesan *"Tanggal perlu tiba tidak boleh lebih awal dari hari ini."* di frontend; backend menolak dengan `400` dan pesan setara.
- [x] KPI `summary` sinkron filter + cabang aktif, grid filter 12 kolom dengan `date_from`/`date_to` dan **Reset Filter**, sorting server-side whitelist + `aria-sort`.
- [x] Zero underscore, zero UUID mentah, dan zero dump JSON pada tabel, modal, serta audit logs.
- [x] `go build ./...`, `go vet ./...`, dan `go test -v ./internal/modules/purchasing/...` PASS.
- [x] `npm run -s build` PASS tanpa error TypeScript.
- [x] `npx playwright test e2e/purchasing-module.spec.ts` **5/5 PASS** (termasuk ubah item PR, anti-backdate, konfirmasi aksi, dan toast 2,5 detik).