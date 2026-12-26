BEGIN;

DROP VIEW stock_batches_effective;
DROP TABLE stock_batch_expiry_changes;
DROP INDEX idx_stock_movements_batch;

ALTER TABLE stock_movements
    DROP COLUMN batch_id;

COMMIT;
