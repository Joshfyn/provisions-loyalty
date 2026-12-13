package model

import (
	"context"
	"encoding/json"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/db"
)

// EventTransactionCreated is queued once for every saved sale.
const EventTransactionCreated = "transaction.created"

// TransactionCreatedPayload is what the messaging service needs about a sale. It holds IDs, never phone numbers.
type TransactionCreatedPayload struct {
	TransactionID   uuid.UUID  `json:"transaction_id"`
	CustomerID      *uuid.UUID `json:"customer_id"`
	TotalAmountKobo int64      `json:"total_amount_kobo"`
	PointsAwarded   int64      `json:"points_awarded"`
	BalanceAfter    *int64     `json:"balance_after"`
}

// QueueTransactionCreated adds the sale's outbox event. A second call for the same sale adds nothing.
func QueueTransactionCreated(ctx context.Context, db db.DBTX, payload TransactionCreatedPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO outbox_events (event_type, aggregate_id, payload)
		VALUES      ($1, $2, $3)
		ON CONFLICT (event_type, aggregate_id) DO NOTHING`,
		EventTransactionCreated,
		payload.TransactionID,
		body,
	)
	return err
}
