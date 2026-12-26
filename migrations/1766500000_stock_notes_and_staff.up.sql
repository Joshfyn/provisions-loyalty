BEGIN;

-- who made a stock change from the receiving app; NULL is the owner or the system
ALTER TABLE stock_movements
    ADD COLUMN staff_id UUID REFERENCES staff (id);

CREATE TYPE stock_note_resolution AS ENUM ('counted', 'received_later', 'dismissed');

-- a sale of an item the system showed none of, for the owner to check
CREATE TABLE stock_notes (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id     BIGINT NOT NULL REFERENCES products (id),
    quantity       BIGINT NOT NULL CHECK (quantity > 0),
    transaction_id UUID REFERENCES transactions (id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolution     stock_note_resolution,
    resolved_at    TIMESTAMPTZ,
    resolved_by    UUID REFERENCES staff (id),
    CHECK ((resolution IS NULL) = (resolved_at IS NULL))
);

COMMENT ON COLUMN stock_notes.quantity IS 'How much was sold beyond the stock shown: items, or grams for weighed products.';

CREATE INDEX idx_stock_notes_open ON stock_notes (product_id) WHERE resolved_at IS NULL;

COMMIT;
