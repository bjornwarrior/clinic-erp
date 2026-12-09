# RESUME EXECUTION PROMPT: LANJUTKAN SPRINT 2 (`HR & ATTENDANCE` FRONTEND $\rightarrow$ `PAYROLL` $\rightarrow$ `TAXATION` $\rightarrow$ E2E DOCKER VERIFICATION)

Sesi sebelumnya terhenti karena batas token tercapai. Lanjutkan eksekusi proyek (`PRD-005 v2.1` docs/prd/005_prd_arsitektur_skema_hr_attendance_payroll_taxation.md) **langsung dari checkpoint Git saat ini** tanpa mengulang pekerjaan yang sudah selesai.

---

## STATUS CHECKPOINT SAAT INI (JANGAN ULANGI YANG SUDAH SELESAI)

- **Phase 0 (Setup Branch `sprint/2-hr-payroll-taxation`, Migrasi 58 Tabel, & Audit Awal):** **SELESAI ✅** — Jangan buat ulang branch sprint dan jangan ubah file migrasi `20261204220000_hr_attendance_payroll_taxation.up.sql`.
- **Phase 1 — Backend (`feat/sprint-2/hr-attendance`):** **SELESAI & TER-COMMIT ✅** — Commit terakhir pada branch aktif sudah berisi implementasi backend HR & Attendance. Jangan menulis ulang backend ini kecuali ditemukan penyesuaian kecil saat integrasi API frontend atau unit test.
- **Phase 1 — Frontend & Docs (`feat/sprint-2/hr-attendance`):** **SEDANG BERJALAN (UNCOMMITTED LOCAL CHANGES) 🔄** — Saat ini di working tree lokal hanya terdapat perubahan file `frontend/` yang belum selesai/belum ter-commit.
- **Phase 2 (`feat/sprint-2/payroll`):** **BELUM DIMULAI ⏳**
- **Phase 3 (`feat/sprint-2/taxation`):** **BELUM DIMULAI ⏳**
- **Phase 4 (End-to-End Build, Tests & Docker Compose Verification):** **BELUM DIMULAI ⏳**

---

## LANGKAH 1: INSPEKSI CHECKPOINT & SELESAIKAN PHASE 1 (`feat/sprint-2/hr-attendance`)

1. **Verifikasi Kondisi Working Tree Saat Ini:**
   Jalankan perintah berikut untuk memastikan posisi branch dan melihat daftar file `frontend/` yang tertunda:
   ```bash
   git branch --show-current   # Pastikan berada di feat/sprint-2/hr-attendance
   git log -n 2 --stat         # Lihat commit terakhir backend HR & Attendance
   git status                  # Daftar file frontend uncommitted saat ini
   ```
2. **Audit & Lanjutkan Frontend HR & Attendance:**
   - Baca file-file `frontend/` yang sudah ter-generate/termodifikasi di working tree agar tidak terjadi duplikasi atau kehilangan progres yang sudah dibuat.
   - Cocokkan seluruh endpoint, tipe DTO, dan payload pada `frontend/src/modules/hr/services/` & `types/` dengan handler backend HR & Attendance yang sudah ter-commit.
   - Lengkapi seluruh komponen modular (`frontend/src/modules/hr/components/`: `EmployeeFormTabs`, `MedicalLicenseBadge`, `PractitionerQuotaCard`, `RosterMatrixGrid`, `GeofenceMapPreview`, `LeaveApprovalStepper`, `AttendanceSummaryLockModal`) dan halaman *Tabbed Workspaces* (`EmployeeDirectoryPage`, `MedicalCompliancePage`, `RosterAndAttendancePage`, `LeaveAndOvertimePage`) serta registrasi menu sidebar **HR & Attendance**.
   - **Standar UI/UX Mutlak:** 100% mengikuti *design system* existing (Tailwind tokens, komponen UI existing, *loading skeleton*, *empty state*, dan validasi form). Pecah komponen besar agar tetap ringkas (<300 baris per file).
3. **Unit Test Backend HR & Dokumentasi Modul 1:**
   - Pastikan unit test backend HR & Attendance tersedia dan lulus (validasi masa berlaku STR/SIP medis `sip_expiry_date <= str_expiry_date` atau STR seumur hidup `NULL`, serta validasi anti-bentrok shift lintas outlet).
   - Buat dokumentasi lengkap berbahasa Indonesia:
     - `docs/architecture/01_hr_attendance_code_guide.md` (peta folder, diagram Mermaid, daftar API endpoint, struktur komponen frontend).
     - `docs/user-guide/01_panduan_pengguna_hr_attendance.md` (SOP operasional per peran: HR Manager, Branch Manager, Dokter/Terapis/Karyawan).
4. **Build Gate, Commit, Push & Merge Phase 1 ke Sprint Branch:**
   ```bash
   # Verifikasi build & test Phase 1
   cd backend && go build ./... && go test ./internal/modules/hr/... && cd ..
   cd frontend && npm run build && cd ..

   # Commit frontend, test, dan docs secara atomic
   git add frontend/ docs/ backend/
   git commit -m "feat(hr-ui): complete HR & Attendance workspaces, tests, and documentation"
   git push -u origin feat/sprint-2/hr-attendance

   # Merge ke branch induk sprint
   git checkout sprint/2-hr-payroll-taxation
   git merge --no-ff feat/sprint-2/hr-attendance -m "Merge branch 'feat/sprint-2/hr-attendance' into sprint/2-hr-payroll-taxation"
   git push origin sprint/2-hr-payroll-taxation
   ```

---

## LANGKAH 2: EKSEKUSI PHASE 2 — MODUL PAYROLL (`feat/sprint-2/payroll`)

1. **Buat Branch Modul Payroll:**
   ```bash
   git checkout -b feat/sprint-2/payroll
   ```
2. **Aturan Bisnis & Teknis Kritis Payroll:**
   - **Zero PII Duplication:** Baca `nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, `bank_id`, dan `bank_account_number` langsung dari `hr.employee_personal_details` (jangan duplikasi di tabel payroll).
   - **Presisi Finansial:** Wajib gunakan `shopspring/decimal` di seluruh perhitungan gaji, tunjangan, lembur terverifikasi, iuran BPJS (memperhatikan `bpjs_ceiling`), PPh 21 (`GROSS`, `GROSS_UP`, `NET`), dan cicilan kasbon.
   - **Kesiapan Integrasi Sprint 7 (`PRD-007`):** Biarkan `payroll.payroll_runs.journal_entry_id` dan `payroll.payroll_items.commission_run_id` bernilai `NULL` tanpa *hard FK*. Konfigurasikan komponen `COMMISSION` dengan `is_taxable = true` dan `is_bpjs_subject = false`. Dukung *off-cycle payroll run* untuk karyawan `RESIGNED`/`TERMINATED`.
3. **Implementasi Backend, Frontend, Test & Docs:**
   - **Backend (`backend/internal/modules/payroll/`):** CRUD `payroll_periods`, `payroll_components`, `employee_tax_profiles`, `employee_bpjs_profiles`, `payroll_advances` (kasbon + cicilan); ACID **Payroll Calculation Engine** dari `hr` & `monthly_attendance_summaries` (`is_locked = true`); siklus status `payroll_runs` (`DRAFT` $\rightarrow$ `CALCULATED` $\rightarrow$ `REVIEWED` $\rightarrow$ `APPROVED` $\rightarrow$ `PAID`); penerbitan `payslips` dan `payroll_disbursements`.
   - **Frontend (`frontend/src/modules/payroll/`):** Registrasi menu sidebar **Payroll**, bangun komponen modular (`PayrollRunWizard`, `ComponentLineBreakdownTable`, `TaxBpjsConfigForm`, `AdvanceInstallmentSchedule`, `PayslipPreviewModal`, `DisbursementBatchPanel`) dan *Tabbed Workspaces* (`PayrollPeriodPage`, `PayrollRunWorkspacePage`, `EmployeeAdvancesPage`, `PayslipPortalPage`).
   - **Unit Test & Dokumentasi:** Unit test BPJS ceiling, PPh 21 (`GROSS`/`GROSS_UP`/`NET`), dan pembulatan cicilan kasbon (`ABS((installment_amount * installment_count) - amount) <= 1`). Buat `docs/architecture/02_payroll_code_guide.md` dan `docs/user-guide/02_panduan_pengguna_payroll.md`.
4. **Build Gate, Push & Merge Phase 2:**
   ```bash
   cd backend && go build ./... && go test ./internal/modules/payroll/... && cd ..
   cd frontend && npm run build && cd ..
   git add .
   git commit -m "feat(payroll): implement payroll engine, UI workspaces, tests, and docs"
   git push -u origin feat/sprint-2/payroll
   git checkout sprint/2-hr-payroll-taxation
   git merge --no-ff feat/sprint-2/payroll -m "Merge branch 'feat/sprint-2/payroll' into sprint/2-hr-payroll-taxation"
   git push origin sprint/2-hr-payroll-taxation
   ```

---

## LANGKAH 3: EKSEKUSI PHASE 3 — MODUL TAXATION (`feat/sprint-2/taxation`)

1. **Buat Branch Modul Taxation:**
   ```bash
   git checkout -b feat/sprint-2/taxation
   ```
2. **Implementasi Backend, Frontend, Test & Docs:**
   - **Backend (`backend/internal/modules/taxation/`):** CRUD `tax_subjects` (`COMPANY`, `VENDOR`, `CUSTOMER`, dan `EMPLOYEE` dengan NPWP/NIK 16 digit) & `tax_rates`; pengelolaan `tax_invoices` & `tax_invoice_items` (PPN Keluaran/Masukan + status e-Faktur); `withholding_tax_transactions` (auto-generate bukti potong PPh 21 saat `payroll_runs` berubah ke `APPROVED`, serta pencatatan PPh 23 & PPh 4(2)); kompilasi SPT Masa/Tahunan (`tax_return_submissions`) dan setoran BPN (`tax_payments`).
   - **Frontend (`frontend/src/modules/taxation/`):** Registrasi menu sidebar **Taxation**, bangun komponen modular (`TaxSubjectForm`, `TaxInvoiceItemEditor`, `EfakturStatusBadge`, `WithholdingVoucherTable`, `SptSummaryCard`, `BpnPaymentModal`) dan *Tabbed Workspaces* (`TaxSubjectsPage`, `TaxInvoicesPage`, `WithholdingTaxPage`, `TaxReturnsAndPaymentsPage`).
   - **Unit Test & Dokumentasi:** Unit test subjek pajak karyawan dan auto-generate bukti potong PPh 21 dari `payroll_runs`. Buat `docs/architecture/03_taxation_code_guide.md` dan `docs/user-guide/03_panduan_pengguna_taxation.md`.
3. **Build Gate, Push & Merge Phase 3:**
   ```bash
   cd backend && go build ./... && go test ./internal/modules/taxation/... && cd ..
   cd frontend && npm run build && cd ..
   git add .
   git commit -m "feat(taxation): implement taxation module, e-Faktur/bupot UI, tests, and docs"
   git push -u origin feat/sprint-2/taxation
   git checkout sprint/2-hr-payroll-taxation
   git merge --no-ff feat/sprint-2/taxation -m "Merge branch 'feat/sprint-2/taxation' into sprint/2-hr-payroll-taxation"
   git push origin sprint/2-hr-payroll-taxation
   ```

---

## LANGKAH 4: VERIFIKASI END-TO-END, UNIT TEST & DOCKER COMPOSE

Pada branch `sprint/2-hr-payroll-taxation`, lakukan verifikasi menyeluruh sebelum menutup tugas:
1. **Full Regression & Build Check:**
   ```bash
   cd backend && go vet ./... && go test -v ./... && cd ..
   cd frontend && npm run build && cd ..
   ```
2. **Docker Compose & Database Migration Verification:**
   - Periksa konfigurasi `docker-compose.yml` proyek. Jalankan stack container (`docker compose up -d --build`), pastikan migrasi 58 tabel (`hr`, `attendance`, `payroll`, `taxation`) terpasang tanpa error di PostgreSQL, dan verifikasi bahwa service backend & frontend berjalan sehat (*healthcheck / HTTP 200* pada endpoint utama masing-masing modul).
3. **Final Push & Ringkasan Tracking GitHub:**
   - Pastikan seluruh branch (`sprint/2-hr-payroll-taxation`, `feat/sprint-2/hr-attendance`, `feat/sprint-2/payroll`, `feat/sprint-2/taxation`) sudah ter-push ke `origin`.
   - Buat Pull Request dari `sprint/2-hr-payroll-taxation` ke branch utama (`gh pr create` jika GitHub CLI tersedia) dan laporkan ringkasan hasil verifikasi build, test, Docker Compose, serta daftar file dokumentasi yang telah dibuat.