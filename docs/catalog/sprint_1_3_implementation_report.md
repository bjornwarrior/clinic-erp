# Sprint 1.3 — Master Catalog: Implementation Report

**Branch:** `feat/sprint-1.3-master-catalog`
**PRD:** `docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md`
**UI/UX override:** `docs/prompt/0004_prompt_uix_master_catalog.md`
**Status:** Selesai — migration, generator, backend API, frontend workspaces, audit timeline, build & lint hijau.

---

## 1. Ringkasan Commit

| Fase | Commit | Pesan |
| --- | --- | --- |
| 1 — Database | `b5f3d8e` | `feat(db): add sprint 1.3 master catalog and audit log migrations` |
| 2 — Generator & API | `8f52e0f` | `feat(gen): generate CRUD modules and navigation for sprint 1.3 catalog` |
| 3 — UI/UX | `8f23c2e` | `feat(ui): implement specialized catalog tabbed workspaces and nested builders` |
| 4 — Dokumentasi | _commit dokumentasi_ | `docs(catalog): add sprint 1.3 implementation report and UI details` |

> Commit dokumentasi Fase 4 adalah commit terakhir pada branch ini; lihat `git log -1 --oneline` untuk hash aktual.

Semua commit di-push ke `origin feat/sprint-1.3-master-catalog`. Tidak ada commit ke `main`.

---

## 2. Fase 1 — Migrasi Database

**File:** `backend/migrations/20261204150000_sprint_1_3_master_catalog.up.sql`
**Down migration:** `backend/migrations/20261204150000_sprint_1_3_master_catalog.down.sql`

### 2.1 Tabel yang Dibuat (18 tabel)

**Schema `master` (16):**

| Tabel | Fungsi |
| --- | --- |
| `master.units` | Satuan dasar & satuan turunan. |
| `master.catalog_categories` | Kategori katalog (product/treatment/package/membership). |
| `master.brands` | Brand produk. |
| `master.unit_conversions` | Konversi antar satuan. |
| `master.products` | Produk jual (Retail Goods) + aturan pre-order. |
| `master.ingredients` | Bahan baku (Ingredients) dengan tipe & pelacakan batch/expiry. |
| `master.treatments` | Treatment dengan durasi, validitas, dan `bom_version`. |
| `master.treatment_ingredients` | Formularium/BOM treatment. |
| `master.administration_fees` | Biaya administrasi (consultation, booking, registration, voucher). |
| `master.packages` | Paket bundling. |
| `master.package_benefits` | Benefit card / shared quota pool paket. |
| `master.package_benefit_items` | Choice item level-3 untuk paket. |
| `master.memberships` | Program membership dengan siklus. |
| `master.membership_benefits` | Benefit per siklus membership. |
| `master.membership_benefit_items` | Choice item level-3 untuk membership. |
| `master.catalog_prices` | Satu tabel harga untuk 5 `item_type`. |

**Schema `logs` (2):**

| Tabel | Fungsi |
| --- | --- |
| `logs.catalog_price_histories` | Riwayat CREATE/UPDATE/DEACTIVATE harga. |
| `logs.treatment_ingredient_histories` | Riwayat ADD/UPDATE/REMOVE bahan BOM + snapshot `bom_version`. |

### 2.2 Constraint & Index Penting

- `catalog_prices.item_type` dibatasi `CHECK (item_type IN ('PRODUCT','TREATMENT','ADMIN_FEE','PACKAGE','MEMBERSHIP'))`.
- `catalog_prices.bottom_price <= regular_price` (proteksi floor price).
- Unique active price index: `(item_type, COALESCE(parent_fk), COALESCE(outlet_id, 0)) WHERE is_active = true`.
- `treatments.duration_minutes > 0`, `treatments.bom_version > 0`.
- `package_benefits.quota_quantity > 0`; `package_benefit_items.quota_weight > 0`; item bertipe `TREATMENT`/`PRODUCT`.
- `membership_benefits.cycle_number` nullable (`NULL` = semua siklus).
- Index lookup harga, benefit, item, dan log (`item_type, changed_at DESC`, `treatment_id, changed_at DESC`).

### 2.3 Trigger & Function

| Trigger | Function | Perilaku |
| --- | --- | --- |
| `trg_catalog_prices_history` | `logs.fn_log_catalog_price_change()` | `INSERT` → log `CREATE`; `UPDATE` perubahan harga/status → log `UPDATE`/`DEACTIVATE`; hanya mencatat bila nilai berubah. |
| `trg_treatment_ingredients_history` | `logs.fn_log_treatment_ingredient_change()` | `INSERT` → naikkan `master.treatments.bom_version`, log `ADD`; `UPDATE` perubahan signifikan → naikkan versi, log `UPDATE`/`REMOVE`; `DELETE` → naikkan versi, log `REMOVE`. |

Kedua function membaca `NEW.updated_by_user_id` (atau `OLD` saat delete) untuk mengisi `changed_by_user_id`, sehingga handler backend wajib men-stamp aktor.

### 2.4 Aplikasi & Verifikasi Lokal

Migrasi diterapkan pada container `erp_postgres`. Verifikasi langsung ke database:

```text
information_schema.tables → 18/18 tabel master/log ada
pg_trigger → trg_catalog_prices_history ON master.catalog_prices
             trg_treatment_ingredients_history ON master.treatment_ingredients
```

Uji insert/update dilakukan pada data sementara untuk memastikan trigger menulis log dan menaikkan `bom_version`; seluruh data uji di-rollback/dihapus kembali sehingga tidak ada data dummy tertinggal.

---

## 3. Fase 2 — Generator, Registry, dan Navigasi

**File utama:** `backend/gen/main.go`

### 3.1 Perubahan Generator

- Pemetaan label & ikon khusus Sprint 1.3:
  - `products` → **Products** (`Package`)
  - `treatments` → **Treatments** (`Stethoscope`)
  - `packages` → **Packages (Bundles)** (`Gift`)
  - `memberships` → **Memberships** (`Crown`)
  - `administration_fees` → **Administration Fees** (`Receipt`)
- `Catalog` ditambahkan ke `MASTER_GROUP_ORDER`.
- `navHiddenFor()` menyembunyikan tabel anak & seluruh `logs.*` dari sidebar; route tetap digenerate.
- Dukungan tipe data: nullable FK pointer, `NUMERIC` → `float64`, `BOOLEAN`, `TIMESTAMPTZ` → `time.Time`, dan `*uuid.UUID` untuk aktor audit.
- `singularize("packages")` menghasilkan kata kunci Go tidak valid (`package`), sehingga modul digenerate dengan `-pkg=packagecatalog`.
- `DefaultSortSQL` diperbaiki agar tidak menghasilkan quoted identifier di dalam string Go.
- Import `uuid` yang tidak terpakai dihapus dari template modul.
- FK option loader menerima bentuk respons array maupun `{items}`.
- `FKMeta.IsAuditFK` dan `TableMeta.OptionFKs`: FK aktor (`created_by_user_id`, `updated_by_user_id`, `changed_by_user_id`) di-join untuk tampilan read-only, tetapi tidak muncul sebagai pilihan form.
- Formatter Go (`gofmt`) diterapkan setelah generate.

### 3.2 Registri & Route

- `backend/internal/modules/master/generated_registry.go` mendaftarkan seluruh modul master, termasuk 16 resource Sprint 1.3.
- `backend/internal/modules/logs/generated_registry.go` mendaftarkan kedua modul log.
- `backend/internal/api` (melalui `RegisterGeneratedRoutes`) memasang route `master` dan `logs` di bawah `/api/v1`.

### 3.3 Modul yang Dihasilkan

`product`, `ingredient`, `treatment`, `treatmentingredient`, `administrationfee`, `packagecatalog`, `packagebenefit`, `packagebenefititem`, `membership`, `membershipbenefit`, `membershipbenefititem`, `catalogprice`, `catalogcategory`, `brand`, `unit`, `unitconversion`, serta `logs/catalogpricehistory` dan `logs/treatmentingredienthistory`.

### 3.4 Actor Stamping (Audit User)

Handler `catalogprice` dan `treatmentingredient` di-patch agar mengambil `iam.GetAuthContext(c)`, mem-parse `UserID` ke `uuid.UUID`, lalu mengisi `UpdatedByUserID` sebelum create/update. Repository menulis kolom `updated_by_user_id` sehingga log menampilkan user pelaku, bukan `NULL`.

---

## 4. Fase 3 — Endpoint, Permission, dan Build

### 4.1 Pola Endpoint

Setiap resource mengikuti pola CRUD standar di bawah `/api/v1`:

```text
POST   {prefix}        → create
GET    {prefix}        → list (filter, search, sort, pagination; limit maksimum 100)
GET    {prefix}/:id    → detail
PUT    {prefix}/:id    → update
DELETE {prefix}/:id    → delete
```

### 4.2 Resource, Prefix, dan Permission

| Resource | Prefix | Permission prefix |
| --- | --- | --- |
| `product` | `/master/products` | `master:product:*` |
| `ingredient` | `/master/ingredients` | `master:ingredient:*` |
| `treatment` | `/master/treatments` | `master:treatment:*` |
| `treatment_ingredient` | `/master/treatment-ingredients` | `master:treatment_ingredient:*` |
| `administration_fee` | `/master/administration-fees` | `master:administration_fee:*` |
| `package` | `/master/packages` | `master:package:*` |
| `package_benefit` | `/master/package-benefits` | `master:package_benefit:*` |
| `package_benefit_item` | `/master/package-benefit-items` | `master:package_benefit_item:*` |
| `membership` | `/master/memberships` | `master:membership:*` |
| `membership_benefit` | `/master/membership-benefits` | `master:membership_benefit:*` |
| `membership_benefit_item` | `/master/membership-benefit-items` | `master:membership_benefit_item:*` |
| `catalog_price` | `/master/catalog-prices` | `master:catalog_price:*` |
| `catalog_category` | `/master/catalog-categories` | `master:catalog_category:*` |
| `brand` | `/master/brands` | `master:brand:*` |
| `unit` | `/master/units` | `master:unit:*` |
| `unit_conversion` | `/master/unit-conversions` | `master:unit_conversion:*` |
| `catalog_price_history` | `/logs/catalog-price-histories` | `logs:catalog_price_history:*` |
| `treatment_ingredient_history` | `/logs/treatment-ingredient-histories` | `logs:treatment_ingredient_history:*` |

Permission `*` mencakup `create`, `read`, `update`, `delete`, dan otomatis terdaftar di `PermissionRegistry` IAM.

### 4.3 Status Build

| Pemeriksaan | Hasil |
| --- | --- |
| `cd backend && go build ./...` | **BUILD_OK** |
| `cd backend && go vet ./...` | **VET_OK** |
| `cd frontend && npm run lint` | **EXIT 0** |
| `cd frontend && npm run build` (`tsc -b && vite build`) | **EXIT 0** |

Catatan: build frontend mengeluarkan peringatan non-blocking `%VITE_APP_NAME% is not defined` (variabel `.env` lokal belum di-quote dengan benar) dan peringatan ukuran chunk > 500 kB. Keduanya tidak menggagalkan build.

---

## 5. Fase 4 — UI/UX Catalog

Detail lengkap ada di PRD §7. Ringkasan:

### 5.1 Sidebar

Sidebar hanya menampilkan 5 entitas induk di grup `Master: Catalog`:

1. Products (`/master/products`) — tab `Retail Goods` & `Ingredients / Bahan Baku`
2. Treatments (`/master/treatments`)
3. Administration Fees (`/master/administration-fees`)
4. Packages (Bundles) (`/master/packages`)
5. Memberships (`/master/memberships`)

Tabel anak (`catalog_prices`, `treatment_ingredients`, `package_benefits`, `package_benefit_items`, `membership_benefits`, `membership_benefit_items`) dan seluruh `logs.*` tidak tampil di sidebar, tetapi API, tipe, dan route tetap tersedia untuk deep link.

### 5.2 Halaman Daftar

- **Products:** daftar gabungan goods + ingredients, pill `Semua` / `Produk Jual (Goods)` / `Bahan Baku (Ingredients)` / `Pre-Order Only`, badge `PO • {n} Hari`, kolom harga regular + `Floor: Rp ...` + badge `{n} cabang`, pagination klien 10 baris.
- **Treatments:** badge `BOM v{n}` dan `{duration_minutes} mnt`.
- **Packages & Memberships:** harga regular, floor price, jumlah siklus/validity, status, dan rollover.

### 5.3 Workspace 4 Tab

Setiap entitas induk memakai workspace penuh dengan tab:

1. **General & Rules** — aturan entity-specific (pre-order, durasi/validitas, shareable, siklus/rollover/grace).
2. **Pricing & Floor Price** — baris global (`outlet_id = null`) lebih dulu, tambah override outlet, field currency/tax/regular/bottom/effective/change_reason, validasi `bottom_price <= regular_price`.
3. **Builder bersarang** — BOM treatment, shared quota pool paket (3 level), cycle builder membership.
4. **Audit History** — timeline diff dari `logs.*` (timestamp, user, action, old → new, change_reason).

### 5.4 Komponen Baru

`frontend/src/modules/catalog/` berisi 17 file:

- Halaman: `ProductListPage`, `ProductWorkspace`, `IngredientWorkspace`, `TreatmentListPage`, `TreatmentWorkspace`, `PackageListPage`, `PackageWorkspace`, `MembershipListPage`, `MembershipWorkspace`.
- Builder: `PriceMatrixTab`, `BomBuilderTab`, `QuotaPoolBuilder`, `AuditTimeline`.
- Shared: `ui.tsx`, `hooks.ts`, `format.ts`, `index.ts`.

Semua memakai token Tailwind yang ada, `lucide-react`, dan `PermissionGuard` pada aksi mutasi.

---

## 6. Bukti Audit

- Trigger `trg_catalog_prices_history` menulis ke `logs.catalog_price_histories` untuk setiap perubahan harga/status yang relevan.
- Trigger `trg_treatment_ingredients_history` menulis ke `logs.treatment_ingredient_histories` **dan** menaikkan `master.treatments.bom_version`.
- Handler `catalogprice` dan `treatmentingredient` mengisi `updated_by_user_id` dari JWT context, sehingga `changed_by_user_id` terisi dan UI menampilkan nama user.
- UI `AuditTimeline` membaca kedua tabel log melalui modul `logs/*` dan menampilkan diff nilai lama → baru.

---

## 7. Keputusan atas Ambiguitas PRD

| Ambiguitas | Keputusan |
| --- | --- |
| PRD menyebut `master.users(id)` untuk `updated_by_user_id` / `changed_by_user_id`. | Dipetakan ke `iam.users(id)` bertipe UUID; PK `master.*` tetap `INT`. |
| `logs.treatment_ingredient_histories.ingredient_id` tertulis `NOT NULL` namun FK `ON DELETE SET NULL`. | Dibuat **nullable** agar konsisten dengan perilaku `ON DELETE SET NULL`. |
| `master.units` & `unit_conversions` sudah pernah di-rollback pada draft sebelumnya. | Dibuat ulang di migrasi Sprint 1.3. |
| `singularize("packages")` menghasilkan nama package Go tidak valid. | Modul digenerate sebagai `packagecatalog`, resource/permission tetap `package`. |
| PRD sidebar mencantumkan seluruh tabel anak & log. | Override UI/UX: sidebar hanya 5 entitas induk; tabel anak/log disembunyikan namun route tetap ada. |
| `catalog_prices` filter tidak memiliki `item_type`. | UI memfilter per FK parent (`product_id`, `treatment_id`, dst.) dan menghitung override outlet dari data harga aktif. |
| Aktor audit tidak diisi generator. | Handler `catalogprice` & `treatmentingredient` di-patch untuk stamping UUID dari `iam.GetAuthContext`. |

---

## 8. Verifikasi Akhir

```bash
cd backend && go build ./... && go vet ./...          # BUILD_OK, VET_OK
cd frontend && npm run lint && npm run build          # EXIT 0, EXIT 0
git push origin feat/sprint-1.3-master-catalog        # up to date
```

Tidak ada file `.env`, kredensial, atau data uji yang di-commit.
