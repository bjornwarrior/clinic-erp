# Panduan Kode Modul HR & Attendance (Sprint 2 - Phase 1)

Dokumen ini menjelaskan implementasi modul **HR (22 tabel)** dan **Attendance (18 tabel)** sesuai `PRD-005 v2.1` (`docs/prd/005_prd_arsitektur_skema_hr_attendance_payroll_taxation.md`).

## 1. Ruang Lingkup

- **HR**: master karyawan, PII SSOT, alamat/keluarga, struktur organisasi (posisi/level/tipe kerja), penempatan multi-outlet, kontrak, kepatuhan medis (STR/SIP), kuota praktik, sertifikasi/pendidikan, kompensasi (salary grade/gaji/tunjangan/aturan komisi), appraisal, tindakan disiplin, offboarding/terminasi.
- **Attendance**: shift, pola shift, lokasi/geofence, kalender hari libur, jadwal kerja (floating/perbantuan), tukar shift, clock-in/out, daily attendance, koreksi presensi, cuti & saldo cuti, approval cuti, lembur & log lembur, dinas luar, rekap bulanan (generate + lock), audit log.

**Prinsip kunci**
- **Zero PII duplication**: `nik/npwp/bpjs/bank` disimpan hanya di `hr.employee_personal_details` (SSOT untuk Payroll/Taxation).
- **STR seumur hidup**: `hr.medical_practitioner_details.str_expiry_date` boleh `NULL`.
- **Aturan medis**: jika STR ber-expiry, maka `sip_expiry_date <= str_expiry_date` (divalidasi di service).
- **Anti-bentrok roster**: service menolak jadwal shift yang overlap untuk karyawan yang sama pada tanggal yang sama (lintas outlet/floating doctor).
- **Lock rekap bulanan**: `attendance.monthly_attendance_summaries.is_locked` dikunci sebelum impor payroll.

## 2. Peta Folder

```text
backend/internal/modules/hr/
  domain/
    employee.go            # Entity HR + request/response (EmployeeProfileBundle, dll)
    attendance.go          # Entity Attendance (shift/schedule/leave/overtime/summary)
    errors.go              # AppError + sentinel error
  repository/
    employee_repo.go       # CRUD karyawan, PII, alamat/keluarga, assignment, kontrak, kompensasi, appraisal, offboarding
    medical_repo.go        # STR/SIP, schedule config (kuota), sertifikasi, edukasi, eligibility
    schedule_repo.go       # shift/pattern/location/holiday, work_schedules + overlap check, shift swap
    attendance_repo.go     # clock log, daily attendance, correction, monthly summary generate/lock, audit
    leave_repo.go          # leave type/balance/request/approval
    overtime_repo.go       # overtime request/log/verify
    helpers.go             # scan helper (nullable/date/decimal)
  service/
    employee_service.go    # validasi & orkestrasi HR
    medical_service.go     # VALIDASI STR/SIP + cek eligibilitas praktisi (SIP/leave/schedule/capacity)
    schedule_service.go    # validasi shift + ANTI-BENTROK jadwal lintas outlet
    attendance_service.go  # clock-in/out + geofence + rekap bulanan
    leave_service.go       # pengajuan & keputusan cuti
    overtime_service.go    # pengajuan, log, verifikasi lembur
    hr_service_test.go     # unit test aturan kritis
  handler/
    routes.go              # registrasi endpoint /api/v1/hr dan /api/v1/attendance
    employee_handler.go    # handler HR (karyawan, master org, kompensasi)
    medical_handler.go     # handler STR/SIP, kuota, eligibility
    schedule_handler.go    # handler shift/roster/geofence/holiday
    attendance_handler.go  # handler clock, correction, summary lock, audit
    leave_overtime_handler.go # handler cuti & lembur
    permissions.go         # konstanta permission
    common.go              # helper parse/response error

frontend/src/modules/hr/
  index.ts                 # export page modules
  types/hr.ts              # tipe DTO (selaras dengan JSON backend)
  services/hrApi.ts        # wrapper API hrApi & attendanceApi (axios client)
  hooks/useHrQueries.ts    # React Query hooks (list/profile/master/ref)
  components/
    EmployeeFormTabs.tsx        # form profil + PII SSOT
    MedicalLicenseBadge.tsx     # badge status STR/SIP (EXPIRED/CRITICAL/WARNING/NOTICE/VALID)
    PractitionerQuotaCard.tsx   # kartu kuota praktik per cabang
    RosterMatrixGrid.tsx        # tabel roster shift (floating/swap/status)
    GeofenceMapPreview.tsx      # kartu lokasi + radius + link map
    LeaveApprovalStepper.tsx    # stepper approval cuti
    AttendanceSummaryLockModal.tsx # modal generate/lock/unlock rekap bulanan
  pages/
    EmployeeDirectoryPage.tsx   # workspace karyawan (tab: profil/penempatan/kompensasi/offboarding)
    MedicalCompliancePage.tsx   # workspace STR/SIP & kuota praktik
    RosterAndAttendancePage.tsx # workspace roster + geofence + lock rekap
    LeaveAndOvertimePage.tsx    # workspace cuti & lembur
```

## 3. Diagram Arsitektur (Ringkas)

```mermaid
flowchart LR
  FE[Frontend HR Pages\nReact + React Query] --> API[/Echo /api/v1/hr & /api/v1/attendance/]
  API --> H[Handler]
  H --> S[Service\nvalidasi bisnis]
  S --> R[Repository\npgxpool]
  R --> DB[(PostgreSQL\nschema hr & attendance)]

  S -->|validasi STR/SIP| MED[Medical Service]
  S -->|anti-bentrok shift| SCH[Schedule Service]
  S -->|lock rekap| ATT[Attendance Service]
  DB -. SSOT PII .-> PAYROLL[Payroll (Phase 2)\nread hr.employee_personal_details]
```

## 4. Endpoint Utama

### HR `/api/v1/hr`
- `GET/POST /employees`, `GET/PUT /employees/:id`
- `PUT /employees/:id/personal-details` (PII SSOT)
- `POST/DELETE /employees/:id/addresses/:addressId`, `POST/DELETE /employees/:id/families/:familyId`
- `POST /employees/:id/assignments`, `POST /employees/:id/contracts`, `GET /contracts?expiring_within_days=`
- `POST /employees/:id/salaries`, `POST /employees/:id/allowances`, `POST /employees/:id/appraisals`, `POST /employees/:id/disciplinary-actions`, `PUT /employees/:id/termination`
- Master: `/job-positions`, `/job-levels`, `/employment-types`, `/termination-reasons`, `/salary-grades`, `/allowance-types`, `/commission-rules`
- Medis: `GET /medical-practitioners`, `PUT /employees/:id/medical-details`, `GET /medical-practitioners/:id/eligibility?target_date=YYYY-MM-DD&outlet_id=`
- Kuota: `GET/POST /practitioner-schedule-configs`, `DELETE /practitioner-schedule-configs/:configId`
- Kredensial: `POST /employees/:id/certifications`, `POST /employees/:id/educations`

### Attendance `/api/v1/attendance`
- Master: `/shifts`, `/shift-patterns`, `/work-locations`, `/holidays`
- Roster: `GET/POST /schedules`, `PATCH /schedules/:id/status`, `GET/POST /shift-swaps`, `POST /shift-swaps/:id/decide`
- Kehadiran: `POST /clock`, `GET /daily`, `GET/POST /corrections`, `POST /corrections/:id/decide`, `GET/POST /official-duties`, `POST /official-duties/:id/decide`
- Rekap: `GET /monthly-summaries`, `POST /monthly-summaries/generate`, `POST /monthly-summaries/lock`, `GET /audit-logs`
- Cuti: `/leave-types`, `/leave-balances`, `GET/POST /leave-requests`, `POST /leave-requests/:id/decide`
- Lembur: `GET/POST /overtime-requests`, `POST /overtime-requests/:id/decide`, `GET/POST /overtime-logs`, `POST /overtime-logs/:id/verify`

## 5. Aturan Bisnis yang Dikunci di Kode

1. **Validasi STR/SIP (`medical_service.go`)**: format tanggal `YYYY-MM-DD`; jika `str_expiry_date` terisi maka `sip_expiry_date` wajib <= `str_expiry_date`. `str_expiry_date` kosong = STR seumur hidup.
2. **Eligibilitas praktisi** (`CheckPractitionerBookingEligibility`): menolak jika SIP expired/belum berlaku pada `target_date`, menolak jika cuti approved overlap, dan mengembalikan jadwal+kapasitas outlet untuk validasi slot booking.
3. **Anti-bentrok roster** (`schedule_service.go` + `schedule_repo.HasOverlappingSchedule`): menolak jadwal baru bila rentang waktu shift overlap dengan jadwal aktif karyawan yang sama (meski beda outlet/floating).
4. **Rekap bulanan** (`attendance_service.go`): `GenerateMonthlySummaries` merekap dari `daily_attendances`; `SetMonthlySummaryLock` mengunci periode (dipakai gate Payroll).
5. **Presisi uang**: tipe uang memakai `shopspring/decimal` di domain (gaji, tunjangan, saldo cuti desimal, multiplier lembur, severance).

## 6. Frontend (Design System & Pola)

- Menggunakan komponen shared dari `frontend/src/modules/catalog/ui.tsx` (`PageHeader`, `SectionCard`, `TabBar`, `Field`, `TextInput/SelectInput`, `Badge`, `Alert`, `EmptyState`, `LoadingBlock`, `Button`, `Toggle`) agar konsisten dengan modul existing.
- Data fetching via React Query (`@tanstack/react-query`) + `apiClient` axios (token/outlet header & refresh interceptor bawaan).
- Halaman berbentuk **Tabbed Workspace** (pola yang sama dengan catalog workspace): Employee Directory, Medical Compliance, Roster & Attendance, Leave & Overtime.
- Permission guard route/menu menggunakan permission backend (`hr:*`, `attendance:*`).

## 7. Catatan Integrasi Lanjutan

- **Payroll (Phase 2)** membaca PII dari `hr.employee_personal_details` dan rekap dari `attendance.monthly_attendance_summaries` yang `is_locked = true`.
- **Taxation (Phase 3)** memakai employee/tax subject yang mereferensikan data HR.
- `payroll_runs.journal_entry_id` dan komponen komisi integrasi Sprint 7 tetap `NULL`/longgar sesuai arahan PRD-005.

## 8. Cara Verifikasi

```bash
cd backend && go build ./... && go test ./internal/modules/hr/...
cd frontend && npm run build
```
