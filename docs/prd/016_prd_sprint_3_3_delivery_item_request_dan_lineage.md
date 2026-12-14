# PRD-016 — Modul Logistik Pengiriman (`delivery`), Permintaan Barang Cabang (*Item Request*), 4 Diskon Pembelian & Visualisasi Alur Dokumen

| Atribut Dokumen | Keterangan |
| :--- | :--- |
| **Kode & Versi** | `PRD-016` · Versi 1.0 (Unified Blueprint Sprint 3.3 & Sprint 3.2B) |
| **Cakupan Skema** | `delivery` (6 tabel baru), perluasan `inventory` (3 tabel baru + integrasi `stock_transfers`), perluasan `purchasing` (2 tabel baru + 4 tipe diskon) |
| **Acuan Induk** | `PRD-014` (Master PRD Sprint 3) & `PRD-015` (Modul Purchasing Sprint 3.2) |
| **Ketergantungan Hulu** | `master` (PK `INT`), `inventory` (PK `UUID`), `purchasing` (PK `UUID`) |
| **Strategi Eksekusi** | 1 Paket Migrasi SQL Terpadu → 2 Gelombang Implementasi → Dokumentasi Final `PURCHASING` & `DELIVERY` |

---

## 1. Ringkasan Eksekutif & Tujuan Bisnis

Dokumen ini menyatukan pengembangan lanjutan rantai pasok **Glory Clinic ERP** ke dalam satu rancangan database terpadu agar seluruh rantai pengadaan dan distribusi berjalan mulus dari hulu ke hilir:

1. **Permintaan Barang Cabang (*Item Request*) & Substitusi Item:** Staf outlet (Perawat, Apoteker, maupun Branch Manager) dapat mengajukan permintaan kebutuhan barang tanpa harus menebak apakah stok tersedia di pusat atau harus dibeli ke vendor. Setelah validasi BM (otomatis dilewati jika pembuat adalah BM sendiri) dan persetujuan HO, tim **Inventory** (khusus alokasi stok internal) dan tim **Purchasing** (kontrol penuh ke Transfer maupun PR) melakukan *triage* menggunakan pengecekan **Real ATP** bawaan **Gudang Pusat** (dapat diganti ke cabang lain), mendukung **substitusi item/merek** beserta alasannya, serta relasi **Many-to-Many** (`Banyak IR ↔ Banyak Item Transit` dan `Banyak IR ↔ Banyak PR`).
2. **Modul Logistik Pengiriman (`delivery`) & Integrasi *Item Transit*:** Menyediakan mesin pengiriman terpusat (`delivery.shipments`) untuk seluruh pergerakan fisik (Inbound PO, Transfer Antar-Cabang, maupun Outbound), lengkap dengan rincian multi-komponen biaya pengiriman (`delivery.freight_costs`), mesin pembagian *landed cost* **4 metode** (`BY_VOLUME`, `BY_WEIGHT`, `BY_QUANTITY`, `BY_VALUE`) ke HPP `inventory.valuation_layers`, serta *Proof of Delivery* (foto, tanda tangan, penerima, dan koordinat GPS).
3. **Auto-Draft Transfer FIFO & Reprioritas Cabang saat GRN Pusat:** Ketika barang dari PO konsolidasi beberapa cabang tiba di **Gudang Pusat (GRN)**, sistem otomatis mengunci stok jatah cabang (`stock_reservations`) dan membentuk **draf *Item Transit* secara FIFO** berdasarkan urutan persetujuan IR—sekaligus memungkinkan admin Gudang Pusat menggeser prioritas alokasi antar-cabang apabila vendor mengirim secara parsial.
4. **4 Jenis Diskon Pembelian (`vendor_discount_rules` + Override Manual PO):** Mendukung **Diskon Per Item**, **Diskon Minimum Kuantitas**, **Diskon Minimum Nominal Transaksi PO** (ketiganya menurunkan HPP saat GRN), serta **Diskon Termin Pembayaran** (mis. `2/10, n/30` yang memotong pelunasan tagihan tanpa mengubah mundur HPP batch yang sudah terpakai).
5. **Visualisasi Alur Dokumen (*Document Lineage Graph*):** Kanvas diagram interaktif dua arah (hulu ke hilir maupun hilir ke hulu) yang melacak seluruh sambungan dokumen (`IR ↔ TRF ↔ PR ↔ PO ↔ SHP ↔ GRN ↔ BILL ↔ DN`) hanya dengan memilih satu nomor referensi.

---

## 2. Standar Arsitektur & Konvensi Wajib

Seluruh implementasi dalam `PRD-016` wajib mematuhi aturan baku proyek:

1. **Pola Hybrid ID:**
   * Seluruh referensi ke `master.*` (`users`, `departments`, `outlets`, `companies`, `products`, `ingredients`, `units`, `vendors`, `couriers`) bertipe **`INT`**.
   * Seluruh primary key dokumen operasional & transaksi (`delivery.*`, `inventory.*`, `purchasing.*`) bertipe **`UUID`** (`DEFAULT gen_random_uuid()`).
   * Seluruh tabel audit (`*_audit_logs`) bertipe **`BIGINT GENERATED ALWAYS AS IDENTITY`**.
2. **Penamaan Lengkap Tanpa Singkatan (*Self-Documenting*):**
   * Dilarang menyingkat nama tabel, kolom, maupun constraint (gunakan `item_requests`, `item_request_items`, `item_request_fulfillments`, `vendor_discount_rules`, `shipments`, `shipment_items`, `freight_costs`, `cost_allocations`, `proof_of_deliveries`, `volume_cubic_centimeter`, `is_applied_to_cost_of_goods_sold` — hindari `ir_`, `trf_`, `shp_`, `qty_`, `cbm`, `cogs`).
   * File kode Go maupun TypeScript wajib dinamai sesuai domain fiturnya (tanpa prefiks nomor sprint seperti `sprint33_*`).
3. **Presisi Numerik & Kolom *Generated*:**
   * Seluruh kuantitas, berat, volume, harga satuan, diskon, ongkir, dan nominal rupiah memakai **`NUMERIC(18,4)`** di PostgreSQL dan **`shopspring/decimal`** di Go.
   * Kolom *generated* pada `inventory` (`available_quantity`, `variance_qty`, `variance_value`) **tidak boleh** ditulis dalam perintah `INSERT` atau `UPDATE`.
4. **Standar UI/UX (`DESIGN.md` & Standar Modal Ringkas):**
   * Bahasa Indonesia baku; **0 underscore (`_`)**, **0 UUID mentah**, dan **0 dump JSON** tampil di UI.
   * Seluruh halaman daftar wajib memiliki **4 KPI Summary Cards (`StatCard`)** yang sinkron dengan `activeOutletId` dan filter aktif, **grid filter 12-kolom** (`lg:grid-cols-12`) dengan **Dari Tanggal (`date_from`)**, **Sampai Tanggal (`date_to`)**, dan **Reset Filter**, serta **sorting `ASC`/`DESC` server-side** pada seluruh kolom tabel.
   * Modal detail wajib menggunakan **header metadata ringkas bergaya *definition grid* tanpa kotak-kotak berbingkai per atribut**, memindahkan total nominal ke `<tfoot>` tabel, mewajibkan **`ConfirmActionModal`** untuk setiap aksi krusial, dan menampilkan respons berhasil/gagal melalui **Toast Notification auto-dismiss 2,5 detik (`2500ms`)**.

---

## 3. Alur Kerja Terpadu & State Machine

### 3.1 Diagram Alur End-to-End (Hulu ke Hilir)

```mermaid
flowchart TD
    STAFF["1. Staf Outlet (Perawat / Apoteker / BM)\nBuat Item Request (IR-YYYYMM-XXXX)"] --> VAL_BM{"Pembuat = BM?"}
    VAL_BM -- "Bukan BM" --> L1["2A. Validasi BM Outlet (Level 1)"]
    VAL_BM -- "Ya (BM Sendiri)" --> L2["2B. Persetujuan Head Office (Level 2)"]
    L1 --> L2

    L2 -->|Disetujui| TRIAGE["3. Layar Pemrosesan / Triage\nDefault Cek Real ATP: Gudang Pusat\n(Bisa Pilih Cabang Lain & Substitusi Item)"]

    TRIAGE -->|"Tim Inventory / Purchasing\nStok Cabang Tersedia"| TRF["4A. Item Transit / Transfer\n(Many-to-Many: Gabung Banyak IR / Pecah 1 IR)"]
    TRIAGE -->|"Tim Purchasing\nStok Kosong / Kurang"| PR["4B. Purchase Request\n(Many-to-Many dari IR)"]

    TRF --> SHP_INT["5A. Delivery Shipment (SHP)\n(Kurir, Ongkir 4 Metode, POD)"]
    SHP_INT --> RCV_OUT["6A. Penerimaan Fisik Outlet Peminta\n(Stok Bertambah & HPP Landed Cost)"]

    PR -->|Approval L1 & L2| PO["5B. Purchase Order\n(Many-to-Many dari PR + 4 Jenis Diskon)"]
    PO --> SHP_IN["6B. Delivery Shipment Inbound (SHP)\n(Tracking Pengiriman Vendor)"]
    SHP_IN --> GRN["7B. Goods Receipt Note di Gudang Pusat\n(Cetak Batch, ED, HPP + Potong Diskon Trade)"]

    GRN -->|"Otomatis FIFO & Kunci Stok Pusat"| AUTO_TRF["8A. Auto-Draft Item Transit per Cabang Peminta\n(User Bisa Geser Prioritas Jika Kiriman Parsial)"]
    GRN --> BILL["8B. Vendor Bill & Three-Way Match\n(Potong Diskon Termin Saat Bayar)"]
    GRN --> DN["8C. Debit Note (Retur Pembelian)"]
```

### 3.2 Siklus Status Dokumen Baru

```mermaid
stateDiagram-v2
    state "Item Request (IR)" as IR {
        [*] --> IR_DRAFT : Simpan Draf
        IR_DRAFT --> IR_SUBMITTED : Ajukan (Non-BM -> Tunggu BM)
        IR_DRAFT --> IR_VALIDATED_BY_MANAGER : Ajukan oleh BM (Auto-Skip L1)
        IR_SUBMITTED --> IR_VALIDATED_BY_MANAGER : Validasi BM Outlet
        IR_SUBMITTED --> IR_REJECTED : Ditolak BM
        IR_VALIDATED_BY_MANAGER --> IR_APPROVED : Disetujui Head Office
        IR_VALIDATED_BY_MANAGER --> IR_REJECTED : Ditolak HO
        IR_APPROVED --> IR_PROCESSING : Dialokasikan ke TRF / PR (belum ada pengiriman fisik)
        IR_PROCESSING --> IR_PARTIALLY_FULFILLED : Sebagian Barang Fisik Diterima
        IR_PROCESSING --> IR_FULFILLED : Seluruh Barang Fisik Diterima
        IR_PARTIALLY_FULFILLED --> IR_FULFILLED : Seluruh Barang Fisik Diterima
        IR_PROCESSING --> IR_APPROVED : PR / Transfer Ditolak atau Dibatalkan
        IR_PARTIALLY_FULFILLED --> IR_APPROVED : PR / Transfer Ditolak atau Dibatalkan
        IR_DRAFT --> IR_CANCELLED : Batalkan
    }

    state "Delivery Shipment (SHP)" as SHP {
        [*] --> SHP_DRAFT : Buat Draf Surat Jalan
        SHP_DRAFT --> SHP_MANIFESTED : Siap Kirim / Manifest
        SHP_MANIFESTED --> SHP_IN_TRANSIT : Berangkat / Diserahkan ke Kurir
        SHP_IN_TRANSIT --> SHP_DELIVERED : Tiba & POD Tercatat
        SHP_IN_TRANSIT --> SHP_RETURNED : Dikembalikan
        SHP_DRAFT --> SHP_CANCELLED : Batalkan
        SHP_MANIFESTED --> SHP_CANCELLED : Batalkan
    }
```

---

## 4. Rancangan Skema Database Terpadu (PostgreSQL 15+)

### 4.1 Entity-Relationship Diagram Lintas Skema

```mermaid
erDiagram
    master_outlets ||--o{ item_requests : "cabang peminta"
    item_requests ||--o{ item_request_items : "baris permintaan"
    item_request_items ||--o{ item_request_fulfillments : "alokasi M:N & substitusi"

    stock_transfers ||--o{ item_request_fulfillments : "pemenuhan via transit"
    purchase_requests ||--o{ item_request_fulfillments : "pemenuhan via beli"

    purchase_requests ||--o{ purchase_request_order_links : "M:N PR ke PO"
    purchase_orders ||--o{ purchase_request_order_links : "M:N PO dari PR"
    master_vendors ||--o{ vendor_discount_rules : "aturan 4 diskon"
    purchase_orders ||--o{ purchase_order_applied_discounts : "riwayat diskon diterapkan"

    shipments ||--o{ shipment_items : "detail barang dikirim"
    shipments ||--o{ freight_costs : "rincian komponen ongkir"
    shipments ||--o{ cost_allocations : "alokasi 4 metode ke HPP"
    shipments ||--o{ proof_of_deliveries : "bukti serah terima POD"
    master_couriers ||--o{ shipments : "armada / 3PL"
```

### 4.2 Script Migrasi SQL Lengkap (`up` Idempoten & Penamaan Penuh)

```sql
-- =============================================================================
-- MIGRASI TERPADU SPRINT 3.3:
--   1. Skema DELIVERY (6 tabel) + Integrasi Item Transit
--   2. Perluasan INVENTORY: Item Request (3 tabel) + Substitusi + Flag Gudang Pusat
--   3. Perluasan PURCHASING: 4 Jenis Diskon (vendor_discount_rules) + Relasi M:N PR-PO
-- Standar: PostgreSQL 15+ | Hybrid ID (master=INT, tx=UUID, audit=BIGINT)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS delivery;

-- -----------------------------------------------------------------------------
-- BAGIAN A: PENYELARASAN MASTER DATA (PENANDA GUDANG PUSAT)
-- -----------------------------------------------------------------------------
ALTER TABLE master.outlets
    ADD COLUMN IF NOT EXISTS is_central_warehouse BOOLEAN NOT NULL DEFAULT FALSE;

-- Pastikan minimal 1 outlet pusat ditandai sebagai Gudang Pusat jika belum ada
UPDATE master.outlets
SET is_central_warehouse = TRUE
WHERE id = (SELECT id FROM master.outlets ORDER BY id ASC LIMIT 1)
  AND NOT EXISTS (SELECT 1 FROM master.outlets WHERE is_central_warehouse = TRUE);

-- -----------------------------------------------------------------------------
-- BAGIAN B: SKEMA DELIVERY (6 TABEL)
-- -----------------------------------------------------------------------------

-- 1. HEADER PENGIRIMAN / SURAT JALAN POLIMORFIK
CREATE TABLE IF NOT EXISTS delivery.shipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_number VARCHAR(50) NOT NULL UNIQUE,
    tracking_number VARCHAR(100),
    company_id INT NOT NULL REFERENCES master.companies(id),

    reference_type VARCHAR(30) NOT NULL
        CHECK (reference_type IN ('PURCHASE_ORDER', 'GOODS_RECEIPT', 'SALES_ORDER', 'STOCK_TRANSFER', 'FULFILLMENT_ORDER')),
    reference_id UUID NOT NULL,

    courier_id INT NOT NULL REFERENCES master.couriers(id) ON DELETE RESTRICT,
    driver_name VARCHAR(100),
    vehicle_plate_number VARCHAR(20),

    source_outlet_id INT REFERENCES master.outlets(id),
    target_outlet_id INT REFERENCES master.outlets(id),
    origin_address TEXT NOT NULL,
    origin_city VARCHAR(100),
    destination_address TEXT NOT NULL,
    destination_city VARCHAR(100),

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'MANIFESTED', 'IN_TRANSIT', 'DELIVERED', 'RETURNED', 'CANCELLED')),
    shipped_at TIMESTAMPTZ,
    estimated_arrival_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,

    total_weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_weight_gram >= 0),
    total_volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_volume_cubic_centimeter >= 0),
    total_packages INT NOT NULL DEFAULT 1 CHECK (total_packages >= 1),
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. DETAIL ITEM PENGIRIMAN (DUAL-ITEM PRODUCT & INGREDIENT)
CREATE TABLE IF NOT EXISTS delivery.shipment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    batch_id UUID REFERENCES inventory.item_batches(id),

    quantity_shipped NUMERIC(18, 4) NOT NULL CHECK (quantity_shipped > 0),
    quantity_received NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),
    quantity_damaged NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_damaged >= 0),
    unit_value_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_value_amount >= 0),
    weight_gram NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (weight_gram >= 0),
    volume_cubic_centimeter NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (volume_cubic_centimeter >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_shipment_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 3. RINCIAN KOMPONEN BIAYA ONGKOS KIRIM
CREATE TABLE IF NOT EXISTS delivery.freight_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    company_id INT NOT NULL REFERENCES master.companies(id),

    cost_type VARCHAR(40) NOT NULL
        CHECK (cost_type IN ('BASE_FREIGHT', 'FUEL_SURCHARGE', 'INSURANCE', 'LOADING_UNLOADING', 'CUSTOMS_DUTY', 'PACKING_FEE', 'OTHER')),
    amount NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency_code VARCHAR(3) NOT NULL DEFAULT 'IDR',
    exchange_rate NUMERIC(18, 4) NOT NULL DEFAULT 1.0000 CHECK (exchange_rate > 0),

    payment_bearer VARCHAR(20) NOT NULL
        CHECK (payment_bearer IN ('BUYER', 'SELLER', 'CUSTOMER')),
    payment_status VARCHAR(20) NOT NULL DEFAULT 'UNPAID'
        CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'INCLUDED_IN_BILL')),
    vendor_bill_id UUID REFERENCES purchasing.vendor_bills(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 4. ALOKASI LANDED COST 4 METODE KE HPP INVENTORY
CREATE TABLE IF NOT EXISTS delivery.cost_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    shipment_item_id UUID NOT NULL REFERENCES delivery.shipment_items(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_id UUID REFERENCES inventory.item_batches(id),

    allocation_method VARCHAR(20) NOT NULL
        CHECK (allocation_method IN ('BY_VOLUME', 'BY_WEIGHT', 'BY_QUANTITY', 'BY_VALUE')),
    allocated_cost_amount NUMERIC(18, 4) NOT NULL CHECK (allocated_cost_amount >= 0),

    valuation_layer_id UUID REFERENCES inventory.valuation_layers(id),
    cost_adjustment_id UUID REFERENCES inventory.cost_adjustments(id),
    is_applied_to_cost_of_goods_sold BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_cost_allocations_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 5. PROOF OF DELIVERIES (BUKTI SERAH TERIMA FISIK)
CREATE TABLE IF NOT EXISTS delivery.proof_of_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shipment_id UUID NOT NULL REFERENCES delivery.shipments(id) ON DELETE CASCADE,
    received_by_name VARCHAR(100) NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    recipient_relation VARCHAR(50),
    signature_image_url TEXT,
    photo_proof_url TEXT,
    latitude NUMERIC(10, 8),
    longitude NUMERIC(11, 8),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 6. DELIVERY AUDIT LOGS (BIGINT IDENTITY)
CREATE TABLE IF NOT EXISTS delivery.delivery_audit_logs (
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
-- BAGIAN C: PERLUASAN INVENTORY (ITEM REQUEST + SUBSTITUSI + INTEGRASI SHIPMENT)
-- -----------------------------------------------------------------------------

-- 1. HEADER PERMINTAAN BARANG CABANG (ITEM REQUEST)
CREATE TABLE IF NOT EXISTS inventory.item_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_number VARCHAR(50) NOT NULL UNIQUE,

    requesting_outlet_id INT NOT NULL REFERENCES master.outlets(id),
    requesting_department_id INT NOT NULL REFERENCES master.departments(id),
    requested_by_user_id INT NOT NULL REFERENCES master.users(id),

    purpose VARCHAR(40) NOT NULL DEFAULT 'OUTLET_REPLENISHMENT'
        CHECK (purpose IN ('OUTLET_REPLENISHMENT', 'TREATMENT_DEMAND', 'NEW_CAMPAIGN', 'EMERGENCY_STOCK', 'OTHER')),
    urgency VARCHAR(20) NOT NULL DEFAULT 'NORMAL'
        CHECK (urgency IN ('NORMAL', 'URGENT', 'EMERGENCY')),
    needed_by_date DATE,
    notes TEXT,

    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'VALIDATED_BY_MANAGER', 'APPROVED',
                          'PROCESSING', 'PARTIALLY_FULFILLED', 'FULFILLED', 'REJECTED', 'CANCELLED')),

    validated_by_manager_user_id INT REFERENCES master.users(id),
    validated_by_manager_at TIMESTAMPTZ,
    approved_by_head_office_user_id INT REFERENCES master.users(id),
    approved_by_head_office_at TIMESTAMPTZ,
    rejection_reason TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. DETAIL ITEM PERMINTAAN BARANG CABANG
CREATE TABLE IF NOT EXISTS inventory.item_request_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,

    item_type VARCHAR(20) NOT NULL DEFAULT 'PRODUCT'
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    quantity_requested NUMERIC(18, 4) NOT NULL CHECK (quantity_requested > 0),
    quantity_transferred NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_transferred >= 0),
    quantity_purchased NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quantity_purchased >= 0),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_item_request_items_item_reference CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

-- 3. JEMBATAN MANY-TO-MANY & SUBSTITUSI (IR <-> ITEM TRANSIT / PURCHASE REQUEST)
CREATE TABLE IF NOT EXISTS inventory.item_request_fulfillments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_request_id UUID NOT NULL REFERENCES inventory.item_requests(id) ON DELETE CASCADE,
    item_request_item_id UUID NOT NULL REFERENCES inventory.item_request_items(id) ON DELETE CASCADE,

    fulfillment_channel VARCHAR(30) NOT NULL
        CHECK (fulfillment_channel IN ('STOCK_TRANSFER', 'PURCHASE_REQUEST')),
    source_outlet_id INT REFERENCES master.outlets(id),
    stock_transfer_id UUID REFERENCES inventory.stock_transfers(id),
    stock_transfer_item_id UUID REFERENCES inventory.stock_transfer_items(id),
    purchase_request_id UUID REFERENCES purchasing.purchase_requests(id),
    purchase_request_item_id UUID REFERENCES purchasing.purchase_request_items(id),

    -- Item asli yang diminta vs item aktual yang diproses (mendukung substitusi)
    requested_item_type VARCHAR(20) NOT NULL
        CHECK (requested_item_type IN ('PRODUCT', 'INGREDIENT')),
    requested_product_id INT REFERENCES master.products(id),
    requested_ingredient_id INT REFERENCES master.ingredients(id),

    fulfilled_item_type VARCHAR(20) NOT NULL
        CHECK (fulfilled_item_type IN ('PRODUCT', 'INGREDIENT')),
    fulfilled_product_id INT REFERENCES master.products(id),
    fulfilled_ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT NOT NULL REFERENCES master.units(id),

    allocated_quantity NUMERIC(18, 4) NOT NULL CHECK (allocated_quantity > 0),
    is_substituted BOOLEAN NOT NULL DEFAULT FALSE,
    substitution_reason TEXT,

    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Tautkan transfer antar-cabang ke delivery.shipments & metadata auto-draft dari PO pusat
ALTER TABLE inventory.stock_transfers
    ADD COLUMN IF NOT EXISTS shipment_id UUID REFERENCES delivery.shipments(id),
    ADD COLUMN IF NOT EXISTS source_purchase_order_id UUID REFERENCES purchasing.purchase_orders(id),
    ADD COLUMN IF NOT EXISTS priority_rank INT NOT NULL DEFAULT 100;

-- -----------------------------------------------------------------------------
-- BAGIAN D: PERLUASAN PURCHASING (4 JENIS DISKON & RELASI MANY-TO-MANY PR-PO)
-- -----------------------------------------------------------------------------

-- 1. MASTER ATURAN DISKON VENDOR (4 TIPE DISKON)
CREATE TABLE IF NOT EXISTS purchasing.vendor_discount_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rule_code VARCHAR(50) NOT NULL UNIQUE,
    rule_name VARCHAR(150) NOT NULL,
    vendor_id INT NOT NULL REFERENCES master.vendors(id),

    discount_category VARCHAR(30) NOT NULL
        CHECK (discount_category IN (
            'ITEM_LINE_DISCOUNT',       -- 1. Diskon per item
            'MINIMUM_QUANTITY_TIER',    -- 2. Diskon minimum pembelian kuantitas
            'MINIMUM_ORDER_AMOUNT',     -- 3. Diskon minimum nominal transaksi PO
            'EARLY_PAYMENT_TERM'        -- 4. Diskon termin pembayaran (mis. 2/10, n/30)
        )),

    -- Opsional spesifik item (untuk tipe 1 & 2)
    item_type VARCHAR(20)
        CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    unit_id INT REFERENCES master.units(id),

    -- Syarat ambang batas
    minimum_quantity NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (minimum_quantity >= 0),
    minimum_order_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (minimum_order_amount >= 0),

    -- Nilai potongan
    discount_value_type VARCHAR(20) NOT NULL DEFAULT 'PERCENTAGE'
        CHECK (discount_value_type IN ('PERCENTAGE', 'FIXED_AMOUNT')),
    discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (discount_percentage >= 0 AND discount_percentage <= 100),
    discount_fixed_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_fixed_amount >= 0),

    -- Parameter khusus Diskon Termin (tipe 4)
    normal_payment_term_days INT NOT NULL DEFAULT 30 CHECK (normal_payment_term_days >= 0),
    discount_payment_term_days INT NOT NULL DEFAULT 0 CHECK (discount_payment_term_days >= 0),

    valid_from DATE NOT NULL DEFAULT CURRENT_DATE,
    valid_until DATE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    notes TEXT,
    created_by_user_id INT NOT NULL REFERENCES master.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. JEMBATAN MANY-TO-MANY ANTARA PURCHASE REQUEST & PURCHASE ORDER
CREATE TABLE IF NOT EXISTS purchasing.purchase_request_order_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_request_id UUID NOT NULL REFERENCES purchasing.purchase_requests(id) ON DELETE CASCADE,
    purchase_request_item_id UUID NOT NULL REFERENCES purchasing.purchase_request_items(id) ON DELETE CASCADE,
    purchase_order_id UUID NOT NULL REFERENCES purchasing.purchase_orders(id) ON DELETE CASCADE,
    purchase_order_item_id UUID NOT NULL REFERENCES purchasing.purchase_order_items(id) ON DELETE CASCADE,
    linked_quantity NUMERIC(18, 4) NOT NULL CHECK (linked_quantity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. KOLOM DISKON HEADER, TERMIN & SHIPMENT PADA PURCHASE ORDERS, ITEMS & BILLS
ALTER TABLE purchasing.purchase_orders
    ADD COLUMN IF NOT EXISTS shipment_id UUID REFERENCES delivery.shipments(id),
    ADD COLUMN IF NOT EXISTS order_discount_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS order_discount_type VARCHAR(20) NOT NULL DEFAULT 'FIXED_AMOUNT'
        CHECK (order_discount_type IN ('PERCENTAGE', 'FIXED_AMOUNT')),
    ADD COLUMN IF NOT EXISTS order_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (order_discount_percentage >= 0),
    ADD COLUMN IF NOT EXISTS order_discount_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (order_discount_amount >= 0),
    ADD COLUMN IF NOT EXISTS early_payment_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS normal_payment_term_days INT NOT NULL DEFAULT 30,
    ADD COLUMN IF NOT EXISTS discount_payment_term_days INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0;

ALTER TABLE purchasing.purchase_order_items
    ADD COLUMN IF NOT EXISTS discount_rule_id UUID REFERENCES purchasing.vendor_discount_rules(id),
    ADD COLUMN IF NOT EXISTS discount_source VARCHAR(30) NOT NULL DEFAULT 'MANUAL'
        CHECK (discount_source IN ('MANUAL', 'ITEM_LINE_DISCOUNT', 'MINIMUM_QUANTITY_TIER')),
    ADD COLUMN IF NOT EXISTS discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (discount_percentage >= 0);

ALTER TABLE purchasing.vendor_bills
    ADD COLUMN IF NOT EXISTS normal_payment_term_days INT NOT NULL DEFAULT 30,
    ADD COLUMN IF NOT EXISTS discount_payment_term_days INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_discount_percentage NUMERIC(6, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS early_payment_deadline_date DATE,
    ADD COLUMN IF NOT EXISTS early_payment_discount_taken_amount NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (early_payment_discount_taken_amount >= 0);

-- -----------------------------------------------------------------------------
-- BAGIAN E: INDEKS PERFORMA QUERY, FILTER & SORTING SERVER-SIDE
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_shipments_reference ON delivery.shipments(reference_type, reference_id);
CREATE INDEX IF NOT EXISTS idx_shipments_status_created ON delivery.shipments(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_shipments_outlets ON delivery.shipments(source_outlet_id, target_outlet_id);
CREATE INDEX IF NOT EXISTS idx_shipments_tracking ON delivery.shipments(tracking_number);
CREATE INDEX IF NOT EXISTS idx_shipment_items_shipment ON delivery.shipment_items(shipment_id);
CREATE INDEX IF NOT EXISTS idx_freight_costs_shipment ON delivery.freight_costs(shipment_id);
CREATE INDEX IF NOT EXISTS idx_cost_allocations_shipment_item ON delivery.cost_allocations(shipment_item_id);
CREATE INDEX IF NOT EXISTS idx_cost_allocations_valuation_layer ON delivery.cost_allocations(valuation_layer_id);
CREATE INDEX IF NOT EXISTS idx_delivery_audit_logs_entity ON delivery.delivery_audit_logs(entity_type, entity_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_item_requests_status_created ON inventory.item_requests(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_item_requests_outlet ON inventory.item_requests(requesting_outlet_id);
CREATE INDEX IF NOT EXISTS idx_item_request_items_request ON inventory.item_request_items(item_request_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_request ON inventory.item_request_fulfillments(item_request_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_transfer ON inventory.item_request_fulfillments(stock_transfer_id);
CREATE INDEX IF NOT EXISTS idx_item_request_fulfillments_pr ON inventory.item_request_fulfillments(purchase_request_id);

CREATE INDEX IF NOT EXISTS idx_vendor_discount_rules_vendor ON purchasing.vendor_discount_rules(vendor_id, is_active);
CREATE INDEX IF NOT EXISTS idx_pr_po_links_pr ON purchasing.purchase_request_order_links(purchase_request_id);
CREATE INDEX IF NOT EXISTS idx_pr_po_links_po ON purchasing.purchase_request_order_links(purchase_order_id);
```

---

## 5. Aturan Logika Bisnis Rinci

### 5.1 Pemrosesan *Item Request* (Triage, Substitusi & Pemisahan Kewenangan)
1. **Validasi 2 Tingkat dengan Auto-Skip BM:**
   * Jika pembuat IR bukan Branch Manager outlet tersebut (mis. Perawat atau Apoteker), status pengajuan adalah `SUBMITTED` dan memerlukan **Validasi BM (`VALIDATED_BY_MANAGER`)** sebelum masuk ke **Persetujuan Head Office (`APPROVED`)**.
   * Jika pembuat IR adalah Branch Manager outlet tersebut, pengajuan otomatis melompati Level 1 langsung ke `VALIDATED_BY_MANAGER` dan masuk ke antrean Persetujuan HO.
2. **Pengecekan Real ATP & Substitusi Item:**
   * Saat IR berstatus `APPROVED` atau `PARTIALLY_FULFILLED` dibuka di layar **Pemrosesan Permintaan Barang**, sistem secara otomatis menampilkan kolom **Real ATP Gudang Pusat** (`is_central_warehouse = true`) untuk setiap baris item, disertai pemilih cabang sumber alternatif apabila cabang lain memiliki kelebihan stok.
   * Petugas dapat memilih **Item Pengganti (Substitusi)** dari katalog Produk/Bahan Baku apabila item asli kosong dan mengisi `substitution_reason` (wajib jika item berbeda).
3. **Pemisahan Hak Eksekusi:**
   * **Peran Inventory (`inventory:request:fulfill_transfer`):** Hanya dapat memproses item ke **Item Transit / Transfer Antar-Cabang** (dapat menggabungkan beberapa IR ke dalam satu dokumen `stock_transfers` baru atau menambahkannya ke draf transfer yang sudah ada untuk cabang tujuan yang sama). Jika stok cabang tidak cukup, tersedia tombol **Tandai Perlu Pembelian** untuk diteruskan ke antrean Purchasing.
   * **Peran Purchasing (`purchasing:request:fulfill_full`):** Memiliki kontrol penuh untuk memproses item baik ke **Item Transit** maupun ke **Purchase Request** (dapat menggabungkan banyak IR dari berbagai cabang ke satu PR konsolidasi).

### 5.2 Auto-Draft Transfer FIFO & Reprioritas Cabang saat GRN Pusat
1. Ketika **Goods Receipt (GRN)** diposting di **Gudang Pusat** untuk sebuah PO yang memiliki jejak `purchase_request_order_links` $\rightarrow$ `item_request_fulfillments`:
   * Sistem mengumpulkan seluruh IR asal yang belum terpenuhi untuk item yang baru diterima, diurutkan secara **FIFO** berdasarkan `approved_by_head_office_at ASC`.
   * Jika kuantitas diterima mencukupi seluruh permintaan cabang, masing-masing cabang mendapat 100% jatahnya. Jika vendor mengirim **parsial**, kuota dibagi berurutan dari IR yang disetujui paling awal hingga kuantitas yang baru tiba habis teralokasi.
   * Dalam transaksi database yang sama (`DBTX`), sistem:
     1. Membuat reservasi stok aktif (`inventory.stock_reservations`, `source_type = 'TRANSFER'`) di Gudang Pusat sebesar jatah tiap cabang agar tidak terpakai transaksi lain.
     2. Membuat **draf `inventory.stock_transfers` (`status = 'DRAFT'`)** terpisah untuk setiap cabang peminta yang mendapat alokasi, beserta `stock_transfer_items` dan catatan di `item_request_fulfillments`.
2. **Reprioritas oleh User:** Pada panel **Distribusi Alokasi PO Pusat**, selama draf transfer belum disetujui/dikirim, Head Inventory dapat mengubah jumlah alokasi antar-cabang (misalnya memindahkan kuota dari Cabang A ke Cabang B karena kebutuhan mendesak) selama total alokasi tidak melebihi stok yang diterima dari GRN tersebut.

### 5.3 Perhitungan 4 Jenis Diskon Pembelian & Dampak ke HPP
1. **Urutan Perhitungan pada PO (`shopspring/decimal`):**
   * **Langkah 1 (Diskon Baris & Minimum Quantity):** Untuk tiap baris item, cek `vendor_discount_rules` aktif kategori `ITEM_LINE_DISCOUNT` dan `MINIMUM_QUANTITY_TIER` (ambil diskon paling menguntungkan jika memenuhi `quantity_ordered >= minimum_quantity`), atau gunakan nilai *override* manual user $\rightarrow$ menghasilkan `subtotal_amount` baris bersih.
   * **Langkah 2 (Diskon Minimum Nominal Transaksi PO):** Jumlahkan seluruh `subtotal_amount` baris menjadi `subtotal_amount` PO. Jika memenuhi `MINIMUM_ORDER_AMOUNT` (`subtotal_amount >= minimum_order_amount`) atau diisi manual, hitung `order_discount_amount`.
   * **Langkah 3 (DPP & PPN):** Bagi `order_discount_amount` secara proporsional ke tiap baris item berdasarkan bobot nilai baris (`BY_VALUE`) untuk menghitung DPP bersih per baris, lalu hitung PPN (`tax_amount`) dan `total_amount` PO.
   * **Langkah 4 (HPP saat GRN):** `base_unit_cost` yang masuk ke `inventory.valuation_layers` dihitung dari harga satuan setelah dikurangi **Diskon Baris/Qty** dan porsi **Diskon Minimum Nominal PO**, ditambah alokasi ongkos kirim 4 metode.
   * **Langkah 5 (Diskon Termin saat Pelunasan Faktur):** Pada `vendor_bills`, jika aturan termin (mis. `2/10, n/30`) aktif dan faktur dilunasi sebelum atau tepat pada `early_payment_deadline_date`, sistem mencatat `early_payment_discount_taken_amount` sebesar `early_payment_discount_percentage × total_amount` dan menandai faktur lunas (`PAID`) tanpa mengubah `inventory.valuation_layers`.

---

## 6. Spesifikasi UI/UX, Filter 12-Kolom, KPI Cards & Diagram Lineage

### 6.1 Matriks Halaman, 4 KPI Cards, Filter & Sorting

| Halaman & Route | 4 KPI Summary Cards (Sinkron `activeOutletId` & Filter) | Filter Grid 12-Kolom (`lg:grid-cols-12`) | Kolom Sortable (`ASC`/`DESC`) |
| :--- | :--- | :--- | :--- |
| **Permintaan Barang Cabang** (`/inventory/item-requests`) | 1. *Menunggu Validasi / Persetujuan*<br>2. *Siap Diproses Pusat (Approved)*<br>3. *Terpenuhi Sebagian*<br>4. *Selesai Bulan Ini* | Cabang Peminta, Departemen, Urgensi, Status, Dari Tanggal, Sampai Tanggal, Cari Nomor/Item, Reset Filter | `item_request_number`, `requesting_outlet_name`, `department_name`, `urgency`, `needed_by_date`, `status`, `created_at` |
| **Pengiriman & Surat Jalan** (`/delivery/shipments`) | 1. *Siap Kirim (Draft / Manifest)*<br>2. *Dalam Perjalanan (In Transit)*<br>3. *Terkirim Bulan Ini*<br>4. *Total Biaya Ongkir Periode (Rp)* | Cabang Asal/Tujuan, Jenis Referensi (`PO`/`Transfer`/`SO`), Kurir, Status, Dari Tanggal, Sampai Tanggal, Cari Nomor/Resi/Nopol, Reset Filter | `shipment_number`, `reference_number`, `courier_name`, `origin_city`, `destination_city`, `total_shipping_cost`, `status`, `shipped_at` |
| **Aturan Diskon Vendor** (`/purchasing/discounts`) | 1. *Total Aturan Aktif*<br>2. *Diskon Min. Kuantitas*<br>3. *Diskon Min. Belanja PO*<br>4. *Diskon Termin Aktif* | Pemasok, Kategori Diskon, Status Aktif, Berlaku Dari, Berlaku Sampai, Cari Kode/Nama/Item, Reset Filter | `rule_code`, `rule_name`, `vendor_name`, `discount_category`, `minimum_quantity`, `minimum_order_amount`, `valid_from` |
| **Visualisasi Alur Dokumen** (`/supply-chain/lineage`) | Kartu ringkas konteks dokumen terpilih: *Dokumen Akar*, *Total Cabang Terlibat*, *Total Nilai Pengadaan (Rp)*, *Status Rantai Pasok* | Pemilih Jenis Dokumen, Pencarian Nomor Referensi (`IR-`, `TRF-`, `PR-`, `PO-`, `SHP-`, `GRN-`, `BILL-`, `DN-`), Reset | — *(Kanvas Graf Interaktif)* |

### 6.2 Spesifikasi Kanvas Visualisasi Alur Dokumen (`DocumentLineagePage.tsx`)
* **Endpoint Backend:** `GET /api/v1/supply-chain/lineage?reference_number=...`
* **Tampilan Graf:** Menggunakan tata letak hierarkis kiri-ke-kanan dengan kartu node ringkas yang menampilkan:
  * Badge jenis dokumen (`Item Request`, `Item Transit`, `Purchase Request`, `Purchase Order`, `Pengiriman`, `Penerimaan Barang`, `Faktur Pemasok`, `Retur Pembelian`) dan badge status berwarna.
  * Nomor dokumen monospace, nama cabang/vendor, serta ringkasan kuantitas/nominal rupiah.
  * Garis penghubung (*edge*) berlabel kuantitas dan badge khusus **`Substitusi Item`** apabila terjadi penggantian SKU.
  * Klik pada node mana pun membuka panel samping (*slide-over drawer*) berisi detail baris item dan tombol **Buka di Halaman Asal**.
  * Tombol pintas **Lihat Alur Dokumen** disematkan pada header setiap modal detail di modul `inventory`, `purchasing`, dan `delivery`.

---

## 7. Rencana Eksekusi 2 Gelombang & Dokumentasi Akhir

1. **Gelombang 1 — Migrasi Terpadu, Modul `Delivery` & Integrasi `Item Transit` / `PO`:**
   * Jalankan migrasi SQL lengkap (Bagian 4.2) beserta data seed idempoten.
   * Bangun backend & frontend `/delivery/shipments` (Surat Jalan, multi-komponen `freight_costs`, kalkulator & pratinjau alokasi ongkir 4 metode `cost_allocations`, serta modal input *Proof of Delivery*).
   * Hubungkan aksi kirim/terima `stock_transfers` (*Item Transit*) dan penerimaan `purchase_orders` ke `delivery.shipments`.
2. **Gelombang 2 — `Item Request` (Triage + Substitusi + Auto-Draft FIFO Transfer), 4 Diskon `Purchasing` & Visualisasi Lineage:**
   * Bangun backend & frontend `/inventory/item-requests` (pengajuan staf outlet, validasi BM dengan auto-skip jika pembuat adalah BM, persetujuan HO, layar Triage dengan cek Real ATP default Gudang Pusat & cabang lain, substitusi item, serta pemisahan hak akses Inventory vs Purchasing).
   * Bangun backend & frontend `/purchasing/discounts` (`vendor_discount_rules`) + integrasi 4 jenis diskon ke form PO & pelunasan `vendor_bills`, serta mekanisme **Auto-Draft Transfer FIFO** (dengan panel reprioritas cabang) saat GRN Pusat diposting.
   * Bangun endpoint & halaman interaktif `/supply-chain/lineage` beserta tombol pintas di seluruh modal detail.
3. **Dokumentasi Final (`PURCHASING` & `DELIVERY`):**
   * Setelah seluruh pengujian `go build`, `go vet`, `go test`, `npm run -s build`, dan Playwright E2E lulus, susun dokumentasi implementasi komprehensif pada **`docs/modules/purchasing_and_delivery_implementation.md`** yang merangkum arsitektur skema, alur bisnis, kontrak API, matriks RBAC, hasil verifikasi pengujian, serta panduan operasional pengguna.