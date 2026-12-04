# Product Requirements Document (PRD) — Modul HR, Attendance, Payroll & Taxation

| Metadata Dokumen | Spesifikasi |
| :--- | :--- |
| **Kode & Versi Dokumen** | `PRD-005` — Versi 2.1 (Architecture Audit, User Stories & Normalized DDL Spec) |
| **Tanggal Pembaruan** | 4 Desember 2026 |
| **Target Eksekusi** | **Sprint 2 (Prioritas Aktif)** — Setelah Fondasi `iam`, `master`, dan `logs` (Sprint 1.1–1.3) |
| **Cakupan Skema Database** | `hr` (22 Tabel), `attendance` (18 Tabel), `payroll` (11 Tabel), `taxation` (7 Tabel) — **Total 58 Tabel** |
| **Tech Stack Target** | Go (Echo + `pgx` + `shopspring/decimal`), PostgreSQL 15+, React TypeScript (Tabbed Workspaces) |
| **Standar Rekayasa** | Single Source of Truth (SSOT), Zero PII Duplication, ACID Transactions, Multi-Outlet Isolation |

---

## 1. Konteks Arsitektur & Posisi Tracking Saat Ini

Fondasi **Fase 1 (`iam`, `master`, `logs`)** telah selesai diimplementasikan, mencakup autentikasi JWT + RBAC, struktur organisasi multi-cabang (`companies`, `divisions`, `departments`, `outlets`, `rooms`, `devices`), mitra bisnis (`customers`, `vendors`), klinis dasar (`practitioner_specialties`, `medical_icd10`, `consent_templates`), serta **Master Catalog Terpadu** (`products`, `ingredients`, `treatments` dengan *Service BOM* berversi, `administration_fees`, `packages`, `memberships`, dan `catalog_prices`).

Sebelum memasuki modul operasional (*Purchasing*, *Booking*, *EMR*, dan *POS*), **Modul People & Compliance (`hr`, `attendance`, `payroll`, `taxation`)** diprioritaskan karena seluruh alur berikutnya bergantung pada identitas karyawan, otoritas persetujuan (*approval hierarchy*), validitas izin praktik medis (STR/SIP), jadwal *shift* riil per outlet, serta dasar perhitungan komisi dan pajak.

```mermaid
flowchart TB
    classDef done fill:#dcfce7,stroke:#16a34a,stroke-width:2px,color:#14532d;
    classDef active fill:#fef3c7,stroke:#d97706,stroke-width:2px,color:#78350f;
    classDef next fill:#dbeafe,stroke:#2563eb,stroke-width:2px,color:#1e3a8a;
    classDef future fill:#f1f5f9,stroke:#64748b,stroke-width:1.5px,color:#334155;

    subgraph S1["SPRINT 1: FONDASI SELESAI ✅"]
        IAM["iam.users & iam.roles<br/>(PK: UUID)"]:::done
        MST["master.*<br/>(companies, outlets, regions,<br/>banks, currencies, specialties,<br/>devices, vendors, customers)<br/>(PK: INT Identity)"]:::done
        CAT["master.catalog_* & logs.*<br/>(Treatments, BOM, Packages,<br/>Memberships, Prices)"]:::done
    end

    subgraph S2A["SPRINT 2A: CORE HR & ATTENDANCE 🎯"]
        HR["schema: hr (22 Tabel)<br/>Profil Karyawan, PII/PTKP,<br/>Kontrak, STR/SIP, Gaji & Tunjangan"]:::active
        ATT["schema: attendance (18 Tabel)<br/>Shift, Geofencing, Roster Outlet,<br/>Log Absensi, Cuti, Lembur, Rekap Bulanan"]:::active
    end

    subgraph S2B["SPRINT 2B: PAYROLL & TAXATION 🎯"]
        PAY["schema: payroll (11 Tabel)<br/>Periode, Payroll Run, Komponen,<br/>TER/PTKP, BPJS, Kasbon, Payslip"]:::next
        TAX["schema: taxation (7 Tabel)<br/>Tax Subjects, Faktur Pajak PPN,<br/>Bukti Potong PPh 21/23/4(2), SPT"]:::next
    end

    subgraph S3["SPRINT 3+: OPERASIONAL HILIR"]
        OPS["Purchasing & Inventory<br/>Booking & Queue<br/>EMR, POS & Accounting"]:::future
    end

    IAM -->|user_id UUID| HR
    MST -->|company_id, outlet_id, region_id, bank_id| HR
    MST -->|outlet_id, device_id| ATT
    HR -->|employee_id| ATT
    HR -->|basic_salary, allowances, PTKP| PAY
    ATT -->|monthly_attendance_summaries, overtime| PAY
    PAY -->|PPh 21 withholding| TAX
    MST -->|companies, vendors, customers| TAX
    HR -.->|Jadwal Praktik, STR/SIP & Approval| OPS
    ATT -.->|Ketersediaan Shift Dokter/Terapis| OPS
    TAX -.->|PPN Keluaran/Masukan & Bukti Potong| OPS
```

---

## 2. Hasil Audit Arsitektur: Pencegahan *Logical Fallacy* & Redundansi

Berdasarkan pemeriksaan menyeluruh terhadap ke-58 tabel rancangan awal dan kesesuaiannya dengan skema `iam` dan `master` yang sudah berjalan di repository, ditemukan **8 potensi konflik teknis dan *logical fallacy*** yang wajib dikoreksi sebelum migrasi SQL dijalankan:

| No | Temuan & Lokasi Skema | Kategori Risiko | Dampak Jika Tidak Diperbaiki | Solusi Arsitektur Final |
| :--- | :--- | :---: | :--- | :--- |
| **1** | **Tipe PK `master.*` adalah `INT`, sedangkan `iam.users` adalah `UUID`** (`hr`, `attendance`, `payroll`, `taxation`) | **Fatal DDL Error** | PostgreSQL akan menolak pembuatan Foreign Key (`uuid` vs `integer`) saat migrasi dijalankan, dan `master.users` tidak ada di repo ini. | Seluruh FK ke `master.*` (`company_id`, `outlet_id`, `region_id`, `bank_id`, `department_id`, `specialty_id`, `currency_id`, `device_id`, `vendor_id`, `customer_id`, `payment_method_id`) menggunakan **`INT`**. Seluruh FK user memakai **`UUID REFERENCES iam.users(id)`**. |
| **2** | **Hard FK ke Skema Belum Terbuat** (`payroll_runs.journal_entry_id` $\rightarrow$ `accounting`, `payroll_items.commission_run_id` $\rightarrow$ `commission`) | **Fatal DDL Error** | Migrasi `payroll` akan gagal karena skema `accounting` dan `commission` baru dibangun di Sprint 7. | Simpan kolom `journal_entry_id UUID` dan `commission_run_id UUID` sebagai referensi nullable tanpa constraint `REFERENCES` dulu; tambahkan `ALTER TABLE ... ADD CONSTRAINT` saat Sprint 7. |
| **3** | **Constraint `sip_expiry_date >= str_expiry_date`** pada `hr.medical_practitioner_details` | **Logical Fallacy** | Di regulasi Indonesia (UU Kesehatan No. 17/2023), **STR berlaku seumur hidup (`NULL`)** sedangkan **SIP berlaku 5 tahun**, atau SIP habis lebih dulu daripada STR. Constraint ini justru memblokir data dokter yang sah. | Hapus `chk_sip_expiry` yang memaksa `SIP >= STR`. Ganti dengan aturan: bila `str_expiry_date` diisi, maka `sip_expiry_date` tidak boleh melampaui `str_expiry_date` (`sip_expiry_date <= str_expiry_date`), dan blokir *booking* jika `sip_expiry_date < CURRENT_DATE`. |
| **4** | **Duplikasi Data `NPWP` & `BPJS`** (`hr.employee_personal_details` vs `payroll.employee_tax_profiles` & `employee_bpjs_profiles`) | **Redundansi Data** | Terjadi risiko data tidak sinkron (*split-brain*) ketika HR mengubah nomor NPWP/BPJS karyawan tetapi profil di Payroll masih menyimpan nomor lama. | Jadikan `hr.employee_personal_details` sebagai **SSOT identitas** (`nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, `bank_id`, `bank_account_number`). Hapus kolom nomor duplikat dari tabel profil Payroll; tabel Payroll hanya menyimpan **parameter tarif/kebijakan** (`ptkp_status`, `tax_method`, `effective_rate`, `jht/jp/kes rates`, `bpjs_ceiling`). |
| **5** | **Ambiguitas Jadwal Praktik** (`hr.practitioner_schedules_config` vs `attendance.work_schedules`) | **Logical Fallacy** | Modul *Booking* berisiko salah membaca jadwal apabila tidak jelas mana tabel aturan kapasitas dan mana tabel roster harian riil. | Pisahkan peran secara tegas: `hr.practitioner_schedules_config` adalah **Template Aturan Kapasitas & Kuota Pasien** (`max_daily_slots`, `max_weekly_hours`), sedangkan `attendance.work_schedules` adalah **SSOT Roster Harian Riil** per tanggal & outlet yang dipakai modul *Booking* dan absensi. |
| **6** | **Tidak Ada `EMPLOYEE` pada `taxation.tax_subjects`** | **Logical Fallacy** | Bukti potong PPh 21 (`withholding_tax_transactions`) mewajibkan `payee_subject_id`, tetapi `tax_subjects` hanya mendukung `COMPANY`, `VENDOR`, dan `CUSTOMER`. | Tambahkan `'EMPLOYEE'` pada `subject_type` serta kolom `employee_id UUID REFERENCES hr.employees(id)` di `taxation.tax_subjects`, dan buat `npwp` nullable/mendukung NIK 16 digit sesuai aturan PMK 112/2022. |
| **7** | **Pembulatan Cicilan Kasbon** (`installment_amount * installment_count = amount`) | **Logical Fallacy** | Kasbon Rp 1.000.000 dicicil 3x (`333.333,3333 * 3 = 999.999,9999`) akan ditolak constraint `=` presisi 4 desimal. | Ubah constraint menjadi `ABS((installment_amount * installment_count) - amount) <= 1` dan sesuaikan sisa selisih pembulatan pada cicilan terakhir. |
| **8** | **Multi-Row Aktif Tanpa Penjaga** (`employee_salaries`, `employee_assignments`, `employee_addresses`) | **Integritas Data** | Satu karyawan bisa memiliki dua gaji pokok aktif bersamaan atau dua alamat utama (`is_primary = true`) sekaligus. | Tambahkan *Partial Unique Index* (`WHERE is_active = true` pada `employee_salaries`, dan `WHERE is_primary = true` pada `employee_addresses` serta `employee_assignments`). |

---

## 3. Arsitektur Rinci 4 Skema & Peran Setiap Tabel

### 3.1 Skema `hr` — Human Resources & Kepatuhan Tenaga Medis (22 Tabel)

Skema `hr` mengelola siklus hidup penuh SDM klinik dari rekrutmen, legalitas medis, penempatan lintas cabang, tata kelola kompensasi dasar, hingga *offboarding*.

| Sub-Domain | Nama Tabel | Peran & Tanggung Jawab Utama | Relasi Kunci |
| :--- | :--- | :--- | :--- |
| **1. Core Identity & PII** | `hr.employees` | Master identitas utama karyawan, nomor induk (`employee_number`), status kerja, dan penautan ke akun login. | `user_id` $\rightarrow$ `iam.users(id)`, `company_id`, `home_outlet_id` |
| | `hr.employee_personal_details` | **SSOT PII Sensitif:** NIK KTP, NPWP, No. BPJS Kesehatan & Ketenagakerjaan, rekening bank payroll, dan kontak darurat. | `employee_id` (1:1), `bank_id` $\rightarrow$ `master.banks(id)` |
| | `hr.employee_addresses` | Alamat KTP dan domisili karyawan (maksimal 1 alamat `is_primary = true` per karyawan). | `employee_id`, `region_id` $\rightarrow$ `master.regions(id)` |
| | `hr.employee_families` | Daftar anggota keluarga & flag `is_tax_dependent` untuk validasi otomatis status PTKP (`TK/0` s/d `K/3`). | `employee_id` |
| **2. Jabatan & Kontrak** | `hr.job_positions` | Katalog posisi jabatan (`MEDICAL`, `NON_MEDICAL`, `MANAGEMENT`, `SUPPORT`, `SALES`). | `department_id` $\rightarrow$ `master.departments(id)` |
| | `hr.job_levels` | Jenjang kepangkatan berurutan (`level_order`: Junior, Senior, Lead, Manager) untuk matriks gaji & hierarki approval. | — |
| | `hr.employment_types` | Jenis ikatan kerja (`PKWTT`, `PKWT`, `DOKTER_MITRA`, `INTERNSHIP`). | — |
| | `hr.employee_assignments` | Histori penempatan outlet, mutasi cabang, dan jabatan rangkap (`is_primary` untuk penugasan utama). | `employee_id`, `outlet_id`, `position_id`, `job_level_id` |
| | `hr.employee_contracts` | Rekam kontrak kerja legal (`start_date`, `end_date`, `renewal_count`, dokumen kontrak). | `employee_id`, `employment_type_id` |
| **3. Kepatuhan Medis** | `hr.medical_practitioner_details` | Data legalitas dokter, perawat, dan terapis: **No. STR**, masa berlaku STR, **No. SIP**, masa berlaku SIP, dan spesialisasi. | `employee_id` (1:1), `specialty_id` $\rightarrow$ `master.practitioner_specialties(id)` |
| | `hr.practitioner_schedules_config` | Aturan kapasitas praktik dokter/terapis per outlet (`max_daily_slots`, `max_weekly_hours`, jam praktik default). | `employee_id`, `outlet_id` |
| | `hr.employee_certifications` | Sertifikat kompetensi spesifik tindakan (misal *Laser Safety Officer*, *Botox & Filler Masterclass*). | `employee_id` |
| | `hr.employee_educations` | Riwayat pendidikan formal & gelar akademik karyawan. | `employee_id` |
| **4. Kompensasi Dasar** | `hr.salary_grades` | Matriks rentang gaji pokok (`min_salary` – `max_salary`) per posisi dan jenjang level. | `position_id`, `job_level_id`, `currency_id` |
| | `hr.employee_salaries` | Gaji pokok individual karyawan aktif saat ini (`basic_salary`) sebagai input utama Payroll. | `employee_id`, `salary_grade_id`, `currency_id` |
| | `hr.allowance_types` | Katalog jenis tunjangan (`FIXED`, `VARIABLE`, `REIMBURSEMENT`) beserta status objek pajak (`is_taxable`). | — |
| | `hr.employee_allowances` | Mapping nominal tunjangan aktif per karyawan beserta periode berlakunya. | `employee_id`, `allowance_type_id`, `currency_id` |
| | `hr.commission_eligibility_rules` | Aturan syarat kelayakan menerima komisi (`BC`, `OM`, `DOCTOR`, `THERAPIST`, `NURSE`, `HOS`, `HOD`) berdasarkan masa kerja & target minimum. | `position_id` |
| **5. Governance & Exit** | `hr.performance_appraisals` | Evaluasi kinerja berkala (KPI score & rating) sebagai dasar kenaikan grade/gaji. | `employee_id`, `reviewer_employee_id` |
| | `hr.disciplinary_actions` | Catatan Surat Peringatan (`SP1`, `SP2`, `SP3`, `SUSPENSION`, `FINE`) yang dapat memengaruhi kelayakan bonus/komisi. | `employee_id`, `issued_by_employee_id` |
| | `hr.termination_reasons` | Master kategori & alasan berakhirnya hubungan kerja (`RESIGNATION`, `TERMINATION`, `RETIREMENT`, `MUTUAL`). | — |
| | `hr.employee_terminations` | Proses *offboarding*, tanggal efektif berhenti, perhitungan pesangon (`severance_amount`), dan status *exit clearance*. | `employee_id` (1:1), `termination_reason_id` |

```mermaid
erDiagram
    EMPLOYEES ||--|| EMPLOYEE_PERSONAL_DETAILS : "1:1 PII & Bank"
    EMPLOYEES ||--o{ EMPLOYEE_ADDRESSES : "alamat"
    EMPLOYEES ||--o{ EMPLOYEE_FAMILIES : "tanggungan PTKP"
    EMPLOYEES ||--o{ EMPLOYEE_ASSIGNMENTS : "penempatan outlet"
    EMPLOYEES ||--o{ EMPLOYEE_CONTRACTS : "kontrak legal"
    EMPLOYEES ||--o| MEDICAL_PRACTITIONER_DETAILS : "STR & SIP"
    EMPLOYEES ||--o{ PRACTITIONER_SCHEDULES_CONFIG : "kuota slot praktik"
    EMPLOYEES ||--o{ EMPLOYEE_SALARIES : "gaji pokok"
    EMPLOYEES ||--o{ EMPLOYEE_ALLOWANCES : "tunjangan"
    EMPLOYEES ||--o| EMPLOYEE_TERMINATIONS : "offboarding"
    JOB_POSITIONS ||--o{ EMPLOYEE_ASSIGNMENTS : "posisi"
    JOB_LEVELS ||--o{ EMPLOYEE_ASSIGNMENTS : "grade"
    SALARY_GRADES ||--o{ EMPLOYEE_SALARIES : "standar rentang"
    ALLOWANCE_TYPES ||--o{ EMPLOYEE_ALLOWANCES : "jenis tunjangan"
```

---

### 3.2 Skema `attendance` — Roster Lintas Cabang, Absensi GPS, Cuti & Lembur (18 Tabel)

Skema `attendance` menjembatani jadwal kerja riil dokter/staf di setiap cabang (termasuk sistem perbantuan antar cabang / *floating shift*) hingga menghasilkan agregat presensi bulanan siap-gaji.

| Sub-Domain | Nama Tabel | Peran & Tanggung Jawab Utama | Mekanisme & Aturan Bisnis |
| :--- | :--- | :--- | :--- |
| **1. Shift & Geofence** | `attendance.shifts` | Definisi jam masuk, jam pulang, toleransi telat (`grace_minutes`), jam istirahat, dan `is_overnight`. | Mendukung validasi keterlambatan otomatis saat `clock_in`. |
| | `attendance.shift_patterns` | Pola rotasi jadwal kerja berkala (misal pola 5-2, 6-1, atau rotasi pagi-siang). | Acuan generator roster bulanan. |
| | `attendance.work_locations` | Titik koordinat GPS (`latitude`, `longitude`) dan `radius_meters` geofencing per outlet. | Memvalidasi keabsahan lokasi absensi mobile/kiosk. |
| | `attendance.holiday_calendars` | Kalender hari libur nasional & cuti bersama tahunan. | Menentukan pengali lembur hari libur & pengecualian potongan alpa. |
| **2. Roster & Swap** | `attendance.work_schedules` | **SSOT Jadwal Kerja Riil:** Menentukan di outlet mana karyawan bertugas pada tanggal tertentu, termasuk flag `is_floating` untuk shift perbantuan cabang lain. | Sumber ketersediaan praktik untuk modul *Booking*. |
| | `attendance.shift_swaps` | Pengajuan & persetujuan tukar jadwal shift antar rekan kerja dengan posisi setara. | Mengubah kepemilikan `work_schedules` setelah `APPROVED`. |
| **3. Log & Presensi** | `attendance.attendance_logs` | Log mentah (*immutable*) setiap event *clock-in/out*, koordinat GPS, foto selfie, `device_id`, dan `is_within_geofence`. | Jejak audit bukti kehadiran fisik. |
| | `attendance.daily_attendances` | Rekap presensi harian terhitung: `total_work_minutes`, `late_minutes`, `early_leave_minutes`, `overtime_minutes`, dan status harian. | 1 baris unik per `(employee_id, work_date)`. |
| | `attendance.attendance_corrections` | Pengajuan koreksi absensi (lupa *clock-in/out*, kendala GPS) beserta persetujuan atasan. | Memperbarui `daily_attendances` dan mencatat ke `attendance_audit_logs`. |
| **4. Cuti & Izin** | `attendance.leave_types` | Katalog jenis cuti/izin (`CUTI_TAHUNAN`, `SAKIT`, `MELAHIRKAN`, `IZIN_KHUSUS`), flag `is_paid`, dan syarat lampiran. | Cuti tidak berbayar (`is_paid = false`) memengaruhi rekap absensi payroll. |
| | `attendance.leave_balances` | Saldo hak cuti tahunan (`entitled_days`, `used_days`, dan kolom terhitung otomatis `remaining_days`). | Terkunci unik per `(employee_id, leave_type_id, period_year)`. |
| | `attendance.leave_requests` | Transaksi pengajuan cuti/izin karyawan beserta dokumen pendukung (surat dokter, dll.). | Saat `APPROVED`, otomatis memperbarui `leave_balances`, `daily_attendances`, dan memblokir slot *Booking*. |
| | `attendance.leave_approvals` | Riwayat persetujuan berjenjang (*multi-level approval*: Kepala Cabang $\rightarrow$ HR Manager). | Merekam keputusan & catatan tiap level approver. |
| **5. Lembur & Dinas** | `attendance.overtime_requests` | Pengajuan Surat Perintah Kerja Lembur (SPKL) sebelum/sesudah jam kerja. | Wajib disetujui sebelum jam lembur diakui Payroll. |
| | `attendance.overtime_logs` | Realisasi durasi lembur terverifikasi (`actual_minutes`) lengkap dengan pengali tarif (`multiplier`: 1.5x / 2x). | Menjadi dasar perhitungan komponen `OVERTIME` di Payroll. |
| | `attendance.official_duties` | Surat tugas dinas luar, pelatihan pusat, pameran/booth event, atau perbantuan ke `target_outlet_id`. | Mengecualikan validasi geofence outlet asal saat bertugas di luar. |
| **6. Agregat & Audit** | `attendance.monthly_attendance_summaries` | Rekap bulanan terkunci (`is_locked`) berisi total hari kerja, menit telat, hari cuti, menit lembur, alpa, dan dinas luar. | **Jembatan resmi ke `payroll.payroll_items`**. |
| | `attendance.attendance_audit_logs` | Jejak audit JSONB atas setiap perubahan manual atau persetujuan koreksi presensi oleh HR/Atasan. | Mencegah manipulasi data absensi menjelang tutup buku gaji. |

---

### 3.3 Skema `payroll` — Penggajian Terintegrasi, BPJS, PPh 21 & Kasbon (11 Tabel)

Skema `payroll` tidak menduplikasi data master gaji di `hr`, melainkan menarik data dari `hr`, `attendance`, dan `commission` untuk menghasilkan perhitungan gaji yang dapat diaudit per baris komponen.

| Nama Tabel | Peran & Tanggung Jawab Utama | Integrasi & Aturan Kritis |
| :--- | :--- | :--- |
| `payroll.payroll_periods` | Definisi periode penggajian (`period_code` misal `2026-12`), rentang tanggal cut-off, `pay_date`, dan siklus status (`OPEN` $\rightarrow$ `LOCKED` $\rightarrow$ `PROCESSED` $\rightarrow$ `PAID` $\rightarrow$ `CLOSED`). | Mengunci periode agar tidak terjadi perhitungan ganda. |
| `payroll.payroll_runs` | Batch pemrosesan gaji per perusahaan atau spesifik `outlet_id` dengan alur persetujuan berjenjang (`DRAFT` $\rightarrow$ `CALCULATED` $\rightarrow$ `REVIEWED` $\rightarrow$ `APPROVED` $\rightarrow$ `PAID`). | Terhubung ke `journal_entry_id` untuk posting beban gaji ke akuntansi. |
| `payroll.payroll_components` | Master komponen `EARNING` (Gaji Pokok, Tunjangan, Lembur, Komisi, Bonus, THR) dan `DEDUCTION` (BPJS Karyawan, PPh 21, Cicilan Kasbon), lengkap dengan flag `is_taxable` dan `is_bpjs_subject`. | Menentukan basis penghasilan bruto pajak & dasar upah BPJS. |
| `payroll.payroll_items` | Ringkasan hasil gaji per karyawan dalam satu `payroll_run` (rekap hari hadir, jam lembur, gaji pokok, total pendapatan, total potongan, `net_salary`, serta snapshot rekening tujuan). | Terkunci unik per `(run_id, employee_id)`. |
| `payroll.payroll_component_lines` | Rincian item penyusun gaji per karyawan beserta jejak sumbernya (`source_type` & `source_id`: merujuk ke `employee_salaries`, `monthly_attendance_summaries`, `commission_runs`, atau `payroll_advance_installments`). | Audit trail lengkap atas setiap rupiah yang diterima/dipotong. |
| `payroll.employee_tax_profiles` | Konfigurasi kebijakan pajak karyawan: status PTKP (`TK/0` s/d `KI/3`), metode pemotongan (`GROSS`, `GROSS_UP`, `NET`), `effective_rate` (TER), dan `tax_exemption_amount`. | Membaca nomor NPWP/NIK langsung dari `hr.employee_personal_details`. |
| `payroll.employee_bpjs_profiles` | Konfigurasi persentase iuran BPJS Kesehatan (1% / 4%), JHT (2% / 3.7%), JP (1% / 2%), JKK (0.24%), JKM (0.30%), dan batas atas upah (`bpjs_ceiling`). | Membaca nomor kartu BPJS langsung dari `hr.employee_personal_details`. |
| `payroll.payroll_advances` | Pengajuan pinjaman/kasbon karyawan (`CASH`, `MEDICAL`, `HOLIDAY`) beserta tenor cicilan (`installment_count`) dan nominal cicilan per periode (`installment_amount`). | Siklus `REQUESTED` $\rightarrow$ `APPROVED` $\rightarrow$ `RELEASED` $\rightarrow$ `PAID_OFF`. |
| `payroll.payroll_advance_installments` | Jadwal & realisasi pemotongan cicilan kasbon pada setiap `payroll_item`. | Otomatis mengubah status kasbon menjadi `PAID_OFF` saat cicilan terakhir terbayar. |
| `payroll.payslips` | Dokumen slip gaji final per karyawan per periode lengkap dengan file PDF (`pdf_url`) dan status konfirmasi baca karyawan (`is_acknowledged`). | Hanya terbit setelah `payroll_run` berstatus `APPROVED`/`PAID`. |
| `payroll.payroll_disbursements` | Instruksi & log eksekusi transfer gaji massal via bank/gateway (`bank_response` JSONB) beserta status pencairan. | Memastikan rekonsiliasi antara `total_net` payroll dengan mutasi rekening bank. |

---

### 3.4 Skema `taxation` — Kepatuhan Perpajakan Indonesia, e-Faktur & Bukti Potong (7 Tabel)

Skema `taxation` memusatkan seluruh kewajiban pajak perusahaan (PPN Keluaran/Masukan, PPh Pasal 21 karyawan/dokter mitra, PPh Pasal 23 jasa vendor, dan PPh Final Pasal 4(2) sewa gedung cabang).

| Nama Tabel | Peran & Tanggung Jawab Utama | Integrasi & Aturan Kritis |
| :--- | :--- | :--- |
| `taxation.tax_subjects` | Registri Wajib Pajak (`COMPANY`, `VENDOR`, `CUSTOMER`, dan `EMPLOYEE`) berisi NPWP/NIK, status PKP (`is_pkp`, `pkp_number`), alamat pajak resmi, dan KPP terdaftar. | Constraint menjamin tepat satu entitas pemilik per baris subjek pajak. |
| `taxation.tax_rates` | Tarif pajak regulasi Indonesia (`PPN`, `PPh21` kategori TER A/B/C, `PPh23`, `PPh4Ayat2`, `PPh22`, `BEA_METERAI`) dengan periode berlaku (`effective_date` – `expiry_date`). | Melengkapi `master.tax_rates` untuk kebutuhan pelaporan SPT & e-Faktur. |
| `taxation.tax_invoices` | Faktur Pajak PPN Keluaran (`OUTGOING` dari penjualan klinik) dan Masukan (`INCOMING` dari tagihan supplier PKP), nomor seri NSFP, nilai DPP (`dp_value`), PPN (`vat_amount`), dan status `e_faktur_status`. | Terhubung ke transaksi penjualan & pembelian serta masa pelaporan SPT (`reported_in_spt`). |
| `taxation.tax_invoice_items` | Rincian baris barang/jasa kena pajak beserta DPP dan PPN per baris faktur pajak. | `UNIQUE (tax_invoice_id, line_no)`. |
| `taxation.withholding_tax_transactions` | Pencatatan seluruh transaksi pemotongan/pemungutan PPh (`PPh21` dari `PAYROLL_RUN`, `PPh23` jasa maintenance/konsultan dari `VENDOR_BILL`, `PPh4Ayat2` sewa outlet) beserta nomor bukti potong (`voucher_number`). | Menjamin `net_amount = gross_amount - tax_amount`. |
| `taxation.tax_return_submissions` | Rekapitulasi & status pelaporan SPT Masa maupun Tahunan (`PPN_1111`, `PPh21_1721`, `PPh23`, `PPh4Ayat2`, `PPh25`, `PPh29`, `CORPORATE_1771`) beserta nomor BPE e-Filing. | `UNIQUE (company_id, spt_type, tax_period)`. |
| `taxation.tax_payments` | Pencatatan penyetoran pajak ke kas negara (`TAX_DUE`, `INSTALLMENT`, `ADVANCE`, `PENALTY`) beserta nomor **BPN** (*Bukti Penerimaan Negara*). | Menutup siklus kewajiban pajak per masa pelaporan. |

---

## 4. Alur Proses Terpadu (End-to-End Sequence Diagram)

Diagram berikut menggambarkan alur sinkronisasi otomatis mulai dari pencatatan jadwal/absensi harian, pemrosesan payroll bulanan, hingga penerbitan bukti potong PPh 21 dan slip gaji:

```mermaid
sequenceDiagram
    autonumber
    actor Emp as Dokter / Staf Klinik
    actor Mgr as Kepala Cabang / HR
    participant ATT as Schema: attendance
    participant HR as Schema: hr
    participant PAY as Schema: payroll
    participant TAX as Schema: taxation

    Note over Emp,ATT: 1. Operasional Harian & Bulanan
    Emp->>ATT: Clock-In & Clock-Out (GPS Geofence + Foto)
    ATT->>ATT: Hitung total_work_minutes & late_minutes (daily_attendances)
    Emp->>ATT: Ajukan Cuti / Lembur (SPKL)
    Mgr->>ATT: Approve Cuti / Verifikasi Lembur
    Mgr->>ATT: Generate & Lock monthly_attendance_summaries (Periode YYYY-MM)

    Note over HR,PAY: 2. Pemrosesan Payroll Run
    Mgr->>PAY: Buat payroll_runs (Status: CALCULATING)
    PAY->>HR: Tarik basic_salary, allowances, PTKP & data bank/NPWP/BPJS
    PAY->>ATT: Tarik monthly_attendance_summaries & overtime_logs
    PAY->>PAY: Hitung BPJS, PPh 21 (TER/PTKP) & Potong Cicilan Kasbon
    PAY-->>Mgr: Payroll Run Status: CALCULATED
    Mgr->>PAY: Review & Approve Payroll Run (Status: APPROVED)

    Note over PAY,TAX: 3. Pencairan, Slip Gaji & Pelaporan Pajak
    PAY->>PAY: Proses payroll_disbursements & Terbitkan payslips PDF
    PAY->>TAX: Generate withholding_tax_transactions (PPh 21 per Karyawan)
    TAX->>TAX: Kompilasi SPT Masa PPh 21 (1721) & Catat Setoran BPN
```

---

## 5. User Stories & Kriteria Penerimaan (Acceptance Criteria)

### Epic 1: Manajemen Profil SDM & Kepatuhan Tenaga Medis (`hr`)
* **US-HR-01 (Onboarding & Penautan Akun):** Sebagai **HR Manager**, saya ingin mendaftarkan profil karyawan baru (identitas, kontak darurat, tanggungan keluarga PTKP, rekening bank) dan menautkannya ke akun login `iam.users`, sehingga staf tersebut memiliki identitas tunggal di seluruh cabang.
  * *Acceptance Criteria:* NIK dan NPWP tersimpan terpusat di `hr.employee_personal_details`; status tanggungan di `hr.employee_families` memvalidasi pemilihan status PTKP (`TK/0` – `K/3`).
* **US-HR-02 (Kontrol Legalitas STR & SIP):** Sebagai **HR / Clinical Compliance Officer**, saya ingin mencatat nomor dan masa berlaku STR serta SIP dokter/perawat dan menerima peringatan otomatis 90/60/30 hari sebelum kedaluwarsa, sehingga klinik terhindar dari risiko pelanggaran izin praktik medis.
  * *Acceptance Criteria:* Sistem mendukung STR seumur hidup (`str_expiry_date = NULL`) maupun STR berjangka; tenaga medis dengan `sip_expiry_date < tanggal_booking` otomatis diblokir dari penjadwalan tindakan.
* **US-HR-03 (Penempatan Lintas Cabang & Kontrak):** Sebagai **HR Manager**, saya ingin mencatat penugasan cabang utama (`is_primary = true`), penugasan cabang tambahan, serta masa berlaku kontrak PKWT/Dokter Mitra, sehingga riwayat mutasi dan peringatan habis kontrak tercatat rapi.

### Epic 2: Roster Kerja, Perbantuan Cabang & Absensi (`attendance`)
* **US-ATT-01 (Roster & Shift Perbantuan / Floating):** Sebagai **Branch Manager**, saya ingin menyusun jadwal shift bulanan per outlet dan menandai jadwal perbantuan dokter/terapis dari cabang lain (`is_floating = true`), sehingga jadwal praktik dokter keliling terbaca akurat oleh resepsionis.
  * *Acceptance Criteria:* Satu karyawan tidak dapat dijadwalkan pada dua outlet berbeda di tanggal dan jam shift yang tumpang tindih.
* **US-ATT-02 (Absensi Berbasis Geofence & Dinas Luar):** Sebagai **Karyawan**, saya ingin melakukan *clock-in/out* melalui aplikasi dengan validasi radius GPS outlet (atau pengecualian jika memiliki surat tugas `official_duties` yang disetujui), sehingga kehadiran tercatat akurat tanpa manipulasi lokasi.
* **US-ATT-03 (Cuti Terintegrasi Jadwal & Rekap Bulanan):** Sebagai **HR Manager**, saya ingin persetujuan pengajuan cuti otomatis memotong `leave_balances`, menandai `daily_attendances` sebagai `ON_LEAVE`, dan mengunci `monthly_attendance_summaries` di akhir periode cut-off sebelum diproses Payroll.

### Epic 3: Penggajian Otomatis, BPJS, PPh 21 & Kasbon (`payroll`)
* **US-PAY-01 (Kalkulasi Gaji Terpadu):** Sebagai **Payroll Specialist**, saya ingin menjalankan *Payroll Run* per periode yang otomatis menarik gaji pokok, tunjangan aktif, lembur terverifikasi, dan komisi disetujui ke dalam `payroll_component_lines`, sehingga perhitungan gaji bebas dari input manual berulang.
* **US-PAY-02 (Perhitungan PPh 21 TER/PTKP & BPJS):** Sebagai **Payroll Specialist**, saya ingin sistem menghitung iuran BPJS (dengan batas atas upah `bpjs_ceiling`) dan PPh Pasal 21 (`GROSS`, `GROSS_UP`, atau `NET`) secara otomatis sesuai profil karyawan.
* **US-PAY-03 (Pemotongan Cicilan Kasbon & Slip Gaji):** Sebagai **Finance & Karyawan**, saya ingin cicilan kasbon (`payroll_advances`) terpotong otomatis pada setiap `payroll_run` hingga lunas (`PAID_OFF`), dan karyawan dapat mengunduh serta mengonfirmasi penerimaan slip gaji digital (`payslips`).

### Epic 4: Kepatuhan Pajak & Pelaporan SPT (`taxation`)
* **US-TAX-01 (Faktur Pajak PPN Keluaran & Masukan):** Sebagai **Tax Officer**, saya ingin mencatat dan memantau faktur pajak keluaran (`OUTGOING`) atas transaksi klinik PKP serta faktur pajak masukan (`INCOMING`) dari supplier beserta status persetujuan e-Faktur.
* **US-TAX-02 (Bukti Potong PPh 21, PPh 23 & PPh 4(2)):** Sebagai **Tax Officer**, saya ingin sistem otomatis membuat draf bukti potong PPh 21 dari `payroll_runs` yang sudah `APPROVED`, serta mencatat pemotongan PPh 23 jasa vendor dan PPh 4(2) sewa gedung cabang.
* **US-TAX-03 (Pelaporan SPT Masa & Rekonsiliasi BPN):** Sebagai **Tax Manager**, saya ingin mengompilasi SPT Masa (`PPN_1111`, `PPh21_1721`, `PPh23`, `PPh4Ayat2`) per perusahaan, mencatat nomor BPE e-Filing, dan mengunggah nomor BPN setoran pajak.

---

## 6. Roadmap Eksekusi & Penyesuaian DDL Sebelum Migrasi

Agar implementasi berjalan mulus tanpa *blocking* antar-skema, eksekusi dibagi menjadi **2 Gelombang (Wave)** dalam Sprint 2:

```mermaid
flowchart LR
    classDef w1 fill:#fef3c7,stroke:#d97706,stroke-width:1.5px,color:#78350f;
    classDef w2 fill:#dbeafe,stroke:#2563eb,stroke-width:1.5px,color:#1e3a8a;

    subgraph W1["GELOMBANG 1 (SPRINT 2A)"]
        M1["1. Patch DDL Tipe FK (INT/UUID)<br/>& Hapus Kolom Redundan"]:::w1
        M2["2. Migrasi Skema hr (22)<br/>& attendance (18)"]:::w1
        M3["3. Backend CRUD + Guard<br/>STR/SIP & Anti-Overlap Shift"]:::w1
        M4["4. Frontend Workspace HR<br/>(Profil, Kontrak, Roster Matrix)"]:::w1
        M1 --> M2 --> M3 --> M4
    end

    subgraph W2["GELOMBANG 2 (SPRINT 2B)"]
        M5["5. Migrasi Skema payroll (11)<br/>& taxation (7)"]:::w2
        M6["6. Payroll Calculation Engine<br/>(BPJS, PPh 21, Kasbon)"]:::w2
        M7["7. Auto-Generate Bukti Potong<br/>& Laporan SPT Masa"]:::w2
        M8["8. Frontend Payroll Run,<br/>Payslip & Tax Dashboard"]:::w2
        M5 --> M6 --> M7 --> M8
    end

    W1 --> W2
```

### Ringkasan Penyesuaian SQL Wajib Sebelum `migrate up`

Sebelum menjalankan file migrasi ke database `erp_db`, terapkan daftar penyesuaian berikut pada skrip DDL awal Anda:

1. **Penyelarasan Tipe Foreign Key ke `master.*` (`INT`) dan `iam.users` (`UUID`):**
   * Ubah tipe kolom `company_id`, `home_outlet_id`, `outlet_id`, `target_outlet_id`, `region_id`, `bank_id`, `bank_account_id`, `department_id`, `specialty_id`, `currency_id`, `device_id`, `vendor_id`, `customer_id`, dan `payment_method_id` dari `UUID` menjadi **`INT`**.
   * Ubah seluruh referensi `REFERENCES master.users(id)` menjadi **`REFERENCES iam.users(id)`**.
2. **Penghapusan Kolom Duplikat di `payroll`:**
   * Hapus `npwp` dari `payroll.employee_tax_profiles` (ambil dari `hr.employee_personal_details.npwp`).
   * Hapus `bpjs_kesehatan_number` dan `bpjs_ketenagakerjaan_number` dari `payroll.employee_bpjs_profiles` (ambil dari `hr.employee_personal_details`).
3. **Perbaikan Constraint `hr.medical_practitioner_details`:**
   * Ganti `chk_sip_expiry` menjadi:
     ```sql
     CONSTRAINT chk_sip_within_str CHECK (
         sip_expiry_date IS NULL OR str_expiry_date IS NULL OR sip_expiry_date <= str_expiry_date
     )
     ```
4. **Penambahan Subjek Pajak Karyawan di `taxation.tax_subjects`:**
   * Tambahkan kolom `employee_id UUID REFERENCES hr.employees(id)` dan perluas `subject_type` menjadi `IN ('COMPANY', 'VENDOR', 'CUSTOMER', 'EMPLOYEE')` serta jadikan `npwp` nullable (dengan fallback `tax_id_number` / NIK karyawan).
5. **Penyesuaian Constraint Kasbon & Index Tunggal Aktif:**
   * Ubah `chk_advance_installment` di `payroll.payroll_advances` menjadi `ABS((installment_amount * installment_count) - amount) <= 1`.
   * Tambahkan *Partial Unique Index* pada `hr.employee_salaries (employee_id) WHERE is_active = true`, `hr.employee_assignments (employee_id) WHERE is_primary = true AND is_active = true`, dan `hr.employee_addresses (employee_id) WHERE is_primary = true`.
6. **Penundaan Hard FK ke Skema Sprint 7:**
   * Pada `payroll.payroll_runs.journal_entry_id` dan `payroll.payroll_items.commission_run_id`, definisikan sebagai `UUID NULL` terlebih dahulu tanpa klausa `REFERENCES` hingga skema `accounting` dan `commission` dibuat pada Sprint 7.