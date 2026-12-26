BEGIN;

DROP TABLE unknown_delivery_items;

ALTER TABLE purchase_order_events
    DROP COLUMN staff_id;

DROP INDEX idx_purchase_orders_needs_review;

ALTER TABLE purchase_orders
    DROP COLUMN reviewed_at,
    DROP COLUMN needs_review,
    DROP COLUMN unplanned,
    DROP COLUMN created_by_staff_id;

UPDATE purchase_order_lines SET unit_cost_kobo = 0 WHERE unit_cost_kobo IS NULL;

ALTER TABLE purchase_order_lines
    ALTER COLUMN unit_cost_kobo SET NOT NULL;

DROP TABLE staff_sessions;
DROP TABLE staff;

COMMIT;
