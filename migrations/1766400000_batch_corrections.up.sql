BEGIN;

-- a stock change can belong to one batch, so a recount or a write-off corrects that batch
ALTER TABLE stock_movements
    ADD COLUMN batch_id BIGINT REFERENCES stock_batches (id);

CREATE INDEX idx_stock_movements_batch ON stock_movements (batch_id) WHERE batch_id IS NOT NULL;

-- expiry date corrections are new rows; the newest one counts
CREATE TABLE stock_batch_expiry_changes (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_id    BIGINT NOT NULL REFERENCES stock_batches (id),
    expiry_date DATE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_stock_batch_expiry_changes_batch ON stock_batch_expiry_changes (batch_id, id);

CREATE TRIGGER trg_stock_batch_expiry_changes_no_update
    BEFORE UPDATE OR DELETE ON stock_batch_expiry_changes
    FOR EACH ROW EXECUTE FUNCTION block_ledger_mutation();

-- each batch with its corrections applied: quantity plus its own stock changes, and the newest expiry date
CREATE VIEW stock_batches_effective AS
SELECT      b.id, b.product_id, b.purchase_order_line_id, b.batch_number,
            CASE WHEN ec.id IS NULL THEN b.expiry_date ELSE ec.expiry_date END AS expiry_date,
            b.quantity + COALESCE(adj.delta, 0) AS quantity,
            b.unit_cost_kobo, b.received_at
FROM        stock_batches b
LEFT JOIN   LATERAL (
                SELECT      c.id, c.expiry_date
                FROM        stock_batch_expiry_changes c
                WHERE       c.batch_id = b.id
                ORDER BY    c.id DESC
                LIMIT       1
            ) ec
    ON      TRUE
LEFT JOIN   LATERAL (
                SELECT      SUM(m.quantity_delta) AS delta
                FROM        stock_movements m
                WHERE       m.batch_id = b.id
            ) adj
    ON      TRUE;

COMMIT;
