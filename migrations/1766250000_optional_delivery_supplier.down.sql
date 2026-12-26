BEGIN;

ALTER TABLE purchase_orders
    DROP CONSTRAINT purchase_orders_supplier_unless_unplanned;

INSERT INTO suppliers (name)
SELECT      'No supplier'
WHERE       EXISTS (SELECT 1 FROM purchase_orders WHERE supplier_id IS NULL)
ON CONFLICT (name) DO NOTHING;

UPDATE      purchase_orders
SET         supplier_id = (SELECT id FROM suppliers WHERE name = 'No supplier')
WHERE       supplier_id IS NULL;

ALTER TABLE purchase_orders
    ALTER COLUMN supplier_id SET NOT NULL;

COMMIT;
