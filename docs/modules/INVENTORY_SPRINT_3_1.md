# Modul Inventory Sprint 3.1 — Arsitektur & Panduan Operasional

Dokumen ini merangkum implementasi **Sprint 3.1**, penyempurnaan **Sprint 3.1.1**, dan patch UX **Sprint 3.1.2**: fondasi modul `inventory` multi-cabang (saldo stok, batch/FEFO, kartu stok, audit), **Master Catalog BOM** (`products.is_sellable`, formula racikan berversi, BOM treatment dual-item), serta **multi-satuan (UoM)**, AJAX item picker, ekspansi lot stok, mode konsolidasi nasional, standarisasi grid filter, status stok tunggal berbasis prioritas urgensi, filter urgensi kedaluwarsa, dan sorting server-side seluruh kolom saldo stok.

> **Ruang lingkup:** Sprint 3.1, 3.1.1, dan 3.1.2 selesai. Transfer antar-cabang, stock opname, valuasi/landed cost, reservasi, nomor seri, dan delta sync offline termasuk **Sprint 3.2**.

---

## 1. Peta Implementasi

| Lapisan | Lokasi | Status |
| --- | --- | --- |
| Migrasi | `backend/migrations/20261209120000_sprint_3_1_inventory_module.{up,down}.sql` | Selesai |
| Seed idempoten | `backend/seeds/inventory_sprint_3_1_seed.sql` | Selesai |
| Backend inventory | `backend/internal/modules/inventory/{domain,repository,service,handler}` | Selesai |
| Backend resep produk | `backend/internal/modules/master/product/{recipe.go,dto.go,service.go,handler.go}` | Selesai |
| Backend BOM treatment | `backend/internal/modules/master/treatmentingredient/*` | Selesai |
| Frontend inventory | `frontend/src/modules/inventory/*` | Selesai |
| Frontend resep produk | `frontend/src/modules/catalog/ProductRecipeTab.tsx` | Selesai |
| Frontend BOM treatment | `frontend/src/modules/catalog/BomBuilderTab.tsx` | Selesai |
| Migrasi multi-UoM | `backend/migrations/20261210120000_sprint_3_1_1_item_unit_conversions.{up,down}.sql` + `20261210121000_sprint_3_1_1_item_uom_audit.{up,down}.sql` | Selesai |
| Backend konversi satuan | `backend/internal/modules/master/uomconv/*` | Selesai |
| Frontend konversi satuan | `frontend/src/modules/catalog/{ItemUnitConversionTab.tsx,uomApi.ts}` | Selesai |
| Frontend picker & multi-satuan | `frontend/src/modules/inventory/{ItemPicker.tsx,UnitInput.tsx}` | Selesai |
| E2E | `frontend/e2e/inventory-module.spec.ts` (12 skenario) | Selesai |

**Catatan DDL:** PRD menyebut 19 tabel, sedangkan schema aktual Sprint 3.1 berisi **17 tabel** `inventory.*`. Selisih ini disengaja: beberapa tabel Sprint 3.2 (mis. kebutuhan turunan transfer/valuasi) belum dibuat.

---

## 2. Model Data Inti

```mermaid
erDiagram
    master_products ||--o{ product_recipe_items : "formula"
    master_ingredients ||--o{ product_recipe_items : "bahan"
    master_products ||--o{ product_recipe_histories : "riwayat versi"
    master_products ||--o{ item_batches : "batch produk"
    master_ingredients ||--o{ item_batches : "batch bahan"
    item_batches ||--o{ batch_stocks : "saldo per cabang"
    master_outlets ||--o{ batch_stocks : "cabang"
    master_products ||--o{ product_stocks : "saldo produk"
    master_ingredients ||--o{ product_stocks : "saldo bahan"
    stock_movements ||--o{ stock_movement_details : "rincian"
    item_batches ||--o{ stock_movement_details : "batch terpakai"
    stock_movements ||--o{ stock_deltas : "delta sinkronisasi"
    stock_movements ||--o{ inventory_audit_logs : "audit"
    master_treatments ||--o{ treatment_ingredients : "BOM"
    master_ingredients ||--o{ treatment_ingredients : "item bahan"
    master_products ||--o{ treatment_ingredients : "item produk"
    master_products ||--o{ item_unit_conversions : "kemasan"
    master_ingredients ||--o{ item_unit_conversions : "kemasan"
    master_units ||--o{ item_unit_conversions : "satuan asal/tujuan"
```

### Aturan kunci

1. **Hybrid ID:** `inventory.*` memakai `UUID`; `master.products`, `master.ingredients`, `master.treatments`, `master.outlets`, `master.units`, `master.vendors` memakai `INT`; `inventory.inventory_audit_logs` memakai `BIGINT IDENTITY`.
2. **Dual catalog reference:** setiap baris stok/batch/mutasi memakai `item_type ('PRODUCT' | 'INGREDIENT')` dengan FK saling eksklusif (`CHECK`).
3. **Batch unik parsial:** `UNIQUE (product_id, batch_number) WHERE product_id IS NOT NULL` dan padanannya untuk ingredient. Upsert wajib menyertakan klausa `WHERE ... IS NOT NULL`.
4. **Saldo tidak boleh negatif:** `batch_stocks.quantity >= 0`; pengurangan batch memakai `UPDATE ... quantity + delta`, bukan upsert.
5. **Idempotensi mutasi:** `stock_movements.idempotency_key` unik. Replay dengan kunci sama mengembalikan mutasi yang sudah ada tanpa menggandakan stok.
6. **Audit satu transaksi:** perubahan saldo, batch, mutasi, dan audit ditulis dalam satu `DBTX`; gagal audit = rollback.
7. **FEFO di Go:** urutan `expiry_date ASC NULLS LAST, created_at ASC`, dijalankan service layer — bukan trigger/procedure.
8. **Satu satuan dasar per item (Sprint 3.1.1):** `master.products.unit_id` / `master.ingredients.unit_id` adalah satuan dasar stok yang tidak dapat diubah dari UI konversi. Tabel `master.item_unit_conversions` hanya menyimpan rasio kemasan (`from_unit_id → to_unit_id = satuan dasar`, `conversion_factor NUMERIC(18,4)`); `to_unit_id` selalu dikunci server-side. Satu kemasan aktif per item dijaga partial unique index, dan audit `ITEM_UOM` menyimpan kode/nama satuan agar UI tidak menampilkan FK mentah.
9. **Nilai turunan stok:** `inventory.product_stocks.available_quantity` adalah generated column (`quantity - reserved_quantity`); jangan pernah meng-UPDATE kolom tersebut secara langsung.

---

## 3. Alur Bisnis Utama

### 3.1 Saldo Awal

```mermaid
sequenceDiagram
    actor Operator
    participant UI as Halaman Saldo Stok
    participant API as Inventory Service
    participant DB as PostgreSQL
    Operator->>UI: Isi cabang, item, qty, batch, kedaluwarsa
    UI->>API: POST /inventory/stocks/opening-balance
    API->>DB: BEGIN
    API->>DB: INSERT item_batches + batch_stocks
    API->>DB: UPSERT product_stocks (qty +)
    API->>DB: INSERT stock_movements (ADJUSTMENT / OPENING_BALANCE)
    API->>DB: INSERT stock_movement_details + stock_deltas
    API->>DB: INSERT inventory_audit_logs (ITEM_BATCH CREATED)
    API->>DB: COMMIT
    API-->>UI: Mutasi saldo awal
    UI-->>Operator: Tabel saldo & KPI diperbarui
```

### 3.2 Mutasi Keluar FEFO

```mermaid
sequenceDiagram
    actor Operator
    participant UI as Kartu Stok & Mutasi
    participant API as Inventory Service
    participant DB as PostgreSQL
    Operator->>UI: Catat mutasi SALE / OUT
    UI->>API: POST /inventory/movements (X-Idempotency-Key)
    API->>DB: BEGIN + cek idempotency_key
    API->>DB: Lock batch aktif (FEFO) FOR UPDATE
    API->>DB: Kurangi batch_stocks & product_stocks
    API->>DB: INSERT movement, details per batch, deltas
    API->>DB: INSERT audit POSTED
    API->>DB: COMMIT
    API-->>UI: Mutasi tersimpan
    Note over UI,API: Simulasi FEFO memakai POST /inventory/fefo/preview tanpa mengubah saldo.
```

### 3.3 Formula Racikan Berversi

```mermaid
stateDiagram-v2
    [*] --> Draft
    Draft --> Versi1: Simpan formula pertama
    Versi1 --> Versi2: Ubah takaran/bahan + alasan
    Versi2 --> Versi3: Perubahan berikutnya
    Versi1 --> Riwayat: logs.product_recipe_histories
    Versi2 --> Riwayat: append-only
    Versi3 --> Riwayat: append-only
```

Setiap penyimpanan formula:
- menaikkan `master.products.recipe_version`,
- mengganti baris `master.product_recipe_items`,
- menulis snapshot `old_items`/`new_items` ke `logs.product_recipe_histories`.

---

## 4. API

| Method | Endpoint | Permission | Fungsi |
| --- | --- | --- | --- |
| GET | `/api/v1/inventory/options` | `inventory:stock:read` | Opsi cabang, produk, bahan |
| GET | `/api/v1/inventory/stocks` | `inventory:stock:read` | Daftar saldo stok + filter |
| POST | `/api/v1/inventory/stocks/opening-balance` | `inventory:stock:adjust` | Saldo awal atomik |
| GET | `/api/v1/inventory/batches` | `inventory:batch:read` | Batch + status kedaluwarsa |
| POST | `/api/v1/inventory/batches/:id/quarantine` | `inventory:batch:manage` | Karantina / aktifkan batch |
| GET | `/api/v1/inventory/movements` | `inventory:movement:read` | Buku besar mutasi |
| POST | `/api/v1/inventory/movements` | `inventory:movement:create` | Mutasi manual IN/OUT |
| POST | `/api/v1/inventory/fefo/preview` | `inventory:movement:read` | Simulasi alokasi FEFO |
| GET | `/api/v1/inventory/audit-logs` | `inventory:audit:read` | Audit inventory |
| GET | `/api/v1/master/products/:id/recipe` | `master:product:read` | Formula racikan aktif |
| PUT | `/api/v1/master/products/:id/recipe` | `master:product:update` | Simpan versi formula |
| GET | `/api/v1/master/products/:id/recipe/history` | `master:product:read` | Riwayat formula |
| GET | `/api/v1/inventory/items/search` | `inventory:stock:read` | Pencarian AJAX item + satuan dasar & konversi |
| PATCH | `/api/v1/inventory/stocks/:id/reorder-point` | `inventory:stock:adjust` | Ubah batas minimum + audit atomik |
| GET | `/api/v1/master/products/:id/unit-conversions` | `master:product:read` | Daftar konversi satuan produk |
| POST | `/api/v1/master/products/:id/unit-conversions` | `master:product:update` | Tambah/perbarui rasio kemasan produk |
| DELETE | `/api/v1/master/products/:id/unit-conversions/:conversionId` | `master:product:update` | Nonaktifkan konversi produk |
| GET | `/api/v1/master/ingredients/:id/unit-conversions` | `master:ingredient:read` | Daftar konversi satuan bahan |
| POST | `/api/v1/master/ingredients/:id/unit-conversions` | `master:ingredient:update` | Tambah/perbarui rasio kemasan bahan |
| DELETE | `/api/v1/master/ingredients/:id/unit-conversions/:conversionId` | `master:ingredient:update` | Nonaktifkan konversi bahan |

Semua endpoint memerlukan `Authorization: Bearer <token>`; endpoint inventory memakai `X-Outlet-ID` untuk konteks cabang. Mutasi POST/PUT/PATCH dari frontend otomatis mengirim `X-Idempotency-Key`. Payload saldo awal dan mutasi menerima `input_unit_id`; backend mengalikan kuantitas dengan `conversion_factor` dan membagi harga satuan agar tersimpan dalam satuan dasar. `GET /inventory/stocks?consolidated=true` mengembalikan baris agregat dengan `outlet_breakdowns[]`, sedangkan tanpa flag tersebut setiap baris menyertakan `batches[]` untuk ekspansi lot FEFO.

### 4.1 Kontrak `GET /api/v1/inventory/stocks` (Sprint 3.1.2)

Setiap baris (per cabang maupun konsolidasi) membawa satu status paling urgent, bukan kumpulan badge:

| `status_priority` | `status_code` | `status_label` | Kondisi (dievaluasi berurutan) |
| --- | --- | --- | --- |
| 1 | `OUT_OF_STOCK` | Stok Habis | `available_quantity <= 0` atau `quantity <= 0` |
| 2 | `HAS_EXPIRED` | Ada Batch Kedaluwarsa | ada batch aktif `expiry_date < CURRENT_DATE` |
| 3 | `CRITICAL_EXPIRY` | Batch Kritis ED | ada batch aktif `expiry_date` dalam 0–30 hari |
| 4 | `LOW_STOCK` | Stok Menipis | `reorder_point > 0` dan `available_quantity <= reorder_point` |
| 5 | `NEAR_EXPIRY` | Mendekati ED | ada batch aktif `expiry_date` dalam 31–90 hari |
| 6 | `SAFE` | Aman | tidak memenuhi kondisi di atas |

`secondary_status_note` (opsional) mengirim catatan tambahan seperti `"Stok juga di bawah batas minimum"` untuk tooltip badge tanpa menambah badge kedua.

Parameter query tambahan:

- `expiry_urgency` — `EXPIRED`, `CRITICAL_30`, `WARNING_60` (31–60 hari), `NOTICE_90` (61–90 hari), atau `SAFE_OR_NONE` (semua batch aktif berakhir > 90 hari atau tanpa tanggal ED). Nilai tidak dikenal diabaikan.
- `sort_by` + `sort_dir` — whitelist ketat di Go: `item_name`, `item_type`, `outlet_name`, `quantity`, `available_quantity`, `reorder_point`, `nearest_expiry_date`, `batch_count`, `status_priority`. Kolom tanggal selalu memakai `NULLS LAST` pada kedua arah.
- Tanpa `sort_by`, urutan default `status_priority ASC, nearest_expiry ASC NULLS LAST, item_name ASC`.

---

## 5. Antarmuka Pengguna

| Rute | Isi |
| --- | --- |
| `/inventory/stocks` | KPI saldo/menipis/batch kritis, grid filter 12-kolom (termasuk **Urgensi Kedaluwarsa** dan **Reset Filter**), tombol **2 Batch Aktif** dengan ekspansi lot FEFO, satu badge status urgensi tertinggi dengan tooltip catatan sekunder, header kolom sortable ASC → DESC → default pada seluruh kolom, Saldo/Tersedia bersatuan, aksi baris **Batas Minimum / Kartu Stok / Catat Mutasi**, mode **Semua Cabang (Konsolidasi)** dengan sebaran per cabang, modal **Catat Saldo Awal** ber-picker AJAX dan multi-satuan |
| `/inventory/batches` | Radar kedaluwarsa, sisa per batch, filter 12-kolom termasuk item tertentu, karantina/aktivasi |
| `/inventory/movements` | Ledger mutasi expandable, filter 12-kolom, dialog **Catat Mutasi** multi-baris ber-picker AJAX/multi-satuan, kartu **Simulasi Alokasi FEFO** |
| `/inventory/audit-logs` | Audit Bahasa Indonesia dengan perbandingan **Sebelum → Sesudah**, filter 12-kolom, entitas **Konversi Satuan** |
| `/master/products` | Pill filter Semua, Goods, Bahan Baku, **Produk Racikan (RECIPE)**, **Dapat Dijual**, **Tidak Dijual**, Pre-Order |
| `/master/products/:id` | Tab **Prescription / Recipes (BOM)** + riwayat versi, tab **Konversi Satuan**, toggle **Dapat Dijual**, tipe produk `RECIPE` |
| `/master/ingredients/:id` | Tab **Identitas & Kontrol** dan **Konversi Satuan** (rasio kemasan ke satuan dasar) |
| `/master/treatments/:id` | Tab **Formularium (BOM)** dengan pemilih jenis item **Bahan Baku / Produk** |

Prinsip UI: Bahasa Indonesia baku, tanpa `_`, tanpa UUID mentah, tanpa dump JSON, nominal Rupiah, tanggal Indonesia, dan badge status. Picker item memakai debounce 320ms, menampilkan SKU, nama, badge jenis item, satuan dasar, serta saldo cabang; navigasi keyboard (Arrow/Enter/Escape), indikator loading, empty state, dan tombol kosongkan pilihan tersedia.

---

## 6. RBAC

| Role | Akses |
| --- | --- |
| `INVENTORY_MGR` | Seluruh permission `inventory:*` + baca/tulis produk & bahan (termasuk konversi satuan), treatment, satuan, outlet |
| `HO_MANAGER` | Akses penuh inventory (lintas cabang) |
| `BRANCH_MGR` | Operasional cabang: baca stok/batch/mutasi, penyesuaian & karantina |

Akun uji seed: `inventory.manager` / `Glory@2026` (karyawan `EMP-2026-901`, home outlet 14 — Glory Clinic Pusat Sudirman).

---

## 7. Seed & Verifikasi

```bash
# Terapkan seed (idempoten)
docker exec -i erp_postgres psql -U erp_user -d erp_db -v ON_ERROR_STOP=1 \
  < backend/seeds/inventory_sprint_3_1_seed.sql

# Gate backend
cd backend && go build ./... && go vet ./...
DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" \
  go test -v ./internal/modules/...

# Gate frontend
cd frontend && npm run -s build

# E2E (stack docker harus aktif di :8080 dan :5173)
cd frontend && npx playwright test e2e/inventory-module.spec.ts
```

Data seed utama:
- 3 produk `RECIPE` (`RC-SERUM-VITA`, `RC-ACNE-CREAM`, `RC-SUNSCREEN`) dengan formula versi 2 dan riwayat.
- 2 treatment BOM campuran (`TRT-HYDRA-FACIAL`, `TRT-MESO-BRIGHT`).
- 15 item saldo awal / 16 gerakan stok di outlet 14, termasuk dua batch `RC-SERUM-VITA` untuk uji FEFO.
- Konversi satuan idempoten: `1 Box = 10 Vial` (`ING-FILLER-HA`, `ING-BOTOX-100`) dan `1 Botol = 30 ml` (`ING-NACL-100`), plus permission `master:ingredient:update` untuk role `INVENTORY_MGR`.

---

## 8. Cakupan E2E

`frontend/e2e/inventory-module.spec.ts` (12 skenario, login `inventory.manager`):

1. Grup navigasi Inventory + 4 halaman workspace tanpa respons API gagal.
2. Filter Produk Racikan dan Tidak Dijual + badge `Formula v2`.
3. Simpan formula baru dengan alasan wajib → versi naik + riwayat bertambah.
4. BOM treatment menampilkan baris bahan baku dan produk.
5. Ekspansi `2 Batch Aktif` pada `ING-FILLER-HA`, satu badge status `Batch Kritis ED`, saldo bersatuan `18 VIAL`, prioritas FEFO `#1/#2`, edit batas minimum per baris, dan mode konsolidasi **Semua Cabang** dengan sebaran outlet.
6. Kolom Status hanya merender tepat satu badge per baris, filter **Urgensi Kedaluwarsa** menyaring baris sesuai jendela batch (`EXPIRED`, `CRITICAL_30`, `SAFE_OR_NONE`), dan klik header **Saldo / Kedaluwarsa Terdekat / Status** mengubah urutan `ASC` → `DESC` → default tanpa error API (tanggal tanpa ED selalu di bawah).
7. Tab **Konversi Satuan** bahan: nonaktifkan lalu tambah ulang `1 Box = 10 Vial`, kemudian catat saldo awal `1 Box` lewat AJAX picker dan verifikasi batch tersimpan `10 VIAL` serta saldo naik menjadi `28 VIAL`.
8. Grid filter 12-kolom seragam di 4 halaman inventory, tanpa error konsol, UUID mentah, atau label ber-underscore.
9. Simulasi FEFO memilih batch kedaluwarsa terdekat, lalu mutasi OUT benar-benar memotong batch tersebut (diverifikasi ke DB).
10. Karantina dan aktivasi ulang batch tersimpan.
11. Audit inventory menampilkan perbandingan manusiawi tanpa JSON/UUID mentah.
12. Audit entitas **Konversi Satuan** menampilkan nama satuan & rasio, bukan `from_unit_id`/`to_unit_id`.

Fixture produk uji, batch saldo awal tambahan, dan seluruh baris turunannya dihapus di `afterAll`; data seed (termasuk tanggal kedaluwarsa & batas minimum `ING-FILLER-HA`) dipulihkan ke kondisi semula.

---

## 9. Panduan Singkat Operator

1. **Mencatat saldo awal:** buka *Inventory → Saldo Stok*, klik **Catat Saldo Awal**, pilih cabang, cari item lewat kolom pencarian (bukan dropdown panjang), pilih **Satuan Input** (mis. `Box`), isi kuantitas, nomor batch, dan tanggal kedaluwarsa. Pratinjau konversi menampilkan hasil dalam satuan dasar sebelum disimpan.
2. **Melihat stok menipis:** gunakan tombol **Stok Menipis** atau kartu KPI; batas minimum diambil dari `reorder_point`/`min_stock_alert`. Badge **Status** menampilkan kondisi paling urgent saja; arahkan kursor ke badge untuk melihat catatan tambahan (mis. stok juga di bawah batas minimum).
3. **Menangani batch kedaluwarsa:** buka *Batch & Kedaluwarsa*, filter status **Kritis**, lalu **Karantina** batch yang tidak layak. Aktifkan kembali bila hasil verifikasi layak. Di *Saldo Stok*, gunakan dropdown **Urgensi Kedaluwarsa** untuk menyaring item dengan batch kedaluwarsa/kritis/perhatian, lalu klik header kolom untuk mengurutkan ASC/DESC.
4. **Mengeluarkan stok:** buka *Kartu Stok & Mutasi*, klik **Catat Mutasi**, pilih jenis (mis. Penjualan), arah keluar, item, dan kuantitas. Batch dipotong otomatis FEFO.
5. **Menelusuri riwayat:** gunakan *Audit Inventory* atau tab **Audit History** pada produk/treatment. Semua nilai ditampilkan dalam Bahasa Indonesia.
6. **Menyusun racikan:** di halaman produk bertipe `RECIPE`, buka tab **Prescription / Recipes (BOM)**, tambah bahan, isi takaran/wastage, lalu simpan dengan alasan perubahan.
7. **Mengelola kemasan multi-satuan:** buka detail produk/bahan, tab **Konversi Satuan**, tambahkan rasio (mis. `1 Box = 10 Vial`) dan tandai default pembelian/penjualan. Nonaktifkan rasio lama dengan alasan; riwayat tersimpan di audit.
8. **Menelusuri sebaran lot:** di *Saldo Stok*, klik tombol **X Batch Aktif** untuk melihat nomor batch, sisa, prioritas FEFO, dan status kedaluwarsa. Pilih **Semua Cabang** untuk mode konsolidasi dan ekspansi sebaran per outlet.

---

## 10. Lanjutan Sprint 3.2

- Transfer stok antar-cabang + pelacakan in-transit.
- Stock opname & berita acara penyesuaian.
- Valuasi FIFO/Moving Average & landed cost.
- Reservasi stok + auto-release.
- Nomor seri garansi & delta sync offline idempoten.

Lihat `docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md` untuk DDL dan kriteria penerimaan Sprint 3.2.
