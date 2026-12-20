CREATE TABLE owner_sessions (
    token_hash  BYTEA PRIMARY KEY,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE campaigns (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key    UUID NOT NULL UNIQUE,
    segment            TEXT NOT NULL,
    template           TEXT NOT NULL,
    queued             INT NOT NULL DEFAULT 0,
    skipped_no_consent INT NOT NULL DEFAULT 0,
    skipped_today      INT NOT NULL DEFAULT 0,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- one marketing message per customer per Lagos day, whatever the campaign
CREATE TABLE marketing_sends (
    customer_id  UUID NOT NULL REFERENCES customers (id),
    sent_on      DATE NOT NULL,
    campaign_id  UUID NOT NULL REFERENCES campaigns (id),
    PRIMARY KEY (customer_id, sent_on)
);

CREATE INDEX idx_transactions_occurred_at ON transactions (occurred_at);
