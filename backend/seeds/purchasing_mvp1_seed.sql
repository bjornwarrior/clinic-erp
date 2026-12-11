-- =============================================================================
-- SEEDER MODUL PENGADAAN (MVP-1) — IDEMPOTEN
-- Menyiapkan master pendukung (departemen, pemasok, dimensi fisik item) agar
-- alur Purchase Request → Purchase Order → Goods Receipt dapat diuji end-to-end.
-- =============================================================================

BEGIN;

-- 1. Departemen pengadaan & operasional per perusahaan.
INSERT INTO master.departments (company_id, code, name, cost_center_code, is_active)
SELECT c.id, 'PURCHASING', 'Departemen Pengadaan', 'CC-PROC', true
  FROM master.companies c
 WHERE c.code = 'GLORY'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    cost_center_code = EXCLUDED.cost_center_code,
    is_active = true;

INSERT INTO master.departments (company_id, code, name, cost_center_code, is_active)
SELECT c.id, 'CLINIC-OPS', 'Operasional Klinik', 'CC-OPS', true
  FROM master.companies c
 WHERE c.code = 'GLORY'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    cost_center_code = EXCLUDED.cost_center_code,
    is_active = true;

INSERT INTO master.departments (company_id, code, name, cost_center_code, is_active)
SELECT c.id, 'WIJAYA-OPS', 'Operasional Wijaya', 'CC-WJY', true
  FROM master.companies c
 WHERE c.code = 'WIJAYA'
ON CONFLICT (code) DO UPDATE SET
    company_id = EXCLUDED.company_id,
    name = EXCLUDED.name,
    cost_center_code = EXCLUDED.cost_center_code,
    is_active = true;

-- 2. Pemasok resmi.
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

-- 3. Dimensi fisik item (dipakai metode alokasi ongkir BY_WEIGHT / BY_VOLUME).
UPDATE master.products
   SET weight_gram = CASE
        WHEN product_type IN ('DEVICE_RETAIL') THEN 350.0000
        WHEN product_type IN ('PHARMACY') THEN 120.0000
        ELSE 80.0000
       END,
       volume_cubic_centimeter = CASE
        WHEN product_type IN ('DEVICE_RETAIL') THEN 900.0000
        WHEN product_type IN ('PHARMACY') THEN 150.0000
        ELSE 100.0000
       END,
       updated_at = CURRENT_TIMESTAMP
 WHERE weight_gram = 0 OR volume_cubic_centimeter = 0;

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
 WHERE weight_gram = 0 OR volume_cubic_centimeter = 0;

-- 4. Informasi kontak kurir (kolom baru PRD-015).
UPDATE master.couriers
   SET contact_person_name = COALESCE(contact_person_name, 'Layanan Pengiriman'),
       phone_number = COALESCE(phone_number, '021-5550999'),
       email_address = COALESCE(email_address, 'ops@kurir.co.id')
 WHERE contact_person_name IS NULL OR phone_number IS NULL OR email_address IS NULL;

COMMIT;
