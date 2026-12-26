BEGIN;

-- corrections are ledger rows and stay

DELETE FROM product_reorder_settings
WHERE       supplier_id IS NULL;

ALTER TABLE product_reorder_settings
    ALTER COLUMN supplier_id SET NOT NULL;

COMMIT;
