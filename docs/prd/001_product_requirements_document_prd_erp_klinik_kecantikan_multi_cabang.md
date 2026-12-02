# Product Requirements Document (PRD)

## Sistem ERP & Operasional Klinik Kecantikan Multi-Cabang (AestheticCare ERP)

| Metadata Dokumen | Detail | 
| ----- | ----- | 
| **Versi Dokumen** | 1.0 (Baseline MVP) | 
| **Target Arsitektur** | Modular Monolith (Go Echo + PostgreSQL + React TypeScript) | 
| **Model Bisnis** | Multi-Cabang (Head Office & Branch Operations) | 
| **Standar Rekayasa** | ACID Transactions, Idempotency, Strict Decimal Arithmetic, RBAC | 

## 1. Latar Belakang & Tujuan Sistem

Bisnis klinik kecantikan memiliki karakteristik operasional yang kompleks dibandingkan ritel biasa:

1. **Layanan Berbasis Janji Temu & Sumber Daya:** Penjadwalan (*booking*) harus mengunci slot dokter/terapis serta ruangan perawatan secara bersamaan agar tidak terjadi *double-booking*.

2. **Sistem Paket / Prepaid (Deposit Treatment):** Pasien sering membeli paket perawatan di muka (misalnya paket 5x *Laser Rejuvenation*) yang saldo sesinya dikurangi secara bertahap setiap kedatangan, serta dapat digunakan lintas cabang (*cross-branch redemption*).

3. **Konsumsi Bahan Habis Pakai (BOM / Consumables):** Satu tindakan perawatan otomatis memotong stok obat/serum/bahan habis pakai di gudang cabang terkait.

4. **Kontrol Terpusat Multi-Cabang:** Kantor pusat (*Head Office*) membutuhkan visibilitas penuh atas pembelian (*Purchasing*), perpindahan stok antar cabang, dan konsolidasi penjualan (*Sales*), sementara operasional cabang tetap terisolasi hak aksesnya.

## 2. Peran Pengguna & Hak Akses (Multi-Branch RBAC)

Sistem memisahkan hak akses berdasarkan **Peran (Role)** dan **Cakupan Cabang (Branch Scope)**:

1. **Super Admin / Head Office (HO) Manager:** Akses penuh ke seluruh cabang, master data global, persetujuan *Purchase Order* (PO) bernilai besar, dan laporan konsolidasi.

2. **Branch Manager (Kepala Cabang):** Mengelola operasional harian, persetujuan PO cabang, stok opname, dan laporan penjualan khusus cabangnya sendiri.

3. **Front Office / Kasir (FO):** Mengelola pendaftaran pasien, pembuatan *booking*, penjualan paket *prepaid*, serta transaksi *Point of Sales* (POS/Billing).

4. **Dokter / Terapis:** Melihat jadwal tindakan harian, mengisi rekam medis/catatan tindakan (*treatment notes*), dan mengonfirmasi pemakaian bahan habis pakai.

5. **Inventory / Purchasing Staff:** Mengelola penerimaan barang (*Goods Receipt*), permintaan pembelian (*Purchase Request*), dan mutasi stok antar cabang.

## 3. Ruang Lingkup Fitur Utama (Core Modules)

### 3.1 Modul Master Data (Global & Branch-Level)

* **Manajemen Cabang (Branches):** Kode cabang, nama, alamat, jam operasional, dan status aktif.

* **Master Pasien (CRM):** Data demografi pasien, riwayat alergi/kontraindikasi, nomor rekam medis unik nasional (lintas cabang), dan saldo *prepaid* aktif.

* **Master SDM & Jadwal Praktik:** Data Dokter, Terapis, dan jadwal *shift* per cabang.

* **Master Layanan & Produk (Catalog):**

  * **Jasa / Treatment:** Nama perawatan, durasi (menit), harga dasar, komisi dokter/terapis, dan **Bill of Materials (BOM)** (daftar bahan habis pakai yang otomatis terpotong saat tindakan selesai).

  * **Produk Ritel (Skincare):** Produk fisik yang dijual langsung ke pasien.

  * **Bahan Habis Pakai (Consumables):** Obat injeksi, serum, kapas, jarum, dll. (memiliki pelacakan nomor *Batch* dan tanggal kedaluwarsa / *Expired Date*).

* **Master Paket Prepaid:** Definisi bundling perawatan atau saldo deposit (contoh: *Paket 5x Facial Glow* atau *Deposit Rp 5.000.000*) beserta masa berlaku paket.

### 3.2 Modul Booking & Appointment

* **Penjadwalan Multi-Resource:** Pembuatan janji temu berdasarkan cabang, tanggal, jam, dokter/terapis, dan ruang tindakan (*treatment room*).

* **Deteksi Bentrok Otomatis (*Conflict Prevention*):** Validasi tingkat database agar satu dokter atau satu ruangan tidak dapat dipesan pada rentang waktu yang tumpang tindih.

* **Siklus Status Booking:** `BOOKED` $\rightarrow$ `CONFIRMED` $\rightarrow$ `CHECKED_IN` $\rightarrow$ `IN_TREATMENT` $\rightarrow$ `COMPLETED` / `CANCELLED` / `NO_SHOW`.

* **Deposit Booking (Opsional):** Pembuatan tagihan uang muka (*down payment*) untuk mengunci jadwal dokter spesialis.

### 3.3 Modul Prepaid & Package Management (Ledger System)

* **Pembelian Paket / Deposit:** Pasien membeli paket di cabang A; sistem mencatat saldo hak perawatan/deposit pada akun pasien.

* **Redemption (Pemakaian Paket):** Pasien melakukan tindakan di cabang A atau cabang B (lintas cabang); sistem memotong kuota sesi/saldo dan mencatat histori pemakaian secara *immutable* (ledger).

* **Pembagian Pendapatan Antar Cabang (*Inter-Branch Settlement*):** Mencatat cabang penjual paket vs cabang pelaksana tindakan untuk kebutuhan rekonsiliasi keuangan.

* **Manajemen Kedaluwarsa (*Expiration*):** Penandaan otomatis paket yang melewati batas masa berlaku.

### 3.4 Modul Inventory (Multi-Warehouse & Batch Tracking)

* **Stok Per Cabang:** Setiap cabang memiliki gudang utama (*Main Store*) dan gudang ruang tindakan (*Clinic Room Stock*).

* **Pelacakan Batch & FEFO (*First-Expired, First-Out*):** Wajib untuk produk medis/skincare agar sistem merekomendasikan stok yang paling mendekati tanggal kedaluwarsa terlebih dahulu.

* **Auto-Deduction via Treatment:** Saat status booking berubah menjadi `COMPLETED`, stok bahan habis pakai sesuai BOM tindakan otomatis berkurang.

* **Transfer Stok Antar Cabang (*Stock Transfer*):** Alur `REQUEST` $\rightarrow$ `IN_TRANSIT` $\rightarrow$ `RECEIVED` untuk pengiriman barang dari Gudang Pusat ke Cabang.

* **Stock Opname:** Penyesuaian fisik stok dengan pencatatan selisih (*variance*) dan persetujuan Kepala Cabang.

### 3.5 Modul Purchasing (Procurement)

* **Purchase Request (PR):** Pengajuan kebutuhan barang oleh staf cabang saat stok menyentuh batas minimum (*reorder point*).

* **Purchase Order (PO):** Pembuatan pesanan ke *Supplier* (bisa diterbitkan oleh cabang atau dikonsolidasikan oleh Head Office).

* **Goods Receipt Note (GRN):** Penerimaan barang fisik dari supplier dengan wajib input nomor *Batch* dan *Expired Date*, yang otomatis menambah saldo stok gudang cabang.

### 3.6 Modul Sales & Billing (POS)

* **Unified Checkout (Kasir Terpadu):** Dalam satu struk transaksi (*Invoice*), kasir dapat menggabungkan:

  1. Tindakan *walk-in* / dari hasil *Booking* selesai.

  2. Pembelian produk ritel (*skincare*).

  3. Pembelian paket *prepaid* baru.

  4. *Redemption* (pemotongan) paket *prepaid* yang sudah dimiliki pasien (nilai tagihan Rp 0 untuk item paket).

* **Split Payment:** Mendukung kombinasi pembayaran dalam satu invoice (misal: sebagian potong saldo *Prepaid Deposit*, sisanya QRIS / Kartu Kredit / Tunai).

* **Perhitungan Komisi Otomatis:** Menghitung komisi dokter, terapis, dan *sales/front office* berdasarkan item yang terjual/dikerjakan.

* **Void & Refund Terkontrol:** Pembatalan invoice yang sudah terbayar memerlukan otorisasi Branch Manager dan otomatis mengembalikan stok produk serta saldo *prepaid* pasien.

## 4. Kebutuhan Non-Fungsional (Standar Fintech / Enterprise)

1. **Data Isolation (Multi-Tenancy by Branch):** Query pada level operasional cabang wajib memfilter `branch_id` berdasarkan klaim JWT pengguna agar staf cabang A tidak bisa mengakses data cabang B.

2. **Idempotency pada Transaksi Kritis:** Endpoint `POST /sales/invoices`, `POST /prepaid/redeem`, dan `POST /inventory/grn` wajib mendukung header `X-Idempotency-Key` untuk mencegah duplikasi transaksi akibat gangguan jaringan.

3. **Concurrency Control:**

   * Penggunaan *Pessimistic Locking* (`SELECT ... FOR UPDATE`) saat pemotongan stok gudang dan pemotongan saldo *prepaid*.

   * Pencegahan *double-booking* jadwal dokter menggunakan *database exclusion constraint* atau penguncian transaksi pada slot waktu.

4. **Presisi Finansial:** Seluruh perhitungan harga, diskon, pajak (PPN), komisi, dan saldo *prepaid* menggunakan `NUMERIC(19,4)` di PostgreSQL dan `shopspring/decimal` di Go.

5. **Audit Trail:** Mencatat log perubahan pada setiap transaksi pembayaran, pembatalan (*void*), dan penyesuaian stok (*stock opname*).

## 5. Rencana Pengembangan Per Sprint (Agile Roadmap)

Asumsi durasi **1 Sprint = 2 Minggu**. Pengembangan dibagi menjadi **6 Sprint (12 Minggu)** hingga sistem siap digunakan secara menyeluruh.

### Sprint 1: Fondasi Arsitektur, IAM & Master Data Inti

**Tujuan:** Membangun kerangka aplikasi multi-cabang, autentikasi aman, dan pengelolaan master data dasar.

* **Backend (Go + Echo):**

  * Setup migrasi database PostgreSQL dasar (`branches`, `users`, `roles`, `user_branch_access`, `audit_logs`).

  * Implementasi Autentikasi JWT (Access & Refresh Token) + *Middleware* RBAC & validasi akses `branch_id`.

  * CRUD API Master Cabang, Master Pengguna/SDM (Dokter & Terapis beserta jadwal *shift*), dan Master Pasien.

* **Frontend (React + TypeScript):**

  * Setup *Layout* Dashboard Enterprise, halaman Login, dan *Branch Switcher* (untuk user dengan akses multi-cabang).

  * Halaman manajemen Master Cabang, Master SDM, dan Registrasi Pasien.

* **Definition of Done (DoD):** User cabang A login dan hanya dapat melihat data cabang A; Head Office dapat berpindah antar cabang.

### Sprint 2: Master Katalog, Inventory Dasar & Purchasing

**Tujuan:** Menyiapkan katalog layanan/produk serta alur pengadaan barang agar stok gudang terisi secara sah.

* **Backend (Go + Echo):**

  * Skema database & API Master Katalog (`services`, `products`, `service_boms`), Master Supplier, dan Gudang (`warehouses`, `inventory_batches`).

  * Alur Purchasing: API `Purchase Request (PR)` $\rightarrow$ `Purchase Order (PO)` $\rightarrow$ `Goods Receipt Note (GRN)` dengan pencatatan *Batch* & *Expired Date*.

  * Implementasi *Idempotency Key* pada endpoint penerimaan barang (GRN).

* **Frontend (React + TypeScript):**

  * Halaman Master Layanan (termasuk form penyusunan komposisi bahan/BOM) dan Master Produk.

  * Halaman alur Purchasing (Buat PR/PO, Approval PO, dan form Penerimaan Barang/GRN).

  * Halaman Kartu Stok (*Stock Card*) per cabang & peringatan barang mendekati *Expired Date*.

* **DoD:** Penerimaan barang (GRN) otomatis menambah saldo stok per *batch* di cabang tujuan dan tercatat di kartu stok.

### Sprint 3: Sistem Booking & Manajemen Jadwal Klinik

**Tujuan:** Mengelola reservasi pasien dengan validasi ketersediaan dokter dan ruangan secara akurat.

* **Backend (Go + Echo):**

  * Skema database & API `treatment_rooms` dan `appointments`.

  * Algoritma pengecekan slot kosong (*availability checker*) berdasarkan *shift* dokter, durasi tindakan, dan ketersediaan ruangan.

  * Pencegahan *race condition* saat dua kasir memesan slot dokter yang sama di waktu bersamaan.

  * Endpoint perubahan status booking (`CHECKED_IN` hingga `COMPLETED`).

* **Frontend (React + TypeScript):**

  * Tampilan Kalender Jadwal Harian/Mingguan per dokter dan ruangan.

  * Modal pembuatan *Booking* cepat dengan pencarian pasien dan validasi jadwal real-time.

* **DoD:** Sistem menolak pembuatan booking yang bentrok jadwal dokter/ruangan pada milidetik yang sama.

### Sprint 4: Modul Prepaid & Package Ledger

**Tujuan:** Membangun sistem dompet paket perawatan/deposit pasien yang mendukung pemakaian lintas cabang.

* **Backend (Go + Echo):**

  * Skema database berbasis *Ledger* (`prepaid_packages`, `patient_prepaid_balances`, `prepaid_ledger_transactions`).

  * API pembelian paket perawatan dan pengecekan saldo paket aktif milik pasien.

  * Logika *Redemption* (pemotongan kuota/saldo) dengan *row-level locking* (`FOR UPDATE`) serta pencatatan cabang asal penjual vs cabang pelaksana.

* **Frontend (React + TypeScript):**

  * Halaman Master Paket Prepaid & Promo Bundling.

  * Tab "Saldo & Paket Aktif" pada profil detail pasien beserta riwayat pemakaian lintas cabang.

* **DoD:** Saldo paket pasien tidak pernah minus meski di-redeem bersamaan, dan mutasi lintas cabang tercatat rapi.

### Sprint 5: Modul Sales, POS Billing & Integrasi Lintas Modul

**Tujuan:** Menyatukan seluruh alur operasional (Booking, Prepaid, Inventory) ke dalam transaksi kasir (*Point of Sales*).

* **Backend (Go + Echo):**

  * Skema database `sales_invoices`, `sales_invoice_items`, `invoice_payments`, dan `staff_commissions`.

  * Transaksi ACID terpadu saat *Checkout* Kasir:

    1. Melunasi tagihan tindakan dari *Booking* + produk ritel + paket *prepaid* baru.

    2. Memotong saldo paket jika menggunakan *Prepaid Redemption*.

    3. Memotong stok produk ritel & bahan habis pakai (BOM tindakan) menggunakan metode FEFO.

    4. Menghitung dan menyimpan komisi dokter/terapis.

  * Implementasi fitur *Split Payment* dan mekanisme *Void Invoice* (pengembalian stok & saldo prepaid otomatis).

* **Frontend (React + TypeScript):**

  * Antarmuka Kasir (POS) yang menarik data otomatis dari antrean *Booking* berstatus `COMPLETED`.

  * Fitur *Split Payment* dan cetak struk/invoice PDF.

* **DoD:** Satu transaksi kasir memproses pembayaran, memotong stok FEFO, memotong saldo prepaid, dan mencatat komisi dalam satu transaksi atomik.

### Sprint 6: Mutasi Stok Antar Cabang, Stock Opname & Laporan Konsolidasi

**Tujuan:** Melengkapi fitur kontrol operasional tingkat lanjut dan pelaporan manajemen pusat.

* **Backend (Go + Echo):**

  * API Transfer Stok Antar Cabang (`REQUEST` $\rightarrow$ `SHIPPED` $\rightarrow$ `RECEIVED`) dan `Stock Opname` beserta alur persetujuannya.

  * Endpoint Laporan Manajerial & Konsolidasi Multi-Cabang:

    * Laporan Omzet Harian/Bulanan per cabang & metode pembayaran.

    * Laporan Rekonsiliasi *Inter-Branch Prepaid* (hutang-piutang internal antar cabang akibat pemakaian paket lintas cabang).

    * Laporan Rekap Komisi Dokter & Terapis.

    * Laporan Valuasi Stok & Peringatan *Low Stock / Near Expiry*.

* **Frontend (React + TypeScript):**

  * Halaman Transfer Stok & Form Stock Opname.

  * Dashboard Analitik Head Office & Branch Manager dengan filter rentang tanggal, cabang, serta fitur ekspor ke Excel/CSV.

* **DoD:** Seluruh alur bisnis end-to-end berjalan stabil, lolos uji beban transaksi konkuren, dan siap untuk *User Acceptance Testing* (UAT).

## 6. Kriteria Penerimaan Utama (UAT Checklist)

* \[ \] **Isolasi Data Cabang:** Staf cabang tidak dapat memanipulasi parameter API untuk melihat atau mengubah transaksi milik cabang lain.

* \[ \] **Anti Double-Booking:** Uji simulasi 5 *request* bersamaan pada jadwal dokter yang sama hanya menghasilkan 1 booking sukses.

* \[ \] **Integritas Stok FEFO:** Penjualan/tindakan otomatis memotong *batch* dengan tanggal kedaluwarsa terdekat terlebih dahulu.

* \[ \] **Integritas Prepaid Lintas Cabang:** Paket yang dibeli di Cabang Jakarta dapat digunakan di Cabang Bandung, dan laporan rekonsiliasi mencatat kewajiban antar cabang secara akurat.

* \[ \] **Rollback Transaksi Gagal:** Jika pada proses *Checkout POS* stok salah satu bahan habis pakai ternyata tidak mencukupi, seluruh proses (pembayaran, pemotongan prepaid, dan komisi) otomatis dibatalkan (*rollback*).