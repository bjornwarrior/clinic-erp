# AGENTS.md — Enterprise Aesthetic & Health Clinic ERP

## 1. Ringkasan Stack & Lokasi Workspace
- **Root Proyek:** `/home/farras/project-erp`
- **Backend:** Go (`backend/`), framework Echo (`backend/cmd/api/main.go`), arsitektur modular monolith di `backend/internal/modules/<modul>/{domain,repository,service,handler}`.
- **Frontend:** React + TypeScript + Vite + Tailwind CSS (`frontend/src/modules/<modul>/{types,services,pages,components,hooks}`).
- **Database:** PostgreSQL 15+ di container Docker `erp_postgres` (`db: erp_db`, `user: erp_user`, `pass: erp_secret`).
- **Migrasi & Seeder:** `backend/migrations/` (pasangan `.up.sql` & `.down.sql`) dan `backend/seeds/` (SQL idempoten `ON CONFLICT ... DO UPDATE`).
- **Dokumentasi:** `docs/` menggunakan diagram **Mermaid.js** (`erDiagram`, `sequenceDiagram`, `stateDiagram-v2`) dan panduan pengguna dalam Bahasa Indonesia.

---

## 2. Arsitektur Multi-Schema & Aturan Tipe Data (WAJIB PATUH)
Sistem mencakup multi-company, multi-outlet klinik estetika/kesehatan lintas schema: `master`, `iam`, `hr`, `attendance`, `payroll`, `taxation`, `pos`, `clinic`, dan `logs`.

### Standar Hybrid Primary Key & Foreign Key
1. **Master / Lookup Tables → `INT GENERATED ALWAYS AS IDENTITY`** (di Go: `int` / `*int`, di TS: `number | null`):
   - Contoh: `master.*`, `hr.job_positions`, `hr.job_levels`, `hr.employment_types`, `hr.salary_grades`, `hr.allowance_types`, `hr.commission_eligibility_rules`, `hr.termination_reasons`.
   - Saat SQL `INSERT` ke tabel `INT IDENTITY`, jangan menyertakan kolom `id`.
2. **Core, PII & Transactional Tables → `UUID DEFAULT gen_random_uuid()`** (di Go & TS: `string`):
   - Contoh: `hr.employees`, `hr.employee_personal_details`, `hr.employee_addresses`, `hr.employee_families`, `hr.employee_assignments`, `hr.employee_contracts`, `hr.medical_practitioner_details`, `hr.practitioner_schedules_config`, `hr.employee_schedule_configs`, `hr.employee_educations`, `hr.employee_certifications`, `hr.employee_work_experiences`, `hr.employee_salaries`, `hr.employee_allowances`, `hr.performance_appraisals`, `hr.disciplinary_actions`, `hr.employee_terminations`, serta transaksi POS/Attendance/Payroll/Tax.
3. **Audit Trail Tables → `BIGINT GENERATED ALWAYS AS IDENTITY`** (di Go: `int64`):
   - Contoh: `logs.hr_audit_logs` dan tabel audit terpusat lainnya di schema `logs`.

---

## 3. Aturan Kritis Backend (Go + PostgreSQL)
1. **Same-Transaction Atomicity (`DBTX`):**
   - Seluruh method mutasi repository (`Create`, `Update`, `Delete`, `Deactivate`) wajib menerima interface `exec DBTX` (`tx` maupun pool).
   - Layer Service membuka transaksi `tx`, menjalankan mutasi repository menggunakan `tx`, lalu memanggil `AuditService.Log(ctx, tx, ...)` dengan `tx` yang **sama** (*hard-fail* / `tx.Rollback()` jika audit gagal ditulis).
   - **Larangan `GetByID(r.db, ...)` di dalam `tx`:** Setelah `INSERT` di dalam transaksi, gunakan `RETURNING` atau baca menggunakan `exec` (`tx`) yang sama—jangan membaca lewat `r.db` sebelum `tx.Commit()` agar tidak memicu error `sql.ErrNoRows` ("data tidak ditemukan").
2. **Keamanan Data Sensitif (PII Masking):**
   - Wajib menyamarkan (*mask*) field sensitif (`nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, `bank_account_number`) sebelum menyimpannya ke kolom JSONB `old_values`/`new_values` di `logs.*`.
3. **Aturan Bisnis Spesifik Klinik & Kepatuhan Indonesia:**
   - **Penempatan Cabang (`hr.employee_assignments`):** Hanya boleh ada 1 penempatan `is_primary = true` & `is_active = true` per karyawan. Mengaktifkan/mengubah penempatan menjadi primary wajib men-demote primary lama dalam transaksi yang sama dan menyinkronkan `hr.employees.home_outlet_id`.
   - **Gaji Aktif (`hr.employee_salaries`):** Mengaktifkan gaji baru wajib menonaktifkan gaji aktif sebelumnya dalam transaksi yang sama dan mencatat audit `DEACTIVATED`.
   - **Kepatuhan Medis (`hr.medical_practitioner_details`):** Wajib validasi `sip_expiry_date <= str_expiry_date` saat `str_expiry_date` terisi.
   - **Jadwal Kerja (`hr.employee_schedule_configs`):** Panjang array `work_days` (`SMALLINT[]`, `0=Minggu..6=Sabtu`) wajib sama dengan `work_days_per_week`.
   - **Upload File Foto:** Endpoint `POST /api/hr/uploads/photo` (pre-save) dan `POST /api/hr/employees/:id/photo` menyimpan gambar (`jpeg`/`png`/`webp`, maks `5MB`) ke `backend/uploads/hr/photos/` dan di-serve statis lewat `/uploads/...`.
   - **Payroll & Pajak Indonesia:** Patuhi aturan PPh 21 (TER, PTKP, Gross/Gross-Up/Net), tarif BPJS Kesehatan & Ketenagakerjaan, PPN e-Faktur, Bukti Potong, SPT, serta aturan kelayakan komisi klinik (`BC`, `OM`, `Doctor`, `Therapist`, `Nurse`, `HOS`, `HOD`).

---

## 4. Standar UI/UX Frontend (React + TypeScript)
1. **Grid & Layout:** Gunakan *12-column responsive grid* (`grid-cols-1 md:grid-cols-2 lg:grid-cols-3`), tombol aksi eksplisit (`type="button"`), serta state reset dan *query invalidation* otomatis setiap selesai mutasi.
2. **Normalisasi Payload Form:** Input opsional yang kosong (`""`) untuk tanggal, angka, atau FK dropdown wajib dikonversi menjadi `null` (bukan string kosong atau `0`). Dropdown relasi wajib menggunakan `<select>` dengan label nama entitas, bukan input angka ID manual.
3. **Human-Friendly UI (Bahasa Indonesia):**
   - **Dilarang** menampilkan karakter underscore `_` pada label kolom UI maupun di tampilan Audit Logs (gunakan kamus terjemahan Bahasa Indonesia + fallback *Title Case* tanpa `_`).
   - **Dilarang** menampilkan angka/UUID Foreign Key mentah pada Audit Logs atau tabel daftar—selalu resolve menjadi nama entitas (Nama Cabang, Nama Jabatan, Nama Level, Nama Alasan Terminasi, dll.).
   - **Dilarang** menampilkan *raw JSON dump* atau *horizontal scrollbar* pada Audit Logs; gunakan format Rupiah (`Rp 10.000.000`), tanggal Indonesia (`07 Des 2026`), badge status (`Aktif`/`Nonaktif`, `Utama`/`Sekunder`), dan tabel perbandingan `Sebelum -> Sesudah`.

---

## 5. Standar Wajib Modul (Permanen)
1. **Penamaan File Berbasis Domain:** DILARANG menamai file kode berdasarkan nomor sprint (`sprint31_*`, `sprint32_*`, dst.). Seluruh file `backend` & `frontend` wajib dinamai berdasarkan **domain/fitur bisnisnya** (`transfer_service.go`, `opname_repository.go`, `valuation_handler.go`, `InventoryTransfersPage.tsx`).
2. **KPI Summary Card Sinkron Filter & Cabang Aktif:** Angka kartu KPI di kepala halaman **tidak boleh** menghitung seluruh cabang secara global. Backend harus mengembalikan objek `summary` dengan klausa `WHERE` yang sama dengan daftar (cabang aktif, status, rentang tanggal, pencarian), dan frontend wajib mengirim `activeOutletId` + filter aktif ke query KPI.
3. **Grid Filter 12-Kolom + Rentang Tanggal:** Bar filter wajib memakai `grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end` dengan lebar kolom proporsional (`lg:col-span-2` s/d `lg:col-span-4`), tinggi input seragam, label jelas, dan tombol **Reset Filter** sejajar tanpa overflow. Semua halaman transaksional (Mutasi, Transfer, Stock Opname, Berita Acara Penyesuaian, Riwayat Landed Cost, Purchasing, Sales) wajib punya filter **Dari Tanggal** (`date_from`) dan **Sampai Tanggal** (`date_to`).
4. **Sorting Server-Side Seluruh Kolom:** Setiap tabel utama mendukung siklus `ASC → DESC → default` pada semua kolom lewat `sort_by`/`sort_dir`, dengan **whitelist kolom** di repository Go (tanpa interpolasi input pengguna), `NULLS LAST` untuk tanggal, dan indikator panah + `aria-sort` di header tabel.
5. **Format Selisih Satuan:** Selisih kuantitas opname/penyesuaian wajib ditampilkan per satuan dasar (`+2 VIAL`, `-3 VIAL`, `0 (Sesuai)`, atau `+1 BOX, -4 VIAL`), tidak boleh menjumlahkan lintas satuan.

---

## 6. Gate Verifikasi Wajib Sebelum Selesai
Setiap task hanya boleh dinyatakan selesai jika seluruh perintah berikut lulus 100%:
```bash
# 1. Backend Build & Vet
cd /home/farras/project-erp/backend && go build ./... && go vet ./...

# 2. Backend Integration & Unit Tests (dengan DB aktif, tanpa skip)
cd /home/farras/project-erp/backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -v ./internal/modules/...

# 3. Frontend Type-check & Production Build
cd /home/farras/project-erp/frontend && npm run -s build
```

---

### 7. Memori Persisten Profile: `USER.md` & `MEMORY.md`

Simpan kedua file berikut agar Hermes langsung mengenal gaya kerja dan posisi proyek Anda saat ini:

**`~/.hermes/profiles/clinic-erp/memories/USER.md`**
```markdown
# User Profile — Farras
- **Peran:** Full-Stack Software Engineer & System Architect untuk Enterprise Aesthetic & Health Clinic ERP.
- **Lingkungan Kerja:** Linux desktop, Docker (`erp_postgres`), Git feature branches, VS Code / terminal workflow.
- **Preferensi Eksekusi:**
  - Selalu buat migrasi baru yang reversible daripada mengedit migrasi dasar.
  - Utamakan UX yang bersih, responsif, dan manusiawi dalam Bahasa Indonesia (tanpa istilah database mentah di antarmuka pengguna).
  - Selalu sertakan seeder idempoten, test terisolasi berbasis rollback transaksi, dan dokumentasi arsitektur Mermaid.js.

## 7. CHECKPOINT & RESUME PROTOCOL (WAJIB)

1. **Baca Cepat di Awal Sesi:** Selalu baca `./CONTEXT.md`, `./MEMORY.md`, dan file PRD aktif di `docs/prd/` sebelum menyentuh kode. Jangan memindai seluruh folder proyek jika informasi sudah ada di `CONTEXT.md`.
2. **Tulis Checkpoint Bertahap (Jangan Tunggu Akhir Sprint):** Setiap kali menyelesaikan SATU lapisan berikut dan lulus verifikasinya:
   - **Layer 1 (Database):** Migrasi SQL sukses dijalankan.
   - **Layer 2 (Backend):** Handler/Service selesai + `go build ./...` & `go test` PASS.
   - **Layer 3 (Frontend):** Halaman/komponen selesai + `npm run -s build` PASS.
   - **Layer 4 (E2E & Docs):** Playwright E2E PASS + dokumentasi arsitektur diperbarui.
   Agent **WAJIB** langsung:
   a. Mengubah `[ ]` menjadi `[x]` pada bagian yang selesai di `docs/prd/` aktif.
   b. Memperbarui `./CONTEXT.md` (tetap <= 80 baris) dengan status terkini dan langkah persis berikutnya.
   c. Membuat *incremental git commit* agar progres tersimpan aman jika sesi terhenti.