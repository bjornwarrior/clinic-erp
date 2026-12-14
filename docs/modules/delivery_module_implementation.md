# Modul Logistik Pengiriman (`delivery`) — Dokumentasi Implementasi

> **Status:** ✅ Selesai
> **PRD Acuan:** `docs/prd/016_prd_sprint_3_3_delivery_item_request_dan_lineage.md`
> **Tanggal Verifikasi:** 13 Desember 2026

Dokumen ini menjelaskan modul `delivery` (Surat Jalan, biaya pengiriman, alokasi landed cost, dan bukti terima) beserta keterkaitannya dengan `inventory` dan `purchasing`.

---

## 1. Peta Implementasi

| Lapisan | Berkas / Artefak | Keterangan |
| :--- | :--- | :--- |
| Migrasi | `backend/migrations/20261213120000_delivery_item_request_lineage.{up,down}.sql` | Skema `delivery`, tabel *item request* & pemenuhan, kolom diskon PO, RBAC baru, dan kolom keterkaitan transfer |
| Migrasi | `backend/migrations/20261213130000_extend_inventory_audit_entity_types.{up,down}.sql` | Memperluas `entity_type`/`action` audit inventory untuk `ITEM_REQUEST`, `FULFILLMENT`, dan `AUTO_DRAFTED` |
| Seeder | `backend/seeds/delivery_item_request_seed.sql` | 3 surat jalan, 4 permintaan barang, 5 aturan diskon vendor (idempoten) |
| Domain | `internal/modules/delivery/domain/shipment.go` | Row/filter/input surat jalan, item, biaya, alokasi, bukti terima, opsi |
| Repository | `internal/modules/delivery/repository/shipment_repository.go` | Query + whitelist sorting + `DBTX`, nomor otomatis `SHP-YYYYMM-XXXX` |
| Service | `internal/modules/delivery/service/shipment_service.go` | Validasi, transisi status, POD, dan mesin alokasi 4 metode |
| Handler | `internal/modules/delivery/handler/{handler.go,routes.go}` | 11 endpoint `/api/v1/delivery/*` + registrasi permission |
| Frontend | `frontend/src/modules/delivery/{DeliveryShipmentsPage.tsx,DeliveryAuditLogsPage.tsx}` | Halaman `/logistics/shipments` dan `/logistics/audit-logs` |
| Frontend | `frontend/src/modules/supplychain/{LineagePage.tsx,LineageLinkButton.tsx}` | Graf alur dokumen dan tombol pintas pada detail dokumen |
| Test | `internal/modules/delivery/service/allocation_test.go` | 2 test: 4 metode alokasi + penolakan input tidak valid |
| E2E | `frontend/e2e/delivery-and-lineage.spec.ts` | 7 skenario pengiriman, item request, triage, dan lineage |

---

## 2. Model Data

```mermaid
erDiagram
    delivery_shipments ||--o{ delivery_shipment_items : "berisi"
    delivery_shipments ||--o{ delivery_freight_costs : "memiliki biaya"
    delivery_shipments ||--o{ delivery_cost_allocations : "dialokasikan"
    delivery_shipments ||--o| delivery_proof_of_deliveries : "bukti terima"
    delivery_shipments }o--|| master_companies : "PT pengirim"
    delivery_shipments }o--|| master_couriers : "kurir"
    delivery_shipments }o--o| master_outlets : "asal"
    delivery_shipments }o--o| master_outlets : "tujuan"
    delivery_shipment_items }o--o| master_products : "produk"
    delivery_shipment_items }o--o| master_ingredients : "bahan baku"
    delivery_cost_allocations }o--o| inventory_valuation_layers : "lapisan valuasi"
    delivery_audit_logs }o--|| iam_users : "aktor"

    delivery_shipments {
        uuid id PK
        varchar shipment_number UK
        varchar reference_type
        uuid reference_id
        int company_id FK
        int courier_id FK
        varchar status
        numeric total_weight_gram
        numeric total_volume_cubic_centimeter
        int total_packages
        timestamptz shipped_at
        timestamptz delivered_at
    }
    delivery_shipment_items {
        uuid id PK
        uuid shipment_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        numeric quantity_shipped
        numeric quantity_received
        numeric quantity_damaged
        numeric unit_value_amount
        numeric weight_gram
        numeric volume_cubic_centimeter
    }
    delivery_freight_costs {
        uuid id PK
        uuid shipment_id FK
        varchar cost_type
        numeric amount
        varchar payment_bearer
        varchar payment_status
    }
    delivery_cost_allocations {
        uuid id PK
        uuid shipment_id FK
        uuid shipment_item_id FK
        varchar allocation_method
        numeric allocated_cost_amount
        uuid valuation_layer_id FK
        boolean is_applied_to_cost_of_goods_sold
    }
    delivery_proof_of_deliveries {
        uuid id PK
        uuid shipment_id FK
        varchar received_by_name
        timestamptz received_at
        varchar recipient_relation
        text notes
    }
```

**Jenis referensi yang didukung:** `PURCHASE_ORDER`, `GOODS_RECEIPT`, `STOCK_TRANSFER`, `SALES_ORDER`, `FULFILLMENT_ORDER`.
**Komponen biaya:** `BASE_FREIGHT`, `FUEL_SURCHARGE`, `INSURANCE`, `LOADING_UNLOADING`, `CUSTOMS_DUTY`, `PACKING_FEE`, `OTHER`.
**Penanggung biaya:** `BUYER`, `SELLER`, `CUSTOMER`.

---

## 3. Siklus Status

```mermaid
stateDiagram-v2
    [*] --> DRAFT : Buat surat jalan
    DRAFT --> MANIFESTED : Tandai siap kirim
    DRAFT --> CANCELLED : Batalkan
    MANIFESTED --> IN_TRANSIT : Berangkatkan
    MANIFESTED --> CANCELLED : Batalkan
    IN_TRANSIT --> DELIVERED : Catat bukti terima
    IN_TRANSIT --> RETURNED : Dikembalikan
    DELIVERED --> [*]
    CANCELLED --> [*]
    RETURNED --> [*]
```

Transisi divalidasi di service; setiap perubahan status menulis baris `delivery.delivery_audit_logs` dalam transaksi yang sama.

---

## 4. Mesin Alokasi Ongkos Kirim (4 Metode)

`calculateAllocation` mendistribusikan total biaya pengiriman ke setiap baris item, dengan sisa pembulatan (`round4`) dibebankan ke baris terakhir sehingga jumlah alokasi **persis** sama dengan biaya.

| Metode | Dasar pembagian | Risiko input nol |
| :--- | :--- | :--- |
| `BY_QUANTITY` | `quantity_shipped` | Ditolak bila total kuantitas 0 |
| `BY_WEIGHT` | `quantity_shipped × weight_gram` | Ditolak bila total berat 0 |
| `BY_VOLUME` | `quantity_shipped × volume_cubic_centimeter` | Ditolak bila total volume 0 |
| `BY_VALUE` | `quantity_shipped × unit_value_amount` | Ditolak bila total nilai 0 |

Saat alokasi diterapkan (`POST /delivery/shipments/:id/apply-allocation`):

1. Setiap baris item dicocokkan dengan `inventory.valuation_layers` (batch terpilih pada baris bila ada).
2. `allocated_cost_amount` menambah `unit_cost` lapisan valuasi dan menulis `inventory.cost_adjustments` bertipe `FREIGHT`.
3. Baris alokasi menandai `is_applied_to_cost_of_goods_sold = true` sehingga biaya ikut HPP.
4. Untuk pengiriman dengan referensi `STOCK_TRANSFER`, POD **tidak** menduplikasi pergerakan stok — transfer tetap menjadi sumber kebenaran mutasi; surat jalan hanya mencatat bukti serah terima.

Pratinjau (`POST /delivery/shipments/:id/preview-allocation`) menghitung distribusi tanpa menulis apa pun, dipakai modal **Alokasi Ongkir** di UI.

---

## 5. Kontrak API

| Metode | Path | Permission | Fungsi |
| :--- | :--- | :--- | :--- |
| GET | `/delivery/options` | `delivery:shipment:read` | Opsi PT, kurir, cabang, dan dokumen referensi yang dapat dikirim |
| GET | `/delivery/shipments` | `delivery:shipment:read` | Daftar + `summary` KPI (filter & cabang aktif sama) |
| GET | `/delivery/shipments/:id` | `delivery:shipment:read` | Detail lengkap (item, biaya, alokasi, POD) |
| POST | `/delivery/shipments` | `delivery:shipment:create` | Buat surat jalan (draf) |
| POST | `/delivery/shipments/:id/freight-costs` | `delivery:freight:manage` | Tambah komponen biaya |
| POST | `/delivery/shipments/:id/manifest` | `delivery:shipment:manifest` | `DRAFT → MANIFESTED` |
| POST | `/delivery/shipments/:id/dispatch` | `delivery:shipment:dispatch` | `MANIFESTED → IN_TRANSIT` |
| POST | `/delivery/shipments/:id/deliver` | `delivery:shipment:deliver` | Simpan POD + `IN_TRANSIT → DELIVERED` |
| POST | `/delivery/shipments/:id/cancel` | `delivery:shipment:cancel` | Batalkan + alasan |
| POST | `/delivery/shipments/:id/preview-allocation` | `delivery:shipment:read` | Pratinjau 4 metode |
| POST | `/delivery/shipments/:id/apply-allocation` | `delivery:allocation:manage` | Terapkan ke HPP/valuasi |
| GET | `/delivery/audit-logs` | `delivery:audit:read` | Jejak audit pengiriman |

Semua daftar mendukung `page`, `limit`, `search`, `outlet_id`, `source_outlet_id`, `target_outlet_id`, `reference_type`, `courier_id`, `status`, `date_from`, `date_to`, `sort_by`, dan `sort_dir` (whitelist kolom di repository).

---

## 6. Standar Antarmuka

- **4 kartu KPI:** *Siap Dikirim*, *Dalam Perjalanan*, *Terkirim Bulan Ini*, *Total Ongkos Kirim*; semuanya memakai klausa `WHERE` yang sama dengan daftar (cabang aktif + filter + rentang tanggal).
- **Grid filter 12 kolom** (`grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end`) berisi status, jenis referensi, kurir, rentang tanggal, pencarian, dan **Reset Filter**.
- **Sorting server-side** pada seluruh kolom tabel (ASC → DESC → default) dengan indikator panah dan `aria-sort`.
- **Modal detail ringkas** (`max-w-5xl`, header/footer sticky, `MetaList` 2 kolom, total biaya di `<tfoot>`).
- **Aksi krusial** (pembatalan, penerapan alokasi) memakai `ConfirmActionModal`; pembatalan mewajibkan alasan.
- **Toast** memakai `PurchasingToastProvider` dan menutup otomatis setelah **2.500 ms**.
- **Bukti terima** memuat nama penerima, hubungan/jabatan, kondisi barang, dan catatan; kuantitas rusak dicatat per baris.

---

## 7. Hasil Verifikasi

| Gate | Perintah | Hasil |
| :--- | :--- | :--- |
| Build backend | `go build ./...` | ✅ PASS |
| Vet backend | `go vet ./...` | ✅ PASS |
| Test backend | `go test -v ./internal/modules/...` | ✅ PASS (termasuk `TestFreightAllocationFourMethods`, `TestFreightAllocationRejectsUnknownMethodAndZeroBasis`, `TestFifoAutoDraftTransferOnPartialCentralReceipt`) |
| Build frontend | `npm run -s build` | ✅ PASS |
| E2E | `npx playwright test e2e/delivery-and-lineage.spec.ts` | ✅ 7/7 PASS |

E2E mencakup: KPI + grid filter + sorting, pembuatan surat jalan dari dokumen referensi (rincian barang terisi otomatis), toast menutup sendiri ≈2,5 detik, tambah biaya, pratinjau alokasi `BY_WEIGHT`, manifest → berangkat → bukti terima, pembukaan **Lihat Alur Dokumen**, penolakan permintaan barang dengan alasan wajib, serta triage dengan pilihan transfer stok/pembelian.

---

## 8. Panduan Operasional Singkat

1. **Membuat surat jalan:** buka `/logistics/shipments` → **Buat Surat Jalan** → pilih dokumen referensi (PO/GRN) → pilih kurir dan PT → periksa rincian barang → **Simpan Surat Jalan**.
2. **Menambah ongkos:** buka **Detail** → **Tambah Biaya** → pilih komponen, nominal, penanggung → **Simpan Biaya**.
3. **Alokasi ke HPP:** **Alokasi Ongkir** → pilih salah satu dari 4 metode → **Hitung Pratinjau** → **Terapkan ke HPP** (memerlukan `delivery:allocation:manage`).
4. **Pengiriman:** **Tandai Siap Kirim** → **Berangkatkan** → setelah barang tiba, **Catat Bukti Terima** (nama penerima wajib).
5. **Penelusuran:** tombol **Lihat Alur Dokumen** membuka graf dua arah di `/supply-chain/lineage?type=SHIPMENT&id=...`.
6. **Audit:** `/logistics/audit-logs` menampilkan seluruh aktivitas surat jalan, biaya, status, dan bukti terima tanpa UUID mentah atau dump JSON.

## 9. Penyempurnaan SSOT Pengiriman Transfer & Alur Terpadu (Desember 2026)

### 9.1 Delivery sebagai Satu-Satunya Sumber Surat Jalan
- Seluruh surat jalan `STOCK_TRANSFER` kini hanya berada di `delivery.shipments` dan `delivery.shipment_items`.
- Tabel lama `inventory.stock_transfer_shipments` dimigrasikan datanya lalu dihapus. Migrasi `20261213140000_supply_chain_flow_refinements` bersifat idempoten dan dapat dibalik.
- `delivery.shipment_items.stock_transfer_item_id` menautkan baris surat jalan ke baris transfer sehingga penerimaan fisik dapat disinkronkan tanpa menebak item.

### 9.2 Membuat Surat Jalan dari Transfer
- Tombol pada detail transfer berstatus `APPROVED` berubah menjadi **Proses Pengiriman (Surat Jalan)** dan membuka `/delivery/shipments?reference_type=STOCK_TRANSFER&reference_id=<id>`.
- Modal **Buat Surat Jalan** kini menerima referensi `STOCK_TRANSFER`, memuat item transfer (sisa kuantitas, batch, nilai satuan), serta mengisi cabang asal/tujuan dari transfer.
- Aksi `DispatchShipment` memindahkan status transfer ke `IN_TRANSIT` melalui service inventory; `DeliverShipment` menuntaskan mutasi stok, status `COMPLETED`, `quantity_delivered`, dan status Item Request.

```mermaid
sequenceDiagram
    participant TRF as Detail Transfer
    participant DEL as Delivery
    participant INV as Inventory
    TRF->>DEL: Proses Pengiriman (Surat Jalan)
    DEL->>DEL: Buat SHIPMENT (DRAFT)
    DEL->>DEL: Manifest / Dispatch
    DEL->>INV: ShipTransfer (mutasi keluar)
    DEL->>INV: ReceiveTransfer (mutasi masuk)
    INV-->>DEL: quantity_delivered & status IR tersinkron
```

### 9.3 Pencarian Dokumen pada Alur Terpadu
- `GET /api/v1/supply-chain/lineage/search?q=<kata kunci>` mengembalikan `document_type`, `document_type_label`, `document_id`, `document_number`, `status`, `status_label`, `status_tone`, `counterparty_name`, `document_date`, dan `total_amount`.
- Halaman `/supply-chain/lineage` mengganti dua dropdown lama dengan satu kotak pencarian AJAX ber-debounce **300 ms**; hasil dikelompokkan dengan label jenis dokumen dan badge status.
- Perbaikan `SQLSTATE 42703` pada `goods_receipt_id`: faktur pemasok terhubung ke PO, lalu ke GRN melalui `purchasing.three_way_matches.goods_receipt_id`; nota debit memakai `goods_receipt_id` langsung. Kedelapan tipe dokumen awal dapat ditelusuri.

### 9.4 Verifikasi
- `TestLineageSupportsAllStartTypesAndSearch` menelusuri kedelapan tipe dokumen dan memvalidasi hasil endpoint pencarian.
- Playwright `delivery-and-lineage.spec.ts` mencakup pembuatan surat jalan, dispatch, bukti terima, dan pencarian alur dokumen.
