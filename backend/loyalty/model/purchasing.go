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

// ErrOrderNotEditable is returned when lines are changed on an order that has left draft.
var ErrOrderNotEditable = errors.New("only draft orders can be changed")

// ErrOrderNotReceivable is returned when stock is received against a draft or finished order.
var ErrOrderNotReceivable = errors.New("order is not open for receiving")

// ErrOverReceipt is returned when more is received than is still outstanding on a line.
var ErrOverReceipt = errors.New("more received than is outstanding")

// ErrOverReturn is returned when more is returned than was received on a line.
var ErrOverReturn = errors.New("more returned than was received")

// ErrOrderNotCancellable is returned when an order that has started arriving, or has arrived, is cancelled.
var ErrOrderNotCancellable = errors.New("part of this order has arrived, so it can't be cancelled")

// ErrUnknownLine is returned when a line ID does not belong to the order.
var ErrUnknownLine = errors.New("line does not belong to this order")

// Supplier is a company the store buys stock from.
type Supplier struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	PhoneNumber  *string   `json:"phone_number"`
	Email        *string   `json:"email"`
	LeadTimeDays int       `json:"lead_time_days"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	// AverageRating is the mean of the owner's inbound ratings, nil before the first one.
	AverageRating *float64 `json:"average_rating"`
	RatingCount   int      `json:"rating_count"`
}

// PurchaseOrderLine is one product on a purchase order, counted in packs or loose units.
type PurchaseOrderLine struct {
	ID               int64            `json:"id"`
	ProductID        int64            `json:"-"`
	SKU              string           `json:"sku"`
	Name             string           `json:"name"`
	UnitType         pricing.UnitType `json:"unit_type"`
	PackName         *string          `json:"pack_name"`
	PackQuantity     int64            `json:"pack_quantity"`
	QuantityOrdered  int64            `json:"quantity_ordered"`
	UnitCostKobo     *int64           `json:"unit_cost_kobo"`
	QuantityReceived int64            `json:"quantity_received"`
	// Trip lines only: the seller, what was planned, what was paid for the whole line, and when it was ticked off.
	SupplierID       *int64     `json:"supplier_id"`
	Seller           *string    `json:"seller"`
	PlannedQuantity  *int64     `json:"planned_quantity"`
	PaidKobo         *int64     `json:"paid_kobo"`
	BoughtAt         *time.Time `json:"bought_at"`
	NotFound         bool       `json:"not_found"`
	QuantityReturned int64      `json:"quantity_returned"`
	// Loose is true when the line is not in packs, so a weighed line counts grams.
	Loose bool `json:"-"`
}

// PurchaseOrder is an order to a supplier and what has arrived against it.
type PurchaseOrder struct {
	ID uuid.UUID `json:"id"`
	// SupplierID is nil for a delivery with no order and no supplier, such as stock bought at a market.
	SupplierID *int64  `json:"supplier_id"`
	Supplier   string  `json:"supplier"`
	Status     string  `json:"status"`
	Reference  *string `json:"reference"`
	Unplanned  bool    `json:"unplanned"`
	// IsTrip is a shopping trip: a list bought at the market from any number of sellers.
	IsTrip      bool                `json:"is_trip"`
	NeedsReview bool                `json:"needs_review"`
	CreatedAt   time.Time           `json:"created_at"`
	OrderedAt   *time.Time          `json:"ordered_at"`
	ReceivedAt  *time.Time          `json:"received_at"`
	Lines       []PurchaseOrderLine `json:"lines"`
	Receipts    []Receipt           `json:"receipts"`
	Notes       *string             `json:"notes"`
	// Vendor is how to reach the supplier and how they have done, loaded with the order.
	Vendor *Vendor `json:"vendor"`
	// Feedback is the owner's rating of the vendor for this inbound, if given.
	Feedback *Feedback `json:"feedback"`
	// Sellers are a trip's vendors, named per item.
	Sellers []TripSeller `json:"sellers,omitempty"`
}

// Receipt is one time stock arrived against an order, and who booked it.
type Receipt struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
}

// receiptsSQL lists who booked stock in for order $1 and when: each receipt, or for a delivery with no order,
// whoever recorded it. The owner shows as "Owner".
const receiptsSQL = `
	SELECT      COALESCE(st.name, 'Owner'), e.created_at
	FROM        purchase_order_events e
	LEFT JOIN   staff st
	    ON      st.id               = e.staff_id
	WHERE       e.purchase_order_id = $1
	    AND     e.kind              = 'receipt'
	UNION ALL
	SELECT      COALESCE(st.name, 'Owner'), po.received_at
	FROM        purchase_orders po
	LEFT JOIN   staff st
	    ON      st.id               = po.created_by_staff_id
	WHERE       po.id               = $1
	    AND     po.unplanned
	    AND     po.received_at      IS NOT NULL
	ORDER BY    2`

// NewOrderLine is a line to put on an order, before it is resolved to product IDs.
type NewOrderLine struct {
	SKU             string
	PackName        *string
	QuantityOrdered int64
	// UnitCostKobo is nil when the cost is not known yet.
	UnitCostKobo *int64
}

// LineQuantity is a quantity received or returned against one order line.
type LineQuantity struct {
	LineID      int64
	Quantity    int64
	Reason      *string
	BatchNumber *string
	ExpiryDate  *time.Time
}

// CreateSupplier saves a new supplier.
func (s *Supplier) CreateSupplier(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, `
		INSERT INTO suppliers (name, phone_number, email, lead_time_days)
		VALUES      ($1, $2, $3, $4)
		RETURNING   id, is_active, created_at`,
		s.Name,
		s.PhoneNumber,
		s.Email,
		s.LeadTimeDays,
	).Scan(&s.ID, &s.IsActive, &s.CreatedAt)
}

// GetSuppliers lists suppliers by name, with their average rating.
func (s *Supplier) GetSuppliers(ctx context.Context, db db.DBTX) ([]Supplier, error) {
	rows, err := db.Query(ctx, `
		SELECT      s.id, s.name, s.phone_number, s.email, s.lead_time_days, s.is_active, s.created_at,
		            ROUND(AVG(f.rating), 1)::float8, COUNT(f.rating)
		FROM        suppliers s
		LEFT JOIN   supplier_feedback f
		    ON      f.supplier_id   = s.id
		GROUP BY    s.id
		ORDER BY    s.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	suppliers := []Supplier{}
	for rows.Next() {
		var sup Supplier
		if err := rows.Scan(&sup.ID, &sup.Name, &sup.PhoneNumber, &sup.Email, &sup.LeadTimeDays, &sup.IsActive, &sup.CreatedAt, &sup.AverageRating, &sup.RatingCount); err != nil {
			return nil, err
		}
		suppliers = append(suppliers, sup)
	}
	return suppliers, rows.Err()
}

// CreatePurchaseOrder saves a draft order with its lines.
func (po *PurchaseOrder) CreatePurchaseOrder(ctx context.Context, db db.DBTX, lines []NewOrderLine) error {
	err := db.QueryRow(ctx, `
		INSERT INTO purchase_orders (supplier_id, reference, notes, is_trip)
		VALUES      ($1, $2, $3, $4)
		RETURNING   id`,
		po.SupplierID,
		po.Reference,
		po.Notes,
		po.IsTrip,
	).Scan(&po.ID)
	if err != nil {
		return err
	}
	if _, err = po.insertLines(ctx, db, lines); err != nil || !po.IsTrip {
		return err
	}
	// a shopping list only plans amounts; costs come when items are bought
	_, err = db.Exec(ctx, "UPDATE purchase_order_lines SET planned_quantity = quantity_ordered, unit_cost_kobo = NULL WHERE purchase_order_id = $1", po.ID)
	return err
}

// ReplaceLines swaps every line on a draft order.
func (po *PurchaseOrder) ReplaceLines(ctx context.Context, db db.DBTX, lines []NewOrderLine) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	if po.Status != "draft" {
		return ErrOrderNotEditable
	}
	if po.IsTrip {
		return ErrTripLines
	}
	if _, err := db.Exec(ctx, "DELETE FROM purchase_order_lines WHERE purchase_order_id = $1", po.ID); err != nil {
		return err
	}
	_, err := po.insertLines(ctx, db, lines)
	return err
}

// MarkOrdered moves a draft order to ordered: sent to the vendor, or for a trip, ready to receive. A trip drops
// the items marked not found; items not ticked off are expected at the amount planned, with no cost yet.
func (po *PurchaseOrder) MarkOrdered(ctx context.Context, db db.DBTX) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	if po.Status != "draft" {
		return ErrOrderNotEditable
	}
	if po.IsTrip {
		var left int
		err := db.QueryRow(ctx, `
			WITH dropped AS (
			    DELETE FROM purchase_order_lines
			    WHERE       purchase_order_id   = $1
			        AND     not_found
			)
			SELECT  COUNT(*)
			FROM    purchase_order_lines
			WHERE   purchase_order_id   = $1
			    AND NOT not_found`,
			po.ID,
		).Scan(&left)
		if err != nil {
			return err
		}
		if left == 0 {
			return ErrEmptyTrip
		}
	}
	_, err := db.Exec(ctx, `
		UPDATE  purchase_orders
		SET     status      = 'ordered',
		        ordered_at  = now()
		WHERE   id          = $1`,
		po.ID,
	)
	return err
}

// insertLines adds lines to the order and returns their IDs in the same order.
func (po *PurchaseOrder) insertLines(ctx context.Context, db db.DBTX, lines []NewOrderLine) ([]int64, error) {
	ids := make([]int64, len(lines))
	for i, l := range lines {
		err := db.QueryRow(ctx, `
			INSERT INTO purchase_order_lines
			            (purchase_order_id, product_id, pack_size_id, pack_quantity, quantity_ordered, unit_cost_kobo)
			SELECT      $1, p.id, ps.id, COALESCE(ps.quantity_or_grams, 1), $4, $5
			FROM        products p
			LEFT JOIN   pack_sizes ps
			    ON      ps.product_id   = p.id
			    AND     ps.name         = $3
			WHERE       p.sku           = $2
			    AND     ($3::text IS NULL OR ps.id IS NOT NULL)
			RETURNING   id`,
			po.ID,
			l.SKU,
			l.PackName,
			l.QuantityOrdered,
			l.UnitCostKobo,
		).Scan(&ids[i])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &UnknownProductError{SKU: l.SKU, PackName: l.PackName}
		}
		if err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// UnknownProductError names an order line whose SKU or pack size does not exist.
type UnknownProductError struct {
	SKU      string
	PackName *string
}

func (e *UnknownProductError) Error() string {
	if e.PackName != nil {
		return "unknown pack " + *e.PackName + " for " + e.SKU
	}
	return "unknown sku " + e.SKU
}

func (po *PurchaseOrder) lockStatus(ctx context.Context, db db.DBTX) error {
	return db.QueryRow(ctx, "SELECT status, is_trip FROM purchase_orders WHERE id = $1 FOR UPDATE", po.ID).Scan(&po.Status, &po.IsTrip)
}

// GetPurchaseOrder loads an order with its supplier name and lines.
func (po *PurchaseOrder) GetPurchaseOrder(ctx context.Context, db db.DBTX) error {
	err := db.QueryRow(ctx, `
		SELECT      po.supplier_id, COALESCE(s.name, ''), po.status, po.reference, po.unplanned, po.needs_review,
		            po.created_at, po.ordered_at, po.received_at, po.notes, po.is_trip
		FROM        purchase_orders po
		LEFT JOIN   suppliers s
		    ON      s.id    = po.supplier_id
		WHERE       po.id   = $1`,
		po.ID,
	).Scan(&po.SupplierID, &po.Supplier, &po.Status, &po.Reference, &po.Unplanned, &po.NeedsReview, &po.CreatedAt, &po.OrderedAt, &po.ReceivedAt, &po.Notes, &po.IsTrip)
	if err != nil {
		return err
	}

	rows, err := db.Query(ctx, `
		SELECT      l.id, l.product_id, p.sku, p.name, p.unit_type, ps.name, l.pack_quantity,
		            l.quantity_ordered, l.unit_cost_kobo, l.quantity_received, l.quantity_returned,
		            l.pack_size_id IS NULL,
		            l.supplier_id, sl.name, l.planned_quantity, l.paid_kobo, l.bought_at, l.not_found
		FROM        purchase_order_lines l
		INNER JOIN  products p
		    ON      p.id    = l.product_id
		LEFT JOIN   pack_sizes ps
		    ON      ps.id   = l.pack_size_id
		LEFT JOIN   suppliers sl
		    ON      sl.id   = l.supplier_id
		WHERE       l.purchase_order_id = $1
		ORDER BY    l.id`,
		po.ID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	po.Lines = []PurchaseOrderLine{}
	for rows.Next() {
		var l PurchaseOrderLine
		err := rows.Scan(&l.ID, &l.ProductID, &l.SKU, &l.Name, &l.UnitType, &l.PackName, &l.PackQuantity,
			&l.QuantityOrdered, &l.UnitCostKobo, &l.QuantityReceived, &l.QuantityReturned, &l.Loose,
			&l.SupplierID, &l.Seller, &l.PlannedQuantity, &l.PaidKobo, &l.BoughtAt, &l.NotFound)
		if err != nil {
			return err
		}
		po.Lines = append(po.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := po.loadReceipts(ctx, db); err != nil {
		return err
	}
	return po.loadVendor(ctx, db)
}

func (po *PurchaseOrder) loadReceipts(ctx context.Context, db db.DBTX) error {
	rows, err := db.Query(ctx, receiptsSQL, po.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	po.Receipts = []Receipt{}
	for rows.Next() {
		var r Receipt
		if err := rows.Scan(&r.By, &r.At); err != nil {
			return err
		}
		po.Receipts = append(po.Receipts, r)
	}
	return rows.Err()
}

// ClaimEvent records a receipt or return key and reports false when it was already used.
// staffID is who did it, or nil for the owner.
func (po *PurchaseOrder) ClaimEvent(ctx context.Context, db db.DBTX, key uuid.UUID, kind string, staffID *uuid.UUID) (bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO purchase_order_events (idempotency_key, purchase_order_id, kind, staff_id)
		VALUES      ($1, $2, $3, $4)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING   id`,
		key,
		po.ID,
		kind,
		staffID,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Receive adds delivered stock, updates each product's average cost and the order status.
// With allowOver, more than is outstanding is accepted and the order is flagged for the owner to check;
// otherwise it is ErrOverReceipt. It reports whether any line went over.
// staffID is who received it, or nil for the owner.
func (po *PurchaseOrder) Receive(ctx context.Context, db db.DBTX, quantities []LineQuantity, allowOver bool, staffID *uuid.UUID) (bool, error) {
	if err := po.lockStatus(ctx, db); err != nil {
		return false, err
	}
	if po.Status != "ordered" && po.Status != "part_received" {
		return false, ErrOrderNotReceivable
	}
	// a trip is counted once, and the count is what came back, so more than expected is allowed and flagged
	allowOver = allowOver || po.IsTrip

	over := false
	for _, q := range quantities {
		line, err := po.lockLine(ctx, db, q.LineID)
		if err != nil {
			return false, err
		}
		if q.Quantity > line.QuantityOrdered-line.QuantityReceived {
			if !allowOver {
				return false, ErrOverReceipt
			}
			over = true
		}
		if err := po.bookLine(ctx, db, line, q, staffID); err != nil {
			return false, err
		}
	}
	if over {
		if err := po.flagForReview(ctx, db); err != nil {
			return false, err
		}
	}
	if po.IsTrip {
		return over, po.closeTrip(ctx, db)
	}
	return over, po.updateReceivedStatus(ctx, db)
}

// closeTrip marks a counted trip received, since nothing more will arrive for it, and flags it for the owner
// when the count differs from what was expected on any item or an item still has no cost.
func (po *PurchaseOrder) closeTrip(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		UPDATE  purchase_orders po
		SET     status          = 'received',
		        received_at     = now(),
		        needs_review    = po.needs_review OR o.differs,
		        reviewed_at     = CASE WHEN po.needs_review OR o.differs THEN NULL ELSE po.reviewed_at END
		FROM    (
		            SELECT  COALESCE(bool_or(quantity_received <> quantity_ordered OR unit_cost_kobo IS NULL), FALSE) AS differs
		            FROM    purchase_order_lines
		            WHERE   purchase_order_id = $1
		        ) o
		WHERE   po.id = $1`,
		po.ID,
	)
	return err
}

// bookLine puts a received quantity into stock as a movement and a batch. A line with no cost yet
// leaves the average cost alone until the owner enters it.
func (po *PurchaseOrder) bookLine(ctx context.Context, db db.DBTX, line PurchaseOrderLine, q LineQuantity, staffID *uuid.UUID) error {
	baseQuantity := q.Quantity * line.PackQuantity
	var movementCost *int64
	var batchCost int64
	if line.UnitCostKobo != nil {
		unitCost, err := applyReceivedCost(ctx, db, line.ProductID, line.UnitType, baseQuantity, line.value(q.Quantity))
		if err != nil {
			return err
		}
		movementCost, batchCost = &unitCost, unitCost
	} else {
		// the batch needs a cost now, so it takes the current average until the real one is entered
		err := db.QueryRow(ctx, "SELECT COALESCE((SELECT average_cost_kobo FROM product_costs WHERE product_id = $1), 0)", line.ProductID).Scan(&batchCost)
		if err != nil {
			return err
		}
	}

	_, err := db.Exec(ctx, `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reference, unit_cost_kobo, staff_id)
		VALUES      ($1, 'received', $2, $3, $4, $5)`,
		line.ProductID,
		baseQuantity,
		po.ID.String(),
		movementCost,
		staffID,
	)
	if err != nil {
		return err
	}
	if err := addBatch(ctx, db, line, q, baseQuantity, batchCost); err != nil {
		return err
	}
	_, err = db.Exec(ctx, "UPDATE purchase_order_lines SET quantity_received = quantity_received + $2 WHERE id = $1", line.ID, q.Quantity)
	return err
}

// value is what a quantity of this line cost. A loose weighed line counts grams at a cost per kilogram.
func (l PurchaseOrderLine) value(quantity int64) int64 {
	if l.UnitCostKobo == nil {
		return 0
	}
	if l.Loose && l.UnitType == pricing.UnitTypeWeightGrams {
		return roundDiv(quantity**l.UnitCostKobo, pricing.GramsPerKg)
	}
	return quantity * *l.UnitCostKobo
}

func (po *PurchaseOrder) flagForReview(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, "UPDATE purchase_orders SET needs_review = TRUE, reviewed_at = NULL WHERE id = $1", po.ID)
	return err
}

func (po *PurchaseOrder) updateReceivedStatus(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, `
		UPDATE  purchase_orders po
		SET     status      = CASE WHEN o.done THEN 'received' ELSE 'part_received' END::purchase_order_status,
		        received_at = CASE WHEN o.done THEN now() END
		FROM    (
		            SELECT  bool_and(quantity_received >= quantity_ordered) AS done
		            FROM    purchase_order_lines
		            WHERE   purchase_order_id = $1
		        ) o
		WHERE   po.id = $1`,
		po.ID,
	)
	return err
}

// ReturnToSupplier takes received stock back out, with the reason on each movement.
func (po *PurchaseOrder) ReturnToSupplier(ctx context.Context, db db.DBTX, quantities []LineQuantity) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	for _, q := range quantities {
		line, err := po.lockLine(ctx, db, q.LineID)
		if err != nil {
			return err
		}
		if q.Quantity > line.QuantityReceived-line.QuantityReturned {
			return ErrOverReturn
		}
		_, err = db.Exec(ctx, `
			INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reference, reason)
			VALUES      ($1, 'returned', $2, $3, $4)`,
			line.ProductID,
			-q.Quantity*line.PackQuantity,
			po.ID.String(),
			q.Reason,
		)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "UPDATE purchase_order_lines SET quantity_returned = quantity_returned + $2 WHERE id = $1", line.ID, q.Quantity)
		if err != nil {
			return err
		}
	}
	return nil
}

func (po *PurchaseOrder) lockLine(ctx context.Context, db db.DBTX, lineID int64) (PurchaseOrderLine, error) {
	var l PurchaseOrderLine
	err := db.QueryRow(ctx, `
		SELECT      l.id, l.product_id, p.unit_type, l.pack_quantity, l.quantity_ordered,
		            l.unit_cost_kobo, l.quantity_received, l.quantity_returned, l.pack_size_id IS NULL
		FROM        purchase_order_lines l
		INNER JOIN  products p
		    ON      p.id                    = l.product_id
		WHERE       l.id                    = $1
		    AND     l.purchase_order_id     = $2
		FOR UPDATE OF l`,
		lineID,
		po.ID,
	).Scan(&l.ID, &l.ProductID, &l.UnitType, &l.PackQuantity, &l.QuantityOrdered, &l.UnitCostKobo, &l.QuantityReceived, &l.QuantityReturned, &l.Loose)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrUnknownLine
	}
	return l, err
}

// applyReceivedCost folds a delivery into the product's weighted average cost and returns
// the delivery's own cost per item, or per kilogram for weighed products.
func applyReceivedCost(ctx context.Context, db db.DBTX, productID int64, unitType pricing.UnitType, baseQuantity, receivedValue int64) (int64, error) {
	perUnit := perPricingUnit(unitType)

	var onHand int64
	var averageCost *int64
	err := db.QueryRow(ctx, `
		SELECT      COALESCE(s.quantity, 0), c.average_cost_kobo
		FROM        products p
		LEFT JOIN   stock_levels s
		    ON      s.product_id    = p.id
		LEFT JOIN   product_costs c
		    ON      c.product_id    = p.id
		WHERE       p.id            = $1
		FOR UPDATE OF p`,
		productID,
	).Scan(&onHand, &averageCost)
	if err != nil {
		return 0, err
	}

	deliveryCost := roundDiv(receivedValue*perUnit, baseQuantity)
	newAverage := deliveryCost
	if averageCost != nil && onHand > 0 {
		newAverage = roundDiv(*averageCost*onHand+receivedValue*perUnit, onHand+baseQuantity)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO product_costs (product_id, average_cost_kobo)
		VALUES      ($1, $2)
		ON CONFLICT (product_id) DO UPDATE
		SET         average_cost_kobo   = EXCLUDED.average_cost_kobo,
		            updated_at          = now()`,
		productID,
		newAverage,
	)
	return deliveryCost, err
}

// roundDiv divides non-negative integers, rounding half up.
func roundDiv(n, d int64) int64 {
	return (n + d/2) / d
}

// Order list groups the owner can pick.
const (
	OrdersDraft     = "draft"
	OrdersOpen      = "open"
	OrdersDone      = "done"
	OrdersCancelled = "cancelled"
)

// CancelOrder cancels a draft, or a sent order before anything arrives. It drops off the receiving screen.
// Cancelling a cancelled order again changes nothing.
func (po *PurchaseOrder) CancelOrder(ctx context.Context, db db.DBTX) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	switch po.Status {
	case "cancelled":
		return nil
	case "draft", "ordered":
	default:
		return ErrOrderNotCancellable
	}
	_, err := db.Exec(ctx, `
		UPDATE  purchase_orders
		SET     status          = 'cancelled',
		        cancelled_at    = now()
		WHERE   id              = $1`,
		po.ID,
	)
	return err
}

// OrderSummary is one supplier order in the owner's list.
type OrderSummary struct {
	ID         uuid.UUID  `json:"id"`
	Supplier   string     `json:"supplier"`
	Reference  *string    `json:"reference"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	OrderedAt  *time.Time `json:"ordered_at"`
	ReceivedAt *time.Time `json:"received_at"`
	IsTrip     bool       `json:"is_trip"`
	// ReceivedBy is who booked in the last delivery against the order, if any arrived.
	ReceivedBy *string `json:"received_by"`
	LineCount  int     `json:"line_count"`
	TotalKobo  int64   `json:"total_cost_kobo"`
}

// ListOrders lists supplier orders, newest first, at most 100: drafts, open (sent and waiting for delivery)
// done (fully received) or cancelled. Deliveries that came with no order are not orders and are left out.
func ListOrders(ctx context.Context, db db.DBTX, group string) ([]OrderSummary, error) {
	rows, err := db.Query(ctx, `
		SELECT      po.id, COALESCE(s.name, 'Shopping trip'), po.reference, po.status, po.created_at, po.ordered_at, po.received_at,
		            po.is_trip,
		            (
		                SELECT      COALESCE(st.name, 'Owner')
		                FROM        purchase_order_events e
		                LEFT JOIN   staff st
		                    ON      st.id               = e.staff_id
		                WHERE       e.purchase_order_id = po.id
		                    AND     e.kind              = 'receipt'
		                ORDER BY    e.created_at DESC
		                LIMIT       1
		            ),
		            COUNT(l.id),
		            COALESCE(SUM(
		                CASE
		                    WHEN l.paid_kobo IS NOT NULL
		                        THEN l.paid_kobo
		                    WHEN l.pack_size_id IS NULL AND p.unit_type = 'weight_grams'
		                        THEN (l.quantity_ordered * l.unit_cost_kobo + 500) / 1000
		                    ELSE l.quantity_ordered * l.unit_cost_kobo
		                END
		            ), 0)
		FROM        purchase_orders po
		LEFT JOIN   suppliers s
		    ON      s.id                    = po.supplier_id
		LEFT JOIN   purchase_order_lines l
		    ON      l.purchase_order_id     = po.id
		LEFT JOIN   products p
		    ON      p.id                    = l.product_id
		WHERE       NOT po.unplanned
		    AND     (
		                ($1 = 'draft' AND po.status = 'draft')
		                OR ($1 = 'open' AND po.status IN ('ordered', 'part_received'))
		                OR ($1 = 'done' AND po.status = 'received')
		                OR ($1 = 'cancelled' AND po.status = 'cancelled')
		            )
		GROUP BY    po.id, s.name
		ORDER BY    po.created_at DESC
		LIMIT       100`,
		group,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []OrderSummary{}
	for rows.Next() {
		var o OrderSummary
		err := rows.Scan(&o.ID, &o.Supplier, &o.Reference, &o.Status, &o.CreatedAt, &o.OrderedAt, &o.ReceivedAt, &o.IsTrip, &o.ReceivedBy, &o.LineCount, &o.TotalKobo)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}
