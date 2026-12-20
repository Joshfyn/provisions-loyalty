package model

import (
	"context"
	"encoding/json"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/db"
)

// Event types this service turns into messages.
const (
	EventTransactionCreated = "transaction.created"
	EventStockLow           = "stock.low"
	EventTierReached        = "tier.reached"
	EventCampaignMessage    = "campaign.message"
)

// OutboxEvent is an event waiting to become a message. Fields are filled from its payload by type.
type OutboxEvent struct {
	ID              uuid.UUID
	EventType       string
	TransactionID   uuid.UUID  `json:"transaction_id"`
	CustomerID      *uuid.UUID `json:"customer_id"`
	TotalAmountKobo int64      `json:"total_amount_kobo"`
	PointsAwarded   int64      `json:"points_awarded"`
	BalanceAfter    *int64     `json:"balance_after"`
	Tier            string     `json:"tier"`
	Template        string     `json:"template"`
	ProductID       int64      `json:"product_id"`
	Quantity        int64      `json:"quantity"`
	ReorderPoint    int64      `json:"reorder_point"`
}

// ClaimOutboxEvents locks unprocessed events that no other copy holds. Call it inside a transaction.
func ClaimOutboxEvents(ctx context.Context, db db.DBTX, limit int) ([]OutboxEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT      id, event_type, payload
		FROM        outbox_events
		WHERE       processed_at    IS NULL
		    AND     event_type      = ANY($2)
		ORDER BY    created_at
		LIMIT       $1
		FOR UPDATE SKIP LOCKED`,
		limit,
		[]string{EventTransactionCreated, EventStockLow, EventTierReached, EventCampaignMessage},
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []OutboxEvent{}
	for rows.Next() {
		var ev OutboxEvent
		var payload []byte
		if err := rows.Scan(&ev.ID, &ev.EventType, &payload); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(payload, &ev); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

// MarkProcessed records that the event has been handled.
func (ev *OutboxEvent) MarkProcessed(ctx context.Context, db db.DBTX) error {
	_, err := db.Exec(ctx, "UPDATE outbox_events SET processed_at = now() WHERE id = $1", ev.ID)
	return err
}

// HasAnyConsent reports whether the customer said yes on at least one channel.
func HasAnyConsent(ctx context.Context, db db.DBTX, customerID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT      EXISTS (
		                SELECT  1
		                FROM    customer_consents
		                WHERE   customer_id = $1
		                    AND granted     = true
		            )`,
		customerID,
	).Scan(&ok)
	return ok, err
}

// ProductLabel is how an item is named in an owner alert.
type ProductLabel struct {
	SKU      string
	Name     string
	UnitType string
}

// GetProductLabel loads the item named in a stock event.
func (ev *OutboxEvent) GetProductLabel(ctx context.Context, db db.DBTX) (ProductLabel, error) {
	var p ProductLabel
	err := db.QueryRow(ctx, `
		SELECT      sku, name, unit_type
		FROM        products
		WHERE       id = $1`,
		ev.ProductID,
	).Scan(&p.SKU, &p.Name, &p.UnitType)
	return p, err
}

// ReceiptItem is one line on a receipt.
type ReceiptItem struct {
	Name            string
	UnitType        string
	QuantityOrGrams int64
}

// GetReceiptItems loads the lines of the event's sale, in the order they were rung up.
func (ev *OutboxEvent) GetReceiptItems(ctx context.Context, db db.DBTX) ([]ReceiptItem, error) {
	rows, err := db.Query(ctx, `
		SELECT      p.name, p.unit_type, ti.quantity_or_grams
		FROM        transaction_items ti
		INNER JOIN  products p
		    ON      p.id = ti.product_id
		WHERE       ti.transaction_id = $1
		ORDER BY    ti.id`,
		ev.TransactionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ReceiptItem{}
	for rows.Next() {
		var it ReceiptItem
		if err := rows.Scan(&it.Name, &it.UnitType, &it.QuantityOrGrams); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// NeedsNameRequest reports whether a nameless customer is on their second visit or later
// and has had no name request in the last 30 days.
func NeedsNameRequest(ctx context.Context, db db.DBTX, customerID uuid.UUID) (bool, error) {
	var needs bool
	err := db.QueryRow(ctx, `
		SELECT      c.full_name IS NULL
		    AND     (SELECT COUNT(*) FROM transactions t WHERE t.customer_id = c.id) >= 2
		    AND     NOT EXISTS (
		                SELECT  1
		                FROM    messages m
		                WHERE   m.customer_id   = c.id
		                    AND m.kind          = 'name_request'
		                    AND m.created_at    > now() - interval '30 days'
		            )
		FROM        customers c
		WHERE       c.id = $1`,
		customerID,
	).Scan(&needs)
	return needs, err
}

// ClaimRewardThreshold records that the customer was told about passing the threshold.
// It reports false when they already were, so each threshold is announced once.
func ClaimRewardThreshold(ctx context.Context, db db.DBTX, customerID uuid.UUID, threshold int64) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO reward_notices (customer_id, threshold)
		VALUES      ($1, $2)
		ON CONFLICT DO NOTHING`,
		customerID,
		threshold,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
