CREATE TABLE product_reorder_settings (
    product_id     BIGINT PRIMARY KEY REFERENCES products (id),
    reorder_point  BIGINT NOT NULL CHECK (reorder_point >= 0),
    safety_stock   BIGINT NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),
    supplier_id    BIGINT NOT NULL REFERENCES suppliers (id),
    pack_size_id   BIGINT REFERENCES pack_sizes (id),
    low_alert_id   UUID,
    low_since      TIMESTAMPTZ,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- one stock.low event per time an item falls below its reorder point; cleared when it is back at or above
CREATE FUNCTION check_low_stock(p_product_id BIGINT) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    s        product_reorder_settings%ROWTYPE;
    qty      BIGINT;
    alert_id UUID;
BEGIN
    SELECT * INTO s FROM product_reorder_settings WHERE product_id = p_product_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    SELECT COALESCE((SELECT quantity FROM stock_levels WHERE product_id = p_product_id), 0) INTO qty;

    IF qty < s.reorder_point AND s.low_alert_id IS NULL THEN
        alert_id := gen_random_uuid();
        UPDATE product_reorder_settings SET low_alert_id = alert_id, low_since = now() WHERE product_id = p_product_id;
        INSERT INTO outbox_events (event_type, aggregate_id, payload)
        VALUES ('stock.low', alert_id, jsonb_build_object(
            'product_id', p_product_id, 'quantity', qty, 'reorder_point', s.reorder_point));
    ELSIF qty >= s.reorder_point AND s.low_alert_id IS NOT NULL THEN
        UPDATE product_reorder_settings SET low_alert_id = NULL, low_since = NULL WHERE product_id = p_product_id;
    END IF;
END;
$$;

CREATE FUNCTION trg_check_low_stock() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM check_low_stock(NEW.product_id);
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_stock_levels_low_stock
    AFTER INSERT OR UPDATE OF quantity ON stock_levels
    FOR EACH ROW EXECUTE FUNCTION trg_check_low_stock();

CREATE TRIGGER trg_reorder_settings_low_stock
    AFTER INSERT OR UPDATE OF reorder_point ON product_reorder_settings
    FOR EACH ROW EXECUTE FUNCTION trg_check_low_stock();

CREATE TYPE reorder_suggestion_status AS ENUM ('open', 'accepted');

CREATE TABLE reorder_suggestions (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id         BIGINT NOT NULL REFERENCES products (id),
    supplier_id        BIGINT NOT NULL REFERENCES suppliers (id),
    pack_size_id       BIGINT REFERENCES pack_sizes (id),
    pack_quantity      BIGINT NOT NULL CHECK (pack_quantity > 0),
    sold_28d           BIGINT NOT NULL,
    lead_time_days     INT NOT NULL,
    safety_stock       BIGINT NOT NULL,
    on_hand            BIGINT NOT NULL,
    quantity_needed    BIGINT NOT NULL,
    packs              BIGINT NOT NULL CHECK (packs > 0),
    status             reorder_suggestion_status NOT NULL DEFAULT 'open',
    purchase_order_id  UUID REFERENCES purchase_orders (id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reorder_suggestions_open ON reorder_suggestions (supplier_id) WHERE status = 'open';

ALTER TABLE messages ALTER COLUMN customer_id DROP NOT NULL;
ALTER TABLE messages ADD COLUMN to_owner BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE messages ADD CONSTRAINT messages_recipient CHECK (customer_id IS NOT NULL OR to_owner);
