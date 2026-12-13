ALTER TABLE customer_stats ADD COLUMN bulk_tier TEXT;

CREATE INDEX idx_transaction_items_transaction_product ON transaction_items (transaction_id, product_id);
