package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

// WasteReasons are the reasons stock can be thrown away for.
var WasteReasons = []string{"thawed", "expired", "damaged"}

// ExpiringBatch is what is left of one delivery batch that expires soon.
type ExpiringBatch struct {
	BatchID     int64            `json:"batch_id"`
	SKU         string           `json:"sku"`
	Name        string           `json:"name"`
	UnitType    pricing.UnitType `json:"unit_type"`
	BatchNumber *string          `json:"batch_number"`
	ExpiryDate  string           `json:"expiry_date"`
	DaysLeft    int              `json:"days_left"`
	Quantity    int64            `json:"quantity"`
	ValueKobo   int64            `json:"value_kobo"`
}

// WasteMovement is stock thrown away, with its value at average cost.
type WasteMovement struct {
	ID             int64            `json:"id"`
	IdempotencyKey uuid.UUID        `json:"idempotency_key"`
	SKU            string           `json:"sku"`
	UnitType       pricing.UnitType `json:"unit_type"`
	QuantityDelta  int64            `json:"quantity_delta"`
	Reason         string           `json:"reason"`
	UnitCostKobo   *int64           `json:"unit_cost_kobo"`
	ValueKobo      int64            `json:"value_kobo"`
	CreatedAt      time.Time        `json:"created_at"`
}

// perPricingUnit is how many base units one priced unit holds: 1000 g for weighed products.
func perPricingUnit(unitType pricing.UnitType) int64 {
	if unitType == pricing.UnitTypeWeightGrams {
		return pricing.GramsPerKg
	}
	return 1
}

// addBatch records a received line as a batch. Cost is per item, or per kg for weighed products.
func addBatch(ctx context.Context, db db.DBTX, line PurchaseOrderLine, q LineQuantity, quantity, unitCost int64) error {
	_, err := db.Exec(ctx, `
		INSERT INTO stock_batches
		            (product_id, purchase_order_line_id, batch_number, expiry_date, quantity, unit_cost_kobo)
		VALUES      ($1, $2, $3, $4, $5, $6)`,
		line.ProductID,
		line.ID,
		q.BatchNumber,
		q.ExpiryDate,
		quantity,
		unitCost,
	)
	return err
}

// GetExpiringBatches lists batches with stock left that expire within the given days, soonest first.
// Stock on hand is spread over a product's batches latest-expiry first, so the earliest batch counts as sold first.
func GetExpiringBatches(ctx context.Context, db db.DBTX, days int) ([]ExpiringBatch, error) {
	rows, err := db.Query(ctx, `
		WITH today AS (
		    SELECT  (now() AT TIME ZONE 'Africa/Lagos')::date AS d
		), batches AS (
		    SELECT  b.id, b.product_id, b.batch_number, b.expiry_date, b.quantity, b.unit_cost_kobo,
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
		)
		SELECT      r.id, p.sku, p.name, p.unit_type, r.batch_number, r.expiry_date::text,
		            r.expiry_date - t.d, r.left_quantity, r.unit_cost_kobo
		FROM        remaining r
		CROSS JOIN  today t
		INNER JOIN  products p
		    ON      p.id                = r.product_id
		WHERE       r.left_quantity     > 0
		    AND     r.expiry_date       <= t.d + $1::int
		ORDER BY    r.expiry_date, p.sku, r.id`,
		days,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	batches := []ExpiringBatch{}
	for rows.Next() {
		var b ExpiringBatch
		var unitCost int64
		err := rows.Scan(&b.BatchID, &b.SKU, &b.Name, &b.UnitType, &b.BatchNumber, &b.ExpiryDate, &b.DaysLeft, &b.Quantity, &unitCost)
		if err != nil {
			return nil, err
		}
		b.ValueKobo = roundDiv(b.Quantity*unitCost, perPricingUnit(b.UnitType))
		batches = append(batches, b)
	}
	return batches, rows.Err()
}

// RecordWaste writes a wasted movement at average cost. A repeated idempotency key returns the first record.
func (w *WasteMovement) RecordWaste(ctx context.Context, db db.DBTX, quantity int64) error {
	var productID int64
	err := db.QueryRow(ctx, `
		SELECT      p.id, p.unit_type, c.average_cost_kobo
		FROM        products p
		LEFT JOIN   product_costs c
		    ON      c.product_id    = p.id
		WHERE       p.sku           = $1`,
		w.SKU,
	).Scan(&productID, &w.UnitType, &w.UnitCostKobo)
	if err != nil {
		return err
	}

	err = db.QueryRow(ctx, `
		INSERT INTO stock_movements
		            (product_id, movement_type, quantity_delta, reason, unit_cost_kobo, idempotency_key)
		VALUES      ($1, 'wasted', $2, $3, $4, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING   id`,
		productID,
		-quantity,
		w.Reason,
		w.UnitCostKobo,
		w.IdempotencyKey,
	).Scan(&w.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return w.GetWasteByKey(ctx, db)
}

// GetWasteByKey loads a wasted movement by its idempotency key.
func (w *WasteMovement) GetWasteByKey(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, `
		SELECT      m.id, p.sku, p.unit_type, m.quantity_delta, m.reason, m.unit_cost_kobo, m.created_at
		FROM        stock_movements m
		INNER JOIN  products p
		    ON      p.id                = m.product_id
		WHERE       m.idempotency_key   = $1
		    AND     m.movement_type     = 'wasted'`,
		w.IdempotencyKey,
	).Scan(&w.ID, &w.SKU, &w.UnitType, &w.QuantityDelta, &w.Reason, &w.UnitCostKobo, &w.CreatedAt)
	if err != nil {
		return err
	}
	w.ValueKobo = 0
	if w.UnitCostKobo != nil {
		w.ValueKobo = roundDiv(-w.QuantityDelta**w.UnitCostKobo, perPricingUnit(w.UnitType))
	}
	return nil
}
