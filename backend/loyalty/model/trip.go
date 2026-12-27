package model

import (
	"context"
	"errors"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

// Trip line states, as the owner ticks a shopping list.
const (
	TripToBuy    = "to_buy"
	TripBought   = "bought"
	TripNotFound = "not_found"
)

// ErrTripLines is returned when a shopping list's lines are replaced all at once instead of one at a time.
var ErrTripLines = errors.New("change a shopping list one item at a time")

// ErrEmptyTrip is returned when a shopping list is sent to receiving with nothing on it to receive.
var ErrEmptyTrip = errors.New("nothing on this shopping list was bought")

// ErrNotTrip is returned when trip actions are used on an inbound that is not a shopping list.
var ErrNotTrip = errors.New("this inbound is not a shopping list")

// TripBuy is what was bought for one trip line: the amount (packs, items, or grams when weighed loose),
// what was paid for all of it, and the seller if named.
type TripBuy struct {
	Quantity   int64
	PaidKobo   int64
	SupplierID *int64
}

// lockTrip locks a shopping list that can still change.
func (po *PurchaseOrder) lockTrip(ctx context.Context, db db.DBTX) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	if !po.IsTrip {
		return ErrNotTrip
	}
	if po.Status != "draft" {
		return ErrOrderNotEditable
	}
	return nil
}

// AddTripLine adds an item to a shopping list, planned or already bought. A repeated clientKey adds nothing
// and returns the line it added before, so a phone can resend after a lost reply.
func (po *PurchaseOrder) AddTripLine(ctx context.Context, db db.DBTX, clientKey uuid.UUID, line NewOrderLine, buy *TripBuy) (int64, error) {
	if err := po.lockTrip(ctx, db); err != nil {
		return 0, err
	}
	var id int64
	err := db.QueryRow(ctx, "SELECT id FROM purchase_order_lines WHERE purchase_order_id = $1 AND client_key = $2", po.ID, clientKey).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}

	if buy != nil {
		line.QuantityOrdered = buy.Quantity
	}
	line.UnitCostKobo = nil
	ids, err := po.insertLines(ctx, db, []NewOrderLine{line})
	if err != nil {
		return 0, err
	}
	id = ids[0]
	_, err = db.Exec(ctx, "UPDATE purchase_order_lines SET client_key = $2, planned_quantity = CASE WHEN $3 THEN NULL ELSE quantity_ordered END WHERE id = $1", id, clientKey, buy != nil)
	if err != nil || buy == nil {
		return id, err
	}
	return id, po.setTripLine(ctx, db, id, TripBought, buy)
}

// SetTripLine ticks a shopping list item as bought (with the amount, total paid and seller), marks it not found,
// or puts it back to buy.
func (po *PurchaseOrder) SetTripLine(ctx context.Context, db db.DBTX, lineID int64, state string, buy *TripBuy) error {
	if err := po.lockTrip(ctx, db); err != nil {
		return err
	}
	return po.setTripLine(ctx, db, lineID, state, buy)
}

func (po *PurchaseOrder) setTripLine(ctx context.Context, db db.DBTX, lineID int64, state string, buy *TripBuy) error {
	line, err := po.lockLine(ctx, db, lineID)
	if err != nil {
		return err
	}
	if state == TripBought {
		// the cost per pack, item or kilogram is what was paid over what was bought, rounded half up to the kobo
		paid := buy.PaidKobo
		if line.Loose && line.UnitType == pricing.UnitTypeWeightGrams {
			paid *= pricing.GramsPerKg
		}
		_, err = db.Exec(ctx, `
			UPDATE      purchase_order_lines
			SET         quantity_ordered    = $2,
			            paid_kobo           = $3,
			            unit_cost_kobo      = $4,
			            supplier_id         = $5,
			            bought_at           = now(),
			            not_found           = FALSE
			WHERE       id                  = $1`,
			line.ID,
			buy.Quantity,
			buy.PaidKobo,
			roundDiv(paid, buy.Quantity),
			buy.SupplierID,
		)
		return err
	}

	_, err = db.Exec(ctx, `
		UPDATE      purchase_order_lines
		SET         quantity_ordered    = COALESCE(planned_quantity, quantity_ordered),
		            paid_kobo           = NULL,
		            unit_cost_kobo      = NULL,
		            bought_at           = NULL,
		            not_found           = $2
		WHERE       id                  = $1`,
		line.ID,
		state == TripNotFound,
	)
	return err
}

// RemoveTripLine takes an item off a shopping list.
func (po *PurchaseOrder) RemoveTripLine(ctx context.Context, db db.DBTX, lineID int64) error {
	if err := po.lockTrip(ctx, db); err != nil {
		return err
	}
	tag, err := db.Exec(ctx, "DELETE FROM purchase_order_lines WHERE id = $1 AND purchase_order_id = $2", lineID, po.ID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrUnknownLine
	}
	return err
}
