CREATE TYPE stock_count_status AS ENUM ('open', 'closed', 'approved');

CREATE TABLE stock_counts (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status       stock_count_status NOT NULL DEFAULT 'open',
    note         TEXT,
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at    TIMESTAMPTZ,
    approved_at  TIMESTAMPTZ
);

CREATE TABLE stock_count_lines (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stock_count_id     UUID NOT NULL REFERENCES stock_counts (id),
    product_id         BIGINT NOT NULL REFERENCES products (id),
    expected_quantity  BIGINT NOT NULL,
    counted_quantity   BIGINT CHECK (counted_quantity >= 0),
    difference         BIGINT,
    unit_cost_kobo     BIGINT,
    value_kobo         BIGINT,
    UNIQUE (stock_count_id, product_id)
);
