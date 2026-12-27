package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/pricing"
)

// ErrCostAlreadySet is returned when the owner enters a cost for a line that already has one.
var ErrCostAlreadySet = errors.New("this line already has a cost")

// ErrItemResolved is returned when an unknown item was already added or dismissed.
var ErrItemResolved = errors.New("this item was already dealt with")

// ErrUnitMismatch is returned when an unknown item is linked to a product counted another way.
var ErrUnitMismatch = errors.New("the item and the product are counted differently: one by weight, one by unit")

// ErrReviewIncomplete is returned when a delivery is confirmed with costs or unknown items still open.
var ErrReviewIncomplete = errors.New("enter every cost and deal with every unknown item first")

// ReceivingLine is an order line as staff see it: what to expect, with no cost.
type ReceivingLine struct {
	ID               int64            `json:"id"`
	SKU              string           `json:"sku"`
	Name             string           `json:"name"`
	UnitType         pricing.UnitType `json:"unit_type"`
	PackName         *string          `json:"pack_name"`
	PackQuantity     int64            `json:"pack_quantity"`
	QuantityOrdered  int64            `json:"quantity_ordered"`
	QuantityReceived int64            `json:"quantity_received"`
}

// ReceivingOrder is an order waiting for its delivery, as staff see it.
type ReceivingOrder struct {
	ID        uuid.UUID  `json:"id"`
	Supplier  string     `json:"supplier"`
	Reference *string    `json:"reference"`
	Status    string     `json:"status"`
	OrderedAt *time.Time `json:"ordered_at"`
	// IsTrip is a shopping trip: counted once, and the count closes it.
	IsTrip bool            `json:"is_trip"`
	Lines  []ReceivingLine `json:"lines"`
}

// SupplierName is a supplier as staff pick it.
type SupplierName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ReceivingProduct is a product staff can receive, with the packs it comes in.
type ReceivingProduct struct {
	SKU         string           `json:"sku"`
	Name        string           `json:"name"`
	UnitType    pricing.UnitType `json:"unit_type"`
	PackSizes   []PackSize       `json:"pack_sizes"`
	MatchedPack *string          `json:"matched_pack"`
	// QuantityOnHand is what the system shows in stock, for a staff stock count.
	QuantityOnHand int64 `json:"quantity_on_hand"`
}

// UnknownItem is something delivered that is not in the system yet. It moves no stock until the owner links it.
type UnknownItem struct {
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	Barcode    *string          `json:"barcode"`
	UnitType   pricing.UnitType `json:"unit_type"`
	Quantity   int64            `json:"quantity"`
	ExpiryDate *time.Time       `json:"expiry_date"`
	Note       *string          `json:"note"`
	Status     string           `json:"status"`
}

// UnplannedLine is a product in a delivery that came with no order, in packs, items or grams.
type UnplannedLine struct {
	SKU         string
	PackName    *string
	Quantity    int64
	BatchNumber *string
	ExpiryDate  *time.Time
}

// LineCost is the cost the owner enters for one line.
type LineCost struct {
	LineID       int64
	UnitCostKobo int64
}

// DeliveryToCheck is a delivery flagged for the owner, with who received it and its unknown items.
type DeliveryToCheck struct {
	PurchaseOrder
	ReceivedBy   string  `json:"received_by"`
	OverReceived []int64 `json:"over_received_line_ids"`
	// ShortLineIDs are trip lines counted at less than expected.
	ShortLineIDs []int64       `json:"short_line_ids"`
	UnknownItems []UnknownItem `json:"unknown_items"`
}

// ListOpenOrders lists orders sent to vendors, and shopping trips ready to receive, not fully received yet,
// oldest first, without costs.
func ListOpenOrders(ctx context.Context, db db.DBTX) ([]ReceivingOrder, error) {
	rows, err := db.Query(ctx, `
		SELECT      po.id, COALESCE(s.name, 'Shopping trip'), po.reference, po.status, po.ordered_at, po.is_trip,
		            l.id, p.sku, p.name, p.unit_type, ps.name, l.pack_quantity,
		            l.quantity_ordered, l.quantity_received
		FROM        purchase_orders po
		LEFT JOIN   suppliers s
		    ON      s.id                    = po.supplier_id
		INNER JOIN  purchase_order_lines l
		    ON      l.purchase_order_id     = po.id
		INNER JOIN  products p
		    ON      p.id                    = l.product_id
		LEFT JOIN   pack_sizes ps
		    ON      ps.id                   = l.pack_size_id
		WHERE       po.status               IN ('ordered', 'part_received')
		ORDER BY    po.ordered_at, po.id, l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []ReceivingOrder{}
	for rows.Next() {
		var o ReceivingOrder
		var l ReceivingLine
		err := rows.Scan(&o.ID, &o.Supplier, &o.Reference, &o.Status, &o.OrderedAt, &o.IsTrip,
			&l.ID, &l.SKU, &l.Name, &l.UnitType, &l.PackName, &l.PackQuantity, &l.QuantityOrdered, &l.QuantityReceived)
		if err != nil {
			return nil, err
		}
		if n := len(orders); n == 0 || orders[n-1].ID != o.ID {
			orders = append(orders, o)
		}
		last := &orders[len(orders)-1]
		last.Lines = append(last.Lines, l)
	}
	return orders, rows.Err()
}

// ListSupplierNames lists active suppliers by name.
func ListSupplierNames(ctx context.Context, db db.DBTX) ([]SupplierName, error) {
	rows, err := db.Query(ctx, "SELECT id, name FROM suppliers WHERE is_active ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := []SupplierName{}
	for rows.Next() {
		var s SupplierName
		if err := rows.Scan(&s.ID, &s.Name); err != nil {
			return nil, err
		}
		names = append(names, s)
	}
	return names, rows.Err()
}

// likeEscaper stops typed % and _ from acting as LIKE wildcards.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// SearchProducts finds active products by barcode (gtin set) or by text anywhere in the name or SKU, at most 20.
// Names that start with the text come first, then names with a word that starts with it.
func SearchProducts(ctx context.Context, db db.DBTX, text, gtin string) ([]ReceivingProduct, error) {
	rows, err := db.Query(ctx, `
		SELECT      p.id, p.sku, p.name, p.unit_type, matched.name, COALESCE(sl.quantity, 0)
		FROM        products p
		LEFT JOIN   stock_levels sl
		    ON      sl.product_id   = p.id
		LEFT JOIN   LATERAL (
		                SELECT      ps.name
		                FROM        product_barcodes b
		                LEFT JOIN   pack_sizes ps
		                    ON      ps.id       = b.pack_size_id
		                WHERE       b.product_id = p.id
		                    AND     b.gtin       = $2
		                LIMIT       1
		            ) matched
		    ON      TRUE
		WHERE       p.is_active
		    AND     (
		                ($2 <> '' AND EXISTS (SELECT 1 FROM product_barcodes b WHERE b.product_id = p.id AND b.gtin = $2))
		                OR ($2 = '' AND (p.name ILIKE '%' || $1 || '%' OR p.sku ILIKE '%' || $1 || '%'))
		            )
		ORDER BY    CASE
		                WHEN p.name ILIKE $1 || '%' THEN 0
		                WHEN p.name ILIKE '% ' || $1 || '%' THEN 1
		                ELSE 2
		            END,
		            p.name
		LIMIT       20`,
		likeEscaper.Replace(text),
		gtin,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	products := []ReceivingProduct{}
	for rows.Next() {
		var id int64
		var p ReceivingProduct
		if err := rows.Scan(&id, &p.SKU, &p.Name, &p.UnitType, &p.MatchedPack, &p.QuantityOnHand); err != nil {
			return nil, err
		}
		p.PackSizes = []PackSize{}
		ids = append(ids, id)
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, id := range ids {
		packs, err := packSizesFor(ctx, db, id)
		if err != nil {
			return nil, err
		}
		products[i].PackSizes = packs
	}
	return products, nil
}

func packSizesFor(ctx context.Context, db db.DBTX, productID int64) ([]PackSize, error) {
	p := Product{ID: productID}
	if err := p.loadChildren(ctx, db); err != nil {
		return nil, err
	}
	return p.PackSizes, nil
}

// AddUnknownItems saves items that are not in the system yet and flags the delivery for the owner.
func (po *PurchaseOrder) AddUnknownItems(ctx context.Context, db db.DBTX, staffID *uuid.UUID, items []UnknownItem) error {
	if len(items) == 0 {
		return nil
	}
	for _, it := range items {
		_, err := db.Exec(ctx, `
			INSERT INTO unknown_delivery_items
			            (purchase_order_id, name, barcode, unit_type, quantity, expiry_date, note, staff_id)
			VALUES      ($1, $2, $3, $4, $5, $6, $7, $8)`,
			po.ID,
			it.Name,
			it.Barcode,
			it.UnitType,
			it.Quantity,
			it.ExpiryDate,
			it.Note,
			staffID,
		)
		if err != nil {
			return err
		}
	}
	return po.flagForReview(ctx, db)
}

// CreateUnplannedDelivery books a delivery that had no order. The idempotency key is the delivery's ID,
// so a resend changes nothing and reports false. Lines go into stock now; their costs wait for the owner.
func (po *PurchaseOrder) CreateUnplannedDelivery(ctx context.Context, db db.DBTX, staffID *uuid.UUID, lines []UnplannedLine, unknown []UnknownItem) (bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO purchase_orders
		            (id, supplier_id, reference, status, unplanned, needs_review, created_by_staff_id, ordered_at, received_at)
		VALUES      ($1, $2, $3, 'received', TRUE, TRUE, $4, now(), now())
		ON CONFLICT (id) DO NOTHING
		RETURNING   id`,
		po.ID,
		po.SupplierID,
		po.Reference,
		staffID,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	newLines := make([]NewOrderLine, len(lines))
	for i, l := range lines {
		newLines[i] = NewOrderLine{SKU: l.SKU, PackName: l.PackName, QuantityOrdered: l.Quantity}
	}
	ids, err := po.insertLines(ctx, db, newLines)
	if err != nil {
		return false, err
	}
	for i, l := range lines {
		line, err := po.lockLine(ctx, db, ids[i])
		if err != nil {
			return false, err
		}
		q := LineQuantity{LineID: line.ID, Quantity: l.Quantity, BatchNumber: l.BatchNumber, ExpiryDate: l.ExpiryDate}
		if err := po.bookLine(ctx, db, line, q, staffID); err != nil {
			return false, err
		}
	}
	return true, po.AddUnknownItems(ctx, db, staffID, unknown)
}

// ListDeliveriesToCheck loads every delivery flagged for the owner, oldest first.
func ListDeliveriesToCheck(ctx context.Context, db db.DBTX) ([]DeliveryToCheck, error) {
	rows, err := db.Query(ctx, `
		SELECT      po.id,
		            COALESCE(
		                creator.name,
		                (
		                    SELECT      s.name
		                    FROM        purchase_order_events e
		                    INNER JOIN  staff s
		                        ON      s.id    = e.staff_id
		                    WHERE       e.purchase_order_id = po.id
		                    ORDER BY    e.created_at DESC
		                    LIMIT       1
		                ),
		                'Owner'
		            )
		FROM        purchase_orders po
		LEFT JOIN   staff creator
		    ON      creator.id      = po.created_by_staff_id
		WHERE       po.needs_review
		ORDER BY    po.created_at`)
	if err != nil {
		return nil, err
	}
	var deliveries []DeliveryToCheck
	for rows.Next() {
		var d DeliveryToCheck
		if err := rows.Scan(&d.ID, &d.ReceivedBy); err != nil {
			rows.Close()
			return nil, err
		}
		deliveries = append(deliveries, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range deliveries {
		d := &deliveries[i]
		if err := d.GetPurchaseOrder(ctx, db); err != nil {
			return nil, err
		}
		d.OverReceived = []int64{}
		d.ShortLineIDs = []int64{}
		if !d.Unplanned {
			for _, l := range d.Lines {
				switch {
				case l.QuantityReceived > l.QuantityOrdered:
					d.OverReceived = append(d.OverReceived, l.ID)
				case d.IsTrip && l.QuantityReceived < l.QuantityOrdered:
					d.ShortLineIDs = append(d.ShortLineIDs, l.ID)
				}
			}
		}
		if d.UnknownItems, err = d.listUnknownItems(ctx, db); err != nil {
			return nil, err
		}
	}
	if deliveries == nil {
		deliveries = []DeliveryToCheck{}
	}
	return deliveries, nil
}

func (po *PurchaseOrder) listUnknownItems(ctx context.Context, db db.DBTX) ([]UnknownItem, error) {
	rows, err := db.Query(ctx, `
		SELECT      id, name, barcode, unit_type, quantity, expiry_date, note, status
		FROM        unknown_delivery_items
		WHERE       purchase_order_id = $1
		ORDER BY    id`,
		po.ID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []UnknownItem{}
	for rows.Next() {
		var it UnknownItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Barcode, &it.UnitType, &it.Quantity, &it.ExpiryDate, &it.Note, &it.Status); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// SetLineCosts enters the cost of lines that had none and folds each into the product's average cost.
func (po *PurchaseOrder) SetLineCosts(ctx context.Context, db db.DBTX, costs []LineCost) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	for _, lc := range costs {
		line, err := po.lockLine(ctx, db, lc.LineID)
		if err != nil {
			return err
		}
		if line.UnitCostKobo != nil {
			return ErrCostAlreadySet
		}
		_, err = db.Exec(ctx, "UPDATE purchase_order_lines SET unit_cost_kobo = $2 WHERE id = $1", line.ID, lc.UnitCostKobo)
		if err != nil {
			return err
		}
		if line.QuantityReceived == 0 {
			continue
		}
		line.UnitCostKobo = &lc.UnitCostKobo
		baseQuantity := line.QuantityReceived * line.PackQuantity
		if err := applyLateCost(ctx, db, line.ProductID, line.UnitType, baseQuantity, line.value(line.QuantityReceived)); err != nil {
			return err
		}
	}
	return nil
}

// applyLateCost folds a delivery that is already in stock into the average cost, now that its cost is known.
// The rest of the stock on hand keeps the average it had.
func applyLateCost(ctx context.Context, db db.DBTX, productID int64, unitType pricing.UnitType, baseQuantity, receivedValue int64) error {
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
		return err
	}

	newAverage := roundDiv(receivedValue*perUnit, baseQuantity)
	if others := onHand - baseQuantity; averageCost != nil && others > 0 {
		newAverage = roundDiv(*averageCost*others+receivedValue*perUnit, others+baseQuantity)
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
	return err
}

// ResolveUnknownItem links an unknown item to a product and puts it into stock, or dismisses it when sku is nil.
func (po *PurchaseOrder) ResolveUnknownItem(ctx context.Context, db db.DBTX, itemID int64, sku *string) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	var it UnknownItem
	err := db.QueryRow(ctx, `
		SELECT      id, unit_type, quantity, expiry_date, status
		FROM        unknown_delivery_items
		WHERE       id                  = $1
		    AND     purchase_order_id   = $2
		FOR UPDATE`,
		itemID,
		po.ID,
	).Scan(&it.ID, &it.UnitType, &it.Quantity, &it.ExpiryDate, &it.Status)
	if err != nil {
		return err
	}
	if it.Status != "pending" {
		return ErrItemResolved
	}
	if sku == nil {
		_, err := db.Exec(ctx, "UPDATE unknown_delivery_items SET status = 'dismissed', resolved_at = now() WHERE id = $1", it.ID)
		return err
	}

	var productID int64
	var unitType pricing.UnitType
	err = db.QueryRow(ctx, "SELECT id, unit_type FROM products WHERE sku = $1", *sku).Scan(&productID, &unitType)
	if errors.Is(err, pgx.ErrNoRows) {
		return &UnknownProductError{SKU: *sku}
	}
	if err != nil {
		return err
	}
	if unitType != it.UnitType {
		return ErrUnitMismatch
	}

	var lineID int64
	err = db.QueryRow(ctx, `
		INSERT INTO purchase_order_lines
		            (purchase_order_id, product_id, pack_quantity, quantity_ordered)
		VALUES      ($1, $2, 1, $3)
		RETURNING   id`,
		po.ID,
		productID,
		it.Quantity,
	).Scan(&lineID)
	if err != nil {
		return err
	}
	line, err := po.lockLine(ctx, db, lineID)
	if err != nil {
		return err
	}
	// the stock change belongs to whoever received the item
	var receivedBy *uuid.UUID
	if err := db.QueryRow(ctx, "SELECT staff_id FROM unknown_delivery_items WHERE id = $1", it.ID).Scan(&receivedBy); err != nil {
		return err
	}
	if err := po.bookLine(ctx, db, line, LineQuantity{LineID: lineID, Quantity: it.Quantity, ExpiryDate: it.ExpiryDate}, receivedBy); err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE  unknown_delivery_items
		SET     status                  = 'added',
		        purchase_order_line_id  = $2,
		        resolved_at             = now()
		WHERE   id                      = $1`,
		it.ID,
		lineID,
	)
	return err
}

// ConfirmReview clears the delivery's flag once every line has a cost and every unknown item is dealt with.
func (po *PurchaseOrder) ConfirmReview(ctx context.Context, db db.DBTX) error {
	if err := po.lockStatus(ctx, db); err != nil {
		return err
	}
	var open int
	err := db.QueryRow(ctx, `
		SELECT  (SELECT COUNT(*) FROM purchase_order_lines WHERE purchase_order_id = $1 AND unit_cost_kobo IS NULL AND quantity_received > 0)
		      + (SELECT COUNT(*) FROM unknown_delivery_items WHERE purchase_order_id = $1 AND status = 'pending')`,
		po.ID,
	).Scan(&open)
	if err != nil {
		return err
	}
	if open > 0 {
		return ErrReviewIncomplete
	}
	_, err = db.Exec(ctx, "UPDATE purchase_orders SET needs_review = FALSE, reviewed_at = now() WHERE id = $1", po.ID)
	return err
}
