BEGIN;

CREATE TABLE categories (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    parent_id  BIGINT REFERENCES categories (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO categories (name) SELECT DISTINCT category FROM products ORDER BY 1;

ALTER TABLE products
    ADD COLUMN category_id BIGINT REFERENCES categories (id),
    ADD COLUMN plu TEXT UNIQUE CHECK (plu ~ '^[0-9]{4,5}$'),
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

UPDATE products p SET category_id = c.id FROM categories c WHERE c.name = p.category;

ALTER TABLE products
    ALTER COLUMN category_id SET NOT NULL,
    DROP COLUMN category;

CREATE FUNCTION products_touch_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_products_updated_at
    BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION products_touch_updated_at();

CREATE TABLE pack_sizes (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id        BIGINT NOT NULL REFERENCES products (id),
    name              TEXT NOT NULL,
    quantity_or_grams BIGINT NOT NULL CHECK (quantity_or_grams > 0),
    UNIQUE (product_id, name)
);

CREATE TABLE product_barcodes (
    gtin         TEXT PRIMARY KEY CHECK (gtin ~ '^[0-9]{14}$'),
    product_id   BIGINT NOT NULL REFERENCES products (id),
    pack_size_id BIGINT REFERENCES pack_sizes (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_product_barcodes_product ON product_barcodes (product_id);

COMMENT ON COLUMN product_barcodes.gtin IS
    'Barcode left-padded with zeros to 14 digits, so an EAN-13 and the same code with a leading zero match.';

CREATE TABLE product_prices (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id      BIGINT NOT NULL REFERENCES products (id),
    unit_price_kobo BIGINT NOT NULL CHECK (unit_price_kobo >= 0),
    starts_at       TIMESTAMPTZ NOT NULL,
    ends_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX uq_product_prices_current ON product_prices (product_id) WHERE ends_at IS NULL;

INSERT INTO product_prices (product_id, unit_price_kobo, starts_at)
SELECT id, unit_price_kobo, '-infinity' FROM products;

CREATE FUNCTION products_track_price() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.unit_price_kobo = OLD.unit_price_kobo THEN
        RETURN NEW;
    END IF;
    UPDATE product_prices SET ends_at = clock_timestamp() WHERE product_id = NEW.id AND ends_at IS NULL;
    INSERT INTO product_prices (product_id, unit_price_kobo, starts_at)
    VALUES (NEW.id, NEW.unit_price_kobo, CASE WHEN TG_OP = 'INSERT' THEN '-infinity'::timestamptz ELSE clock_timestamp() END);
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_products_track_price
    AFTER INSERT OR UPDATE OF unit_price_kobo ON products
    FOR EACH ROW EXECUTE FUNCTION products_track_price();

ALTER TABLE transaction_items
    ADD COLUMN catalogue_price_kobo BIGINT,
    ADD COLUMN price_mismatch BOOLEAN NOT NULL DEFAULT FALSE;

COMMIT;
