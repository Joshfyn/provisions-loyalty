package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/suite"

	"provisions-loyalty/lib/ratelimit"
	"provisions-loyalty/lib/sender"
	clog "provisions-loyalty/logger"
)

// TestRun runs the engagement suite against the test schema.
func TestRun(t *testing.T) {
	suite.Run(t, new(TestSuiteData))
}

// TestSuiteData holds the engagement service tests.
type TestSuiteData struct {
	suite.Suite
}

// SetupSuite skips the suite when no test database is configured.
func (ts *TestSuiteData) SetupSuite() {
	if testPool == nil {
		ts.T().Skip("TEST_DATABASE_URL not set")
	}
}

const (
	testAppSecret   = "test-meta-app-secret"
	testVerifyToken = "test-verify-token"
	testSMSSecret   = "test-termii-secret"
)

// newService builds a service with the given senders and limiters.
func (ts *TestSuiteData) newService(whatsApp, sms sender.ISender, whatsAppLimiter, smsLimiter ratelimit.ILimiter) *EngagementService {
	return &EngagementService{
		DB:              testPool,
		Logger:          *clog.MustNew(ServiceName, ""),
		WhatsApp:        whatsApp,
		SMS:             sms,
		WhatsAppLimiter: whatsAppLimiter,
		SMSLimiter:      smsLimiter,
		MetaAppSecret:   testAppSecret,
		MetaVerifyToken: testVerifyToken,
		TermiiSecret:    testSMSSecret,
		BatchSize:       DefaultBatchSize,
		MaxAttempts:     DefaultMaxAttempts,
		RetryBase:       DefaultRetryBase,
		Lease:           DefaultLease,
	}
}

// clearQueue finishes everything left by earlier cases, so each case starts with an empty queue.
func (ts *TestSuiteData) clearQueue() {
	ctx := context.Background()
	_, err := testPool.Exec(ctx, "UPDATE outbox_events SET processed_at = now() WHERE processed_at IS NULL")
	ts.Require().NoError(err)
	_, err = testPool.Exec(ctx, "UPDATE messages SET status = 'failed' WHERE status IN ('pending', 'sending')")
	ts.Require().NoError(err)
}

// newCustomer adds a customer with consent on the given channels and returns its ID and local phone.
func (ts *TestSuiteData) newCustomer(whatsApp, sms bool) (uuid.UUID, string) {
	ctx := context.Background()
	local := fmt.Sprintf("08012%06d", rand.IntN(1_000_000))
	var id uuid.UUID
	err := testPool.QueryRow(ctx, `
		INSERT INTO customers (phone_number)
		VALUES      ($1)
		ON CONFLICT (phone_number) DO UPDATE SET phone_number = EXCLUDED.phone_number
		RETURNING   id`,
		"+234"+local[1:],
	).Scan(&id)
	ts.Require().NoError(err)
	for channel, granted := range map[string]bool{"whatsapp": whatsApp, "sms": sms} {
		_, err := testPool.Exec(ctx, `
			INSERT INTO customer_consents (customer_id, channel, granted, source)
			VALUES      ($1, $2, $3, 'till')
			ON CONFLICT (customer_id, channel) DO UPDATE SET granted = EXCLUDED.granted`,
			id,
			channel,
			granted,
		)
		ts.Require().NoError(err)
	}
	return id, local
}

// newSaleEvent queues a transaction.created event like the loyalty service does, with a real sale row behind it.
func (ts *TestSuiteData) newSaleEvent(customerID *uuid.UUID) uuid.UUID {
	ctx := context.Background()
	var txnID uuid.UUID
	err := testPool.QueryRow(ctx, `
		INSERT INTO transactions (idempotency_key, customer_id, total_amount_kobo, payment_method, occurred_at)
		VALUES      (gen_random_uuid(), $1, 1055000, 'cash', $2)
		RETURNING   id`,
		customerID,
		time.Now(),
	).Scan(&txnID)
	ts.Require().NoError(err)

	var eventID uuid.UUID
	err = testPool.QueryRow(ctx, `
		INSERT INTO outbox_events (event_type, aggregate_id, payload)
		VALUES      ('transaction.created', $1::uuid, jsonb_build_object(
		                'transaction_id', $1::text, 'customer_id', $2::text,
		                'total_amount_kobo', 1055000, 'points_awarded', 105))
		RETURNING   id`,
		txnID,
		customerID,
	).Scan(&eventID)
	ts.Require().NoError(err)
	return eventID
}

// messageFor returns the status, channel and attempt count of the message made from an event.
func (ts *TestSuiteData) messageFor(eventID uuid.UUID) (string, *string, int) {
	var status string
	var channel *string
	var attempts int
	err := testPool.QueryRow(context.Background(), `
		SELECT      status, channel, attempts
		FROM        messages
		WHERE       outbox_event_id = $1`,
		eventID,
	).Scan(&status, &channel, &attempts)
	ts.Require().NoError(err)
	return status, channel, attempts
}

// countRows runs a COUNT query.
func (ts *TestSuiteData) countRows(query string, args ...interface{}) int {
	var n int
	ts.Require().NoError(testPool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}
