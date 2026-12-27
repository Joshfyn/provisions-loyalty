BEGIN;

ALTER TABLE suppliers
    ADD COLUMN email TEXT CHECK (email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$');

ALTER TABLE purchase_orders
    ADD COLUMN notes TEXT CHECK (length(notes) <= 1000);

-- the owner's rating of a vendor for one inbound
CREATE TABLE supplier_feedback (
    purchase_order_id UUID PRIMARY KEY REFERENCES purchase_orders (id),
    supplier_id       BIGINT NOT NULL REFERENCES suppliers (id),
    rating            SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment           TEXT CHECK (length(comment) <= 500),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_supplier_feedback_supplier ON supplier_feedback (supplier_id, updated_at DESC);

COMMIT;
