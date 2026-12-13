package model

import (
	"context"

	"provisions-loyalty/lib/db"
)

// ProductPair is two items bought in the same sale. Lift is how many times more often than chance.
type ProductPair struct {
	SKUA    string  `json:"sku_a"`
	NameA   string  `json:"name_a"`
	SKUB    string  `json:"sku_b"`
	NameB   string  `json:"name_b"`
	Baskets int64   `json:"baskets"`
	Lift    float64 `json:"lift"`
}

// GetProductPairs ranks pairs bought together in the last 90 days by lift, leaving out pairs seen in fewer than minBaskets sales.
// Lift = baskets with both × all baskets ÷ (baskets with A × baskets with B).
func GetProductPairs(ctx context.Context, db db.DBTX, minBaskets, limit int) ([]ProductPair, error) {
	rows, err := db.Query(ctx, `
		WITH baskets AS (
		    SELECT DISTINCT ti.transaction_id, ti.product_id
		    FROM        transaction_items ti
		    INNER JOIN  transactions t
		        ON      t.id = ti.transaction_id
		    WHERE       t.occurred_at > now() - interval '90 days'
		), totals AS (
		    SELECT      COUNT(DISTINCT transaction_id) AS n
		    FROM        baskets
		), singles AS (
		    SELECT      product_id, COUNT(*) AS n
		    FROM        baskets
		    GROUP BY    product_id
		), pairs AS (
		    SELECT      a.product_id AS a_id, b.product_id AS b_id, COUNT(*) AS n
		    FROM        baskets a
		    INNER JOIN  baskets b
		        ON      b.transaction_id    = a.transaction_id
		        AND     b.product_id        > a.product_id
		    GROUP BY    a.product_id, b.product_id
		    HAVING      COUNT(*) >= $1
		)
		SELECT      pa.sku, pa.name, pb.sku, pb.name, p.n,
		            ROUND((p.n::numeric * t.n) / (sa.n * sb.n), 2)::float8 AS lift
		FROM        pairs p
		CROSS JOIN  totals t
		INNER JOIN  singles sa
		    ON      sa.product_id = p.a_id
		INNER JOIN  singles sb
		    ON      sb.product_id = p.b_id
		INNER JOIN  products pa
		    ON      pa.id = p.a_id
		INNER JOIN  products pb
		    ON      pb.id = p.b_id
		ORDER BY    lift DESC, p.n DESC, pa.sku, pb.sku
		LIMIT       $2`,
		minBaskets,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	pairs := []ProductPair{}
	for rows.Next() {
		var p ProductPair
		if err := rows.Scan(&p.SKUA, &p.NameA, &p.SKUB, &p.NameB, &p.Baskets, &p.Lift); err != nil {
			return nil, err
		}
		pairs = append(pairs, p)
	}
	return pairs, rows.Err()
}
