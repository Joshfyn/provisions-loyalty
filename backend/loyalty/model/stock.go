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
	UpdatedAt      *time.Time       `json:"updated_at"`
}

const stockColumns = `p.sku, p.name, p.unit_type, COALESCE(s.quantity, 0), COALESCE(s.quantity, 0) < 0, s.updated_at`
const stockFrom = ` FROM products p LEFT JOIN stock_levels s ON s.product_id = p.id `

func (s *StockLevel) GetStockBySKU(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, "SELECT "+stockColumns+stockFrom+"WHERE p.sku = $1", s.SKU).Scan(
		&s.SKU, &s.Name, &s.UnitType, &s.QuantityOnHand, &s.IsNegative, &s.UpdatedAt,
	)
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
		if err := rows.Scan(&level.SKU, &level.Name, &level.UnitType, &level.QuantityOnHand, &level.IsNegative, &level.UpdatedAt); err != nil {
			return nil, err
		}
		levels = append(levels, level)
	}
	return levels, rows.Err()
}

// CreateSaleMovements takes each line of a saved sale out of stock.
func CreateSaleMovements(ctx context.Context, db db.DBTX, transactionID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta, transaction_id)
		SELECT product_id, 'sale', -quantity_or_grams, transaction_id
		FROM transaction_items
		WHERE transaction_id = $1`, transactionID)
	return err
}
