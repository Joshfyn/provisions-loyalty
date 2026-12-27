package model

import (
	"context"
	"time"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/db"
)

// HoldLifetime is how long a till's holds count without the till sending them again.
const HoldLifetime = 4 * time.Hour

// TillHold is a sale a till has put on hold, with the items it keeps back.
type TillHold struct {
	ID     uuid.UUID
	HeldAt time.Time
	Lines  []TillHoldLine
}

// TillHoldLine is one item a held sale keeps back: items, or grams for weighed products.
type TillHoldLine struct {
	SKU      string
	Quantity int64
}

// ReplaceTillHolds makes holds the till's full set of held sales. Unknown SKUs are skipped, and lines for the
// same item in one sale are added together. It returns how many items are held.
func ReplaceTillHolds(ctx context.Context, db db.DBTX, deviceID uuid.UUID, holds []TillHold) (int64, error) {
	if _, err := db.Exec(ctx, "DELETE FROM till_holds WHERE device_id = $1", deviceID); err != nil {
		return 0, err
	}

	var holdIDs []uuid.UUID
	var heldAts []time.Time
	var skus []string
	var quantities []int64
	for _, h := range holds {
		for _, l := range h.Lines {
			holdIDs = append(holdIDs, h.ID)
			heldAts = append(heldAts, h.HeldAt)
			skus = append(skus, l.SKU)
			quantities = append(quantities, l.Quantity)
		}
	}
	if len(skus) == 0 {
		return 0, nil
	}

	tag, err := db.Exec(ctx, `
		INSERT INTO till_holds (device_id, hold_id, product_id, quantity, held_at)
		SELECT      $1, h.hold_id, p.id, SUM(h.quantity), MIN(h.held_at)
		FROM        UNNEST($2::uuid[], $3::timestamptz[], $4::text[], $5::bigint[]) AS h (hold_id, held_at, sku, quantity)
		INNER JOIN  products p
		    ON      p.sku           = h.sku
		GROUP BY    h.hold_id, p.id`,
		deviceID,
		holdIDs,
		heldAts,
		skus,
		quantities,
	)
	return tag.RowsAffected(), err
}
