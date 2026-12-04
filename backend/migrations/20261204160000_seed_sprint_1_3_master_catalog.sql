-- =============================================================================
-- SEEDER: SPRINT 1.3 — MASTER CATALOG & AUDIT LOGS
-- Aligned with : 20261204150000_sprint_1_3_master_catalog.up.sql
-- =============================================================================

BEGIN;

DO $$
DECLARE
    -- Referensi Lintas Skema
    v_user_id UUID;
    v_currency_id INT;
    v_tax_id INT;
    v_outlet_id INT;

    -- 1. Units
    u_pcs INT;
    u_box INT;
    u_ml INT;
    u_gr INT;
    u_vial INT;
    u_syringe INT;
    u_sesi INT;
    u_tube INT;
    u_bottle INT;
    u_pack INT;

    -- 2. Categories & Brands
    cat_prd_skin INT;
    cat_prd_pharm INT;
    cat_prd_dev INT;
    cat_ing_inj INT;
    cat_ing_top INT;
    cat_ing_disp INT;
    cat_trt_laser INT;
    cat_trt_inj INT;
    cat_trt_facial INT;
    cat_adm_fee INT;
    cat_pkg_glow INT;
    cat_mbr_vip INT;

    brd_eudora INT;
    brd_allergan INT;
    brd_galderma INT;
    brd_meso INT;
    brd_terumo INT;

    -- 3. Products
    prd_night_cream INT;
    prd_sunscreen INT;
    prd_serum_vitc INT;
    prd_acne_gel INT;
    prd_led_mask INT;
    prd_collagen_box INT;

    -- 4. Ingredients
    ing_botox INT;
    ing_filler INT;
    ing_lidocaine INT;
    ing_nacl INT;
    ing_syringe INT;
    ing_meso_sol INT;
    ing_gauze INT;

    -- 5. Treatments
    trt_pico INT;
    trt_botox INT;
    trt_filler INT;
    trt_hydra INT;
    trt_meso INT;

    -- 6. Administration Fees
    adm_consult INT;
    adm_booking INT;
    adm_reg INT;
    adm_voucher INT;

    -- 7. Packages & Benefits
    pkg_glow INT;
    pkg_contour INT;
    pben_glow_trt INT;
    pben_glow_prd INT;
    pben_contour_inj INT;

    -- 8. Memberships & Benefits
    mbr_glow_3m INT;
    mbr_vip_6m INT;
    mben_glow_monthly INT;
    mben_glow_m1 INT;
    mben_glow_m3 INT;
    mben_vip_monthly INT;
BEGIN
    -- =========================================================================
    -- 0. RESOLVE REFERENSI EKSISTING (USER IAM, CURRENCY, TAX, OUTLET)
    -- =========================================================================
    IF to_regclass('iam.users') IS NOT NULL THEN
        SELECT id INTO v_user_id FROM iam.users ORDER BY created_at ASC LIMIT 1;
    END IF;

    SELECT id INTO v_currency_id FROM master.currencies WHERE code = 'IDR' LIMIT 1;
    IF v_currency_id IS NULL THEN
        SELECT id INTO v_currency_id FROM master.currencies WHERE is_active = true ORDER BY id ASC LIMIT 1;
    END IF;

    SELECT id INTO v_tax_id FROM master.tax_rates WHERE is_active = true ORDER BY id ASC LIMIT 1;
    SELECT id INTO v_outlet_id FROM master.outlets WHERE is_active = true ORDER BY id ASC LIMIT 1;

    -- =========================================================================
    -- 1. MASTER UNITS & UNIT CONVERSIONS
    -- =========================================================================
    INSERT INTO master.units (code, name, symbol, is_active) VALUES
        ('PCS',     'Pieces',        'pcs',     true),
        ('BOX',     'Box',           'box',     true),
        ('ML',      'Milliliter',    'ml',      true),
        ('GR',      'Gram',          'gr',      true),
        ('VIAL',    'Vial',          'vial',    true),
        ('SYRINGE', 'Syringe',       'syringe', true),
        ('SESI',    'Sesi Tindakan', 'sesi',    true),
        ('TUBE',    'Tube',          'tube',    true),
        ('BOTTLE',  'Botol',         'btl',     true),
        ('PACK',    'Pack',          'pack',    true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO u_pcs     FROM master.units WHERE code = 'PCS';
    SELECT id INTO u_box     FROM master.units WHERE code = 'BOX';
    SELECT id INTO u_ml      FROM master.units WHERE code = 'ML';
    SELECT id INTO u_gr      FROM master.units WHERE code = 'GR';
    SELECT id INTO u_vial    FROM master.units WHERE code = 'VIAL';
    SELECT id INTO u_syringe FROM master.units WHERE code = 'SYRINGE';
    SELECT id INTO u_sesi    FROM master.units WHERE code = 'SESI';
    SELECT id INTO u_tube    FROM master.units WHERE code = 'TUBE';
    SELECT id INTO u_bottle  FROM master.units WHERE code = 'BOTTLE';
    SELECT id INTO u_pack    FROM master.units WHERE code = 'PACK';

    INSERT INTO master.unit_conversions (from_unit_id, to_unit_id, factor, is_active) VALUES
        (u_box,    u_vial,    10.0000,  true),
        (u_box,    u_syringe, 100.0000, true),
        (u_pack,   u_pcs,     50.0000,  true),
        (u_bottle, u_ml,      100.0000, true)
    ON CONFLICT (from_unit_id, to_unit_id) DO NOTHING;

    -- =========================================================================
    -- 2. MASTER BRANDS & CATALOG CATEGORIES
    -- =========================================================================
    INSERT INTO master.brands (code, name, is_active) VALUES
        ('BRD-EUDORA',      'Eudora Derma Lab',    true),
        ('BRD-ALLERGAN',    'Allergan Aesthetics', true),
        ('BRD-GALDERMA',    'Galderma',            true),
        ('BRD-MESOESTETIC', 'Mesoestetic',         true),
        ('BRD-TERUMO',      'Terumo Medical',      true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO brd_eudora   FROM master.brands WHERE code = 'BRD-EUDORA';
    SELECT id INTO brd_allergan FROM master.brands WHERE code = 'BRD-ALLERGAN';
    SELECT id INTO brd_galderma FROM master.brands WHERE code = 'BRD-GALDERMA';
    SELECT id INTO brd_meso     FROM master.brands WHERE code = 'BRD-MESOESTETIC';
    SELECT id INTO brd_terumo   FROM master.brands WHERE code = 'BRD-TERUMO';

    INSERT INTO master.catalog_categories (domain_type, code, name, is_active) VALUES
        ('PRODUCT',    'CAT-PRD-SKINCARE', 'Skincare & Homecare',       true),
        ('PRODUCT',    'CAT-PRD-PHARMACY', 'Prescription Cream & Meds', true),
        ('PRODUCT',    'CAT-PRD-DEVICE',   'Beauty Devices & Tools',    true),
        ('INGREDIENT', 'CAT-ING-INJECT',   'Injectable & Filler',       true),
        ('INGREDIENT', 'CAT-ING-TOPICAL',  'Topical & Anesthetic',      true),
        ('INGREDIENT', 'CAT-ING-DISP',     'Medical Disposables',       true),
        ('TREATMENT',  'CAT-TRT-LASER',    'Laser & Light Therapy',     true),
        ('TREATMENT',  'CAT-TRT-INJECT',   'Aesthetic Injection',       true),
        ('TREATMENT',  'CAT-TRT-FACIAL',   'Medical Facial & Peel',     true),
        ('ADMIN_FEE',  'CAT-ADM-CLINIC',   'Clinic Service & Booking',  true),
        ('PACKAGE',    'CAT-PKG-GLOW',     'Glowing & Contour Package', true),
        ('MEMBERSHIP', 'CAT-MBR-VIP',      'VIP Aesthetic Membership',  true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO cat_prd_skin   FROM master.catalog_categories WHERE code = 'CAT-PRD-SKINCARE';
    SELECT id INTO cat_prd_pharm  FROM master.catalog_categories WHERE code = 'CAT-PRD-PHARMACY';
    SELECT id INTO cat_prd_dev    FROM master.catalog_categories WHERE code = 'CAT-PRD-DEVICE';
    SELECT id INTO cat_ing_inj    FROM master.catalog_categories WHERE code = 'CAT-ING-INJECT';
    SELECT id INTO cat_ing_top    FROM master.catalog_categories WHERE code = 'CAT-ING-TOPICAL';
    SELECT id INTO cat_ing_disp   FROM master.catalog_categories WHERE code = 'CAT-ING-DISP';
    SELECT id INTO cat_trt_laser  FROM master.catalog_categories WHERE code = 'CAT-TRT-LASER';
    SELECT id INTO cat_trt_inj    FROM master.catalog_categories WHERE code = 'CAT-TRT-INJECT';
    SELECT id INTO cat_trt_facial FROM master.catalog_categories WHERE code = 'CAT-TRT-FACIAL';
    SELECT id INTO cat_adm_fee    FROM master.catalog_categories WHERE code = 'CAT-ADM-CLINIC';
    SELECT id INTO cat_pkg_glow   FROM master.catalog_categories WHERE code = 'CAT-PKG-GLOW';
    SELECT id INTO cat_mbr_vip    FROM master.catalog_categories WHERE code = 'CAT-MBR-VIP';

    -- =========================================================================
    -- 3. MASTER PRODUCTS (BARANG DIJUAL + KONFIGURASI PRE-ORDER)
    -- =========================================================================
    INSERT INTO master.products (
        sku, barcode, name, description, product_type,
        category_id, brand_id, unit_id,
        is_tracked_serial, is_tracked_batch, is_recipe, requires_prescription,
        is_preorder, preorder_lead_time_days, min_stock_alert, is_active
    ) VALUES
        ('PRD-NIGHT-GLOW',   '899001100001', 'Eudora Brightening Night Cream 15gr',
         'Krim malam racikan pencerah dengan Niacinamide & Tranexamic Acid.', 'PHARMACY',
         cat_prd_pharm, brd_eudora, u_tube, false, true, true, true, false, NULL, 15.0000, true),

        ('PRD-SUN-SPF50',    '899001100002', 'Eudora UV Shield Matte Sunscreen SPF 50+ 30gr',
         'Tabir surya broad-spectrum ringan non-comedogenic untuk pemakaian harian.', 'RETAIL',
         cat_prd_skin, brd_eudora, u_tube, false, true, false, false, false, NULL, 25.0000, true),

        ('PRD-SERUM-VITC',   '899001100003', 'Eudora Hyalu-C Radiance Serum 30ml',
         'Serum antioksidan Vitamin C stabil dan Hyaluronic Acid.', 'RETAIL',
         cat_prd_skin, brd_eudora, u_bottle, false, true, false, false, false, NULL, 20.0000, true),

        ('PRD-ACNE-SPOT',    '899001100004', 'Eudora Calming Acne Spot Gel 10gr',
         'Gel totol jerawat aktif dengan Salicylic Acid & Centella.', 'PHARMACY',
         cat_prd_pharm, brd_eudora, u_tube, false, true, false, true, false, NULL, 15.0000, true),

        ('PRD-LED-MASK',     '899001100005', 'Eudora Pro Home LED Light Therapy Mask',
         'Perangkat terapi cahaya merah & biru untuk perawatan di rumah (Pre-Order 14 hari).', 'DEVICE_RETAIL',
         cat_prd_dev, brd_eudora, u_pcs, true, false, false, false, true, 14, 2.0000, true),

        ('PRD-COLLAGEN-BOX', '899001100006', 'Eudora Marine Collagen Peptide Drink (10 Sachet)',
         'Minuman kolagen peptida batch segar (Pre-Order 7 hari).', 'RETAIL',
         cat_prd_skin, brd_eudora, u_box, false, true, false, false, true, 7, 10.0000, true)
    ON CONFLICT (sku) DO NOTHING;

    SELECT id INTO prd_night_cream  FROM master.products WHERE sku = 'PRD-NIGHT-GLOW';
    SELECT id INTO prd_sunscreen    FROM master.products WHERE sku = 'PRD-SUN-SPF50';
    SELECT id INTO prd_serum_vitc   FROM master.products WHERE sku = 'PRD-SERUM-VITC';
    SELECT id INTO prd_acne_gel     FROM master.products WHERE sku = 'PRD-ACNE-SPOT';
    SELECT id INTO prd_led_mask     FROM master.products WHERE sku = 'PRD-LED-MASK';
    SELECT id INTO prd_collagen_box FROM master.products WHERE sku = 'PRD-COLLAGEN-BOX';

    -- =========================================================================
    -- 4. MASTER INGREDIENTS (BAHAN BAKU & CONSUMABLES MEDIS)
    -- =========================================================================
    INSERT INTO master.ingredients (
        code, barcode, name, description, ingredient_type,
        category_id, brand_id, unit_id,
        is_tracked_batch, is_tracked_expiry, requires_cold_chain, requires_doctor_approval,
        min_stock_alert, is_active
    ) VALUES
        ('ING-BOTOX-100',     '899002200001', 'Botulinum Toxin Type A 100U (Allergan)',
         'Sediaan neuromodulator 100 Unit wajib penyimpanan rantai dingin 2-8°C.', 'INJECTABLE',
         cat_ing_inj, brd_allergan, u_vial, true, true, true, true, 5.0000, true),

        ('ING-FILLER-HA',     '899002200002', 'Cross-Linked Hyaluronic Acid Filler 1ml',
         'Dermal filler HA steril 1ml untuk kontur bibir dan wajah.', 'INJECTABLE',
         cat_ing_inj, brd_galderma, u_syringe, true, true, false, true, 10.0000, true),

        ('ING-LIDOCAINE',     '899002200003', 'Lidocaine Topical Anesthetic Cream 5%',
         'Krim anestesi topikal sebelum tindakan laser dan injeksi.', 'TOPICAL',
         cat_ing_top, brd_eudora, u_gr, true, true, false, false, 200.0000, true),

        ('ING-NACL-100',      '899002200004', 'Sodium Chloride (NaCl) 0.9% Sterile',
         'Cairan pelarut dan pembilas steril tindakan medis.', 'DISPOSABLE',
         cat_ing_disp, brd_terumo, u_ml, true, true, false, false, 500.0000, true),

        ('ING-SYRINGE-1CC',   '899002200005', 'Aesthetic Disposable Syringe 1cc 30G',
         'Spuit injeksi sekali pakai jarum halus 30G.', 'DISPOSABLE',
         cat_ing_disp, brd_terumo, u_syringe, true, true, false, false, 100.0000, true),

        ('ING-SERUM-MESO',    '899002200006', 'Tranexamic & Glutathione Meso Solution 5ml',
         'Ampul meso brightening steril untuk injeksi intradermal.', 'INJECTABLE',
         cat_ing_inj, brd_meso, u_vial, true, true, false, true, 15.0000, true),

        ('ING-GAUZE-STERILE', '899002200007', 'Kasa Steril Medis 10x10cm',
         'Kasa steril sekali pakai untuk tindakan facial, laser, dan injeksi.', 'DISPOSABLE',
         cat_ing_disp, brd_terumo, u_pcs, false, true, false, false, 200.0000, true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO ing_botox     FROM master.ingredients WHERE code = 'ING-BOTOX-100';
    SELECT id INTO ing_filler    FROM master.ingredients WHERE code = 'ING-FILLER-HA';
    SELECT id INTO ing_lidocaine FROM master.ingredients WHERE code = 'ING-LIDOCAINE';
    SELECT id INTO ing_nacl      FROM master.ingredients WHERE code = 'ING-NACL-100';
    SELECT id INTO ing_syringe   FROM master.ingredients WHERE code = 'ING-SYRINGE-1CC';
    SELECT id INTO ing_meso_sol  FROM master.ingredients WHERE code = 'ING-SERUM-MESO';
    SELECT id INTO ing_gauze     FROM master.ingredients WHERE code = 'ING-GAUZE-STERILE';

    -- =========================================================================
    -- 5. MASTER TREATMENTS & FORMULARIUM / BOM (OTOMATIS TRIGGER LOGS)
    -- =========================================================================
    INSERT INTO master.treatments (
        code, name, description, category_id, duration_minutes, validity_months,
        requires_doctor, requires_consent, is_active
    ) VALUES
        ('TRT-PICO-LASER',   'Pico Laser Rejuvenation & Pigmentation',
         'Tindakan laser picosecond untuk mencerahkan flek, bekas jerawat, dan merangsang kolagen.',
         cat_trt_laser, 45, 12, true, true, true),

        ('TRT-BOTOX-JAW',    'Masseter Jawline Botox Contouring',
         'Injeksi Botulinum Toxin area otot masseter untuk meniruskan rahang.',
         cat_trt_inj, 30, 12, true, true, true),

        ('TRT-LIP-FILLER',   'Russian Lip Filler Augmentation',
         'Injeksi dermal filler Hyaluronic Acid untuk membentuk volume dan kontur bibir.',
         cat_trt_inj, 45, 12, true, true, true),

        ('TRT-HYDRA-FACIAL', 'Deep Hydra Glow Medical Facial',
         'Pembersihan komedo mendalam dengan teknologi hydro-dermabrasion dan infus serum.',
         cat_trt_facial, 60, 12, false, false, true),

        ('TRT-MESO-BRIGHT',  'Mesotherapy Skin Brightening Injection',
         'Injeksi mikro nutrisi pencerah intradermal untuk meratakan warna kulit.',
         cat_trt_inj, 40, 12, true, true, true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO trt_pico   FROM master.treatments WHERE code = 'TRT-PICO-LASER';
    SELECT id INTO trt_botox  FROM master.treatments WHERE code = 'TRT-BOTOX-JAW';
    SELECT id INTO trt_filler FROM master.treatments WHERE code = 'TRT-LIP-FILLER';
    SELECT id INTO trt_hydra  FROM master.treatments WHERE code = 'TRT-HYDRA-FACIAL';
    SELECT id INTO trt_meso   FROM master.treatments WHERE code = 'TRT-MESO-BRIGHT';

    -- Insert Formula Standar Bahan per Treatment (memicu trigger bom_version + logs)
    INSERT INTO master.treatment_ingredients (
        treatment_id, ingredient_id, unit_id, standard_quantity,
        is_mandatory, is_billable_extra, notes, change_reason, updated_by_user_id, is_active
    ) VALUES
        -- Pico Laser
        (trt_pico,   ing_lidocaine, u_gr,      5.0000, true, false, 'Oles merata 20 menit sebelum laser', 'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_pico,   ing_nacl,      u_ml,     10.0000, true, false, 'Kompres dingin pasca laser',       'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_pico,   ing_gauze,     u_pcs,     4.0000, true, false, 'Pembersihan wajah',                'Initial BOM setup Sprint 1.3', v_user_id, true),
        -- Masseter Botox
        (trt_botox,  ing_botox,     u_vial,    0.5000, true, true,  '50 Unit standar; tambahan ditagih per unit', 'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_botox,  ing_nacl,      u_ml,      2.0000, true, false, 'Pelarut Botox 100U',               'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_botox,  ing_syringe,   u_syringe, 2.0000, true, false, 'Spuit injeksi rahang kiri & kanan','Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_botox,  ing_gauze,     u_pcs,     2.0000, true, false, 'Antiseptik area injeksi',          'Initial BOM setup Sprint 1.3', v_user_id, true),
        -- Lip Filler
        (trt_filler, ing_filler,    u_syringe, 1.0000, true, true,  '1 Syringe HA 1ml; syringe ke-2 ditagih ekstra', 'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_filler, ing_lidocaine, u_gr,      3.0000, true, false, 'Anestesi topikal bibir',            'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_filler, ing_gauze,     u_pcs,     3.0000, true, false, 'Kasa steril tindakan',             'Initial BOM setup Sprint 1.3', v_user_id, true),
        -- Deep Hydra Facial
        (trt_hydra,  ing_nacl,      u_ml,     20.0000, true, false, 'Cairan bilas hydra tip',            'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_hydra,  ing_gauze,     u_pcs,     4.0000, true, false, 'Ekstraksi & kompres',              'Initial BOM setup Sprint 1.3', v_user_id, true),
        -- Mesotherapy Brightening
        (trt_meso,   ing_meso_sol,  u_vial,    1.0000, true, false, '1 vial ampul meso brightening',    'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_meso,   ing_lidocaine, u_gr,      4.0000, true, false, 'Anestesi topikal wajah',            'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_meso,   ing_syringe,   u_syringe, 1.0000, true, false, 'Spuit meso',                       'Initial BOM setup Sprint 1.3', v_user_id, true),
        (trt_meso,   ing_gauze,     u_pcs,     2.0000, true, false, 'Kasa steril',                      'Initial BOM setup Sprint 1.3', v_user_id, true)
    ON CONFLICT (treatment_id, ingredient_id) DO NOTHING;

    -- =========================================================================
    -- 6. MASTER ADMINISTRATION FEES
    -- =========================================================================
    INSERT INTO master.administration_fees (
        code, name, description, fee_type, category_id,
        is_deductible_on_billing, voucher_face_value, validity_months, requires_doctor, is_active
    ) VALUES
        ('ADM-CONS-DOC', 'Konsultasi Dokter Estetika',
         'Jasa konsultasi dan analisa kulit bersama dokter estetika.', 'CONSULTATION',
         cat_adm_fee, true, NULL, 1, true, true),

        ('ADM-BOOK-FEE', 'Booking Fee Reservasi Tindakan Dokter',
         'Uang muka penguncian jadwal tindakan yang memotong tagihan akhir.', 'BOOKING_FEE',
         cat_adm_fee, true, NULL, 3, false, true),

        ('ADM-REG-NEW',  'Biaya Registrasi & Skin Analyzer Pasien Baru',
         'Pendaftaran rekam medis baru dan pemindaian kulit 3D.', 'REGISTRATION',
         cat_adm_fee, false, NULL, NULL, false, true),

        ('ADM-VCH-500K', 'Eudora Prepaid Gift Voucher Rp 500.000',
         'Voucher prabayar senilai Rp 500.000 untuk transaksi treatment maupun produk.', 'PAID_VOUCHER',
         cat_adm_fee, true, 500000.0000, 6, false, true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO adm_consult FROM master.administration_fees WHERE code = 'ADM-CONS-DOC';
    SELECT id INTO adm_booking FROM master.administration_fees WHERE code = 'ADM-BOOK-FEE';
    SELECT id INTO adm_reg     FROM master.administration_fees WHERE code = 'ADM-REG-NEW';
    SELECT id INTO adm_voucher FROM master.administration_fees WHERE code = 'ADM-VCH-500K';

    -- =========================================================================
    -- 7. MASTER PACKAGES (3-LEVEL SHARED QUOTA POOL)
    -- =========================================================================
    INSERT INTO master.packages (
        code, name, description, category_id, validity_months, is_shareable, is_active
    ) VALUES
        ('PKG-GLOW-CHOICE', 'Paket Glowing Bebas Pilih (5 Sesi + 2 Homecare)',
         'Bebas pilih kombinasi 5 sesi treatment favorit + 2 produk homecare pilihan selama 12 bulan.',
         cat_pkg_glow, 12, false, true),

        ('PKG-CONTOUR-PRO', 'Paket V-Shape Contouring Complete (2 Sesi)',
         'Paket contouring wajah kombinasi Botox rahang dan/atau Lip Filler (dapat dibagikan ke 1 kerabat).',
         cat_pkg_glow, 12, true, true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO pkg_glow    FROM master.packages WHERE code = 'PKG-GLOW-CHOICE';
    SELECT id INTO pkg_contour FROM master.packages WHERE code = 'PKG-CONTOUR-PRO';

    -- Level 2: Package Benefits (Wadah Kuota Gabungan)
    INSERT INTO master.package_benefits (
        package_id, code, name, description, quota_quantity, unit_id,
        allocated_price_per_quota, sort_order, is_active
    ) VALUES
        (pkg_glow,    'BEN-GLOW-TRT', 'Pilihan Treatment Utama (Shared 5 Sesi)',
         'Kuota 5 sesi bebas pilih antar Pico Laser, Meso, atau Hydra Facial', 5.0000, u_sesi,  560000.0000, 1, true),

        (pkg_glow,    'BEN-GLOW-PRD', 'Pilihan Homecare Skincare (Shared 2 Pcs)',
         'Kuota 2 produk skincare bebas pilih',                                  2.0000, u_pcs,   350000.0000, 2, true),

        (pkg_contour, 'BEN-CONT-INJ', 'Pilihan Tindakan Injeksi Contouring',
         'Kuota 2 sesi bebas pilih Masseter Botox atau Lip Filler',            2.0000, u_sesi, 2900000.0000, 1, true)
    ON CONFLICT (package_id, code) DO NOTHING;

    SELECT id INTO pben_glow_trt    FROM master.package_benefits WHERE package_id = pkg_glow    AND code = 'BEN-GLOW-TRT';
    SELECT id INTO pben_glow_prd    FROM master.package_benefits WHERE package_id = pkg_glow    AND code = 'BEN-GLOW-PRD';
    SELECT id INTO pben_contour_inj FROM master.package_benefits WHERE package_id = pkg_contour AND code = 'BEN-CONT-INJ';

    -- Level 3: Package Benefit Items (Opsi Pilihan OR)
    INSERT INTO master.package_benefit_items (
        package_benefit_id, item_type, treatment_id, product_id, quota_weight, override_allocated_price, is_active
    ) VALUES
        (pben_glow_trt,    'TREATMENT', trt_pico,        NULL,            1.0000, NULL, true),
        (pben_glow_trt,    'TREATMENT', trt_meso,        NULL,            1.0000, NULL, true),
        (pben_glow_trt,    'TREATMENT', trt_hydra,       NULL,            1.0000, NULL, true),
        (pben_glow_prd,    'PRODUCT',   NULL,            prd_night_cream, 1.0000, NULL, true),
        (pben_glow_prd,    'PRODUCT',   NULL,            prd_serum_vitc,  1.0000, NULL, true),
        (pben_glow_prd,    'PRODUCT',   NULL,            prd_sunscreen,   1.0000, NULL, true),
        (pben_contour_inj, 'TREATMENT', trt_botox,       NULL,            1.0000, NULL, true),
        (pben_contour_inj, 'TREATMENT', trt_filler,      NULL,            1.0000, NULL, true)
    ON CONFLICT DO NOTHING;

    -- =========================================================================
    -- 8. MASTER MEMBERSHIPS (LANGGANAN SIKLUS BULANAN)
    -- =========================================================================
    INSERT INTO master.memberships (
        code, name, description, category_id, duration_months, cycle_length_months,
        is_quota_rollover, grace_period_days, is_active
    ) VALUES
        ('MBR-GLOW-3M', 'Eudora Glow Club 3 Bulan',
         'Langganan 3 bulan: 2x Facial/Meso tiap bulan + bonus skincare di bulan ke-1 + bonus Pico Laser di bulan ke-3.',
         cat_mbr_vip, 3, 1, false, 7, true),

        ('MBR-VIP-6M', 'Eudora Platinum Aesthetic 6 Bulan (Rollover)',
         'Langganan 6 bulan VIP dengan akumulasi sisa kuota bulanan (rollover aktif).',
         cat_mbr_vip, 6, 1, true, 14, true)
    ON CONFLICT (code) DO NOTHING;

    SELECT id INTO mbr_glow_3m FROM master.memberships WHERE code = 'MBR-GLOW-3M';
    SELECT id INTO mbr_vip_6m  FROM master.memberships WHERE code = 'MBR-VIP-6M';

    -- Level 2: Membership Benefits (cycle_number = NULL -> rutin tiap bulan; angka -> bulan ke-N)
    INSERT INTO master.membership_benefits (
        membership_id, code, name, description, cycle_number, quota_per_cycle,
        unit_id, allocated_price_per_quota, sort_order, is_active
    ) VALUES
        (mbr_glow_3m, 'MBEN-GLOW-RTN', 'Jatah Treatment Rutin Bulanan',
         'Berlaku di Bulan 1, 2, dan 3 (masing-masing 2 sesi)', NULL, 2.0000, u_sesi, 350000.0000, 1, true),

        (mbr_glow_3m, 'MBEN-GLOW-M1',  'Welcome Homecare Bulan ke-1',
         'Khusus diberikan pada siklus Bulan ke-1',               1,    1.0000, u_pcs,  150000.0000, 2, true),

        (mbr_glow_3m, 'MBEN-GLOW-M3',  'Loyalty Pico Laser Bulan ke-3',
         'Reward khusus pada siklus Bulan ke-3',                  3,    1.0000, u_sesi, 150000.0000, 3, true),

        (mbr_vip_6m,  'MBEN-VIP-RTN',  'Jatah Laser / Meso VIP Bulanan',
         'Berlaku setiap bulan selama 6 bulan (rollover)',       NULL, 2.0000, u_sesi, 625000.0000, 1, true)
    ON CONFLICT DO NOTHING;

    SELECT id INTO mben_glow_monthly FROM master.membership_benefits WHERE membership_id = mbr_glow_3m AND code = 'MBEN-GLOW-RTN';
    SELECT id INTO mben_glow_m1      FROM master.membership_benefits WHERE membership_id = mbr_glow_3m AND code = 'MBEN-GLOW-M1';
    SELECT id INTO mben_glow_m3      FROM master.membership_benefits WHERE membership_id = mbr_glow_3m AND code = 'MBEN-GLOW-M3';
    SELECT id INTO mben_vip_monthly  FROM master.membership_benefits WHERE membership_id = mbr_vip_6m  AND code = 'MBEN-VIP-RTN';

    -- Level 3: Membership Benefit Items (Opsi Pilihan OR)
    INSERT INTO master.membership_benefit_items (
        membership_benefit_id, item_type, treatment_id, product_id, quota_weight, override_allocated_price, is_active
    ) VALUES
        (mben_glow_monthly, 'TREATMENT', trt_hydra,       NULL,            1.0000, NULL, true),
        (mben_glow_monthly, 'TREATMENT', trt_meso,        NULL,            1.0000, NULL, true),
        (mben_glow_m1,      'PRODUCT',   NULL,            prd_sunscreen,   1.0000, NULL, true),
        (mben_glow_m1,      'PRODUCT',   NULL,            prd_night_cream, 1.0000, NULL, true),
        (mben_glow_m3,      'TREATMENT', trt_pico,        NULL,            1.0000, NULL, true),
        (mben_vip_monthly,  'TREATMENT', trt_pico,        NULL,            1.0000, NULL, true),
        (mben_vip_monthly,  'TREATMENT', trt_meso,        NULL,            1.0000, NULL, true)
    ON CONFLICT DO NOTHING;

    -- =========================================================================
    -- 9. MASTER CATALOG PRICES (GLOBAL + OUTLET OVERRIDE -> MEMICU LOGS)
    -- =========================================================================
    -- 9A. Harga Nasional / Global Default (outlet_id = NULL)
    INSERT INTO master.catalog_prices (
        item_type, product_id, treatment_id, administration_fee_id, package_id, membership_id,
        outlet_id, currency_id, tax_rate_id, is_tax_inclusive,
        regular_price, bottom_price, change_reason, updated_by_user_id, is_active
    ) VALUES
        -- Products
        ('PRODUCT', prd_night_cream,  NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,   320000.0000,  275000.0000, 'Initial catalog pricing',   v_user_id, true),
        ('PRODUCT', prd_sunscreen,    NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,   245000.0000,  210000.0000, 'Initial catalog pricing',   v_user_id, true),
        ('PRODUCT', prd_serum_vitc,   NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,   385000.0000,  330000.0000, 'Initial catalog pricing',   v_user_id, true),
        ('PRODUCT', prd_acne_gel,     NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,   195000.0000,  165000.0000, 'Initial catalog pricing',   v_user_id, true),
        ('PRODUCT', prd_led_mask,     NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,  2850000.0000, 2500000.0000, 'Initial pre-order pricing', v_user_id, true),
        ('PRODUCT', prd_collagen_box, NULL, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, true,   450000.0000,  390000.0000, 'Initial pre-order pricing', v_user_id, true),
        -- Treatments
        ('TREATMENT', NULL, trt_pico,   NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, false, 1200000.0000,  950000.0000, 'Initial treatment pricing', v_user_id, true),
        ('TREATMENT', NULL, trt_botox,  NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, false, 3200000.0000, 2750000.0000, 'Initial treatment pricing', v_user_id, true),
        ('TREATMENT', NULL, trt_filler, NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, false, 4500000.0000, 3900000.0000, 'Initial treatment pricing', v_user_id, true),
        ('TREATMENT', NULL, trt_hydra,  NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, false,  550000.0000,  450000.0000, 'Initial treatment pricing', v_user_id, true),
        ('TREATMENT', NULL, trt_meso,   NULL, NULL, NULL, NULL, v_currency_id, v_tax_id, false,  850000.0000,  700000.0000, 'Initial treatment pricing', v_user_id, true),
        -- Administration Fees
        ('ADMIN_FEE', NULL, NULL, adm_consult, NULL, NULL, NULL, v_currency_id, v_tax_id, false,  150000.0000,       0.0000, 'Gratis jika lanjut tindakan', v_user_id, true),
        ('ADMIN_FEE', NULL, NULL, adm_booking, NULL, NULL, NULL, v_currency_id, v_tax_id, false,  200000.0000,  200000.0000, 'DP booking slot dokter',      v_user_id, true),
        ('ADMIN_FEE', NULL, NULL, adm_reg,     NULL, NULL, NULL, v_currency_id, v_tax_id, false,   50000.0000,       0.0000, 'Registrasi pasien baru',      v_user_id, true),
        ('ADMIN_FEE', NULL, NULL, adm_voucher, NULL, NULL, NULL, v_currency_id, v_tax_id, false,  500000.0000,  450000.0000, 'Voucher hadiah nominal 500k', v_user_id, true),
        -- Packages
        ('PACKAGE', NULL, NULL, NULL, pkg_glow,    NULL, NULL, v_currency_id, v_tax_id, false, 3500000.0000, 3000000.0000, 'Initial package pricing', v_user_id, true),
        ('PACKAGE', NULL, NULL, NULL, pkg_contour, NULL, NULL, v_currency_id, v_tax_id, false, 5800000.0000, 5000000.0000, 'Initial package pricing', v_user_id, true),
        -- Memberships
        ('MEMBERSHIP', NULL, NULL, NULL, NULL, mbr_glow_3m, NULL, v_currency_id, v_tax_id, false, 2400000.0000, 2100000.0000, 'Initial membership pricing', v_user_id, true),
        ('MEMBERSHIP', NULL, NULL, NULL, NULL, mbr_vip_6m,  NULL, v_currency_id, v_tax_id, false, 7500000.0000, 6800000.0000, 'Initial membership pricing', v_user_id, true)
    ON CONFLICT DO NOTHING;

    -- 9B. Sample Override Harga Cabang (jika master.outlets sudah terisi)
    IF v_outlet_id IS NOT NULL THEN
        INSERT INTO master.catalog_prices (
            item_type, treatment_id, outlet_id, currency_id, tax_rate_id, is_tax_inclusive,
            regular_price, bottom_price, change_reason, updated_by_user_id, is_active
        ) VALUES
            ('TREATMENT', trt_pico,  v_outlet_id, v_currency_id, v_tax_id, false, 1350000.0000, 1050000.0000, 'Penyesuaian tarif cabang flagship', v_user_id, true),
            ('TREATMENT', trt_hydra, v_outlet_id, v_currency_id, v_tax_id, false,  600000.0000,  480000.0000, 'Penyesuaian tarif cabang flagship', v_user_id, true)
        ON CONFLICT DO NOTHING;
    END IF;

    -- =========================================================================
    -- 10. SIMULASI 1x UPDATE UNTUK MENGISI TIMELINE DIFF DI SCHEMA LOGS
    -- =========================================================================
    UPDATE master.catalog_prices
       SET regular_price = 1250000.0000,
           bottom_price  = 990000.0000,
           change_reason = 'Revisi harga standar Q4 menyesuaikan biaya consumables laser',
           updated_by_user_id = v_user_id,
           updated_at = CURRENT_TIMESTAMP
     WHERE item_type = 'TREATMENT'
       AND treatment_id = trt_pico
       AND outlet_id IS NULL
       AND regular_price = 1200000.0000;

    UPDATE master.treatment_ingredients
       SET standard_quantity = 0.6000,
           change_reason = 'Kalibrasi dosis standar Botox rahang menjadi 60 Unit (0.6 vial)',
           updated_by_user_id = v_user_id,
           updated_at = CURRENT_TIMESTAMP
     WHERE treatment_id = trt_botox
       AND ingredient_id = ing_botox
       AND standard_quantity = 0.5000;

END $$;

COMMIT;
