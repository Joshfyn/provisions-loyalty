ALTER TABLE customers ADD COLUMN segment_source TEXT CHECK (segment_source IN ('rule', 'manual'));

UPDATE customers SET segment_source = 'manual' WHERE segment <> 'unclassified';

CREATE TABLE customer_stats (
    customer_id       UUID PRIMARY KEY REFERENCES customers (id),
    last_visit_at     TIMESTAMPTZ,
    visits_total      INT NOT NULL,
    visit_days_total  INT NOT NULL,
    visits_30d        INT NOT NULL,
    visits_90d        INT NOT NULL,
    spend_total_kobo  BIGINT NOT NULL,
    spend_30d_kobo    BIGINT NOT NULL,
    spend_90d_kobo    BIGINT NOT NULL,
    avg_basket_kobo   BIGINT NOT NULL,
    avg_grams_90d     BIGINT NOT NULL,
    usual_gap_days    NUMERIC(8, 2),
    at_risk           BOOLEAN NOT NULL DEFAULT false,
    refreshed_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_customer_stats_at_risk ON customer_stats (spend_90d_kobo DESC) WHERE at_risk;
