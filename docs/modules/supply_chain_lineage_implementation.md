# Implementasi Alur Dokumen Rantai Pasok (Supply Chain Lineage)

> **Status:** ✅ Selesai dan tervalidasi
> **PRD Acuan:** `docs/prd/016_prd_sprint_3_3_delivery_item_request_dan_lineage.md`
> **Dokumen Pendamping:** `delivery_module_implementation.md`, `purchasing_and_delivery_implementation.md`, `item_request_triage_implementation.md`
> **Tanggal Verifikasi:** 17 Desember 2026

Dokumen ini menjelaskan arsitektur, model data, diagram alur, kontrak API, matriks RBAC, dan panduan penggunaan halaman **Alur Dokumen Terpadu** — fitur penelusuran dua arah yang menghubungkan sebelas jenis dokumen rantai pasok dalam satu kanvas delapan tahap (*swimlane*) beserta matriks *three-way matching*.

---

## Daftar Isi

1. [Ringkasan](#1-ringkasan)
2. [Arsitektur & Sebaran Skema](#2-arsitektur--sebaran-skema)
3. [Model Data: Sebelas Jenis Dokumen](#3-model-data-sebelas-jenis-dokumen)
4. [Delapan Tahap Swimlane](#4-delapan-tahap-swimlane)
5. [Diagram Alur Utama](#5-diagram-alur-utama)
6. [Traversal Graf Dua Arah (BFS)](#6-traversal-graf-dua-arah-bfs)
7. [Pencarian Dokumen (AJAX)](#7-pencarian-dokumen-ajax)
8. [Three-Way Matching](#8-three-way-matching)
9. [Matriks Item & Perspektif Dokumen](#9-matriks-item--perspektif-dokumen)
10. [Kontrak API](#10-kontrak-api)
11. [Migrasi & RBAC](#11-migrasi--rbac)
12. [Panduan UI](#12-panduan-ui)
13. [Catatan Implementasi & Selisih Spesifikasi](#13-catatan-implementasi--selisih-spesifikasi)
14. [Hasil Verifikasi](#14-hasil-verifikasi)

---

## 1. Ringkasan

Halaman Alur Dokumen mengambil **satu dokumen fokal** (*focal node*) yang dipilih pengguna, lalu menelusuri seluruh dokumen yang terhubung kepadanya — ke arah hulu maupun hilir — dan menampilkannya pada delapan tahap horizontal:

| Aspek | Keputusan Implementasi |
| :--- | :--- |
| Titik masuk dokumen | 11 jenis dokumen didukung (`ITEM_REQUEST` s/d `STOCK_OPNAME`) |
| Algoritma penelusuran | BFS (Breadth-First Search) dari dokumen fokal |
| Batas kedalaman | 8 tahap (`depth >= 8` berhenti mengembang) |
| Batas jumlah simpul | 120 dokumen per respons |
| Relasi | Empat kode relasi: `PROCUREMENT`, `INTERNAL_TRANSFER`, `BILLING`, `WASTE_OR_RETURN` |
| KPI | Empat kartu dinamis dihitung dari simpul hasil penelusuran |
| Matriks bawah | *Three-way matching*, pemenuhan per cabang, dan jejak audit terpadu |
| Izin | `supply_chain:lineage:read` |

Penelusuran berjalan **dua arah**: permintaan barang dapat ditelusuri maju hingga faktur pemasok, dan surat jalan/faktur dapat ditelusuri mundur hingga permintaan barang asal.

---

## 2. Arsitektur & Sebaran Skema

| Skema | Tabel yang dibaca fitur ini | Peran |
| :--- | :--- | :--- |
| `inventory` | `item_requests`, `item_request_items`, `stock_transfers`, `stock_transfer_items`, `stock_write_offs`, `stock_opnames` | Sumber dokumen permintaan, transfer, pemusnahan, opname |
| `purchasing` | `purchase_requests`, `purchase_request_items`, `purchase_request_order_links`, `purchase_orders`, `purchase_order_items`, `goods_receipts`, `goods_receipt_items`, `vendor_bills`, `vendor_bill_items`, `debit_notes` | Sumber dokumen pengadaan & penagihan |
| `delivery` | `shipments`, `shipment_items` | Sumber surat jalan |
| `waste` | `waste_manifests`, `waste_manifest_items` | Sumber manifest pengangkutan B3 |
| `master` | `outlets`, `products`, `ingredients`, `units`, `vendors` | Resolusi nama cabang, barang, satuan, pemasok |
| `logs` | audit terpusat | Matriks jejak audit terpadu |

### Penempatan kode

| Lapisan | Berkas | Simbol kunci |
| :--- | :--- | :--- |
| Domain | `backend/internal/modules/supplychain/domain/lineage.go` | `Node`, `Edge`, `LineageResult`, `LineageSummary`, `ThreeWayItem`, `ItemMatrices` |
| Repository | `backend/internal/modules/supplychain/repository/lineage_repository.go` | `(*Repository).Neighbors`, `(*Repository).LoadNode`, `(*Repository).SearchDocuments`, `LoadThreeWayItemRows` |
| Service | `backend/internal/modules/supplychain/service/lineage_service.go` | `(*Service).Lineage`, `(*Service).collectGraph`, `(*Service).SearchDocumentsFiltered`, `lineageStages`, `relationTypeCode`, `itemMatchStatus` |
| Handler | `backend/internal/modules/supplychain/handler/handler.go` | `(*Handler).Lineage`, `(*Handler).Search`, `RegisterRoutes` |
| Frontend | `frontend/src/modules/supplychain/` | `LineagePage.tsx`, `LineageSearchBar.tsx`, `LineageSwimlaneGraph.tsx`, `LineageAuditMatrix.tsx`, `api.ts`, `types.ts` |

---

## 3. Model Data: Sebelas Jenis Dokumen

Peta `supportedTypes` di `lineage_service.go` menjadi daftar putih (*whitelist*) jenis dokumen; jenis di luar daftar ditolak dengan galat `"jenis dokumen tidak dikenal"`.

| Kode Jenis | Label UI | Halaman Tujuan (`LINEAGE_DOCUMENT_PAGES`) |
| :--- | :--- | :--- |
| `ITEM_REQUEST` | Permintaan Barang | `/inventory/item-requests` |
| `PURCHASE_REQUEST` | Permintaan Pembelian | `/purchasing/requests` |
| `PURCHASE_ORDER` | Pesanan Pembelian | `/purchasing/orders` |
| `GOODS_RECEIPT` | Penerimaan Barang | `/purchasing/receipts` |
| `STOCK_TRANSFER` | Transfer Antar-Cabang | `/inventory/transfers` |
| `SHIPMENT` | Surat Jalan | `/logistics/shipments` |
| `VENDOR_BILL` | Faktur Pemasok | `/purchasing/bills` |
| `DEBIT_NOTE` | Nota Debit | `/purchasing/returns` |
| `STOCK_WRITE_OFF` | Pemusnahan Stok | `/waste/write-offs` |
| `WASTE_MANIFEST` | Manifest Pengangkutan B3 | `/waste/manifests` |
| `STOCK_OPNAME` | Stock Opname | `/inventory/opname` |

Setiap simpul (`Node`) membawa nomor dokumen, status, tanggal, nama cabang, nama pemasok, nilai, jumlah item, serta penanda `is_root` untuk dokumen fokal. **Tidak ada UUID yang diproyeksikan ke label kartu** — UI selalu menampilkan nomor dokumen dan nama entitas.

---

## 4. Delapan Tahap Swimlane

Definisi tahap tersimpan pada variabel `lineageStages` di `lineage_service.go` dan menjadi urutan kolom kanvas:

| Kunci Tahap | Judul | Subjudul |
| :--- | :--- | :--- |
| `STAGE_1_ITEM_REQUEST` | Item Request (IR) | Permintaan barang dari cabang |
| `STAGE_2_INTERNAL_TRANSIT` | Item Transit (Internal) | Terpenuhi Stok Pusat — Tanpa PR |
| `STAGE_3_PURCHASE_REQUEST` | Purchase Request (PR) | Kebutuhan yang diteruskan ke pengadaan |
| `STAGE_4_PURCHASE_ORDER` | Purchase Order (PO) | Jangkar #1 Three-Way Matching |
| `STAGE_5_DELIVERY_AND_RECEIPT` | DO & GRN (1:1 Kirim) | Jangkar #2 Three-Way Matching |
| `STAGE_6_BILLING_AND_DEBIT_NOTE` | Faktur & Nota Debit | Jangkar #3 Three-Way Matching |
| `STAGE_7_POST_GRN_DISTRIBUTION` | Distribusi Pasca-GRN | Transfer stok ke cabang tujuan |
| `STAGE_8_WASTE_AND_WRITE_OFF` | Limbah B3 & Write-Off | Pemusnahan stok dan manifest B3 |

Pengelompokan simpul ke tahap dilakukan oleh `buildLanes(nodes, order, postGRNTransfers)`; tahap 4–6 adalah tiga jangkar (*anchor*) *three-way matching*.

**Aturan Lajur 7 (`STAGE_7_POST_GRN_DISTRIBUTION`):** setiap simpul `STOCK_TRANSFER` ditempatkan di Lajur 7 bila memenuhi salah satu syarat:
1. memiliki `stock_transfers.source_purchase_order_id` (draf distribusi otomatis PO), **atau**
2. memiliki `stock_transfers.goods_receipt_id` (tautan eksplisit dari pintasan **Kirim ke Cabang (Item Transit)** pada detail GRN), **atau**
3. terhubung ke simpul `GOODS_RECEIPT` melalui *edge* hasil traversal (termasuk transfer manual yang unit perangkatnya berasal dari GRN tersebut).

`normalizeEdges` menormalkan arah panah agar selalu mengalir dari Tahap 5 (`GOODS_RECEIPT`) ke Tahap 7 (`STOCK_TRANSFER`) dengan label relasi **"Distribusi pasca-GRN"** dan kode relasi `INTERNAL_TRANSFER`.

---

## 5. Diagram Alur Utama

### 5.1 Kanvas delapan tahap (*swimlane*)

```mermaid
flowchart LR
  subgraph S1["Tahap 1 — Item Request (IR)"]
    IR["Permintaan Barang<br/>Diajukan cabang pemohon"]
  end
  subgraph S2["Tahap 2 — Item Transit (Internal)"]
    IT["Transfer Antar-Cabang<br/>Dipenuhi Stok Pusat"]
  end
  subgraph S3["Tahap 3 — Purchase Request (PR)"]
    PR["Permintaan Pembelian<br/>Turunan dari IR"]
  end
  subgraph S4["Tahap 4 — Purchase Order (PO)"]
    PO["Pesanan Pembelian<br/>Jangkar 1"]
  end
  subgraph S5["Tahap 5 — DO dan GRN"]
    SH["Surat Jalan<br/>Dokumen pengiriman"]
    GR["Penerimaan Barang<br/>Jangkar 2"]
  end
  subgraph S6["Tahap 6 — Faktur dan Nota Debit"]
    VB["Faktur Pemasok<br/>Jangkar 3"]
    DN["Nota Debit<br/>Koreksi harga atau retur"]
  end
  subgraph S7["Tahap 7 — Distribusi Pasca-GRN"]
    PT["Transfer Distribusi<br/>Ke cabang tujuan"]
  end
  subgraph S8["Tahap 8 — Limbah B3 dan Write-Off"]
    WO["Pemusnahan Stok"]
    WM["Manifest Pengangkutan B3"]
  end

  IR -->|"Alur Pengadaan"| PR
  IR -->|"Transfer Internal"| IT
  PR -->|"Alur Pengadaan"| PO
  PO -->|"Alur Pengadaan"| SH
  SH -->|"Alur Pengadaan"| GR
  GR -->|"Alur Pengadaan"| VB
  VB -->|"Penagihan"| DN
  GR -->|"Transfer Internal"| PT
  IR -->|"Limbah dan Retur"| WO
  WO -->|"Limbah dan Retur"| WM
```

Setiap panah pada gambar di atas adalah *edge* (`Edge{from_id, to_id, relation_type, relation_label}`) yang dihasilkan `(*Repository).Neighbors` lalu dinormalisasi `normalizeEdges`.

#### Traversal dua arah `GOODS_RECEIPT ↔ STOCK_TRANSFER`

`(*Repository).Neighbors` menemukan transfer hilir dari GRN melalui **dua jalur** (`UNION`/`OR`):

1. **Tautan kolom** — `inventory.stock_transfers.goods_receipt_id = <grn_id>`.
2. **Jejak unit perangkat** — `EXISTS (inventory.stock_transfer_items sti JOIN master.devices d ON d.id = sti.device_id WHERE sti.stock_transfer_id = st.id AND d.goods_receipt_id = <grn_id>)`.

Dari sisi `STOCK_TRANSFER`, query yang sama berjalan terbalik untuk menemukan `purchasing.goods_receipts` hulu. Keduanya menghasilkan edge berlabel **"Distribusi pasca-GRN"**.

Saat membuat transfer dari menu Inventori, `CreateTransfer` menerima `goods_receipt_id` opsional (divalidasi UUID dan keberadaannya di `purchasing.goods_receipts`). Bila kosong namun baris `DEVICE` menunjuk unit `master.devices` yang memiliki `goods_receipt_id`, layanan otomatis menyalin tautan tersebut ke `inventory.stock_transfers.goods_receipt_id` dalam transaksi `DBTX` yang sama.

```mermaid
sequenceDiagram
  participant UI as Detail GRN
  participant Transfer as Inventory Transfers
  participant Service as TransferService
  participant DB as PostgreSQL
  participant Lineage as SupplyChain Lineage
  UI->>Transfer: /inventory/transfers?create=1&goods_receipt_id=..&device_ids=..
  Transfer->>Service: POST /inventory/transfers (goods_receipt_id, device_id)
  Service->>DB: Validasi GRN + alokasi unit + simpan stock_transfers.goods_receipt_id
  DB-->>Service: transfer_number
  Lineage->>DB: Neighbors(GOODS_RECEIPT) via goods_receipt_id OR device.goods_receipt_id
  DB-->>Lineage: STOCK_TRANSFER (Distribusi pasca-GRN)
  Lineage-->>UI: Kartu transfer pada Lajur 7
```

### 5.2 Segitiga *Three-Way Matching*

```mermaid
flowchart TB
  PO["Pesanan Pembelian<br/>Kuantitas dan harga disepakati"] -->|"Cocokkan kuantitas diterima"| GRN["Penerimaan Barang<br/>Diterima gudang pusat"]
  GRN -->|"Cocokkan nilai tertagih"| BILL["Faktur Pemasok<br/>Nilai harus sama"]
  BILL -->|"Selisih dikoreksi"| DN["Nota Debit<br/>Potongan atau retur"]
  PO -->|"Tanpa faktur"| UNB["Status Belum Ditagih"]
  GRN -->|"Belum diterima"| PEND["Status Menunggu Penerimaan"]
```

Aturan status per baris barang (`itemMatchStatus` di `lineage_service.go`):

| Kondisi | Kode | Label UI |
| :--- | :--- | :--- |
| Belum ada faktur pemasok | `UNBILLED` | Belum Ditagih |
| Kuantitas GRN = 0 | `PENDING` | Menunggu Penerimaan |
| Nilai nota debit > 0 | `DISCREPANCY` | Selisih |
| \|Kuantitas PO − Kuantitas GRN\| > 0,0001 | `DISCREPANCY` | Selisih |
| Selain itu | `MATCHED` | Cocok |

---

## 6. Traversal Graf Dua Arah (BFS)

### 6.1 Algoritma

`(*Service).collectGraph` menjalankan BFS dari dokumen fokal dengan aturan berikut:

1. Antrian diisi dengan `(document_type, document_id, key)` dokumen fokal.
2. Untuk setiap simpul, panggil `(*Repository).Neighbors(ctx, db, documentType, id)` untuk mengambil tetangga **hulu dan hilir** sekaligus.
3. Tetangga yang bukan termasuk `supportedTypes`, ber-`id` kosong, atau sudah dikunjungi diabaikan.
4. Pengembangan berhenti bila `depth >= 8` **atau** `len(nodes) >= 120`.
5. `edges` dide-duplikasi lewat peta `edgeSeen`, lalu `normalizeEdges` mengatur arah panah mengikuti urutan tahap.

```mermaid
flowchart TB
  START["Dokumen fokal dipilih pengguna"] --> LOAD["LoadNode<br/>Muat simpul akar"]
  LOAD --> QUEUE["Antrian BFS berisi simpul akar<br/>Kedalaman 0"]
  QUEUE --> AMBIK["Ambil simpul pertama dari antrian"]
  AMBIK --> CEK["Kedalaman kurang dari 8 dan simpul kurang dari 120?"]
  CEK -->|"Tidak"| HENTI["Hentikan pengembangan simpul ini"]
  CEK -->|"Ya"| NEIGH["Neighbors<br/>Cari tetangga hulu dan hilir"]
  NEIGH --> SAH["Tetangga termasuk 11 jenis dokumen didukung?"]
  SAH -->|"Tidak"| AMBIK
  SAH -->|"Ya"| SIMPAN["Simpan simpul dan edge baru<br/>Kedalaman bertambah 1"]
  SIMPAN --> AMBIK
  HENTI --> LANES["buildLanes<br/>Kelompokkan ke 8 tahap"]
  AMBIK --> LANES
  LANES --> NORMAL["normalizeEdges<br/>Arahkan panah mengikuti tahap"]
  NORMAL --> TIGA["Matriks three-way, pemenuhan cabang, audit"]
  TIGA --> HASIL["LineageResult<br/>root, nodes, edges, lanes, summary, item_matrices"]
```

### 6.2 Klasifikasi kode relasi

Label relasi berbahasa Indonesia dipetakan ke kode relasi oleh `relationTypeCode`:

| Kunci pencarian pada label | Kode relasi | Warna garis UI |
| :--- | :--- | :--- |
| `limbah`, `manifest`, `pemusnahan`, `rusak`, `kedaluwarsa`, `retur`, `dikreditkan` | `WASTE_OR_RETURN` | Jingga, garis putus-putus |
| `transfer` | `INTERNAL_TRANSFER` | Hijau, garis putus-putus |
| `faktur`, `nota debit`, `tagih`, `kredit` | `BILLING` | Ungu, garis utuh |
| Selain itu (default) | `PROCUREMENT` | Biru, garis utuh |

Contoh label relasi yang dihasilkan repository: `Berasal dari permintaan barang`, `Dipenuhi melalui transfer`, `Dikonversi menjadi PO`, `Diterima melalui GRN`, `Ditagihkan melalui faktur`, `Retur dari penerimaan`, `Diangkut melalui manifest B3`, `Berasal dari stock opname`.

`normalizeEdges` juga menurunkan `PROCUREMENT` menjadi `INTERNAL_TRANSFER` bila salah satu ujung adalah `STOCK_TRANSFER`/`SHIPMENT`, dan menjadi `WASTE_OR_RETURN` bila salah satu ujung adalah `DEBIT_NOTE`/`STOCK_WRITE_OFF`/`WASTE_MANIFEST`/`STOCK_OPNAME`.

---

## 7. Pencarian Dokumen (AJAX)

Pencarian menggantikan pasangan *dropdown* lama. `LineageSearchBar` menunda permintaan 300 ms setelah pengguna berhenti mengetik, lalu memanggil `GET /supply-chain/lineage/search`.

```mermaid
sequenceDiagram
  actor P as Pengguna
  participant B as LineageSearchBar
  participant A as supplyChainApi
  participant H as Handler.Search
  participant S as Service.SearchDocumentsFiltered
  participant R as Repository.SearchDocuments

  P->>B: Ketik nomor dokumen atau nama pemasok
  B->>B: Tunda 300 ms (debounce) lalu reset halaman ke 1
  B->>A: searchDocuments(kata kunci, jenis, 15)
  A->>H: GET /api/v1/supply-chain/lineage/search
  H->>H: Baca parameter q, type, limit (default 15)
  H->>S: SearchDocumentsFiltered(ctx, q, type, limit)
  S->>S: resolveDocumentTypes (ALL atau daftar jenis)
  S->>R: SearchDocuments(ctx, db, q, documentTypes, limit)
  R-->>S: Baris dokumen ditemukan
  S-->>S: Sertakan document_type_label, status_label, status_tone
  S-->>H: []SearchResult
  H-->>P: Envelope 200 "hasil pencarian dokumen"
  P->>B: Pilih satu baris hasil
  B->>A: lineage({document_type, document_id})
  A->>H: GET /api/v1/supply-chain/lineage
  H->>S: Lineage(ctx, filter)
  S-->>P: LineageResult lalu kanvas delapan tahap dirender
```

Detail teknis:

- **Debounce:** 300 ms (`window.setTimeout` pada `LineageSearchBar` dan `ItemRequestTriagePage`).
- **Cache:** Tanstack Query `staleTime` 15 detik untuk hasil pencarian.
- **Filter jenis:** 11 opsi termasuk `ALL` (Semua Jenis) — Permintaan Barang, Permintaan Pembelian, Pesanan Pembelian, Penerimaan Barang, Transfer Antar-Cabang, Surat Jalan, Faktur Pemasok, Nota Debit, Opname, Write-Off, Manifest.
- **Sinkron URL:** pemilihan dokumen menulis `?type=...&id=...` ke URL sehingga tautan dapat dibagikan; tautan "Lihat Alur Dokumen" dari detail surat jalan/penerimaan membawa parameternya.

---

## 8. Three-Way Matching

Tiga jangkar dibangun dari simpul hasil BFS:

| Jangkar | Tahap | Sumber data |
| :--- | :--- | :--- |
| #1 Pesanan Pembelian | `STAGE_4_PURCHASE_ORDER` | `purchase_orders` yang terhubung |
| #2 Penerimaan Barang | `STAGE_5_DELIVERY_AND_RECEIPT` | `goods_receipts` 1:1 dengan surat jalan |
| #3 Faktur Pemasok | `STAGE_6_BILLING_AND_DEBIT_NOTE` | `vendor_bills` + `debit_notes` |

`ThreeWayMatching` mengembalikan tiga daftar nomor (`purchase_order_numbers`, `goods_receipt_numbers`, `vendor_bill_numbers`) yang ditampilkan sebagai pita segitiga di atas kanvas (`data-testid="three-way-banner"`).

### Ringkasan KPI (`LineageSummary`)

| Field | Kartu UI | Rumus |
| :--- | :--- | :--- |
| `connected_documents_count` + `connected_breakdown_label` | Dokumen Terhubung | Jumlah simpul BFS + rincian per jenis |
| `three_way_match_status`, `three_way_match_label`, `match_percentage` | Status Three-Way Matching | Perbandingan kuantitas PO vs GRN vs faktur |
| `total_procurement_amount` | Total Nilai Pengadaan | Σ `amount` seluruh simpul `PURCHASE_ORDER` |
| `destination_outlets_count`, `debit_note_total_amount`, `write_off_total_amount` | Distribusi & Penyesuaian | Jumlah cabang tujuan unik, Σ nota debit, Σ pemusnahan |

---

## 9. Matriks Item & Perspektif Dokumen

### 9.1 Tiga matriks bawah

Komponen `LineageAuditMatrix` menampilkan tiga tab:

| Tab | Sumber data | Isi |
| :--- | :--- | :--- |
| *Three-way matching* | `item_matrices.three_way_items` | Kode & nama barang, nomor IR/PR sumber, kode perangkat & nomor seri, kuantitas PO/GRN/faktur, status kecocokan, nomor & nilai nota debit, tujuan distribusi pasca-GRN |
| Pemenuhan cabang | `item_matrices.branch_fulfillment_items` | Nomor IR, cabang, diminta, dipenuhi lewat transfer, dipenuhi lewat pembelian, terkirim, label status pemenuhan |
| Audit | `item_matrices.audit_events` | Waktu, aktor, jenis & nomor dokumen, tindakan, ringkasan — selalu berupa teks manusiawi |

`itemMatchStatus` menentukan status tiap baris (lihat §5.2). Pemetaan warna badge: `MATCHED` hijau, `DISCREPANCY`/`PENDING` kuning, `UNBILLED` netral.

Kolom **Distribusi Pasca-GRN** pada matriks tiga arah diisi `LoadTransferDestinationRows` dengan membaca transfer yang tertaut ke PO melalui `st.source_purchase_order_id`, `st.goods_receipt_id`, maupun `device_id → master.devices.goods_receipt_id → purchasing.goods_receipts.purchase_order_id`.

### 9.2 Aturan perspektif (banyak-ke-banyak)

`Edge` dinyatakan sebagai relasi **banyak-ke-banyak**, sehingga satu dokumen boleh memiliki beberapa pasangan. Perspektif yang didukung:

| Perspektif | Perilaku | Bukti di kode uji |
| :--- | :--- | :--- |
| Satu IR terbelah | Sebuah permintaan barang dapat melahirkan transfer internal **dan** permintaan pembelian sekaligus | `TestLineageItemRequestSplitsIntoTransitAndPurchaseRequest` |
| Satu PO menyatukan | Sebuah pesanan pembelian menggabungkan banyak PR, banyak penerimaan, dan satu faktur | `TestLineagePurchaseOrderConsolidatesRequestsReceiptsAndBill` |
| Satu transfer banyak hulu | Sebuah transfer stok dapat dipicu oleh banyak permintaan barang berbeda | `TestLineageStockTransferWithManyUpstreamRequests` |
| IR → faktur penuh | Rantai perangkat dari permintaan hingga faktur pemasok terlacak | `TestDeviceLineageTracesFromItemRequestThroughBill` |
| Limbah terhubung | Pemusnahan stok terhubung ke manifest pengangkutan B3 | `TestWasteLineageConnectsWriteOffAndManifest` |

Tautan PR ↔ PO ditemukan melalui empat jalur bertingkat pada `(*Repository).Neighbors`:

1. **Tautan baris langsung** — `purchase_order_items.purchase_request_item_id`.
2. **Kepala + kecocokan produk/bahan** — nomor PR pada PO cocok dengan permintaan, disertai kecocokan `PRODUCT`/`INGREDIENT`.
3. **Kepala + nama perangkat** — `LOWER(TRIM(poi.device_name)) = LOWER(TRIM(pri.device_name))` untuk baris `DEVICE`.
4. **Tautan pivot** — `purchasing.purchase_request_order_links` bila baris tidak tertaut eksplisit.

---

## 10. Kontrak API

### 10.1 Endpoint

| Metode | Path | Izin | Parameter | Respons sukses |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/supply-chain/lineage` | `supply_chain:lineage:read` | `type` (wajib), `id` (wajib), `direction` (opsional) | `200` — `"alur dokumen berhasil dimuat"` + `LineageResult` |
| `GET` | `/api/v1/supply-chain/lineage/search` | `supply_chain:lineage:read` | `q`, `type` (default `ALL`), `limit` (default 15, diabaikan bila ≤ 0) | `200` — `"hasil pencarian dokumen"` + `[]SearchResult` |

Kode galat: `400` parameter tidak valid, `404` `"dokumen tidak ditemukan"`, `422` jenis dokumen tidak dikenal / dokumen wajib dipilih.

### 10.2 Bentuk respons `LineageResult`

```json
{
  "root": { "key": "PURCHASE_ORDER:9f2c...", "document_type": "PURCHASE_ORDER", "document_number": "PO-2026-0142", "status": "APPROVED", "is_root": true },
  "nodes": [ { "key": "ITEM_REQUEST:1a...", "document_type": "ITEM_REQUEST", "document_number": "IR-2026-0871", "status": "FULFILLED", "outlet_name": "Cabang Menteng", "amount": "0", "item_count": 3 } ],
  "edges": [ { "from_id": "ITEM_REQUEST:1a...", "to_id": "PURCHASE_REQUEST:4b...", "relation_type": "PROCUREMENT", "relation_label": "Dipenuhi melalui pembelian" } ],
  "timeline": [ { "document_type": "GOODS_RECEIPT", "document_number": "GRN-2026-0330", "status": "RECEIVED", "occurred_at": "2026-12-14T08:20:00Z", "description": "Penerimaan barang" } ],
  "focal_node": { "document_type": "PURCHASE_ORDER", "document_type_label": "Pesanan Pembelian", "document_number": "PO-2026-0142", "status_label": "Disetujui", "total_amount": "186500000" },
  "summary": { "connected_documents_count": 14, "connected_breakdown_label": "3 Permintaan Barang, 2 Permintaan Pembelian, 1 Pesanan Pembelian", "three_way_match_status": "MATCHED", "match_percentage": 100, "total_procurement_amount": "186500000" },
  "three_way_matching": { "purchase_order_numbers": ["PO-2026-0142"], "goods_receipt_numbers": ["GRN-2026-0330"], "vendor_bill_numbers": ["VB-2026-0119"] },
  "lanes": [ { "stage_key": "STAGE_1_ITEM_REQUEST", "title": "Item Request (IR)", "subtitle": "Permintaan barang dari cabang", "documents": [] } ],
  "item_matrices": { "three_way_items": [], "branch_fulfillment_items": [], "audit_events": [] }
}
```

### 10.3 Bentuk respons pencarian

```json
[
  {
    "document_type": "PURCHASE_ORDER",
    "document_type_label": "Pesanan Pembelian",
    "document_id": "9f2c1d5e-0000-4000-8000-000000000000",
    "document_number": "PO-2026-0142",
    "status": "APPROVED",
    "status_label": "Disetujui",
    "status_tone": "success",
    "counterparty_name": "PT Medika Sentosa",
    "document_date": "2026-12-10",
    "total_amount": "186500000"
  }
]
```

---

## 11. Migrasi & RBAC

Migrasi `backend/migrations/20261213120000_delivery_item_request_lineage.up.sql` (dengan pasangan `.down.sql`) mendaftarkan izin modul supply chain:

| Izin | Nama | Deskripsi |
| :--- | :--- | :--- |
| `supply_chain:lineage:read` | Lihat Alur Dokumen | Menelusuri graf alur dokumen rantai pasok dua arah |

Pendaftaran izin juga terjadi lewat `ResourceDefinitions()` pada `handler/handler.go` (`iam.RegisterGeneratedResources`). Menu samping menampilkan entri **Alur Dokumen** (`/supply-chain/lineage`, ikon `GitBranch`) hanya bila pengguna memiliki izin tersebut.

> **Catatan:** pintu masuk yang sama juga dipetakan ke rute `/purchasing/three-way-matching` pada `frontend/src/App.tsx`, sehingga menu Purchasing dapat membuka kanvas yang sama.

---

## 12. Panduan UI

### 12.1 Alur pemakaian

1. Buka menu **Alur Dokumen** (atau tautan *Lihat Alur Dokumen* dari detail surat jalan/penerimaan).
2. Pada halaman tanpa parameter, tampil **panduan pemilihan dokumen**; ketik nomor dokumen pada kolom *Cari nomor dokumen alur*.
3. Pilih satu hasil pencarian → kanvas delapan tahap dimuat beserta empat kartu KPI.
4. Klik kartu dokumen → panel detail muncul; pilih **Fokus ke Dokumen Ini** untuk menjadikannya dokumen fokal baru (graf dihitung ulang).
5. Gulir horizontal/vertikal kanvas, atur zoom, lalu unduh PNG/JPEG bila perlu lampiran laporan.

### 12.2 Kontrol kanvas & ekspor

| Kontrol | Label UI | Nilai |
| :--- | :--- | :--- |
| Zoom | Perbesar tampilan / Perkecil tampilan | 40% s/d 200%, langkah 15% |
| Indikator | `data-testid="zoom-indicator"` | Persentase saat ini, default `100%` |
| Fit layar | Sesuaikan Layar | Menyesuaikan skala ke lebar kanvas |
| Reset | Atur Ulang Posisi | Kembali ke 100% dan posisi awal |
| Fokus | Fokus ke Dokumen Ini | Menjadikan kartu terpilih sebagai fokal |
| Ekspor | Unduh Gambar → Unduh sebagai PNG / Unduh sebagai JPEG | Nama berkas dinamis dari nomor dokumen |

Ukuran kanvas dasar `CANVAS_WIDTH = 1860`, lebar minimum 0,4×, maksimum 2×.

### 12.3 Elemen pengujian (testid)

| Testid | Lokasi |
| :--- | :--- |
| `zoom-indicator` | Panel kontrol zoom |
| `lineage-canvas` | Kanvas SVG utama |
| `three-way-banner` | Pita segitiga three-way matching |
| `lineage-lane` | Setiap kolom tahap (8 kolom) |

### 12.4 Tabel matriks

Tab **Three-Way Matching**, **Pemenuhan Cabang**, dan **Jejak Audit** berada di bawah kanvas. Setiap baris menampilkan nomor dokumen, nama barang, dan angka terformat; **tidak ada dump JSON mentah maupun UUID yang ditampilkan**, dan tidak ada *horizontal scrollbar* pada tabel audit.

---

## 13. Catatan Implementasi & Selisih Spesifikasi

| # | Temuan | Status di kode | Tindakan |
| :--- | :--- | :--- | :--- |
| 1 | Prompt `docs/prompt/0015_prompt_docs_supply_chain_flow.md` meminta jalur tautan PR↔PO berbasis kecocokan kepala + nama perangkat | Terimplementasi di `lineage_repository.go` (empat jalur: baris langsung, kepala + produk/bahan, kepala + nama perangkat, pivot `purchase_request_order_links`; ditambah pivot `item_request_purchase_request_links` untuk rantai IR↔PR) | Terdokumentasi §9.2 |
| 2 | Uji `TestDeviceLineageTracesFromItemRequestThroughBill` menambahkan asersi rantai perangkat | Terdapat pada `purchasing/service/device_lifecycle_integration_test.go` dan lulus pada gate integrasi penuh | Terdokumentasi §9.2 & §14 |
| 3 | Batas `limit` pencarian tidak dibatasi maksimum di handler | `limit` apa pun > 0 diterima (default 15) | Dicatat sebagai risiko performa; batasi di sisi klien |
| 4 | `direction` pada `LineageFilter` tidak memengaruhi hasil | Parameter dibaca oleh `c.Bind` tetapi tidak dipakai `(*Service).Lineage` | Abaikan; jangan andalkan |

---

## 14. Hasil Verifikasi

| Gate | Perintah | Hasil |
| :--- | :--- | :--- |
| Build | `go build ./...` | ✅ PASS |
| Vet | `go vet ./...` | ✅ PASS |
| Test backend | `DATABASE_URL=... go test -count=1 ./internal/modules/...` | ✅ PASS seluruh paket |
| Frontend | `npm run -s build` | ✅ PASS |
| Docker | `docker compose up -d --build backend frontend` | ✅ PASS |
| E2E Alur Dokumen | `npx playwright test e2e/delivery-and-lineage.spec.ts` | ✅ 11/11 PASS |

### Test Go modul supply chain

| Test | Berkas | Cakupan |
| :--- | :--- | :--- |
| `TestLineageTraversesItemRequestToShipment` | `supplychain/service/lineage_integration_test.go` | Penelusuran IR hingga surat jalan |
| `TestLineageSupportsAllStartTypesAndSearch` | `supplychain/service/lineage_integration_test.go` | 11 jenis dokumen fokal + pencarian |
| `TestLineageItemRequestSplitsIntoTransitAndPurchaseRequest` | `supplychain/service/lineage_perspectives_integration_test.go` | IR terbelah menjadi transfer & PR |
| `TestLineagePurchaseOrderConsolidatesRequestsReceiptsAndBill` | `supplychain/service/lineage_perspectives_integration_test.go` | PO menyatukan PR, GRN, faktur |
| `TestLineageStockTransferWithManyUpstreamRequests` | `supplychain/service/lineage_perspectives_integration_test.go` | Banyak IR ke satu transfer |
| `TestWasteLineageConnectsWriteOffAndManifest` | `supplychain/service/waste_lineage_integration_test.go` | Pemusnahan ↔ manifest B3 |
| `TestDeviceLineageTracesFromItemRequestThroughBill` | `purchasing/service/device_lifecycle_integration_test.go` | Rantai perangkat IR → faktur |

### Skenario E2E `delivery-and-lineage.spec.ts` (11 skenario)

1. Halaman pengiriman menampilkan KPI, filter rentang tanggal, dan tabel tanpa nilai mentah
2. Membuat surat jalan dari dokumen referensi dan notifikasi menutup sendiri
3. Detail pengiriman: biaya, pratinjau alokasi, manifest, keberangkatan, dan bukti terima
4. Tautan Lanjut Buat Penerimaan Barang (GRN) membawa surat jalan dan mengunci ongkos kirim
5. Alur dokumen dua arah dibuka dari detail surat jalan
6. Permintaan barang: filter, detail ringkas, dan penolakan wajib alasan
7. Triage permintaan barang menampilkan saluran pemenuhan dan item pengganti
8. Halaman alur dokumen tanpa parameter menampilkan panduan pemilihan
9. Perspektif pesanan pembelian menampilkan delapan tahap, kontrol kanvas, dan matriks
10. IR DEVICE ditriage ke PR lalu PO, GRN, dan faktur terlacak pada alur dokumen
11. Detail GRN menawarkan distribusi unit perangkat ke Item Transit

## 15. Faktur Ekspedisi & Klaim Surat Jalan pada Alur Dokumen (Finalisasi Sprint 3 — Des 2026)

Graf lineage kini mengenali relasi penagihan ekspedisi:

- **Node `VENDOR_BILL`:** meresolusi outlet dari PO untuk faktur barang atau dari klaim surat jalan aktif/nonaktif (fallback terakhir) untuk faktur ekspedisi; deskripsi faktur `FREIGHT` memakai label faktur ekspedisi berbasis nomor invoice vendor.
- **Relasi `SHIPMENT → VENDOR_BILL`:** bertipe `BILLING` dengan label **"Ditagihkan melalui faktur ekspedisi"** untuk klaim `purchasing.vendor_bill_shipments` aktif pada faktur non-`CANCELLED` (baik klaim faktur `GOODS` maupun `FREIGHT`).
- **Tetangga `VENDOR_BILL`:** menampilkan surat jalan yang diklaim sehingga pengguna dapat menelusuri dari faktur ekspedisi kembali ke surat jalan, PO, PR, hingga dokumen hulu.
- **Daftar faktur terkait PO:** ikut memuat faktur ekspedisi yang mengklaim surat jalan milik PO (termasuk melalui `purchase_orders.shipment_id`) sehingga rantai pengadaan tidak terputus.

Verifikasi live `[UJI-ACC-FIX]`: `GET /api/v1/supply-chain/lineage?type=SHIPMENT&id=<SHP>` menampilkan node `VENDOR_BILL` faktur ekspedisi dan edge `SHIPMENT → VENDOR_BILL` bertipe `BILLING` berlabel "Ditagihkan melalui faktur ekspedisi"; lineage faktur ekspedisi juga menampilkan kedua surat jalan yang diklaim beserta PO/PR hulu — PASS.
