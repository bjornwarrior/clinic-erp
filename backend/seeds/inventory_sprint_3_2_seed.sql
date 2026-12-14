-- =============================================================================
-- Seeder Idempoten : Modul Inventory Sprint 3.2
-- Transfer antar-cabang, Stock Opname, Reservasi Stok, Valuasi & Nomor Seri.
-- Aman dijalankan berulang kali (seluruh blok memakai guard NOT EXISTS).
--
-- Cakupan:
--   1. Master kurir internal & ekspedisi.
--   2. Backfill lapisan valuasi untuk saldo batch yang belum memiliki lapisan.
--   3. Satu reservasi stok aktif (HOLD kasir) pada ING-FILLER-HA.
--   4. Dua transfer antar-cabang: APPROVED (stok terkunci) dan IN_TRANSIT.
--   5. Satu sesi Stock Opname DIFFERENCE_FOUND + draf berita acara penyesuaian.
--   6. Tiga nomor seri perangkat ritel dengan masa garansi.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. KURIR
-- -----------------------------------------------------------------------------
INSERT INTO master.couriers
    (code, name, courier_type, driver_name, driver_phone, vehicle_plate_number, vehicle_type, outlet_id, is_active)
VALUES
    ('CR-JNE', 'JNE Express', 'EXTERNAL', NULL, NULL, NULL, NULL, NULL, true),
    ('CR-INTERNAL', 'Armada Internal Klinik', 'INTERNAL', 'Sutrisno', '0812-1000-8801', 'B 9021 KCD', 'Motor Box', (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), true),
    ('CR-INT-JKT', 'Armada Internal Jabodetabek', 'INTERNAL', 'Budi Santoso', '0812-1000-8802', 'B 9124 KLA', 'Box Truck', (SELECT id FROM master.outlets WHERE code = 'OUT-JKT-01'), true),
    ('CR-INT-BTM', 'Armada Internal Batam', 'INTERNAL', 'Rahmat Hidayat', '0812-1000-8803', 'BP 8410 ZD', 'Pickup', NULL, true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    courier_type = EXCLUDED.courier_type,
    driver_name = EXCLUDED.driver_name,
    driver_phone = EXCLUDED.driver_phone,
    vehicle_plate_number = EXCLUDED.vehicle_plate_number,
    vehicle_type = EXCLUDED.vehicle_type,
    outlet_id = EXCLUDED.outlet_id,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 2. BACKFILL LAPISAN VALUASI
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
-- 3. RESERVASI, TRANSFER, OPNAME & NOMOR SERI
-- -----------------------------------------------------------------------------
DO $$
DECLARE
    v_actor          UUID;
    v_filler         INT;
    v_botox          INT;
    v_syringe        INT;
    v_led            INT;
    v_lidocaine      INT;
    v_filler_batch   UUID;
    v_botox_batch    UUID;
    v_syringe_batch  UUID;
    v_led_batch      UUID;
    v_lido_batch     UUID;
    v_transfer       UUID;
    v_item           UUID;
    v_movement       UUID;
    v_count          UUID;
    v_adjustment     UUID;
    v_system         NUMERIC(18,4);
    v_avg_cost       NUMERIC(18,4);
BEGIN
    SELECT id INTO v_actor FROM iam.users WHERE username = 'inventory.manager' LIMIT 1;
    IF v_actor IS NULL THEN
        RAISE NOTICE 'Akun inventory.manager belum tersedia, seeder Sprint 3.2 dilewati';
        RETURN;
    END IF;

    SELECT id INTO v_filler FROM master.ingredients WHERE code = 'ING-FILLER-HA';
    SELECT id INTO v_botox FROM master.ingredients WHERE code = 'ING-BOTOX-100';
    SELECT id INTO v_syringe FROM master.ingredients WHERE code = 'ING-SYRINGE-1CC';
    SELECT id INTO v_lidocaine FROM master.ingredients WHERE code = 'ING-LIDOCAINE';
    SELECT id INTO v_led FROM master.products WHERE sku = 'PRD-LED-MASK';

    SELECT b.id INTO v_filler_batch FROM inventory.item_batches b
     WHERE b.ingredient_id = v_filler ORDER BY b.expiry_date ASC NULLS LAST LIMIT 1;
    SELECT b.id INTO v_botox_batch FROM inventory.item_batches b
     WHERE b.ingredient_id = v_botox ORDER BY b.expiry_date ASC NULLS LAST LIMIT 1;
    SELECT b.id INTO v_syringe_batch FROM inventory.item_batches b
     WHERE b.ingredient_id = v_syringe ORDER BY b.expiry_date ASC NULLS LAST LIMIT 1;
    SELECT b.id INTO v_led_batch FROM inventory.item_batches b
     WHERE b.product_id = v_led ORDER BY b.expiry_date ASC NULLS LAST LIMIT 1;
    SELECT b.id INTO v_lido_batch FROM inventory.item_batches b
     WHERE b.ingredient_id = v_lidocaine ORDER BY b.expiry_date ASC NULLS LAST LIMIT 1;

    -- 3a. Reservasi stok aktif (kunci kasir) pada ING-FILLER-HA.
    IF v_filler IS NOT NULL AND v_filler_batch IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM inventory.stock_reservations WHERE reference_number = 'HOLD-KASIR-S32-001') THEN
        INSERT INTO inventory.stock_reservations
            (item_type, ingredient_id, outlet_id, batch_id, quantity, reservation_type, source_type,
             reference_number, expires_at, status, notes, created_by_user_id)
        VALUES
            ('INGREDIENT', v_filler, 14, v_filler_batch, 2, 'HOLD', 'MANUAL',
             'HOLD-KASIR-S32-001', NOW() + INTERVAL '2 hours', 'ACTIVE',
             'Kunci kasir demo Sprint 3.2', v_actor);
        UPDATE inventory.product_stocks
           SET reserved_quantity = reserved_quantity + 2, updated_at = CURRENT_TIMESTAMP
         WHERE ingredient_id = v_filler AND outlet_id = 14 AND location_code = 'MAIN';
    END IF;

    -- 3b. Transfer APPROVED: stok cabang asal terkunci 48 jam.
    IF v_botox IS NOT NULL AND v_botox_batch IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM inventory.stock_transfers WHERE transfer_number = 'SEED-TRF-S32-001') THEN
        INSERT INTO inventory.stock_transfers
            (transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, approved_by_user_id,
             requested_at, approved_at, status, notes)
        VALUES
            ('SEED-TRF-S32-001', 14, 15, v_actor, v_actor,
             NOW() - INTERVAL '3 hours', NOW() - INTERVAL '2 hours', 'APPROVED',
             'Demo transfer disetujui menunggu pengiriman')
        RETURNING id INTO v_transfer;

        INSERT INTO inventory.stock_transfer_items
            (stock_transfer_id, item_type, ingredient_id, batch_id, quantity_requested)
        VALUES
            (v_transfer, 'INGREDIENT', v_botox, v_botox_batch, 2);

        INSERT INTO inventory.stock_reservations
            (item_type, ingredient_id, outlet_id, batch_id, quantity, reservation_type, source_type,
             source_id, reference_number, expires_at, status, created_by_user_id)
        VALUES
            ('INGREDIENT', v_botox, 14, v_botox_batch, 2, 'TRANSFER', 'TRANSFER',
             v_transfer, 'SEED-TRF-S32-001', NOW() + INTERVAL '48 hours', 'ACTIVE', v_actor);

        UPDATE inventory.product_stocks
           SET reserved_quantity = reserved_quantity + 2, updated_at = CURRENT_TIMESTAMP
         WHERE ingredient_id = v_botox AND outlet_id = 14 AND location_code = 'MAIN';

        INSERT INTO inventory.inventory_audit_logs
            (entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
        VALUES
            ('STOCK_TRANSFER', v_transfer, 'APPROVED', 14, v_actor, 'Seed demo transfer disetujui',
             NULL, jsonb_build_object('status', 'APPROVED', 'transfer_number', 'SEED-TRF-S32-001'));
    END IF;

    -- 3c. Transfer IN_TRANSIT: stok asal sudah dipotong FEFO + data kurir.
    IF v_syringe IS NOT NULL AND v_syringe_batch IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM inventory.stock_transfers WHERE transfer_number = 'SEED-TRF-S32-002') THEN
        INSERT INTO inventory.stock_transfers
            (transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, approved_by_user_id,
             requested_at, approved_at, status, notes)
        VALUES
            ('SEED-TRF-S32-002', 14, 16, v_actor, v_actor,
             NOW() - INTERVAL '1 day', NOW() - INTERVAL '20 hours', 'IN_TRANSIT',
             'Demo transfer dalam pengiriman ke Bekasi')
        RETURNING id INTO v_transfer;

        INSERT INTO inventory.stock_transfer_items
            (stock_transfer_id, item_type, ingredient_id, batch_id, quantity_requested, quantity_sent, unit_cost)
        VALUES
            (v_transfer, 'INGREDIENT', v_syringe, v_syringe_batch, 10, 10, 100);

        INSERT INTO delivery.shipments
            (shipment_number, tracking_number, company_id, reference_type, reference_id, shipment_scope,
             courier_id, driver_name, driver_phone, vehicle_plate_number, vehicle_type,
             source_outlet_id, target_outlet_id, origin_address, destination_address,
             status, shipped_at, estimated_arrival_at, total_weight_gram, total_volume_cubic_centimeter,
             total_packages, notes, created_by_user_id, created_at, updated_at)
        SELECT
            'SEED-SHP-S32-002', 'INT-S32-0001', o.company_id, 'STOCK_TRANSFER', v_transfer, 'INTERNAL_TRANSFER',
            c.id, c.driver_name, c.driver_phone, c.vehicle_plate_number, c.vehicle_type,
            st.source_outlet_id, st.target_outlet_id, src.address, dst.address,
            'IN_TRANSIT', NOW() - INTERVAL '6 hours', CURRENT_DATE + 1, 0, 0,
            1, 'Pengiriman internal pagi', v_actor, NOW() - INTERVAL '6 hours', NOW() - INTERVAL '6 hours'
        FROM master.couriers c
        JOIN inventory.stock_transfers st ON st.id = v_transfer
        JOIN master.outlets src ON src.id = st.source_outlet_id
        JOIN master.outlets dst ON dst.id = st.target_outlet_id
        JOIN master.outlets o ON o.id = st.source_outlet_id
        WHERE c.code = 'CR-INTERNAL'
        ON CONFLICT (shipment_number) DO NOTHING;

        INSERT INTO delivery.shipment_items
            (shipment_id, item_type, product_id, ingredient_id, unit_id, batch_id,
             quantity_shipped, unit_value_amount, weight_gram, volume_cubic_centimeter, stock_transfer_item_id)
        SELECT s.id, 'INGREDIENT', NULL, v_syringe,
               (SELECT unit_id FROM master.ingredients WHERE id = v_syringe),
               v_syringe_batch, 10, 100, 0, 0, sti.id
        FROM delivery.shipments s
        JOIN inventory.stock_transfer_items sti ON sti.stock_transfer_id = v_transfer
        WHERE s.shipment_number = 'SEED-SHP-S32-002'
          AND NOT EXISTS (
              SELECT 1 FROM delivery.shipment_items existing WHERE existing.shipment_id = s.id
          );

        UPDATE inventory.stock_transfers
           SET shipment_id = (SELECT id FROM delivery.shipments WHERE shipment_number = 'SEED-SHP-S32-002')
         WHERE id = v_transfer;

        INSERT INTO inventory.stock_movements
            (movement_number, outlet_id, movement_type, source_document_type, source_document_id,
             reference_number, created_by_user_id, notes)
        VALUES
            ('SEED-TRFO-S32-INTRANSIT', 14, 'TRANSFER_OUT', 'TRANSFER', v_transfer,
             'SEED-TRF-S32-002', v_actor, 'Seed pengiriman transfer Sprint 3.2')
        RETURNING id INTO v_movement;

        INSERT INTO inventory.stock_movement_details
            (stock_movement_id, item_type, ingredient_id, quantity, unit_cost, batch_id)
        VALUES
            (v_movement, 'INGREDIENT', v_syringe, 10, 100, v_syringe_batch);

        INSERT INTO inventory.stock_deltas
            (item_type, ingredient_id, outlet_id, delta_quantity, source_type, source_id, batch_id)
        VALUES
            ('INGREDIENT', v_syringe, 14, -10, 'TRANSFER_OUT', v_movement, v_syringe_batch);

        UPDATE inventory.batch_stocks
           SET quantity = quantity - 10, updated_at = CURRENT_TIMESTAMP
         WHERE batch_id = v_syringe_batch AND outlet_id = 14;

        UPDATE inventory.product_stocks
           SET quantity = quantity - 10, updated_at = CURRENT_TIMESTAMP
         WHERE ingredient_id = v_syringe AND outlet_id = 14 AND location_code = 'MAIN';

        UPDATE inventory.valuation_layers
           SET quantity_remaining = GREATEST(0, quantity_remaining - 10)
         WHERE batch_id = v_syringe_batch AND outlet_id = 14 AND quantity_remaining > 0;

        INSERT INTO inventory.inventory_audit_logs
            (entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
        VALUES
            ('STOCK_TRANSFER', v_transfer, 'SHIPPED', 14, v_actor, 'Seed transfer dalam pengiriman',
             NULL, jsonb_build_object('status', 'IN_TRANSIT', 'transfer_number', 'SEED-TRF-S32-002',
                                      'tracking_number', 'INT-S32-0001'));
    END IF;

    -- 3d. Stock Opname DIFFERENCE_FOUND + draf berita acara penyesuaian.
    IF v_lidocaine IS NOT NULL AND v_lido_batch IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM inventory.stock_counts WHERE count_number = 'SEED-OPN-S32') THEN
        SELECT bs.quantity INTO v_system
          FROM inventory.batch_stocks bs
         WHERE bs.batch_id = v_lido_batch AND bs.outlet_id = 14;

        SELECT COALESCE(SUM(v.quantity_remaining * v.unit_cost) / NULLIF(SUM(v.quantity_remaining), 0), 200)
          INTO v_avg_cost
          FROM inventory.valuation_layers v
         WHERE v.batch_id = v_lido_batch AND v.outlet_id = 14 AND v.quantity_remaining > 0;

        INSERT INTO inventory.stock_counts
            (count_number, outlet_id, count_type, location_code, scheduled_date, counted_at,
             status, counted_by_user_id, notes)
        VALUES
            ('SEED-OPN-S32', 14, 'SPOT', 'MAIN', CURRENT_DATE, NOW() - INTERVAL '1 hour',
             'DIFFERENCE_FOUND', v_actor, 'Demo opname spot bahan anestesi')
        RETURNING id INTO v_count;

        INSERT INTO inventory.stock_count_items
            (stock_count_id, item_type, ingredient_id, batch_id, system_qty, physical_qty, unit_cost, note)
        VALUES
            (v_count, 'INGREDIENT', v_lidocaine, v_lido_batch, v_system,
             GREATEST(0, v_system - 5), COALESCE(v_avg_cost, 200), 'Selisih kurang 5 unit');

        INSERT INTO inventory.stock_adjustments
            (adjustment_number, outlet_id, adjustment_type, stock_count_id, status, reason, created_by_user_id)
        VALUES
            ('SEED-ADJ-S32-01', 14, 'OPNAME_VARIANCE', v_count, 'DRAFT',
             'Berita acara selisih opname SEED-OPN-S32', v_actor)
        RETURNING id INTO v_adjustment;

        INSERT INTO inventory.stock_adjustment_items
            (stock_adjustment_id, item_type, ingredient_id, batch_id, quantity_delta, unit_cost, note)
        VALUES
            (v_adjustment, 'INGREDIENT', v_lidocaine, v_lido_batch, -5,
             COALESCE(v_avg_cost, 200), 'Selisih kurang hasil hitung fisik');

        INSERT INTO inventory.inventory_audit_logs
            (entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
        VALUES
            ('STOCK_COUNT', v_count, 'APPROVED', 14, v_actor, 'Seed opname selisih',
             NULL, jsonb_build_object('status', 'DIFFERENCE_FOUND', 'count_number', 'SEED-OPN-S32',
                                      'variance_lines', 1)),
            ('STOCK_ADJUSTMENT', v_adjustment, 'CREATED', 14, v_actor, 'Seed draf penyesuaian opname',
             NULL, jsonb_build_object('adjustment_number', 'SEED-ADJ-S32-01',
                                      'adjustment_type', 'OPNAME_VARIANCE'));
    END IF;

    -- 3e. Nomor seri perangkat ritel.
    IF v_led IS NOT NULL THEN
        INSERT INTO inventory.item_serial_numbers
            (product_id, serial_number, batch_id, outlet_id, status, warranty_start, warranty_end)
        SELECT v_led, s.serial, v_led_batch, 14, s.status,
               CURRENT_DATE - 30, CURRENT_DATE + 335
        FROM (VALUES
            ('LED-GLOW-0001', 'IN_STOCK'),
            ('LED-GLOW-0002', 'SOLD'),
            ('LED-GLOW-0003', 'RETURNED')
        ) AS s(serial, status)
        WHERE NOT EXISTS (
            SELECT 1 FROM inventory.item_serial_numbers x
            WHERE x.product_id = v_led AND x.serial_number = s.serial
        );
    END IF;
END $$;

COMMIT;
