# Implementasi Triase Permintaan Barang (Item Request Triage)

> **Status:** ✅ Selesai dan tervalidasi
> **PRD Acuan:** `docs/prd/016_prd_sprint_3_3_delivery_item_request_dan_lineage.md`
> **Dokumen Pendamping:** `purchasing_and_delivery_implementation.md`, `supply_chain_lineage_implementation.md`
> **Tanggal Verifikasi:** 17 Desember 2026

Dokumen ini menjelaskan arsitektur, diagram status, alur triase, kontrak API, matriks RBAC, dan panduan operasional untuk rangkaian **Permintaan Barang Cabang → Validasi Manajer → Persetujuan Head Office → Triase (Transfer / Pembelian) → Penerimaan → Selesai**.

---

## Daftar Isi

1. [Ringkasan](#1-ringkasan)
2. [Arsitektur & Sebaran Skema](#2-arsitektur--sebaran-skema)
3. [Model Data Utama](#3-model-data-utama)
4. [Diagram Status Permintaan Barang](#4-diagram-status-permintaan-barang)
5. [Alur Triase: Transfer atau Pembelian](#5-alur-triage-transfer-atau-pembelian)
6. [Real ATP](#6-real-atp)
7. [Pemenuhan Tunggal (Fulfill)](#7-pemenuhan-tunggal-fulfill)
8. [Triase Massal](#8-triage-massal)
9. [Alokasi Unit Perangkat](#9-alokasi-unit-perangkat)
10. [Perhitungan Ulang Status Otomatis](#10-perhitungan-ulang-status-otomatis)
11. [Kontrak API](#11-kontrak-api)
12. [Migrasi & RBAC](#12-migrasi--rbac)
13. [Panduan UI](#13-panduan-ui)
14. [Catatan Implementasi & Penyelesaian Spesifikasi](#14-catatan-implementasi--penyelesaian-spesifikasi)
15. [Hasil Verifikasi](#15-hasil-verifikasi)

---

## 1. Ringkasan

| Aspek | Keputusan Implementasi |
| :--- | :--- |
| Alur persetujuan dua level | Manajer Cabang (BM) memvalidasi, Head Office menyetujui |
| Pemenuhan | Saluran `STOCK_TRANSFER` (Item Transit) dan `PURCHASE_REQUEST` (pengadaan) |
| Satu permintaan, banyak saluran | Status dihitung ulang otomatis per baris (`PROCESSING` → `PARTIALLY_FULFILLED` → `FULFILLED`) |
| Halaman triase | Baris dengan sisa kebutuhan > 0, status `APPROVED`/`PROCESSING`/`PARTIALLY_FULFILLED` |
| Real ATP | Ketersediaan nyata per cabang sumber — unit terkunci tidak dihitung |
| Triase massal | Satu PR gabungan, atau satu transfer per cabang peminta |
| Rollback | Penolakan/pembatalan transfer mengembalikan alokasi permintaan dalam transaksi yang sama |
| Izin | 7 izin `inventory:item_request:*` |

---

## 2. Arsitektur & Sebaran Skema

| Skema | Tabel | Peran |
| :--- | :--- | :--- |
| `inventory` | `item_requests`, `item_request_items`, `item_request_fulfillments`, `item_request_transfer_links`, `item_request_purchase_request_links` | Dokumen permintaan, progres pemenuhan, tautan triase |
| `inventory` | `stock_transfers`, `stock_transfer_items` | Item Transit / transfer antar-cabang |
| `purchasing` | `purchase_requests`, `purchase_request_items` | Permintaan pembelian gabungan hasil triase |
| `master` | `outlets`, `departments`, `products`, `ingredients`, `units`, `devices` | Cabang sumber/tujuan, barang, unit perangkat |
| `logs` | audit terpusat | Jejak audit permintaan barang & transfer |

### Penempatan kode

| Lapisan | Berkas | Simbol kunci |
| :--- | :--- | :--- |
| Domain | `backend/internal/modules/inventory/domain/item_request.go` | `ItemRequestFilter`, `TriageFilter`, `FulfillInput`, `BulkTransferInput`, `BulkPurchaseRequestInput`, `TriageDeviceUnit` |
| Repository | `backend/internal/modules/inventory/repository/item_request_repository.go` | `ListTriageLines`, `RecalculateItemRequestStatus`, `allocateTransferDevices`, `InsertItemRequestFulfillment` |
| Repository massal | `backend/internal/modules/inventory/repository/item_request_bulk_repository.go` | `TriageLinesByIDs`, `AddStockTransferItemForLine`, `InsertTransferLink`, `InsertPurchaseRequestLink`, `RollbackTransferLinks`, `SyncItemRequestDeliveriesForTransfer`, `RecalculateItemRequestStatuses` |
| Service | `backend/internal/modules/inventory/service/item_request_service.go` | `SubmitItemRequest`, `ValidateItemRequest`, `ApproveItemRequest`, `RejectItemRequest`, `CancelItemRequest`, `ForwardItemRequest`, `FulfillItemRequest` |
| Service triase | `backend/internal/modules/inventory/service/item_request_triage_service.go` | `BulkTriagePurchaseRequests`, `BulkTriageTransfers`, `highestUrgency`, `resolveBulkExpectedDeliveryDate` |
| Handler | `backend/internal/modules/inventory/handler/handler.go`, `handler/routes.go` | 15 endpoint permintaan barang |
| Frontend | `frontend/src/modules/inventory/` | `ItemRequestsPage.tsx`, `ItemRequestTriagePage.tsx`, `format.ts`, `api.ts` |

---

## 3. Model Data Utama

### 3.1 Baris permintaan (`item_request_items`)

| Kolom | Makna |
| :--- | :--- |
| `quantity_requested` | Kuantitas diminta |
| `quantity_transferred` | Sumber alokasi lewat transfer |
| `quantity_purchased` | Sumber alokasi lewat pembelian |
| `quantity_delivered` | Kuantitas fisik yang benar-benar diterima |
| **Sisa kebutuhan** | `quantity_requested − quantity_transferred − quantity_purchased` |
| `device_type`, `device_name`, `device_brand`, `device_model`, `reference_device_id` | Spesifikasi perangkat (baris `DEVICE`) |

### 3.2 Baris triase (`TriageLineRow`)

Field yang dikembalikan `ListTriageLines` untuk satu baris: nomor & cabang pemohon, departemen, urgensi, tanggal perlu tiba, jenis barang, kode & nama barang, satuan, `quantity_requested`, `quantity_remaining`, `quantity_delivered`, **`real_atp`**, `default_source_outlet_id`, status permintaan, dan waktu pembuatan.

### 3.3 Label status UI (`frontend/src/modules/inventory/format.ts`)

| Kode | Label UI | Nada badge |
| :--- | :--- | :--- |
| `DRAFT` | Draf | netral |
| `SUBMITTED` | Menunggu Validasi Manajer | kuning |
| `VALIDATED_BY_MANAGER` | Menunggu Persetujuan HO | kuning |
| `APPROVED` | Disetujui | hijau |
| `PROCESSING` | Sedang Diproses | kuning |
| `PARTIALLY_FULFILLED` | Dipenuhi Sebagian | oranye |
| `FULFILLED` | Selesai Dipenuhi | hijau |
| `REJECTED` | Ditolak | merah |
| `CANCELLED` | Dibatalkan | netral |

---

## 4. Diagram Status Permintaan Barang

```mermaid
stateDiagram-v2
  direction LR
  state "Draf" as DRAFT
  state "Menunggu Validasi Manajer" as SUBMITTED
  state "Menunggu Persetujuan HO" as VALIDATED
  state "Disetujui" as APPROVED
  state "Sedang Diproses" as PROCESSING
  state "Dipenuhi Sebagian" as PARTIAL
  state "Selesai Dipenuhi" as FULFILLED
  state "Ditolak" as REJECTED
  state "Dibatalkan" as CANCELLED

  [*] --> DRAFT
  DRAFT --> SUBMITTED: Ajukan Permintaan
  SUBMITTED --> VALIDATED: Validasi Manajer Cabang
  SUBMITTED --> APPROVED: Persetujuan Langsung HO
  VALIDATED --> APPROVED: Persetujuan Head Office
  SUBMITTED --> REJECTED: Tolak dengan Alasan
  VALIDATED --> REJECTED: Tolak dengan Alasan
  APPROVED --> PROCESSING: Triase Dialokasikan
  PROCESSING --> PARTIAL: Sebagian Diterima
  PROCESSING --> FULFILLED: Seluruh Item Diterima
  PARTIAL --> FULFILLED: Sisa Item Diterima
  DRAFT --> CANCELLED: Batalkan dengan Alasan
  SUBMITTED --> CANCELLED: Batalkan dengan Alasan
  VALIDATED --> CANCELLED: Batalkan dengan Alasan
  APPROVED --> CANCELLED: Batalkan dengan Alasan
  PROCESSING --> CANCELLED: Batalkan dengan Alasan
  PARTIAL --> CANCELLED: Batalkan dengan Alasan
  REJECTED --> [*]
  CANCELLED --> [*]
  FULFILLED --> [*]
```

Aturan transisi (semua dalam transaksi `tx` tunggal + audit pada `tx` yang sama):

| Aksi | Dari status | Ke status | Izin |
| :--- | :--- | :--- | :--- |
| Ajukan (`/submit`) | `DRAFT` | `SUBMITTED` | `inventory:item_request:create` |
| Validasi (`/validate`) | `SUBMITTED` | `VALIDATED_BY_MANAGER` | `inventory:item_request:validate` |
| Setujui (`/approve`) | `SUBMITTED`, `VALIDATED_BY_MANAGER` | `APPROVED` | `inventory:item_request:approve` |
| Tolak (`/reject`) — alasan wajib | `SUBMITTED`, `VALIDATED_BY_MANAGER` | `REJECTED` | `inventory:item_request:approve` |
| Batalkan (`/cancel`) — alasan wajib | `DRAFT` … `PARTIALLY_FULFILLED` | `CANCELLED` | `inventory:item_request:create` |
| Teruskan (`/forward`) — status **tidak berubah** | `APPROVED`, `PROCESSING`, `PARTIALLY_FULFILLED` | tetap, menandai `forwarded_to_purchasing_at` | `inventory:item_request:forward` |
| Penuhi (`/fulfill`) | `APPROVED`, `PROCESSING`, `PARTIALLY_FULFILLED` | dihitung ulang | `inventory:item_request:fulfill_transfer` |

Syarat tanggal perlu tiba (`validateNeededByDate`): format `YYYY-MM-DD` dan tidak boleh lebih awal dari hari ini — galat `"Tanggal perlu tiba tidak boleh lebih awal dari hari ini."`.

---

## 5. Alur Triase: Transfer atau Pembelian

```mermaid
flowchart TB
  START["Baris triage dengan sisa kebutuhan lebih dari nol"] --> TYPE{"Jenis item?"}
  TYPE -->|"PRODUCT / INGREDIENT"| ATPSTOCK["Real ATP = product_stocks.available_quantity<br/>pada cabang sumber"]
  TYPE -->|"DEVICE"| ATPDEV["Real ATP ketat master.devices:<br/>cabang sumber, aktif, AVAILABLE,<br/>room_id IS NULL, cocok spesifikasi"]
  ATPSTOCK --> DECSTOCK{"Real ATP memenuhi sisa?"}
  ATPDEV --> DECDEV{"Real ATP memenuhi sisa?"}
  DECSTOCK -->|"Ya"| TRANSFER["Saluran Transfer / Item Transit"]
  DECSTOCK -->|"Tidak"| PR["Saluran Pembelian / PR gabungan"]
  DECDEV -->|"Ya"| PICK["Pemilih unit fisik<br/>GET /triage/device-units"]
  PICK --> PICKED{"Petugas memilih unit?"}
  PICKED -->|"Ya, device_ids"| VALIDATE["Validasi unit: cabang sumber, aktif,<br/>AVAILABLE, belum dikunci transfer"]
  PICKED -->|"Tidak, alokasi otomatis"| AUTO["Pilih unit cocok spesifikasi<br/>urut id"]
  VALIDATE --> TRANSFERDEV["Tambah 1 baris transfer per unit<br/>Ubah unit ke IN_TRANSIT"]
  AUTO --> TRANSFERDEV
  DECDEV -->|"Tidak / unit kurang"| PRDEV["Triage ke PR DEVICE<br/>device_type default OTHER,<br/>unit fallback UNIT/PCS"]
  TRANSFER --> ITEM["Tambah baris transfer + tautan IR"]
  PR --> PRITEM["Tambah baris PR + tautan IR"]
  TRANSFERDEV --> PROGRESS["Catat progres + hitung ulang status"]
  ITEM --> PROGRESS
  PRDEV --> PROGRESS
  PRITEM --> PROGRESS
  PROGRESS --> AUDIT["Audit TRIAGED_TO_TRANSFER / TRIAGED_TO_PURCHASE_REQUEST"]
  AUDIT --> DONE["Commit transaksi + tampilkan nomor dokumen"]
```

Dua jalur triase:

| Saluran | Endpoint | Hasil |
| :--- | :--- | :--- |
| Transfer stok | `POST /inventory/item-requests/bulk/transfer` | Satu `stock_transfers` per cabang peminta (nomor `TRF-…`) |
| Permintaan pembelian | `POST /inventory/item-requests/bulk/purchase-request` | Satu `purchase_requests` gabungan (nomor `PR-…`) untuk seluruh baris terpilih |
| Pemenuhan tunggal | `POST /inventory/item-requests/:id/fulfill` | Kombinasi transfer per cabang sumber **dan** satu PR gabungan |

---

## 6. Real ATP

Real ATP (*Available To Promise*) adalah ketersediaan nyata pada **cabang sumber** baris tersebut. Sumber cabang adalah `default_source_outlet_id` cabang peminta; bila kosong, dipakai gudang pusat pertama yang aktif (`itemRequestSourceOutletExpr`).

```sql
-- Cabang sumber: default_source_outlet_id permintaan, jika kosong
-- diambil gudang pusat pertama yang aktif.
sourceExpr := COALESCE(
  (SELECT o.default_source_outlet_id FROM inventory.item_requests ir2
     JOIN master.outlets o ON o.id = ir2.requesting_outlet_id
    WHERE ir2.id = iri.item_request_id),
  (SELECT id FROM master.outlets
    WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1))

-- Real ATP per baris (ringkasan ekspresi `atpExpr`):
atpExpr := (CASE WHEN iri.item_type = 'DEVICE' THEN
      COALESCE((SELECT COUNT(*) FROM master.devices dv
         WHERE dv.outlet_id = sourceExpr
           AND dv.is_active = TRUE
           AND dv.operational_status = 'AVAILABLE'
           AND dv.room_id IS NULL
           AND /* cocokkan spesifikasi: lihat aturan di bawah */), 0)
  ELSE
      COALESCE((SELECT ps.available_quantity
         FROM inventory.product_stocks ps
         WHERE ps.outlet_id = sourceExpr
           AND ps.item_type = iri.item_type
           AND ((iri.item_type = 'PRODUCT'    AND ps.product_id   = iri.product_id)
             OR (iri.item_type = 'INGREDIENT' AND ps.ingredient_id = iri.ingredient_id))
         LIMIT 1), 0)
  END)
```

Aturan pencocokan spesifikasi `DEVICE` dipusatkan pada `deviceSpecMatchSQL` di `internal/modules/inventory/repository/item_request_device_repository.go`:

| Kondisi baris IR | Predikat kecocokan unit kandidat |
| :--- | :--- |
| `reference_device_id` terisi | Cocokkan `device_type`, `LOWER(TRIM(device_name))`, `COALESCE(LOWER(TRIM(brand)), '')`, dan `COALESCE(LOWER(TRIM(model_name)), '')` terhadap baris `master.devices` referensi |
| `reference_device_id` kosong (pengajuan perangkat baru) | Cocokkan `device_type`, `LOWER(TRIM(device_name))`, `COALESCE(LOWER(TRIM(device_brand)), '')`, dan `COALESCE(LOWER(TRIM(device_model)), '')` dari baris IR; kolom kosong tidak dianggap cocok |
| Tidak ada unit yang memenuhi seluruh kriteria | Real ATP bernilai `0` |

| Jenis barang | Sumber ATP |
| :--- | :--- |
| `DEVICE` (perangkat) | Jumlah unit `master.devices` pada cabang sumber yang `is_active`, `operational_status = 'AVAILABLE'`, `room_id IS NULL`, dan cocok spesifikasi |
| `PRODUCT` / `INGREDIENT` | `product_stocks.available_quantity` pada cabang sumber (unit terkunci reservasi tidak ikut terhitung) |

### Ringkasan triase (`TriageSummary`)

| Field | Kartu UI | Rumus |
| :--- | :--- | :--- |
| `pending_lines` | Baris Menunggu | Jumlah baris hasil filter |
| `requested_quantity` | Total Diminta | Σ (`quantity_requested − quantity_transferred − quantity_purchased`) |
| `available_quantity` | Tersedia di Pusat | Σ Real ATP |
| `shortage_quantity` | Kekurangan | Σ max(sisa kebutuhan − Real ATP, 0) |

---

## 7. Pemenuhan Tunggal (Fulfill)

`(*Service).FulfillItemRequest` menangani satu permintaan dengan banyak alokasi sekaligus.

```mermaid
sequenceDiagram
  actor U as Pengguna
  participant F as FulfillModal
  participant H as Handler.FulfillItemRequest
  participant S as Service.FulfillItemRequest
  participant R as Repository

  U->>F: Pilih saluran, kuantitas, cabang sumber, item pengganti,<br/>serta unit perangkat fisik (DEVICE)
  F->>H: POST /api/v1/inventory/item-requests/:id/fulfill<br/>(fulfilled_device_ids untuk DEVICE)
  H->>S: FulfillItemRequest(ctx, id, input, actorID)
  S->>S: Buka transaksi tx
  S->>R: GetItemRequest(ctx, tx, id)
  S->>S: Status wajib APPROVED, PROCESSING, atau PARTIALLY_FULFILLED
  loop Per alokasi
    alt Saluran STOCK_TRANSFER
      S->>R: Kelompokkan per cabang sumber
      S->>R: CreateStockTransfer lalu AddStockTransferItem /<br/>AllocateTransferDevicesForLine(device_ids)
    else Saluran PURCHASE_REQUEST
      S->>R: CreatePurchaseRequestForItemRequest lalu AddPurchaseRequestItem
    end
    S->>R: InsertTransferLink (DEVICE) atau InsertItemRequestFulfillment (PRODUCT/INGREDIENT)
    S->>R: AddItemRequestItemProgress
  end
  S->>R: RecalculateItemRequestStatus (per permintaan terdampak)
  S->>R: InsertAudit action FULFILLED pada tx yang sama
  S->>S: Commit
  S-->>U: Permintaan terbaru beserta nomor transfer dan nomor PR
```

Ketentuan penting:

- **Substitusi barang:** baris non-perangkat boleh dipenuhi dengan produk/bahan berbeda asalkan `substitution_reason` diisi (`ErrInvalidRequest` bila kosong saat substitusi terdeteksi).
- **Transfer dikelompokkan per cabang sumber** sehingga tiap cabang sumber menghasilkan satu dokumen transfer.
- **Pembelian menghasilkan satu PR gabungan** untuk seluruh alokasi `PURCHASE_REQUEST`.
- **Unit perangkat (`DEVICE`):** pemenuhan menerima `fulfilled_device_ids` (atau `fulfilled_device_id` satuan). Setiap unit terpilih menghasilkan satu baris `stock_transfer_items` dengan `device_id` dan `quantity_requested = 1`, ditautkan lewat `item_request_transfer_links`, lalu unit diubah menjadi `IN_TRANSIT` — semuanya di dalam `tx` yang sama. `item_request_fulfillments` tidak dipakai untuk `DEVICE` karena constraint-nya hanya menerima `PRODUCT`/`INGREDIENT`.
- **Audit `FULFILLED`** ditulis pada transaksi yang sama (`tx`), bukan lewat koneksi terpisah.

---

## 8. Triase Massal

### 8.1 Transfer massal — dikelompokkan per cabang peminta

```mermaid
sequenceDiagram
  actor U as Pengguna
  participant M as BulkTriageModal
  participant H as Handler.BulkTriageTransfers
  participant S as Service.BulkTriageTransfers
  participant R as Repository

  U->>M: Centang beberapa baris lalu pilih Transfer
  M->>H: POST /inventory/item-requests/bulk/transfer
  Note over M,H: Payload line_ids, source_outlet_id, device_ids, notes
  H->>S: BulkTriageTransfers(ctx, input, actorID, outletScope)
  S->>S: Normalisasi dan deduplikasi line_ids
  S->>R: TriageLinesByIDs(ctx, tx, lineIDs)
  S->>S: reorderTriageLines mengikuti urutan line_ids
  S->>S: assignTriageDeviceIDs memotong device_ids per baris DEVICE
  S->>S: Saring baris mengikuti outletScope bila ada
  S->>S: Kelompokkan baris per requesting_outlet_id
  loop Untuk tiap cabang peminta
    S->>S: Tentukan cabang sumber (input atau default_source_outlet_id)
    S->>S: Tolak bila sumber sama dengan cabang peminta
    S->>R: CreateStockTransfer (nomor TRF baru)
    loop Tiap baris pada kelompok
      S->>R: AddStockTransferItemForLine
      S->>R: InsertTransferLink status ACTIVE
      S->>R: AddItemRequestItemProgress STOCK_TRANSFER
      S->>R: InsertAudit TRIAGED_TO_TRANSFER
    end
    S->>R: RecalculateItemRequestStatuses
    S->>R: InsertAudit CREATED pada stock_transfers
  end
  S->>S: Commit satu transaksi untuk seluruh kelompok
  S-->>U: BulkTriageResult berisi transfer_ids, transfer_numbers, line_count
```

Catatan `device_ids`: payload berupa daftar datar `[]int` yang dibangun frontend dengan meratakan pilihan unit sesuai urutan `line_ids`. Backend mengurutkan ulang baris sesuai `line_ids`, lalu mengonsumsi `device_ids` hanya untuk baris `DEVICE`; baris `PRODUCT`/`INGREDIENT` tidak mengonsumsi id. Bila daftar habis sebelum kebutuhan semua baris `DEVICE` terpenuhi, transaksi gagal dengan `ErrInsufficientDeviceUnits` (HTTP 400, *"Unit perangkat dengan spesifikasi sesuai tidak mencukupi di cabang sumber"*). Jika `device_ids` kosong seluruhnya, setiap baris `DEVICE` dialokasikan otomatis dari unit cocok spesifikasi.

### 8.2 Permintaan pembelian gabungan

`BulkTriagePurchaseRequests` membuat **satu** `purchase_requests` untuk seluruh baris terpilih, lalu menautkan tiap baris lewat `InsertPurchaseRequestLink` (`item_request_purchase_request_links`, status `ACTIVE`) sehingga penolakan berikutnya dapat melakukan *rollback* tepat sasaran.

Normalisasi otomatis:

| Parameter | Default bila tidak diisi |
| :--- | :--- |
| `destination_outlet_id` | `default_source_outlet_id` baris pertama (gudang pusat) |
| `requesting_department_id` | Departemen baris pertama, jika kosong departemen aktif pertama |
| `urgency` | `highestUrgency(lines)` — EMERGENCY > URGENT > NORMAL |
| `priority` | `EMERGENCY→CRITICAL`, `URGENT→HIGH`, selainnya `MEDIUM` |
| `expected_delivery_date` | Tanggal perlu tiba paling awal, dinaikkan ke hari ini bila sudah lewat |
| `notes` | `"Triage gabungan N baris"` |

### 8.3 Rollback saat transfer ditolak/dibatalkan

```mermaid
sequenceDiagram
  actor U as Pengguna
  participant T as Service.Transfer
  participant R as Repository

  U->>T: Tolak atau batalkan transfer hasil triase
  T->>T: Buka transaksi tx
  T->>R: RollbackTransferLinks(ctx, tx, transferID, REJECTED atau CANCELLED)
  R->>R: Tandai item_request_transfer_links menjadi REJECTED/CANCELLED
  R->>R: Kurangi quantity_transferred baris permintaan terkait
  R->>R: RecalculateItemRequestStatus per permintaan terdampak
  T->>R: InsertAudit pada tx yang sama
  T->>T: Commit
```

`RollbackTransferLinks` hanya menerima status `REJECTED` atau `CANCELLED`. Tautan eksplisit diprioritaskan; baris `item_request_fulfillments` lama hanya dipakai bila tidak ada tautan sama sekali agar alokasi tidak dikurangi dua kali.

### 8.4 Sinkronisasi saat barang diterima

Saat transfer diterima, `SyncItemRequestDeliveriesForTransfer` menaikkan `quantity_delivered` secara proporsional terhadap `quantity_sent`/`quantity_received`, membatasi agar tidak melebihi `quantity_requested`, lalu menghitung ulang status permintaan terdampak dalam transaksi yang sama.

---

## 9. Alokasi Unit Perangkat

Alokasi unit perangkat ditangani satu rutin bersama `(*Repository).AllocateTransferDevicesForLine` di `internal/modules/inventory/repository/item_request_device_repository.go`. Rutin ini dipakai oleh pemenuhan tunggal (`FulfillItemRequest` → `AddStockTransferItem`) maupun triage massal (`BulkTriageTransfers` → `AddStockTransferItemForLine`).

Daftar unit yang layak dipilih petugas disediakan oleh:

```http
GET /api/v1/inventory/item-requests/triage/device-units?line_id=<uuid>&source_outlet_id=<int>
```

Respons berisi `[]TriageDeviceUnit` dengan field `id`, `device_code`, `device_name`, `device_type`, `device_brand`, `device_model`, `serial_number`, `operational_status`. Query memakai predikat spesifikasi yang sama dengan Real ATP ditambah `NOT EXISTS` transfer berstatus terbuka (`REQUESTED`, `APPROVED`, `IN_TRANSIT`, `PARTIALLY_RECEIVED`).

```mermaid
flowchart TB
  START["Baris DEVICE pada transfer"] --> QTY{"Kuantitas bilangan bulat dan minimal 1?"}
  QTY -->|"Tidak"| ERR1["Galat: kuantitas perangkat harus bilangan bulat minimal 1"]
  QTY -->|"Ya"| PICKED{"device_ids pilihan petugas tersedia?"}
  PICKED -->|"Ya"| DISTINCT["Deduplikasi device_ids<br/>Jumlah harus sama dengan kebutuhan"]
  DISTINCT -->|"Kurang / lebih"| ERR2["ErrInsufficientDeviceUnits (HTTP 400)"]
  DISTINCT -->|"Sesuai"| VALIDATE["Validasi tiap unit:<br/>outlet = cabang sumber, is_active,<br/>AVAILABLE, belum dikunci transfer"]
  VALIDATE -->|"Ada yang gagal"| ERR3["ErrInvalidDeviceUnit (HTTP 400)"]
  VALIDATE -->|"Semua valid"| ROWS["Satu baris stock_transfer_items per unit<br/>quantity_requested = 1"]
  PICKED -->|"Tidak (kosong)"| AUTO["Pilih otomatis unit AVAILABLE,<br/>room_id IS NULL, cocok spesifikasi<br/>referensi atau baris IR; urut id"]
  AUTO --> ENOUGH{"Jumlah unit cukup?"}
  ENOUGH -->|"Tidak"| ERR4["ErrInsufficientDeviceUnits (HTTP 400)<br/>Unit perangkat dengan spesifikasi sesuai<br/>tidak mencukupi di cabang sumber"]
  ENOUGH -->|"Ya"| ROWS
  ROWS --> TRANSIT["Tandai master.devices menjadi IN_TRANSIT"]
  TRANSIT --> COMMIT["Commit bersama tautan IR, progres, dan audit"]
```

Konsekuensi penting:

- Setiap unit perangkat menghasilkan **satu baris** `stock_transfer_items` dengan `device_id` dan `quantity_requested = 1`.
- Unit yang dipilih eksplisit harus berada di `source_outlet_id` transfer, `is_active = TRUE`, `operational_status = 'AVAILABLE'`, dan tidak terkunci transfer lain yang masih terbuka.
- Unit berstatus `IN_TRANSIT` tidak lagi dihitung sebagai Real ATP di cabang sumber.
- Bila unit pilihan tidak valid atau unit cocok tidak mencukupi, seluruh transaksi di-rollback dan permintaan tidak berubah; pesan kekurangan unit dipetakan ke HTTP `400`.

---

## 10. Perhitungan Ulang Status Otomatis

`(*Repository).RecalculateItemRequestStatus` hanya menghitung ulang permintaan berstatus `APPROVED`, `PROCESSING`, `PARTIALLY_FULFILLED`, atau `FULFILLED`; status lain dibiarkan apa adanya.

```sql
SELECT
  COUNT(*)::int,
  COUNT(*) FILTER (WHERE quantity_delivered >= quantity_requested)::int,
  COUNT(*) FILTER (WHERE quantity_delivered > 0)::int,
  COUNT(*) FILTER (WHERE quantity_transferred + quantity_purchased > quantity_delivered)::int
FROM inventory.item_request_items WHERE item_request_id = $1::uuid
```

| Kondisi | Status berikutnya |
| :--- | :--- |
| Seluruh baris terkirim penuh | `FULFILLED` |
| Ada baris yang terkirim sebagian | `PARTIALLY_FULFILLED` |
| Ada baris yang dialokasikan (transfer/pembelian) | `PROCESSING` |
| Selain itu | `APPROVED` |

---

## 11. Kontrak API

### 11.1 Endpoint permintaan barang

| Metode | Path | Izin |
| :--- | :--- | :--- |
| `GET` | `/api/v1/inventory/item-requests/options` | `inventory:item_request:read` |
| `GET` | `/api/v1/inventory/item-requests` | `inventory:item_request:read` |
| `GET` | `/api/v1/inventory/item-requests/:id` | `inventory:item_request:read` |
| `POST` | `/api/v1/inventory/item-requests` | `inventory:item_request:create` |
| `POST` | `/api/v1/inventory/item-requests/:id/submit` | `inventory:item_request:create` |
| `POST` | `/api/v1/inventory/item-requests/:id/cancel` | `inventory:item_request:create` |
| `POST` | `/api/v1/inventory/item-requests/:id/validate` | `inventory:item_request:validate` |
| `POST` | `/api/v1/inventory/item-requests/:id/approve` | `inventory:item_request:approve` |
| `POST` | `/api/v1/inventory/item-requests/:id/reject` | `inventory:item_request:approve` |
| `POST` | `/api/v1/inventory/item-requests/:id/forward` | `inventory:item_request:forward` |
| `POST` | `/api/v1/inventory/item-requests/:id/fulfill` | `inventory:item_request:fulfill_transfer` |
| `GET` | `/api/v1/inventory/item-requests/triage` | `inventory:item_request:triage` |
| `GET` | `/api/v1/inventory/item-requests/triage/device-units` | `inventory:item_request:triage` |
| `GET` | `/api/v1/inventory/item-requests/convertible-lines` | `inventory:item_request:triage` |
| `POST` | `/api/v1/inventory/item-requests/bulk/purchase-request` | `inventory:item_request:triage` |
| `POST` | `/api/v1/inventory/item-requests/bulk/transfer` | `inventory:item_request:triage` |

### 11.2 Parameter daftar & triase

| Parameter | Keterangan |
| :--- | :--- |
| `search` | Nomor permintaan, nama barang, atau kode barang (`ILIKE`) |
| `outlet_id` | Cabang pemohon |
| `status` / `forwarded` | Filter status & penanda diteruskan (daftar utama) |
| `date_from`, `date_to` | Rentang tanggal pembuatan (format `YYYY-MM-DD`) |
| `page`, `limit` | Paginasi (default dinormalisasi oleh service) |
| `sort_by`, `sort_dir` | `item_name`, `requested_quantity`, atau urutan urgensi bawaan |

Daftar triase selalu memakai kondisi dasar berikut (tidak dapat dilepas):

```sql
ir.status IN ('APPROVED', 'PROCESSING', 'PARTIALLY_FULFILLED')
AND (iri.quantity_requested - iri.quantity_transferred - iri.quantity_purchased) > 0
```

Urutan bawaan: urgensi (`EMERGENCY` → `URGENT` → lainnya), lalu `needed_by_date ASC NULLS LAST`, lalu `created_at ASC`.

### 11.3 Contoh payload triase massal

```json
{
  "line_ids": ["2f9c1d5e-0000-4000-8000-000000000001", "2f9c1d5e-0000-4000-8000-000000000002"],
  "source_outlet_id": 1,
  "device_ids": [411, 412],
  "notes": "Pengadaan mingguan cabang Menteng"
}
```

```json
{
  "line_ids": ["2f9c1d5e-0000-4000-8000-000000000001"],
  "destination_outlet_id": 1,
  "urgency": "URGENT",
  "expected_delivery_date": "2026-12-20",
  "notes": "Triase gabungan 3 baris"
}
```

Respons sukses kedua endpoint massal:

```json
{
  "purchase_request_id": "…",
  "purchase_request_number": "PR-2026-0451",
  "transfer_ids": [],
  "transfer_numbers": [],
  "line_count": 3
}
```

### 11.4 Contoh payload pemenuhan tunggal

```json
{
  "notes": "Dipenuhi sebagian dari gudang pusat",
  "allocations": [
    {
      "item_request_item_id": "3b7a1d5e-0000-4000-8000-000000000009",
      "channel": "STOCK_TRANSFER",
      "quantity": "2",
      "source_outlet_id": 1,
      "fulfilled_item_type": "PRODUCT",
      "fulfilled_product_id": 33,
      "unit_id": 4,
      "substitution_reason": null
    }
  ]
}
```

Untuk pemenuhan `DEVICE` melalui `STOCK_TRANSFER`, alokasi membawa `fulfilled_device_ids` berisi ID unit fisik pilihan petugas (alternatif satuan: `fulfilled_device_id`).

---

## 12. Migrasi & RBAC

Migrasi `backend/migrations/20261213120000_delivery_item_request_lineage.up.sql` (dengan pasangan `.down.sql`) mendaftarkan 7 izin permintaan barang:

| Izin | Nama | Deskripsi |
| :--- | :--- | :--- |
| `inventory:item_request:read` | Lihat Permintaan Barang | Melihat daftar dan detail permintaan barang cabang (IR) |
| `inventory:item_request:create` | Buat Permintaan Barang | Membuat, mengubah, dan mengajukan permintaan barang cabang |
| `inventory:item_request:validate` | Validasi BM Permintaan Barang | Memvalidasi atau menolak permintaan barang pada Level 1 (BM) |
| `inventory:item_request:approve` | Setujui HO Permintaan Barang | Menyetujui atau menolak permintaan barang pada Level 2 (Head Office) |
| `inventory:item_request:fulfill_transfer` | Proses ke Item Transit | Memproses permintaan barang menjadi transfer antar-cabang |
| `inventory:item_request:forward` | Teruskan ke Purchasing | Menandai kekurangan permintaan barang untuk diteruskan ke Purchasing |
| `inventory:item_request:triage` | Triage Permintaan Barang | Melihat Real ATP dan mengalokasikan permintaan ke transfer/pembelian |

### Matriks peran

| Peran | Izin permintaan barang yang diberikan |
| :--- | :--- |
| `SUPER_ADMIN`, `HO_MANAGER` | Seluruh 7 izin |
| `INVENTORY_MGR` | Seluruh 7 izin |
| `PROCUREMENT_MGR` | `read`, `triage`, `fulfill_transfer`, `forward` |
| `BRANCH_MGR` | `read`, `create`, `validate` |
| `APOTEKER`, `PERAWAT` | `read`, `create` |
| `FINANCE_MGR` | *(tidak ada)* |

Peran baru **`PERAWAT` (Perawat Klinik)** dibuat dengan `data_scope = OUTLET`.

---

## 13. Panduan UI

### 13.1 Halaman Permintaan Barang (`/inventory/item-requests`)

| Elemen | Keterangan |
| :--- | :--- |
| Kartu KPI | **Menunggu Validasi**, **Siap Diproses**, **Dipenuhi Sebagian**, **Selesai Bulan Ini** — dihitung dengan filter & cabang aktif yang sama dengan daftar |
| Bar filter | `grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end` dengan **Cabang Peminta**, rentang tanggal, pencarian, dan tombol **Reset Filter** |
| Tabel | Kepala kolom dapat diurutkan (ASC → DESC), label status memakai Bahasa Indonesia |
| Aksi baris | Detail, Ajukan, Validasi, Setujui, Tolak (alasan wajib), Batalkan, Teruskan (tombol terkunci izin `forward`), Penuhi |
| Detail modal | Ringkasan permintaan, daftar barang, sisa kebutuhan, dan Real ATP per baris |

### 13.2 Halaman Triase (`/inventory/item-requests/triage`)

| Elemen | Keterangan |
| :--- | :--- |
| Kartu KPI | **Baris Menunggu**, **Total Diminta**, **Tersedia di Pusat**, **Kekurangan** |
| Bar filter | Cabang, **Dari Tanggal**, **Sampai Tanggal**, pencarian (debounce 300 ms), **Reset Filter** |
| Pemilihan baris | Kotak centang per baris, bilah `N baris dipilih` dengan tombol **Kosongkan Pilihan** |
| Aksi massal | **Proses Massal** → modal `BulkTriageModal` dengan mode Permintaan Pembelian atau Transfer |
| Modal pemenuhan | `FulfillModal`: saluran, kuantitas (default `min(sisa, Real ATP)`), cabang sumber, item pengganti + alasan, catatan |
| Pemilih unit perangkat | `BulkDeviceUnitPicker` (massal) dan pemilih satuan pada `FulfillModal` memanggil `inventoryApi.listTriageDeviceUnits` (`GET /api/v1/inventory/item-requests/triage/device-units`). Setiap baris `DEVICE` menampilkan unit fisik cocok spesifikasi: `DEV-YYYYMM-XXXX`, nama perangkat, merek/model, dan nomor seri. Tombol proses dinonaktifkan sampai jumlah unit terpilih sama dengan kuantitas yang dipenuhi. |

### 13.3 Label yang wajib manusiawi

- Tidak ada karakter underscore pada label kolom atau audit (contoh: `TRIAGED_TO_PURCHASE_REQUEST` ditampilkan sebagai tindakan terjemahan + fallback *title case*).
- Nomor dokumen hasil triase (`TRF-…`, `PR-…`) ditampilkan sebagai tautan, bukan UUID.
- Angka kuantitas diformat, tanggal memakai format Indonesia.

---

## 14. Catatan Implementasi & Penyelesaian Spesifikasi

Seluruh celah yang sebelumnya tercatat pada naskah spesifikasi `docs/prompt/0015_prompt_docs_supply_chain_flow.md` sudah diselesaikan di kode:

| # | Ketentuan | Status implementasi |
| :--- | :--- | :--- |
| 1 | Endpoint pemilih unit fisik `GET /inventory/item-requests/triage/device-units` | Tersedia di `handler/routes.go`, `item_request_handler.go`, `service/item_request_device_service.go`, dan `repository/item_request_device_repository.go`; mengembalikan `[]TriageDeviceUnit` |
| 2 | Payload `device_ids` (massal) dan `fulfilled_device_ids` / `fulfilled_device_id` (tunggal) | Dibaca oleh `BulkTriageTransfers`, `assignTriageDeviceIDs`, dan `FulfillItemRequest`; pilihan petugas dipakai oleh `AllocateTransferDevicesForLine` |
| 3 | Galat kekurangan unit `ErrInsufficientDeviceUnits` | Dikembalikan saat unit cocok kurang/tidak cukup dan dipetakan ke HTTP 400 dengan pesan *"Unit perangkat dengan spesifikasi sesuai tidak mencukupi di cabang sumber"*; unit terpilih tidak valid menghasilkan `ErrInvalidDeviceUnit` (HTTP 400) |
| 4 | Real ATP `DEVICE` ketat | `atpExpr` dan `itemRequestItemsSelect` memakai `deviceSpecMatchSQL`: cabang sumber, `is_active`, `AVAILABLE`, `room_id IS NULL`, serta cocok spesifikasi referensi atau baris IR; tanpa unit cocok = `0` |
| 5 | Normalisasi PR `DEVICE` | `normalizePurchaseRequestItem` dipakai `AddPurchaseRequestItemRaw` dan `AddPurchaseRequestItem`: `product_id`/`ingredient_id` NULL, `device_type` default `OTHER`, `device_name` wajib, `unit_id` fallback ke `UNIT`/`PCS` |
| 6 | Alokasi per unit | `AllocateTransferDevicesForLine` membuat satu baris `stock_transfer_items` per unit (`quantity_requested = 1`) dan mengubah `master.devices.operational_status = 'IN_TRANSIT'` dalam transaksi yang sama |
| 7 | Batas triage `convertible-lines` | `ListConvertibleItemRequestLines` memaksa `Page=1, Limit=200` (perilaku lama dipertahankan; tidak memengaruhi halaman triage utama yang berpaginasi) |
| 8 | Dukungan integrasi | Test `TestDeviceRealATPStrictSpecificationAndPurchaseRequestNormalization`, `TestDeviceRealATPSpecificationPickerAndBulkTransferAllocation`, dan `TestDeviceSingleFulfillUsesSelectedDeviceIDs` di `inventory/service/item_request_device_integration_test.go` |

---

## 15. Hasil Verifikasi

| Gate | Perintah | Hasil |
| :--- | :--- | :--- |
| Build | `go build ./...` | ✅ PASS |
| Vet | `go vet ./...` | ✅ PASS |
| Test backend | `DATABASE_URL=... go test -count=1 ./internal/modules/...` | ✅ PASS seluruh paket (termasuk `inventory/service`, `purchasing/service`, `supplychain/service`, `waste/service`) |
| Frontend | `npm run -s build` | ✅ PASS |
| Docker | `docker compose up -d --build backend frontend` | ✅ PASS |
| E2E Alur Dokumen & Pengiriman | `npx playwright test e2e/delivery-and-lineage.spec.ts` | ✅ 11/11 PASS |
| E2E Modul Persediaan | `npx playwright test e2e/inventory-module.spec.ts` | ✅ 24/24 PASS |
| E2E Regresi Purchasing & Limbah | `npx playwright test e2e/purchasing-module.spec.ts e2e/waste-module.spec.ts` | ✅ 13/13 dan 8/8 PASS |

### Test Go terkait permintaan barang & triase

| Test | Berkas | Cakupan |
| :--- | :--- | :--- |
| `TestItemRequestTriageSubstitutionAndRouting` | `inventory/service/item_request_integration_test.go` | Substitusi barang, saluran transfer vs pembelian |
| `TestBulkTriageCombinedPurchaseRequestRollback` | `purchasing/service/supply_flow_rollback_integration_test.go` | PR gabungan + rollback saat ditolak |
| `TestBulkTriagePurchaseRequestNormalizesPriorityAndDate` | `purchasing/service/supply_flow_rollback_integration_test.go` | Normalisasi prioritas & tanggal perkiraan |
| `TestBulkTriageTransfersGroupedPerOutletAndRollback` | `purchasing/service/supply_flow_rollback_integration_test.go` | Transfer per cabang + rollback |
| `TestDeviceRealATPStrictSpecificationAndPurchaseRequestNormalization` | `inventory/service/item_request_device_integration_test.go` | Real ATP ketat 0 untuk perangkat baru, pemilih kosong, galat kekurangan unit, normalisasi item PR DEVICE |
| `TestDeviceRealATPSpecificationPickerAndBulkTransferAllocation` | `inventory/service/item_request_device_integration_test.go` | Real ATP sesuai spesifikasi, pemilih unit fisik, penolakan unit tidak tersedia dengan rollback, satu baris transfer per unit + `IN_TRANSIT` |
| `TestDeviceSingleFulfillUsesSelectedDeviceIDs` | `inventory/service/item_request_device_integration_test.go` | Pemenuhan tunggal DEVICE memakai `fulfilled_device_ids`, tautan transfer, dan status transit |
| `TestDeviceTransitTriageMovesUnitToBranch` | `purchasing/service/device_lifecycle_integration_test.go` | Triase perangkat memindahkan unit ke cabang |
| `TestDeviceProcurementGrantsRegisteredUnits` | `purchasing/service/device_lifecycle_integration_test.go` | Pengadaan perangkat mendaftarkan unit |
| `TestDeviceLineageTracesFromItemRequestThroughBill` | `purchasing/service/device_lifecycle_integration_test.go` | Rantai perangkat IR → faktur |
| `TestDeviceTransitDamageCreatesMaintenanceWriteOff` | `purchasing/service/device_lifecycle_integration_test.go` | Kerusakan dalam perjalanan → pemusnahan |

### Skenario E2E terkait (dari 11 + 24 skenario)

| Skenario | Berkas |
| :--- | :--- |
| Permintaan barang: filter, detail ringkas, dan penolakan wajib alasan | `delivery-and-lineage.spec.ts` |
| Triage permintaan barang menampilkan saluran pemenuhan dan item pengganti | `delivery-and-lineage.spec.ts` |
| IR DEVICE ditriage ke PR lalu PO, GRN, dan faktur terlacak pada alur dokumen | `delivery-and-lineage.spec.ts` |
| Detail GRN menawarkan distribusi unit perangkat ke Item Transit | `delivery-and-lineage.spec.ts` |
| Device item request copies an existing specification and saves a DEVICE line | `inventory-module.spec.ts` |
| Manual DEVICE transfer locks the unit, ships, and receives it as available | `inventory-module.spec.ts` |
| Real ATP hides locked stock and releasing the lock restores availability | `inventory-module.spec.ts` |
| Inter-branch transfer is created, approved, shipped and received with damaged goods | `inventory-module.spec.ts` |
