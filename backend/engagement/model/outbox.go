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
)

// OutboxEvent is an event waiting to become a message. Fields are filled from its payload by type.
type OutboxEvent struct {
	ID              uuid.UUID
	EventType       string
	CustomerID      *uuid.UUID `json:"customer_id"`
	TotalAmountKobo int64      `json:"total_amount_kobo"`
	PointsAwarded   int64      `json:"points_awarded"`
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
		[]string{EventTransactionCreated, EventStockLow},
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
