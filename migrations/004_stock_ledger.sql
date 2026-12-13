BEGIN;

CREATE TYPE stock_movement_type AS ENUM ('sale', 'received', 'returned', 'wasted', 'counted', 'adjusted');

CREATE TABLE stock_movements (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id     BIGINT NOT NULL REFERENCES products (id),
    movement_type  stock_movement_type NOT NULL,
    quantity_delta BIGINT NOT NULL CHECK (quantity_delta <> 0),
    transaction_id UUID REFERENCES transactions (id),
    reference      TEXT,
    reason         TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON COLUMN stock_movements.quantity_delta IS 'Grams for weight_grams products, units for unit products. Negative takes stock out.';

CREATE INDEX idx_stock_movements_product ON stock_movements (product_id, created_at);
CREATE INDEX idx_stock_movements_transaction ON stock_movements (transaction_id);

CREATE FUNCTION block_ledger_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only; insert a correcting row instead', TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER trg_stock_movements_no_update
    BEFORE UPDATE OR DELETE ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION block_ledger_mutation();

CREATE TRIGGER trg_stock_movements_no_truncate
    BEFORE TRUNCATE ON stock_movements
    FOR EACH STATEMENT EXECUTE FUNCTION block_ledger_mutation();

CREATE TABLE stock_levels (
    product_id BIGINT PRIMARY KEY REFERENCES products (id),
    quantity   BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE FUNCTION stock_levels_apply_movement() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO stock_levels (product_id, quantity, updated_at)
    VALUES (NEW.product_id, NEW.quantity_delta, now())
    ON CONFLICT (product_id) DO UPDATE
    SET quantity = stock_levels.quantity + EXCLUDED.quantity, updated_at = now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_stock_movements_apply
    AFTER INSERT ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION stock_levels_apply_movement();

COMMIT;
