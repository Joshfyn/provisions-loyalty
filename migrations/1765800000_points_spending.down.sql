DROP INDEX IF EXISTS idx_loyalty_ledger_customer_recent;
ALTER TABLE loyalty_ledger DROP CONSTRAINT IF EXISTS loyalty_ledger_adjustment_note;
ALTER TABLE loyalty_ledger
    DROP COLUMN IF EXISTS device_id,
    DROP COLUMN IF EXISTS note,
    DROP COLUMN IF EXISTS idempotency_key;
