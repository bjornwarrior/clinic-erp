# Product Requirements Document (PRD): Modul Attendance & Time Management

| Atribut Dokumen | Detail Spesifikasi | 
| ----- | ----- | 
| **Nama Modul** | Attendance, Shift Roster, Geofencing & Leave Management (`attendance`) | 
| **Sistem** | Glory Clinic Management System — Enterprise Aesthetic & Health Clinic ERP | 
| **Versi Dokumen** | v1.1 (MVP Core + Standalone Sidebar Navigation + Inline Daily Shift Edit & Granular Audit Trail) | 
| **Tanggal** | 08 Desember 2026 | 
| **Status** | Siap untuk Implementasi (`Ready for Development`) | 
| **Dependensi Modul** | `iam` (Autentikasi & RBAC), `hr` (Profil Karyawan & Pola Jadwal Mingguan), `master` (Outlet & Perangkat), `payroll` (Konsumsi Rekap Bulanan) | 

## 1. Ringkasan Eksekutif & Tujuan Produk

Modul **Attendance** mengelola seluruh siklus waktu kerja karyawan klinik kecantikan dan kesehatan—mulai dari konfigurasi shift dan titik koordinat GPS cabang (*geofencing*), penyusunan jadwal kerja (*roster*), pencatatan kehadiran berbasis web yang terikat langsung dengan akun login IAM, manajemen kuota dan persetujuan cuti/izin/sakit, penyesuaian shift langsung dari rekap harian oleh pemegang otoritas, hingga penguncian rekapitulasi bulanan yang siap dikonsumsi oleh modul **Payroll**.

### Prinsip Arsitektur Inti

1. **Tanpa Stored Procedure (SP):** Seluruh logika bisnis—perhitungan radius GPS (*Haversine*), kalkulasi menit keterlambatan (`late_minutes`), durasi kerja (`total_work_minutes`), rekalkulasi otomatis saat shift diubah di rekap harian, pemotongan saldo cuti, dan agregasi bulanan—dieksekusi di **Go Service Layer** agar mudah diuji (`go test`), mudah di-*debug*, dan terlacak penuh di Git.

2. **Write-Through & Pre-Computed Read:** Perhitungan status harian dilakukan saat transaksi terjadi (*clock-in*, *clock-out*, *edit shift*, *approval cuti/koreksi*) dan langsung disimpan ke `attendance.daily_attendances`, sehingga tampilan kalender dan dashboard harian tetap instan tanpa agregasi berat saat halaman dibuka.

3. **Same-Transaction Atomicity (`DBTX`):** Setiap mutasi data dan penulisan jejak audit (`attendance.attendance_audit_logs`) dijalankan dalam **satu transaksi database yang sama** (*hard-fail* / rollback otomatis jika log audit gagal ditulis).

4. **Standar Hybrid ID & Storage Terpisah:**

   * Master/Lookup (`shifts`, `shift_patterns`, `work_locations`, `holiday_calendars`, `leave_types`): `INT GENERATED ALWAYS AS IDENTITY`.

   * Data Inti & Transaksional (`work_schedules`, `attendance_logs`, `daily_attendances`, `attendance_corrections`, `leave_balances`, `leave_requests`, `leave_approvals`, `monthly_attendance_summaries`): `UUID`.

   * Audit Log (`attendance.attendance_audit_logs`): `BIGINT GENERATED ALWAYS AS IDENTITY`.

   * Bukti foto presensi dan lampiran surat dokter disimpan di `/storage/uploads/attendance/YYYY-MM/` (terpisah dari direktori kode sumber `/backend`).

---

## 2. Arsitektur Navigasi & Struktur Menu Frontend (`DashboardLayout`)

### 2.1 Pemisahan Grup Navigasi `Attendance` dari `HR`
Sebelumnya, menu terkait kehadiran masih bergabung di dalam grup navigasi **HR**. Pada implementasi ini, **Attendance dipisahkan menjadi grup navigasi sidebar tersendiri** bernama **`Attendance`** (sejajar dengan grup `HR`, `Payroll`, `Master Data`, dll.) agar operasional absensi harian lebih cepat diakses dan batas tanggung jawab antar modul tetap tegas.

### 2.2 Struktur Sub-Menu di Dalam Grup Navigasi `Attendance`

| Urutan | Label Menu Sidebar | Route Frontend | Target Pengguna & Deskripsi Singkat |
| :---: | :--- | :--- | :--- |
| **1** | **Absensi Web (Clock-In/Out)** | `/attendance/clock` | Halaman presensi mandiri karyawan (GPS + Foto Selfie) terikat akun login IAM. |
| **2** | **Jadwal & Roster Kerja** | `/attendance/schedules` | Kalender roster bulanan, penugasan shift karyawan, dan tombol *Auto-Generate Roster*. |
| **3** | **Summary Daily** | `/attendance/daily` | Kalender & tabel rekap harian lintas karyawan dilengkapi tombol **Edit Shift** (khusus pemilik permission). |
| **4** | **Summary Monthly** | `/attendance/monthly` | Matriks & kalender rekap bulanan (`YYYY-MM`) dengan fitur **Generate & Kunci Rekap Payroll**. |
| **5** | **Attendance Logs** | `/attendance/logs` | Riwayat tap mentah (*immutable*) dengan indikator radius GPS dan modal **Viewer Bukti Foto**. |
| **6** | **Cuti, Izin & Koreksi** | `/attendance/leaves` | Manajemen saldo kuota cuti, form pengajuan cuti/izin/sakit & koreksi absensi, serta antrean **Approval** OM/HR. |
| **7** | **Master Data Attendance** | `/attendance/master` | Pengelolaan 5 data referensi: *Master Shift*, *Pola Shift*, *Lokasi & Geofencing Outlet*, *Kalender Libur*, dan *Jenis Cuti/Izin*. |
| **8** | **Riwayat Audit Attendance** | `/attendance/audit-logs` | Jejak audit perubahan jadwal/shift, waktu approval cuti/koreksi, dan penguncian rekap bulanan. |

*(Catatan Migrasi Navigasi: Hapus tautan sub-menu kehadiran lama dari grup menu `HR` pada `DashboardLayout.tsx` sehingga tidak terjadi duplikasi menu di sidebar).*

---

## 3. Peran Pengguna, Matriks RBAC & Pembatasan Scope Data

Sistem menerapkan kontrol akses berlapis berdasarkan izin IAM (`iam.permissions`) dan cakupan cabang (*outlet data-scoping*):

| Peran / Role | Scope Data Cabang | Hak Akses Utama di Modul Attendance | Permission Kritis | 
| ----- | ----- | ----- | ----- | 
| **Staf Klinik / Dokter / Terapis / Kasir** | Hanya data pribadi (`employee_id` dari token login IAM) | Melakukan Web Clock-In & Clock-Out (GPS + Selfie), melihat jadwal shift & kalender kehadiran pribadi, melihat sisa kuota cuti, mengajukan Cuti/Izin/Sakit, dan mengajukan Koreksi Absensi. | `attendance:self:clock`, `attendance:self:read`, `attendance:leave:request`, `attendance:correction:request` | 
| **Kepala Cabang / Outlet Manager (OM)** | Karyawan yang bertugas di cabang yang dipimpinnya | Memantau dashboard & kalender harian/bulanan cabang, melihat foto bukti clock-in, menyetujui/menolak Cuti/Izin/Sakit & Koreksi Absensi timnya, serta **mengubah shift karyawan langsung dari Summary Daily**. | `attendance:outlet:read`, `attendance:daily:edit_shift`, `attendance:leave:approve`, `attendance:correction:approve` | 
| **HR Admin / HR Manager** | Seluruh cabang (*Multi-Outlet*) atau filter per cabang | Kelola Master Shift, Pola Shift, Geofencing Outlet, Kalender Libur, Jenis Cuti, Generator Roster Bulanan, Kuota Cuti Karyawan, **Edit Shift di Summary Daily**, Approval tingkat lanjut, **Generate & Kunci Rekap Bulanan**, serta inspeksi penuh **Audit Logs**. | `attendance:master:manage`, `attendance:roster:manage`, `attendance:daily:edit_shift`, `attendance:monthly:lock`, `attendance:audit:read` | 
| **Payroll Officer** | Seluruh cabang (*Read-Only* pada rekap terkunci) | Membaca `monthly_attendance_summaries` yang berstatus `Terkunci (Locked)` untuk pemrosesan gaji dan komisi. | `attendance:monthly:read` | 

## 4. Spesifikasi Fitur MVP & Aturan Bisnis

### 4.1 Master Data Attendance & Geofencing

Pengelolaan data referensi yang menjadi dasar validasi kehadiran dan perhitungan waktu kerja:

* **Master Shift (`attendance.shifts`):** Kode shift, nama shift (mis. *Shift Pagi Klinik*, *Shift Siang*, *Full Day*), `start_time`, `end_time`, `grace_minutes` (toleransi keterlambatan, default 5 menit), `break_start`/`break_end`, flag `is_overnight` (shift lintas hari), dan status `is_active`.

* **Master Pola Shift (`attendance.shift_patterns`):** Definisi siklus rotasi (mis. `5-2`, `6-1`, atau rotasi 3 shift) dengan `pattern_days` dan deskripsi pola.

* **Master Lokasi Kerja & Geofencing (`attendance.work_locations`):** Terikat ke `outlet_id` (`INT` ke `master.outlets`), menyimpan `latitude`, `longitude`, dan `radius_meters` (default 100 meter). Mendukung lebih dari satu titik lokasi per cabang jika diperlukan.

* **Master Kalender Hari Libur (`attendance.holiday_calendars`):** Tanggal merah nasional (`is_national`) dan cuti bersama (`is_cuti_bersama`) per tahun (`year`).

* **Master Jenis Cuti & Izin (`attendance.leave_types`):** Kategori ketidakhadiran (mis. *Cuti Tahunan*, *Sakit dengan Surat Dokter*, *Izin Khusus Menikah/Duka*, *Izin Potong Gaji*), flag `is_paid`, batas maksimal hari/tahun (`max_days_per_year`), dan kewajiban lampiran (`requires_attachment`).

### 4.2 Manajemen Jadwal & Generator Roster (`attendance.work_schedules`)

* **Fungsi:** Menentukan shift aktif karyawan pada setiap tanggal kalender (`work_date`) dan outlet tempat bertugas (`outlet_id`).

* **Auto-Generate Roster:** HR/OM dapat menekan tombol **"Generate Roster Periode"** yang otomatis membaca konfigurasi hari kerja mingguan karyawan dari modul HR (`hr.employee_schedule_configs`) dan memetakannya ke `work_schedules` (serta otomatis menandai hari libur dari `holiday_calendars`).

* **Audit Pembuatan & Perubahan Jadwal:** Setiap pembuatan roster baru (baik satuan maupun *batch generate*) dan setiap perubahan jadwal wajib tercatat di `attendance.attendance_audit_logs` dengan informasi pembuat (`actor`), waktu pembuatan, dan detail shift yang ditetapkan.

### 4.3 Web Clock-In & Clock-Out Berbasis IAM, GPS & Kamera

* **Identitas Terikat Sesi Login IAM:**

  * Frontend **tidak menyediakan** pilihan dropdown karyawan pada halaman absensi.

  * Backend mengekstrak `user_id` dari JWT token sesi login IAM, memetakannya ke `hr.employees.id` (`employee_id`), dan langsung menampilkan profil karyawan, cabang penempatan aktif, serta jadwal shift hari ini.

  * Karyawan yang berstatus non-aktif (`RESIGNED` / `TERMINATED`) otomatis ditolak oleh sistem.

* **Validasi Lokasi GPS (Geofencing):**

  * Browser mengambil koordinat aktual pengguna melalui HTML5 Geolocation API (`latitude`, `longitude`) dan memblokir proses jika izin lokasi ditolak atau akurasi GPS tidak valid.

  * Go Service menghitung jarak antara koordinat karyawan dengan titik `attendance.work_locations` cabang tujuan menggunakan formula **Haversine**.

  * Jika jarak $\le$ `radius_meters`, sistem menandai `is_within_geofence = true`; jika di luar radius, sistem menandai `is_within_geofence = false` (dapat dikonfigurasi apakah ditolak keras atau diizinkan masuk dengan status *Di Luar Radius* untuk ditinjau OM/HR).

* **Wajib Bukti Foto Kamera:**

  * Karyawan wajib mengambil foto bukti kehadiran saat *Clock-In* dan *Clock-Out* (file diunggah melalui `multipart/form-data` ke `/storage/uploads/attendance/YYYY-MM/`, tanpa input URL manual).

* **Kalkulasi Write-Through Otomatis:**

  1. Simpan record mentah ke `attendance.attendance_logs` (`CLOCK_IN` / `CLOCK_OUT`).

  2. Saat `CLOCK_IN`: Bandingkan `logged_at` dengan `shifts.start_time + shifts.grace_minutes`. Jika melewati batas toleransi, hitung selisihnya ke `late_minutes` dan set `status = 'LATE'`; jika tepat waktu, set `late_minutes = 0` dan `status = 'PRESENT'`.

  3. Saat `CLOCK_OUT`: Hitung `total_work_minutes` (`clock_out_at - clock_in_at`) dan `early_leave_minutes` jika pulang sebelum `shifts.end_time`, lalu perbarui baris tanggal yang sama di `attendance.daily_attendances`.

### 4.4 Attendance Logs & Viewer Bukti Foto (`attendance.attendance_logs`)

* **Tampilan & Fitur:**

  * Menampilkan daftar log presensi mentah secara kronologis (*read-only / immutable*) lengkap dengan nama karyawan, cabang, tipe tap (`Masuk` / `Pulang`), waktu presisi (`WIB`), koordinat GPS (dengan tautan preview peta/koordinat), badge status radius (**`Dalam Radius`** hijau vs **`Luar Radius`** kuning/merah), serta tombol **`Lihat Bukti Foto`** yang membuka modal preview gambar beresolusi penuh.

* **Filter Ketat (Server-Side + AJAX Debounce):**

  * Pencarian Karyawan (Nama / NIP) dengan **AJAX debounce 350ms–400ms**.

  * Filter **Cabang / Outlet** (otomatis dikunci ke cabang OM jika user bukan HR Admin).

  * Filter **Rentang Tanggal** (`start_date` s/d `end_date`, default hari ini).

  * Filter **Jenis Log** (`Semua`, `Clock-In / Masuk`, `Clock-Out / Pulang`).

  * Filter **Status Geofence** (`Semua`, `Dalam Radius`, `Luar Radius`).

### 4.5 Kalender & Tabel Summary Daily + Inline Edit Shift (Permission-Gated)

* **Dua Mode Tampilan:**

  1. **Tampilan Kalender Bulanan (Per Karyawan / Tim):** Grid kalender interaktif dengan kode warna status harian (`Hadir`, `Terlambat`, `Alfa`, `Cuti/Izin`, `Dinas Luar`, `Libur`, `Tidak Terjadwal`).

  2. **Tampilan Tabel Rekap Harian (Lintas Karyawan):** Menampilkan tanggal, nama & posisi karyawan, cabang, **Shift Terjadwal**, jam `Clock-In`, jam `Clock-Out`, total jam kerja, menit terlambat, status kehadiran, dan status verifikasi.

* **Fitur Edit Shift Langsung dari Summary Daily (Khusus Pemilik Permission):**

  * Tombol/ikon **`Edit Shift`** pada setiap baris/sel tanggal hanya dirender di UI jika user memiliki permission **`attendance:daily:edit_shift`** (dan divalidasi ulang oleh middleware RBAC di backend).

  * **Aturan Bisnis & Rekalkulasi Otomatis Saat Shift Diubah:**

    1. **Validasi Penguncian Periode:** Jika periode `YYYY-MM` pada `attendance.monthly_attendance_summaries` sudah berstatus `is_locked = true`, aksi Edit Shift ditolak (`409 Conflict`: *"Periode absensi bulan ini sudah dikunci untuk payroll"*).

    2. **Input Modal Edit Shift:** Pemegang izin memilih `shift_id` baru dari dropdown Master Shift aktif dan **wajib mengisi Alasan Perubahan Shift (`reason`)** (mis. *"Pertukaran jadwal mendadak dokter jaga"*).

    3. **Eksekusi Transaksi Atomik (Go Service):**

       * Memperbarui `shift_id` pada `attendance.daily_attendances` (dan menyinkronkan `attendance.work_schedules` pada tanggal tersebut jika jadwalnya ada).

       * **Menghitung ulang otomatis** `late_minutes`, `early_leave_minutes`, `total_work_minutes`, dan `status` (`PRESENT` vs `LATE`) dengan membandingkan jam `clock_in_at` dan `clock_out_at` yang sudah tercatat terhadap `start_time`, `end_time`, dan `grace_minutes` milik **shift yang baru**.

       * Mencatat perubahan tersebut ke `attendance.attendance_audit_logs` dengan `entity_type = 'DAILY_ATTENDANCE'` (dan/atau `'WORK_SCHEDULE'`), `action = 'SHIFT_CHANGED'`, nilai `old_values` (nama shift lama, telat lama, status lama), `new_values` (nama shift baru, telat baru, status baru), `actor_employee_id`, `reason`, dan timestamp kejadian.

* **Filter Ketat Summary Daily:**

  * Pencarian Karyawan (Nama / NIP) dengan **AJAX debounce 350ms–400ms**.

  * Filter **Cabang / Outlet** (dibatasi otomatis oleh scope akses user).

  * Filter **Posisi / Jabatan (`position_id`)** & **Jenjang Level (`job_level_id`)**.

  * Filter **Shift (`shift_id`)**.

  * Filter **Status Kehadiran** (`Semua Status`, `Hadir`, `Terlambat`, `Alfa`, `Cuti / Izin`, `Libur`, `Belum Terjadwal`).

  * Filter **Status Verifikasi** (`Semua`, `Sudah Diverifikasi`, `Belum Diverifikasi`).

  * Filter **Rentang Tanggal / Bulan (`YYYY-MM`)**.

### 4.6 Pengajuan & Approval Koreksi Absensi (`attendance.attendance_corrections`)

* Karyawan dapat mengajukan koreksi untuk kasus lupa *clock-in*, lupa *clock-out*, atau kendala GPS dengan menyertakan jam usulan dan alasan.

* Saat OM/HR menyetujui (`APPROVED`), Go Service memperbarui `clock_in_at`/`clock_out_at` pada `daily_attendances`, menghitung ulang durasi & keterlambatan, serta mencatat timestamp approval beserta pelakunya di `attendance_audit_logs`.

### 4.7 Pengajuan & Approval Cuti / Izin / Sakit (`leave_balances`, `leave_requests`, `leave_approvals`)

* **Manajemen Saldo Kuota (`leave_balances`):** HR menetapkan jatah hari cuti per tahun (`entitled_days`), sistem menampilkan `used_days` dan `remaining_days` secara otomatis.

* **Pengajuan Karyawan (`leave_requests`):**

  * Form pemilihan jenis cuti/izin, tanggal mulai (`start_date`), tanggal selesai (`end_date`), perhitungan jumlah hari kerja (`days_requested`), alasan, dan upload bukti lampiran (wajib jika `leave_types.requires_attachment = true`, misalnya Surat Keterangan Dokter).

  * Validasi sisa kuota otomatis sebelum pengajuan dikirim.

* **Alur Persetujuan & Dampak Transaksional (`leave_approvals`):**

  * OM/HR meninjau antrean pengajuan dengan filter ketat (Cabang, Jenis Cuti, Status `Menunggu Persetujuan` / `Disetujui` / `Ditolak`, Rentang Tanggal, dan Pencarian Karyawan AJAX debounce).

  * Saat status diubah menjadi **`APPROVED`**:

    1. Menambah `used_days` pada `attendance.leave_balances`.

    2. Mengisi/memperbarui baris di `attendance.daily_attendances` sepanjang rentang `start_date` s/d `end_date` dengan status **`ON_LEAVE`**.

    3. Menyimpan record persetujuan di `leave_approvals` (`decided_at`) dan mencatat entri `APPROVED` ke `attendance.attendance_audit_logs` lengkap dengan **waktu approval persis** dan catatan approver.

### 4.8 Kalender & Tabel Summary Monthly Siap-Payroll (`monthly_attendance_summaries`)

* **Tampilan Kalender & Matriks Bulanan:**

  * Menampilkan ringkasan per karyawan untuk periode `YYYY-MM`: `total_work_days`, `total_late_minutes`, `total_leave_days`, `total_overtime_minutes`, `total_absent_days`, dan `total_official_duty_days`.

  * Dilengkapi visualisasi kalender mini/heatmap kehadiran bulanan per karyawan saat baris diklik.

* **Generate & Penguncian Periode (`is_locked`):**

  * Tombol **"Hitung Ulang Rekap Bulanan"** menjumlahkan seluruh data `daily_attendances` pada periode tersebut.

  * Tombol **"Kunci Rekap Payroll (`Lock`)"** mengubah `is_locked = true` dan mengisi `processed_at`. Setelah terkunci, seluruh perubahan pada `daily_attendances`, edit shift, koreksi absensi, maupun cuti di bulan tersebut diblokir hingga dibuka kembali oleh HR Manager (`UNLOCKED` dengan alasan wajib yang tercatat di audit log).

* **Filter Ketat Summary Monthly:**

  * Filter **Periode Bulan & Tahun (`YYYY-MM`)** (wajib).

  * Filter **Cabang / Outlet**, **Posisi Jabatan**, dan **Status Penguncian** (`Semua`, `Terkunci / Siap Payroll`, `Belum Dikunci / Draft`).

  * Pencarian Karyawan (Nama / NIP) dengan **AJAX debounce 350ms–400ms**.

### 4.9 Audit Trail Komprehensif (`attendance.attendance_audit_logs`)

* **Cakupan Pencatatan Wajib:**

  1. **Pembuatan & Perubahan Jadwal / Roster (`WORK_SCHEDULE`):** Mencatat kapan jadwal dibuat, diubah, atau di-generate, siapa pembuatnya, dan detail shift per tanggal.

  2. **Perubahan Shift Langsung di Summary Daily (`DAILY_ATTENDANCE` — `SHIFT_CHANGED`):** Mencatat shift lama vs shift baru, perubahan angka keterlambatan/status yang ikut berubah, pelaku edit, alasan, dan waktu kejadian.

  3. **Siklus Approval Lengkap (`LEAVE_REQUEST`, `CORRECTION`, `OVERTIME`, `SHIFT_SWAP`):** Mencatat terpisah waktu pengajuan dibuat (`CREATED`) dan **kapan tepatnya pengajuan tersebut di-approve atau di-reject (`APPROVED` / `REJECTED`)**, siapa approver-nya, dan catatan keputusannya.

  4. **Verifikasi Harian & Penguncian Bulanan (`VERIFIED`, `LOCKED`, `UNLOCKED`):** Mencatat kapan rekap bulanan dikunci/dibuka kembali untuk payroll.

* **Filter Khusus di Halaman Audit Logs (Server-Side + AJAX Debounce):**

  * **Filter Kategori / Jenis Data:** `Semua Aktivitas`, `Perubahan Jadwal & Shift`, `Absensi Harian`, `Cuti / Izin / Sakit`, `Koreksi Absensi`, `Rekap Bulanan Payroll`.

  * **Filter Jenis Tindakan:** `Semua Tindakan`, `Jadwal / Data Dibuat`, `Shift / Data Diubah`, `Disetujui (Approved)`, `Ditolak (Rejected)`, `Diverifikasi`, `Dikunci / Dibuka`.

  * **Filter Karyawan Terdampak:** Input pencarian dengan **AJAX debounce 350ms–400ms**.

  * **Filter Pelaku / Approver:** Input pencarian atau dropdown atasan/HR pelaku tindakan.

  * **Filter Cabang / Outlet** dan **Filter Rentang Tanggal Kejadian / Tanggal Approval** (`date_from` s/d `date_to`).

* **Standar Tampilan UI Audit Logs (Bahasa Indonesia Manusiawi):**

  * Dilarang menampilkan karakter underscore (`_`), raw JSON dump, maupun angka/UUID ID mentah.

  * Seluruh ID referensi (`shift_id`, `outlet_id`, `leave_type_id`) wajib di-resolve menjadi nama aslinya (mis. `"Shift Pagi (08:00 - 16:00)"`, `"Klinik Pusat Sudirman"`).

  * Menampilkan badge waktu yang jelas untuk waktu kejadian dan waktu approval (mis. **`Disetujui pada: 08 Des 2026, 14:22 WIB oleh dr. Amanda (Outlet Manager)`**).

## 5. Penyesuaian Skema Database & Kontrak API

### 5.1 Penyesuaian Constraint `attendance.attendance_audit_logs`

Agar `attendance.attendance_audit_logs` dapat menampung audit pembuatan/perubahan jadwal (`WORK_SCHEDULE`) dan aksi penggantian shift (`SHIFT_CHANGED`) serta pembukaan kunci periode (`UNLOCKED`), perbarui `CHECK` constraint pada definisi tabel `attendance.attendance_audit_logs`:

```sql
CREATE TABLE attendance.attendance_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(30) NOT NULL
        CHECK (entity_type IN (
            'WORK_SCHEDULE',
            'DAILY_ATTENDANCE',
            'LEAVE_REQUEST',
            'OVERTIME',
            'CORRECTION',
            'SHIFT_SWAP',
            'OFFICIAL_DUTY',
            'MONTHLY_SUMMARY'
        )),
    entity_id UUID NOT NULL,
    action VARCHAR(20) NOT NULL
        CHECK (action IN (
            'CREATED',
            'UPDATED',
            'SHIFT_CHANGED',
            'APPROVED',
            'REJECTED',
            'CANCELLED',
            'VERIFIED',
            'LOCKED',
            'UNLOCKED'
        )),
    actor_employee_id UUID REFERENCES hr.employees(id),
    actor_user_id UUID REFERENCES iam.users(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_attendance_audit_logs_entity ON attendance.attendance_audit_logs(entity_type, entity_id, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_action_date ON attendance.attendance_audit_logs(action, created_at DESC);
CREATE INDEX idx_attendance_audit_logs_actor ON attendance.attendance_audit_logs(actor_employee_id, created_at DESC);
```

### 5.2 Daftar Endpoint REST API Utama (`/api/v1/attendance`)

| Metode & Endpoint | Fungsi & Validasi Utama | 
| ----- | ----- | 
| `GET/POST/PUT/DELETE /shifts` | CRUD Master Shift (`INT` ID) | 
| `GET/POST/PUT/DELETE /shift-patterns` | CRUD Master Pola Shift (`INT` ID) | 
| `GET/POST/PUT/DELETE /work-locations` | CRUD Titik GPS & Radius Geofencing per Outlet (`INT` ID) | 
| `GET/POST/PUT/DELETE /holiday-calendars` | CRUD Kalender Libur Nasional & Cuti Bersama (`INT` ID) | 
| `GET/POST/PUT/DELETE /leave-types` | CRUD Master Jenis Cuti & Izin (`INT` ID) | 
| `GET /schedules`, `POST /schedules/generate`, `PUT /schedules/:id` | Manajemen Roster & Generator otomatis + tulis audit `WORK_SCHEDULE` | 
| `GET /clock/today`, `POST /clock/in`, `POST /clock/out` | Status shift hari ini & Clock-In/Out (`multipart/form-data` foto + GPS, `employee_id` dari JWT IAM) | 
| `GET /logs` | Daftar log mentah dengan filter ketat (`search`, `outlet_id`, `date_from`, `date_to`, `log_type`, `within_geofence`) | 
| `GET /daily-summaries` | Kalender & tabel rekap harian dengan filter ketat (`period`, `date_from`, `date_to`, `outlet_id`, `position_id`, `shift_id`, `status`, `is_verified`, `search`) | 
| `PATCH /daily-summaries/:id/shift` | **Edit Shift langsung dari Summary Daily** (dilindungi middleware permission `attendance:daily:edit_shift`, wajib `reason`, auto-recalculate telat/status, tulis audit `SHIFT_CHANGED`) | 
| `PATCH /daily-summaries/:id/verify` | Verifikasi kehadiran harian oleh OM/HR + audit `VERIFIED` | 
| `GET/POST /corrections`, `PATCH /corrections/:id/decision` | Pengajuan & Approval (`APPROVED`/`REJECTED`) koreksi absensi + audit timestamp | 
| `GET/POST /leave-balances`, `GET/POST /leave-requests`, `PATCH /leave-requests/:id/decision` | Kuota cuti, pengajuan cuti/izin/sakit + lampiran file, dan Approval berjenjang + audit timestamp | 
| `GET /monthly-summaries`, `POST /monthly-summaries/generate`, `PATCH /monthly-summaries/lock` | Rekap bulanan siap-payroll + penguncian periode (`is_locked`) + audit | 
| `GET /audit-logs` | Inspeksi riwayat audit dengan filter ketat (`entity_type`, `action`, `employee_search`, `actor_search`, `outlet_id`, `date_from`, `date_to`) | 

## 6. Standar UI/UX, Referensi Desain & Kebijakan Filter Ketat

1. **Keselarasan Sistem Desain (`DESIGN.md` & Referensi Visual):**
   - Seluruh halaman, komponen kartu, modal, kalender, badge, dan tipografi pada modul `Attendance` wajib mematuhi token dan komponen standar yang terdokumentasi di `DESIGN.md` (serta aset referensi visual yang diekspor ke `docs/references/`).
2. **Konsistensi Filter Ketat di Semua Halaman Daftar:**
   - Setiap halaman tabel/kalender (*Attendance Logs*, *Summary Daily*, *Summary Monthly*, *Approval Cuti/Koreksi*, *Audit Logs*) dilengkapi bilah filter responsif 12 kolom di bagian atas dengan tombol **`Terapkan Filter`** dan **`Reset Filter`**.
   - Seluruh input pencarian teks nama/NIP karyawan wajib menggunakan **AJAX debounce 350ms–400ms** ke server (dilarang memfilter array lokal secara parsial).
   - Dropdown filter cabang otomatis menyesuaikan hak akses user (user level cabang hanya melihat cabang yang menjadi tanggung jawabnya).
3. **Keamanan & Kejelasan Aksi Edit Shift di Summary Daily:**
   - Tombol **Edit Shift** disembunyikan sepenuhnya bagi pengguna tanpa permission `attendance:daily:edit_shift`.
   - Modal Edit Shift menampilkan pratinjau perbandingan **Shift Lama** vs **Shift Baru** serta dampak estimasi status kehadiran sebelum tombol simpan ditekan.
4. **Bahasa Indonesia Bersih:**
   - Seluruh status (`Hadir`, `Terlambat`, `Alfa`, `Cuti / Izin`, `Dalam Radius`, `Luar Radius`, `Terkunci`), label kolom, dan entri audit log wajib menggunakan Bahasa Indonesia yang baku tanpa karakter underscore (`_`) maupun angka ID mentah.

## 7. Acceptance Criteria & Rencana Tahapan Implementasi

| Fase | Lingkup Pekerjaan | Kriteria Lulus (Acceptance Criteria) | 
| ----- | ----- | ----- | 
| **Fase 1** | **Migrasi Skema `attendance` (18 Tabel)** | Migrasi `.up.sql` & `.down.sql` berjalan bersih di `erp_db`; tipe ID sesuai standar (`INT` master, `UUID` transaksi, `BIGINT` audit log); constraint `WORK_SCHEDULE` & `SHIFT_CHANGED` aktif di `attendance_audit_logs`. | 
| **Fase 2** | **Backend Master, Roster & Web Clock-In/Out** | CRUD 5 master attendance, auto-generate roster, serta endpoint `POST /clock/in` & `/clock/out` yang mengambil `employee_id` dari JWT IAM, menghitung radius GPS Haversine, menyimpan foto ke `/storage/uploads/attendance/`, dan melakukan *write-through* ke `daily_attendances`. | 
| **Fase 3** | **Backend Summary Daily (Inline Edit Shift), Leave & Monthly Lock** | Endpoint `PATCH /daily-summaries/:id/shift` tervalidasi RBAC `attendance:daily:edit_shift`, otomatis menghitung ulang `late_minutes` & `status`, memblokir periode terkunci, serta alur approval cuti/koreksi dan penguncian `monthly_attendance_summaries`. | 
| **Fase 4** | **Frontend Workspace Attendance + Navigasi Terpisah + Filter Ketat & Audit Logs** | Grup navigasi **`Attendance`** terpisah dari `HR` di `DashboardLayout.tsx`; seluruh halaman UI selesai mengikuti `DESIGN.md` dengan grid 12 kolom, filter multi-parameter + AJAX debounce 350ms, modal Edit Shift di Summary Daily, viewer bukti foto clock-in, dan tampilan Audit Logs manusiawi lengkap dengan filter perubahan jadwal & waktu approval. | 
| **Fase 5** | **Seeder Idempoten, Rollback-Safe Tests, Playwright E2E & Dokumentasi** | Seeder berjalan 2x tanpa duplikasi, `go test -v ./internal/modules/attendance/...` lulus 100%, E2E Playwright memverifikasi alur absensi & edit shift, dan dokumentasi Mermaid.js tersimpan di `docs/ATTENDANCE_MODULE_ARCHITECTURE_AND_GUIDE.md`. | 