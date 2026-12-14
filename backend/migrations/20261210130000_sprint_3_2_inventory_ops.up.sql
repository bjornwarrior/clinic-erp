-- =============================================================================
-- Sprint 3.2 — Operasional Inventory Lanjutan
-- Transfer antar-cabang, stock opname, valuasi HPP, reservasi stok & nomor seri.
--
-- Sebagian besar tabel sudah dibuat pada migrasi Sprint 3.1. Migrasi ini
-- melengkapi kolom & tabel turunan yang dibutuhkan Sprint 3.2, membackfill
-- lapisan valuasi dari saldo batch yang sudah ada, dan menambahkan permission
-- RBAC baru. Seluruh pernyataan idempoten (aman dijalankan berulang).
--
-- CATATAN TIPE DATA:
--   master.*  -> INT      (products, ingredients, outlets, units, vendors, couriers)
--   iam.users -> UUID
--   inventory.* -> UUID DEFAULT gen_random_uuid()
--   audit logs  -> BIGINT GENERATED ALWAYS AS IDENTITY
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. KOLOM PELENGKAP
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.stock_reservations
    ADD COLUMN IF NOT EXISTS reference_number VARCHAR(60),
    ADD COLUMN IF NOT EXISTS notes TEXT;

ALTER TABLE inventory.stock_counts
    ADD COLUMN IF NOT EXISTS location_code VARCHAR(50);

-- -----------------------------------------------------------------------------
-- 2. BARIS PENYESUAIAN STOK (OPNAME VARIANCE & INSIDENTAL)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS inventory.stock_adjustment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_adjustment_id UUID NOT NULL REFERENCES inventory.stock_adjustments(id) ON DELETE CASCADE,
    item_type VARCHAR(20) NOT NULL CHECK (item_type IN ('PRODUCT', 'INGREDIENT')),
    product_id INT REFERENCES master.products(id),
    ingredient_id INT REFERENCES master.ingredients(id),
    batch_id UUID REFERENCES inventory.item_batches(id),
    quantity_delta NUMERIC(18,4) NOT NULL CHECK (quantity_delta <> 0),
    unit_cost NUMERIC(18,4) CHECK (unit_cost IS NULL OR unit_cost >= 0),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_adjustment_item_ref CHECK (
        (item_type = 'PRODUCT' AND product_id IS NOT NULL AND ingredient_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_stock_adjustment_items_parent
    ON inventory.stock_adjustment_items(stock_adjustment_id);

-- -----------------------------------------------------------------------------
-- 3. PERLUAS ENTITAS AUDIT UNTUK NOMOR SERI
-- -----------------------------------------------------------------------------
ALTER TABLE inventory.inventory_audit_logs
    DROP CONSTRAINT IF EXISTS inventory_audit_logs_entity_type_check;

ALTER TABLE inventory.inventory_audit_logs
    ADD CONSTRAINT inventory_audit_logs_entity_type_check
    CHECK (entity_type IN ('PRODUCT_STOCK', 'ITEM_BATCH', 'STOCK_RESERVATION', 'STOCK_MOVEMENT',
                           'STOCK_TRANSFER', 'STOCK_COUNT', 'STOCK_ADJUSTMENT', 'COST_ADJUSTMENT',
                           'ITEM_UOM', 'ITEM_SERIAL'));

-- -----------------------------------------------------------------------------
-- 4. INDEX OPERASIONAL
-- -----------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_stock_reservations_expiry
    ON inventory.stock_reservations(expires_at) WHERE status = 'ACTIVE';

CREATE INDEX IF NOT EXISTS idx_stock_transfer_items_parent
    ON inventory.stock_transfer_items(stock_transfer_id);

CREATE INDEX IF NOT EXISTS idx_stock_count_items_parent
    ON inventory.stock_count_items(stock_count_id);

CREATE INDEX IF NOT EXISTS idx_valuation_layers_batch
    ON inventory.valuation_layers(batch_id, outlet_id) WHERE quantity_remaining > 0;

-- -----------------------------------------------------------------------------
-- 5. BACKFILL LAPISAN VALUASI AWAL
--    Setiap saldo batch aktif (quantity > 0) tanpa lapisan valuasi memperoleh
--    satu lapisan FIFO memakai unit_cost dari rincian mutasi terakhir (atau 0).
-- -----------------------------------------------------------------------------
INSERT INTO inventory.valuation_layers
    (item_type, product_id, ingredient_id, outlet_id, batch_id,
     quantity_remaining, unit_cost, valuation_method, received_at)
SELECT b.item_type,
       b.product_id,
       b.ingredient_id,
       bs.outlet_id,
       bs.batch_id,
       bs.quantity,
       COALESCE((
           SELECT d.unit_cost
           FROM inventory.stock_movement_details d
           WHERE d.batch_id = bs.batch_id AND d.unit_cost IS NOT NULL
           ORDER BY d.created_at DESC, d.id DESC
           LIMIT 1
       ), 0),
       'FIFO',
       b.created_at
FROM inventory.batch_stocks bs
JOIN inventory.item_batches b ON b.id = bs.batch_id
WHERE bs.quantity > 0
  AND NOT EXISTS (
      SELECT 1 FROM inventory.valuation_layers v
      WHERE v.batch_id = bs.batch_id AND v.outlet_id = bs.outlet_id
  );

-- -----------------------------------------------------------------------------
-- 6. PERMISSION RBAC SPRINT 3.2
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description) VALUES
    ('inventory:reservation:manage', 'inventory', 'reservation', 'manage', 'Kelola Kunci Stok', 'Membuat dan melepas reservasi/kunci stok manual'),
    ('inventory:transfer:read',      'inventory', 'transfer',    'read',   'Lihat Transfer Antar-Cabang', 'Melihat dokumen transfer antar-cabang dan status pengiriman'),
    ('inventory:transfer:request',   'inventory', 'transfer',    'request','Ajukan & Kirim Transfer', 'Mengajukan, mengirim, menerima, dan membatalkan transfer antar-cabang'),
    ('inventory:transfer:approve',   'inventory', 'transfer',    'approve','Setujui Transfer Antar-Cabang', 'Menyetujui pengajuan transfer dan mengunci stok cabang asal'),
    ('inventory:opname:approve',     'inventory', 'opname',      'approve','Setujui Penyesuaian Stok', 'Menyetujui dan memposting berita acara penyesuaian stok'),
    ('inventory:valuation:read',     'inventory', 'valuation',   'read',   'Lihat Valuasi Persediaan', 'Melihat laporan nilai aset persediaan dan lapisan HPP'),
    ('inventory:valuation:adjust',   'inventory', 'valuation',   'adjust', 'Kelola Landed Cost', 'Membebankan biaya tambahan ke lapisan valuasi persediaan')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- INVENTORY_MGR, HO_MANAGER, SUPER_ADMIN: seluruh permission Sprint 3.2.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'INVENTORY_MGR', 'HO_MANAGER')
  AND p.code IN (
      'inventory:reservation:manage',
      'inventory:transfer:read', 'inventory:transfer:request', 'inventory:transfer:approve',
      'inventory:opname:manage', 'inventory:opname:approve',
      'inventory:valuation:read', 'inventory:valuation:adjust'
  )
ON CONFLICT DO NOTHING;

-- BRANCH_MGR: baca transfer, ajukan/kirim/terima, kelola kunci stok, kelola opname.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'BRANCH_MGR'
  AND p.code IN (
      'inventory:reservation:manage',
      'inventory:transfer:read', 'inventory:transfer:request',
      'inventory:opname:manage',
      'inventory:valuation:read'
  )
ON CONFLICT DO NOTHING;

COMMIT;
