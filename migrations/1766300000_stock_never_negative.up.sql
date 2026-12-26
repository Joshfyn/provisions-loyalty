BEGIN;

-- an owner can set a low-stock level without picking a supplier; reorder suggestions still need one
ALTER TABLE product_reorder_settings
    ALTER COLUMN supplier_id DROP NOT NULL;

-- stock never shows below zero: bring any negative stock back to zero with a correction the owner can see
INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason)
SELECT      product_id, 'adjusted', -quantity, 'sold with none in stock; set to 0, please count it'
FROM        stock_levels
WHERE       quantity < 0;

COMMIT;
