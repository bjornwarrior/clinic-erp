# PRD-017 — Modul Manajemen Limbah Medis B3 & Pemusnahan Stok (`waste`) + Penyempurnaan AJAX Faktur pada Retur Pembelian

| Atribut Dokumen | Keterangan |
| :--- | :--- |
| **Kode & Versi** | `PRD-017` · Versi 1.0 (Sprint 3.4 — Penutup Master PRD Sprint 3) |
| **Cakupan Skema** | `waste` (7 tabel baru), perluasan `master` (`products`, `ingredients`, `vendors`), serta fix `purchasing/returns` (AJAX Faktur Pemasok) |
| **Acuan Induk** | `PRD-013` (Master PRD Sprint 3), `PRD-014`, `PRD-015`, & `PRD-016` |
| **Ketergantungan Hulu** | `master` (PK `INT`), `inventory` (PK `UUID`), `purchasing` (PK `UUID`), `supplychain` (Lineage) |
| **Strategi Eksekusi** | 1 Paket Migrasi SQL Terpadu + Fix AJAX Faktur Retur + Backend/Frontend `waste` + Dokumentasi |

---

## 1. Ringkasan Eksekutif & Tujuan Bisnis

Dokumen ini menjadi tahap penutup siklus hidup persediaan rantai pasok **Glory Clinic ERP** (`inventory` → `purchasing` → `delivery` → `waste`) sekaligus menutup satu temuan UX pada form retur pembelian:

1. **Pemusnahan Stok Berjenjang (*Maker–Checker Stock Write-Off*):** Mengelola pemusnahan batch produk ritel maupun bahan baku farmasi/estetika yang rusak, terkontaminasi, atau kedaluwarsa (*expired*). Pengajuan dari cabang otomatis **mengunci Real ATP** (`inventory.stock_reservations`) agar lot bermasalah tidak terpakai oleh tindakan pasien maupun transfer antar-cabang, kemudian setelah disetujui Apoteker Penanggung Jawab / Head Office secara atomik memotong saldo batch, mengonsumsi lapisan valuasi HPP (`valuation_layers`), mencatat mutasi `WASTE`, menghitung nilai kerugian HPP, serta otomatis mencatat timbulan limbah farmasi ke TPS cabang.
2. **Buku Catatan TPS Limbah B3 Cabang & Kontrak Integrasi EMR:** Mencatat penimbangan dan penyimpanan sementara limbah medis B3 per cabang berdasarkan klasifikasi resmi KLHK (`A337-1` Infeksius & Benda Tajam, `A337-2` Farmasi Kedaluwarsa, `B104d` Kemasan/Vial Terkontaminasi) dengan pemantauan masa simpan maksimal TPS (peringatan mendekati jatuh tempo pengangkutan), serta menyediakan kontrak layanan internal Go (`RecordClinicalWaste`) yang siap dipanggil otomatis oleh modul EMR di Sprint 4.
3. **Manifest Pengangkutan B3 (Festronik KLHK):** Mengelola serah terima limbah B3 dari TPS cabang ke vendor transporter berizin (`master.vendors`), lengkap dengan nomor dokumen Festronik, *auto-fill* armada & nomor polisi pengangkut, saksi internal & pengemudi, unggah foto serah terima, serta unggah sertifikat pemusnahan akhir (*Certificate of Destruction*).
4. **Rekonsiliasi Vial / Kemasan Bekas Terkontaminasi (*Empty Vial Audit*):** Mengawasi akuntabilitas sediaan injeksi bernilai tinggi (*Botox*, *Dermal Filler*, *Skinbooster*) dengan menandai item wajib kembali kemasan (`requires_empty_container_return = true`) dan membandingkan jumlah unit terpakai vs jumlah vial kosong yang dikembalikan ke TPS.
5. **Koneksi ke Visualisasi Alur Dokumen (*Document Lineage Graph*):** Menambahkan node **`STOCK_WRITE_OFF` (`WOF-YYYYMM-XXXX`)** pada layanan `supplychain/lineage` sehingga riwayat suatu batch dapat ditelusuri utuh mulai dari `PO → GRN → Transfer → Pemusnahan Stok (WOF)`.
6. **Fix Tambahan (`purchasing/returns`):** Mengganti pemilihan **Faktur Pemasok (`vendor_bill_id`)** pada form buat Nota Debit & Retur (`/purchasing/returns`) menjadi komponen reusable **`DebouncedDocumentSelect` (AJAX debounce 300 ms)** yang memfilter faktur berdasarkan pemasok/GRN terkait serta menampilkan nomor faktur internal, nomor invoice vendor, status, dan sisa tagihan yang dapat dikreditkan.

---

## 2. Standar Arsitektur & Konvensi Wajib

Seluruh implementasi wajib mematuhi aturan baku proyek:

1. **Hybrid ID:**
   - Referensi ke `master.*` (`companies`, `outlets`, `users`, `products`, `ingredients`, `units`, `vendors`) bertipe **`INT`**.
   - Primary key seluruh dokumen operasional `waste.*` bertipe **`UUID`** (`DEFAULT gen_random_uuid()`).
   - Tabel audit `waste.waste_audit_logs` bertipe **`BIGINT GENERATED ALWAYS AS IDENTITY`**.
2. **Penamaan Lengkap Tanpa Singkatan:**
   - Gunakan nama lengkap tanpa singkatan pada tabel, kolom, dan file kode (`waste_categories`, `stock_write_offs`, `stock_write_off_items`, `clinical_waste_logs`, `waste_manifests`, `waste_manifest_items`, `empty_container_reconciliations`, `requires_empty_container_return`, `total_cost_of_goods_sold_loss`, `festronik_manifest_number`).
3. **Presisi Numerik & Kolom Generated:**
   - Seluruh kuantitas, berat (`weight_kilogram`), dan nilai kerugian HPP memakai **`NUMERIC(18,4)`** di PostgreSQL dan **`shopspring/decimal`** di Go.
   - Kolom *generated* (`available_quantity` pada `inventory.batch_stocks`) tidak pernah ditulis pada `INSERT`/`UPDATE`.
4. **Standar UI/UX (`DESIGN.md`):**
   - Bahasa Indonesia baku; **0 underscore (`_`)**, **0 UUID mentah**, dan **0 dump JSON** di antarmuka pengguna.
   - **4 KPI Summary Cards (`StatCard`)** sinkron dengan `activeOutletId` dan seluruh filter aktif, **grid filter 12-kolom (`lg:grid-cols-12`)** lengkap dengan `date_from`, `date_to`, dan `Reset Filter`, serta **sorting `ASC`/`DESC` server-side** pada seluruh kolom tabel.
   - Modal detail ringkas (`MetaList` tanpa kotak per atribut, total di `<tfoot>`, header/footer `sticky`), **`ConfirmActionModal`** untuk setiap aksi perubahan status krusial, dan **Global Toast Service** solid gaya Filament (`2500ms`).

---

## 3. Alur Kerja Terpadu & State Machine

### 3.1 Alur Pemusnahan Stok (*Stock Write-Off*) & Limbah B3

```mermaid
flowchart TD
    CAB["1. Staf Cabang / Apoteker\nAjukan Pemusnahan Stok (WOF-YYYYMM-XXXX)"] -->|Ajukan| LOCK["2. Sistem Otomatis Kunci Real ATP\n(inventory.stock_reservations · WRITE_OFF)"]
    LOCK --> APP{"3. Persetujuan Apoteker / HO"}
    APP -->|Ditolak| REL["Lepas Kunci Stok & Status REJECTED"]
    APP -->|Disetujui| EXEC["4. Eksekusi Atomik (DBTX):\n- Potong batch_stocks & product_stocks\n- Konsumsi FIFO valuation_layers\n- Tulis mutasi WASTE di stock_movements\n- Lepas reservasi & hitung Kerugian HPP"]
    EXEC --> TPS["5. Otomatis Catat Timbulan Limbah Farmasi\nke Buku TPS B3 Cabang (A337-2)"]
    EMR["Tindakan Medis EMR / Input TPS Manual\n(A337-1 Infeksius · B104d Vial Bekas)"] --> TPS
    TPS --> MAN["6. Manifest Pengangkutan B3 (Festronik)\nSerah Terima ke Transporter Berizin"]
    MAN --> CERT["7. Unggah Sertifikat Pemusnahan Akhir\n(Status: CERTIFIED_DESTROYED)"]
```

### 3.2 Siklus Status Dokumen `waste`

```mermaid
stateDiagram-v2
    state "Pemusnahan Stok (WOF)" as WOF {
        [*] --> WOF_DRAFT : Simpan Draf
        WOF_DRAFT --> WOF_SUBMITTED : Ajukan (Kunci Real ATP)
        WOF_SUBMITTED --> WOF_APPROVED : Setujui & Musnahkan (Potong Stok & HPP)
        WOF_SUBMITTED --> WOF_REJECTED : Tolak (Alasan Wajib + Lepas Kunci)
        WOF_DRAFT --> WOF_CANCELLED : Batalkan
    }

    state "Manifest Pengangkutan B3 (MNF)" as MNF {
        [*] --> MNF_DRAFT : Pilih Timbulan Limbah TPS
        MNF_DRAFT --> MNF_HANDED_OVER : Serah Terima ke Transporter (Festronik)
        MNF_HANDED_OVER --> MNF_CERTIFIED_DESTROYED : Unggah Sertifikat Pemusnahan
        MNF_DRAFT --> MNF_CANCELLED : Batalkan
    }
```

---

## 4. Rancangan Skema Database (`waste` + Perluasan `master`)

### 4.1 Entity-Relationship Diagram

```mermaid
erDiagram
    waste_categories ||--o{ clinical_waste_logs : "klasifikasi B3"
    waste_categories ||--o{ stock_write_off_items : "kategori limbah"
    stock_write_offs ||--o{ stock_write_off_items : "rincian batch dimusnahkan"
    stock_write_offs ||--o| clinical_waste_logs : "timbulan otomatis TPS"
    waste_manifests ||--o{ waste_manifest_items : "daftar timbulan diangkut"
    clinical_waste_logs ||--o| waste_manifest_items : "diangkut via manifest"
    master_outlets ||--o{ empty_container_reconciliations : "audit vial bekas cabang"
    master_vendors ||--o{ waste_manifests : "transporter berizin"
```

### 4.2 Script Migrasi SQL Lengkap (`up` Idempoten & Penamaan Penuh)

```sql
-- =============================================================================
-- MIGRASI SPRINT 3.4: MODUL LIMBAH MEDIS B3 & PEMUSNAHAN STOK (waste)
-- Standar: PostgreSQL 15+ | Hybrid ID (master=INT, tx=UUID, audit=BIGINT)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS waste;

-- -----------------------------------------------------------------------------
-- BAGIAN A: PERLUASAN MASTER DATA (VIAL KEMBALI & TRANSPORTER B3)
-- -----------------------------------------------------------------------------
ALTER TABLE master.products
    ADD COLUMN IF NOT EXISTS requires_empty_container_return BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);

ALTER TABLE master.ingredients
    ADD COLUMN IF NOT EXISTS requires_empty_container_return BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS default_waste_category_code VARCHAR(30);

ALTER TABLE master.vendors
    ADD COLUMN IF NOT EXISTS is_hazardous_waste_transporter BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS environmental_license_number VARCHAR(100);

-- -----------------------------------------------------------------------------
-- BAGIAN B: 7 TABEL UTAMA SKEMA WASTE
-- -----------------------------------------------------------------------------

-- 1. MASTER KLASIFIKASI LIMBAH MEDIS B3 (KLHK)
CREATE TABLE IF NOT EXISTS waste.waste_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category_code VARCHAR(30) NOT NULL UNIQUE,
    category_name VARCHAR(150) NOT NULL,
    hazard_classification VARCHAR(40) NOT NULL
        CHECK (hazard_classification IN ('INFECTIOUS', 'SHARPS', 'PHARMACEUTICAL', 'CONTAMINATED_PACKAGING', 'CHEMICAL', 'GENERAL_MEDICAL')),
    max_storage_days INT NOT NULL DEFAULT 90 CHECK (max_storage_days >= 1),
    default_unit_code VARCHAR(20) NOT NULL DEFAULT 'KG',
    handling_instructions TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. HEADER PEMUSNAHAN STOK (STOCK WRITE-OFF)
CREATE TABLE IF NOT EXISTS waste.stock_write_offs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    write_off_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),

    write_off_reason VARCHAR(40) NOT NULL
        CHECK (write_off_reason IN ('EXPIRED', 'DAMAGED_IN_STORAGE', 'CONTAMINATED', 'OPENED_VIAL_LEFTOVER', 'RECALLED_NON_RETURNABLE', 'OTHER')),
    reason_notes TEXT NOT NULL,
    evidence_photo_url TEXT,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED', 'CANCELLED')),
    total_cost_of_goods_sold_loss NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_cost_of_goods_sold_loss >= 0),
    total_estimated_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_estimated_weight_kilogram >= 0),

    requested_by_user_id INT NOT NULL REFERENCES master.users(id),
    submitted_at TIMESTAMPTZ,
    approved_by_user_id INT REFERENCES master.users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. DETAIL BATCH ITEM PEMUSNAHAN STOK
CREATE TABLE IF NOT EXISTS waste.stock_write_off_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_write_off_id UUID NOT NULL REFERENCES waste.stock_write_offs(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    batch_id UUID NOT NULL REFERENCES inventory.item_batches(id),

    waste_category_id UUID NOT NULL REFERENCES waste.waste_categories(id),
    quantity_written_off NUMERIC(18, 4) NOT NULL CHECK (quantity_written_off > 0),
    unit_cost_of_goods_sold NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost_of_goods_sold >= 0),
    total_cost_of_goods_sold_loss NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_cost_of_goods_sold_loss >= 0),
    estimated_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (estimated_weight_kilogram >= 0),
    stock_reservation_id UUID REFERENCES inventory.stock_reservations(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_stock_write_off_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 4. BUKU CATATAN TIMBULAN TPS LIMBAH B3 CABANG
CREATE TABLE IF NOT EXISTS waste.clinical_waste_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    waste_log_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    waste_category_id UUID NOT NULL REFERENCES waste.waste_categories(id),

    source_type VARCHAR(30) NOT NULL
        CHECK (source_type IN ('STOCK_WRITE_OFF', 'CLINICAL_TREATMENT', 'MANUAL_TPS_ENTRY', 'EMPTY_VIAL_COLLECTION')),
    source_document_id UUID,
    source_document_number VARCHAR(60),

    weight_kilogram NUMERIC(18, 4) NOT NULL CHECK (weight_kilogram > 0),
    container_count INT NOT NULL DEFAULT 1 CHECK (container_count >= 1),
    container_type VARCHAR(40) NOT NULL DEFAULT 'SAFETY_BOX'
        CHECK (container_type IN ('SAFETY_BOX', 'YELLOW_BIOHAZARD_BAG', 'BROWN_PHARMA_BAG', 'RIGID_DRUM', 'OTHER')),
    storage_location_code VARCHAR(60),

    generated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    storage_deadline_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(30) NOT NULL DEFAULT 'STORED_IN_TPS'
        CHECK (status IN ('STORED_IN_TPS', 'SCHEDULED_FOR_PICKUP', 'HANDED_OVER', 'CERTIFIED_DESTROYED')),

    recorded_by_user_id INT NOT NULL REFERENCES master.users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. MANIFEST PENGANGKUTAN LIMBAH B3 (FESTRONIK KLHK)
CREATE TABLE IF NOT EXISTS waste.waste_manifests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    manifest_number VARCHAR(50) NOT NULL UNIQUE,
    festronik_manifest_number VARCHAR(100),
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    transporter_vendor_id INT NOT NULL REFERENCES master.vendors(id),

    vehicle_plate_number VARCHAR(30) NOT NULL,
    driver_name VARCHAR(120) NOT NULL,
    driver_license_number VARCHAR(60),
    internal_witness_name VARCHAR(120) NOT NULL,

    pickup_scheduled_at TIMESTAMPTZ,
    handed_over_at TIMESTAMPTZ,
    total_weight_kilogram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_weight_kilogram >= 0),
    total_containers INT NOT NULL DEFAULT 0 CHECK (total_containers >= 0),

    handover_photo_url TEXT,
    destruction_certificate_number VARCHAR(100),
    destruction_certificate_url TEXT,
    certified_destroyed_at TIMESTAMPTZ,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'HANDED_OVER', 'CERTIFIED_DESTROYED', 'CANCELLED')),
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6. RINCIAN TIMBULAN TPS PADA MANIFEST PENGANGKUTAN
CREATE TABLE IF NOT EXISTS waste.waste_manifest_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    waste_manifest_id UUID NOT NULL REFERENCES waste.waste_manifests(id) ON DELETE CASCADE,
    clinical_waste_log_id UUID NOT NULL UNIQUE REFERENCES waste.clinical_waste_logs(id),
    weight_kilogram NUMERIC(18, 4) NOT NULL CHECK (weight_kilogram > 0),
    container_count INT NOT NULL DEFAULT 1 CHECK (container_count >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 7. REKONSILIASI VIAL / KEMASAN BEKAS INJEKSI CABANG
CREATE TABLE IF NOT EXISTS waste.empty_container_reconciliations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reconciliation_number VARCHAR(50) NOT NULL UNIQUE,
    company_id INT NOT NULL REFERENCES master.companies(id),
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    reconciliation_date DATE NOT NULL DEFAULT CURRENT_DATE,

    item_type VARCHAR(20) NOT NULL
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    expected_consumed_quantity NUMERIC(18, 4) NOT NULL CHECK (expected_consumed_quantity >= 0),
    returned_empty_quantity NUMERIC(18, 4) NOT NULL CHECK (returned_empty_quantity >= 0),
    variance_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0,
    discrepancy_notes TEXT,

    verified_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_empty_container_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 8. AUDIT LOG MODUL WASTE (BIGINT IDENTITY)
CREATE TABLE IF NOT EXISTS waste.waste_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    action VARCHAR(40) NOT NULL,
    actor_user_id INT REFERENCES master.users(id),
    actor_name VARCHAR(150),
    outlet_id INT REFERENCES master.outlets(id),
    reason TEXT,
    old_values JSONB,
    new_values JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- BAGIAN C: INDEKS PERFORMA & FILTER SERVER-SIDE
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_stock_write_offs_outlet_status ON waste.stock_write_offs(outlet_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_parent ON waste.stock_write_off_items(stock_write_off_id);
CREATE INDEX IF NOT EXISTS idx_stock_write_off_items_batch ON waste.stock_write_off_items(batch_id);
CREATE INDEX IF NOT EXISTS idx_clinical_waste_logs_outlet_status ON waste.clinical_waste_logs(outlet_id, status, storage_deadline_at ASC);
CREATE INDEX IF NOT EXISTS idx_waste_manifests_outlet_status ON waste.waste_manifests(outlet_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_empty_container_recon_outlet_date ON waste.empty_container_reconciliations(outlet_id, reconciliation_date DESC);
CREATE INDEX IF NOT EXISTS idx_waste_audit_logs_entity ON waste.waste_audit_logs(entity_type, entity_id, created_at DESC);
```

---

## 5. Integrasi Lintas Modul & Fix AJAX Faktur Pemasok

### 5.1 Eksekusi Atomik Persetujuan Pemusnahan Stok (`ApproveStockWriteOff`)
Dalam satu transaksi database (`DBTX`), saat Apoteker Penanggung Jawab atau Head Office menyetujui `WOF-YYYYMM-XXXX`:
1. Validasi status `SUBMITTED` dan kecukupan saldo fisik batch (`batch_stocks.quantity >= quantity_written_off`).
2. Lepas reservasi stok (`inventory.stock_reservations` terkait `stock_reservation_id` diubah menjadi `'FULFILLED'`/`'RELEASED'`) agar saldo terkunci dilepas tepat sebelum pemotongan fisik.
3. Potong `inventory.batch_stocks.quantity` dan `inventory.product_stocks.quantity` (tidak menyentuh kolom *generated* `available_quantity` maupun `initial_quantity`).
4. Konsumsi lapisan valuasi FIFO pada `inventory.valuation_layers` untuk memperoleh nilai `unit_cost_of_goods_sold` aktual dan menghitung `total_cost_of_goods_sold_loss`.
5. Tulis buku besar mutasi `inventory.stock_movements` (`movement_type = 'WASTE'`, `reference_type = 'STOCK_WRITE_OFF'`, `reference_id = write_off.id`) dan `stock_movement_details`.
6. Secara otomatis buat entri pada `waste.clinical_waste_logs` (`source_type = 'STOCK_WRITE_OFF'`, `source_document_id = write_off.id`, `source_document_number = write_off.write_off_number`) dengan `storage_deadline_at = NOW() + max_storage_days`.
7. Tulis `waste.waste_audit_logs` dengan metadata lengkap (`document_number`, `batch_number`, `item_name`, `item_code`).

### 5.2 Koneksi ke *Document Lineage Graph* (`supplychain/lineage`)
- Tambahkan jenis dokumen **`STOCK_WRITE_OFF` (*Pemusnahan Stok*)** pada endpoint `GET /api/v1/supply-chain/lineage` dan `GET /api/v1/supply-chain/lineage/search`.
- Hubungkan node `STOCK_WRITE_OFF` (`WOF-YYYYMM-XXXX`) ke hulu melalui `batch_id` $\rightarrow$ `GOODS_RECEIPT` (`GRN-...`) dan ke hilir menuju `WASTE_MANIFEST` (`MNF-...`) apabila timbulan TPS-nya sudah diangkut transporter B3.

### 5.3 Fix Tambahan: AJAX Search Faktur Pemasok pada `/purchasing/returns`
- **Backend (`GET /api/v1/purchasing/bills/search-for-return?q=...&vendor_id=...&goods_receipt_id=...`):**
  - Menyediakan pencarian faktur pemasok (`purchasing.vendor_bills`) berstatus pembayaran belum penuh (`payment_status != 'PAID'` dan `total_amount > credited_amount`) yang cocok dengan vendor/GRN terkait.
  - Mengembalikan `bill_id`, `vendor_bill_number` (`BILL-...`), `vendor_invoice_number` (nomor invoice fisik vendor), `vendor_name`, `purchase_order_number`, `bill_date`, `due_date`, `total_amount`, `credited_amount`, `remaining_creditable_amount`, dan `match_status_label`.
- **Frontend (`frontend/src/modules/purchasing/DebitNotesPage.tsx`):**
  - Mengganti elemen `<select>` statis pada kolom **Faktur Pemasok (Opsional / Untuk Kredit Tagihan)** di form buat Nota Debit dengan komponen **`DebouncedDocumentSelect` (debounce 300 ms)** yang memanggil endpoint di atas, menampilkan nomor faktur `BILL-...`, nomor invoice vendor, status 3-Way Match, dan sisa nilai tagihan yang dapat dipotong.
---

## 6. Status Implementasi Sprint 3.4 (Checklist)

- [x] Fase 1 — Migrasi `20261215120000_sprint_3_4_waste_module.{up,down}.sql` (8 tabel `waste`, perluasan `master.products`/`ingredients`/`vendors`, constraint `WRITE_OFF`, 14 permission + role permissions) & seeder idempoten `backend/seeds/waste_sprint_3_4_seed.sql`.
- [x] Fase 2 — Backend `waste`: pemusnahan stok (kunci Real ATP, persetujuan atomik FIFO + mutasi `WASTE` + timbulan otomatis, penolakan beralasan), buku TPS + `RecordClinicalWaste`, manifest Festronik + sertifikat, rekonsiliasi vial + catatan investigasi wajib, audit metadata dokumen/batch/item.
- [x] Fase 2 — Lineage `STOCK_WRITE_OFF` & `WASTE_MANIFEST` (lineage & lineage/search).
- [x] Fase 2 — `GET /purchasing/bills/search-for-return` (faktur belum lunas penuh, filter vendor/GRN, status 3-Way Match, sisa kredit).
- [x] Fase 3 — Frontend 5 halaman `/waste/{write-offs,tps-logs,manifests,reconciliations,audit-logs}`, rute + grup sidebar **Limbah Medis & Pemusnahan**, combobox AJAX **Faktur Pemasok** pada `DebitNotesPage.tsx`.
- [x] Fase 4 — Integration test Go (6 test PASS), `go build ./... && go vet ./... && go test -count=1 ./internal/modules/...` PASS, `npm run -s build` PASS, Docker rebuild, Playwright `waste-module.spec.ts` 7/7 + `purchasing-module.spec.ts` 9/9 PASS.
- [x] Dokumentasi `docs/modules/waste_module_implementation.md`, §13 `docs/modules/purchasing_module_implementation.md`, `CONTEXT.md`, dan commit Sprint 3.4.
