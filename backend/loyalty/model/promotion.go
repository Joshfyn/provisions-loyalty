package model

import (
	"context"
	"errors"
	"time"

	"provisions-loyalty/lib/db"
)

// Promotion kinds.
const (
	PromoPercent = "percent"
	PromoAmount  = "amount"
)

// ErrPromoTooBig is returned when an amount off is as much as the price or more.
var ErrPromoTooBig = errors.New("the amount off must be less than the selling price")

// ErrPromoOverlap is returned when a sale price overlaps another one for the same product.
var ErrPromoOverlap = errors.New("this product already has a sale price for part of that time")

// ErrPromoInPast is returned when a sale price would already be over.
var ErrPromoInPast = errors.New("the sale must end in the future")

// Promotion is a sale price for a set time: percent off, or kobo off per item or per kilogram.
type Promotion struct {
	ID       int64     `json:"id"`
	Kind     string    `json:"kind"`
	Value    int64     `json:"value"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// PromoPrice is the sale price: percent off rounds the discount half up to the kobo, and an amount off never goes
// below zero. The till uses exactly the same rule.
func PromoPrice(price int64, kind string, value int64) int64 {
	if kind == PromoPercent {
		return price - (price*value+50)/100
	}
	return max(0, price-value)
}

// promoPriceSQL is PromoPrice in SQL, for a price column and a promotion alias.
const promoPriceSQL = `CASE WHEN pr.kind = 'percent' THEN %[1]s - (%[1]s * pr.value + 50) / 100 ELSE GREATEST(0, %[1]s - pr.value) END`

// loadPromotions loads a product's current and upcoming sale prices that weren't cancelled.
func loadPromotions(ctx context.Context, db db.DBTX, productID int64) ([]Promotion, error) {
	rows, err := db.Query(ctx, `
		SELECT      id, kind::text, value, starts_at, ends_at
		FROM        product_promotions
		WHERE       product_id      = $1
		    AND     cancelled_at    IS NULL
		    AND     ends_at         > now()
		ORDER BY    starts_at`,
		productID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	promos := []Promotion{}
	for rows.Next() {
		var pr Promotion
		if err := rows.Scan(&pr.ID, &pr.Kind, &pr.Value, &pr.StartsAt, &pr.EndsAt); err != nil {
			return nil, err
		}
		promos = append(promos, pr)
	}
	return promos, rows.Err()
}

// CreatePromotion adds a sale price to a product and marks the product changed, so tills pick it up.
func CreatePromotion(ctx context.Context, db db.DBTX, sku string, pr *Promotion) error {
	var productID, price int64
	err := db.QueryRow(ctx, "SELECT id, unit_price_kobo FROM products WHERE sku = $1 FOR UPDATE", sku).Scan(&productID, &price)
	if err != nil {
		return err
	}
	if !pr.EndsAt.After(time.Now()) {
		return ErrPromoInPast
	}
	if pr.Kind == PromoAmount && pr.Value >= price {
		return ErrPromoTooBig
	}

	var overlaps bool
	err = db.QueryRow(ctx, `
		SELECT  EXISTS (
		            SELECT  1
		            FROM    product_promotions
		            WHERE   product_id      = $1
		                AND cancelled_at    IS NULL
		                AND starts_at       < $3
		                AND ends_at         > $2
		        )`,
		productID,
		pr.StartsAt,
		pr.EndsAt,
	).Scan(&overlaps)
	if err != nil {
		return err
	}
	if overlaps {
		return ErrPromoOverlap
	}

	err = db.QueryRow(ctx, `
		INSERT INTO product_promotions (product_id, kind, value, starts_at, ends_at)
		VALUES      ($1, $2, $3, $4, $5)
		RETURNING   id`,
		productID,
		pr.Kind,
		pr.Value,
		pr.StartsAt,
		pr.EndsAt,
	).Scan(&pr.ID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "UPDATE products SET updated_at = now() WHERE id = $1", productID)
	return err
}

// CancelPromotion ends a product's sale price now and marks the product changed, so tills drop it.
func CancelPromotion(ctx context.Context, db db.DBTX, sku string, promoID int64) error {
	var productID int64
	err := db.QueryRow(ctx, `
		UPDATE      product_promotions pr
		SET         cancelled_at    = now()
		FROM        products p
		WHERE       pr.id           = $2
		    AND     pr.product_id   = p.id
		    AND     p.sku           = $1
		    AND     pr.cancelled_at IS NULL
		RETURNING   p.id`,
		sku,
		promoID,
	).Scan(&productID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "UPDATE products SET updated_at = now() WHERE id = $1", productID)
	return err
}
