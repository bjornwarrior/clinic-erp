# PRD-018: Finalisasi Sprint 3 — Fondasi Penjurnalan (`accounting`), Pembayaran Faktur Vendor, Integrasi Rantai Pasok & *Database Views*

> **Status:** Draft untuk Eksekusi Finalisasi Sprint 3
>
> **Modul Terdampak:** `master`, `accounting` (baru), `purchasing`, `inventory`, `delivery`, `waste`, `supplychain`
>
> **Prinsip Utama:** *Write-First Double-Entry Bookkeeping* — fokus pada pencatatan jurnal atomik di database, penayangan panel jurnal pada detail dokumen referensi (khusus `FINANCE` & `SUPER_ADMIN`), fitur pelunasan faktur vendor di `/purchasing/bills`, serta *PostgreSQL VIEW* untuk pelaporan dasar tanpa membangun UI modul akuntansi penuh di Sprint 3.

## 1. Latar Belakang & Tujuan

Seluruh siklus operasional rantai pasok **Glory Clinic ERP** (Permintaan Barang, Meja Triage, Transfer Antar-Cabang/Item Transit, Pesanan Pembelian, Surat Jalan & Ongkos Kirim, Penerimaan Barang, Faktur Pemasok & *Three-Way Matching*, Nota Debit/Retur, Pemusnahan Stok/Limbah B3, serta siklus penuh unit fisik `DEVICE`) telah berjalan utuh.

Untuk menutup **Sprint 3** dengan fondasi finansial yang sahih sebelum memasuki Sprint 4 (`CRM` & `Appointments`), dibutuhkan:

1. **Skema `accounting` Berbasis *Append-Only Journal*:** Memanfaatkan `master.chart_of_accounts` yang sudah ada serta tabel `master.payment_methods`, `master.payment_gateways`, `master.banks`, dan `master.tax_rates`.
2. **Fitur Pembayaran Faktur Vendor (*Vendor Bill Payments*):** Melengkapi halaman `/purchasing/bills` dengan pencatatan pelunasan penuh maupun parsial (cicilan) agar status pembayaran (`UNPAID` → `PARTIALLY_PAID` → `PAID`) bergerak otomatis.
3. **Otomasi Penjurnalan (*Auto-Journaling*) Lintas Modul Sprint 3:** Setiap peristiwa bernilai finansial di `purchasing`, `delivery`, `inventory`, dan `waste` menulis `journal_entries` & `journal_entry_lines` secara atomik dalam satu transaksi database (`DBTX`).
4. **Visibilitas Jurnal Terbatas (RBAC):** Menampilkan tab/panel **Jurnal Akuntansi** pada modal detail masing-masing dokumen referensi (serta pada `Supply Chain Lineage`), **hanya dapat dilihat oleh peran `FINANCE_MGR` / `FINANCE` dan `SUPER_ADMIN`**.
5. **Pelaporan Berbasis Database `VIEW`:** Buku Besar (*General Ledger*), Neraca Saldo (*Trial Balance*), Laba Rugi (*Income Statement*), dan Neraca (*Balance Sheet*) disediakan sebagai `VIEW` PostgreSQL yang *real-time* beserta dokumentasi cara pembacaannya.

## 2. Batasan Ruang Lingkup (*Scope & Non-Goals*)

### Masuk Ruang Lingkup (In-Scope Sprint 3 Finalisasi)

* Penyesuaian aditif pada `master.chart_of_accounts`.
* Pembuatan skema `accounting` (6 tabel inti + *seeder* COA dasar klinik & `account_mappings`).
* Service helper Go atomik: `ResolveAccount`, `PostJournal`, `ReverseJournal`.
* Fitur **Catat Pembayaran Faktur Vendor** (parsial/penuh, *void* pembayaran + *reversal* jurnal) di `/purchasing/bills`.
* Integrasi *auto-journaling* pada: **GRN**, **Faktur Pemasok**, **Pembayaran Faktur**, **Nota Debit/Retur**, **Alokasi Ongkir (*Landed Cost*)**, **Pemusnahan Stok (`Write-Off`)**, dan **Transfer Antar-Cabang (`Item Transit`)**.
* Panel **Jurnal Akuntansi** (read-only) pada modal detail dokumen terkait, dilindungi RBAC `accounting:journal:read`.
* Pembaruan `/supply-chain/lineage` untuk menampilkan penanda/ringkasan jurnal bagi pengguna berwenang.
* Pembuatan 4 *PostgreSQL Views* untuk Buku Besar, Neraca Saldo, Laba Rugi, dan Neraca beserta dokumen panduan kueri SQL.

### Di Luar Ruang Lingkup (Out-of-Scope — Ditunda ke Fase Accounting Penuh)

* UI manajemen/input **Jurnal Manual** bebas.
* UI **Tutup Buku Bulanan/Tahunan** otomatis (di Sprint 3 periode disiapkan `OPEN` via migrasi/seeder).
* Engine **Penyusutan Aset Tetap (`DEVICE`)** bulanan otomatis.
* UI Laporan Keuangan (Laba Rugi, Neraca, Arus Kas, Buku Besar interaktif).
* Rekonsiliasi rekening koran bank otomatis.

## 3. Arsitektur Data & Migrasi Database

Mematuhi **Hybrid ID Strategy** proyek:

* Master (`master.*`, `fiscal_years`, `accounting_periods`, `account_mappings`) → **`INT GENERATED ALWAYS AS IDENTITY`**
* Transaksional (`journal_entries`, `journal_entry_lines`, `vendor_bill_payments`) → **`UUID`**
* Audit (`accounting_audit_logs`) → **`BIGINT GENERATED ALWAYS AS IDENTITY`**

### 3.1 Penyesuaian Aditif `master.chart_of_accounts`

```sql
ALTER TABLE master.chart_of_accounts
    ADD COLUMN IF NOT EXISTS normal_balance VARCHAR(10),
    ADD COLUMN IF NOT EXISTS account_subtype VARCHAR(40), -- CASH_BANK, INVENTORY, FIXED_ASSET, UNEARNED_REVENUE, COGS, dll.
    ADD COLUMN IF NOT EXISTS is_system_account BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE master.chart_of_accounts
SET normal_balance = CASE
    WHEN account_type IN ('ASSET', 'EXPENSE') THEN 'DEBIT'
    ELSE 'CREDIT'
END
WHERE normal_balance IS NULL;

ALTER TABLE master.chart_of_accounts
    ALTER COLUMN normal_balance SET NOT NULL,
    ADD CONSTRAINT chk_chart_of_accounts_normal_balance
        CHECK (normal_balance IN ('DEBIT', 'CREDIT'));
```

### 3.2 Skema `accounting` (6 Tabel Inti — DDL Lengkap)

```sql
CREATE SCHEMA IF NOT EXISTS accounting;

-- 1. Tahun Buku (per PT internal)
CREATE TABLE accounting.fiscal_years (
    id                INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id        INT NOT NULL REFERENCES master.companies(id),
    year_number       INT NOT NULL CHECK (year_number BETWEEN 2000 AND 2100),
    start_date        DATE NOT NULL,
    end_date          DATE NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'OPEN'
                      CHECK (status IN ('OPEN', 'CLOSED')),
    closed_at         TIMESTAMPTZ,
    closed_by_user_id UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_fiscal_years_date_range CHECK (end_date >= start_date),
    CONSTRAINT uq_fiscal_years_company_year UNIQUE (company_id, year_number),
    CONSTRAINT uq_fiscal_years_id_company UNIQUE (id, company_id)
);

-- 2. Periode Akuntansi Bulanan (penjaga posting_date)
CREATE TABLE accounting.accounting_periods (
    id                INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    fiscal_year_id    INT NOT NULL,
    company_id        INT NOT NULL REFERENCES master.companies(id),
    period_month      INT NOT NULL CHECK (period_month BETWEEN 1 AND 12),
    start_date        DATE NOT NULL,
    end_date          DATE NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'OPEN'
                      CHECK (status IN ('OPEN', 'SOFT_CLOSED', 'HARD_CLOSED')),
    closed_at         TIMESTAMPTZ,
    closed_by_user_id UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_accounting_periods_date_range CHECK (end_date >= start_date),
    CONSTRAINT uq_accounting_periods_year_month UNIQUE (fiscal_year_id, period_month),
    CONSTRAINT uq_accounting_periods_id_company UNIQUE (id, company_id),
    CONSTRAINT fk_accounting_periods_fiscal_year_company
        FOREIGN KEY (fiscal_year_id, company_id) REFERENCES accounting.fiscal_years(id, company_id)
);

-- 3. Peta Routing Event Operasional -> master.chart_of_accounts
CREATE TABLE accounting.account_mappings (
    id                  INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id          INT REFERENCES master.companies(id), -- NULL = default global semua PT
    mapping_key         VARCHAR(80) NOT NULL,                -- contoh: CASH_BANK, INVENTORY_ASSET, GRIR_CLEARING, AP_VENDOR, VAT_INPUT, MDR_EXPENSE
    item_type           VARCHAR(20)
                        CHECK (item_type IS NULL OR item_type IN ('PRODUCT', 'INGREDIENT', 'DEVICE', 'TREATMENT', 'PACKAGE')),
    device_type         VARCHAR(30),                         -- opsional: MEDICAL, POS, EDC, dll.
    payment_method_id   INT REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    tax_rate_id         INT REFERENCES master.tax_rates(id),
    account_id          INT NOT NULL REFERENCES master.chart_of_accounts(id),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ID master selalu >= 1 (IDENTITY), sehingga 0 aman mewakili NULL
CREATE UNIQUE INDEX uq_account_mappings_scope
ON accounting.account_mappings (
    COALESCE(company_id, 0),
    mapping_key,
    COALESCE(item_type, ''),
    COALESCE(device_type, ''),
    COALESCE(payment_method_id, 0),
    COALESCE(payment_gateway_id, 0),
    COALESCE(bank_id, 0),
    COALESCE(tax_rate_id, 0)
);

-- 4. Header Jurnal (1 kejadian akuntansi = 1 baris)
CREATE TABLE accounting.journal_entries (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id             INT NOT NULL REFERENCES master.companies(id),
    period_id              INT NOT NULL,
    journal_number         VARCHAR(50) NOT NULL,              -- format: JE-YYYYMM-XXXX
    transaction_date       DATE NOT NULL,                     -- tanggal dokumen sumber
    posting_date           DATE NOT NULL,                     -- tanggal masuk periode buku
    entry_type             VARCHAR(25) NOT NULL DEFAULT 'AUTO'
                           CHECK (entry_type IN ('AUTO', 'MANUAL', 'REVERSAL', 'OPENING_BALANCE', 'CLOSING')),
    status                 VARCHAR(15) NOT NULL DEFAULT 'DRAFT'
                           CHECK (status IN ('DRAFT', 'POSTED')),
    is_reversed            BOOLEAN NOT NULL DEFAULT FALSE,
    reversal_of_entry_id   UUID REFERENCES accounting.journal_entries(id),
    reversal_reason        TEXT,
    source_module          VARCHAR(30) NOT NULL
                           CHECK (source_module IN ('PURCHASING', 'INVENTORY', 'DELIVERY', 'WASTE', 'CRM', 'POS', 'MANUAL')),
    source_document_type   VARCHAR(50),                       -- GOODS_RECEIPT, VENDOR_BILL, INVOICE, dll.
    source_document_id     UUID,
    source_document_number VARCHAR(60),
    event_type             VARCHAR(50) NOT NULL DEFAULT 'POST',
    currency_code          VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate          NUMERIC(18,6) NOT NULL DEFAULT 1 CHECK (exchange_rate > 0),
    total_debit_amount     NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_debit_amount >= 0),
    total_credit_amount    NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (total_credit_amount >= 0),
    description            TEXT NOT NULL,
    posted_at              TIMESTAMPTZ,
    posted_by_user_id      UUID,
    created_by_user_id     UUID NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_journal_entries_company_number UNIQUE (company_id, journal_number),
    CONSTRAINT fk_journal_entries_period_company
        FOREIGN KEY (period_id, company_id) REFERENCES accounting.accounting_periods(id, company_id),
    CONSTRAINT chk_journal_entries_posted_balanced CHECK (
        status <> 'POSTED' OR (
            total_debit_amount > 0
            AND total_debit_amount = total_credit_amount
            AND posted_at IS NOT NULL
        )
    ),
    CONSTRAINT chk_journal_entries_reversal_link CHECK (
        (entry_type = 'REVERSAL' AND reversal_of_entry_id IS NOT NULL)
        OR (entry_type <> 'REVERSAL' AND reversal_of_entry_id IS NULL)
    )
);

-- Guardrail idempotency (anti double-journaling event otomatis)
CREATE UNIQUE INDEX uq_journal_entries_source_event
ON accounting.journal_entries (company_id, source_module, source_document_type, source_document_id, event_type)
WHERE source_document_id IS NOT NULL AND entry_type <> 'REVERSAL';

-- Guardrail anti double-reversal
CREATE UNIQUE INDEX uq_journal_entries_reversal_of
ON accounting.journal_entries (reversal_of_entry_id)
WHERE reversal_of_entry_id IS NOT NULL;

CREATE INDEX idx_journal_entries_company_posting_date
ON accounting.journal_entries (company_id, posting_date)
WHERE status = 'POSTED';

CREATE INDEX idx_journal_entries_source_doc
ON accounting.journal_entries (source_document_type, source_document_id)
WHERE source_document_id IS NOT NULL;

-- 5. Detail Jurnal (rincian Debit / Kredit per akun)
CREATE TABLE accounting.journal_entry_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    journal_entry_id    UUID NOT NULL REFERENCES accounting.journal_entries(id) ON DELETE RESTRICT,
    line_number         INT NOT NULL CHECK (line_number >= 1),
    account_id          INT NOT NULL REFERENCES master.chart_of_accounts(id),
    outlet_id           INT REFERENCES master.outlets(id),
    debit_amount        NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (debit_amount >= 0),
    credit_amount       NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (credit_amount >= 0),
    -- Dimensi operasional & keuangan opsional untuk rekonsiliasi
    vendor_id           INT REFERENCES master.vendors(id),
    device_id           INT REFERENCES master.devices(id),
    customer_account_id UUID,                                 -- FK menyusul saat Sprint 4 membuat customer_accounts
    payment_method_id   INT REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    tax_rate_id         INT REFERENCES master.tax_rates(id),
    reference_item_type VARCHAR(20),
    memo                TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_journal_entry_lines_order UNIQUE (journal_entry_id, line_number),
    CONSTRAINT chk_journal_entry_lines_one_sided CHECK (
        (debit_amount > 0 AND credit_amount = 0)
        OR (credit_amount > 0 AND debit_amount = 0)
    )
);

CREATE INDEX idx_journal_entry_lines_entry
ON accounting.journal_entry_lines (journal_entry_id);

CREATE INDEX idx_journal_entry_lines_account_outlet
ON accounting.journal_entry_lines (account_id, outlet_id);

-- 6. Jejak Audit Terpusat
CREATE TABLE accounting.accounting_audit_logs (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id      INT NOT NULL REFERENCES master.companies(id),
    entity_type     VARCHAR(40) NOT NULL, -- FISCAL_YEAR, ACCOUNTING_PERIOD, ACCOUNT_MAPPING, JOURNAL_ENTRY
    entity_id       VARCHAR(64) NOT NULL,
    document_number VARCHAR(60),
    action          VARCHAR(30) NOT NULL, -- CREATED, POSTED, REVERSED, UPDATED, CLOSED
    actor_user_id   UUID,
    old_values      JSONB,
    new_values      JSONB,
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_accounting_audit_logs_entity
ON accounting.accounting_audit_logs (entity_type, entity_id);
```

### 3.3 Tabel Pembayaran Faktur Vendor (`purchasing.vendor_bill_payments`)

```sql
CREATE TABLE purchasing.vendor_bill_payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_number      VARCHAR(50) NOT NULL UNIQUE,      -- BP-YYYYMM-XXXX
    vendor_bill_id      UUID NOT NULL REFERENCES purchasing.vendor_bills(id),
    company_id          INT NOT NULL REFERENCES master.companies(id),
    outlet_id           INT REFERENCES master.outlets(id),
    vendor_id           INT NOT NULL REFERENCES master.vendors(id),
    payment_date        DATE NOT NULL,
    amount              NUMERIC(18,4) NOT NULL CHECK (amount > 0),
    payment_method_id   INT NOT NULL REFERENCES master.payment_methods(id),
    payment_gateway_id  INT REFERENCES master.payment_gateways(id),
    bank_id             INT REFERENCES master.banks(id),
    reference_number    VARCHAR(100),                     -- no. transfer / cek / giro
    notes               TEXT,
    status              VARCHAR(20) NOT NULL DEFAULT 'POSTED'
                        CHECK (status IN ('POSTED', 'VOIDED')),
    void_reason         TEXT,
    voided_at           TIMESTAMPTZ,
    voided_by_user_id   UUID,
    created_by_user_id  UUID NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

> **Sinkronisasi Faktur:** Tambahkan kolom aditif `paid_amount NUMERIC(18,4) NOT NULL DEFAULT 0` pada `purchasing.vendor_bills` (jika belum ada). Sisa utang dihitung sebagai `total_amount - credited_amount - paid_amount`.

## 4. Matriks Aturan *Auto-Journaling* & Pola Implementasi Go

Setiap kejadian dijalankan di dalam transaksi `DBTX` yang sama dengan dokumen operasionalnya. Jika `mapping_key` tidak ditemukan atau periode `posting_date` tidak `OPEN`, seluruh transaksi wajib di-*rollback*.

| Modul | Dokumen / Aksi | `event_type` | Baris **Debit** (`mapping_key`) | Baris **Kredit** (`mapping_key`) | Catatan Penting |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **`purchasing`** | **PO** (*Purchase Order*) | *(Tidak dijurnal)* | — | — | PO adalah komitmen pemesanan, belum memindahkan aset maupun utang secara akuntansi (dicatat hanya saat GRN). |
| **`purchasing`** | **GRN Diposting** (`PRODUCT` / `INGREDIENT`) | `GRN_POST` | `INVENTORY_ASSET` (`item_type`) | `GRIR_CLEARING` | Nilai sebesar `quantity_accepted × base_unit_cost` (net setelah diskon PO). |
| **`purchasing`** | **GRN Diposting** (`DEVICE`) | `GRN_POST` | `FIXED_ASSET_DEVICE` (`device_type`) | `GRIR_CLEARING` | Memisahkan aset tetap alat medis/POS dari stok dagang. |
| **`purchasing`** | **Faktur Pemasok Dicatat / Disahkan** | `VENDOR_BILL_POST` | `GRIR_CLEARING` + `VAT_INPUT` (`tax_rate_id`) | `AP_VENDOR` | Mengenolkan akun jembatan `GR/IR` dan mengakui utang usaha resmi. |
| **`purchasing`** | **Pembayaran Faktur Vendor** | `VENDOR_BILL_PAYMENT` | `AP_VENDOR` | `CASH_BANK` (`payment_method_id` / `bank_id`) | Mendukung pembayaran parsial maupun penuh. |
| **`purchasing`** | **Void Pembayaran Faktur** | `REVERSAL` | `CASH_BANK` | `AP_VENDOR` | Jurnal pembalik otomatis (`reversal_of_entry_id`) & mengembalikan sisa utang faktur. |
| **`purchasing`** | **Nota Debit / Retur Terbit** | `DEBIT_NOTE_ISSUE` | Retur stok aktif: `AP_VENDOR` (bila ada faktur) / `GRIR_CLEARING`; QC-rejected: `AP_VENDOR` | Retur stok aktif: `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE`; QC-rejected: `GRIR_CLEARING` + `VAT_INPUT` | Memotong utang seiring aset berkurang; barang ditolak QC yang tidak pernah masuk stok mengkredit `GR/IR` (2100), bukan persediaan. Wajib faktur penuh + saldo debit GR/IR cukup. |
| **`delivery`** | **Alokasi Ongkos Kirim (*Landed Cost*)** | `FREIGHT_ALLOCATE` | `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE` | `FREIGHT_ACCRUAL` | Menambah nilai aset persediaan/perangkat sesuai nominal yang dialokasikan ke HPP. |
| **`waste`** | **Pemusnahan Stok (`Write-Off`) Disetujui** | `WRITE_OFF_APPROVE` | `WRITE_OFF_EXPENSE` | `INVENTORY_ASSET` / `FIXED_ASSET_DEVICE` | Hanya dijalankan bila `deducts_inventory = true` (atau nilai kerugian diakui). |
| **`inventory`** | **Item Transit / Transfer Antar-Cabang** (`COMPLETED`) | `STOCK_TRANSFER_COMPLETE` | `INVENTORY_ASSET` *(outlet tujuan)* | `INVENTORY_ASSET` *(outlet asal)* | Nilai total aset per PT tetap nol secara konsolidasi, namun **saldo persediaan per cabang (`outlet_id`)** berpindah akurat. |

### 4.1 Contoh Pola Kode Go: Jurnal Multi-Baris (`resolveAccount` + `PostJournal`)

1 kali panggilan `resolveAccount` mengembalikan **1 akun pemenang (`LIMIT 1`)** untuk 1 baris komponen. Untuk transaksi yang menyentuh banyak akun (seperti faktur jasa servis dengan PPN & potongan PPh 23), panggil `resolveAccount` per komponen lalu serahkan seluruh `lines` ke `PostJournal`:

```go
lines := []JournalLineInput{}

// 1. Komponen biaya jasa servis
expenseAccID := resolveAccount(ctx, dbtx, MappingFilter{
    CompanyID:  bill.CompanyID,
    MappingKey: "DEVICE_MAINTENANCE_EXPENSE",
    DeviceType: "MEDICAL",
})
lines = append(lines, DebitLine(expenseAccID, bill.SubtotalAmount)) // Rp10.000.000

// 2. Jika ada PPN, panggil resolveAccount lagi
if bill.VATAmount.GreaterThan(decimal.Zero) {
    vatAccID := resolveAccount(ctx, dbtx, MappingFilter{
        CompanyID:  bill.CompanyID,
        MappingKey: "VAT_INPUT",
        TaxRateID:  bill.VATTaxRateID,
    })
    lines = append(lines, DebitLine(vatAccID, bill.VATAmount)) // Rp1.100.000
}

// 3. Jika ada potongan PPh 23, panggil resolveAccount lagi
if bill.WHTAmount.GreaterThan(decimal.Zero) {
    whtAccID := resolveAccount(ctx, dbtx, MappingFilter{
        CompanyID:  bill.CompanyID,
        MappingKey: "WHT_PAYABLE",
        TaxRateID:  bill.WHTTaxRateID,
    })
    lines = append(lines, CreditLine(whtAccID, bill.WHTAmount)) // Rp200.000
}

// 4. Lawannya: total bersih yang wajib dibayar ke vendor
apAccID := resolveAccount(ctx, dbtx, MappingFilter{
    CompanyID:  bill.CompanyID,
    MappingKey: "AP_VENDOR",
})
lines = append(lines, CreditLine(apAccID, bill.NetPayableAmount)) // Rp10.900.000

// Baru simpan 1 header + 4 baris secara atomik
accountingService.PostJournal(ctx, dbtx, PostJournalInput{
    CompanyID: bill.CompanyID,
    Lines:     lines,
    // ... metadata source_module, source_document_id, dll.
})
```

## 5. Fitur Pembayaran Faktur Vendor (`/purchasing/bills`)

1. **Tampilan Daftar Faktur:**
   * Tambahkan kolom **Dibayar** (`paid_amount`), **Sisa Tagihan** (`total_amount - credited_amount - paid_amount`), serta KPI ringkasan *Total Utang Berjalan* dan *Total Dibayar Bulan Ini*.
2. **Modal Detail Faktur:**
   * Menampilkan panel **Riwayat Pembayaran** (`BP-YYYYMM-XXXX`, tanggal bayar, metode pembayaran, bank/gateway, nominal, nomor referensi, status `Tercatat` / `Dibatalkan`).
   * Tombol **"Catat Pembayaran"** (aktif selama `sisa_tagihan > 0` dan `payment_status !== 'CANCELLED'`).
   * Tombol **"Batalkan (Void)"** pada baris pembayaran aktif (menggunakan `ConfirmActionModal` dengan alasan wajib, memicu *reversal* jurnal).
3. **Modal Catat Pembayaran:**
   * Input: Tanggal Bayar, Nominal (default = sisa tagihan, tidak boleh melebihi sisa tagihan), Metode Pembayaran (`master.payment_methods`), Bank (`master.banks`, opsional), Gateway/EDC (`master.payment_gateways`, opsional), Nomor Referensi, Catatan.
   * Toast sukses `2500ms`: status faktur otomatis berubah (`PARTIALLY_PAID` / `PAID`).

## 6. Keamanan & RBAC Penayangan Jurnal

| Izin (Permission) | `SUPER_ADMIN` | `FINANCE_MGR` / `FINANCE` | `PROCUREMENT_MGR` | `INVENTORY_MGR` / `APOTEKER` | `BRANCH_MGR` |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `accounting:journal:read` | ✅ | ✅ | ❌ | ❌ | ❌ |
| `purchasing:bill_payment:create` | ✅ | ✅ | ❌ | ❌ | ❌ |
| `purchasing:bill_payment:void` | ✅ | ✅ | ❌ | ❌ | ❌ |

* **Backend Enforcement:** Endpoint `GET /api/v1/accounting/journals/by-source?source_document_type=...&source_document_id=...` wajib dilindungi middleware `accounting:journal:read` (mengembalikan HTTP `403` untuk role selain Super Admin dan Finance).
* **Frontend Enforcement:** Komponen reusable **`<JournalEntriesPanel documentType="..." documentId="..." />`** dibungkus `<PermissionGuard permission="accounting:journal:read">` dan dipasang di modal detail:
  * Penerimaan Barang (`GoodsReceiptsPage.tsx`)
  * Faktur Pemasok (`VendorBillsPage.tsx`)
  * Nota Debit / Retur (`DebitNotesPage.tsx`)
  * Pengiriman / Alokasi Ongkir (`DeliveryShipmentsPage.tsx`)
  * Pemusnahan Stok (`WriteOffsPage.tsx`)
  * Transfer Antar-Cabang (`InventoryTransfersPage.tsx`)
* **UI Bahasa Indonesia Baku:** Menampilkan Nomor Jurnal (`JE-...`), Tanggal Posting, Jenis (`Otomatis`/`Pembalik`), status `Tercatat` (+ badge `Telah Dibalik` bila `is_reversed = true`), serta tabel **Kode Akun | Nama Akun | Cabang | Debit | Kredit** dengan `<tfoot>` total seimbang. **0 underscore, 0 UUID mentah, 0 JSON mentah.**

## 7. Pembaruan Supply Chain Lineage (`/supply-chain/lineage`)

1. Pada payload `GET /api/v1/supply-chain/lineage`, jika pengguna memiliki izin `accounting:journal:read`, sertakan ringkasan `journal_entries[]` (nomor `JE-...`, `event_type`, `total_debit_amount`, `is_reversed`) yang terkait dengan simpul dokumen.
2. Pada panel detail kartu dokumen di `LineageSwimlaneGraph.tsx`, tampilkan komponen `<JournalEntriesPanel />` (hanya dirender bila pengguna memiliki izin `accounting:journal:read`).

## 8. Database `VIEW` untuk Pelaporan & Panduan Pembacaan

Buat migrasi untuk 4 PostgreSQL `VIEW` (tanpa duplikasi data):

1. **`accounting.v_general_ledger` (Buku Besar):** Daftar mutasi dari `journal_entry_lines` (`WHERE je.status = 'POSTED'`) dilengkapi *window function* `running_balance` berdasarkan `normal_balance`.
2. **`accounting.v_trial_balance` (Neraca Saldo):** `GROUP BY company_id, account_id` menghasilkan `total_debit`, `total_credit`, dan `ending_balance`.
3. **`accounting.v_income_statement` (Laba Rugi):** Agregasi akun bertipe `REVENUE` dan `EXPENSE` per `company_id`, `period_id`, dan `outlet_id`.
4. **`accounting.v_balance_sheet` (Neraca):** Agregasi akun bertipe `ASSET`, `LIABILITY`, dan `EQUITY` per `company_id` dan `period_id`.

### Dokumentasi Wajib

Sediakan berkas `docs/modules/accounting_write_path_and_views.md` yang berisi:

* Struktur pohon *seeder* awal `master.chart_of_accounts` dan `accounting.account_mappings`.
* Contoh kueri SQL siap pakai untuk membaca Buku Besar (beserta cara menghitung `opening_balance` sebelum rentang tanggal), Neraca Saldo, Laba Rugi per cabang, dan Neraca.
* Penjelasan diagram Mermaid.js alur penulisan jurnal otomatis dari seluruh modul Sprint 3.

## 9. Kontrak API Baru

| Metode | Path | Permission | Fungsi |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/purchasing/bills/:id/payments` | `purchasing:bill_payment:create` | Catat pembayaran faktur vendor (parsial/penuh) + `PostJournal` atomik |
| `POST` | `/api/v1/purchasing/bills/:id/payments/:payment_id/void` | `purchasing:bill_payment:void` | Batalkan pembayaran + `ReverseJournal` atomik |
| `GET` | `/api/v1/purchasing/bills/:id/payments` | `purchasing:bill:read` | Daftar riwayat pembayaran satu faktur |
| `GET` | `/api/v1/accounting/journals/by-source` | `accounting:journal:read` | Ambil seluruh jurnal (termasuk pembalik) berdasarkan `source_document_type` & `source_document_id` |

## 10. Kriteria Penerimaan & Gerbang Verifikasi

1. **Migrasi & Seeder:** Migrasi `up → down → up` berjalan bersih; `master.chart_of_accounts` memiliki akun dasar klinik dan `accounting.account_mappings` terisi default global.
2. **Integration Test Go (`internal/modules/accounting/...` & `purchasing/...`):**
   * `PostJournal` menolak jurnal tidak seimbang (`debit != credit`) dan menolak tanggal pada periode `CLOSED`.
   * *Idempotency* mencegah jurnal ganda pada dokumen & `event_type` yang sama.
   * *Auto-journaling* terbukti tercipta dan seimbang untuk GRN (`PRODUCT` & `DEVICE`), Faktur Pemasok, Pembayaran Faktur (parsial → penuh), Void Pembayaran (`REVERSAL`), Nota Debit/Retur, Alokasi Ongkir, Pemusnahan Stok, dan Item Transit.
   * `v_trial_balance` menghasilkan $\sum \text{total\_debit} = \sum \text{total\_credit}$.
   * Endpoint `/api/v1/accounting/journals/by-source` mengembalikan HTTP `403` untuk role non-Finance/non-Super Admin.
3. **Playwright E2E:**
   * Login sebagai `SUPER_ADMIN` / `FINANCE`: mencatat pembayaran parsial & penuh pada `/purchasing/bills`, memverifikasi status faktur berubah (`Dibayar Sebagian` → `Lunas`), membatalkan pembayaran, dan memverifikasi panel **Jurnal Akuntansi** tampil seimbang di detail dokumen.
   * Login sebagai role operasional (mis. `INVENTORY_MGR`): memastikan panel **Jurnal Akuntansi** tidak tampil.

---

## 11. Addendum Finalisasi (Des 2026) — Ongkos Kirim, Faktur Ekspedisi, PPN Nota Debit & Pembatalan Faktur

- **Migrasi & seed:** `20261226120000_sprint_3_accounting_freight_bills` (up/down/up bersih) menambah `purchasing.vendor_bills.bill_type` (`GOODS`/`FREIGHT`), `purchase_order_id` nullable khusus `FREIGHT`, dan `purchasing.vendor_bill_shipments` (klaim surat jalan unik aktif); seeder idempoten menambah COA `5400 Beban Ongkos Kirim & Selisih` + mapping global `FREIGHT_EXPENSE → 5400`.
- **GOODS shipping split:** subtotal → Debit `2100`, PPN → Debit `1300`; ongkos kirim memakai sisa akrual `2110` (dikurangi klaim aktif) lebih dulu, selisih dibebankan/dikreditkan ke `5400`, tanpa sisa akrual → Debit `5400`. Faktur `GOODS` dengan ongkos kirim > 0 mengklaim surat jalan agar tidak ditagih ganda.
- **FREIGHT bill:** multi-surat jalan eksternal yang belum diklaim; menolak armada `INTERNAL`, klaim ganda, dan lintas PT (`422`); PPN opsional; jurnal Debit `2110` sebesar total akrual, selisih `subtotal - akrual` ke `5400`, PPN ke `1300`, Kredit `2000` sebesar total; alokasi nilai tagih proporsional; biaya kirim ditautkan (`INCLUDED_IN_BILL`).
- **Pembatalan faktur:** `POST /api/v1/purchasing/bills/:id/cancel` (alasan wajib, izin `purchasing:bill:create`) membalik jurnal `VENDOR_BILL_POST` bertanggal hari ini, merilis klaim surat jalan, melepas tautan biaya kirim, mengubah status `CANCELLED`, dan menulis audit; surat jalan dapat ditagihkan ulang.
- **Auto DN & write-off:** `FinancialDebitNoteInput.TaxAmount` disimpan (`tax_amount`, `total_amount = subtotal + pajak`); jurnal nota debit Debit `2000` total, Kredit `2100` subtotal, Kredit `1300` PPN; `ApproveWriteOff` menghitung PPN proporsional hanya bila faktur pemasok ber-PPN, dibatasi sisa PPN dan nilai faktur tersisa (memperhitungkan DN non-`CANCELLED`).
- **Delivery & lineage:** `GET /api/v1/delivery/shipments?unbilled_freight=true`, field `billing_status`/`billing_status_label`/`freight_bill_id`/`freight_bill_number`, badge + tautan faktur + `Armada Internal` + tombol **Buat Faktur Ekspedisi** (prefill `?create_freight_shipment_id=`), serta edge lineage `SHIPMENT → VENDOR_BILL` bertipe `BILLING`.
- **Verifikasi:** integration test `TestGoodsVendorBillShippingUsesFreightAccrualAndClaims`, `TestFreightVendorBillMultiShipmentCancelAndRebill`, `TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote` PASS; live HTTP/Playwright `[UJI-ACC-FIX]` PASS; gate `go build`/`go vet`/`go test -count=1 ./internal/modules/...`/`npx tsc -b`/`npm run -s build`/rebuild Docker PASS; keempat view akuntansi seimbang.