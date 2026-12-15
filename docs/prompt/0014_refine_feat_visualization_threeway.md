Perbarui dan sempurnakan halaman **`/supply-chain/lineage` (Visualisasi Alur Dokumen & Three-Way Matching)** beserta endpoint backend **`supplychain`** agar mengikuti desain referensi pada **`docs/references/stitch/visualisasi_alur_dokumen_three_way_matching.html`**, dilengkapi kontrol kanvas interaktif (**Zoom In/Out**, **Geser/Pan**, dan **Unduh Gambar PNG & JPEG**). Tetap patuhi **`DESIGN.md`** Glory Clinic ERP (Bahasa Indonesia baku, **0 underscore**, **0 UUID mentah**, **0 JSON mentah**, tipografi `JetBrains Mono` untuk nomor dokumen & nominal Rupiah, `DebouncedDocumentSelect` 300 ms, dan Global Toast Service 2.500 ms).

---

### 1. Bedah File Referensi Stitch Terlebih Dahulu
1. Baca **`docs/references/stitch/visualisasi_alur_dokumen_three_way_matching.html`** secara menyeluruh untuk menangkap struktur visual, tata letak kartu, hierarki warna, *Three-Way Matching Triangle banner*, *8-stage swimlane*, dan *item-level audit matrix*.
2. **Catatan Integrasi Layout:** Gunakan area konten utama dari desain Stitch tersebut di dalam `DashboardLayout` Glory Clinic ERP yang sudah ada (jangan menduplikasi sidebar/topbar HTML statis dari file referensi). Pastikan route `/supply-chain/lineage` (serta alias `/purchasing/three-way-matching` bila diakses) merender halaman yang diperbarui ini.

---

### 2. Backend: Perluasan API Graf Many-to-Many & Matriks Item (`backend/internal/modules/supplychain/`)
Perbarui `domain/lineage.go`, `repository/lineage_repository.go`, `service/lineage_service.go`, dan `handler/lineage_handler.go`:

1. **Pencarian Dokumen AJAX dengan Filter Tipe (`GET /api/v1/supply-chain/lineage/search?q=...&type=...&limit=15`):**
   - Tambahkan dukungan parameter opsional `type` (`ALL`, `ITEM_REQUEST`, `STOCK_TRANSFER`, `PURCHASE_REQUEST`, `PURCHASE_ORDER`, `SHIPMENT`, `GOODS_RECEIPT`, `VENDOR_BILL`, `DEBIT_NOTE`, `STOCK_OPNAME`, `STOCK_WRITE_OFF`, `WASTE_MANIFEST`) untuk mendukung pil filter cepat di bar pencarian.
   - Jika `q` kosong (saat kolom difokuskan), kembalikan 12–15 dokumen terbaru sesuai filter `type` agar pengguna dapat langsung memilih opsi tanpa harus mengetik.

2. **Payload Graf Lengkap & Matriks Item (`GET /api/v1/supply-chain/lineage?type=...&id=...`):**
   - Susun pemetaan relasi Many-to-Many secara deterministik dari titik fokus mana pun (`IR`, `IT/Transfer`, `PR`, `PO`, `DO/Shipment`, `GRN`, `Faktur`, `Nota Debit`, `Stock Opname`, `Write-Off`, atau `Manifest B3`) dan kembalikan struktur data terpadu berikut:
     - **`focal_node`:** Metadata lengkap dokumen yang sedang dilacak (`document_type`, `document_type_label`, `document_id`, `document_number`, `status`, `status_label`, `status_tone`, `counterparty_name`, `outlet_name`, `document_date`, `total_amount`).
     - **`summary` (4 Kartu KPI Dinamis):**
       1. `connected_documents_count` + `connected_breakdown_label` (contoh: *"2 IR · 2 PR · 1 PO · 2 DO/GRN · 1 Faktur · 2 IT Cabang"*).
       2. `three_way_match_status` (`MATCHED` | `DISCREPANCY` | `PENDING_GRN` | `PENDING_BILL` | `NOT_APPLICABLE`), `three_way_match_label`, `three_way_match_subtitle` (daftar nomor `PO ↔ GRN ↔ BILL`), dan `match_percentage`.
       3. `total_procurement_amount` dan `billing_status_label`.
       4. `destination_outlets_count`, `debit_note_total_amount`, dan `write_off_total_amount`.
     - **`three_way_matching`:** Status & nomor dokumen jangkar (*Three-Way Matching Triangle*): `purchase_order_numbers[]`, `goods_receipt_numbers[]`, dan `vendor_bill_numbers[]`.
     - **`lanes` (8 Lajur Tahapan / Swimlanes)** beserta **`edges[]` (`from_id`, `to_id`, `relation_type`, `relation_label`)**:
       - **Lajur 1 (`STAGE_1_ITEM_REQUEST`):** Semua `Item Request (IR)` terkait (mendukung banyak IR).
       - **Lajur 2 (`STAGE_2_INTERNAL_TRANSIT`):** `Item Transit / Stock Transfer (IT)` pemenuhan stok internal langsung sebelum PR (disertai catatan *"Terpenuhi Stok Pusat — Tanpa PR"* bila tidak membutuhkan PR).
       - **Lajur 3 (`STAGE_3_PURCHASE_REQUEST`):** Semua `Purchase Request (PR)` terkait (mendukung banyak PR).
       - **Lajur 4 (`STAGE_4_PURCHASE_ORDER`):** `Purchase Order (PO)` — ditandai sebagai **Jangkar Three-Way Match #1** (jika fokus pada 1 PO, fokuskan ke PO tersebut dan tampilkan seluruh hulu IR/PR serta hilir DO/GRN/Faktur/IT pasca-GRN).
       - **Lajur 5 (`STAGE_5_DELIVERY_AND_RECEIPT`):** Pasangan 1:1 **`Delivery Order / Surat Jalan (DO)` ↔ `Goods Receipt Note (GRN)`** (Jangkar Three-Way Match #2), mendukung tumpukan banyak baris bila vendor mengirim 2x atau lebih (*partial delivery*).
       - **Lajur 6 (`STAGE_6_BILLING_AND_DEBIT_NOTE`):** `Faktur Pemasok (Vendor Bill)` (Jangkar Three-Way Match #3) dan `Nota Debit (Debit Note)` bila ada selisih/retur.
       - **Lajur 7 (`STAGE_7_POST_GRN_DISTRIBUTION`):** `Item Transit (IT)` & `Surat Jalan` distribusi lanjutan ke cabang apabila GRN diterima di **Gudang Pusat** terlebih dahulu.
       - **Lajur 8 (`STAGE_8_WASTE_AND_WRITE_OFF`):** `Stock Opname`, `Stock Write-Off (WOF)`, dan `Manifest B3 (MNF)` bila terdapat temuan rusak/kedaluwarsa atau *Destroy on Site*.
     - **`item_matrices` (3 Dataset Tabel Bawah):**
       1. **`three_way_items[]`:** Perbandingan tingkat item (`item_code`, `item_name`, `item_type_label`, `unit_code`, `source_ir_numbers[]`, `source_pr_numbers[]`, `po_quantity`, `po_amount`, `grn_quantity`, `grn_amount`, `grn_delivery_count`, `bill_quantity`, `bill_amount`, `match_status`, `match_status_label`, `debit_note_number`, `debit_note_amount`, `post_grn_destinations[]`).
       2. **`branch_fulfillment_items[]`:** Rincian pemenuhan per cabang dari `IR` ke jalur `Item Transit (IT)` vs `Purchase Request (PR)` (`ir_number`, `outlet_name`, `item_name`, `unit_code`, `requested_quantity`, `fulfilled_via_transfer_quantity`, `fulfilled_via_pr_quantity`, `delivered_quantity`, `fulfillment_status_label`).
       3. **`audit_events[]`:** Kronologi gabungan seluruh aktivitas dokumen di dalam graf tersebut (aktor, waktu `DD MMM YYYY, HH:mm WIB`, nomor dokumen monospace, aksi, dan ringkasan perubahan tanpa UUID/JSON/underscore).

---

### 3. Frontend: Implementasi UI/UX Sesuai Referensi Stitch + Kontrol Pan, Zoom & Ekspor Gambar
Perbarui `LineagePage.tsx` (dan pecah menjadi sub-komponen bersih seperti `LineageSearchBar.tsx`, `LineageSwimlaneGraph.tsx`, dan `LineageAuditMatrix.tsx`):

1. **Section 1 — Bar Pencarian AJAX & Perspektif Pelacakan:**
   - Gunakan komponen **`DebouncedDocumentSelect` (debounce 300 ms)** yang terhubung ke `GET /api/v1/supply-chain/lineage/search`, dilengkapi pil filter cepat jenis dokumen (*Semua*, *IR*, *Item Transit*, *PR*, *PO*, *DO / GRN*, *Faktur & Retur*, *Limbah B3*).
   - Tampilkan pil aktif **Fokus Pelacakan** (nomor dokumen monospace + jenis dokumen + cabang/vendor).

2. **Section 2 — 4 Kartu KPI Ringkasan:**
   - Render 4 kartu KPI dengan badge semantik (`Tersambung`, `Sesuai` / `Selisih`, `Terverifikasi`, `Tindak Lanjut`) yang dinamis mengikuti pohon dokumen aktif.

3. **Section 3 — Kanvas Visualisasi Alur 8-Lajur (*Many-to-Many Swimlane DAG*) dengan Pan, Zoom & Export PNG/JPEG:**
   - **Toolbar Kontrol Kanvas di Header Kartu Visualisasi:**
     - **Zoom In (`+`) & Zoom Out (`-`):** Mendukung rentang skala `40%` hingga `200%` (langkah `15%`), indikator persentase zoom saat ini (mis. `100%`), tombol **Muat Penuh (*Fit to Screen*)** agar seluruh 8 lajur langsung pas di lebar layar, serta tombol **Reset Posisi (`100%`)**.
     - **Geser Kanvas (*Drag-to-Pan*):** Pengguna dapat mengklik dan menyeret area kanvas (kursor berubah dari `grab` menjadi `grabbing`) untuk menggeser posisi visualisasi ke kiri/kanan/atas/bawah (`translateX`, `translateY`). Pastikan terdapat ambang batas gerak (*drag threshold* > `5px`) agar proses menggeser kanvas tidak memicu klik kartu dokumen secara tidak sengaja. Mendukung pula zoom halus menggunakan *mouse wheel* / *trackpad*.
     - **Unduh Gambar (`PNG` & `JPEG`):** Sediakan tombol/dropdown **"Unduh Gambar"** dengan dua pilihan format: **Unduh PNG** dan **Unduh JPEG** (gunakan library ringan seperti `html-to-image` di frontend). Saat diekspor:
       - Tangkap **seluruh kanvas graf 8-lajur beserta *Three-Way Matching Triangle banner* dan garis konektor SVG secara utuh** (tidak terpotong batas scroll layar, dengan menormalkan sementara transformasi pan/zoom pada *node* target ekspor).
       - Gunakan resolusi tajam (`pixelRatio: 2`), latar belakang putih solid (`#FFFFFF` agar format `JPEG` bersih tanpa artefak transparan hitam), dan nama file dinamis sesuai dokumen fokus (contoh: `alur-dokumen-PO-202612-0274.png` atau `alur-dokumen-PO-202612-0274.jpg`), lalu tampilkan Toast sukses *"Gambar visualisasi berhasil diunduh"*.
   - **Isi Kanvas 8-Lajur:**
     - **Banner Jembatan *Three-Way Matching Triangle*** di bagian atas lajur tengah (`PO` ↔ `DO/GRN` ↔ `Faktur`) dengan status warna semantik hijau (`MATCHED 100%`), kuning (`DISCREPANCY`), atau biru (`MENUNGGU DOKUMEN`).
     - **8 kolom tahapan (*swimlanes*)** horizontal yang menumpuk banyak kartu dokumen (`IR`, `IT`, `PR`, `PO`, pasangan `DO 1:1 GRN`, `Faktur & Nota Debit`, `Distribusi Pasca-GRN`, dan `Limbah B3`) dengan **garis konektor SVG (*bezier curves*)** antar-kartu yang berelasi Many-to-Many.
     - **Interaktivitas Anti-Bingung:** Kartu fokus mendapat *border* biru tebal (`ring-2 ring-blue-600`). Saat pengguna mengarahkan kursor (*hover*) atau mengklik salah satu kartu, sorot hanya jalur hulu & hilir yang terhubung langsung ke kartu tersebut (meredupkan node lain secara halus), dan sediakan tombol **"Fokus ke Dokumen Ini"** serta **"Buka Halaman Dokumen"**.

4. **Section 4 — Matriks Audit & Pemenuhan Item (3 Tab di Bagian Bawah):**
   - Tab 1: **Matriks Item Three-Way Matching** (tabel perbandingan `PO` vs `GRN` vs `Faktur` per item, jumlah pengiriman GRN, status `MATCHED` / `DISCREPANCY`, referensi `Nota Debit`, serta info cabang distribusi pasca-GRN).
   - Tab 2: **Rincian Pemenuhan Cabang (IR → IT / PR)** (menjelaskan secara transparan item mana yang langsung dipenuhi lewat *Item Transit* tanpa PR dan item mana yang diproses ke *PR/PO*).
   - Tab 3: **Jejak Audit Dokumen** (linimasa kronologis seluruh dokumen terkait).

---

### 4. Pengujian, Rebuild Container & Pembaruan Dokumentasi
1. **Integration Test Backend (`backend/internal/modules/supplychain/service/`):**
   - Tambahkan test yang memverifikasi pelacakan dari berbagai perspektif (`1 IR` bercabang paralel ke `IT` tanpa PR dan `PR`; `1 PO` konsolidasi banyak `PR` + 2x pengiriman `DO 1:1 GRN` + `1 Faktur` + `IT` pasca-GRN; serta `Item Transit` dengan banyak `IR` hulu).
   - Jalankan `cd backend && go build ./... && go vet ./... && go test -count=1 ./internal/modules/...`.
2. **Frontend Build & Rebuild Container Docker:**
   - Install dependensi ekspor gambar jika belum ada (`npm install html-to-image`), jalankan `cd frontend && npm run -s build`.
   - Jalankan `docker compose up -d --build backend frontend` dan pastikan kedua container berjalan sehat.
3. **Playwright E2E (`frontend/e2e/delivery-and-lineage.spec.ts`):**
   - Perbarui E2E untuk memverifikasi pencarian AJAX debounce dengan pil filter tipe dokumen, tampilan 4 kartu KPI, rendering 8 lajur *swimlane* + *Three-Way Matching Triangle*, fungsi tombol **Zoom In / Zoom Out / Reset**, aksi **Unduh Gambar PNG & JPEG** (memverifikasi event `download` dengan ekstensi `.png` dan `.jpg`), perpindahan fokus klik node, perpindahan 3 tab matriks bawah, serta **0 UUID mentah, 0 underscore, dan 0 JSON mentah**.
   - Jalankan `cd frontend && npx playwright test e2e/delivery-and-lineage.spec.ts`.
4. **Dokumentasi & Checkpoint:**
   - Perbarui `docs/modules/delivery_module_implementation.md`, `docs/modules/purchasing_and_delivery_implementation.md`, dan `CONTEXT.md`.