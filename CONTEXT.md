# CONTEXT.md — Status Proyek ERP Klinik

## Ringkasan
- **Proyek:** Enterprise Aesthetic & Health Clinic ERP (Go + Echo, React + TS + Vite, PostgreSQL 15+).
- **Branch aktif:** `feat/attendance-module`.
- **Workspace:** `/home/farras/project-erp`; stack Docker: `erp_postgres`, `erp_backend` (:8080), `erp_frontend` (:5173).

## Modul Attendance & Time Management
- **Status:** SELESAI (migrasi, backend, frontend, seeder, dokumentasi, E2E).
- **Skema inti:** master INT identity (shift, pola, lokasi, libur, jenis cuti), transaksi UUID
  (roster, log, rekap harian, izin waktu, cuti, koreksi, rekap bulanan), audit BIGINT identity.
- **Presensi mandiri:** selfie webcam langsung (`getUserMedia`) + GPS, tanpa input file.
- **Izin waktu (PRD 008):** `attendance_permits` (`LATE_ARRIVAL` / `EARLY_LEAVE`) dengan
  rekalkulasi `daily_attendances` (menit terizin vs tanpa izin) dan agregat bulanan siap payroll.
- **Rekap harian:** filter tanggal, badge izin, perbandingan menit terizin/tanpa izin.
- **Rekap bulanan:** kolom pulang cepat, telat terizin, pulang cepat terizin, jumlah izin waktu,
  hitung ulang, serta lock/unlock periode.
- **Roster:** filter tanggal, generator otomatis, sinkronisasi ke rekap harian.
- **Audit log:** nama entitas manusia, perbandingan Sebelum → Sesudah, badge aksi berwarna,
  tanpa underscore/UUID mentah.
- **Viewer bukti foto:** `resolveFileUrl` + proxy Vite `/uploads`, fallback `onError`.
- **Halaman frontend (10):** clock, daily, monthly, logs, schedules, leaves, permits,
  corrections, master, audit-logs.
- **Permission attendance:** 15 izin, termasuk `attendance:permit:request` dan
  `attendance:permit:approve`.

## Verifikasi Terakhir
- `go build ./...` dan `go vet ./...`: PASS.
- `go test ./internal/modules/attendance/...` (dengan `DATABASE_URL`): PASS, termasuk
  pra-absen/retroaktif `LATE_ARRIVAL` & `EARLY_LEAVE`, periode terkunci, dan agregasi bulanan.
- `npm run -s build`: PASS.
- Playwright: `attendance-module.spec.ts` (5), `attendance-improvements.spec.ts` (4),
  `attendance-permits-and-photo.spec.ts` (2) — PASS saat dijalankan per spec
  (login dibatasi 5 permintaan/menit sehingga spec dijalankan bergantian).

## Catatan
- Zona waktu operasional: `Asia/Jakarta`.
- File upload dilayani pada `/uploads` dan `/api/v1/uploads`.
- Tanpa stored procedure/trigger; kalkulasi di Go service layer dalam satu transaksi.
