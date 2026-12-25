# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/sprint-3-accounting-write-path` (baseline commit `3c479fd`).
- **Status Terkini (25 Des 2026):**
  - **Sprint 3 Accounting Write Path — SELESAI & TERVERIFIKASI:** modul `accounting` (COA, 6 tabel, 4 view), jurnal otomatis (`GRN_POST`, `VENDOR_BILL_POST`, `VENDOR_BILL_PAYMENT`, `STOCK_TRANSFER_COMPLETE`, `WRITE_OFF_APPROVE`, `FREIGHT_ALLOCATE`, `DEBIT_NOTE_ISSUE`), pembayaran faktur vendor + void, faktur ekspedisi, PPN nota debit, pembatalan faktur, dan panel `JournalEntriesPanel`.
  - **QA Lineage Fixes — SELESAI:** 9 temuan QA (`[UJI-QA-FIX]`), termasuk upload bukti `/api/v1/uploads/evidence`, jurnal WOF, landed cost transfer per cabang, gating tombol, dan transparansi pajak/diskon.
  - **Perbaikan Triage Item Request (IR) Macet — SELESAI & TERVERIFIKASI:**
    - Akar masalah: rumus progress ganda (`IT` vs `PR`), sinkronisasi penerimaan IR tidak atomik pada `PostGoodsReceipt`, defisit transit tidak terwakili, UI triage minim informasi.
    - Perbaikan: modul bersama `backend/internal/shared/irflow/` (ekspresi turunan + rekalkulasi status), integrasi repository inventory/purchasing, sinkronisasi atomik `SyncItemRequestDeliveriesForGoodsReceipt`, UI `ItemRequestTriagePage.tsx` (pemisahan `IT: x · PR: y`, `Diterima Baik`, `Rusak/Ditolak`, `Sisa Kebutuhan Riil`, badge tahap, tautan dokumen, gating `Proses`).
    - Verifikasi 2 skenario live (`[UJI-IR-TRIAGE-S1]`/`S1` `IR-202612-0117`; `[UJI-IR-TRIAGE-S2]` `IR-202612-0118`) + rekonsiliasi akhir: 3 test Playwright PASS; laporan lengkap `docs/testing/hasil_uji_ir_triage_2_skenario.md`.
    - Bukti kunci: S1 stok produk 28 outlet 15 +10 (46→56, tetap setelah faktur/bayar); S2 transfer 5 (4 baik + 1 rusak → `WOF-202612-0924` → `WRITE_OFF_APPROVE`), PR 5, GRN 5, faktur `BILL-202612-0074`, pengganti 1 (`TRF-20261224-517745`) → `FULFILLED`, stok produk 27 outlet 15 +10 (52→62); seluruh jurnal seimbang; view akuntansi selisih `0,0000`; data historis (`JE-202612-0110..0115`, `IR-202612-0090`, `WOF-202612-0920`) utuh.
    - Gate PASS: `go build ./... && go vet ./...`; `go test -count=1 ./internal/modules/... ./internal/shared/evidence`; `npx tsc -b && npm run -s build`; Docker Compose; Playwright. Spesifikasi sementara, screenshot, dan artefak test sudah dibersihkan; data uji `[UJI-IR-TRIAGE-*]` dipertahankan di DB lokal.
- **Langkah Persis Berikutnya:**
  1. Commit & push perubahan perbaikan triage IR + laporan + `CONTEXT.md` pada branch ini (jangan menyertakan file dirty pre-existing: `AGENTS.md`, `DESIGN.md`, `DashboardLayout.tsx`, `LineageSwimlaneGraph.tsx`, PRD-019, prompt-0018).
  2. Mulai **Sprint 4** (`docs/prd/`): modul `emr` terlebih dahulu — `RecordClinicalWaste` otomatis ke `waste.clinical_waste_logs` (`LOG-YYYYMM-XXXX`) tanpa input ganda, lalu `appointments` dan `customer_accounts`.

## 2. Arsitektur & Aturan Wajib
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **Modul selesai:** `iam`, `master`, `hr`, `attendance`, `inventory` (3.1–3.2 + DEVICE), `purchasing` (MVP-1–3 + diskon), `delivery`, `waste`, `supplychain`, `accounting` (Sprint 3).
- **No Stored Procedures / Calculation Triggers:** seluruh logika bisnis di Go Service Layer.
- **Hybrid ID:** master/lookup = `INT GENERATED ALWAYS AS IDENTITY`; core/transaksi/PII/arsip = `UUID DEFAULT gen_random_uuid()`; audit = `BIGINT GENERATED ALWAYS AS IDENTITY`; referensi lintas tipe dokumen = `VARCHAR(64)`.
- **Atomisitas `DBTX`:** mutasi repository + audit + jurnal dalam satu transaksi; baca ulang dengan `exec`/`tx` dan `RETURNING` (jangan `GetByID(r.db, ...)` di dalam `tx`).
- **Keamanan:** masking field sensitif PII (`nik`, `npwp`, BPJS, rekening bank) sebelum masuk JSONB audit.
- **UI/UX (`DESIGN.md`):** bahasa Indonesia formal; DILARANG underscore, UUID mentah, raw JSON, horizontal scroll; format Rupiah/tanggal Indonesia; grid filter 12 kolom (`date_from`/`date_to`, `Reset Filter`); sorting server-side whitelist `ASC → DESC → default`; KPI sinkron filter & cabang aktif.
- **Platform Primitives:** dokumen digital (`is_system=TRUE` read-only, QR token 43 char acak, `RevokeSnapshot` saat void) dan jurnal otomatis tercatat di `accounting.account_mappings`; panel jurnal di balik RBAC `accounting:journal:read`.
- **Upload:** `/api/v1/uploads/evidence` (multipart `file`, maks 5MB, jpeg/png/webp) → `storage/uploads/evidence/` disajikan di `/uploads/...`.

## 3. Gate Verifikasi Wajib per Task
```bash
cd backend && go build ./... && go vet ./...
cd backend && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/evidence
cd frontend && npx tsc -b && npm run -s build
docker compose up -d --build backend frontend
npx playwright test <spec-terkait> # hapus spec/screenshot/artefak sementara setelah selesai
```
- Migrasi baru wajib reversible (`.up.sql` dan `.down.sql`) dan diuji up→down→up; seeder idempoten `ON CONFLICT ... DO UPDATE`.
- Dokumentasi arsitektur memakai Mermaid.js; perbarui PRD/`CONTEXT.md` (≤80 baris) dan lakukan incremental commit tiap lapisan selesai.
