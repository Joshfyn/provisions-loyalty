BEGIN;

INSERT INTO products (sku, name, category, unit_type, unit_price_kobo, is_active) VALUES
  ('FRZ-CHK-HLAP',   'Hard Chicken Lap',                     'poultry',   'weight_grams',   520000, TRUE),
  ('FRZ-CHK-SOFT',   'Soft Chicken (Whole)',                 'poultry',   'weight_grams',   450000, TRUE),
  ('FRZ-CHK-GIZZ',   'Chicken Gizzard',                      'poultry',   'weight_grams',   535000, TRUE),
  ('FRZ-TKY-WING',   'Turkey Wings',                         'poultry',   'weight_grams',   785000, TRUE),
  ('FRZ-FSH-TITUS',  'Titus Mackerel',                       'fish',      'weight_grams',   648500, TRUE),
  ('FRZ-FSH-CROAK',  'Croaker Fish',                         'fish',      'weight_grams',   499500, TRUE),
  ('FRZ-FSH-SHAWA',  'Shawa (Atlantic Herring)',             'fish',      'weight_grams',   398000, TRUE),
  ('OIL-KINGS-5L',   'Kings Vegetable Oil 5L',               'oils',      'unit',          1350000, TRUE),
  ('OIL-POWER-3L',   'Power Oil 3L',                         'oils',      'unit',           850000, TRUE),
  ('SEA-MAGGI-STAR', 'Maggi Star Seasoning Cubes (100 pcs)', 'seasoning', 'unit',           190000, TRUE),
  ('GRO-SEMO-1KG',   'Golden Penny Semovita 1kg',            'grocery',   'unit',           180000, TRUE),
  ('GRO-RICE-5KG',   'Mama Gold Parboiled Rice 5kg',         'grocery',   'unit',           950000, TRUE);

INSERT INTO customers (id, phone_number, full_name, segment, created_at) VALUES
  ('11111111-1111-4111-8111-111111111111', '+2348012345601', 'Sample Household 1', 'household',    now() - interval '120 days'),
  ('22222222-2222-4222-8222-222222222222', '+2348012345602', 'Sample Household 2', 'household',    now() - interval '75 days'),
  ('33333333-3333-4333-8333-333333333333', '+2348012345603', 'Sample Caterer 1',   'commercial',  now() - interval '200 days'),
  ('44444444-4444-4444-8444-444444444444', '+2348012345604', 'Sample Caterer 2',   'commercial',   now() - interval '160 days'),
  ('55555555-5555-4555-8555-555555555555', '+2348012345605', NULL,                 'unclassified', now() - interval '3 days');

CREATE TEMP TABLE seed_sales (
    idempotency_key UUID,
    customer_id     UUID,
    payment_method  payment_method,
    occurred_at     TIMESTAMPTZ
) ON COMMIT DROP;

CREATE TEMP TABLE seed_lines (
    idempotency_key   UUID,
    sku               TEXT,
    quantity_or_grams INTEGER
) ON COMMIT DROP;

INSERT INTO seed_sales VALUES
  ('a0000000-0000-4000-8000-000000000001', '11111111-1111-4111-8111-111111111111', 'pos_card',      now() - interval '30 days'),
  ('a0000000-0000-4000-8000-000000000002', '11111111-1111-4111-8111-111111111111', 'bank_transfer', now() - interval '9 days'),
  ('a0000000-0000-4000-8000-000000000003', '33333333-3333-4333-8333-333333333333', 'bank_transfer', now() - interval '14 days'),
  ('a0000000-0000-4000-8000-000000000004', '44444444-4444-4444-8444-444444444444', 'bank_transfer', now() - interval '6 days'),
  ('a0000000-0000-4000-8000-000000000005', NULL,                                   'cash',          now() - interval '2 days');

INSERT INTO seed_lines VALUES
  ('a0000000-0000-4000-8000-000000000001', 'FRZ-CHK-HLAP',   2000),
  ('a0000000-0000-4000-8000-000000000001', 'SEA-MAGGI-STAR', 1),
  ('a0000000-0000-4000-8000-000000000001', 'OIL-POWER-3L',   1),
  ('a0000000-0000-4000-8000-000000000002', 'FRZ-FSH-TITUS',  1500),
  ('a0000000-0000-4000-8000-000000000002', 'GRO-SEMO-1KG',   2),
  ('a0000000-0000-4000-8000-000000000003', 'FRZ-TKY-WING',   10000),
  ('a0000000-0000-4000-8000-000000000003', 'FRZ-CHK-GIZZ',   5000),
  ('a0000000-0000-4000-8000-000000000003', 'OIL-KINGS-5L',   4),
  ('a0000000-0000-4000-8000-000000000003', 'GRO-RICE-5KG',   6),
  ('a0000000-0000-4000-8000-000000000004', 'FRZ-FSH-CROAK',  12500),
  ('a0000000-0000-4000-8000-000000000004', 'FRZ-FSH-SHAWA',  8000),
  ('a0000000-0000-4000-8000-000000000005', 'FRZ-CHK-SOFT',   1200);

CREATE TEMP TABLE seed_priced ON COMMIT DROP AS
SELECT l.idempotency_key,
       p.id              AS product_id,
       l.quantity_or_grams,
       p.unit_price_kobo,
       CASE p.unit_type
         WHEN 'unit'         THEN l.quantity_or_grams::BIGINT * p.unit_price_kobo
         WHEN 'weight_grams' THEN (l.quantity_or_grams::BIGINT * p.unit_price_kobo + 500) / 1000
       END               AS line_total_kobo
FROM seed_lines l
JOIN products p ON p.sku = l.sku;

INSERT INTO transactions (idempotency_key, customer_id, total_amount_kobo, payment_method, device_id, occurred_at, synced_at)
SELECT s.idempotency_key,
       s.customer_id,
       (SELECT SUM(line_total_kobo) FROM seed_priced sp WHERE sp.idempotency_key = s.idempotency_key),
       s.payment_method,
       'till-01',
       s.occurred_at,
       s.occurred_at + interval '2 minutes'
FROM seed_sales s;

INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
SELECT t.id, sp.product_id, sp.quantity_or_grams, sp.unit_price_kobo, sp.line_total_kobo
FROM seed_priced sp
JOIN transactions t ON t.idempotency_key = sp.idempotency_key;

INSERT INTO loyalty_ledger (customer_id, transaction_id, points_delta, reason, created_at)
SELECT t.customer_id, t.id, t.total_amount_kobo / 10000, 'purchase', t.synced_at
FROM transactions t
WHERE t.customer_id IS NOT NULL
  AND t.total_amount_kobo / 10000 > 0;

INSERT INTO loyalty_ledger (customer_id, transaction_id, points_delta, reason)
VALUES ('33333333-3333-4333-8333-333333333333', NULL, 500, 'milestone_bonus');

COMMIT;
