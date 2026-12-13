package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/db"
)

// ErrInvalidSegment is returned for a segment that isn't household, commercial or auto.
var ErrInvalidSegment = errors.New("segment must be household, commercial or auto")

// SegmentAuto hands a customer back to the nightly rule.
const SegmentAuto = "auto"

// Segment sources.
const (
	SegmentByRule   = "rule"
	SegmentByManual = "manual"
)

// AtRiskMinVisitDays is how many visit days a customer needs before they can be flagged.
const AtRiskMinVisitDays = 3

// SegmentRule sorts customers into commercial or household from their last 90 days.
// A customer is commercial when either average is at or above its threshold.
type SegmentRule struct {
	CommercialMinAvgBasketKobo int64
	CommercialMinAvgGrams      int64
}

// DefaultSegmentRule is ₦100,000 per visit or 10 kg per visit.
var DefaultSegmentRule = SegmentRule{CommercialMinAvgBasketKobo: 10_000_000, CommercialMinAvgGrams: 10_000}

// CustomerStats is what the nightly refresh works out for one customer.
type CustomerStats struct {
	CustomerID     uuid.UUID  `json:"customer_id"`
	PhoneNumber    string     `json:"phone_number"`
	FullName       *string    `json:"full_name"`
	Segment        string     `json:"segment"`
	LastVisitAt    *time.Time `json:"last_visit_at"`
	DaysSinceVisit *int       `json:"days_since_last_visit"`
	UsualGapDays   *float64   `json:"usual_gap_days"`
	VisitDays      int        `json:"visit_days_total"`
	Visits30d      int        `json:"visits_30d"`
	Visits90d      int        `json:"visits_90d"`
	Spend30dKobo   int64      `json:"spend_30d_kobo"`
	Spend90dKobo   int64      `json:"spend_90d_kobo"`
	SpendTotalKobo int64      `json:"spend_total_kobo"`
	AtRisk         bool       `json:"at_risk"`
}

// RefreshCustomerStats works out every customer's visits and spend at now, and flags regulars who stopped coming.
// A visit is a sale. Gaps use Lagos calendar days, so two sales on one day are one visit day.
func RefreshCustomerStats(ctx context.Context, db db.DBTX, now time.Time) error {
	_, err := db.Exec(ctx, `
		WITH sales AS (
		    SELECT      t.customer_id, t.id, t.occurred_at, t.total_amount_kobo,
		                (t.occurred_at AT TIME ZONE 'Africa/Lagos')::date AS visit_day
		    FROM        transactions t
		    WHERE       t.customer_id   IS NOT NULL
		        AND     t.occurred_at   <= $1
		), grams AS (
		    SELECT      t.customer_id, SUM(ti.quantity_or_grams) AS grams
		    FROM        transactions t
		    INNER JOIN  transaction_items ti
		        ON      ti.transaction_id   = t.id
		    INNER JOIN  products p
		        ON      p.id                = ti.product_id
		    WHERE       p.unit_type         = 'weight_grams'
		        AND     t.customer_id       IS NOT NULL
		        AND     t.occurred_at       >  $1 - interval '90 days'
		        AND     t.occurred_at       <= $1
		    GROUP BY    t.customer_id
		), totals AS (
		    SELECT      s.customer_id,
		                MAX(s.occurred_at)                                                          AS last_visit_at,
		                COUNT(*)                                                                    AS visits_total,
		                COUNT(DISTINCT s.visit_day)                                                 AS visit_days_total,
		                COUNT(*) FILTER (WHERE s.occurred_at > $1 - interval '30 days')             AS visits_30d,
		                COUNT(*) FILTER (WHERE s.occurred_at > $1 - interval '90 days')             AS visits_90d,
		                SUM(s.total_amount_kobo)                                                    AS spend_total_kobo,
		                COALESCE(SUM(s.total_amount_kobo) FILTER (WHERE s.occurred_at > $1 - interval '30 days'), 0) AS spend_30d_kobo,
		                COALESCE(SUM(s.total_amount_kobo) FILTER (WHERE s.occurred_at > $1 - interval '90 days'), 0) AS spend_90d_kobo,
		                MAX(s.visit_day) - MIN(s.visit_day)                                         AS span_days
		    FROM        sales s
		    GROUP BY    s.customer_id
		), computed AS (
		    SELECT      c.id AS customer_id,
		                t.last_visit_at,
		                COALESCE(t.visits_total, 0)         AS visits_total,
		                COALESCE(t.visit_days_total, 0)     AS visit_days_total,
		                COALESCE(t.visits_30d, 0)           AS visits_30d,
		                COALESCE(t.visits_90d, 0)           AS visits_90d,
		                COALESCE(t.spend_total_kobo, 0)     AS spend_total_kobo,
		                COALESCE(t.spend_30d_kobo, 0)       AS spend_30d_kobo,
		                COALESCE(t.spend_90d_kobo, 0)       AS spend_90d_kobo,
		                CASE WHEN COALESCE(t.visits_90d, 0) > 0
		                     THEN (t.spend_90d_kobo + t.visits_90d / 2) / t.visits_90d ELSE 0 END    AS avg_basket_kobo,
		                CASE WHEN COALESCE(t.visits_90d, 0) > 0
		                     THEN (COALESCE(g.grams, 0) + t.visits_90d / 2) / t.visits_90d ELSE 0 END AS avg_grams_90d,
		                CASE WHEN t.visit_days_total > 1
		                     THEN ROUND(t.span_days::numeric / (t.visit_days_total - 1), 2) END       AS usual_gap_days
		    FROM        customers c
		    LEFT JOIN   totals t
		        ON      t.customer_id   = c.id
		    LEFT JOIN   grams g
		        ON      g.customer_id   = c.id
		)
		INSERT INTO customer_stats
		            (customer_id, last_visit_at, visits_total, visit_days_total, visits_30d, visits_90d,
		             spend_total_kobo, spend_30d_kobo, spend_90d_kobo, avg_basket_kobo, avg_grams_90d,
		             usual_gap_days, at_risk, refreshed_at)
		SELECT      customer_id, last_visit_at, visits_total, visit_days_total, visits_30d, visits_90d,
		            spend_total_kobo, spend_30d_kobo, spend_90d_kobo, avg_basket_kobo, avg_grams_90d,
		            usual_gap_days,
		            visit_days_total >= $2
		                AND $1 - last_visit_at > make_interval(secs => 2 * usual_gap_days * 86400),
		            $1
		FROM        computed
		ON CONFLICT (customer_id) DO UPDATE
		SET         last_visit_at       = EXCLUDED.last_visit_at,
		            visits_total        = EXCLUDED.visits_total,
		            visit_days_total    = EXCLUDED.visit_days_total,
		            visits_30d          = EXCLUDED.visits_30d,
		            visits_90d          = EXCLUDED.visits_90d,
		            spend_total_kobo    = EXCLUDED.spend_total_kobo,
		            spend_30d_kobo      = EXCLUDED.spend_30d_kobo,
		            spend_90d_kobo      = EXCLUDED.spend_90d_kobo,
		            avg_basket_kobo     = EXCLUDED.avg_basket_kobo,
		            avg_grams_90d       = EXCLUDED.avg_grams_90d,
		            usual_gap_days      = EXCLUDED.usual_gap_days,
		            at_risk             = EXCLUDED.at_risk,
		            refreshed_at        = EXCLUDED.refreshed_at`,
		now,
		AtRiskMinVisitDays,
	)
	return err
}

// ClassifySegments applies the rule to every customer not set by hand who visited in the last 90 days.
// It returns how many customers changed segment.
func ClassifySegments(ctx context.Context, db db.DBTX, rule SegmentRule) (int64, error) {
	tag, err := db.Exec(ctx, `
		UPDATE      customers c
		SET         segment         = n.segment::customer_segment,
		            segment_source  = 'rule'
		FROM        (
		                SELECT  customer_id,
		                        CASE WHEN avg_basket_kobo >= $1 OR avg_grams_90d >= $2
		                             THEN 'commercial' ELSE 'household' END AS segment
		                FROM    customer_stats
		                WHERE   visits_90d > 0
		            ) n
		WHERE       c.id                = n.customer_id
		    AND     c.segment_source    IS DISTINCT FROM 'manual'
		    AND     (c.segment::text <> n.segment OR c.segment_source IS NULL)`,
		rule.CommercialMinAvgBasketKobo,
		rule.CommercialMinAvgGrams,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// SetSegment sets a segment by hand, which the rule never changes, or hands the customer back to the rule with auto.
func (cu *Customer) SetSegment(ctx context.Context, db db.DBTX, segment string) error {
	switch segment {
	case string(SegmentHousehold), string(SegmentCommercial):
		_, err := db.Exec(ctx, `
			UPDATE  customers
			SET     segment         = $2,
			        segment_source  = 'manual'
			WHERE   id              = $1`,
			cu.ID,
			segment,
		)
		return err
	case SegmentAuto:
		_, err := db.Exec(ctx, `
			UPDATE  customers
			SET     segment         = 'unclassified',
			        segment_source  = NULL
			WHERE   id              = $1`,
			cu.ID,
		)
		return err
	}
	return ErrInvalidSegment
}

// GetAtRiskCustomers lists customers flagged at the last refresh, highest 90-day spend first.
func GetAtRiskCustomers(ctx context.Context, db db.DBTX, limit, offset int) ([]CustomerStats, error) {
	rows, err := db.Query(ctx, `
		SELECT      c.id, c.phone_number, c.full_name, c.segment,
		            s.last_visit_at,
		            ((s.refreshed_at AT TIME ZONE 'Africa/Lagos')::date - (s.last_visit_at AT TIME ZONE 'Africa/Lagos')::date),
		            s.usual_gap_days::float8,
		            s.visit_days_total, s.visits_30d, s.visits_90d,
		            s.spend_30d_kobo, s.spend_90d_kobo, s.spend_total_kobo, s.at_risk
		FROM        customer_stats s
		INNER JOIN  customers c
		    ON      c.id = s.customer_id
		WHERE       s.at_risk
		ORDER BY    s.spend_90d_kobo DESC, c.id
		LIMIT       $1
		OFFSET      $2`,
		limit,
		offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []CustomerStats{}
	for rows.Next() {
		var s CustomerStats
		err := rows.Scan(&s.CustomerID, &s.PhoneNumber, &s.FullName, &s.Segment,
			&s.LastVisitAt, &s.DaysSinceVisit, &s.UsualGapDays,
			&s.VisitDays, &s.Visits30d, &s.Visits90d,
			&s.Spend30dKobo, &s.Spend90dKobo, &s.SpendTotalKobo, &s.AtRisk)
		if err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// RefreshAndClassify runs the nightly job: stats first, then segments, then bulk tiers from both.
func RefreshAndClassify(ctx context.Context, db db.DBTX, now time.Time, rule SegmentRule, tiers []BulkTier) (int64, error) {
	if err := RefreshCustomerStats(ctx, db, now); err != nil {
		return 0, err
	}
	changed, err := ClassifySegments(ctx, db, rule)
	if err != nil {
		return 0, err
	}
	return changed, AssignBulkTiers(ctx, db, tiers)
}
