Kerjakan penyempurnaan menyeluruh pada modul `inventory` yang mencakup:
1. Penanaman aturan standar permanen (penamaan file berbasis domain, KPI sinkron cabang/filter aktif, grid filter 12-kolom + rentang tanggal, dan sorting `ASC`/`DESC` seluruh kolom) ke dokumentasi proyek.
2. Refactoring struktur file backend (`sprint32_*` → file berbasis domain fitur).
3. Integrasi **Biaya Ongkos Kirim** pada Transfer Antar-Cabang (otomatis terposting sebagai *Landed Cost* saat barang diterima) serta **Pemilih Batch (`batch_id`)** pada form *Catat Landed Cost*.
4. Penyempurnaan halaman `/inventory/transfers`, `/inventory/opname`, dan `/inventory/valuation` (sinkronisasi KPI cabang aktif, kolom selisih satuan opname, pemilih periode dinamis KPI Landed Cost, filter rentang tanggal, sorting `ASC`/`DESC` seluruh kolom, dan pagination riwayat).

### ATURAN ARSITEKTUR & KONVENSI (WAJIB DIPATUHI)
- Baca `./CONTEXT.md`, `./MEMORY.md`, `./DESIGN.md`, `./AGENTS.md` (jika ada), dan `docs/modules/INVENTORY_SPRINT_3_2.md` terlebih dahulu.
- Pertahankan Hybrid ID (`master.*` = `INT`, `inventory.*` = `UUID`, audit log = `BIGINT IDENTITY`), aritmatika `NUMERIC(18,4)` / `shopspring/decimal`, dan transaksi atomik `DBTX`.
- Jangan pernah meng-`UPDATE` kolom *generated* (`available_quantity`, `variance_qty`, `variance_value`).
- UI wajib mengikuti `DESIGN.md`: Bahasa Indonesia baku, **0 underscore (`_`)**, **0 UUID mentah**, **0 dump JSON**, grid filter **12-kolom proporsional tanpa elemen tumpang tindih**, dan tombol **Reset Filter**.
- Lakukan `git commit` bertahap setiap kali menyelesaikan 1 fase dan lulus verifikasinya, serta perbarui `./CONTEXT.md` (jaga tetap **<= 80 baris**).

---

### FASE 1: Tanamkan Aturan Permanen di `MEMORY.md`, `AGENTS.md` & `DESIGN.md`
Tambahkan aturan wajib yang mengikat untuk seluruh pengerjaan modul saat ini dan ke depan di `./MEMORY.md` serta `./AGENTS.md` (jika ada) dan selaraskan di `./DESIGN.md`:
1. **Standar Penamaan File Kode:** DILARANG menamai file kode berdasarkan nomor sprint (`sprint31_*`, `sprint32_*`, dst.). Seluruh file di `backend` maupun `frontend` wajib dinamai berdasarkan **domain/fitur bisnisnya** (contoh: `transfer_service.go`, `opname_repository.go`, `valuation_handler.go`).
2. **Standar Baku Filter, Sorting & KPI Summary Card (Wajib di Setiap Halaman Workspace):**
   - **KPI Summary Card (`StatCard`) Wajib Sinkron dengan Filter & Cabang Aktif:** Angka pada seluruh kartu KPI di bagian atas halaman **tidak boleh** menghitung seluruh cabang secara global apabila pengguna sedang berada di cabang tertentu (mis. Cabang Kemang) atau sedang menerapkan filter cabang/tanggal/status. Query KPI di backend dan state di frontend wajib bereaksi langsung terhadap perubahan `activeOutletId` maupun filter halaman.
   - **Grid Filter 12-Kolom Lengkap & Tidak Tumpang Tindih:** Bar filter wajib disusun rapi menggunakan grid 12-kolom (`lg:grid-cols-12`) dengan lebar kolom proporsional (`col-span-2` s/d `col-span-4`), tinggi input seragam (`h-9`/`h-10`), label jelas, dan tombol **Reset Filter** yang sejajar tanpa bertabrakan/overflow di layar desktop maupun tablet.
   - **Filter Rentang Tanggal Wajib pada Halaman Transaksional:** Setiap halaman daftar dokumen/transaksi (Mutasi, Transfer, Stock Opname, Berita Acara Penyesuaian, Riwayat Landed Cost, Purchasing, Sales) wajib menyediakan filter **Dari Tanggal (`date_from`)** dan **Sampai Tanggal (`date_to`)**.
   - **Sorting `ASC` & `DESC` Server-Side di Seluruh Kolom Tabel:** Setiap tabel data utama wajib mendukung pengurutan `ASC` → `DESC` → default pada **seluruh kolom** (dengan whitelist kolom di backend Go, `NULLS LAST` untuk kolom tanggal, dan indikator panah arah sort di header tabel).

---

### FASE 2: Migrasi Database Idempoten (`shipping_cost` pada Pengiriman Transfer)
1. Buat file migrasi idempoten `.up.sql` dan `.down.sql` untuk menambahkan kolom `shipping_cost` pada `inventory.stock_transfer_shipments`:
   ```sql
   ALTER TABLE inventory.stock_transfer_shipments
       ADD COLUMN IF NOT EXISTS shipping_cost NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0);
   ```
2. Jalankan migrasi ke PostgreSQL dan verifikasi kolom terbentuk bersih tanpa error.

---

### FASE 3: Refactoring Struktur File Backend Berbasis Domain (`sprint32_*` → Domain Files)
1. Pecah dan ganti nama seluruh file berawalan `sprint32` di `backend/internal/modules/inventory/` menjadi file berbasis domain fitur (tanpa mengubah kontrak endpoint maupun perilaku logika yang sudah lulus test):
   - **`domain/`:** Pecah `sprint32.go` → `reservation.go`, `transfer.go`, `opname.go`, `valuation.go`, `serial_number.go`, `delta_sync.go`.
   - **`repository/`:** Pecah `sprint32_repository.go` & `sprint32_extra_repository.go` → `reservation_repository.go`, `transfer_repository.go`, `opname_repository.go`, `valuation_repository.go`, `serial_number_repository.go`, `delta_sync_repository.go`.
   - **`service/`:** Pecah `sprint32_service.go` & `sprint32_ops_service.go` → `reservation_service.go`, `transfer_service.go`, `opname_service.go`, `valuation_service.go`, `serial_number_service.go`, `delta_sync_service.go`.
   - **`handler/`:** Pecah `sprint32_handler.go` → `reservation_handler.go`, `transfer_handler.go`, `opname_handler.go`, `valuation_handler.go`, `serial_number_handler.go`, `delta_sync_handler.go` (tetap terdaftar rapi di `routes.go`).
   - **`service/` (Test):** Ganti nama `sprint32_integration_test.go` → `inventory_ops_integration_test.go`.
2. Hapus seluruh sisa file bernama `sprint32*` setelah pemindahan selesai, dan pastikan `go build ./...` lulus.

---

### FASE 4: Backend — Penyempurnaan API Transfer (`transfer.go`, `transfer_repository.go`, `transfer_service.go`, `transfer_handler.go`)
1. **Sinkronisasi KPI Summary Card dengan Cabang & Filter Aktif (`GET /api/v1/inventory/transfers`):**
   - Pastikan perhitungan `summary` (`pending_approval`, `in_transit`, `completed_this_month`) menggunakan **klausa `WHERE` yang sama** dengan filter aktif (termasuk `outlet_id` / cabang aktif yang melibatkan cabang tersebut baik sebagai pengirim maupun penerima, `source_outlet_id`, `target_outlet_id`, `status`, `date_from`, `date_to`, dan `search`). Saat pengguna memilih cabang **Kemang**, KPI hanya menghitung transfer milik Kemang, bukan Sudirman atau seluruh klinik.
2. **Filter Rentang Tanggal & Sorting `ASC`/`DESC`:**
   - Tambahkan query param `date_from` dan `date_to` (`YYYY-MM-DD`, memfilter berdasarkan `requested_at::date`).
   - Tambahkan query param `sort_by` & `sort_dir` (`asc` | `desc`) dengan whitelist ketat untuk seluruh kolom: `transfer_number`, `source_outlet_name`, `target_outlet_name`, `item_count`, `requested_at`, `estimated_arrival` (`NULLS LAST`), dan `status`.
3. **Ongkos Kirim Transfer & Auto-Post *Landed Cost* saat Penerimaan:**
   - Tambahkan field `shipping_cost` (`decimal.Decimal`, default `0`, validasi `>= 0`) pada DTO input pengiriman transfer (`POST /api/v1/inventory/transfers/:id/ship`) dan DTO detail pengiriman (`ShipmentDTO` pada `GET /api/v1/inventory/transfers` & `GET /api/v1/inventory/transfers/:id`).
   - Simpan `shipping_cost` ke `inventory.stock_transfer_shipments` saat `ship` dieksekusi.
   - Pada saat penerimaan transfer (`POST /api/v1/inventory/transfers/:id/receive`):
     - Jika `shipment.shipping_cost > 0` dan total `quantity_received > 0` pada penerimaan tersebut, serta belum pernah tercatat `cost_adjustments` dengan `source_document_type = 'STOCK_TRANSFER'` dan `source_document_id = transfer.id`:
       a. Distribusikan `shipping_cost` secara proporsional ke seluruh baris item/batch yang diterima baik (`quantity_received > 0`) di `target_outlet_id` (pembobotan berdasarkan nilai `quantity_received * unit_cost` jika total nilai `> 0`, atau berdasarkan `quantity_received` jika `unit_cost == 0`; selisih pembulatan dimasukkan ke baris terakhir agar total distribusi persis sama dengan `shipping_cost`).
       b. Untuk setiap baris yang mendapat alokasi, dalam **transaksi `DBTX` yang sama**:
          - Insert baris ke `inventory.cost_adjustments` dengan `outlet_id = target_outlet_id`, `batch_id = dest_batch_id`, `adjustment_type = 'FREIGHT'`, `amount = allocated_amount`, `source_document_type = 'STOCK_TRANSFER'`, `source_document_id = transfer.id`, dan `notes = 'Ongkos kirim transfer ' + transfer.transfer_number`.
          - Tambahkan kenaikan HPP per unit (`allocated_amount / quantity_received`) ke kolom `unit_cost` pada `inventory.valuation_layers` yang baru dibuat untuk penerimaan tersebut.
          - Catat audit log `COST_ADJUSTMENT` (`POSTED`) ke `inventory.inventory_audit_logs`.

---

### FASE 5: Backend — Penyempurnaan API Stock Opname & Valuasi (`opname_*` & `valuation_*`)
1. **Stock Opname & Penyesuaian (`GET /api/v1/inventory/opname` & `GET /api/v1/inventory/adjustments`):**
   - **KPI Summary Report:** Sertakan objek `summary` pada respons `GET /api/v1/inventory/opname` yang menghitung berdasarkan cabang & filter aktif: `total_sessions`, `in_progress_count` (`DRAFT` / `IN_PROGRESS`), `difference_found_count` (`DIFFERENCE_FOUND`), dan `total_variance_value` (akumulasi selisih nilai Rupiah).
   - **Agregasi Selisih Satuan (`unit_variance_summary`, `surplus_qty`, `deficit_qty`, `net_variance_qty`):** Untuk setiap baris sesi opname (`stock_counts`) maupun berita acara penyesuaian (`stock_adjustments`), hitung selisih kuantitas per satuan dasar dari item-item di dalamnya (jika 1 satuan hasilkan string terformat seperti `"+2 VIAL"` / `"-3 VIAL"` / `"0 (Sesuai)"`, dan jika multi-satuan hasilkan ringkasan per satuan seperti `"+1 BOX, -4 VIAL"`).
   - **Filter Rentang Tanggal & Sorting `ASC`/`DESC`:** Tambahkan filter `date_from` dan `date_to` (`YYYY-MM-DD`, memfilter `scheduled_date` pada Opname dan `created_at::date` pada Berita Acara Penyesuaian), serta `sort_by` & `sort_dir` (`asc` | `desc`) dengan whitelist ketat:
     - Opname: `count_number`, `outlet_name`, `count_type`, `scheduled_date`, `item_count`, `net_variance_qty`, `total_variance_value`, `status`.
     - Penyesuaian: `adjustment_number`, `outlet_name`, `adjustment_type`, `created_at`, `net_variance_qty`, `total_variance_value`, `status`.
2. **Valuasi Persediaan & *Landed Cost* (`valuation_*`):**
   - **KPI Landed Cost Dinamis (`GET /api/v1/inventory/valuation`):** Tambahkan query param `landed_period` (`1w` [7 hari terakhir], `2w` [14 hari terakhir], `1m` [bulan berjalan / 30 hari terakhir — default], `3m`, `6m`, `1y`, atau `custom`), `landed_from`, dan `landed_to` (`YYYY-MM-DD`) untuk menghitung `landed_cost_period_total` (serta pertahankan `landed_cost_this_month` untuk kompatibilitas mundur) sesuai cabang aktif (`outlet_id`) dan rentang waktu yang dipilih.
   - **Filter, Sort & Pagination Riwayat Landed Cost (`GET /api/v1/inventory/cost-adjustments`):** Tambahkan dukungan query param `outlet_id` (`INT`), `adjustment_type`, `date_from`, `date_to` (`posted_at::date`), `search` (nama/kode item, nomor batch, atau catatan), `sort_by` & `sort_dir` (`posted_at`, `item_name`, `outlet_name`, `adjustment_type`, `amount`), serta `page` & `limit` (kembalikan format `{ items: [...], total, page, limit }`).
   - **Distribusi *Landed Cost* Spesifik per Batch (`POST /api/v1/inventory/cost-adjustments`):** Saat `batch_id` dikirim (tidak `null`), validasi bahwa batch tersebut milik item terpilih dan memiliki lapisan valuasi aktif (`quantity_remaining > 0`) di `outlet_id` terpilih (kembalikan error Bahasa Indonesia yang jelas jika tidak ditemukan), distribusikan `amount` secara proporsional **hanya** ke `valuation_layers` milik batch tersebut, dan simpan `batch_id` ke `inventory.cost_adjustments`. Jika `batch_id` `null`, pertahankan distribusi proporsional ke seluruh lapisan aktif item tersebut di `outlet_id` terpilih.
3. Jalankan `cd backend && go build ./... && go vet ./... && go test -v ./internal/modules/...` hingga 100% `PASS`.

---

### FASE 6: Frontend — Penyempurnaan `/inventory/transfers`, `/inventory/opname` & `/inventory/valuation`
1. **Halaman Transfer Antar-Cabang (`frontend/src/modules/inventory/InventoryTransfersPage.tsx`, `types.ts`, `api.ts`, `format.ts`):**
   - Sinkronkan state filter cabang dengan `activeOutletId` saat pengguna mengganti cabang di header aplikasi, dan kirim parameter filter aktif ke endpoint sehingga **3 KPI Summary Card** selalu akurat sesuai cabang & filter yang dipilih.
   - Rapikan bar filter dalam **grid 12-kolom proporsional tanpa tumpang tindih**: Cabang Asal (`col-span-2`), Cabang Tujuan (`col-span-2`), Status (`col-span-2`), Dari Tanggal (`col-span-2`), Sampai Tanggal (`col-span-2`), Cari Nomor Transfer (`col-span-2`), serta tombol **Reset Filter** yang rapi.
   - Jadikan seluruh header kolom tabel dapat di-sort (`ASC` → `DESC` → default) dengan ikon indikator arah sort yang jelas.
   - Pada form/modal **Input Pengiriman (`ship`)**, tambahkan input **Biaya Ongkos Kirim (Rp)** (`type="number"`, `min="0"`, default `0`) dengan keterangan: *"Biaya ongkos kirim akan otomatis dibebankan sebagai Landed Cost ke HPP item di cabang tujuan saat barang diterima."*
   - Pada modal/drawer **Detail Transfer**, tampilkan informasi **Biaya Ongkos Kirim** di bagian informasi pengiriman beserta badge status *"Dibebankan ke HPP Tujuan"* jika transfer sudah diterima.
   - Pastikan `SOURCE_DOCUMENT_LABELS` memetakan `'STOCK_TRANSFER'` sebagai **`Transfer Antar-Cabang`** di seluruh tabel riwayat.
2. **Halaman Stock Opname (`frontend/src/modules/inventory/InventoryOpnamePage.tsx`):**
   - Tambahkan **4 KPI Summary Cards** di bagian atas (*Total Sesi Opname*, *Sedang Dihitung*, *Ditemukan Selisih*, *Total Selisih Nilai Rp*) yang otomatis mengikuti cabang aktif (`activeOutletId`) dan filter yang diterapkan.
   - Pada tabel **Sesi Stock Opname** dan tabel **Berita Acara Penyesuaian**, tambahkan kolom khusus **Selisih Satuan** (menampilkan badge/teks hijau untuk selisih lebih `+...`, merah untuk selisih kurang `-...`, dan abu-abu `0 / Sesuai` bila nihil) tepat di sebelah kolom **Selisih Nilai (Rp)**, serta pastikan kertas kerja hitung fisik menampilkan angka + singkatan satuan dasar pada kolom selisih kuantitas.
   - Tambahkan input **Dari Tanggal** dan **Sampai Tanggal** beserta **Reset Filter** dalam grid 12-kolom tanpa tumpang tindih, serta aktifkan header kolom sortable (`ASC` → `DESC` → default) pada kedua tab (*Sesi Stock Opname* dan *Berita Acara Penyesuaian*).
3. **Halaman Valuasi Persediaan (`frontend/src/modules/inventory/InventoryValuationPage.tsx`):**
   - Sinkronkan filter cabang dengan `activeOutletId` dan tambahkan pemilih periode kompak pada kartu KPI ketiga (**Landed Cost**) dengan opsi `1 Minggu Ini` (`1w`), `2 Minggu Ini` (`2w`), `1 Bulan Ini` (`1m`, default), `3 Bulan Ini` (`3m`), `6 Bulan Ini` (`6m`), `1 Tahun Ini` (`1y`), dan `Kustom` (`custom` — menampilkan 2 input tanggal `Dari` & `Sampai`). Label kartu KPI otomatis menyesuaikan periode terpilih dan mengambil `report?.landed_cost_period_total ?? 0`.
   - Pada section **Riwayat Landed Cost**, tambahkan bar filter **grid 12-kolom** (Cabang `lg:col-span-3`, Jenis Biaya `lg:col-span-2`, Dari Tanggal `lg:col-span-2`, Sampai Tanggal `lg:col-span-2`, Cari Item/Batch/Catatan `lg:col-span-3` dengan debounce 300ms + tombol **Reset Filter**), header kolom sortable `ASC`/`DESC`, serta kontrol pagination (`Sebelumnya`, `Halaman X / Y`, `Berikutnya`).
   - Pada `LandedCostDialog` (**Catat Landed Cost**), tambahkan state `batchId` (reset setiap kali `outletId`, `itemType`, atau `item` berubah), ambil daftar batch aktif item tersebut pada `outletId` terpilih, dan tampilkan dropdown **`Batch (Opsional)`** tepat di bawah field **Item** (opsi default: `Semua batch aktif (dibagi proporsional)` dengan `value=""`, diikuti daftar batch spesifik `Nomor Batch — Kedaluwarsa (Sisa: X SATUAN)`), lalu kirim `batch_id: batchId === '' ? null : batchId`.
4. Jalankan `cd frontend && npm run -s build` hingga 0 error TypeScript.

---

### FASE 7: Pengujian Playwright E2E & Pembaruan Dokumentasi Final
1. Perbarui `frontend/e2e/inventory-module.spec.ts` untuk memverifikasi seluruh skenario baru:
   - Pergantian cabang aktif (mis. **Kemang** vs **Sudirman**) memperbarui KPI Summary Card pada `/inventory/transfers`, `/inventory/opname`, dan `/inventory/valuation`.
   - Filter rentang tanggal (`Dari` – `Sampai`) dan sorting `ASC`/`DESC` bekerja tanpa error pada `/inventory/transfers`, `/inventory/opname`, dan tabel **Riwayat Landed Cost** di `/inventory/valuation`.
   - Kolom **Selisih Satuan** tampil berdampingan dengan **Selisih Nilai (Rp)** pada `/inventory/opname`.
   - Pemilih periode dinamis pada KPI card **Landed Cost** (`1 Minggu Ini`, `3 Bulan Ini`, `Kustom`) memperbarui nilai kartu sesuai rentang waktu.
   - Alur **Transfer Antar-Cabang dengan Ongkos Kirim**: isi ongkos kirim (mis. `Rp 50.000`) saat mengirim transfer → terima barang di cabang tujuan → verifikasi `unit_cost` pada lapisan valuasi cabang tujuan bertambah proporsional dan entri `Ongkos Kirim` muncul di **Riwayat Landed Cost** dengan referensi nomor batch tujuan.
   - Alur **Catat Landed Cost per Batch**: pilih Cabang, Item, dan spesifik **Batch** pada modal *Catat Landed Cost* → simpan → verifikasi hanya `unit_cost` pada lapisan batch tersebut yang meningkat dan nomor batch tampil pada **Riwayat Landed Cost**.
   - Jalankan `npx playwright test e2e/inventory-module.spec.ts` hingga seluruh skenario `PASS` dan data uji dibersihkan kembali di `afterAll`.
2. Perbarui peta file & kontrak API di `docs/modules/INVENTORY_SPRINT_3_2.md`, pastikan aturan baru sudah tercatat di `./MEMORY.md`, `./AGENTS.md` (jika ada), dan `./DESIGN.md`, perbarui `./CONTEXT.md` (maks. 80 baris), lalu lakukan `git commit` final yang bersih.