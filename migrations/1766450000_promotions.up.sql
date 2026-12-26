BEGIN;

CREATE TYPE promotion_kind AS ENUM ('percent', 'amount');

-- a sale price for a set time: percent off, or kobo off per item (per kilogram for weighed products)
CREATE TABLE product_promotions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id   BIGINT NOT NULL REFERENCES products (id),
    kind         promotion_kind NOT NULL,
    value        BIGINT NOT NULL CHECK (value > 0),
    starts_at    TIMESTAMPTZ NOT NULL,
    ends_at      TIMESTAMPTZ NOT NULL,
    cancelled_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CHECK (kind <> 'percent' OR value <= 90)
);

COMMENT ON COLUMN product_promotions.value IS 'Percent off (1 to 90), or kobo off per item, or per kilogram for weighed products.';

CREATE INDEX idx_product_promotions_product ON product_promotions (product_id, ends_at);

COMMIT;
