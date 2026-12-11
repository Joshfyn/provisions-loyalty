BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE customer_segment AS ENUM ('household', 'commercial', 'unclassified');
CREATE TYPE product_unit_type AS ENUM ('weight_grams', 'unit');
CREATE TYPE payment_method AS ENUM ('pos_card', 'bank_transfer', 'cash');
CREATE TYPE loyalty_reason AS ENUM ('purchase', 'redemption', 'adjustment', 'milestone_bonus');

CREATE TABLE customers (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_number  TEXT NOT NULL UNIQUE
                  CHECK (phone_number ~ '^\+?[1-9][0-9]{7,14}$'),
    full_name     TEXT,
    segment       customer_segment NOT NULL DEFAULT 'unclassified',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE products (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku              TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    category         TEXT NOT NULL,
    unit_type        product_unit_type NOT NULL,
    unit_price_kobo  BIGINT NOT NULL CHECK (unit_price_kobo >= 0),
    is_active        BOOLEAN NOT NULL DEFAULT TRUE
);

COMMENT ON COLUMN products.unit_price_kobo IS
    'Kobo per item for unit_type=unit; kobo per KILOGRAM for unit_type=weight_grams.';

CREATE TABLE transactions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key    UUID NOT NULL UNIQUE,
    customer_id        UUID REFERENCES customers (id),
    total_amount_kobo  BIGINT NOT NULL CHECK (total_amount_kobo >= 0),
    payment_method     payment_method NOT NULL,
    device_id          TEXT,
    occurred_at        TIMESTAMPTZ NOT NULL,
    synced_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_transactions_customer_occurred
    ON transactions (customer_id, occurred_at DESC);

CREATE TABLE transaction_items (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id     UUID NOT NULL REFERENCES transactions (id) ON DELETE RESTRICT,
    product_id         BIGINT NOT NULL REFERENCES products (id),
    quantity_or_grams  INTEGER NOT NULL CHECK (quantity_or_grams > 0),
    unit_price_kobo    BIGINT NOT NULL CHECK (unit_price_kobo >= 0),
    line_total_kobo    BIGINT NOT NULL CHECK (line_total_kobo >= 0)
);

CREATE INDEX idx_transaction_items_transaction ON transaction_items (transaction_id);
CREATE INDEX idx_transaction_items_product     ON transaction_items (product_id);

CREATE TABLE loyalty_ledger (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     UUID NOT NULL REFERENCES customers (id),
    transaction_id  UUID REFERENCES transactions (id),
    points_delta    BIGINT NOT NULL CHECK (points_delta <> 0),
    reason          loyalty_reason NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_loyalty_ledger_customer ON loyalty_ledger (customer_id);

CREATE UNIQUE INDEX uq_loyalty_ledger_purchase_per_txn
    ON loyalty_ledger (transaction_id)
    WHERE reason = 'purchase';

CREATE FUNCTION loyalty_ledger_block_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'loyalty_ledger is append-only; insert an adjustment row instead'
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER trg_loyalty_ledger_no_update
    BEFORE UPDATE OR DELETE ON loyalty_ledger
    FOR EACH ROW EXECUTE FUNCTION loyalty_ledger_block_mutation();

CREATE TRIGGER trg_loyalty_ledger_no_truncate
    BEFORE TRUNCATE ON loyalty_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION loyalty_ledger_block_mutation();

COMMIT;
