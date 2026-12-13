BEGIN;

CREATE TABLE suppliers (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name           TEXT NOT NULL UNIQUE,
    phone_number   TEXT CHECK (phone_number ~ '^\+[1-9][0-9]{7,14}$'),
    lead_time_days INTEGER NOT NULL DEFAULT 2 CHECK (lead_time_days >= 0),
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TYPE purchase_order_status AS ENUM ('draft', 'ordered', 'part_received', 'received');

CREATE TABLE purchase_orders (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    supplier_id BIGINT NOT NULL REFERENCES suppliers (id),
    status      purchase_order_status NOT NULL DEFAULT 'draft',
    reference   TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ordered_at  TIMESTAMPTZ,
    received_at TIMESTAMPTZ
);

CREATE TABLE purchase_order_lines (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders (id) ON DELETE CASCADE,
    product_id        BIGINT NOT NULL REFERENCES products (id),
    pack_size_id      BIGINT REFERENCES pack_sizes (id),
    pack_quantity     BIGINT NOT NULL CHECK (pack_quantity > 0),
    quantity_ordered  BIGINT NOT NULL CHECK (quantity_ordered > 0),
    unit_cost_kobo    BIGINT NOT NULL CHECK (unit_cost_kobo >= 0),
    quantity_received BIGINT NOT NULL DEFAULT 0 CHECK (quantity_received >= 0),
    quantity_returned BIGINT NOT NULL DEFAULT 0 CHECK (quantity_returned >= 0)
);

COMMENT ON COLUMN purchase_order_lines.pack_quantity IS 'Units or grams in one ordered pack, copied from the pack size so later pack edits do not change the order. 1 when ordered loose.';
COMMENT ON COLUMN purchase_order_lines.unit_cost_kobo IS 'Cost of one ordered pack, or of one item or one kilogram when ordered loose.';

CREATE INDEX idx_purchase_order_lines_order ON purchase_order_lines (purchase_order_id);

CREATE TABLE purchase_order_events (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key   UUID NOT NULL UNIQUE,
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders (id),
    kind              TEXT NOT NULL CHECK (kind IN ('receipt', 'return')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_costs (
    product_id        BIGINT PRIMARY KEY REFERENCES products (id),
    average_cost_kobo BIGINT NOT NULL CHECK (average_cost_kobo >= 0),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN product_costs.average_cost_kobo IS 'Weighted average cost per item, or per kilogram for weighed products.';

ALTER TABLE stock_movements
    ADD COLUMN unit_cost_kobo BIGINT CHECK (unit_cost_kobo >= 0);

COMMIT;
