package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

// StockValueRow is one item's stock at average cost. Stock below zero is worth nothing.
type StockValueRow struct {
	SKU             string           `json:"sku"`
	Name            string           `json:"name"`
	Category        string           `json:"category"`
	UnitType        pricing.UnitType `json:"unit_type"`
	QuantityOnHand  int64            `json:"quantity_on_hand"`
	AverageCostKobo *int64           `json:"average_cost_kobo"`
	ValueKobo       int64            `json:"value_kobo"`
}

// MarginRow is one item's or category's sales, cost of goods and gross margin for a period.
// MarginBP is the margin as basis points of sales (2550 is 25.50%). CostMissingLines counts lines sold before any cost was known.
type MarginRow struct {
	Category         string `json:"category"`
	SKU              string `json:"sku,omitempty"`
	Name             string `json:"name,omitempty"`
	SalesKobo        int64  `json:"sales_kobo"`
	CostKobo         int64  `json:"cost_kobo"`
	MarginKobo       int64  `json:"margin_kobo"`
	MarginBP         *int64 `json:"margin_bp"`
	CostMissingLines int64  `json:"cost_missing_lines"`
}

// LossRow is what was lost to one reason for one item. A negative count difference is a gain.
type LossRow struct {
	Reason       string           `json:"reason"`
	SKU          string           `json:"sku"`
	Name         string           `json:"name"`
	UnitType     pricing.UnitType `json:"unit_type"`
	QuantityLost int64            `json:"quantity_lost"`
	ValueKobo    int64            `json:"value_kobo"`
}

// Loss reasons. Count differences come from approved stock counts.
const LossCountDifference = "count_difference"

// GetStockValueReport lists every item with stock, valued at quantity × average cost, rounded half up per item.
func GetStockValueReport(ctx context.Context, db db.DBTX) ([]StockValueRow, error) {
	rows, err := db.Query(ctx, `
		SELECT      p.sku, p.name, c.name, p.unit_type, s.quantity, pc.average_cost_kobo,
		            CASE WHEN s.quantity > 0 AND pc.average_cost_kobo IS NOT NULL
		                 THEN (s.quantity * pc.average_cost_kobo + per.unit / 2) / per.unit
		                 ELSE 0 END
		FROM        stock_levels s
		INNER JOIN  products p
		    ON      p.id            = s.product_id
		INNER JOIN  categories c
		    ON      c.id            = p.category_id
		LEFT JOIN   product_costs pc
		    ON      pc.product_id   = s.product_id
		CROSS JOIN  LATERAL (
		                SELECT CASE p.unit_type WHEN 'weight_grams' THEN 1000 ELSE 1 END AS unit
		            ) per
		WHERE       s.quantity <> 0
		ORDER BY    c.name, p.sku`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []StockValueRow{}
	for rows.Next() {
		var r StockValueRow
		if err := rows.Scan(&r.SKU, &r.Name, &r.Category, &r.UnitType, &r.QuantityOnHand, &r.AverageCostKobo, &r.ValueKobo); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetMarginReport returns sales, cost of goods and margin per item and per category for sales in [from, to).
// Each sale line's cost is the average cost saved on its stock movement when it was sold, rounded half up per line.
func GetMarginReport(ctx context.Context, db db.DBTX, from, to time.Time) ([]MarginRow, []MarginRow, error) {
	rows, err := db.Query(ctx, `
		WITH lines AS (
		    SELECT      p.sku, p.name, c.name AS category, ti.line_total_kobo,
		                cost.unit_cost_kobo,
		                CASE WHEN cost.unit_cost_kobo IS NULL THEN 0
		                     ELSE (ti.quantity_or_grams * cost.unit_cost_kobo
		                           + CASE p.unit_type WHEN 'weight_grams' THEN 500 ELSE 0 END)
		                          / CASE p.unit_type WHEN 'weight_grams' THEN 1000 ELSE 1 END
		                END AS cost_kobo
		    FROM        transaction_items ti
		    INNER JOIN  transactions t
		        ON      t.id = ti.transaction_id
		    INNER JOIN  products p
		        ON      p.id = ti.product_id
		    INNER JOIN  categories c
		        ON      c.id = p.category_id
		    LEFT JOIN   LATERAL (
		                    SELECT  sm.unit_cost_kobo
		                    FROM    stock_movements sm
		                    WHERE   sm.transaction_id   = ti.transaction_id
		                        AND sm.product_id       = ti.product_id
		                        AND sm.movement_type    = 'sale'
		                    LIMIT   1
		                ) cost ON true
		    WHERE       t.occurred_at >= $1
		        AND     t.occurred_at <  $2
		)
		SELECT      category, sku, name,
		            SUM(line_total_kobo), SUM(cost_kobo),
		            COUNT(*) FILTER (WHERE unit_cost_kobo IS NULL),
		            GROUPING(sku)
		FROM        lines
		GROUP BY    GROUPING SETS ((category, sku, name), (category))
		ORDER BY    category, GROUPING(sku), sku`,
		from,
		to,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	items, categories := []MarginRow{}, []MarginRow{}
	for rows.Next() {
		var r MarginRow
		var sku, name *string
		var isCategory int
		if err := rows.Scan(&r.Category, &sku, &name, &r.SalesKobo, &r.CostKobo, &r.CostMissingLines, &isCategory); err != nil {
			return nil, nil, err
		}
		r.MarginKobo = r.SalesKobo - r.CostKobo
		if r.SalesKobo > 0 {
			bp := signedRoundDiv(r.MarginKobo*10_000, r.SalesKobo)
			r.MarginBP = &bp
		}
		if isCategory == 1 {
			categories = append(categories, r)
			continue
		}
		r.SKU, r.Name = *sku, *name
		items = append(items, r)
	}
	return items, categories, rows.Err()
}

// GetLossesReport returns waste by reason and stock count differences in [from, to), per item, at the cost saved on each movement.
func GetLossesReport(ctx context.Context, db db.DBTX, from, to time.Time) ([]LossRow, error) {
	rows, err := db.Query(ctx, `
		SELECT      CASE m.movement_type WHEN 'counted' THEN 'count_difference' ELSE m.reason END AS reason,
		            p.sku, p.name, p.unit_type,
		            -SUM(m.quantity_delta),
		            SUM(ROUND(-m.quantity_delta * COALESCE(m.unit_cost_kobo, 0)::numeric
		                      / CASE p.unit_type WHEN 'weight_grams' THEN 1000 ELSE 1 END))::bigint
		FROM        stock_movements m
		INNER JOIN  products p
		    ON      p.id = m.product_id
		WHERE       m.movement_type IN ('wasted', 'counted')
		    AND     m.created_at >= $1
		    AND     m.created_at <  $2
		GROUP BY    1, p.sku, p.name, p.unit_type
		ORDER BY    1, p.sku`,
		from,
		to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []LossRow{}
	for rows.Next() {
		var r LossRow
		if err := rows.Scan(&r.Reason, &r.SKU, &r.Name, &r.UnitType, &r.QuantityLost, &r.ValueKobo); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
