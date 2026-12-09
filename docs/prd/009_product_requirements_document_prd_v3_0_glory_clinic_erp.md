# Product Requirements Document (PRD)
## Sistem ERP & Operasional Klinik Kecantikan Multi-Cabang (Glory Clinic ERP)

| Metadata Dokumen | Detail Spesifikasi |
| :--- | :--- |
| **Versi Dokumen** | **3.0 (Post-HR & Attendance Completion — Supply Chain & Clinical Roadmap)** |
| **Tanggal Pembaruan** | 9 Desember 2026 |
| **Tracking Point Saat Ini** | **Fase 1 & 2 (`iam`, `master`, `logs`, `hr`, `attendance`) SELESAI ✅ → Masuk ke Sprint 3.1: Modul Inventory & Batch FEFO (`inventory`)** |
| **Target Arsitektur** | Modular Monolith (Go Echo + PostgreSQL 15+ + React TypeScript) |
| **Model Bisnis** | Multi-Cabang / Multi-Outlet (`Head Office` & `Branch Operations`) |
| **Standar Rekayasa** | Go Service-Layer Logic (Tanpa Stored Procedure), Hybrid ID (`INT` Master, `UUID` Core, `BIGINT` Audit), Same-Transaction Audit (`DBTX`), Strict Decimal (`NUMERIC(18,4)`), Multi-Outlet RBAC |

---

## 1. Ringkasan Status & Checkpoint Proyek (Per 9 Desember 2026)

Dokumen ini memperbarui PRD v2.0 untuk mencatat penyelesaian penuh **Modul Human Resources (`hr`, 22 tabel)** dan **Modul Attendance & Time Management (`attendance`, 19 tabel termasuk `attendance_permits`)**, sekaligus menyusun ulang tahapan pengerjaan sprint berikutnya berdasarkan arsitektur **31 Schema Master Plan**.

### 1.1 Peta Kemajuan Sprint (Roadmap Overview)

```mermaid
flowchart LR
    classDef done fill:#dcfce7,stroke:#16a34a,stroke-width:2px,color:#14532d;
    classDef active fill:#fef3c7,stroke:#d97706,stroke-width:2px,color:#78350f;
    classDef planned fill:#f1f5f9,stroke:#64748b,stroke-width:1.5px,color:#334155;

    S1["<b>Sprint 1 [SELESAI ✅]</b><br/>IAM, Master Data & Catalog<br/>(iam, master, logs)"]:::done
    S2["<b>Sprint 2 [SELESAI ✅]</b><br/>HR & Attendance Module<br/>(hr, attendance)"]:::done
    S3["<b>Sprint 3 [NEXT TARGET 🎯]</b><br/>Supply Chain & Logistics<br/>(inventory → purchasing → delivery)"]:::active
    S4["<b>Sprint 4 [PLANNED]</b><br/>Patient, Booking & Queue<br/>(customer_accounts, appointments)"]:::planned
    S5["<b>Sprint 5 [PLANNED]</b><br/>EMR, Consent & Consumables<br/>(emr, consents, consumables)"]:::planned
    S6["<b>Sprint 6 [PLANNED]</b><br/>POS Billing & Quota Engine<br/>(sales, promotions)"]:::planned
    S7["<b>Sprint 7 [PLANNED]</b><br/>Commission, Payroll & Tax<br/>(commission, payroll, taxation)"]:::planned
    S8["<b>Sprint 8 [PLANNED]</b><br/>Accounting & BI Reports<br/>(accounting, reports, audit)"]:::planned

    S1 --> S2 --> S3 --> S4 --> S5 --> S6 --> S7 --> S8
```

### 1.2 Tabel Checkpoint Modul Terbangun vs Terencana

| Fase / Sprint | Modul & Schema Database | Status | Checkpoint & Artefak Terverifikasi |
| :--- | :--- | :---: | :--- |
| **Sprint 1.1** | Autentikasi JWT & Multi-Outlet RBAC (`iam`) | **SELESAI ✅** | Login JWT, Refresh Token, *Outlet Switcher*, RBAC dinamis, dan penautan `iam.users` ↔ `hr.employees`. |
| **Sprint 1.2** | Master Data Inti (`master`) | **SELESAI ✅** | 42 entitas master: organisasi (`companies`, `divisions`, `departments`, `outlets`, `rooms`, `devices`), mitra (`customers`, `vendors`), klinis (`practitioner_specialties`, `medical_icd10`, `consent_templates`), keuangan (`chart_of_accounts`, `tax_rates`), dan satuan (`units`, `unit_conversions`). |
| **Sprint 1.3** | Master Catalog Terpadu & Audit (`master`, `logs`) | **SELESAI ✅** | `products` (Pre-Order), `ingredients`, `treatments` (Service BOM vX), `administration_fees`, `packages` (3-level shared pool), `memberships` (chained cycles), `catalog_prices` (floor price), dan histori audit. |
| **Sprint 2.1** | Human Resources & Legalitas SDM (`hr`) | **SELESAI ✅** | 22 tabel HR: Master Karyawan, penempatan multi-outlet, profil praktisi medis, pengingat masa berlaku **STR/SIP**, dan konfigurasi jadwal mingguan. |
| **Sprint 2.2** | Attendance, Geofencing, Roster & Permits (`attendance`) | **SELESAI ✅** | 19 tabel Attendance: Master Shift/Pola/Geofence, Roster Generator, Web Clock-In/Out (Live Webcam Selfie + GPS Haversine), Rekap Harian (*write-through* + inline Edit Shift), Izin Terlambat & Pulang Cepat (`attendance_permits`), Cuti/Izin, Koreksi, Rekap Bulanan siap-payroll (*Lock/Unlock*), dan Audit Log granular. |
| **Sprint 3.1** | **Inventory, Batch FEFO & Stock Ledger (`inventory`)** | **NEXT TARGET 🎯** | **Prioritas aktif:** 18 tabel inventori, multi-gudang per outlet, saldo per *batch* & *expired date* (FEFO), kartu stok *write-through*, transfer antar-outlet, dan *Stock Opname*. |
| **Sprint 3.2** | Purchasing & Goods Receipt (`purchasing`) | **PLANNED** | 8 tabel pengadaan: Purchase Request (PR), approval berjenjang HR, Purchase Order (PO) ke `master.vendors`, dan Goods Receipt Note (GRN) dengan *Moving Average HPP*. |
| **Sprint 3.3** | Delivery & Inter-Outlet Logistics (`delivery`) | **PLANNED** | 5 tabel pengiriman: Surat Jalan (*Delivery Order*), pengiriman stok pusat-ke-cabang (*In-Transit*), pengiriman produk pasien, biaya kirim (*freight*), dan *Proof of Delivery* (POD). |
| **Sprint 4** | Customer Accounts & Appointments (`customer_accounts`, `appointments`) | **PLANNED** | 18 tabel: Rekam profil pasien 360°, *multi-resource booking* (jadwal shift `attendance` + `rooms` + `devices`), proteksi anti *double-booking*, dan papan antrean klinik. |
| **Sprint 5** | EMR, Informed Consent & Consumables (`emr`, `consents`, `consumables`) | **PLANNED** | 15 tabel: Rekam medis SOAP (`medical_icd10`), tanda tangan digital *informed consent*, eksekusi tindakan dengan *auto-deduct* BOM (FEFO), pemakaian BHP, dan *billable extra*. |
| **Sprint 6** | Unified POS Billing, Quota & Promotions (`sales`, `promotions`) | **PLANNED** | Kasir terpadu (*split payment*, *bottom price guard*), engine pemotongan kuota Package & Chained Membership (`FOR UPDATE`), rekonsiliasi lintas outlet, promo/diskon, dan *void/refund*. |
| **Sprint 7** | Commission, Payroll & Taxation (`commission`, `payroll`, `taxation`) | **PLANNED** | 26 tabel: Komisi dokter/BC/OM otomatis, konsumsi `monthly_attendance_summaries` (terkunci) untuk penggajian, PPh 21/23 & PPN klinik. *(Ditunda sesuai prioritas hingga operasional inti berjalan).* |
| **Sprint 8** | Core Accounting, Audit & BI Reports (`accounting`, `reports`, `audit`) | **PLANNED** | 17 tabel: Auto-jurnal *Unearned-to-Earned Revenue* & COGS, buku besar (GL), AR/AP, konsolidasi audit lintas modul, dan dashboard analitik eksekutif. |

---

## 2. Peta Arsitektur Database (31 Schema Master Plan)

Sistem dirancang dengan pemisahan 31 skema PostgreSQL yang dikelompokkan berdasarkan domain bisnis dan fase implementasi:

| Kelompok Domain | Daftar Skema (`jumlah tabel` bila sudah dirinci) | Status Implementasi |
| :--- | :--- | :--- |
| **1. Core POS & ERP (13 Skema)** | • `master` (42), `hr` (22), `attendance` (19)<br>• `inventory` (18), `purchasing` (8), `delivery` (5)<br>• `sales` (16), `commission` (8), `payroll` (11)<br>• `accounting` (8), `reports` (6), `audit` (3)<br>• `analytics` *(BI / Data Warehouse — Fase Lanjutan)* | • **3 Selesai ✅** (`master`, `hr`, `attendance`)<br>• **3 Target Sprint 3 🎯** (`inventory`, `purchasing`, `delivery`)<br>• **7 Terjadwal Sprint 6–8** |
| **2. Beauty & Medical Extension (7 Skema)** | • `customer_accounts` (11), `appointments` (7)<br>• `emr` (5), `consents` (3), `consumables` (7)<br>• `marketing` *(Campaign & Loyalty — Fase Lanjutan)*<br>• `equipment` *(Maintenance Alat — Fase Lanjutan)* | • **5 Terjadwal Sprint 4–5**<br>• **2 Fase Lanjutan** |
| **3. Advanced Integration & Governance (3 Skema)** | • `promotions` *(Promo & Diskon — Sprint 6)*<br>• `integrations` *(Payment Gateway/WA API — Fase Lanjutan)*<br>• `waste` *(Limbah Medis B3 — Fase Lanjutan)* | • **1 Terjadwal Sprint 6**<br>• **2 Fase Lanjutan** |
| **4. Global Finance, Enterprise & Content (5 Skema)** | • `taxation` (7 — *Sprint 7*)<br>• `treasury`, `consolidation`, `leases`, `documents` *(Fase Enterprise)* | • **1 Terjadwal Sprint 7**<br>• **4 Fase Enterprise** |
| **5. Final Compliance & Governance (3 Skema)** | • `assets` *(PSAK 16)*, `legal` *(STR/SIP Guard & HAKI)*, `equity` *(Cap Table & ESOP)* | • **3 Fase Enterprise** |

---

## 3. Arsitektur Integrasi Lintas Skema

```mermaid
erDiagram
    IAM_USERS ||--|| HR_EMPLOYEES : "akun_login_staf"
    MASTER_OUTLETS ||--o{ HR_EMPLOYEES : "penempatan_cabang"
    HR_EMPLOYEES ||--o{ ATTENDANCE_DAILY : "shift_dan_presensi"
    ATTENDANCE_MONTHLY ||..o{ PAYROLL_RUNS : "acuan_gaji_sprint_7"

    MASTER_OUTLETS ||--o{ INVENTORY_STOCKS : "gudang_dan_cabang"
    MASTER_CATALOG ||--o{ INVENTORY_STOCKS : "sku_produk_dan_bahan"
    PURCHASING_GRN ||--o{ INVENTORY_STOCKS : "inbound_batch_FEFO"
    INVENTORY_STOCKS ||--o{ DELIVERY_SHIPMENTS : "transfer_dan_pengiriman"

    ATTENDANCE_DAILY ||--o{ APPOINTMENTS : "slot_praktik_aktif"
    CUSTOMER_ACCOUNTS ||--o{ APPOINTMENTS : "reservasi_pasien"
    APPOINTMENTS ||--|| EMR_RECORDS : "eksekusi_tindakan"
    EMR_RECORDS }o--|| INVENTORY_STOCKS : "auto_deduct_BOM_FEFO"

    EMR_RECORDS ||--|| SALES_INVOICES : "tagihan_dan_extra"
    SALES_INVOICES ||--o{ COMMISSION_RECORDS : "komisi_sprint_7"
    SALES_INVOICES ||--o{ ACCOUNTING_JOURNALS : "jurnal_sprint_8"
```

---

## 4. Standar Rekayasa & Pola Baku Proyek (Wajib Ditaati Setiap Sprint)

Seluruh modul baru mulai dari Sprint 3 wajib mematuhi konvensi arsitektur yang telah terbukti stabil pada modul `hr` dan `attendance`:

1. **Go Service-Layer Logic (Tanpa Stored Procedure / Trigger Kalkulasi):**
   * Seluruh perhitungan bisnis (FEFO batch allocation, Moving Average HPP, konversi UoM, pemotongan kuota, kalkulasi komisi) dieksekusi di Go Service Layer agar mudah diuji dengan `go test` dan terlacak di Git.
2. **Standar Hybrid ID:**
   * Tabel **Master/Lookup** menggunakan `INT GENERATED ALWAYS AS IDENTITY`.
   * Tabel **Transaksional/Core** menggunakan `UUID DEFAULT gen_random_uuid()`.
   * Tabel **Audit Trail** menggunakan `BIGINT GENERATED ALWAYS AS IDENTITY` (dan memanfaatkan `uuid.NewSHA1` bila mengaudit entitas master ber-ID `INT`).
3. **Write-Through & Same-Transaction Atomicity (`DBTX`):**
   * Saldo berjalan (seperti `inventory.stock_balances` atau `sales.customer_quotas`) diperbarui langsung (*write-through*) dalam satu transaksi database `DBTX` bersama catatan mutasi (`stock_movements`) dan jejak audit (`audit_logs`). Jika audit gagal, seluruh transaksi otomatis *rollback*.
4. **Penyimpanan File Terpisah & Bahasa Indonesia Bersih:**
   * Seluruh dokumen lampiran (surat jalan POD, faktur vendor, bukti opname, foto klinis) disimpan di `/storage/uploads/<modul>/YYYY-MM/` dan dilayani di `/uploads` serta `/api/v1/uploads`.
   * Antarmuka pengguna (UI) dan audit log menggunakan Bahasa Indonesia baku tanpa karakter underscore (`_`), tanpa JSON mentah, dan tanpa UUID/ID database mentah.

---

## 5. Rincian Rencana Pengembangan Realistis Per Sprint (Sprint 3 – Sprint 8)

Setiap sprint dirancang dengan lingkup yang **realistis (1–2 minggu per sub-sprint)**, berurutan sesuai ketergantungan data, dan memiliki kriteria lulus (*Definition of Done*) yang terukur.

---

### SPRINT 3: Rantai Pasok & Logistik (`inventory` → `purchasing` → `delivery`) — [TARGET AKTIF 🎯]

#### Sprint 3.1: Modul Inventory, Multi-Warehouse & Batch FEFO (`inventory` — 18 Tabel)
* **Mengapa Didahulukan:** Menjadi buku besar stok tunggal (*single source of truth*) sebelum transaksi pembelian masuk (`GRN`) maupun pengiriman keluar (`Delivery`) dibangun.
* **Ruang Lingkup Backend & Frontend:**
  * **Master & Gudang:** Klasifikasi gudang per outlet (*Gudang Pusat / HO*, *Main Store Cabang*, *Stok Ruang Tindakan*), pengaturan *min/max stock alert* dan *near-expiry threshold* per item.
  * **Kartu Stok & Batch Ledger (`write-through`):** Pelacakan saldo per `(warehouse_id, item_id, batch_number, expired_date)`, konversi satuan otomatis (`master.unit_conversions`), serta algoritma alokasi **FEFO (*First-Expired, First-Out*)**.
  * **Mutasi & Stock Opname:** Penyesuaian stok manual (*Stock Adjustment*), sesi **Stock Opname** (hitung fisik vs sistem → selisih → approval Branch/HO Manager → *write-through* saldo), dan laporan valuasi stok.
* **Definition of Done (DoD):**
  * Setiap mutasi stok memperbarui `stock_balances` dan `stock_movements` + audit log dalam 1 transaksi Go `DBTX`.
  * Dashboard Inventory menampilkan peringatan *Low Stock* dan *Near Expiry* per cabang dengan filter ketat + AJAX debounce 350ms.

#### Sprint 3.2: Modul Purchasing & Goods Receipt (`purchasing` — 8 Tabel)
* **Ruang Lingkup Backend & Frontend:**
  * **Purchase Request (PR):** Pengajuan kebutuhan barang dari cabang (otomatis menyarankan item di bawah `min_stock_alert`).
  * **Purchase Order (PO):** Pembuatan PO ke `master.vendors` dengan alur persetujuan berjenjang berdasarkan jabatan/divisi `hr.employees` dan batas nilai transaksi.
  * **Goods Receipt Note (GRN):** Penerimaan barang fisik (mendukung penerimaan parsial) dengan input wajib `batch_number` dan `expired_date`, konversi satuan beli ke satuan stok, penambahan saldo stok ke `inventory`, serta pembaruan **Moving Average HPP** secara dinamis.
* **Definition of Done (DoD):**
  * Approval GRN otomatis menambah stok batch di `inventory` dan menghitung ulang HPP rata-rata bergerak secara presisi (`NUMERIC(18,4)`).

#### Sprint 3.3: Modul Delivery & Logistik Antar-Outlet (`delivery` — 5 Tabel)
* **Ruang Lingkup Backend & Frontend:**
  * **Permintaan Stok Cabang & Surat Jalan (*Delivery Order*):** Pengiriman stok dari Gudang Pusat ke Cabang maupun transfer antar-cabang dengan siklus `DRAFT` → `PICKED_FEFO` → `IN_TRANSIT` → `RECEIVED`.
  * **Pengiriman Produk ke Pasien & POD:** Pengelolaan pengiriman produk ritel/*Pre-Order* ke alamat pasien, pencatatan kurir/resi, biaya kirim (*freight/landed cost*), serta unggah bukti serah terima (*Proof of Delivery* / POD ke `/storage/uploads/delivery/`).
* **Definition of Done (DoD):**
  * Saat barang berstatus `IN_TRANSIT`, stok gudang pengirim berkurang dan tercatat sebagai stok dalam perjalanan hingga cabang penerima mengonfirmasi `RECEIVED`.

---

### SPRINT 4: Rekam Pasien & Manajemen Jadwal Booking (`customer_accounts` & `appointments`)

* **Tujuan:** Menghubungkan ketersediaan jadwal praktik dokter/terapis yang sudah dibangun di modul `attendance` dengan reservasi pasien dan antrean klinik.
* **Ruang Lingkup Backend & Frontend:**
  * **Customer Accounts (11 Tabel):** Profil pasien 360°, riwayat alergi/kontraindikasi medis, riwayat kunjungan, dan saldo paket/membership aktif.
  * **Appointments & Clinic Queue (7 Tabel):**
    * *Multi-Resource Availability Engine*: Mengecek jadwal shift aktif & cuti/izin (`attendance.work_schedules`, `leave_requests`), masa berlaku STR/SIP (`hr`), ketersediaan ruangan (`master.rooms`), dan alat (`master.devices`) berdasarkan `master.treatments.duration_minutes`.
    * Pencegahan *double-booking* secara atomik dan papan antrean klinik real-time (`BOOKED` → `CONFIRMED` → `CHECKED_IN` → `IN_CONSULTATION` → `IN_TREATMENT` → `WAITING_PAYMENT` → `COMPLETED`).
* **Definition of Done (DoD):** Uji konkurensi 5 *request* booking bersamaan pada dokter, ruangan, atau alat yang sama hanya meloloskan 1 transaksi sukses.

---

### SPRINT 5: Electronic Medical Record, Consent & Consumables (`emr`, `consents`, `consumables`)

* **Tujuan:** Mendigitalkan eksekusi klinis dan mengotomatiskan pemotongan stok bahan habis pakai berdasarkan *Service BOM* dan FEFO.
* **Ruang Lingkup Backend & Frontend:**
  * **EMR & Informed Consent (8 Tabel):** Catatan medis SOAP berstandar `master.medical_icd10`, unggah foto klinis *Before–After* (`/storage/uploads/emr/`), tanda tangan digital persetujuan tindakan (`master.consent_templates`), dan e-resep.
  * **Consumables & Auto-BOM Execution (7 Tabel):** Saat tindakan selesai, Go Service menarik komposisi `bom_version` aktif dari `master.treatment_ingredients`, memotong stok batch FEFO di `inventory`, dan meneruskan pemakaian ekstra (`is_billable_extra = true`) ke draf tagihan kasir.
* **Definition of Done (DoD):** Penyelesaian tindakan medis otomatis memotong stok batch dengan tanggal kedaluwarsa terdekat dan mengirimkan rincian tindakan + extra ke modul kasir.

---

### SPRINT 6: Unified POS Billing, Quota Engine & Promotions (`sales`, `promotions`)

* **Tujuan:** Menyatukan checkout kasir, pengelolaan promo, serta penukaran kuota paket/membership lintas cabang dalam transaksi atomik.
* **Ruang Lingkup Backend & Frontend:**
  * **Unified POS & Promotions (`sales` 16 Tabel + `promotions`):**
    * Satu invoice untuk tindakan klinis, produk ritel, produk *Pre-Order*, pembelian paket/membership baru, pemotongan *Booking Fee*, dan penerapan promo/diskon tervalidasi `bottom_price`.
    * *Split Payment* (Tunai, EDC, QRIS, Transfer) dan *Void/Refund* terkontrol yang mengembalikan stok dan kuota.
  * **Package & Chained Membership Quota Ledger:** Pemotongan kuota berbobot (`quota_weight`) dengan *pessimistic locking* (`SELECT ... FOR UPDATE`) serta pencatatan rekonsiliasi lintas cabang (*Inter-Outlet Redemption Settlement*).
* **Definition of Done (DoD):** Checkout POS bersifat *all-or-nothing* (atomik) dan mendukung penggunaan paket lintas outlet tanpa potensi saldo minus.

---

### SPRINT 7: Komisi SDM, Penggajian & Perpajakan (`commission`, `payroll`, `taxation`)

*(Dijadwalkan setelah arus operasional klinis dan penjualan POS berjalan penuh agar data sumber komisi dan pajak tersedia nyata).*

* **Ruang Lingkup Backend & Frontend:**
  * **Commission (8 Tabel):** Kalkulasi komisi dokter, perawat, terapis, dan *Beauty Consultant* / FO dari realisasi tindakan dan *redemption* paket.
  * **Payroll (11 Tabel):** Membaca langsung rekap bulanan yang sudah dikunci (`attendance.monthly_attendance_summaries` dengan `is_locked = true` — mencakup hari kerja, lembur, telat tak berizin, pulang cepat tak berizin, dan alfa), menggabungkannya dengan gaji pokok & komisi, lalu menerbitkan slip gaji.
  * **Taxation (7 Tabel):** Perhitungan otomatis PPN atas produk/tindakan kena pajak serta pemotongan PPh 21 tenaga medis/karyawan dan PPh 23 vendor.
* **Definition of Done (DoD):** Payroll hanya dapat diproses untuk periode absensi yang sudah dikunci (`is_locked = true`) dan menghasilkan rincian komponen gaji, komisi, serta pajak yang akurat.

---

### SPRINT 8: Akuntansi Inti, Laporan Eksekutif & Audit Konsolidasi (`accounting`, `reports`, `audit`)

* **Ruang Lingkup Backend & Frontend:**
  * **Core Accounting (8 Tabel):** Auto-jurnal ke `master.chart_of_accounts` (*Unearned Revenue* saat penjualan paket → *Earned Revenue* & *COGS* saat eksekusi tindakan), pengelolaan piutang/hutang usaha (AR/AP), dan neraca saldo per cabang.
  * **Reports & Audit Konsolidasi (9 Tabel):** Laporan laba-rugi per outlet, rekonsiliasi *inter-outlet settlement*, laporan valuasi stok & *expired*, serta konsolidasi log audit lintas seluruh modul.
* **Definition of Done (DoD):** Setiap transaksi penjualan, penerimaan barang, dan penggajian menghasilkan jurnal berimbang (*debit = kredit*) dan laporan konsolidasi dapat diekspor ke Excel/CSV.

---

## 6. Kriteria Penerimaan Utama (Master UAT Checklist)

- [x] **Fondasi IAM, Master Data & Catalog (`iam`, `master`, `logs`):** Multi-outlet RBAC, master organisasi/klinis/keuangan, Pre-Order, Service BOM berversi, paket 3-level, membership bersiklus, dan *floor price* berjalan stabil.
- [x] **Manajemen SDM & Kehadiran (`hr`, `attendance`):** Data karyawan multi-outlet, pengingat STR/SIP, Web Clock-In/Out (Webcam Selfie + GPS Haversine), Rekap Harian (*write-through* + inline Edit Shift), Izin Terlambat & Pulang Cepat, Cuti, Rekap Bulanan terkunci, dan Audit Log manusiawi lulus pengujian E2E.
- [ ] **Integritas Stok FEFO & Moving Average HPP (`inventory`, `purchasing`, `delivery`):** Penerimaan GRN memperbarui HPP bergerak, pengiriman antar-cabang terlacak via status *In-Transit*, dan pemotongan stok selalu mendahulukan batch *expired* terdekat.
- [ ] **Anti Double-Booking Multi-Resource (`appointments`):** Jadwal shift/izin `attendance`, legalitas STR/SIP `hr`, ruangan, dan perangkat medis terkunci aman tanpa bentrok.
- [ ] **Integritas Kuota Lintas Outlet & Atomicity POS (`sales`, `emr`):** Eksekusi tindakan otomatis memotong BOM, dan transaksi POS memotong kuota serta pembayaran secara atomik.
- [ ] **Integrasi Payroll, Komisi & Jurnal Berimbang (`commission`, `payroll`, `taxation`, `accounting`):** Penggajian mengonsumsi rekap absensi terkunci, menghitung komisi & pajak secara presisi, dan membentuk jurnal akuntansi berimbang.