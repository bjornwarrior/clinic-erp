-- =============================================================================
-- Seeder Idempoten : Modul Inventory Sprint 3.1
-- Aman dijalankan berulang kali (ON CONFLICT / NOT EXISTS / guard per gerakan).
--
-- Cakupan:
--   1. Role & akun Inventory (INVENTORY_MGR / inventory.manager) + tautan karyawan.
--   2. Tiga produk racikan (RECIPE) lengkap dengan formula dan riwayat versi.
--   3. Dua tindakan dengan BOM campuran INGREDIENT + PRODUCT.
--   4. Saldo awal >= 10 item pada outlet 14, termasuk batch normal, mendekati
--      kedaluwarsa, stok menipis, dan dua batch untuk verifikasi FEFO.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. ROLE & AKUN INVENTORY
-- -----------------------------------------------------------------------------
INSERT INTO iam.roles (code, name, data_scope, max_active_sessions, is_system, description)
VALUES ('INVENTORY_MGR', 'Inventory Manager', 'GLOBAL', NULL, false,
        'Mengelola saldo stok, batch/FEFO, kartu stok, dan formula racikan lintas cabang')
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    data_scope = EXCLUDED.data_scope,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- Seluruh izin inventory untuk Inventory Manager.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'INVENTORY_MGR' AND p.module = 'inventory'
ON CONFLICT DO NOTHING;

-- Izin katalog yang dibutuhkan untuk mengelola formula & BOM.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code = 'INVENTORY_MGR'
  AND p.code IN (
    'master:product:read', 'master:product:create', 'master:product:update',
    'master:ingredient:read', 'master:ingredient:update', 'master:treatment:read',
    'master:treatment_ingredient:read', 'master:treatment_ingredient:create',
    'master:treatment_ingredient:update', 'master:treatment_ingredient:delete',
    'master:unit:read', 'master:outlet:read'
  )
ON CONFLICT DO NOTHING;

-- Akun login Inventory Manager (password uji: Glory@2026).
INSERT INTO iam.users (username, email, phone, password_hash, full_name, is_active, must_change_password)
VALUES (
    'inventory.manager',
    'inventory.manager@gloryclinic.local',
    '0812-1000-0901',
    '$2a$10$0T75Q.lv0zfHRdOU2kv26.YU.yd1X3D2lwbRCYePDRTmXMyOK6hMS',
    'Rangga Inventory Manager',
    true,
    false
)
ON CONFLICT (username) DO UPDATE SET
    email = EXCLUDED.email,
    phone = EXCLUDED.phone,
    password_hash = EXCLUDED.password_hash,
    full_name = EXCLUDED.full_name,
    is_active = true,
    must_change_password = false,
    updated_at = CURRENT_TIMESTAMP;

-- Karyawan pendukung modul inventory, ditempatkan di cabang Sudirman (outlet 14).
INSERT INTO hr.employees (id, employee_number, user_id, company_id, home_outlet_id,
                          full_name, legal_name, nickname, email, phone_number,
                          employment_status, joined_at, is_active)
VALUES (
    '99999999-9999-4999-8999-999999999901',
    'EMP-2026-901',
    (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
    (SELECT id FROM master.companies ORDER BY id LIMIT 1),
    14,
    'Rangga Inventory Manager',
    'Rangga Inventory Manager',
    'Rangga',
    'inventory.manager@gloryclinic.local',
    '0812-1000-0901',
    'ACTIVE',
    DATE '2025-01-06',
    true
)
ON CONFLICT (employee_number) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    home_outlet_id = EXCLUDED.home_outlet_id,
    full_name = EXCLUDED.full_name,
    email = EXCLUDED.email,
    phone_number = EXCLUDED.phone_number,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

UPDATE hr.employees
   SET user_id = (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
       updated_at = CURRENT_TIMESTAMP
 WHERE employee_number = 'EMP-2026-901';

INSERT INTO iam.user_roles (user_id, role_id, outlet_id)
SELECT u.id, r.id, NULL
FROM iam.users u
JOIN iam.roles r ON r.code = 'INVENTORY_MGR'
WHERE u.username = 'inventory.manager'
  AND NOT EXISTS (
      SELECT 1 FROM iam.user_roles ur
      WHERE ur.user_id = u.id AND ur.role_id = r.id
  );

-- -----------------------------------------------------------------------------
-- 2. PRODUK RACIKAN (RECIPE) + FORMULA + RIWAYAT VERSI
-- -----------------------------------------------------------------------------
INSERT INTO master.products
    (sku, name, description, product_type, category_id, brand_id, unit_id,
     is_tracked_serial, is_tracked_batch, is_recipe, is_sellable,
     requires_prescription, is_preorder, min_stock_alert, is_active, recipe_version)
VALUES
    ('RC-SERUM-VITA', 'Racikan Serum Vitamin C 10%', 'Formula racikan klinik: serum vitamin C dengan meso solution dan NaCl steril',
     'RECIPE', (SELECT id FROM master.catalog_categories WHERE code = 'CAT-PRD-SKINCARE'),
     (SELECT id FROM master.brands WHERE code = 'BRD-EUDORA'),
     (SELECT id FROM master.units WHERE code = 'BOTTLE'),
     false, true, true, true, false, false, 15, true, 2),
    ('RC-ACNE-CREAM', 'Racikan Krim Jerawat Malam', 'Formula racikan klinik: krim jerawat dengan lidokain dan meso solution',
     'RECIPE', (SELECT id FROM master.catalog_categories WHERE code = 'CAT-PRD-PHARMACY'),
     (SELECT id FROM master.brands WHERE code = 'BRD-EUDORA'),
     (SELECT id FROM master.units WHERE code = 'TUBE'),
     false, true, true, true, true, false, 10, true, 2),
    ('RC-SUNSCREEN', 'Racikan Sunscreen Peptide SPF 50', 'Formula racikan klinik: sunscreen dengan basis NaCl steril dan lidokain',
     'RECIPE', (SELECT id FROM master.catalog_categories WHERE code = 'CAT-PRD-SKINCARE'),
     (SELECT id FROM master.brands WHERE code = 'BRD-EUDORA'),
     (SELECT id FROM master.units WHERE code = 'BOTTLE'),
     false, true, true, true, false, false, 12, true, 2)
ON CONFLICT (sku) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    product_type = EXCLUDED.product_type,
    category_id = EXCLUDED.category_id,
    brand_id = EXCLUDED.brand_id,
    unit_id = EXCLUDED.unit_id,
    is_recipe = true,
    is_sellable = EXCLUDED.is_sellable,
    requires_prescription = EXCLUDED.requires_prescription,
    min_stock_alert = EXCLUDED.min_stock_alert,
    is_active = true,
    recipe_version = GREATEST(master.products.recipe_version, 2),
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO master.product_recipe_items
    (product_id, ingredient_id, quantity, unit_id, wastage_percent, is_mandatory, notes, line_number)
SELECT p.id, i.id, v.quantity, i.unit_id, v.wastage, true, v.notes, v.line_number
FROM (VALUES
    ('RC-SERUM-VITA', 'ING-SERUM-MESO', 3.0000, 2.0000, 'Fase aktif vitamin C', 1),
    ('RC-SERUM-VITA', 'ING-NACL-100',   2.0000, 1.0000, 'Pelarut steril', 2),
    ('RC-ACNE-CREAM', 'ING-LIDOCAINE',  1.0000, 0.0000, 'Basis anestesi topikal', 1),
    ('RC-ACNE-CREAM', 'ING-SERUM-MESO', 1.5000, 1.0000, 'Agen aktif jerawat', 2),
    ('RC-SUNSCREEN',  'ING-NACL-100',   5.0000, 0.0000, 'Basis larutan', 1),
    ('RC-SUNSCREEN',  'ING-LIDOCAINE',  0.5000, 0.5000, 'Pelembut tekstur', 2)
) AS v(sku, ingredient_code, quantity, wastage, notes, line_number)
JOIN master.products p ON p.sku = v.sku
JOIN master.ingredients i ON i.code = v.ingredient_code
ON CONFLICT (product_id, ingredient_id) DO UPDATE SET
    quantity = EXCLUDED.quantity,
    unit_id = EXCLUDED.unit_id,
    wastage_percent = EXCLUDED.wastage_percent,
    is_mandatory = EXCLUDED.is_mandatory,
    notes = EXCLUDED.notes,
    line_number = EXCLUDED.line_number,
    updated_at = CURRENT_TIMESTAMP;

-- Satu riwayat versi formula (versi 2) untuk setiap produk racikan.
INSERT INTO logs.product_recipe_histories
    (product_id, recipe_version, action, changed_by_user_id, reason, old_items, new_items)
SELECT p.id, 2, 'CREATED', u.id,
       'Seed formula racikan Sprint 3.1',
       '[]'::jsonb,
       COALESCE((
           SELECT jsonb_agg(jsonb_build_object(
                      'ingredient_id', ri.ingredient_id,
                      'quantity', ri.quantity,
                      'unit_id', ri.unit_id,
                      'line_number', ri.line_number
                  ) ORDER BY ri.line_number)
           FROM master.product_recipe_items ri
           WHERE ri.product_id = p.id
       ), '[]'::jsonb)
FROM master.products p
JOIN iam.users u ON u.username = 'inventory.manager'
WHERE p.sku IN ('RC-SERUM-VITA', 'RC-ACNE-CREAM', 'RC-SUNSCREEN')
  AND NOT EXISTS (
      SELECT 1 FROM logs.product_recipe_histories h
      WHERE h.product_id = p.id AND h.recipe_version = 2
  );

-- -----------------------------------------------------------------------------
-- 3. BOM TINDAKAN CAMPURAN (INGREDIENT + PRODUCT)
-- -----------------------------------------------------------------------------
INSERT INTO master.treatment_ingredients
    (treatment_id, item_type, ingredient_id, product_id, unit_id, standard_quantity,
     is_mandatory, is_billable_extra, notes, change_reason, is_active, updated_by_user_id)
SELECT t.id, 'PRODUCT', NULL, p.id, p.unit_id, v.quantity,
       true, false, v.notes, 'Seed BOM campuran Sprint 3.1', true,
       (SELECT id FROM iam.users WHERE username = 'inventory.manager')
FROM (VALUES
    ('TRT-HYDRA-FACIAL', 'RC-SUNSCREEN', 1.0000, 'Sunscreen racikan pasca facial'),
    ('TRT-MESO-BRIGHT',  'RC-SERUM-VITA', 1.0000, 'Serum racikan pendamping mesotherapy')
) AS v(treatment_code, product_sku, quantity, notes)
JOIN master.treatments t ON t.code = v.treatment_code
JOIN master.products p ON p.sku = v.product_sku
WHERE NOT EXISTS (
    SELECT 1 FROM master.treatment_ingredients ti
    WHERE ti.treatment_id = t.id AND ti.product_id = p.id
);

-- Pastikan kedua tindakan tetap memiliki minimal satu bahan baku (campuran).
INSERT INTO master.treatment_ingredients
    (treatment_id, item_type, ingredient_id, product_id, unit_id, standard_quantity,
     is_mandatory, is_billable_extra, notes, change_reason, is_active, updated_by_user_id)
SELECT t.id, 'INGREDIENT', i.id, NULL, i.unit_id, v.quantity,
       true, false, v.notes, 'Seed BOM campuran Sprint 3.1', true,
       (SELECT id FROM iam.users WHERE username = 'inventory.manager')
FROM (VALUES
    ('TRT-HYDRA-FACIAL', 'ING-GAUZE-STERILE', 2.0000, 'Kasa steril tindakan facial'),
    ('TRT-MESO-BRIGHT',  'ING-NACL-100', 5.0000, 'NaCl steril tindakan mesotherapy')
) AS v(treatment_code, ingredient_code, quantity, notes)
JOIN master.treatments t ON t.code = v.treatment_code
JOIN master.ingredients i ON i.code = v.ingredient_code
WHERE NOT EXISTS (
    SELECT 1 FROM master.treatment_ingredients ti
    WHERE ti.treatment_id = t.id AND ti.ingredient_id = i.id
);

-- -----------------------------------------------------------------------------
-- 4. SALDO AWAL, BATCH, MUTASI, DAN AUDIT (>= 10 ITEM)
-- -----------------------------------------------------------------------------
DO $$
DECLARE
    r RECORD;
    v_product_id INT;
    v_ingredient_id INT;
    v_batch_id UUID;
    v_movement_id UUID;
    v_actor UUID;
    v_movement_number TEXT;
BEGIN
    SELECT id INTO v_actor FROM iam.users WHERE username = 'inventory.manager';
    IF v_actor IS NULL THEN
        RAISE EXCEPTION 'Akun inventory.manager belum tersedia';
    END IF;

    FOR r IN
        SELECT * FROM (VALUES
            ('RC-SERUM-VITA',   'PRODUCT',    12.0,   45, 15.0, 'SEED-RC-SERUM-A',  'Batch mendekati kedaluwarsa (45 hari)'),
            ('RC-SERUM-VITA',   'PRODUCT',    30.0,  180, 15.0, 'SEED-RC-SERUM-B',  'Batch normal untuk uji FEFO'),
            ('RC-ACNE-CREAM',   'PRODUCT',    25.0,   20, 10.0, 'SEED-RC-ACNE-A',   'Batch kedaluwarsa dekat (20 hari)'),
            ('RC-SUNSCREEN',    'PRODUCT',    40.0,  365, 12.0, 'SEED-RC-SUN-A',    'Batch normal'),
            ('PRD-NIGHT-GLOW',  'PRODUCT',    25.0,  240, 15.0, 'SEED-PRD-NIGHT',   'Stok produk jadi'),
            ('PRD-SUN-SPF50',   'PRODUCT',    60.0,  400, 25.0, 'SEED-PRD-SUN',     'Stok produk jadi'),
            ('PRD-SERUM-VITC',  'PRODUCT',    35.0,   15, 20.0, 'SEED-PRD-VITC',    'Batch mendekati kedaluwarsa dan stok menipis'),
            ('PRD-LED-MASK',    'PRODUCT',     6.0, NULL,  2.0, 'SEED-PRD-LED',     'Perangkat tanpa kedaluwarsa'),
            ('PRD-COLLAGEN-BOX', 'PRODUCT',   22.0,  200, 10.0, 'SEED-PRD-COLLAGEN', 'Stok produk jadi'),
            ('ING-BOTOX-100',   'INGREDIENT', 12.0,   90,  5.0, 'SEED-ING-BOTOX',   'Bahan injeksi normal'),
            ('ING-FILLER-HA',   'INGREDIENT',  8.0,   60, 10.0, 'SEED-ING-FILLER',  'Stok menipis (di bawah reorder point)'),
            ('ING-LIDOCAINE',   'INGREDIENT', 300.0,  30, 200.0, 'SEED-ING-LIDO',   'Batch mendekati kedaluwarsa'),
            ('ING-NACL-100',    'INGREDIENT', 450.0, 120, 500.0, 'SEED-ING-NACL',   'Stok menipis (di bawah reorder point)'),
            ('ING-SYRINGE-1CC', 'INGREDIENT', 250.0, 730, 100.0, 'SEED-ING-SYRINGE', 'Bahan habis pakai normal'),
            ('ING-SERUM-MESO',  'INGREDIENT',  20.0,   25, 15.0, 'SEED-ING-MESO',   'Batch mendekati kedaluwarsa'),
            ('ING-GAUZE-STERILE', 'INGREDIENT', 150.0, 500, 200.0, 'SEED-ING-GAUZE', 'Stok menipis (di bawah reorder point)')
        ) AS v(item_code, item_type, quantity, expiry_days, reorder_point, batch_number, notes)
    LOOP
        v_movement_number := 'SEED-OB-' || r.batch_number;
        IF EXISTS (SELECT 1 FROM inventory.stock_movements WHERE movement_number = v_movement_number) THEN
            CONTINUE;
        END IF;

        v_product_id := NULL;
        v_ingredient_id := NULL;
        IF r.item_type = 'PRODUCT' THEN
            SELECT id INTO v_product_id FROM master.products WHERE sku = r.item_code;
        ELSE
            SELECT id INTO v_ingredient_id FROM master.ingredients WHERE code = r.item_code;
        END IF;
        IF v_product_id IS NULL AND v_ingredient_id IS NULL THEN
            CONTINUE;
        END IF;

        IF r.item_type = 'PRODUCT' THEN
            INSERT INTO inventory.item_batches
                (item_type, product_id, batch_number, manufactured_date, expiry_date, initial_quantity)
            VALUES
                ('PRODUCT', v_product_id, r.batch_number, CURRENT_DATE - 30,
                 CASE WHEN r.expiry_days IS NULL THEN NULL ELSE CURRENT_DATE + r.expiry_days END,
                 r.quantity)
            ON CONFLICT (product_id, batch_number) WHERE product_id IS NOT NULL
            DO UPDATE SET
                expiry_date = EXCLUDED.expiry_date,
                manufactured_date = EXCLUDED.manufactured_date,
                initial_quantity = EXCLUDED.initial_quantity
            RETURNING id INTO v_batch_id;
        ELSE
            INSERT INTO inventory.item_batches
                (item_type, ingredient_id, batch_number, manufactured_date, expiry_date, initial_quantity)
            VALUES
                ('INGREDIENT', v_ingredient_id, r.batch_number, CURRENT_DATE - 30,
                 CASE WHEN r.expiry_days IS NULL THEN NULL ELSE CURRENT_DATE + r.expiry_days END,
                 r.quantity)
            ON CONFLICT (ingredient_id, batch_number) WHERE ingredient_id IS NOT NULL
            DO UPDATE SET
                expiry_date = EXCLUDED.expiry_date,
                manufactured_date = EXCLUDED.manufactured_date,
                initial_quantity = EXCLUDED.initial_quantity
            RETURNING id INTO v_batch_id;
        END IF;

        INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
        VALUES (v_batch_id, 14, r.quantity, r.quantity)
        ON CONFLICT (batch_id, outlet_id) DO UPDATE SET
            initial_quantity = GREATEST(inventory.batch_stocks.initial_quantity, EXCLUDED.initial_quantity);

        IF r.item_type = 'PRODUCT' THEN
            INSERT INTO inventory.product_stocks
                (item_type, product_id, outlet_id, location_code, quantity, reorder_point)
            VALUES ('PRODUCT', v_product_id, 14, 'MAIN', r.quantity, r.reorder_point)
            ON CONFLICT (product_id, outlet_id, location_code) WHERE product_id IS NOT NULL
            DO UPDATE SET
                quantity = inventory.product_stocks.quantity + EXCLUDED.quantity,
                reorder_point = EXCLUDED.reorder_point,
                updated_at = CURRENT_TIMESTAMP;
        ELSE
            INSERT INTO inventory.product_stocks
                (item_type, ingredient_id, outlet_id, location_code, quantity, reorder_point)
            VALUES ('INGREDIENT', v_ingredient_id, 14, 'MAIN', r.quantity, r.reorder_point)
            ON CONFLICT (ingredient_id, outlet_id, location_code) WHERE ingredient_id IS NOT NULL
            DO UPDATE SET
                quantity = inventory.product_stocks.quantity + EXCLUDED.quantity,
                reorder_point = EXCLUDED.reorder_point,
                updated_at = CURRENT_TIMESTAMP;
        END IF;

        INSERT INTO inventory.stock_movements
            (movement_number, outlet_id, movement_type, source_document_type,
             reference_number, created_by_user_id, notes)
        VALUES
            (v_movement_number, 14, 'ADJUSTMENT', 'OPENING_BALANCE',
             'SEED-SALDO-AWAL', v_actor, 'Saldo awal seed Sprint 3.1')
        RETURNING id INTO v_movement_id;

        INSERT INTO inventory.stock_movement_details
            (stock_movement_id, item_type, product_id, ingredient_id, quantity, batch_id)
        VALUES
            (v_movement_id, r.item_type, v_product_id, v_ingredient_id, r.quantity, v_batch_id);

        INSERT INTO inventory.stock_deltas
            (item_type, product_id, ingredient_id, outlet_id, delta_quantity,
             source_type, source_id, batch_id)
        VALUES
            (r.item_type, v_product_id, v_ingredient_id, 14, r.quantity,
             'ADJUSTMENT', v_movement_id, v_batch_id);

        INSERT INTO inventory.inventory_audit_logs
            (entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
        VALUES
            ('ITEM_BATCH', v_batch_id, 'CREATED', 14, v_actor, r.notes, NULL,
             jsonb_build_object(
                 'batch_number', r.batch_number,
                 'quantity', r.quantity,
                 'expiry_days', r.expiry_days,
                 'movement_number', v_movement_number
             ));
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 5. KONVERSI SATUAN ITEM (MULTI-UOM) — SPRINT 3.1.1
-- -----------------------------------------------------------------------------
-- Satuan dasar ING-FILLER-HA diselaraskan ke Vial agar contoh 1 Box = 10 Vial
-- konsisten dengan satuan dasar item.
UPDATE master.ingredients
   SET unit_id = (SELECT id FROM master.units WHERE code = 'VIAL'),
       updated_at = CURRENT_TIMESTAMP
 WHERE code = 'ING-FILLER-HA'
   AND unit_id <> (SELECT id FROM master.units WHERE code = 'VIAL');

INSERT INTO master.item_unit_conversions
    (item_type, ingredient_id, from_unit_id, to_unit_id, conversion_factor,
     is_default_purchase, is_default_sales, is_active)
SELECT 'INGREDIENT', i.id, uf.id, ut.id, v.factor, true, false, true
FROM (VALUES
    ('ING-FILLER-HA',  'BOX',    'VIAL', 10.0),
    ('ING-BOTOX-100',  'BOX',    'VIAL', 10.0),
    ('ING-NACL-100',   'BOTTLE', 'ML',   30.0)
) AS v(ingredient_code, from_code, to_code, factor)
JOIN master.ingredients i ON i.code = v.ingredient_code
JOIN master.units uf ON uf.code = v.from_code
JOIN master.units ut ON ut.code = v.to_code
ON CONFLICT (ingredient_id, from_unit_id) WHERE ingredient_id IS NOT NULL AND is_active = true
DO UPDATE SET
    to_unit_id = EXCLUDED.to_unit_id,
    conversion_factor = EXCLUDED.conversion_factor,
    is_default_purchase = EXCLUDED.is_default_purchase,
    is_default_sales = EXCLUDED.is_default_sales,
    updated_at = CURRENT_TIMESTAMP;

COMMIT;
