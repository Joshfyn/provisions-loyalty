package service

import (
	"context"
	"fmt"
	"math/rand/v2"

	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/mock"

	"provisions-loyalty/lib/sender"
	mockSender "provisions-loyalty/lib/sender/mocks"
)

const testOwnerPhone = "+2348012345699"

// lowStockEvent makes a weighed item selling 10 kg a day, with 45 kg on hand and a 50 kg reorder point,
// which queues a stock.low event.
func (ts *TestSuiteData) lowStockEvent() uuid.UUID {
	ctx := context.Background()
	sku := fmt.Sprintf("TEST-%09d", rand.IntN(1_000_000_000))
	var eventID uuid.UUID
	var productID, packID, supplierID int64
	err := testPool.QueryRow(ctx, `
		WITH cat AS (
		    INSERT INTO categories (name) VALUES ('test') ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id
		), p AS (
		    INSERT INTO products (sku, name, category_id, unit_type, unit_price_kobo)
		    SELECT $1, 'Sample Chicken', cat.id, 'weight_grams', 450000 FROM cat
		    RETURNING id
		), ps AS (
		    INSERT INTO pack_sizes (product_id, name, quantity_or_grams)
		    SELECT p.id, 'carton 10kg', 10000 FROM p
		    RETURNING id, product_id
		), sp AS (
		    INSERT INTO suppliers (name, lead_time_days) VALUES ('Sample Supplier ' || $1, 3) RETURNING id
		)
		SELECT ps.product_id, ps.id, sp.id FROM ps, sp`,
		sku,
	).Scan(&productID, &packID, &supplierID)
	ts.Require().NoError(err)
	// 280 kg sold in the last 28 days is 10 kg a day
	_, err = testPool.Exec(ctx, `
		WITH t AS (
		    INSERT INTO transactions (idempotency_key, total_amount_kobo, payment_method, occurred_at)
		    VALUES      (gen_random_uuid(), 100, 'cash', now() - interval '3 days')
		    RETURNING   id
		)
		INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
		SELECT      t.id, $1, 280000, 100, 100
		FROM        t`,
		productID,
	)
	ts.Require().NoError(err)
	// stock first, so the alert fires at 45 kg when the point is set
	_, err = testPool.Exec(ctx, "INSERT INTO stock_movements (product_id, movement_type, quantity_delta) VALUES ($1, 'adjusted', 45000)", productID)
	ts.Require().NoError(err)
	_, err = testPool.Exec(ctx, `
		INSERT INTO product_reorder_settings (product_id, reorder_point, safety_stock, supplier_id, pack_size_id)
		VALUES      ($1, 50000, 20000, $2, $3)`,
		productID,
		supplierID,
		packID,
	)
	ts.Require().NoError(err)
	err = testPool.QueryRow(ctx, `
		SELECT      o.id
		FROM        outbox_events o
		INNER JOIN  products p
		    ON      p.id = (o.payload->>'product_id')::bigint
		WHERE       o.event_type = 'stock.low'
		    AND     p.sku        = $1`,
		sku,
	).Scan(&eventID)
	ts.Require().NoError(err)
	return eventID
}

func (ts *TestSuiteData) TestStockAlert() {
	tests := []struct {
		name       string
		ownerPhone string
		expected   string
	}{
		{
			name:       "the owner gets a WhatsApp alert with the suggested order",
			ownerPhone: testOwnerPhone,
			// 10 kg a day x 3 days + 20 kg safety - 45 kg on hand = 5 kg, so 1 carton
			expected: "Low stock: Sample Chicken (%s) is at 45 kg, below the reorder point of 50 kg. Suggested order: 1 x carton 10kg from Sample Supplier %s.",
		},
		{name: "no alert is made when no owner number is set"},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			ts.clearQueue()
			whatsApp := mockSender.NewISender(ts.T())
			whatsApp.On("Provider").Return("meta").Maybe()
			eventID := ts.lowStockEvent()
			var sku string
			ts.Require().NoError(testPool.QueryRow(context.Background(), `
				SELECT p.sku FROM outbox_events o INNER JOIN products p ON p.id = (o.payload->>'product_id')::bigint WHERE o.id = $1`,
				eventID,
			).Scan(&sku))
			if tt.ownerPhone != "" {
				body := fmt.Sprintf(tt.expected, sku, sku)
				whatsApp.On("Send", mock.Anything, mock.MatchedBy(func(msg sender.Message) bool {
					return msg.To == testOwnerPhone && msg.Body == body
				})).Return(providerIDs("wamid.")).Once()
			}
			svc := ts.newService(whatsApp, nil, nil, nil)
			svc.OwnerPhone = tt.ownerPhone

			_, err := svc.RunOnce(context.Background())
			ts.Require().NoError(err)

			ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM outbox_events WHERE id = $1 AND processed_at IS NOT NULL", eventID))
			if tt.ownerPhone == "" {
				ts.Equal(0, ts.countRows("SELECT COUNT(*) FROM messages WHERE outbox_event_id = $1", eventID))
				return
			}
			status, channel, _ := ts.messageFor(eventID)
			ts.Equal("sent", status)
			ts.Equal("whatsapp", *channel)
		})
	}
}
