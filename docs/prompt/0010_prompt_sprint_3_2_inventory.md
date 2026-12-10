Kerjakan implementasi **Sprint 3.2** secara menyeluruh berdasarkan PRD di:
`docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`

### ATURAN WAJIB SEBELUM & SELAMA EKSEKUSI
1. **Baca Konteks & Dokumentasi Sprint Sebelumnya Terlebih Dahulu:**
   - Baca `./CONTEXT.md`, `./MEMORY.md`, `./DESIGN.md`, `docs/modules/INVENTORY_SPRINT_3_1.md`, dan `docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`.
   - **Konvensi Skema & Arsitektur (JANGAN DILANGGAR):**
     - Seluruh PK/FK yang merujuk ke tabel `master.*` (`products`, `ingredients`, `outlets`, `units`, `vendors`, `couriers`) wajib bertipe **`INT`**.
     - Seluruh ID entitas inti `inventory.*` bertipe **`UUID`**, `iam.users(id)` bertipe **`UUID`**, dan `inventory.inventory_audit_logs.id` bertipe **`BIGINT IDENTITY`**.
     - Kolom `inventory.product_stocks.available_quantity` adalah *generated column* (`quantity - reserved_quantity`) — **JANGAN PERNAH** meng-`UPDATE` kolom `available_quantity` secara langsung.
     - Semua kalkulasi kuantitas & biaya memakai `NUMERIC(18,4)` / `shopspring/decimal`.
     - Seluruh mutasi stok, reservasi, transfer, opname, valuasi, dan audit log (`inventory.inventory_audit_logs`) wajib dieksekusi dalam **1 transaksi `DBTX` atomik** (gagal audit = rollback penuh), dengan FEFO & valuasi berjalan di Go Service Layer (tanpa trigger/stored procedure).
     - UI wajib mematuhi `DESIGN.md`: Bahasa Indonesia baku, **0 underscore (`_`)**, **0 UUID mentah**, **0 dump JSON**, grid filter **12-kolom seragam**, serta gunakan kembali komponen `DebouncedItemSelect` dan `UnitInput`.
2. **Protokol Checkpoint Bertahap (WAJIB SETIAP SELESAI 1 FASE):**
   - Jangan menunggu seluruh sprint selesai untuk menyimpan progres. Setiap kali **1 Fase** di bawah ini selesai dan lulus verifikasinya:
     a. Centang (`[x]`) sub-tugas terkait di `docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`.
     b. Perbarui `./CONTEXT.md` (jaga tetap **<= 80 baris**) dengan status fase selesai dan langkah persis berikutnya.
     c. Lakukan `git add` & `git commit` bertahap yang bersih.

---

### URUTAN EKSEKUSI SPRINT 3.2 (6 FASE BERURUTAN)

#### FASE 1: Migrasi Database Idempoten, Backfill Valuasi & Permission RBAC
1. Periksa tabel `inventory.*` yang sudah ada dari migrasi Sprint 3.1 (`17 tabel`), lalu buat file migrasi `.up.sql` dan `.down.sql` yang idempoten untuk melengkapi seluruh tabel & kolom Sprint 3.2 (memastikan seluruh FK ke `master.*` bertipe `INT`):
   - `inventory.stock_reservations` (termasuk kolom `reference_number` dan `notes`)
   - `inventory.stock_transfers`, `inventory.stock_transfer_items`, `inventory.stock_transfer_shipments` (`courier_id INT REFERENCES master.couriers(id)`)
   - `inventory.stock_counts` (termasuk kolom `location_code`), `inventory.stock_count_items`, `inventory.stock_adjustments`
   - `inventory.valuation_layers`, `inventory.cost_adjustments`
   - `inventory.item_serial_numbers`
2. **Backfill Valuasi Awal:** Pada migrasi (atau langkah idempoten setelahnya), lakukan backfill baris awal ke `inventory.valuation_layers` untuk setiap `batch_stocks` aktif (`quantity > 0`) yang belum memiliki lapisan valuasi menggunakan `unit_cost` dari `stock_movement_details` terkait (atau `0` jika belum ada).
3. **Seed RBAC Permissions:** Tambahkan permission baru ke `iam.permissions` dan kaitkan ke role **`INVENTORY_MGR`** & **`HO_MANAGER`** (serta izin baca/ajukan ke **`BRANCH_MGR`**):
   - `inventory:reservation:manage`
   - `inventory:transfer:read`, `inventory:transfer:request`, `inventory:transfer:approve`
   - `inventory:opname:manage`, `inventory:opname:approve`
   - `inventory:valuation:read`, `inventory:valuation:adjust`
4. Uji siklus migrasi di PostgreSQL dan verifikasi seluruh tabel & constraint terbentuk bersih.
5. **[CHECKPOINT FASE 1]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 2: Backend Core — Real ATP, Mesin Reservasi (+ Auto-Release Worker) & Transfer Antar-Cabang
1. **Real Available-to-Promise (ATP) pada `GET /api/v1/inventory/stocks`:**
   - Perbarui perhitungan ketersediaan stok (baik mode per-cabang maupun `consolidated=true`) menggunakan formula Real ATP:
     `effective_available_quantity = MAX(0, quantity - reserved_quantity - unreserved_quarantined_or_expired_qty)`
     (pastikan saldo batch karantina/kedaluwarsa yang sudah terhitung di reservasi aktif tidak dikurangi dua kali).
   - Sertakan field `reserved_quantity`, `unavailable_batch_qty`, dan `effective_available_quantity` pada respons setiap baris stok, serta gunakan **Real ATP** untuk seluruh validasi kecukupan stok keluar/reservasi/transfer.
2. **Mesin Reservasi Stok & Auto-Release:**
   - Implementasikan `GET /api/v1/inventory/reservations`, `POST /api/v1/inventory/reservations`, dan `POST /api/v1/inventory/reservations/:id/release` (atomik memperbarui `product_stocks.reserved_quantity` dan menulis `inventory.inventory_audit_logs`).
   - Terapkan default `expires_at` otomatis jika kosong: `HOLD`/`ORDER` = `+2 jam`, `TREATMENT` = `+24 jam`, `TRANSFER` = `+48 jam`.
   - Implementasikan pelepasan otomatis ganda:
     a. *Lazy Release* sebelum pengecekan ketersediaan atau pembuatan reservasi baru pada outlet & item terkait.
     b. *Background Ticker Worker* di Go (interval **5 menit**) untuk mengubah reservasi `ACTIVE` dengan `expires_at <= NOW()` menjadi `EXPIRED`, mengurangi `reserved_quantity`, dan menulis audit log `RELEASED`.
3. **Transfer Stok Antar-Cabang & Logistik *In-Transit*:**
   - Implementasikan seluruh endpoint & state machine transfer:
     - `GET /api/v1/inventory/transfers` & `GET /api/v1/inventory/transfers/:id`
     - `POST /api/v1/inventory/transfers` (`DRAFT` / `REQUESTED`, mendukung `input_unit_id` multi-satuan)
     - `POST /api/v1/inventory/transfers/:id/approve` (`REQUESTED` → `APPROVED`: validasi Real ATP cabang asal & buat `stock_reservations` otomatis `48h`)
     - `POST /api/v1/inventory/transfers/:id/ship` (`APPROVED` → `IN_TRANSIT`: simpan `stock_transfer_shipments` dengan `courier_id` & `tracking_number`, konsumsi reservasi, potong `batch_stocks` & `product_stocks` cabang asal via **FEFO Engine**, catat `TRANSFER_OUT`, dan ubah status serial number terpilih menjadi `IN_TRANSIT`)
     - `POST /api/v1/inventory/transfers/:id/receive` (`IN_TRANSIT` / `PARTIALLY_RECEIVED` → `PARTIALLY_RECEIVED` / `COMPLETED`: validasi `received + damaged <= sent`; barang baik melakukan upsert `item_batches` mewarisi `batch_number`, `manufactured_date`, & `expiry_date` batch asal + tambah stok & `valuation_layers` cabang tujuan + `TRANSFER_IN`; barang rusak mencatat mutasi `WASTE`; serial number pindah ke cabang tujuan berstatus `IN_STOCK`)
     - `POST /api/v1/inventory/transfers/:id/cancel` (tolak/batalkan sebelum `IN_TRANSIT` & lepas reservasi aktif).
4. **[CHECKPOINT FASE 2]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 3: Backend Lanjutan — Stock Opname, Penyesuaian, Valuasi HPP, Landed Cost, Serial Number & Delta Sync
1. **Stock Opname & Berita Acara Penyesuaian:**
   - Implementasikan `GET /api/v1/inventory/opname`, `GET /api/v1/inventory/opname/:id`, `POST /api/v1/inventory/opname` (bekukan snapshot `system_qty` & `unit_cost` per batch sesuai cakupan `FULL`/`CYCLE`/`SPOT`/`RECOUNT`), `PUT /api/v1/inventory/opname/:id/items` (input `physical_qty` + dukungan `input_unit_id`), dan `POST /api/v1/inventory/opname/:id/submit` (ubah ke `RECONCILED` jika 0 selisih, atau `DIFFERENCE_FOUND` + auto-create draf `stock_adjustments` bertipe `OPNAME_VARIANCE`).
   - Implementasikan `GET /api/v1/inventory/adjustments`, `POST /api/v1/inventory/adjustments` (penyesuaian insidental `DAMAGED`, `EXPIRED`, `FOUND`, `LOST`, `OTHER`), dan `POST /api/v1/inventory/adjustments/:id/post` (wajib permission `inventory:opname:approve`; atomik menambah/mengurangi `batch_stocks`, `product_stocks`, `valuation_layers`, menulis mutasi `OPNAME`/`ADJUSTMENT`, memperbarui status opname induk ke `RECONCILED`, dan menulis audit log).
2. **Valuasi Persediaan (`FIFO` & `Moving Average`) & *Landed Cost*:**
   - Pastikan seluruh transaksi penambahan & pengurangan stok (Saldo Awal, Mutasi Manual, Transfer Masuk/Keluar, Opname Surplus/Defisit) membentuk atau mengonsumsi `inventory.valuation_layers` secara akurat (`FIFO` berdasarkan `received_at ASC` dan `MOVING_AVERAGE` berdasarkan rata-rata tertimbang) serta mencatat HPP aktual ke `stock_movement_details.unit_cost`.
   - Implementasikan `GET /api/v1/inventory/valuation`, `GET /api/v1/inventory/cost-adjustments`, dan `POST /api/v1/inventory/cost-adjustments` (mendistribusikan `amount` biaya tambahan secara proporsional ke `unit_cost` seluruh `valuation_layers` aktif untuk item/batch terkait + audit log `COST_ADJUSTMENT`).
3. **Nomor Seri Garansi & Idempotent Offline Delta Sync:**
   - Implementasikan `GET /api/v1/inventory/serial-numbers`, `POST /api/v1/inventory/serial-numbers`, dan `PATCH /api/v1/inventory/serial-numbers/:id`.
   - Implementasikan `POST /api/v1/inventory/sync/deltas` yang memproses array delta stok secara idempoten memanfaatkan `uk_stock_delta_idempotent` (`sync_batch_id`, `source_id`, item) tanpa menggandakan mutasi saat dikirim ulang.
4. Jalankan `go build ./...`, `go vet ./...`, dan unit/integration tests (`go test ./...`) sampai seluruhnya lulus 100%.
5. **[CHECKPOINT FASE 3]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 4: Seeder Idempoten Data Demo Sprint 3.2
1. Perbarui `backend/seeds/inventory_sprint_3_1_seed.sql` (atau tambahkan `backend/seeds/inventory_sprint_3_2_seed.sql` yang idempoten) untuk mengisi data demonstrasi realistis lintas cabang:
   - Minimal **1 reservasi aktif** pada `ING-FILLER-HA` (mis. `3 Vial` terkunci untuk *Hold Kasir* / *Antrean Tindakan*) agar selisih antara **Saldo** dan **Tersedia (Real ATP)** langsung terlihat nyata.
   - Minimal **2 dokumen transfer antar-cabang** (1 berstatus `APPROVED` dengan reservasi aktif, dan 1 berstatus `IN_TRANSIT` dengan kurir & nomor resi siap diterima cabang tujuan).
   - Minimal **1 sesi Stock Opname** berstatus `DIFFERENCE_FOUND` lengkap dengan draf Berita Acara Penyesuaian (`DRAFT`) siap di-approve.
   - Pastikan seluruh stok awal memiliki **lapisan valuasi (`valuation_layers`)** dan minimal **1 catatan *Landed Cost*** contoh.
   - Minimal **3 nomor seri perangkat kecantikan** (`item_serial_numbers`) dengan masa garansi aktif.
2. Jalankan seeder ke PostgreSQL dan verifikasi datanya masuk bersih tanpa duplikasi saat dijalankan ulang.
3. **[CHECKPOINT FASE 4]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 5: Frontend Implementation (`DESIGN.md` Compliant)
1. **Upgrade `/inventory/stocks` (Real ATP & Modal Rincian Stok Terkunci):**
   - Tampilkan angka **Real ATP** (`effective_available_quantity` + satuan) pada kolom **Tersedia**.
   - Jika terdapat stok terkunci (`reserved_quantity > 0`) atau stok karantina/kedaluwarsa (`unavailable_batch_qty > 0`), tampilkan indikator klikable **`N [Satuan] Terkunci`** / **`M [Satuan] Karantina/ED`** di bawah angka Tersedia.
   - Buat **Modal / Popover Rincian Pengunci Stok** yang menampilkan daftar dokumen pengunci aktif (Nomor Dokumen, Jenis Kunci, Kuantitas, Sisa Waktu Kedaluwarsa) serta tombol **Lepas Kunci** untuk reservasi aktif.
2. **Halaman Baru `/inventory/transfers` (Transfer Antar-Cabang):**
   - KPI cards (*Menunggu Persetujuan*, *Sedang Dikirim / In-Transit*, *Selesai Bulan Ini*).
   - Grid filter 12-kolom seragam (Cabang Asal, Cabang Tujuan, Status, Pencarian Nomor Transfer, Reset Filter).
   - Modal **Buat Pengajuan Transfer** menggunakan `DebouncedItemSelect` dan `UnitInput`.
   - Drawer / Modal **Detail & Aksi Transfer**: tombol **Setujui**, form **Input Pengiriman** (pilih kurir dari `master.couriers`, nomor resi, estimasi tiba), form **Verifikasi Penerimaan** (input jumlah diterima baik vs rusak per item), serta tombol **Batalkan / Tolak**.
3. **Halaman Baru `/inventory/opname` (Stock Opname & Penyesuaian):**
   - Tab ganda: **Sesi Stock Opname** dan **Berita Acara Penyesuaian**.
   - Modal **Mulai Sesi Opname** (pilih cabang, tipe `Full / Cycle / Spot / Recount`, lokasi rak).
   - Halaman/Drawer **Kertas Kerja Hitung Fisik**: menampilkan `Stok Sistem (Frozen)` per batch, input `Hitung Fisik` (dengan konversi satuan via `UnitInput`), kalkulasi otomatis `Selisih Kuantitas` dan `Selisih Nilai (Rp)`, tombol **Simpan Progres** dan **Selesaikan Penghitungan**.
   - Tab **Berita Acara Penyesuaian**: form buat penyesuaian insidental (`Rusak`, `Kedaluwarsa`, `Ditemukan`, `Hilang`) serta tombol **Setujui & Posting Penyesuaian** dengan konfirmasi alasan.
4. **Halaman Baru `/inventory/valuation` (Valuasi Stok & *Landed Cost*):**
   - KPI cards (*Total Nilai Aset Persediaan*, *Total SKU Tervaluasi*, *Penyesuaian Landed Cost Bulan Ini*).
   - Grid filter 12-kolom (Cabang, Jenis Item, Metode Valuasi `FIFO` / `Moving Average`, Pencarian Item).
   - Tabel valuasi per item & cabang dengan ekspansi baris untuk melihat **Lapisan Valuasi (`valuation_layers`)** (tanggal masuk, sisa kuantitas, HPP per satuan, subtotal nilai), serta modal **Catat Landed Cost**.
5. **Upgrade `/inventory/batches` (Tab Nomor Seri & Garansi):**
   - Tambahkan tab kedua **Nomor Seri & Garansi** lengkap dengan grid filter 12-kolom, modal **Registrasi Nomor Seri**, dan aksi ubah status/masa garansi.
6. Daftarkan seluruh rute baru dan submenu sidebar **Inventory** (*Transfer Antar-Cabang*, *Stock Opname*, *Valuasi Stok*) sesuai permission RBAC, lalu jalankan `npm run -s build` hingga 0 error.
7. **[CHECKPOINT FASE 5]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 6: Pengujian Playwright E2E & Dokumentasi Lengkap
1. Perluas `frontend/e2e/inventory-module.spec.ts` (login `inventory.manager`) untuk menguji seluruh alur nyata Sprint 3.2:
   - `/inventory/stocks`: verifikasi Real ATP membedakan Saldo vs Tersedia saat ada stok terkunci/karantina, klik badge `Terkunci` membuka modal daftar reservasi aktif, dan aksi `Lepas Kunci` mengembalikan angka Tersedia.
   - `/inventory/transfers`: buat pengajuan transfer baru → setujui (`APPROVED`) → kirim dengan kurir & resi (`IN_TRANSIT`, stok asal terpotong FEFO) → terima barang di cabang tujuan dengan kombinasi qty baik & qty rusak (`COMPLETED`, batch & ED terwarisi di cabang tujuan, qty rusak masuk mutasi `WASTE`).
   - `/inventory/opname`: mulai sesi opname `SPOT`, input fisik berselisih → submit menghasilkan draf penyesuaian → klik **Setujui & Posting** dan verifikasi saldo stok & audit log terbarui.
   - `/inventory/valuation`: verifikasi laporan aset stok & posting **Landed Cost** menaikkan HPP lapisan valuasi aktif.
   - `/inventory/batches` tab **Nomor Seri & Garansi**: registrasi nomor seri baru dan ubah statusnya.
   - Pastikan seluruh data fixture pengujian E2E dibersihkan kembali di `afterAll` tanpa merusak data seed, dan seluruh skenario E2E lulus `PASS` 100%.
2. Buat dokumentasi teknis & operasional lengkap Sprint 3.2 di `docs/modules/INVENTORY_SPRINT_3_2.md` (diagram alur, daftar endpoint API, matriks RBAC, dan panduan operator).
3. Perbarui `./MEMORY.md`, centang seluruh checklist `[x]` di `docs/prd/012_prd_sprint_3_2_transfer_antar_cabang_stock_opname_valuasi_hpp_reservasi_stok.md`, perbarui `./CONTEXT.md` (maks. 80 baris) dengan status **Sprint 3.2 SELESAI ✅** dan target modul berikutnya (**Purchasing: PR → PO → GRN**), lalu lakukan `git commit` final.