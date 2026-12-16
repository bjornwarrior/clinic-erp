Selesaikan perbaikan alur **Perangkat (`DEVICE`)** lintas modul (`inventory`, `purchasing`, `supplychain`) dan susun **dua dokumentasi implementasi mendalam berdiagram Mermaid.js** untuk fitur **`/supply-chain/lineage`** serta **`/inventory/item-requests/triage`** di **Glory Clinic ERP**.

Patuhi seluruh standar proyek: **`DESIGN.md`**, Hybrid ID (`master.* = INT`, transaksi = `UUID`, audit = `BIGINT IDENTITY`), penamaan lengkap tanpa singkatan, atomisitas `DBTX`, Global Toast Service (`2500ms`), `ConfirmActionModal`, serta UI Bahasa Indonesia baku (**0 underscore**, **0 UUID mentah**, **0 JSON mentah**). **Jangan ubah perilaku existing untuk item `PRODUCT` dan `INGREDIENT`.**

---

### Bagian 1: Perbaikan Real ATP `DEVICE` pada Item Request & Triage (`backend/internal/modules/inventory/`)
1. **Koreksi Kueri `Real ATP` untuk `item_type = 'DEVICE'` (`repository/item_request_repository.go` & `service/item_request_service.go`):**
   - Hapus logika lama yang menghitung `COUNT(*)` seluruh unit `AVAILABLE` di cabang sumber tanpa filter spesifikasi.
   - Hitung `real_available_quantity` (`Real ATP`) untuk baris `DEVICE` pada cabang sumber (`default_source_outlet_id` / Gudang Pusat) dengan kriteria ketat:
     - `outlet_id = <cabang_sumber>` AND `is_active = TRUE` AND `operational_status = 'AVAILABLE'` AND `room_id IS NULL` (unit cadangan gudang yang belum terpasang di ruang tindakan).
     - **Pencocokan Spesifikasi Wajib:**
       - Jika `reference_device_id` diisi: ambil `device_type`, `device_name`, `brand`, dan `model_name` dari `master.devices` referensi tersebut, lalu hitung hanya unit `AVAILABLE` yang cocok pada `device_type`, `LOWER(TRIM(device_name))`, `COALESCE(LOWER(TRIM(brand)), '')`, dan `COALESCE(LOWER(TRIM(model_name)), '')`.
       - Jika `reference_device_id` kosong (pengajuan perangkat baru): cocokkan berdasarkan `device_type`, `LOWER(TRIM(device_name))`, `COALESCE(LOWER(TRIM(device_brand)), '')`, dan `COALESCE(LOWER(TRIM(device_model)), '')`.
     - Jika tidak ada unit di cabang sumber yang memenuhi kecocokan spesifikasi tersebut, **`Real ATP` wajib bernilai `0`**.

---

### Bagian 2: Perbaikan Triage `DEVICE` ke `PR` & `Item Transit` (`inventory` Backend + Frontend)
1. **Jalur Triage → `Purchase Request (PR)` (Satuan & Massal `bulk/purchase-request`):**
   - Pada `repository/item_request_repository.go` (`AddPurchaseRequestItemRaw` & fungsi konversi triage):
     - Untuk baris `item_type = 'DEVICE'`, pastikan `product_id = NULL`, `ingredient_id = NULL`, `device_type` terisi (default `'OTHER'` jika kosong), `device_name` terisi wajib, `device_brand` & `device_model` disalin, `reference_device_id` disalin, dan `unit_id` disalin dari `item_request_items.unit_id` (jika `NULL`, otomatis resolusi ke ID satuan `'UNIT'` atau `'PCS'` dari `master.units` agar tidak pernah melanggar constraint `NOT NULL` / check `DEVICE`).
2. **Jalur Triage → `Item Transit / Stock Transfer (IT)` (Satuan & Massal `bulk/transfer`):**
   - **Backend (`domain/item_request.go`, `repository/item_request_repository.go`, `service/item_request_service.go`):**
     - Perluas payload input triage jalur transfer agar menerima daftar `device_ids []int` pilihan petugas HO untuk baris `DEVICE` (jika tidak dikirim, alokasikan otomatis dari unit `AVAILABLE` yang **cocok spesifikasinya** dengan baris IR tersebut; jika jumlah unit cocok `< quantity`, kembalikan error HTTP `400` berbahasa Indonesia: *"Unit perangkat dengan spesifikasi sesuai tidak mencukupi di cabang sumber"*).
     - Validasi setiap `device_id` terpilih: harus berada di `source_outlet_id`, `is_active = TRUE`, `operational_status = 'AVAILABLE'`, dan belum dikunci transfer lain.
     - Dalam `DBTX`: buat 1 baris `inventory.stock_transfer_items` per unit (`item_type = 'DEVICE'`, `device_id`, `quantity = 1`) dan ubah `master.devices.operational_status = 'IN_TRANSIT'`.
   - **Frontend (`frontend/src/modules/inventory/ItemRequestTriagePage.tsx`):**
     - Saat baris `DEVICE` diproses melalui tombol **Triage ke Item Transit** (satuan maupun massal), tampilkan **pemilih unit fisik `master.devices`** dari cabang sumber yang berstatus `AVAILABLE` dan sesuai spesifikasi (menampilkan `DEV-YYYYMM-XXXX`, nama perangkat, merek/model, dan nomor seri) sebanyak kuantitas yang dipenuhi.
     - Pastikan tombol **Triage ke Purchase Request** mengirimkan metadata perangkat lengkap tanpa error.

---

### Bagian 3: Penyambungan `PR → PO` untuk `DEVICE` di Visualisasi Alur Dokumen (`supplychain`)
1. **Pastikan Tautan `purchase_request_item_id` Tersimpan Saat Konversi PR → PO (`purchasing`):**
   - Periksa `purchasing/service/purchase_order_service.go` & `repository/purchase_order_repository.go`: saat PO dibuat dari konversi PR (baik dari halaman PR, Triage, maupun form PO), pastikan `purchase_request_item_id` tersimpan pada `purchasing.purchase_order_items` (jika payload hanya membawa `purchase_request_id`, otomatis cocokkan dengan baris `purchase_request_items` bertipe `DEVICE` yang sama).
2. **Perbarui Kueri Traversal `PR ↔ PO` pada `backend/internal/modules/supplychain/repository/lineage_repository.go`:**
   - Pada langkah penelusuran dari `PURCHASE_REQUEST` ke `PURCHASE_ORDER` (dan sebaliknya dari `PURCHASE_ORDER` ke `PURCHASE_REQUEST`), perluas kondisi JOIN/pencocokan item agar mendukung **tiga jalur relasi**:
     1. Tautan langsung `poi.purchase_request_item_id = pri.id` (utama untuk semua tipe item termasuk `DEVICE`).
     2. Tautan header `po.purchase_request_id = pr.id` (atau tabel pivot PR↔PO) dengan kecocokan `PRODUCT` (`poi.product_id = pri.product_id`) atau `INGREDIENT` (`poi.ingredient_id = pri.ingredient_id`).
     3. Tautan header `po.purchase_request_id = pr.id` dengan kecocokan **`DEVICE`** (`poi.item_type = 'DEVICE' AND pri.item_type = 'DEVICE' AND LOWER(TRIM(poi.device_name)) = LOWER(TRIM(pri.device_name))`).
   - Pastikan ketika melacak nomor dokumen **`IR` bertipe `DEVICE`**, graf `/supply-chain/lineage` menelusuri penuh dari **`IR` → `PR` → `PO` → `DO / GRN` (beserta kode `DEV-...` & nomor seri) → `Faktur Pemasok` → `Item Transit Pasca-GRN`**.

---

### Bagian 4: Alur Praktis `Item Transit Pasca-GRN` untuk Perangkat (`purchasing` & `inventory`)
1. **Backend (`backend/internal/modules/purchasing/`):**
   - Pada `GET /api/v1/purchasing/receipts/:id`: kembalikan daftar `registered_devices[]` untuk setiap baris `DEVICE` (memuat `id`, `device_code`, `device_name`, `device_type`, `serial_number`, `operational_status`, `current_outlet_id`, `current_outlet_name`, serta `target_ir_outlet_id` & `target_ir_outlet_name` jika GRN terhubung ke `Item Request` cabang lain).
2. **Frontend (`GoodsReceiptsPage.tsx` & `InventoryTransfersPage.tsx`):**
   - Pada modal **Detail Penerimaan Barang (`GRN`)** yang sudah berstatus `RECEIVED` dan memiliki unit perangkat terdaftar:
     - Tampilkan bagian **"Unit Perangkat Terdaftar & Distribusi Pasca-GRN"** berisi tabel unit `DEV-YYYYMM-XXXX` + nomor seri + status operasional saat ini.
     - Sediakan tombol aksi **"Kirim ke Cabang (Item Transit)"** (aktif selama masih ada unit berstatus `AVAILABLE` di cabang penerima GRN) yang mengarahkan ke `/inventory/transfers?create=1&source_outlet_id=...&destination_outlet_id=...&device_ids=...`.
   - Pada **`InventoryTransfersPage.tsx`**: baca parameter query URL (`create`, `source_outlet_id`, `destination_outlet_id`, `device_ids`) untuk otomatis membuka modal **Buat Transfer Antar-Cabang** dan mengisi cabang asal, cabang tujuan, serta baris-baris unit perangkat terpilih.

---

### Bagian 5: Penyusunan Dua Dokumentasi Implementasi Lengkap + Mermaid.js
Buat dua file dokumentasi komprehensif dalam Bahasa Indonesia baku dengan diagram **Mermaid.js** yang akurat sesuai kode aktual:

1. **`docs/modules/supply_chain_lineage_implementation.md` — Dokumentasi Fitur Visualisasi Alur Dokumen Terpadu & Three-Way Matching (`/supply-chain/lineage`):**
   - **Ringkasan & Tujuan Fitur:** Peran `/supply-chain/lineage` sebagai pusat pelacakan rantai pasok hulu–hilir dan audit *Three-Way Matching*.
   - **Diagram Arsitektur & Alur Data (`Mermaid.js`):**
     - `flowchart LR`: Peta **8 Lajur Swimlane** (*1. Item Request → 2. Item Transit Internal → 3. Purchase Request → 4. Purchase Order → 5. DO 1:1 GRN → 6. Faktur & Nota Debit → 7. Distribusi Pasca-GRN → 8. Limbah B3 & Write-Off*) beserta jembatan **Three-Way Matching Triangle**.
     - `sequenceDiagram`: Alur pencarian AJAX debounce 300 ms (`/lineage/search`) hingga pemuatan graf Many-to-Many (`/lineage?type=...&id=...`).
   - **Aturan Pemetaan Many-to-Many & Perspektif Fokus:** Penjelasan detail perilaku graf saat fokus dimulai dari `IR`, `IT`, `PR`, `PO`, `DO/GRN`, `Faktur`, `Nota Debit`, hingga `Write-Off / Manifest B3` (termasuk pengelompokan item `PRODUCT`, `INGREDIENT`, dan `DEVICE` + nomor seri).
   - **Kontrak API & Struktur Payload:** Penjelasan endpoint `GET /api/v1/supply-chain/lineage/search` dan `GET /api/v1/supply-chain/lineage` (`focal_node`, `summary`, `three_way_matching`, `lanes`, `edges`, `item_matrices`).
   - **Panduan Interaksi UI & Ekspor:** Penjelasan 4 kartu KPI dinamis, sorot jalur hover/klik, kontrol **Zoom In/Out (40%–200%)**, **Geser Kanvas (*Drag-to-Pan*)**, **Sesuaikan Layar**, **Unduh Gambar PNG & JPEG** (`html-to-image`), serta 3 tab matriks audit bawah.

2. **`docs/modules/item_request_triage_implementation.md` — Dokumentasi Fitur Permintaan Barang & Meja Triage HO (`/inventory/item-requests` & `/inventory/item-requests/triage`):**
   - **Ringkasan & Konsep Operasional:** Pemisahan peran cabang peminta (`Item Request`) dan Head Office (`Triage`) untuk mengelola pemenuhan stok internal vs pengadaan eksternal.
   - **Diagram State Machine & Alur Bisnis (`Mermaid.js`):**
     - `stateDiagram-v2`: Siklus status dokumen `Item Request` (`DRAFT` → `SUBMITTED` → `APPROVED` / `REJECTED` → `PROCESSING` → `PARTIALLY_FULFILLED` / `FULFILLED` → `CANCELLED`).
     - `flowchart TD`: Percabangan keputusan Triage untuk **Jalur Stok (`PRODUCT` / `INGREDIENT`)** vs **Jalur Perangkat (`DEVICE`)** — membandingkan pengecekan `Real ATP` (batch FEFO vs spesifikasi unit fisik `master.devices`), jalur **Item Transit (IT)**, dan jalur **Purchase Request (PR)** beserta skenario **Item Transit Pasca-GRN**.
     - `sequenceDiagram`: Triage massal (*Bulk Triage* ke `PR` gabungan maupun `Transfer` per cabang) dan mekanisme **Rollback Atomik** saat PR/Transfer ditolak atau dibatalkan.
   - **Rumus Perhitungan `Real ATP` & Aturan Validasi:** Penjelasan matematis `Real ATP` untuk produk/bahan (`stok fisik - reservasi aktif - batch karantina/expired`) vs perangkat (`unit AVAILABLE & room_id IS NULL yang cocok spesifikasi`), validasi approval BM, serta substitusi item beralasan.
   - **Kontrak API, RBAC & Panduan Pengguna:** Tabel endpoint `/api/v1/inventory/item-requests*`, matriks hak akses peran, dan panduan langkah demi langkah bagi staf cabang maupun petugas Triage HO.

---

### Bagian 6: Gerbang Pengujian, Rebuild Docker & Commit Bersih
1. **Integration Test Backend (Go):**
   - Tambahkan test pada `backend/internal/modules/purchasing/service/device_lifecycle_integration_test.go` dan `backend/internal/modules/inventory/service/` yang memverifikasi:
     - `Real ATP` perangkat baru yang tidak ada di Gudang Pusat bernilai `0` (meskipun ada 3 perangkat lain berstatus `AVAILABLE`).
     - Triage `IR (DEVICE)` ke `Item Transit` (dengan pilihan `device_id`) dan ke `PR` berjalan sukses tanpa error constraint.
     - Pelacakan `Lineage` dimulai dari nomor **`IR` bertipe `DEVICE`** menembus utuh sampai **`PR` → `PO` → `GRN` → `Faktur`**.
   - Jalankan:
     ```bash
     cd backend && go build ./... && go vet ./... && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/...
     ```
2. **Frontend Build & Rebuild Container Docker:**
   - Jalankan `cd frontend && npm run -s build` dan `docker compose up -d --build backend frontend`.
3. **Playwright E2E (`frontend/e2e/inventory-module.spec.ts` & `frontend/e2e/delivery-and-lineage.spec.ts`):**
   - Tambahkan verifikasi E2E bahwa `IR` perangkat baru menampilkan `Real ATP = 0`, Triage `DEVICE` ke `PR` dan `Item Transit` berhasil tanpa error, tombol **Kirim ke Cabang (Item Transit)** di detail GRN membuka transfer terisi otomatis, dan pelacakan `IR` perangkat di `/supply-chain/lineage` menampilkan node `PO`, `GRN`, serta `Faktur` secara lengkap (bersihkan data uji di `afterAll`).
4. **Update `CONTEXT.md` & Commit:**
   - Perbarui `CONTEXT.md` dan buat commit bersih (`fix(inventory,purchasing,supplychain): perbaiki triage, real ATP, lineage, dan dokumentasi alur device`).