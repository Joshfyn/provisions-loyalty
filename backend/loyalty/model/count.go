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

// ErrCountNotOpen is returned when counts are entered or a count is closed after it was closed.
var ErrCountNotOpen = errors.New("count is not open")

// ErrCountNotClosed is returned when a count is approved before it is closed, or approved twice.
var ErrCountNotClosed = errors.New("count must be closed and not yet approved")

// ErrNotInCount is returned when a counted item is not part of the count.
var ErrNotInCount = errors.New("item is not part of this count")

// ErrEmptyCount is returned when a count would have no items.
var ErrEmptyCount = errors.New("count has no items")

// StockCountLine is one item in a count. Quantities are grams for weighed products.
type StockCountLine struct {
	ID               int64            `json:"id"`
	ProductID        int64            `json:"-"`
	SKU              string           `json:"sku"`
	Name             string           `json:"name"`
	UnitType         pricing.UnitType `json:"unit_type"`
	ExpectedQuantity int64            `json:"expected_quantity"`
	CountedQuantity  *int64           `json:"counted_quantity"`
	Difference       *int64           `json:"difference"`
	UnitCostKobo     *int64           `json:"unit_cost_kobo"`
	ValueKobo        *int64           `json:"value_kobo"`
}

// StockCount is a count of some or all items, with expected quantities frozen at the start.
type StockCount struct {
	ID         uuid.UUID        `json:"id"`
	Status     string           `json:"status"`
	Note       *string          `json:"note"`
	StartedAt  time.Time        `json:"started_at"`
	ClosedAt   *time.Time       `json:"closed_at"`
	ApprovedAt *time.Time       `json:"approved_at"`
	Lines      []StockCountLine `json:"lines"`
}

// CountedItem is a quantity counted for one SKU, already in grams or items.
type CountedItem struct {
	SKU      string
	Quantity int64
}

// StartStockCount opens a count and freezes expected stock for the SKUs, or for every active product when all is set.
// It returns the SKUs that do not exist.
func (sc *StockCount) StartStockCount(ctx context.Context, db db.DBTX, skus []string, all bool) ([]string, error) {
	var missing []string
	err := db.QueryRow(ctx, `
		SELECT      COALESCE(array_agg(s.sku ORDER BY s.sku), '{}')
		FROM        unnest($1::text[]) AS s (sku)
		LEFT JOIN   products p
		    ON      p.sku   = s.sku
		WHERE       p.id    IS NULL`,
		skus,
	).Scan(&missing)
	if err != nil || len(missing) > 0 {
		return missing, err
	}

	err = db.QueryRow(ctx, `
		INSERT INTO stock_counts (note)
		VALUES      ($1)
		RETURNING   id`,
		sc.Note,
	).Scan(&sc.ID)
	if err != nil {
		return nil, err
	}

	tag, err := db.Exec(ctx, `
		INSERT INTO stock_count_lines (stock_count_id, product_id, expected_quantity)
		SELECT      $1, p.id, COALESCE(s.quantity, 0)
		FROM        products p
		LEFT JOIN   stock_levels s
		    ON      s.product_id    = p.id
		WHERE       ($3 AND p.is_active)
		    OR      p.sku           = ANY($2::text[])
		ON CONFLICT DO NOTHING`,
		sc.ID,
		skus,
		all,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrEmptyCount
	}
	return nil, nil
}

// GetStockCount loads a count with its lines.
func (sc *StockCount) GetStockCount(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, `
		SELECT      status, note, started_at, closed_at, approved_at
		FROM        stock_counts
		WHERE       id = $1`,
		sc.ID,
	).Scan(&sc.Status, &sc.Note, &sc.StartedAt, &sc.ClosedAt, &sc.ApprovedAt)
	if err != nil {
		return err
	}

	rows, err := db.Query(ctx, `
		SELECT      l.id, l.product_id, p.sku, p.name, p.unit_type, l.expected_quantity,
		            l.counted_quantity, l.difference, l.unit_cost_kobo, l.value_kobo
		FROM        stock_count_lines l
		INNER JOIN  products p
		    ON      p.id                = l.product_id
		WHERE       l.stock_count_id    = $1
		ORDER BY    p.sku`,
		sc.ID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	sc.Lines = []StockCountLine{}
	for rows.Next() {
		var l StockCountLine
		err := rows.Scan(&l.ID, &l.ProductID, &l.SKU, &l.Name, &l.UnitType, &l.ExpectedQuantity,
			&l.CountedQuantity, &l.Difference, &l.UnitCostKobo, &l.ValueKobo)
		if err != nil {
			return err
		}
		sc.Lines = append(sc.Lines, l)
	}
	return rows.Err()
}

// RecordCounts saves counted quantities on an open count. A later entry for an item replaces the earlier one.
func (sc *StockCount) RecordCounts(ctx context.Context, db db.DBTX, items []CountedItem) error {
	if err := sc.lockStatus(ctx, db); err != nil {
		return err
	}
	if sc.Status != "open" {
		return ErrCountNotOpen
	}

	for _, it := range items {
		tag, err := db.Exec(ctx, `
			UPDATE  stock_count_lines l
			SET     counted_quantity    = $3
			FROM    products p
			WHERE   p.id                = l.product_id
			    AND l.stock_count_id    = $1
			    AND p.sku               = $2`,
			sc.ID,
			it.SKU,
			it.Quantity,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotInCount
		}
	}
	return nil
}

// CloseStockCount stops counting and works out each difference against the frozen expected quantity.
// Items never counted are left without a difference.
func (sc *StockCount) CloseStockCount(ctx context.Context, db db.DBTX) error {
	if err := sc.lockStatus(ctx, db); err != nil {
		return err
	}
	if sc.Status != "open" {
		return ErrCountNotOpen
	}

	_, err := db.Exec(ctx, `
		UPDATE  stock_count_lines
		SET     difference          = counted_quantity - expected_quantity
		WHERE   stock_count_id      = $1
		    AND counted_quantity    IS NOT NULL`,
		sc.ID,
	)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE  stock_counts
		SET     status      = 'closed',
		        closed_at   = now()
		WHERE   id          = $1`,
		sc.ID,
	)
	return err
}

// ApproveStockCount writes one counted movement per item that differs and saves each difference's value at average cost.
func (sc *StockCount) ApproveStockCount(ctx context.Context, db db.DBTX) error {
	if err := sc.lockStatus(ctx, db); err != nil {
		return err
	}
	if sc.Status != "closed" {
		return ErrCountNotClosed
	}
	if err := sc.GetStockCount(ctx, db); err != nil {
		return err
	}

	for _, l := range sc.Lines {
		if l.Difference == nil {
			continue
		}

		var unitCost *int64
		err := db.QueryRow(ctx, "SELECT average_cost_kobo FROM product_costs WHERE product_id = $1", l.ProductID).Scan(&unitCost)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var value *int64
		if unitCost != nil {
			v := signedRoundDiv(*l.Difference**unitCost, perPricingUnit(l.UnitType))
			value = &v
		}

		_, err = db.Exec(ctx, `
			UPDATE  stock_count_lines
			SET     unit_cost_kobo  = $2,
			        value_kobo      = $3
			WHERE   id              = $1`,
			l.ID,
			unitCost,
			value,
		)
		if err != nil {
			return err
		}

		if *l.Difference == 0 {
			continue
		}
		_, err = db.Exec(ctx, `
			INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reference, reason, unit_cost_kobo)
			VALUES      ($1, 'counted', $2, $3, 'stock count', $4)`,
			l.ProductID,
			*l.Difference,
			sc.ID.String(),
			unitCost,
		)
		if err != nil {
			return err
		}
	}

	_, err := db.Exec(ctx, `
		UPDATE  stock_counts
		SET     status      = 'approved',
		        approved_at = now()
		WHERE   id          = $1`,
		sc.ID,
	)
	return err
}

func (sc *StockCount) lockStatus(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, "SELECT status FROM stock_counts WHERE id = $1 FOR UPDATE", sc.ID).Scan(&sc.Status)
}

// signedRoundDiv divides with half rounded away from zero, so a loss and a gain of the same size match.
func signedRoundDiv(n, d int64) int64 {
	if n < 0 {
		return -roundDiv(-n, d)
	}
	return roundDiv(n, d)
}
