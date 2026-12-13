package model

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// ErrInvalidBulkTiers is returned when the tier setting can't be read.
var ErrInvalidBulkTiers = errors.New("bulk tiers must look like silver:50000000,gold:150000000")

// BulkTier is a bulk-price level for commercial customers whose 30-day spend reaches MinSpendKobo.
type BulkTier struct {
	Name         string
	MinSpendKobo int64
}

// DefaultBulkTiers are silver from ₦500,000 and gold from ₦1,500,000 a month.
var DefaultBulkTiers = []BulkTier{{Name: "silver", MinSpendKobo: 50_000_000}, {Name: "gold", MinSpendKobo: 150_000_000}}

// ParseBulkTiers reads tiers written as name:min_kobo pairs separated by commas. Empty means the defaults.
func ParseBulkTiers(value string) ([]BulkTier, error) {
	if strings.TrimSpace(value) == "" {
		return DefaultBulkTiers, nil
	}
	var tiers []BulkTier
	for _, part := range strings.Split(value, ",") {
		name, amount, ok := strings.Cut(strings.TrimSpace(part), ":")
		minSpend, err := strconv.ParseInt(amount, 10, 64)
		if !ok || name == "" || err != nil || minSpend <= 0 {
			return nil, ErrInvalidBulkTiers
		}
		tiers = append(tiers, BulkTier{Name: name, MinSpendKobo: minSpend})
	}
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinSpendKobo < tiers[j].MinSpendKobo })
	return tiers, nil
}

// AssignBulkTiers gives each commercial customer the highest tier their 30-day spend reaches, and clears it for everyone else.
// A move to a higher tier queues one tier.reached event.
func AssignBulkTiers(ctx context.Context, db db.DBTX, tiers []BulkTier) error {
	names := make([]string, len(tiers))
	mins := make([]int64, len(tiers))
	for i, t := range tiers {
		names[i], mins[i] = t.Name, t.MinSpendKobo
	}
	_, err := db.Exec(ctx, `
		WITH tiers AS (
		    SELECT      name, min_spend, rank
		    FROM        unnest($1::text[], $2::bigint[]) WITH ORDINALITY AS t (name, min_spend, rank)
		), wanted AS (
		    SELECT      s.customer_id, s.bulk_tier AS old_tier,
		                CASE WHEN c.segment = 'commercial' THEN (
		                    SELECT      t.name
		                    FROM        tiers t
		                    WHERE       s.spend_30d_kobo >= t.min_spend
		                    ORDER BY    t.min_spend DESC
		                    LIMIT       1
		                ) END AS new_tier
		    FROM        customer_stats s
		    INNER JOIN  customers c
		        ON      c.id = s.customer_id
		), changed AS (
		    UPDATE      customer_stats s
		    SET         bulk_tier   = w.new_tier
		    FROM        wanted w
		    WHERE       w.customer_id   = s.customer_id
		        AND     w.new_tier      IS DISTINCT FROM s.bulk_tier
		    RETURNING   w.customer_id, w.old_tier, w.new_tier
		)
		INSERT INTO outbox_events (event_type, aggregate_id, payload)
		SELECT      'tier.reached', gen_random_uuid(), jsonb_build_object('customer_id', ch.customer_id, 'tier', ch.new_tier)
		FROM        changed ch
		INNER JOIN  tiers nt
		    ON      nt.name = ch.new_tier
		LEFT JOIN   tiers ot
		    ON      ot.name = ch.old_tier
		WHERE       COALESCE(ot.rank, 0) < nt.rank`,
		names,
		mins,
	)
	return err
}

// GetBulkTier returns the customer's tier from the last refresh, or nil.
func GetBulkTier(ctx context.Context, db db.DBTX, customerID uuid.UUID) (*string, error) {
	var tier *string
	err := db.QueryRow(ctx, "SELECT bulk_tier FROM customer_stats WHERE customer_id = $1", customerID).Scan(&tier)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return tier, err
}
