-- =============================================================================
-- SEEDER SPRINT 3.3 — DELIVERY, ITEM REQUEST, DISKON VENDOR & LINEAGE
-- Idempoten: seluruh UUID deterministik + ON CONFLICT (id) DO UPDATE.
-- Aman dijalankan berulang kali tanpa menduplikasi dokumen.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. GUDANG PUSAT (boleh lebih dari satu) & CABANG SUMBER ACUAN
-- -----------------------------------------------------------------------------
-- Gudang pusat tidak lagi tunggal: pertahankan penanda pusat yang sudah ada dan
-- pastikan Gudang Pusat Sudirman aktif sebagai salah satu pusat.
UPDATE master.outlets SET is_central_warehouse = TRUE, updated_at = CURRENT_TIMESTAMP
WHERE code = 'OUT-JKT-01';

-- Wilayah Jabodetabek: seluruh cabang mengacu ke Gudang Pusat Sudirman.
UPDATE master.outlets o
   SET default_source_outlet_id = central.id,
       updated_at = CURRENT_TIMESTAMP
  FROM master.outlets central
 WHERE central.code = 'OUT-JKT-01'
   AND o.id <> central.id
   AND (o.code LIKE 'OUT-JKT-%' OR o.code LIKE 'OUT-BKS-%' OR o.code LIKE 'BXC-%')
   AND o.default_source_outlet_id IS DISTINCT FROM central.id;

-- Wilayah Batam: gunakan gudang pusat Batam bila tersedia, jika tidak gunakan
-- gudang pusat yang aktif pertama. Tidak membuat outlet baru.
UPDATE master.outlets o
   SET default_source_outlet_id = central.id,
       updated_at = CURRENT_TIMESTAMP
  FROM LATERAL (
      SELECT id FROM master.outlets
       WHERE is_central_warehouse = TRUE AND is_active = TRUE
       ORDER BY CASE WHEN code LIKE 'OUT-BTM%' THEN 0 ELSE 1 END, id
       LIMIT 1
  ) central
 WHERE o.id <> central.id
   AND o.code LIKE 'OUT-BTM-%'
   AND o.default_source_outlet_id IS DISTINCT FROM central.id;

-- -----------------------------------------------------------------------------
-- 2. ATURAN DISKON VENDOR (4 TIPE)
-- -----------------------------------------------------------------------------
INSERT INTO purchasing.vendor_discount_rules
    (id, rule_code, rule_name, vendor_id, discount_category, item_type, product_id, ingredient_id, unit_id,
     minimum_quantity, minimum_order_amount, discount_value_type, discount_percentage, discount_fixed_amount,
     normal_payment_term_days, discount_payment_term_days, valid_from, valid_until, is_active, notes, created_by_user_id)
VALUES
    ('d1000000-0000-4000-8000-000000000001', 'VD-ITEM-001', 'Diskon Item Sunscreen Eudora 5%', 1,
     'ITEM_LINE_DISCOUNT', 'PRODUCT', 27, NULL, 49,
     0, 0, 'PERCENTAGE', 5.00, 0, 30, 0, CURRENT_DATE, CURRENT_DATE + 365, TRUE,
     'Diskon per item untuk produk sunscreen pada setiap baris PO.', '03ec0002-4300-45fe-9391-a038a5b54b47'),
    ('d1000000-0000-4000-8000-000000000002', 'VD-QTY-001', 'Diskon Kuantitas Botox Tier 10 Vial', 1,
     'MINIMUM_QUANTITY_TIER', 'INGREDIENT', NULL, 28, 46,
     10, 0, 'PERCENTAGE', 7.50, 0, 30, 0, CURRENT_DATE, CURRENT_DATE + 365, TRUE,
     'Otomatis aktif saat total kuantitas Botox mencapai 10 vial.', '03ec0002-4300-45fe-9391-a038a5b54b47'),
    ('d1000000-0000-4000-8000-000000000003', 'VD-ORDER-001', 'Diskon Belanja PO Minimal Rp 25.000.000', 1,
     'MINIMUM_ORDER_AMOUNT', NULL, NULL, NULL, NULL,
     0, 25000000, 'PERCENTAGE', 3.00, 0, 30, 0, CURRENT_DATE, CURRENT_DATE + 365, TRUE,
     'Diskon header PO yang dibagi proporsional BY_VALUE ke HPP saat GRN.', '03ec0002-4300-45fe-9391-a038a5b54b47'),
    ('d1000000-0000-4000-8000-000000000004', 'VD-TERM-001', 'Termin 2/10 n/30 Pemasok Aesthetic', 2,
     'EARLY_PAYMENT_TERM', NULL, NULL, NULL, NULL,
     0, 0, 'PERCENTAGE', 2.00, 0, 30, 10, CURRENT_DATE, CURRENT_DATE + 365, TRUE,
     'Pelunasan sebelum 10 hari mendapat potongan 2%, jatuh tempo normal 30 hari.', '03ec0002-4300-45fe-9391-a038a5b54b47'),
    ('d1000000-0000-4000-8000-000000000005', 'VD-QTY-002', 'Diskon Kuantitas Serum Tier 5 Botol', 2,
     'MINIMUM_QUANTITY_TIER', 'PRODUCT', 28, NULL, 50,
     5, 0, 'PERCENTAGE', 4.00, 0, 30, 0, CURRENT_DATE, CURRENT_DATE + 365, TRUE,
     'Diskon kuantitas serum minimal 5 botol.', '03ec0002-4300-45fe-9391-a038a5b54b47')
ON CONFLICT (id) DO UPDATE SET
    rule_name = EXCLUDED.rule_name,
    discount_category = EXCLUDED.discount_category,
    discount_percentage = EXCLUDED.discount_percentage,
    minimum_quantity = EXCLUDED.minimum_quantity,
    minimum_order_amount = EXCLUDED.minimum_order_amount,
    normal_payment_term_days = EXCLUDED.normal_payment_term_days,
    discount_payment_term_days = EXCLUDED.discount_payment_term_days,
    is_active = EXCLUDED.is_active,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. ITEM REQUEST (4 DOKUMEN, VARIASI STATUS & PEMBUAT)
-- -----------------------------------------------------------------------------
INSERT INTO inventory.item_requests
    (id, item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
     purpose, urgency, needed_by_date, notes, status, validated_by_manager_user_id, validated_by_manager_at,
     approved_by_head_office_user_id, approved_by_head_office_at)
VALUES
    ('e1000000-0000-4000-8000-000000000001', 'IR-202612-0001', 16, 7,
     'a1c8bd07-8531-4dd0-818f-14d47071bac5', 'OUTLET_REPLENISHMENT', 'URGENT', CURRENT_DATE + 3,
     'Permintaan perawat untuk stok filler dan botox cabang Bekasi.', 'SUBMITTED', NULL, NULL, NULL, NULL),
    ('e1000000-0000-4000-8000-000000000002', 'IR-202612-0002', 15, 7,
     'bf0070d5-4242-4314-97a8-d2297a9e6499', 'CLINICAL_SERVICE', 'NORMAL', CURRENT_DATE + 7,
     'Kebutuhan treatment serum vitamin C minggu depan.', 'APPROVED',
     'bf0070d5-4242-4314-97a8-d2297a9e6499', CURRENT_TIMESTAMP - INTERVAL '2 days',
     '03ec0002-4300-45fe-9391-a038a5b54b47', CURRENT_TIMESTAMP - INTERVAL '1 day'),
    ('e1000000-0000-4000-8000-000000000003', 'IR-202612-0003', 16, 7,
     '293fd94e-eaf5-4d0c-8041-675027d5beb8', 'OUTLET_REPLENISHMENT', 'NORMAL', CURRENT_DATE + 5,
     'Permintaan apoteker untuk NaCl dan kasa steril.', 'PARTIALLY_FULFILLED',
     'bf0070d5-4242-4314-97a8-d2297a9e6499', CURRENT_TIMESTAMP - INTERVAL '3 days',
     '03ec0002-4300-45fe-9391-a038a5b54b47', CURRENT_TIMESTAMP - INTERVAL '2 days'),
    ('e1000000-0000-4000-8000-000000000004', 'IR-202612-0004', 15, 6,
     '2d392a97-f48c-4cbf-8538-af8f62c7e477', 'CAMPAIGN_EVENT', 'NORMAL', CURRENT_DATE - 2,
     'Kebutuhan kampanye bulanan cabang Kemang.', 'FULFILLED',
     '2d392a97-f48c-4cbf-8538-af8f62c7e477', CURRENT_TIMESTAMP - INTERVAL '6 days',
     '03ec0002-4300-45fe-9391-a038a5b54b47', CURRENT_TIMESTAMP - INTERVAL '5 days')
ON CONFLICT (id) DO UPDATE SET
    status = EXCLUDED.status,
    notes = EXCLUDED.notes,
    validated_by_manager_at = EXCLUDED.validated_by_manager_at,
    approved_by_head_office_at = EXCLUDED.approved_by_head_office_at,
    updated_at = CURRENT_TIMESTAMP;

-- Perbaiki referensi validator agar memakai pengguna yang benar-benar ada.
UPDATE inventory.item_requests
SET validated_by_manager_user_id = 'bf0070d5-4242-4314-97a8-d2297a9e6499'
WHERE id = 'e1000000-0000-4000-8000-000000000003';

INSERT INTO inventory.item_request_items
    (id, item_request_id, item_type, product_id, ingredient_id, unit_id, quantity_requested, quantity_transferred, quantity_purchased, notes)
VALUES
    ('f1000000-0000-4000-8000-000000000001', 'e1000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 29, 46, 10, 0, 0, 'Filler HA'),
    ('f1000000-0000-4000-8000-000000000002', 'e1000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 28, 46, 6, 0, 0, 'Botox'),
    ('f1000000-0000-4000-8000-000000000003', 'e1000000-0000-4000-8000-000000000002', 'PRODUCT', 28, NULL, 50, 12, 0, 0, 'Serum Vitamin C'),
    ('f1000000-0000-4000-8000-000000000004', 'e1000000-0000-4000-8000-000000000003', 'INGREDIENT', NULL, 31, 44, 20, 8, 12, 'NaCl untuk infus'),
    ('f1000000-0000-4000-8000-000000000005', 'e1000000-0000-4000-8000-000000000003', 'INGREDIENT', NULL, 34, 42, 15, 0, 15, 'Kasa steril'),
    ('f1000000-0000-4000-8000-000000000006', 'e1000000-0000-4000-8000-000000000004', 'PRODUCT', 27, NULL, 49, 8, 8, 0, 'Sunscreen'),
    ('f1000000-0000-4000-8000-000000000007', 'e1000000-0000-4000-8000-000000000004', 'PRODUCT', 26, NULL, 49, 5, 5, 0, 'Night cream')
ON CONFLICT (id) DO UPDATE SET
    quantity_requested = EXCLUDED.quantity_requested,
    quantity_transferred = EXCLUDED.quantity_transferred,
    quantity_purchased = EXCLUDED.quantity_purchased,
    notes = EXCLUDED.notes;

-- Jembatan M:N: IR → Item Transit (TRF) & IR → Purchase Request (PR).
INSERT INTO inventory.item_request_fulfillments
    (id, item_request_id, item_request_item_id, fulfillment_channel, source_outlet_id,
     stock_transfer_id, stock_transfer_item_id, purchase_request_id, purchase_request_item_id,
     requested_item_type, requested_product_id, requested_ingredient_id,
     fulfilled_item_type, fulfilled_product_id, fulfilled_ingredient_id,
     unit_id, allocated_quantity, is_substituted, substitution_reason, created_by_user_id)
VALUES
    ('a2000000-0000-4000-8000-000000000001', 'e1000000-0000-4000-8000-000000000003',
     'f1000000-0000-4000-8000-000000000004', 'STOCK_TRANSFER', 14,
     (SELECT id FROM inventory.stock_transfers WHERE transfer_number = 'SEED-TRF-S32-001' LIMIT 1), NULL, NULL, NULL,
     'INGREDIENT', NULL, 31, 'INGREDIENT', NULL, 31, 44, 8, FALSE, NULL,
     '293fd94e-eaf5-4d0c-8041-675027d5beb8'),
    ('a2000000-0000-4000-8000-000000000002', 'e1000000-0000-4000-8000-000000000003',
     'f1000000-0000-4000-8000-000000000004', 'PURCHASE_REQUEST', 14,
     NULL, NULL,
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003' LIMIT 1), NULL,
     'INGREDIENT', NULL, 31, 'INGREDIENT', NULL, 31, 44, 12, FALSE, NULL,
     '293fd94e-eaf5-4d0c-8041-675027d5beb8'),
    ('a2000000-0000-4000-8000-000000000003', 'e1000000-0000-4000-8000-000000000004',
     'f1000000-0000-4000-8000-000000000006', 'STOCK_TRANSFER', 14,
     (SELECT id FROM inventory.stock_transfers WHERE transfer_number = 'TRF-20261210-050179' LIMIT 1), NULL, NULL, NULL,
     'PRODUCT', 27, NULL, 'PRODUCT', 27, NULL, 49, 8, FALSE, NULL,
     '2d392a97-f48c-4cbf-8538-af8f62c7e477'),
    ('a2000000-0000-4000-8000-000000000004', 'e1000000-0000-4000-8000-000000000004',
     'f1000000-0000-4000-8000-000000000007', 'STOCK_TRANSFER', 14,
     (SELECT id FROM inventory.stock_transfers WHERE transfer_number = 'TRF-20261210-050179' LIMIT 1), NULL, NULL, NULL,
     'PRODUCT', 26, NULL, 'PRODUCT', 26, NULL, 49, 5, FALSE, NULL,
     '2d392a97-f48c-4cbf-8538-af8f62c7e477'),
    -- Contoh substitusi: kasa steril diminta, dipenuhi kasa steril merek lain (kode item sama).
    ('a2000000-0000-4000-8000-000000000005', 'e1000000-0000-4000-8000-000000000003',
     'f1000000-0000-4000-8000-000000000005', 'PURCHASE_REQUEST', 14,
     NULL, NULL,
     (SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = 'PR-202612-0003' LIMIT 1), NULL,
     'INGREDIENT', NULL, 34, 'INGREDIENT', NULL, 34, 42, 15, TRUE,
     'Merek kasa steril asal kosong; dipenuhi merek alternatif dengan spesifikasi setara.',
     '293fd94e-eaf5-4d0c-8041-675027d5beb8')
ON CONFLICT (id) DO UPDATE SET
    allocated_quantity = EXCLUDED.allocated_quantity,
    is_substituted = EXCLUDED.is_substituted,
    substitution_reason = EXCLUDED.substitution_reason;

-- Tautkan PR turunan IR & contoh draf transfer auto-FIFO pasca-GRN.
UPDATE purchasing.purchase_requests
SET item_request_id = 'e1000000-0000-4000-8000-000000000003'
WHERE purchase_request_number = 'PR-202612-0003';

INSERT INTO inventory.stock_transfers
    (id, transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, approved_by_user_id,
     requested_at, approved_at, status, notes, source_purchase_order_id, item_request_id, priority_rank)
VALUES
    ('b3000000-0000-4000-8000-000000000001', 'TRF-202612-9001', 14, 16,
     '293fd94e-eaf5-4d0c-8041-675027d5beb8', NULL, CURRENT_TIMESTAMP - INTERVAL '1 day', NULL, 'DRAFT',
     'Draf otomatis FIFO dari GRN PO-202612-0006 untuk IR-202612-0003.',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0006' LIMIT 1),
     'e1000000-0000-4000-8000-000000000003', 1),
    ('b3000000-0000-4000-8000-000000000002', 'TRF-202612-9002', 14, 15,
     '293fd94e-eaf5-4d0c-8041-675027d5beb8', NULL, CURRENT_TIMESTAMP - INTERVAL '1 day', NULL, 'DRAFT',
     'Draf otomatis FIFO dari GRN PO-202612-0006 untuk IR-202612-0004.',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0006' LIMIT 1),
     'e1000000-0000-4000-8000-000000000004', 2)
ON CONFLICT (id) DO UPDATE SET
    notes = EXCLUDED.notes,
    source_purchase_order_id = EXCLUDED.source_purchase_order_id,
    item_request_id = EXCLUDED.item_request_id,
    priority_rank = EXCLUDED.priority_rank;

-- Perbaiki referensi validator agar memakai pengguna yang benar-benar ada.
UPDATE inventory.item_requests
SET validated_by_manager_user_id = 'bf0070d5-4242-4314-97a8-d2297a9e6499'
WHERE id = 'e1000000-0000-4000-8000-000000000003';

INSERT INTO inventory.stock_transfer_items
    (id, stock_transfer_id, item_type, product_id, ingredient_id, quantity_requested)
VALUES
    ('c3000000-0000-4000-8000-000000000001', 'b3000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 31, 20),
    ('c3000000-0000-4000-8000-000000000002', 'b3000000-0000-4000-8000-000000000002', 'PRODUCT', 27, NULL, 8)
ON CONFLICT (id) DO UPDATE SET quantity_requested = EXCLUDED.quantity_requested;

-- -----------------------------------------------------------------------------
-- 4. SHIPMENT / SURAT JALAN (3 DOKUMEN)
-- -----------------------------------------------------------------------------
INSERT INTO delivery.shipments
    (id, shipment_number, tracking_number, company_id, reference_type, reference_id, shipment_scope, courier_id,
     driver_name, vehicle_plate_number, source_outlet_id, target_outlet_id,
     vendor_id, external_party_name, external_party_address, external_party_phone,
     origin_address, origin_city, destination_address, destination_city,
     status, shipped_at, estimated_arrival_at, delivered_at,
     total_weight_gram, total_volume_cubic_centimeter, total_packages, notes, created_by_user_id)
VALUES
    ('51000000-0000-4000-8000-000000000001', 'SHP-202612-0001', 'JNE-REG-883001', 1, 'STOCK_TRANSFER',
     (SELECT id FROM inventory.stock_transfers WHERE transfer_number = 'TRF-20261211-306693' LIMIT 1), 'INTERNAL_TRANSFER', 1,
     'Sutrisno', 'B 9021 KCD', 14, 16,
     NULL, NULL, NULL, NULL,
     'Jl. Jenderal Sudirman Kav. 52-53, Jakarta Selatan', 'Jakarta',
     'Jl. Kemang Raya No. 18, Jakarta Selatan', 'Jakarta',
     'DELIVERED', CURRENT_TIMESTAMP - INTERVAL '2 days', CURRENT_TIMESTAMP - INTERVAL '1 day 20 hours',
     CURRENT_TIMESTAMP - INTERVAL '1 day 18 hours', 3200, 18000, 2,
     'Pengiriman rutin filler dan botox ke cabang Bekasi.', '293fd94e-eaf5-4d0c-8041-675027d5beb8'),
    ('51000000-0000-4000-8000-000000000002', 'SHP-202612-0002', 'JTC-0092-771', 1, 'STOCK_TRANSFER',
     (SELECT id FROM inventory.stock_transfers WHERE transfer_number = 'TRF-20261210-050179' LIMIT 1), 'INTERNAL_TRANSFER', 6,
     'Bayu Pratama', 'B 8842 TRX', 15, 16,
     NULL, NULL, NULL, NULL,
     'Jl. Kemang Raya No. 18, Jakarta Selatan', 'Jakarta',
     'Jl. Ahmad Yani, Bekasi Selatan', 'Bekasi',
     'IN_TRANSIT', CURRENT_TIMESTAMP - INTERVAL '4 hours', CURRENT_TIMESTAMP + INTERVAL '4 hours', NULL,
     1500, 7200, 1, 'Transfer serum dan night cream dalam perjalanan.', '293fd94e-eaf5-4d0c-8041-675027d5beb8'),
    ('51000000-0000-4000-8000-000000000003', 'SHP-202612-0003', 'VND-MDK-20261210', 1, 'PURCHASE_ORDER',
     (SELECT id FROM purchasing.purchase_orders WHERE purchase_order_number = 'PO-202612-0004' LIMIT 1), 'EXTERNAL_INBOUND', 2,
     'Hendra Gunawan', 'B 7712 MED', NULL, 14,
     (SELECT po.vendor_id FROM purchasing.purchase_orders po WHERE po.purchase_order_number = 'PO-202612-0004' LIMIT 1),
     (SELECT v.name FROM master.vendors v JOIN purchasing.purchase_orders po ON po.vendor_id = v.id WHERE po.purchase_order_number = 'PO-202612-0004' LIMIT 1),
     (SELECT v.address FROM master.vendors v JOIN purchasing.purchase_orders po ON po.vendor_id = v.id WHERE po.purchase_order_number = 'PO-202612-0004' LIMIT 1),
     (SELECT v.phone FROM master.vendors v JOIN purchasing.purchase_orders po ON po.vendor_id = v.id WHERE po.purchase_order_number = 'PO-202612-0004' LIMIT 1),
     'Gudang PT Medika Distribusi Nusantara, Tangerang', 'Tangerang',
     'Gudang Pusat Glory Clinic Sudirman, Jakarta', 'Jakarta',
     'MANIFESTED', NULL, CURRENT_TIMESTAMP + INTERVAL '1 day', NULL,
     8600, 42000, 6, 'Pengiriman inbound vendor menuju Gudang Pusat.', '293fd94e-eaf5-4d0c-8041-675027d5beb8')
ON CONFLICT (id) DO UPDATE SET
    shipment_scope = EXCLUDED.shipment_scope,
    vendor_id = EXCLUDED.vendor_id,
    external_party_name = EXCLUDED.external_party_name,
    external_party_address = EXCLUDED.external_party_address,
    external_party_phone = EXCLUDED.external_party_phone,
    status = EXCLUDED.status,
    shipped_at = EXCLUDED.shipped_at,
    delivered_at = EXCLUDED.delivered_at,
    notes = EXCLUDED.notes,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO delivery.shipment_items
    (id, shipment_id, item_type, product_id, ingredient_id, unit_id, batch_id,
     quantity_shipped, quantity_received, quantity_damaged, unit_value_amount, weight_gram, volume_cubic_centimeter)
VALUES
    ('52000000-0000-4000-8000-000000000001', '51000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 29, 46,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-ING-BOTOX' LIMIT 1),
     6, 6, 0, 2850000, 1200, 3000),
    ('52000000-0000-4000-8000-000000000002', '51000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 28, 46,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-ING-BOTOX' LIMIT 1),
     4, 4, 0, 3100000, 800, 2100),
    ('52000000-0000-4000-8000-000000000003', '51000000-0000-4000-8000-000000000002', 'PRODUCT', 27, NULL, 49,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-PRD-SUN' LIMIT 1),
     8, 0, 0, 145000, 7000, 6000),
    ('52000000-0000-4000-8000-000000000004', '51000000-0000-4000-8000-000000000002', 'PRODUCT', 26, NULL, 49, NULL,
     5, 0, 0, 165000, 2500, 1200),
    ('52000000-0000-4000-8000-000000000005', '51000000-0000-4000-8000-000000000003', 'PRODUCT', 27, NULL, 49, NULL,
     60, 0, 0, 138000, 42000, 36000),
    ('52000000-0000-4000-8000-000000000006', '51000000-0000-4000-8000-000000000003', 'PRODUCT', 31, NULL, 43, NULL,
     20, 0, 0, 210000, 44000, 6000)
ON CONFLICT (id) DO UPDATE SET
    quantity_shipped = EXCLUDED.quantity_shipped,
    quantity_received = EXCLUDED.quantity_received,
    unit_value_amount = EXCLUDED.unit_value_amount;

INSERT INTO delivery.freight_costs
    (id, shipment_id, company_id, cost_type, amount, payment_bearer, payment_status, notes)
VALUES
    ('53000000-0000-4000-8000-000000000001', '51000000-0000-4000-8000-000000000001', 1, 'BASE_FREIGHT', 185000, 'BUYER', 'PAID', 'Tarif reguler JNE'),
    ('53000000-0000-4000-8000-000000000002', '51000000-0000-4000-8000-000000000001', 1, 'FUEL_SURCHARGE', 25000, 'BUYER', 'PAID', 'Biaya bahan bakar'),
    ('53000000-0000-4000-8000-000000000003', '51000000-0000-4000-8000-000000000001', 1, 'INSURANCE', 40000, 'BUYER', 'PAID', 'Asuransi pengiriman'),
    ('53000000-0000-4000-8000-000000000004', '51000000-0000-4000-8000-000000000002', 1, 'BASE_FREIGHT', 145000, 'BUYER', 'UNPAID', 'Tarif J&T Cargo'),
    ('53000000-0000-4000-8000-000000000005', '51000000-0000-4000-8000-000000000002', 1, 'PACKING_FEE', 15000, 'BUYER', 'UNPAID', 'Packing kayu ringan'),
    ('53000000-0000-4000-8000-000000000006', '51000000-0000-4000-8000-000000000003', 1, 'BASE_FREIGHT', 420000, 'BUYER', 'INCLUDED_IN_BILL', 'Ongkir inbound vendor'),
    ('53000000-0000-4000-8000-000000000007', '51000000-0000-4000-8000-000000000003', 1, 'LOADING_UNLOADING', 75000, 'BUYER', 'INCLUDED_IN_BILL', 'Bongkar muat gudang pusat')
ON CONFLICT (id) DO UPDATE SET
    amount = EXCLUDED.amount,
    payment_status = EXCLUDED.payment_status,
    notes = EXCLUDED.notes;

INSERT INTO delivery.cost_allocations
    (id, shipment_id, shipment_item_id, item_type, product_id, ingredient_id, batch_id,
     allocation_method, allocated_cost_amount, is_applied_to_cost_of_goods_sold)
VALUES
    ('54000000-0000-4000-8000-000000000001', '51000000-0000-4000-8000-000000000001',
     '52000000-0000-4000-8000-000000000001', 'INGREDIENT', NULL, 29,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-ING-BOTOX' LIMIT 1),
     'BY_WEIGHT', 150000, TRUE),
    ('54000000-0000-4000-8000-000000000002', '51000000-0000-4000-8000-000000000001',
     '52000000-0000-4000-8000-000000000002', 'INGREDIENT', NULL, 28,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-ING-BOTOX' LIMIT 1),
     'BY_WEIGHT', 100000, TRUE),
    ('54000000-0000-4000-8000-000000000003', '51000000-0000-4000-8000-000000000002',
     '52000000-0000-4000-8000-000000000003', 'PRODUCT', 27, NULL,
     (SELECT id FROM inventory.item_batches WHERE batch_number = 'SEED-PRD-SUN' LIMIT 1),
     'BY_VALUE', 120000, FALSE),
    ('54000000-0000-4000-8000-000000000004', '51000000-0000-4000-8000-000000000002',
     '52000000-0000-4000-8000-000000000004', 'PRODUCT', 26, NULL, NULL,
     'BY_VALUE', 40000, FALSE),
    ('54000000-0000-4000-8000-000000000005', '51000000-0000-4000-8000-000000000003',
     '52000000-0000-4000-8000-000000000005', 'PRODUCT', 27, NULL, NULL,
     'BY_VOLUME', 371250, FALSE),
    ('54000000-0000-4000-8000-000000000006', '51000000-0000-4000-8000-000000000003',
     '52000000-0000-4000-8000-000000000006', 'PRODUCT', 31, NULL, NULL,
     'BY_VOLUME', 123750, FALSE)
ON CONFLICT (id) DO UPDATE SET
    allocated_cost_amount = EXCLUDED.allocated_cost_amount,
    allocation_method = EXCLUDED.allocation_method;

INSERT INTO delivery.proof_of_deliveries
    (id, shipment_id, received_by_name, received_at, recipient_relation, signature_image_url,
     photo_proof_url, latitude, longitude, notes)
VALUES
    ('55000000-0000-4000-8000-000000000001', '51000000-0000-4000-8000-000000000001',
     'Ns. Citra Halimah, S.Kep', CURRENT_TIMESTAMP - INTERVAL '1 day 18 hours', 'Perawat Penerima',
     '/uploads/delivery/signatures/shp-202612-0001.png', '/uploads/delivery/photos/shp-202612-0001.jpg',
     -6.26084100, 106.81330100, 'Barang diterima lengkap, segel utuh.'),
    ('55000000-0000-4000-8000-000000000002', '51000000-0000-4000-8000-000000000003',
     'Rangga Inventory Manager', CURRENT_TIMESTAMP - INTERVAL '3 hours', 'Kepala Gudang Pusat',
     NULL, '/uploads/delivery/photos/shp-202612-0003.jpg',
     -6.22410000, 106.80890000, 'Penerimaan inbound vendor, menunggu pemeriksaan QC.')
ON CONFLICT (id) DO UPDATE SET
    received_by_name = EXCLUDED.received_by_name,
    received_at = EXCLUDED.received_at,
    notes = EXCLUDED.notes;

-- -----------------------------------------------------------------------------
-- 5. AUDIT PENGIRIMAN
-- -----------------------------------------------------------------------------
INSERT INTO delivery.delivery_audit_logs
    (entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
SELECT v.entity_type, v.entity_id, v.action, v.actor_user_id, v.actor_name, v.outlet_id, v.reason,
       v.old_values::jsonb, v.new_values::jsonb
FROM (VALUES
    ('SHIPMENT', '51000000-0000-4000-8000-000000000001'::uuid, 'CREATED',
     '293fd94e-eaf5-4d0c-8041-675027d5beb8'::uuid, 'Rangga Inventory Manager', 14, NULL,
     NULL, '{"status":"DRAFT","shipment_number":"SHP-202612-0001","reference_number":"TRF-20261211-306693"}'),
    ('SHIPMENT', '51000000-0000-4000-8000-000000000001'::uuid, 'DISPATCHED',
     '293fd94e-eaf5-4d0c-8041-675027d5beb8'::uuid, 'Rangga Inventory Manager', 14, NULL,
     '{"status":"MANIFESTED"}', '{"status":"IN_TRANSIT","shipment_number":"SHP-202612-0001"}'),
    ('SHIPMENT', '51000000-0000-4000-8000-000000000001'::uuid, 'DELIVERED',
     'a1c8bd07-8531-4dd0-818f-14d47071bac5'::uuid, 'Ns. Citra Halimah, S.Kep', 16, NULL,
     '{"status":"IN_TRANSIT"}', '{"status":"DELIVERED","shipment_number":"SHP-202612-0001","received_by":"Ns. Citra Halimah, S.Kep"}')
) AS v(entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
WHERE NOT EXISTS (
    SELECT 1 FROM delivery.delivery_audit_logs l
    WHERE l.entity_id = v.entity_id AND l.action = v.action
);

COMMIT;
