package model

import (
	"context"
	"errors"
	"strings"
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
	FilterCheck    = "check"
)

// Lagos is the store's time zone: one hour ahead of UTC all year, with no summer time.
var Lagos = time.FixedZone("Africa/Lagos", 60*60)

// ExpiringSoonDays is how close an expiry date must be for the expiring filter when no date is given.
const ExpiringSoonDays = 7

// ErrNothingToChange is returned when a batch correction changes neither the count nor the expiry date.
var ErrNothingToChange = errors.New("nothing to change: give a new count or a new expiry date")

// ErrNoUnbatchedStock is returned when an expiry date is given to more stock than has no batch.
var ErrNoUnbatchedStock = errors.New("there isn't that much stock without an expiry date")

// ErrWasteMustReduce is returned when stock written off as waste would go up.
var ErrWasteMustReduce = errors.New("thawed, expired or damaged stock can only go down; use recount to add")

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
	// ExpiringQuantity is how much expires on or before the list's expiring-by date.
	ExpiringQuantity int64 `json:"expiring_quantity"`
	// NotesToCheck counts sales of this item made with none in stock that the owner hasn't checked yet.
	NotesToCheck int64 `json:"notes_to_check"`
}

// StockBatch is a delivered batch that still has stock left, counted earliest expiry first as sold.
type StockBatch struct {
	ID          int64     `json:"id"`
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
	// By is the staff member who made it in the receiving app, or "Owner" for a delivery, return, count or
	// write-off the owner made. Sales and automatic corrections have none.
	By *string `json:"by"`
}

// StockDetail is everything the owner needs about one product's stock.
type StockDetail struct {
	Product  Product      `json:"product"`
	Stock    StockItem    `json:"stock"`
	Supplier *string      `json:"reorder_supplier"`
	Batches  []StockBatch `json:"batches"`
	// Unbatched is stock on hand that belongs to no batch, so it has no expiry date, such as opening stock.
	Unbatched int64              `json:"unbatched_quantity"`
	Movements []StockMovementRow `json:"recent_movements"`
	Notes     []StockNote        `json:"notes_to_check"`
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
	    FROM    stock_batches_effective b
	    WHERE   b.quantity > 0
	), remaining AS (
	    SELECT  bt.*,
	            LEAST(bt.quantity, GREATEST(0, COALESCE(s.quantity, 0) - bt.later_quantity)) AS left_quantity
	    FROM    batches bt
	    LEFT JOIN stock_levels s
	        ON  s.product_id = bt.product_id
	)`

// stockItemQuery is the stock list query; byParam is the placeholder of the expiring-by date, such as $3.
func stockItemQuery(byParam string) string {
	return strings.Replace(stockItemSQL, "{{by}}", byParam, 1)
}

const stockItemSQL = `
	WITH ` + remainingBatches + `,
	expiry AS (
	    SELECT      product_id, MIN(expiry_date) AS next_expiry,
	                COALESCE(SUM(left_quantity) FILTER (WHERE expiry_date <= {{by}}::date), 0) AS expiring_qty
	    FROM        remaining
	    WHERE       left_quantity > 0
	    GROUP BY    product_id
	), sold AS (
	    SELECT      product_id, -SUM(quantity_delta) AS sold_30d
	    FROM        stock_movements
	    WHERE       movement_type   = 'sale'
	        AND     created_at      >= now() - interval '30 days'
	    GROUP BY    product_id
	), notes AS (
	    SELECT      product_id, COUNT(*) AS to_check
	    FROM        stock_notes
	    WHERE       resolved_at     IS NULL
	    GROUP BY    product_id
	), items AS (
	    SELECT      p.sku, p.name, c.name AS category, p.unit_type, p.unit_price_kobo,
	                COALESCE(s.quantity, 0) AS on_hand, pc.average_cost_kobo, rs.reorder_point,
	                e.next_expiry, COALESCE(sd.sold_30d, 0) AS sold_30d, COALESCE(e.expiring_qty, 0) AS expiring_qty,
	                COALESCE(n.to_check, 0) AS to_check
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
	    LEFT JOIN   notes n
	        ON      n.product_id    = p.id
	    WHERE       p.is_active
	)
	SELECT      sku, name, category, unit_type, unit_price_kobo, on_hand, average_cost_kobo,
	            reorder_point, next_expiry::text, sold_30d, expiring_qty, to_check
	FROM        items`

func scanStockItem(scan func(...any) error) (StockItem, error) {
	var it StockItem
	err := scan(&it.SKU, &it.Name, &it.Category, &it.UnitType, &it.UnitPriceKobo, &it.QuantityOnHand, &it.AverageCost,
		&it.ReorderPoint, &it.NextExpiry, &it.Sold30d, &it.ExpiringQuantity, &it.NotesToCheck)
	if err != nil {
		return it, err
	}
	if it.AverageCost != nil && it.QuantityOnHand > 0 {
		it.StockValue = roundDiv(*it.AverageCost*it.QuantityOnHand, perPricingUnit(it.UnitType))
	}
	switch {
	case it.QuantityOnHand <= 0:
		it.Status = StockOut
	case it.ReorderPoint != nil && it.QuantityOnHand < *it.ReorderPoint:
		it.Status = StockLow
	default:
		it.Status = StockOK
	}
	return it, nil
}

// ListStock lists active products with what is on hand, matching text in the name, SKU or category,
// and the filter: all, low (low or out), out, expiring on or before expiringBy, or check (sold with none in stock). Out and low come first.
func ListStock(ctx context.Context, db db.DBTX, text, filter string, expiringBy time.Time) ([]StockItem, error) {
	rows, err := db.Query(ctx, stockItemQuery("$3")+`
		WHERE       ($1 = '' OR name ILIKE '%' || $1 || '%' OR sku ILIKE '%' || $1 || '%' OR category ILIKE '%' || $1 || '%')
		    AND     (
		                $2 = 'all'
		                OR ($2 = 'out' AND on_hand <= 0)
		                OR ($2 = 'low' AND (on_hand <= 0 OR on_hand < reorder_point))
		                OR ($2 = 'expiring' AND expiring_qty > 0)
		                OR ($2 = 'check' AND to_check > 0)
		            )
		ORDER BY    CASE WHEN on_hand <= 0 THEN 0 WHEN on_hand < reorder_point THEN 1 ELSE 2 END,
		            name`,
		likeEscaper.Replace(text),
		filter,
		expiringBy.Format(time.DateOnly),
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
	if d.Stock, err = scanStockItem(db.QueryRow(ctx, stockItemQuery("$2")+" WHERE sku = $1", sku, time.Now().Format(time.DateOnly)).Scan); err != nil {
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
		SELECT      id, batch_number, expiry_date::text, left_quantity, received_at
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
	var batched int64
	for rows.Next() {
		var b StockBatch
		if err := rows.Scan(&b.ID, &b.BatchNumber, &b.ExpiryDate, &b.Quantity, &b.ReceivedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.Batches = append(d.Batches, b)
		batched += b.Quantity
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}
	d.Unbatched = max(0, d.Stock.QuantityOnHand-batched)

	rows, err = db.Query(ctx, `
		SELECT      m.created_at, m.movement_type::text, m.quantity_delta, m.reason,
		            COALESCE(
		                st.name,
		                CASE WHEN m.movement_type IN ('received', 'returned', 'counted', 'wasted') THEN 'Owner' END
		            )
		FROM        stock_movements m
		LEFT JOIN   staff st
		    ON      st.id           = m.staff_id
		WHERE       m.product_id    = $1
		ORDER BY    m.created_at DESC, m.id DESC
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
		if err := rows.Scan(&m.At, &m.MovementType, &m.QuantityDelta, &m.Reason, &m.By); err != nil {
			return d, err
		}
		d.Movements = append(d.Movements, m)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}

	d.Notes, err = listOpenNotes(ctx, db, d.Product.ID)
	return d, err
}

// Batch correction reasons. A recount can go up or down; the others write stock off as waste.
const (
	BatchRecount = "recount"
	BatchThawed  = "thawed"
	BatchExpired = "expired"
	BatchDamaged = "damaged"
)

// BatchCorrection is the owner's correction of one batch on hand: a new count, a new expiry date, or both.
type BatchCorrection struct {
	BatchID     int64
	Counted     *int64
	Reason      string
	ExpiryDate  *time.Time
	ClearExpiry bool
}

// lockProduct locks an active product by SKU for a stock change and returns its ID.
func lockProduct(ctx context.Context, db db.DBTX, sku string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, "SELECT id FROM products WHERE sku = $1 FOR UPDATE", sku).Scan(&id)
	return id, err
}

// CorrectBatch applies a batch correction. A new count becomes a stock change tied to the batch: an adjustment for
// a recount, or waste for thawed, expired or damaged stock. A new expiry date is a new row; the newest one counts.
func CorrectBatch(ctx context.Context, db db.DBTX, sku string, c BatchCorrection) error {
	productID, err := lockProduct(ctx, db, sku)
	if err != nil {
		return err
	}
	var left int64
	err = db.QueryRow(ctx, `
		WITH `+remainingBatches+`
		SELECT      left_quantity
		FROM        remaining
		WHERE       id          = $1
		    AND     product_id  = $2`,
		c.BatchID,
		productID,
	).Scan(&left)
	if err != nil {
		return err
	}

	changed := false
	if c.Counted != nil && *c.Counted != left {
		delta := *c.Counted - left
		movementType, reason := "adjusted", "batch recount"
		if c.Reason != BatchRecount {
			if delta > 0 {
				return ErrWasteMustReduce
			}
			movementType, reason = "wasted", c.Reason
		}
		_, err := db.Exec(ctx, `
			INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason, batch_id, unit_cost_kobo)
			SELECT      $1, $2::stock_movement_type, $3, $4, $5,
			            (SELECT average_cost_kobo FROM product_costs WHERE product_id = $1)`,
			productID,
			movementType,
			delta,
			reason,
			c.BatchID,
		)
		if err != nil {
			return err
		}
		changed = true
	}
	if c.ExpiryDate != nil || c.ClearExpiry {
		_, err := db.Exec(ctx, "INSERT INTO stock_batch_expiry_changes (batch_id, expiry_date) VALUES ($1, $2)", c.BatchID, c.ExpiryDate)
		if err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return ErrNothingToChange
	}
	return nil
}

// AddBatchToUnbatched gives part of a product's stock with no batch, such as opening stock, an expiry date.
// Stock on hand doesn't change; the batch just says when that part expires.
func AddBatchToUnbatched(ctx context.Context, db db.DBTX, sku string, quantity int64, expiry time.Time, batchNumber *string) error {
	productID, err := lockProduct(ctx, db, sku)
	if err != nil {
		return err
	}
	var unbatched int64
	err = db.QueryRow(ctx, `
		WITH `+remainingBatches+`
		SELECT      COALESCE((SELECT quantity FROM stock_levels WHERE product_id = $1), 0)
		          - COALESCE((SELECT SUM(left_quantity) FROM remaining WHERE product_id = $1), 0)`,
		productID,
	).Scan(&unbatched)
	if err != nil {
		return err
	}
	if quantity > unbatched {
		return ErrNoUnbatchedStock
	}
	_, err = db.Exec(ctx, `
		INSERT INTO stock_batches (product_id, batch_number, expiry_date, quantity, unit_cost_kobo)
		SELECT      $1, $2, $3, $4, COALESCE((SELECT average_cost_kobo FROM product_costs WHERE product_id = $1), 0)`,
		productID,
		batchNumber,
		expiry,
		quantity,
	)
	return err
}
