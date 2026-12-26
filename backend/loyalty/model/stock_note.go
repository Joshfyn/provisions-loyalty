package model

import (
	"context"
	"errors"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
)

// Stock note fixes.
const (
	NoteCounted       = "counted"
	NoteReceivedLater = "received_later"
	NoteDismissed     = "dismissed"
)

// ErrNoteNotOpen is returned when a stock note doesn't exist for the product or is already fixed.
var ErrNoteNotOpen = errors.New("this note is already fixed")

// StockNote is a sale of an item the system showed none of, waiting for the owner to check.
type StockNote struct {
	ID       int64     `json:"id"`
	Quantity int64     `json:"quantity"`
	SoldAt   time.Time `json:"sold_at"`
	Till     *string   `json:"till"`
}

// listOpenNotes loads a product's stock notes that aren't fixed yet, oldest first.
func listOpenNotes(ctx context.Context, db db.DBTX, productID int64) ([]StockNote, error) {
	rows, err := db.Query(ctx, `
		SELECT      n.id, n.quantity, COALESCE(t.occurred_at, n.created_at), d.name
		FROM        stock_notes n
		LEFT JOIN   transactions t
		    ON      t.id            = n.transaction_id
		LEFT JOIN   devices d
		    ON      d.id::text      = t.device_id
		WHERE       n.product_id    = $1
		    AND     n.resolved_at   IS NULL
		ORDER BY    n.id`,
		productID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := []StockNote{}
	for rows.Next() {
		var n StockNote
		if err := rows.Scan(&n.ID, &n.Quantity, &n.SoldAt, &n.Till); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// CountStock sets a product's stock to what was counted, as a "counted" stock change by staffID (nil for the
// owner). A count settles every open stock note for the product. It returns the change, which may be 0.
func CountStock(ctx context.Context, db db.DBTX, sku string, counted int64, reason string, staffID *uuid.UUID) (int64, error) {
	productID, err := lockProduct(ctx, db, sku)
	if err != nil {
		return 0, err
	}
	var onHand int64
	err = db.QueryRow(ctx, "SELECT COALESCE((SELECT quantity FROM stock_levels WHERE product_id = $1), 0)", productID).Scan(&onHand)
	if err != nil {
		return 0, err
	}

	delta := counted - onHand
	if delta != 0 {
		_, err = db.Exec(ctx, `
			INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason, staff_id, unit_cost_kobo)
			SELECT      $1, 'counted', $2, $3, $4,
			            (SELECT average_cost_kobo FROM product_costs WHERE product_id = $1)`,
			productID,
			delta,
			reason,
			staffID,
		)
		if err != nil {
			return 0, err
		}
	}
	_, err = db.Exec(ctx, `
		UPDATE      stock_notes
		SET         resolution  = 'counted',
		            resolved_at = now(),
		            resolved_by = $2
		WHERE       product_id  = $1
		    AND     resolved_at IS NULL`,
		productID,
		staffID,
	)
	return delta, err
}

// ResolveStockNote fixes one note without a count. "received_later" means the goods sold came in a delivery
// received after the sale, so that delivery counted them twice: the amount sold comes off stock, down to 0 at most.
// "dismissed" changes no stock.
func ResolveStockNote(ctx context.Context, db db.DBTX, sku string, noteID int64, resolution string) error {
	productID, err := lockProduct(ctx, db, sku)
	if err != nil {
		return err
	}
	var quantity int64
	err = db.QueryRow(ctx, `
		UPDATE      stock_notes
		SET         resolution  = $3,
		            resolved_at = now()
		WHERE       id          = $2
		    AND     product_id  = $1
		    AND     resolved_at IS NULL
		RETURNING   quantity`,
		productID,
		noteID,
		resolution,
	).Scan(&quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoteNotOpen
	}
	if err != nil || resolution != NoteReceivedLater {
		return err
	}

	_, err = db.Exec(ctx, `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason, unit_cost_kobo)
		SELECT      s.product_id, 'adjusted', -LEAST(s.quantity, $2), 'sold before the delivery was received',
		            (SELECT average_cost_kobo FROM product_costs WHERE product_id = s.product_id)
		FROM        stock_levels s
		WHERE       s.product_id    = $1
		    AND     s.quantity      > 0`,
		productID,
		quantity,
	)
	return err
}

// CountProductsToCheck counts active products with stock notes the owner hasn't fixed yet.
func CountProductsToCheck(ctx context.Context, db db.DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT      COUNT(DISTINCT n.product_id)
		FROM        stock_notes n
		INNER JOIN  products p
		    ON      p.id            = n.product_id
		WHERE       n.resolved_at   IS NULL
		    AND     p.is_active`).Scan(&n)
	return n, err
}
