BEGIN;

DROP TABLE supplier_feedback;
ALTER TABLE purchase_orders DROP COLUMN notes;
ALTER TABLE suppliers DROP COLUMN email;

COMMIT;
