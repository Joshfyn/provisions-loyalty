-- Closing checks for the one-day store trial (PL-11). Changes nothing: it ends with ROLLBACK.
-- psql "$DATABASE_URL" -v day=2026-12-28 -v skus='SKU-1,SKU-2' -f scripts/trial-close.sql

\set ON_ERROR_STOP on
\set QUIET on
\pset footer off
\pset null '-'

BEGIN;

CREATE TEMP VIEW trial_day AS
SELECT      (:'day'::date)::timestamp AT TIME ZONE 'Africa/Lagos'                       AS day_start,
            ((:'day'::date) + 1)::timestamp AT TIME ZONE 'Africa/Lagos'                 AS day_end;

CREATE TEMP VIEW trial_sales AS
SELECT      t.id, t.idempotency_key, t.total_amount_kobo, t.payment_method,
            t.occurred_at, t.synced_at, t.customer_id,
            COALESCE(d.name, t.device_id)                                             AS till
FROM        transactions t
CROSS JOIN  trial_day w
LEFT JOIN   devices d
    ON      d.id::text      = t.device_id::text
WHERE       t.occurred_at   >= w.day_start
    AND     t.occurred_at   <  w.day_end;

\echo
\echo '1. Day totals per till. Compare with the paper totals for each till.'
SELECT      till,
            COUNT(*)                                                                   AS sales,
            TO_CHAR(SUM(total_amount_kobo) / 100.0, 'FM999,999,990.00')               AS total_naira,
            SUM(total_amount_kobo)                                                     AS total_kobo,
            TO_CHAR(SUM(total_amount_kobo) FILTER (WHERE payment_method = 'cash') / 100.0, 'FM999,999,990.00')          AS cash,
            TO_CHAR(SUM(total_amount_kobo) FILTER (WHERE payment_method = 'pos_card') / 100.0, 'FM999,999,990.00')      AS pos_card,
            TO_CHAR(SUM(total_amount_kobo) FILTER (WHERE payment_method = 'bank_transfer') / 100.0, 'FM999,999,990.00') AS transfer
FROM        trial_sales
GROUP BY    till
ORDER BY    till;

\echo
\echo '2. Every sale, in time order per till. Tick each one against a paper line.'
SELECT      till,
            TO_CHAR(occurred_at AT TIME ZONE 'Africa/Lagos', 'HH24:MI:SS')            AS sold_at,
            TO_CHAR(total_amount_kobo / 100.0, 'FM999,999,990.00')                    AS total_naira,
            payment_method,
            CASE WHEN customer_id IS NULL THEN 'walk-in' ELSE 'loyalty' END           AS customer,
            LEFT(idempotency_key::text, 8)                                            AS sale_ref
FROM        trial_sales
ORDER BY    till, occurred_at;

\echo
\echo '3. Possible double sales: same till, same total, within 2 minutes. Each one needs a matching second paper line, or it is a bug.'
SELECT      a.till,
            TO_CHAR(a.occurred_at AT TIME ZONE 'Africa/Lagos', 'HH24:MI:SS')          AS first_at,
            TO_CHAR(b.occurred_at AT TIME ZONE 'Africa/Lagos', 'HH24:MI:SS')          AS second_at,
            TO_CHAR(a.total_amount_kobo / 100.0, 'FM999,999,990.00')                  AS total_naira,
            LEFT(a.idempotency_key::text, 8)                                          AS first_ref,
            LEFT(b.idempotency_key::text, 8)                                          AS second_ref
FROM        trial_sales a
INNER JOIN  trial_sales b
    ON      b.till              = a.till
    AND     b.total_amount_kobo = a.total_amount_kobo
    AND     b.occurred_at       > a.occurred_at
    AND     b.occurred_at       <= a.occurred_at + INTERVAL '2 minutes'
ORDER BY    a.till, a.occurred_at;

\echo
\echo '4. Sales made offline (reached the server 5+ minutes after the sale). The network cut should show here.'
SELECT      till,
            COUNT(*)                                                                   AS offline_sales,
            TO_CHAR(MIN(occurred_at) AT TIME ZONE 'Africa/Lagos', 'HH24:MI')          AS first_sold,
            TO_CHAR(MAX(occurred_at) AT TIME ZONE 'Africa/Lagos', 'HH24:MI')          AS last_sold,
            TO_CHAR(MAX(synced_at) AT TIME ZONE 'Africa/Lagos', 'HH24:MI')            AS last_synced,
            MAX(synced_at - occurred_at)                                              AS longest_wait
FROM        trial_sales
WHERE       synced_at - occurred_at >= INTERVAL '5 minutes'
GROUP BY    till
ORDER BY    till;

\echo
\echo '5. Lines sold at a price different from the catalogue. Each one needs a reason (discount, old label).'
SELECT      s.till,
            TO_CHAR(s.occurred_at AT TIME ZONE 'Africa/Lagos', 'HH24:MI:SS')          AS sold_at,
            p.sku,
            p.name,
            TO_CHAR(i.unit_price_kobo / 100.0, 'FM999,999,990.00')                    AS till_price,
            TO_CHAR(i.catalogue_price_kobo / 100.0, 'FM999,999,990.00')               AS catalogue_price
FROM        trial_sales s
INNER JOIN  transaction_items i
    ON      i.transaction_id    = s.id
INNER JOIN  products p
    ON      p.id                = i.product_id
WHERE       i.price_mismatch
ORDER BY    s.till, s.occurred_at;

\echo
\echo '6. Stock for the counted items. Weighed items are in grams. A sale counts at the time it was sold, even if it synced later.'
\echo '   Check: paper opening + received - sold - wasted = paper closing. Any gap must match the wasted column.'
WITH moves AS (
    SELECT      m.product_id, m.movement_type, m.quantity_delta,
                COALESCE(t.occurred_at, m.created_at)                                 AS moved_at
    FROM        stock_movements m
    LEFT JOIN   transactions t
        ON      t.id            = m.transaction_id
)
SELECT      p.sku,
            p.name,
            CASE p.unit_type WHEN 'weight_grams' THEN 'g' ELSE 'units' END            AS unit,
            COALESCE(SUM(m.quantity_delta) FILTER (WHERE m.moved_at < w.day_start), 0)                                                    AS system_opening,
            COALESCE(SUM(m.quantity_delta) FILTER (WHERE m.moved_at >= w.day_start AND m.movement_type IN ('received', 'returned')), 0)  AS received,
            COALESCE(-SUM(m.quantity_delta) FILTER (WHERE m.moved_at >= w.day_start AND m.movement_type = 'sale'), 0)                    AS sold,
            COALESCE(-SUM(m.quantity_delta) FILTER (WHERE m.moved_at >= w.day_start AND m.movement_type = 'wasted'), 0)                  AS wasted,
            COALESCE(SUM(m.quantity_delta) FILTER (WHERE m.moved_at >= w.day_start AND m.movement_type IN ('counted', 'adjusted')), 0)   AS counted_or_adjusted,
            COALESCE(SUM(m.quantity_delta), 0)                                                                                           AS system_closing
FROM        products p
CROSS JOIN  trial_day w
LEFT JOIN   moves m
    ON      m.product_id        = p.id
    AND     m.moved_at          < w.day_end
WHERE       p.sku               = ANY (string_to_array(:'skus', ','))
GROUP BY    p.sku, p.name, p.unit_type
ORDER BY    p.sku;

\echo
\echo '7. Counted SKUs not found. Fix the spelling and run again.'
SELECT      s.sku
FROM        unnest(string_to_array(:'skus', ',')) AS s(sku)
LEFT JOIN   products p
    ON      p.sku               = s.sku
WHERE       p.id IS NULL;

\echo
\echo '8. Tills: when each one last reached the server. A till that stopped early may still hold sales.'
SELECT      d.name,
            d.is_active,
            TO_CHAR(d.last_seen_at AT TIME ZONE 'Africa/Lagos', 'YYYY-MM-DD HH24:MI')  AS last_seen
FROM        devices d
ORDER BY    d.name;

ROLLBACK;
