package model

import (
	"context"
	"errors"
	"time"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"
)

type CustomerSegment string

const (
	SegmentHousehold    CustomerSegment = "household"
	SegmentCommercial   CustomerSegment = "commercial"
	SegmentUnclassified CustomerSegment = "unclassified"
)

type Customer struct {
	ID          uuid.UUID       `json:"id"`
	PhoneNumber string          `json:"phone_number"`
	FullName    *string         `json:"full_name"`
	Segment     CustomerSegment `json:"segment"`
	CreatedAt   time.Time       `json:"created_at"`
}

type CustomerTotals struct {
	TransactionCount int
	LineItemsCount   int
	TotalSpendKobo   int64
	PointsBalance    int64
	LastPurchaseAt   *time.Time
}

type TopItem struct {
	SKU                  string           `json:"sku"`
	Name                 string           `json:"name"`
	UnitType             pricing.UnitType `json:"unit_type"`
	TotalQuantityOrGrams int64            `json:"total_quantity_or_grams"`
	TotalSpendKobo       int64            `json:"total_spend_kobo"`
	TimesPurchased       int              `json:"times_purchased"`
}

const customerColumns = "id, phone_number, full_name, segment, created_at"

func (cu *Customer) scan(row pgx.Row) error {
	return row.Scan(&cu.ID, &cu.PhoneNumber, &cu.FullName, &cu.Segment, &cu.CreatedAt)
}

func (cu *Customer) GetCustomerByPhone(ctx context.Context, db db.DBTX) error {
	return cu.scan(db.QueryRow(ctx, "SELECT "+customerColumns+" FROM customers WHERE phone_number = $1", cu.PhoneNumber))
}

func (cu *Customer) FindOrCreateCustomer(ctx context.Context, db db.DBTX) (bool, error) {
	err := cu.scan(db.QueryRow(ctx, `
		INSERT INTO customers (phone_number, full_name)
		VALUES ($1, $2)
		ON CONFLICT (phone_number) DO NOTHING
		RETURNING `+customerColumns, cu.PhoneNumber, cu.FullName))
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}

	if cu.FullName != nil {
		err = cu.scan(db.QueryRow(ctx, `
			UPDATE customers SET full_name = $2
			WHERE phone_number = $1 AND full_name IS NULL
			RETURNING `+customerColumns, cu.PhoneNumber, cu.FullName))
		if err == nil {
			return false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
	}

	return false, cu.GetCustomerByPhone(ctx, db)
}

func (cu *Customer) GetCustomerTotals(ctx context.Context, db db.DBTX) (CustomerTotals, error) {
	var totals CustomerTotals
	err := db.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT t.id)::int,
			COUNT(DISTINCT ti.id)::int,
			COALESCE(SUM(t.total_amount_kobo), 0)::bigint,
			COALESCE(SUM(l.points_delta), 0)::bigint,
			MAX(t.occurred_at)
		FROM customers c
		LEFT JOIN transactions t ON t.customer_id = c.id
		LEFT JOIN transaction_items ti ON ti.transaction_id = t.id
		LEFT JOIN loyalty_ledger l ON l.customer_id = c.id
		WHERE c.id = $1
		GROUP BY c.id`, cu.ID).Scan(
		&totals.TransactionCount,
		&totals.LineItemsCount,
		&totals.TotalSpendKobo,
		&totals.PointsBalance,
		&totals.LastPurchaseAt,
	)
	return totals, err
}

func (cu *Customer) GetTopItems(ctx context.Context, db db.DBTX, limit int) ([]TopItem, error) {
	rows, err := db.Query(ctx, `
		SELECT
			p.sku,
			p.name,
			p.unit_type,
			SUM(ti.quantity_or_grams)::bigint,
			SUM(ti.line_total_kobo)::bigint,
			COUNT(DISTINCT t.id)::int
		FROM transactions t
		JOIN transaction_items ti ON ti.transaction_id = t.id
		JOIN products p ON p.id = ti.product_id
		WHERE t.customer_id = $1
		GROUP BY p.id, p.sku, p.name, p.unit_type
		ORDER BY 5 DESC, p.sku
		LIMIT $2`, cu.ID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []TopItem{}
	for rows.Next() {
		var item TopItem
		err := rows.Scan(&item.SKU, &item.Name, &item.UnitType, &item.TotalQuantityOrGrams, &item.TotalSpendKobo, &item.TimesPurchased)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
