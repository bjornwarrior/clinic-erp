-- =============================================================================
-- ROLLBACK MODUL PENGADAAN & PENERIMAAN BARANG (`purchasing`) — MVP-1
-- Idempoten: DROP ... IF EXISTS, penghapusan izin/peran yang dibuat migrasi.
-- =============================================================================

BEGIN;

-- 1. Hapus izin & relasi peran yang dibuat untuk modul purchasing.
DELETE FROM iam.role_permissions
 WHERE permission_id IN (SELECT id FROM iam.permissions WHERE module = 'purchasing');

DELETE FROM iam.permissions WHERE module = 'purchasing';

-- Peran tambahan hanya dihapus jika tidak lagi dipakai pengguna.
DELETE FROM iam.roles
 WHERE code IN ('PROCUREMENT_MGR', 'FINANCE_MGR', 'APOTEKER')
   AND NOT EXISTS (
        SELECT 1 FROM iam.user_roles ur WHERE ur.role_id = iam.roles.id
   );

-- 2. Hapus seluruh tabel purchasing (urutan dependensi).
DROP TABLE IF EXISTS purchasing.purchasing_audit_logs;
DROP TABLE IF EXISTS purchasing.three_way_matches;
DROP TABLE IF EXISTS purchasing.debit_note_items;
DROP TABLE IF EXISTS purchasing.debit_notes;
DROP TABLE IF EXISTS purchasing.vendor_bills;
DROP TABLE IF EXISTS purchasing.goods_receipt_items;
DROP TABLE IF EXISTS purchasing.goods_receipts;
DROP TABLE IF EXISTS purchasing.purchase_order_items;
DROP TABLE IF EXISTS purchasing.purchase_orders;
DROP TABLE IF EXISTS purchasing.purchase_request_items;
DROP TABLE IF EXISTS purchasing.purchase_requests;

DROP SCHEMA IF EXISTS purchasing;

-- 3. Kembalikan penyelarasan master.
ALTER TABLE master.products
    DROP COLUMN IF EXISTS weight_gram,
    DROP COLUMN IF EXISTS volume_cubic_centimeter;

ALTER TABLE master.ingredients
    DROP COLUMN IF EXISTS weight_gram,
    DROP COLUMN IF EXISTS volume_cubic_centimeter;

ALTER TABLE master.couriers
    DROP COLUMN IF EXISTS contact_person_name,
    DROP COLUMN IF EXISTS phone_number,
    DROP COLUMN IF EXISTS email_address;

ALTER TABLE master.couriers DROP CONSTRAINT IF EXISTS couriers_courier_type_check;
UPDATE master.couriers
   SET courier_type = CASE
        WHEN courier_type = '3PL_EXPRESS' THEN 'EXPRESS'
        WHEN courier_type = 'INTERNAL_DRIVER' THEN 'INTERNAL'
        ELSE courier_type
       END
 WHERE courier_type IN ('3PL_EXPRESS', 'INTERNAL_DRIVER');
ALTER TABLE master.couriers ALTER COLUMN courier_type SET DEFAULT 'EXPRESS';
ALTER TABLE master.couriers
    ADD CONSTRAINT couriers_courier_type_check
    CHECK (courier_type IN ('EXPRESS', 'REGULER', 'SAME_DAY', 'INSTANT', 'INTERNAL', 'OTHER'));

COMMIT;
