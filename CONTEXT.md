# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/documents-signer-selection-and-dual-mode` (base `feat/prd-019-documents-fase-1b` @ `88d479b`).
- **Status Terkini (26 Des 2026):**
  - **PRD-019 Fase 2A — Pemilihan Penanda Tangan & Mode Tanda Tangan Ganda (SELF_DEVICE / SHARED_DEVICE): SELESAI & TERVERIFIKASI.**
    - **Layer 1 (DB):** Migrasi reversible `20261228140000_documents_signature_dual_mode.{up,down}.sql` (kolom `assigned_user_id`, `captured_by_user_id`, `signing_mode`, `capture_method`, `signature_sha256`, `actor_ip_hash`; index inbox pending; aksi audit `SIGNER_ASSIGNED`; seluruh aksi lama termasuk `SIGNATURE_RECORD` utuh). Up→down→up bersih; seeder 2x tetap 22 tipe & 22 template sistem.
    - **Layer 2 (Backend):** `provider/hr.go` & `attendance.go` memperbaiki resolusi `HRD` (hanya kandidat HRD aktif sesuai company/outlet; kosong bila tidak ada) dan `WITNESS` (kosong bila tidak ada data). Endpoint baru: `GET /documents/signers/search`, `PUT /documents/snapshots/:id/signatories/:slotKey`, `GET /documents/pending-signatures`; `POST /documents/snapshots/:id/signatures` mendukung `SELF_DEVICE` (hanya `assigned_user_id`) & `SHARED_DEVICE` (operator berwenang, `captured_by_user_id` terpisah), `capture_method='NONE'`, consent/alasan wajib, lock `SIGNED`/`REFUSED_TO_SIGN` (409/422), `content_sha256` tetap, ringkasan completion; `PublicVerify` `MINIMAL_LETTER` tetap nol nama/slot/metadata baru.
    - **Layer 3 (Frontend):** `DebouncedSignerSelect` (AJAX 300ms, ≤15 opsi awal, opsi 2 baris + badge jabatan/akun/cabang, navigasi keyboard, toggle HRD longgar) di `DocumentPreviewModal`; panel penugasan manual (VENDOR/COURIER/PATIENT/saksi non-karyawan), status/nama/mode/`Dicatat oleh`, aksi SELF vs SHARED, kunci setelah final; halaman `/documents/pending-signatures` "Tanda Tangan Saya" + menu sidebar + filter/pencarian/pagination/responsif.
    - **Layer 4 (E2E & Docs):** Playwright live `frontend/e2e/documents-fase2a.spec.ts` 6/6 PASS (HRD/WITNESS & AJAX Select; persistensi + audit `SIGNER_ASSIGNED` + hash tetap; inbox & SELF_DEVICE + akun lain 403; SHARED_DEVICE + `captured_by_user_id` berbeda + keluar inbox; lock 409/422 + revoke + QR `REVOKED`; QR publik `MINIMAL_LETTER` & UI hygiene). 0 `pageerror`/console error/HTTP 500/underscore/UUID/raw JSON/scroll horizontal. Data uji sementara bersih; data historis utuh; `v_trial_balance` & `v_general_ledger` selisih `0,0000`.
    - **Gate PASS:** `go build ./... && go vet ./...`; `go test -count=1 ./internal/modules/... ./internal/shared/...`; `npx tsc -b && npm run -s build`; container `erp_backend`/`erp_frontend`/`erp_postgres` sehat.
    - **Catatan gap Fase 2A:** belum ada kanvas `signature_pad`/upload gambar tanda tangan/private object storage, belum ada PDF server/gotenberg, belum ada `signature_requests`/link publik `/sign/doc/:token`.
- **Langkah Persis Berikutnya:**
  1. **PRD-019 Fase 2B:** integrasi `signature_pad`/unggah gambar tanda tangan, `ObjectStorage` privat + proxy endpoint gambar (tanpa bind mount publik, tanpa menyimpan biner di DB).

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
