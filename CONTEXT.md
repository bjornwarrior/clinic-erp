# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/documents-signature-pad-and-private-storage` (base `90c8401` — PRD-019 Fase 2A).
- **Status Terkini (26 Des 2026):**
  - **PRD-019 Fase 2B — Kanvas Tanda Tangan, Upload Ter-sanitasi, Penyimpanan Privat & Proxy Ber-RBAC: SELESAI & TERVERIFIKASI.**
    - **Layer 1 (DB):** Migrasi reversible `20261228150000_documents_signature_image_access.{up,down}.sql` (aksi audit `SIGNATURE_IMAGE_VIEW`, index pendukung); up→down→up bersih; seeder 2x tetap 22 tipe & 22 template sistem.
    - **Layer 2 (Backend):** `ObjectStorage` driver `local` (`STORAGE_DRIVER`, `STORAGE_LOCAL_ROOT=/var/lib/erp/storage`, bind mount privat `./storage`), subfolder `signatures/` & `temp/` mode 0750, kunci anti traversal/symlink, tulis atomik 0640 + rename, cleanup temp; sanitizer `ValidateAndNormalizeSignatureImage` (maks 512 KB, sniff PNG/JPEG/WebP, maks 1600×800, anti-gambar kosong, re-encode PNG kanonik, SHA-256); `RecordSignature` multipart + fallback JSON (`SIGNED` wajib `DRAW`/`UPLOAD` + file + consent bila perlu, `SIGNING_LINK` ditolak 400, `REFUSED_TO_SIGN` wajib `NONE` + alasan, lock terminal 409/422, rollback hapus file bila tx gagal, `content_sha256` tetap); proxy `GET /documents/signatures/:id/image` ber-RBAC + audit `SIGNATURE_IMAGE_VIEW` (hard-fail) + header `nosniff`/`private, no-store`/`no-referrer`; CLI `cleanup-signature-orphans` (`--dry-run`/`--apply`/`--min-age` default 24h, guard kombinasi error) ikut dibuild di image backend.
    - **Layer 3 (Frontend):** `signature_pad@5.1.10`; modal `SignaturePadModal` 3 tab (Gambar/Upload/Tolak) dengan header identitas + mode + catatan 1 dokumen, kanvas high-DPI (ResizeObserver, undo/clear), upload PNG/JPG/WebP ditolak SVG/>512 KB, preview blob, consent, validasi error tanpa menutup modal; `DocumentPreviewModal` memuat gambar via `fetchSignatureImageBlob` (Bearer token, `URL.createObjectURL` + revoke — bukan `<img>` langsung), modal baru + refresh render; `DocumentSheet` menampilkan gambar TTD dan fallback `Ditandatangani (tanpa gambar)`.
    - **Layer 4 (E2E & Docs):** Playwright live `documents-fase2a.spec.ts` 6/6 PASS dan `documents-fase2b.spec.ts` 6/6 PASS (DRAW+SHARED_DEVICE & SHA cocok file fisik; REFUSED+LOCK & guard API; UPLOAD+consent + negatif SVG/>512 KB/spoof/kosong; SELF_DEVICE via inbox + RBAC 403; restart `erp_backend` gambar persisten; verifikasi publik MINIMAL_LETTER tanpa kebocoran gambar/SHA/key + UI hygiene). 0 `pageerror`/console error tak terduga/HTTP 500/underscore/UUID/raw JSON/scroll horizontal. Orphan cleanup `--dry-run` bersih; GL/TB selisih `0,0000`; data uji live bersih.
    - **Gate PASS:** `go build ./... && go vet ./...`; `go test -count=1 ./internal/modules/... ./internal/shared/...`; `npx tsc -b && npm run -s build`; Docker 3 container sehat (`erp_backend`, `erp_frontend`, `erp_postgres`).
    - **Catatan gap Fase 2B:** backend container berjalan sebagai root (UID/GID 0) sehingga host bind mount `./storage` dibuat `root:root 0750`; untuk produksi disarankan menjalankan non-root / menetapkan UID/GID sesuai volume. Belum ada Gotenberg/PDF server (2C), `signature_requests`/`/sign/doc/:token` (2D), share link (Fase 3), maupun SDK S3/R2.
- **Langkah Persis Berikutnya:**
  1. **PRD-019 Fase 2C:** integrasi Gotenberg/PDF server untuk render dokumen final + overlay tanda tangan (tetap 3 container, jangan menambah container kecuali disetujui).
  2. **PRD-019 Fase 2D:** `signature_requests` & link publik `/sign/doc/:token` dengan token acak 256-bit.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam`, `master`, `hr`, `attendance`, `inventory` (3.1–3.2 + DEVICE), `purchasing` (MVP-1–3 + diskon), `delivery`, `waste`, `supplychain`, `accounting` (Sprint 3), `documents` (Fase 1A, 1B, 2A, 2B).
- **No Stored Procedures / Calculation Triggers:** seluruh logika bisnis di Go Service Layer.
- **Hybrid ID:** master/lookup = `INT GENERATED ALWAYS AS IDENTITY`; core/transaksi/PII/arsip = `UUID DEFAULT gen_random_uuid()`; audit = `BIGINT GENERATED ALWAYS AS IDENTITY`; referensi lintas tipe dokumen = `VARCHAR(64)`.
- **Atomisitas `DBTX`:** mutasi repository + audit + jurnal + `RevokeSnapshot` dalam satu transaksi; baca ulang dengan `exec`/`tx` dan `RETURNING` (jangan `GetByID(r.db, ...)` di dalam `tx`).
- **Keamanan:** masking field sensitif PII sebelum masuk JSONB audit; token QR acak kriptografis 256-bit (`base64url` 43 char), tidak boleh UUID/nomor dokumen; Cost Guard & Ownership Guard wajib di backend; gambar tanda tangan disimpan privat (bind mount, tanpa biner di DB) dan hanya diakses lewat proxy ber-RBAC + audit.
- **UI/UX (`DESIGN.md`):** bahasa Indonesia formal; DILARANG underscore, UUID mentah, raw JSON, horizontal scroll; format Rupiah/tanggal Indonesia; grid filter 12 kolom (`date_from`/`date_to`, `Reset Filter`); sorting server-side whitelist `ASC → DESC → default`; KPI sinkron filter & cabang aktif.
- **Platform Primitives:** dokumen digital (`is_system=TRUE` read-only, QR publik terisolasi, `RevokeSnapshot` saat void/batal/tolak/hapus) dan jurnal otomatis tercatat di `accounting.account_mappings`; panel jurnal di balik RBAC `accounting:journal:read`.

## 3. Gate Verifikasi Wajib per Task
```bash
cd backend && go build ./... && go vet ./...
cd backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/...
cd frontend && npx tsc -b && npm run -s build
docker compose up -d --build backend frontend
cd frontend && npx playwright test e2e/documents-fase2a.spec.ts e2e/documents-fase2b.spec.ts
docker exec erp_backend /app/cleanup-signature-orphans --dry-run
```
- Migrasi baru wajib reversible (`.up.sql` dan `.down.sql`) dan diuji up→down→up; seeder idempoten `ON CONFLICT ... DO UPDATE`.
- Dokumentasi arsitektur memakai Mermaid.js; perbarui `CONTEXT.md` (≤80 baris) dan lakukan incremental commit tiap lapisan selesai.
