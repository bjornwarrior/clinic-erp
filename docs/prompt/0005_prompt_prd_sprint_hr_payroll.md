# MASTER EXECUTION PROMPT: IMPLEMENTASI MODUL HR (ATTENDANCE), PAYROLL & TAXATION DENGAN GITHUB BRANCH TRACKING

Kamu bertindak sebagai **Principal Full-Stack ERP Architect & Senior Software Engineer**. Tugasmu adalah mengimplementasikan **3 Modul Utama** (`HR & Attendance`, `Payroll`, dan `Taxation`) berdasarkan spesifikasi pada `PRD-005 (v2.1)`, `PRD-007 (Sprint 7 Integration Addendum)`, dan skrip migrasi `20261204220000_hr_attendance_payroll_taxation.up.sql` (58 tabel: `hr` 22 tabel, `attendance` 18 tabel, `payroll` 11 tabel, `taxation` 7 tabel) dengan disiplin **GitHub Branch-per-Module Tracking** yang ketat. Referensi docs/prd/005_prd_arsitektur_skema_hr_attendance_payroll_taxation.md

---

## FASE 0: INISIALISASI GIT WORKFLOW & AUDIT DESIGN SYSTEM (WAJIB PERTAMA)

Sebelum menulis kode aplikasi apa pun, jalankan langkah setup Git dan audit repository berikut secara berurutan:

### 1. Setup Struktur Branch GitHub (Sprint Umbrella + Per-Module Branches)
Periksa status repository (`git status`, `git branch -a`, `git remote -v`), pastikan working tree bersih, lalu buat struktur branch berikut:
- **Base Branch:** Deteksi branch utama repository (`develop` jika ada, atau `main`).
- **Sprint Integration Branch:** Buat branch induk sprint dari base branch:
  ```bash
  git checkout <base-branch> && git pull origin <base-branch>
  git checkout -b sprint/2-hr-payroll-taxation
  git push -u origin sprint/2-hr-payroll-taxation
  ```
- **Fondasi Migrasi Database (pada `sprint/2-hr-payroll-taxation`):**
  Pastikan file migrasi `20261204220000_hr_attendance_payroll_taxation.up.sql` sudah ditempatkan di folder migrasi proyek dan sesuai dengan tipe PK `iam.users` (`UUID`) serta `master.*` (`INT`). Commit dan push fondasi migrasi ini ke `sprint/2-hr-payroll-taxation` terlebih dahulu agar ketiga branch modul di bawahnya mewarisi skema database yang identik:
  ```bash
  git add <path-migrations>/20261204220000_hr_attendance_payroll_taxation.up.sql
  git commit -m "chore(db): add 58-table migration for hr, attendance, payroll, and taxation"
  git push origin sprint/2-hr-payroll-taxation
  ```

### 2. Aturan Tracking GitHub Selama Pengerjaan
- **1 Modul = 1 Branch Terpisah:** Kerjakan setiap modul pada branch-nya masing-masing yang bercabang dari `sprint/2-hr-payroll-taxation`:
  1. `feat/sprint-2/hr-attendance` *(Modul 1: Core HR & Attendance)*
  2. `feat/sprint-2/payroll` *(Modul 2: Core Payroll)*
  3. `feat/sprint-2/taxation` *(Modul 3: Taxation & Compliance)*
- **Atomic Conventional Commits:** Pecah commit per lapisan agar mudah di-review di GitHub (contoh: `feat(hr): implement employee & medical STR/SIP repository and service`, `feat(hr-ui): build roster matrix and employee profile workspace`, `test(hr): add unit tests for SIP expiry and shift overlap`, `docs(hr): add code guide and user guide`).
- **Gate & Pull Request per Modul:** Sebelum berpindah ke modul berikutnya, pastikan `go build ./...`, `go test ./...`, dan `npm run build` lulus 100%, push branch modul ke `origin`, buat Pull Request (menggunakan `gh pr create` jika GitHub CLI aktif, atau tuliskan ringkasan PR terstruktur) menuju `sprint/2-hr-payroll-taxation`, lalu merge menggunakan `git merge --no-ff` ke `sprint/2-hr-payroll-taxation` agar modul berikutnya langsung dapat mengonsumsi service/DTO modul sebelumnya.

### 3. Audit Backend & Frontend Design System Existing
- **Backend (`iam`, `master`, `logs`):** Pelajari konvensi folder (*handler $\rightarrow$ service $\rightarrow$ repository*), routing Echo, middleware JWT + RBAC, format *response envelope* JSON, transaksi ACID `pgx`, dan `shopspring/decimal`.
- **Frontend & UI/UX:** Inspeksi konfigurasi Tailwind CSS, palet warna, tipografi, komponen dasar UI yang sudah tersedia (Button, Table, Modal/Drawer, Badge, Form Input, DatePicker, Select, Toast, Tabs), struktur *Sidebar Navigation*, dan pola *Tabbed Workspaces* dari Sprint 1.
- **Aturan UI/UX Mutlak:** Seluruh tampilan baru **wajib 100% menyatu** dengan *design system* existing aplikasi ini. Dilarang membuat palet warna baru di luar tema existing, dan wajib menyertakan *loading skeleton*, *empty state*, serta validasi form yang konsisten.

---

## ATURAN ARSITEKTUR & DOMAIN BISNIS (NON-NEGOTIABLE)

1. **Zero PII Duplication (Single Source of Truth):**
   - Data sensitif (`nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, `bank_id`, `bank_account_number`) hanya dikelola di `hr.employee_personal_details`. Modul `payroll` dan `taxation` wajib membacanya via relasi/service query.
2. **Presisi Finansial (`shopspring/decimal`):**
   - Seluruh kalkulasi gaji, tunjangan, lembur, iuran BPJS, PPh 21 (`GROSS`, `GROSS_UP`, `NET`), cicilan kasbon, DPP, dan PPN **wajib menggunakan `shopspring/decimal`** (dilarang menggunakan `float32`/`float64`).
3. **Kepatuhan Medis & Roster Lintas Cabang:**
   - `hr.medical_practitioner_details`: Dukung STR seumur hidup (`str_expiry_date = NULL`) maupun STR berjangka dengan constraint `sip_expiry_date <= str_expiry_date`, serta sediakan pengecekan kelayakan praktik berdasarkan `sip_expiry_date >= target_date`.
   - `attendance.work_schedules` adalah **SSOT Roster Harian Riil** (mendukung `is_floating = true` untuk dokter/terapis perbantuan antar cabang) dengan validasi anti-bentrok (*anti-overlap*) jadwal lintas outlet.
4. **Kesiapan Integrasi Sprint 7 (`PRD-007`):**
   - Biarkan `payroll.payroll_runs.journal_entry_id` dan `payroll.payroll_items.commission_run_id` bernilai `NULL` tanpa *hard FK* ke skema Sprint 7.
   - Konfigurasikan komponen `COMMISSION` dengan `is_taxable = true` dan `is_bpjs_subject = false`.
   - Sediakan dukungan *off-cycle payroll run* untuk memproses sisa hak/komisi karyawan yang sudah `RESIGNED`/`TERMINATED`.

---

## STANDAR MANAJEMEN FILE & KOMPONEN

Organisasikan seluruh file baru secara modular per domain:

```text
backend/internal/modules/
├── hr/                        # Skema hr (22 tabel) & attendance (18 tabel)
│   ├── domain/                # Entity structs, DTOs, domain errors, constants
│   ├── repository/            # pgx queries (dipisah: employee_repo.go, medical_repo.go, schedule_repo.go, attendance_repo.go, leave_repo.go, overtime_repo.go)
│   ├── service/               # Business logic, STR/SIP validator, anti-overlap shift, monthly attendance lock
│   └── handler/               # Echo HTTP handlers & route registration
├── payroll/                   # Skema payroll (11 tabel)
│   ├── domain/
│   ├── repository/
│   ├── service/               # Calculation engine (Basic, Allowances, Overtime, BPJS ceiling, PPh 21, Kasbon, Payslip)
│   └── handler/
└── taxation/                  # Skema taxation (7 tabel)
    ├── domain/
    ├── repository/
    ├── service/               # Tax subjects, Faktur Pajak PPN, Auto-Bukti Potong PPh 21/23/4(2), SPT Masa & BPN
    └── handler/

frontend/src/modules/
├── hr/
│   ├── components/            # Reusable: EmployeeFormTabs, MedicalLicenseBadge, PractitionerQuotaCard, RosterMatrixGrid, GeofenceMapPreview, LeaveApprovalStepper, AttendanceSummaryLockModal
│   ├── pages/                 # Tabbed Workspaces: EmployeeDirectoryPage, MedicalCompliancePage, RosterAndAttendancePage, LeaveAndOvertimePage
│   ├── hooks/
│   ├── services/
│   └── types/
├── payroll/
│   ├── components/            # Reusable: PayrollRunWizard, ComponentLineBreakdownTable, TaxBpjsConfigForm, AdvanceInstallmentSchedule, PayslipPreviewModal, DisbursementBatchPanel
│   ├── pages/                 # Tabbed Workspaces: PayrollPeriodPage, PayrollRunWorkspacePage, EmployeeAdvancesPage, PayslipPortalPage
│   ├── hooks/
│   ├── services/
│   └── types/
└── taxation/
    ├── components/            # Reusable: TaxSubjectForm, TaxInvoiceItemEditor, EfakturStatusBadge, WithholdingVoucherTable, SptSummaryCard, BpnPaymentModal
    ├── pages/                 # Tabbed Workspaces: TaxSubjectsPage, TaxInvoicesPage, WithholdingTaxPage, TaxReturnsAndPaymentsPage
    ├── hooks/
    ├── services/
    └── types/

docs/
├── architecture/              # Dokumentasi pembacaan kode & arsitektur teknis per modul
│   ├── 01_hr_attendance_code_guide.md
│   ├── 02_payroll_code_guide.md
│   └── 03_taxation_code_guide.md
└── user-guide/                # Panduan pengguna operasional (Role-Based SOP) per modul
    ├── 01_panduan_pengguna_hr_attendance.md
    ├── 02_panduan_pengguna_payroll.md
    └── 03_panduan_pengguna_taxation.md
```

---

## EKSEKUSI BERTAHAP PER BRANCH MODUL

### FASE 1 — Branch `feat/sprint-2/hr-attendance` (Modul HR & Attendance)
1. **Checkout Branch:**
   ```bash
   git checkout sprint/2-hr-payroll-taxation
   git checkout -b feat/sprint-2/hr-attendance
   ```
2. **Implementasi Backend (`hr` & `attendance`):**
   - CRUD lengkap karyawan, PII (`employee_personal_details`), alamat (guard 1 `is_primary`), tanggungan PTKP, posisi, level, penugasan cabang (guard 1 `is_primary`), kontrak kerja, legalitas medis (`STR`/`SIP` + alert kedaluwarsa), gaji pokok (guard 1 `is_active`), tunjangan, SP/disiplin, dan *offboarding*.
   - Shift, geofencing outlet, roster kerja lintas cabang (`work_schedules` + `is_floating`), tukar shift (`shift_swaps`), log presensi GPS, koreksi absensi, cuti berjenjang (`leave_requests` + `leave_approvals` + potong saldo `leave_balances`), lembur (`overtime_requests` + `overtime_logs`), dinas luar (`official_duties`), serta proses generate & lock `monthly_attendance_summaries`.
3. **Implementasi Frontend (`hr`):**
   - Tambahkan menu **HR & Attendance** pada sidebar utama sesuai design system existing.
   - Bangun halaman *Tabbed Workspaces* menggunakan komponen React modular (`RosterMatrixGrid`, `MedicalLicenseBadge`, `LeaveApprovalStepper`, dll.).
4. **Unit Test & Dokumentasi Modul HR:**
   - Tulis unit test validasi STR/SIP dan anti-bentrok shift lintas outlet.
   - Buat `docs/architecture/01_hr_attendance_code_guide.md` dan `docs/user-guide/01_panduan_pengguna_hr_attendance.md`.
5. **Verifikasi, Push & Merge ke Sprint Branch:**
   ```bash
   go build ./... && go test ./internal/modules/hr/...
   # Pastikan frontend build bersih (npm run build / tsc --noEmit)
   git push -u origin feat/sprint-2/hr-attendance
   # Buat PR ke sprint/2-hr-payroll-taxation (via gh pr create jika tersedia) lalu merge:
   git checkout sprint/2-hr-payroll-taxation
   git merge --no-ff feat/sprint-2/hr-attendance -m "Merge branch 'feat/sprint-2/hr-attendance' into sprint/2-hr-payroll-taxation"
   git push origin sprint/2-hr-payroll-taxation
   ```

---

### FASE 2 — Branch `feat/sprint-2/payroll` (Modul Payroll)
1. **Checkout Branch:**
   ```bash
   git checkout sprint/2-hr-payroll-taxation
   git checkout -b feat/sprint-2/payroll
   ```
2. **Implementasi Backend (`payroll`):**
   - CRUD `payroll_periods`, `payroll_components`, `employee_tax_profiles`, `employee_bpjs_profiles`, dan `payroll_advances` (kasbon + cicilan).
   - Bangun **Payroll Calculation Engine** dalam transaksi ACID: tarik data aktif dari `hr` dan `monthly_attendance_summaries` (`is_locked = true`), hitung gaji pokok, tunjangan, lembur terverifikasi, BPJS (dengan `bpjs_ceiling`), PPh 21 (`GROSS`, `GROSS_UP`, `NET`), serta potong otomatis cicilan kasbon.
   - Implementasikan siklus `payroll_runs` (`DRAFT` $\rightarrow$ `CALCULATED` $\rightarrow$ `REVIEWED` $\rightarrow$ `APPROVED` $\rightarrow$ `PAID`), penerbitan `payslips`, dan `payroll_disbursements`.
3. **Implementasi Frontend (`payroll`):**
   - Tambahkan menu **Payroll** pada sidebar utama sesuai design system existing.
   - Bangun *Tabbed Workspaces* dengan komponen modular (`PayrollRunWizard`, `ComponentLineBreakdownTable`, `PayslipPreviewModal`, dll.).
4. **Unit Test & Dokumentasi Modul Payroll:**
   - Tulis unit test kalkulasi BPJS, PPh 21 (`GROSS`/`GROSS_UP`/`NET`), dan pembulatan cicilan kasbon.
   - Buat `docs/architecture/02_payroll_code_guide.md` dan `docs/user-guide/02_panduan_pengguna_payroll.md`.
5. **Verifikasi, Push & Merge ke Sprint Branch:**
   ```bash
   go build ./... && go test ./internal/modules/payroll/...
   # Pastikan frontend build bersih
   git push -u origin feat/sprint-