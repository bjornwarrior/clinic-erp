# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/prd-019-documents-fase-1b` (base `feat/prd-019-documents-fase-1a` @ `d1c6813`).
- **Status Terkini (26 Des 2026):**
  - **PRD-019 Fase 1B — 10 Jenis Dokumen Master/Attendance/HR: SELESAI & TERVERIFIKASI (siap commit/push).**
    - **Layer 1 (DB):** Migrasi `backend/migrations/20261228130000_documents_signature_action.{up,down}.sql` (`action = SIGNATURE_RECORD`); `backend/seeds/documents_seed.sql` idempoten berisi 22 `document_types` (`is_system=TRUE`) + 22 template sistem + signatories. 10 tipe baru: `CATALOG_SKU_SHEET`, `CATALOG_PRICE_LIST` (LIVE non-publik), `LEAVE_REQUEST`, `ATTENDANCE_PERMIT`, `EMPLOYEE_PROFILE`, `EMPLOYEE_APPRAISAL`, `DISCIPLINARY_LETTER`, `OFFBOARDING_CLEARANCE`, `TERMINATION_LETTER`, `EXPERIENCE_CERTIFICATE` (SNAPSHOT; publik `MINIMAL_LETTER`/`STANDARD`).
    - **Layer 2 (Backend):** Provider `backend/internal/modules/documents/provider/{catalog,attendance,hr,workforce,ownership}.go`; ref anti-bentrok `PRODUCT/TREATMENT/PACKAGE:<id>` + scope tervalidasi `ALL`/`COMPANY:<id>`/`OUTLET:<id>`; Cost Guard field-level menghapus HPP/COGS/margin/BOM cost dari render, `copy_text`, `preview-sample` non-Finance; Ownership Guard dua lapis (permission + baris) untuk dokumen pribadi; masking publik `MINIMAL_LETTER` (hanya status, "Surat Resmi", nomor, perusahaan, tanggal, versi template, fingerprint, alasan generik) vs `STANDARD`; `POST /documents/snapshots/:id/signatures` (`SIGNED`/`REFUSED_TO_SIGN`/`PENDING` + audit `SIGNATURE_RECORD`); hook `RevokeSnapshot` same-`DBTX` di attendance (tolak cuti, tolak/batal izin) dan HR (hapus appraisal, disipliner, terminasi). `decodeSourceRef` mendukung ref ter-URL-encode.
    - **Layer 3 (Frontend):** `DocumentSheet`/`DocumentPreviewModal` mendukung mode LIVE tanpa snapshot/QR, `PhotoRef`, tabel BOM/harga/STR-SIP, narasi, blok persetujuan, badge `Menolak Menandatangani`, aksi rekam tanda tangan; `<DocumentActionMenu />` terpasang di katalog (produk/treatment/paket), daftar harga, cuti, izin waktu, direktori HR, dan kepatuhan medis; Master Editor menampilkan 22 template sistem baca-saja terfilter 8 modul; query katalog dibatasi permission untuk mencegah error konsol non-Finance.
    - **Layer 4 (E2E & Docs):** Playwright live `[UJI-PRD019-1B]` 7/7 PASS (Master Editor 22/22 lintas 8 modul; Cost Guard Super Admin vs `inventory.manager` pada tampilan + Salin Teks; `EMPLOYEE_PROFILE` LIVE + foto tanpa QR; `LEAVE_REQUEST`/`ATTENDANCE_PERMIT` SNAPSHOT tanpa QR; `DISCIPLINARY_LETTER` `REFUSED_TO_SIGN` persisten + audit `SIGNATURE_RECORD` + verifikasi publik incognito `MINIMAL_LETTER` tanpa nama/NIK/pelanggaran/penandatangan; `EXPERIENCE_CERTIFICATE` `STANDARD` menampilkan penanda tangan). 0 `pageerror`, 0 console error, 0 HTTP 500, 0 underscore/UUID/raw JSON. Data uji & artefak sementara bersih; data historis utuh; `v_trial_balance` selisih `0,0000`.
    - **Gate PASS:** `go build ./... && go vet ./...`; `go test -count=1 ./internal/modules/... ./internal/shared/...`; `npx tsc -b && npm run -s build`; container `erp_backend`/`erp_frontend` sehat.
    - **Catatan gap:** `master.products`/`treatments`/`packages` belum punya kolom foto (foto katalog kosong; profil karyawan memakai foto asli); belum ada tabel offboarding/paklaring terpisah selain `employee_terminations`; upload gambar tanda tangan & PDF server di luar cakupan (Fase 2).
- **Langkah Persis Berikutnya:**
  1. Commit & push Fase 1B pada `feat/prd-019-documents-fase-1b` (JANGAN sertakan dirty pre-existing `AGENTS.md`, `DESIGN.md`, `docs/prd/019_*`).
  2. **PRD-019 Fase 2:** sidecar `gotenberg/gotenberg:9` untuk PDF biner server, kanvas upload gambar tanda tangan, dan penambahan kolom foto katalog bila disetujui.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam`, `master`, `hr`, `attendance`, `inventory` (3.1–3.2 + DEVICE), `purchasing` (MVP-1–3 + diskon), `delivery`, `waste`, `supplychain`, `accounting` (Sprint 3), `documents` (Fase 1A+1B).
- **No Stored Procedures / Calculation Triggers:** seluruh logika bisnis di Go Service Layer.
- **Hybrid ID:** master/lookup = `INT GENERATED ALWAYS AS IDENTITY`; core/transaksi/PII/arsip = `UUID DEFAULT gen_random_uuid()`; audit = `BIGINT GENERATED ALWAYS AS IDENTITY`; referensi lintas tipe dokumen = `VARCHAR(64)`.
- **Atomisitas `DBTX`:** mutasi repository + audit + jurnal + `RevokeSnapshot` dalam satu transaksi; baca ulang dengan `exec`/`tx` dan `RETURNING` (jangan `GetByID(r.db, ...)` di dalam `tx`).
- **Keamanan:** masking field sensitif PII (`nik`, `npwp`, BPJS, rekening bank) sebelum masuk JSONB audit; token QR acak kriptografis 256-bit (`base64url` 43 char), tidak boleh UUID/nomor dokumen; Cost Guard & Ownership Guard wajib di backend (bukan hanya UI).
- **UI/UX (`DESIGN.md`):** bahasa Indonesia formal; DILARANG underscore, UUID mentah, raw JSON, horizontal scroll; format Rupiah/tanggal Indonesia; grid filter 12 kolom (`date_from`/`date_to`, `Reset Filter`); sorting server-side whitelist `ASC → DESC → default`; KPI sinkron filter & cabang aktif.
- **Platform Primitives:** dokumen digital (`is_system=TRUE` read-only, QR publik terisolasi, `RevokeSnapshot` saat void/batal/tolak/hapus) dan jurnal otomatis tercatat di `accounting.account_mappings`; panel jurnal di balik RBAC `accounting:journal:read`.
- **Upload:** `/api/v1/uploads/evidence` dan `/api/v1/hr/uploads/photo` (multipart `file`, maks 5MB, jpeg/png/webp).

## 3. Gate Verifikasi Wajib per Task
```bash
cd backend && go build ./... && go vet ./...
cd backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/...
cd frontend && npx tsc -b && npm run -s build
docker compose up -d --build backend frontend
npx playwright test <spec-terkait> # hapus spec/screenshot/artefak sementara setelah selesai
```
- Migrasi baru wajib reversible (`.up.sql` dan `.down.sql`) dan diuji up→down→up; seeder idempoten `ON CONFLICT ... DO UPDATE`.
- Dokumentasi arsitektur memakai Mermaid.js; perbarui PRD/`CONTEXT.md` (≤80 baris) dan lakukan incremental commit tiap lapisan selesai.
