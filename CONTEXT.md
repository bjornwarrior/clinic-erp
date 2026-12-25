# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/prd-019-documents-fase-1a` (base `feat/sprint-3-accounting-write-path` @ `f11015d`).
- **Status Terkini (25 Des 2026):**
  - **PRD-019 Fase 1A — Manajemen Dokumen Digital: SELESAI & TERVERIFIKASI (siap commit/push).**
    - **Layer 1 (DB):** Migrasi `backend/migrations/20261228120000_documents_schema.{up,down}.sql` (6 tabel schema `documents`), seeder idempoten `backend/seeds/documents_seed.sql` (12 `document_types` Sprint 3, 12 template `is_system=TRUE` global, 31 slot tanda tangan, 2 permission + mapping role). Keputusan skema: `UNIQUE (document_type_code, source_document_ref, template_id, template_version)` agar versi template kustom tidak bentrok; partial unique index `uq_system_template_per_type`; endpoint tambahan `POST /templates/:id/restore-system-default`.
    - **Layer 2 (Backend):** `backend/internal/modules/documents/` (domain, repository, provider registry 12 dokumen, service, handler, tests), `backend/internal/shared/docrevoke/` dan hook `RevokeSnapshot` same-`DBTX` di purchasing (PR/PO/GRN/BILL/PAYMENT/DEBIT_NOTE), inventory (IR/transfer), delivery (shipment), waste (write-off). Opsi A hard-guard (`PUT`/`DELETE` template sistem ditolak; `POST`/`duplicate` paksa `is_system=FALSE`), resolusi template berjenjang `(company+outlet)→(company)→(global custom)→(system)`, render/snapshot/audit, verifikasi publik `/api/v1/public/verify/:token` di luar IAM (regex token 43 char sebelum DB, rate limit per-IP, `PublicVerificationDTO` allowlist ketat, masking `STANDARD`/`VENDOR_BILL_SUMMARY`/`MINIMAL_LETTER`, header `X-Robots-Tag: noindex, nofollow`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, log `PUBLIC_VERIFY_VALID`/`PUBLIC_VERIFY_REVOKED` dengan `actor_ip_hash` SHA-256).
    - **Layer 3 (Frontend):** `frontend/src/modules/documents/` (`DocumentSheet`, `DocumentPreviewModal`, `DocumentActionMenu`, `DocumentTemplatesPage`, `PublicVerifyPage`, types/api/format). Route publik `/verify/doc/:token` dan protected `/settings/document-templates`; menu sidebar "Dokumen Digital → Master Template Dokumen". `<DocumentActionMenu />` terpasang di seluruh modal detail Sprint 3 (PR, PO, GRN, Vendor Bill Barang/Ekspedisi + baris pembayaran, Debit Note, Item Request, Transfer Stok, Surat Jalan, Write Off, dan entri jurnal di `LineageSwimlaneGraph`). Dependensi: `react-to-print@^3.3.0`, `qrcode.react@^4.2.0`.
    - **Layer 4 (E2E & Docs):** Playwright live `[UJI-PRD019]` 3/3 PASS (Master Editor baca-saja/duplikasi/edit/default/restore/hapus; pratinjau → snapshot via Cetak/Simpan PDF → verifikasi publik incognito → header keamanan → allowlist tanpa UUID/JSON → cancel faktur → `REVOKED` + alasan generik → audit `PUBLIC_VERIFY_*`; rekonsiliasi pembersihan). Artefak & spec sementara sudah dihapus. Data uji `[UJI-PRD019]` bersih; data historis (`JE-202612-0110..0115`, `BILL-202612-0062`, `BILL-202612-0074`, `WOF-202612-0924`) utuh; `v_trial_balance` selisih `0,0000`.
    - **Gate PASS:** `go build ./... && go vet ./...`; `DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/...`; `npx tsc -b && npm run -s build`; container `erp_backend`/`erp_frontend` sehat.
- **Langkah Persis Berikutnya:**
  1. Commit & push perubahan PRD-019 Fase 1A pada branch `feat/prd-019-documents-fase-1a` (JANGAN sertakan file dirty pre-existing: `AGENTS.md`, `DESIGN.md`, `docs/prd/019_*`).
  2. Lanjut **PRD-019 Fase 1B**: seeder 8 dokumen Attendance/HR + 2 Master Katalog, provider Go dengan row-level PII & cost guard, dan pemasangan `<DocumentActionMenu />` di halaman terkait.
  3. Lanjut **PRD-019 Fase 2**: sidecar Gotenberg 9 untuk PDF biner server dan kanvas tanda tangan digital.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam`, `master`, `hr`, `attendance`, `inventory` (3.1–3.2 + DEVICE), `purchasing` (MVP-1–3 + diskon), `delivery`, `waste`, `supplychain`, `accounting` (Sprint 3), `documents` (Fase 1A).
- **No Stored Procedures / Calculation Triggers:** seluruh logika bisnis di Go Service Layer.
- **Hybrid ID:** master/lookup = `INT GENERATED ALWAYS AS IDENTITY`; core/transaksi/PII/arsip = `UUID DEFAULT gen_random_uuid()`; audit = `BIGINT GENERATED ALWAYS AS IDENTITY`; referensi lintas tipe dokumen = `VARCHAR(64)`.
- **Atomisitas `DBTX`:** mutasi repository + audit + jurnal + `RevokeSnapshot` dalam satu transaksi; baca ulang dengan `exec`/`tx` dan `RETURNING` (jangan `GetByID(r.db, ...)` di dalam `tx`).
- **Keamanan:** masking field sensitif PII (`nik`, `npwp`, BPJS, rekening bank) sebelum masuk JSONB audit; token QR acak kriptografis 256-bit (`base64url` 43 char), tidak boleh UUID/nomor dokumen.
- **UI/UX (`DESIGN.md`):** bahasa Indonesia formal; DILARANG underscore, UUID mentah, raw JSON, horizontal scroll; format Rupiah/tanggal Indonesia; grid filter 12 kolom (`date_from`/`date_to`, `Reset Filter`); sorting server-side whitelist `ASC → DESC → default`; KPI sinkron filter & cabang aktif.
- **Platform Primitives:** dokumen digital (`is_system=TRUE` read-only, QR publik terisolasi, `RevokeSnapshot` saat void) dan jurnal otomatis tercatat di `accounting.account_mappings`; panel jurnal di balik RBAC `accounting:journal:read`.
- **Upload:** `/api/v1/uploads/evidence` (multipart `file`, maks 5MB, jpeg/png/webp) → `storage/uploads/evidence/` disajikan di `/uploads/...`.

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
