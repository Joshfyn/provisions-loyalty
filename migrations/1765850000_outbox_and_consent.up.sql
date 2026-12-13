CREATE TABLE outbox_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type    TEXT NOT NULL,
    aggregate_id  UUID NOT NULL,
    payload       JSONB NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at  TIMESTAMPTZ,
    UNIQUE (event_type, aggregate_id)
);

CREATE INDEX idx_outbox_events_pending ON outbox_events (created_at) WHERE processed_at IS NULL;

CREATE TYPE message_channel AS ENUM ('whatsapp', 'sms');
CREATE TYPE consent_source AS ENUM ('till', 'owner', 'inbound_message');

CREATE TABLE customer_consents (
    customer_id  UUID NOT NULL REFERENCES customers (id),
    channel      message_channel NOT NULL,
    granted      BOOLEAN NOT NULL,
    source       consent_source NOT NULL,
    changed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (customer_id, channel)
);

CREATE TABLE consent_history (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id  UUID NOT NULL REFERENCES customers (id),
    channel      message_channel NOT NULL,
    granted      BOOLEAN NOT NULL,
    source       consent_source NOT NULL,
    note         TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_consent_history_customer ON consent_history (customer_id, created_at);

CREATE TRIGGER trg_consent_history_no_update
    BEFORE UPDATE OR DELETE ON consent_history
    FOR EACH ROW EXECUTE FUNCTION block_ledger_mutation();

CREATE TRIGGER trg_consent_history_no_truncate
    BEFORE TRUNCATE ON consent_history
    FOR EACH STATEMENT EXECUTE FUNCTION block_ledger_mutation();

CREATE TABLE inbound_messages (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider_message_id  TEXT NOT NULL UNIQUE,
    channel              message_channel NOT NULL,
    customer_id          UUID REFERENCES customers (id),
    keyword              TEXT,
    action               TEXT NOT NULL,
    received_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
