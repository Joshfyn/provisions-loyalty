BEGIN;

ALTER TABLE loyalty_ledger DISABLE TRIGGER trg_loyalty_ledger_no_update;

CREATE TEMP TABLE phone_merges ON COMMIT DROP AS
SELECT bare.id AS from_id, plus.id AS to_id
FROM customers bare
JOIN customers plus ON plus.phone_number = '+' || bare.phone_number
WHERE bare.phone_number !~ '^\+';

UPDATE transactions t SET customer_id = m.to_id FROM phone_merges m WHERE t.customer_id = m.from_id;
UPDATE loyalty_ledger l SET customer_id = m.to_id FROM phone_merges m WHERE l.customer_id = m.from_id;

UPDATE customers c
SET full_name = bare.full_name
FROM phone_merges m
JOIN customers bare ON bare.id = m.from_id
WHERE c.id = m.to_id AND c.full_name IS NULL;

DELETE FROM customers c USING phone_merges m WHERE c.id = m.from_id;

UPDATE customers SET phone_number = '+' || phone_number WHERE phone_number !~ '^\+';

ALTER TABLE loyalty_ledger ENABLE TRIGGER trg_loyalty_ledger_no_update;

ALTER TABLE customers DROP CONSTRAINT customers_phone_number_check;
ALTER TABLE customers ADD CONSTRAINT customers_phone_number_check
    CHECK (phone_number ~ '^\+[1-9][0-9]{7,14}$');

COMMIT;
