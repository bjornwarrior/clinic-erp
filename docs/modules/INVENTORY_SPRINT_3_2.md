# Modul Inventory Sprint 3.2 — Transfer Antar-Cabang, Stock Opname, Valuasi HPP, Reservasi Stok & Nomor Seri

Dokumen ini merangkum implementasi **Sprint 3.2** pada modul `inventory`: **Real Available-to-Promise (ATP)** dan mesin reservasi, **transfer antar-cabang** lengkap dengan status *in-transit* dan barang rusak, **stock opname** + berita acara penyesuaian, **valuasi FIFO / Moving Average** dengan **landed cost**, **nomor seri & garansi**, serta **idempotent offline delta sync**.

> **Status:** Sprint 3.2 **SELESAI ✅** dan telah disempurnakan (filter/KPI/sort server-side, ongkos kirim transfer → landed cost otomatis, landed cost per batch, saldo awal batch per cabang, identitas dokumen & batch pada audit) — seluruh gate `go build`, `go vet`, `go test`, `npm run -s build`, dan **19 skenario Playwright** lulus. Referensi requirement: `docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`.

---

## 1. Peta Implementasi

| Lapisan | Lokasi | Status |
| --- | --- | --- |
| Migrasi awal | `backend/migrations/20261210130000_sprint_3_2_inventory_ops.{up,down}.sql` | Selesai |
| Migrasi penyempurnaan | `backend/migrations/20261210140000_sprint_3_2_1_transfer_shipping_cost.{up,down}.sql` | Selesai |
| Migrasi saldo awal batch per cabang | `backend/migrations/20261210150000_batch_stocks_initial_quantity.{up,down}.sql` | Selesai |
| Seed idempoten | `backend/seeds/inventory_sprint_3_2_seed.sql` | Selesai |
| Domain DTO | `backend/internal/modules/inventory/domain/{transfer,opname,valuation,reservation,serial_number,delta_sync}.go` | Selesai |
| Repository | `backend/internal/modules/inventory/repository/{transfer,opname,valuation,reservation,serial_number,delta_sync}_repository.go` | Selesai |
| Service | `backend/internal/modules/inventory/service/{transfer,opname,valuation,reservation,serial_number,delta_sync}_service.go` | Selesai |
| Handler & route | `backend/internal/modules/inventory/handler/{transfer,opname,valuation,reservation,serial_number,delta_sync}_handler.go`, `routes.go` | Selesai |
| Background worker | `backend/cmd/api/main.go` (ticker auto-release 5 menit) | Selesai |
| Integration test | `backend/internal/modules/inventory/service/inventory_ops_integration_test.go` | Selesai |
| Frontend tipe & API | `frontend/src/modules/inventory/{types.ts,api.ts,format.ts,SortableHeader.tsx}` | Selesai |
| Frontend saldo stok (Real ATP) | `frontend/src/modules/inventory/InventoryStocksPage.tsx` | Selesai |
| Frontend transfer | `frontend/src/modules/inventory/InventoryTransfersPage.tsx` | Selesai |
| Frontend opname | `frontend/src/modules/inventory/InventoryOpnamePage.tsx` | Selesai |
| Frontend valuasi | `frontend/src/modules/inventory/InventoryValuationPage.tsx` | Selesai |
| Frontend nomor seri | `frontend/src/modules/inventory/InventoryBatchesPage.tsx` (tab baru) | Selesai |
| Frontend audit inventory | `frontend/src/modules/inventory/InventoryAuditLogsPage.tsx` | Selesai |
| E2E | `frontend/e2e/inventory-module.spec.ts` (19 skenario) | Selesai |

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
    stock_transfers ||--o| delivery_shipments : "surat jalan"
    delivery_shipments ||--o{ delivery_shipment_items : "baris surat jalan"
    master_couriers ||--o{ delivery_shipments : "kurir"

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
    Asal->>Sistem: Proses Pengiriman (Surat Jalan) via delivery.shipments
    Sistem->>Sistem: Kirim → dispatcher memanggil ShipTransfer (qty + ongkir)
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
- **Ongkos kirim otomatis:** total `delivery.freight_costs` (`amount × exchange_rate`) milik surat jalan referensi `STOCK_TRANSFER` dibaca saat keberangkatan lalu diteruskan ke `ShipTransfer`, kemudian dibagi proporsional ke baris yang diterima (bobot `quantity_received × unit_cost`, fallback `quantity_received`), ditambahkan ke `valuation_layers.unit_cost` cabang tujuan, dan dicatat sebagai `cost_adjustments` (`FREIGHT`, `source_document_type = 'STOCK_TRANSFER'`).
- Distribusi ongkos kirim idempoten: bila `cost_adjustments` untuk transfer tersebut sudah ada, penerimaan ulang tidak membebankan biaya lagi.
- `WASTE` hanya bersifat informasi (tidak mengurangi saldo tujuan) — kerusakan sudah tidak pernah masuk stok.
- Pembatalan (`cancel`) hanya diizinkan pada status `REQUESTED`/`APPROVED` dan melepas reservasi terkait.
- Daftar transfer mendukung `outlet_id` (asal **atau** tujuan), `source_outlet_id`, `target_outlet_id`, `status`, `date_from`/`date_to` (`requested_at::date`), `search`, serta `sort_by`/`sort_dir` whitelist. Objek `summary` (`pending_approval`, `in_transit`, `completed_this_month`) memakai klausa `WHERE` yang sama dengan daftar.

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
- Daftar opname & penyesuaian mendukung `date_from`/`date_to` (`scheduled_date` dan `created_at::date`), `search`, serta `sort_by`/`sort_dir` whitelist.
- Objek `summary` opname (`total_sessions`, `in_progress_count`, `difference_found_count`, `total_variance_value`) memakai filter yang sama dengan daftar.
- Setiap baris opname/penyesuaian mengembalikan `unit_variance_summary`, `surplus_qty`, `deficit_qty`, dan `net_variance_qty`; selisih kuantitas **tidak boleh** dijumlahkan lintas satuan. Contoh tampilan: `+2 VIAL`, `-3 VIAL`, `0 (Sesuai)`, `+1 BOX, -4 VIAL`.

---

## 6. Valuasi FIFO / Moving Average & Landed Cost

- Setiap mutasi masuk membuat `valuation_layers`; mutasi keluar mengonsumsi lapisan tertua (FIFO) secara atomik.
- `GET /api/v1/inventory/valuation` mengembalikan **laporan** `{ items[], total, page, limit, total_value, total_sku, landed_cost_period_total, landed_cost_this_month, landed_period }`. `landed_period` menerima `1w`, `2w`, `1m` (default), `3m`, `6m`, `1y`, atau `custom` + `landed_from`/`landed_to`; `landed_cost_this_month` dipertahankan untuk kompatibilitas.
- `GET /api/v1/inventory/cost-adjustments` mengembalikan objek `{ items, total, page, limit }` dan mendukung filter `outlet_id`, `adjustment_type`, `date_from`/`date_to` (`posted_at::date`), `search` (nama/kode item, nomor batch, atau catatan), serta `sort_by`/`sort_dir` whitelist (`posted_at`, `item_name`, `outlet_name`, `adjustment_type`, `amount`). Setiap baris menyertakan `batch_number` dan `source_document_type`.
- `POST /api/v1/inventory/cost-adjustments` membebankan biaya tambahan (`FREIGHT`, `DUTY_IMPORT`, `HANDLING`, `LANDED_COST`, `OTHER`) proporsional ke seluruh lapisan item pada cabang terpilih, sehingga total nilai aset naik tepat sebesar nominal biaya.
- Bila `batch_id` dikirim, service memvalidasi batch milik item **dan** memiliki lapisan aktif (`quantity_remaining > 0`) pada cabang tersebut, lalu hanya mendistribusikan biaya ke lapisan batch itu. Batch yang tidak valid ditolak dengan pesan Bahasa Indonesia yang jelas.
- Label sumber dokumen di UI memakai kamus `SOURCE_DOCUMENT_LABELS`, termasuk `STOCK_TRANSFER → "Transfer Antar-Cabang"`.

---

## 7. Nomor Seri, Garansi & Delta Sync

- `POST/PATCH /inventory/serial-numbers` mendukung registrasi perangkat ritel, perpindahan status (`IN_STOCK` → `SOLD`/`RETURNED`/`SCRAPPED`), penempatan cabang, dan masa garansi; state garansi (`ACTIVE`/`EXPIRED`/`NONE`) dihitung dari `warranty_end`.
- `POST /inventory/sync/deltas` menerima batch delta offline yang **idempoten**: bila `source_id` tidak tersedia, sistem menurunkan UUID deterministik dengan `uuid.NewSHA1`, sehingga pengiriman ulang tidak menggandakan mutasi.

---

## 7.1 Saldo Batch per Cabang (`Sisa / Awal`)

- `inventory.batch_stocks` menyimpan saldo batch **per cabang** dan kini memiliki `initial_quantity` (`NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK >= 0`) yang mencatat berapa banyak unit **pernah masuk** ke cabang tersebut.
- Migrasi `20261210150000_batch_stocks_initial_quantity.{up,down}.sql` idempoten (aman dijalankan ulang) dan mem-backfill data lama dari `stock_movement_details` positif per `(batch_id, outlet_id)`, dengan `GREATEST(total_in, quantity)` sebagai batas bawah.
- `AddBatchStock` adalah satu-satunya jalur penambahan saldo batch:
  - **Menambah** (`delta > 0`): `quantity` dan `initial_quantity` sama-sama bertambah (saldo awal, mutasi masuk, delta sync positif, penerimaan transfer, penyesuaian surplus).
  - **Mengurangi** (`delta < 0`): hanya `quantity` yang berkurang; `initial_quantity` tidak pernah disentuh (mutasi keluar, pengiriman transfer, penyesuaian defisit).
- `GET /api/v1/inventory/batches` memilih dari `inventory.batch_stocks bs` yang di-`JOIN` **1-ke-1** ke `inventory.item_batches b`, memfilter `bs.outlet_id` secara ketat saat `outlet_id` dikirim, dan mengembalikan `initial_quantity` (milik cabang) serta `global_initial_quantity` (milik lot global).
- UI menampilkan **`Sisa / Awal`** per cabang (mis. `10 / 10` at Bekasi, `230 / 250` at Sudirman) dan ikon tooltip **Total lot global** ketika `global_initial_quantity` berbeda dengan total masuk cabang tersebut.

---

## 7.2 Identitas Dokumen & Batch pada Audit Inventory

- Setiap audit mutasi/transaksi menyisipkan identitas manusiawi ke `new_values` (dan `old_values` bila relevan): `document_number` (`TRF-`, `OPN-`, `ADJ-`, `MV-`, `OB-`, nomor referensi, atau nomor seri), `batch_number` (`BTH-`), `item_name`, dan `item_code`.
- `GET /api/v1/inventory/audit-logs` mengembalikan `document_number`, `batch_number`, `item_name`, dan `item_code` sebagai field tersendiri. Query mengekstraknya lewat `COALESCE(new_values, old_values)` dengan rantai kunci lama (`transfer_number`, `count_number`, `adjustment_number`, `movement_number`, `reference_number`, `serial_number`, `product_name`, `ingredient_name`, `sku`), sehingga audit lama tetap terbaca tanpa migrasi data.
- Filter `search` mencakup nomor dokumen, nomor batch, nama/kode item, pelaku, alasan, nama cabang, serta `new_values::text`/`old_values::text`.
- Kartu audit menampilkan badge monospace **Dokumen: …** dan **Batch: …** di baris identitas (tanpa membuka rincian), dengan judul kartu berupa nama item + kode item. Rincian tetap disajikan sebagai tabel `Atribut | Sebelum | Sesudah` berwarna, tanpa underscore, UUID mentah, atau dump JSON.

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
| `/inventory/transfers` | 3 KPI card yang mengikuti cabang aktif + filter (menunggu persetujuan, dalam pengiriman, selesai bulan ini), grid filter 12 kolom dengan rentang tanggal + **Reset Filter**, header sortable, modal pengajuan dengan `DebouncedItemSelect` + input multi-satuan, modal detail dengan **Ongkos Kirim** saat mengirim, serta aksi **Setujui**, **Proses Pengiriman (Surat Jalan)** (modal terpadu di halaman: cakupan `INTERNAL_TRANSFER` terisi otomatis, cabang asal/tujuan *read-only*, armada internal mengisi pengemudi & nomor polisi, rincian barang informatif, ongkir awal opsional, aksi **Simpan Draf**/**Simpan & Siap Kirim**/**Simpan & Berangkatkan**; setelah tersimpan muncul badge **SHP** + tautan **Lihat Surat Jalan** dan **Lihat Alur Dokumen**), **Verifikasi Penerimaan** (baik vs rusak), dan **Batalkan**. |
| `/inventory/opname` | 4 KPI card (total sesi, sedang dihitung, ditemukan selisih, total selisih nilai), grid filter 12 kolom + rentang tanggal + **Reset Filter** pada kedua tab, kolom **Selisih Satuan** di samping **Selisih Nilai**, header sortable, kertas kerja hitung fisik, tombol **Setujui & Finalisasi Opname** dan **Setujui & Posting Penyesuaian**. |
| `/inventory/valuation` | KPI total nilai aset, total item tervaluasi, dan **Landed Cost** dengan pemilih periode (`1w`–`1y`/kustom) yang membaca `landed_cost_period_total`; tabel valuasi dengan ekspansi lapisan FIFO/Moving Average; modal **Catat Landed Cost** dengan dropdown **Batch (Opsional)**; riwayat landed cost dengan filter 12 kolom, pencarian debounce, sorting, dan pagination. |
| `/inventory/batches` | Tab **Batch & Kedaluwarsa** menampilkan **`Sisa / Awal`** per cabang (dengan tooltip **Total lot global**), grid filter 12 kolom + **Reset Filter** yang mengembalikan cabang ke cabang aktif; tab **Nomor Seri & Garansi** untuk registrasi perangkat, pencarian, dan perubahan status/garansi. |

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

- `go build` / `go vet` / `go test ./internal/modules/...` — **PASS** (termasuk `inventory_ops_integration_test.go`).
- `npm run -s build` — **PASS** tanpa error TypeScript.
- Playwright `inventory-module.spec.ts` — **19/19 PASS**, termasuk:
  1. Real ATP, indikator kunci, dan pelepasan kunci memulihkan ketersediaan.
  2. Transfer end-to-end: pengajuan → setujui → **Proses Pengiriman (Surat Jalan)** dari modal terpadu (armada internal → pengemudi/plat otomatis) → kirim FEFO dengan ongkos kirim → terima dengan barang rusak (`WASTE`), lalu verifikasi landed cost otomatis (`Transfer Antar-Cabang`).
  3. Stock opname: 4 KPI card, kolom **Selisih Satuan**, sorting server-side, selisih fisik → submit `DIFFERENCE_FOUND` → posting penyesuaian menurunkan saldo.
  4. Valuasi: ekspansi lapisan FIFO, landed cost proporsional, dan **landed cost spesifik batch** yang hanya menaikkan lapisan batch terpilih.
  5. Nomor seri: registrasi perangkat lalu ubah status menjadi `SOLD`.
  6. **Batch per cabang:** membuka `/inventory/batches` dengan cabang aktif langsung mengirim `outlet_id` pada fetch pertama (tanpa baris cabang lain), dan setelah transfer parsial diterima cabang tujuan menampilkan **`Sisa / Awal`** `1 / 1` (bukan total lot global `1 / 5`) beserta tooltip total lot global.
  7. **Audit Inventory:** kartu audit menampilkan badge **Dokumen** dan **Batch** tanpa membuka rincian, dan pencarian memakai nomor dokumen maupun nomor batch menyaring catatan dengan tepat tanpa underscore/UUID/JSON mentah.
- Grid filter 12 kolom + **Reset Filter** diverifikasi pada halaman stok, batch, mutasi, audit, transfer, opname, dan valuasi tanpa UUID mentah/underscore/error konsol.

---

## 11. Panduan Operasional Singkat

1. **Mengunci stok manual (mis. pesanan tertunda):** buka **Saldo Stok**, cari item, klik indikator **Terkunci** untuk melihat dokumen pengunci, lalu **Lepas Kunci** bila sudah tidak diperlukan.
2. **Mengirim stok ke cabang lain:** buka **Transfer Antar-Cabang** → **Buat Pengajuan Transfer** → pilih cabang asal/tujuan, tambahkan item (satuan dapat berbeda dari satuan dasar) → simpan. Manajer menyetujui, lalu cabang asal membuka **Proses Pengiriman (Surat Jalan)**: pilih armada internal (pengemudi, nomor polisi, dan telepon terisi otomatis), periksa rincian barang, isi ongkir awal bila ada, lalu **Simpan & Berangkatkan**. Surat jalan tersimpan di modul Delivery (tautan **Lihat Surat Jalan**/**Lihat Alur Dokumen**), stok terpotong FEFO, dan status transfer menjadi **Dalam Pengiriman**. Cabang tujuan memverifikasi jumlah baik dan rusak; ongkos kirim otomatis menjadi landed cost cabang tujuan saat penerimaan.
3. **Stock opname:** buka **Stock Opname** → **Mulai Sesi** (saldo sistem dibekukan) → isi hitung fisik pada kertas kerja → **Setujui & Finalisasi Opname**. Jika ada selisih, berita acara penyesuaian dibuat otomatis; buka tab **Berita Acara Penyesuaian** lalu **Setujui & Posting Penyesuaian**. Kolom **Selisih Satuan** menampilkan surplus/defisit per satuan dasar.
4. **Mencatat landed cost:** buka **Valuasi & HPP** → **Catat Landed Cost** → pilih item & cabang, tentukan jenis biaya dan nominal → simpan. Untuk membebankan biaya hanya ke satu lot, pilih **Batch (Opsional)**; biarkan kosong untuk distribusi proporsional ke semua batch aktif. Nilai aset persediaan dan HPP per unit langsung menyesuaikan.
5. **Registrasi perangkat bergaransi:** buka **Batch & Kedaluwarsa** → tab **Nomor Seri & Garansi** → **Registrasi** → isi nomor seri dan masa garansi. Status dapat diubah menjadi **Terjual/Dikembalikan/Rusak**.

---

## 12. Opname Tiga Kuantitas & Pemusnahan Otomatis (Sprint 3.5 — Desember 2026)

Kertas kerja opname kini memisahkan hasil hitung fisik menjadi **Fisik Baik**, **Rusak**, dan **Kedaluwarsa**. Total fisik = `good_quantity + damaged_quantity + expired_quantity`, dan selisih hanya dihitung terhadap `system_qty`:

```mermaid
flowchart LR
    A[Kertas kerja opname] --> B{Total fisik = system_qty?}
    B -- ya --> C[Tanpa penyesuaian]
    B -- tidak --> D[Berita Acara Penyesuaian otomatis]
    A --> E{Rusak + kedaluwarsa > 0?}
    E -- ya --> F[WOF SUBMITTED per alasan<br/>source_type = STOCK_OPNAME]
    F --> G[Reservasi WRITE_OFF<br/>Real ATP turun]
    F --> H{Seluruh sisa batch rusak?}
    H -- ya --> I[Batch dikarantina<br/>is_active = false]
```

- Kolom baru `good_quantity`, `damaged_quantity`, `expired_quantity` pada `inventory.stock_count_items` (migrasi `20261216120000_waste_automated_entry_pipelines`).
- Penyesuaian (`stock_adjustments`) hanya dibuat bila `physical_qty ≠ system_qty`; pemisahan rusak/kedaluwarsa **tidak** mengubah saldo gudang sampai WOF disetujui.
- WOF otomatis: satu dokumen per alasan (`EXPIRED` / `DAMAGED_IN_STORAGE`), status `SUBMITTED`, `deducts_inventory = true`, `source_type = 'STOCK_OPNAME'`, dengan reservasi `WRITE_OFF` agar Real ATP langsung mencerminkan barang yang menunggu pemusnahan.
- Bila `good_quantity = 0` dan `damaged_quantity + expired_quantity > 0`, batch dikarantina (`is_active = false`) dan UI menampilkan banner karantina.
- UI `/inventory/opname`: tiga kolom numerik, kolom **Total Fisik** dan **Selisih** terhitung, banner hasil posting berisi tautan `WOF-...` ke `/waste/write-offs?search=...`.

Pengujian: `TestStockOpnameDamageAndExpiryCreateWriteOff` (Go) dan skenario Playwright `stock opname splits damaged units into a submitted write-off without an adjustment` — PASS.

## 13. Siklus Perangkat (DEVICE) pada Permintaan Barang & Transfer (Gelombang 2)

Permintaan barang kini menerima baris **DEVICE** di samping `PRODUCT` dan `INGREDIENT`. Baris perangkat membawa metadata spesifikasi (jenis, nama, merek, model) dan opsional `reference_device_id` untuk menyalin spesifikasi unit yang sudah terdaftar. Perangkat tidak memiliki batch/saldo kuantitas; setiap unit fisik dilacak melalui `master.devices`.

```mermaid
sequenceDiagram
    participant Cabang
    participant Triage
    participant Transfer
    participant POD
    Cabang->>Triage: IR DEVICE (spesifikasi + unit acuan)
    alt Stok unit tersedia
        Triage->>Transfer: Buat transfer + kunci unit AVAILABLE
        Note over Transfer: device IN_TRANSIT, stock_transfer_items.device_id
        Transfer->>POD: Kirim & terima
        alt Unit baik
            POD->>POD: outlet_id = cabang peminta, AVAILABLE
        else Unit rusak
            POD->>POD: MAINTENANCE + WOF e-waste non-stok
        end
    else Perlu pengadaan
        Triage->>Triage: Teruskan metadata ke PR
    end
```

- **Item Request:** `inventory.item_request_items` menyimpan `device_type`, `device_name`, `device_brand`, `device_model`, dan `reference_device_id`; UI menyediakan tombol **Tambah Perangkat** serta pemilih **Spesifikasi Acuan** yang menyalin data perangkat eksisting.
- **Triage:** daftar menampilkan Real ATP berupa jumlah unit `AVAILABLE` di cabang sumber. Jalur transfer mengunci unit konkret (satu baris transfer per unit, kuantitas 1), mengisi `stock_transfer_items.device_id`, dan mengubah status perangkat menjadi `IN_TRANSIT`. Jalur pengadaan meneruskan seluruh metadata perangkat ke `purchasing.purchase_request_items` (tunggal maupun massal).
- **Penerimaan transfer:** unit baik dipindahkan ke cabang peminta sebagai `AVAILABLE`; unit rusak menjadi `MAINTENANCE` dan otomatis membuka WOF non-stok (`deducts_inventory = false`, `source_type = DELIVERY_POD`) dengan baris `device_id` pada `waste.stock_write_off_items`.

Pengujian Go: `TestDeviceProcurementGrantsRegisteredUnits`, `TestDeviceTransitTriageMovesUnitToBranch`, dan `TestDeviceTransitDamageCreatesMaintenanceWriteOff` — PASS.

## 14. Dukungan DEVICE pada Transfer Manual & Buku Mutasi (Gelombang 2 — Desember 2026)

Perangkat tidak memiliki batch maupun saldo kuantitas, sehingga transfer dan mutasi manual tidak boleh memakai jalur produk. Migrasi `20261221120000_inventory_movements_device_support` memperluas ledger agar setiap perpindahan unit fisik tercatat sebagai baris `item_type = 'DEVICE'` dengan `quantity = 1` dan FK `device_id` ke `master.devices`.

### 14.1 Skema
- `inventory.stock_movements.movement_type` menerima nilai baru `ROOM_RELOCATION`, `MAINTENANCE_OUT`, `MAINTENANCE_IN`, dan `ADJUSTMENT_IN` (selain tipe stok yang sudah ada).
- `inventory.stock_movement_details` menerima `item_type = 'DEVICE'` + kolom `device_id INT REFERENCES master.devices(id)` dengan `ON DELETE RESTRICT`; constraint eksklusif memastikan baris DEVICE tidak mengisi `product_id`/`ingredient_id`/`batch_id`, dan sebaliknya baris stok tidak mengisi `device_id`.
- Baris DEVICE **tidak pernah** menyentuh `inventory.batch_stocks`, `inventory.product_stocks`, `inventory.valuation_layers`, atau `stock_deltas`.

### 14.2 Transfer Manual
- `GET /inventory/transfers` dan detail kini mengembalikan `item_type`, `device_id`, `device_code`, `device_name`, `device_type`, `serial_number` per baris.
- Form **Buat Pengajuan Transfer** memiliki **Tambah Perangkat** dengan pemilih unit yang hanya memuat perangkat `AVAILABLE` di cabang asal. Kuantitas terkunci **1 unit** per perangkat dan unit yang sudah dipilih tidak dapat dipilih dua kali.
- `CreateTransfer` menolak perangkat yang bukan milik cabang asal, berstatus `IN_TRANSIT`/`RETIRED`, atau duplikat; unit langsung dikunci menjadi `IN_TRANSIT` dalam transaksi yang sama.
- `ApproveTransfer` mengunci reservasi unit; `ShipTransfer` menulis mutasi `TRANSFER_OUT` dan `ReceiveTransfer` menulis `TRANSFER_IN` dengan `reference_number` = nomor transfer.
- Penerimaan menyediakan kondisi **Baik**/**Rusak** per unit. Unit **Rusak** menjadi `MAINTENANCE` dan otomatis membuat WOF non-stok (`deducts_inventory = false`, `source_type = DELIVERY_POD`) berbaris `device_id`.

### 14.3 Mutasi Manual
- `POST /inventory/movements` menerima `items[]` DEVICE (`item_type`, `device_id`, `room_id`, `quantity = 1`). Service menolak campuran tipe: baris DEVICE tidak boleh memakai tipe mutasi stok (`ADJUSTMENT`, `IN`, `OUT`, dll.), dan baris stok tidak boleh memakai tipe aksi perangkat.
- Aksi perangkat yang didukung:
  - **Pindah Ruangan** (`ROOM_RELOCATION`): ruangan tujuan wajib berada di cabang aktif dan berbeda dari ruangan saat ini; `master.devices.room_id` diperbarui.
  - **Keluar Perawatan** (`MAINTENANCE_OUT`): menolak unit yang sudah `MAINTENANCE`.
  - **Kembali dari Perawatan** (`MAINTENANCE_IN`): hanya untuk unit `MAINTENANCE`, status kembali `AVAILABLE` beserta ruangan opsional.
  - **Penyesuaian Masuk** (`ADJUSTMENT_IN`): status menjadi `AVAILABLE` + ruangan opsional.
- Perangkat wajib milik cabang yang dipilih dan tidak berstatus `IN_TRANSIT`/`RETIRED`.
- `GET /inventory/movements` menerima filter `item_type=DEVICE` dan pencarian kode/nama/nomor seri perangkat; respons memuat `device_code`, `device_name`, `device_type`, `serial_number`, `room_name`, dan `brand`/`model_name` pada rincian baris.

### 14.4 Antarmuka
- `/inventory/movements`: dropdown **Jenis Item** (Produk / Bahan Baku / Perangkat), kolom perangkat pada rincian baris yang dapat diperluas, modal **Catat Mutasi** dengan pemilih perangkat (status mengikuti aksi: `AVAILABLE` atau `MAINTENANCE`), dropdown ruangan dari cabang aktif, kuantitas terkunci 1, serta label aksi perangkat berbahasa Indonesia.
- `/inventory/transfers`: badge **Perangkat**, ringkasan `kode · jenis · S/N` dan `1 unit` pada baris transfer, kolom perangkat pada detail, serta pemilih kondisi Baik/Rusak saat penerimaan.
- Surat jalan transfer (`TransferShipmentModal`) meneruskan `device_id` dan menampilkan nomor seri perangkat, bukan batch/kedaluwarsa.

### 14.5 Pengujian
- Go: `TestDeviceManualTransferWritesStockMovements` (buat → setujui → kirim → terima, termasuk penerimaan rusak → `MAINTENANCE` + WOF), `TestDeviceManualMovementRoomAndMaintenance` (pindah ruangan, keluar/kembali perawatan, penyesuaian, filter `item_type=DEVICE`, pencarian kode, dan penolakan tipe mutasi campuran) — PASS.
- Playwright `inventory-module.spec.ts`: skenario **manual DEVICE transfer locks the unit, ships, and receives it as available** dan **manual DEVICE movement records a room relocation and is filterable by item type** PASS; fixture perangkat/ruangan dibersihkan di akhir skenario.
