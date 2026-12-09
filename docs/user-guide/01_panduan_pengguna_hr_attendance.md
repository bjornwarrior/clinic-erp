# Panduan Pengguna Modul HR & Attendance (Sprint 2)

Dokumen ini ditujukan untuk pengguna operasional (HR Manager, Branch Manager, Dokter/Terapis/Karyawan) dalam menggunakan modul **HR & Attendance** pada sistem ERP klinik.

## 1. Akses & Peran

Menu **HR & Attendance** muncul di sidebar jika akun memiliki permission terkait.

| Peran (contoh) | Akses utama | Permission kunci |
|---|---|---|
| HR Manager / Admin HR | Kelola master karyawan, PII, kontrak, gaji, terminasi, master shift/cuti | `hr:employee:*`, `hr:pii:update`, `hr:compensation:*`, `hr:organization:manage`, `attendance:*` |
| Branch Manager | Lihat karyawan cabang, kelola roster/approval cuti-lembur, monitor kehadiran | `hr:employee:read`, `attendance:schedule:*`, `attendance:clock:read/approve` |
| Dokter / Terapis / Karyawan | Lihat data diri (sesuai kebijakan), clock-in/out, ajukan cuti/lembur/koreksi | `hr:employee:read` (self), `attendance:clock:create` |

> Catatan: cakupan data mengikuti *scope* outlet/role (GLOBAL/OUTLET/SELF) yang sudah diterapkan di IAM.

## 2. Menu & Fungsi

### 2.1 Employee Directory (`/hr/employees`)
Workspace dengan 4 tab:
1. **Profil & PII**
   - Isi data inti karyawan (NIK karyawan/employee number, nama, perusahaan, cabang homebase, status kerja).
   - Isi **PII & Rekening (SSOT Payroll)**: NIK KTP, NPWP, BPJS, bank & nomor rekening, kontak darurat.
   - Penting: data PII ini adalah **sumber tunggal** untuk Payroll/Taxation (tidak diduplikasi di modul lain).
2. **Penempatan & Kontrak**
   - Tambah penempatan cabang (mendukung multi-outlet / dokter perbantuan-float).
   - Tambah kontrak kerja (PKWT/PKWTT/dll) beserta periode dan status.
3. **Kompensasi & Kinerja**
   - Catat gaji pokok (mengacu salary grade opsional) + tanggal efektif.
   - Lihat riwayat appraisal.
4. **Offboarding**
   - Catat terminasi/resign: alasan, tanggal terminasi, last working date, severance, status exit clearance, catatan handover.

**Langkah umum (HR Manager):**
- Klik **Karyawan Baru** → isi Profil & simpan → isi PII & simpan → tambah Penempatan/Kontrak/Gaji.

### 2.2 Medical Compliance (STR/SIP) (`/hr/medical-compliance`)
Untuk dokter/terapis yang wajib memiliki izin praktik.
- Pilih praktisi dari daftar (badge menampilkan status kedaluwarsa/kritis/peringatan/aktif).
- Isi **Nomor & Masa Berlaku STR/SIP** lalu simpan.
  - **STR seumur hidup**: kosongkan tanggal masa berlaku STR.
  - **Aturan sistem**: jika STR memiliki masa berlaku, maka tanggal SIP tidak boleh melebihi STR. Pelanggaran akan ditolak.
- Atur **Kuota Praktik per Cabang**: cabang, maks slot/hari, hari, jam praktik. Mendukung dokter perbantuan (floating) di beberapa cabang.

**Indikator badge:**
- Merah (EXPIRED/CRITICAL): SIP kedaluwarsa atau < 30 hari.
- Kuning: < 60 hari. Biru: < 90 hari. Hijau: valid.

### 2.3 Roster & Kehadiran (`/hr/roster-attendance`)
- **Filter**: pilih cabang dan periode (bulan).
- **Tab Roster Shift**:
  - Buat jadwal: pilih karyawan, cabang praktik, shift, tanggal. Centang *Floating/Perbantuan* bila dokter bertugas di luar homebase.
  - Sistem **menolak jadwal bentrok** (overlap) untuk karyawan yang sama pada tanggal yang sama, termasuk lintas cabang.
  - Ubah status jadwal (Konfirmasi/Batalkan) dari tabel roster.
- **Tab Lokasi & Geofence**:
  - Tambah lokasi absensi (kode, nama, latitude/longitude, radius meter).
  - Kartu menampilkan radius dan tautan peta.
- **Kunci / Generate Rekap** (tombol kanan atas):
  - Generate/hitung ulang rekap bulanan dari data kehadiran harian.
  - **Kunci Periode** untuk mencegah perubahan sebelum diproses Payroll. Bisa **Buka Kunci** bila perlu koreksi (dengan kewenangan).

### 2.4 Cuti & Lembur (`/hr/leave-overtime`)
- **Tab Cuti & Izin**:
  - Ajukan cuti: pilih karyawan, tipe cuti, tanggal mulai/selesai, alasan.
  - Daftar menampilkan status dan **stepper approval** berjenjang.
  - Approver dapat melakukan **Approve/Reject** (sesuai permission).
- **Tab Lembur**:
  - Ajukan lembur: karyawan, tanggal, durasi (menit), alasan.
  - Approve/Reject pengajuan. Lembur yang disetujui & diverifikasi menjadi dasar kalkulasi payroll.

## 3. SOP Singkat per Peran

### HR Manager
1. Daftarkan karyawan baru + lengkapi PII & rekening.
2. Set penempatan, kontrak, dan gaji pokok.
3. Untuk dokter/terapis: input STR/SIP dan kuota praktik per cabang.
4. Pantau kontrak habis dan proses offboarding saat resign/terminasi.

### Branch Manager
1. Susun roster shift cabang (termasuk dokter perbantuan/floating).
2. Pastikan lokasi geofence cabang aktif.
3. Review dan approve/reject pengajuan cuti & lembur.
4. Akhir bulan: generate rekap lalu kunci periode agar Payroll dapat diproses.

### Dokter / Terapis / Karyawan
1. Pastikan data profil & dokumen (STR/SIP untuk praktisi) valid.
2. Lakukan clock-in/out sesuai geofence (melalui endpoint/mobile flow yang terhubung).
3. Ajukan cuti/lembur/koreksi presensi dengan alasan yang jelas.
4. Cek status persetujuan pada halaman Cuti & Lembur.

## 4. Validasi & Pesan Error yang Perlu Diketahui

- **SIP melebihi STR**: sistem menolak simpan data medis. Perbaiki tanggal STR/SIP.
- **Jadwal bentrok**: sistem menolak roster jika karyawan sudah punya shift overlap di tanggal yang sama (walau cabang berbeda).
- **Rekap terkunci**: periode yang sudah dikunci tidak boleh diubah sembarangan; minta pembukaan kunci ke pihak berwenang.
- **PII wajib benar**: NIK/NPWP/BPJS/rekening dipakai langsung oleh Payroll & Pajak.

## 5. Catatan Integrasi

- Rekap kehadiran yang **sudah dikunci** akan dipakai modul **Payroll (Phase 2)** untuk hitung gaji/lembur/potongan.
- Data PII karyawan dipakai Payroll/Taxation sebagai SSOT (tanpa input ulang).
