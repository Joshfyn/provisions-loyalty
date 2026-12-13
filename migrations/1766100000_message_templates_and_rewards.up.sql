ALTER TABLE messages DROP CONSTRAINT messages_outbox_event_id_key;
ALTER TABLE messages ADD CONSTRAINT messages_event_kind UNIQUE (outbox_event_id, kind);
ALTER TABLE messages
    ADD COLUMN template_name   TEXT,
    ADD COLUMN template_params JSONB;

CREATE INDEX idx_messages_customer_kind ON messages (customer_id, kind, created_at);

CREATE TABLE reward_notices (
    customer_id  UUID NOT NULL REFERENCES customers (id),
    threshold    BIGINT NOT NULL CHECK (threshold > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (customer_id, threshold)
);

CREATE UNIQUE INDEX uq_loyalty_ledger_name_bonus
    ON loyalty_ledger (customer_id)
    WHERE reason = 'milestone_bonus' AND note = 'name bonus';

CREATE INDEX idx_stock_movements_type_created ON stock_movements (movement_type, created_at);
