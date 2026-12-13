BEGIN;

ALTER TABLE stock_movements DROP COLUMN unit_cost_kobo;
DROP TABLE product_costs;
DROP TABLE purchase_order_events;
DROP TABLE purchase_order_lines;
DROP TABLE purchase_orders;
DROP TYPE purchase_order_status;
DROP TABLE suppliers;

COMMIT;
