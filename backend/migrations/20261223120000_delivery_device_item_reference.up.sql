BEGIN;

-- Pengiriman masuk dari PO sebelum GRN belum memiliki unit fisik terdaftar,
-- sehingga baris DEVICE boleh menyimpan device_name tanpa device_id.
ALTER TABLE delivery.shipment_items
    DROP CONSTRAINT IF EXISTS chk_shipment_items_item_reference;

ALTER TABLE delivery.shipment_items
    ADD CONSTRAINT chk_shipment_items_item_reference CHECK (
        (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL) OR
        (item_type = 'DEVICE'     AND product_id IS NULL AND ingredient_id IS NULL
            AND (device_id IS NOT NULL OR device_name IS NOT NULL))
    );

COMMIT;
