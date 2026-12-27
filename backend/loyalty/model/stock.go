package model

import (
	"context"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"

	"github.com/gofrs/uuid"
)

type StockLevel struct {
	SKU            string           `json:"sku"`
	Name           string           `json:"name"`
	UnitType       pricing.UnitType `json:"unit_type"`
	QuantityOnHand int64            `json:"quantity_on_hand"`
	IsNegative     bool             `json:"is_negative"`
	AverageCost    *int64           `json:"average_cost_kobo"`
	StockValue     int64            `json:"stock_value_kobo"`
	UpdatedAt      *time.Time       `json:"updated_at"`
}

const stockColumns = `p.sku, p.name, p.unit_type, COALESCE(s.quantity, 0), COALESCE(s.quantity, 0) < 0, s.updated_at, c.average_cost_kobo`
const stockFrom = ` FROM products p LEFT JOIN stock_levels s ON s.product_id = p.id LEFT JOIN product_costs c ON c.product_id = p.id `

// setValue works out stock value at average cost, counting negative stock as none.
func (s *StockLevel) setValue() {
	if s.AverageCost == nil || s.QuantityOnHand <= 0 {
		return
	}
	s.StockValue = roundDiv(*s.AverageCost*s.QuantityOnHand, perPricingUnit(s.UnitType))
}

func (s *StockLevel) GetStockBySKU(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, "SELECT "+stockColumns+stockFrom+"WHERE p.sku = $1", s.SKU).Scan(
		&s.SKU, &s.Name, &s.UnitType, &s.QuantityOnHand, &s.IsNegative, &s.UpdatedAt, &s.AverageCost,
	)
	s.setValue()
	return err
}

func (s *StockLevel) GetStockLevels(ctx context.Context, db db.DBTX, onlyNegative bool, limit, offset int) ([]StockLevel, error) {
	rows, err := db.Query(ctx, "SELECT "+stockColumns+stockFrom+`
		WHERE NOT $1 OR COALESCE(s.quantity, 0) < 0
		ORDER BY p.sku
		LIMIT $2 OFFSET $3`, onlyNegative, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	levels := []StockLevel{}
	for rows.Next() {
		var level StockLevel
		if err := rows.Scan(&level.SKU, &level.Name, &level.UnitType, &level.QuantityOnHand, &level.IsNegative, &level.UpdatedAt, &level.AverageCost); err != nil {
			return nil, err
		}
		level.setValue()
		levels = append(levels, level)
	}
	return levels, rows.Err()
}

// NegativeStockReason explains the correction made when a sale takes stock below zero.
const NegativeStockReason = "sold with none in stock; set to 0 until checked"

// CreateSaleMovements takes each line of a saved sale out of stock. A sale is never refused, so when it takes
// an item below zero, a correction brings it back to zero and a stock note asks the owner to check it.
func CreateSaleMovements(ctx context.Context, db db.DBTX, transactionID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta, transaction_id, unit_cost_kobo)
		SELECT ti.product_id, 'sale', -ti.quantity_or_grams, ti.transaction_id, pc.average_cost_kobo
		FROM transaction_items ti
		LEFT JOIN product_costs pc ON pc.product_id = ti.product_id
		WHERE ti.transaction_id = $1`, transactionID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		WITH below AS (
		    SELECT      s.product_id, -s.quantity AS short
		    FROM        stock_levels s
		    WHERE       s.quantity      < 0
		        AND     s.product_id    IN (SELECT product_id FROM transaction_items WHERE transaction_id = $1)
		), corrected AS (
		    INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason)
		    SELECT      product_id, 'adjusted', short, $2
		    FROM        below
		)
		INSERT INTO stock_notes (product_id, quantity, transaction_id)
		SELECT      product_id, short, $1
		FROM        below`,
		transactionID,
		NegativeStockReason,
	)
	return err
}

// TillStockLevel is how much of an item is in stock, for the till to warn before selling what isn't there.
type TillStockLevel struct {
	SKU            string `json:"sku"`
	QuantityOnHand int64  `json:"quantity_on_hand"`
	// HeldElsewhere is kept back by sales on hold at other tills.
	HeldElsewhere int64 `json:"held_elsewhere"`
}

// ListTillStockLevels returns stock on hand for every active product, never below zero, and what tills other
// than deviceID (any till when nil) hold in sales that aren't finished.
func ListTillStockLevels(ctx context.Context, db db.DBTX, deviceID *uuid.UUID) ([]TillStockLevel, error) {
	rows, err := db.Query(ctx, `
		WITH held AS (
		    SELECT      product_id, SUM(quantity) AS quantity
		    FROM        till_holds
		    WHERE       updated_at  > now() - make_interval(secs => $2)
		        AND     device_id   IS DISTINCT FROM $1
		    GROUP BY    product_id
		)
		SELECT      p.sku, GREATEST(COALESCE(s.quantity, 0), 0), COALESCE(h.quantity, 0)
		FROM        products p
		LEFT JOIN   stock_levels s
		    ON      s.product_id    = p.id
		LEFT JOIN   held h
		    ON      h.product_id    = p.id
		WHERE       p.is_active
		ORDER BY    p.sku`,
		deviceID,
		HoldLifetime.Seconds(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	levels := []TillStockLevel{}
	for rows.Next() {
		var l TillStockLevel
		if err := rows.Scan(&l.SKU, &l.QuantityOnHand, &l.HeldElsewhere); err != nil {
			return nil, err
		}
		levels = append(levels, l)
	}
	return levels, rows.Err()
}
