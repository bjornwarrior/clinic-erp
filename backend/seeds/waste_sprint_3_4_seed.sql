-- =============================================================================
-- SEEDER SPRINT 3.4 — MODUL LIMBAH MEDIS B3 & PEMUSNAHAN STOK
-- Idempoten: seluruh INSERT memakai ON CONFLICT ... DO UPDATE / NOT EXISTS.
-- Master jenis limbah & kemasan TPS berada di schema master dengan Hybrid INT ID.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER JENIS LIMBAH MEDIS B3 (KLHK) DI SCHEMA MASTER
-- -----------------------------------------------------------------------------
INSERT INTO master.waste_types
    (code, name, waste_class, hazard_classification, max_storage_days,
     default_unit_code, handling_instructions, is_active)
VALUES
    ('A337-1', 'Limbah Infeksius & Benda Tajam', 'MEDICAL', 'INFECTIOUS', 2, 'KG',
     'Simpan maksimal 2 hari pada suhu ruang atau 90 hari pada cold storage. Gunakan safety box tahan tusuk dan kantong biohazard kuning.', true),
    ('A337-2', 'Sediaan Farmasi & Kosmetik Kedaluwarsa', 'B3', 'PHARMACEUTICAL', 90, 'KG',
     'Pisahkan dari limbah infeksius. Simpan pada wadah cokelat kedap dan serahkan hanya kepada transporter berizin KLHK.', true),
    ('B104d', 'Kemasan & Vial Bekas Terkontaminasi', 'B3', 'CONTAMINATED_PACKAGING', 90, 'KG',
     'Vial dan kemasan bekas injeksi wajib dikumpulkan tertutup, diberi label tanggal, dan direkonsiliasi dengan pemakaian tindakan.', true),
    ('A337-3', 'Bahan Kimia & Reagen Medis', 'LIQUID', 'CHEMICAL', 90, 'KG',
     'Simpan dalam drum rigid berventilasi, jauhkan dari bahan mudah terbakar, dan catat lembar keselamatan bahan.', true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    waste_class = EXCLUDED.waste_class,
    hazard_classification = EXCLUDED.hazard_classification,
    max_storage_days = EXCLUDED.max_storage_days,
    default_unit_code = EXCLUDED.default_unit_code,
    handling_instructions = EXCLUDED.handling_instructions,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 1b. MASTER KEMASAN TPS (MASTER.WASTE_CONTAINER_TYPES)
-- -----------------------------------------------------------------------------
INSERT INTO master.waste_container_types (code, name, description, is_active)
VALUES
    ('KANTONG_KUNING', 'Kantong Plastik Kuning Medis', 'Kantong biohazard kuning untuk limbah infeksius lunak.', true),
    ('SAFETY_BOX', 'Safety Box Benda Tajam', 'Wadah tahan tusuk untuk jarum suntik dan benda tajam medis.', true),
    ('JERIGEN_KIMIA', 'Jerigen Limbah Kimia', 'Jerigen kedap untuk reagen dan bahan kimia medis.', true),
    ('KONTAINER_TERTUTUP', 'Kontainer Tertutup Vials', 'Kontainer tertutup untuk vial dan kemasan bekas injeksi.', true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 2. PENANDAAN VIAL / KEMASAN WAJIB KEMBALI & TRANSPORTER B3 BERIZIN
-- -----------------------------------------------------------------------------
UPDATE master.ingredients
   SET requires_empty_container_return = true,
       default_waste_type_id = (SELECT id FROM master.waste_types WHERE code = 'B104d'),
       updated_at = CURRENT_TIMESTAMP
 WHERE code IN ('ING-BOTOX-100', 'ING-FILLER-HA', 'ING-SERUM-MESO');

UPDATE master.products
   SET requires_empty_container_return = true,
       default_waste_type_id = (SELECT id FROM master.waste_types WHERE code = 'B104d'),
       updated_at = CURRENT_TIMESTAMP
 WHERE sku IN ('PRD-SERUM-VITC', 'PRD-COLLAGEN-BOX');

UPDATE master.vendors
   SET is_hazardous_waste_transporter = true,
       environmental_license_number = 'KLHK-B3-3171-2026',
       updated_at = CURRENT_TIMESTAMP
 WHERE vendor_code = 'VND-LOGISTIK';

-- -----------------------------------------------------------------------------
-- 3. DATA DEMO REALISTIS (WOF, TPS, MANIFEST, REKONSILIASI)
-- -----------------------------------------------------------------------------
DO $$
DECLARE
    v_user UUID;
    v_company INT;
    v_outlet INT;
    v_batch UUID;
    v_item_type VARCHAR(20);
    v_product_id INT;
    v_ingredient_id INT;
    v_unit_id INT;
    v_quantity NUMERIC(18,4);
    v_unit_cost NUMERIC(18,4);
    v_item_name VARCHAR(200);
    v_batch_number VARCHAR(100);
    v_weight NUMERIC(18,4);
    v_waste_type_b3 INT;
    v_waste_type_pharma INT;
    v_write_off UUID;
    v_item UUID;
    v_reservation UUID;
    v_log_handed UUID;
    v_log_tps UUID;
    v_manifest UUID;
    v_month VARCHAR(6);
BEGIN
    SELECT id INTO v_user FROM iam.users WHERE username = 'superadmin' ORDER BY created_at LIMIT 1;
    SELECT id INTO v_company FROM master.companies WHERE code = 'GLORY' LIMIT 1;
    SELECT id INTO v_outlet FROM master.outlets WHERE code = 'OUT-JKT-01' LIMIT 1;
    SELECT id INTO v_waste_type_b3 FROM master.waste_types WHERE code = 'B104d';
    SELECT id INTO v_waste_type_pharma FROM master.waste_types WHERE code = 'A337-2';

    IF v_user IS NULL OR v_company IS NULL OR v_outlet IS NULL THEN
        RAISE NOTICE 'Seeder limbah: master pengguna/perusahaan/cabang belum tersedia, data demo dilewati.';
        RETURN;
    END IF;

    v_month := to_char(CURRENT_DATE, 'YYYYMM');

    -- Pilih batch bervaluasi pada cabang demo untuk timbulan farmasi.
    SELECT b.id, b.item_type, b.product_id, b.ingredient_id,
           COALESCE(p.unit_id, i.unit_id), bs.quantity,
           COALESCE(vl.unit_cost, 0),
           COALESCE(p.name, i.name), b.batch_number
      INTO v_batch, v_item_type, v_product_id, v_ingredient_id, v_unit_id,
           v_quantity, v_unit_cost, v_item_name, v_batch_number
      FROM inventory.item_batches b
      JOIN inventory.batch_stocks bs ON bs.batch_id = b.id AND bs.outlet_id = v_outlet
      LEFT JOIN inventory.valuation_layers vl ON vl.batch_id = b.id AND vl.outlet_id = v_outlet AND vl.quantity_remaining > 0
      LEFT JOIN master.products p ON p.id = b.product_id
      LEFT JOIN master.ingredients i ON i.id = b.ingredient_id
     WHERE bs.quantity > 0
     ORDER BY (vl.unit_cost IS NULL), b.expiry_date NULLS LAST
     LIMIT 1;

    IF v_batch IS NULL THEN
        RAISE NOTICE 'Seeder limbah: belum ada batch bersaldo, data demo WOF dilewati.';
        RETURN;
    END IF;

    v_quantity := LEAST(GREATEST(v_quantity * 0.01, 1), 2);
    v_weight := 0.5000;

    -- 3a. Dokumen APPROVED (riwayat pemusnahan).
    INSERT INTO waste.stock_write_offs
        (write_off_number, company_id, outlet_id, write_off_reason, reason_notes, status,
         total_cost_of_goods_sold_loss, total_estimated_weight_kilogram,
         requested_by_user_id, submitted_at, approved_by_user_id, approved_at)
    VALUES
        ('WOF-' || v_month || '-0901', v_company, v_outlet, 'EXPIRED',
         'Batch mendekati kedaluwarsa dan tidak layak digunakan untuk tindakan pasien.',
         'APPROVED', ROUND(v_unit_cost * v_quantity, 4), v_weight,
         v_user, NOW() - INTERVAL '9 days', v_user, NOW() - INTERVAL '8 days')
    ON CONFLICT (write_off_number) DO UPDATE SET
        total_cost_of_goods_sold_loss = EXCLUDED.total_cost_of_goods_sold_loss,
        total_estimated_weight_kilogram = EXCLUDED.total_estimated_weight_kilogram,
        updated_at = CURRENT_TIMESTAMP
    RETURNING id INTO v_write_off;

    INSERT INTO waste.stock_write_off_items
        (stock_write_off_id, item_type, product_id, ingredient_id, unit_id, batch_id,
         waste_type_id, quantity_written_off, unit_cost_of_goods_sold,
         total_cost_of_goods_sold_loss, estimated_weight_kilogram, notes)
    SELECT v_write_off, v_item_type, v_product_id, v_ingredient_id, v_unit_id, v_batch,
           v_waste_type_pharma, v_quantity, v_unit_cost,
           ROUND(v_unit_cost * v_quantity, 4), v_weight,
           'Contoh riwayat pemusnahan batch ' || v_batch_number
     WHERE NOT EXISTS (
        SELECT 1 FROM waste.stock_write_off_items WHERE stock_write_off_id = v_write_off
     );

    INSERT INTO waste.clinical_waste_logs
        (waste_log_number, company_id, outlet_id, waste_type_id, source_type,
         source_document_id, source_document_number, weight_kilogram, container_count,
         container_type, storage_location_code, generated_at, storage_deadline_at,
         status, recorded_by_user_id, notes)
    VALUES
        ('LOG-' || v_month || '-0901', v_company, v_outlet, v_waste_type_pharma, 'STOCK_WRITE_OFF',
         v_write_off, 'WOF-' || v_month || '-0901', v_weight, 2, 'KONTAINER_TERTUTUP',
         'TPS-JKT01-A', NOW() - INTERVAL '8 days', NOW() + INTERVAL '82 days',
         'STORED_IN_TPS', v_user, 'Timbulan otomatis dari pemusnahan stok.')
    ON CONFLICT (waste_log_number) DO UPDATE SET
        weight_kilogram = EXCLUDED.weight_kilogram,
        updated_at = CURRENT_TIMESTAMP;

    -- 3b. Dokumen SUBMITTED dengan kunci Real ATP aktif.
    INSERT INTO waste.stock_write_offs
        (write_off_number, company_id, outlet_id, write_off_reason, reason_notes, status,
         total_cost_of_goods_sold_loss, total_estimated_weight_kilogram,
         requested_by_user_id, submitted_at)
    VALUES
        ('WOF-' || v_month || '-0902', v_company, v_outlet, 'DAMAGED_IN_STORAGE',
         'Kemasan penyok saat penyimpanan sehingga integritas sediaan tidak terjamin.',
         'SUBMITTED', ROUND(v_unit_cost * v_quantity, 4), v_weight,
         v_user, NOW() - INTERVAL '1 day')
    ON CONFLICT (write_off_number) DO UPDATE SET
        status = 'SUBMITTED',
        updated_at = CURRENT_TIMESTAMP
    RETURNING id INTO v_write_off;

    SELECT id INTO v_item FROM waste.stock_write_off_items WHERE stock_write_off_id = v_write_off LIMIT 1;
    IF v_item IS NULL THEN
        INSERT INTO waste.stock_write_off_items
            (stock_write_off_id, item_type, product_id, ingredient_id, unit_id, batch_id,
             waste_type_id, quantity_written_off, unit_cost_of_goods_sold,
             total_cost_of_goods_sold_loss, estimated_weight_kilogram, notes)
        VALUES
            (v_write_off, v_item_type, v_product_id, v_ingredient_id, v_unit_id, v_batch,
             v_waste_type_pharma, v_quantity, v_unit_cost,
             ROUND(v_unit_cost * v_quantity, 4), v_weight,
             'Contoh pengajuan pemusnahan menunggu persetujuan Apoteker.')
        RETURNING id INTO v_item;
    END IF;

    SELECT stock_reservation_id INTO v_reservation
      FROM waste.stock_write_off_items WHERE id = v_item;
    IF v_reservation IS NULL THEN
        INSERT INTO inventory.stock_reservations
            (item_type, product_id, ingredient_id, outlet_id, batch_id, quantity,
             reservation_type, source_type, source_id, reference_number, status,
             notes, created_by_user_id)
        VALUES
            (v_item_type, v_product_id, v_ingredient_id, v_outlet, v_batch, v_quantity,
             'WRITE_OFF', 'WRITE_OFF', v_write_off, 'WOF-' || v_month || '-0902', 'ACTIVE',
             'Kunci Real ATP selama pengajuan pemusnahan stok.', v_user)
        RETURNING id INTO v_reservation;

        UPDATE waste.stock_write_off_items SET stock_reservation_id = v_reservation WHERE id = v_item;
        IF v_item_type = 'PRODUCT' THEN
            UPDATE inventory.product_stocks SET reserved_quantity = reserved_quantity + v_quantity, updated_at = NOW()
             WHERE product_id = v_product_id AND outlet_id = v_outlet AND location_code = 'MAIN';
        ELSE
            UPDATE inventory.product_stocks SET reserved_quantity = reserved_quantity + v_quantity, updated_at = NOW()
             WHERE ingredient_id = v_ingredient_id AND outlet_id = v_outlet AND location_code = 'MAIN';
        END IF;
    END IF;

    -- 3c. Tiga catatan timbulan TPS cabang.
    INSERT INTO waste.clinical_waste_logs
        (waste_log_number, company_id, outlet_id, waste_type_id, source_type,
         weight_kilogram, container_count, container_type, storage_location_code,
         generated_at, storage_deadline_at, status, recorded_by_user_id, notes)
    VALUES
        ('LOG-' || v_month || '-0902', v_company, v_outlet, v_waste_type_b3, 'CLINICAL_TREATMENT',
         1.2500, 3, 'SAFETY_BOX', 'TPS-JKT01-B', NOW() - INTERVAL '3 days',
         NOW() + INTERVAL '87 days', 'STORED_IN_TPS', v_user, 'Vial bekas tindakan injeksi minggu ini.'),
        ('LOG-' || v_month || '-0903', v_company, v_outlet, v_waste_type_b3, 'EMPTY_VIAL_COLLECTION',
         0.8000, 2, 'SAFETY_BOX', 'TPS-JKT01-B', NOW() - INTERVAL '2 days',
         NOW() + INTERVAL '88 days', 'STORED_IN_TPS', v_user, 'Kemasan vial Botox dan filler dari perawat.'),
        ('LOG-' || v_month || '-0904', v_company, v_outlet, v_waste_type_b3, 'MANUAL_TPS_ENTRY',
         2.1000, 4, 'KANTONG_KUNING', 'TPS-JKT01-C', NOW() - INTERVAL '1 day',
         NOW() + INTERVAL '1 day', 'STORED_IN_TPS', v_user, 'Limbah infeksius mendekati batas simpan 2 hari.')
    ON CONFLICT (waste_log_number) DO UPDATE SET
        weight_kilogram = EXCLUDED.weight_kilogram,
        container_count = EXCLUDED.container_count,
        storage_deadline_at = EXCLUDED.storage_deadline_at,
        status = CASE WHEN waste.clinical_waste_logs.status = 'CERTIFIED_DESTROYED'
                      THEN waste.clinical_waste_logs.status ELSE EXCLUDED.status END,
        updated_at = CURRENT_TIMESTAMP;

    -- 3d. Satu manifest HANDED_OVER dengan nomor Festronik.
    SELECT id INTO v_log_handed FROM waste.clinical_waste_logs
     WHERE waste_log_number = 'LOG-' || v_month || '-0902' LIMIT 1;

    IF v_log_handed IS NOT NULL THEN
        INSERT INTO waste.waste_manifests
            (manifest_number, festronik_manifest_number, company_id, outlet_id,
             transporter_vendor_id, vehicle_plate_number, driver_name, driver_license_number,
             internal_witness_name, pickup_scheduled_at, handed_over_at,
             total_weight_kilogram, total_containers, handover_photo_url, status,
             notes, created_by_user_id)
        SELECT 'MNF-' || v_month || '-0901', 'FESTRONIK-' || v_month || '-000901', v_company, v_outlet,
               v.id, 'B 9123 KLH', 'Surya Pratama', 'B2-7701-2028',
               'Apoteker Penanggung Jawab', NOW() - INTERVAL '1 day', NOW() - INTERVAL '20 hours',
               1.2500, 3, 'https://storage.gloryclinic.id/waste/handover-0901.jpg',
               'HANDED_OVER', 'Serah terima limbah B3 ke transporter berizin KLHK.', v_user
          FROM master.vendors v
         WHERE v.vendor_code = 'VND-LOGISTIK'
        ON CONFLICT (manifest_number) DO UPDATE SET
            festronik_manifest_number = EXCLUDED.festronik_manifest_number,
            total_weight_kilogram = EXCLUDED.total_weight_kilogram,
            total_containers = EXCLUDED.total_containers,
            updated_at = CURRENT_TIMESTAMP
        RETURNING id INTO v_manifest;

        IF v_manifest IS NOT NULL THEN
            INSERT INTO waste.waste_manifest_items
                (waste_manifest_id, clinical_waste_log_id, weight_kilogram, container_count)
            VALUES (v_manifest, v_log_handed, 1.2500, 3)
            ON CONFLICT (clinical_waste_log_id) DO NOTHING;

            UPDATE waste.clinical_waste_logs SET status = 'HANDED_OVER', updated_at = NOW()
             WHERE id = v_log_handed AND status = 'STORED_IN_TPS';
        END IF;
    END IF;

    -- 3e. Satu rekonsiliasi vial bekas.
    INSERT INTO waste.empty_container_reconciliations
        (reconciliation_number, company_id, outlet_id, reconciliation_date,
         item_type, product_id, ingredient_id, unit_id,
         expected_consumed_quantity, returned_empty_quantity, variance_quantity,
         discrepancy_notes, verified_by_user_id)
    SELECT 'REK-' || v_month || '-0901', v_company, v_outlet, CURRENT_DATE - 1,
           'INGREDIENT', NULL, i.id, i.unit_id, 10, 8, 2,
           'Dua vial belum diserahkan perawat jaga; investigasi dan serahkan paling lambat besok.',
           v_user
      FROM master.ingredients i
     WHERE i.code = 'ING-BOTOX-100'
    ON CONFLICT (reconciliation_number) DO NOTHING;

    RAISE NOTICE 'Seeder limbah: data demo % berhasil disiapkan pada cabang %', v_month, v_outlet;
END $$;

COMMIT;
