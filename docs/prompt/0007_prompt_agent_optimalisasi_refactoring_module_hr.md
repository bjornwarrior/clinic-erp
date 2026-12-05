# AGENT EXECUTION PROMPT: AUDIT, REFACTORING & OPTIMALISASI MODULE HR (`hr` & `logs`)

## ROLE & OBJECTIVE
Bertindaklah sebagai **Principal Full-Stack Software Architect, Database Engineer, dan UI/UX Systems Designer**.
Tugas Anda adalah melakukan **audit menyeluruh, perbaikan arsitektur tipe data, penyelesaian seluruh fitur CRUD (terutama fitur Edit), implementasi tabel baru, integrasi centralized audit logging, pembuatan seeder, pengujian aman (*isolated/transactional*), serta pembaruan dokumentasi (Mermaid.js)** khusus untuk **Module / Schema HR (`hr` & `logs`)** pada sistem ERP AestheticCare / Glory Clinic Management System.

Pastikan seluruh perubahan sinkron secara *end-to-end* dari:
**Database (PostgreSQL 15+) $\rightarrow$ Backend (Repository, Service, Handler/Controller, DTO, Validator) $\rightarrow$ Frontend (TypeScript Types, API Client, State, UI/UX Grid & Forms) $\rightarrow$ Seeders & Automated Tests $\rightarrow$ Documentation**.

---

## RINGKASAN MASALAH YANG HARUS DISELESAIKAN
Berdasarkan hasil evaluasi implementasi Module HR saat ini, selesaikan 6 temuan utama berikut beserta kebutuhan tambahannya:
1. **Inkonsistensi Tipe Data ID (`INT` vs `UUID` vs `BIGINT`):** Menyelaraskan tipe Primary Key dan Foreign Key dari database hingga ke model Backend dan interface Frontend.
2. **Data Kontak & Foto Identitas pada `hr.employees`:** Menambahkan kolom `email`, `phone_number`, dan `image_url_person` (selain `photo_url`).
3. **Keterbatasan Fitur Edit (Update):** Melengkapi operasi `UPDATE` (`PUT`/`PATCH`) beserta modal/drawer form edit di seluruh fitur HR yang sebelumnya hanya mendukung *Create/Read*.
4. **Manajemen Penempatan Cabang (`hr.employee_assignments`):** Menyediakan fitur Tambah & Edit penempatan cabang dengan kejelasan status **Cabang Utama (`is_primary = true`)** vs **Cabang Sekunder (`is_primary = false`)** beserta periode berlakunya (`effective_from` s/d `effective_to`).
5. **Tabel HR yang Belum Terimplementasi & Kebutuhan Jadwal Umum:**
   - Mengimplementasikan penuh `hr.employee_educations`, `hr.employee_certifications`, dan `hr.practitioner_schedules_config`.
   - Menambahkan tabel baru `hr.employee_work_experiences` (riwayat pengalaman kerja).
   - Menambahkan tabel baru `hr.employee_schedule_configs` (duplikasi/adaptasi aturan jadwal kerja mingguan untuk karyawan non-praktisi/umum guna memetakan jumlah hari kerja dalam seminggu, mis. 5 atau 6 hari kerja).
6. **Centralized Audit Logging (`logs.hr_audit_logs`):** Mengimplementasikan pencatatan jejak perubahan data HR secara terpusat di dalam schema `logs` (bukan di schema `hr`) lengkap dengan UI penampil riwayat auditnya.

---

## PHASE 0: GIT WORKFLOW & CODEBASE DISCOVERY (WAJIB PERTAMA)
1. **Isolasi Pekerjaan di Branch Baru:**
   - Periksa status Git saat ini (`git status`, `git branch -a`).
   - Pastikan *working tree* bersih, lalu buat dan pindah ke branch baru sebelum melakukan perubahan kode atau skema apa pun:
     ```bash
     git checkout -b feat/hr-module-optimization-audit-logs
     ```
   - Gunakan *atomic commits* yang deskriptif setiap kali menyelesaikan satu fase (mis. `chore(db): ...`, `feat(backend): ...`, `feat(frontend): ...`, `test(hr): ...`, `docs(hr): ...`).
2. **Analisis Codebase Eksisting:**
   - Pindai folder migrasi SQL, struktur backend (entities/models, repositories, services, controllers, routes, middlewares), struktur frontend (types, hooks/services, pages, components), seeders, unit/integration tests, dan file dokumentasi yang sudah ada.
   - Buat pemetaan (*mapping*) file mana saja yang terdampak oleh perubahan tipe data ID dan penambahan kolom/tabel baru sebelum mulai menulis kode.

---

## PHASE 1: STANDARDISASI DATABASE & FILE MIGRASI
Buat file migrasi database baru yang aman dan *reversible* (`*.up.sql` dan `*.down.sql`) mengikuti aturan arsitektur berikut:

### 1.1 Standardisasi Hybrid ID (`INT` vs `UUID` vs `BIGINT`)
Pastikan seluruh tabel di schema `hr` dan seluruh *foreign key* yang merujuk kepadanya (termasuk di schema `attendance`, `payroll`, `taxation`, dan `logs`) mematuhi aturan berikut:
- **`INT GENERATED ALWAYS AS IDENTITY` — 7 Tabel Master / Katalog / Aturan HR:**
  - `hr.job_positions`
  - `hr.job_levels`
  - `hr.employment_types`
  - `hr.salary_grades`
  - `hr.allowance_types`
  - `hr.commission_eligibility_rules`
  - `hr.termination_reasons`
  - *(Semua Foreign Key ke schema `master.*` seperti `company_id`, `outlet_id`, `bank_id`, `region_id`, `department_id`, `specialty_id`, `currency_id` juga wajib bertipe `INT`).*
- **`UUID PRIMARY KEY DEFAULT gen_random_uuid()` — 17 Tabel Inti, Profil PII & Transaksi HR:**
  - `hr.employees`, `hr.employee_personal_details`, `hr.employee_addresses`, `hr.employee_families`, `hr.employee_assignments`, `hr.employee_contracts`, `hr.medical_practitioner_details`, `hr.practitioner_schedules_config`, `hr.employee_schedule_configs`, `hr.employee_certifications`, `hr.employee_educations`, `hr.employee_work_experiences`, `hr.employee_salaries`, `hr.employee_allowances`, `hr.performance_appraisals`, `hr.disciplinary_actions`, `hr.employee_terminations`.
- **`BIGINT GENERATED ALWAYS AS IDENTITY` — High-Volume Append-Only Audit Log:**
  - `logs.hr_audit_logs`

### 1.2 Pembaruan Tabel `hr.employees`
Pastikan `hr.employees` memuat kolom kontak dan foto identitas berikut:
```sql
ALTER TABLE hr.employees
    ADD COLUMN IF NOT EXISTS email VARCHAR(255),
    ADD COLUMN IF NOT EXISTS phone_number VARCHAR(30),
    ADD COLUMN IF NOT EXISTS photo_url TEXT,
    ADD COLUMN IF NOT EXISTS image_url_person TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS uk_employees_email
    ON hr.employees(LOWER(email)) WHERE email IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_employees_phone_number
    ON hr.employees(phone_number) WHERE phone_number IS NOT NULL;
```
*Catatan pemisahan fungsi foto:* `photo_url` digunakan untuk avatar/foto profil sistem, sedangkan `image_url_person` digunakan untuk foto formal/wajah karyawan untuk kebutuhan identitas & berkas kepegawaian.

### 1.3 Penambahan Tabel Pengalaman Kerja (`hr.employee_work_experiences`)
Implementasikan DDL berikut:
```sql
CREATE TABLE IF NOT EXISTS hr.employee_work_experiences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    company_name VARCHAR(200) NOT NULL,
    position VARCHAR(150) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_work_experience CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX IF NOT EXISTS idx_emp_work_experiences_employee
    ON hr.employee_work_experiences(employee_id, start_date DESC);
```

### 1.4 Pemetaan Jadwal Kerja Mingguan Karyawan Umum (`hr.employee_schedule_configs`)
Pertahankan `hr.practitioner_schedules_config` khusus untuk aturan kapasitas & kuota slot praktik tenaga medis (`max_daily_slots`, `max_weekly_hours`, `day_of_week`, `start_time`, `end_time`), dan buat tabel pendamping `hr.employee_schedule_configs` untuk memetakan pola hari kerja mingguan bagi **seluruh karyawan (termasuk non-praktisi: kasir, admin, operasional, manajemen, dll.)**:
```sql
CREATE TABLE IF NOT EXISTS hr.employee_schedule_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    work_days_per_week SMALLINT NOT NULL DEFAULT 5 CHECK (work_days_per_week BETWEEN 1 AND 7),
    work_days SMALLINT[] NOT NULL DEFAULT '{1,2,3,4,5}', -- 0=Minggu, 1=Senin .. 6=Sabtu
    max_weekly_hours NUMERIC(6,2) DEFAULT 40.00 CHECK (max_weekly_hours > 0),
    default_start_time TIME,
    default_end_time TIME,
    is_flexible_shift BOOLEAN NOT NULL DEFAULT false,
    effective_from DATE NOT NULL DEFAULT CURRENT_DATE,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_emp_sched_cfg_period CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT chk_emp_sched_cfg_time CHECK (default_end_time IS NULL OR default_start_time IS NULL OR default_end_time > default_start_time),
    CONSTRAINT chk_emp_sched_cfg_days_len CHECK (cardinality(work_days) = work_days_per_week)
);

CREATE INDEX IF NOT EXISTS idx_emp_sched_cfg_employee
    ON hr.employee_schedule_configs(employee_id, is_active);
CREATE INDEX IF NOT EXISTS idx_emp_sched_cfg_outlet
    ON hr.employee_schedule_configs(outlet_id, is_active);
```

### 1.5 Centralized Audit Logs di Schema `logs` (`logs.hr_audit_logs`)
Pastikan tabel audit log HR berada di dalam schema `logs` (dan hapus/migrasikan jika sebelumnya sempat diletakkan di schema `hr`):
```sql
CREATE SCHEMA IF NOT EXISTS logs;

CREATE TABLE IF NOT EXISTS logs.hr_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(40) NOT NULL
        CHECK (entity_type IN (
            'EMPLOYEE',
            'EMPLOYEE_PERSONAL_DETAIL',
            'EMPLOYEE_ADDRESS',
            'EMPLOYEE_FAMILY',
            'EMPLOYEE_ASSIGNMENT',
            'EMPLOYEE_CONTRACT',
            'MEDICAL_PRACTITIONER_DETAIL',
            'PRACTITIONER_SCHEDULE_CONFIG',
            'EMPLOYEE_SCHEDULE_CONFIG',
            'EMPLOYEE_CERTIFICATION',
            'EMPLOYEE_EDUCATION',
            'EMPLOYEE_WORK_EXPERIENCE',
            'EMPLOYEE_SALARY',
            'EMPLOYEE_ALLOWANCE',
            'PERFORMANCE_APPRAISAL',
            'DISCIPLINARY_ACTION',
            'EMPLOYEE_TERMINATION',
            'JOB_POSITION',
            'JOB_LEVEL',
            'EMPLOYMENT_TYPE',
            'SALARY_GRADE',
            'ALLOWANCE_TYPE',
            'COMMISSION_ELIGIBILITY_RULE',
            'TERMINATION_REASON'
        )),
    entity_id VARCHAR(50) NOT NULL,                     -- UUID (entitas inti/karyawan) atau INT (katalog master)
    employee_id UUID REFERENCES hr.employees(id) ON DELETE SET NULL, -- subjek karyawan terdampak (NULL jika katalog master)
    action VARCHAR(20) NOT NULL
        CHECK (action IN (
            'CREATED','UPDATED','DELETED',
            'ACTIVATED','DEACTIVATED',
            'APPROVED','REJECTED','CANCELLED',
            'RENEWED','EXPIRED','TERMINATED','CLEARED'
        )),
    actor_user_id UUID REFERENCES iam.users(id),
    actor_employee_id UUID REFERENCES hr.employees(id) ON DELETE SET NULL,
    changed_fields TEXT[],                              -- daftar nama kolom yang berubah
    old_values JSONB,
    new_values JSONB,
    reason TEXT,                                        -- alasan perubahan (revisi gaji, mutasi, perubahan rekening, SP)
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_hr_audit_entity ON logs.hr_audit_logs(entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_hr_audit_employee ON logs.hr_audit_logs(employee_id, created_at DESC) WHERE employee_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_hr_audit_actor_user ON logs.hr_audit_logs(actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_hr_audit_created_at ON logs.hr_audit_logs(created_at DESC);
```

---

## PHASE 2: BACKEND REFACTORING, FULL CRUD & AUDIT ENGINE
1. **Audit & Penyelarasan Tipe Data Model/DTO/Validator:**
   - Perbarui seluruh *struct/model/schema*, *request/response DTO*, dan *route parameter parser* agar membedakan `UUID` (string) untuk 17 tabel inti dan `INT` (integer) untuk 7 tabel master lookup HR serta seluruh FK `master.*`.
   - Tambahkan dukungan penuh untuk `email`, `phone_number`, `photo_url`, dan `image_url_person` pada endpoint `GET` (List & Detail), `POST`, dan `PUT`/`PATCH` karyawan (termasuk endpoint upload/update foto `image_url_person` dan `photo_url` jika modul storage tersedia).
2. **Lengkapi Endpoint `UPDATE` (`PUT`/`PATCH`) di Seluruh Sub-Modul HR:**
   - Pastikan **100% entitas HR** memiliki operasi `CREATE`, `READ` (List & Detail), `UPDATE` (Edit), dan `DELETE`/`DEACTIVATE`:
     - Identitas Utama (`employees`) & Detail PII (`employee_personal_details`).
     - Alamat (`employee_addresses` — jaga *single primary guard* `uk_emp_addresses_primary` saat mengubah `is_primary = true`).
     - Keluarga/PTKP (`employee_families`).
     - Penempatan Cabang (`employee_assignments`) & Kontrak Kerja (`employee_contracts`).
     - Detail Tenaga Medis (`medical_practitioner_details` — validasi `sip_expiry_date <= str_expiry_date` apabila `str_expiry_date IS NOT NULL`).
     - Konfigurasi Jadwal Praktisi (`practitioner_schedules_config`) & Konfigurasi Jadwal Mingguan Karyawan (`employee_schedule_configs` — validasi `cardinality(work_days) == work_days_per_week`).
     - Riwayat Pendidikan (`employee_educations`), Sertifikasi (`employee_certifications`), dan Riwayat Pengalaman Kerja (`employee_work_experiences`).
     - Gaji Pokok (`employee_salaries` — jaga *single active guard* `uk_emp_salaries_active`), Tunjangan (`employee_allowances`), Evaluasi KPI (`performance_appraisals`), Surat Peringatan (`disciplinary_actions`), Offboarding (`employee_terminations`), serta 7 tabel Master Lookup HR.
3. **Aturan Bisnis Transaksional Penempatan Cabang (`hr.employee_assignments`):**
   - Pada saat `CREATE` maupun `UPDATE` penempatan cabang:
     - Dukung pengaturan status **Utama (`is_primary = true`)** dan **Sekunder (`is_primary = false`)**, serta periode berlaku **`effective_from`** dan **`effective_to`** (nullable jika masih berlaku).
     - Jika penempatan baru/yang diedit diset menjadi `is_primary = true` dan `is_active = true`, jalankan dalam satu *database transaction* untuk menurunkan status penempatan utama sebelumnya menjadi `is_primary = false` (dan mengisi `effective_to` jika belum diisi), sehingga *partial unique index* `uk_emp_assignments_primary` selalu terpenuhi secara atomik, sekaligus memperbarui `hr.employees.home_outlet_id`.
4. **Centralized Audit Logger Service (`logs.hr_audit_logs`):**
   - Buat *service/helper* audit terpusat yang dipanggil setiap kali terjadi mutasi (`CREATE`, `UPDATE`, `DELETE`, `ACTIVATED`, `DEACTIVATED`, dll.) pada salah satu dari 24 entitas HR.
   - Hitung secara otomatis array `changed_fields`, simpan snapshot `old_values` dan `new_values` (JSONB), isi `employee_id`, `actor_user_id`, `actor_employee_id`, dan `reason`.
   - **PII Masking Guard:** Sebelum menyimpan `old_values`/`new_values` untuk entitas `EMPLOYEE_PERSONAL_DETAIL`, lakukan *masking* otomatis pada field `nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, dan `bank_account_number` (mis. hanya tampilkan 4 digit terakhir `************1234`).
   - Sediakan endpoint API:
     - `GET /api/hr/audit-logs` (filter berdasarkan `entity_type`, `employee_id`, `actor_user_id`, `action`, `date_from`, `date_to`, + pagination).
     - `GET /api/hr/employees/:id/audit-logs` (riwayat perubahan khusus satu karyawan).

---

## PHASE 3: OPTIMALISASI FRONTEND & DESAIN UI/UX HR
1. **Sinkronisasi TypeScript Interfaces & API Hooks:**
   - Perbarui seluruh definisi tipe TypeScript di frontend agar selaras dengan tipe data baru (`string` untuk `UUID`, `number` untuk `INT`), termasuk field `email`, `phone_number`, `photo_url`, `image_url_person`, `work_experiences`, dan `employee_schedule_configs`.
2. **Arsitektur Tata Letak Grid & Navigasi HR (12-Column Responsive Grid):**
   - Pertahankan estetika UI/UX yang sudah baik, namun rapikan struktur grid 12 kolom (`grid-cols-1 md:grid-cols-2 lg:grid-cols-3`, `gap-4` / `gap-6`) agar form berkapasitas besar mudah dipindai, tidak bertumpuk, dan nyaman diakses:
     - **Halaman Direktori Karyawan (`Employees List`):** Tampilkan foto (`photo_url` / `image_url_person`), nama lengkap, NIP, kontak langsung (`email` & `phone_number` dengan ikon), cabang utama, jabatan, badge status kepegawaian, serta tombol aksi **Lihat Detail / Edit**.
     - **Halaman Workspace Karyawan 360° (`Employee Detail & Edit`):** Gunakan pola *Master-Detail Split Grid*:
       - **Panel Ringkasan Kiri (3–4 kolom):** Menampilkan avatar (`photo_url`), preview foto identitas formal (`image_url_person`) dengan tombol ganti foto, nama, NIP, kontak cepat (`email` & `phone_number`), badge status kerja, cabang utama aktif, serta tombol aksi cepat.
       - **Area Kerja Bertab Kanan (8–9 kolom):**
         1. **Tab Profil, Kontak & PII:**
            - Form grid 2–3 kolom dengan tombol **Edit Profil** untuk mengubah nama, `email`, `phone_number`, `photo_url`, `image_url_person`, tanggal lahir, gender, status pernikahan, dan status aktif.
            - Kartu **Data PII & Rekening Payroll** dengan fitur *reveal/mask* dan tombol **Edit PII**.
            - Daftar **Alamat** (badge `Alamat Utama` + tombol `+ Tambah` & `Edit`) dan **Keluarga / Tanggungan PTKP** (tombol `+ Tambah` & `Edit`).
         2. **Tab Penempatan Cabang & Kontrak:**
            - **Manajemen Penempatan Cabang:** Tampilkan kartu/tabel yang membedakan secara visual antara **Cabang Utama (`Primary`)** dan **Cabang Sekunder / Perbantuan (`Secondary`)**, posisi, level, dan periode berlaku (`effective_from` s/d `effective_to` atau `Aktif Sekarang`). Sediakan Modal/Drawer **Tambah & Edit Penempatan** lengkap dengan *switch/toggle* **Penempatan Utama vs Sekunder**, dropdown cabang/jabatan/level, dan *date picker* periode efektif (`effective_from` & `effective_to`).
            - **Kontrak Kerja:** Daftar kontrak lengkap dengan fitur `+ Tambah`, `Edit`, dan `Perpanjang Kontrak`.
         3. **Tab Kualifikasi, Pendidikan & Pengalaman Kerja:**
            - Tiga bagian terstruktur dengan tombol `+ Tambah` dan `Edit` pada setiap baris/kartu:
              - **Riwayat Pendidikan (`hr.employee_educations`)**
              - **Sertifikasi Keahlian (`hr.employee_certifications`)** dilengkapi badge status masa berlaku (*Valid* / *Segera Kedaluwarsa* / *Expired*)
              - **Riwayat Pengalaman Kerja (`hr.employee_work_experiences`)** ditampilkan dalam bentuk *vertical career timeline* (perusahaan, jabatan, rentang tanggal masuk–keluar / *Saat Ini*, dan deskripsi).
         4. **Tab Jadwal Kerja & Kepatuhan Medis:**
            - **Pemetaan Hari Kerja Mingguan (`hr.employee_schedule_configs`):** Tersedia untuk **semua karyawan** dengan pemilih hari kerja interaktif (`Senin` s/d `Minggu`), indikator otomatis jumlah hari kerja seminggu (`5 Hari Kerja` / `6 Hari Kerja` / custom), jam kerja default, outlet tugas, dan periode berlaku—dilengkapi fitur `+ Tambah` & `Edit`.
            - **Lisensi Medis STR/SIP & Konfigurasi Slot Praktisi (`hr.medical_practitioner_details` & `hr.practitioner_schedules_config`):** Form Edit STR/SIP beserta peringatan validasi tanggal kedaluwarsa, serta grid pengaturan kuota slot harian (`max_daily_slots`) dan jam praktik per outlet untuk dokter/terapis.
         5. **Tab Kompensasi, KPI & Kedisiplinan:** Manajemen Gaji Pokok, Tunjangan, Penilaian Kinerja, Surat Peringatan (SP1–SP3), dan Offboarding—seluruhnya dilengkapi modal/drawer **Edit**.
         6. **Tab Riwayat Perubahan / Audit Log (`logs.hr_audit_logs`):** Menampilkan *timeline* audit khusus karyawan tersebut yang memuat nama aktor pengubah, timestamp, badge aksi (`CREATED`/`UPDATED`/`DELETED`), perbandingan nilai lama vs nilai baru (`changed_fields`), dan alasan perubahan (`reason`).
     - **Halaman Pengaturan Master Data HR:** Menyediakan antarmuka CRUD penuh (Tambah, Edit, Aktifkan/Nonaktifkan) untuk seluruh 7 katalog `INT` HR (`Jabatan`, `Jenjang/Grade`, `Jenis Ikatan Kerja`, `Matriks Gaji`, `Jenis Tunjangan`, `Aturan Kelayakan Komisi`, `Alasan Terminasi`).

---

## PHASE 4: SEEDER IDEMPOTENT & PENGUJIAN AMAN
1. **Pembuatan & Eksekusi Seeder (`Idempotent`):**
   - Buat/perbarui file seeder HR menggunakan query *upsert* (`ON CONFLICT ... DO UPDATE`) agar aman dijalankan berulang kali tanpa menimbulkan duplikasi data.
   - Isi data komprehensif yang mencerminkan operasional klinik kecantikan:
     - Seluruh 7 tabel master lookup HR (`job_positions`, `job_levels`, `employment_types`, `salary_grades`, `allowance_types`, `commission_eligibility_rules`, `termination_reasons`).
     - Minimal 6 karyawan lintas peran (Dokter Estetika, Perawat Medis, Beautician/Terapis, Kasir, Outlet Manager, HR Admin) lengkap dengan `email`, `phone_number`, `photo_url`, `image_url_person`, detail PII, alamat, keluarga, **penempatan cabang utama dan cabang sekunder dengan tanggal efektif**, kontrak, data STR/SIP, jadwal praktisi, konfigurasi hari kerja mingguan karyawan umum (pola 5 hari & 6 hari kerja), riwayat pendidikan, sertifikasi, riwayat pengalaman kerja, gaji, tunjangan, dan entri awal pada `logs.hr_audit_logs`.
   - **Jalankan seeder** ke database pengembangan dan verifikasi seluruh relasinya.
2. **Pengujian Aman (*Isolated / Rollback-Safe Testing*):**
   - Tulis dan jalankan *automated tests* (unit & integration tests) menggunakan **database test terisolasi** atau **transaksi SQL yang otomatis di-`ROLLBACK` di akhir setiap test case** sehingga tidak merusak data pengembangan/produksi.
   - Pastikan skenario kritis berikut teruji dan lulus 100%:
     - Kesesuaian tipe ID (`INT` vs `UUID` vs `BIGINT`) di seluruh endpoint HR.
     - Operasi Edit (`UPDATE`) pada `employees` (`email`, `phone_number`, `image_url_person`), `employee_assignments` (pergantian status `is_primary` utama/sekunder & rentang tanggal `effective_from`/`effective_to`), `employee_schedule_configs`, `practitioner_schedules_config`, `employee_educations`, `employee_certifications`, dan `employee_work_experiences`.
     - Validasi *constraint* medis (`sip_expiry_date <= str_expiry_date`) dan validasi jumlah hari kerja (`cardinality(work_days) == work_days_per_week`).
     - Verifikasi otomatis bahwa setiap mutasi data HR menghasilkan catatan akurat di `logs.hr_audit_logs` dengan `changed_fields` terisi dan field PII tersamarkan (*masked*).

---

## PHASE 5: DOKUMENTASI ARSITEKTUR & PANDUAN PENGGUNAAN (MERMAID.JS)
Buat/perbarui dokumentasi lengkap modul HR (mis. `docs/HR_MODULE_ARCHITECTURE_AND_GUIDE.md`) dalam Bahasa Indonesia yang jelas dan sistematis, memuat:
1. **Diagram ERD & Arsitektur Skema (`mermaid erDiagram`):** Memvisualisasikan 24 tabel pada schema `hr` beserta hubungannya ke `logs.hr_audit_logs`, `master.*`, dan `iam.users` dengan anotasi tipe PK/FK (`UUID`, `INT`, `BIGINT`).
2. **Diagram Alur Sistem (`mermaid sequenceDiagram` & `stateDiagram-v2`):**
   - *Sequence Diagram:* Alur proses Edit Data HR $\rightarrow$ Validasi Backend $\rightarrow$ Transaksi DB $\rightarrow$ PII Masking $\rightarrow$ Pencatatan `logs.hr_audit_logs`.
   - *State Diagram:* Siklus status kepegawaian dan mekanisme pergantian penempatan cabang Utama vs Sekunder.
3. **Panduan Penggunaan Fitur HR (User Manual):** Penjelasan langkah demi langkah yang mudah dipahami oleh tim HR/Admin untuk:
   - Mengelola data profil, kontak (`email`, `phone_number`), dan foto identitas (`image_url_person`).
   - Mengatur mutasi/penempatan cabang utama dan cabang sekunder beserta periode efektifnya.
   - Memetakan hari kerja mingguan karyawan umum (5/6 hari kerja) maupun kuota slot jadwal praktisi medis.
   - Menambahkan dan memperbarui riwayat pendidikan, sertifikasi keahlian, serta riwayat pengalaman kerja.
   - Memantau jejak perubahan data karyawan melalui fitur Audit Log.

---

## FINAL DELIVERABLES CHECKLIST
Di akhir pekerjaan, laporkan secara ringkas dan terstruktur:
1. Nama branch Git baru (`feat/hr-module-optimization-audit-logs`) beserta daftar *commit* yang dibuat.
2. Ringkasan perbaikan tipe data (`INT` vs `UUID` vs `BIGINT`) di Database, Backend, dan Frontend.
3. Daftar file migrasi (`*.up.sql` & `*.down.sql`) dan hasil eksekusi seeder.
4. Ringkasan fitur Edit, UI/UX grid, dan integrasi `logs.hr_audit_logs` yang telah selesai diimplementasikan.
5. Hasil eksekusi seluruh *automated tests* dan lokasi file dokumentasi Mermaid.js yang telah diperbarui.