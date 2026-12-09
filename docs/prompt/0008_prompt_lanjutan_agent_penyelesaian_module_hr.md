# AGENT FOLLOW-UP PROMPT: PENYELESAIAN OPTIMALISASI MODULE HR (`hr` & `logs`)

Keputusan & instruksi lanjutan untuk menyelesaikan seluruh fase hingga tuntas:

---

## 1. Penanganan File Pre-existing & Uncommitted (Lakukan Pertama)

1. **Revert perubahan pada migrasi dasar lama** agar tidak merusak riwayat migrasi:
   ```bash
   git checkout -- backend/migrations/20261204220000_hr_attendance_payroll_taxation.up.sql
   ```
   *(Gunakan `backend/migrations/20261206100000_hr_module_optimization.up.sql` / `.down.sql` sebagai satu-satunya migrasi skema di branch ini).*

2. **Commit file in-progress yang sudah lulus build** sebagai atomic commit:
   - Stage & commit `backend/internal/modules/hr/handler/employee_handler.go`, `backend/internal/modules/hr/handler/routes.go`, dan `frontend/src/modules/hr/pages/EmployeeDirectoryPage.tsx` dengan pesan:
     ```text
     feat(hr): wire address/family update routes and align directory INT payloads
     ```

3. **Commit file prompt dokumentasi** secara terpisah:
   - Stage & commit `docs/prompt/0006_prompt_next_sprint_hr..md` dan `docs/prompt/0007_prompt_agent_optimalisasi_refactoring_module_hr.md` dengan pesan:
     ```text
     docs(prompt): archive HR module sprint and optimization prompts
     ```

4. **Basis Seeder:**
   - Gunakan `backend/migrations/20261205120000_seed_hr_attendance.sql` (atau buat seeder HR idempoten baru yang selaras dengannya) untuk dikerjakan dan dijalankan pada Phase 4.

---

## 2. Kebijakan Audit Logging (Transactional Hard-Fail)

- Ubah mekanisme `AuditService.Log` agar **menerima objek transaksi database (`tx`)** yang sama dengan mutasi utama dan **mengembalikan error (`hard-fail` / rollback transaksi jika audit log gagal ditulis)**—jangan diabaikan dengan `_ = audit.Log(...)`.
- Kebijakan ini wajib untuk menjamin kepatuhan audit pada data gaji, tunjangan, PII/rekening, mutasi cabang, kontrak, SP, dan terminasi.

---

## 3. Eksekusi Sisa Pekerjaan Secara Berurutan (Atomic Commit per Fase)

### 3.1 Apply Migrasi di Dev DB
- Jalankan `backend/migrations/20261206100000_hr_module_optimization.up.sql` pada database development dan verifikasi tabel/kolom baru (`image_url_person`, `hr.employee_work_experiences`, `hr.employee_schedule_configs`, `logs.hr_audit_logs`).

### 3.2 Selesaikan 100% Backend CRUD + Audit Wiring
- Lengkapi endpoint `PUT`/`PATCH` dan `DELETE`/`DEACTIVATE` beserta `AuditService.Log` (dengan `changed_fields`, `old_values`, `new_values`, `reason`, dan PII masking) untuk seluruh entitas yang tersisa:
  - `employee_assignments` *(pastikan Edit penempatan cabang juga mendukung perpindahan flag `is_primary`, validasi periode `effective_from`–`effective_to`, demote primary lama, dan sinkronisasi `hr.employees.home_outlet_id`)*
  - `employee_contracts`
  - `medical_practitioner_details` *(termasuk validasi `sip_expiry_date <= str_expiry_date`)*
  - `practitioner_schedules_config`
  - `employee_certifications`
  - `employee_educations`
  - `employee_salaries` & `employee_allowances`
  - `performance_appraisals`, `disciplinary_actions`, `employee_terminations`
  - `DELETE` / `DEACTIVATE` untuk 7 Master Lookup HR.
- Commit dengan pesan:
  ```text
  feat(hr): complete full CRUD and transactional audit logging across all HR entities
  ```

### 3.3 Selesaikan Frontend 360° HR Workspace & UI/UX Grid
- Pastikan seluruh sub-modul di halaman detail karyawan memiliki tombol & modal/drawer **Edit** yang berfungsi penuh, terutama:
  - **Edit Penempatan Cabang Utama/Sekunder + periode efektif**
  - **Kontak & Foto Formal `image_url_person`**
  - **Pendidikan, Sertifikasi, & Pengalaman Kerja**
  - **Jadwal Kerja Mingguan 5/6 hari untuk semua karyawan**
  - **Jadwal Praktisi & STR/SIP**
  - **Gaji/Tunjangan, KPI, SP, dan Offboarding**
- Tambahkan tab/panel **Pengalaman Kerja** (*vertical timeline*), **Jadwal Mingguan Karyawan** (pemilih hari kerja interaktif `Sen–Min` + hitung otomatis hari/minggu), dan **Riwayat Audit (`logs.hr_audit_logs`)** dengan tampilan diff `old_values -> new_values` dan alasan perubahan.
- Gunakan layout grid 12 kolom yang responsif dan rapi. Pastikan `npm run -s build` lulus tanpa error.
- Commit dengan pesan:
  ```text
  feat(hr): add full edit workflows, weekly schedule, work experience, and audit timeline UI
  ```

### 3.4 Seeder Idempoten & Eksekusi
- Buat/perbarui seeder HR yang idempoten (`ON CONFLICT ... DO UPDATE`) berisi:
  - 7 master lookup HR
  - Minimal 6 karyawan lintas peran (*Dokter Estetika, Perawat, Terapis, Kasir, Outlet Manager, HR Admin*) lengkap dengan `email`, `phone_number`, `photo_url`, `image_url_person`, PII, alamat, keluarga, penempatan cabang utama & sekunder dengan periode efektif, kontrak, STR/SIP, jadwal praktisi, jadwal mingguan umum (5 & 6 hari kerja), pendidikan, sertifikasi, pengalaman kerja, gaji, tunjangan, dan entri awal `logs.hr_audit_logs`.
- Jalankan seeder ke dev DB dan verifikasi jumlah datanya.
- Commit dengan pesan:
  ```text
  chore(hr): add and verify idempotent HR domain seeder
  ```

### 3.5 Automated Rollback-Safe Integration Tests
- Buat dan jalankan test terisolasi (menggunakan transaksi DB yang selalu di-`ROLLBACK` di akhir setiap test) yang menguji:
  1. Tipe data ID (`INT` vs `UUID` vs `BIGINT`) di endpoint & payload.
  2. Edit data `employees` (`email`, `phone_number`, `image_url_person`).
  3. Create & Edit `employee_assignments` (perpindahan `is_primary`, validasi tanggal efektif, dan sinkronisasi `home_outlet_id`).
  4. Validasi medis STR/SIP (`sip_expiry_date <= str_expiry_date`).
  5. CRUD `employee_work_experiences`, `employee_educations`, `employee_certifications`, dan `employee_schedule_configs`.
  6. Pencatatan otomatis `logs.hr_audit_logs` (akurasi `changed_fields`, `old_values`/`new_values`, dan masking PII).
  7. Idempotensi seeder (dijalankan 2x tanpa error/duplikasi).
- Pastikan `go test -v ./internal/modules/hr/...` lulus 100%, lalu commit dengan pesan:
  ```text
  test(hr): add rollback-safe integration tests for HR CRUD, schedules, and audit logs
  ```

### 3.6 Dokumentasi Arsitektur & Panduan Pengguna (`docs/HR_MODULE_ARCHITECTURE_AND_GUIDE.md`)
- Buat dokumentasi lengkap berisi diagram Mermaid.js:
  - `erDiagram` untuk 24 tabel HR + `logs.hr_audit_logs`
  - `sequenceDiagram` untuk alur mutasi & transactional audit logging
  - `stateDiagram-v2` untuk siklus status karyawan & penempatan cabang
- Sertakan panduan penggunaan fitur HR dalam Bahasa Indonesia.
- Commit dengan pesan:
  ```text
  docs(hr): add HR module architecture diagrams and user guide
  ```