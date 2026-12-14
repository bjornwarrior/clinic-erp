Lakukan paket penyempurnaan (*refinement*) dan perbaikan bug pada modul **`inventory`**, **`purchasing`**, **`delivery`**, dan **`supply-chain/lineage`** di **Glory Clinic ERP** dengan tetap mematuhi **`DESIGN.md`**, aturan Hybrid ID (`master.* = INT`, transaksi = `UUID`, audit = `BIGINT IDENTITY`), penamaan lengkap tanpa singkatan, presisi `shopspring/decimal`, serta standar UI Bahasa Indonesia baku (**0 underscore**, **0 UUID mentah**, **0 JSON mentah**).

Kerjakan seluruh 11 poin perbaikan berikut secara menyeluruh:

---

### 1. Multi-Gudang Pusat Regional (`master.outlets` & Triage Item Request)
- Pastikan `master.outlets` tidak memiliki constraint unik yang membatasi hanya 1 baris `is_central_warehouse = true` (karena klinik memiliki lebih dari satu gudang pusat regional, seperti **Gudang Pusat Jabodetabek** dan **Gudang Pusat Batam**).
- Tambahkan kolom opsional `default_source_outlet_id INT NULL REFERENCES master.outlets(id)` pada `master.outlets` (dan/atau `preferred_source_outlet_id INT NULL` pada `inventory.item_requests`) melalui migrasi idempoten, serta perbarui seed agar outlet Jabodetabek mengacu ke Gudang Pusat Jabodetabek dan outlet Batam mengacu ke Gudang Pusat Batam.
- Pada layar **Triage Permintaan Barang (`/inventory/item-requests/triage`)**, tampilkan dropdown **Cabang Sumber Acuan** yang mengelompokkan daftar **Gudang Pusat (`is_central_warehouse = true`)** di bagian atas (otomatis terisi gudang pusat acuan milik cabang peminta) dan cabang reguler lainnya di bawahnya, sehingga tim Inventory/Purchasing dapat mengecek Real ATP secara tepat maupun berpindah ke gudang pusat/cabang lain bila diperlukan.

### 2. Anti-Backdate `Tanggal Perlu Tiba` pada Item Request
- **Frontend (`frontend/src/modules/inventory/ItemRequestsPage.tsx`):** Pasang atribut `min={todayISO()}` (format tanggal lokal `YYYY-MM-DD`) pada input `Tanggal Perlu Tiba` (`needed_by_date`) baik pada mode buat baru maupun ubah draf, serta validasi di sisi klien sebelum kirim.
- **Backend (`backend/internal/modules/inventory/service/item_request_service.go`):** Validasi pada fungsi `Create`, `Update`, dan `Submit` bahwa `needed_by_date` tidak boleh lebih awal dari tanggal hari ini (`YYYY-MM-DD`), kembalikan HTTP `400 Bad Request` dengan pesan Bahasa Indonesia: *"Tanggal perlu tiba tidak boleh lebih awal dari hari ini."*

### 3. Global Toast Service Gaya Filament (Solid Non-Transparent & Sesuai `DESIGN.md`)
- Buat layanan toast terpusat di **`frontend/src/components/ui/ToastProvider.tsx`** (beserta imperative helper `toast.success / error / warning / info` dan hook `useToast`) lalu pasang di level root **`frontend/src/App.tsx`** agar dapat dipanggil dari seluruh modul (`inventory`, `purchasing`, `delivery`, `master`, `supplychain`, dll.).
- **Desain Visual:** Gunakan gaya **Filament** yang bersih namun selaras **`DESIGN.md`**:
  - **Latar belakang solid 100% tidak transparan** (`bg-white` tanpa `bg-opacity` atau `backdrop-blur`), border luar tipis (`border border-slate-200`), bayangan tegas (`shadow-lg`), aksen garis kiri tebal (`border-l-4` berwarna `emerald-600` untuk sukses, `rose-600` untuk gagal, `amber-500` untuk peringatan, `sky-600` untuk info), ikon status di kiri, judul + pesan singkat dalam Bahasa Indonesia, tombol tutup `×`, dan durasi auto-dismiss **`2500ms` (2,5 detik)**.
- Migrasikan seluruh pemanggilan `usePurchasingToast` / notifikasi aksi di modul `purchasing`, `delivery`, `inventory`, dan `supplychain` ke global toast service ini.

### 4. Perbaikan Validasi `Tujuan Permintaan Cabang` (`purpose`) pada Item Request
- Audit dan samakan daftar nilai `purpose` di tiga lapisan sekaligus: constraint `CHECK` PostgreSQL pada `inventory.item_requests`, validasi enum di service Go (`item_request_service.go`), dan opsi `<select>` pada `ItemRequestsPage.tsx` (mis. `OUTLET_REPLENISHMENT`, `CLINICAL_SERVICE`, `URGENT_SHORTAGE`, `CAMPAIGN_EVENT`, `OTHER`).
- Buat migrasi SQL idempoten untuk memperbarui constraint `CHECK` `inventory.item_requests.purpose` agar seluruh opsi dropdown tujuan permintaan cabang berhasil disubmit tanpa error.

### 5. Pembenahan Siklus Status Item Request (`PROCESSING` Kuning vs `PARTIALLY_FULFILLED` vs `FULFILLED`)
- Perbaiki aturan transisi status `inventory.item_requests`:
  - **`PROCESSING` (*Pesanan Diproses* — badge warna kuning / `amber`):** Ditetapkan ketika Triage sudah memproses item menjadi `Purchase Request` dan/atau draf `Stock Transfer`, **selama barang fisik belum sampai di cabang peminta** (`quantity_delivered == 0`).
  - **`PARTIALLY_FULFILLED` (*Sebagian Dipenuhi* — badge `orange`/`amber`):** Ditetapkan **hanya ketika sebagian barang fisik sudah benar-benar tiba/diterima** di cabang peminta (`0 < quantity_delivered < quantity_requested`).
  - **`FULFILLED` (*Pesanan Dipenuhi* — badge hijau / `emerald`):** Ditetapkan **hanya ketika 100% barang fisik yang diminta telah tiba/diterima** di cabang peminta (`quantity_delivered >= quantity_requested`).
- Tambahkan/sinkronkan kolom `quantity_delivered NUMERIC(18,4) NOT NULL DEFAULT 0` pada `inventory.item_request_items` dan perbarui nilai tersebut secara atomik ketika `Stock Transfer` untuk `Item Request` terkait berstatus selesai diterima (`COMPLETED` / `DELIVERED`).

### 6. Perbaikan Highlight Menu Sidebar pada `/inventory/item-requests/triage`
- Periksa konfigurasi sidebar navigation (`frontend/src/components/layout/Sidebar.tsx` atau konfigurasi menu terkait).
- Perbaiki logika pencocokan rute aktif (`isActive`) agar rute induk `/inventory/item-requests` menggunakan pencocokan tepat (*exact match* / longest-prefix match antar item menu selevel), sehingga saat membuka `/inventory/item-requests/triage`, **hanya** item menu **Triage Permintaan** yang aktif dan menu **Permintaan Barang** tidak ikut aktif.

### 7. Bulk Multi-Select Checkbox (`useState`) di Triage + Tabel Penghubung M:N (`IR ↔ PR` & `IR ↔ Transfer`)
- Buat dua tabel penghubung eksplisit (Many-to-Many) melalui migrasi idempoten:
  1. `inventory.item_request_purchase_request_links` (`id UUID PK`, `item_request_id UUID FK`, `item_request_item_id UUID FK`, `purchase_request_id UUID FK`, `purchase_request_item_id UUID FK`, `allocated_quantity NUMERIC(18,4)`, `is_substituted BOOLEAN`, `substitution_reason TEXT`, `status VARCHAR(30)` default `'ACTIVE'`, `created_at TIMESTAMPTZ`).
  2. `inventory.item_request_transfer_links` (`id UUID PK`, `item_request_id UUID FK`, `item_request_item_id UUID FK`, `stock_transfer_id UUID FK`, `stock_transfer_item_id UUID FK`, `allocated_quantity NUMERIC(18,4)`, `is_substituted BOOLEAN`, `substitution_reason TEXT`, `status VARCHAR(30)` default `'ACTIVE'`, `created_at TIMESTAMPTZ`).
- Pada halaman **Triage Permintaan (`/inventory/item-requests/triage`)**:
  - Tambahkan checkbox per baris dan checkbox *Pilih Semua* yang disimpan dalam React `useState<string[]>`.
  - Ketika satu atau lebih item dicentang, tampilkan bilah aksi massal (*bulk action bar*) dengan dua aksi utama:
    1. **Proses ke 1 Purchase Request:** Membuka 1 form modal gabungan untuk seluruh item terpilih (mendukung substitusi item + alasan wajib), di mana user dapat memilih **Cabang Tujuan PR (`destination_outlet_id`)** dengan nilai default **Gudang Pusat utama**, lalu menyimpan **1 dokumen PR** beserta seluruh relasi M:N di `item_request_purchase_request_links`.
    2. **Proses ke Item Transit (Auto-Gabung per Cabang Peminta):** Membuka 1 form modal gabungan untuk seluruh item terpilih (dengan pilihan cabang sumber default gudang pusat acuan dan validasi Real ATP). Saat disubmit, sistem **otomatis mengelompokkan item-item yang berasal dari cabang peminta yang sama menjadi 1 dokumen `Stock Transfer` per cabang** (misal 30 item terpilih dengan 10 item dari Cabang Bekasi dan 20 item dari Cabang Sudirman → otomatis menghasilkan **2 dokumen Item Transit**, masing-masing berisi 10 item dan 20 item) dan mencatat seluruh relasi M:N di `item_request_transfer_links`.

### 8. Opsi "Konversi dari Item Request" & Kolom Sumber IR pada Halaman Purchase Request
- Pada modal **Buat Permintaan Pembelian (`PurchaseRequestsPage.tsx`)**, tambahkan pemilih mode seperti di halaman PO: **`Buat Manual`** vs **`Konversi dari Item Request`**.
- Pada mode **`Konversi dari Item Request`**, tampilkan tabel daftar kebutuhan item dari `Item Request` yang sudah disetujui HO dan masih memiliki sisa kuota belum diproses, lengkap dengan checkbox pilih item, nomor IR, nama cabang peminta, nama item, sisa kuantitas, dan input kuantitas yang dikonversi ke PR ini (mencatat tautan ke `item_request_purchase_request_links`).
- Tambahkan kolom **"Sumber Item Request"** pada tabel daftar `Purchase Requests` (dan metadata pada modal detail PR) yang menampilkan daftar badge nomor `IR-YYYYMM-XXXX` terkait (atau *"Permintaan Langsung"* bila dibuat manual).

### 9. Single Source of Truth Pengiriman Item Transit di Modul `Delivery`
- Hilangkan duplikasi/redudansi penyimpanan pengiriman pada modul `inventory`:
  - Seluruh pengiriman fisik **Item Transit (`inventory.stock_transfers`)** wajib diproses melalui **`delivery.shipments`** (`reference_type = 'STOCK_TRANSFER'`, `reference_id = stock_transfer.id`).
  - Pindahkan data historis apa pun dari tabel pengiriman lama di `inventory` (seperti `inventory.stock_transfer_shipments` jika ada) ke `delivery.shipments` lalu hapus tabel pengiriman redundan di `inventory` melalui migrasi SQL bersih.
  - Hapus modal pengiriman duplikat pada frontend `inventory` dan ganti dengan tombol aksi **"Proses Pengiriman (Surat Jalan)"** yang membuka/mengarahkan langsung ke alur `delivery.shipments`.
  - Pastikan ketika surat jalan dengan `reference_type = 'STOCK_TRANSFER'` diberangkatkan (`IN_TRANSIT`) dan dikonfirmasi terima (`DELIVERED` via POD), status `inventory.stock_transfers` otomatis diperbarui (`IN_TRANSIT` → `COMPLETED`), stok cabang asal/tujuan dimutasi secara atomik, dan `quantity_delivered` serta status `Item Request` induk ikut terbarui.

### 10. Rollback Kuota & Status Item Request Saat Draf PR / Item Transit Ditolak atau Dibatalkan
- Perbaiki bug pada **`purchase_request_service.go`** (`Reject` & `Cancel`) dan **`transfer_service.go`** (`Reject` & `Cancel`):
  - Ketika sebuah `Purchase Request` atau `Stock Transfer` (baik masih `DRAFT` maupun `SUBMITTED`/`REQUESTED`) ditolak (`REJECTED`) atau dibatalkan (`CANCELLED`), dalam transaksi `DBTX` yang sama:
    1. Ubah status tautan terkait di `item_request_purchase_request_links` / `item_request_transfer_links` menjadi `'REJECTED'` / `'CANCELLED'`.
    2. Kurangi `quantity_purchased` / `quantity_transferred` pada `inventory.item_request_items` sebesar `allocated_quantity` yang batal tersebut.
    3. Hitung ulang status `inventory.item_requests`: jika belum ada barang yang terkirim (`quantity_delivered == 0`) dan tidak ada alokasi aktif tersisa, **kembalikan status IR ke `APPROVED` (*Disetujui HO*)** agar item otomatis muncul kembali di daftar **Triage** untuk diproses ulang; jika masih ada alokasi aktif lain tetap `PROCESSING`; jika sudah ada pengiriman sebagian tetap `PARTIALLY_FULFILLED`.
    4. Catat peristiwa rollback tersebut ke audit log.

### 11. Perbaikan Error SQL `goods_receipt_id` (42703) & Pencarian Tunggal Debounced AJAX di Lineage
- **Perbaikan SQL `42703` (`backend/internal/modules/supplychain/`):** Periksa seluruh query SQL pada repository/service *Lineage Graph* dan perbaiki referensi kolom `goods_receipt_id` yang salah (ingat: `purchasing.vendor_bills` terhubung ke PO melalui `purchase_order_id` dan ke GRN melalui `purchasing.three_way_matches.goods_receipt_id`, sedangkan `purchasing.debit_notes` memiliki `goods_receipt_id` langsung). Pastikan penelusuran graf berjalan bebas error dari **semua 8 titik awal dokumen** (`IR`, `TRF`, `PR`, `PO`, `SHP`, `GRN`, `BILL`, `DN`).
- **Satu Kolom Pencarian Debounced AJAX (`GET /api/v1/supply-chain/lineage/search?q=...`):**
  - Buat endpoint pencarian lintas dokumen dengan debounce `300ms` yang mencari berdasarkan nomor dokumen, nama cabang, atau nama vendor di seluruh tipe dokumen (`IR`, `TRF`, `PR`, `PO`, `SHP`, `GRN`, `BILL`, `DN`) dan mengembalikan daftar hasil kaya metadata: `document_type`, `document_type_label`, `document_id`, `document_number`, `status`, `status_label`, `status_tone`, `counterparty_name`, `document_date`, dan `total_amount` (nullable, diisi untuk dokumen yang memiliki nilai nominal seperti PO, GRN, Shipment ongkir, Vendor Bill, Debit Note).
  - Pada **`frontend/src/modules/supplychain/LineagePage.tsx`**, hapus dua dropdown terpisah (*Jenis Dokumen* & *Pilih Dokumen*) dan ganti dengan **1 kolom input pencarian AJAX debounce (300 ms)** yang menampilkan daftar pilihan dropdown kaya informasi: **Nomor Dokumen**, **Badge Jenis Dokumen**, **Badge Status**, **Cabang/Vendor**, dan **Nominal Nilai (Rp)** jika tersedia.

---

### Verifikasi & Pembaruan Dokumentasi
1. Perbarui dokumentasi **`docs/modules/purchasing_module_implementation.md`**, **`docs/modules/delivery_module_implementation.md`**, dan **`docs/modules/purchasing_and_delivery_implementation.md`** agar mencerminkan seluruh penyempurnaan di atas.
2. Tambahkan unit/integration test Go untuk:
   - Rollback status `Item Request` saat draf PR dan draf `Stock Transfer` ditolak/dibatalkan.
   - Bulk triage multi-IR menjadi 1 PR dan auto-grouping menjadi 1 `Stock Transfer` per cabang peminta.
   - Penelusuran Lineage dari seluruh 8 jenis dokumen (memastikan tidak ada `SQLSTATE 42703`) serta endpoint `/supply-chain/lineage/search`.
3. Jalankan dan pastikan seluruh gerbang verifikasi lulus:
   - `cd backend && go build ./... && go vet ./... && go test -v ./internal/modules/...`
   - `cd frontend && npm run -s build`
   - `cd frontend && npx playwright test e2e/purchasing-module.spec.ts e2e/delivery-and-lineage.spec.ts`