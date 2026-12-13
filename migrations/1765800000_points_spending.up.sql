ALTER TABLE loyalty_ledger
    ADD COLUMN idempotency_key UUID UNIQUE,
    ADD COLUMN note            TEXT,
    ADD COLUMN device_id       UUID REFERENCES devices (id);

ALTER TABLE loyalty_ledger
    ADD CONSTRAINT loyalty_ledger_adjustment_note
    CHECK (reason <> 'adjustment' OR length(btrim(note)) > 0) NOT VALID;

CREATE INDEX idx_loyalty_ledger_customer_recent ON loyalty_ledger (customer_id, created_at DESC);
