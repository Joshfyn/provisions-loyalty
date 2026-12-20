package service

import (
	"context"
	"encoding/json"

	"github.com/gofrs/uuid"
)

// saleWith records a sale for the customer with the given lines and queues its event with points and balance.
func (ts *TestSuiteData) saleWith(customerID uuid.UUID, points, balance int64, lines map[string]int64) {
	ctx := context.Background()
	var txnID uuid.UUID
	err := testPool.QueryRow(ctx, `
		INSERT INTO transactions (idempotency_key, customer_id, total_amount_kobo, payment_method, occurred_at)
		VALUES      (gen_random_uuid(), $1, 1055000, 'cash', now())
		RETURNING   id`,
		customerID,
	).Scan(&txnID)
	ts.Require().NoError(err)
	for name, qty := range lines {
		unitType := "unit"
		if name == "Sample Chicken" {
			unitType = "weight_grams"
		}
		_, err := testPool.Exec(ctx, `
			WITH cat AS (
			    INSERT INTO categories (name) VALUES ('test') ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id
			), p AS (
			    INSERT INTO products (sku, name, category_id, unit_type, unit_price_kobo)
			    SELECT 'TEST-' || gen_random_uuid(), $2, cat.id, $3::product_unit_type, 100 FROM cat
			    RETURNING id
			)
			INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
			SELECT $1, p.id, $4, 100, 100 FROM p`,
			txnID,
			name,
			unitType,
			qty,
		)
		ts.Require().NoError(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"transaction_id": txnID, "customer_id": customerID, "total_amount_kobo": 1_055_000,
		"points_awarded": points, "balance_after": balance,
	})
	_, err = testPool.Exec(ctx, `
		INSERT INTO outbox_events (event_type, aggregate_id, payload)
		VALUES      ('transaction.created', $1, $2)`,
		txnID,
		payload,
	)
	ts.Require().NoError(err)
}

// queued returns the customer's queued messages of a kind, oldest first, as template values and SMS text.
func (ts *TestSuiteData) queued(customerID uuid.UUID, kind string) ([][]string, []string) {
	rows, err := testPool.Query(context.Background(), `
		SELECT      m.template_params, m.body
		FROM        messages m
		INNER JOIN  outbox_events o
		    ON      o.id = m.outbox_event_id
		WHERE       m.customer_id   = $1
		    AND     m.kind          = $2
		ORDER BY    o.created_at, o.id`,
		customerID,
		kind,
	)
	ts.Require().NoError(err)
	defer rows.Close()
	var params [][]string
	var bodies []string
	for rows.Next() {
		var p []string
		var body string
		ts.Require().NoError(rows.Scan(&p, &body))
		params, bodies = append(params, p), append(bodies, body)
	}
	return params, bodies
}

func (ts *TestSuiteData) TestQueueMessages() {
	tests := []struct {
		name       string
		sales      func(customerID uuid.UUID)
		expectedFn func(customerID uuid.UUID)
	}{
		{
			name: "a receipt has the items, total, points and balance, and its SMS fits 160 characters",
			sales: func(customerID uuid.UUID) {
				ts.saleWith(customerID, 105, 1230, map[string]int64{"Sample Chicken": 1_500})
			},
			expectedFn: func(customerID uuid.UUID) {
				params, bodies := ts.queued(customerID, "receipt")
				ts.Require().Len(params, 1)
				ts.Equal([]string{"1.5 kg Sample Chicken", "₦10,550.00", "105", "1230"}, params[0])
				ts.Equal("Items: 1.5 kg Sample Chicken. Total NGN10,550.00. +105 pts, balance 1230. Reply STOP to stop.", bodies[0])
				ts.LessOrEqual(len([]rune(bodies[0])), 160)
			},
		},
		{
			name: "a nameless customer gets one name request from their second visit, and none again within 30 days",
			sales: func(customerID uuid.UUID) {
				ts.saleWith(customerID, 10, 10, nil)
				_, err := ts.newService(nil, nil, nil, nil).queueMessages(context.Background())
				ts.Require().NoError(err)
				params, _ := ts.queued(customerID, "name_request")
				ts.Empty(params, "no request on the first visit")
				ts.saleWith(customerID, 10, 20, nil)
				ts.saleWith(customerID, 10, 30, nil)
			},
			expectedFn: func(customerID uuid.UUID) {
				params, _ := ts.queued(customerID, "name_request")
				ts.Equal([][]string{{"50"}}, params)
			},
		},
		{
			name: "an owner's message to a segment uses its approved template and SMS text",
			sales: func(customerID uuid.UUID) {
				payload, _ := json.Marshal(map[string]interface{}{"customer_id": customerID, "campaign_id": uuid.Must(uuid.NewV4()), "template": "come_back_v1"})
				_, err := testPool.Exec(context.Background(), `
					INSERT INTO outbox_events (event_type, aggregate_id, payload)
					VALUES      ('campaign.message', gen_random_uuid(), $1)`,
					payload,
				)
				ts.Require().NoError(err)
			},
			expectedFn: func(customerID uuid.UUID) {
				var template, body string
				err := testPool.QueryRow(context.Background(), "SELECT template_name, body FROM messages WHERE customer_id = $1 AND kind = 'campaign'", customerID).Scan(&template, &body)
				ts.Require().NoError(err)
				ts.Equal("come_back_v1", template)
				ts.Contains(body, "We miss you!")
			},
		},
		{
			name: "passing 500 twice in one day sends one message per crossing",
			sales: func(customerID uuid.UUID) {
				ts.saleWith(customerID, 200, 600, nil)
				ts.saleWith(customerID, 500, 1100, nil)
				ts.saleWith(customerID, 50, 1150, nil)
				// after spending points, passing 500 again is not a new crossing
				ts.saleWith(customerID, 100, 550, nil)
			},
			expectedFn: func(customerID uuid.UUID) {
				params, _ := ts.queued(customerID, "reward")
				ts.Equal([][]string{{"500", "600"}, {"1000", "1100"}}, params)
			},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			ts.clearQueue()
			customerID, _ := ts.newCustomer(true, false)
			svc := ts.newService(nil, nil, nil, nil)
			svc.RewardEveryPoints = DefaultRewardEvery

			tt.sales(customerID)
			for i := 0; i < 3; i++ {
				_, err := svc.queueMessages(context.Background())
				ts.Require().NoError(err)
			}
			tt.expectedFn(customerID)
		})
	}
}
