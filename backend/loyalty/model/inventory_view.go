package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

// Stock statuses shown to the owner.
const (
	StockOK  = "ok"
	StockLow = "low"
	StockOut = "out"
)

// Stock filters the owner can pick.
const (
	FilterAll      = "all"
	FilterLow      = "low"
	FilterOut      = "out"
	FilterExpiring = "expiring"
)

// ExpiringSoonDays is how close an expiry date must be for the expiring filter.
const ExpiringSoonDays = 7

// StockItem is one product as the owner sees it in the stock list.
type StockItem struct {
	SKU            string           `json:"sku"`
	Name           string           `json:"name"`
	Category       string           `json:"category"`
	UnitType       pricing.UnitType `json:"unit_type"`
	UnitPriceKobo  int64            `json:"unit_price_kobo"`
	QuantityOnHand int64            `json:"quantity_on_hand"`
	AverageCost    *int64           `json:"average_cost_kobo"`
	StockValue     int64            `json:"stock_value_kobo"`
	ReorderPoint   *int64           `json:"reorder_point"`
	Status         string           `json:"status"`
	NextExpiry     *string          `json:"next_expiry"`
	Sold30d        int64            `json:"sold_30d"`
}

// StockBatch is a delivered batch that still has stock left, counted earliest expiry first as sold.
type StockBatch struct {
	BatchNumber *string   `json:"batch_number"`
	ExpiryDate  *string   `json:"expiry_date"`
	Quantity    int64     `json:"quantity"`
	ReceivedAt  time.Time `json:"received_at"`
}

// StockMovementRow is one change to a product's stock.
type StockMovementRow struct {
	At            time.Time `json:"at"`
	MovementType  string    `json:"movement_type"`
	QuantityDelta int64     `json:"quantity_delta"`
	Reason        *string   `json:"reason"`
}

// StockDetail is everything the owner needs about one product's stock.
type StockDetail struct {
	Product   Product            `json:"product"`
	Stock     StockItem          `json:"stock"`
	Supplier  *string            `json:"reorder_supplier"`
	Batches   []StockBatch       `json:"batches"`
	Movements []StockMovementRow `json:"recent_movements"`
}

// remainingBatches spreads each product's stock over its batches latest expiry first,
// so what is left sits in the batches that expire last.
const remainingBatches = `
	batches AS (
	    SELECT  b.id, b.product_id, b.batch_number, b.expiry_date, b.quantity, b.received_at,
	            SUM(b.quantity) OVER (
	                PARTITION BY b.product_id
	                ORDER BY b.expiry_date DESC NULLS FIRST, b.id DESC
	                ROWS UNBOUNDED PRECEDING
	            ) - b.quantity AS later_quantity
	    FROM    stock_batches b
	), remaining AS (
	    SELECT  bt.*,
	            LEAST(bt.quantity, GREATEST(0, COALESCE(s.quantity, 0) - bt.later_quantity)) AS left_quantity
	    FROM    batches bt
	    LEFT JOIN stock_levels s
	        ON  s.product_id = bt.product_id
	)`

const stockItemQuery = `
	WITH ` + remainingBatches + `,
	expiry AS (
	    SELECT      product_id, MIN(expiry_date) AS next_expiry
	    FROM        remaining
	    WHERE       left_quantity > 0
	    GROUP BY    product_id
	), sold AS (
	    SELECT      product_id, -SUM(quantity_delta) AS sold_30d
	    FROM        stock_movements
	    WHERE       movement_type   = 'sale'
	        AND     created_at      >= now() - interval '30 days'
	    GROUP BY    product_id
	), items AS (
	    SELECT      p.sku, p.name, c.name AS category, p.unit_type, p.unit_price_kobo,
	                COALESCE(s.quantity, 0) AS on_hand, pc.average_cost_kobo, rs.reorder_point,
	                e.next_expiry, COALESCE(sd.sold_30d, 0) AS sold_30d
	    FROM        products p
	    INNER JOIN  categories c
	        ON      c.id            = p.category_id
	    LEFT JOIN   stock_levels s
	        ON      s.product_id    = p.id
	    LEFT JOIN   product_costs pc
	        ON      pc.product_id   = p.id
	    LEFT JOIN   product_reorder_settings rs
	        ON      rs.product_id   = p.id
	    LEFT JOIN   expiry e
	        ON      e.product_id    = p.id
	    LEFT JOIN   sold sd
	        ON      sd.product_id   = p.id
	    WHERE       p.is_active
	)
	SELECT      sku, name, category, unit_type, unit_price_kobo, on_hand, average_cost_kobo,
	            reorder_point, next_expiry::text, sold_30d
	FROM        items`

func scanStockItem(scan func(...any) error) (StockItem, error) {
	var it StockItem
	err := scan(&it.SKU, &it.Name, &it.Category, &it.UnitType, &it.UnitPriceKobo, &it.QuantityOnHand, &it.AverageCost,
		&it.ReorderPoint, &it.NextExpiry, &it.Sold30d)
	if err != nil {
		return it, err
	}
	if it.AverageCost != nil && it.QuantityOnHand > 0 {
		it.StockValue = roundDiv(*it.AverageCost*it.QuantityOnHand, perPricingUnit(it.UnitType))
	}
	switch {
	case it.QuantityOnHand <= 0:
		it.Status = StockOut
	case it.ReorderPoint != nil && it.QuantityOnHand <= *it.ReorderPoint:
		it.Status = StockLow
	default:
		it.Status = StockOK
	}
	return it, nil
}

// ListStock lists active products with what is on hand, matching text in the name, SKU or category,
// and the filter: all, low (low or out), out, or expiring within a week. Out and low come first.
func ListStock(ctx context.Context, db db.DBTX, text, filter string) ([]StockItem, error) {
	rows, err := db.Query(ctx, stockItemQuery+`
		WHERE       ($1 = '' OR name ILIKE '%' || $1 || '%' OR sku ILIKE '%' || $1 || '%' OR category ILIKE '%' || $1 || '%')
		    AND     (
		                $2 = 'all'
		                OR ($2 = 'out' AND on_hand <= 0)
		                OR ($2 = 'low' AND (on_hand <= 0 OR on_hand <= reorder_point))
		                OR ($2 = 'expiring' AND next_expiry <= (now() AT TIME ZONE 'Africa/Lagos')::date + $3::int)
		            )
		ORDER BY    CASE WHEN on_hand <= 0 THEN 0 WHEN on_hand <= reorder_point THEN 1 ELSE 2 END,
		            name`,
		likeEscaper.Replace(text),
		filter,
		ExpiringSoonDays,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []StockItem{}
	for rows.Next() {
		it, err := scanStockItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetStockDetail loads one product with its stock, batches still on hand and its last 20 stock changes.
func GetStockDetail(ctx context.Context, db db.DBTX, sku string) (StockDetail, error) {
	d := StockDetail{Product: Product{SKU: sku}}
	if err := d.Product.GetProductBySKU(ctx, db); err != nil {
		return d, err
	}
	var err error
	if d.Stock, err = scanStockItem(db.QueryRow(ctx, stockItemQuery+" WHERE sku = $1", sku).Scan); err != nil {
		return d, err
	}
	err = db.QueryRow(ctx, `
		SELECT      sp.name
		FROM        product_reorder_settings rs
		INNER JOIN  suppliers sp
		    ON      sp.id           = rs.supplier_id
		WHERE       rs.product_id   = $1`,
		d.Product.ID,
	).Scan(&d.Supplier)
	if err != nil && !IsNotFound(err) {
		return d, err
	}

	rows, err := db.Query(ctx, `
		WITH `+remainingBatches+`
		SELECT      batch_number, expiry_date::text, left_quantity, received_at
		FROM        remaining
		WHERE       product_id      = $1
		    AND     left_quantity   > 0
		ORDER BY    expiry_date NULLS LAST, id`,
		d.Product.ID,
	)
	if err != nil {
		return d, err
	}
	d.Batches = []StockBatch{}
	for rows.Next() {
		var b StockBatch
		if err := rows.Scan(&b.BatchNumber, &b.ExpiryDate, &b.Quantity, &b.ReceivedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.Batches = append(d.Batches, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}

	rows, err = db.Query(ctx, `
		SELECT      created_at, movement_type::text, quantity_delta, reason
		FROM        stock_movements
		WHERE       product_id = $1
		ORDER BY    created_at DESC, id DESC
		LIMIT       20`,
		d.Product.ID,
	)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Movements = []StockMovementRow{}
	for rows.Next() {
		var m StockMovementRow
		if err := rows.Scan(&m.At, &m.MovementType, &m.QuantityDelta, &m.Reason); err != nil {
			return d, err
		}
		d.Movements = append(d.Movements, m)
	}
	return d, rows.Err()
}
