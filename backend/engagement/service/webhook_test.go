package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/webhook"
)

// sentMessage queues and marks a message as sent by the provider with the given provider ID.
func (ts *TestSuiteData) sentMessage(provider, providerID string) uuid.UUID {
	customerID, _ := ts.newCustomer(true, true)
	eventID := ts.newSaleEvent(&customerID)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO messages (outbox_event_id, customer_id, kind, body, status, provider, provider_message_id, sent_at, attempts)
		VALUES      ($1, $2, 'receipt', 'Thank you', 'sent', $3, $4, now(), 1)`,
		eventID,
		customerID,
		provider,
		providerID,
	)
	ts.Require().NoError(err)
	return eventID
}

func (ts *TestSuiteData) postWebhook(path, body, header, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if signature != "" {
		req.Header.Set(header, signature)
	}
	w := httptest.NewRecorder()
	NewEngagementRouter(ts.newService(nil, nil, nil, nil)).ServeHTTP(w, req)
	return w
}

func metaStatusBody(providerID, status string) string {
	return fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"statuses":[{"id":%q,"status":%q}]}}]}]}`, providerID, status)
}

func metaReplyBody(messageID, from, text string) string {
	return fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"messages":[{"id":%q,"from":%q,"type":"text","text":{"body":%q}}]}}]}]}`, messageID, from, text)
}

func (ts *TestSuiteData) TestReceiveMetaWebhook() {
	type args struct {
		status    string
		signature func(body string) string
	}
	type expected struct {
		code   int
		status string
	}
	sign := func(body string) string { return webhook.SignMeta([]byte(body), testAppSecret) }
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "delivered moves a sent message to delivered", args: args{status: "delivered", signature: sign}, expected: expected{code: http.StatusOK, status: "delivered"}},
		{name: "read counts as delivered", args: args{status: "read", signature: sign}, expected: expected{code: http.StatusOK, status: "delivered"}},
		{name: "failed is saved", args: args{status: "failed", signature: sign}, expected: expected{code: http.StatusOK, status: "failed"}},
		{
			name:     "a bad signature is 401 and changes nothing",
			args:     args{status: "delivered", signature: func(body string) string { return webhook.SignMeta([]byte(body), "wrong-secret") }},
			expected: expected{code: http.StatusUnauthorized, status: "sent"},
		},
		{
			name:     "no signature is 401 and changes nothing",
			args:     args{status: "delivered", signature: func(string) string { return "" }},
			expected: expected{code: http.StatusUnauthorized, status: "sent"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			providerID := "wamid." + uuid.Must(uuid.NewV4()).String()
			eventID := ts.sentMessage("meta", providerID)
			body := metaStatusBody(providerID, tt.args.status)

			w := ts.postWebhook("/webhooks/whatsapp", body, webhook.MetaSignatureHeader, tt.args.signature(body))

			ts.Equal(tt.expected.code, w.Code, w.Body.String())
			status, _, _ := ts.messageFor(eventID)
			ts.Equal(tt.expected.status, status)
		})
	}

	ts.Run("a signed STOP reply turns WhatsApp consent off", func() {
		customerID, local := ts.newCustomer(true, true)
		body := metaReplyBody("wamid.in."+uuid.Must(uuid.NewV4()).String(), "234"+local[1:], "STOP")

		w := ts.postWebhook("/webhooks/whatsapp", body, webhook.MetaSignatureHeader, sign(body))

		ts.Equal(http.StatusOK, w.Code)
		ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM customer_consents WHERE customer_id = $1 AND channel = 'whatsapp' AND granted = false", customerID))
		ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM customer_consents WHERE customer_id = $1 AND channel = 'sms' AND granted = true", customerID))
	})

	ts.Run("a STOP reply with a bad signature changes nothing", func() {
		customerID, local := ts.newCustomer(true, true)
		body := metaReplyBody("wamid.in."+uuid.Must(uuid.NewV4()).String(), "234"+local[1:], "STOP")

		w := ts.postWebhook("/webhooks/whatsapp", body, webhook.MetaSignatureHeader, webhook.SignMeta([]byte(body), "wrong-secret"))

		ts.Equal(http.StatusUnauthorized, w.Code)
		ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM customer_consents WHERE customer_id = $1 AND channel = 'whatsapp' AND granted = true", customerID))
	})
}

func (ts *TestSuiteData) TestReceiveTermiiReport() {
	type args struct {
		status string
		secret string
	}
	type expected struct {
		code   int
		status string
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "Delivered moves a sent SMS to delivered", args: args{status: "Delivered", secret: testSMSSecret}, expected: expected{code: http.StatusOK, status: "delivered"}},
		{name: "Rejected is saved as failed", args: args{status: "Rejected", secret: testSMSSecret}, expected: expected{code: http.StatusOK, status: "failed"}},
		{name: "a bad signature is 401 and changes nothing", args: args{status: "Delivered", secret: "wrong-secret"}, expected: expected{code: http.StatusUnauthorized, status: "sent"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			providerID := "tm-" + uuid.Must(uuid.NewV4()).String()
			eventID := ts.sentMessage("termii", providerID)
			body := fmt.Sprintf(`{"message_id":%q,"status":%q}`, providerID, tt.args.status)

			w := ts.postWebhook("/webhooks/sms", body, webhook.TermiiSignatureHeader, webhook.SignTermii([]byte(body), tt.args.secret))

			ts.Equal(tt.expected.code, w.Code, w.Body.String())
			status, _, _ := ts.messageFor(eventID)
			ts.Equal(tt.expected.status, status)
		})
	}
}

func (ts *TestSuiteData) TestVerifyMetaWebhook() {
	tests := []struct {
		name     string
		token    string
		expected int
		body     string
	}{
		{name: "the right token gets the challenge back", token: testVerifyToken, expected: http.StatusOK, body: "challenge-123"},
		{name: "a wrong token is 403", token: "wrong", expected: http.StatusForbidden},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			query := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {tt.token}, "hub.challenge": {"challenge-123"}}
			req := httptest.NewRequest(http.MethodGet, "/webhooks/whatsapp?"+query.Encode(), nil)
			w := httptest.NewRecorder()
			NewEngagementRouter(ts.newService(nil, nil, nil, nil)).ServeHTTP(w, req)

			ts.Equal(tt.expected, w.Code)
			if tt.body != "" {
				ts.Equal(tt.body, w.Body.String())
			}
		})
	}
}
