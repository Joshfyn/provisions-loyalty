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

// ErrSuggestionNotOpen is returned when a suggestion was already accepted.
var ErrSuggestionNotOpen = errors.New("suggestion was already accepted")

// SalesWindowDays is how many days of sales the average daily sales come from.
const SalesWindowDays = 28

// ReorderSettings is when to alert for an item and how to reorder it. Quantities are grams for weighed products.
type ReorderSettings struct {
	SKU          string     `json:"sku"`
	ReorderPoint int64      `json:"reorder_point"`
	SafetyStock  int64      `json:"safety_stock"`
	SupplierID   int64      `json:"supplier_id"`
	PackName     *string    `json:"pack_name"`
	LowSince     *time.Time `json:"low_since"`
}

// ReorderSuggestion is what to order for one item. Needed = average daily sales × lead time + safety stock − on hand.
type ReorderSuggestion struct {
	ID              int64            `json:"id"`
	ProductID       int64            `json:"-"`
	SKU             string           `json:"sku"`
	Name            string           `json:"name"`
	UnitType        pricing.UnitType `json:"unit_type"`
	SupplierID      int64            `json:"supplier_id"`
	Supplier        string           `json:"supplier"`
	PackName        *string          `json:"pack_name"`
	PackQuantity    int64            `json:"pack_quantity"`
	Sold28d         int64            `json:"sold_28d"`
	LeadTimeDays    int              `json:"lead_time_days"`
	SafetyStock     int64            `json:"safety_stock"`
	OnHand          int64            `json:"on_hand"`
	QuantityNeeded  int64            `json:"quantity_needed"`
	Packs           int64            `json:"packs"`
	Status          string           `json:"status"`
	PurchaseOrderID *uuid.UUID       `json:"purchase_order_id"`
}

// SetReorderSettings saves the item's settings. A reorder point above current stock alerts at once.
func (rs *ReorderSettings) SetReorderSettings(ctx context.Context, db db.DBTX) error {
	tag, err := db.Exec(ctx, `
		INSERT INTO product_reorder_settings (product_id, reorder_point, safety_stock, supplier_id, pack_size_id)
		SELECT      p.id, $2, $3, $4, ps.id
		FROM        products p
		LEFT JOIN   pack_sizes ps
		    ON      ps.product_id   = p.id
		    AND     ps.name         = $5
		WHERE       p.sku           = $1
		    AND     ($5::text IS NULL OR ps.id IS NOT NULL)
		ON CONFLICT (product_id) DO UPDATE
		SET         reorder_point   = EXCLUDED.reorder_point,
		            safety_stock    = EXCLUDED.safety_stock,
		            supplier_id     = EXCLUDED.supplier_id,
		            pack_size_id    = EXCLUDED.pack_size_id,
		            updated_at      = now()`,
		rs.SKU,
		rs.ReorderPoint,
		rs.SafetyStock,
		rs.SupplierID,
		rs.PackName,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &UnknownProductError{SKU: rs.SKU, PackName: rs.PackName}
	}
	return db.QueryRow(ctx, `
		SELECT      s.low_since
		FROM        product_reorder_settings s
		INNER JOIN  products p
		    ON      p.id = s.product_id
		WHERE       p.sku = $1`,
		rs.SKU,
	).Scan(&rs.LowSince)
}

// suggestionQuery works out suggestions at $1 for every item with settings, or one product when $2 is set.
// Packs round up: ceil((sold × lead + 28 × (safety − on hand)) / (28 × pack)), all in whole numbers.
const suggestionQuery = `
	WITH sold AS (
	    SELECT      ti.product_id, SUM(ti.quantity_or_grams) AS sold
	    FROM        transaction_items ti
	    INNER JOIN  transactions t
	        ON      t.id = ti.transaction_id
	    WHERE       t.occurred_at >  $1::timestamptz - interval '28 days'
	        AND     t.occurred_at <= $1::timestamptz
	    GROUP BY    ti.product_id
	), base AS (
	    SELECT      rs.product_id, rs.supplier_id, rs.pack_size_id,
	                COALESCE(ps.quantity_or_grams, 1)           AS pack_quantity,
	                COALESCE(sd.sold, 0)                        AS sold_28d,
	                sp.lead_time_days,
	                rs.safety_stock,
	                GREATEST(COALESCE(sl.quantity, 0), 0)       AS on_hand
	    FROM        product_reorder_settings rs
	    INNER JOIN  products p
	        ON      p.id            = rs.product_id
	    INNER JOIN  suppliers sp
	        ON      sp.id           = rs.supplier_id
	    LEFT JOIN   pack_sizes ps
	        ON      ps.id           = rs.pack_size_id
	    LEFT JOIN   sold sd
	        ON      sd.product_id   = rs.product_id
	    LEFT JOIN   stock_levels sl
	        ON      sl.product_id   = rs.product_id
	    WHERE       p.is_active
	        AND     ($2::bigint IS NULL OR rs.product_id = $2)
	), need AS (
	    SELECT      b.*, b.sold_28d * b.lead_time_days + 28 * (b.safety_stock - b.on_hand) AS need_28
	    FROM        base b
	)
	SELECT      product_id, supplier_id, pack_size_id, pack_quantity, sold_28d, lead_time_days, safety_stock, on_hand,
	            (need_28 + 27) / 28                                          AS quantity_needed,
	            (need_28 + 28 * pack_quantity - 1) / (28 * pack_quantity)    AS packs
	FROM        need
	WHERE       need_28 > 0`

// BuildReorderSuggestions replaces the open suggestions with fresh ones and returns how many there are.
func BuildReorderSuggestions(ctx context.Context, db db.DBTX, now time.Time) (int64, error) {
	if _, err := db.Exec(ctx, "DELETE FROM reorder_suggestions WHERE status = 'open'"); err != nil {
		return 0, err
	}
	tag, err := db.Exec(ctx, `
		INSERT INTO reorder_suggestions
		            (product_id, supplier_id, pack_size_id, pack_quantity, sold_28d, lead_time_days,
		             safety_stock, on_hand, quantity_needed, packs)
		`+suggestionQuery,
		now,
		nil,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

const suggestionColumns = `
	SELECT      r.id, r.product_id, p.sku, p.name, p.unit_type, r.supplier_id, sp.name, ps.name,
	            r.pack_quantity, r.sold_28d, r.lead_time_days, r.safety_stock, r.on_hand,
	            r.quantity_needed, r.packs, r.status, r.purchase_order_id
	FROM        reorder_suggestions r
	INNER JOIN  products p
	    ON      p.id    = r.product_id
	INNER JOIN  suppliers sp
	    ON      sp.id   = r.supplier_id
	LEFT JOIN   pack_sizes ps
	    ON      ps.id   = r.pack_size_id`

func (s *ReorderSuggestion) scan(row pgx.Row) error {
	return row.Scan(&s.ID, &s.ProductID, &s.SKU, &s.Name, &s.UnitType, &s.SupplierID, &s.Supplier, &s.PackName,
		&s.PackQuantity, &s.Sold28d, &s.LeadTimeDays, &s.SafetyStock, &s.OnHand,
		&s.QuantityNeeded, &s.Packs, &s.Status, &s.PurchaseOrderID)
}

// GetOpenReorderSuggestions lists open suggestions by supplier, then item.
func GetOpenReorderSuggestions(ctx context.Context, db db.DBTX) ([]ReorderSuggestion, error) {
	rows, err := db.Query(ctx, suggestionColumns+`
		WHERE       r.status = 'open'
		ORDER BY    sp.name, p.sku`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ReorderSuggestion{}
	for rows.Next() {
		var s ReorderSuggestion
		if err := s.scan(rows); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// SuggestReorderFor works out what to order for one item now, without saving it. It returns nil when nothing is needed.
func SuggestReorderFor(ctx context.Context, db db.DBTX, productID int64, now time.Time) (*ReorderSuggestion, error) {
	var s ReorderSuggestion
	var packSizeID *int64
	err := db.QueryRow(ctx, suggestionQuery, now, productID).Scan(
		&s.ProductID, &s.SupplierID, &packSizeID, &s.PackQuantity, &s.Sold28d, &s.LeadTimeDays,
		&s.SafetyStock, &s.OnHand, &s.QuantityNeeded, &s.Packs,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	err = db.QueryRow(ctx, `
		SELECT      p.sku, p.name, p.unit_type, sp.name, ps.name
		FROM        products p
		INNER JOIN  suppliers sp
		    ON      sp.id = $2
		LEFT JOIN   pack_sizes ps
		    ON      ps.id = $3
		WHERE       p.id = $1`,
		productID,
		s.SupplierID,
		packSizeID,
	).Scan(&s.SKU, &s.Name, &s.UnitType, &s.Supplier, &s.PackName)
	return &s, err
}

// AcceptReorderSuggestion turns an open suggestion into a draft purchase order for its supplier,
// priced at the last cost paid for that item and pack.
func (s *ReorderSuggestion) AcceptReorderSuggestion(ctx context.Context, db db.DBTX) (*PurchaseOrder, error) {
	err := s.scan(db.QueryRow(ctx, suggestionColumns+`
		WHERE       r.id = $1
		FOR UPDATE OF r`,
		s.ID,
	))
	if err != nil {
		return nil, err
	}
	if s.Status != "open" {
		return nil, ErrSuggestionNotOpen
	}

	var unitCost int64
	err = db.QueryRow(ctx, `
		SELECT      l.unit_cost_kobo
		FROM        purchase_order_lines l
		LEFT JOIN   pack_sizes ps
		    ON      ps.id = l.pack_size_id
		WHERE       l.product_id    = $1
		    AND     ps.name IS NOT DISTINCT FROM $2
		ORDER BY    l.id DESC
		LIMIT       1`,
		s.ProductID,
		s.PackName,
	).Scan(&unitCost)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	po := PurchaseOrder{SupplierID: &s.SupplierID}
	line := NewOrderLine{SKU: s.SKU, PackName: s.PackName, QuantityOrdered: s.Packs, UnitCostKobo: &unitCost}
	if err := po.CreatePurchaseOrder(ctx, db, []NewOrderLine{line}); err != nil {
		return nil, err
	}
	_, err = db.Exec(ctx, `
		UPDATE  reorder_suggestions
		SET     status              = 'accepted',
		        purchase_order_id   = $2
		WHERE   id                  = $1`,
		s.ID,
		po.ID,
	)
	if err != nil {
		return nil, err
	}
	s.Status, s.PurchaseOrderID = "accepted", &po.ID
	return &po, po.GetPurchaseOrder(ctx, db)
}
