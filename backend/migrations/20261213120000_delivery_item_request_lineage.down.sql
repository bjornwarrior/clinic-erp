-- =============================================================================
-- ROLLBACK MIGRASI TERPADU SPRINT 3.3
-- Idempoten: seluruh DROP memakai IF EXISTS.
-- =============================================================================

BEGIN;

DROP INDEX IF EXISTS inventory.idx_stock_transfers_item_request;
DROP INDEX IF EXISTS purchasing.idx_po_applied_discounts_po;
DROP INDEX IF EXISTS purchasing.idx_pr_po_links_po;
DROP INDEX IF EXISTS purchasing.idx_pr_po_links_pr;
DROP INDEX IF EXISTS purchasing.idx_vendor_discount_rules_vendor;
DROP INDEX IF EXISTS inventory.idx_item_request_fulfillments_pr;
DROP INDEX IF EXISTS inventory.idx_item_request_fulfillments_transfer;
DROP INDEX IF EXISTS inventory.idx_item_request_fulfillments_request;
DROP INDEX IF EXISTS inventory.idx_item_request_items_request;
DROP INDEX IF EXISTS inventory.idx_item_requests_outlet;
DROP INDEX IF EXISTS inventory.idx_item_requests_status_created;
DROP INDEX IF EXISTS delivery.idx_delivery_audit_logs_entity;
DROP INDEX IF EXISTS delivery.idx_cost_allocations_valuation_layer;
DROP INDEX IF EXISTS delivery.idx_cost_allocations_shipment_item;
DROP INDEX IF EXISTS delivery.idx_freight_costs_shipment;
DROP INDEX IF EXISTS delivery.idx_shipment_items_shipment;
DROP INDEX IF EXISTS delivery.idx_shipments_tracking;
DROP INDEX IF EXISTS delivery.idx_shipments_outlets;
DROP INDEX IF EXISTS delivery.idx_shipments_status_created;
DROP INDEX IF EXISTS delivery.idx_shipments_reference;
DROP INDEX IF EXISTS master.idx_outlets_central_warehouse;

-- Purchasing additions
ALTER TABLE purchasing.vendor_bills
    DROP COLUMN IF EXISTS early_payment_discount_taken_amount,
    DROP COLUMN IF EXISTS early_payment_deadline_date,
    DROP COLUMN IF EXISTS early_payment_discount_percentage,
    DROP COLUMN IF EXISTS discount_payment_term_days,
    DROP COLUMN IF EXISTS normal_payment_term_days;

ALTER TABLE purchasing.purchase_requests
    DROP COLUMN IF EXISTS item_request_id;

ALTER TABLE purchasing.purchase_order_items
    DROP COLUMN IF EXISTS discount_percentage,
    DROP COLUMN IF EXISTS discount_source,
    DROP COLUMN IF EXISTS discount_rule_id;

ALTER TABLE purchasing.purchase_orders
    DROP COLUMN IF EXISTS early_payment_discount_percentage,
    DROP COLUMN IF EXISTS discount_payment_term_days,
    DROP COLUMN IF EXISTS normal_payment_term_days,
    DROP COLUMN IF EXISTS early_payment_rule_id,
    DROP COLUMN IF EXISTS order_discount_amount,
    DROP COLUMN IF EXISTS order_discount_percentage,
    DROP COLUMN IF EXISTS order_discount_type,
    DROP COLUMN IF EXISTS order_discount_rule_id,
    DROP COLUMN IF EXISTS shipment_id;

DROP TABLE IF EXISTS purchasing.purchase_order_applied_discounts;
DROP TABLE IF EXISTS purchasing.purchase_request_order_links;
DROP TABLE IF EXISTS purchasing.vendor_discount_rules;

-- Inventory additions
ALTER TABLE inventory.stock_transfers
    DROP COLUMN IF EXISTS priority_rank,
    DROP COLUMN IF EXISTS item_request_id,
    DROP COLUMN IF EXISTS source_purchase_order_id,
    DROP COLUMN IF EXISTS shipment_id;

DROP TABLE IF EXISTS inventory.item_request_fulfillments;
DROP TABLE IF EXISTS inventory.item_request_items;
DROP TABLE IF EXISTS inventory.item_requests;

-- Delivery schema
DROP TABLE IF EXISTS delivery.proof_of_deliveries;
DROP TABLE IF EXISTS delivery.cost_allocations;
DROP TABLE IF EXISTS delivery.freight_costs;
DROP TABLE IF EXISTS delivery.shipment_items;
DROP TABLE IF EXISTS delivery.delivery_audit_logs;
DROP TABLE IF EXISTS delivery.shipments;
DROP SCHEMA IF EXISTS delivery;

ALTER TABLE master.outlets
    DROP COLUMN IF EXISTS is_central_warehouse;

-- RBAC cleanup
DELETE FROM iam.role_permissions
WHERE permission_id IN (
    SELECT id FROM iam.permissions
    WHERE code LIKE 'delivery:%'
       OR code LIKE 'inventory:item_request:%'
       OR code LIKE 'purchasing:discount:%'
       OR code = 'purchasing:request:fulfill_full'
       OR code = 'supply_chain:lineage:read'
);

DELETE FROM iam.permissions
WHERE code LIKE 'delivery:%'
   OR code LIKE 'inventory:item_request:%'
   OR code LIKE 'purchasing:discount:%'
   OR code = 'purchasing:request:fulfill_full'
   OR code = 'supply_chain:lineage:read';

COMMIT;
