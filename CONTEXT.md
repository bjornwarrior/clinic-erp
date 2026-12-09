# CONTEXT.md — Glory Clinic ERP

## 1. Current Sprint & Tracking Point
- **Active Branch:** `feat/inventory-module` (create from `main` / latest `feat/attendance-module`)
- **Completed Modules:**
  - `iam`: JWT auth, multi-outlet RBAC, outlet switcher, user-employee linking.
  - `master` (42 tables) & `logs`: Organization, outlets, rooms, devices, couriers, clinical, finance, and Unified Catalog (`products`, `ingredients`, `treatments` + Service BOM vX, `packages`, `memberships`, `catalog_prices`).
  - `hr` (22 tables): Employees, multi-outlet placement, practitioner STR/SIP expiry tracking.
  - `attendance` (19 tables): Shifts, patterns, geofences, roster generator, webcam selfie + GPS clock-in/out, daily attendance (*write-through* + inline shift edit), time permits (`LATE_ARRIVAL`/`EARLY_LEAVE`), leave, corrections, locked monthly summaries, and human-readable audit logs.
- **Current Target (`docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md`):**
  - **Sprint 3.1:** ✅ **SELESAI** — `inventory` schema (17 tabel aktual) + `master` BOM updates (`products.is_sellable`, `product_recipe_items` + `logs.product_recipe_histories`, `treatment_ingredients` supporting `INGREDIENT` & `PRODUCT`) + Core UI (`/inventory/stocks`, `/inventory/batches`, `/inventory/movements`, `/inventory/audit-logs`). Dokumentasi: `docs/modules/INVENTORY_SPRINT_3_1.md`.
  - **Progres Sprint 3.1:** Layer 1 (Database) SELESAI — migrasi `20261209120000_sprint_3_1_inventory_module` up/down/up bersih. Layer 2 (Backend) SELESAI — modul `inventory` (stok, batch/FEFO, mutasi + idempotency, audit), resep produk berversi, BOM treatment INGREDIENT+PRODUCT; `go build`, `go vet`, dan `go test ./internal/modules/...` PASS. Layer 3 (Seeder) SELESAI — `backend/seeds/inventory_sprint_3_1_seed.sql` idempoten: role/akun Inventory, 3 produk RECIPE + riwayat formula, 2 BOM campuran, 15 item saldo awal + 16 gerakan stok. Layer 4 (Frontend) SELESAI — halaman `/inventory/{stocks,batches,movements,audit-logs}`, tab `Prescription / Recipes (BOM)` + riwayat versi di `/master/products/:id`, filter Racikan/Dapat Dijual, toggle `is_sellable`, BOM treatment dual-type, sidebar RBAC; `npm run -s build` PASS. Layer 5 (E2E) SELESAI — `frontend/e2e/inventory-module.spec.ts` (7 skenario) PASS dengan akun `inventory.manager`, termasuk verifikasi FEFO dua batch, karantina, dan audit; data uji dibersihkan di `afterAll`. Layer 6 (Dokumentasi) SELESAI — arsitektur Mermaid + panduan operator di `docs/modules/INVENTORY_SPRINT_3_1.md`, `MEMORY.md` diperbarui.
  - **Sprint 3.1.1 (Multi-UoM & UX Polish):** Fase 1 (Database) SELESAI — migrasi `20261210120000_sprint_3_1_1_item_unit_conversions` up/down/up bersih; seeder menambah konversi `1 Box = 10 Vial` (ING-FILLER-HA, ING-BOTOX-100) dan `1 Botol = 30 ml` (ING-NACL-100). Fase 2 (Backend) SELESAI — paket `master/uomconv` (GET/POST/DELETE `/master/{products,ingredients}/:id/unit-conversions`, `ConvertToBaseUnit`, validasi BOM), enrichment `GET /inventory/stocks` (unit_code/name, `batches[]`, hitungan kritis/kedaluwarsa, mode `consolidated` + `outlet_breakdowns[]`), `PATCH /inventory/stocks/:id/reorder-point` (audit atomik), `GET /inventory/items/search`, serta konversi `input_unit_id` pada opening-balance & movements; migrasi audit `ITEM_UOM`; `go build`, `go vet`, `go test` PASS. Fase 3 (Frontend) SELESAI — tab Konversi Satuan di produk & bahan baku (`ItemUnitConversionTab`), picker AJAX debounce 320ms (`DebouncedItemSelect`) pada saldo awal/mutasi/simulasi FEFO, input multi-satuan + preview konversi, halaman stok dengan ekspansi lot FEFO, status ganda, aksi cepat batas minimum/kartu stok/mutasi, mode konsolidasi Semua Cabang, serta grid filter 12-kolom seragam di 4 halaman inventory; `npm run -s build` PASS. Berikutnya: Fase 4 (E2E & Dokumentasi).
  - **Target Berikutnya:** **Sprint 3.2** — Inter-branch transfers (`/inventory/transfers`), Stock Opname (`/inventory/opname`), Valuation & Landed Cost (`/inventory/valuation`), reservations, serial numbers, and idempotent delta sync.
- **Deferred Modules:** `purchasing`, `delivery`, `customer_accounts`, `appointments`, `emr`, `sales`, `commission`, `payroll`, `taxation`, `accounting`.

## 2. Hard Architecture & Database Rules
- **Stack:** Go (Echo) + PostgreSQL 15+ (`erp_db`) + React TypeScript (Vite, Tailwind, TanStack Query) + Docker Compose.
- **No Stored Procedures / Calculation Triggers:** All business logic (FEFO allocation, FIFO/Moving Average COGS, BOM/Recipe explosion, variance math) MUST run in the Go Service Layer.
- **Hybrid ID Standard:**
  - Master/Lookup tables (`master.outlets`, `master.units`, `master.couriers`): `INT GENERATED ALWAYS AS IDENTITY`.
  - Core/Transactional tables (`inventory.*`): `UUID DEFAULT gen_random_uuid()`.
  - Audit tables (`inventory.inventory_audit_logs`, `logs.*`): `BIGINT GENERATED ALWAYS AS IDENTITY`.
- **Same-Transaction Atomicity (`DBTX`):** Stock balance updates (`product_stocks`, `batch_stocks`), ledger entries (`stock_movements`), and `inventory_audit_logs` MUST commit inside a single Go `DBTX` transaction.
- **Dual Catalog Reference:** `inventory` tracks both `master.products` and `master.ingredients` via `item_type ('PRODUCT' | 'INGREDIENT')` with mutually exclusive FK checks.
- **File Uploads:** Stored under `/storage/uploads/<module>/YYYY-MM/` and served statically on both `/uploads` and `/api/v1/uploads`.

## 3. UI/UX & Engineering Conventions (`DESIGN.md`)
- **Language:** Clean formal Indonesian across all UI labels, status badges, and audit logs.
- **Zero Machine Artifacts in UI:** NEVER display raw underscores (`_`), raw JSON payloads, or raw UUIDs/IDs in tables, cards, or audit comparisons. Format timestamps as `DD MMM YYYY, HH:mm WIB`.
- **Compound Recipes Placement:** Keep product recipe BOM & version history inside `/master/products/:id` (tab `Prescription / Recipes (BOM)`) and filterable on `/master/products` — do NOT add a separate Recipes menu under Inventory.
- **Strict Verification Gate per Task:**
  1. Migration cycle `.up.sql` → `.down.sql` → `.up.sql` passes cleanly.
  2. `cd backend && go build ./... && go vet ./...` and `go test -v ./internal/modules/...` pass.
  3. `cd frontend && npm run -s build` passes with zero TS errors.
  4. Rebuild `docker compose up -d --build backend frontend` and verify end-to-end flows with headless **Playwright** (cleaning up test records in `afterAll`).