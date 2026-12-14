# Master PRD Sprint 3 — Rantai Pasok Terpadu: Persediaan, Pengadaan, Logistik & Limbah Medis B3

| Atribut Dokumen | Keterangan |
| :--- | :--- |
| **Kode Dokumen** | `PRD-014` (Master Tracking & Blueprint Sprint 3) |
| **Sistem** | Glory Clinic Management System (ERP) |
| **Cakupan Skema** | `inventory`, `purchasing`, `delivery`, `waste` (+ penyelarasan `master`) |
| **Status Saat Ini** | **Sub-Sprint 3.1 (`inventory`) Selesai ✅** · **Sub-Sprint 3.2 (`purchasing`) Target Aktif 🎯** |
| **Acuan Turunan** | PRD Spesifik `purchasing`, PRD Spesifik `delivery` + Migrasi *Item Transit*, dan PRD Spesifik `waste` |

---

## 1. Tujuan Strategis & Peta Jalan Sprint 3

Sprint 3 membangun tulang punggung rantai pasok (*supply chain*) dan kepatuhan inventori **Glory Clinic** secara berurutan dari hulu ke hilir, sehingga seluruh stok produk ritel maupun bahan baku tindakan klinis memiliki jejak batch, tanggal kedaluwarsa, harga pokok penjualan (HPP), distribusi antar-cabang, dan pemusnahan limbah medis B3 yang teraudit penuh sebelum modul **EMR / Tindakan Medis & POS Kasir (Sprint 4)** mengonsumsi stok tersebut.

### Matriks Pelacakan Progres Sprint 3

| Urutan | Sub-Sprint & Modul | Skema Database | Jumlah Tabel | Status | Ketergantungan & Keluaran Utama |
| :--- | :--- | :--- | :---: | :---: | :--- |
| **1** | **Sprint 3.1: Persediaan, Batch FEFO & Valuasi** | `inventory` | 18 tabel | **SELESAI ✅** | Buku besar mutasi stok, batch FEFO per cabang (`initial_quantity`), Real ATP & reservasi, transfer antar-cabang awal, stock opname, valuasi FIFO/Moving Average, nomor seri, dan audit log beridentitas dokumen. |
| **2** | **Sprint 3.2: Pengadaan & Penerimaan Barang** | `purchasing` (+ `master`) | 11 tabel | **TARGET AKTIF 🎯** | Alur PR → Approval 2 Level → PO → Goods Receipt (QC & cetak batch otomatis) → Vendor Bill → Three-Way Matching → Debit Note (Retur Pembelian). |
| **3** | **Sprint 3.3A: Logistik Pengiriman & Alokasi Ongkir** | `delivery` | 6 tabel | **TERJADWAL 📋** | Surat jalan polimorfik, multi-komponen biaya kirim (`freight_costs`), mesin alokasi *landed cost* 4 metode (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`), dan *Proof of Delivery* (POD). |
| **4** | **Sprint 3.3B: Integrasi *Item Transit* ke `delivery`** | `inventory` ↔ `delivery` | Pembaruan alur | **TERJADWAL 🔄** | Mengalihkan pengiriman transfer antar-cabang (`STOCK_TRANSFER`) agar memakai `delivery.shipments`, POD, dan mesin alokasi 4 metode; menghentikan penulisan ke `inventory.stock_transfer_shipments`. |
| **5** | **Sprint 3.4: Limbah Medis B3 & Pemusnahan Stok** | `waste` | 7 tabel | **TERJADWAL ☣️** | *Maker–Checker* pemusnahan stok rusak/ED, buku catatan TPS limbah B3 cabang, manifes Festronik KLHK & serah terima transporter berizin, serta rekonsiliasi vial kosong. |

---

## 2. Standar Arsitektur & Aturan Baku Lintas Sub-Sprint

Seluruh implementasi pada Sprint 3 wajib mematuhi aturan arsitektur berikut agar tidak terjadi inkonsistensi antar-modul:

1. **Pola Hybrid ID:**
   * Seluruh referensi ke tabel master (`master.users`, `master.departments`, `master.outlets`, `master.companies`, `master.products`, `master.ingredients`, `master.units`, `master.vendors`, `master.couriers`) wajib bertipe **`INT`**.
   * Seluruh primary key dokumen operasional & transaksi (`inventory.*`, `purchasing.*`, `delivery.*`, `waste.*`) wajib bertipe **`UUID`** (`DEFAULT gen_random_uuid()`).
   * Seluruh tabel audit log (`*_audit_logs`) wajib bertipe **`BIGINT GENERATED ALWAYS AS IDENTITY`**.
2. **Dukungan Dual-Item (`PRODUCT` & `INGREDIENT`):**
   * Setiap tabel detail transaksi wajib memiliki kolom `item_type` (`'PRODUCT'` atau `'INGREDIENT'`), `product_id INT`, dan `ingredient_id INT` dengan *check constraint* eksklusif agar produk ritel maupun bahan baku klinis (serum, cairan injeksi, *syringe*) dapat diproses seragam.
3. **Presisi Numerik & Kolom *Generated*:**
   * Seluruh kuantitas, berat, volume, harga satuan, pajak, dan nilai rupiah di PostgreSQL wajib menggunakan **`NUMERIC(18,4)`** dan diproses di Go dengan **`shopspring/decimal`**.
   * Kolom *generated* (`available_quantity`, `variance_qty`, `variance_value`) **dilarang keras** ditulis dalam perintah `INSERT` maupun `UPDATE`.
4. **Standar Penamaan Tanpa Singkatan (*Self-Documenting*):**
   * **Database:** Dilarang menyingkat nama tabel, kolom, maupun constraint (gunakan `purchase_requests`, `purchase_request_items`, `purchase_orders`, `purchase_order_items`, `goods_receipts`, `goods_receipt_items`, `volume_cubic_centimeter`, `is_applied_to_cost_of_goods_sold` — hindari `pr_`, `po_`, `grn_`, `qty_`, `cbm`, `cogs`).
   * **File Kode:** Dilarang menamai file Go maupun TypeScript berdasarkan nomor sprint (`sprint32_*`, `sprint33_*`, `sprint34_*`). Seluruh file wajib dinamai sesuai domain fiturnya.
5. **Standar Antarmuka Pengguna (`DESIGN.md`):**
   * Bahasa Indonesia baku di seluruh label, status, dan pesan error; **0 karakter underscore (`_`)**, **0 UUID mentah**, dan **0 dump JSON** tampil di UI.
   * Setiap halaman operasional wajib memiliki **KPI Summary Card (`StatCard`) yang sinkron dengan cabang aktif (`activeOutletId`) & filter aktif**, **grid filter 12-kolom** lengkap dengan **Dari Tanggal (`date_from`)**, **Sampai Tanggal (`date_to`)**, tombol **Reset Filter**, dan **sorting `ASC`/`DESC` server-side** pada seluruh kolom tabel.

---

## 3. Rincian Ruang Lingkup & Kriteria per Sub-Sprint

### 3.1 Sub-Sprint 3.1 — Modul `inventory` (Baseline Selesai ✅)

Modul `inventory` telah selesai dibangun dan lulus seluruh pengujian unit, integrasi Go, maupun 19 skenario Playwright E2E.

* **Kapabilitas Terpasang:**
  * **Real ATP & Reservasi (`stock_reservations`):** Perhitungan stok tersedia riil ($\text{Fisik} - \text{Terkunci} - \text{Karantina/ED}$) dengan *background worker* pelepasan kunci kedaluwarsa tiap 5 menit.
  * **Batch & Kedaluwarsa (`item_batches`, `batch_stocks`):** Pelacakan FEFO dan saldo awal per cabang (`batch_stocks.initial_quantity` terpisah dari `item_batches.initial_quantity` global).
  * **Transfer Antar-Cabang (`stock_transfers`):** Pengajuan, persetujuan + kunci stok 48 jam, pengiriman FEFO, penerimaan parsial/penuh (barang baik vs `WASTE`), serta pembebanan ongkos kirim ke HPP tujuan.
  * **Stock Opname & Penyesuaian (`stock_counts`, `stock_adjustments`):** Pembekuan saldo sistem, hitung fisik, selisih per satuan dasar (`unit_variance_summary`), serta posting berita acara penyesuaian.
  * **Valuasi & Landed Cost (`valuation_layers`, `cost_adjustments`):** Lapisan HPP FIFO/Moving Average dan alokasi *landed cost* proporsional maupun spesifik batch.
  * **Nomor Seri & Audit (`item_serial_numbers`, `inventory_audit_logs`):** Registrasi garansi perangkat ritel dan jejak audit dengan badge nomor dokumen & nomor batch.

---

### 3.2 Sub-Sprint 3.2 — Modul `purchasing` & Penyelarasan `master` (Target Aktif 🎯)

Menyediakan gerbang resmi masuknya stok dan HPP aktual dari pemasok (`master.vendors`) ke gudang cabang maupun pusat.

* **Penyelarasan Master Data (`master`):**
  * Menambahkan `weight_gram` dan `volume_cubic_centimeter` (`NUMERIC(18,4)`) pada `master.products` dan `master.ingredients` sebagai dasar perhitungan alokasi *landed cost*.
  * Memperluas `master.couriers` (`courier_type`, `contact_person_name`, `phone_number`, `email_address`) agar dipakai bersama oleh `inventory`, `purchasing`, dan `delivery`.
* **11 Tabel Skema `purchasing`:**
  1. `purchasing.purchase_requests` & `purchasing.purchase_request_items`: Permintaan pengadaan dari cabang/departemen dengan tujuan, urgensi, dan persetujuan berjenjang 2 level.
  2. `purchasing.purchase_orders` & `purchasing.purchase_order_items`: Pesanan pembelian resmi ke pemasok (dapat dikonversi dari 1 atau beberapa PR, maupun dibuat langsung oleh Manajer Pusat), mendukung konversi satuan beli (`Box`/`Carton`) ke satuan dasar, diskon, dan pajak.
  3. `purchasing.goods_receipts` & `purchasing.goods_receipt_items`: Penerimaan fisik barang di gudang tujuan dengan pemisahan `quantity_accepted` (lolos QC) vs `quantity_rejected` (ditolak). Saat posting GRN:
     * Otomatis membuat baris baru di `inventory.item_batches`, menambah `inventory.batch_stocks` (`quantity` & `initial_quantity`), dan memperbarui `inventory.product_stocks`.
     * Menulis mutasi `GRN` di `inventory.stock_movements`.
     * Membuat lapisan HPP baru di `inventory.valuation_layers` dari harga beli bersih ditambah alokasi ongkos kirim GRN (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`).
  4. `purchasing.vendor_bills`: Pencatatan faktur tagihan pemasok dengan tanggal jatuh tempo dan status pembayaran (`UNPAID`, `PARTIALLY_PAID`, `PAID`, `CANCELLED`).
  5. `purchasing.three_way_matches`: Pencocokan otomatis dan verifikasi selisih kuantitas, harga satuan, serta pajak antara `purchase_orders`, `goods_receipts`, dan `vendor_bills`.
  6. `purchasing.debit_notes` & `purchasing.debit_note_items`: Retur barang rusak/salah kirim/kedaluwarsa ke pemasok yang memotong stok gudang (mutasi `RETURN_OUT`) dan mengurangi saldo utang pada `vendor_bills`.
  7. `purchasing.purchasing_audit_logs`: Jejak audit lengkap setiap perubahan dokumen pengadaan.

---

### 3.3 Sub-Sprint 3.3A & 3.3B — Modul `delivery` & Migrasi *Item Transit* (Terjadwal 📋🔄)

Menyatukan seluruh pergerakan logistik fisik (inbound GRN, transfer antar-cabang, dan outbound pesanan pasien) dalam satu mesin pengiriman dan alokasi biaya kirim.

* **6 Tabel Skema `delivery` (Sub-Sprint 3.3A):**
  1. `delivery.shipments`: Surat jalan polimorfik (`reference_type` mencakup `PURCHASE_ORDER`, `GOODS_RECEIPT`, `SALES_ORDER`, `STOCK_TRANSFER`, `FULFILLMENT_ORDER`), kurir (`master.couriers`), nama pengemudi, nomor polisi armada, alamat asal/tujuan, total berat (`gram`), total volume ($\text{cm}^3$), dan siklus status (`DRAFT` → `MANIFESTED` → `IN_TRANSIT` → `DELIVERED` / `RETURNED` / `CANCELLED`).
  2. `delivery.shipment_items`: Rincian produk/bahan baku dan batch yang dikirim beserta berat dan volumenya.
  3. `delivery.freight_costs`: Rincian multi-komponen biaya pengiriman (`BASE_FREIGHT`, `FUEL_SURCHARGE`, `INSURANCE`, `LOADING_UNLOADING`, `CUSTOMS_DUTY`, `PACKING_FEE`, `OTHER`), penanggung biaya (`BUYER`, `SELLER`, `CUSTOMER`), dan tautan opsional ke `purchasing.vendor_bills` jika ekspedisi menagih terpisah.
  4. `delivery.cost_allocations`: Mesin pembagian *landed cost* berdasarkan **4 metode baku** (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`) lengkap dengan pratinjau estimasi pembagian dan sinkronisasi otomatis ke `inventory.valuation_layers` serta `inventory.cost_adjustments`.
  5. `delivery.proof_of_deliveries`: Bukti serah terima fisik berisi nama penerima, hubungan penerima, tanda tangan digital, foto bukti, dan koordinat GPS.
  6. `delivery.delivery_audit_logs`: Jejak audit pengiriman.
* **Integrasi *Item Transit* ke `delivery` (Sub-Sprint 3.3B):**
  * Mempertahankan `inventory.stock_transfers`, `inventory.stock_transfer_items`, dan `inventory.stock_movements` sebagai dokumen persetujuan dan buku besar stok.
  * Mengalihkan aksi **Kirim (`ship`)** pada transfer antar-cabang agar menerbitkan `delivery.shipments` (`reference_type = 'STOCK_TRANSFER'`), `delivery.shipment_items`, dan `delivery.freight_costs`.
  * Mengalihkan aksi **Terima (`receive`)** agar mencatat `delivery.proof_of_deliveries` dan menghitung pembebanan ongkos kirim ke HPP cabang tujuan melalui mesin 4 metode pada `delivery.cost_allocations`.
  * Menghentikan penulisan baru ke `inventory.stock_transfer_shipments` (*deprecated* tanpa menghapus tabel historis).

---

### 3.4 Sub-Sprint 3.4 — Modul `waste` / Limbah Medis B3 & Pemusnahan Stok (Terjadwal ☣️)

Menjamin tata kelola penghapusan persediaan rusak/kedaluwarsa serta kepatuhan pengelolaan limbah medis B3 klinik terhadap regulasi KLHK, Dinkes, dan BPOM.

* **Penyelarasan Master Data:**
  * Menambahkan `waste_category_id` dan flag `requires_empty_container_return` pada `master.products` dan `master.ingredients` (untuk melacak botol vial kosong bekas tindakan estetika).
* **7 Tabel Skema `waste`:**
  1. `waste.waste_categories`: Klasifikasi limbah medis B3 (`A337-1` Infeksius & Benda Tajam, `A337-2` Farmasi Kedaluwarsa, `B104d` Kemasan Terkontaminasi B3) beserta batas maksimal lama simpan di TPS (hari).
  2. `waste.disposal_requests` & `waste.disposal_request_items`: Permohonan pemusnahan stok rusak/kedaluwarsa (*Maker–Checker*). Saat status `SUBMITTED`, stok dikunci otomatis dari **Real ATP** (`inventory.stock_reservations`); saat `APPROVED` oleh Apoteker/Manajer Pusat, sistem memotong saldo stok, menghitung kerugian HPP FIFO, menulis mutasi `WASTE` di `inventory.stock_movements`, dan memasukkannya ke buku catatan TPS cabang.
  3. `waste.tps_storage_logs`: Buku besar penampungan sementara limbah B3 di tiap cabang yang mencatat berat (kg), jumlah wadah (*safety box* / kantong kuning), sumber limbah (`STOCK_WRITEOFF`, `CLINICAL_PROCEDURE`, `DAILY_LOG`), serta hitung mundur batas waktu simpan TPS.
  4. `waste.hazardous_manifests` & `waste.hazardous_manifest_items`: Dokumen serah terima pengangkutan limbah B3 ke vendor pengolah berizin (`master.vendors`), mencatat nomor manifes Festronik KLHK, nomor polisi armada (opsional saat penjadwalan, dilengkapi *autocomplete* riwayat nopol vendor saat serah terima), berat timbang serah terima, saksi, foto bukti, dan sertifikat pemusnahan akhir.
  5. `waste.waste_audit_logs`: Jejak audit seluruh aktivitas pemusnahan stok dan manifes limbah B3.

---

## 4. Diagram Integrasi Lintas Skema Sprint 3

```mermaid
flowchart LR
    subgraph Master["master (INT PK)"]
        M_ITEM["products & ingredients\n(+weight_gram, volume_cm3,\nwaste_category_id)"]
        M_REF["vendors, couriers,\noutlets, companies, users"]
    end

    subgraph Purchasing["Sprint 3.2: purchasing (UUID PK)"]
        PR["purchase_requests\n(Approval 2 Level)"]
        PO["purchase_orders"]
        GRN["goods_receipts\n(QC Terima vs Tolak)"]
        BILL["vendor_bills &\nthree_way_matches"]
        DN["debit_notes\n(Retur Vendor)"]
    end

    subgraph Delivery["Sprint 3.3: delivery (UUID PK)"]
        SHP["shipments &\nshipment_items"]
        FRT["freight_costs &\ncost_allocations (4 Metode)"]
        POD["proof_of_deliveries"]
    end

    subgraph Inventory["Sprint 3.1: inventory (UUID PK)"]
        BAT["item_batches &\nbatch_stocks"]
        STK["product_stocks\n(Real ATP & Reservations)"]
        MOV["stock_movements\n(Immutable Ledger)"]
        TRF["stock_transfers\n(Item Transit)"]
        VAL["valuation_layers &\ncost_adjustments"]
    end

    subgraph Waste["Sprint 3.4: waste (UUID PK)"]
        WREQ["disposal_requests\n(Maker-Checker Write-Off)"]
        TPS["tps_storage_logs\n(TPS B3 Cabang)"]
        MAN["hazardous_manifests\n(Festronik & Transporter)"]
    end

    M_ITEM --> PR
    M_REF --> PO
    PR --> PO --> GRN
    GRN --> BILL
    GRN --> DN

    GRN -- "Cetak Batch & Tambah Stok" --> BAT
    GRN -- "Mutasi GRN" --> MOV
    GRN -- "Lapisan HPP Awal" --> VAL
    DN -- "Potong Stok Retur" --> MOV

    PO & GRN & TRF --> SHP
    SHP --> FRT --> VAL
    SHP --> POD

    BAT --> STK
    TRF <--> MOV

    WREQ -- "Kunci Real ATP" --> STK
    WREQ -- "Approved: Mutasi WASTE" --> MOV
    WREQ --> TPS --> MAN
```

---

## 5. Rencana Pembuatan Dokumen Turunan (PRD Spesifik)

Setelah Master PRD ini disetujui, masing-masing sub-sprint akan diturunkan ke dokumen PRD teknis dan *User Stories* yang terpisah sebelum eksekusi kode:

1. **`docs/prd/015_prd_sprint_3_2_purchasing_dan_penerimaan_barang.md`** — Spesifikasi lengkap alur PR, Approval 2 Level, konversi PR → PO, pembuatan PO langsung, GRN dengan QC & pembuatan batch FEFO, Vendor Bill, Three-Way Matching (toleransi selisih harga/kuantitas), dan Debit Note.
2. **`docs/prd/016_prd_sprint_3_3_delivery_dan_integrasi_item_transit.md`** — Spesifikasi lengkap manajemen kurir & surat jalan polimorfik, rincian biaya pengiriman (`freight_costs`), alokasi *landed cost* 4 metode (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`) beserta pratinjau UI, *Proof of Delivery* (POD), dan migrasi alur `Item Transit`.
3. **`docs/prd/017_prd_sprint_3_4_waste_limbah_medis_b3_dan_write_off.md`** — Spesifikasi lengkap master kategori B3, pengajuan & persetujuan pemusnahan stok rusak/ED, buku catatan TPS cabang & indikator batas hari simpan, manifes Festronik KLHK, dan laporan rekonsiliasi vial kosong.