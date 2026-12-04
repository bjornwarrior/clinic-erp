# Product Requirements Document (PRD)
## Sistem ERP & Operasional Klinik Kecantikan Multi-Cabang (AestheticCare ERP)

| Metadata Dokumen | Detail |
| :--- | :--- |
| **Versi Dokumen** | **2.0 (Adjusted Architecture & Roadmap — Post Sprint 1.3)** |
| **Tanggal Pembaruan** | 4 Desember 2026 |
| **Tracking Point Saat Ini** | **Fase 1 (Sprint 1.1 – 1.3) SELESAI ✅ → Masuk ke Sprint 2: Modul HR & Manajemen SDM (`hr`)** |
| **Target Arsitektur** | Modular Monolith (Go Echo + PostgreSQL 15+ + React TypeScript) |
| **Model Bisnis** | Multi-Cabang / Multi-Outlet (`Head Office` & `Branch Operations`) |
| **Standar Rekayasa** | ACID Transactions, Idempotency, Strict Decimal Arithmetic (`NUMERIC(18,4)`), Multi-Outlet RBAC |

---

## Ringkasan Status & Tracking Point Proyek

Dokumen ini merupakan pembaruan dari PRD v1.0 untuk menyelaraskan spesifikasi kebutuhan sistem dengan fondasi arsitektur database (`iam`, `master`, `logs`) yang telah selesai dibangun, sekaligus memprioritaskan **Modul Human Resources (`schema: hr`)** pada Sprint 2 sebelum masuk ke rantai pasok (*Purchasing & Inventory*) dan operasional klinis.

```mermaid
flowchart LR
    classDef done fill:#dcfce7,stroke:#16a34a,stroke-width:2px,color:#14532d;
    classDef active fill:#fef3c7,stroke:#d97706,stroke-width:2px,color:#78350f;
    classDef planned fill:#f1f5f9,stroke:#64748b,stroke-width:1.5px,color:#334155;

    S1["<b>Sprint 1.1 - 1.3 [SELESAI]</b><br/>IAM, Master Data & Catalog<br/>(iam, master, logs)"]:::done
    S2["<b>Sprint 2 [NEXT TARGET]</b><br/>Human Resources & Shift<br/>(schema: hr)"]:::active
    S3["<b>Sprint 3 [PLANNED]</b><br/>Inventory & Purchasing<br/>(inventory, purchasing)"]:::planned
    S4["<b>Sprint 4 [PLANNED]</b><br/>Front-Office & Queue<br/>(schema: frontoffice)"]:::planned
    S5["<b>Sprint 5 [PLANNED]</b><br/>EMR & Auto-BOM<br/>(schema: clinical)"]:::planned
    S6["<b>Sprint 6 [PLANNED]</b><br/>POS Billing & Quota Ledger<br/>(sales, finance)"]:::planned
    S7["<b>Sprint 7 [PLANNED]</b><br/>Commission & Accounting<br/>(accounting, payroll)"]:::planned

    S1 --> S2 --> S3 --> S4 --> S5 --> S6 --> S7
```

| Fase / Sprint | Modul & Schema Database | Status | Keterangan Progress |
| :--- | :--- | :---: | :--- |
| **Sprint 1.1** | Fondasi Arsitektur, Autentikasi JWT & Multi-Outlet RBAC (`iam`) | **SELESAI ✅** | Login, Refresh Token, *Outlet Switcher*, Manajemen Role & Permission dinamis. |
| **Sprint 1.2** | Master Data Inti (`master`: Organization, Parties, Clinical, Finance, Geography) | **SELESAI ✅** | `companies`, `divisions`, `departments`, `outlets`, `rooms`, `devices`, `customers`, `vendors`, `practitioner_specialties`, `medical_icd10`, `consent_templates`, `chart_of_accounts`, `tax_rates`, dll. |
| **Sprint 1.3** | Master Catalog Terpadu & Audit Trail (`master` & `logs`) | **SELESAI ✅** | `products` (Pre-Order), `ingredients`, `treatments` (Service BOM versioning), `administration_fees`, `packages` (3-level shared pool), `memberships` (chained cycles), `catalog_prices` (floor price), serta trigger audit otomatis di `logs`. |
| **Sprint 2** | **Human Resources & Practitioner Scheduling (`hr`)** | **NEXT TARGET 🎯** | **Prioritas aktif:** Master Karyawan, penempatan multi-outlet, legalitas dokter/terapis (STR/SIP), *shift template*, jadwal praktik, cuti/izin, dan absensi. |
| **Sprint 3** | Supply Chain: Inventory & Purchasing (`inventory`, `purchasing`) | **PLANNED** | Stok multi-gudang/outlet, batch & FEFO, *Moving Average HPP* dinamis, PR → PO (dengan approval hierarki HR) → GRN. |
| **Sprint 4** | Front-Office, Appointment & Queue (`frontoffice`) | **PLANNED** | *Multi-resource booking* (jadwal shift HR + `rooms` + `devices`), validasi anti-bentrok, dan papan antrean klinis. |
| **Sprint 5** | Electronic Medical Record & Clinical Execution (`clinical`) | **PLANNED** | Rekam medis (SOAP), *digital informed consent*, eksekusi treatment dengan *auto-deduct* BOM, dan e-resep. |
| **Sprint 6** | Unified POS Billing & Package/Membership Engine (`sales`, `finance`) | **PLANNED** | Kasir terpadu, *split payment*, *bottom price guard*, ledger pemotongan kuota Package & Chained Membership, dan *void/refund*. |
| **Sprint 7** | Commission, Core Accounting & Consolidation (`accounting`, `payroll`) | **PLANNED** | Komisi dokter/terapis/FO otomatis, jurnal *Unearned-to-Earned Revenue*, transfer stok antar outlet, stock opname, dan laporan konsolidasi. |

---

## 1. Latar Belakang & Tujuan Sistem

Bisnis klinik kecantikan memiliki karakteristik operasional yang kompleks dibandingkan ritel biasa:

1. **Keterikatan SDM Medis, Ruangan & Alat:** Penjadwalan (*booking*) harus mengunci slot jadwal praktik dokter/terapis (`hr`), ruangan perawatan (`master.rooms`), dan perangkat medis (`master.devices`) secara bersamaan agar tidak terjadi *double-booking*.
2. **Paket Fleksibel (*Shared Quota Pool*) & Langganan Bersiklus (*Chained Membership*):** Pasien membeli paket berisi wadah kuota gabungan dengan pilihan treatment/produk berbobot (`quota_weight`) maupun program langganan bulanan yang dapat digunakan lintas cabang (*cross-outlet redemption*).
3. **Konsumsi Bahan Habis Pakai Terversi (*Service BOM*):** Satu tindakan perawatan memiliki formularium bahan standar berversi (`bom_version`) yang otomatis memotong stok obat/serum/bahan habis pakai berdasarkan tanggal kedaluwarsa terdekat (*FEFO*) saat tindakan selesai.
4. **Kontrol Terpusat Multi-Outlet:** Kantor pusat (*Head Office*) membutuhkan visibilitas penuh atas persetujuan pembelian (*Purchasing*), perpindahan stok antar cabang, dan konsolidasi keuangan, sementara akses operasional setiap cabang terisolasi ketat berdasarkan `outlet_id`.

---

## 2. Arsitektur Domain & Relasi Lintas Skema

Seluruh modul dibangun di atas arsitektur *Modular Monolith* dengan pemisahan skema PostgreSQL yang tegas agar integritas referensial tetap terjaga tanpa ketergantungan siklik:

```mermaid
erDiagram
    IAM_USERS ||--o| HR_EMPLOYEES : "linked_account"
    MASTER_OUTLETS ||--o{ HR_EMPLOYEES : "home_outlet"
    MASTER_DIVISIONS ||--o{ HR_EMPLOYEES : "division"
    MASTER_DEPARTMENTS ||--o{ HR_EMPLOYEES : "department"
    MASTER_SPECIALTIES ||--o{ HR_EMPLOYEES : "practitioner_specialty"

    HR_EMPLOYEES ||--o{ PURCHASING_DOCS : "approves_PR_PO"
    HR_EMPLOYEES ||--o{ FRONTOFFICE_BOOKINGS : "assigned_practitioner"
    MASTER_OUTLETS ||--o{ INVENTORY_STOCKS : "multi_warehouse_batch"
    MASTER_CATALOG ||--o{ INVENTORY_STOCKS : "products_and_ingredients"

    FRONTOFFICE_BOOKINGS ||--|| CLINICAL_EXECUTIONS : "executes_treatment"
    CLINICAL_EXECUTIONS }o--|| INVENTORY_STOCKS : "auto_deduct_BOM_FEFO"
    CLINICAL_EXECUTIONS ||--|| SALES_INVOICES : "generates_bill_and_extras"
    MASTER_CATALOG ||--o{ SALES_INVOICES : "prices_and_quota_pools"

    SALES_INVOICES ||--o{ ACCOUNTING_JOURNALS : "unearned_and_earned_rev"
    CLINICAL_EXECUTIONS ||--o{ PAYROLL_COMMISSIONS : "practitioner_commission"
```

---

## 3. Peran Pengguna & Hak Akses (Multi-Outlet RBAC)

Sistem memisahkan hak akses berdasarkan **Peran (`iam.roles`)** dan **Cakupan Cabang (`outlet_id` / Global Scope)**:

1. **Super Admin / Head Office (HO) Manager:** Akses penuh ke seluruh outlet, master data global, penetapan harga nasional, persetujuan *Purchase Order* (PO) bernilai besar, dan laporan konsolidasi.
2. **HR & Operations Manager:** Mengelola data kepegawaian, penempatan staf lintas cabang, masa berlaku izin praktik medis (STR/SIP), jadwal *shift*, serta rekapitulasi absensi dan komponen komisi.
3. **Branch Manager (Kepala Cabang):** Mengelola operasional harian, jadwal praktik cabang, persetujuan PR/PO cabang, *stock opname*, otorisasi diskon di bawah *floor price* / pembatalan transaksi (*void*), dan laporan cabang.
4. **Front Office / Kasir (FO):** Mengelola pendaftaran pasien, pembuatan *booking*, penjualan paket & membership, penukaran kuota, serta transaksi *Point of Sales* (POS/Billing).
5. **Dokter / Perawat / Terapis:** Melihat jadwal tindakan harian pribadi, mengisi rekam medis (SOAP) dan *informed consent*, serta mengonfirmasi pemakaian bahan habis pakai (termasuk tambahan *billable extra*).
6. **Inventory / Purchasing Staff:** Mengelola permintaan pembelian (*Purchase Request*), penerimaan barang (*Goods Receipt Note* dengan wajib input *Batch* & *Expired Date*), dan mutasi stok antar outlet.

---

## 4. Ruang Lingkup Fitur Utama (Core Modules)

### 4.1 Modul Master Data Fondasi & Katalog Terpadu (`master` & `logs`) — [SELESAI ✅]

Seluruh entitas master data telah terimplementasi dengan dukungan *audit trail* otomatis pada skema `logs`:

* **Organisasi & Fasilitas:** `companies`, `divisions`, `departments`, `outlets`, `rooms`, dan `devices`.
* **Mitra & Klinis:** `customers`, `customer_groups`, `vendors`, `vendor_categories`, `practitioner_specialties`, `medical_icd10`, dan `consent_templates`.
* **Keuangan & Referensi:** `chart_of_accounts`, `payment_methods`, `payment_gateways`, `banks`, `tax_rates`, `currencies`, `countries`, `regions`, `units`, `unit_conversions`, `catalog_categories`, dan `brands`.
* **Master Catalog Terpadu:**
  * **Products (`master.products`):** Produk ritel, farmasi wajib resep, obat racikan, dan perangkat ritel, dilengkapi konfigurasi *Pre-Order* (`is_preorder`, `preorder_lead_time_days`).
  * **Ingredients (`master.ingredients`):** Bahan baku medis & *consumables* (`INJECTABLE`, `TOPICAL`, `SURGICAL`, `DISPOSABLE`, `RAW_MATERIAL`, `LABORATORY`) dengan pelacakan *batch*, *expiry*, *cold chain*, dan persetujuan dokter.
  * **Treatments & Service BOM (`master.treatments`, `master.treatment_ingredients`):** Tindakan medis dengan durasi (`duration_minutes`), masa berlaku (`validity_months`), formularium bahan standar (`is_mandatory`, `is_billable_extra`), serta kenaikan `bom_version` otomatis setiap kali komposisi diubah.
  * **Administration Fees (`master.administration_fees`):** Biaya konsultasi, *booking fee* (dapat memotong tagihan akhir), registrasi, dan *paid voucher*.
  * **Packages (`master.packages`, `package_benefits`, `package_benefit_items`):** Arsitektur 3-level *Shared Quota Pool* dengan pilihan item berlogika `OR`, bobot kuota (`quota_weight`), dan alokasi harga per kuota.
  * **Memberships (`master.memberships`, `membership_benefits`, `membership_benefit_items`):** Program langganan berdurasi dan bersiklus (`cycle_number`), dukungan akumulasi sisa kuota (*rollover*), dan *grace period*.
  * **Multi-Outlet Pricing (`master.catalog_prices`):** Penetapan harga nasional (`outlet_id = NULL`) dan *override* per cabang dengan proteksi `bottom_price <= regular_price` (tanpa kolom HPP statis karena HPP dihitung dinamis dari transaksi inventori).
  * **Audit Trail (`logs`):** Pencatatan otomatis perubahan harga (`catalog_price_histories`), perubahan komposisi BOM (`treatment_ingredient_histories`), dan perubahan struktur benefit/item (`catalog_structure_histories`).

### 4.2 Modul Human Resources & Manajemen SDM (`hr`) — [PRIORITAS SPRINT 2 🎯]

Menjadi fondasi identitas staf sebelum proses persetujuan pembelian, penjadwalan pasien, dan perhitungan komisi dijalankan:

* **Master Karyawan & Penempatan Multi-Outlet (`hr.employees`, `hr.employee_outlets`):**
  * Nomor Induk Karyawan (NIK), data identitas, status kepegawaian (`PERMANENT`, `CONTRACT`, `PROBATION`, `FREELANCE`), jabatan, relasi ke `master.divisions` dan `master.departments`, serta penautan opsional 1-ke-1 ke akun login `iam.users(id)`.
  * Penugasan outlet utama (*Home Outlet*) dan outlet tambahan untuk dokter/terapis yang praktik keliling antar cabang.
* **Profil Praktisi Medis & Legalitas (`hr.practitioner_profiles`):**
  * Klasifikasi peran klinis (`DOCTOR`, `NURSE`, `BEAUTICIAN`, `PHARMACIST`) yang terhubung ke `master.practitioner_specialties`.
  * Pencatatan nomor dan tanggal kedaluwarsa **STR** (*Surat Tanda Registrasi*) dan **SIP** (*Surat Izin Praktik*) per outlet beserta peringatan otomatis sebelum masa berlaku habis.
* **Manajemen Shift & Jadwal Praktik (`hr.shift_templates`, `hr.employee_schedules`):**
  * Template jam kerja (misal *Shift Pagi 09:00–17:00*, *Shift Siang 13:00–21:00*, *Full Day*).
  * Matriks jadwal praktik harian per karyawan per outlet (`WORK`, `OFF`, `LEAVE`, `TRAINING`) sebagai sumber validasi ketersediaan slot di modul *Booking*.
* **Pengajuan Cuti/Izin & Absensi (`hr.leave_requests`, `hr.attendances`):**
  * Alur pengajuan dan persetujuan cuti/izin yang otomatis memblokir slot jadwal praktik agar pasien tidak bisa *booking* pada tanggal cuti dokter.
  * Pencatatan kehadiran harian (*clock-in* / *clock-out*) per outlet untuk dasar perhitungan tunjangan kehadiran dan produktivitas.

### 4.3 Modul Supply Chain: Inventory & Purchasing (`inventory`, `purchasing`)

* **Purchasing (Pengadaan Barang):**
  * **Purchase Request (PR):** Pengajuan kebutuhan barang oleh staf cabang saat stok menyentuh `min_stock_alert`.
  * **Purchase Order (PO):** Pesanan ke `master.vendors` dengan alur persetujuan berjenjang berdasarkan struktur divisi/jabatan HR dan nominal transaksi.
  * **Goods Receipt Note (GRN):** Penerimaan barang fisik dengan konversi satuan otomatis (`master.unit_conversions`), wajib input `batch_number` dan `expired_date`, serta pembaruan **Moving Average HPP** secara dinamis.
* **Inventory (Multi-Warehouse & Batch FEFO):**
  * Pemisahan gudang per outlet (*Main Store* vs *Clinic Room Stock*).
  * Pelacakan saldo per *batch* dan algoritma rekomendasi **FEFO (*First-Expired, First-Out*)**.
  * Transfer stok antar outlet (`REQUEST` → `IN_TRANSIT` → `RECEIVED`) dan *Stock Opname* dengan persetujuan *Branch Manager*.

### 4.4 Modul Booking & Appointment (`frontoffice`)

* **Penjadwalan Multi-Resource:** Pembuatan janji temu yang mengunci kombinasi `outlet_id`, tanggal/jam (berdasarkan `duration_minutes` di `master.treatments`), jadwal aktif dokter/terapis (`hr.employee_schedules`), ruangan (`master.rooms`), dan alat (`master.devices`).
* **Deteksi Bentrok Otomatis (*Conflict Prevention*):** Validasi tingkat database agar satu praktisi, ruangan, atau alat tidak dapat dipesan pada rentang waktu yang tumpang tindih.
* **Siklus Status Kunjungan:** `BOOKED` → `CONFIRMED` → `CHECKED_IN` → `IN_CONSULTATION` → `IN_TREATMENT` → `WAITING_PAYMENT` → `COMPLETED` / `CANCELLED` / `NO_SHOW`.

### 4.5 Modul EMR & Clinical Execution (`clinical`)

* **Rekam Medis & Informed Consent:** Pencatatan SOAP berstandar `master.medical_icd10`, foto klinis *Before–After*, dan tanda tangan persetujuan tindakan berbasis `master.consent_templates` untuk treatment dengan `requires_consent = true`.
* **Eksekusi Tindakan & Auto-BOM Deduction:** Saat tindakan selesai, sistem menarik formularium aktif (`bom_version` terbaru) dari `master.treatment_ingredients` dan memotong stok batch FEFO. Jika dokter/perawat mencatat pemakaian bahan melebihi standar pada item `is_billable_extra = true`, sistem otomatis meneruskan item tambahan tersebut ke tagihan kasir.
* **E-Prescription:** Peresepan produk dengan flag `requires_prescription = true` atau obat racikan (`COMPOUND_RECIPE`).

### 4.6 Modul Sales, POS Billing & Quota Ledger (`sales`, `finance`)

* **Unified Checkout (Kasir Terpadu):** Dalam satu *Invoice*, kasir menggabungkan tindakan dari antrean klinik, produk ritel, produk *Pre-Order* (mencatat estimasi tanggal tiba dari `preorder_lead_time_days`), pembelian *Package* atau *Membership* baru, pemotongan *Booking Fee* (`is_deductible_on_billing`), serta penukaran (*redemption*) kuota paket/membership.
* **Package & Membership Quota Engine:**
  * Pemotongan saldo kuota pada *Package* maupun siklus aktif *Membership* memperhitungkan `quota_weight` tiap item pilihan dengan penguncian baris (`SELECT ... FOR UPDATE`).
  * Mencatat outlet asal penjual paket vs outlet pelaksana tindakan untuk kebutuhan rekonsiliasi internal antar cabang (*Inter-Outlet Settlement*).
* **Split Payment, Floor Price Guard & Void:** Mendukung kombinasi Tunai, EDC, QRIS, dan *Payment Gateway* (`master.payment_gateways`); memblokir diskon di bawah `bottom_price` tanpa otorisasi manajer; serta mendukung *void/refund* terkontrol yang mengembalikan stok dan saldo kuota.

### 4.7 Modul Komisi, Akuntansi Inti & Laporan Konsolidasi (`accounting`, `payroll`)

* **Perhitungan Komisi Otomatis:** Menghitung komisi dokter, perawat, terapis, dan *Front Office* berdasarkan nilai realisasi tindakan (termasuk perhitungan `allocated_price_per_quota * quota_weight` atau `override_allocated_price` saat *redemption* paket/membership).
* **Auto-Jurnal (`master.chart_of_accounts`):** Mencatat **Pendapatan Diterima di Muka (*Unearned Revenue*)** saat penjualan Package/Membership/Paid Voucher terjadi, dan mengonversinya menjadi **Pendapatan (*Earned Revenue*) + HPP (*COGS*)** saat tindakan benar-benar dieksekusi.
* **Laporan Konsolidasi Multi-Outlet:** Omzet per cabang, rekonsiliasi *inter-outlet redemption*, rekap komisi staf, serta valuasi stok dan peringatan *low stock / near expiry*.

---

## 5. Alur Operasional End-to-End (Clinical to POS & Accounting)

Diagram berikut menggambarkan alur integrasi lintas modul dari jadwal praktik HR hingga penjurnalan otomatis:

```mermaid
sequenceDiagram
    autonumber
    actor Pasien
    participant FO as Front Office (frontoffice)
    participant HR as HR Schedule (hr)
    participant EMR as Clinical & BOM (clinical)
    participant INV as Inventory FEFO (inventory)
    participant POS as Cashier & Quota (sales)
    participant ACC as Accounting & Payroll

    Pasien->>FO: Reservasi Treatment
    FO->>HR: Cek Jadwal Shift & Legalitas STR/SIP Dokter
    HR-->>FO: Slot Tersedia (Dokter + Room + Device)
    FO-->>Pasien: Booking Terkonfirmasi (BOOKED)

    Pasien->>FO: Kedatangan & Check-In
    FO->>EMR: Masuk Antrean Tindakan (IN_TREATMENT)
    EMR->>EMR: Tanda Tangan Consent & Catatan SOAP
    EMR->>INV: Auto-Deduct Bahan Baku sesuai BOM vX (FEFO)
    INV-->>EMR: Stok Terpotong + Cek Billable Extra
    EMR->>POS: Kirim Tindakan & Billable Extra ke Kasir

    Pasien->>POS: Pembayaran / Redeem Kuota Paket & Membership
    POS->>POS: Kunci Baris Kuota (FOR UPDATE) & Hitung Quota Weight
    POS->>ACC: Catat Komisi Praktisi & Jurnal Earned Revenue / COGS
    POS-->>Pasien: Cetak Invoice & Sisa Saldo Kuota
```

---

## 6. Kebutuhan Non-Fungsional (Standar Enterprise)

1. **Data Isolation (Multi-Tenancy by Outlet):** Seluruh query operasional memfilter `outlet_id` berdasarkan klaim JWT dan *Outlet Switcher* pengguna agar staf cabang A tidak dapat mengakses data cabang B.
2. **Idempotency pada Transaksi Kritis:** Endpoint mutasi utama (`POST /sales/invoices`, `POST /sales/redemptions`, `POST /purchasing/grn`, `POST /hr/attendances/clock`) wajib mendukung header `X-Idempotency-Key` untuk mencegah duplikasi transaksi akibat gangguan jaringan.
3. **Concurrency Control:**
   * Penggunaan *Pessimistic Locking* (`SELECT ... FOR UPDATE`) saat pemotongan stok gudang dan pemotongan kuota Package/Membership.
   * Pencegahan *double-booking* jadwal dokter, ruangan, dan alat menggunakan *database exclusion constraint* (`EXCLUDE USING gist`) atau penguncian transaksi slot waktu.
4. **Presisi Finansial & Kuota:** Seluruh nilai moneter, harga, pajak, komisi, dan bobot kuota menggunakan `NUMERIC(18,4)` di PostgreSQL dan `shopspring/decimal` di Go.
5. **Audit Trail Terintegrasi:** Seluruh perubahan harga, struktur katalog, pembatalan transaksi (*void*), dan penyesuaian stok (*stock opname*) tercatat permanen pada skema `logs`.

---

## 7. Rencana Pengembangan Per Sprint (Updated Roadmap)

Asumsi durasi **1 Sprint = 2 Minggu**.

### Sprint 1 (1.1 – 1.3): Fondasi Arsitektur, IAM, Master Data & Master Catalog — [SELESAI ✅]
* **Cakupan Selesai:** Setup modular monolith Go + Echo + React TypeScript, autentikasi JWT & RBAC (`iam`), 30+ tabel Master Data inti (`master`), modul terpadu *Master Catalog* (Products + Pre-Order, Ingredients, Treatments + Service BOM, Admin Fees, 3-level Packages, Chained Memberships, Multi-Outlet Pricing), Full-Page Tabbed Workspaces di frontend, dan trigger audit otomatis di skema `logs`.

### Sprint 2: Modul Human Resources & Manajemen Jadwal Praktik (`hr`) — [AKTIF / NEXT 🎯]
* **Tujuan:** Menyediakan master data kepegawaian, legalitas tenaga medis, serta jadwal *shift* sebagai prasyarat utama alur persetujuan pembelian, *booking* klinik, dan perhitungan komisi.
* **Backend (Go + Echo):**
  * Migrasi database skema `hr`: `employees`, `employee_outlets`, `practitioner_profiles`, `shift_templates`, `employee_schedules`, `leave_requests`, dan `attendances`.
  * Validasi masa berlaku STR/SIP praktisi medis dan deteksi bentrok jadwal *shift* / cuti karyawan.
  * Integrasi penautan opsional antara `hr.employees` dan akun sistem `iam.users`.
* **Frontend (React + TypeScript):**
  * Workspace Manajemen Karyawan (Profil, Penempatan Multi-Outlet, Legalitas STR/SIP).
  * Matriks Roster & Jadwal Shift Mingguan/Bulanan per outlet serta halaman persetujuan cuti/izin.
* **Definition of Done (DoD):** Dokter dan terapis memiliki jadwal *shift* aktif per outlet, peringatan STR/SIP kedaluwarsa berfungsi, dan cuti yang disetujui otomatis memblokir ketersediaan praktik.

### Sprint 3: Supply Chain — Inventory & Purchasing (`inventory`, `purchasing`)
* **Tujuan:** Membangun alur pengadaan barang yang sah, pencatatan *batch/expiry*, dan perhitungan HPP bergerak (*Moving Average*) secara dinamis.
* **Backend & Frontend:**
  * Migrasi `warehouses`, `stock_balances`, `stock_batches`, `stock_movements`, `purchase_requests`, `purchase_orders`, dan `goods_receipts`.
  * Alur PR → Approval PO (menggunakan struktur divisi/jabatan HR) → GRN dengan konversi satuan (`unit_conversions`) dan *Idempotency Key*.
  * Kartu stok per outlet/gudang dan dashboard peringatan *Low Stock* & *Near Expiry*.
* **DoD:** Penerimaan barang (GRN) otomatis menambah saldo stok per *batch*, memperbarui nilai HPP bergerak, dan tercatat di kartu stok.

### Sprint 4: Front-Office, Appointment & Queue Management (`frontoffice`)
* **Tujuan:** Mengelola reservasi pasien dengan validasi ketersediaan jadwal praktik HR, ruangan, dan perangkat medis secara bersamaan.
* **Backend & Frontend:**
  * Migrasi `appointments` dan `clinic_queues`.
  * *Availability Engine* yang membaca `hr.employee_schedules`, `master.rooms`, `master.devices`, dan `master.treatments.duration_minutes` dengan proteksi anti *race-condition*.
  * Papan antrean klinik real-time (`BOOKED` hingga `COMPLETED`) dan *Customer 360° View*.
* **DoD:** Sistem menolak pembuatan *booking* yang bentrok jadwal dokter, ruangan, maupun perangkat pada milidetik yang sama.

### Sprint 5: Electronic Medical Record (EMR) & Clinical Execution (`clinical`)
* **Tujuan:** Mendigitalkan catatan medis dokter/terapis dan mengotomatiskan pemotongan bahan habis pakai sesuai *Service BOM*.
* **Backend & Frontend:**
  * Migrasi `medical_records`, `patient_consents`, `treatment_executions`, `treatment_consumed_materials`, dan `prescriptions`.
  * Tanda tangan digital *Informed Consent*, input SOAP & foto *Before–After*, dan pemotongan stok FEFO otomatis berdasarkan `bom_version` aktif + pencatatan *billable extra*.
* **DoD:** Penyelesaian tindakan di EMR otomatis mengurangi stok bahan habis pakai per *batch* FEFO dan mengirimkan item tambahan ke draf tagihan kasir.

### Sprint 6: Unified POS Billing & Package/Membership Quota Engine (`sales`, `finance`)
* **Tujuan:** Menyatukan seluruh transaksi penjualan, pembayaran terpecah, dan pemotongan kuota paket/membership dalam transaksi atomik.
* **Backend & Frontend:**
  * Migrasi `invoices`, `invoice_items`, `invoice_payments`, `customer_packages`, `customer_memberships`, `customer_quota_cycles`, dan `quota_ledger_entries`.
  * Kasir POS terpadu dengan *Split Payment*, validasi `bottom_price`, pencatatan jadwal *Pre-Order*, dan *Redemption Engine* berbasis `quota_weight` dengan *row-level locking*.
  * Mekanisme *Void & Refund* terkontrol.
* **DoD:** Satu transaksi kasir memproses pembayaran, memotong stok FEFO, memotong saldo kuota paket/membership tanpa potensi saldo minus, dan mendukung *void* atomik.

### Sprint 7: Dynamic Commission, Core Accounting & Laporan Konsolidasi (`accounting`, `payroll`)
* **Tujuan:** Mengotomatiskan perhitungan komisi SDM, penjurnalan akuntansi, kontrol stok lanjutan, dan laporan manajemen pusat.
* **Backend & Frontend:**
  * Migrasi `commission_schemes`, `staff_commissions`, `journal_entries`, `journal_lines`, `stock_transfers`, dan `stock_opnames`.
  * Perhitungan komisi otomatis dari realisasi tindakan & *redemption* paket/membership.
  * Auto-jurnal *Unearned Revenue* vs *Earned Revenue* & COGS, transfer stok antar outlet, *stock opname*, serta dashboard analitik eksekutif (ekspor Excel/CSV).
* **DoD:** Seluruh siklus bisnis berjalan *end-to-end* dari penjadwalan SDM hingga laporan laba-rugi dan rekonsiliasi antar cabang.

---

## 8. Kriteria Penerimaan Utama (UAT Checklist)

- [x] **Fondasi Master & Katalog Terpadu:** Seluruh master data, konfigurasi *Pre-Order*, *Service BOM* berversi, paket 3-level, membership bersiklus, dan *floor price* berjalan dengan *audit trail* otomatis.
- [ ] **Isolasi Data Outlet:** Staf outlet A tidak dapat memanipulasi parameter API untuk melihat atau mengubah transaksi milik outlet B.
- [ ] **Integritas Jadwal Praktik & Legalitas HR:** Dokter tanpa jadwal *shift* aktif, sedang cuti, atau memiliki STR/SIP kedaluwarsa tidak dapat dipilih pada penjadwalan tindakan medis.
- [ ] **Anti Double-Booking Multi-Resource:** Uji simulasi 5 *request* bersamaan pada jadwal dokter, ruangan, atau alat yang sama hanya menghasilkan 1 *booking* sukses.
- [ ] **Integritas Stok FEFO & Dynamic HPP:** Penerimaan GRN memperbarui HPP bergerak secara akurat, dan eksekusi tindakan otomatis memotong *batch* dengan tanggal kedaluwarsa terdekat terlebih dahulu.
- [ ] **Integritas Kuota Lintas Outlet:** Paket/Membership yang dibeli di Outlet Jakarta dapat digunakan di Outlet Bekasi/Bandung dengan pemotongan sesuai `quota_weight`, dan laporan rekonsiliasi mencatat kewajiban antar outlet secara akurat.
- [ ] **Rollback Transaksi Atomik:** Jika pada proses *Checkout POS* stok salah satu bahan habis pakai atau saldo kuota tidak mencukupi, seluruh proses (pembayaran, pemotongan kuota, dan komisi) otomatis dibatalkan (*rollback*).