BEGIN;

-- a delivery with no order may have no supplier, such as stock the owner bought at a wholesale market
ALTER TABLE purchase_orders
    ALTER COLUMN supplier_id DROP NOT NULL;

ALTER TABLE purchase_orders
    ADD CONSTRAINT purchase_orders_supplier_unless_unplanned CHECK (supplier_id IS NOT NULL OR unplanned);

COMMIT;
