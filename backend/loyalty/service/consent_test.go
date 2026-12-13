package service

import (
	"context"
	"net/http"
	"time"
)

// consentHistory counts a customer's consent history rows for a channel and source.
func (ts *TestSuiteData) consentHistory(local, channel, source string) int {
	return ts.countRows(`
		SELECT      COUNT(*)
		FROM        consent_history h
		INNER JOIN  customers c
		    ON      c.id = h.customer_id
		WHERE       c.phone_number  = $1
		    AND     h.channel       = $2
		    AND     h.source        = $3`,
		toE164(local),
		channel,
		source,
	)
}

// consentOf returns the customer's consent for a channel from their summary, or nil when never given.
func (ts *TestSuiteData) consentOf(local, channel string) map[string]interface{} {
	consent, _ := ts.balanceOf(local)["consent"].(map[string]interface{})
	c, _ := consent[channel].(map[string]interface{})
	return c
}

func (ts *TestSuiteData) setConsent(local, header, key string, body map[string]interface{}) int {
	return ts.doRequestWithKey(http.MethodPut, "/api/v1/customers/"+local+"/consent", body, header, key).Code
}

func (ts *TestSuiteData) TestSetConsent() {
	type args struct {
		header  string
		key     string
		body    map[string]interface{}
		unknown bool
	}
	type expected struct {
		status  int
		code    string
		granted interface{}
		source  string
		history int
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(local string)
		expected   expected
	}{
		{
			name:     "a till records WhatsApp consent",
			args:     args{header: "X-DEVICE-KEY", key: testDeviceKey, body: map[string]interface{}{"channel": "whatsapp", "granted": true}},
			expected: expected{status: http.StatusOK, granted: true, source: "till", history: 1},
		},
		{
			name: "the owner turns it off with a note",
			args: args{header: "X-OWNER-KEY", key: testOwnerKey, body: map[string]interface{}{"channel": "whatsapp", "granted": false, "note": "asked by phone"}},
			beforeTest: func(local string) {
				ts.Require().Equal(http.StatusOK, ts.setConsent(local, "X-DEVICE-KEY", testDeviceKey, map[string]interface{}{"channel": "whatsapp", "granted": true}))
			},
			expected: expected{status: http.StatusOK, granted: false, source: "owner", history: 1},
		},
		{
			name: "the same choice again adds no history",
			args: args{header: "X-DEVICE-KEY", key: testDeviceKey, body: map[string]interface{}{"channel": "whatsapp", "granted": true}},
			beforeTest: func(local string) {
				ts.Require().Equal(http.StatusOK, ts.setConsent(local, "X-DEVICE-KEY", testDeviceKey, map[string]interface{}{"channel": "whatsapp", "granted": true}))
			},
			expected: expected{status: http.StatusOK, granted: true, source: "till", history: 1},
		},
		{
			name:     "refuses an unknown channel",
			args:     args{header: "X-OWNER-KEY", key: testOwnerKey, body: map[string]interface{}{"channel": "email", "granted": true}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
		{
			name:     "refuses a missing choice",
			args:     args{header: "X-OWNER-KEY", key: testOwnerKey, body: map[string]interface{}{"channel": "sms"}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
		{
			name:     "refuses an unknown customer",
			args:     args{header: "X-OWNER-KEY", key: testOwnerKey, body: map[string]interface{}{"channel": "sms", "granted": true}, unknown: true},
			expected: expected{status: http.StatusNotFound, code: "not_found"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			local := ts.newCustomerWithPoints(0)
			if tt.beforeTest != nil {
				tt.beforeTest(local)
			}
			target := local
			if tt.args.unknown {
				target = randomLocalPhone()
			}

			w := ts.doRequestWithKey(http.MethodPut, "/api/v1/customers/"+target+"/consent", tt.args.body, tt.args.header, tt.args.key)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				ts.Nil(ts.consentOf(local, "sms"))
				return
			}
			channel := tt.args.body["channel"].(string)
			consent := ts.consentOf(local, channel)
			ts.Equal(tt.expected.granted, consent["granted"])
			ts.Equal(tt.expected.source, consent["source"])
			ts.Equal(tt.expected.history, ts.consentHistory(local, channel, tt.expected.source))
		})
	}
}

func (ts *TestSuiteData) TestReceiveInboundMessage() {
	type args struct {
		text    string
		channel string
		unknown bool
		resend  bool
	}
	type expected struct {
		action  string
		granted interface{}
		history int
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(local string)
		expected   expected
	}{
		{
			name:     "STOP turns WhatsApp off at once and keeps the change in history",
			args:     args{text: "STOP", channel: "whatsapp"},
			expected: expected{action: "opted_out", granted: false, history: 1},
		},
		{
			name:     "stop in lower case with a full stop works too",
			args:     args{text: " stop. ", channel: "whatsapp"},
			expected: expected{action: "opted_out", granted: false, history: 1},
		},
		{
			name: "START after STOP turns it back on",
			args: args{text: "START", channel: "whatsapp"},
			beforeTest: func(local string) {
				ts.inbound(local, "STOP", "whatsapp", newKey())
			},
			expected: expected{action: "opted_in", granted: true, history: 2},
		},
		{
			name:     "STOP on SMS leaves WhatsApp alone",
			args:     args{text: "STOP", channel: "sms"},
			expected: expected{action: "opted_out", granted: true, history: 0},
		},
		{
			name:     "other replies change nothing",
			args:     args{text: "Please stop by my house", channel: "whatsapp"},
			expected: expected{action: "ignored", granted: true, history: 0},
		},
		{
			name:     "the same provider message twice counts once",
			args:     args{text: "STOP", channel: "whatsapp", resend: true},
			expected: expected{action: "opted_out", granted: false, history: 1},
		},
		{
			name:     "a number with no customer is ignored",
			args:     args{text: "STOP", channel: "whatsapp", unknown: true},
			expected: expected{action: "ignored", granted: true, history: 0},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			local := ts.newCustomerWithPoints(0)
			ts.Require().Equal(http.StatusOK, ts.setConsent(local, "X-DEVICE-KEY", testDeviceKey, map[string]interface{}{"channel": "whatsapp", "granted": true}))
			if tt.beforeTest != nil {
				tt.beforeTest(local)
			}
			from := local
			if tt.args.unknown {
				from = randomLocalPhone()
			}

			messageID := newKey()
			if tt.args.resend {
				ts.inbound(from, tt.args.text, tt.args.channel, messageID)
			}
			body := ts.inbound(from, tt.args.text, tt.args.channel, messageID)

			ts.Equal(tt.expected.action, body["action"])
			consent := ts.consentOf(local, "whatsapp")
			ts.Equal(tt.expected.granted, consent["granted"])
			ts.Equal(tt.expected.history, ts.consentHistory(local, "whatsapp", "inbound_message"))
			changedAt, err := time.Parse(time.RFC3339Nano, consent["changed_at"].(string))
			ts.Require().NoError(err)
			ts.WithinDuration(time.Now(), changedAt, time.Minute)
		})
	}

	ts.Run("a name sent in reply to a name request is saved with one bonus", func() {
		local := ts.newCustomerWithPoints(0)
		_, err := testPool.Exec(context.Background(), `
			WITH ev AS (
			    INSERT INTO outbox_events (event_type, aggregate_id, payload)
			    VALUES      ('transaction.created', gen_random_uuid(), '{}')
			    RETURNING   id
			)
			INSERT INTO messages (outbox_event_id, customer_id, kind, body, status)
			SELECT      ev.id, c.id, 'name_request', 'Reply with your name', 'sent'
			FROM        ev, customers c
			WHERE       c.phone_number = $1`,
			toE164(local),
		)
		ts.Require().NoError(err)

		ts.Equal("name_saved", ts.inbound(local, "Sample Household", "whatsapp", newKey())["action"])
		ts.Equal("ignored", ts.inbound(local, "Another Name", "whatsapp", newKey())["action"], "a second reply changes nothing")

		summary := ts.balanceOf(local)
		ts.Equal("Sample Household", summary["customer"].(map[string]interface{})["full_name"])
		ts.EqualValues(50, summary["points_balance"])
		ts.Equal(1, ts.countRows(`
			SELECT      COUNT(*)
			FROM        loyalty_ledger l
			INNER JOIN  customers c
			    ON      c.id = l.customer_id
			WHERE       c.phone_number  = $1
			    AND     l.reason        = 'milestone_bonus'`,
			toE164(local),
		))
	})

	ts.Run("only the keyword is stored, never the message text", func() {
		local := ts.newCustomerWithPoints(0)
		ts.inbound(local, "Please stop by my house", "sms", newKey())
		var columns int
		err := testPool.QueryRow(context.Background(), `
			SELECT      COUNT(*)
			FROM        information_schema.columns
			WHERE       table_name  = 'inbound_messages'
			    AND     column_name IN ('text', 'body', 'from', 'phone_number')`,
		).Scan(&columns)
		ts.Require().NoError(err)
		ts.Equal(0, columns)
	})
}

// inbound passes a reply from the stored international form of the number, as providers send it.
func (ts *TestSuiteData) inbound(local, text, channel, messageID string) map[string]interface{} {
	w := ts.doRequest(http.MethodPost, "/api/v1/messages/inbound", map[string]interface{}{
		"provider_message_id": messageID,
		"channel":             channel,
		"from":                "234" + local[1:],
		"text":                text,
	})
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return ts.decode(w)
}
