# Modul Inventory Sprint 3.1 — Arsitektur & Panduan Operasional

Dokumen ini merangkum implementasi **Sprint 3.1**: fondasi modul `inventory` multi-cabang (saldo stok, batch/FEFO, kartu stok, audit) serta penyempurnaan **Master Catalog BOM** (`products.is_sellable`, formula racikan berversi, BOM treatment dual-item).

> **Ruang lingkup:** Sprint 3.1 selesai. Transfer antar-cabang, stock opname, valuasi/landed cost, reservasi, nomor seri, dan delta sync offline termasuk **Sprint 3.2**.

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
| E2E | `frontend/e2e/inventory-module.spec.ts` | Selesai |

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
```

### Aturan kunci

1. **Hybrid ID:** `inventory.*` memakai `UUID`; `master.products`, `master.ingredients`, `master.treatments`, `master.outlets`, `master.units`, `master.vendors` memakai `INT`; `inventory.inventory_audit_logs` memakai `BIGINT IDENTITY`.
2. **Dual catalog reference:** setiap baris stok/batch/mutasi memakai `item_type ('PRODUCT' | 'INGREDIENT')` dengan FK saling eksklusif (`CHECK`).
3. **Batch unik parsial:** `UNIQUE (product_id, batch_number) WHERE product_id IS NOT NULL` dan padanannya untuk ingredient. Upsert wajib menyertakan klausa `WHERE ... IS NOT NULL`.
4. **Saldo tidak boleh negatif:** `batch_stocks.quantity >= 0`; pengurangan batch memakai `UPDATE ... quantity + delta`, bukan upsert.
5. **Idempotensi mutasi:** `stock_movements.idempotency_key` unik. Replay dengan kunci sama mengembalikan mutasi yang sudah ada tanpa menggandakan stok.
6. **Audit satu transaksi:** perubahan saldo, batch, mutasi, dan audit ditulis dalam satu `DBTX`; gagal audit = rollback.
7. **FEFO di Go:** urutan `expiry_date ASC NULLS LAST, created_at ASC`, dijalankan service layer — bukan trigger/procedure.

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

Semua endpoint memerlukan `Authorization: Bearer <token>`; endpoint inventory memakai `X-Outlet-ID` untuk konteks cabang. Mutasi POST/PUT/PATCH dari frontend otomatis mengirim `X-Idempotency-Key`.

---

## 5. Antarmuka Pengguna

| Rute | Isi |
| --- | --- |
| `/inventory/stocks` | KPI saldo/menipis/batch kritis, filter cabang & jenis, pencarian, modal **Catat Saldo Awal** |
| `/inventory/batches` | Radar kedaluwarsa, sisa per batch, filter status, karantina/aktivasi |
| `/inventory/movements` | Ledger mutasi expandable, dialog **Catat Mutasi**, kartu **Simulasi Alokasi FEFO** |
| `/inventory/audit-logs` | Audit Bahasa Indonesia dengan perbandingan **Sebelum → Sesudah** |
| `/master/products` | Pill filter Semua, Goods, Bahan Baku, **Produk Racikan (RECIPE)**, **Dapat Dijual**, **Tidak Dijual**, Pre-Order |
| `/master/products/:id` | Tab **Prescription / Recipes (BOM)** + riwayat versi, toggle **Dapat Dijual**, tipe produk `RECIPE` |
| `/master/treatments/:id` | Tab **Formularium (BOM)** dengan pemilih jenis item **Bahan Baku / Produk** |

Prinsip UI: Bahasa Indonesia baku, tanpa `_`, tanpa UUID mentah, tanpa dump JSON, nominal Rupiah, tanggal Indonesia, dan badge status.

---

## 6. RBAC

| Role | Akses |
| --- | --- |
| `INVENTORY_MGR` | Seluruh permission `inventory:*` + baca/tulis produk, bahan, treatment, satuan, outlet |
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

---

## 8. Cakupan E2E

`frontend/e2e/inventory-module.spec.ts` (7 skenario, login `inventory.manager`):

1. Grup navigasi Inventory + 4 halaman workspace tanpa respons API gagal.
2. Filter Produk Racikan dan Tidak Dijual + badge `Formula v2`.
3. Simpan formula baru dengan alasan wajib → versi naik + riwayat bertambah.
4. BOM treatment menampilkan baris bahan baku dan produk.
5. Simulasi FEFO memilih batch kedaluwarsa terdekat, lalu mutasi OUT benar-benar memotong batch tersebut (diverifikasi ke DB).
6. Karantina dan aktivasi ulang batch tersimpan.
7. Audit inventory menampilkan perbandingan manusiawi tanpa JSON/UUID mentah.

Fixture produk uji dan seluruh baris turunannya dihapus di `afterAll`; data seed tetap utuh.

---

## 9. Panduan Singkat Operator

1. **Mencatat saldo awal:** buka *Inventory → Saldo Stok*, klik **Catat Saldo Awal**, pilih cabang dan item, isi kuantitas, nomor batch, dan tanggal kedaluwarsa. Simpan.
2. **Melihat stok menipis:** gunakan tombol **Stok Menipis** atau kartu KPI; batas minimum diambil dari `reorder_point`/`min_stock_alert`.
3. **Menangani batch kedaluwarsa:** buka *Batch & Kedaluwarsa*, filter status **Kritis**, lalu **Karantina** batch yang tidak layak. Aktifkan kembali bila hasil verifikasi layak.
4. **Mengeluarkan stok:** buka *Kartu Stok & Mutasi*, klik **Catat Mutasi**, pilih jenis (mis. Penjualan), arah keluar, item, dan kuantitas. Batch dipotong otomatis FEFO.
5. **Menelusuri riwayat:** gunakan *Audit Inventory* atau tab **Audit History** pada produk/treatment. Semua nilai ditampilkan dalam Bahasa Indonesia.
6. **Menyusun racikan:** di halaman produk bertipe `RECIPE`, buka tab **Prescription / Recipes (BOM)**, tambah bahan, isi takaran/wastage, lalu simpan dengan alasan perubahan.

---

## 10. Lanjutan Sprint 3.2

- Transfer stok antar-cabang + pelacakan in-transit.
- Stock opname & berita acara penyesuaian.
- Valuasi FIFO/Moving Average & landed cost.
- Reservasi stok + auto-release.
- Nomor seri garansi & delta sync offline idempoten.

Lihat `docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md` untuk DDL dan kriteria penerimaan Sprint 3.2.
