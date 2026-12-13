package sender

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeProvider answers with the status and body, and keeps what it was sent.
func fakeProvider(t *testing.T, status int, body string, got *map[string]interface{}, headers *http.Header) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*headers = r.Header.Clone()
		require.NoError(t, json.NewDecoder(r.Body).Decode(got))
		(*got)["_path"] = r.URL.Path
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

var testMessage = Message{ID: "msg-1", To: "+2348012345601", Body: "Thank you", Template: &Template{Name: "receipt_v1", Params: []string{"2 x Maggi", "₦500.00"}}}

func TestWhatsAppSend(t *testing.T) {
	type expected struct {
		id  string
		err string
	}
	tests := []struct {
		name     string
		status   int
		body     string
		expected expected
	}{
		{name: "returns the provider message ID", status: http.StatusOK, body: `{"messages":[{"id":"wamid.1"}]}`, expected: expected{id: "wamid.1"}},
		{name: "a refusal names the status and code, not the number", status: http.StatusBadRequest, body: `{"error":{"code":131026,"message":"Recipient +2348012345601 failed"}}`, expected: expected{err: "meta status 400 code 131026"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]interface{}
			var headers http.Header
			srv := fakeProvider(t, tt.status, tt.body, &got, &headers)

			id, err := NewWhatsApp("token-1", "phone-id-1", WithBaseURL(srv.URL)).Send(context.Background(), testMessage)

			assert.Equal(t, "/phone-id-1/messages", got["_path"])
			assert.Equal(t, "Bearer token-1", headers.Get("Authorization"))
			assert.Equal(t, "2348012345601", got["to"])
			assert.Equal(t, "whatsapp", got["messaging_product"])
			assert.Equal(t, "template", got["type"])
			assert.Equal(t, "receipt_v1", got["template"].(map[string]interface{})["name"])
			assert.Equal(t, tt.expected.id, id)
			if tt.expected.err != "" {
				assert.ErrorIs(t, err, ErrProvider)
				assert.ErrorContains(t, err, tt.expected.err)
				assert.NotContains(t, err.Error(), "8012345601")
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestTermiiSend(t *testing.T) {
	type expected struct {
		id  string
		err string
	}
	tests := []struct {
		name     string
		status   int
		body     string
		expected expected
	}{
		{name: "returns the provider message ID", status: http.StatusOK, body: `{"message_id":"tm-1","message":"Successfully Sent"}`, expected: expected{id: "tm-1"}},
		{name: "a refusal names the status only", status: http.StatusUnauthorized, body: `{"message":"invalid key"}`, expected: expected{err: "termii status 401"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]interface{}
			var headers http.Header
			srv := fakeProvider(t, tt.status, tt.body, &got, &headers)

			id, err := NewTermii("key-1", "SampleShop", WithBaseURL(srv.URL)).Send(context.Background(), testMessage)

			assert.Equal(t, "/api/sms/send", got["_path"])
			assert.Equal(t, "2348012345601", got["to"])
			assert.Equal(t, "SampleShop", got["from"])
			assert.Equal(t, "key-1", got["api_key"])
			assert.Equal(t, tt.expected.id, id)
			if tt.expected.err != "" {
				assert.ErrorIs(t, err, ErrProvider)
				assert.ErrorContains(t, err, tt.expected.err)
				return
			}
			assert.NoError(t, err)
		})
	}
}
