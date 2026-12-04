# User Stories Specification — Modul HR, Attendance, Payroll & Taxation

| Metadata Dokumen | Detail | 
| ----- | ----- | 
| **Kode Dokumen** | `US-005` (Pendamping `PRD-005 v2.1`) | 
| **Target Sprint** | **Sprint 2A** (`hr` & `attendance`) & **Sprint 2B** (`payroll` & `taxation`) | 
| **Total Cakupan** | **8 Epics — 22 User Stories** (Mencakup seluruh **58 Tabel** tervalidasi) | 
| **Referensi Integrasi** | `iam.users` (`UUID`), `master.*` (`INT`), dan modul hilir (`purchasing`, `frontoffice`, `clinical`, `sales`, `accounting`) | 

## Peta Alur & Ketergantungan Epic

```
flowchart LR
    classDef w1 fill:#fef3c7,stroke:#d97706,stroke-width:1.5px,color:#78350f;
    classDef w2 fill:#dbeafe,stroke:#2563eb,stroke-width:1.5px,color:#1e3a8a;

    subgraph W1["WAVE 1: SPRINT 2A (HR & ATTENDANCE)"]
        E1["Epic 1: Core HR,<br/>PII & Kontrak<br/>(US-HR-001..005)"]:::w1
        E2["Epic 2: Legalitas Medis<br/>STR/SIP & Kuota<br/>(US-HR-006..007)"]:::w1
        E3["Epic 3: Kompensasi,<br/>KPI & Offboarding<br/>(US-HR-008..009)"]:::w1
        E4["Epic 4: Shift, Geofence<br/>& Roster Cabang<br/>(US-ATT-001..003)"]:::w1
        E5["Epic 5: Absensi GPS,<br/>Cuti, Lembur & Rekap<br/>(US-ATT-004..006)"]:::w1
        E1 --> E2
        E1 --> E3
        E1 --> E4
        E4 --> E5
    end

    subgraph W2["WAVE 2: SPRINT 2B (PAYROLL & TAXATION)"]
        E6["Epic 6: Profil Pajak/BPJS<br/>& Kasbon Karyawan<br/>(US-PAY-001..002)"]:::w2
        E7["Epic 7: Payroll Run,<br/>Disbursement & Slip<br/>(US-PAY-003..004)"]:::w2
        E8["Epic 8: Tax Subjects,<br/>e-Faktur, Bupot & SPT<br/>(US-TAX-001..004)"]:::w2
        E6 --> E7
        E7 --> E8
    end

    E3 --> E6
    E5 --> E7

```

## WAVE 1 — SPRINT 2A: CORE HR & ATTENDANCE

### Epic 1: Core Employee Identity, PII, Family & Multi-Outlet Assignment (`schema: hr`)

#### US-HR-001: Onboarding Karyawan Baru & Penautan Akun Sistem

* **Prioritas:** Critical | **Estimasi:** 3 SP | **Tabel:** `hr.employees`, `iam.users`, `master.companies`, `master.outlets`

* **User Story:**

  > Sebagai **HR Manager**, saya ingin mendaftarkan data induk karyawan baru beserta cabang utama (`home_outlet_id`) dan menautkannya secara opsional ke akun login `iam.users`, sehingga setiap staf memiliki satu identitas tunggal yang konsisten di seluruh modul operasional.

* **Acceptance Criteria:**

  1. Sistem menghasilkan atau memvalidasi keunikan `employee_number` pada `hr.employees`.

  2. Relasi ke `master.companies(id)` dan `master.outlets(id)` menggunakan tipe data `INT`, sedangkan `user_id` merujuk ke `iam.users(id)` bertipe `UUID`.

  3. Satu akun `iam.users(id)` hanya dapat ditautkan ke maksimal satu profil `hr.employees` aktif.

  4. Status kepegawaian awal hanya menerima nilai valid (`ACTIVE`, `PROBATION`).

#### US-HR-002: Pengelolaan Data PII Sensitif, Rekening Bank Payroll & Alamat

* **Prioritas:** High | **Estimasi:** 3 SP | **Tabel:** `hr.employee_personal_details`, `hr.employee_addresses`, `master.banks`, `master.regions`

* **User Story:**

  > Sebagai **HR Admin**, saya ingin menyimpan data sensitif karyawan (NIK KTP, NPWP, nomor BPJS Kesehatan/Ketenagakerjaan, rekening bank penggajian, kontak darurat, serta alamat KTP/domisili) dalam satu sumber terpusat, sehingga bagian Payroll dan Pajak tidak perlu menginput ulang nomor identitas yang sama.

* **Acceptance Criteria:**

  1. `hr.employee_personal_details` memiliki relasi ketat 1:1 dengan `hr.employees` (`UNIQUE employee_id`) dan berfungsi sebagai *Single Source of Truth* untuk `nik`, `npwp`, `bpjs_kesehatan_no`, `bpjs_ketenagakerjaan_no`, serta rekening bank (`bank_id`, `bank_account_number`, `bank_account_name`).

  2. Pada `hr.employee_addresses`, *partial unique index* memastikan maksimal hanya satu alamat aktif yang memiliki `is_primary = true` per karyawan.

  3. Akses baca/ubah data PII dibatasi hanya untuk peran dengan izin khusus HR/Payroll.

#### US-HR-003: Pencatatan Data Keluarga & Penentuan Tanggungan PTKP

* **Prioritas:** Medium | **Estimasi:** 2 SP | **Tabel:** `hr.employee_families`

* **User Story:**

  > Sebagai **HR Admin**, saya ingin mencatat daftar anggota keluarga karyawan beserta status tanggungan pajaknya (`is_tax_dependent`), sehingga status PTKP PPh 21 (`TK/0` hingga `K/3`) dapat divalidasi secara akurat.

* **Acceptance Criteria:**

  1. Sistem menyimpan relasi keluarga (`SPOUSE`, `CHILD`, `PARENT`, `SIBLING`, `OTHER`) beserta NIK dan tanggal lahir.

  2. Sistem menampilkan ringkasan jumlah anggota keluarga dengan `is_tax_dependent = true` (maksimal 3 tanggungan sesuai regulasi pajak Indonesia) sebagai rekomendasi status PTKP pada profil pajak karyawan.

#### US-HR-004: Struktur Jabatan, Jenjang Grade & Penempatan Lintas Cabang

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `hr.job_positions`, `hr.job_levels`, `hr.employee_assignments`

* **User Story:**

  > Sebagai **HR Manager**, saya ingin mengelola katalog jabatan, jenjang kepangkatan (`level_order`), serta riwayat penempatan karyawan di satu atau beberapa outlet, sehingga sistem mengetahui posisi utama dan hak otoritas approval tiap karyawan di masing-masing cabang.

* **Acceptance Criteria:**

  1. Katalog `hr.job_positions` terhubung ke `master.departments(id)` dan dikategorikan ke dalam `MEDICAL`, `NON_MEDICAL`, `MANAGEMENT`, `SUPPORT`, atau `SALES`.

  2. Setiap karyawan hanya boleh memiliki satu baris penugasan aktif dengan `is_primary = true` pada `hr.employee_assignments`, sementara penugasan tambahan di outlet lain dicatat dengan `is_primary = false`.

  3. Sistem menolak penyimpanan apabila `effective_to < effective_from`.

#### US-HR-005: Manajemen Kontrak Kerja Legal & Pemantauan Masa Berlaku

* **Prioritas:** High | **Estimasi:** 3 SP | **Tabel:** `hr.employment_types`, `hr.employee_contracts`

* **User Story:**

  > Sebagai **HR Manager**, saya ingin mencatat kontrak kerja legal (PKWTT, PKWT, Dokter Mitra) beserta nomor kontrak, tanggal mulai/berakhir, dan dokumen digitalnya, sehingga saya mendapatkan peringatan sebelum masa kontrak karyawan habis.

* **Acceptance Criteria:**

  1. Sistem memvalidasi `end_date >= start_date` untuk jenis ikatan kerja berbasis kontrak (`is_contract_based = true`).

  2. Perpanjangan kontrak mencatat kenaikan `renewal_count` secara berurutan dan memperbarui status kontrak sebelumnya menjadi `RENEWED`.

  3. Dashboard HR menampilkan daftar kontrak berstatus `ACTIVE` yang akan berakhir dalam 30 hari ke depan.

### Epic 2: Kepatuhan Medis, Lisensi STR/SIP & Kapasitas Praktik (`schema: hr`)

#### US-HR-006: Pencatatan Legalitas Tenaga Medis (STR/SIP) & Auto-Blocking Booking

* **Prioritas:** Critical | **Estimasi:** 5 SP | **Tabel:** `hr.medical_practitioner_details`, `master.practitioner_specialties`

* **User Story:**

  > Sebagai **Clinical Compliance Officer**, saya ingin mencatat nomor dan masa berlaku STR serta SIP dokter, perawat, dan terapis, sehingga sistem secara otomatis memblokir penjadwalan tindakan medis apabila izin praktik tenaga medis tersebut telah kedaluwarsa.

* **Acceptance Criteria:**

  1. Sistem mendukung STR seumur hidup (`str_expiry_date = NULL`) maupun STR berjangka sesuai ketentuan UU Kesehatan No. 17/2023.

  2. Apabila `str_expiry_date` dan `sip_expiry_date` keduanya diisi, sistem memvalidasi `sip_expiry_date <= str_expiry_date`.

  3. Sistem menampilkan indikator peringatan pada H-90, H-60, dan H-30 sebelum `sip_expiry_date` berakhir.

  4. Endpoint pengecekan ketersediaan praktisi (untuk modul *Booking*) otomatis mengecualikan praktisi yang memiliki `sip_expiry_date < tanggal_kunjungan`.

```
flowchart TD
    A["Request Booking Praktisi<br/>(employee_id, visit_date)"] --> B{"Cek Profil Medis<br/>medical_practitioner_details"}
    B -->|Tidak Ada / Bukan Medis| X1["Tolak: Bukan Tenaga Medis"]
    B -->|Ada| C{"Cek SIP Expiry<br/>sip_expiry_date >= visit_date?"}
    C -->|Tidak / Kedaluwarsa| X2["Blokir: SIP Tidak Berlaku"]
    C -->|Ya| D{"Cek STR Berjangka<br/>str_expiry_date IS NULL OR >= visit_date?"}
    D -->|Tidak| X3["Blokir: STR Kedaluwarsa"]
    D -->|Ya| E{"Cek Roster & Cuti<br/>work_schedules = CONFIRMED & Tidak Cuti?"}
    E -->|Tidak Tersedia| X4["Tolak: Tidak Ada Jadwal / Sedang Cuti"]
    E -->|Tersedia| OK["Izinkan Booking Slot Praktisi ✅"]

```

#### US-HR-007: Konfigurasi Kuota Slot Praktik & Sertifikasi Keahlian Klinis

* **Prioritas:** Medium | **Estimasi:** 3 SP | **Tabel:** `hr.practitioner_schedules_config`, `hr.employee_certifications`, `hr.employee_educations`

* **User Story:**

  > Sebagai **Head Doctor**, saya ingin menetapkan batas maksimal slot pasien harian (`max_daily_slots`), batas jam praktik mingguan (`max_weekly_hours`), serta mencatat sertifikat keahlian klinis (seperti operator laser atau injeksi estetika), sehingga beban kerja dan kompetensi tenaga medis tetap terjaga.

* **Acceptance Criteria:**

  1. `hr.practitioner_schedules_config` menyimpan aturan kapasitas per kombinasi `(employee_id, outlet_id, day_of_week)` dengan validasi `end_time > start_time`.

  2. `hr.employee_certifications` menyimpan nama sertifikat, penerbit, nomor sertifikat, tanggal terbit, dan tanggal kedaluwarsa (`expiry_date >= issued_at`).

  3. `hr.employee_educations` menyimpan riwayat pendidikan formal dan gelar akademik karyawan.

### Epic 3: Tata Kelola Kompensasi Dasar, Evaluasi Kinerja & Offboarding (`schema: hr`)

#### US-HR-008: Matriks Rentang Gaji (Salary Grades), Gaji Pokok & Tunjangan Karyawan

* **Prioritas:** Critical | **Estimasi:** 5 SP | **Tabel:** `hr.salary_grades`, `hr.employee_salaries`, `hr.allowance_types`, `hr.employee_allowances`

* **User Story:**

  > Sebagai **Compensation & Benefit Specialist**, saya ingin menetapkan matriks rentang gaji per posisi/level serta mengatur gaji pokok dan komponen tunjangan aktif tiap karyawan, sehingga modul Payroll memiliki dasar perhitungan penghasilan tetap yang akurat.

* **Acceptance Criteria:**

  1. Sistem memberi peringatan (*soft warning*) jika nominal `basic_salary` pada `hr.employee_salaries` berada di luar rentang `min_salary` – `max_salary` pada `hr.salary_grades`.

  2. *Partial unique index* menjamin setiap karyawan hanya memiliki satu baris `hr.employee_salaries` dengan `is_active = true` pada satu waktu.

  3. `hr.allowance_types` membedakan tunjangan `FIXED`, `VARIABLE`, dan `REIMBURSEMENT` serta menyimpan flag `is_taxable` sebagai dasar objek PPh 21.

#### US-HR-009: Aturan Kelayakan Komisi, KPI Appraisal, Sanksi SP & Offboarding

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `hr.commission_eligibility_rules`, `hr.performance_appraisals`, `hr.disciplinary_actions`, `hr.termination_reasons`, `hr.employee_terminations`

* **User Story:**

  > Sebagai **HR Manager**, saya ingin mengatur syarat kelayakan komisi per peran, mencatat evaluasi KPI, menerbitkan Surat Peringatan (SP1–SP3), serta memproses *offboarding* karyawan keluar, sehingga status keaktifan karyawan dan hak finansialnya terkelola secara tertib.

* **Acceptance Criteria:**

  1. `hr.commission_eligibility_rules` mendefinisikan syarat minimum masa kerja (`min_tenure_months`) dan target minimum (`min_target_amount`) untuk setiap `role_type` (`BC`, `OM`, `DOCTOR`, `THERAPIST`, `NURSE`, `HOS`, `HOD`, `NEW_STAR_CUSTOMER`).

  2. Pencatatan `hr.disciplinary_actions` mendukung jenis sanksi `SP1`, `SP2`, `SP3`, `SUSPENSION`, `FINE`, dan `WARNING`.

  3. Saat `hr.employee_terminations` diselesaikan (`exit_clearance_status = 'CLEARED'`), sistem otomatis memperbarui `hr.employees.employment_status` menjadi `RESIGNED`/`TERMINATED`, mengisi `resigned_at`, dan menonaktifkan akses akun pada `iam.users`.

### Epic 4: Penjadwalan Shift, Roster Lintas Cabang & Tukar Shift (`schema: attendance`)

#### US-ATT-001: Master Shift, Pola Rotasi, Lokasi Geofencing GPS & Kalender Libur

* **Prioritas:** Critical | **Estimasi:** 3 SP | **Tabel:** `attendance.shifts`, `attendance.shift_patterns`, `attendance.work_locations`, `attendance.holiday_calendars`

* **User Story:**

  > Sebagai **HR Operations**, saya ingin mendefinisikan jam kerja shift (termasuk toleransi keterlambatan dan shift lintas hari), titik koordinat GPS beserta radius geofencing tiap outlet, serta kalender hari libur nasional, sehingga aturan presensi berlaku seragam di seluruh cabang.

* **Acceptance Criteria:**

  1. `attendance.shifts` memvalidasi `end_time > start_time` kecuali jika `is_overnight = true`, serta menyimpan `grace_minutes` untuk batas toleransi telat.

  2. `attendance.work_locations` mengikat `latitude`, `longitude`, dan `radius_meters` (`> 0`) ke setiap `master.outlets(id)`.

  3. `attendance.holiday_calendars` menandai hari libur nasional (`is_national`) dan cuti bersama (`is_cuti_bersama`) yang dikunci unik per `(holiday_date, name)`.

#### US-ATT-002: Penyusunan Roster Bulanan & Shift Perbantuan Cabang (Floating Shift)

* **Prioritas:** Critical | **Estimasi:** 5 SP | **Tabel:** `attendance.work_schedules`

* **User Story:**

  > Sebagai **Branch Manager**, saya ingin menyusun jadwal kerja riil (`work_schedules`) bulanan/mingguan bagi staf outlet saya dan menandai jadwal perbantuan dokter/terapis dari cabang lain (`is_floating = true`), sehingga jadwal praktik dokter keliling terbaca akurat oleh bagian resepsionis.

* **Acceptance Criteria:**

  1. `attendance.work_schedules` menjadi *Single Source of Truth* jadwal kerja riil per `(employee_id, work_date, shift_id)` dan mencatat `outlet_id` tempat bertugas aktual.

  2. Sistem mencegah penjadwalan seorang karyawan pada dua outlet berbeda di tanggal yang sama apabila jam shift-nya saling beririsan.

  3. Jadwal berstatus `SCHEDULED` atau `CONFIRMED` langsung diekspos ke modul *Booking* sebagai slot praktik aktif dokter/terapis di outlet terkait.

#### US-ATT-003: Pengajuan & Persetujuan Tukar Shift Antar Karyawan

* **Prioritas:** Medium | **Estimasi:** 3 SP | **Tabel:** `attendance.shift_swaps`, `attendance.work_schedules`

* **User Story:**

  > Sebagai **Staf Klinik / Terapis**, saya ingin mengajukan permohonan tukar jadwal shift dengan rekan kerja pada cabang yang sama, sehingga perubahan jadwal tetap tercatat resmi dan tidak dianggap mangkir (*absent*).

* **Acceptance Criteria:**

  1. Pengajuan `attendance.shift_swaps` menyimpan `requester_employee_id`, `target_employee_id`, `schedule_id`, dan alasan pertukaran.

  2. Ketika Branch Manager menyetujui (`status = 'APPROVED'`), sistem secara atomik memperbarui kepemilikan jadwal pada `attendance.work_schedules` dan menandai `source = 'SHIFT_SWAP'`.

### Epic 5: Transaksi Absensi GPS, Cuti/Izin, Lembur, Dinas Luar & Rekap Bulanan (`schema: attendance`)

#### US-ATT-004: Clock-In / Clock-Out Geofence & Pengajuan Koreksi Absensi

* **Prioritas:** Critical | **Estimasi:** 5 SP | **Tabel:** `attendance.attendance_logs`, `attendance.daily_attendances`, `attendance.attendance_corrections`, `attendance.attendance_audit_logs`

* **User Story:**

  > Sebagai **Karyawan**, saya ingin melakukan *clock-in* dan *clock-out* harian dengan verifikasi lokasi GPS dan foto selfie, serta mengajukan koreksi jika terjadi kendala teknis, sehingga catatan kehadiran saya akurat hingga akhir bulan.

* **Acceptance Criteria:**

  1. Setiap event absensi direkam ke `attendance.attendance_logs` secara *append-only* dengan menghitung status `is_within_geofence` berdasarkan jarak koordinat GPS terhadap `attendance.work_locations`.

  2. Sistem otomatis membentuk atau memperbarui satu baris `attendance.daily_attendances` per `(employee_id, work_date)` lengkap dengan perhitungan `total_work_minutes`, `late_minutes`, dan `early_leave_minutes`.

  3. Persetujuan pada `attendance.attendance_corrections` memperbarui `daily_attendances` dan wajib menulis jejak perubahan (`old_values` dan `new_values`) ke `attendance.attendance_audit_logs`.

#### US-ATT-005: Pengelolaan Kuota Cuti, Pengajuan Cuti/Izin & Approval Berjenjang

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `attendance.leave_types`, `attendance.leave_balances`, `attendance.leave_requests`, `attendance.leave_approvals`

* **User Story:**

  > Sebagai **Karyawan & Atasan**, saya ingin mengajukan cuti/izin secara digital dengan pengecekan sisa kuota otomatis dan alur persetujuan berjenjang, sehingga cuti yang disetujui otomatis memperbarui saldo cuti dan memblokir jadwal praktik klinik.

* **Acceptance Criteria:**

  1. `attendance.leave_balances` menghitung `remaining_days` secara otomatis (`entitled_days - used_days`) dan menolak pengajuan cuti berkuota jika `days_requested > remaining_days`.

  2. Sistem mewajibkan `attachment_url` apabila jenis cuti memiliki `requires_attachment = true` (misalnya Cuti Sakit dengan surat dokter).

  3. Persetujuan berjenjang dicatat di `attendance.leave_approvals` (`approval_level` 1, 2, dst.). Saat status akhir menjadi `APPROVED`, sistem atomik memotong `used_days`, mengisi `daily_attendances.status = 'ON_LEAVE'`, dan membatalkan/memblokir slot `work_schedules` pada rentang tanggal cuti tersebut.

#### US-ATT-006: Surat Perintah Lembur (SPKL), Dinas Luar & Penguncian Rekap Bulanan

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `attendance.overtime_requests`, `attendance.overtime_logs`, `attendance.official_duties`, `attendance.monthly_attendance_summaries`

* **User Story:**

  > Sebagai **HR Payroll Admin**, saya ingin memverifikasi jam lembur dan surat tugas dinas luar karyawan, lalu mengunci rekap presensi bulanan (`monthly_attendance_summaries`), sehingga data kehadiran siap diimpor ke proses penggajian tanpa risiko perubahan mendadak.

* **Acceptance Criteria:**

  1. Hanya jam lembur pada `attendance.overtime_logs` yang terhubung ke SPKL berstatus `APPROVED` dan memiliki `is_verified = true` yang dihitung ke total lembur bulanan.

  2. Pengajuan `attendance.official_duties` yang `APPROVED` menandai hari kerja sebagai `OFFICIAL_DUTY` dan mengecualikan syarat geofence outlet asal saat bertugas di `target_outlet_id` atau lokasi acara.

  3. Proses tutup periode absensi menghasilkan satu baris per karyawan pada `attendance.monthly_attendance_summaries` (`period = 'YYYY-MM'`) dengan `is_locked = true`; perubahan data presensi setelah terkunci hanya dapat dilakukan dengan membuka kunci oleh HR Manager dan tercatat di `attendance_audit_logs`.

## WAVE 2 — SPRINT 2B: PAYROLL & TAXATION

### Epic 6: Konfigurasi Pajak/BPJS Karyawan & Manajemen Kasbon (`schema: payroll`)

#### US-PAY-001: Konfigurasi Kebijakan PPh 21 (TER/PTKP) & Skema Iuran BPJS

* **Prioritas:** Critical | **Estimasi:** 3 SP | **Tabel:** `payroll.employee_tax_profiles`, `payroll.employee_bpjs_profiles`, `hr.employee_personal_details`

* **User Story:**

  > Sebagai **Payroll Specialist**, saya ingin mengatur metode pemotongan pajak (`GROSS`, `GROSS_UP`, `NET`), tarif efektif TER/PTKP, serta persentase dan batas atas iuran BPJS untuk setiap karyawan, sehingga sistem menghitung potongan wajib secara presisi.

* **Acceptance Criteria:**

  1. Nomor NPWP dan nomor kepesertaan BPJS ditampilkan langsung dari `hr.employee_personal_details` tanpa disimpan ulang di skema `payroll`.

  2. `payroll.employee_tax_profiles` menyimpan `ptkp_status`, `tax_method`, `effective_rate`, dan `tax_exemption_amount`.

  3. `payroll.employee_bpjs_profiles` menyimpan tarif porsi karyawan vs perusahaan (`jht_employee_rate`, `jht_company_rate`, `jp_employee_rate`, `jp_company_rate`, `kes_employee_rate`, `kes_company_rate`, `jkk_rate`, `jkm_rate`) serta batas atas dasar upah (`bpjs_ceiling`).

#### US-PAY-002: Pengajuan Pinjaman / Kasbon Karyawan & Rencana Cicilan

* **Prioritas:** Medium | **Estimasi:** 3 SP | **Tabel:** `payroll.payroll_advances`, `payroll.payroll_advance_installments`

* **User Story:**

  > Sebagai **Karyawan & Finance Manager**, saya ingin mengajukan dan menyetujui kasbon karyawan dengan skema cicilan per periode gaji, sehingga pemotongan angsuran berjalan otomatis di setiap siklus payroll hingga lunas.

* **Acceptance Criteria:**

  1. Sistem memvalidasi konsistensi nominal pinjaman dan cicilan (`ABS((installment_amount * installment_count) - amount) <= 1`).

  2. Alur status kasbon berjalan berurutan dari `REQUESTED` $\rightarrow$ `APPROVED` $\rightarrow$ `RELEASED` $\rightarrow$ `PAID_OFF`.

  3. Hanya kasbon berstatus `RELEASED` yang dijadwalkan untuk dipotong otomatis pada saat eksekusi *Payroll Run*.

### Epic 7: Eksekusi Payroll Run, Approval Berjenjang, Slip Gaji & Pencairan Bank (`schema: payroll`)

#### US-PAY-003: Kalkulasi Batch Penggajian (Payroll Run) Terintegrasi Lintas Skema

* **Prioritas:** Critical | **Estimasi:** 8 SP | **Tabel:** `payroll.payroll_periods`, `payroll.payroll_runs`, `payroll.payroll_components`, `payroll.payroll_items`, `payroll.payroll_component_lines`

* **User Story:**

  > Sebagai **Payroll Specialist**, saya ingin menjalankan proses hitung gaji bulanan (`payroll_runs`) yang secara otomatis menggabungkan gaji pokok, tunjangan, lembur, komisi, potongan BPJS, PPh 21, dan cicilan kasbon, sehingga seluruh komponen gaji tercatat rinci dan dapat diaudit.

* **Acceptance Criteria:**

  1. Periode penggajian pada `payroll.payroll_periods` harus berstatus `OPEN` atau `LOCKED` sebelum `payroll_runs` dapat dibuat.

  2. Dalam satu transaksi ACID, mesin kalkulasi membuat `payroll.payroll_items` per karyawan dan mengisi rincian baris pada `payroll.payroll_component_lines` lengkap dengan `source_type` dan `source_id`:

     * `BASIC` & `ALLOWANCE` dari `hr.employee_salaries` dan `hr.employee_allowances`.

     * `OVERTIME` & basis hari hadir dari `attendance.monthly_attendance_summaries`.

     * `COMMISSION` dari hasil komisi yang telah disetujui (`commission_run_id`).

     * `BPJS_EMPLOYEE`, `PPh21`, dan `ADVANCE` (mencatat baris baru di `payroll.payroll_advance_installments`).

  3. Seluruh perhitungan aritmetika menggunakan `shopspring/decimal` dan disimpan sebagai `NUMERIC(18,4)` dengan menjamin `net_salary = gross_earnings - total_deductions`.

```
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> CALCULATING : Jalankan Mesin Hitung
    CALCULATING --> CALCULATED : Items & Component Lines Terbentuk
    CALCULATED --> REVIEWED : Verifikasi HR / Payroll Lead
    REVIEWED --> APPROVED : Approval Finance Manager
    APPROVED --> PAID : Disbursement Bank SUCCESS
    CALCULATED --> REJECTED : Revisi Data
    REVIEWED --> REJECTED : Revisi Data
    DRAFT --> CANCELLED
    PAID --> [*]

```

#### US-PAY-004: Approval Berjenjang, Transfer Gaji (Disbursement) & Penerbitan Slip Gaji

* **Prioritas:** Critical | **Estimasi:** 5 SP | **Tabel:** `payroll.payroll_runs`, `payroll.payroll_disbursements`, `payroll.payslips`

* **User Story:**

  > Sebagai **Finance Manager & Karyawan**, saya ingin menerapkan persetujuan berjenjang sebelum gaji ditransfer melalui bank serta menerbitkan slip gaji digital yang dapat dikonfirmasi oleh karyawan, sehingga proses pencairan dana aman dan transparan.

* **Acceptance Criteria:**

  1. Perubahan status `payroll.payroll_runs` menegakkan pemisahan peran (`CALCULATED` $\rightarrow$ `REVIEWED` oleh `reviewed_by_user_id` $\rightarrow$ `APPROVED` oleh `approved_by_user_id`).

  2. Saat pencairan (`payroll.payroll_disbursements`) berstatus `SUCCESS`, sistem otomatis:

     * Mengubah status `payroll_runs` menjadi `PAID` dan menandai cicilan kasbon terkait sebagai `is_paid = true` (serta mengubah status kasbon menjadi `PAID_OFF` bila seluruh angsuran lunas).

     * Menerbitkan dokumen `payroll.payslips` untuk setiap karyawan.

  3. Karyawan dapat mengakses slip gaji miliknya sendiri dan menekan tombol konfirmasi penerimaan (`is_acknowledged = true`, mencatat `acknowledged_at`).

### Epic 8: Kepatuhan Perpajakan, e-Faktur PPN, Bukti Potong PPh & Pelaporan SPT (`schema: taxation`)

#### US-TAX-001: Registri Wajib Pajak (Tax Subjects) & Tarif Pajak Operasional

* **Prioritas:** High | **Estimasi:** 3 SP | **Tabel:** `taxation.tax_subjects`, `taxation.tax_rates`

* **User Story:**

  > Sebagai **Tax Officer**, saya ingin mengelola data profil perpajakan (NPWP/NIK, status PKP, nomor pengukuhan PKP, alamat KPP) untuk perusahaan, vendor, pelanggan, dan karyawan, serta memelihara tarif pajak sesuai regulasi DJP, sehingga setiap dokumen pajak memiliki identitas subjek dan tarif yang sah.

* **Acceptance Criteria:**

  1. `taxation.tax_subjects` mendukung `subject_type` bernilai `COMPANY`, `VENDOR`, `CUSTOMER`, dan `EMPLOYEE`, dengan constraint yang menjamin tepat satu kolom referensi entitas (`company_id`, `vendor_id`, `customer_id`, atau `employee_id`) terisi per baris.

  2. `taxation.tax_rates` menyimpan tarif PPN, PPh 21 (TER), PPh 23, PPh Pasal 4(2), PPh 22, dan Bea Meterai lengkap dengan periode efektif (`effective_date` – `expiry_date`).

#### US-TAX-002: Penerbitan Faktur Pajak PPN Keluaran & Pencatatan Faktur Pajak Masukan

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `taxation.tax_invoices`, `taxation.tax_invoice_items`

* **User Story:**

  > Sebagai **Tax Officer**, saya ingin menerbitkan Faktur Pajak Keluaran (`OUTGOING`) atas transaksi penjualan klinik berstatus PKP dan mencatat Faktur Pajak Masukan (`INCOMING`) dari faktur pembelian supplier, serta memantau status unggah e-Faktur, sehingga pengkreditan PPN Masukan dan Keluaran akurat.

* **Acceptance Criteria:**

  1. Sistem memvalidasi keunikan `invoice_number` (Nomor Seri Faktur Pajak) serta mencatat `issuer_subject_id` dan `receiver_subject_id`.

  2. Setiap baris pada `taxation.tax_invoice_items` menghitung `dp_value` (DPP) dan `vat_amount` (PPN) yang terakumulasi ke header `taxation.tax_invoices`.

  3. Status dokumen mendukung siklus `DRAFT` $\rightarrow$ `ISSUED` $\rightarrow$ `REPORTED` (atau `CANCELLED` / `REPLACED` dengan wajib mengisi `cancellation_reason`), serta pelacakan status e-Faktur (`NOT_SUBMITTED`, `UPLOADED`, `APPROVED`, `REJECTED`).

#### US-TAX-003: Penerbitan Bukti Potong PPh 21, PPh 23 & PPh Pasal 4(2)

* **Prioritas:** High | **Estimasi:** 5 SP | **Tabel:** `taxation.withholding_tax_transactions`

* **User Story:**

  > Sebagai **Tax Officer**, saya ingin sistem otomatis membuat transaksi pemotongan PPh 21 dari hasil *Payroll Run* yang telah disetujui, serta mencatat pemotongan PPh 23 atas jasa vendor dan PPh Pasal 4(2) atas sewa gedung cabang, sehingga seluruh bukti potong terinventarisasi rapi.

* **Acceptance Criteria:**

  1. Ketika `payroll.payroll_runs` berubah status menjadi `APPROVED`, sistem otomatis menghasilkan draf `taxation.withholding_tax_transactions` bertipe `PPh21` (`source_type = 'PAYROLL_RUN'`) untuk setiap karyawan yang memiliki potongan PPh 21 `> 0`.

  2. Untuk transaksi jasa vendor (`PPh23`) dan sewa properti (`PPh4Ayat2`), sistem memvalidasi persamaan `net_amount = gross_amount - tax_amount` dan menyimpan nomor bukti potong (`voucher_number`).

#### US-TAX-004: Kompilasi SPT Masa/Tahunan & Pencatatan Setoran Pajak (BPN)

* **Prioritas:** Medium | **Estimasi:** 3 SP | **Tabel:** `taxation.tax_return_submissions`, `taxation.tax_payments`

* **User Story:**

  > Sebagai **Tax Manager**, saya ingin mengompilasi laporan SPT Masa maupun Tahunan (`PPN_1111`, `PPh21_1721`, `PPh23`, `PPh4Ayat2`, `CORPORATE_1771`), mencatat nomor Bukti Penerimaan Elektronik (BPE) e-Filing, serta merekam setoran pajak beserta nomor BPN, sehingga seluruh kewajiban pelaporan dan pembayaran pajak perusahaan terdokumentasi tuntas.

* **Acceptance Criteria:**

  1. `taxation.tax_return_submissions` mengunci keunikan laporan per `(company_id, spt_type, tax_period)` dan menghitung selisih kurang/lebih bayar (`amount_due = total_payable - total_credit`).

  2. Pelaporan SPT mengikuti siklus `DRAFT` $\rightarrow$ `FILLED` $\rightarrow$ `SUBMITTED` $\rightarrow$ `RECEIVED` $\rightarrow$ `FINAL` dengan menyimpan `e_filing_reference`.

  3. `taxation.tax_payments` mencatat penyetoran pajak ke kas negara lengkap dengan `payment_date`, `payment_method_id`, dan nomor **BPN** (*Bukti Penerimaan Negara*).