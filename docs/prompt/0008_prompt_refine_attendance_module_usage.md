# TASK: IMPLEMENTASI END-TO-END MODUL ATTENDANCE (GLORY CLINIC ERP)

Bangun modul **Attendance, Shift Roster, Geofencing & Leave Management (`attendance`)** secara lengkap (*Database → Backend Go → Frontend React/TS → Seeder → Integration & Playwright E2E Tests → Dokumentasi Mermaid.js*) di atas branch baru `feat/attendance-module`.

---

## 0. DOKUMEN ACUAN WAJIB (BACA TERLEBIH DAHULU)

Sebelum menulis kode apa pun, baca dan jadikan seluruh file berikut sebagai kontrak spesifikasi & desain:
1. **PRD Modul Attendance:** Baca seluruh isi file `docs/prd/007_*` (gunakan pencarian file `docs/prd/007*`).
2. **Referensi Komponen & Layout UI (Google Stitch JSX):** Baca seluruh file JSX/kode referensi di dalam folder `docs/referensces/stich` dan adaptasikan struktur visual, kartu metrik, kalender, serta tata letak tabelnya ke dalam sistem desain proyek.
3. **Design System Proyek:** Baca `./DESIGN.md` dan patuhi seluruh CSS variables (`--primary`, `--border-card`, `--text-primary`, dll.), tipografi, 12-column responsive grid, dan komponen reusable di `frontend/src/components/ui.tsx`.
4. **Aturan Arsitektur Proyek:** Baca `./AGENTS.md` dan inspeksi pola implementasi modul `hr` (`backend/internal/modules/hr/` dan `frontend/src/modules/hr/`) sebagai acuan konsistensi struktur folder, `DBTX` transaction, dan error handling.

---

## 1. ATURAN ARSITEKTUR & BATASAN KERAS (MANDATORY)

1. **DILARANG Menggunakan Stored Procedure (SP) / Trigger Kalkulasi di PostgreSQL:**
   - Seluruh logika bisnis—perhitungan jarak GPS (*Haversine*), toleransi & menit keterlambatan (`late_minutes`), durasi kerja (`total_work_minutes`), rekalkulasi otomatis saat shift diubah di Summary Daily, pemotongan kuota cuti, serta agregasi bulanan—wajib dieksekusi di **Go Service Layer**.
2. **Write-Through & Pre-Computed Daily Summary:**
   - Setiap transaksi (*Clock-In*, *Clock-Out*, *Edit Shift*, *Approval Koreksi*, *Approval Cuti*) langsung menghitung dan melakukan `UPSERT` ke `attendance.daily_attendances` dalam transaksi yang sama, sehingga dashboard & kalender harian cukup melakukan `SELECT` terindeks tanpa agregasi berat saat dibaca.
3. **Standar Hybrid ID:**
   - **5 Tabel Master/Lookup (`INT GENERATED ALWAYS AS IDENTITY`):** `shifts`, `shift_patterns`, `work_locations` (`outlet_id INT`), `holiday_calendars`, `leave_types`.
   - **12 Tabel Inti & Transaksional (`UUID DEFAULT gen_random_uuid()`):** `work_schedules`, `shift_swaps`, `attendance_logs`, `daily_attendances`, `attendance_corrections`, `leave_balances`, `leave_requests`, `leave_approvals`, `overtime_requests`, `overtime_logs`, `official_duties`, `monthly_attendance_summaries` (seluruh FK ke master `attendance.*` dan `master.outlets`/`master.devices` bertipe `INT`).
   - **1 Tabel Audit Trail (`BIGINT GENERATED ALWAYS AS IDENTITY`):** `attendance.attendance_audit_logs`.
4. **Same-Transaction Atomicity (`DBTX`):**
   - Setiap mutasi data wajib membuka `tx`, menjalankan query repository pada `tx`, dan menulis `attendance.attendance_audit_logs` pada `tx` yang **sama** (*hard-fail* / rollback jika audit gagal). Jangan pernah membaca record baru menggunakan pool `r.db` sebelum `tx.Commit()`.
5. **Penyimpanan File Terpisah di Root `/storage`:**
   - Simpan foto bukti *Clock-In/Out* dan lampiran surat dokter/cuti ke `/storage/uploads/attendance/YYYY-MM/` (di dalam container ter-mount ke `uploads/attendance/YYYY-MM/`). Wajib upload file via `multipart/form-data`, **dilarang** menyediakan input teks URL manual.
6. **Standar Bahasa Indonesia & UX Bersih:**
   - Dilarang menampilkan karakter underscore (`_`), raw JSON dump, maupun angka/UUID ID mentah di seluruh UI dan Audit Logs. Seluruh referensi (`shift_id`, `outlet_id`, `leave_type_id`, `employee_id`) wajib di-resolve menjadi nama manusiawi.

---

## 2. RENCANA EKSEKUSI BERURUTAN (ATOMIC COMMITS PER FASE)

### FASE 1: Database Migration (`attendance` Schema) & IAM RBAC Permissions
1. Periksa nomor urut migrasi terakhir di `backend/migrations/`, lalu buat pasangan migrasi baru:
   - `backend/migrations/<timestamp>_create_attendance_module.up.sql`
   - `backend/migrations/<timestamp>_create_attendance_module.down.sql`
2. Implementasikan ke-18 tabel skema `attendance` sesuai spesifikasi di `docs/prd/007_*` (termasuk `CHECK` constraint `attendance_audit_logs` yang mendukung `WORK_SCHEDULE`, `DAILY_ATTENDANCE`, `LEAVE_REQUEST`, `OVERTIME`, `CORRECTION`, `SHIFT_SWAP`, `OFFICIAL_DUTY`, `MONTHLY_SUMMARY` serta aksi `CREATED`, `UPDATED`, `SHIFT_CHANGED`, `APPROVED`, `REJECTED`, `CANCELLED`, `VERIFIED`, `LOCKED`, `UNLOCKED`).
3. Tambahkan seeding permission IAM (`attendance:self:clock`, `attendance:self:read`, `attendance:leave:request`, `attendance:correction:request`, `attendance:outlet:read`, `attendance:daily:edit_shift`, `attendance:leave:approve`, `attendance:correction:approve`, `attendance:master:manage`, `attendance:roster:manage`, `attendance:monthly:lock`, `attendance:monthly:read`, `attendance:audit:read`) secara idempoten ke `iam.permissions` & mapping role yang relevan.
4. Terapkan migrasi ke `erp_db` (`postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable`) dan verifikasi seluruh tabel & tipe kolom PK/FK.
5. Commit: `feat(attendance): add attendance schema migration and IAM RBAC permissions`.

---

### FASE 2: Backend Go — Master Data, Roster Generator & Web Clock-In/Out (IAM + GPS + Foto)
1. Bangun struktur modul `backend/internal/modules/attendance/{domain,repository,service,handler}` dan daftarkan routes di `/api/v1/attendance`:
   - **5 Master Attendance:** CRUD lengkap + soft-deactivate (`shifts`, `shift_patterns`, `work_locations`, `holiday_calendars`, `leave_types`) dengan same-tx audit.
   - **Jadwal & Generator Roster (`work_schedules`):** `GET /schedules`, `POST /schedules` (satuan), `POST /schedules/generate` (otomatis membaca hari kerja mingguan karyawan dari `hr.employee_schedule_configs` dan melewati tanggal merah `holiday_calendars`), `PUT /schedules/:id`. Setiap pembuatan dan perubahan jadwal wajib menulis audit `WORK_SCHEDULE`.
   - **Web Clock-In & Clock-Out (`GET /clock/today`, `POST /clock/in`, `POST /clock/out`):**
     - Ekstrak `user_id` dari konteks JWT login IAM → resolve ke `hr.employees.id` (`employee_id`) otomatis (tolak jika karyawan tidak ditemukan atau status `RESIGNED`/`TERMINATED`).
     - Terima `multipart/form-data` (`latitude`, `longitude`, `outlet_id` opsional jika floating, dan file foto `photo`).
     - Hitung jarak GPS aktual terhadap `attendance.work_locations` menggunakan formula **Haversine** untuk menentukan `is_within_geofence`.
     - Simpan foto ke `uploads/attendance/YYYY-MM/` dan lakukan *write-through* kalkulasi (`late_minutes`, `early_leave_minutes`, `total_work_minutes`, `status`) ke `attendance.daily_attendances` dalam satu transaksi.
2. Verifikasi `cd backend && go build ./... && go vet ./...`, lalu commit:
   `feat(attendance): implement attendance masters, roster generator, and IAM GPS photo clock-in/out`.

---

### FASE 3: Backend Go — Summary Daily (Inline Edit Shift), Corrections, Leave Approval, Monthly Lock & Granular Audit Logs
1. **Summary Daily & Inline Edit Shift (`GET /daily-summaries`, `PATCH /daily-summaries/:id/shift`, `PATCH /daily-summaries/:id/verify`):**
   - Dukung filter ketat server-side: `period`, `date_from`, `date_to`, `outlet_id` (enforced by user outlet scope), `position_id`, `job_level_id`, `shift_id`, `status`, `is_verified`, dan `search` (`ILIKE` nama/NIP).
   - Endpoint `PATCH /daily-summaries/:id/shift` wajib dilindungi permission **`attendance:daily:edit_shift`**, menolak mutasi jika periode `YYYY-MM` pada `monthly_attendance_summaries` sudah `is_locked = true` (`409 Conflict`), mewajibkan `reason`, menyinkronkan `work_schedules`, **menghitung ulang otomatis** `late_minutes`, `early_leave_minutes`, `total_work_minutes`, dan `status` berdasarkan jam shift baru, serta menulis audit `SHIFT_CHANGED` (`old_values` vs `new_values`, aktor, alasan).
2. **Koreksi Absensi (`GET/POST /corrections`, `PATCH /corrections/:id/decision`):**
   - Approval menyinkronkan jam masuk/pulang di `daily_attendances`, menghitung ulang durasi/telat, dan mencatat `APPROVED`/`REJECTED` beserta timestamp approval di audit log.
3. **Saldo & Approval Cuti/Izin/Sakit (`GET/POST /leave-balances`, `GET/POST /leave-requests`, `PATCH /leave-requests/:id/decision`):**
   - Validasi sisa kuota `remaining_days` dan upload lampiran surat sakit (`multipart/form-data` ke `uploads/attendance/YYYY-MM/`).
   - Saat `APPROVED`, otomatis menambah `used_days` di `leave_balances`, mengisi status `ON_LEAVE` pada `daily_attendances` sepanjang `start_date..end_date`, menyimpan `leave_approvals`, dan menulis entri `APPROVED` dengan **waktu approval persis** ke `attendance_audit_logs`.
4. **Summary Monthly Siap-Payroll (`GET /monthly-summaries`, `POST /monthly-summaries/generate`, `PATCH /monthly-summaries/lock`):**
   - Agregasi `daily_attendances` per `YYYY-MM` dan fitur `LOCKED`/`UNLOCKED` (dengan alasan wajib saat unlock).
5. **Audit Logs API (`GET /audit-logs`):**
   - Dukung filter ketat: `entity_type`, `action`, `employee_search`, `actor_search`, `outlet_id`, `date_from`, `date_to`, serta kembalikan nama entitas referensi yang sudah di-resolve (nama karyawan, nama aktor/approver, nama shift lama/baru, nama cabang, nama jenis cuti).
6. Verifikasi `cd backend && go build ./... && go vet ./...`, lalu commit:
   `feat(attendance): implement daily shift edit recalculation, leave approval workflow, monthly lock, and granular audit logs`.

---

### FASE 4: Frontend React/TS — Grup Navigasi `Attendance` Terpisah & Seluruh Halaman Workspace
1. **Pisahkan Grup Navigasi Sidebar `Attendance` (`DashboardLayout.tsx` & `App.tsx`):**
   - Keluarkan menu presensi dari grup `HR` dan buat **grup navigasi sidebar tersendiri bernama `Attendance`** dengan sub-menu sesuai PRD (`docs/prd/007_*`):
     1. `/attendance/clock` — **Absensi Web (Clock-In / Out)**
     2. `/attendance/daily` — **Kalender & Rekap Harian**
     3. `/attendance/monthly` — **Kalender & Rekap Bulanan**
     4. `/attendance/logs` — **Log Presensi & Bukti Foto**
     5. `/attendance/schedules` — **Jadwal & Roster Kerja**
     6. `/attendance/leaves` — **Cuti, Izin & Kuota**
     7. `/attendance/corrections` — **Koreksi Absensi**
     8. `/attendance/master` — **Master Data Attendance**
     9. `/attendance/audit-logs` — **Riwayat Audit Attendance**
2. **Implementasi UI Mengacu pada `docs/referensces/stich` & `./DESIGN.md`:**
   - **Absensi Web:** Menampilkan info profil karyawan login IAM otomatis (tanpa dropdown pilih karyawan), shift hari ini, status lokasi GPS real-time terhadap radius cabang, tangkap/upload foto bukti wajib (tanpa input URL), dan tombol Clock-In / Clock-Out.
   - **Kalender & Rekap Harian (`Summary Daily`):** Toggle tampilan Kalender Bulanan & Tabel Rekap Harian, bilah filter ketat + **AJAX debounce 350ms–400ms**, serta tombol/modal **Edit Shift** (hanya tampil jika user memiliki permission `attendance:daily:edit_shift`) lengkap dengan pratinjau perbandingan Shift Lama vs Shift Baru dan input alasan wajib.
   - **Kalender & Rekap Bulanan (`Summary Monthly`):** Matriks rekap siap-payroll + kalender heatmap per karyawan, filter ketat, tombol Generate Rekap & Kunci Periode (`is_locked`).
   - **Log Presensi (`Attendance Logs`):** Filter ketat + AJAX debounce, badge `Dalam Radius` / `Luar Radius`, dan modal **Lihat Bukti Foto**.
   - **Jadwal & Roster, Cuti/Izin/Sakit, Koreksi, & Master Data Attendance:** CRUD lengkap dengan filter ketat, upload lampiran cuti/sakit, dan normalisasi payload (`"" -> null`).
   - **Riwayat Audit Attendance:** Filter kategori (termasuk perubahan jadwal & shift), filter aksi (dibuat/diubah/disetujui/ditolak/dikunci), filter tanggal, serta kartu linimasa Bahasa Indonesia yang menampilkan waktu kejadian & waktu approval secara eksplisit tanpa underscore `_` atau raw JSON/ID.
3. Verifikasi `cd frontend && npm run -s build` → wajib **PASS**, lalu commit:
   `feat(attendance): add standalone Attendance navigation group and complete workspace UI`.

---

### FASE 5: Seeder Idempoten, Rollback-Safe Integration Tests, Playwright E2E & Dokumentasi Mermaid.js
1. **Seeder Idempoten (`backend/seeds/attendance_module_seed.sql`):**
   - Buat seeder idempoten (`ON CONFLICT ... DO UPDATE` / `DO NOTHING`) berisi 5 master attendance (shift pagi/siang/full, pola shift, titik geofencing outlet, hari libur, jenis cuti), kuota cuti, roster kerja, riwayat `daily_attendances` & `attendance_logs`, pengajuan cuti (pending & approved), serta entri `attendance_audit_logs`.
   - Jalankan **2x berturut-turut** ke `erp_db` dengan `ON_ERROR_STOP=1` dan tampilkan hasil `SELECT COUNT(*)`.
2. **Backend Rollback-Safe Integration Tests (`backend/internal/modules/attendance/service/attendance_integration_test.go`):**
   - Uji kalkulasi Haversine geofencing, Clock-In/Out *write-through*, **Edit Shift pada Summary Daily** (verifikasi permission check, rekalkulasi otomatis `late_minutes` & `status`, pemblokiran saat periode `is_locked = true`, dan audit `SHIFT_CHANGED`), Approval Cuti (potong kuota + update `daily_attendances` `ON_LEAVE` + audit timestamp), serta penguncian rekap bulanan.
   - Jalankan dengan `DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -v ./internal/modules/attendance/...` → wajib **PASS 100%** tanpa skip.
3. **Rebuild Container & Playwright E2E Verification:**
   - Rebuild container backend (`docker compose up -d --build backend`), lalu gunakan skill **`playwright`** (`frontend/e2e/attendance-module.spec.ts`) dalam headless Chromium untuk memverifikasi:
     - Grup navigasi **`Attendance`** terpisah dari `HR`.
     - Filter ketat & AJAX debounce search di Summary Daily & Attendance Logs.
     - Alur **Edit Shift di Summary Daily** oleh user berizin (memperbarui shift, telat/status, dan muncul di Audit Logs).
     - Alur Approval Cuti & tampilan Audit Logs bebas underscore/raw ID.
   - Bersihkan seluruh data dummy E2E di `afterAll`.
4. **Dokumentasi Arsitektur (`docs/ATTENDANCE_MODULE_ARCHITECTURE_AND_GUIDE.md`):**
   - Buat dokumentasi berisi diagram Mermaid.js (`erDiagram`, `sequenceDiagram` Clock-In GPS + Inline Edit Shift, `stateDiagram-v2` siklus Cuti & Penguncian Bulanan) dan panduan penggunaan Bahasa Indonesia.
5. Commit hasil Fase 5 dengan rapi dan tampilkan laporan akhir lengkap beserta bukti lulus seluruh gate verifikasi.