BEGIN;

CREATE TABLE staff (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    username      TEXT NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9._-]{3,32}$'),
    pin_hash      TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'receiver' CHECK (role IN ('receiver')),
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    failed_logins INT NOT NULL DEFAULT 0,
    locked_until  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN staff.role IS 'What the person may do. receiver: receive deliveries and note unknown items. The owner login is the super admin.';

CREATE TABLE staff_sessions (
    token_hash BYTEA PRIMARY KEY,
    staff_id   UUID NOT NULL REFERENCES staff (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_staff_sessions_staff ON staff_sessions (staff_id);

-- a delivery with no order has no cost until the owner enters it
ALTER TABLE purchase_order_lines
    ALTER COLUMN unit_cost_kobo DROP NOT NULL;

ALTER TABLE purchase_orders
    ADD COLUMN created_by_staff_id UUID REFERENCES staff (id),
    ADD COLUMN unplanned           BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN needs_review        BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN reviewed_at         TIMESTAMPTZ;

CREATE INDEX idx_purchase_orders_needs_review ON purchase_orders (created_at) WHERE needs_review;

ALTER TABLE purchase_order_events
    ADD COLUMN staff_id UUID REFERENCES staff (id);

CREATE TABLE unknown_delivery_items (
    id                     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    purchase_order_id      UUID NOT NULL REFERENCES purchase_orders (id),
    name                   TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    barcode                TEXT CHECK (barcode ~ '^[0-9]{6,14}$'),
    unit_type              product_unit_type NOT NULL,
    quantity               BIGINT NOT NULL CHECK (quantity > 0),
    expiry_date            DATE,
    note                   TEXT CHECK (length(note) <= 300),
    status                 TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'added', 'dismissed')),
    purchase_order_line_id BIGINT REFERENCES purchase_order_lines (id),
    staff_id               UUID REFERENCES staff (id),
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at            TIMESTAMPTZ
);

COMMENT ON COLUMN unknown_delivery_items.quantity IS 'Items, or grams for weighed items. No stock moves until the owner links it to a product.';

CREATE INDEX idx_unknown_delivery_items_order ON unknown_delivery_items (purchase_order_id);

COMMIT;
