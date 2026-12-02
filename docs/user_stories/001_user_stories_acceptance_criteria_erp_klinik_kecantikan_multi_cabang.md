# User Stories & Acceptance Criteria
## Sistem ERP & Operasional Klinik Kecantikan Multi-Cabang (AestheticCare ERP)

| Metadata Dokumen | Detail |
| :--- | :--- |
| **Dokumen Referensi** | `docs/PRD_Beauty_Clinic_ERP.md` (v1.0) |
| **Format Penulisan** | *As a [Role], I want to [Action], so that [Benefit]* + *Gherkin Acceptance Criteria* |
| **Estimasi Poin** | Menggunakan skala Fibonacci (1, 2, 3, 5, 8, 13) |

---

## Sprint 1: Fondasi Arsitektur, IAM & Master Data Inti

### US-1.1: Login & Isolasi Akses Multi-Cabang
* **Story:** Sebagai **Pengguna Sistem (Staf Cabang / Head Office)**, saya ingin login menggunakan email dan kata sandi serta memilih cabang aktif (jika memiliki akses lebih dari satu cabang), sehingga saya hanya dapat mengakses data sesuai wewenang peran dan cabang saya.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** pengguna memasukkan kredensial yang valid, **When** menekan tombol login, **Then** sistem mengembalikan JWT *Access Token* dan daftar `branch_id` yang diizinkan.
  * **Given** pengguna cabang A mengirim request API dengan parameter `branch_id` milik cabang B, **When** middleware RBAC memvalidasi token, **Then** sistem menolak request dengan status `403 Forbidden`.
  * **Given** pengguna adalah *Head Office Manager*, **When** mengganti cabang aktif melalui *Branch Switcher* di UI, **Then** seluruh data pada dashboard menyesuaikan cabang yang dipilih.

### US-1.2: Manajemen Master Cabang
* **Story:** Sebagai **Super Admin**, saya ingin menambah, mengubah, dan menonaktifkan data cabang klinik beserta jam operasionalnya, sehingga cabang baru dapat mulai beroperasi di dalam sistem.
* **Story Points:** 3
* **Acceptance Criteria:**
  * **Given** Super Admin mengisi kode cabang unik, nama cabang, alamat, dan jam buka/tutup, **When** menyimpan data, **Then** cabang baru tersimpan di database dan muncul pada daftar cabang aktif.
  * **Given** kode cabang sudah terdaftar sebelumnya, **When** admin mencoba menyimpan kode yang sama, **Then** sistem menampilkan pesan validasi duplikasi (`409 Conflict`).

### US-1.3: Manajemen Master SDM & Jadwal Praktik
* **Story:** Sebagai **Branch Manager**, saya ingin mendaftarkan data Dokter dan Terapis beserta jadwal *shift* mingguan mereka di cabang saya, sehingga sistem mengetahui ketersediaan tenaga medis saat pembuatan janji temu.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** Branch Manager memilih staf dengan peran Dokter/Terapis, **When** mengatur hari kerja dan jam mulai–selesai praktik per cabang, **Then** jadwal *shift* tersimpan dan terikat pada `branch_id` terkait.
  * **Given** seorang dokter praktik di Cabang A pada hari Senin pukul 09:00–14:00, **When** admin mencoba menjadwalkan dokter tersebut di Cabang B pada jam yang tumpang tindih, **Then** sistem menolak penyimpanan dengan peringatan bentrok jadwal lintas cabang.

### US-1.4: Registrasi & Pencarian Master Pasien (CRM)
* **Story:** Sebagai **Front Office (FO)**, saya ingin mendaftarkan pasien baru dan mencari data pasien lama secara cepat menggunakan nomor HP atau NIK/No. Rekam Medis, sehingga riwayat medis dan saldo paket pasien dapat diakses di cabang mana pun.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** pasien baru datang ke klinik, **When** FO mengisi nama lengkap, nomor HP, tanggal lahir, dan catatan alergi, **Then** sistem menghasilkan Nomor Rekam Medis (RM) unik secara otomatis.
  * **Given** pasien terdaftar di Cabang Jakarta, **When** pasien berkunjung ke Cabang Bandung dan FO mencari berdasarkan nomor HP, **Then** profil pasien beserta catatan alerginya tampil dengan akurat.

---

## Sprint 2: Master Katalog, Inventory Dasar & Purchasing

### US-2.1: Manajemen Master Layanan & Bill of Materials (BOM)
* **Story:** Sebagai **Super Admin / Medical Director**, saya ingin mendefinisikan daftar layanan perawatan (*treatment*) beserta durasi, harga dasar, persentase komisi, dan daftar bahan habis pakai (BOM), sehingga pemotongan stok bahan medis berjalan otomatis setelah tindakan selesai.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** admin membuat layanan "Injeksi Vitamin C" berdurasi 30 menit, **When** admin menambahkan item BOM (1 ampul Vit C, 1 spuit 3cc, 2 kapas alkohol), **Then** relasi layanan dan BOM tersimpan dengan presisi kuantitas.
  * **Given** harga layanan atau komisi diubah, **When** disimpan, **Then** perubahan tercatat di `audit_logs` tanpa mengubah nilai transaksi historis yang sudah selesai.

### US-2.2: Manajemen Master Produk Ritel & Bahan Habis Pakai
* **Story:** Sebagai **Inventory Staff**, saya ingin mengelola master produk ritel (*skincare*) dan bahan medis (*consumables*) lengkap dengan batas stok minimum (*reorder point*) serta flag pelacakan *Batch & Expired Date*, sehingga pengendalian stok terstandarisasi di seluruh cabang.
* **Story Points:** 3
* **Acceptance Criteria:**
  * **Given** staf menambahkan produk baru dengan SKU unik dan tipe (`RETAIL` atau `CONSUMABLE`), **When** menyimpan data, **Then** produk tersedia di katalog dan dapat dialokasikan ke gudang tiap cabang.

### US-2.3: Pembuatan Purchase Request (PR) & Purchase Order (PO)
* **Story:** Sebagai **Inventory / Purchasing Staff**, saya ingin membuat permintaan pembelian (PR) dari cabang dan menerbitkannya menjadi *Purchase Order* (PO) ke supplier setelah disetujui manajer, sehingga pengadaan barang memiliki jejak persetujuan yang sah.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** stok produk di cabang menyentuh batas minimum, **When** staf membuat PR dan mengajukan persetujuan, **Then** status PR berubah menjadi `PENDING_APPROVAL`.
  * **Given** Branch Manager/HO menyetujui PR, **When** dikonversi menjadi PO ke supplier terpilih, **Then** sistem menghasilkan nomor PO unik dengan status `ISSUED` dan menghitung total nilai pesanan menggunakan desimal presisi.

### US-2.4: Penerimaan Barang (GRN) dengan Batch & Expired Date
* **Story:** Sebagai **Inventory Staff**, saya ingin mencatat penerimaan barang fisik berdasarkan PO yang terbit dengan wajib menginput nomor *Batch* dan tanggal kedaluwarsa (*Expired Date*), sehingga saldo stok gudang bertambah secara akurat dan siap digunakan metode FEFO.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** PO berstatus `ISSUED` atau `PARTIALLY_RECEIVED`, **When** staf menginput GRN dengan nomor batch, tanggal expired, dan kuantitas diterima, **Then** saldo `inventory_batches` pada gudang cabang bertambah dan kartu stok tercatat sebagai `INBOUND`.
  * **Given** permintaan POST GRN dikirim dua kali akibat gangguan koneksi dengan `X-Idempotency-Key` yang sama, **When** server memproses ulang, **Then** sistem mengembalikan respons sukses pertama tanpa menggandakan stok gudang.

---

## Sprint 3: Sistem Booking & Manajemen Jadwal Klinik

### US-3.1: Pengecekan Ketersediaan Slot Dokter & Ruangan
* **Story:** Sebagai **Front Office (FO)**, saya ingin melihat slot jam yang tersedia berdasarkan cabang, tanggal, dokter/terapis, dan ruang tindakan, sehingga saya dapat menawarkan waktu reservasi yang pasti kepada pasien.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** FO memilih cabang, tanggal, dan jenis perawatan (misal durasi 60 menit), **When** sistem memeriksa jadwal, **Then** sistem hanya menampilkan slot waktu di mana dokter sedang *shift* DAN minimal tersedia 1 ruang tindakan kosong.

### US-3.2: Pembuatan Janji Temu (Booking) Anti Double-Booking
* **Story:** Sebagai **Front Office (FO)**, saya ingin membuat reservasi perawatan untuk pasien dan mengunci jadwal dokter serta ruang tindakan, sehingga tidak terjadi bentrok jadwal antar pasien.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** jadwal Dokter A pada pukul 10:00–11:00 masih kosong, **When** FO menyimpan booking untuk pasien pada jam tersebut, **Then** booking tersimpan dengan status `BOOKED` dan slot tersebut terkunci.
  * **Given** dua FO menekan tombol simpan untuk Dokter A pada jam yang sama di milidetik yang sama, **When** database memproses transaksi konkuren, **Then** hanya 1 booking yang berhasil dan 1 lainnya ditolak dengan pesan jadwal sudah terisi (`409 Conflict`).

### US-3.3: Perubahan Siklus Status Booking & Catatan Tindakan
* **Story:** Sebagai **Front Office & Dokter/Terapis**, saya ingin memperbarui status kedatangan pasien mulai dari *Check-In*, masuk ruang tindakan, hingga *Completed* beserta catatan medis singkat, sehingga proses layanan terpantau real-time dan siap ditagihkan ke kasir.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** pasien tiba di klinik, **When** FO mengubah status menjadi `CHECKED_IN`, **Then** antrean muncul di layar dashboard Dokter/Terapis yang bertugas.
  * **Given** perawatan telah selesai dilakukan, **When** Dokter mengisi catatan tindakan dan mengubah status menjadi `COMPLETED`, **Then** booking terkunci dari pengeditan jadwal dan otomatis masuk ke daftar antrean pembayaran di Kasir (POS).

---

## Sprint 4: Modul Prepaid & Package Ledger

### US-4.1: Manajemen Master Paket Prepaid & Deposit
* **Story:** Sebagai **Head Office Manager**, saya ingin membuat paket perawatan bundling (misal: *Paket 5x Laser Glow*) maupun paket deposit saldo nominal, lengkap dengan harga jual dan masa berlaku (hari), sehingga klinik dapat menjual program retensi pasien.
* **Story Points:** 3
* **Acceptance Criteria:**
  * **Given** admin membuat paket bundling berisi daftar layanan, jumlah kuota sesi, harga paket, dan masa aktif (misal 180 hari), **When** paket diaktifkan, **Then** paket dapat dipilih pada transaksi penjualan di seluruh cabang.

### US-4.2: Pembelian & Aktivasi Saldo Prepaid Pasien
* **Story:** Sebagai **Front Office / Kasir**, saya ingin menjual paket *prepaid* kepada pasien sehingga hak sesi perawatan atau saldo deposit langsung tercatat ke dalam dompet *prepaid* pasien setelah pembayaran lunas.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** pasien membeli *Paket 5x Facial* di Cabang A dan invoice dinyatakan lunas, **When** transaksi selesai, **Then** sistem membuat entri kredit pada `prepaid_ledger_transactions` dengan saldo awal 5 sesi dan mencatat Cabang A sebagai `issuing_branch_id`.

### US-4.3: Pemakaian Paket (Redemption) Lintas Cabang
* **Story:** Sebagai **Kasir**, saya ingin memotong kuota paket *prepaid* milik pasien saat pasien menyelesaikan tindakan (baik di cabang tempat membeli maupun di cabang lain), sehingga pasien tidak perlu membayar tunai lagi dan mutasi lintas cabang tercatat akurat.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** pasien memiliki sisa 3 sesi *Laser Glow* yang dibeli di Cabang Jakarta, **When** pasien menyelesaikan tindakan tersebut di Cabang Bandung dan kasir melakukan *redemption*, **Then** saldo berkurang menjadi 2 sesi dengan entri debit pada ledger.
  * **Given** sisa saldo paket adalah 1 sesi dan dikirim 2 request *redemption* bersamaan, **When** database menjalankan *row-level locking* (`FOR UPDATE`), **Then** hanya 1 transaksi berhasil dan transaksi kedua ditolak karena saldo tidak mencukupi.
  * **Given** masa berlaku paket telah melewati tanggal kedaluwarsa, **When** kasir mencoba melakukan *redemption*, **Then** sistem menolak pemakaian paket dengan pesan paket sudah kedaluwarsa.

---

## Sprint 5: Modul Sales, POS Billing & Integrasi Lintas Modul

### US-5.1: Unified Checkout & Split Payment di Kasir (POS)
* **Story:** Sebagai **Kasir (FO)**, saya ingin memproses satu tagihan gabungan (*Invoice*) yang mencakup tindakan dari hasil *booking*, pembelian produk ritel, pembelian paket baru, maupun pemotongan paket *prepaid* dengan metode pembayaran kombinasi (*Split Payment*), sehingga pasien cukup melakukan satu kali proses pembayaran.
* **Story Points:** 13
* **Acceptance Criteria:**
  * **Given** pasien memiliki tindakan `COMPLETED` + membeli 2 produk *skincare* + menukarkan 1 sesi paket *prepaid*, **When** kasir menyelesaikan *checkout* menggunakan kombinasi Potong Deposit + QRIS, **Then** sistem dalam **satu transaksi database ACID**:
    1. Menerbitkan nomor invoice resmi berstatus `PAID`.
    2. Memotong kuota/saldo *prepaid* pasien.
    3. Mengurangi stok produk ritel dan bahan habis pakai (BOM tindakan) berdasarkan urutan tanggal kedaluwarsa terdekat (**FEFO**).
    4. Mencatat kalkulasi komisi dokter, terapis, dan FO.
  * **Given** stok salah satu bahan habis pakai atau produk ritel tidak mencukupi saat tombol bayar ditekan, **When** sistem memvalidasi stok, **Then** seluruh proses dibatalkan (*rollback*) secara menyeluruh tanpa memotong saldo *prepaid* maupun menerbitkan invoice.

### US-5.2: Pembatalan Transaksi (Void Invoice) dengan Otorisasi
* **Story:** Sebagai **Branch Manager**, saya ingin membatalkan (*Void*) invoice yang sudah terbayar apabila terjadi kesalahan input kasir, sehingga stok barang, saldo *prepaid*, dan catatan komisi otomatis dikembalikan ke kondisi semula.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** invoice berstatus `PAID` pada hari berjalan, **When** Branch Manager melakukan *Void* dengan mengisi alasan pembatalan, **Then** status invoice berubah menjadi `VOID`, stok barang dikembalikan ke batch asal, saldo *prepaid* dikreditkan kembali, dan komisi terkait dibatalkan.
  * **Given** pengguna dengan peran Front Office mencoba memanggil endpoint *Void*, **When** sistem memeriksa hak akses, **Then** sistem menolak dengan status `403 Forbidden`.

---

## Sprint 6: Mutasi Stok Antar Cabang, Stock Opname & Laporan Konsolidasi

### US-6.1: Transfer Stok Antar Cabang
* **Story:** Sebagai **Inventory Staff**, saya ingin mengirim stok barang dari Gudang Pusat/Cabang A ke Cabang B dengan pelacakan status pengiriman hingga diterima, sehingga perpindahan aset antar cabang terkontrol dan tidak hilang di perjalanan.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** staf Cabang A membuat dokumen transfer barang dan mengubah status menjadi `IN_TRANSIT`, **When** transaksi diproses, **Then** stok di Cabang A langsung berkurang sesuai nomor *batch* yang dikirim.
  * **Given** staf Cabang B mengonfirmasi penerimaan barang (`RECEIVED`), **When** disimpan, **Then** stok dengan nomor *batch* dan *expired date* yang sama otomatis bertambah di gudang Cabang B.

### US-6.2: Stock Opname & Penyesuaian Selisih Stok
* **Story:** Sebagai **Inventory Staff & Branch Manager**, saya ingin mencatat hasil perhitungan fisik stok opname dan menyetujui penyesuaian selisihnya, sehingga saldo stok di sistem selalu sinkron dengan kondisi fisik di gudang.
* **Story Points:** 5
* **Acceptance Criteria:**
  * **Given** staf menginput jumlah fisik yang berbeda dari saldo sistem, **When** dokumen diajukan, **Then** sistem menghitung nilai selisih (*variance*) dan menunggu persetujuan Branch Manager.
  * **Given** Branch Manager menyetujui hasil opname, **When** diposting, **Then** saldo stok disesuaikan dan jurnal penyesuaian stok tercatat di kartu stok.

### US-6.3: Laporan Konsolidasi Multi-Cabang & Rekonsiliasi Prepaid
* **Story:** Sebagai **Head Office Manager**, saya ingin melihat dan mengekspor laporan omzet per cabang, rekap komisi staf, peringatan barang mendekati kedaluwarsa, serta laporan rekonsiliasi pemakaian *prepaid* lintas cabang, sehingga saya dapat mengambil keputusan bisnis dan melakukan penyelesaian keuangan antar cabang secara akurat.
* **Story Points:** 8
* **Acceptance Criteria:**
  * **Given** HO Manager memilih rentang tanggal tertentu dan filter cabang (atau semua cabang), **When** membuka laporan *Inter-Branch Prepaid Settlement*, **Then** sistem menampilkan daftar kewajiban bayar dari cabang penjual paket (`issuing_branch`) kepada cabang pelaksana tindakan (`redeeming_branch`).
  * **Given** HO Manager menekan tombol ekspor, **When** laporan diunduh, **Then** sistem menghasilkan file CSV/Excel yang sesuai dengan data yang tampil di layar.