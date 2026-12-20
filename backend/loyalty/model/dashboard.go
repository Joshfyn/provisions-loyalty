package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/ownerauth"
	"provisions-loyalty/lib/pricing"
)

// DaySales is one Lagos day's takings.
type DaySales struct {
	Day       string `json:"day"`
	SalesKobo int64  `json:"sales_kobo"`
	Sales     int64  `json:"sales"`
}

// TopProduct is one of the best sellers by takings over the last 30 days.
type TopProduct struct {
	SKU             string           `json:"sku"`
	Name            string           `json:"name"`
	UnitType        pricing.UnitType `json:"unit_type"`
	QuantityOrGrams int64            `json:"quantity_or_grams"`
	SalesKobo       int64            `json:"sales_kobo"`
}

// LowStockItem is an item below its reorder point.
type LowStockItem struct {
	SKU          string           `json:"sku"`
	Name         string           `json:"name"`
	UnitType     pricing.UnitType `json:"unit_type"`
	OnHand       int64            `json:"on_hand"`
	ReorderPoint int64            `json:"reorder_point"`
}

// AtRiskCustomer is a regular who stopped coming, with the phone masked.
type AtRiskCustomer struct {
	Phone          string  `json:"phone"`
	Name           *string `json:"name"`
	DaysSinceVisit int     `json:"days_since_last_visit"`
	Spend90dKobo   int64   `json:"spend_90d_kobo"`
}

// Dashboard is everything on the owner's screen, from one request so it loads fast on a phone.
type Dashboard struct {
	Today          DaySales         `json:"today"`
	Daily          []DaySales       `json:"daily"`
	ActiveCustomer int64            `json:"active_customers_30d"`
	RepeatCustomer int64            `json:"repeat_customers_30d"`
	Segments       map[string]int64 `json:"segments"`
	AtRiskCount    int64            `json:"at_risk_count"`
	AtRisk         []AtRiskCustomer `json:"at_risk"`
	TopProducts    []TopProduct     `json:"top_products"`
	StockValueKobo int64            `json:"stock_value_kobo"`
	LowStock       []LowStockItem   `json:"low_stock"`
	Expiring       []ExpiringBatch  `json:"expiring_this_week"`
	ExpiringKobo   int64            `json:"expiring_value_kobo"`
}

// GetDashboard gathers the owner's figures. Days follow Lagos time; customers are named with masked phones.
func GetDashboard(ctx context.Context, db db.DBTX, now time.Time) (*Dashboard, error) {
	d := &Dashboard{Segments: map[string]int64{}}

	rows, err := db.Query(ctx, `
		WITH days AS (
		    SELECT      generate_series(
		                    (($1::timestamptz AT TIME ZONE 'Africa/Lagos')::date - 13),
		                    ($1::timestamptz AT TIME ZONE 'Africa/Lagos')::date,
		                    interval '1 day'
		                )::date AS day
		)
		SELECT      to_char(d.day, 'YYYY-MM-DD'), COALESCE(SUM(t.total_amount_kobo), 0), COUNT(t.id)
		FROM        days d
		LEFT JOIN   transactions t
		    ON      (t.occurred_at AT TIME ZONE 'Africa/Lagos')::date = d.day
		GROUP BY    d.day
		ORDER BY    d.day`,
		now,
	)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day DaySales
		if err := rows.Scan(&day.Day, &day.SalesKobo, &day.Sales); err != nil {
			rows.Close()
			return nil, err
		}
		d.Daily = append(d.Daily, day)
	}
	rows.Close()
	if len(d.Daily) > 0 {
		d.Today = d.Daily[len(d.Daily)-1]
	}

	err = db.QueryRow(ctx, `
		SELECT      COUNT(*), COUNT(*) FILTER (WHERE visits >= 2)
		FROM        (
		                SELECT      customer_id, COUNT(*) AS visits
		                FROM        transactions
		                WHERE       customer_id IS NOT NULL
		                    AND     occurred_at > $1::timestamptz - interval '30 days'
		                GROUP BY    customer_id
		            ) v`,
		now,
	).Scan(&d.ActiveCustomer, &d.RepeatCustomer)
	if err != nil {
		return nil, err
	}

	segRows, err := db.Query(ctx, `
		SELECT      segment::text, COUNT(*)
		FROM        customers
		GROUP BY    segment`)
	if err != nil {
		return nil, err
	}
	for segRows.Next() {
		var name string
		var n int64
		if err := segRows.Scan(&name, &n); err != nil {
			segRows.Close()
			return nil, err
		}
		d.Segments[name] = n
	}
	segRows.Close()

	atRisk, err := GetAtRiskCustomers(ctx, db, 5, 0)
	if err != nil {
		return nil, err
	}
	d.AtRisk = []AtRiskCustomer{}
	for _, c := range atRisk {
		days := 0
		if c.DaysSinceVisit != nil {
			days = *c.DaysSinceVisit
		}
		d.AtRisk = append(d.AtRisk, AtRiskCustomer{Phone: ownerauth.MaskPhone(c.PhoneNumber), Name: c.FullName, DaysSinceVisit: days, Spend90dKobo: c.Spend90dKobo})
	}
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM customer_stats WHERE at_risk").Scan(&d.AtRiskCount); err != nil {
		return nil, err
	}

	topRows, err := db.Query(ctx, `
		SELECT      p.sku, p.name, p.unit_type, SUM(ti.quantity_or_grams), SUM(ti.line_total_kobo)
		FROM        transaction_items ti
		INNER JOIN  transactions t
		    ON      t.id = ti.transaction_id
		INNER JOIN  products p
		    ON      p.id = ti.product_id
		WHERE       t.occurred_at > $1::timestamptz - interval '30 days'
		GROUP BY    p.sku, p.name, p.unit_type
		ORDER BY    SUM(ti.line_total_kobo) DESC
		LIMIT       5`,
		now,
	)
	if err != nil {
		return nil, err
	}
	d.TopProducts = []TopProduct{}
	for topRows.Next() {
		var p TopProduct
		if err := topRows.Scan(&p.SKU, &p.Name, &p.UnitType, &p.QuantityOrGrams, &p.SalesKobo); err != nil {
			topRows.Close()
			return nil, err
		}
		d.TopProducts = append(d.TopProducts, p)
	}
	topRows.Close()

	stock, err := GetStockValueReport(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, s := range stock {
		d.StockValueKobo += s.ValueKobo
	}

	lowRows, err := db.Query(ctx, `
		SELECT      p.sku, p.name, p.unit_type, COALESCE(sl.quantity, 0), rs.reorder_point
		FROM        product_reorder_settings rs
		INNER JOIN  products p
		    ON      p.id            = rs.product_id
		LEFT JOIN   stock_levels sl
		    ON      sl.product_id   = rs.product_id
		WHERE       p.is_active
		    AND     COALESCE(sl.quantity, 0) < rs.reorder_point
		ORDER BY    p.name`)
	if err != nil {
		return nil, err
	}
	d.LowStock = []LowStockItem{}
	for lowRows.Next() {
		var l LowStockItem
		if err := lowRows.Scan(&l.SKU, &l.Name, &l.UnitType, &l.OnHand, &l.ReorderPoint); err != nil {
			lowRows.Close()
			return nil, err
		}
		d.LowStock = append(d.LowStock, l)
	}
	lowRows.Close()

	d.Expiring, err = GetExpiringBatches(ctx, db, 7)
	if err != nil {
		return nil, err
	}
	for _, b := range d.Expiring {
		d.ExpiringKobo += b.ValueKobo
	}
	return d, nil
}
