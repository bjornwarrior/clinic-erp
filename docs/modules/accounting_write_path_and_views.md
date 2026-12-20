# Jalur Penulisan Akuntansi Otomatis & Database Views (Sprint 3 Finalisasi)

> **Status:** ✅ Selesai dan tervalidasi
> **PRD Acuan:** `docs/prd/018_prd_finalisasi_sprint_3_accounting_write_path_dan_vendor_payments.md`
> **Dokumen Terkait:** `docs/modules/purchasing_module_implementation.md`, `docs/modules/supply_chain_lineage_implementation.md`, `docs/modules/delivery_module_implementation.md`, `docs/modules/waste_module_implementation.md`
> **Tanggal Verifikasi:** 20 Desember 2026

Dokumen ini menjelaskan fondasi *write-first double-entry bookkeeping* pada Glory Clinic ERP: struktur COA dan pemetaan akun, mesin penulisan jurnal atomik, matriks *auto-journaling* seluruh modul Sprint 3, kontrak API/RBAC, siklus pembayaran faktur vendor, serta panduan kueri siap pakai untuk empat `VIEW` pelaporan keuangan.

---

## Daftar Isi

1. [Arsitektur & Skema Data](#1-arsitektur--skema-data)
2. [Pohon COA dan Pemetaan Akun](#2-pohon-coa-dan-pemetaan-akun)
3. [Mesin Penulisan Jurnal Atomik](#3-mesin-penulisan-jurnal-atomik)
4. [Matriks & Diagram Auto-Journaling Lintas Modul](#4-matriks--diagram-auto-journaling-lintas-modul)
5. [Pembayaran Faktur Vendor dan Pembalikan](#5-pembayaran-faktur-vendor-dan-pembalikan)
6. [Database Views & Kueri Pelaporan Siap Pakai](#6-database-views--kueri-pelaporan-siap-pakai)
7. [Kontrak API dan Matriks RBAC](#7-kontrak-api-dan-matriks-rbac)
8. [Operasional, Penanganan Gagal, dan Jejak Audit](#8-operasional-penanganan-gagal-dan-jejak-audit)

---

## 1. Arsitektur & Skema Data

Prinsip utama: **setiap mutasi dokumen operasional dan jurnalnya ditulis dalam satu transaksi PostgreSQL (`DBTX`)**. Jika penulisan jurnal gagal (mapping tidak ditemukan, periode `CLOSED`, jurnal tidak seimbang), seluruh perubahan dokumen operasional di-*rollback*.

### 1.1 Tabel Inti

| Skema / Tabel | Primary Key | Fungsi |
| :--- | :--- | :--- |
| `master.chart_of_accounts` | `INT GENERATED ALWAYS AS IDENTITY` | Daftar akun (COA). Kolom aditif Sprint 3: `normal_balance` (`DEBIT`/`CREDIT`), `account_subtype`, `is_system_account`. Hanya akun `is_posting = true AND is_active = true` yang boleh dipakai posting. |
| `accounting.account_mappings` | `INT GENERATED ALWAYS AS IDENTITY` | Pemetaan `mapping_key` + dimensi opsional ke `account_id`. Dimensi: `company_id`, `item_type`, `device_type`, `payment_method_id`, `payment_gateway_id`, `bank_id`, `tax_rate_id`. |
| `accounting.fiscal_years` | `INT GENERATED ALWAYS AS IDENTITY` | Tahun buku per perusahaan (2024–2030, `OPEN`). |
| `accounting.accounting_periods` | `INT GENERATED ALWAYS AS IDENTITY` | Periode bulanan per tahun buku/perusahaan; default `OPEN`, wajib `OPEN` (termasuk tahun buku `OPEN`) agar posting diterima. |
| `accounting.journal_entries` | `UUID DEFAULT gen_random_uuid()` | Header jurnal *append-only*. Nomor `JE-YYYYMM-XXXX`. Status `DRAFT` → `POSTED`. Guardrail `CHECK` memastikan jurnal `POSTED` seimbang (`debit = kredit > 0`) dan `posted_at` terisi. |
| `accounting.journal_entry_lines` | `UUID DEFAULT gen_random_uuid()` | Baris jurnal per akun, opsional dimension `outlet_id`, `vendor_id`, `device_id`, `payment_method_id`, `payment_gateway_id`, `bank_id`, `tax_rate_id`, `reference_item_type`, `memo`. `CHECK` memastikan tiap baris hanya debit **atau** kredit. |
| `accounting.accounting_audit_logs` | `BIGINT GENERATED ALWAYS AS IDENTITY` | Jejak audit mutasi akuntansi (`JOURNAL_ENTRY`, `ACCOUNT_MAPPING`, `ACCOUNTING_PERIOD`, `FISCAL_YEAR`). |
| `purchasing.vendor_bill_payments` | `UUID DEFAULT gen_random_uuid()` | Pembayaran faktur vendor (`BP-YYYYMM-XXXX`). Status `POSTED` / `VOIDED` dengan alasan, waktu, dan pelaku pembatalan. |
| `purchasing.vendor_bills` (aditif) | `UUID` (existing) | Kolom `paid_amount NUMERIC(18,4) DEFAULT 0` disinkronkan dari pembayaran aktif. Sisa tagihan = `total_amount - credited_amount - paid_amount`. |

### 1.2 Guardrail Idempotensi & Pembalikan

* **Anti double-journaling event:** unique index parsial `uq_journal_entries_source_event` pada `(company_id, source_module, source_document_type, source_document_id, event_type)` untuk `source_document_id IS NOT NULL AND entry_type <> 'REVERSAL'`. Sebelum posting, service juga mengambil `pg_advisory_xact_lock` per event sumber.
* **Anti double-reversal:** unique index parsial `uq_journal_entries_reversal_of` pada `reversal_of_entry_id` ditambah flag `journal_entries.is_reversed = TRUE` pada jurnal asli. Pembalikan jurnal yang sudah dibalik ditolak (`422`).
* **Immutability:** jurnal `POSTED` tidak pernah diubah atau dihapus; koreksi selalu melalui jurnal `REVERSAL` baru yang membalik baris debit/kredit.

### 1.3 Alur Penulisan Atomik (`PostJournal` / `ReverseJournal`)

```mermaid
flowchart TD
    A["Service modul operasional<br/>(purchasing / delivery / inventory / waste)"] --> B["BEGIN TX (DBTX)"]
    B --> C["Tulis dokumen operasional,<br/>stok, mutasi, audit modul"]
    C --> D["journal_hooks.go<br/>susun daftar baris debit/kredit"]
    D --> E{"Input valid?<br/>min 1 baris,<br/>debit = kredit > 0"}
    E -- "Tidak" --> X["Rollback seluruh TX<br/>return error"]
    E -- "Ya" --> F["Advisory lock idempotensi<br/>+ cek event sumber sudah ada?"]
    F -- "Sudah ada" --> G["Kembalikan jurnal existing"]
    F -- "Belum" --> H["ResolveAccount per baris<br/>(bobot spesifisitas)"]
    H --> I{"Akun ditemukan,<br/>is_posting & is_active?"}
    I -- "Tidak" --> X
    I -- "Ya" --> J{"Periode posting_date<br/>& tahun buku OPEN?"}
    J -- "Tidak" --> X
    J -- "Ya" --> K["Generate nomor JE-YYYYMM-XXXX<br/>garis besar header & baris (DRAFT)"]
    K --> L["MarkPosted: status POSTED,<br/>total debit/kredit, posted_at"]
    L --> M["Tulis accounting_audit_logs"]
    M --> N["COMMIT TX<br/>(dokumen + jurnal + audit)"]

    N -.-> R["Void / koreksi:<br/>ReverseJournal pada TX baru"]
    R --> R1["Lock jurnal asli<br/>cek POSTED & belum is_reversed"]
    R1 --> R2{"Sudah pernah dibalik?"}
    R2 -- "Ya" --> R3["Tolak ErrAlreadyReversed"]
    R2 -- "Tidak" --> R4["Buat jurnal REVERSAL<br/>debit ↔ kredit dibalik"]
    R4 --> R5["Tandai asli is_reversed = TRUE<br/>tulis audit REVERSED"]
    R5 --> N
```

Urutan prioritas bobot `ResolveAccount` (pemenang `LIMIT 1`, hanya mapping aktif dengan akun posting aktif):

1. `company_id` spesifik (bobot tertinggi; `NULL` = global).
2. `item_type` (`PRODUCT` / `INGREDIENT` / `DEVICE`).
3. `device_type` (mis. `MEDICAL` / `POS`).
4. `payment_method_id`.
5. `payment_gateway_id`.
6. `bank_id`.
7. `tax_rate_id`.
8. Fallback `id ASC` untuk mapping yang sama spesifisitasnya.

Jika tidak ada mapping yang cocok, `PostJournal` mengembalikan `ErrMappingNotFound` dan transaksi operasional dibatalkan.

---

## 2. Pohon COA dan Pemetaan Akun

Sumber: `backend/seeds/accounting_sprint_3_seed.sql` (idempoten, dapat dijalankan ulang).

### 2.1 Pohon `master.chart_of_accounts` (18 Akun Default)

```text
Aset (ASSET, normal DEBIT)
├── 1000 Kas Operasional                         [CASH]
├── 1001 Bank Operasional                        [CASH_BANK]
├── 1100 Persediaan Barang                       [INVENTORY]
│   ├── 1101 Persediaan Produk Jadi              [INVENTORY]
│   └── 1102 Persediaan Bahan Baku               [INVENTORY]
├── 1200 Aset Tetap Perangkat & Alat Medis       [FIXED_ASSET]
└── 1300 PPN Masukan                             [VAT_INPUT]

Liabilitas (LIABILITY, normal CREDIT)
├── 2000 Utang Usaha Pemasok                     [AP_VENDOR]
├── 2100 Jembatan Barang Diterima (GR/IR)        [CLEARING]
├── 2110 Akrual Ongkos Kirim                     [ACCRUAL]
├── 2200 Utang PPh Pasal 23                      [TAX_PAYABLE]
└── 2300 PPN Keluaran                            [VAT_OUTPUT]

Ekuitas (EQUITY, normal CREDIT)
└── 3100 Modal Disetor                           [PAID_IN_CAPITAL]

Pendapatan (REVENUE, normal CREDIT)
└── 4000 Pendapatan Tindakan & Penjualan         [OPERATING_REVENUE]

Beban (EXPENSE, normal DEBIT)
├── 5000 Harga Pokok Penjualan                   [COGS]
├── 5100 Beban Pemusnahan Persediaan             [WRITE_OFF_EXPENSE]
├── 5200 Beban Selisih Stock Opname              [INVENTORY_VARIANCE]
└── 5300 Beban Pemeliharaan Perangkat            [OPERATING_EXPENSE]
```

Seluruh akun di atas `is_posting = true`, `is_active = true`, dan `is_system_account = true`.

### 2.2 Pohon `accounting.account_mappings` (14 Mapping Global)

```text
Global (company_id = NULL)
├── INVENTORY_ASSET
│   ├── item_type = NULL        → 1100 Persediaan Barang (fallback)
│   ├── item_type = PRODUCT     → 1101 Persediaan Produk Jadi
│   ├── item_type = INGREDIENT  → 1102 Persediaan Bahan Baku
│   └── item_type = DEVICE      → 1200 Aset Tetap Perangkat & Alat Medis
├── FIXED_ASSET_DEVICE          → 1200 Aset Tetap Perangkat & Alat Medis
├── GRIR_CLEARING               → 2100 Jembatan Barang Diterima (GR/IR)
├── VAT_INPUT                   → 1300 PPN Masukan
├── AP_VENDOR                   → 2000 Utang Usaha Pemasok
├── CASH_BANK
│   ├── payment_method_id = CASH → 1000 Kas Operasional
│   └── default (NULL)           → 1001 Bank Operasional
├── FREIGHT_ACCRUAL             → 2110 Akrual Ongkos Kirim
├── WRITE_OFF_EXPENSE           → 5100 Beban Pemusnahan Persediaan
├── WHT_PAYABLE                 → 2200 Utang PPh Pasal 23
└── DEVICE_MAINTENANCE_EXPENSE  → 5300 Beban Pemeliharaan Perangkat
```

### 2.3 Contoh Override Aditif per Perusahaan

Mapping global di atas dapat ditimpa tanpa mengubah baris global dengan menambah baris `company_id` spesifik. Contoh: perusahaan `2` ingin pembayaran tunai masuk ke akun bank operasional tersendiri (mis. `1001`) dan beban pemusnahan memakai akun beban lain.

```sql
INSERT INTO accounting.account_mappings
    (company_id, mapping_key, payment_method_id, account_id, is_active, notes)
SELECT 2, 'CASH_BANK', pm.id, coa.id, true, 'Override kas tunai PT 2'
FROM master.payment_methods pm
JOIN master.chart_of_accounts coa ON coa.account_code = '1001'
WHERE pm.code = 'CASH'
ON CONFLICT DO NOTHING;
```

Karena `ResolveAccount` mengurutkan `(company_id IS NOT NULL) DESC` lebih dulu, mapping spesifik PT 2 menang atas mapping global.

---

## 3. Mesin Penulisan Jurnal Atomik

Implementasi: `backend/internal/modules/accounting/service/service.go`, `backend/internal/modules/accounting/repository/accounting_repository.go`, dan hook per modul `backend/internal/modules/<modul>/service/journal_hooks.go`.

| Operasi | Input Kunci | Validasi & Efek |
| :--- | :--- | :--- |
| `PostJournal(ctx, tx, input)` | `company_id`, `posting_date`, `entry_type` (`AUTO`/`MANUAL`/`OPENING_BALANCE`/`CLOSING`), `source_module`, `source_document_*`, `event_type`, `lines[]` | Normalisasi tanggal & nominal 4 desimal, setiap baris hanya debit/kredit, total debit = total kredit > 0, periode & tahun buku `OPEN`, resolusi akun per baris, idempotensi event sumber, tulis jurnal `POSTED` + audit `POSTED`. |
| `ReverseJournal(ctx, tx, input)` | `original_entry_id`, `reversal_date`, `reason` (wajib), `actor_user_id` | Hanya jurnal `POSTED` non-`REVERSAL` yang belum `is_reversed`; membuat jurnal `entry_type = REVERSAL` dengan debit/kredit tertukar, menandai asli `is_reversed = TRUE`, audit `REVERSED`. Pembalikan kedua ditolak `ErrAlreadyReversed`; lookup reversal existing menjadi pengaman tambahan sebelum insert. |
| `ResolveAccount(ctx, tx, filter)` | `MappingFilter` | Mengembalikan satu `account_id` pemenang dengan bobot spesifisitas. |
| `FindEntryBySource(...)` | `company_id`, `source_module`, `source_document_type`, `source_document_id`, `event_type` | Dipakai alur void untuk menemukan jurnal asli dalam transaksi yang sama. |

Semua fungsi menerima `DBTX` dari service pemanggil sehingga **tidak ada transaksi terpisah/terputus** antara dokumen operasional dan akuntansi.

---

## 4. Matriks & Diagram Auto-Journaling Lintas Modul

### 4.1 Matriks Kejadian

| Modul | Dokumen / Aksi | `event_type` | Debit | Kredit | Kondisi & Catatan |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `purchasing` | PO (Pesanan Pembelian) | *(tidak dijurnal)* | — | — | PO adalah komitmen; pengakuan aset/utang terjadi saat GRN & faktur. |
| `purchasing` | GRN Diposting (`PRODUCT`/`INGREDIENT`) | `GRN_POST` | `INVENTORY_ASSET` sesuai `item_type` (1101/1102) | `GRIR_CLEARING` (2100) | Nilai `quantity_accepted × base_unit_cost` net diskon PO; outlet = cabang tujuan GRN; idempoten per GRN. |
| `purchasing` | GRN Diposting (`DEVICE`) | `GRN_POST` | `FIXED_ASSET_DEVICE` (1200) | `GRIR_CLEARING` (2100) | Perangkat dipisahkan dari persediaan dagang. |
| `purchasing` | Faktur Pemasok Dicatat | `VENDOR_BILL_POST` | `GRIR_CLEARING` (subtotal + ongkir) + `VAT_INPUT` (pajak, bila > 0) | `AP_VENDOR` (total tagihan) | Mengenolkan jembatan GR/IR (barang + ongkir) dan mengakui utang resmi ke vendor. |
| `purchasing` | Pembayaran Faktur Vendor | `VENDOR_BILL_PAYMENT` | `AP_VENDOR` (2000) | `CASH_BANK` (1000 tunai / 1001 default / override metode-bank-gateway) | Parsial maupun penuh; `source_document_id` = ID pembayaran (`vendor_bill_payments`), nomor `BP-...`. |
| `purchasing` | Void Pembayaran Faktur | `REVERSAL` | `CASH_BANK` | `AP_VENDOR` | Membalik jurnal `VENDOR_BILL_PAYMENT`; `is_reversed = TRUE` pada jurnal asli, sisa tagihan faktur pulih. |
| `purchasing` | Nota Debit / Retur Terbit | `DEBIT_NOTE_ISSUE` | Baris retur stok aktif: `AP_VENDOR` (bila terhubung faktur) / `GRIR_CLEARING` (bila tanpa faktur); baris **QC-rejected** (tanpa batch): `AP_VENDOR` (2000) | Retur stok aktif: `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE` per `item_type`; baris QC-rejected: `GRIR_CLEARING` (2100); seluruh baris + `VAT_INPUT` (1300) bila pajak > 0 | Mendukung baris campuran dalam satu nota. Baris QC-rejected wajib terhubung faktur pemasok **penuh** dan saldo debit GR/IR (global maupun rantai penerimaan–faktur) cukup untuk mengkredit 2100; jika belum, penerbitan ditolak dan seluruh transaksi di-rollback sehingga 2100 tidak menjadi negatif. |
| `delivery` | Alokasi Ongkos Kirim (*Landed Cost*) | `FREIGHT_ALLOCATE` | `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE` per `item_type` (fallback `INVENTORY_ASSET` umum) | `FREIGHT_ACCRUAL` (2110) | Nilai hasil alokasi per jenis item; outlet = asal pengiriman (fallback tujuan); idempoten per pengiriman. |
| `waste` | Pemusnahan Stok Disetujui | `WRITE_OFF_APPROVE` | `WRITE_OFF_EXPENSE` (5100) | `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE` per `item_type` | **Hanya bila `deducts_inventory = true`**; nilai kerugian yang diakui; outlet = cabang pemusnahan. |
| `inventory` | Transfer Antar-Cabang (`COMPLETED`) | `STOCK_TRANSFER_COMPLETE` | `INVENTORY_ASSET` per `item_type` di **outlet tujuan** | `INVENTORY_ASSET` per `item_type` di **outlet asal** | Total konsolidasi PT nol, tetapi saldo persediaan berpindah akurat antar `outlet_id`. |
| `purchasing` | Pembayaran Faktur (void) | `REVERSAL` | Lihat baris void di atas | Lihat baris void di atas | Memakai `ReverseJournal` pada transaksi yang sama dengan pembaruan status pembayaran & faktur. |

### 4.2 Diagram Alur Jurnal Otomatis per Modul

```mermaid
flowchart LR
    subgraph P["purchasing"]
        PO["PO<br/>(tanpa jurnal)"] --> GRN["GRN Diposting"]
        GRN -->|"Debit: Persediaan / Aset Perangkat<br/>Kredit: GR/IR Clearing"| J1["JE GRN_POST"]
        BILL["Faktur Pemasok"] -->|"Debit: GR/IR + PPN Masukan<br/>Kredit: Utang Usaha"| J2["JE VENDOR_BILL_POST"]
        J2 --> PAY["Pembayaran Faktur"]
        PAY -->|"Debit: Utang Usaha<br/>Kredit: Kas / Bank"| J3["JE VENDOR_BILL_PAYMENT"]
        J3 -. "Void beralasan" .-> VOID["Pembalik"]
        VOID -->|"Debit: Kas / Bank<br/>Kredit: Utang Usaha"| J4["JE REVERSAL"]
        DN["Nota Debit / Retur Terbit"] -->|"Debit: Utang Usaha / GR/IR<br/>Kredit: Persediaan/Aset + PPN Masukan"| J5["JE DEBIT_NOTE_ISSUE"]
    end

    subgraph D["delivery"]
        SHIP["Alokasi Ongkos Kirim<br/>(Landed Cost)"] -->|"Debit: Persediaan / Aset Perangkat<br/>Kredit: Akrual Ongkos Kirim"| J6["JE FREIGHT_ALLOCATE"]
    end

    subgraph W["waste"]
        WO["Pemusnahan Disetujui<br/>(deducts_inventory = true)"] -->|"Debit: Beban Pemusnahan<br/>Kredit: Persediaan / Aset Perangkat"| J7["JE WRITE_OFF_APPROVE"]
    end

    subgraph I["inventory"]
        TRF["Transfer Selesai<br/>(COMPLETED)"] -->|"Debit: Persediaan tujuan<br/>Kredit: Persediaan asal"| J8["JE STOCK_TRANSFER_COMPLETE"]
    end

    J1 --> LEDGER[("accounting.journal_entries<br/>+ journal_entry_lines")]
    J2 --> LEDGER
    J3 --> LEDGER
    J4 --> LEDGER
    J5 --> LEDGER
    J6 --> LEDGER
    J7 --> LEDGER
    J8 --> LEDGER
```

### 4.3 Diagram Sekuens: Dokumen Operasional + Jurnal Satu Transaksi

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant Mod as Service Modul<br/>(contoh: purchasing)
    participant Repo as Repository + PostgreSQL
    participant Acc as accounting.Service
    User->>Mod: POST /purchasing/receipts/:id/post
    Mod->>Repo: BEGIN TX
    Mod->>Repo: Update status GRN + stok + mutasi + audit (tx)
    Mod->>Acc: postGoodsReceiptJournal(tx, ...)
    Acc->>Repo: ResolveAccount(mapping_key, dimensions) (tx)
    Acc->>Repo: FindOpenPeriod(posting_date) (tx)
    Acc->>Repo: Advisory lock + cek event GRN_POST (tx)
    Acc->>Repo: Insert header + lines + MarkPosted (tx)
    Acc->>Repo: Insert accounting_audit_logs (tx)
    alt Semua berhasil
        Mod->>Repo: COMMIT TX
        Mod-->>User: 200/she success + jurnal tercatat
    else Mapping hilang / periode CLOSED / tidak seimbang
        Acc-->>Mod: error
        Mod->>Repo: ROLLBACK TX (dokumen ikut batal)
        Mod-->>User: HTTP 422/400 error
    end
```

---

## 5. Pembayaran Faktur Vendor dan Pembalikan

### 5.1 Siklus Status Faktur

```mermaid
stateDiagram-v2
    [*] --> UNPAID: Faktur dicatat (VENDOR_BILL_POST)
    UNPAID --> PARTIALLY_PAID: Pembayaran sebagian 0 < amount < sisa
    PARTIALLY_PAID --> PARTIALLY_PAID: Pembayaran sebagian berikutnya
    UNPAID --> PAID: Pembayaran penuh amount = sisa
    PARTIALLY_PAID --> PAID: Pelunasan amount = sisa
    PARTIALLY_PAID --> UNPAID: Void seluruh pembayaran (paid_amount = 0)
    PAID --> PARTIALLY_PAID: Void salah satu pembayaran
    UNPAID --> CANCELLED: Faktur dibatalkan (di luar alur pembayaran)
    CANCELLED --> [*]
    PAID --> [*]
```

### 5.2 Aturan Bisnis Pembayaran & Void

* **Nomor pembayaran:** `BP-YYYYMM-XXXX` berdasarkan bulan `payment_date`, dialokasikan dengan advisory lock per prefix dalam transaksi yang sama.
* **Validasi create:** tanggal valid, `amount > 0`, `amount <= sisa_tagihan` (`total_amount - credited_amount - paid_amount`), faktur tidak `CANCELLED`, metode pembayaran & bank/gateway opsional harus aktif. Jika faktur sudah lunas (`sisa = 0`) permintaan ditolak `422`.
* **Sinkronisasi atomik:** dalam `DBTX` yang sama dengan jurnal `VENDOR_BILL_PAYMENT`, `vendor_bills.paid_amount` ditambah dan `payment_status` dihitung ulang menjadi `UNPAID` / `PARTIALLY_PAID` / `PAID`. Audit `PAYMENT_RECORDED` ditulis dengan identitas dokumen (tanpa UUID mentah pada UI).
* **Void pembayaran:** alasan wajib; hanya pembayaran `POSTED` yang dapat di-void; menandai pembayaran `VOIDED` (`void_reason`, `voided_at`, `voided_by_user_id`), mengurangi `paid_amount` (minimal 0), menghitung ulang status faktur, memanggil `ReverseJournal` atas jurnal `VENDOR_BILL_PAYMENT` (tanggal pembalik = tanggal hari ini), dan menulis audit `PAYMENT_VOIDED`.
* **Penolakan berlapis:** faktur `CANCELLED` tidak dapat menerima pembayaran; pembayaran `VOIDED` tidak dapat di-void ulang; jurnal yang sudah dibalik ditolak `ErrAlreadyReversed`.

### 5.3 Aturan Nota Debit Barang Ditolak QC

* **Klasifikasi baris:** baris dengan `batch_id` adalah retur stok aktif (persediaan/aset tetap dikredit sesuai jenis item); baris tanpa batch adalah barang ditolak QC yang tidak pernah masuk stok sehingga **tidak boleh** mengkredit akun persediaan.
* **Jurnal per baris:** retur stok aktif mendebit `AP_VENDOR` (2000) bila terhubung faktur atau `GRIR_CLEARING` (2100) bila tanpa faktur; barang ditolak QC mendebit `AP_VENDOR` (2000) dan mengkredit `GRIR_CLEARING` (2100). PPN Masukan (`VAT_INPUT`, 1300) dikredit pada sisi kredit untuk seluruh nota. Nota debit campuran (stok aktif + QC-rejected) dijurnal dalam satu entri seimbang.
* **Guardrail faktur penuh:** baris QC-rejected wajib terhubung `vendor_bill_id` dan penerimaan barang, serta nilai kredit `2100` tidak boleh melampaui saldo debit GR/IR (baik global perusahaan–cabang maupun rantai GRN–faktur–nota debit terkait). Pelanggaran menghasilkan `ErrInvalidInput` (HTTP 400) dan seluruh transaksi penerbitan di-rollback; saldo `2100` tidak boleh menjadi negatif karena faktur penuh belum dicatat.
* **Pemusnahan di tempat:** nota debit finansial otomatis dari `DestroyOnSite` mengikuti aturan QC-rejected yang sama; `WRITE_OFF_APPROVE` dengan `deducts_inventory = false` tetap tidak menjurnal, sehingga hanya `DEBIT_NOTE_ISSUE` yang mengakui kredit vendor.

---

## 6. Database Views & Kueri Pelaporan Siap Pakai

Keempat view dibuat oleh migrasi `20261225120000_sprint_3_accounting_write_path.up.sql`, membaca hanya jurnal berstatus `POSTED`, dan tidak menduplikasi data. Seluruh nominal memakai `NUMERIC(18,4)`.

### 6.1 `accounting.v_general_ledger` — Buku Besar

Kolom utama: `company_id`, `company_name`, `period_id`, `journal_entry_id`, `journal_number`, `transaction_date`, `posting_date`, `entry_type`, `status`, `is_reversed`, `source_module`, `source_document_type`, `source_document_id`, `source_document_number`, `event_type`, `journal_line_id`, `line_number`, `account_id`, `account_code`, `account_name`, `account_type`, `normal_balance`, `account_subtype`, `outlet_id`, `outlet_name`, `debit_amount`, `credit_amount`, `signed_amount`, `running_balance`, `memo`.

`running_balance` dihitung dengan *window function* per `(company_id, account_id, outlet_id)` sesuai `normal_balance`: akun `DEBIT` bertambah dari `debit - credit`, akun `CREDIT` bertambah dari `credit - debit`.

**Contoh kueri Buku Besar dengan `opening_balance` sebelum rentang tanggal:**

```sql
WITH mutasi AS (
    SELECT *
    FROM accounting.v_general_ledger
    WHERE company_id = 1
      AND posting_date BETWEEN DATE '2026-12-01' AND DATE '2026-12-31'
),
opening AS (
    SELECT account_id, outlet_id,
           SUM(signed_amount) AS opening_balance
    FROM accounting.v_general_ledger
    WHERE company_id = 1
      AND posting_date < DATE '2026-12-01'
    GROUP BY account_id, outlet_id
)
SELECT m.account_code,
       m.account_name,
       COALESCE(m.outlet_name, 'Konsolidasi') AS outlet_name,
       COALESCE(op.opening_balance, 0) AS opening_balance,
       m.journal_number,
       m.posting_date,
       m.entry_type,
       m.event_type,
       m.source_document_number,
       m.debit_amount,
       m.credit_amount,
       COALESCE(op.opening_balance, 0) + SUM(m.signed_amount) OVER (
           PARTITION BY m.account_id, m.outlet_id
           ORDER BY m.posting_date, m.journal_number, m.line_number
           ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
       ) AS running_balance
FROM mutasi m
LEFT JOIN opening op
       ON op.account_id = m.account_id
      AND op.outlet_id IS NOT DISTINCT FROM m.outlet_id
ORDER BY m.account_code, outlet_name, m.posting_date, m.journal_number, m.line_number;
```

Catatan: `running_balance` bawaan view menghitung saldo berjalan lintas seluruh tanggal; kueri di atas memfilter rentang lalu menambahkan saldo awal (`opening_balance`) agar saldo berjalan pada rentang dimulai dari saldo sebelum tanggal awal.

### 6.2 `accounting.v_trial_balance` — Neraca Saldo

Kolom: `company_id`, `company_name`, `period_id`, `account_id`, `account_code`, `account_name`, `account_type`, `normal_balance`, `total_debit`, `total_credit`, `ending_balance`.

**Neraca saldo satu periode perusahaan:**

```sql
SELECT company_name, period_id, account_code, account_name, account_type,
       total_debit, total_credit, ending_balance
FROM accounting.v_trial_balance
WHERE company_id = 1
  AND period_id = (
      SELECT id
      FROM accounting.accounting_periods
      WHERE company_id = 1
        AND DATE '2026-12-31' BETWEEN start_date AND end_date
      LIMIT 1
  )
ORDER BY account_code;
```

**Cek keseimbangan debit = kredit per periode:**

```sql
SELECT company_id, period_id,
       SUM(total_debit)  AS total_debit,
       SUM(total_credit) AS total_credit,
       SUM(total_debit) - SUM(total_credit) AS selisih
FROM accounting.v_trial_balance
WHERE company_id = 1
GROUP BY company_id, period_id
HAVING SUM(total_debit) <> SUM(total_credit);
```

Jika kueri kedua mengembalikan 0 baris, seluruh jurnal `POSTED` periode tersebut seimbang.

### 6.3 `accounting.v_income_statement` — Laba Rugi per Cabang

Kolom: `company_id`, `company_name`, `period_id`, `period_start_date`, `period_end_date`, `outlet_id`, `outlet_name`, `account_id`, `account_code`, `account_name`, `account_type`, `account_subtype`, `net_amount`. `net_amount` = kredit - debit untuk `REVENUE`, debit - kredit untuk `EXPENSE`.

**Rincian laba rugi satu cabang untuk periode tertentu:**

```sql
SELECT period_start_date, period_end_date, outlet_name,
       account_type, account_code, account_name, net_amount
FROM accounting.v_income_statement
WHERE company_id = 1
  AND outlet_id = 15
  AND period_id = (
      SELECT id
      FROM accounting.accounting_periods
      WHERE company_id = 1
        AND DATE '2026-12-31' BETWEEN start_date AND end_date
      LIMIT 1
  )
ORDER BY CASE account_type WHEN 'REVENUE' THEN 1 ELSE 2 END, account_code;
```

**Ringkasan pendapatan, beban, dan laba bersih per cabang:**

```sql
SELECT COALESCE(outlet_name, 'Konsolidasi') AS outlet_name,
       SUM(CASE WHEN account_type = 'REVENUE' THEN net_amount ELSE 0 END) AS total_pendapatan,
       SUM(CASE WHEN account_type = 'EXPENSE' THEN net_amount ELSE 0 END) AS total_beban,
       SUM(CASE WHEN account_type = 'REVENUE' THEN net_amount ELSE -net_amount END) AS laba_bersih
FROM accounting.v_income_statement
WHERE company_id = 1
  AND period_id = (
      SELECT id
      FROM accounting.accounting_periods
      WHERE company_id = 1
        AND DATE '2026-12-31' BETWEEN start_date AND end_date
      LIMIT 1
  )
GROUP BY COALESCE(outlet_name, 'Konsolidasi')
ORDER BY outlet_name;
```

### 6.4 `accounting.v_balance_sheet` — Neraca

Kolom: `company_id`, `company_name`, `period_id`, `account_id`, `account_code`, `account_name`, `account_type`, `account_subtype`, `normal_balance`, `balance_amount` (hanya `ASSET`, `LIABILITY`, `EQUITY`).

**Rincian neraca satu periode perusahaan:**

```sql
SELECT account_type, account_code, account_name, account_subtype, balance_amount
FROM accounting.v_balance_sheet
WHERE company_id = 1
  AND period_id = (
      SELECT id
      FROM accounting.accounting_periods
      WHERE company_id = 1
        AND DATE '2026-12-31' BETWEEN start_date AND end_date
      LIMIT 1
  )
ORDER BY CASE account_type
             WHEN 'ASSET' THEN 1
             WHEN 'LIABILITY' THEN 2
             ELSE 3
         END, account_code;
```

**Cek persamaan akuntansi (sebelum jurnal penutup):**

```sql
SELECT SUM(CASE WHEN account_type = 'ASSET' THEN balance_amount ELSE 0 END) AS total_aset,
       SUM(CASE WHEN account_type = 'LIABILITY' THEN balance_amount ELSE 0 END) AS total_liabilitas,
       SUM(CASE WHEN account_type = 'EQUITY' THEN balance_amount ELSE 0 END) AS total_ekuitas
FROM accounting.v_balance_sheet
WHERE company_id = 1
  AND period_id = (
      SELECT id
      FROM accounting.accounting_periods
      WHERE company_id = 1
        AND DATE '2026-12-31' BETWEEN start_date AND end_date
      LIMIT 1
  );
```

Selama belum ada jurnal penutup (`CLOSING`), laba periode berjalan masih berada pada akun `REVENUE`/`EXPENSE` (lihat `v_income_statement`), sehingga identitas neraca berbentuk `total_aset = total_liabilitas + total_ekuitas + laba_bersih_periode_berjalan`.

---

## 7. Kontrak API dan Matriks RBAC

### 7.1 Endpoint Baru

| Metode | Path | Permission | Ringkasan Respons |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/purchasing/bills/:id/payments` | `purchasing:bill_payment:create` | `{ success, message, data: VendorBillPaymentRow }`; mencatat pembayaran + jurnal `VENDOR_BILL_PAYMENT` atomik. |
| `POST` | `/api/v1/purchasing/bills/:id/payments/:payment_id/void` | `purchasing:bill_payment:void` | `{ success, message, data: VendorBillPaymentRow }`; status `VOIDED` + `REVERSAL` jurnal + pemulihan `paid_amount`. Body: `{ "void_reason": "..." }` atau `{ "reason": "..." }`. |
| `GET` | `/api/v1/purchasing/bills/:id/payments` | `purchasing:bill:read` | `{ success, message, data: VendorBillPaymentRow[] }` riwayat pembayaran faktur. |
| `GET` | `/api/v1/accounting/journals/by-source?source_document_type=...&source_document_id=...` | `accounting:journal:read` | `{ success, message, data: JournalEntry[] }` termasuk jurnal `REVERSAL`; `403` untuk role selain Super Admin/Finance. |

### 7.2 Matriks RBAC

| Izin | `SUPER_ADMIN` | `FINANCE_MGR` / `FINANCE` | `PROCUREMENT_MGR` | `INVENTORY_MGR` / `APOTEKER` | `BRANCH_MGR` |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `accounting:journal:read` | ✅ | ✅ | ❌ | ❌ | ❌ |
| `purchasing:bill_payment:create` | ✅ | ✅ | ❌ | ❌ | ❌ |
| `purchasing:bill_payment:void` | ✅ | ✅ | ❌ | ❌ | ❌ |
| `purchasing:bill:read` | ✅ | ✅ | ✅ | ✅ | ✅ (sesuai scope) |

**Frontend:** panel `<JournalEntriesPanel documentType="..." documentId="..." />` dibungkus `<PermissionGuard permission="accounting:journal:read">` dan dipasang di modal detail:

* `GoodsReceiptsPage.tsx` (`GOODS_RECEIPT`)
* `VendorBillsPage.tsx` (`VENDOR_BILL`)
* `DebitNotesPage.tsx` (`DEBIT_NOTE`)
* `DeliveryShipmentsPage.tsx` (`SHIPMENT`)
* `StockWriteOffsPage.tsx` (`STOCK_WRITE_OFF`)
* `InventoryTransfersPage.tsx` (`STOCK_TRANSFER`)
* `LineageSwimlaneGraph.tsx` (panel kartu dokumen terpilih + ringkasan `journal_entries` dari `GET /api/v1/supply-chain/lineage`)

Panel menampilkan nomor jurnal (`JE-...`), jenis (`Otomatis`/`Pembalik`/`Manual`), status `Tercatat`, badge `Telah Dibalik` bila `is_reversed`, serta tabel **Kode Akun | Nama Akun | Cabang | Debit | Kredit** dengan footer total seimbang. Tidak ada underscore, UUID mentah, atau JSON mentah di UI.

### 7.3 Enrichment Supply Chain Lineage

`GET /api/v1/supply-chain/lineage` menambahkan field top-level `journal_entries[]` berisi ringkasan (`id`, `journal_number`, `entry_type`, `event_type`, `source_document_type`, `source_document_id`, `source_document_number`, `linked_document_id`, `total_debit_amount`, `is_reversed`, `status`, `posting_date`) **hanya jika** pengguna memiliki izin `accounting:journal:read`. Untuk pembayaran faktur, simpul faktur memperoleh ringkasan jurnal lewat `linked_document_id` yang di-resolve dari `purchasing.vendor_bill_payments.vendor_bill_id`; untuk nota debit lewat `purchasing.debit_notes.vendor_bill_id`.

---

## 8. Operasional, Penanganan Gagal, dan Jejak Audit

| Kondisi | Perilaku Sistem |
| :--- | :--- |
| `mapping_key` tidak ada / akun nonaktif / bukan akun posting | `ErrMappingNotFound` → HTTP `422`, transaksi operasional di-rollback penuh. |
| Tanggal posting di periode `CLOSED` atau tahun buku `CLOSED` | `ErrPeriodClosed` → HTTP `422`, transaksi operasional di-rollback penuh. |
| Jurnal tidak seimbang / baris tidak valid | `ErrUnbalanced` / `ErrInvalidInput` → HTTP `400`, transaksi di-rollback. |
| Dokumen yang sama diposting ulang | Idempotensi mengembalikan jurnal existing; tidak terbentuk jurnal ganda. |
| Pembayaran melebihi sisa tagihan | Ditolak `ErrInvalidInput` (`400`), tidak ada perubahan faktur maupun jurnal. |
| Void tanpa alasan / void pembayaran `VOIDED` | Ditolak `ErrInvalidInput` (`400`) / `ErrInvalidState` (`422`). |
| Upaya double reversal | Unique index + `is_reversed` mencegah; error `ErrAlreadyReversed` (`422`). |
| Laporan keuangan | Kueri keempat view hanya membaca `je.status = 'POSTED'`, sehingga draf tidak pernah memengaruhi laporan. |

**Audit:** setiap posting jurnal menulis `accounting.accounting_audit_logs` (`POSTED`/`REVERSED` dengan snapshot nomor jurnal, tanggal, total, alasan), sedangkan mutasi pembayaran faktur menulis `logs.purchasing_audit_logs` (`PAYMENT_RECORDED`/`PAYMENT_VOIDED`) dengan pemetaan label human-readable di halaman `/purchasing/audit-logs` dan `/purchasing/bills`.

---

## 9. Perbaikan Final Akuntansi Ongkos Kirim, Faktur Ekspedisi & PPN Nota Debit (Des 2026)

Migrasi `20261226120000_sprint_3_accounting_freight_bills` menambahkan `purchasing.vendor_bills.bill_type` (`GOODS`/`FREIGHT`, default `GOODS`, `purchase_order_id` nullable hanya untuk `FREIGHT`) dan tabel klaim `purchasing.vendor_bill_shipments` (`shipment_id`, `accrued_amount`, `billed_amount`, `is_active`, unique parsial satu klaim aktif per surat jalan). Seeder `accounting_sprint_3_seed.sql` menambahkan akun `5400 Beban Ongkos Kirim & Selisih` dan mapping global `FREIGHT_EXPENSE → 5400` secara idempoten.

### 9.1 Pemisahan Ongkos Kirim Faktur Barang (`GOODS`)

Sisa akrual `2110` per surat jalan dihitung dari total kredit `FREIGHT_ALLOCATE` berstatus `POSTED` (setelah dikurangi pembalik) dikurangi klaim aktif faktur non-`CANCELLED`, dikunci di dalam `DBTX`. Aturan pembagian ongkos kirim faktur `GOODS`:

| Kondisi sisa akrual `2110` | Debit `2110` | Debit/Kredit `5400` | Klaim `vendor_bill_shipments` |
| :--- | :--- | :--- | :--- |
| Sama dengan ongkos kirim faktur | seluruh ongkos kirim | 0 | dibuat (`accrued_amount` = sisa, `billed_amount` = ongkos kirim) |
| Berbeda dari ongkos kirim faktur | seluruh sisa akrual | selisih `shipping - remaining` (debit bila positif, kredit bila negatif) | dibuat |
| Tidak ada sisa akrual (`0`) | 0 | seluruh ongkos kirim (debit) | dilewati |
| Ongkos kirim 0 | 0 | 0 | dilewati (perilaku lama) |

Subtotal tetap mendebit `2100`, PPN mendebit `1300`, dan total mengkredit `2000`. Klaim aktif mencegah surat jalan ditagihkan ulang melalui faktur `FREIGHT`.

### 9.2 Faktur Ekspedisi Mandiri (`FREIGHT`)

Faktur ekspedisi menggunakan `bill_type = 'FREIGHT'` tanpa PO dan memilih satu atau lebih surat jalan (`shipment_ids`) berarmada `EXTERNAL` yang belum diklaim. Validasi menolak `422`: armada `INTERNAL`, surat jalan sudah ditagih/diklaim faktur `GOODS`, atau lintas PT pembayar. Vendor ekspedisi wajib dipilih; PPN opsional (`>= 0`) tanpa tarif tetap. Jurnal:

```mermaid
flowchart LR
  A["Total akrual 2110 surat jalan terpilih"] --> B["Debit 2110 sebesar total_accrued"]
  C["Subtotal faktur - total_accrued"] --> D{"Selisih?"}
  D -->|positif| E["Debit 5400"]
  D -->|negatif| F["Kredit 5400"]
  G["PPN masukan > 0"] --> H["Debit 1300"]
  I["Subtotal + PPN"] --> J["Kredit 2000 (Utang Usaha)"]
```

Nilai `billed_amount` tiap surat jalan dialokasikan proporsional terhadap akrualnya (surat jalan terakhir menyerap selisih pembulatan). Biaya kirim terkait ditautkan ke faktur (`vendor_bill_id`, `payment_status = 'INCLUDED_IN_BILL'`).

### 9.3 Pembatalan Faktur (`POST /purchasing/bills/:id/cancel`)

Pembatalan wajib beralasan (izin `purchasing:bill:create`), mengunci faktur, menolak faktur yang sudah dibayar/dikreditkan, lalu dalam satu transaksi: membalik jurnal melalui `FindEntryBySource(... VENDOR_BILL_POST)` + `ReverseJournal` bertanggal hari ini, menonaktifkan klaim surat jalan (`is_active = false`), melepas tautan biaya kirim, mengubah `payment_status = 'CANCELLED'`, dan menulis audit `VENDOR_BILL`/`CANCELLED`. Surat jalan dapat ditagihkan kembali setelah pembatalan. Daftar faktur mempertahankan resolusi cabang dari klaim surat jalan (termasuk klaim nonaktif) agar faktur batal tetap tampil pada cabang asal.

### 9.4 PPN Proporsional Nota Debit Otomatis & Write-Off

`FinancialDebitNoteInput.TaxAmount` disimpan pada `purchasing.debit_notes` (`tax_amount`, `total_amount = subtotal + tax`). Jurnal `DEBIT_NOTE_ISSUE` mendebit `2000` sebesar total, mengkredit `2100` sebesar subtotal barang ditolak, dan mengkredit `1300` sebesar PPN. Saat `ApproveWriteOff` membuat nota debit otomatis dari musnah-di-tempat, PPN dihitung proporsional (`tax_faktur × subtotal_DN / subtotal_faktur`) hanya jika faktur pemasok memiliki PPN, dibatasi sisa PPN faktur serta selisih nilai faktur tersisa, dan nilai sisa faktur memperhitungkan seluruh nota debit non-`CANCELLED`.

### 9.5 Verifikasi

- Integration test Go: `TestGoodsVendorBillShippingUsesFreightAccrualAndClaims`, `TestFreightVendorBillMultiShipmentCancelAndRebill`, `TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote` (faktur PPN 55.000 → DN pajak 16.500/total 166.500), `TestGoodsReceiptAutoJournal...` — PASS.
- Live HTTP `[UJI-ACC-FIX]`: GOODS split `2100`/`2110`/`5400`, klaim + tolak `FREIGHT` ganda `422`, `FREIGHT` multi-surat jalan dengan PPN + pembayaran `PAID`, pembatalan + reversal + rilis klaim + terbit ulang, tolak armada `INTERNAL` `422`, auto DN PPN proporsional, RBAC `INVENTORY_MGR` `403`, lineage `SHIPMENT → VENDOR_BILL` (`BILLING`), serta keempat view akuntansi seimbang.
- UI Playwright live: badge `Belum Ditagih`/`Sudah Ditagih`, tautan `BILL-...`, `Armada Internal`, tombol **Buat Faktur Ekspedisi** + prefill, modal `GOODS`/`FREIGHT` dengan pratinjau akrual/selisih/PPN/total, detail faktur ekspedisi (tabel surat jalan, pembayaran, jurnal), dan konfirmasi pembatalan — PASS tanpa error konsol/HTTP 500.
