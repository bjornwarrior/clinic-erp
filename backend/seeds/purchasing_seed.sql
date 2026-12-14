-- =============================================================================
-- SEEDER MODUL PENGADAAN (PR → PO → GRN) — IDEMPOTEN
-- Menyiapkan master pendukung, dokumen contoh, sinkronisasi stok gudang,
-- lapisan valuasi, landed cost, dan audit trail agar seluruh halaman
-- Purchasing langsung menampilkan data realistis Glory Clinic.
--
-- Aturan: aman dijalankan berulang kali (ON CONFLICT / NOT EXISTS).
-- UUID dokumen & item bersifat deterministik agar relasi antar-dokumen stabil.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER PERUSAHAAN
-- -----------------------------------------------------------------------------
UPDATE master.companies
   SET name = 'PT Glory Estetika Indonesia',
       legal_name = 'PT Glory Estetika Indonesia',
       updated_at = CURRENT_TIMESTAMP
 WHERE code = 'GLORY';

UPDATE master.companies
   SET name = 'PT Glory Medika Nusantara',
       legal_name = 'PT Glory Medika Nusantara',
       updated_at = CURRENT_TIMESTAMP
 WHERE code = 'WIJAYA';

-- -----------------------------------------------------------------------------
-- 2. MASTER DEPARTEMEN
-- -----------------------------------------------------------------------------
INSERT INTO master.departments (company_id, code, name, cost_center_code, is_active)
SELECT c.id, v.code, v.name, v.cc, true
  FROM master.companies c
 CROSS JOIN (VALUES
        ('PURCHASING', 'Pengadaan & Logistik', 'CC-PROC'),
        ('CLINIC-OPS', 'Operasional Klinik',    'CC-OPS'),
        ('MEDIS',      'Medis & Dokter',        'CC-MED'),
        ('GUDANG',     'Gudang & Farmasi',      'CC-WHS'),
        ('IT',         'IT & Umum',             'CC-IT')
     ) AS v(code, name, cc)
 WHERE c.code = 'GLORY'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    cost_center_code = EXCLUDED.cost_center_code,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO master.departments (company_id, code, name, cost_center_code, is_active)
SELECT c.id, 'WIJAYA-OPS', 'Operasional Wijaya', 'CC-WJY', true
  FROM master.companies c
 WHERE c.code = 'WIJAYA'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    cost_center_code = EXCLUDED.cost_center_code,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. MASTER PEMASOK (FARMASI / MEDIS)
-- -----------------------------------------------------------------------------
INSERT INTO master.vendors (vendor_code, name, vendor_type, tax_id_number, phone, email, address, payment_terms_days, is_active) VALUES
    ('VND-MEDIKA', 'PT Medika Distribusi Nusantara', 'DISTRIBUTOR', '01.234.567.8-901.000',
     '021-5550101', 'purchasing@medika.co.id', 'Jl. Industri Raya No. 12, Jakarta Utara', 30, true),
    ('VND-AESTHETIC', 'PT Aesthetic Supply Indonesia', 'SUPPLIER', '02.345.678.9-012.000',
     '021-5550202', 'sales@aestheticsupply.co.id', 'Jl. Kemang Raya No. 88, Jakarta Selatan', 14, true),
    ('VND-LOGISTIK', 'PT Logistik Prima Express', 'OTHER', NULL,
     '021-5550303', 'cs@logistikprima.co.id', 'Jl. Raya Bekasi KM 18, Jakarta Timur', 7, true)
ON CONFLICT (vendor_code) DO UPDATE SET
    name = EXCLUDED.name,
    vendor_type = EXCLUDED.vendor_type,
    tax_id_number = EXCLUDED.tax_id_number,
    phone = EXCLUDED.phone,
    email = EXCLUDED.email,
    address = EXCLUDED.address,
    payment_terms_days = EXCLUDED.payment_terms_days,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 4. MASTER KURIR (3PL + ARMADA INTERNAL)
-- -----------------------------------------------------------------------------
INSERT INTO master.couriers
    (code, name, courier_type, driver_name, driver_phone, vehicle_plate_number, vehicle_type, outlet_id, contact_person_name, phone_number, email_address, is_active)
VALUES
    ('CR-JNE',      'JNE Express',              'EXTERNAL', NULL, NULL, NULL, NULL, NULL,
     'Layanan Pengiriman JNE',  '021-5550999', 'cs@jne.co.id',           true),
    ('CR-JNT',      'J&T Cargo',                'EXTERNAL', NULL, NULL, NULL, NULL, NULL,
     'Layanan Pengiriman J&T',  '021-5550888', 'cs@jntcargo.co.id',      true),
    ('CR-INTERNAL', 'Armada Internal Klinik',   'INTERNAL', 'Sutrisno', '0812-1000-8801', 'B 9021 KCD', 'Motor Box',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     'Tim Logistik Internal',   '021-5550777', 'logistik@gloryclinic.id', true),
    ('CR-INT-JKT',  'Armada Internal Jabodetabek', 'INTERNAL', 'Budi Santoso', '0812-1000-8802', 'B 9124 KLA', 'Box Truck',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     'Tim Logistik Jabodetabek', '021-5550771', 'logistik.jkt@gloryclinic.id', true),
    ('CR-INT-BTM',  'Armada Internal Batam',    'INTERNAL', 'Rahmat Hidayat', '0812-1000-8803', 'BP 8410 ZD', 'Pickup',
     NULL,
     'Tim Logistik Batam',      '0778-555772', 'logistik.btm@gloryclinic.id', true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    courier_type = EXCLUDED.courier_type,
    driver_name = EXCLUDED.driver_name,
    driver_phone = EXCLUDED.driver_phone,
    vehicle_plate_number = EXCLUDED.vehicle_plate_number,
    vehicle_type = EXCLUDED.vehicle_type,
    outlet_id = EXCLUDED.outlet_id,
    contact_person_name = EXCLUDED.contact_person_name,
    phone_number = EXCLUDED.phone_number,
    email_address = EXCLUDED.email_address,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 5. DIMENSI FISIK ITEM (ALOKASI ONGKIR BY_WEIGHT / BY_VOLUME)
-- -----------------------------------------------------------------------------
UPDATE master.products
   SET weight_gram = CASE
        WHEN product_type = 'DEVICE_RETAIL' THEN 350.0000
        WHEN product_type = 'PHARMACY' THEN 120.0000
        ELSE 80.0000
       END,
       volume_cubic_centimeter = CASE
        WHEN product_type = 'DEVICE_RETAIL' THEN 900.0000
        WHEN product_type = 'PHARMACY' THEN 150.0000
        ELSE 100.0000
       END,
       updated_at = CURRENT_TIMESTAMP
 WHERE weight_gram <= 0 OR volume_cubic_centimeter <= 0;

UPDATE master.ingredients
   SET weight_gram = CASE
        WHEN ingredient_type = 'INJECTABLE' THEN 60.0000
        WHEN ingredient_type = 'TOPICAL' THEN 180.0000
        ELSE 30.0000
       END,
       volume_cubic_centimeter = CASE
        WHEN ingredient_type = 'INJECTABLE' THEN 70.0000
        WHEN ingredient_type = 'TOPICAL' THEN 220.0000
        ELSE 50.0000
       END,
       updated_at = CURRENT_TIMESTAMP
 WHERE weight_gram <= 0 OR volume_cubic_centimeter <= 0;

-- -----------------------------------------------------------------------------
-- 6. PURCHASE REQUEST (6 DOKUMEN, SELURUH STATUS UTAMA)
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.purchase_requests
    (id, purchase_request_number, requested_by_user_id, requesting_department_id,
     destination_outlet_id, buyer_company_id, purpose, urgency, priority,
     expected_delivery_date, notes, status,
     approval_level_1_by_user_id, approval_level_1_at,
     approval_level_2_by_user_id, approval_level_2_at, rejection_reason,
     created_at, updated_at)
VALUES
    ('a1000000-0000-4000-8000-000000000001', 'PR-202612-0001',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     (SELECT id FROM master.departments WHERE code = 'GUDANG'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'STOCK_REPLENISHMENT', 'NORMAL', 'MEDIUM', '2026-12-18',
     'Restok produk perawatan wajah untuk penjualan ritel cabang Sudirman.', 'DRAFT',
     NULL, NULL, NULL, NULL, NULL,
     '2026-12-08 09:15:00+07', '2026-12-08 09:15:00+07'),

    ('a1000000-0000-4000-8000-000000000002', 'PR-202612-0002',
     (SELECT id FROM iam.users WHERE username = 'bagas.wicaksono'),
     (SELECT id FROM master.departments WHERE code = 'MEDIS'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'OUTLET_REQUISITION', 'URGENT', 'HIGH', '2026-12-15',
     'Kebutuhan tindakan injeksi estetika minggu ini di Kemang.', 'SUBMITTED',
     NULL, NULL, NULL, NULL, NULL,
     '2026-12-09 10:20:00+07', '2026-12-09 10:20:00+07'),

    ('a1000000-0000-4000-8000-000000000003', 'PR-202612-0003',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     (SELECT id FROM master.departments WHERE code = 'GUDANG'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'STOCK_REPLENISHMENT', 'NORMAL', 'MEDIUM', '2026-12-20',
     'Pengadaan produk retail dan suplemen cabang Bekasi Summarecon.', 'APPROVED',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-09 14:05:00+07',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-09 14:10:00+07', NULL,
     '2026-12-09 08:40:00+07', '2026-12-09 14:10:00+07'),

    ('a1000000-0000-4000-8000-000000000004', 'PR-202612-0004',
     (SELECT id FROM iam.users WHERE username = 'citra.halimah'),
     (SELECT id FROM master.departments WHERE code = 'CLINIC-OPS'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'OUTLET_REQUISITION', 'EMERGENCY', 'CRITICAL', '2026-12-12',
     'Bahan anestesi topikal dan NaCl steril hampir habis.', 'PARTIALLY_ORDERED',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-09 09:00:00+07',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-09 09:05:00+07', NULL,
     '2026-12-09 07:30:00+07', '2026-12-10 11:00:00+07'),

    ('a1000000-0000-4000-8000-000000000005', 'PR-202612-0005',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     (SELECT id FROM master.departments WHERE code = 'GUDANG'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'STOCK_REPLENISHMENT', 'NORMAL', 'MEDIUM', '2026-12-16',
     'Restok rutin produk skincare cabang Kemang, sudah dikonversi ke PO.', 'ORDERED',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-10 08:15:00+07',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-10 08:20:00+07', NULL,
     '2026-12-10 07:45:00+07', '2026-12-10 13:30:00+07'),

    ('a1000000-0000-4000-8000-000000000006', 'PR-202612-0006',
     (SELECT id FROM iam.users WHERE username = 'dwi.ramadhan'),
     (SELECT id FROM master.departments WHERE code = 'IT'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     'MAINTENANCE', 'NORMAL', 'LOW', '2026-12-22',
     'Pengadaan perangkat demo LED therapy untuk cabang Bekasi.', 'REJECTED',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-10 15:00:00+07',
     NULL, NULL, 'Anggaran perangkat demo dialihkan ke periode Januari 2027.',
     '2026-12-10 14:10:00+07', '2026-12-10 15:00:00+07')
ON CONFLICT (purchase_request_number) DO NOTHING;

INSERT INTO purchasing.purchase_request_items
    (id, purchase_request_id, item_type, product_id, ingredient_id, unit_id,
     quantity_requested, quantity_ordered, buyer_company_id, notes)
VALUES
    -- PR-0001
    ('a1100000-0000-4000-8000-000000000101',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0001'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 24, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Restok display retail'),
    ('a1100000-0000-4000-8000-000000000102',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0001'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 18, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Restok display retail'),

    -- PR-0002
    ('a1100000-0000-4000-8000-000000000201',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0002'),
     'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-BOTOX-100'),
     (SELECT id FROM master.units WHERE code = 'VIAL'), 10, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Tindakan injeksi'),
    ('a1100000-0000-4000-8000-000000000202',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0002'),
     'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-FILLER-HA'),
     (SELECT id FROM master.units WHERE code = 'VIAL'), 12, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Tindakan filler'),

    -- PR-0003
    ('a1100000-0000-4000-8000-000000000301',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-SERUM-VITC'), NULL,
     (SELECT id FROM master.units WHERE code = 'BOTTLE'), 30, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), NULL),
    ('a1100000-0000-4000-8000-000000000302',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-ACNE-SPOT'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 40, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), NULL),
    ('a1100000-0000-4000-8000-000000000303',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-COLLAGEN-BOX'), NULL,
     (SELECT id FROM master.units WHERE code = 'BOX'), 15, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), NULL),

    -- PR-0004 (sebagian sudah dipesan)
    ('a1100000-0000-4000-8000-000000000401',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     (SELECT id FROM master.units WHERE code = 'GR'), 10, 5,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Anestesi topikal'),
    ('a1100000-0000-4000-8000-000000000402',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-NACL-100'),
     (SELECT id FROM master.units WHERE code = 'ML'), 20, 10,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Cairan steril'),

    -- PR-0005 (seluruhnya sudah dipesan)
    ('a1100000-0000-4000-8000-000000000501',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 24, 24,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), NULL),
    ('a1100000-0000-4000-8000-000000000502',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 18, 18,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), NULL),

    -- PR-0006 (ditolak)
    ('a1100000-0000-4000-8000-000000000601',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0006'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-LED-MASK'), NULL,
     (SELECT id FROM master.units WHERE code = 'PCS'), 5, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY'), 'Unit demo')
ON CONFLICT (id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 7. PURCHASE ORDER (5 DOKUMEN: DIRECT & HASIL KONVERSI PR)
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.purchase_orders
    (id, purchase_order_number, vendor_id, buyer_company_id, destination_outlet_id,
     purchase_request_id, currency_code, exchange_rate,
     subtotal_amount, discount_amount, tax_amount, total_amount, status,
     expected_delivery_date, payment_terms, notes,
     created_by_user_id, approved_by_user_id, approved_at, created_at, updated_at)
VALUES
    ('b1000000-0000-4000-8000-000000000001', 'PO-202612-0001',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     NULL, 'IDR', 1.0000, 3696000, 0, 0, 3696000, 'DRAFT',
     '2026-12-19', 'NET 30', 'Pesanan langsung produk retail cabang Sudirman.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), NULL, NULL,
     '2026-12-10 09:00:00+07', '2026-12-10 09:00:00+07'),

    ('b1000000-0000-4000-8000-000000000002', 'PO-202612-0002',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     NULL, 'IDR', 1.0000, 19500000, 0, 0, 19500000, 'SUBMITTED',
     '2026-12-16', 'NET 14', 'Pesanan langsung bahan injeksi cabang Kemang.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'), NULL, NULL,
     '2026-12-10 09:30:00+07', '2026-12-10 09:30:00+07'),

    ('b1000000-0000-4000-8000-000000000003', 'PO-202612-0003',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'IDR', 1.0000, 8975000, 0, 0, 8975000, 'APPROVED',
     '2026-12-21', 'NET 30', 'Konversi PR-202612-0003.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-09 16:00:00+07',
     '2026-12-09 15:10:00+07', '2026-12-09 16:00:00+07'),

    ('b1000000-0000-4000-8000-000000000004', 'PO-202612-0004',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'IDR', 1.0000, 575000, 0, 0, 575000, 'PARTIALLY_RECEIVED',
     '2026-12-13', 'NET 14', 'Konversi PR-202612-0004, diterima sebagian.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-10 10:30:00+07',
     '2026-12-10 10:00:00+07', '2026-12-11 08:30:00+07'),

    ('b1000000-0000-4000-8000-000000000005', 'PO-202612-0005',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'IDR', 1.0000, 3696000, 0, 0, 3696000, 'RECEIVED',
     '2026-12-17', 'NET 30', 'Konversi PR-202612-0005, sudah diterima lengkap.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     (SELECT id FROM iam.users WHERE username = 'superadmin'), '2026-12-10 13:00:00+07',
     '2026-12-10 12:30:00+07', '2026-12-11 10:15:00+07')
ON CONFLICT (purchase_order_number) DO NOTHING;

INSERT INTO purchasing.purchase_order_items
    (id, purchase_order_id, purchase_request_item_id, item_type, product_id, ingredient_id,
     unit_id, quantity_ordered, unit_price, discount_amount, tax_rate, tax_amount,
     subtotal_amount, quantity_received, buyer_company_id)
VALUES
    -- PO-0001
    ('b1100000-0000-4000-8000-000000000101',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0001'),
     NULL, 'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 24, 85000, 0, 0, 0, 2040000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000102',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0001'),
     NULL, 'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 18, 92000, 0, 0, 0, 1656000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),

    -- PO-0002
    ('b1100000-0000-4000-8000-000000000201',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0002'),
     NULL, 'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-BOTOX-100'),
     (SELECT id FROM master.units WHERE code = 'VIAL'), 8, 1250000, 0, 0, 0, 10000000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000202',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0002'),
     NULL, 'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-FILLER-HA'),
     (SELECT id FROM master.units WHERE code = 'VIAL'), 10, 950000, 0, 0, 0, 9500000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),

    -- PO-0003 (konversi PR-0003)
    ('b1100000-0000-4000-8000-000000000301',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'a1100000-0000-4000-8000-000000000301', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SERUM-VITC'), NULL,
     (SELECT id FROM master.units WHERE code = 'BOTTLE'), 30, 125000, 0, 0, 0, 3750000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000302',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'a1100000-0000-4000-8000-000000000302', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-ACNE-SPOT'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 40, 65000, 0, 0, 0, 2600000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000303',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'a1100000-0000-4000-8000-000000000303', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-COLLAGEN-BOX'), NULL,
     (SELECT id FROM master.units WHERE code = 'BOX'), 15, 175000, 0, 0, 0, 2625000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),

    -- PO-0004 (konversi PR-0004, diterima sebagian)
    ('b1100000-0000-4000-8000-000000000401',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     'a1100000-0000-4000-8000-000000000401', 'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     (SELECT id FROM master.units WHERE code = 'GR'), 5, 85000, 0, 0, 0, 425000, 5,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000402',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     'a1100000-0000-4000-8000-000000000402', 'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-NACL-100'),
     (SELECT id FROM master.units WHERE code = 'ML'), 10, 15000, 0, 0, 0, 150000, 0,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),

    -- PO-0005 (konversi PR-0005, diterima lengkap)
    ('b1100000-0000-4000-8000-000000000501',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     'a1100000-0000-4000-8000-000000000501', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 24, 85000, 0, 0, 0, 2040000, 24,
     (SELECT id FROM master.companies WHERE code = 'GLORY')),
    ('b1100000-0000-4000-8000-000000000502',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     'a1100000-0000-4000-8000-000000000502', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 18, 92000, 0, 0, 0, 1656000, 18,
     (SELECT id FROM master.companies WHERE code = 'GLORY'))
ON CONFLICT (id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 8. GOODS RECEIPT (2 RECEIVED + 1 DRAFT)
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.goods_receipts
    (id, goods_receipt_number, purchase_order_id, receiver_company_id, destination_outlet_id,
     courier_id, shipping_carrier_name, tracking_number, shipping_cost,
     shipping_cost_paid_by, cost_allocation_method, received_by_user_id, received_at,
     status, notes)
VALUES
    ('c1000000-0000-4000-8000-000000000001', 'GRN-202612-0001',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     (SELECT id FROM master.couriers WHERE code = 'CR-JNE'),
     'JNE Express', 'JNE-20261211-001', 125000, 'BUYER', 'BY_WEIGHT',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     '2026-12-11 08:30:00+07', 'RECEIVED',
     'Penerimaan sebagian bahan anestesi, ongkir dialokasikan berdasarkan berat.'),

    ('c1000000-0000-4000-8000-000000000002', 'GRN-202612-0002',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     (SELECT id FROM master.couriers WHERE code = 'CR-JNT'),
     'J&T Cargo', 'JNT-20261211-002', 195000, 'BUYER', 'BY_VOLUME',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     '2026-12-11 10:15:00+07', 'RECEIVED',
     'Penerimaan lengkap produk skincare, ongkir dialokasikan berdasarkan volume.'),

    ('c1000000-0000-4000-8000-000000000003', 'GRN-202612-0003',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     (SELECT id FROM master.couriers WHERE code = 'CR-INTERNAL'),
     'Armada Internal Klinik', NULL, 0, 'BUYER', 'BY_VALUE',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     '2026-12-11 11:00:00+07', 'DRAFT',
     'Draft penerimaan menunggu kedatangan barang.')
ON CONFLICT (goods_receipt_number) DO NOTHING;

INSERT INTO purchasing.goods_receipt_items
    (id, goods_receipt_id, purchase_order_item_id, item_type, product_id, ingredient_id,
     unit_id, quantity_ordered, quantity_received, quantity_accepted, quantity_rejected,
     batch_id, batch_number, expiry_date, rejection_reason, serial_numbers)
VALUES
    -- GRN-0001: ING-LIDOCAINE
    ('c1100000-0000-4000-8000-000000000101',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     'b1100000-0000-4000-8000-000000000401', 'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     (SELECT id FROM master.units WHERE code = 'GR'), 5, 5, 5, 0,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
        AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')),
     'BATCH-LIDO-202612', '2027-12-31', NULL, '[]'::jsonb),

    -- GRN-0002: dua produk skincare
    ('c1100000-0000-4000-8000-000000000201',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'b1100000-0000-4000-8000-000000000501', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 24, 24, 24, 0,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')),
     'BATCH-NIGHTGLOW-202612', '2027-06-30', NULL, '[]'::jsonb),
    ('c1100000-0000-4000-8000-000000000202',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'b1100000-0000-4000-8000-000000000502', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.units WHERE code = 'TUBE'), 18, 18, 18, 0,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')),
     'BATCH-SUNSPF-202612', '2027-06-30', NULL, '[]'::jsonb),

    -- GRN-0003: masih draft (belum ada batch)
    ('c1100000-0000-4000-8000-000000000301',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0003'),
     'b1100000-0000-4000-8000-000000000301', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SERUM-VITC'), NULL,
     (SELECT id FROM master.units WHERE code = 'BOTTLE'), 30, 30, 30, 0,
     NULL, 'BATCH-SERUM-202612', '2027-05-31', NULL, '[]'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 9. SINKRONISASI INVENTORI UNTUK GRN YANG SUDAH RECEIVED
-- -----------------------------------------------------------------------------
-- 9a. Batch barang (item_batches)
INSERT INTO inventory.item_batches
    (id, item_type, product_id, ingredient_id, batch_number, supplier_id, expiry_date, initial_quantity, is_active)
VALUES
    ('d1000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     'BATCH-LIDO-202612', (SELECT id FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
     '2027-12-31', 5, true),
    ('d1000000-0000-4000-8000-000000000002', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     'BATCH-NIGHTGLOW-202612', (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     '2027-06-30', 24, true),
    ('d1000000-0000-4000-8000-000000000003', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     'BATCH-SUNSPF-202612', (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     '2027-06-30', 18, true)
ON CONFLICT DO NOTHING;

-- 9b. Saldo per batch per outlet (batch_stocks)
INSERT INTO inventory.batch_stocks (id, batch_id, outlet_id, quantity, initial_quantity)
VALUES
    ('d1100000-0000-4000-8000-000000000001',
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
        AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 5, 5),
    ('d1100000-0000-4000-8000-000000000002',
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 24, 24),
    ('d1100000-0000-4000-8000-000000000003',
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 18, 18)
ON CONFLICT (batch_id, outlet_id) DO NOTHING;

-- 9c. Saldo agregat per item per outlet (product_stocks)
INSERT INTO inventory.product_stocks
    (id, item_type, product_id, ingredient_id, outlet_id, location_code, quantity, reserved_quantity, reorder_point)
VALUES
    ('d1200000-0000-4000-8000-000000000001', 'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 'MAIN', 5, 0, 2),
    ('d1200000-0000-4000-8000-000000000002', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 'MAIN', 24, 0, 6),
    ('d1200000-0000-4000-8000-000000000003', 'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 'MAIN', 18, 0, 6)
ON CONFLICT DO NOTHING;

-- 9d. Lapisan valuasi FIFO (valuation_layers)
INSERT INTO inventory.valuation_layers
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
SELECT 'f1000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL,
       (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
          AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')),
       5, 85000, 'FIFO'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.valuation_layers v
     WHERE v.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
                          AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'))
       AND v.outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'));

INSERT INTO inventory.valuation_layers
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
SELECT 'f1000000-0000-4000-8000-000000000002', 'PRODUCT',
       (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')),
       24, 85000, 'FIFO'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.valuation_layers v
     WHERE v.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
                          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'))
       AND v.outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'));

INSERT INTO inventory.valuation_layers
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method)
SELECT 'f1000000-0000-4000-8000-000000000003', 'PRODUCT',
       (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')),
       18, 92000, 'FIFO'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.valuation_layers v
     WHERE v.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
                          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'))
       AND v.outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'));

-- 9e. Mutasi stok penerimaan (stock_movements)
INSERT INTO inventory.stock_movements
    (id, movement_number, idempotency_key, outlet_id, movement_type, source_document_type,
     source_document_id, reference_number, created_by_user_id, posted_at, notes)
VALUES
    ('e1000000-0000-4000-8000-000000000001', 'GRN-202612-0001',
     'purchasing-grn-c1000000-0000-4000-8000-000000000001',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 'PURCHASE_RECEIPT', 'GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     'GRN-202612-0001',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     '2026-12-11 08:30:00+07', 'Penerimaan barang GRN-202612-0001'),
    ('e1000000-0000-4000-8000-000000000002', 'GRN-202612-0002',
     'purchasing-grn-c1000000-0000-4000-8000-000000000002',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 'PURCHASE_RECEIPT', 'GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'GRN-202612-0002',
     (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
     '2026-12-11 10:15:00+07', 'Penerimaan barang GRN-202612-0002')
ON CONFLICT DO NOTHING;

INSERT INTO inventory.stock_movement_details
    (id, stock_movement_id, item_type, product_id, ingredient_id, quantity, unit_cost, batch_id)
VALUES
    ('e1100000-0000-4000-8000-000000000101',
     (SELECT id FROM inventory.stock_movements WHERE idempotency_key = 'purchasing-grn-c1000000-0000-4000-8000-000000000001'),
     'INGREDIENT', NULL, (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     5, 85000,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
        AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'))),
    ('e1100000-0000-4000-8000-000000000201',
     (SELECT id FROM inventory.stock_movements WHERE idempotency_key = 'purchasing-grn-c1000000-0000-4000-8000-000000000002'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     24, 85000,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'))),
    ('e1100000-0000-4000-8000-000000000202',
     (SELECT id FROM inventory.stock_movements WHERE idempotency_key = 'purchasing-grn-c1000000-0000-4000-8000-000000000002'),
     'PRODUCT', (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
     18, 92000,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')))
ON CONFLICT (id) DO NOTHING;

-- 9f. Landed cost ongkir (cost_adjustments)
INSERT INTO inventory.cost_adjustments
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
     source_document_type, source_document_id, posted_by_user_id, notes)
SELECT 'f1100000-0000-4000-8000-000000000101', 'INGREDIENT', NULL,
       (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
          AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')),
       'FREIGHT', 125000, 'GOODS_RECEIPT',
       (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
       (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
       'Alokasi ongkos kirim GRN-202612-0001'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.cost_adjustments ca
     WHERE ca.source_document_id = (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001')
       AND ca.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
                           AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')));

INSERT INTO inventory.cost_adjustments
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
     source_document_type, source_document_id, posted_by_user_id, notes)
SELECT 'f1100000-0000-4000-8000-000000000201', 'PRODUCT',
       (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')),
       'FREIGHT', 130000, 'GOODS_RECEIPT',
       (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
       (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
       'Alokasi ongkos kirim GRN-202612-0002 (proporsi volume)'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.cost_adjustments ca
     WHERE ca.source_document_id = (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002')
       AND ca.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
                           AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')));

INSERT INTO inventory.cost_adjustments
    (id, item_type, product_id, ingredient_id, outlet_id, batch_id, adjustment_type, amount,
     source_document_type, source_document_id, posted_by_user_id, notes)
SELECT 'f1100000-0000-4000-8000-000000000202', 'PRODUCT',
       (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50'), NULL,
       (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
       (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
          AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')),
       'FREIGHT', 65000, 'GOODS_RECEIPT',
       (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
       (SELECT id FROM iam.users WHERE username = 'inventory.manager'),
       'Alokasi ongkos kirim GRN-202612-0002 (proporsi volume)'
 WHERE NOT EXISTS (
    SELECT 1 FROM inventory.cost_adjustments ca
     WHERE ca.source_document_id = (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002')
       AND ca.batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-SUNSPF-202612'
                           AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-SUN-SPF50')));

-- -----------------------------------------------------------------------------
-- 10. FAKTUR PEMASOK (VENDOR BILL) & THREE-WAY MATCHING
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.vendor_bills
    (id, vendor_bill_number, vendor_invoice_number, purchase_order_id, vendor_id, buyer_company_id,
     bill_date, due_date, subtotal_amount, tax_amount, shipping_fee_amount, total_amount, credited_amount,
     payment_status, created_by_user_id, created_at, updated_at)
VALUES
    ('f1000000-0000-4000-8000-000000000001', 'BILL-202612-0001', 'INV-MDK-202612-001',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     '2026-12-11', '2026-12-25', 3696000, 0, 0, 3696000, 0, 'UNPAID',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     '2026-12-11 13:30:00+07', '2026-12-11 13:30:00+07'),

    ('f1000000-0000-4000-8000-000000000002', 'BILL-202612-0002', 'INV-AES-202612-014',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     '2026-12-11', '2026-12-15', 425000, 0, 0, 425000, 0, 'PARTIALLY_PAID',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     '2026-12-11 14:00:00+07', '2026-12-11 14:00:00+07'),

    ('f1000000-0000-4000-8000-000000000003', 'BILL-202612-0003', 'INV-MDK-202612-007',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     '2026-12-11', '2026-12-18', 8975000, 0, 0, 8975000, 0, 'UNPAID',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     '2026-12-11 15:10:00+07', '2026-12-11 15:10:00+07')
ON CONFLICT (vendor_bill_number) DO NOTHING;

INSERT INTO purchasing.three_way_matches
    (id, vendor_bill_id, purchase_order_id, goods_receipt_id,
     is_quantity_matched, is_price_matched, is_tax_matched, match_status,
     price_variance_amount, quantity_variance, discrepancy_notes,
     verified_by_user_id, verified_at, created_at)
VALUES
    ('f1100000-0000-4000-8000-000000000001',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0001'),
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     true, true, true, 'MATCHED', 0, 0, NULL, NULL, NULL, '2026-12-11 13:30:00+07'),

    ('f1100000-0000-4000-8000-000000000002',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0002'),
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     false, true, true, 'DISCREPANCY', 0, 10,
     'Menunggu penerimaan 10 ML Natrium Klorida dari PO-202612-0004.',
     NULL, NULL, '2026-12-11 14:00:00+07'),

    ('f1100000-0000-4000-8000-000000000003',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0003'),
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     NULL,
     false, false, false, 'DISCREPANCY', 8975000, 85,
     'GRN-202612-0003 masih berstatus draf sehingga barang belum masuk stok dan faktur belum dapat dicocokkan.',
     NULL, NULL, '2026-12-11 15:10:00+07')
ON CONFLICT (vendor_bill_id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 10b. NOTA DEBIT / RETUR PEMBELIAN (DEBIT NOTE)
-- DN-202612-0001 sudah disetujui vendor (memotong utang BILL-202612-0002),
-- DN-202612-0002 masih DRAFT sehingga siap diterbitkan dari UI.
-- Stok batch LIDO dikurangi tepat sekali lewat guard idempotency_key.
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.debit_notes
    (id, debit_note_number, vendor_id, buyer_company_id, outlet_id, goods_receipt_id, vendor_bill_id,
     return_reason, status, total_amount, tax_amount, notes, created_by_user_id, created_at, updated_at)
VALUES
    ('d2000000-0000-4000-8000-000000000001', 'DN-202612-0001',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0002'),
     'DAMAGED_GOODS', 'ACCEPTED_BY_VENDOR', 150000, 0,
     'Satu vial Lidocaine pecah saat inspeksi dan telah disetujui vendor sebagai pengurang tagihan.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     '2026-12-11 16:20:00+07', '2026-12-11 16:45:00+07'),

    ('d2000000-0000-4000-8000-000000000002', 'DN-202612-0002',
     (SELECT id FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
     (SELECT id FROM master.companies WHERE code = 'GLORY'),
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'),
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0001'),
     'DAMAGED_GOODS', 'DRAFT', 170000, 0,
     'Dua botol Night Glow kemasan rusak, menunggu penerbitan nota debit ke pemasok.',
     (SELECT id FROM iam.users WHERE username = 'superadmin'),
     '2026-12-11 17:05:00+07', '2026-12-11 17:05:00+07')
ON CONFLICT (debit_note_number) DO NOTHING;

INSERT INTO purchasing.debit_note_items
    (id, debit_note_id, item_type, product_id, ingredient_id, unit_id, batch_id,
     quantity_returned, unit_price, subtotal_amount, batch_number, notes, created_at)
VALUES
    ('d2100000-0000-4000-8000-000000000001',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0001'),
     'INGREDIENT', NULL,
     (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
     (SELECT id FROM master.units WHERE code = 'GR'),
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
        AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')),
     1, 150000, 150000, 'BATCH-LIDO-202612', 'Vial pecah saat inspeksi',
     '2026-12-11 16:20:00+07'),

    ('d2100000-0000-4000-8000-000000000002',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0002'),
     'PRODUCT',
     (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'), NULL,
     (SELECT unit_id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'),
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-NIGHTGLOW-202612'
        AND product_id = (SELECT id FROM master.products WHERE sku = 'PRD-NIGHT-GLOW')),
     2, 85000, 170000, 'BATCH-NIGHTGLOW-202612', 'Kemasan botol penyok saat diterima',
     '2026-12-11 17:05:00+07')
ON CONFLICT (id) DO NOTHING;

-- Mutasi PURCHASE_RETURN untuk DN-202612-0001; semua update stok hanya berjalan
-- bila baris mutasi benar-benar baru disisipkan (idempotent saat seed diulang).
WITH ins AS (
    INSERT INTO inventory.stock_movements
        (id, movement_number, idempotency_key, outlet_id, movement_type, source_document_type,
         source_document_id, reference_number, created_by_user_id, posted_at, notes)
    VALUES
        ('d2200000-0000-4000-8000-000000000001', 'DN-202612-0001',
         'purchasing-dn-d2000000-0000-4000-8000-000000000001',
         (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 'PURCHASE_RETURN', 'DEBIT_NOTE',
         (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0001'),
         'DN-202612-0001',
         (SELECT id FROM iam.users WHERE username = 'superadmin'),
         '2026-12-11 16:45:00+07',
         'Retur satu vial Lidocaine rusak ke pemasok')
    ON CONFLICT (idempotency_key) DO NOTHING
    RETURNING id
), detail AS (
    INSERT INTO inventory.stock_movement_details
        (id, stock_movement_id, item_type, product_id, ingredient_id, quantity, unit_cost, batch_id)
    SELECT 'd2210000-0000-4000-8000-000000000001', ins.id, 'INGREDIENT', NULL,
           (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
           1, 85000,
           (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
              AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'))
      FROM ins
    ON CONFLICT (id) DO NOTHING
    RETURNING 1
), upd_batch AS (
    UPDATE inventory.batch_stocks
       SET quantity = quantity - 1, updated_at = NOW()
     WHERE batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
                        AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'))
       AND outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01')
       AND quantity >= 1
       AND EXISTS (SELECT 1 FROM ins)
    RETURNING 1
), upd_stock AS (
    UPDATE inventory.product_stocks
       SET quantity = quantity - 1, updated_at = NOW()
     WHERE ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE')
       AND outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01')
       AND location_code = 'MAIN'
       AND quantity >= 1
       AND EXISTS (SELECT 1 FROM ins)
    RETURNING 1
), upd_valuation AS (
    UPDATE inventory.valuation_layers
       SET quantity_remaining = quantity_remaining - 1
     WHERE id = (
        SELECT id FROM inventory.valuation_layers
         WHERE batch_id = (SELECT id FROM inventory.item_batches WHERE batch_number = 'BATCH-LIDO-202612'
                            AND ingredient_id = (SELECT id FROM master.ingredients WHERE code = 'ING-LIDOCAINE'))
           AND outlet_id = (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01')
           AND quantity_remaining >= 1
         ORDER BY received_at ASC NULLS LAST, created_at ASC
         LIMIT 1)
       AND EXISTS (SELECT 1 FROM ins)
    RETURNING 1
)
SELECT 1;

UPDATE purchasing.goods_receipts gr
   SET status = 'RETURNED_PARTIAL', updated_at = NOW()
 WHERE gr.goods_receipt_number = 'GRN-202612-0001'
   AND gr.status = 'RECEIVED'
   AND EXISTS (
        SELECT 1 FROM inventory.stock_movements sm
         WHERE sm.idempotency_key = 'purchasing-dn-d2000000-0000-4000-8000-000000000001');

-- Selaraskan credited_amount faktur dengan total nota debit yang sudah disetujui.
UPDATE purchasing.vendor_bills vb
   SET credited_amount = sub.total_amount,
       payment_status = CASE WHEN sub.total_amount >= vb.total_amount THEN 'PAID' ELSE vb.payment_status END,
       updated_at = NOW()
  FROM (
        SELECT vendor_bill_id, SUM(total_amount) AS total_amount
          FROM purchasing.debit_notes
         WHERE vendor_bill_id IS NOT NULL
           AND status IN ('ACCEPTED_BY_VENDOR', 'REFUNDED')
         GROUP BY vendor_bill_id
       ) sub
 WHERE vb.id = sub.vendor_bill_id;

-- -----------------------------------------------------------------------------
-- 11. AUDIT TRAIL (CREATED / SUBMITTED / APPROVED / REJECTED / POSTED)
-- Insert bersifat anti-join: baris yang sudah ada (termasuk aksi live pengguna)
-- tidak pernah dihapus/diduplikasi saat seeder dijalankan ulang.
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.purchasing_audit_logs
    (entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values, created_at)
SELECT v.entity_type, v.entity_id, v.action,
       (SELECT id FROM iam.users WHERE username = v.actor),
       (SELECT full_name FROM iam.users WHERE username = v.actor),
       v.outlet_id, v.reason, NULL,
       v.new_values::jsonb, v.created_at
  FROM (VALUES
    -- Purchase Request lifecycle
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0001'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0001', 'status', 'DRAFT'),
     '2026-12-08 09:15:00+07'::timestamptz),

    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0002'),
     'CREATED', 'bagas.wicaksono',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0002', 'status', 'DRAFT'),
     '2026-12-09 10:20:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0002'),
     'SUBMITTED', 'bagas.wicaksono',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 'Permintaan mendesak tindakan injeksi',
     jsonb_build_object('document_number', 'PR-202612-0002', 'status', 'SUBMITTED'),
     '2026-12-09 10:25:00+07'::timestamptz),

    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0003', 'status', 'DRAFT'),
     '2026-12-09 08:40:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'SUBMITTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0003', 'status', 'SUBMITTED'),
     '2026-12-09 08:50:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0003', 'status', 'APPROVED'),
     '2026-12-09 14:10:00+07'::timestamptz),

    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'CREATED', 'citra.halimah',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0004', 'status', 'DRAFT'),
     '2026-12-09 07:30:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'SUBMITTED', 'citra.halimah',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 'Stok anestesi kritis',
     jsonb_build_object('document_number', 'PR-202612-0004', 'status', 'SUBMITTED'),
     '2026-12-09 07:35:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0004'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0004', 'status', 'APPROVED'),
     '2026-12-09 09:05:00+07'::timestamptz),

    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0005', 'status', 'DRAFT'),
     '2026-12-10 07:45:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'SUBMITTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0005', 'status', 'SUBMITTED'),
     '2026-12-10 07:50:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0005'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0005', 'status', 'APPROVED'),
     '2026-12-10 08:20:00+07'::timestamptz),

    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0006'),
     'CREATED', 'dwi.ramadhan',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0006', 'status', 'DRAFT'),
     '2026-12-10 14:10:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0006'),
     'SUBMITTED', 'dwi.ramadhan',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PR-202612-0006', 'status', 'SUBMITTED'),
     '2026-12-10 14:15:00+07'::timestamptz),
    ('PURCHASE_REQUEST',
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0006'),
     'REJECTED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     'Anggaran perangkat demo dialihkan ke periode Januari 2027.',
     jsonb_build_object('document_number', 'PR-202612-0006', 'status', 'REJECTED'),
     '2026-12-10 15:00:00+07'::timestamptz),

    -- Purchase Order lifecycle
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0001'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0001', 'status', 'DRAFT'),
     '2026-12-10 09:00:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0002'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0002', 'status', 'DRAFT'),
     '2026-12-10 09:30:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0002'),
     'SUBMITTED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0002', 'status', 'SUBMITTED'),
     '2026-12-10 09:35:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), 'Konversi dari PR-202612-0003',
     jsonb_build_object('document_number', 'PO-202612-0003', 'status', 'DRAFT'),
     '2026-12-09 15:10:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'SUBMITTED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0003', 'status', 'SUBMITTED'),
     '2026-12-09 15:20:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0003'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0003', 'status', 'APPROVED'),
     '2026-12-09 16:00:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), 'Konversi dari PR-202612-0004',
     jsonb_build_object('document_number', 'PO-202612-0004', 'status', 'DRAFT'),
     '2026-12-10 10:00:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     'SUBMITTED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0004', 'status', 'SUBMITTED'),
     '2026-12-10 10:10:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0004', 'status', 'APPROVED'),
     '2026-12-10 10:30:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), 'Konversi dari PR-202612-0005',
     jsonb_build_object('document_number', 'PO-202612-0005', 'status', 'DRAFT'),
     '2026-12-10 12:30:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     'SUBMITTED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0005', 'status', 'SUBMITTED'),
     '2026-12-10 12:40:00+07'::timestamptz),
    ('PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0005'),
     'APPROVED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'PO-202612-0005', 'status', 'APPROVED'),
     '2026-12-10 13:00:00+07'::timestamptz),

    -- Goods Receipt lifecycle
    ('GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0001', 'status', 'DRAFT'),
     '2026-12-11 08:10:00+07'::timestamptz),
    ('GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     'POSTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0001', 'status', 'RECEIVED',
                        'shipping_cost', 125000, 'cost_allocation_method', 'BY_WEIGHT'),
     '2026-12-11 08:30:00+07'::timestamptz),
    ('ITEM_BATCH',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0001'),
     'POSTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0001', 'batch_number', 'BATCH-LIDO-202612',
                        'item_name', 'Lidocaine Topical Anesthetic Cream 5%', 'item_code', 'ING-LIDOCAINE'),
     '2026-12-11 08:30:00+07'::timestamptz),

    ('GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0002', 'status', 'DRAFT'),
     '2026-12-11 10:00:00+07'::timestamptz),
    ('GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'POSTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0002', 'status', 'RECEIVED',
                        'shipping_cost', 195000, 'cost_allocation_method', 'BY_VOLUME'),
     '2026-12-11 10:15:00+07'::timestamptz),
    ('ITEM_BATCH',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'POSTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0002', 'batch_number', 'BATCH-NIGHTGLOW-202612',
                        'item_name', 'Eudora Brightening Night Cream 15gr', 'item_code', 'PRD-NIGHT-GLOW'),
     '2026-12-11 10:15:00+07'::timestamptz),
    ('ITEM_BATCH',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0002'),
     'POSTED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0002', 'batch_number', 'BATCH-SUNSPF-202612',
                        'item_name', 'Eudora UV Shield Matte Sunscreen SPF 50+ 30gr', 'item_code', 'PRD-SUN-SPF50'),
     '2026-12-11 10:15:00+07'::timestamptz),

    ('GOODS_RECEIPT',
     (SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = 'GRN-202612-0003'),
     'CREATED', 'inventory.manager',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'GRN-202612-0003', 'status', 'DRAFT'),
     '2026-12-11 11:00:00+07'::timestamptz),

    -- Vendor Bill & Three-Way Matching lifecycle
    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0001'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'BILL-202612-0001',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
                        'purchase_order_number', 'PO-202612-0005',
                        'match_status', 'MATCHED', 'total_amount', 3696000),
     '2026-12-11 13:30:00+07'::timestamptz),
    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0001'),
     'MATCHED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'BILL-202612-0001',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
                        'purchase_order_number', 'PO-202612-0005',
                        'match_status', 'MATCHED', 'price_variance_amount', 0, 'quantity_variance', 0),
     '2026-12-11 13:30:00+07'::timestamptz),

    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0002'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'BILL-202612-0002',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
                        'purchase_order_number', 'PO-202612-0004',
                        'match_status', 'DISCREPANCY', 'total_amount', 425000),
     '2026-12-11 14:00:00+07'::timestamptz),
    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0002'),
     'DISCREPANCY', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'),
     'Kuantitas tagihan belum sesuai karena sebagian barang belum diterima.',
     jsonb_build_object('document_number', 'BILL-202612-0002',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
                        'purchase_order_number', 'PO-202612-0004',
                        'match_status', 'DISCREPANCY', 'quantity_variance', 10),
     '2026-12-11 14:00:00+07'::timestamptz),

    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0003'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'), NULL,
     jsonb_build_object('document_number', 'BILL-202612-0003',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
                        'purchase_order_number', 'PO-202612-0003',
                        'match_status', 'DISCREPANCY', 'total_amount', 8975000),
     '2026-12-11 15:10:00+07'::timestamptz),
    ('VENDOR_BILL',
     (SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = 'BILL-202612-0003'),
     'DISCREPANCY', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-BKS-01'),
     'Penerimaan barang masih draf sehingga belum ada kuantitas yang dapat dicocokkan.',
     jsonb_build_object('document_number', 'BILL-202612-0003',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
                        'purchase_order_number', 'PO-202612-0003',
                        'match_status', 'DISCREPANCY', 'price_variance_amount', 8975000, 'quantity_variance', 85),
     '2026-12-11 15:10:00+07'::timestamptz),

    -- Debit Note / Retur Pembelian lifecycle
    ('DEBIT_NOTE',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0001'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'DN-202612-0001',
                        'status', 'DRAFT', 'return_reason', 'DAMAGED_GOODS',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-AESTHETIC'),
                        'total_amount', 150000, 'item_count', 1),
     '2026-12-11 16:20:00+07'::timestamptz),
    ('DEBIT_NOTE',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0001'),
     'ISSUED_TO_VENDOR', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'DN-202612-0001',
                        'status', 'ISSUED_TO_VENDOR',
                        'batch_number', 'BATCH-LIDO-202612',
                        'item_name', (SELECT name FROM master.ingredients WHERE code = 'ING-LIDOCAINE'),
                        'item_code', 'ING-LIDOCAINE',
                        'quantity_returned', 1, 'stock_reduced', true),
     '2026-12-11 16:45:00+07'::timestamptz),
    ('DEBIT_NOTE',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0001'),
     'ACCEPTED_BY_VENDOR', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), NULL,
     jsonb_build_object('document_number', 'DN-202612-0001',
                        'status', 'ACCEPTED_BY_VENDOR',
                        'vendor_bill_number', 'BILL-202612-0002',
                        'total_amount', 150000, 'bill_credited', true),
     '2026-12-11 16:50:00+07'::timestamptz),
    ('DEBIT_NOTE',
     (SELECT id FROM purchasing.debit_notes WHERE debit_note_number = 'DN-202612-0002'),
     'CREATED', 'superadmin',
     (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-02'), NULL,
     jsonb_build_object('document_number', 'DN-202612-0002',
                        'status', 'DRAFT', 'return_reason', 'DAMAGED_GOODS',
                        'batch_number', 'BATCH-NIGHTGLOW-202612',
                        'item_name', (SELECT name FROM master.products WHERE sku = 'PRD-NIGHT-GLOW'),
                        'item_code', 'PRD-NIGHT-GLOW',
                        'vendor_name', (SELECT name FROM master.vendors WHERE vendor_code = 'VND-MEDIKA'),
                        'total_amount', 170000, 'item_count', 1),
     '2026-12-11 17:05:00+07'::timestamptz)
  ) AS v(entity_type, entity_id, action, actor, outlet_id, reason, new_values, created_at)
 WHERE NOT EXISTS (
    SELECT 1
      FROM purchasing.purchasing_audit_logs l
     WHERE l.entity_type = v.entity_type
       AND l.entity_id = v.entity_id
       AND (l.action = v.action OR (v.action = 'SUBMITTED' AND l.action = 'SUBMIT'))
       AND COALESCE(l.new_values->>'item_code', '') = COALESCE(v.new_values::jsonb->>'item_code', '')
       AND COALESCE(l.new_values->>'batch_number', '') = COALESCE(v.new_values::jsonb->>'batch_number', '')
 );

COMMIT;
