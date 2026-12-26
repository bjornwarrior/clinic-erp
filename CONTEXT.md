# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/documents-gotenberg-pdf-export` (base `cdd694a` — PRD-019 Fase 2B).
- **Status Terkini (26 Des 2026):**
  - **PRD-019 Fase 2B — Kanvas Tanda Tangan, Upload Ter-sanitasi, Penyimpanan Privat & Proxy Ber-RBAC: SELESAI & TERVERIFIKASI.**
    - Migrasi reversible `20261228150000_documents_signature_image_access.{up,down}.sql`; seeder 2x tetap 22 tipe & 22 template sistem.
    - Backend: `ObjectStorage` lokal privat (`./storage`, subfolder `signatures/` & `temp/`, atomic 0640), sanitizer `ValidateAndNormalizeSignatureImage` (maks 512 KB, PNG/JPEG/WebP → PNG kanonik, SHA-256), `RecordSignature` multipart + lock terminal, proxy gambar ber-RBAC + audit `SIGNATURE_IMAGE_VIEW`, CLI `cleanup-signature-orphans`.
    - Frontend: `signature_pad@5.1.10`, `SignaturePadModal` 3 tab, gambar via blob + revoke, fallback `Ditandatangani (tanpa gambar)`.
    - E2E live `documents-fase2a.spec.ts` 6/6 dan `documents-fase2b.spec.ts` 6/6 PASS; bersih from pageerror/console error/HTTP 5xx/underscore/UUID/raw JSON/scroll horizontal.
  - **PRD-019 Fase 2C — Ekspor PDF Gotenberg, Font Offline & Watermark Wajib: SELESAI & TERVERIFIKASI.**
    - **Layer 1 (Infra):** Sidecar `erp_gotenberg` (`read_only`, `cap_drop ALL`, `no-new-privileges`, tmpfs `/tmp` & `/home/gotenberg`, shm 256m, mem 768m, cpus 1.0, healthcheck) hanya di jaringan internal `erp_pdf_internal` tanpa port terpublikasi; `erp_backend` di `erp_net` + `erp_pdf_internal`; `erp_frontend` & `erp_postgres` hanya `erp_net`. Font OFL Liberation Sans ditanam offline di image. Tidak ada migrasi baru (aksi `DOWNLOAD_PDF` sudah diizinkan migrasi 2B).
    - **Layer 2 (Backend):** Renderer HTML→PDF 22 tipe dokumen (A4, tabel, Rupiah, narasi, gambar TTD & QR), endpoint `GET /api/v1/documents/:docType/:sourceRef/pdf` dengan guard akses bersama `/render`, Cost Guard, `?copy=true|false` + SALINAN otomatis untuk unduhan ulang, DIBATALKAN wajib saat `REVOKED`, DIGANTIKAN wajib saat `SUPERSEDED`, audit `DOWNLOAD_PDF` + `print_count` dalam transaksi yang sama setelah sukses, header `nosniff`/`private, no-store`/`no-referrer`/`Content-Disposition` aman, error JSON Bahasa Indonesia tanpa kebocoran internal (503/504/413/502), `ExposeHeaders` CORS `Content-Disposition` & `Content-Length`.
    - **Layer 3 (Frontend):** Tombol **Unduh PDF** di `DocumentActionMenu` dan footer `DocumentPreviewModal` (blob axios + Bearer token, unduh sementara + revoke, nama berkas dari `Content-Disposition`, spinner anti klik ganda, toast error ramah); tombol Cetak/Salin tetap; menu aksi header Product/Package/Treatment Workspace membuka ke bawah agar tidak terpotong viewport; halaman `/verify/doc/:token` tanpa tombol PDF.
    - **Layer 4 (E2E & Docs):** Playwright live `documents-fase2c.spec.ts` 6/6 PASS (PO tabel + Rupiah + header aman; surat disipliner + TTD gambar + QR; Cost Guard Finance vs non-Finance; SALINAN + REVOKED DIBATALKAN + verifikasi publik; RBAC 403 + Gotenberg mati 503 ramah lalu pulih; regresi UI hygiene). Regresi `documents-fase2a.spec.ts` 6/6 dan `documents-fase2b.spec.ts` 6/6 PASS. `pdfinfo`/`pdffonts`/`pdfimages` terverifikasi; 22 tipe aktif & 22 template sistem default. Orphan cleanup `--dry-run` `yatim=0`; GL/TB selisih `0,0000`; data uji live bersih.
    - **Gate PASS:** `go build ./... && go vet ./...`; `go test -count=1 ./internal/modules/... ./internal/shared/...`; `npx tsc -b && npm run -s build`; 4 container sehat (`erp_postgres`, `erp_backend`, `erp_frontend`, `erp_gotenberg`); isolasi jaringan & `read_only` terbukti tanpa error tulis.
    - **Catatan gap Fase 2C:** tag image `gotenberg/gotenberg:9-chromium` belum dipin digest dan masih memunculkan deprecation warning untuk flag env lama; backend container masih berjalan sebagai root (UID/GID 0); belum ada persistent PDF cache, `signature_requests`/`/sign/doc/:token` (2D), maupun share link (Fase 3).
- **Langkah Persis Berikutnya:**
  1. **PRD-019 Fase 2D:** `signature_requests` dan link publik `/sign/doc/:token` dengan token acak 256-bit, expiry, consent, serta audit lengkap.
  2. **PRD-019 Fase 3:** share link dokumen dengan scope/expiry dan pencabutan akses.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam`, `master`, `hr`, `attendance`, `inventory` (3.1–3.2 + DEVICE), `purchasing` (MVP-1–3 + diskon), `delivery`, `waste`, `supplychain`, `accounting` (Sprint 3), `documents` (Fase 1A, 1B, 2A, 2B, 2C).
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
cd frontend && npx playwright test e2e/documents-fase2a.spec.ts e2e/documents-fase2b.spec.ts e2e/documents-fase2c.spec.ts
docker exec erp_backend /app/cleanup-signature-orphans --dry-run
```
- Migrasi baru wajib reversible (`.up.sql` dan `.down.sql`) dan diuji up→down→up; seeder idempoten `ON CONFLICT ... DO UPDATE`.
- Dokumentasi arsitektur memakai Mermaid.js; perbarui `CONTEXT.md` (≤80 baris) dan lakukan incremental commit tiap lapisan selesai.
