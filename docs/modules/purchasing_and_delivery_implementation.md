# Implementasi Terpadu Purchasing & Delivery (Sprint 3.3)

> **Status:** ✅ Selesai dan tervalidasi
> **PRD Acuan:** `docs/prd/016_prd_sprint_3_3_delivery_item_request_dan_lineage.md`
> **Dokumen Pendamping:** `purchasing_module_implementation.md`, `delivery_module_implementation.md`
> **Tanggal Verifikasi:** 13 Desember 2026

Dokumen ini merangkum arsitektur skema, alur bisnis, kontrak API, matriks RBAC, hasil verifikasi, dan panduan operasional untuk rangkaian **Permintaan Barang Cabang → Transfer/Pembelian → Penerimaan → Pengiriman → Faktur → Retur → Alur Dokumen**.

---

## 1. Arsitektur & Sebaran Skema

| Skema | Peran pada Sprint 3.3 |
| :--- | :--- |
| `inventory` | `item_requests`, `item_request_items`, `item_request_fulfillments`, `stock_transfers` (auto-draft FIFO), audit permintaan barang |
| `purchasing` | `vendor_discount_rules`, `purchase_order_applied_discounts`, `purchase_request_order_links`, kolom diskon/termin pada `purchase_orders`, faktur & nota debit |
| `delivery` | `shipments`, `shipment_items`, `freight_costs`, `cost_allocations`, `proof_of_deliveries`, `delivery_audit_logs` |
| `master` | `outlets` (`is_central_warehouse`), `products`, `ingredients`, `units`, `vendors`, `couriers`, `companies`, `departments` |
| `iam` | `permissions`, `role_permissions` (21 izin baru untuk 7 peran) |
| `logs` | Audit terpusat modul lain |

### 1.1 Peta Relasi Inti

```mermaid
erDiagram
    inventory_item_requests ||--o{ inventory_item_request_items : "rincian"
    inventory_item_requests ||--o{ inventory_item_request_fulfillments : "riwayat pemenuhan"
    inventory_item_request_fulfillments }o--o| inventory_stock_transfers : "transfer otomatis"
    inventory_item_request_fulfillments }o--o| purchasing_purchase_requests : "PR otomatis"
    inventory_stock_transfers }o--o| purchasing_purchase_orders : "PO sumber (FIFO)"
    inventory_stock_transfers }o--o| delivery_shipments : "surat jalan transfer"
    purchasing_purchase_orders ||--o{ purchasing_goods_receipts : "penerimaan"
    purchasing_purchase_orders ||--o{ delivery_shipments : "surat jalan PO"
    purchasing_vendor_discount_rules ||--o{ purchasing_purchase_order_applied_discounts : "diterapkan"
    purchasing_purchase_orders ||--o{ purchasing_vendor_bills : "faktur"
    purchasing_vendor_bills ||--o{ purchasing_debit_notes : "retur"
    delivery_shipments ||--o{ delivery_freight_costs : "biaya"
    delivery_shipments ||--o{ delivery_cost_allocations : "landed cost"
    delivery_shipments ||--o| delivery_proof_of_deliveries : "bukti terima"
```

**Kunci hibrid:** seluruh tabel `master.*` memakai `INT IDENTITY`; tabel transaksional (`inventory`, `purchasing`, `delivery`) memakai `UUID`; audit `BIGINT IDENTITY`.

---

## 2. Alur Bisnis Terpadu

### 2.1 Permintaan Barang Cabang (Triage, Substitusi, Pemisahan Kewenangan)

```mermaid
sequenceDiagram
    autonumber
    participant Staf as Staf/Apoteker Cabang
    participant BM as Branch Manager
    participant HO as Head Office
    participant Inv as Inventory (Triage)
    participant Pur as Purchasing
    participant Sys as Sistem

    Staf->>Sys: Buat IR (DRAFT) + item, unit, urgensi
    Staf->>Sys: Ajukan (SUBMITTED)
    alt Pembuat adalah Branch Manager outlet
        Sys->>Sys: Auto-skip L1 → VALIDATED_BY_MANAGER
    else Bukan Branch Manager
        BM->>Sys: Validasi (VALIDATED_BY_MANAGER)
    end
    HO->>Sys: Setujui (APPROVED)
    Inv->>Sys: Buka triage (Real ATP gudang pusat)
    alt Stok pusat cukup
        Inv->>Sys: Fulfill STOCK_TRANSFER → draf stock_transfers REQUESTED
    else Sebagian/kosong
        Inv->>Sys: Fulfill PURCHASE_REQUEST → PR SUBMITTED (purpose OUTLET_REQUISITION)
    end
    opt Item berbeda
        Inv->>Sys: Substitusi + substitution_reason (wajib)
    end
    Sys-->>Staf: Status PARTIALLY_FULFILLED / FULFILLED + audit
```

- Triage selalu menampilkan **Real ATP gudang pusat** (`is_central_warehouse = true`) dan opsi cabang sumber alternatif.
- Status yang diizinkan: `DRAFT`, `SUBMITTED`, `VALIDATED_BY_MANAGER`, `APPROVED`, `PARTIALLY_FULFILLED`, `FULFILLED`, `REJECTED`, `CANCELLED`.
- Substitusi selalu dihitung dari perbedaan `product_id`/`ingredient_id` asli vs terpenuhi dan disimpan di `item_request_fulfillments` (`is_substituted`, `substitution_reason`).
- Kewenangan dieksekusi lewat permission: `inventory:item_request:fulfill_transfer` (transfer saja) vs `purchasing:request:fulfill_full` (transfer + PR).

### 2.2 Auto-Draft Transfer FIFO saat GRN Gudang Pusat

```mermaid
sequenceDiagram
    autonumber
    participant Pur as Purchasing
    participant GRN as Penerimaan (Gudang Pusat)
    participant Sys as Sistem
    participant Inv as Inventory

    Pur->>GRN: Posting GRN (bisa parsial)
    GRN->>Sys: Kuantitas diterima per item (satuan dasar)
    Sys->>Sys: Kumpulkan IR APPROVED/PARTIALLY_FULFILLED di cabang lain
    Sys->>Sys: Urutkan FIFO: urgensi, needed_by_date, created_at
    Sys->>Sys: Alokasikan kuantitas fisik → sisa permintaan
    Sys->>Inv: Buat stock_transfers DRAFT per IR (source PO, priority_rank)
    Sys->>Inv: Tulis item_request_fulfillments (channel STOCK_TRANSFER)
    Sys->>Inv: Update quantity_transferred & status IR
    Inv-->>Pur: Draf transfer siap disetujui/dikirim
```

- Draf dibentuk di transaksi yang sama dengan posting GRN (`DBTX`), memakai kuantitas **fisik diterima** — bukan kuantitas PO — sehingga pengiriman parsial tidak menggelembungkan alokasi.
- Setiap draf menyimpan `source_purchase_order_id`, `item_request_id`, dan `priority_rank` sehingga panel reprioritas dapat menelusuri asal kuota.
- **Kunci stok pusat:** setiap draf langsung membuat `inventory.stock_reservations` (`reservation_type = 'TRANSFER'`, `source_type = 'TRANSFER'`, `reference_number = nomor transfer`, kedaluwarsa 48 jam) dan menaikkan `reserved_quantity`, sehingga transaksi lain tidak dapat memakai kuota yang sudah dijanjikan. Saat transfer disetujui, reservasi milik transfer itu dideteksi lebih dulu: ATP dihitung dengan menambahkan kembali kunci sendiri dan reservasi tidak dibuat ulang (tidak ada kunci ganda).
- **Reprioritas cabang:** panel **Distribusi Alokasi Otomatis** pada detail GRN menampilkan seluruh draf beserta cabang peminta. Kepala Inventori dapat menggeser prioritas lewat tombol naik/turun; backend menghitung ulang pembagian FIFO tanpa mengubah total stok terkunci, memindahkan progres `quantity_transferred`, menghapus draf yang kuotanya menjadi nol beserta reservasinya, dan mencatat audit pada PO serta setiap transfer.

### 2.3 Empat Diskon Pembelian & Dampak HPP

| Kategori | Dasar | Dampak |
| :--- | :--- | :--- |
| `ITEM_LINE_DISCOUNT` | Baris item (produk/bahan/satuan) | Memotong `discount_amount` baris → `base_unit_cost` GRN |
| `MINIMUM_QUANTITY_TIER` | `quantity_ordered ≥ minimum_quantity` | Dipilih yang paling menguntungkan per baris |
| `MINIMUM_ORDER_AMOUNT` | `subtotal ≥ minimum_order_amount` | Didistribusikan proporsional `BY_VALUE` ke baris sehingga HPP ikut turun |
| `EARLY_PAYMENT_TERM` | Termin `n/30` vs `d/10` | Informasi termin di PO; diskon dihitung saat pelunasan faktur |

Urutan kalkulasi (`validateAndPricePurchaseOrder`):
1. Diskon baris & tier kuantitas (ambil nilai terbaik, atau override manual).
2. Diskon nilai pesanan minimum dihitung dari subtotal bersih.
3. Diskon pesanan dialokasikan proporsional ke tiap baris, lalu PPN dihitung dari DPP bersih.
4. GRN memakai harga satuan **setelah seluruh diskon** sebagai `base_unit_cost` lapisan valuasi.
5. Faktur pemasok memakai `early_payment_deadline_date`; pelunasan tepat waktu mencatat `early_payment_discount_taken_amount` tanpa mengubah lapisan valuasi.

### 2.4 Surat Jalan, Biaya, dan Landed Cost

```mermaid
sequenceDiagram
    autonumber
    participant Ops as Logistik
    participant Del as Delivery
    participant Inv as Inventory
    participant Fin as Keuangan

    Ops->>Del: Buat surat jalan (referensi PO/GRN/Transfer)
    Ops->>Del: Tambah komponen biaya (BASE_FREIGHT, asuransi, dll.)
    Ops->>Del: Tandai siap kirim → Berangkatkan
    Del->>Inv: Status transfer → IN_TRANSIT (bila referensi transfer)
    Ops->>Del: Catat bukti terima (nama, kondisi, rusak)
    Del->>Inv: Transfer COMPLETED (mutasi tetap dari modul transfer)
    Ops->>Del: Alokasi ongkir (BY_QUANTITY/BY_WEIGHT/BY_VOLUME/BY_VALUE)
    Del->>Inv: cost_adjustments FREIGHT + unit_cost valuation_layers
    Inv-->>Fin: HPP final per batch siap dipakai penjualan
```

### 2.5 Alur Dokumen Terpadu (Lineage)

Endpoint `GET /api/v1/supply-chain/lineage?document_type=...&document_id=...` menelusuri graf **dua arah**:

```
ITEM_REQUEST ─┬─ STOCK_TRANSFER ── SHIPMENT
              └─ PURCHASE_REQUEST ── PURCHASE_ORDER ─┬─ GOODS_RECEIPT ── VENDOR_BILL ── DEBIT_NOTE
                                                     └─ SHIPMENT
```

- Setiap node memuat nomor, status, tanggal, cabang, vendor, dan nominal; edge diberi label relasi Bahasa Indonesia ("Dikirim melalui surat jalan", "Diterima menjadi", dll.).
- Timeline peristiwa diurutkan berdasarkan tanggal dokumen.
- Halaman `/supply-chain/lineage` memakai filter 12 kolom (jenis dokumen + pemilih dokumen + Reset Filter) dan dapat dibuka langsung dari tombol **Lihat Alur Dokumen** pada detail PO, GRN, faktur, nota debit, transfer, dan surat jalan.
- Label purpose/urgency diterjemahkan di backend (mis. `OUTLET_REPLENISHMENT / URGENT` → `Penambahan Stok Cabang / Mendesak`) agar UI bebas underscore.

---

## 3. Kontrak API Ringkas

### 3.1 Permintaan Barang (`/inventory`)

| Metode | Path | Permission |
| :--- | :--- | :--- |
| GET | `/inventory/item-requests` | `inventory:item_request:read` |
| GET | `/inventory/item-requests/triage` | `inventory:item_request:triage` |
| POST | `/inventory/item-requests` | `inventory:item_request:create` |
| POST | `/inventory/item-requests/:id/{submit,validate,approve,reject,cancel,forward}` | sesuai tahap |
| POST | `/inventory/item-requests/:id/fulfill` | `inventory:item_request:fulfill_transfer` |

### 3.2 Diskon Vendor (`/purchasing`)

| Metode | Path | Permission |
| :--- | :--- | :--- |
| GET | `/purchasing/discounts` | `purchasing:discount:read` |
| GET | `/purchasing/discounts/options` | `purchasing:discount:read` |
| POST | `/purchasing/discounts` | `purchasing:discount:create` |
| PUT | `/purchasing/discounts/:id` | `purchasing:discount:create` |
| POST | `/purchasing/discounts/:id/toggle` | `purchasing:discount:toggle` |

### 3.3 Distribusi FIFO Otomatis (`/purchasing`)

| Metode | Path | Permission |
| :--- | :--- | :--- |
| GET | `/purchasing/orders/:id/auto-draft-distribution` | `purchasing:order:read` |
| POST | `/purchasing/orders/:id/auto-draft-distribution/reprioritize` | `inventory:transfer:approve` |

### 3.4 Pengiriman (`/delivery`) & Lineage (`/supply-chain`)

Lihat `delivery_module_implementation.md` §5 dan `GET /supply-chain/lineage` (`supply_chain:lineage:read`).

---

## 4. Matriks RBAC

| Peran | Delivery | Item Request | Diskon Vendor | Lineage |
| :--- | :--- | :--- | :--- | :--- |
| `SUPER_ADMIN`, `HO_MANAGER` | penuh | penuh + setujui HO | penuh | ✅ |
| `INVENTORY_MGR` | penuh | triage, transfer, validasi, setujui | baca | ✅ |
| `PROCUREMENT_MGR` | penuh kecuali batal | triage + `fulfill_full` | penuh | ✅ |
| `FINANCE_MGR` | baca + audit | — | baca | ✅ |
| `BRANCH_MGR` | baca + bukti terima | buat + validasi | — | ✅ |
| `APOTEKER`, `PERAWAT` | baca + bukti terima | buat + baca | — | ✅ |

Izin disinkronkan otomatis dari registry Go saat startup, sehingga kode di migrasi harus identik dengan `iam.RegisterGeneratedResources`.

---

## 5. Hasil Verifikasi

| Gate | Perintah | Hasil |
| :--- | :--- | :--- |
| Migrasi | up → down → up | ✅ Bersih, idempoten |
| Seeder | `backend/seeds/delivery_item_request_seed.sql` dijalankan 2× | ✅ Idempoten |
| Build | `go build ./...` | ✅ PASS |
| Vet | `go vet ./...` | ✅ PASS |
| Test | `DATABASE_URL=... go test -v ./internal/modules/...` | ✅ PASS |
| Frontend | `npm run -s build` | ✅ PASS |
| E2E Purchasing | `npx playwright test e2e/purchasing-module.spec.ts` | ✅ 7/7 PASS |
| E2E Delivery & Lineage | `npx playwright test e2e/delivery-and-lineage.spec.ts` | ✅ 7/7 PASS |

**Test integrasi baru Sprint 3.3:**

| Test | Cakupan |
| :--- | :--- |
| `TestPurchaseOrderDiscountCategoriesAndCostOfGoodsSold` | 4 kategori diskon, total diskon 334.000, HPP 13.883,3333/unit, diskon pembayaran cepat informasional |
| `TestFreightAllocationFourMethods` | 4 metode, total persis = biaya, proporsi benar, pembulatan ke baris terakhir |
| `TestFreightAllocationRejectsUnknownMethodAndZeroBasis` | Metode tak dikenal & basis nol ditolak |
| `TestItemRequestTriageSubstitutionAndRouting` | Substitusi + alasan, transfer 4 unit + PR 6 unit, status `FULFILLED`, audit |
| `TestFifoAutoDraftTransferOnPartialCentralReceipt` | GRN parsial 4/10 → draf transfer 4 unit, `priority_rank = 1`, reservasi stok pusat `ACTIVE`, pemenuhan & status IR, persetujuan tanpa reservasi ganda |
| `TestAutoDraftDistributionReprioritization` | Dua cabang, penerimaan 5/10 → kuota 4/1, reprioritas menukar kuota menjadi 5/0, draf kosong dihapus, reservasi & status IR ikut menyesuaikan |
| `TestLineageTraversesItemRequestToShipment` | Graf dua arah IR → transfer → surat jalan + timeline |

**Cakupan E2E baru:**

- *Pengiriman:* 4 KPI, grid filter 12 kolom + rentang tanggal, sorting ASC → DESC → default, pembuatan surat jalan dari referensi, toast auto-dismiss ≈2.500 ms, tambah biaya, pratinjau `BY_WEIGHT`, manifest → berangkat → bukti terima (`DELIVERED`), modal ringkas `max-w-5xl`.
- *Permintaan barang:* filter cabang, detail ringkas, penolakan dengan alasan wajib (tombol konfirmasi terkunci hingga alasan diisi).
- *Triage:* filter cabang, modal pemenuhan dengan dua saluran dan pemilih item pengganti.
- *Lineage:* graf dari surat jalan, tanpa UUID/JSON/underscore.
- *Diskon vendor:* 4 kategori tampil human-readable, pembuatan aturan termin, detail, penonaktifan via konfirmasi, toast 2.500 ms.
- *Distribusi FIFO:* panel **Distribusi Alokasi Otomatis** tampil pada detail penerimaan yang sudah diposting beserta pesan panduan ketika belum ada draf.

---

## 6. Panduan Operasional

1. **Cabang mengajukan kebutuhan:** `/inventory/item-requests` → **Buat Permintaan** → pilih cabang/departemen, urgensi, tanggal perlu tiba, dan item.
2. **Validasi & persetujuan:** Branch Manager memvalidasi; Head Office menyetujui. Permintaan yang ditolak wajib beralasan.
3. **Triage pusat:** `/inventory/item-requests/triage` → periksa Real ATP → **Proses** → pilih **Transfer Stok Antar-Cabang** atau **Permintaan Pembelian**; isi item pengganti + alasan bila substitusi.
4. **Diskon vendor:** `/purchasing/discounts` → **Tambah Aturan Diskon** → pilih salah satu dari 4 kategori, atur nilai/termin, aktifkan. Diskon otomatis dihitung saat PO divalidasi.
5. **Penerimaan pusat:** posting GRN di `/purchasing/receipts`; draf transfer FIFO terbentuk otomatis untuk cabang peminta beserta kunci stok pusat. Buka **Detail** penerimaan untuk menggeser prioritas cabang pada panel **Distribusi Alokasi Otomatis** selama draf belum disetujui.
6. **Pengiriman:** `/logistics/shipments` → buat surat jalan → tambah biaya → manifest → berangkatkan → catat bukti terima.
7. **Alokasi ongkir:** pilih metode (kuantitas/berat/volume/nilai) → pratinjau → terapkan ke HPP.
8. **Penelusuran & audit:** **Lihat Alur Dokumen** di setiap detail dokumen, serta `/purchasing/audit-logs`, `/logistics/audit-logs`, dan `/inventory/audit-logs` untuk jejak perubahan tanpa UUID mentah, JSON, atau underscore.

## 7. Sinkronisasi Alur Pengadaan–Distribusi (Desember 2026)

Penyempurnaan ini menyatukan kontrak antar-modul agar satu baris Item Request dapat dilacak hingga barang fisik diterima:

1. **Alokasi M:N** — `inventory.item_request_purchase_request_links` dan `inventory.item_request_transfer_links` mencatat kuantitas yang dialokasikan per baris. Satu IR dapat dipecah ke beberapa PR/Transfer, dan satu PR/Transfer dapat memuat banyak IR.
2. **Status IR berbasis fisik** — `PROCESSING` diberikan saat alokasi dibuat; `PARTIALLY_FULFILLED`/`FULFILLED` hanya setelah `quantity_delivered` bertambah dari penerimaan transfer.
3. **Rollback dua arah** — penolakan/pembatalan PR maupun transfer menandai tautan, mengembalikan kuantitas, dan menghitung ulang status IR dalam satu transaksi. Audit ditulis pada transaksi yang sama.
4. **Delivery sebagai SSOT** — modul `delivery` memegang seluruh surat jalan `STOCK_TRANSFER`; inventory hanya menyediakan mutasi stok dan sinkronisasi kuantitas diterima. Tabel surat jalan lama dihapus setelah migrasi data.
5. **Lineage & pencarian** — perbaikan join `goods_receipt_id` membuat seluruh delapan tipe dokumen dapat ditelusuri, dan endpoint pencarian tunggal menggantikan dua dropdown pada halaman Alur Dokumen.
6. **Konsistensi UI** — toast global Filament-style (putih solid, aksen kiri, auto-dismiss 2,5 detik), anti-backdate `needed_by_date`, enum tujuan IR yang seragam, serta sidebar yang hanya menyorot menu paling spesifik.

### 7.1 Matriks Dampak Lintas Modul
| Perubahan | Inventory | Purchasing | Delivery |
| :--- | :--- | :--- | :--- |
| Tautan M:N IR | `item_request_*_links` | `source_item_request_numbers` pada PR | — |
| Siklus IR | `quantity_delivered`, status `PROCESSING` | rollback tautan & kuantitas | sinkron saat deliver |
| Surat jalan transfer | hapus tabel lama | — | `shipment_items.stock_transfer_item_id` |
| Lineage | transfer & IR | PR/PO/GRN/BILL/DN | shipment |

## 8. Jembatan POD → GRN & Combobox Dokumen Terpadu (Desember 2026)

Alur fisik penerimaan barang pusat kini tersambung langsung dari bukti terima
surat jalan tanpa input ganda:

1. **Pencarian referensi lintas tipe** — `GET /delivery/references/search`
   (default `ALL`) mengembalikan Transfer Stok, Pesanan Pembelian, Penerimaan
   Barang, dan Nota Debit beserta `inferred_shipment_scope`, label status, jumlah
   item, dan nominal. Form **Buat Surat Jalan** memakai satu combobox AJAX
   `DebouncedDocumentSelect` + opsi *Tanpa Dokumen Referensi (Input Manual)*.
2. **Surat jalan dari PO** — memilih PO pada form surat jalan mengisi cakupan
   `EXTERNAL_INBOUND`, vendor, cabang tujuan, dan item secara otomatis. Setelah
   `DELIVERED`, detail surat jalan maupun detail PO menampilkan tombol
   **Lanjut Buat Penerimaan Barang (GRN)** ke
   `/purchasing/receipts?purchase_order_id=<po_id>&shipment_id=<shp_id>`.
3. **Prefill & kunci ongkir** — modal GRN terbuka otomatis, kuantitas diterima/
   baik/ditolak diambil dari POD (`quantity_received`/`quantity_damaged`), dan
   bila PO sudah memiliki ongkos kirim di modul pengiriman (`has_delivery_freight`)
   maka input ongkos kirim GRN dikunci ke Rp 0 dengan banner nomor surat jalan.
   Backend menolak `shipping_cost > 0` dengan HTTP 400 untuk mencegah HPP ganda.
4. **Faktur & retur berbasis dokumen** — form **Catat Faktur Pemasok** mencari PO
   yang dapat ditagih via `/purchasing/bills/options`, sedangkan form **Buat Nota
   Debit** mencari GRN terposting yang batch-nya masih tersisa via
   `/purchasing/receipts/returnable` dan memakai `available_batch_quantity`
   sebagai batas retur.

```mermaid
flowchart LR
    PO["PO Disetujui"] --> SHP["Surat Jalan<br/>EXTERNAL_INBOUND"]
    SHP -->|POD 4 baik / 1 rusak| DEL["Status DELIVERED"]
    DEL -->|Lanjut Buat GRN| GRN["Form GRN<br/>prefill POD + ongkir Rp 0"]
    GRN -->|Posting| STOK["Stok Batch & HPP"]
    STOK --> BILL["Faktur Pemasok<br/>bills/options"]
    STOK --> DN["Nota Debit<br/>receipts/returnable"]
```

Verifikasi: `TestReferenceSearchAcrossDocumentTypes`,
`TestPurchaseOrderDocumentOptionsPODPrefillAndFreightGuard`,
`TestBillingOptionsAndReturnableGRNSearch` PASS; Playwright
`delivery-and-lineage.spec.ts` 8/8, `purchasing-module.spec.ts` 9/9, dan
`inventory-module.spec.ts` 19/19 PASS.

## 9. Visualisasi Alur Dokumen Terpadu Delapan Tahap (Desember 2026)

Peta alur dokumen (`/supply-chain/lineage`, alias `/purchasing/three-way-matching`) kini menampilkan **delapan tahap horizontal** yang menyatukan seluruh siklus permintaan hingga limbah B3:

1. **Item Request (IR)** — permintaan barang cabang.
2. **Item Transit (Internal)** — pemenuhan dari stok pusat *tanpa PR*.
3. **Purchase Request (PR)** — kebutuhan yang diteruskan ke pengadaan.
4. **Purchase Order (PO)** — jangkar #1 three-way matching.
5. **DO & GRN (1:1 Kirim)** — jangkar #2; setiap surat jalan dipasangkan dengan penerimaan barangnya.
6. **Faktur & Nota Debit** — jangkar #3; nilai tagihan dan kredit retur per item.
7. **Distribusi Pasca-GRN** — transfer stok ke cabang tujuan.
8. **Limbah B3 & Write-Off** — pemusnahan stok dan manifest pengangkutan.

Ringkasan empat KPI dihitung dari dokumen yang benar-benar terhubung: jumlah dokumen + rincian per jenis, status three-way matching beserta persentase kecocokan item, total nilai pengadaan + status penagihan, serta jumlah cabang tujuan + nilai nota debit/pemusnahan. Matriks bawah menyediakan tiga sudut pandang: kecocokan item PO↔GRN↔Faktur, rincian pemenuhan IR melalui transfer vs pengadaan, dan jejak audit kronologis lintas dokumen.

Kanvas interaktif mendukung zoom 40%–200%, geser, sesuaikan layar, atur ulang posisi, sorot jalur relasi, fokus ke dokumen lain, dan unduh PNG/JPEG. Seluruh label memakai Bahasa Indonesia formal tanpa garis bawah, UUID mentah, atau dump JSON.

```mermaid
flowchart TB
    subgraph Hulu
      IR[IR] --> IT[IT]
      IR --> PR[PR]
    end
    subgraph Pengadaan
      PR --> PO[PO]
    end
    subgraph Penerimaan
      PO --> DO[DO]
      DO --> GRN[GRN]
    end
    subgraph Keuangan
      GRN --> BILL[Faktur]
      GRN --> DN[Nota Debit]
    end
    subgraph Hilir
      GRN --> TRF[Transfer Pasca-GRN]
      GRN --> WOF[Write-Off & Manifest B3]
    end
```

Verifikasi: `go build`/`go vet`/`go test ./internal/modules/...` PASS; `npm run -s build` PASS; Playwright `delivery-and-lineage.spec.ts` **9/9 PASS**.
