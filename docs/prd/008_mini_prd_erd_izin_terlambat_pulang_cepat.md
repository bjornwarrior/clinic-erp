# Mini PRD & ERD: Fitur Izin Datang Terlambat & Izin Pulang Cepat

| Atribut Dokumen | Detail Spesifikasi | 
| ----- | ----- | 
| **Nama Fitur** | Izin Datang Terlambat (`LATE_ARRIVAL`), Izin Pulang Cepat (`EARLY_LEAVE`) & Perbaikan Log Photo Viewer | 
| **Modul Induk** | Attendance & Time Management (`attendance`) | 
| **Sistem** | Glory Clinic Management System — Enterprise Aesthetic & Health Clinic ERP | 
| **Versi Dokumen** | v1.0 | 
| **Tanggal** | 08 Desember 2026 | 
| **Status** | Siap untuk Implementasi (`Ready for Development`) | 

## 1. Tujuan & Batasan Ruang Lingkup

* **Tujuan Utama:** Menyediakan alur pengajuan dan persetujuan **Izin Datang Terlambat** (`LATE_ARRIVAL`) dan **Izin Pulang Cepat** (`EARLY_LEAVE`) bagi karyawan yang tetap masuk kerja pada hari tersebut, sehingga keterlambatan atau kepulangan awal yang telah disetujui **tidak dihitung sebagai pelanggaran disiplin maupun pemotongan gaji** pada rekap harian maupun rekap bulanan siap-payroll.

* **Batasan Scope (Strict Attendance Focus):**

  1. Seluruh perubahan terfokus pada skema dan kode modul **`attendance`** (ditambah seeding 2 permission IAM baru).

  2. Belum menyentuh kalkulasi slip gaji di modul Payroll, namun memisahkan secara tegas antara **menit tak berizin (*unexcused*)** dan **menit terizin (*excused*)** pada `daily_attendances` serta `monthly_attendance_summaries` agar modul Payroll kelak dapat langsung mengonsumsinya tanpa menghitung ulang.

  3. Tetap **tanpa Stored Procedure / Trigger**—seluruh logika kalkulasi dan rekalkulasi dijalankan di **Go Service Layer** dalam satu transaksi atomik (`DBTX`).

## 2. Aturan Bisnis & Formula Kalkulasi (Go Service Layer)

| Parameter | Izin Datang Terlambat (`LATE_ARRIVAL`) | Izin Pulang Cepat (`EARLY_LEAVE`) | 
| ----- | ----- | ----- | 
| **Acuan Shift** | `shift.start_time` + `shift.grace_minutes` | `shift.end_time` | 
| **Input Waktu Izin** | `permitted_time` = Batas jam kedatangan yang diizinkan (mis. `10:00` pada shift `08:00`) | `permitted_time` = Batas jam kepulangan paling awal yang diizinkan (mis. `15:00` pada shift `17:00`) | 
| **Kondisi Patuh Izin** | `clock_in_at <= permitted_time` → Seluruh keterlambatan dari `start_time` dicatat ke `excused_late_minutes`, sisa **`late_minutes = 0`**, status harian menjadi **`PRESENT`** | `clock_out_at >= permitted_time` → Seluruh pulang cepat hingga `end_time` dicatat ke `excused_early_leave_minutes`, sisa **`early_leave_minutes = 0`** | 
| **Kondisi Melewati Batas Izin** | `clock_in_at > permitted_time` → Selisih `start_time..permitted_time` masuk ke `excused_late_minutes`; selisih `permitted_time..clock_in_at` tetap dihitung sebagai **`late_minutes` (tak berizin)** dan status tetap **`LATE`** | `clock_out_at < permitted_time` → Selisih `permitted_time..end_time` masuk ke `excused_early_leave_minutes`; selisih `clock_out_at..permitted_time` tetap dihitung sebagai **`early_leave_minutes` (tak berizin)** | 
| **Urutan Kejadian** | Mendukung **Pra-Absen** (izin disetujui dulu, lalu saat karyawan *clock-in* otomatis memakai batas `permitted_time`) maupun **Retroaktif** (karyawan sudah *clock-in* dan tercatat `LATE`, lalu izin disetujui dan Go Service langsung menghitung ulang `daily_attendances`) | Mendukung **Pra-Pulang** (izin disetujui sebelum *clock-out*) maupun **Retroaktif** (karyawan sudah *clock-out* dan tercatat `early_leave_minutes`, lalu izin disetujui dan Go Service langsung menghitung ulang `daily_attendances`) | 
| **Validasi & Penguncian** | Maksimal 1 izin `LATE_ARRIVAL` aktif (`PENDING`/`APPROVED`) per karyawan per tanggal; ditolak (`409 Conflict`) jika periode `YYYY-MM` pada `monthly_attendance_summaries` sudah berstatus `is_locked = true` | Maksimal 1 izin `EARLY_LEAVE` aktif (`PENDING`/`APPROVED`) per karyawan per tanggal; ditolak (`409 Conflict`) jika periode `YYYY-MM` sudah terkunci | 

## 3. Dampak ke Rekap Harian & Rekap Bulanan (Acuan Payroll)

### 3.1 Presensi Harian (`attendance.daily_attendances`)

* `late_minutes`: Menyimpan **hanya menit keterlambatan tanpa izin** (dasar sanksi/potongan).

* `early_leave_minutes`: Menyimpan **hanya menit pulang cepat tanpa izin**.

* `excused_late_minutes` *(baru)*: Menyimpan menit terlambat yang ditutupi oleh izin `LATE_ARRIVAL` yang disetujui.

* `excused_early_leave_minutes` *(baru)*: Menyimpan menit pulang cepat yang ditutupi oleh izin `EARLY_LEAVE` yang disetujui.

* `late_permit_id` & `early_leave_permit_id` *(baru)*: Referensi langsung ke tiket izin yang berlaku pada hari tersebut.

### 3.2 Rekap Bulanan (`attendance.monthly_attendance_summaries`)

Saat tombol **"Hitung Ulang Rekap Bulanan"** (`POST /monthly-summaries/generate`) dijalankan:

* `total_late_minutes` = `SUM(late_minutes)` *(murni telat tanpa izin)*.

* `total_early_leave_minutes` *(baru)* = `SUM(early_leave_minutes)` *(murni pulang cepat tanpa izin)*.

* `total_excused_late_minutes` *(baru)* = `SUM(excused_late_minutes)`.

* `total_excused_early_leave_minutes` *(baru)* = `SUM(excused_early_leave_minutes)`.

* `total_time_permit_count` *(baru)* = Jumlah hari kerja dalam bulan tersebut yang menggunakan izin terlambat atau pulang cepat berstatus `APPROVED` (acuan Payroll bila ada batas maksimal frekuensi izin per bulan).

## 4. Kontrak API, RBAC & Audit Log

### 4.1 Permission IAM Baru (2 Izin)

* `attendance:permit:request` — Mengajukan & membatalkan izin terlambat / pulang cepat milik sendiri (diberikan ke seluruh peran karyawan).

* `attendance:permit:approve` — Meninjau & memutuskan (`APPROVED` / `REJECTED`) pengajuan izin tim/cabang (diberikan ke Outlet Manager, HR Manager, dan Super Admin).

### 4.2 Endpoint REST API (`/api/v1/attendance`)

| Metode & Endpoint | Permission | Fungsi & Validasi Utama | 
| ----- | ----- | ----- | 
| `GET /permits` | `attendance:self:read` | Daftar pengajuan izin dengan filter ketat (`search` AJAX debounce 350ms, `outlet_id`, `permit_type`, `status`, `date_from`, `date_to`). | 
| `POST /permits` | `attendance:permit:request` | Pengajuan izin baru (generate nomor `PRM-YYYYMM-XXXX`, validasi anti-duplikat aktif, opsional lampiran bukti, tulis audit `ATTENDANCE_PERMIT` `CREATED`). | 
| `POST /permits/:id/decision` | `attendance:permit:approve` | Keputusan `APPROVED` / `REJECTED` (wajib `decision_note` saat menolak), blokir `409` jika bulan terkunci, *write-through* rekalkulasi `daily_attendances`, tulis audit timestamp approval. | 
| `POST /permits/:id/cancel` | `attendance:permit:request` | Pembatalan pengajuan oleh pemohon selama status masih `PENDING`. | 

### 4.3 Navigasi & UI

* Tambahkan submenu **`Izin Terlambat & Pulang Cepat`** (`/attendance/permits`) di dalam grup sidebar **Attendance**.

* Tampilkan badge keterangan izin disetujui beserta rincian menit terizin vs tak berizin pada **Rekap Harian (`/attendance/daily`)** dan kolom agregatnya pada **Rekap Bulanan (`/attendance/monthly`)**.

## 5. ERD & Spesifikasi Migrasi SQL

### 5.1 Entity Relationship Diagram (ERD)

```
erDiagram
    hr_employees ||--o{ attendance_permits : "mengajukan"
    hr_employees ||--o{ attendance_permits : "menyetujui"
    daily_attendances ||--o| attendance_permits : "izin_terlambat"
    daily_attendances ||--o| attendance_permits : "izin_pulang_cepat"
    daily_attendances }o--|| monthly_attendance_summaries : "diagregasi_bulanan"
    attendance_permits ||--o{ attendance_audit_logs : "diaudit"

    attendance_permits {
        uuid id PK
        varchar permit_number UK
        uuid employee_id FK
        date work_date
        varchar permit_type
        time permitted_time
        int approved_minutes
        text reason
        text attachment_url
        varchar status
        uuid decided_by_employee_id FK
        timestamptz decided_at
        text decision_note
        timestamptz created_at
        timestamptz updated_at
    }

    daily_attendances {
        uuid id PK
        uuid employee_id FK
        date work_date
        int shift_id FK
        timestamptz clock_in_at
        timestamptz clock_out_at
        int total_work_minutes
        int late_minutes
        int early_leave_minutes
        int excused_late_minutes
        int excused_early_leave_minutes
        uuid late_permit_id FK
        uuid early_leave_permit_id FK
        varchar status
        boolean is_verified
    }

    monthly_attendance_summaries {
        uuid id PK
        uuid employee_id FK
        varchar period
        int total_work_days
        int total_late_minutes
        int total_early_leave_minutes
        int total_excused_late_minutes
        int total_excused_early_leave_minutes
        int total_time_permit_count
        numeric total_leave_days
        int total_absent_days
        boolean is_locked
    }

```

### 5.2 DDL Perubahan Skema (`.up.sql`)

```
-- 1. Tabel Transaksi Izin Datang Terlambat & Izin Pulang Cepat (CORE -> UUID)
CREATE TABLE attendance.attendance_permits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    permit_number VARCHAR(30) NOT NULL UNIQUE,
    employee_id UUID NOT NULL REFERENCES hr.employees(id),
    work_date DATE NOT NULL,
    permit_type VARCHAR(20) NOT NULL
        CHECK (permit_type IN ('LATE_ARRIVAL', 'EARLY_LEAVE')),
    permitted_time TIME NOT NULL,
    approved_minutes INT NOT NULL DEFAULT 0 CHECK (approved_minutes >= 0),
    reason TEXT NOT NULL,
    attachment_url TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    decided_by_employee_id UUID REFERENCES hr.employees(id),
    decided_at TIMESTAMPTZ,
    decision_note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Mencegah duplikasi pengajuan aktif (PENDING/APPROVED) untuk tipe & tanggal yang sama
CREATE UNIQUE INDEX uk_attendance_permit_active
    ON attendance.attendance_permits (employee_id, work_date, permit_type)
    WHERE status IN ('PENDING', 'APPROVED');

CREATE INDEX idx_attendance_permits_employee_date
    ON attendance.attendance_permits (employee_id, work_date DESC);

CREATE INDEX idx_attendance_permits_status
    ON attendance.attendance_permits (status, work_date DESC);

-- 2. Tambahan kolom menit terizin & FK izin pada Rekap Harian
ALTER TABLE attendance.daily_attendances
    ADD COLUMN IF NOT EXISTS excused_late_minutes INT NOT NULL DEFAULT 0 CHECK (excused_late_minutes >= 0),
    ADD COLUMN IF NOT EXISTS excused_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (excused_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS late_permit_id UUID REFERENCES attendance.attendance_permits(id),
    ADD COLUMN IF NOT EXISTS early_leave_permit_id UUID REFERENCES attendance.attendance_permits(id);

-- 3. Tambahan kolom agregat pulang cepat & izin waktu pada Rekap Bulanan (Siap-Payroll)
ALTER TABLE attendance.monthly_attendance_summaries
    ADD COLUMN IF NOT EXISTS total_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (total_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_excused_late_minutes INT NOT NULL DEFAULT 0 CHECK (total_excused_late_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_excused_early_leave_minutes INT NOT NULL DEFAULT 0 CHECK (total_excused_early_leave_minutes >= 0),
    ADD COLUMN IF NOT EXISTS total_time_permit_count INT NOT NULL DEFAULT 0 CHECK (total_time_permit_count >= 0);

-- 4. Perbarui CHECK constraint entity_type pada attendance_audit_logs agar menerima ATTENDANCE_PERMIT
ALTER TABLE attendance.attendance_audit_logs
    DROP CONSTRAINT IF EXISTS attendance_audit_logs_entity_type_check;

ALTER TABLE attendance.attendance_audit_logs
    ADD CONSTRAINT attendance_audit_logs_entity_type_check
    CHECK (entity_type IN (
        'WORK_SCHEDULE',
        'DAILY_ATTENDANCE',
        'LEAVE_REQUEST',
        'ATTENDANCE_PERMIT',
        'OVERTIME',
        'CORRECTION',
        'SHIFT_SWAP',
        'OFFICIAL_DUTY',
        'MONTHLY_SUMMARY',
        'SHIFT',
        'SHIFT_PATTERN',
        'WORK_LOCATION',
        'HOLIDAY_CALENDAR',
        'LEAVE_TYPE'
    ));

```

## 6. Perbaikan Bug Viewer Foto di Log Presensi (`/attendance/logs`)

* **Akar Masalah:** Path foto relatif `/uploads/attendance/...` yang disimpan di `attendance.attendance_logs` tidak ter-resolve dengan benar ke static handler backend saat dibuka dari modal preview di halaman `Attendance Logs` (terutama jika reverse proxy hanya meneruskan prefix `/api/*` atau komponen `<img src>` belum melewati helper `resolveFileUrl`).

* **Solusi:**

  1. Daftarkan static file route direktori `uploads` pada **kedua prefix** di Echo (`e.Static("/uploads", "uploads")` dan `e.Static("/api/v1/uploads", "uploads")`).

  2. Pastikan proxy Vite meneruskan `/uploads` ke backend dan modal preview foto di halaman **Log Presensi** menggunakan `resolveFileUrl(log.photo_url)` dengan penanganan error loading (`onError`).

## 7. Prompt Eksekusi untuk Agent (OpenCode / Hermes)

```
# TASK: FIX VIEWER FOTO DI ATTENDANCE LOGS & IMPLEMENTASI FITUR IZIN TERLAMBAT / PULANG CEPAT

Kerjakan **2 item berikut** pada modul `attendance` di branch aktif saat ini (`feat/attendance-module`).

## 0. BOOTSTRAPPING & BATASAN KERAS (STRICT SCOPE LOCK)
1. Baca `./AGENTS.md`, `./DESIGN.md`, `./MEMORY.md`, dan `./CONTEXT.md` (jika ada) terlebih dahulu.
2. **FOKUS KETAT PADA MODUL `attendance`:** Dilarang menyentuh modul lain (`hr`, `payroll`, `master`), kecuali menambahkan 2 permission IAM baru pada migrasi.
3. **TANPA STORED PROCEDURE / TRIGGER:** Seluruh kalkulasi menit terlambat, menit pulang cepat, dan menit terizin wajib dijalankan di **Go Service Layer** dalam transaksi `DBTX` yang sama dengan audit log.

---

## BAGIAN A: PERBAIKI BUG LIHAT BUKTI FOTO DI HALAMAN LOG PRESENSI (`/attendance/logs`)
1. **Backend Static Route (`backend/cmd/api/main.go` / `routes.go`):**
   - Layani direktori `uploads` (ter-mount ke `/storage/uploads`) pada **kedua prefix**: `/uploads` dan `/api/v1/uploads` (`e.Static("/uploads", "uploads")` dan `e.Static("/api/v1/uploads", "uploads")`).
2. **Frontend Proxy & URL Resolver (`frontend/vite.config.ts`, `fileUrl.ts`, `LogsPage.tsx`):**
   - Pastikan proxy Vite meneruskan `/uploads` ke backend API.
   - Pastikan modal preview foto di halaman **Log Presensi (`LogsPage.tsx`)** menggunakan `resolveFileUrl(log.photo_url)` lengkap dengan indikator loading dan pesan fallback informatif jika file tidak tersedia (`onError`).

---

## BAGIAN B: IMPLEMENTASI FITUR IZIN DATANG TERLAMBAT & IZIN PULANG CEPAT

### 1. Migrasi Database (`backend/migrations/<next_timestamp>_add_attendance_time_permits.up.sql` & `.down.sql`)
- Implementasikan tabel `attendance.attendance_permits`, kolom tambahan pada `attendance.daily_attendances` & `attendance.monthly_attendance_summaries`, pembaruan constraint `ATTENDANCE_PERMIT` pada `attendance.attendance_audit_logs`, serta seeding idempoten 2 permission IAM baru (`attendance:permit:request` & `attendance:permit:approve`) sesuai spesifikasi di `docs/prd/008_MINI_PRD_ATTENDANCE_TIME_PERMITS.md`.
- Terapkan migrasi `.up.sql` ke `erp_db` dan uji siklus `.down.sql` → `.up.sql`.

### 2. Backend Go (`domain`, `repository`, `service`, `handler`)
- Tambahkan endpoint `/api/v1/attendance/permits` (`GET`, `POST`, `POST /:id/decision`, `POST /:id/cancel`) dengan filter server-side (`search`, `outlet_id`, `permit_type`, `status`, `date_from`, `date_to`).
- Implementasikan *write-through* rekalkulasi otomatis `late_minutes`, `excused_late_minutes`, `early_leave_minutes`, `excused_early_leave_minutes`, dan `status` pada `daily_attendances` baik saat izin disetujui (`APPROVED`) maupun saat karyawan melakukan `clock-in` / `clock-out`, disertai blokir `409 Conflict` jika periode bulan terkunci dan pencatatan audit log atomik.
- Perbarui agregasi `POST /monthly-summaries/generate` untuk menjumlahkan `total_early_leave_minutes`, `total_excused_late_minutes`, `total_excused_early_leave_minutes`, dan `total_time_permit_count`.

### 3. Frontend React/TS (`frontend/src/modules/attendance/`)
- Tambahkan submenu **`Izin Terlambat & Pulang Cepat`** (`/attendance/permits`) di grup sidebar **Attendance** dan halaman `TimePermitsPage.tsx` (filter ketat + AJAX debounce 350ms, form pengajuan, tombol Setujui/Tolak/Batalkan).
- Tampilkan rincian menit terizin vs tak berizin di **Rekap Harian (`/attendance/daily`)**, kolom agregatnya di **Rekap Bulanan (`/attendance/monthly`)**, dan label Bahasa Indonesia bersih di **Audit Log (`/attendance/audit-logs`)**.

---

## BAGIAN C: VERIFIKASI WAJIB (BUILD + GO TEST + PLAYWRIGHT E2E + COMMIT)
1. Jalankan `cd backend && go build ./... && go vet ./...` serta `DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -v ./internal/modules/attendance/...` → wajib **PASS**.
2. Jalankan `cd frontend && npm run -s build` → wajib **PASS**.
3. Rebuild container: `docker compose up -d --build backend frontend`.
4. Jalankan skill **`playwright`** (`frontend/e2e/attendance-permits-and-photo.spec.ts`) untuk memverifikasi modal foto di `/attendance/logs` (`naturalWidth > 0`) serta alur pengajuan hingga approval Izin Terlambat & Pulang Cepat dan dampaknya ke Rekap Harian, Rekap Bulanan, dan Audit Log (bersihkan data dummy E2E di `afterAll`).
5. Perbarui `docs/ATTENDANCE_MODULE_ARCHITECTURE_AND_GUIDE.md` & `./CONTEXT.md`, lalu commit:
   `feat(attendance): add late arrival & early leave permits with daily/monthly recalculation and fix log photo viewer`

```