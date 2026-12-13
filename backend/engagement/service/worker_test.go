package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/mock"

	mockRatelimit "provisions-loyalty/lib/ratelimit/mocks"
	"provisions-loyalty/lib/sender"
	mockSender "provisions-loyalty/lib/sender/mocks"
)

// providerIDs returns a unique provider message ID per message, as real providers do.
func providerIDs(prefix string) func(context.Context, sender.Message) (string, error) {
	return func(_ context.Context, msg sender.Message) (string, error) {
		return prefix + msg.ID, nil
	}
}

// drain runs the worker until a round finds nothing to do.
func (ts *TestSuiteData) drain(svc *EngagementService) {
	for i := 0; i < 20; i++ {
		handled, err := svc.RunOnce(context.Background())
		ts.Require().NoError(err)
		if handled == 0 {
			return
		}
	}
	ts.Fail("worker did not finish")
}

func (ts *TestSuiteData) TestRunOnce() {
	type args struct {
		whatsApp, sms bool
		walkIn        bool
		attempts      int
	}
	type expected struct {
		message  bool
		status   string
		channel  string
		attempts int
		tries    []string
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(whatsApp, sms *mockSender.ISender, limiter *mockRatelimit.ILimiter, customerID uuid.UUID)
		expected   expected
	}{
		{
			name: "sends by WhatsApp when the customer agreed to it",
			args: args{whatsApp: true, sms: true},
			beforeTest: func(whatsApp, _ *mockSender.ISender, limiter *mockRatelimit.ILimiter, _ uuid.UUID) {
				limiter.On("Allow", mock.Anything, "meta").Return(true, 0, nil).Once()
				whatsApp.On("Send", mock.Anything, mock.MatchedBy(func(msg sender.Message) bool {
					return msg.To != "" && msg.Template != nil && msg.Template.Name == TemplateReceipt
				})).Return(providerIDs("wamid.")).Once()
			},
			expected: expected{message: true, status: "sent", channel: "whatsapp", attempts: 1, tries: []string{"whatsapp:true"}},
		},
		{
			name: "falls back to SMS when WhatsApp fails, and records both attempts",
			args: args{whatsApp: true, sms: true},
			beforeTest: func(whatsApp, sms *mockSender.ISender, limiter *mockRatelimit.ILimiter, _ uuid.UUID) {
				limiter.On("Allow", mock.Anything, "meta").Return(true, 0, nil).Once()
				whatsApp.On("Send", mock.Anything, mock.Anything).Return("", errors.New("meta status 400 code 131026")).Once()
				sms.On("Send", mock.Anything, mock.MatchedBy(func(msg sender.Message) bool {
					return msg.Template == nil && msg.Body != ""
				})).Return(providerIDs("tm-")).Once()
			},
			expected: expected{message: true, status: "sent", channel: "sms", attempts: 1, tries: []string{"whatsapp:false", "sms:true"}},
		},
		{
			name: "retries later with backoff when every channel fails",
			args: args{whatsApp: true},
			beforeTest: func(whatsApp, _ *mockSender.ISender, limiter *mockRatelimit.ILimiter, _ uuid.UUID) {
				limiter.On("Allow", mock.Anything, "meta").Return(true, 0, nil).Once()
				whatsApp.On("Send", mock.Anything, mock.Anything).Return("", errors.New("meta request failed")).Once()
			},
			expected: expected{message: true, status: "pending", attempts: 1, tries: []string{"whatsapp:false"}},
		},
		{
			name: "gives up after the last attempt",
			args: args{whatsApp: true, attempts: DefaultMaxAttempts - 1},
			beforeTest: func(whatsApp, _ *mockSender.ISender, limiter *mockRatelimit.ILimiter, _ uuid.UUID) {
				limiter.On("Allow", mock.Anything, "meta").Return(true, 0, nil).Once()
				whatsApp.On("Send", mock.Anything, mock.Anything).Return("", errors.New("meta request failed")).Once()
			},
			expected: expected{message: true, status: "failed", attempts: DefaultMaxAttempts, tries: []string{"whatsapp:false"}},
		},
		{
			name: "waits without counting an attempt when the WhatsApp cap is reached",
			args: args{whatsApp: true, sms: true},
			beforeTest: func(_, _ *mockSender.ISender, limiter *mockRatelimit.ILimiter, _ uuid.UUID) {
				limiter.On("Allow", mock.Anything, "meta").Return(false, 30, nil).Once()
			},
			expected: expected{message: true, status: "pending", attempts: 0},
		},
		{
			name: "skips a customer who said no after the message was queued",
			args: args{whatsApp: true},
			beforeTest: func(_, _ *mockSender.ISender, _ *mockRatelimit.ILimiter, customerID uuid.UUID) {
				_, err := testPool.Exec(context.Background(), "UPDATE customer_consents SET granted = false WHERE customer_id = $1", customerID)
				ts.Require().NoError(err)
			},
			expected: expected{message: true, status: "skipped", attempts: 1},
		},
		{
			name:     "makes no message for a customer who never agreed",
			args:     args{},
			expected: expected{},
		},
		{
			name:     "makes no message for a walk-in sale",
			args:     args{walkIn: true},
			expected: expected{},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			ts.clearQueue()
			whatsApp, sms := mockSender.NewISender(ts.T()), mockSender.NewISender(ts.T())
			whatsApp.On("Provider").Return("meta").Maybe()
			sms.On("Provider").Return("termii").Maybe()
			limiter := mockRatelimit.NewILimiter(ts.T())
			svc := ts.newService(whatsApp, sms, limiter, nil)

			customerID, _ := ts.newCustomer(tt.args.whatsApp, tt.args.sms)
			owner := &customerID
			if tt.args.walkIn {
				owner = nil
			}
			eventID := ts.newSaleEvent(owner)

			// queue first, so a case can change things between queueing and sending
			_, err := svc.queueMessages(context.Background())
			ts.Require().NoError(err)
			if tt.args.attempts > 0 {
				_, err := testPool.Exec(context.Background(), "UPDATE messages SET attempts = $2 WHERE outbox_event_id = $1", eventID, tt.args.attempts)
				ts.Require().NoError(err)
			}
			if tt.beforeTest != nil {
				tt.beforeTest(whatsApp, sms, limiter, customerID)
			}
			_, err = svc.RunOnce(context.Background())
			ts.Require().NoError(err)

			ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM outbox_events WHERE id = $1 AND processed_at IS NOT NULL", eventID))
			if !tt.expected.message {
				ts.Equal(0, ts.countRows("SELECT COUNT(*) FROM messages WHERE outbox_event_id = $1", eventID))
				return
			}
			status, channel, attempts := ts.messageFor(eventID)
			ts.Equal(tt.expected.status, status)
			ts.Equal(tt.expected.attempts, attempts)
			if tt.expected.channel != "" {
				ts.Require().NotNil(channel)
				ts.Equal(tt.expected.channel, *channel)
			}

			rows, err := testPool.Query(context.Background(), `
				SELECT      a.channel || ':' || a.succeeded::text
				FROM        message_attempts a
				INNER JOIN  messages m
				    ON      m.id = a.message_id
				WHERE       m.outbox_event_id = $1
				ORDER BY    a.id`,
				eventID,
			)
			ts.Require().NoError(err)
			tries := []string{}
			for rows.Next() {
				var try string
				ts.Require().NoError(rows.Scan(&try))
				tries = append(tries, try)
			}
			rows.Close()
			if tt.expected.tries == nil {
				tt.expected.tries = []string{}
			}
			ts.Equal(tt.expected.tries, tries)

			if tt.expected.status == "pending" && tt.expected.attempts > 0 {
				var wait time.Duration
				err := testPool.QueryRow(context.Background(), `
					SELECT      next_attempt_at - now()
					FROM        messages
					WHERE       outbox_event_id = $1`,
					eventID,
				).Scan(&wait)
				ts.Require().NoError(err)
				ts.InDelta(DefaultRetryBase.Seconds(), wait.Seconds(), 5)
			}
		})
	}

	ts.Run("100 events and two copies running: 100 sends, none twice", func() {
		ts.clearQueue()
		whatsApp := mockSender.NewISender(ts.T())
		whatsApp.On("Provider").Return("meta").Maybe()
		whatsApp.On("Send", mock.Anything, mock.Anything).Return(providerIDs("wamid."))
		events := make([]uuid.UUID, 100)
		for i := range events {
			customerID, _ := ts.newCustomer(true, false)
			events[i] = ts.newSaleEvent(&customerID)
		}

		var wg sync.WaitGroup
		for copies := 0; copies < 2; copies++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				svc := ts.newService(whatsApp, nil, nil, nil)
				svc.BatchSize = 7
				ts.drain(svc)
			}()
		}
		wg.Wait()

		whatsApp.AssertNumberOfCalls(ts.T(), "Send", 100)
		seen := map[string]bool{}
		for _, call := range whatsApp.Calls {
			if call.Method == "Send" {
				id := call.Arguments.Get(1).(sender.Message).ID
				ts.False(seen[id], "message %s sent twice", id)
				seen[id] = true
			}
		}
		ts.Equal(100, ts.countRows(`
			SELECT      COUNT(*)
			FROM        messages
			WHERE       outbox_event_id = ANY($1)
			    AND     status          = 'sent'
			    AND     attempts        = 1`,
			events,
		))
	})

	ts.Run("a copy that stopped mid-send hands its messages back after the lease", func() {
		ts.clearQueue()
		whatsApp := mockSender.NewISender(ts.T())
		whatsApp.On("Provider").Return("meta").Maybe()
		whatsApp.On("Send", mock.Anything, mock.Anything).Return(providerIDs("wamid.")).Once()
		customerID, _ := ts.newCustomer(true, false)
		eventID := ts.newSaleEvent(&customerID)
		svc := ts.newService(whatsApp, nil, nil, nil)
		_, err := svc.queueMessages(context.Background())
		ts.Require().NoError(err)
		_, err = testPool.Exec(context.Background(), `
			UPDATE  messages
			SET     status      = 'sending',
			        attempts    = 1,
			        lease_until = now() - interval '1 second'
			WHERE   outbox_event_id = $1`,
			eventID,
		)
		ts.Require().NoError(err)

		_, err = svc.RunOnce(context.Background())
		ts.Require().NoError(err)
		status, _, attempts := ts.messageFor(eventID)
		ts.Equal("sent", status)
		ts.Equal(2, attempts)
	})
}
