DROP INDEX IF EXISTS idx_stock_movements_type_created;
DROP INDEX IF EXISTS uq_loyalty_ledger_name_bonus;
DROP TABLE IF EXISTS reward_notices;
DROP INDEX IF EXISTS idx_messages_customer_kind;
ALTER TABLE messages DROP COLUMN IF EXISTS template_params;
ALTER TABLE messages DROP COLUMN IF EXISTS template_name;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_event_kind;
ALTER TABLE messages ADD CONSTRAINT messages_outbox_event_id_key UNIQUE (outbox_event_id);
