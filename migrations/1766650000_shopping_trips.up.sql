BEGIN;

-- a trip is a shopping list the owner buys at the market, from any number of sellers
ALTER TABLE purchase_orders
    ADD COLUMN is_trip BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE purchase_orders
    DROP CONSTRAINT purchase_orders_supplier_unless_unplanned;

ALTER TABLE purchase_orders
    ADD CONSTRAINT purchase_orders_supplier_unless_unplanned CHECK (supplier_id IS NOT NULL OR unplanned OR is_trip);

ALTER TABLE purchase_order_lines
    ADD COLUMN supplier_id      BIGINT REFERENCES suppliers (id),
    ADD COLUMN planned_quantity BIGINT CHECK (planned_quantity > 0),
    ADD COLUMN paid_kobo        BIGINT CHECK (paid_kobo >= 0),
    ADD COLUMN bought_at        TIMESTAMPTZ,
    ADD COLUMN not_found        BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN client_key       UUID;

COMMENT ON COLUMN purchase_order_lines.supplier_id IS 'The seller of a trip line, when the owner names one.';
COMMENT ON COLUMN purchase_order_lines.planned_quantity IS 'What a trip line planned to buy, kept when the amount bought differs.';
COMMENT ON COLUMN purchase_order_lines.paid_kobo IS 'What was paid for the whole trip line; unit_cost_kobo is worked out from it.';
COMMENT ON COLUMN purchase_order_lines.client_key IS 'Set by the phone when it adds a line, so a resend after a lost reply adds nothing.';

CREATE UNIQUE INDEX idx_purchase_order_lines_client_key ON purchase_order_lines (purchase_order_id, client_key);

-- a trip can rate each of its sellers
ALTER TABLE supplier_feedback
    DROP CONSTRAINT supplier_feedback_pkey;

ALTER TABLE supplier_feedback
    ADD PRIMARY KEY (purchase_order_id, supplier_id);

COMMIT;
