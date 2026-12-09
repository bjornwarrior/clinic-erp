# Modul Attendance & Time Management — Arsitektur dan Panduan Pengguna

> Branch: `feat/attendance-module` · Schema PostgreSQL: `attendance` · Aplikasi: Enterprise Aesthetic & Health Clinic ERP
>
> Seluruh perhitungan bisnis (Haversine geofence, keterlambatan, durasi kerja, rekalkulasi shift, pemotongan kuota cuti, agregasi bulanan) dijalankan di **Go service layer**. Database hanya menyimpan data dan **tidak** memakai stored procedure/trigger.

---

## 1. Ringkasan Modul

Modul Attendance mengelola siklus kehadiran karyawan klinik dari jadwal hingga rekap siap payroll:

1. **Master data** — shift, pola shift, lokasi geofence, kalender hari libur, jenis cuti.
2. **Roster** — penjadwalan manual dan pembentukan roster otomatis per periode.
3. **Presensi mandiri** — clock-in/clock-out dengan validasi GPS geofence dan foto bukti.
4. **Rekap harian** — write-through `attendance.daily_attendances` yang selalu sudah terhitung.
5. **Koreksi absensi** — pengajuan dan persetujuan perbaikan jam presensi.
6. **Cuti/izin/sakit** — pengajuan, persetujuan, dan pemotongan saldo kuota.
7. **Rekap bulanan** — matriks agregat siap payroll dengan penguncian periode.
8. **Audit log granular** — jejak setiap perubahan dalam transaksi yang sama.

### Prinsip arsitektur

| Prinsip | Implementasi |
| --- | --- |
| Modular monolith | `backend/internal/modules/attendance/{domain,repository,service,handler}` |
| Tanpa stored procedure | Semua kalkulasi di Go (`service/service.go`, `clock_service.go`, dll.) |
| Write-through | `daily_attendances` di-UPSERT dalam transaksi yang sama dengan log/approval |
| Same-transaction atomicity | `repository.DBTX` (`tx` atau pool); audit gagal → seluruh transaksi rollback |
| Hybrid ID | 5 master `INT IDENTITY`, 12 core/transaksi `UUID`, audit `BIGINT IDENTITY` |
| Dashboard read-only | Endpoint GET hanya `SELECT`, tidak menghitung ulang data bisnis |
| Human-friendly audit | `old_values`/`new_values` JSONB di-resolve menjadi nama dan format Rupiah/tanggal Indonesia di UI |

---

## 2. Struktur Direktori

```text
backend/
├── migrations/20261208130000_create_attendance_module.up.sql   # schema + seed permission
├── migrations/20261208130000_create_attendance_module.down.sql # rollback penuh
├── migrations/20261208223000_add_attendance_time_permits.up.sql   # izin waktu + agregat bulanan
├── migrations/20261208223000_add_attendance_time_permits.down.sql # rollback izin waktu
├── seeds/attendance_module_seed.sql                            # seeder idempoten
└── internal/modules/attendance/
    ├── domain/        # model, request, error
    ├── repository/    # DBTX, master, schedule, attendance, permit, correction, leave, monthly, audit, org, options
    ├── service/       # perhitungan & orkestrasi transaksi
    └── handler/       # Echo handler + route + upload

frontend/src/modules/attendance/
├── types/             # tipe TypeScript
├── services/          # attendanceApi (axios)
├── hooks/             # react-query + debounce 350ms
├── components/        # status badge, filter, pagination, modal
├── utils/             # resolveFileUrl untuk bukti foto
└── pages/             # 10 halaman workspace
```

---

## 3. Model Data (ERD)

```mermaid
erDiagram
    hr_employees ||--o{ work_schedules : "dijadwalkan"
    hr_employees ||--o{ attendance_logs : "melakukan"
    hr_employees ||--o{ daily_attendances : "memiliki"
    hr_employees ||--o{ leave_balances : "mempunyai"
    hr_employees ||--o{ leave_requests : "mengajukan"
    hr_employees ||--o{ attendance_corrections : "mengajukan"
    hr_employees ||--o{ attendance_permits : "mengajukan"
    hr_employees ||--o{ monthly_attendance_summaries : "direkap"

    master_outlets ||--o{ work_locations : "memiliki titik"
    master_outlets ||--o{ work_schedules : "menugaskan"
    master_outlets ||--o{ daily_attendances : "mencatat"

    shifts ||--o{ work_schedules : "dipakai"
    shifts ||--o{ daily_attendances : "direferensikan"

    work_locations ||--o{ attendance_logs : "validasi geofence"
    work_schedules ||--o{ daily_attendances : "menghasilkan"
    attendance_logs ||--o{ daily_attendances : "clock-in/out"

    leave_types ||--o{ leave_balances : "kuota"
    leave_types ||--o{ leave_requests : "kategori"
    leave_requests ||--o{ leave_approvals : "riwayat approval"

    daily_attendances ||--o{ attendance_corrections : "dikoreksi"
    daily_attendances ||--o| attendance_permits : "izin_terlambat"
    daily_attendances ||--o| attendance_permits : "izin_pulang_cepat"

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
    }

    shifts {
        int id PK
        varchar code UK
        varchar name
        time start_time
        time end_time
        int grace_minutes
        boolean is_overnight
    }
    work_schedules {
        uuid id PK
        uuid employee_id FK
        int outlet_id FK
        int shift_id FK
        date work_date
        varchar source
        varchar status
    }
    attendance_logs {
        uuid id PK
        uuid employee_id FK
        int work_location_id FK
        varchar log_type
        timestamptz logged_at
        numeric latitude
        numeric longitude
        numeric distance_meters
        text photo_url
        boolean is_within_geofence
    }
    daily_attendances {
        uuid id PK
        uuid employee_id FK
        date work_date
        uuid schedule_id FK
        int shift_id FK
        timestamptz clock_in_at
        timestamptz clock_out_at
        int total_work_minutes
        int late_minutes
        int early_leave_minutes
        varchar status
        boolean is_verified
    }
    leave_balances {
        uuid id PK
        uuid employee_id FK
        int leave_type_id FK
        smallint period_year
        numeric entitled_days
        numeric used_days
        numeric remaining_days
    }
    leave_requests {
        uuid id PK
        varchar leave_number UK
        uuid employee_id FK
        int leave_type_id FK
        date start_date
        date end_date
        numeric days_requested
        varchar status
    }
    leave_approvals {
        uuid id PK
        uuid leave_request_id FK
        uuid approver_employee_id FK
        smallint approval_level
        varchar decision
    }
    attendance_corrections {
        uuid id PK
        uuid employee_id FK
        uuid daily_attendance_id FK
        varchar correction_type
        timestamptz proposed_clock_in_at
        varchar status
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
        boolean is_locked
    }
    attendance_audit_logs {
        bigint id PK
        varchar entity_type
        uuid entity_id
        varchar action
        uuid employee_id FK
        uuid actor_user_id
        text reason
        jsonb old_values
        jsonb new_values
    }
```

### Aturan tipe ID (wajib)

| Kategori | Tabel | Tipe Go/TS |
| --- | --- | --- |
| Master (`INT IDENTITY`) | `shifts`, `shift_patterns`, `work_locations`, `holiday_calendars`, `leave_types` | `int` / `number` |
| Core & transaksi (`UUID`) | `work_schedules`, `shift_swaps`, `attendance_logs`, `daily_attendances`, `attendance_corrections`, `attendance_permits`, `leave_balances`, `leave_requests`, `leave_approvals`, `overtime_*`, `official_duties`, `monthly_attendance_summaries` | `string` |
| Audit (`BIGINT IDENTITY`) | `attendance_audit_logs` | `int64` / `number` |

---

## 4. Alur Presensi Mandiri (GPS + Foto)

```mermaid
sequenceDiagram
    autonumber
    actor K as Karyawan
    participant UI as Frontend (Attendance Clock)
    participant API as Echo Handler
    participant SVC as Go Service
    participant DB as PostgreSQL

    K->>UI: Buka halaman Presensi Mandiri
    UI->>API: GET /attendance/clock/today
    API->>SVC: ClockToday(actor)
    SVC->>DB: Resolve employee via hr.employees.user_id
    SVC->>DB: SELECT jadwal + rekap + lokasi kerja
    SVC-->>UI: jadwal, shift, geofence, can_clock_in/out

    K->>UI: Pilih foto + Deteksi Lokasi (GPS)
    UI->>API: POST /attendance/uploads/photo (multipart)
    API-->>UI: /uploads/attendance/YYYY-MM/xxx.jpg

    K->>UI: Tekan Clock-In
    UI->>API: POST /attendance/clock-in {lat,lng,photo_url}
    API->>SVC: ClockIn(actor, request)
    SVC->>DB: BEGIN
    SVC->>DB: INSERT attendance_logs (distance, within_geofence)
    SVC->>DB: Hitung late_minutes (shift + grace) di Go
    SVC->>DB: UPSERT daily_attendances (write-through)
    SVC->>DB: INSERT attendance_audit_logs
    alt audit gagal
        SVC->>DB: ROLLBACK seluruh transaksi
        SVC-->>UI: 500 + pesan gagal
    else sukses
        SVC->>DB: COMMIT
        SVC-->>UI: rekap harian terbaru
    end
```

Aturan penting:

- Foto **wajib** diambil langsung dari kamera perangkat melalui `getUserMedia` (selfie), dikirim sebagai `multipart/form-data`. Format `jpeg/png/webp`, maksimal 5MB, tersimpan di volume `storage/uploads/attendance/YYYY-MM/`.
- Presensi di luar radius geofence **tetap dicatat** dengan `is_within_geofence = false` dan ditandai untuk verifikasi atasan.
- Jarak dihitung dengan **Haversine** (`HaversineMeters`) di Go.
- `late_minutes` dihitung terhadap `shift.start_time + grace_minutes`; `early_leave_minutes` terhadap `shift.end_time`; `total_work_minutes` dari selisih clock-in/out.

---

## 5. Perubahan Shift pada Rekap Harian (Recalculation + Audit)

```mermaid
sequenceDiagram
    autonumber
    actor A as Atasan / HR
    participant UI as Summary Daily
    participant API as PATCH /attendance/daily-summaries/:id/shift
    participant SVC as Go Service
    participant DB as PostgreSQL

    A->>UI: Klik "Ubah Shift" + isi alasan
    UI->>API: { shift_id, reason }
    API->>SVC: EditDailyShift(actor, dailyID, req)
    SVC->>DB: BEGIN
    SVC->>DB: SELECT daily + shift (FOR UPDATE / same tx)
    SVC->>DB: IsPeriodLocked(employee, work_date[:7])
    alt periode terkunci
        SVC->>DB: ROLLBACK
        SVC-->>UI: 409 Conflict (periode payroll terkunci)
    end
    SVC->>SVC: Hitung ulang late, early_leave, status (Go)
    SVC->>DB: ApplyDailyRecalculation (UPDATE)
    SVC->>DB: SyncScheduleShift (work_schedules)
    SVC->>DB: INSERT audit SHIFT_CHANGED + reason
    SVC->>DB: COMMIT
    SVC-->>UI: rekap terbaru
```

Ketentuan:

- Endpoint dilindungi permission `attendance:daily:edit_shift`.
- `reason` **wajib** diisi; kosong → `422`.
- Periode bulan yang sudah dikunci payroll → `409 Conflict`.
- Roster `work_schedules` ikut disinkronkan agar sumber kebenaran jadwal tetap konsisten.
- Audit `entity_type = DAILY_ATTENDANCE`, `action = SHIFT_CHANGED`, menyimpan nilai sebelum/sesudah (`shift_name`, `late_minutes`, `early_leave_minutes`, `status`).

---

## 6. Alur Cuti / Izin / Sakit

```mermaid
sequenceDiagram
    autonumber
    actor K as Karyawan
    actor A as Atasan
    participant API as Attendance API
    participant SVC as Go Service
    participant DB as PostgreSQL

    K->>API: POST /attendance/leave-requests
    API->>SVC: CreateLeaveRequest
    SVC->>DB: BEGIN
    SVC->>DB: Validasi employee, jenis cuti, tanggal
    SVC->>DB: NextLeaveNumber + INSERT leave_requests (PENDING)
    SVC->>DB: INSERT audit CREATED
    SVC->>DB: COMMIT

    A->>API: POST /attendance/leave-requests/:id/decision
    API->>SVC: DecideLeaveRequest(APPROVED)
    SVC->>DB: BEGIN
    SVC->>DB: Validasi kuota (remaining_days >= days_requested)
    SVC->>DB: AddUsedLeaveDays (pemotongan kuota)
    SVC->>DB: InsertLeaveApproval + UpdateLeaveRequestStatus
    SVC->>DB: UpsertDailyStatusRange → ON_LEAVE pada tanggal cuti
    SVC->>DB: INSERT audit APPROVED
    SVC->>DB: COMMIT
```

Status pengajuan cuti:

```mermaid
stateDiagram-v2
    [*] --> DRAFT: dibuat sebagai draf
    DRAFT --> PENDING: dikirim
    [*] --> PENDING: langsung diajukan
    PENDING --> APPROVED: disetujui (kuota dipotong)
    PENDING --> REJECTED: ditolak
    PENDING --> CANCELLED: dibatalkan
    APPROVED --> TAKEN: cuti dijalani
    REJECTED --> [*]
    CANCELLED --> [*]
    TAKEN --> [*]
```

Aturan:

- Approval memotong `used_days`; `remaining_days` adalah kolom generated di database.
- Kuota tidak cukup → error `INSUFFICIENT_LEAVE_QUOTA`.
- Approval juga menandai `daily_attendances` pada rentang tanggal sebagai `ON_LEAVE` (hanya baris yang belum memiliki clock-in).
- Lampiran cuti sakit diunggah ke `/attendance/uploads/attachment` (multipart, maks 5MB).

---

## 7. Rekap Bulanan & Penguncian Payroll

```mermaid
stateDiagram-v2
    [*] --> Open: rekap dihitung (generate)
    Open --> Locked: LOCKED (wajib alasan)
    Locked --> Open: UNLOCKED (wajib alasan)
    Locked --> Locked: generate ditolak / data tidak berubah
```

- `POST /attendance/monthly-summaries/generate` mengagregasi `daily_attendances` per karyawan/periode di Go, lalu UPSERT `monthly_attendance_summaries`.
- `POST /attendance/monthly-summaries/lock` mengunci/membuka seluruh baris periode (opsional per outlet). `reason` wajib.
- Selama terkunci:
  - Edit shift → `409 Conflict`.
  - Koreksi presensi pada periode terkunci ditolak.
  - UPSERT rekap bulanan tidak menimpa baris terkunci (klausa `WHERE is_locked = false`).
- Setiap aksi lock/unlock menulis audit `action = LOCKED` / `UNLOCKED`.
- Izin waktu (`LATE_ARRIVAL` / `EARLY_LEAVE`) pada periode terkunci ditolak `409 Conflict`, baik saat pengajuan maupun keputusan.

### 7.1 Izin Datang Terlambat & Pulang Cepat (`attendance_permits`)

Tabel transaksi UUID `attendance.attendance_permits` menyimpan tiket izin satu tanggal kerja:

| Kolom | Keterangan |
| --- | --- |
| `permit_number` | Nomor unik `PRM-YYYYMM-XXXX` |
| `employee_id`, `work_date` | Pemohon dan tanggal kerja |
| `permit_type` | `LATE_ARRIVAL` (datang terlambat) atau `EARLY_LEAVE` (pulang cepat) |
| `permitted_time` | Batas jam kedatangan / kepulangan yang diizinkan |
| `approved_minutes` | Menit yang diizinkan (dihitung dari batas shift) |
| `reason`, `attachment_url` | Alasan wajib dan lampiran pendukung opsional |
| `status` | `PENDING`, `APPROVED`, `REJECTED`, `CANCELLED` |
| `decided_by_employee_id`, `decided_at`, `decision_note` | Jejak keputusan atasan |

Saat izin disetujui, service menghitung ulang `daily_attendances` dalam transaksi yang sama: `excused_late_minutes` / `excused_early_leave_minutes` menyimpan menit terizin, sedangkan `late_minutes` / `early_leave_minutes` hanya menyisakan menit **tanpa izin**. `late_permit_id` dan `early_leave_permit_id` menautkan tiket yang berlaku. Perhitungan yang sama dipakai saat karyawan clock-in/clock-out (pra-absen maupun retroaktif).

Agregasi bulanan menambahkan `total_early_leave_minutes`, `total_excused_late_minutes`, `total_excused_early_leave_minutes`, dan `total_time_permit_count` (jumlah hari kerja berizin) sehingga Payroll tidak perlu menghitung ulang.

---

## 8. Audit Log Granular

Tabel `attendance.attendance_audit_logs` mencatat:

| Kolom | Keterangan |
| --- | --- |
| `entity_type` | `WORK_SCHEDULE`, `DAILY_ATTENDANCE`, `LEAVE_REQUEST`, `ATTENDANCE_PERMIT`, `OVERTIME`, `CORRECTION`, `SHIFT_SWAP`, `OFFICIAL_DUTY`, `MONTHLY_SUMMARY`, `SHIFT`, `SHIFT_PATTERN`, `WORK_LOCATION`, `HOLIDAY_CALENDAR`, `LEAVE_TYPE` |
| `action` | `CREATED`, `UPDATED`, `SHIFT_CHANGED`, `APPROVED`, `REJECTED`, `CANCELLED`, `VERIFIED`, `LOCKED`, `UNLOCKED` |
| `reason` | Alasan wajib untuk aksi sensitif (edit shift, lock, koreksi) |
| `actor_user_id` | User IAM pelaku perubahan |
| `old_values` / `new_values` | JSONB nilai sebelum/sesudah (PII tetap disamarkan bila ada) |

Master ber-ID `INT` diaudit dengan UUID deterministik (`uuid.NewSHA1` atas `attendance.<kind>:<id>`) agar `entity_id` tetap bertipe `UUID` sesuai skema.

Di UI, audit **tidak** menampilkan JSON mentah, UUID, atau ID FK. Nilai di-resolve menjadi nama entitas, format tanggal Indonesia, dan tabel perbandingan **Sebelum → Sesudah**.

---

## 9. API & Permission

Semua route berada di bawah `/api/v1/attendance` dan memerlukan JWT (`mw.Authenticate`).

| Method | Path | Permission |
| --- | --- | --- |
| GET | `/options` | `attendance:self:read` |
| GET | `/clock/today` | `attendance:self:read` |
| POST | `/clock-in`, `/clock-out` | `attendance:self:clock` |
| POST | `/uploads/photo` | `attendance:self:clock` |
| POST | `/uploads/attachment` | `attendance:leave:request` |
| GET | `/schedules` | `attendance:self:read` |
| POST | `/schedules`, `/schedules/generate` | `attendance:roster:manage` |
| PUT | `/schedules/:id` | `attendance:roster:manage` |
| GET | `/daily-summaries`, `/logs` | `attendance:self:read` |
| PATCH | `/daily-summaries/:id/shift` | `attendance:daily:edit_shift` |
| POST | `/daily-summaries/:id/verify` | `attendance:daily:edit_shift` |
| GET | `/corrections` | `attendance:correction:request` |
| POST | `/corrections` | `attendance:correction:request` |
| POST | `/corrections/:id/decision` | `attendance:correction:approve` |
| GET | `/leave-balances`, `/leave-requests` | `attendance:self:read` |
| POST | `/leave-balances` | `attendance:master:manage` |
| POST | `/leave-requests` | `attendance:leave:request` |
| POST | `/leave-requests/:id/decision` | `attendance:leave:approve` |
| GET | `/permits` | `attendance:self:read` |
| POST | `/permits` | `attendance:permit:request` |
| POST | `/permits/:id/decision` | `attendance:permit:approve` |
| POST | `/permits/:id/cancel` | `attendance:permit:request` |
| POST | `/permits/uploads/attachment` | `attendance:permit:request` |
| GET | `/monthly-summaries` | `attendance:monthly:read` |
| POST | `/monthly-summaries/generate`, `/lock` | `attendance:monthly:lock` |
| GET | `/shifts`, `/shift-patterns`, `/work-locations`, `/holidays`, `/leave-types` | `attendance:self:read` |
| POST/PUT/DELETE | master di atas | `attendance:master:manage` |
| GET | `/audit-logs` | `attendance:audit:read` |

### Permission IAM (15 izin, module `attendance`)

`attendance:self:read`, `attendance:self:clock`, `attendance:leave:request`, `attendance:leave:approve`, `attendance:permit:request`, `attendance:permit:approve`, `attendance:correction:request`, `attendance:correction:approve`, `attendance:outlet:read`, `attendance:daily:edit_shift`, `attendance:master:manage`, `attendance:roster:manage`, `attendance:monthly:read`, `attendance:monthly:lock`, `attendance:audit:read`.

---

## 10. Antarmuka Pengguna (10 Halaman)

Grup sidebar **Attendance** berdiri sendiri (dipisah dari grup HR):

| Route | Halaman | Fungsi utama |
| --- | --- | --- |
| `/attendance/clock` | Presensi Mandiri | Clock-in/out GPS + selfie webcam langsung |
| `/attendance/daily` | Summary Daily | Filter server-side, edit shift, verifikasi, rincian menit terizin |
| `/attendance/monthly` | Monthly Summary | Matriks payroll, kolom izin waktu, hitung ulang, lock/unlock |
| `/attendance/logs` | Log Presensi | Log mentah GPS + viewer bukti foto |
| `/attendance/schedules` | Roster & Jadwal | Roster manual & generator otomatis |
| `/attendance/leaves` | Cuti & Izin | Pengajuan, approval, saldo kuota |
| `/attendance/permits` | Izin Terlambat & Pulang Cepat | Pengajuan, approval, pembatalan izin waktu |
| `/attendance/corrections` | Koreksi Absensi | Pengajuan & keputusan koreksi |
| `/attendance/master` | Master Attendance | CRUD shift/pola/lokasi/libur/jenis cuti |
| `/attendance/audit-logs` | Audit Log | Riwayat perubahan Sebelum → Sesudah |

Standar UI yang diterapkan:

- Bahasa Indonesia, tanpa karakter `_` pada label & audit.
- Tidak menampilkan UUID/ID FK mentah — selalu nama entitas.
- Grid responsif 12 kolom (`grid-cols-1 md:grid-cols-2 lg:grid-cols-3`).
- Pencarian server-side dengan debounce **350ms**, tombol **Terapkan Filter** dan **Reset Filter**.
- Setiap mutasi me-reset state dan meng-invalidate query terkait.

---

## 11. Seeder Idempoten

`backend/seeds/attendance_module_seed.sql` dapat dijalankan berulang tanpa menggandakan data:

```bash
docker exec -i erp_postgres psql -U erp_user -d erp_db -v ON_ERROR_STOP=1 \
  < backend/seeds/attendance_module_seed.sql
```

Isi seeder:

- 5 master shift: `REG`, `PAGI`, `SIANG`, `SORE`, `MALAM`.
- 3 pola shift (`P5H2`, `P6H1`, `FLX`).
- 2 lokasi geofence outlet HQ (koordinat Jakarta).
- 15 hari libur nasional & cuti bersama 2026.
- 5 jenis cuti (`CT`, `SK`, `IZ`, `CB`, `MT`).
- Konfigurasi jadwal untuk seluruh karyawan aktif (Senin–Jumat 08:00–17:00).
- Saldo kuota cuti tahun berjalan & berikutnya.
- Roster bulan lalu dan bulan berjalan + log presensi + rekap harian.
- Contoh pengajuan cuti, approval, koreksi, rekap bulanan, dan audit awal.

Semua `INSERT` memakai `ON CONFLICT ... DO UPDATE` / `NOT EXISTS`, sehingga aman dijalankan berulang.

---

## 12. Pengujian & Gate Verifikasi

```bash
# 1. Build & vet
cd backend && go build ./... && go vet ./...

# 2. Integration + unit test (tanpa skip)
cd backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" \
  go test -v ./internal/modules/...

# 3. Frontend type-check + production build
cd frontend && npm run -s build

# 4. E2E (stack docker harus berjalan)
cd frontend && npx playwright test e2e/attendance-module.spec.ts
cd frontend && npx playwright test e2e/attendance-improvements.spec.ts
cd frontend && npx playwright test e2e/attendance-permits-and-photo.spec.ts
```

Cakupan test Go (`attendance_integration_test.go`, `permit_integration_test.go`, rollback-safe):

- Tipe hybrid ID: master `integer`, core `uuid`, audit `bigint`.
- Kalkulasi Go: Haversine, geofence, keterlambatan, pulang cepat, durasi kerja, status, rentang periode.
- Kalkulasi izin waktu: menit terizin vs tanpa izin, pra-absen dan retroaktif untuk `LATE_ARRIVAL` & `EARLY_LEAVE`.
- Penolakan mutasi izin saat periode payroll terkunci (`ErrPeriodLocked`).
- CRUD master same-transaction read (`RETURNING`, bukan `r.db`).
- Roster + rekap harian write-through + rekalkulasi shift + audit.
- Kuota cuti (pemotongan & penolakan over-quota), approval history.
- Koreksi (create + decide).
- Rekap bulanan + penguncian periode (data terkunci tidak berubah).
- Agregasi bulanan izin waktu (`total_excused_*`, `total_time_permit_count`).
- Audit CHECK constraint hard-fail, dengan savepoint agar transaksi luar tetap dapat dipakai.

Cakupan E2E (`attendance-module.spec.ts`, `attendance-improvements.spec.ts`, `attendance-permits-and-photo.spec.ts`):

- Grup navigasi Attendance dan seluruh halaman render tanpa endpoint gagal.
- Pencarian Summary Daily ter-debounce dan dikirim ke server.
- Modal Edit Shift mewajibkan alasan sebelum tombol simpan aktif.
- Master & Audit menampilkan nama manusia, bukan ID/JSON mentah.
- Presensi mandiri webcam selfie + GPS (tanpa input file), filter tanggal harian/roster.
- Viewer bukti foto Log Presensi (`naturalWidth > 0`).
- Alur izin terlambat & pulang cepat: pengajuan → approval → rekap harian → agregasi bulanan → audit.

---

## 13. Panduan Pengguna Singkat

### Karyawan

1. Buka **Attendance → Presensi Mandiri**.
2. Ambil selfie lewat kamera, tunggu lokasi GPS terdeteksi, lalu **Clock-In**.
3. Saat pulang, ambil selfie ulang dan tekan **Clock-Out**.
4. Ajukan izin datang terlambat / pulang cepat melalui **Izin Terlambat & Pulang Cepat**, cuti/izin melalui **Cuti & Izin**, atau koreksi presensi melalui **Koreksi Absensi** bila lupa clock.

### Atasan / HR

1. **Roster & Jadwal** — bentuk roster otomatis per bulan; sesuaikan shift manual bila perlu.
2. **Rekap Harian** — pantau kehadiran, ubah shift (wajib alasan), verifikasi presensi di luar geofence.
3. **Cuti & Izin** — setujui/tolak pengajuan; kuota otomatis dipotong saat disetujui.
4. **Koreksi Absensi** — tinjau usulan jam dan setujui/tolak.
5. **Rekap Bulanan** — hitung ulang, lalu kunci periode sebelum payroll.
6. **Audit Log** — telusuri seluruh perubahan beserta alasan dan pelakunya.

---

## 14. Catatan Operasional

- Zona waktu operasional: `Asia/Jakarta` (`WIB`, `time.FixedZone`), dipakai konsisten di service dan seeder.
- File upload tersaji publik melalui `/uploads/attendance/...` dan `/api/v1/uploads/attendance/...`; proxy Vite meneruskan kedua prefix ke backend.
- Migrasi `down` mengembalikan DDL legacy `attendance` dan menyambungkan kembali FK payroll lama.
- Endpoint lama attendance di modul HR telah dihapus; modul HR hanya menyisakan `ScheduleRepository` untuk kebutuhan jadwal praktisi medis.
