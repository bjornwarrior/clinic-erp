# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/iam-account-type-and-employee-link` (base `96343f1` — PRD-019 Fase 2C).
- **Status Terkini (26 Des 2026):**
  - **Track IAM — Tipe Akun `INTERNAL`/`EXTERNAL` & Tautan Karyawan 1:1: SELESAI & TERVERIFIKASI.**
    - **Layer 1 (Database):** Migrasi reversible `20261228160000_iam_user_account_type.{up,down}.sql` menambah `user_type` (`DEFAULT 'INTERNAL'`), `external_party_type`, `external_party_ref` + 3 CHECK constraint; seluruh 18 akun lama menjadi `INTERNAL`; tanpa penautan otomatis. Indeks unik 1:1 memakai `hr.employees.uk_employees_user_active` yang sudah setara (tanpa duplikasi). Uji up→down→up PASS; seeder dokumen tetap 22 tipe & 22 template sistem.
    - **Layer 2 (Backend):** `hr.employees.user_id` tetap satu-satunya sumber tautan; create/update/pindah/lepas tautan atomik dalam 1 transaksi (`FOR UPDATE` + `DBTX`), validasi karyawan aktif, konflik tautan `409` Bahasa Indonesia, akun `EXTERNAL` menolak tautan karyawan & role internal (`iam`/`hr`/`purchasing`/`accounting`), `INTERNAL` tertaut → `EXTERNAL` ditolak `409`. Endpoint terproteksi `GET /api/v1/iam/employees/search` (`q`, `unlinked_only`, `include_user_id`, `limit` 15/max 50, offset/page, payload ringkas non-PII); list/detail user memuat `user_type`, field eksternal, `linked_employee`; filter `user_type`, `link_status`, `q` (termasuk nama/NIP karyawan tertaut). Filter `u.user_type='INTERNAL'` diterapkan pada `SearchSigners`, fallback `GetSignerUserByID`/`GetUserDisplayName`, dan `resolveHRDOfficialName`. Offboarding HR tetap menonaktifkan karyawan+akun tertaut dan mencabut sesi dalam transaksi yang sama.
    - **Layer 3 (Frontend):** Halaman `/iam/users` menampilkan badge `Internal`/`Eksternal`, kolom **Karyawan Tertaut** (nama + NIP + badge nonaktif; `Belum tertaut` bila belum tertaut; label pihak eksternal untuk Eksternal), filter **Tipe Akun** & **Status Tautan**, serta modal dengan `DebouncedEmployeeSelect` AJAX (debounce 300ms, staleTime 15 detik, 15 opsi awal, opsi 2 baris + badge, keyboard navigation, karyawan tertaut akun lain dinonaktifkan, tombol lepas tautan). Akun Eksternal menyembunyikan pemilih karyawan, menampilkan jenis/referensi pihak eksternal, dan memblokir role internal. Seluruh label Bahasa Indonesia tanpa underscore/UUID/raw JSON/scroll horizontal.
    - **Layer 4 (E2E & Docs):** Playwright `iam-account-type-and-employee-link.spec.ts` 5/5 PASS; regresi `documents-fase2a.spec.ts` 6/6, `documents-fase2b.spec.ts` 6/6, `documents-fase2c.spec.ts` 6/6 PASS. Gate backend `go build ./... && go vet ./...` serta `go test -count=1 ./internal/modules/... ./internal/shared/...` PASS; frontend `npx tsc -b && npm run -s build` PASS; 4 container berjalan (`erp_postgres` & `erp_gotenberg` healthy, API health 200, frontend 200). Data uji bersih; orphan cleanup `--dry-run` `yatim=0`; GL/TB selisih `0,0000`; 0 jurnal tidak seimbang.
  - **PRD-019 Fase 2B & 2C (base):** kanvas TTD privat, sanitasi upload, Gotenberg sidecar ter-hardening, font offline, watermark, dan PDF 22 tipe dokumen telah selesai dan tetap lulus regresi.
- **Langkah Persis Berikutnya:**
  1. **PRD-019 Fase 2D** pada branch `feat/documents-external-signing-link`: `documents.signature_requests` + link publik sekali pakai `/sign/doc/:token` (token 256-bit, expiry, consent, audit, auto-revoke) dan integrasi tombol buat/salin/cabut link.
  2. **PRD-019 Fase 3:** share link dokumen dengan scope/expiry dan pencabutan akses.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam` (+ Track IAM), `master`, `hr`, `attendance`, `inventory`, `purchasing`, `delivery`, `waste`, `supplychain`, `accounting`, `documents` (Fase 1A, 1B, 2A, 2B, 2C).
- **No Stored Procedures / Calculation Triggers:** seluruh logika bisnis di Go Service Layer.
- **Hybrid ID:** master/lookup = `INT GENERATED ALWAYS AS IDENTITY`; core/transaksi/PII/arsip = `UUID DEFAULT gen_random_uuid()`; audit = `BIGINT GENERATED ALWAYS AS IDENTITY`; referensi lintas tipe dokumen = `VARCHAR(64)`.
- **Atomisitas `DBTX`:** mutasi repository + audit + jurnal + `RevokeSnapshot` dalam satu transaksi; baca ulang dengan `exec`/`tx` dan `RETURNING` (jangan `GetByID(r.db, ...)` di dalam `tx`). Audit `DOWNLOAD_PDF` dan `print_count` hanya ditulis setelah render PDF sukses.
- **Keamanan:** masking field sensitif PII sebelum masuk JSONB audit; token QR acak kriptografis 256-bit (`base64url` 43 char), tidak boleh UUID/nomor dokumen; Cost Guard & Ownership Guard wajib di backend; gambar tanda tangan disimpan privat (bind mount, tanpa biner di DB) dan hanya diakses lewat proxy ber-RBAC + audit; Gotenberg tidak boleh mengekspos port atau keluar jaringan.
- **UI/UX (`DESIGN.md`):** bahasa Indonesia formal; DILARANG underscore, UUID mentah, raw JSON, horizontal scroll; format Rupiah/tanggal Indonesia; grid filter 12 kolom (`date_from`/`date_to`, `Reset Filter`); sorting server-side whitelist `ASC → DESC → default`; KPI sinkron filter & cabang aktif; menu aksi dokumen tidak boleh terpotong viewport.
- **Platform Primitives:** dokumen digital (`is_system=TRUE` read-only, QR publik terisolasi, `RevokeSnapshot` saat void/batal/tolak/hapus, watermark SALINAN/DIBATALKAN/DIGANTIKAN tidak dapat dimatikan lewat query) dan jurnal otomatis tercatat di `accounting.account_mappings`; panel jurnal di balik RBAC `accounting:journal:read`.

## 3. Gate Verifikasi Wajib per Task
```bash
cd backend && go build ./... && go vet ./...
cd backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/...
cd frontend && npx tsc -b && npm run -s build
docker compose up -d --build backend frontend gotenberg
cd frontend && npx playwright test e2e/iam-account-type-and-employee-link.spec.ts e2e/documents-fase2a.spec.ts e2e/documents-fase2b.spec.ts e2e/documents-fase2c.spec.ts
docker exec erp_backend /app/cleanup-signature-orphans --dry-run
```
- Migrasi baru wajib reversible (`.up.sql` dan `.down.sql`) dan diuji up→down→up; seeder idempoten `ON CONFLICT ... DO UPDATE`.
- Dokumentasi arsitektur memakai Mermaid.js; perbarui `CONTEXT.md` (≤80 baris) dan lakukan incremental commit tiap lapisan selesai.
