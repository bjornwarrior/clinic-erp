# HR Module — Arsitektur, Audit, dan Panduan Pengguna

Dokumen ini merangkum arsitektur modul HR (`hr` + `logs`) pada branch `feat/hr-module-optimization-audit-logs`, termasuk ERD, alur transaksi audit atomik, state machine karyawan, serta panduan penggunaan UI.

## 1. Ringkasan Cakupan

- Skema: `hr` (master + data karyawan/transaksi) dan `logs` (audit trail HR).
- Entitas master/lookup HR (7): `job_positions`, `job_levels`, `employment_types`, `salary_grades`, `allowance_types`, `commission_eligibility_rules`, `termination_reasons`.
- Entitas inti/PII/transaksi HR (17): `employees`, `employee_personal_details`, `employee_addresses`, `employee_families`, `employee_assignments`, `employee_contracts`, `employee_salaries`, `employee_allowances`, `employee_work_experiences`, `employee_schedule_configs`, `medical_practitioner_details`, `practitioner_schedules_config`, `employee_certifications`, `employee_educations`, `performance_appraisals`, `disciplinary_actions`, `employee_terminations`.
- Audit log terpusat: `logs.hr_audit_logs` (BIGINT identity) untuk semua mutasi CRUD HR.
- Kontrak ID target (sesuai requirement): master/lookup = `INT IDENTITY` (FK master = INT), entitas core/PII/transaksi = `UUID`, audit log = `BIGINT IDENTITY`.

> Catatan lingkungan dev saat ini: DB dev yang diperiksa masih menunjukkan PK master UUID pada beberapa tabel lama; migrasi branch ini (`20261206100000_hr_module_optimization`) bersifat additive (kolom kontak/foto, work experience, employee schedule config, audit log `logs.hr_audit_logs`). Kode backend/frontend sudah diselaraskan ke kontrak ID target pada layer domain/API.

## 2. ERD (Mermaid)

```mermaid
erDiagram
    COMPANIES ||--o{ EMPLOYEES : employs
    OUTLETS ||--o{ EMPLOYEES : home_outlet
    EMPLOYEES ||--o| EMPLOYEE_PERSONAL_DETAILS : has
    EMPLOYEES ||--o{ EMPLOYEE_ADDRESSES : has
    EMPLOYEES ||--o{ EMPLOYEE_FAMILIES : has
    EMPLOYEES ||--o{ EMPLOYEE_ASSIGNMENTS : assigned
    EMPLOYEES ||--o{ EMPLOYEE_CONTRACTS : contracted
    EMPLOYEES ||--o{ EMPLOYEE_SALARIES : paid
    EMPLOYEES ||--o{ EMPLOYEE_ALLOWANCES : receives
    EMPLOYEES ||--o{ EMPLOYEE_WORK_EXPERIENCES : experienced
    EMPLOYEES ||--o{ EMPLOYEE_SCHEDULE_CONFIGS : scheduled
    EMPLOYEES ||--o| MEDICAL_PRACTITIONER_DETAILS : licensed
    EMPLOYEES ||--o{ PRACTITIONER_SCHEDULE_CONFIGS : practice_slots
    EMPLOYEES ||--o{ EMPLOYEE_CERTIFICATIONS : certified
    EMPLOYEES ||--o{ EMPLOYEE_EDUCATIONS : educated
    EMPLOYEES ||--o{ PERFORMANCE_APPRAISALS : reviewed
    EMPLOYEES ||--o{ DISCIPLINARY_ACTIONS : disciplined
    EMPLOYEES ||--o| EMPLOYEE_TERMINATIONS : terminated

    JOB_POSITIONS ||--o{ EMPLOYEE_ASSIGNMENTS : position
    JOB_LEVELS ||--o{ EMPLOYEE_ASSIGNMENTS : level
    OUTLETS ||--o{ EMPLOYEE_ASSIGNMENTS : outlet
    EMPLOYMENT_TYPES ||--o{ EMPLOYEE_CONTRACTS : type
    SALARY_GRADES ||--o{ EMPLOYEE_SALARIES : grade
    ALLOWANCE_TYPES ||--o{ EMPLOYEE_ALLOWANCES : type
    TERMINATION_REASONS ||--o{ EMPLOYEE_TERMINATIONS : reason

    EMPLOYEES ||--o{ HR_AUDIT_LOGS : audited

    EMPLOYEES {
        uuid id PK
        string employee_number UK
        int company_id FK
        int home_outlet_id FK
        string full_name
        string email
        string phone_number
        text photo_url
        text image_url_person
        string employment_status
        date joined_at
        bool is_active
    }
    EMPLOYEE_PERSONAL_DETAILS {
        uuid id PK
        uuid employee_id FK_UK
        string nik
        string npwp
        string bpjs_kesehatan_no
        string bpjs_ketenagakerjaan_no
        string bank_account_number
    }
    EMPLOYEE_ASSIGNMENTS {
        uuid id PK
        uuid employee_id FK
        int outlet_id FK
        int position_id FK
        int job_level_id FK
        bool is_primary
        date effective_from
        date effective_to
        bool is_active
    }
    EMPLOYEE_CONTRACTS {
        uuid id PK
        uuid employee_id FK
        int employment_type_id FK
        string contract_number
        date start_date
        date end_date
        string status
    }
    EMPLOYEE_WORK_EXPERIENCES {
        uuid id PK
        uuid employee_id FK
        string company_name
        string position_title
        date start_date
        date end_date
    }
    EMPLOYEE_SCHEDULE_CONFIGS {
        uuid id PK
        uuid employee_id FK
        int outlet_id FK
        smallint work_days_per_week
        smallint_array work_days
        date effective_from
        bool is_active
    }
    MEDICAL_PRACTITIONER_DETAILS {
        uuid id PK
        uuid employee_id FK_UK
        string str_number
        date str_expiry_date
        string sip_number
        date sip_expiry_date
    }
    EMPLOYEE_SALARIES {
        uuid id PK
        uuid employee_id FK
        int salary_grade_id FK
        decimal basic_salary
        date effective_from
        bool is_active
    }
    EMPLOYEE_ALLOWANCES {
        uuid id PK
        uuid employee_id FK
        int allowance_type_id FK
        decimal amount
        date effective_from
        bool is_active
    }
    EMPLOYEE_TERMINATIONS {
        uuid id PK
        uuid employee_id FK_UK
        int termination_reason_id FK
        date termination_date
        string exit_clearance_status
    }
    HR_AUDIT_LOGS {
        bigint id PK
        string entity_type
        string entity_id
        uuid employee_id FK
        string action
        uuid actor_user_id
        text_array changed_fields
        jsonb old_values
        jsonb new_values
        string reason
        timestamptz created_at
    }
    JOB_POSITIONS { int id PK string code string name bool is_active }
    JOB_LEVELS { int id PK string code string name int level_order }
    EMPLOYMENT_TYPES { int id PK string code string name }
    SALARY_GRADES { int id PK string code int position_id int job_level_id }
    ALLOWANCE_TYPES { int id PK string code string name }
    COMMISSION_ELIGIBILITY_RULES { int id PK string code string role_type }
    TERMINATION_REASONS { int id PK string code string reason_category }
```

## 3. Sequence Diagram — Mutasi HR + Audit Atomik (Same TX)

```mermaid
sequenceDiagram
    autonumber
    actor User as HR User
    participant FE as Frontend HR Workspace
    participant API as HR Handler/Service
    participant Repo as HR Repository (DBTX)
    participant Audit as AuditService.Log(ctx, tx)
    participant DB as PostgreSQL

    User->>FE: Simpan perubahan (create/update/delete)
    FE->>API: HTTP request + payload
    API->>API: Validasi payload + business rules
    API->>DB: BEGIN TX
    API->>Repo: Mutasi entity (exec=tx)
    Repo->>DB: INSERT/UPDATE/DELETE ... RETURNING
    DB-->>Repo: row result
    Repo-->>API: entity/result
    API->>Audit: Log(ctx, tx, entity, action, old/new)
    Audit->>Audit: Mask PII (NIK/NPWP/BPJS/bank_account_number)
    Audit->>DB: INSERT logs.hr_audit_logs (same tx)
    DB-->>Audit: audit row inserted
    alt mutation + audit sukses
        API->>DB: COMMIT
        API-->>FE: 200/201 success
        FE-->>User: Tampilkan data terbaru + audit timeline
    else error mutasi / error audit
        API->>DB: ROLLBACK
        API-->>FE: error response
        FE-->>User: Tampilkan error, data tidak berubah
    end
```

## 4. State Diagram — Status Karyawan

```mermaid
stateDiagram-v2
    [*] --> DRAFT_PROFILE
    DRAFT_PROFILE --> ACTIVE: Create employee / Activate
    ACTIVE --> PROBATION: Set probation
    PROBATION --> ACTIVE: Probation passed
    ACTIVE --> ON_LEAVE: Leave/temporary status
    ON_LEAVE --> ACTIVE: Return to work
    ACTIVE --> RESIGNED: Offboarding (resign)
    ACTIVE --> TERMINATED: Offboarding (terminated)
    PROBATION --> TERMINATED: Termination
    RESIGNED --> [*]
    TERMINATED --> [*]
    RETIRED --> [*]
    ACTIVE --> RETIRED: Retirement
```

## 5. Aturan Bisnis Penting

- **Assignment utama/sekunder + periode**: assignment memiliki `effective_from/effective_to`; assignment primary aktif harus tunggal per karyawan (primary lain didemote). `home_outlet_id` karyawan disinkronkan saat primary assignment dibuat/diupdate/dihapus sesuai kondisi.
- **Validasi medis**: `sip_expiry_date <= str_expiry_date` saat STR ada; format tanggal divalidasi.
- **Jadwal**: `practitioner_schedules_config` untuk slot praktisi; `employee_schedule_configs` untuk jadwal mingguan semua karyawan (Sen–Min, hitung hari kerja).
- **Audit log wajib**: setiap mutasi HR menulis `logs.hr_audit_logs` dalam transaksi yang sama dengan mutasi data.
- **PII masking**: field sensitif (`nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, `bank_account_number`) dimask sebelum disimpan ke `old_values/new_values`.
- **Master delete**: endpoint delete master lookup diperlakukan sebagai soft-deactivate (`is_active=false`) + audit action `DEACTIVATED`.

## 6. Panduan Pengguna (Bahasa Indonesia)

### 6.1 Membuka Workspace HR
1. Buka menu HR > Direktori Karyawan.
2. Pilih karyawan dari daftar untuk membuka panel 360°.
3. Gunakan tab: Profil, Penempatan, Kompensasi, Medis & Jadwal, Offboarding, Audit.

### 6.2 Edit Profil Karyawan
1. Pilih karyawan.
2. Ubah field profil (nama, email, nomor telepon, foto/avatar, identitas personel, status, tanggal bergabung, dll).
3. Klik **Simpan**. Sistem menyimpan perubahan dan mencatat audit log.

### 6.3 Penempatan (Primary/Secondary) & Kontrak
1. Buka tab **Penempatan**.
2. Isi cabang, posisi, level, tanggal efektif, dan centang **Utama** jika assignment primary.
3. Klik **Tambah/Update Penempatan**. Sistem memastikan hanya satu primary aktif.
4. Untuk kontrak, isi tipe kerja, nomor, tanggal mulai/akhir lalu simpan. Gunakan Edit/Hapus untuk koreksi.

### 6.4 Kompensasi, Tunjangan, Appraisal, Disipliner
1. Buka tab **Kompensasi**.
2. Tambah/update/hapus gaji pokok, tunjangan, appraisal, dan tindakan disipliner.
3. Gunakan tombol Edit/Hapus pada baris data.

### 6.5 Medis, Jadwal Mingguan, Pengalaman, Pendidikan, Sertifikasi
1. Buka tab **Medis & Jadwal**.
2. Isi STR/SIP/praktisi. Pastikan masa berlaku SIP tidak melebihi STR.
3. Atur jadwal mingguan dengan tombol hari **Sen–Min**; jumlah hari kerja terhitung otomatis.
4. Tambah/hapus pengalaman kerja, pendidikan, dan sertifikasi.

### 6.6 Offboarding / Terminasi
1. Buka tab **Offboarding**.
2. Isi alasan, tanggal terminasi, last working date, severance, exit clearance, dan catatan handover.
3. Simpan offboarding. Gunakan Hapus Terminasi bila perlu koreksi.

### 6.7 Melihat Audit Log
1. Buka tab **Audit**.
2. Lihat daftar perubahan: aksi, entitas, actor, waktu, changed fields.
3. Buka **Lihat diff old → new** untuk melihat nilai sebelum/sesudah (PII sensitif ditampilkan masked).

## 7. Verifikasi Teknis yang Dilakukan

- `cd backend && go build ./...` (PASS)
- `cd backend && go test ./internal/modules/hr/...` (PASS)
- `cd frontend && npm run -s build` (PASS)
- Seed idempotent dijalankan 2x:
  - `docker exec -i erp_postgres psql -U erp_user -d erp_db -v ON_ERROR_STOP=1 < backend/seeds/hr_module_seed.sql` (PASS, 2x)
- Snapshot count setelah run ke-2 (contoh): employees=16, assignments=19, contracts=17, salaries=14, allowances=10, schedule_configs=2, medical_details=6, work_experiences=2, audit_logs=2.

## 8. File Penting

- Migrasi: `backend/migrations/20261206100000_hr_module_optimization.up.sql` / `.down.sql`
- Seeder: `backend/seeds/hr_module_seed.sql`
- Audit service: `backend/internal/modules/hr/service/audit_service.go`
- Service (same-tx): `backend/internal/modules/hr/service/employee_service.go`, `medical_service.go`
- Repo DBTX: `backend/internal/modules/hr/repository/helpers.go` + repo HR
- Frontend workspace: `frontend/src/modules/hr/pages/EmployeeDirectoryPage.tsx`, `frontend/src/modules/hr/services/hrApi.ts`, `frontend/src/modules/hr/types/hr.ts`
- Test: `backend/internal/modules/hr/service/hr_integration_test.go`
