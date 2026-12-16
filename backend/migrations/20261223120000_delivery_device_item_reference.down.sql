BEGIN;

ALTER TABLE delivery.shipment_items
    DROP CONSTRAINT IF EXISTS chk_shipment_items_item_reference;

ALTER TABLE delivery.shipment_items
    ADD CONSTRAINT chk_shipment_items_item_reference CHECK (
        (item_type = 'PRODUCT'    AND product_id IS NOT NULL AND ingredient_id IS NULL AND device_id IS NULL) OR
        (item_type = 'INGREDIENT' AND ingredient_id IS NOT NULL AND product_id IS NULL AND device_id IS NULL) OR
        (item_type = 'DEVICE'     AND product_id IS NULL AND ingredient_id IS NULL AND device_id IS NOT NULL)
    );

COMMIT;
