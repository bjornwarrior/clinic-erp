Lakukan audit kode aktual lalu perbaiki **seluruh 9 temuan QA manual pengguna** pada branch `feat/sprint-3-accounting-write-path` (HEAD `135d87f`) dalam satu rangkaian perbaikan bersih & terverifikasi **sebelum PR di-merge**:

1. **Upload Foto Langsung** (bukan input URL teks) pada bukti kerusakan di **Shipment (Delivery POD)** dan **GRN (*Destroy on Site* / Waste)**.
2. **Jurnal `WRITE_OFF_APPROVE` untuk barang rusak dari Item Transit / Delivery POD** (wajib menjurnal `Debit 5100 / Kredit 1101, 1102, atau 1200`, tidak boleh 0 jurnal) + **banner penjelasan UI** untuk *write-off* dari `GRN_QC_REJECTED` (yang memang sengaja 0 jurnal).
3. **Konsistensi per-outlet akun `2110` & audit *landed cost* transfer** (temuan `JE-202612-0110` s.d. `0112`: `2110` terpisah Bekasi vs Sudirman, serta cek apakah ongkir `Rp 10.000` di `FREIGHT_ALLOCATE` seharusnya ikut masuk ke `unit_cost` transfer `STOCK_TRANSFER_COMPLETE`).
4. **Kalkulasi & label sisa di halaman Triage Item Request** (`Diminta`, `Diproses`, `Diterima Baik`, `Rusak Transit`, `Belum Diproses`, dan `Sisa Kebutuhan Riil = Diminta - Diterima Baik` sehingga kasus 10/5/4/1 jelas menunjukkan **5 belum diproses + 1 defisit rusak = 6 sisa kebutuhan**).
5. **Tombol `Batalkan PR` tetap tersedia walau `APPROVED`** selama belum diproses menjadi PO aktif (wajib alasan, lepas alokasi IR kembali ke Triage, + guardrail backend).
6. **Transparansi & akurasi perhitungan Harga Bruto, Diskon, Subtotal (DPP), Pajak per baris/satuan, & Total** di halaman **PO**, **Shipment (nilai neto)**, dan **Faktur Pemasok** (GRN tetap fokus kuantitas operasional) + verifikasi PPN dihitung dari DPP.
7. **Dukungan kirim ulang vendor (*re-delivery*) via GRN berikutnya untuk barang ditolak QC** yang belum diselesaikan secara finansial (Nota Debit aktif) + perbaikan rumus sisa terima PO & status pemenuhan PO.
8. **Perbaikan *state gating* tombol & ringkasan "Dokumen Terkait"**:
   - **Faktur (`BILL`) berstatus `CANCELLED` / `PAID`:** sembunyikan tombol **`Setujui Selisih`** & **`Cocokkan Ulang`** (+ backend tolak `422`).
   - **Shipment (`logistics/shipments` / `/delivery/shipments`):** sembunyikan tombol **Teruskan ke GRN / Catat GRN** bila relasi 1:1 GRN aktif sudah ada (ganti badge `GRN Tercatat` + tautan `GRN-...`); tombol buat faktur hanya tampil bila masih eligible (belum ditagih penuh, else tautan `BILL-...`); tambah bagian ringkas **Dokumen Terkait** (`PO-...`, `GRN-...`, `BILL-...`) + tombol **Lihat Alur Dokumen** ke `/supply-chain/lineage`.
   - **PO:** sembunyikan tombol **Catat GRN** bila sisa terima GRN = `0` atau PO `CLOSED`/`CANCELLED` (ganti status `Semua Barang Diterima` / terselesaikan + tautan ke GRN terkait).
9. **Nota Debit (`/purchasing/returns`) — Tombol `Sengketa` (`DISPUTED`) & `Vendor Menolak` (`REJECTED_BY_VENDOR`, Opsi 1 *Auto `REVERSAL`*):** tambahkan alur tanggapan penolakan/sengketa dari `ISSUED_TO_VENDOR` agar tidak buntu, lengkap dengan alasan wajib, pemulihan sisa tagihan faktur, dan jurnal pembalik otomatis (*append-only*) saat ditolak final.

**BATASAN WAJIB:**
- **Jangan mengubah atau menghapus `journal_entries` historis** (`JE-202612-0110..0114` dan seluruh data uji `[UJI-ACC-SPRINT3]` / `[UJI-ACC-FIX]`). Buktikan perbaikan lewat unit/integration test dan skenario uji live baru `[UJI-QA-FIX]` (biarkan data uji baru di DB lokal; bersihkan skrip/screenshot sementara sehingga `git status` bersih).
- **Jangan menyentuh file PRD untracked `docs/prd/019_*`** atau membuat fitur baru di luar 9 temuan di atas.
- **Patuhi `AGENTS.md` & `DESIGN.md`:** Hybrid ID, `NUMERIC(18,4)` / `shopspring/decimal`, atomisitas `DBTX`, Bahasa Indonesia baku (**0 underscore**, **0 UUID mentah**, **0 JSON mentah**), `formatRupiah()`, `ConfirmActionModal`, Global Toast `2500ms`, media upload validasi `jpeg`/`png`/`webp` maks 5MB (mengikuti pola `backend/uploads/hr/photos/`), dan tidak ada horizontal scrollbar halaman.

---

### Tahap 0: Audit Akar Masalah di Kode Aktual (Wajib Sebelum Mengubah Kode)
1. Baca `AGENTS.md`, `DESIGN.md`, `CONTEXT.md`, serta `git status`.
2. Inspeksi seluruh file & route aktual (jangan menebak nama kolom/field):
   - **Route halaman:** pastikan path aktual halaman Shipment (`logistics/shipments` vs `/delivery/shipments` di `frontend/src/App.tsx`), PO, GRN, Triage IR, PR, Faktur Pemasok (`VendorBillsPage.tsx`), Write-Off (`StockWriteOffsPage.tsx`), dan Nota Debit (`/purchasing/returns`).
   - **Upload bukti eksisting:** cek helper upload di `hr` atau modul lain yang bisa dipakai ulang/dijadikan pola, konfigurasi `/uploads` & volume `docker-compose.yml`, serta input URL foto di **Delivery POD** (`DeliveryShipmentsPage.tsx` / modal receive) dan **GRN *Destroy on Site*** (`GoodsReceiptsPage.tsx` / modal QC).
   - **Write-off & jurnal:** logika pembuatan dan approval `stock_write_offs` untuk asal **`DELIVERY_POD` / `STOCK_TRANSFER`** vs **`GRN_QC_REJECTED`** (nilai `deducts_inventory`, `source_document_type`, hook `WRITE_OFF_APPROVE` di `waste` / `accounting`).
   - **Ongkir `2110` & *landed cost* transfer:** `delivery` (`FREIGHT_ALLOCATE` vs `STOCK_TRANSFER_COMPLETE`) & `purchasing` (`VENDOR_BILL_POST` untuk `bill_type = 'FREIGHT'` dan `GOODS`). Periksa `outlet_id` pada baris Debit `2110` dan apakah biaya `FREIGHT_ALLOCATE` ikut masuk ke `unit_cost` transfer.
   - **Triage Item Request:** query & UI untuk `qty_requested`, `qty_allocated`/`processed`, `qty_received`, `qty_damaged`.
   - **Cancel Purchase Request:** endpoint & UI (syarat status & pelepasan alokasi `item_request_items`).
   - **Harga, Diskon, DPP, & Pajak:**
     - PO: bagaimana `subtotal`, diskon baris (`ITEM_LINE_DISCOUNT` / `MINIMUM_QUANTITY_TIER`), diskon header (`MINIMUM_ORDER_AMOUNT` / `EARLY_PAYMENT_TERM`), `base_unit_cost`, dan `tax_amount` dihitung & dikembalikan API.
     - Shipment (`delivery.shipments` & itemnya): apakah memakai harga bruto PO atau `base_unit_cost` neto, dan apakah mempengaruhi alokasi `BY_VALUE`.
     - Faktur Pemasok (`purchasing.vendor_bills` & `vendor_bill_items`): apakah kolom bruto/diskon/pajak per item sudah ada di DB atau hanya `unit_cost`/`subtotal_amount` neto — dan verifikasi **PPN dihitung dari DPP (setelah diskon), bukan dari bruto** (serta cek apakah ada konsep *tax-inclusive* di kode).
     - **Audit contoh nyata `7.000.000 → 6.300.000`** dari data DB lokal bila ada, untuk memastikan apakah berasal dari diskon item, diskon tier, atau diskon header PO.
   - **Rumus `remaining_qty` GRN pada PO:** cek mengapa 3 item ditolak (`1, 2, 2`) hanya menyisakan 2 item di GRN kedua, dan apakah backend sudah menolak GRN ganda atas shipment sama (DO → GRN 1:1) maupun GRN melebihi sisa qty PO.
   - **State gating tombol existing:** `Setujui Selisih` & `Cocokkan Ulang` (`VendorBillsPage.tsx`), `Teruskan ke GRN` & `Buat Faktur` (`DeliveryShipmentsPage.tsx`), `Catat GRN` (halaman PO).
   - **Nota Debit (`purchasing.debit_notes` & `/purchasing/returns`):** cek DDL/enum status eksisting (`ISSUED_TO_VENDOR`, `DISPUTED`, `ACCEPTED_BY_VENDOR`, `REJECTED_BY_VENDOR`, `CANCELLED`), endpoint transisi status yang sudah ada, hook jurnal `DEBIT_NOTE_ISSUE`, mekanisme *reversal* eksisting (`ReverseJournal`), efek ke sisa tagihan `vendor_bills`, dan apakah retur stok aktif memotong stok saat `DRAFT`/`ISSUED_TO_VENDOR` atau saat `ACCEPTED_BY_VENDOR`.

---

### Tahap 1: Implementasi Perbaikan (Berurutan per Area)

#### A. Upload Foto Bukti Kerusakan (Shipment POD & GRN *Destroy on Site*)
- Buat endpoint upload gambar terotorisasi mengikuti pola `hr` (mis. `POST /api/v1/uploads/evidence` atau per-modul sesuai konvensi route repo). Validasi **ekstensi + MIME aktual (`http.DetectContentType`)** hanya `image/jpeg`, `image/png`, `image/webp`, ukuran maks **5MB**, nama file acak aman (anti path traversal), simpan ke `backend/uploads/evidence/` (atau subfolder modul), dan serve melalui `/uploads/...`.
- Pastikan volume mount / persistensi di `docker-compose.yml` aman agar file tidak hilang saat container di-rebuild.
- Buat 1 komponen reusable frontend mengikuti `DESIGN.md` §6.13 (mis. `EvidencePhotoUploader.tsx`):
  - Live preview (`fileUrl()`), tombol **Pilih Foto** (`accept="image/jpeg,image/png,image/webp"`), tombol **Ambil Foto** (`capture="environment"`), tombol **Ganti / Hapus**, indikator `Mengunggah...`, reset input file, dan pesan error Bahasa Indonesia.
  - Ganti seluruh input URL teks bukti kerusakan di **modal terima Shipment (POD rusak)** dan **modal GRN *Destroy on Site*** dengan komponen ini (tetap dukung *read-only preview* URL lama bila ada data historis).

#### B. Jurnal Write-Off Item Transit vs Penjelasan Write-Off GRN
- **Barang rusak dari `Item Transit` / `Delivery POD` (`DELIVERY_POD` / `STOCK_TRANSFER`):**
  - Pastikan nilai barang rusak yang **sudah berpindah/dimiliki klinik** tetap menghasilkan tepat 1 jurnal atomik **`WRITE_OFF_APPROVE`**: **Debit `5100` (Beban Pemusnahan Persediaan)** / **Kredit `1101`/`1102`/`1200`** (sesuai `item_type` & cabang penanggung), menggunakan biaya unit aktual dari transfer/FIFO (termasuk *landed cost* bila sudah dikapitalisasi ke unit tersebut).
  - Cegah pemotongan stok fisik ganda: pisahkan logika **potong stok fisik** vs **tulis jurnal akuntansi** (jangan menggantungkan penulisan jurnal semata-mata pada `deducts_inventory = true` untuk kasus *damaged in transit*, atau gunakan pola paling minimal & konsisten dengan kode existing). Cegah pula jurnal ganda jika sudah pernah dijurnal saat `receive`.
- **Barang dari `GRN_QC_REJECTED` (*destroy on site* saat GRN):**
  - Tetap pertahankan **`WRITE_OFF_APPROVE` = 0 jurnal** (karena barang tidak pernah masuk `1101`/`1102`).
  - Di modal detail `StockWriteOffsPage.tsx`, ketika `source_document_type` berasal dari penolakan QC GRN dan daftar jurnal kosong, tampilkan `Alert tone="info"` berbahasa Indonesia yang menjelaskan bahwa pemusnahan ini tidak memotong persediaan aktif & tidak menerbitkan jurnal beban, beserta tautan ke **Nota Debit** terkait bila ada.

#### C. Konsistensi `outlet_id` Akun `2110` & Audit *Landed Cost* Transfer
- Pada `VENDOR_BILL_POST` (`bill_type = 'FREIGHT'` maupun porsi ongkir `GOODS` yang menutup `2110`): gunakan **`outlet_id` milik jurnal `FREIGHT_ALLOCATE` asal** pada baris **Debit `2110`** (jika 1 faktur ekspedisi menutup beberapa shipment dari outlet berbeda, buat baris Debit `2110` terkelompok per `outlet_id`!), agar saldo akun `2110` bersih `0.0000` **baik di level PT maupun di level per-cabang**. *(Selisih `5400`, PPN `1300`, dan Utang `2000` tetap boleh memakai outlet penerbit faktur.)*
- **Audit `JE-202612-0110` vs `JE-202612-0111`:** periksa apakah *landed cost* (`FREIGHT_ALLOCATE`) `SHP-202612-0018` (`Rp 10.000`) sudah/belum masuk ke nilai `STOCK_TRANSFER_COMPLETE` (`Rp 100.000`). Jika ada celah urutan sehingga biaya angkut tidak berpindah bersama barang ke cabang tujuan, perbaiki atau dokumentasikan rekomendasi presisinya beserta angka uji.

#### D. Kalkulasi & Transparansi Halaman Triage Item Request
- Periksa seluruh perhitungan kolom pada endpoint & halaman Triage IR.
- Pastikan skenario **Diminta = 10, Diproses IT = 5, Diterima Baik = 4, Rusak Transit = 1** terhitung & ditampilkan tanpa ambigu:
  - **Diminta:** `10`
  - **Diproses:** `5`
  - **Diterima Baik:** `4`
  - **Rusak / Hilang:** `1`
  - **Belum Diproses:** `5` *(10 − 5)*
  - **Sisa Kebutuhan Riil:** **`6`** *(10 − 4, yaitu 5 belum diproses + 1 pengganti rusak)* — sertakan penanda jelas `+1 Defisit Transit` agar user bisa langsung memproses kembali pengganti 1 unit rusak tersebut lewat IT atau PR.

#### E. Tombol `Batalkan PR` Saat `APPROVED` (Belum Ada PO Aktif)
- **Backend:** izinkan pembatalan PR berstatus `DRAFT`, `PENDING_APPROVAL`, **maupun `APPROVED`** selama **belum ada PO aktif** (status selain `CANCELLED`) yang mereferensikan PR tersebut. Wajib isi `reason` (tolak `400` jika kosong). Dalam 1 `DBTX`: ubah status PR → `CANCELLED`, lepas tautan/alokasi `item_request_items` agar qty kembali ke Triage, dan tulis audit log. Jika sudah ada PO aktif, tolak `422` dengan pesan jelas.
- **Frontend:** tampilkan tombol **`Batalkan PR`** pada PR berstatus `APPROVED` selama belum punya PO aktif (dilindungi `PermissionGuard` + `ConfirmActionModal` alasan wajib). Jika sudah ada PO aktif, sembunyikan/nonaktifkan dengan keterangan *"Sudah diproses menjadi PO — batalkan PO terkait terlebih dahulu."*

#### F. Perhitungan & Transparansi Harga Bruto, Diskon, DPP, & Pajak (PO, Shipment, Faktur)
Gunakan formula baku konsisten (`shopspring/decimal`, 4 desimal):
- `gross_amount = qty * gross_unit_price`
- `discount_amount = item_discount + allocated_po_discount` *(tampilkan rincian bila ada diskon level PO/rule)*
- `subtotal_net (DPP) = gross_amount - discount_amount`
- `tax_amount = subtotal_net * tax_rate / 100` *(pastikan PPN dihitung dari DPP, bukan bruto; bila ada konsep tax-inclusive di kode, ikuti & laporkan)*
- `line_total = subtotal_net + tax_amount`

Terapkan per halaman:
1. **Halaman PO (form, detail, & tabel item):** kolom **Harga Satuan (Bruto)**, **Diskon** (nominal & persen bila ada), **Subtotal (DPP / Neto)**, **Pajak** (nominal & persen bila ada), dan **Total Baris**. Footer wajib menampilkan: **Total Bruto**, **Total Diskon** (dipisah bila ada diskon item vs diskon PO), **Subtotal / DPP**, **Total PPN**, **Ongkos Kirim** (bila ada), dan **Grand Total**. **Hapus label "Subtotal"** untuk angka bruto sebelum diskon.
2. **Halaman Shipment (`logistics/shipments`):** **pajak tidak perlu ditampilkan**. Tampilkan **Nilai Satuan (Neto)** & **Nilai Barang (Neto)** setelah diskon (`base_unit_cost` / DPP per unit), plus tooltip/sub-info diskon bila berbeda dari harga bruto PO (jangan tampilkan bruto Rp 7.000.000 polos tanpa keterangan diskon!). Cek & laporkan apakah alokasi `BY_VALUE` sebelumnya memakai bruto atau neto; pastikan konsisten memakai nilai neto (tanpa mengubah data historis).
3. **Halaman GRN:** **tidak perlu** menambah kolom harga/diskon/pajak di UI gudang. Cukup verifikasi bahwa `GRN_POST` tetap memakai `base_unit_cost` neto.
4. **Halaman Faktur Pemasok (`VendorBillsPage.tsx`):** backend endpoint detail & create/preview Faktur Barang (`GOODS`) wajib mengembalikan rincian per baris dari PO/GRN terkait: `gross_unit_price`, `discount_percent` / `discount_amount` (termasuk diskon header PO yang teralokasi bila ada), `net_unit_price`, `line_subtotal` (DPP baris), `tax_rate` / `tax_amount` baris, dan `line_total` *(ambil lewat join/lookup akurat atau tambahkan kolom aditif nullable dengan migrasi up/down yang bersih — pilih pendekatan paling rapi & laporkan alasannya)*. UI form & detail menampilkan kolom **Qty**, **Harga Satuan (Bruto)**, **Diskon**, **Subtotal (DPP)**, **Pajak**, dan **Total Baris**, serta footer **Total Bruto**, **Total Diskon**, **Subtotal / DPP**, **Total PPN**, **Ongkos Kirim**, dan **Total Tagihan** memakai `formatRupiah()`.

#### G. Re-Delivery Barang Ditolak QC pada GRN Berikutnya
- Rumus **`remaining_to_receive_qty`** per baris PO:
  `qty_ordered - qty_accepted - qty_rejected_settled_financially`
  *(hanya barang ditolak yang **sudah** ditutup lewat Nota Debit aktif bertipe `FINANCIAL_CREDIT` — **bukan** berstatus `REJECTED_BY_VENDOR` atau `CANCELLED` — yang mengurangi sisa terima; barang ditolak tanpa penyelesaian finansial tetap muncul di GRN berikutnya untuk kirim ulang vendor).*
- Pastikan perubahan status PO ke `FULLY_RECEIVED` dan guardrail validasi kuantitas GRN backend memakai rumus yang sama.
- Tambahkan badge jelas di form GRN (mis. **`Kirim Ulang / Pengganti QC`**) untuk item yang berasal dari sisa penolakan QC sebelumnya.

#### H. *State Gating* Tombol, Guardrail Backend, & Dokumen Terkait
- **Faktur (`VendorBillsPage.tsx`):** sembunyikan/disable **`Setujui Selisih`** dan **`Cocokkan Ulang`** saat faktur berstatus `CANCELLED` atau `PAID`. Backend wajib menolak `422` untuk aksi tersebut pada faktur `CANCELLED`/`PAID`.
- **Shipment (`DeliveryShipmentsPage.tsx`):** sembunyikan tombol **Teruskan ke GRN / Catat GRN** jika relasi 1:1 GRN aktif sudah ada (ganti badge **`GRN Tercatat`** + tautan `GRN-...`); tombol buat faktur hanya tampil bila masih eligible (belum ditagih penuh, else tautan `BILL-...`). Tambah bagian ringkas **Dokumen Terkait** (`PO-...`, `GRN-...`, `BILL-...`) + tombol **Lihat Alur Dokumen** yang membuka `/supply-chain/lineage` pada simpul shipment tersebut.
- **PO:** sembunyikan tombol **Catat GRN** bila `remaining_to_receive_qty` seluruh baris = `0` (memperhitungkan poin G) atau PO berstatus `CLOSED`/`CANCELLED`. Jika semua barang sudah diterima, tampilkan status **`Semua Barang Diterima`** beserta tautan ke daftar GRN terkait.
- **Guardrail Backend & Field API:** tolak pembuatan GRN kedua atas shipment yang sama (`422`), tolak penerimaan melebihi sisa qty PO (`422`, di luar toleransi yang berlaku bila ada), dan sertakan field status pemenuhan pada list/detail PO & Shipment (`has_active_grn`, `grn_id`, `grn_number`, `total_ordered_qty`, `total_received_qty`, `total_remaining_qty`).

#### I. Nota Debit (`/purchasing/returns`) — `DISPUTED` & `REJECTED_BY_VENDOR` (Opsi 1 *Auto `REVERSAL`*)
- **Transisi status resmi:**
  - Dari **`ISSUED_TO_VENDOR`** → **`ACCEPTED_BY_VENDOR`** (*Disetujui Vendor*), **`DISPUTED`** (*Tandai Sengketa*), atau **`REJECTED_BY_VENDOR`** (*Vendor Menolak*).
  - Dari **`DISPUTED`** → **`ACCEPTED_BY_VENDOR`** atau **`REJECTED_BY_VENDOR`**.
  - Status final (`ACCEPTED_BY_VENDOR`, `REJECTED_BY_VENDOR`, `CANCELLED`) wajib menolak transisi lanjutan dengan **`422`** (idempotensi & state gating).
- **Perilaku Backend `DISPUTED`:**
  - Wajib `reason` (tolak `400` jika kosong).
  - **Tidak membalik jurnal** (potongan faktur tetap ditahan sementara selama sengketa/negosiasi).
  - Simpan catatan/alasan sengketa & tulis audit log dalam 1 `DBTX`.
- **Perilaku Backend `REJECTED_BY_VENDOR` (Opsi 1 — Otomatis `REVERSAL`, *append-only*):**
  - Wajib `reason` (tolak `400` jika kosong).
  - Dalam 1 `DBTX`:
    1. Ubah status Nota Debit → **`REJECTED_BY_VENDOR`**, simpan `rejection_reason` / catatan & timestamp.
    2. Panggil mekanisme **`ReverseJournal`** untuk membalik jurnal `DEBIT_NOTE_ISSUE` secara *append-only* bertanggal hari ini (**jangan ubah/hapus jurnal lama**), sehingga saldo **`2000` (Utang Usaha)**, **`1300` (PPN Masukan)**, dan akun lawannya (**`2100` GR/IR** untuk QC-rejected atau **`1101`/`1102`/`1200`** untuk retur stok aktif) kembali utuh.
    3. Hitung ulang/pulihkan **sisa tagihan yang harus dibayar pada faktur pemasok (`VENDOR_BILL`)** terkait (pastikan tidak ada status `PAID` semu bila sisa utang kembali terbuka!).
    4. Pastikan **`qty_rejected_settled_financially`** (poin G) **tidak** lagi menghitung DN `REJECTED_BY_VENDOR` sebagai sudah terselesaikan finansial.
    5. Catat audit log lengkap. *(Cek juga kondisi stok fisik untuk retur stok aktif: laporkan di laporan akhir apakah stok memang sudah dipotong saat `ISSUED_TO_VENDOR` atau baru saat disetujui; bila sudah terpotong, tangani secara konsisten & beri catatan jelas, jangan diam-diam membuat stok vs GL timpang!)*
- **Frontend (`/purchasing/returns`):**
  - Tambahkan tombol **`Tandai Sengketa`** (`variant="secondary"`) dan **`Vendor Menolak`** (`variant="danger"`) di samping **`Disetujui Vendor`** saat status `ISSUED_TO_VENDOR` (dan tetap sediakan `Disetujui Vendor` / `Vendor Menolak` saat `DISPUTED`), dilindungi `PermissionGuard` sesuai izin existing.
  - Gunakan `ConfirmActionModal` dengan **input alasan wajib** (jelaskan dampak untuk `Vendor Menolak`: *"Menolak secara final akan membuat jurnal pembalik (reversal) otomatis dan memulihkan sisa utang faktur pemasok."*).
  - Sembunyikan seluruh tombol respon vendor saat status sudah final.
  - Di detail Nota Debit berstatus **`REJECTED_BY_VENDOR`**, tampilkan `Alert tone="warning"` + alasan penolakan + badge **`Telah Dibalik`** pada panel jurnal `REVERSAL` (khusus izin `accounting:journal:read`), disertai panduan tindak lanjut singkat:
    - Untuk **QC-rejected (*destroy on site*)**: saldo debit `2100` perlu ditindaklanjuti Finance (reklasifikasi ke beban `5100` bila klinik menanggung kerugian, atau terbitkan Nota Debit revisi sesuai kesepakatan baru).
    - Untuk **retur stok aktif**: pastikan status fisik barang diverifikasi (diterima kembali ke gudang vs *write-off* `5100`).
  - Di detail Nota Debit berstatus **`DISPUTED`**, tampilkan `Alert tone="info"` berisi alasan sengketa dan keterangan bahwa jurnal belum dibalik.

---

### Tahap 2: Pengujian, Rebuild Docker, & Verifikasi Live
1. **Unit & Integration Tests (Backend):**
   - Upload foto bukti (tolak ekstensi/MIME palsu, tolak > 5MB, terima JPEG/PNG/WEBP valid).
   - Write-off barang rusak dari **Item Transit / POD**: tepat 1 jurnal `WRITE_OFF_APPROVE` (`Debit 5100 / Kredit 1102`) dan `1102` cocok dengan stok fisik.
   - Write-off dari **GRN *destroy on site***: tetap 0 jurnal `WRITE_OFF_APPROVE`.
   - `2110` per-outlet bersih `0.0000` saat `BILL` `FREIGHT` melunasi akrual `FREIGHT_ALLOCATE` lintas cabang.
   - Triage IR (10 diminta, 5 transit, 4 baik, 1 rusak): `belum_diproses = 5`, `sisa_kebutuhan = 6`.
   - Cancel PR `APPROVED` tanpa PO berhasil & mengembalikan qty ke Triage; Cancel PR yang sudah punya PO aktif ditolak `422`.
   - Kasus harga bruto **`7.000.000`**, diskon **`10%` (`700.000`)**, PPN **`11%`**: verifikasi DPP = **`6.300.000`**, PPN = **`693.000`**, Total = **`6.993.000`** konsisten di **PO**, **Shipment (`Nilai Neto = 6.300.000`)**, **jurnal `GRN_POST` (`6.300.000`)**, dan **Faktur Pemasok**.
   - PO 3 item dengan QC reject `1, 2, 2` (belum ada Nota Debit): ketiga item **tetap muncul** di GRN berikutnya; setelah 1 item ditutup DN aktif `FINANCIAL_CREDIT`, hanya 2 item tersisa yang muncul; jika DN tersebut diubah ke `REJECTED_BY_VENDOR`, ia tidak lagi dianggap *settled* secara finansial.
   - State gating backend: tolak GRN ganda atas shipment sama (`422`), tolak GRN melebihi sisa qty PO (`422`), faktur `CANCELLED`/`PAID` menolak `Setujui Selisih` & `Cocokkan Ulang` (`422`).
   - Nota Debit:
     - `ISSUED_TO_VENDOR` → `DISPUTED`: alasan wajib (`400` jika kosong), jurnal **tidak** dibalik, sisa tagihan belum pulih.
     - `DISPUTED` / `ISSUED_TO_VENDOR` → `REJECTED_BY_VENDOR`: alasan wajib (`400` jika kosong), jurnal `REVERSAL` otomatis terbentuk (*append-only*), saldo `2000`, `1300`, dan `2100`/inventori pulih, sisa tagihan faktur kembali terbuka.
     - Transisi invalid / double-reject / reject setelah `ACCEPTED_BY_VENDOR` ditolak `422`.
   - Seluruh paket regresi lulus (`go test -count=1 ./internal/modules/...`).
2. **Gate Build & Rebuild Container:**
   ```bash
   cd backend && go build ./... && go vet ./... && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/...
   cd frontend && npx tsc -b && npm run -s build
   docker compose up -d --build backend frontend
   ```
3. **Verifikasi Playwright Live UI `[UJI-QA-FIX]` (hapus skrip/screenshot sementara, biarkan data uji di DB):**
   - Upload foto nyata via `<input type="file">` di modal terima Shipment (rusak) & GRN *destroy on site*, pastikan thumbnail tampil & tersimpan.
   - Cek jurnal `WRITE_OFF_APPROVE` muncul di detail write-off asal transit, dan banner penjelasan muncul di write-off asal GRN QC.
   - Cek halaman Triage IR (10/5/4/1 → belum diproses 5, defisit rusak 1, sisa kebutuhan 6) & Cancel PR `APPROVED` tanpa PO.
   - Cek halaman **PO** (tombol `Catat GRN` hilang bila selesai penuh; rincian Bruto/Diskon/DPP/PPN/Total jelas).
   - Cek halaman **Shipment** (tombol teruskan hilang bila GRN 1:1 / faktur sudah ada, badge + link `GRN-...`/`BILL-...`, bagian **Dokumen Terkait** + link Alur Dokumen, nilai barang tampil neto).
   - Cek halaman **Faktur Pemasok** (contoh produk berdiskon: Harga Satuan Bruto, Diskon, DPP, Pajak, Total Baris muncul lengkap; faktur `CANCELLED` tanpa tombol `Setujui Selisih`/`Cocokkan Ulang`).
   - Cek **GRN kirim ulang** (3 item ditolak QC tetap muncul sebelum Nota Debit aktif).
   - Cek halaman **`/purchasing/returns`**: uji `Tandai Sengketa` (`DISPUTED`) + `Vendor Menolak` (`REJECTED_BY_VENDOR`) dengan modal alasan wajib, pastikan `REVERSAL` + badge **`Telah Dibalik`** + warning tindak lanjut muncul, sisa tagihan faktur pulih, dan tombol aksi hilang setelah status final.
   - Pastikan **0 underscore, 0 UUID mentah, 0 JSON mentah, 0 console error, 0 HTTP `500`**, serta `v_trial_balance` & `v_balance_sheet` seimbang (`0.0000`).
4. **Commit & Push** di branch `feat/sprint-3-accounting-write-path` (pecah atomik bila perlu) + perbarui `CONTEXT.md` (maksimal 80 baris).

### Tahap 3: Laporan Akhir Ringkas
Sajikan:
1. Akar masalah aktual tiap dari **9 poin**, termasuk:
   - Penyebab spesifik contoh `7.000.000 → 6.300.000` dan apakah PPN sebelumnya sudah benar dari DPP atau belum.
   - Apakah alokasi `BY_VALUE` di Shipment sebelumnya memakai bruto atau neto.
   - Temuan `outlet_id` `2110` dan *landed cost* pada `JE-202612-0110` vs `JE-202612-0111`.
   - Perlakuan stok fisik vs jurnal untuk Nota Debit `RETURN_TO_VENDOR` yang berstatus `REJECTED_BY_VENDOR`.
2. Daftar file/migrasi berubah (bila ada), hash commit, status gate build/test/Playwright, dan `git status` bersih.
3. Cheat sheet nomor dokumen & jurnal `[UJI-QA-FIX]` (tersimpan di DB) untuk spot-check manual saya, termasuk hasil audit keseimbangan `v_trial_balance` & `v_balance_sheet` (`0.0000`).