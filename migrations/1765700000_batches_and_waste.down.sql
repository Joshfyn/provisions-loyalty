ALTER TABLE stock_movements DROP COLUMN IF EXISTS idempotency_key;
DROP TABLE IF EXISTS stock_batches;
