package model

import (
	"context"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

type Product struct {
	ID            int64            `json:"id"`
	SKU           string           `json:"sku"`
	Name          string           `json:"name"`
	Category      string           `json:"category"`
	UnitType      pricing.UnitType `json:"unit_type"`
	UnitPriceKobo int64            `json:"unit_price_kobo"`
	IsActive      bool             `json:"is_active"`
}

// GetProductsBySKUs includes inactive products: a till may sell an item offline after it was delisted.
func (p *Product) GetProductsBySKUs(ctx context.Context, db db.DBTX, skus []string) (map[string]Product, error) {
	rows, err := db.Query(ctx, `
		SELECT id, sku, name, category, unit_type, unit_price_kobo, is_active
		FROM products
		WHERE sku = ANY($1)`, skus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make(map[string]Product)
	for rows.Next() {
		var product Product
		err := rows.Scan(&product.ID, &product.SKU, &product.Name, &product.Category, &product.UnitType, &product.UnitPriceKobo, &product.IsActive)
		if err != nil {
			return nil, err
		}
		products[product.SKU] = product
	}
	return products, rows.Err()
}
