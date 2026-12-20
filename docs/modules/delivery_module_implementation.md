# Modul Logistik Pengiriman (`delivery`) — Dokumentasi Implementasi

> **Status:** ✅ Selesai
> **PRD Acuan:** `docs/prd/016_prd_sprint_3_3_delivery_item_request_dan_lineage.md`
> **Tanggal Verifikasi:** 14 Desember 2026

Dokumen ini menjelaskan modul `delivery` (Surat Jalan, biaya pengiriman, alokasi landed cost, dan bukti terima) beserta keterkaitannya dengan `inventory` dan `purchasing`.

---

## 1. Peta Implementasi

| Lapisan | Berkas / Artefak | Keterangan |
| :--- | :--- | :--- |
| Migrasi | `backend/migrations/20261213120000_delivery_item_request_lineage.{up,down}.sql` | Skema `delivery`, tabel *item request* & pemenuhan, kolom diskon PO, RBAC baru, dan kolom keterkaitan transfer |
| Migrasi | `backend/migrations/20261213130000_extend_inventory_audit_entity_types.{up,down}.sql` | Memperluas `entity_type`/`action` audit inventory untuk `ITEM_REQUEST`, `FULFILLMENT`, dan `AUTO_DRAFTED` |
| Migrasi | `backend/migrations/20261214120000_courier_delivery_scope_alignment.{up,down}.sql` | Atribut armada `master.couriers`, `shipment_scope`, vendor/pihak eksternal, dan pemboleh-null-an cabang asal/tujuan |
| Migrasi | `backend/migrations/20261223120000_delivery_device_item_reference.{up,down}.sql` | Melonggarkan `chk_shipment_items_item_reference` sehingga baris `DEVICE` sah dengan `device_id` **atau** `device_name` (pengiriman PO sebelum GRN) |
| Seeder | `backend/seeds/delivery_item_request_seed.sql` | 3 surat jalan, 4 permintaan barang, 5 aturan diskon vendor (idempoten) |
| Seeder | `backend/seeds/inventory_sprint_3_2_seed.sql` + `purchasing_seed.sql` | Armada internal Jabodetabek (`B 9124 KLA`) & Batam (`BP 8410 ZD`), transfer IN_TRANSIT dengan surat jalan `delivery.shipments` |
| Domain | `internal/modules/delivery/domain/shipment.go` | Row/filter/input surat jalan, item, biaya, alokasi, bukti terima, opsi |
| Repository | `internal/modules/delivery/repository/shipment_repository.go` | Query + whitelist sorting + `DBTX`, nomor otomatis `SHP-YYYYMM-XXXX` |
| Service | `internal/modules/delivery/service/shipment_service.go` | Validasi, transisi status, POD, dan mesin alokasi 4 metode |
| Handler | `internal/modules/delivery/handler/{handler.go,routes.go}` | 11 endpoint `/api/v1/delivery/*` + registrasi permission |
| Frontend | `frontend/src/modules/delivery/{DeliveryShipmentsPage.tsx,DeliveryAuditLogsPage.tsx}` | Halaman `/logistics/shipments` dan `/logistics/audit-logs` |
| Frontend | `frontend/src/modules/supplychain/{LineagePage.tsx,LineageLinkButton.tsx}` | Graf alur dokumen dan tombol pintas pada detail dokumen |
| Test | `internal/modules/delivery/service/allocation_test.go` | 2 test: 4 metode alokasi + penolakan input tidak valid |
| Test | `internal/modules/delivery/service/shipment_scope_integration_test.go` + `internal/modules/master/courier/service_integration_test.go` | Validasi scope, backfill PO/transfer, armada internal, pencarian referensi, surat jalan perangkat `STOCK_TRANSFER` & `PURCHASE_ORDER`, dan validasi master courier |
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
    delivery_shipments }o--|| master_couriers : "kurir / armada"
    delivery_shipments }o--o| master_outlets : "asal"
    delivery_shipments }o--o| master_outlets : "tujuan"
    delivery_shipments }o--o| master_vendors : "vendor asal"
    delivery_shipment_items }o--o| master_products : "produk"
    delivery_shipment_items }o--o| master_ingredients : "bahan baku"
    delivery_cost_allocations }o--o| inventory_valuation_layers : "lapisan valuasi"
    delivery_audit_logs }o--|| iam_users : "aktor"

    master_couriers {
        int id PK
        varchar code UK
        varchar name
        varchar courier_type
        varchar driver_name
        varchar driver_phone
        varchar vehicle_plate_number
        varchar vehicle_type
        int outlet_id FK
        boolean is_active
    }
    delivery_shipments {
        uuid id PK
        varchar shipment_number UK
        varchar reference_type
        uuid reference_id
        varchar shipment_scope
        int company_id FK
        int courier_id FK
        int vendor_id FK
        varchar driver_name
        varchar vehicle_plate_number
        varchar external_party_name
        text external_party_address
        int source_outlet_id FK
        int target_outlet_id FK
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

**Jenis referensi yang didukung:** `PURCHASE_ORDER`, `GOODS_RECEIPT`, `STOCK_TRANSFER`, `SALES_ORDER`, `FULFILLMENT_ORDER`, `DEBIT_NOTE`, `MANUAL`.
**Cakupan pengiriman (`shipment_scope`):** `INTERNAL_TRANSFER` (wajib dua cabang berbeda), `EXTERNAL_INBOUND` (cabang asal `NULL`, vendor wajib), `EXTERNAL_OUTBOUND` (cabang tujuan `NULL`, penerima eksternal wajib).
**Aturan armada:** `courier_type = INTERNAL` wajib memiliki `driver_name` + `vehicle_plate_number`; nilai ini otomatis mengisi pengemudi/kendaraan pada surat jalan bila kosong. `EXTERNAL` tidak menyimpan atribut armada.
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
| Test backend | `go test -v ./internal/modules/...` | ✅ PASS (termasuk `TestFreightAllocationFourMethods`, `TestFreightAllocationRejectsUnknownMethodAndZeroBasis`, `TestFifoAutoDraftTransferOnPartialCentralReceipt`, `TestExternalInboundReferenceSearchAndAutofill`, `TestInternalTransferFromStockTransfer`, `TestExternalOutboundRequiresRecipient`, `TestCourierInternalValidation`) |
| Build frontend | `npm run -s build` | ✅ PASS |
| E2E | `npx playwright test e2e/delivery-and-lineage.spec.ts` | ✅ 7/7 PASS |

E2E mencakup: KPI + grid filter + sorting, pembuatan surat jalan dari dokumen referensi (rincian barang terisi otomatis), toast menutup sendiri ≈2,5 detik, tambah biaya, pratinjau alokasi `BY_WEIGHT`, manifest → berangkat → bukti terima, pembukaan **Lihat Alur Dokumen**, penolakan permintaan barang dengan alasan wajib, serta triage dengan pilihan transfer stok/pembelian.

---

## 8. Panduan Operasional Singkat

1. **Membuat surat jalan:** buka `/delivery/shipments` (alias `/logistics/shipments`) → **Buat Surat Jalan** → pilih **Cakupan** (`INTERNAL_TRANSFER`/`EXTERNAL_INBOUND`/`EXTERNAL_OUTBOUND`) → pilih dokumen referensi lewat pencarian AJAX → pilih kurir/armada (internal mengisi pengemudi & plat otomatis) dan PT → periksa rincian barang → **Simpan Draf** (atau langsung **Simpan & Siap Kirim**).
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

---

## 10. Penyelarasan Master Courier, Transfer Stok & Surat Jalan (Desember 2026)

Migrasi `20261214120000_courier_delivery_scope_alignment.{up,down}.sql` (idempoten & reversible) menyatukan tiga lapisan: armada di `master.couriers`, cakupan surat jalan di `delivery.shipments`, dan transfer antar-cabang di `inventory.stock_transfers`.

### 10.1 Model Data

```mermaid
erDiagram
    master_couriers {
        int id PK
        varchar code UK
        varchar name
        varchar courier_type "INTERNAL | EXTERNAL"
        varchar driver_name
        varchar driver_phone
        varchar vehicle_plate_number
        varchar vehicle_type
        int outlet_id FK
        boolean is_active
    }
    delivery_shipments {
        uuid id PK
        varchar shipment_number UK
        varchar reference_type
        uuid reference_id
        varchar shipment_scope "INTERNAL_TRANSFER | EXTERNAL_INBOUND | EXTERNAL_OUTBOUND"
        int courier_id FK
        int vendor_id FK
        int source_outlet_id FK "NULL untuk inbound"
        int target_outlet_id FK "NULL untuk outbound"
        varchar external_party_name
        text external_party_address
        varchar external_party_phone
        varchar driver_name
        varchar driver_phone
        varchar vehicle_plate_number
        varchar vehicle_type
        varchar status
    }
    inventory_stock_transfers {
        uuid id PK
        varchar transfer_number UK
        int source_outlet_id FK
        int target_outlet_id FK
        uuid shipment_id FK
        varchar status
    }
    master_couriers ||--o{ delivery_shipments : "armada"
    delivery_shipments ||--o| inventory_stock_transfers : "surat jalan transfer"
    master_vendors ||--o{ delivery_shipments : "vendor asal (inbound)"
```

Aturan validasi di service:

| `shipment_scope` | Cabang asal | Cabang tujuan | Field wajib lain |
| :--- | :--- | :--- | :--- |
| `INTERNAL_TRANSFER` | wajib | wajib, **berbeda** dari asal | `reference_type = STOCK_TRANSFER` |
| `EXTERNAL_INBOUND` | **NULL** | wajib | `vendor_id` |
| `EXTERNAL_OUTBOUND` | wajib | **NULL** | `external_party_name` + `external_party_address` |

- Cakupan default diturunkan dari jenis referensi: `STOCK_TRANSFER → INTERNAL_TRANSFER`, `PURCHASE_ORDER`/`GOODS_RECEIPT` → `EXTERNAL_INBOUND`, lainnya → `EXTERNAL_OUTBOUND`.
- `courier_type = INTERNAL` wajib memiliki `driver_name` + `vehicle_plate_number`; saat dipilih pada surat jalan, pengemudi/telepon/plat/jenis kendaraan terisi otomatis bila kosong. `EXTERNAL` tidak menyimpan atribut armada (dibersihkan saat disimpan).
- `prepareShipment` mengisi vendor/penerima eksternal dan cabang dari dokumen referensi, lalu `validateInput` menegakkan tabel di atas.

### 10.2 Referensi Dokumen & Pencarian

- `GET /api/v1/delivery/references/search?scope=<scope>&q=<kata kunci>` — hasil AJAX (debounce 300 ms) berisi `reference_key`, nomor dokumen, status, dan nama pihak terkait.
  - `EXTERNAL_INBOUND`: PO `APPROVED`/`PARTIALLY_RECEIVED` dan GRN `RECEIVED`.
  - `INTERNAL_TRANSFER`: `STOCK_TRANSFER` `APPROVED`.
  - `EXTERNAL_OUTBOUND`: nota debit, sales order, atau entri manual.
- `GET /api/v1/delivery/references/:reference_type/:reference_id` — rincian barang: kode/nama item + penanda **Produk**/**Bahan Baku**/**Perangkat**, batch & ED, satuan, kuantitas referensi/terkirim/sisa, berat/volume, harga satuan, dan subtotal, ditambah `company_id` header untuk auto-isi PT Pembeli/Penerima pada `EXTERNAL_INBOUND`.
- Halaman `/delivery/shipments` (alias lama `/logistics/shipments` tetap berfungsi) memakai pemilih cakupan, pencarian referensi AJAX, pemilih armada dengan auto-fill, serta blok penerima eksternal untuk `EXTERNAL_OUTBOUND`.

### 10.3 Modal Terpadu pada Transfer

- Tombol **Proses Pengiriman (Surat Jalan)** di detail transfer membuka modal di halaman yang sama (`/inventory/transfers`, tanpa redirect) dengan cakupan `INTERNAL_TRANSFER`, referensi `STOCK_TRANSFER` + id transfer, cabang asal/tujuan *read-only*, dan armada internal terisi otomatis.
- Aksi: **Simpan Draf**, **Simpan & Siap Kirim** (manifest), atau **Simpan & Berangkatkan** (dispatch → `ShipTransfer` memotong stok FEFO dan meneruskan total `freight_costs` sebagai ongkir).
- Setelah tersimpan, baris transfer menampilkan badge **SHP** dengan tautan **Lihat Surat Jalan** (`/delivery/shipments?shipment_id=<id>`) dan **Lihat Alur Dokumen**.

### 10.4 Verifikasi

- Backend: `TestExternalInboundReferenceSearchAndAutofill`, `TestInternalTransferFromStockTransfer`, `TestExternalOutboundRequiresRecipient`, serta `TestCourierInternalValidation` — PASS.
- Frontend: `npm run -s build` PASS; Playwright `delivery-and-lineage.spec.ts` 7/7 dan `inventory-module.spec.ts` 19/19 PASS (termasuk alur PO `EXTERNAL_INBOUND` dan auto-fill armada internal pada modal transfer).
- Migrasi diuji `up → down → up` tanpa error, seeder dijalankan ulang idempoten, dan `delivery.shipments.shipment_scope` terisi penuh (0 baris `NULL`).

## 11. Pencarian Dokumen Lintas Tipe & Combobox AJAX (Desember 2026)

### 11.1 Endpoint Pencarian Referensi

`GET /api/v1/delivery/references/search?q=<kata kunci>&limit=15` tanpa parameter
`scope` (atau `scope=ALL`) mencari lintas empat jenis dokumen sumber:

| `reference_type` | Label UI | `inferred_shipment_scope` | Status siap kirim |
| :--- | :--- | :--- | :--- |
| `STOCK_TRANSFER` | Transfer Stok | `INTERNAL_TRANSFER` | `APPROVED` |
| `PURCHASE_ORDER` | Pesanan Pembelian | `EXTERNAL_INBOUND` | `APPROVED`, `PARTIALLY_RECEIVED` |
| `GOODS_RECEIPT` | Penerimaan Barang | `EXTERNAL_INBOUND` | `RECEIVED`, `INSPECTED` |
| `DEBIT_NOTE` | Nota Debit / Retur | `EXTERNAL_OUTBOUND` | `ISSUED_TO_VENDOR`, `ACCEPTED_BY_VENDOR` |

Setiap hasil membawa metadata: `reference_type`, `reference_type_label`,
`reference_id`, `document_number`, `inferred_shipment_scope`, vendor/pihak
eksternal, cabang asal/tujuan, `document_date`, `status`, `status_label`,
`item_count`, dan `total_amount`. `GET /delivery/references/:type/:id` tetap
menyediakan rincian item untuk prefill tabel barang.

### 11.2 Form Buat Surat Jalan Satu Kolom

- `CreateShipmentModal` memakai `DebouncedDocumentSelect` (debounce 300 ms,
  memuat 15 dokumen terbaru saat fokus, navigasi keyboard, klik di luar/Escape).
- Opsi **"Tanpa Dokumen Referensi (Input Manual)"** menampilkan pemilih cabang,
  vendor, dan barang (`DebouncedItemSelect`) untuk surat jalan tanpa acuan.
- Memilih dokumen otomatis mengisi `shipment_scope`, header rute/vendor/pihak
  eksternal, dan tabel item informatif; pemilih cakupan dikunci agar konsisten.
- `GET /delivery/options` menyertakan daftar `vendors` aktif untuk mode manual.

### 11.3 Jembatan POD → Penerimaan Barang (GRN)

- Detail surat jalan berstatus `DELIVERED` dengan `reference_type =
  PURCHASE_ORDER` menampilkan tombol **Lanjut Buat Penerimaan Barang (GRN)** yang
  membuka `/purchasing/receipts?purchase_order_id=<po_id>&shipment_id=<shp_id>`.
- Tombol yang sama tersedia pada modal detail Pesanan Pembelian di bagian
  **Surat Jalan Terkait** untuk setiap surat jalan berstatus `TERKIRIM (POD)`.

```mermaid
sequenceDiagram
    participant SH as Detail Surat Jalan / PO
    participant GRN as GoodsReceiptsPage
    participant API as Purchasing API
    SH->>GRN: Tautan ?purchase_order_id=...&shipment_id=...
    GRN->>API: GET /purchasing/orders/:id
    API-->>GRN: PO + linked_shipments[].items (POD diterima/rusak) + has_delivery_freight
    GRN->>GRN: Prefill qty diterima/baik/ditolak + kunci ongkir ke Rp 0
```

### 11.4 Hasil Pengujian Gelombang Pencarian Dokumen

- Go integration: `TestReferenceSearchAcrossDocumentTypes` PASS (empat tipe
  dokumen, metadata lengkap, pencarian kosong).
- Playwright `delivery-and-lineage.spec.ts` **8/8 PASS** — termasuk combobox
  referensi satu kolom + opsi manual, auto-cakupan, auto-fill armada internal,
  dan tautan **Lanjut Buat Penerimaan Barang (GRN)** dengan ongkir terkunci.

---

## 12. Bukti Terima dengan Barang Rusak & Pemusnahan Otomatis (Sprint 3.5 — Desember 2026)

Bukti terima (`POD`) kini mencatat barang rusak secara eksplisit dan meneruskannya ke modul limbah:

- `delivery.proof_of_deliveries.damage_evidence_photo_url` menyimpan tautan foto bukti kerusakan.
- Bila ada `quantity_damaged > 0`, unggah **URL Foto Bukti Kerusakan** wajib; backend menolak dengan HTTP 400 berpesan Indonesia dan transaksi tidak berjalan.
- **Transfer internal:** cabang tujuan menerima unit baik dan mencatat unit rusak ke `batch_stocks` tujuan, lalu membuat WOF `SUBMITTED` di cabang tujuan (`source_type = 'DELIVERY_POD'`, alasan `DAMAGED_IN_TRANSIT`, `deducts_inventory = true`, `source_document_number` = nomor transfer, foto bukti disalin). Reservasi `WRITE_OFF` membuat **Real ATP unit rusak = 0**.
- **Inbound eksternal (`PURCHASE_ORDER`):** tidak membuat WOF; kuantitas rusak diteruskan sebagai prefill `quantity_rejected` pada GRN sehingga QC/purchasing yang menentukan retur atau musnah di tempat.
- Metadata kurir/pengemudi dan nomor surat jalan disalin ke catatan & audit WOF.
- UI `/delivery/shipments`: input foto bukti kerusakan pada modal POD, banner hasil serah terima, dan badge `WOF-...` yang menaut ke halaman pemusnahan.

Pengujian: `TestDeliveryPodDamageCreatesWriteOff` (Go) serta skenario Playwright `inter-branch transfer ... with damaged goods` — PASS.

## 13. Visualisasi Alur Dokumen Delapan Tahap & Three-Way Matching Interaktif (Desember 2026)

Halaman `/supply-chain/lineage` (alias `/purchasing/three-way-matching`) dirombak mengikuti referensi Stitch `visualisasi_alur_dokumen_three_way_matching.html`, namun tetap memakai `DashboardLayout` aplikasi sehingga tidak ada sidebar/topbar ganda.

### 13.1 Kontrak Payload Lineage

`GET /api/v1/supply-chain/lineage?type=...&id=...` kini mengembalikan:

- `focal_node` — dokumen yang sedang ditelusuri beserta label jenis, status, lawan transaksi, dan nilai.
- `summary` — empat KPI dinamis: `connected_documents_count` + `connected_breakdown_label`, `three_way_match_status/label/subtitle` + `match_percentage`, `total_procurement_amount` + `billing_status_label`, serta `destination_outlets_count`, `debit_note_total_amount`, dan `write_off_total_amount`.
- `three_way_matching` — jangkar `purchase_order_numbers`, `goods_receipt_numbers`, `vendor_bill_numbers`.
- `lanes` — delapan tahap: `STAGE_1_ITEM_REQUEST`, `STAGE_2_INTERNAL_TRANSIT` (catatan *Terpenuhi Stok Pusat — Tanpa PR*), `STAGE_3_PURCHASE_REQUEST`, `STAGE_4_PURCHASE_ORDER` (Jangkar #1), `STAGE_5_DELIVERY_AND_RECEIPT` (Jangkar #2, pasangan DO↔GRN 1:1), `STAGE_6_BILLING_AND_DEBIT_NOTE` (Jangkar #3), `STAGE_7_POST_GRN_DISTRIBUTION`, dan `STAGE_8_WASTE_AND_WRITE_OFF`.
- `edges[]` — `from_id`, `to_id`, `relation_type` (`PROCUREMENT`, `INTERNAL_TRANSFER`, `BILLING`, `WASTE_OR_RETURN`), `relation_label`.
- `item_matrices` — `three_way_items[]`, `branch_fulfillment_items[]`, `audit_events[]`.

Pencarian `GET /api/v1/supply-chain/lineage/search?q=&type=&limit=15` menerima filter opsional `ALL`/`ITEM_REQUEST`/`STOCK_TRANSFER`/`PURCHASE_REQUEST`/`PURCHASE_ORDER`/`SHIPMENT`/`GOODS_RECEIPT`/`VENDOR_BILL`/`DEBIT_NOTE`/`STOCK_OPNAME`/`STOCK_WRITE_OFF`/`WASTE_MANIFEST`. Kueri kosong mengembalikan 12–15 dokumen terbaru sesuai filter.

### 13.2 Komponen Frontend

| Komponen | Tanggung jawab |
|---|---|
| `LineageSearchBar.tsx` | Pencarian debounce 300 ms, pil filter jenis dokumen, 15 dokumen terbaru saat fokus, kartu hasil dua baris. |
| `LineageSwimlaneGraph.tsx` | Kanvas DAG delapan kolom, banner **Three-Way Matching Triangle**, konektor bezier SVG, sorot jalur hover/klik, kartu fokus `ring-2 ring-blue-600`, tombol **Fokus ke Dokumen Ini** dan **Buka Halaman Dokumen**. |
| `LineageAuditMatrix.tsx` | Tiga tab: matriks item three-way, rincian pemenuhan cabang (IR → IT/PR), dan jejak audit dokumen. |
| `LineagePage.tsx` | Empat kartu KPI, orkestrasi query, dan sinkronisasi `type`/`id` ke URL. |

Kontrol kanvas: zoom 40%–200% (langkah 15%), indikator persentase, **Sesuaikan Layar**, **Atur Ulang Posisi** (100%), geser kanvas (`grab`/`grabbing`, ambang 5 px), dan zoom roda mouse yang berpusat pada kursor. Koordinat konektor dihitung ulang terhadap `getBoundingClientRect` dibagi level zoom agar tetap presisi saat digeser/diperbesar.

**Unduh Gambar** menyediakan PNG dan JPEG melalui `html-to-image` (`pixelRatio: 2`, latar `#FFFFFF`), menormalkan transformasi pan/zoom sementara, dan menamai berkas secara dinamis (`alur-dokumen-PO-202612-0274.png|jpg`) dengan toast *Gambar visualisasi berhasil diunduh*.

```mermaid
flowchart LR
    IR["IR<br/>Permintaan Barang"] -->|Transfer internal| IT["IT<br/>Tanpa PR"]
    IR -->|Diteruskan| PR["PR"]
    PR --> PO["PO<br/>Jangkar #1"]
    PO --> DO["DO / Surat Jalan"]
    DO --> GRN["GRN<br/>Jangkar #2"]
    GRN --> BILL["Faktur<br/>Jangkar #3"]
    GRN --> DN["Nota Debit"]
    GRN --> IT2["Transfer Pasca-GRN"]
    GRN --> WOF["Write-Off / Manifest B3"]
```

### 13.3 Verifikasi

- Go: `TestLineageItemRequestSplitsIntoTransitAndPurchaseRequest`, `TestLineagePurchaseOrderConsolidatesRequestsReceiptsAndBill`, `TestLineageStockTransferWithManyUpstreamRequests` PASS.
- Playwright `delivery-and-lineage.spec.ts`: 9/9 PASS — mencakup pencarian/pil filter, empat KPI, delapan tahap + banner segitiga, zoom, unduh PNG & JPEG, fokus dokumen, dan tiga tab matriks, sekaligus memastikan tidak ada UUID mentah, garis bawah, atau dump JSON.

## 14. Pengiriman & POD Perangkat (Gelombang 2)

`delivery.shipment_items` kini menyimpan `device_id`, `device_name`, dan `device_type` untuk baris perangkat. Pencarian referensi (`GET /delivery/references/search`) dan rincian referensi (`PO`/`GRN`/`TRANSFER`/`DEBIT NOTE`) mengembalikan metadata perangkat (`device_id`, `device_type`, `device_name`, `serial_number`, plus alias kompatibel `device_serial_number`) sehingga surat jalan menampilkan nama unit, kode `DEV-...`/`DEV`, dan nomor seri alih-alih baris kosong.

- **Rincian referensi perangkat:** `STOCK_TRANSFER`, `PURCHASE_ORDER`, `GOODS_RECEIPT`, dan `DEBIT_NOTE` mengisi `item_name = COALESCE(device_name, 'Perangkat')` dan `item_code = COALESCE(device_code, 'DEV')`. Baris `DEVICE` pada `STOCK_TRANSFER` memakai `quantity_reference = 1` dan `remaining_quantity = 1` hanya bila belum ada surat jalan aktif untuk `stock_transfer_item_id`/`device_id` tersebut.
- **Validasi pembuatan surat jalan:** `INTERNAL_TRANSFER` (transfer/manual) mewajibkan `device_id` valid di `master.devices`, mengisi otomatis nama/tipe/serial/satuan `PCS`, dan mengunci `quantity_shipped = 1`. `EXTERNAL_INBOUND` (PO sebelum GRN) mengizinkan `device_id = NULL` dengan `device_name` dari PO; migrasi `20261223120000_delivery_device_item_reference` memastikan constraint item `DEVICE` menerima baris tersebut.
- **Frontend:** modal buat surat jalan menyalin penuh metadata perangkat dari rincian referensi, menampilkan badge **Perangkat** + kode + `SN: ...`, mengunci kuantitas 1 saat `device_id` terisi, menyediakan opsi **Unit Perangkat** pada mode Input Manual (sumber `GET /api/v1/master/devices`), serta mengganti label `PT Pengirim` menjadi **PT Pembeli / Penerima** untuk `EXTERNAL_INBOUND` dengan auto-isi `company_id` dari dokumen. Modal detail surat jalan menampilkan badge jenis item **Perangkat** dan nomor seri.
- Rekonsiliasi surat jalan mencocokkan baris perangkat berdasarkan `device_id`.
- Bukti terima (POD) dengan unit perangkat rusak memindahkan unit ke cabang tujuan berstatus `MAINTENANCE` dan membuka WOF e-waste non-stok yang menunjuk ke surat jalan/transfer.
- Kode perangkat `DEV-...` ikut tampil pada kartu alur dokumen dan matriks item.

Pengujian Go: `TestDeviceTransitDamageCreatesMaintenanceWriteOff` (transfer → POD rusak → MAINTENANCE + WOF), `TestDeviceShipmentFromStockTransfer` (perangkat terdaftar, kuantitas 1, sisa menjadi 0 setelah surat jalan aktif), dan `TestDeviceShipmentFromPurchaseOrderBeforeGRN` (PO tanpa unit fisik, `device_id` kosong, nama perangkat terbawa) — PASS. Gate `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/modules/...`, `npm run -s build`, rebuild Docker, dan Playwright `delivery-and-lineage.spec.ts` 11/11 PASS.

## 15. Status Penagihan Surat Jalan & Faktur Ekspedisi (Finalisasi Sprint 3 — Des 2026)

- `GET /api/v1/delivery/shipments` menerima filter `unbilled_freight=true` yang hanya mengembalikan surat jalan berarmada `EXTERNAL`, belum dibatalkan, belum memiliki klaim aktif pada `purchasing.vendor_bill_shipments`, dan memiliki ongkos kirim `BUYER > 0`.
- Setiap baris/detail membawa `billing_status` (`UNBILLED`/`BILLED`), `billing_status_label` (`Belum Ditagih`/`Sudah Ditagih`), `freight_bill_id`, dan `freight_bill_number` dari klaim aktif faktur non-`CANCELLED`.
- Halaman `/logistics/shipments` menampilkan badge **Belum Ditagih**/**Sudah Ditagih** beserta tautan ke faktur (`BILL-...`), filter **Status Penagihan**, label **Armada Internal** untuk kurir `INTERNAL`, dan tombol **Buat Faktur Ekspedisi** (izin `purchasing:bill:create`) pada detail surat jalan eksternal belum ditagih dengan ongkos kirim > 0. Tombol mengarah ke `/purchasing/bills?create_freight_shipment_id=<id>` untuk prefill modal faktur ekspedisi.
- Detail surat jalan menampilkan baris status penagihan dengan nomor faktur ekspedisi tertaut; faktur ekspedisi yang dibatalkan merilis klaim sehingga surat jalan kembali berstatus `Belum Ditagih` dan dapat ditagihkan ulang.
- Verifikasi live `[UJI-ACC-FIX]`: `SHP-202612-0016` tampil `Belum Ditagih` + tombol **Buat Faktur Ekspedisi** + prefill modal; `SHP-202612-0011` berstatus `Sudah Ditagih` dengan tautan `BILL-202612-0027`; `SHP-202612-0015` menampilkan **Armada Internal** tanpa tombol faktur ekspedisi — PASS tanpa error konsol/HTTP 500.
