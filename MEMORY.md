# MEMORY.md — Glory Clinic ERP Architectural Decisions & Lessons Learned

## 1. Database & Migration Rules (PostgreSQL 15+)

* **Hybrid ID Mapping (Verified from Legacy `master` & `iam`):**
  * Master/lookup catalog tables — including `master.products(id)`, `master.ingredients(id)`, `master.treatments(id)`, `master.outlets(id)`, `master.units(id)`, `master.vendors(id)`, `master.couriers(id)`, `master.divisions(id)`, `master.departments(id)`, `master.rooms(id)`, `master.devices(id)` — use **`INT GENERATED ALWAYS AS IDENTITY`**. Never treat `master.products.id` as UUID; inventory FKs (`product_id`, `ingredient_id`) are `INT`.
  * Core/PII/transactional tables (`iam.users(id)`, `hr.employees(id)`, all `inventory.*` rows such as `item_batches`, `stock_movements`, `product_stocks`) use **`UUID DEFAULT gen_random_uuid()`**.
  * All `*_audit_logs` & `logs.*_histories`: **`BIGINT GENERATED ALWAYS AS IDENTITY`**.
* **User Foreign Keys:** Always reference **`iam.users(id)`** for system login actors (`actor_user_id`, `created_by_user_id`), NEVER `master.users(id)`.
* **Master Entity Audit Mapping:** When writing audit logs for `INT`-based master entities into a `UUID`-keyed `entity_id` column, generate deterministic UUIDs via `uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("entity:%d", id)))`.
* **DDL Ordering:** Always define parent lookup/batch tables (`inventory.item_batches`) BEFORE dependent ledger/movement tables (`inventory.stock_deltas`, `inventory.stock_movement_details`) to avoid forward-reference migration failures.
* **PostgreSQL `NULL` Uniqueness Trap:** Never rely on standard `UNIQUE (col_a, col_b, nullable_col)` when `nullable_col` can be `NULL` (`NULL != NULL` allows duplicate rows). Use `NOT NULL DEFAULT 'MAIN'` or partial unique indexes (`WHERE col IS NOT NULL`).
* **No Stored Procedures or Calculation Triggers:** All business calculations (Haversine geofence, attendance late/early/excused minutes, FEFO batch sorting, FIFO/Moving Average COGS, BOM/Recipe explosion) MUST live in the Go Service Layer.

## 2. Backend Go & API Conventions

* **Atomic `DBTX` Pattern:** Every state-mutating service method accepts or opens a `DBTX` transaction that commits: (1) transactional record, (2) *write-through* summary/balance update, and (3) `*_audit_logs` insert together.
* **Static File Serving:** Serve uploaded media from `/storage/uploads` on BOTH `/uploads` and `/api/v1/uploads` (`e.Static("/uploads", "uploads")` & `e.Static("/api/v1/uploads", "uploads")`), and proxy `/uploads` in `frontend/vite.config.ts`.
* **Compound Recipes Architecture (Phantom BOM):**
  * Made-to-order compound products live in `master.products` (with `is_sellable` flag and `recipe_version`), priced in `master.catalog_prices`, with ingredients in `master.product_recipe_items` and version diffs in `logs.product_recipe_histories`.
  * Do NOT duplicate `recipes` tables inside `inventory`; on sale/dispensing, explode `master.product_recipe_items` (`qty * (1 + wastage_percent/100)`) and deduct raw `master.ingredients` via FEFO.
* **Treatment BOM Dual-Item Support:** `master.treatment_ingredients` supports both `INGREDIENT` (`ingredient_id`) and `PRODUCT` (`product_id`) via mutually exclusive `CHECK` constraints so retail items used during treatments (e.g., sheet masks) deduct from a single stock ledger.
* **Inventory Batch Ledger Traps (Sprint 3.1):**
  * `inventory.batch_stocks` enforces `CHECK (quantity >= 0)`, so outbound FEFO must use `UPDATE ... SET quantity = quantity + delta` (never an upsert that could reset the column).
  * Batch uniqueness is enforced by partial unique indexes (`WHERE product_id IS NOT NULL` / `WHERE ingredient_id IS NOT NULL`); raw `ON CONFLICT` must repeat the `WHERE` predicate.
  * Opening balance is modeled as an `ADJUSTMENT` movement with `source_document_type = 'OPENING_BALANCE'`, creating the batch and ledger rows inside the same `DBTX` as the audit entry.
  * Manual OUT without `batch_id` allocates FEFO in the Go service (`expiry_date ASC NULLS LAST, created_at ASC`) and writes one `stock_movement_details` row per consumed batch.
  * `stock_movements.idempotency_key` is the replay guard; frontend `apiClient` injects `X-Idempotency-Key` automatically on POST/PUT/PATCH.
* **Product Recipe Versioning:** the first save of `master.product_recipe_items` already yields `recipe_version = 2` (schema default 1 + increment), so UI/API tests must compute `next = current + 1` instead of hard-coding `v1 → v2`.
* **Multi-UoM (Sprint 3.1.1):**
  * `master.products.unit_id` / `master.ingredients.unit_id` remain the single stock **base unit**; `master.item_unit_conversions` only stores packaging ratios and the service locks `to_unit_id` to that base unit.
  * One active conversion per `(item, from_unit_id)` is enforced by partial unique indexes, so create uses upsert with the same `WHERE ... IS NOT NULL AND is_active = true` predicate.
  * `inventory.product_stocks.available_quantity` is a **generated column** (`quantity - reserved_quantity`); never include it in `UPDATE ... SET` (Postgres rejects it).
  * `inventory.stock_deltas` has **no** `stock_movement_id`; to clean a movement fixture delete `stock_movement_details` by `stock_movement_id` first, then `stock_deltas` / `batch_stocks` by `batch_id`.
  * `GET /inventory/stocks` enriches direct rows with `batches[]`, `critical_batch_count`, `expired_batch_count`, `unit_code`, and `base_unit_id`; `consolidated=true` returns synthetic `CONS-*` rows plus `outlet_breakdowns[]`.
  * Persist human-readable unit codes/names (`from_unit_code`, `to_unit_name`, …) in the `ITEM_UOM` audit payload so the audit UI never has to resolve raw unit IDs.
* **Stock Status & Sorting (Sprint 3.1.2):**
  * `GET /inventory/stocks` computes one `status_priority` (1 = `OUT_OF_STOCK` … 6 = `SAFE`) inside SQL; the UI must render only that single badge and put secondary conditions (e.g. low stock) in `secondary_status_note` as a tooltip.
  * Sort by `status_priority` must reference the computed SELECT alias (`ORDER BY status_priority`), never `q.status_priority`, because the alias is not part of the `q.*` subquery row; every other sort column uses the `q.`-prefixed inner alias.
  * `expiry_urgency` is an `EXISTS` window over active batches with `quantity > 0`; `SAFE_OR_NONE` is the negated `expiry_date <= CURRENT_DATE + 90` existence so items without batches/expiry are included.
  * Sortable table headers follow a tri-state cycle (ASC → DESC → default) and must reset the page to 1; the E2E asserts both `aria-sort` and the API `sort_by`/`sort_dir` parameters.

## 3. Frontend & UX Lessons Learned (`DESIGN.md` & E2E)
* **Zero Machine Leaks in UI:**
  * Never render raw underscores (`LATE_ARRIVAL`), raw JSON strings, or raw UUIDs in tables, cards, or audit diffs.
  * Format all ISO timestamps (`2026-12-09T00:30:24+07:00`) using `Asia/Jakarta` timezone into `09 Des 2026, 00:30 WIB` (`hourCycle: 'h23'`), and time-only strings (`10:00:00`) into `10:00 WIB`.
* **Compact Responsive Audit Grids:** Use dense 3-column grids (`grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-1.5`) with compact inline `Sebelum → Sesudah` badges (`px-1.5 py-0.5 text-[11px]`) rather than full-width stacked boxes.
* **Strict Filter Bars:** Use a 12-column responsive filter grid with explicit **Terapkan Filter** & **Reset Filter** buttons plus 350ms–400ms debounced AJAX search.
* **Playwright E2E Hygiene:** Always verify image previews with `naturalWidth > 0`, assert zero `_` or UUID leaks in audit logs, and clean up all synthetic E2E database records inside `afterAll`.
* **Auth Rate Limit in E2E:** the backend enforces an auth RPM limit, so sign in once (API token in `beforeAll`, injected via `localStorage`) instead of calling `/auth/login` in every `beforeEach`; otherwise later specs fail with `AUTH_RATE_LIMIT_EXCEEDED`.
* **Visible-text selectors:** `<option>` labels count as `getByText` matches but are reported hidden. Scope assertions to visible badges/spans (`page.locator('span').filter(...)`) or table cells rather than generic `getByText(...).first()`.
* **Permission-Gated Buttons in E2E:** `PermissionGuard` hides mutation buttons entirely when the role lacks the permission. If a flow needs to add/edit ingredients, ensure the seed grants `master:ingredient:update` to `INVENTORY_MGR` (or the relevant role), otherwise Playwright waits forever on a non-existent button.
* **Unit Display Is Uppercase:** stock tables render the unit **code** (`18 VIAL`, `5 PCS`), not the title-cased unit name. E2E assertions must match the code casing.
* **Static Seed Dates Age:** expiry-based badges (`Kritis < 30 hari`) depend on `CURRENT_DATE`. For deterministic E2E, snapshot and temporarily shift one seeded batch expiry in `beforeAll`, then restore it in `afterAll` instead of changing the permanent seed dates.