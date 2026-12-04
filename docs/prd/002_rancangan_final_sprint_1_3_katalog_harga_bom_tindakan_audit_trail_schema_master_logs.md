# Rancangan Final Sprint 1.3: Katalog, Harga, Formularium Tindakan & Audit Trail

**Arsitektur Database:** PostgreSQL 15+ (Pemisahan SSOT Master Data pada `schema: master` dan Append-Only Audit Trail pada `schema: logs`)

## 1. Ringkasan Penyempurnaan Arsitektur

Desain ini menyelesaikan kebutuhan kritis pada modul **Catalog & Services** sekaligus menjaga pemisahan tanggung jawab antar-modul ERP:

1. **Penetapan Harga Jual (`regular_price`) & Harga Lantai (`bottom_price`):**
   Diatur secara terpusat di `master.catalog_prices` untuk **Produk**, **Tindakan (Service)**, maupun **Paket (Bundle)** dengan dukungan harga nasional (`outlet_id IS NULL`) dan *override* harga per cabang (`outlet_id IS NOT NULL`).

2. **Proteksi Kebijakan Diskon (`bottom_price <= regular_price`):**
   Database menegakkan aturan batas harga nett minimum setelah diskon agar kasir/CSO tidak memberikan potongan harga di bawah batas yang diizinkan manajemen.

3. **HPP Dinamis (Tanpa Kolom `hpp_cost` Statis di Master Harga):**
   Nilai HPP tidak disimpan sebagai angka statis di `master.catalog_prices` karena bersifat dinamis—dibentuk secara real-time dari valuasi persediaan (*Purchasing* $\rightarrow$ `inventory.valuation_layers`), realisasi bahan tindakan (`consumables.consumable_usages`), serta komponen jasa medis/komisi praktisi saat transaksi terjadi.

4. **Pemisahan Audit Trail ke Schema `logs`:**
   Seluruh tabel histori bersifat *append-only* ditempatkan pada `logs.catalog_price_histories` dan `logs.service_material_histories`, diisi otomatis oleh *trigger* PostgreSQL lintas schema.

5. **Formularium Bahan Standar per Tindakan (`master.service_materials`) & Isi Paket (`master.bundle_items`):**
   Menghubungkan tindakan medis dengan bahan standar yang digunakan (lengkap dengan *versioning* `bom_version`), serta merinci isi item dalam sebuah paket/bundle.

## 2. Diagram Relasi Antar Skema (`master` $\leftrightarrow$ `logs`)

```mermaid
erDiagram
    %% Schema: master
    products ||--o{ service_materials : "bahan standar"
    services ||--o{ service_materials : "resep tindakan"
    units ||--o{ service_materials : "satuan pakai"

    bundles ||--o{ bundle_items : "komponen paket"
    services ||--o{ bundle_items : "item tindakan"
    products ||--o{ bundle_items : "item produk"

    products ||--o{ catalog_prices : "harga produk"
    services ||--o{ catalog_prices : "harga tindakan"
    bundles ||--o{ catalog_prices : "harga paket"
    outlets ||--o{ catalog_prices : "override cabang"
    currencies ||--o{ catalog_prices : "mata uang"
    tax_rates ||--o{ catalog_prices : "pajak item"

    %% Schema: logs (Audit Trail)
    catalog_prices ||--o{ logs_catalog_price_histories : "trigger audit harga"
    services ||--o{ logs_service_material_histories : "trigger audit BOM"
```

## 3. Penjelasan Struktur Tabel

### A. Schema `master` (Data Operasional & Konfigurasi Aktif)

| No | Tabel | Fungsi Utama | Aturan Kunci & Validasi |
| :--- | :--- | :--- | :--- |
| **5.7b** | `master.services` *(Alter)* | Menambah kolom `bom_version` sebagai penanda versi komposisi bahan tindakan. | `bom_version INT DEFAULT 1`, otomatis bertambah `+1` setiap kali bahan tindakan berubah. |
| **5.9** | `master.bundle_items` | Rincian isi paket/bundle (`SERVICE` atau `PRODUCT`) dan alokasi harganya. | Constraint `chk_bundle_item_target` memastikan hanya `service_id` atau `product_id` yang terisi sesuai `item_type`. |
| **5.10** | `master.catalog_prices` | Master kebijakan harga jual aktif (`regular_price` & `bottom_price`) per item dan per cabang/global. | `bottom_price <= regular_price`; Unique partial index mencegah duplikasi harga aktif pada `(item, outlet)`. |
| **5.11** | `master.service_materials` | Connector bahan pemakaian standar (*Service BOM*) untuk setiap tindakan medis. | `UNIQUE (service_id, product_id)`; mendukung flag `is_mandatory` dan `is_billable_extra`. |

### B. Schema `logs` (Audit Trail Perubahan — Append-Only)

| No | Tabel | Pemicu (*Trigger*) | Data yang Direkam |
| :--- | :--- | :--- | :--- |
| **L.1** | `logs.catalog_price_histories` | `AFTER INSERT OR UPDATE` pada `master.catalog_prices` | Snapshot harga lama vs baru (`regular_price`, `bottom_price`), `action_type` (`CREATE`, `UPDATE`, `DEACTIVATE`), `effective_from`, `change_reason`, dan `changed_by_user_id`. |
| **L.2** | `logs.service_material_histories` | `AFTER INSERT OR UPDATE OR DELETE` pada `master.service_materials` | Nomor `bom_version`, `action_type` (`ADD`, `UPDATE`, `REMOVE`), satuan lama vs baru, takaran lama vs baru, status aktif, `change_reason`, dan `changed_by_user_id`. |

## 4. Alur Bisnis & Skenario Penggunaan

### Skenario 1: Penetapan Harga, Proteksi Bottom Price & HPP Dinamis

1. Manajemen menetapkan harga tindakan **Botox Rahang** secara nasional (`outlet_id = NULL`):
   * `regular_price`: `Rp 2.500.000`
   * `bottom_price`: `Rp 2.000.000`
2. Untuk cabang flagship Jakarta Selatan (`outlet_id = 2`), dibuat *override* harga khusus dengan `regular_price = Rp 2.800.000` dan `bottom_price = Rp 2.250.000`.
3. Ketika `regular_price` dinaikkan menjadi `Rp 3.000.000` dengan `change_reason = 'Penyesuaian kurs bahan impor Q4'`, *trigger* `trg_catalog_prices_history` otomatis menyisipkan 1 baris histori ke `logs.catalog_price_histories`.
4. **Saat Transaksi di POS/Billing:**
   * Sistem mencari harga aktif berdasarkan prioritas: **harga cabang aktif (`outlet_id = X`)** $\rightarrow$ **fallback ke harga nasional (`outlet_id IS NULL`)**.
   * Diskon yang menghasilkan harga nett di bawah `bottom_price` otomatis ditolak kecuali mendapat otorisasi Supervisor/Manager.
   * **Perhitungan HPP Aktual:** Dihitung otomatis dari modal *batch* bahan yang terpakai (`inventory.valuation_layers` & `consumables.consumable_usages`) ditambah jasa medis praktisi yang menangani, lalu diposting ke jurnal `accounting`.

### Skenario 2: Formularium Bahan Tindakan & Integrasi ke `consumables`

1. Tindakan **Skin Booster Salmon DNA** didaftarkan pada `master.service_materials` (`bom_version = 1`):
   * `Spuit 1cc`: `2 PCS` (`is_mandatory = true`, `is_billable_extra = false`)
   * `Serum Salmon DNA 2ml`: `1 VIAL` (`is_mandatory = true`, `is_billable_extra = true` — jika pasien minta tambah vial ke-2, otomatis ditagihkan ekstra)
2. Jika dokter kepala mengubah standar `Serum Salmon DNA` menjadi `1.5 VIAL`, `bom_version` pada `master.services` otomatis naik menjadi `2` dan perubahannya tercatat di `logs.service_material_histories`.
3. Saat perawat/dokter membuka lembar tindakan pasien, aplikasi memuat daftar bahan dari `master.service_materials` sebagai template default untuk disimpan ke `consumables.consumable_usages`.

## 5. Final DDL Migration Script (Siap Eksekusi)

```sql
-- =============================================================================
-- FINAL DDL SPRINT 1.3: CATALOG PRICING, SERVICE BOM & AUDIT LOGS
-- PostgreSQL 15+
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS logs;

-- -----------------------------------------------------------------------------
-- 1. PENYEMPURNAAN TABEL SERVICES (BOM VERSIONING)
-- -----------------------------------------------------------------------------
ALTER TABLE master.services
    ADD COLUMN IF NOT EXISTS bom_version INT NOT NULL DEFAULT 1 CHECK (bom_version > 0);

-- -----------------------------------------------------------------------------
-- 2. DETAIL ISI PAKET / BUNDLE (MELENGKAPI master.bundles)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS master.bundle_items (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bundle_id INT NOT NULL REFERENCES master.bundles(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('SERVICE', 'PRODUCT')),
    service_id INT REFERENCES master.services(id),
    product_id INT REFERENCES master.products(id),
    quantity NUMERIC(12,4) NOT NULL DEFAULT 1 CHECK (quantity > 0),
    unit_id INT REFERENCES master.units(id),
    allocated_price NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (allocated_price >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_bundle_item_target CHECK (
        (item_type = 'SERVICE' AND service_id IS NOT NULL AND product_id IS NULL)
        OR (item_type = 'PRODUCT' AND product_id IS NOT NULL AND service_id IS NULL)
    )
);

-- -----------------------------------------------------------------------------
-- 3. MASTER HARGA AKTIF (REGULAR & NETT/BOTTOM PRICE)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS master.catalog_prices (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'SERVICE', 'BUNDLE')),
    product_id INT REFERENCES master.products(id) ON DELETE CASCADE,
    service_id INT REFERENCES master.services(id) ON DELETE CASCADE,
    bundle_id INT REFERENCES master.bundles(id) ON DELETE CASCADE,
    outlet_id INT REFERENCES master.outlets(id) ON DELETE CASCADE,
    currency_id INT NOT NULL REFERENCES master.currencies(id),
    tax_rate_id INT REFERENCES master.tax_rates(id),
    is_tax_inclusive BOOLEAN NOT NULL DEFAULT false,
    regular_price NUMERIC(18,4) NOT NULL CHECK (regular_price >= 0),
    bottom_price NUMERIC(18,4) NOT NULL CHECK (bottom_price >= 0),
    effective_from TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    effective_to TIMESTAMPTZ,
    change_reason TEXT,
    updated_by_user_id INT REFERENCES master.users(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_catalog_price_target CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND service_id IS NULL AND bundle_id IS NULL)
        OR (item_type = 'SERVICE' AND service_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL)
        OR (item_type = 'BUNDLE' AND bundle_id IS NOT NULL AND product_id IS NULL AND service_id IS NULL)
    ),
    CONSTRAINT chk_catalog_bottom_price CHECK (bottom_price <= regular_price),
    CONSTRAINT chk_catalog_effective_range CHECK (effective_to IS NULL OR effective_to > effective_from)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_catalog_price_active_item
    ON master.catalog_prices (
        item_type,
        COALESCE(product_id, 0),
        COALESCE(service_id, 0),
        COALESCE(bundle_id, 0),
        COALESCE(outlet_id, 0)
    )
    WHERE is_active = true;

-- -----------------------------------------------------------------------------
-- 4. FORMULARIUM BAHAN STANDAR PER TINDAKAN (SERVICE BOM)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS master.service_materials (
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service_id INT NOT NULL REFERENCES master.services(id) ON DELETE CASCADE,
    product_id INT NOT NULL REFERENCES master.products(id),
    unit_id INT NOT NULL REFERENCES master.units(id),
    standard_quantity NUMERIC(12,4) NOT NULL CHECK (standard_quantity > 0),
    is_mandatory BOOLEAN NOT NULL DEFAULT true,
    is_billable_extra BOOLEAN NOT NULL DEFAULT false,
    notes TEXT,
    change_reason TEXT,
    updated_by_user_id INT REFERENCES master.users(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uk_service_material UNIQUE (service_id, product_id)
);

-- =============================================================================
-- SCHEMA LOGS: AUDIT TRAIL PERUBAHAN HARGA & BAHAN TINDAKAN (APPEND-ONLY)
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 5. LOG PERUBAHAN HARGA KATALOG
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS logs.catalog_price_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    catalog_price_id INT NOT NULL,
    item_type VARCHAR(20) NOT NULL,
    product_id INT REFERENCES master.products(id) ON DELETE SET NULL,
    service_id INT REFERENCES master.services(id) ON DELETE SET NULL,
    bundle_id INT REFERENCES master.bundles(id) ON DELETE SET NULL,
    outlet_id INT REFERENCES master.outlets(id) ON DELETE SET NULL,
    action_type VARCHAR(20) NOT NULL CHECK (action_type IN ('CREATE', 'UPDATE', 'DEACTIVATE')),
    old_regular_price NUMERIC(18,4),
    new_regular_price NUMERIC(18,4) NOT NULL,
    old_bottom_price NUMERIC(18,4),
    new_bottom_price NUMERIC(18,4) NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    change_reason TEXT,
    changed_by_user_id INT REFERENCES master.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 6. LOG PERUBAHAN BAHAN PEMAKAIAN TINDAKAN (SERVICE BOM)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS logs.service_material_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service_material_id INT,
    service_id INT NOT NULL REFERENCES master.services(id) ON DELETE CASCADE,
    product_id INT NOT NULL REFERENCES master.products(id) ON DELETE SET NULL,
    bom_version INT NOT NULL,
    action_type VARCHAR(20) NOT NULL CHECK (action_type IN ('ADD', 'UPDATE', 'REMOVE')),
    old_unit_id INT REFERENCES master.units(id) ON DELETE SET NULL,
    new_unit_id INT REFERENCES master.units(id) ON DELETE SET NULL,
    old_standard_quantity NUMERIC(12,4),
    new_standard_quantity NUMERIC(12,4),
    old_is_mandatory BOOLEAN,
    new_is_mandatory BOOLEAN,
    old_is_billable_extra BOOLEAN,
    new_is_billable_extra BOOLEAN,
    old_is_active BOOLEAN,
    new_is_active BOOLEAN,
    change_reason TEXT,
    changed_by_user_id INT REFERENCES master.users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- =============================================================================
-- TRIGGER OTOMATIS LINTAS SCHEMA (master -> logs)
-- =============================================================================

CREATE OR REPLACE FUNCTION logs.fn_log_catalog_price_change()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO logs.catalog_price_histories (
            catalog_price_id, item_type, product_id, service_id, bundle_id, outlet_id,
            action_type, old_regular_price, new_regular_price,
            old_bottom_price, new_bottom_price, effective_from, change_reason, changed_by_user_id
        ) VALUES (
            NEW.id, NEW.item_type, NEW.product_id, NEW.service_id, NEW.bundle_id, NEW.outlet_id,
            'CREATE', NULL, NEW.regular_price,
            NULL, NEW.bottom_price, NEW.effective_from, NEW.change_reason, NEW.updated_by_user_id
        );
        RETURN NEW;

    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD.regular_price IS DISTINCT FROM NEW.regular_price
           OR OLD.bottom_price IS DISTINCT FROM NEW.bottom_price
           OR OLD.is_active IS DISTINCT FROM NEW.is_active THEN
            INSERT INTO logs.catalog_price_histories (
                catalog_price_id, item_type, product_id, service_id, bundle_id, outlet_id,
                action_type, old_regular_price, new_regular_price,
                old_bottom_price, new_bottom_price, effective_from, change_reason, changed_by_user_id
            ) VALUES (
                NEW.id, NEW.item_type, NEW.product_id, NEW.service_id, NEW.bundle_id, NEW.outlet_id,
                CASE WHEN OLD.is_active = true AND NEW.is_active = false THEN 'DEACTIVATE' ELSE 'UPDATE' END,
                OLD.regular_price, NEW.regular_price,
                OLD.bottom_price, NEW.bottom_price, NEW.effective_from, NEW.change_reason, NEW.updated_by_user_id
            );
        END IF;
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_catalog_prices_history ON master.catalog_prices;
CREATE TRIGGER trg_catalog_prices_history
    AFTER INSERT OR UPDATE ON master.catalog_prices
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_catalog_price_change();

CREATE OR REPLACE FUNCTION logs.fn_log_service_material_change()
RETURNS TRIGGER AS $$
DECLARE
    v_next_bom INT;
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE master.services
           SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
         WHERE id = NEW.service_id
         RETURNING bom_version INTO v_next_bom;

        INSERT INTO logs.service_material_histories (
            service_material_id, service_id, product_id, bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NEW.id, NEW.service_id, NEW.product_id, v_next_bom, 'ADD',
            NULL, NEW.unit_id, NULL, NEW.standard_quantity,
            NULL, NEW.is_mandatory, NULL, NEW.is_billable_extra,
            NULL, NEW.is_active, NEW.change_reason, NEW.updated_by_user_id
        );
        RETURN NEW;

    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD.unit_id IS DISTINCT FROM NEW.unit_id
           OR OLD.standard_quantity IS DISTINCT FROM NEW.standard_quantity
           OR OLD.is_mandatory IS DISTINCT FROM NEW.is_mandatory
           OR OLD.is_billable_extra IS DISTINCT FROM NEW.is_billable_extra
           OR OLD.is_active IS DISTINCT FROM NEW.is_active THEN
            UPDATE master.services
               SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
             WHERE id = NEW.service_id
             RETURNING bom_version INTO v_next_bom;

            INSERT INTO logs.service_material_histories (
                service_material_id, service_id, product_id, bom_version, action_type,
                old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
                old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
                old_is_active, new_is_active, change_reason, changed_by_user_id
            ) VALUES (
                NEW.id, NEW.service_id, NEW.product_id, v_next_bom,
                CASE WHEN OLD.is_active = true AND NEW.is_active = false THEN 'REMOVE' ELSE 'UPDATE' END,
                OLD.unit_id, NEW.unit_id, OLD.standard_quantity, NEW.standard_quantity,
                OLD.is_mandatory, NEW.is_mandatory, OLD.is_billable_extra, NEW.is_billable_extra,
                OLD.is_active, NEW.is_active, NEW.change_reason, NEW.updated_by_user_id
            );
        END IF;
        RETURN NEW;

    ELSIF TG_OP = 'DELETE' THEN
        UPDATE master.services
           SET bom_version = bom_version + 1, updated_at = CURRENT_TIMESTAMP
         WHERE id = OLD.service_id
         RETURNING bom_version INTO v_next_bom;

        INSERT INTO logs.service_material_histories (
            service_material_id, service_id, product_id, bom_version, action_type,
            old_unit_id, new_unit_id, old_standard_quantity, new_standard_quantity,
            old_is_mandatory, new_is_mandatory, old_is_billable_extra, new_is_billable_extra,
            old_is_active, new_is_active, change_reason, changed_by_user_id
        ) VALUES (
            NULL, OLD.service_id, OLD.product_id, v_next_bom, 'REMOVE',
            OLD.unit_id, NULL, OLD.standard_quantity, NULL,
            OLD.is_mandatory, NULL, OLD.is_billable_extra, NULL,
            OLD.is_active, false, OLD.change_reason, OLD.updated_by_user_id
        );
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_service_materials_history ON master.service_materials;
CREATE TRIGGER trg_service_materials_history
    AFTER INSERT OR UPDATE OR DELETE ON master.service_materials
    FOR EACH ROW EXECUTE FUNCTION logs.fn_log_service_material_change();

-- =============================================================================
-- INDEXING
-- =============================================================================
CREATE INDEX IF NOT EXISTS idx_bundle_items_bundle ON master.bundle_items(bundle_id, is_active);
CREATE INDEX IF NOT EXISTS idx_catalog_prices_lookup ON master.catalog_prices(item_type, outlet_id, is_active);
CREATE INDEX IF NOT EXISTS idx_service_materials_service ON master.service_materials(service_id, is_active);

CREATE INDEX IF NOT EXISTS idx_logs_price_histories_item ON logs.catalog_price_histories(item_type, service_id, product_id, bundle_id, changed_at DESC);
CREATE INDEX IF NOT EXISTS idx_logs_price_histories_price_id ON logs.catalog_price_histories(catalog_price_id, changed_at DESC);
CREATE INDEX IF NOT EXISTS idx_logs_material_histories_service ON logs.service_material_histories(service_id, changed_at DESC);
```

## 6. Rencana Implementasi Sprint 1.3

1. **Migrasi Database (`backend/migrations/`):**
   Jalankan script DDL di atas untuk memperbarui `master.services` serta membuat tabel baru di schema `master` (`bundle_items`, `catalog_prices`, `service_materials`) dan schema `logs` (`catalog_price_histories`, `service_material_histories`).
2. **Generate Modul CRUD (`backend/gen`):**
   * Daftarkan `bundle_items`, `catalog_prices`, dan `service_materials` ke sub-grup **`Catalog & Services`** di `backend/gen/main.go`.
   * Jalankan generator untuk tabel `services`, `bundle_items`, `catalog_prices`, dan `service_materials`.
3. **Endpoint & UI Riwayat (`schema: logs`):**
   * Sediakan endpoint `GET` *read-only* untuk `logs.catalog_price_histories` dan `logs.service_material_histories` agar dapat ditampilkan sebagai *drawer/modal* riwayat perubahan pada halaman *Catalog Prices* dan *Services* tanpa mengekspos operasi ubah/hapus.