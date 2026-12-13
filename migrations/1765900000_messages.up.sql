CREATE TYPE message_status AS ENUM ('pending', 'sending', 'sent', 'delivered', 'failed', 'skipped');

CREATE TABLE messages (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outbox_event_id      UUID NOT NULL UNIQUE REFERENCES outbox_events (id),
    customer_id          UUID NOT NULL REFERENCES customers (id),
    kind                 TEXT NOT NULL,
    body                 TEXT NOT NULL,
    status               message_status NOT NULL DEFAULT 'pending',
    attempts             INT NOT NULL DEFAULT 0,
    next_attempt_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    lease_until          TIMESTAMPTZ,
    channel              message_channel,
    provider             TEXT,
    provider_message_id  TEXT,
    last_error           TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at              TIMESTAMPTZ,
    delivered_at         TIMESTAMPTZ,
    UNIQUE (provider, provider_message_id)
);

CREATE INDEX idx_messages_due ON messages (next_attempt_at) WHERE status = 'pending';

CREATE TABLE message_attempts (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id           UUID NOT NULL REFERENCES messages (id),
    channel              message_channel NOT NULL,
    provider             TEXT NOT NULL,
    succeeded            BOOLEAN NOT NULL,
    provider_message_id  TEXT,
    error                TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_message_attempts_message ON message_attempts (message_id);

CREATE TRIGGER trg_message_attempts_no_update
    BEFORE UPDATE OR DELETE ON message_attempts
    FOR EACH ROW EXECUTE FUNCTION block_ledger_mutation();

CREATE TRIGGER trg_message_attempts_no_truncate
    BEFORE TRUNCATE ON message_attempts
    FOR EACH STATEMENT EXECUTE FUNCTION block_ledger_mutation();
