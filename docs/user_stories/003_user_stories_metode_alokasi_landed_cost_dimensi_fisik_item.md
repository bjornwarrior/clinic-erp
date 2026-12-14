# User Stories: Metode Alokasi Landed Cost (Volume, Massa, Kuantitas, Valuasi) & Atribut Fisik Item

Dokumen ini mendefinisikan kebutuhan fungsional berbasis *User Stories* untuk penyempurnaan perhitungan pembagian biaya ongkos kirim (*Landed Cost*) pada modul **Inventory** dan atribut fisik item pada **Master Data**.

---

## Epic 1: Atribut Fisik Item pada Master Data (Berat & Volume per Satuan Dasar)

### US-01: Input Berat dan Volume/Dimensi pada Master Produk
* **Sebagai** Staf Master Data / Admin Gudang
* **Saya ingin** mengisi data berat ($\text{gram}$) dan volume ($\text{cm}^3$ atau panjang $\times$ lebar $\times$ tinggi) per 1 satuan dasar saat membuat atau mengubah data **Produk**
* **Sehingga** sistem memiliki acuan fisik yang akurat untuk menghitung porsi biaya pengiriman berdasarkan massa maupun kubikasi.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Form tambah/ubah Produk menyediakan input **Berat per Satuan Dasar (gram)** dan **Volume per Satuan Dasar ($\text{cm}^3$)** (serta kalkulator bantu $P \times L \times T$ opsional).
  2. Nilai berat dan volume bersifat opsional (default `0`) dan tidak boleh bernilai negatif (`>= 0`).
  3. Nilai yang disimpan selalu mengacu pada **1 satuan dasar** produk (misalnya `1 Botol` atau `1 Pcs`), sehingga otomatis terkonversi saat transaksi menggunakan satuan kemasan (`Box`/`Dus`).

### US-02: Input Berat dan Volume/Dimensi pada Master Bahan Baku
* **Sebagai** Staf Master Data / Apoteker Gudang
* **Saya ingin** mengisi data berat ($\text{gram}$) dan volume ($\text{cm}^3$) per 1 satuan dasar pada data **Bahan Baku**
* **Sehingga** bahan medis habis pakai (seperti *NaCl*, *syringe*, *ampul*, atau *serum*) dapat dihitung porsi ongkos kirimnya secara proporsional terhadap berat atau volumenya.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Form tambah/ubah Bahan Baku menyediakan input **Berat per Satuan Dasar (gram)** dan **Volume per Satuan Dasar ($\text{cm}^3$)** yang seragam dengan form Produk.
  2. Nilai default adalah `0` dan divalidasi tidak boleh kurang dari `0`.
  3. Tabel atau detail item menampilkan informasi berat dan volume satuan dasar jika nilainya lebih dari `0`.

---

## Epic 2: Pilihan Metode Pembagian Ongkos Kirim pada Transfer Antar-Cabang

### US-03: Memilih Metode Alokasi Ongkos Kirim saat Pengiriman Transfer
* **Sebagai** Admin Gudang Pengirim
* **Saya ingin** memilih **Metode Pembagian Ongkos Kirim** dari 4 opsi (`Per Volume`, `Massa / Berat`, `Kuantitas`, atau `Valuasi`) saat mengisi nominal ongkos kirim di form **Pengiriman Transfer**
* **Sehingga** biaya pengiriman antar-cabang dibebankan ke HPP masing-masing item sesuai karakteristik logistik pengiriman tersebut.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Ketika field **Biaya Ongkos Kirim (Rp)** diisi lebih dari `0`, dropdown **Metode Pembagian Ongkos Kirim** aktif dengan 4 pilihan baku:
     * **Per Volume** (berdasarkan $\text{Qty} \times \text{Volume Satuan Dasar}$)
     * **Massa / Berat** (berdasarkan $\text{Qty} \times \text{Berat Satuan Dasar}$)
     * **Kuantitas** (berdasarkan jumlah unit fisik dalam satuan dasar)
     * **Valuasi** (berdasarkan $\text{Qty} \times \text{Harga Satuan}$)
  2. Pilihan metode alokasi tersimpan pada dokumen pengiriman transfer dan tampil pada halaman **Detail Transfer**.

### US-04: Pratinjau Estimasi Pembagian Ongkos Kirim & Penanganan Data Fisik Kosong
* **Sebagai** Admin Gudang Pengirim
* **Saya ingin** melihat pratinjau pembagian ongkos kirim per item secara langsung sebelum mengirim transfer, serta mendapat peringatan apabila ada item yang belum memiliki data berat/volume
* **Sehingga** tidak terjadi kesalahan distribusi HPP akibat data berat, volume, atau harga satuan yang masih bernilai `0`.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Form pengiriman menampilkan tabel pratinjau real-time yang berisi: **Nama Item**, **Bobot Dasar (Volume / Berat / Qty / Nilai)**, **Persentase Porsi (%)**, **Alokasi Ongkos Kirim (Rp)**, dan **Estimasi Kenaikan HPP per Satuan Dasar (Rp)**.
  2. Jika pengguna memilih **Per Volume** namun terdapat item dengan `volume = 0`, atau memilih **Massa / Berat** namun terdapat item dengan `weight = 0`, sistem menampilkan peringatan yang menyebutkan nama item terkait dan menawarkan untuk melengkapi master data atau beralih ke metode **Kuantitas** / **Valuasi**.
  3. Jika pengguna memilih **Valuasi** namun terdapat item dengan `harga satuan = 0`, sistem menampilkan peringatan bahwa item berharga `Rp 0` akan memiliki bobot minimal dan menyarankan metode **Kuantitas**, **Massa / Berat**, atau **Per Volume**.

### US-05: Perhitungan Otomatis HPP & Riwayat Landed Cost saat Barang Diterima
* **Sebagai** Admin Gudang Cabang Tujuan / Staf Akuntansi
* **Saya ingin** sistem memposting pembagian ongkos kirim ke lapisan valuasi HPP dan **Riwayat Landed Cost** secara otomatis berdasarkan metode alokasi yang dipilih saat barang transfer dikonfirmasi diterima
* **Sehingga** nilai persediaan dan HPP satuan di cabang tujuan tercatat akurat dan dapat diaudit tanpa input manual ulang.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Saat penerimaan transfer dikonfirmasi (`quantity_received > 0`), ongkos kirim didistribusikan hanya kepada item dan kuantitas baik yang diterima sesuai metode alokasi terpilih (`VOLUME`, `WEIGHT`, `QUANTITY`, atau `VALUE`).
  2. Selisih pembulatan desimal dimasukkan ke baris item terakhir agar total nominal seluruh catatan *Landed Cost* sama persis dengan nominal ongkos kirim pengiriman.
  3. Kenaikan HPP per satuan dasar ditambahkan langsung ke lapisan valuasi (`valuation_layers`) batch tujuan, dan catatan *Landed Cost* mencantumkan keterangan metode pembagian yang digunakan.

---

## Epic 3: Audit & Transparansi pada Halaman Valuasi Persediaan

### US-06: Melihat Metode Alokasi pada Riwayat Landed Cost
* **Sebagai** Manajer Inventory / Akuntan
* **Saya ingin** melihat metode pembagian biaya yang digunakan pada setiap baris **Riwayat Landed Cost**
* **Sehingga** saya dapat memahami dasar perhitungan mengapa suatu item mendapat porsi biaya tambahan tertentu.
* **Kriteria Penerimaan (*Acceptance Criteria*):**
  1. Tabel **Riwayat Landed Cost** di `/inventory/valuation` menampilkan label metode alokasi (misalnya *Basis: Massa / Berat*, *Basis: Per Volume*, *Basis: Kuantitas*, atau *Basis: Valuasi*) pada rincian biaya.
  2. Seluruh label antarmuka menggunakan Bahasa Indonesia baku tanpa karakter garis bawah (`_`).