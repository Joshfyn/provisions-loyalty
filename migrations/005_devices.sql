BEGIN;

CREATE TABLE devices (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT NOT NULL UNIQUE,
    key_hash     TEXT NOT NULL UNIQUE,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ
);

COMMENT ON COLUMN devices.key_hash IS 'SHA-256 of the till key. The key itself is shown once and never stored.';

CREATE INDEX idx_products_updated ON products (updated_at, id);

COMMIT;
