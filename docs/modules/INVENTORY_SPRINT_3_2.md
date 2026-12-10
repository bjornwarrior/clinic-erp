# Modul Inventory Sprint 3.2 — Transfer Antar-Cabang, Stock Opname, Valuasi HPP, Reservasi Stok & Nomor Seri

Dokumen ini merangkum implementasi **Sprint 3.2** pada modul `inventory`: **Real Available-to-Promise (ATP)** dan mesin reservasi, **transfer antar-cabang** lengkap dengan status *in-transit* dan barang rusak, **stock opname** + berita acara penyesuaian, **valuasi FIFO / Moving Average** dengan **landed cost**, **nomor seri & garansi**, serta **idempotent offline delta sync**.

> **Status:** Sprint 3.2 **SELESAI ✅** — seluruh gate `go build`, `go vet`, `go test`, `npm run -s build`, dan **17 skenario Playwright** lulus. Referensi requirement: `docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`.

---

## 1. Peta Implementasi

| Lapisan | Lokasi | Status |
| --- | --- | --- |
| Migrasi | `backend/migrations/20261210130000_sprint_3_2_inventory_ops.{up,down}.sql` | Selesai |
| Seed idempoten | `backend/seeds/inventory_sprint_3_2_seed.sql` | Selesai |
| Domain DTO | `backend/internal/modules/inventory/domain/sprint32.go` | Selesai |
| Repository | `backend/internal/modules/inventory/repository/sprint32_repository.go`, `sprint32_extra_repository.go` | Selesai |
| Service reservasi & transfer | `backend/internal/modules/inventory/service/sprint32_service.go` | Selesai |
| Service opname, valuasi, serial, sync | `backend/internal/modules/inventory/service/sprint32_ops_service.go` | Selesai |
| Handler & route | `backend/internal/modules/inventory/handler/sprint32_handler.go`, `routes.go` | Selesai |
| Background worker | `backend/cmd/api/main.go` (ticker auto-release 5 menit) | Selesai |
| Integration test | `backend/internal/modules/inventory/service/sprint32_integration_test.go` | Selesai |
| Frontend tipe & API | `frontend/src/modules/inventory/{types.ts,api.ts,format.ts}` | Selesai |
| Frontend saldo stok (Real ATP) | `frontend/src/modules/inventory/InventoryStocksPage.tsx` | Selesai |
| Frontend transfer | `frontend/src/modules/inventory/InventoryTransfersPage.tsx` | Selesai |
| Frontend opname | `frontend/src/modules/inventory/InventoryOpnamePage.tsx` | Selesai |
| Frontend valuasi | `frontend/src/modules/inventory/InventoryValuationPage.tsx` | Selesai |
| Frontend nomor seri | `frontend/src/modules/inventory/InventoryBatchesPage.tsx` (tab baru) | Selesai |
| E2E | `frontend/e2e/inventory-module.spec.ts` (17 skenario) | Selesai |

---

## 2. Model Data Sprint 3.2

Seluruh FK ke `master.*` (`products`, `ingredients`, `outlets`, `units`, `couriers`, `vendors`) bertipe **`INT`**; seluruh ID transaksi `inventory.*` bertipe **`UUID`**; tabel audit memakai **`BIGINT IDENTITY`**.

```mermaid
erDiagram
    master_ingredients ||--o{ stock_reservations : "kunci stok bahan"
    master_products ||--o{ stock_reservations : "kunci stok produk"
    item_batches ||--o{ stock_reservations : "batch terkunci"

    master_outlets ||--o{ stock_transfers : "cabang asal"
    master_outlets ||--o{ stock_transfers : "cabang tujuan"
    stock_transfers ||--o{ stock_transfer_items : "baris transfer"
    stock_transfers ||--o{ stock_transfer_shipments : "pengiriman"
    master_couriers ||--o{ stock_transfer_shipments : "kurir"

    master_outlets ||--o{ stock_counts : "sesi opname"
    stock_counts ||--o{ stock_count_items : "baris hitung"
    stock_counts ||--o{ stock_adjustments : "berita acara"
    stock_adjustments ||--o{ stock_adjustment_items : "baris penyesuaian"

    item_batches ||--o{ valuation_layers : "lapisan HPP"
    item_batches ||--o{ cost_adjustments : "landed cost"

    master_products ||--o{ item_serial_numbers : "nomor seri"
    item_batches ||--o{ item_serial_numbers : "batch perangkat"
```

### Kolom penting

| Tabel | Kolom kunci | Catatan |
| --- | --- | --- |
| `product_stocks` | `quantity`, `reserved_quantity`, `available_quantity` (generated) | `available_quantity` **tidak boleh** di-`UPDATE`; Real ATP dihitung di service. |
| `stock_reservations` | `reference_number`, `expires_at`, `status`, `source_type` | `ACTIVE` → `RELEASED`/`EXPIRED`; auto-release oleh ticker. |
| `stock_transfers` | `status` (`DRAFT`/`REQUESTED`/`APPROVED`/`IN_TRANSIT`/`PARTIALLY_RECEIVED`/`COMPLETED`/`REJECTED`/`CANCELLED`) | Reservasi sumber dibuat saat `APPROVED` (48 jam). |
| `stock_count_items` | `system_qty` (frozen), `physical_qty`, `variance_qty` & `variance_value` (generated) | Jangan pernah menulis kolom *generated*. |
| `valuation_layers` | `quantity_remaining`, `unit_cost`, `valuation_method` | FIFO & Moving Average dihitung di Go. |
| `item_serial_numbers` | `serial_number`, `status`, `warranty_start/end` | Status: `IN_STOCK`, `RESERVED`, `IN_TRANSIT`, `SOLD`, `RETURNED`, `SCRAPPED`. |

---

## 3. Real ATP & Siklus Reservasi

**Real ATP** = `quantity − reserved_quantity − unavailable_batch_qty`, dengan `unavailable_batch_qty` = saldo batch **karantina / kedaluwarsa**.

`GET /api/v1/inventory/stocks` mengembalikan per baris dan per `outlet_breakdowns[]`:

- `reserved_quantity` — total kunci aktif.
- `unavailable_batch_qty` — stok tidak layak jual (karantina/ED).
- `effective_available_quantity` — Real ATP yang ditampilkan pada kolom **Tersedia**.

```mermaid
stateDiagram-v2
    [*] --> ACTIVE : POST /reservations\n(atau approve transfer)
    ACTIVE --> RELEASED : POST /reservations/:id/release
    ACTIVE --> EXPIRED : ticker 5 menit / lazy auto-release
    ACTIVE --> CONSUMED : transaksi selesai memakai stok
    RELEASED --> [*]
    EXPIRED --> [*]
    CONSUMED --> [*]
```

Aturan implementasi:

1. Setiap kunci menaikkan `product_stocks.reserved_quantity` dalam transaksi yang sama dengan baris `stock_reservations`.
2. Pelepasan kunci menurunkan `reserved_quantity`; **tidak** mengubah `quantity`.
3. Ticker `reservationSweep` berjalan tiap **5 menit** dan melepas reservasi `ACTIVE` yang `expires_at <= NOW()`.
4. `source_type` menghubungkan kunci ke dokumen asal (`MANUAL`, `TRANSFER`, `POS`, `TREATMENT`, `APPOINTMENT`).

---

## 4. Transfer Antar-Cabang (State Machine)

```mermaid
sequenceDiagram
    autonumber
    participant Asal as Cabang Asal
    participant Sistem
    participant Tujuan as Cabang Tujuan
    Asal->>Sistem: POST /transfers (REQUESTED)
    Sistem-->>Asal: Dokumen transfer
    Asal->>Sistem: POST /transfers/:id/approve
    Sistem->>Sistem: Reservasi stok 48 jam + audit APPROVED
    Asal->>Sistem: POST /transfers/:id/ship (kurir, resi, qty kirim)
    Sistem->>Sistem: Potong batch FEFO + movement TRANSFER_OUT + rilis reservasi
    Sistem-->>Tujuan: Status IN_TRANSIT
    Tujuan->>Sistem: POST /transfers/:id/receive (baik vs rusak)
    Sistem->>Sistem: Warisi batch & ED ke cabang tujuan + movement TRANSFER_IN
    Sistem->>Sistem: Barang rusak dicatat movement WASTE (tanpa delta stok)
    Sistem-->>Tujuan: Status COMPLETED / PARTIALLY_RECEIVED
```

Catatan:

- **FEFO** dipilih di service (`expiry_date ASC NULLS LAST, created_at ASC`), bukan trigger database.
- Batch & tanggal kedaluwarsa **diwarisi** ke cabang tujuan saat penerimaan; lapisan valuasi baru dibuat dengan `unit_cost` dari baris transfer.
- `WASTE` hanya bersifat informasi (tidak mengurangi saldo tujuan) — kerusakan sudah tidak pernah masuk stok.
- Pembatalan (`cancel`) hanya diizinkan pada status `REQUESTED`/`APPROVED` dan melepas reservasi terkait.

---

## 5. Stock Opname & Berita Acara Penyesuaian

```mermaid
stateDiagram-v2
    [*] --> IN_PROGRESS : POST /opname (snapshot system_qty)
    IN_PROGRESS --> IN_PROGRESS : PUT /opname/:id/items (hitung fisik)
    IN_PROGRESS --> RECONCILED : submit tanpa selisih
    IN_PROGRESS --> DIFFERENCE_FOUND : submit dengan selisih
    DIFFERENCE_FOUND --> [*] : draf stock_adjustments dibuat otomatis
```

- `system_qty` dibekukan saat sesi dibuat sehingga selisih tidak terpengaruh mutasi setelahnya.
- `variance_qty` & `variance_value` adalah **generated column**; UI menghitung pratinjau selisih Rupiah dari `physical_qty − system_qty` × `unit_cost`.
- `POST /adjustments/:id/post` memerlukan permission `inventory:opname:approve` dan memperbarui `batch_stocks`, `product_stocks`, `valuation_layers`, `stock_movements`, serta audit **dalam satu `DBTX`**.

---

## 6. Valuasi FIFO / Moving Average & Landed Cost

- Setiap mutasi masuk membuat `valuation_layers`; mutasi keluar mengonsumsi lapisan tertua (FIFO) secara atomik.
- `GET /api/v1/inventory/valuation` mengembalikan **laporan** `{ items[], total, page, limit, total_value, total_sku, landed_cost_this_month }` sehingga KPI frontend dapat langsung menghitung nilai aset.
- `POST /api/v1/inventory/cost-adjustments` membebankan biaya tambahan (`FREIGHT`, `DUTY_IMPORT`, `HANDLING`, `LANDED_COST`, `OTHER`) proporsional ke seluruh lapisan item pada cabang terpilih, sehingga total nilai aset naik tepat sebesar nominal biaya.

---

## 7. Nomor Seri, Garansi & Delta Sync

- `POST/PATCH /inventory/serial-numbers` mendukung registrasi perangkat ritel, perpindahan status (`IN_STOCK` → `SOLD`/`RETURNED`/`SCRAPPED`), penempatan cabang, dan masa garansi; state garansi (`ACTIVE`/`EXPIRED`/`NONE`) dihitung dari `warranty_end`.
- `POST /inventory/sync/deltas` menerima batch delta offline yang **idempoten**: bila `source_id` tidak tersedia, sistem menurunkan UUID deterministik dengan `uuid.NewSHA1`, sehingga pengiriman ulang tidak menggandakan mutasi.

---

## 8. Kontrak API (24 Endpoint Baru)

| Grup | Method & Path | Permission |
| --- | --- | --- |
| Reservasi | `GET /inventory/reservations` | `inventory:stock:read` |
| Reservasi | `POST /inventory/reservations` | `inventory:reservation:manage` |
| Reservasi | `POST /inventory/reservations/:id/release` | `inventory:reservation:manage` |
| Transfer | `GET /inventory/couriers` | `inventory:transfer:read` |
| Transfer | `GET /inventory/transfers`, `GET /inventory/transfers/:id` | `inventory:transfer:read` |
| Transfer | `POST /inventory/transfers` | `inventory:transfer:request` |
| Transfer | `POST /inventory/transfers/:id/approve` | `inventory:transfer:approve` |
| Transfer | `POST /inventory/transfers/:id/ship` | `inventory:transfer:request` |
| Transfer | `POST /inventory/transfers/:id/receive` | `inventory:transfer:request` |
| Transfer | `POST /inventory/transfers/:id/cancel` | `inventory:transfer:request` |
| Opname | `GET /inventory/opname`, `GET /inventory/opname/:id`, `POST /inventory/opname`, `PUT /inventory/opname/:id/items`, `POST /inventory/opname/:id/submit` | `inventory:opname:manage` |
| Penyesuaian | `GET /inventory/adjustments`, `GET /inventory/adjustments/:id`, `POST /inventory/adjustments` | `inventory:opname:manage` |
| Penyesuaian | `POST /inventory/adjustments/:id/post` | `inventory:opname:approve` |
| Valuasi | `GET /inventory/valuation`, `GET /inventory/cost-adjustments` | `inventory:valuation:read` |
| Valuasi | `POST /inventory/cost-adjustments` | `inventory:valuation:adjust` |
| Nomor seri | `GET /inventory/serial-numbers` | `inventory:batch:read` |
| Nomor seri | `POST /inventory/serial-numbers`, `PATCH /inventory/serial-numbers/:id` | `inventory:batch:manage` |
| Delta sync | `POST /inventory/sync/deltas` | `inventory:movement:create` |

### Matriks RBAC Sprint 3.2

| Role | Reservasi | Transfer | Opname | Valuasi | Nomor seri |
| --- | --- | --- | --- | --- | --- |
| `SUPER_ADMIN` | Semua | Semua | Semua | Semua | Semua |
| `INVENTORY_MGR` | Semua | Semua | Semua | Semua | Semua |
| `HO_MANAGER` | Semua | Semua | Semua | Semua | Semua |
| `BRANCH_MGR` | `reservation:manage` | `transfer:read` + `transfer:request` | `opname:manage` | `valuation:read` | — |

---

## 9. Antarmuka Pengguna

| Halaman | Fitur utama |
| --- | --- |
| `/inventory/stocks` | Kolom **Tersedia** menampilkan **Real ATP**, indikator klikable **`N VIAL Terkunci`** dan **`M VIAL Karantina/ED`**, modal **Kunci Stok Aktif** dengan tombol **Lepas Kunci** dan rincian dokumen sumber. |
| `/inventory/transfers` | 3 KPI card (menunggu persetujuan, dalam pengiriman, selesai bulan ini), grid filter 12 kolom, modal pengajuan dengan `DebouncedItemSelect` + input multi-satuan, modal detail dengan aksi **Setujui**, **Input Kurir & Kirim**, **Verifikasi Penerimaan** (baik vs rusak), dan **Batalkan**. |
| `/inventory/opname` | Tab **Sesi Stock Opname** & **Berita Acara Penyesuaian**, modal mulai sesi, kertas kerja hitung fisik dengan selisih kuantitas & Rupiah otomatis, tombol **Setujui & Finalisasi Opname** dan **Setujui & Posting Penyesuaian**. |
| `/inventory/valuation` | KPI total nilai aset, total item tervaluasi, landed cost bulan ini; tabel valuasi dengan ekspansi lapisan FIFO/Moving Average; modal **Catat Landed Cost**; riwayat landed cost. |
| `/inventory/batches` | Tab baru **Nomor Seri & Garansi** untuk registrasi perangkat, pencarian, dan perubahan status/garansi. |

Semua halaman mematuhi `DESIGN.md`: Bahasa Indonesia formal, tanpa `_`, tanpa UUID mentah, tanpa *raw JSON*, grid filter 12 kolom, dan format Rupiah/tanggal Indonesia.

---

## 10. Pengujian & Verifikasi

```bash
# Backend
cd backend && go build ./... && go vet ./...
DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" \
  go test -v ./internal/modules/...

# Frontend
cd frontend && npm run -s build

# E2E (backend & Vite dev server aktif)
cd frontend && npx playwright test e2e/inventory-module.spec.ts
```

Hasil terakhir:

- `go build` / `go vet` / `go test ./internal/modules/...` — **PASS** (termasuk `sprint32_integration_test.go`).
- `npm run -s build` — **PASS** tanpa error TypeScript.
- Playwright `inventory-module.spec.ts` — **17/17 PASS**, termasuk 5 skenario Sprint 3.2:
  1. Real ATP, indikator kunci, dan pelepasan kunci memulihkan ketersediaan.
  2. Transfer end-to-end: pengajuan → setujui → kirim FEFO dengan kurir/resi → terima dengan barang rusak (`WASTE`).
  3. Stock opname: selisih fisik → submit `DIFFERENCE_FOUND` → posting penyesuaian menurunkan saldo.
  4. Valuasi: ekspansi lapisan FIFO & landed cost menaikkan nilai aset.
  5. Nomor seri: registrasi perangkat lalu ubah status menjadi `SOLD`.

---

## 11. Panduan Operasional Singkat

1. **Mengunci stok manual (mis. pesanan tertunda):** buka **Saldo Stok**, cari item, klik indikator **Terkunci** untuk melihat dokumen pengunci, lalu **Lepas Kunci** bila sudah tidak diperlukan.
2. **Mengirim stok ke cabang lain:** buka **Transfer Antar-Cabang** → **Buat Pengajuan Transfer** → pilih cabang asal/tujuan, tambahkan item (satuan dapat berbeda dari satuan dasar) → simpan. Manajer menyetujui, cabang asal mencatat kurir & resi, lalu cabang tujuan memverifikasi jumlah baik dan rusak.
3. **Stock opname:** buka **Stock Opname** → **Mulai Sesi** (saldo sistem dibekukan) → isi hitung fisik pada kertas kerja → **Setujui & Finalisasi Opname**. Jika ada selisih, berita acara penyesuaian dibuat otomatis; buka tab **Berita Acara Penyesuaian** lalu **Setujui & Posting Penyesuaian**.
4. **Mencatat landed cost:** buka **Valuasi & HPP** → **Catat Landed Cost** → pilih item & cabang, tentukan jenis biaya dan nominal → simpan. Nilai aset persediaan dan HPP per unit langsung menyesuaikan.
5. **Registrasi perangkat bergaransi:** buka **Batch & Kedaluwarsa** → tab **Nomor Seri & Garansi** → **Registrasi** → isi nomor seri dan masa garansi. Status dapat diubah menjadi **Terjual/Dikembalikan/Rusak**.
