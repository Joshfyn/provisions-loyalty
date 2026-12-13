CREATE TABLE stock_batches (
    id                      BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id              BIGINT NOT NULL REFERENCES products (id),
    purchase_order_line_id  BIGINT REFERENCES purchase_order_lines (id),
    batch_number            TEXT,
    expiry_date             DATE,
    quantity                BIGINT NOT NULL CHECK (quantity > 0),
    unit_cost_kobo          BIGINT NOT NULL CHECK (unit_cost_kobo >= 0),
    received_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_stock_batches_product ON stock_batches (product_id, expiry_date);

CREATE TRIGGER trg_stock_batches_no_update
    BEFORE UPDATE OR DELETE ON stock_batches
    FOR EACH ROW EXECUTE FUNCTION block_ledger_mutation();

CREATE TRIGGER trg_stock_batches_no_truncate
    BEFORE TRUNCATE ON stock_batches
    FOR EACH STATEMENT EXECUTE FUNCTION block_ledger_mutation();

ALTER TABLE stock_movements ADD COLUMN idempotency_key UUID UNIQUE;
