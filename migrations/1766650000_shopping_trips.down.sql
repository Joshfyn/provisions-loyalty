BEGIN;

DELETE FROM supplier_feedback f
USING       purchase_orders po
WHERE       po.id = f.purchase_order_id
    AND     po.is_trip;

ALTER TABLE supplier_feedback
    DROP CONSTRAINT supplier_feedback_pkey;

ALTER TABLE supplier_feedback
    ADD PRIMARY KEY (purchase_order_id);

DROP INDEX idx_purchase_order_lines_client_key;

ALTER TABLE purchase_order_lines
    DROP COLUMN supplier_id,
    DROP COLUMN planned_quantity,
    DROP COLUMN paid_kobo,
    DROP COLUMN bought_at,
    DROP COLUMN not_found,
    DROP COLUMN client_key;

-- trips have no single vendor, so they stay as deliveries with no order
UPDATE      purchase_orders
SET         unplanned   = TRUE
WHERE       is_trip
    AND     supplier_id IS NULL;

ALTER TABLE purchase_orders
    DROP CONSTRAINT purchase_orders_supplier_unless_unplanned;

ALTER TABLE purchase_orders
    ADD CONSTRAINT purchase_orders_supplier_unless_unplanned CHECK (supplier_id IS NOT NULL OR unplanned);

ALTER TABLE purchase_orders
    DROP COLUMN is_trip;

COMMIT;
