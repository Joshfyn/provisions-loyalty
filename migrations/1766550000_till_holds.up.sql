BEGIN;

-- items in sales a till has put on hold, so other tills don't sell them too
CREATE TABLE till_holds (
    device_id  UUID NOT NULL REFERENCES devices (id),
    hold_id    UUID NOT NULL,
    product_id BIGINT NOT NULL REFERENCES products (id),
    quantity   BIGINT NOT NULL CHECK (quantity > 0),
    held_at    TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, hold_id, product_id)
);

COMMENT ON TABLE till_holds IS 'Replaced as a whole by each till on sync. Rows not refreshed for 4 hours no longer count.';
COMMENT ON COLUMN till_holds.quantity IS 'Items, or grams for weighed products.';

CREATE INDEX idx_till_holds_product ON till_holds (product_id);

COMMIT;
