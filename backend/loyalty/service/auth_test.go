package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/stretchr/testify/mock"

	"provisions-loyalty/lib/devicekey"
	"provisions-loyalty/lib/ratelimit"
	mockRatelimit "provisions-loyalty/lib/ratelimit/mocks"
)

// testDeviceID returns the ID of the till that owns testDeviceKey, which is its rate limit key.
func (ts *TestSuiteData) testDeviceID() string {
	var id string
	err := testPool.QueryRow(context.Background(), "SELECT id::text FROM devices WHERE key_hash = $1", devicekey.Hash(testDeviceKey)).Scan(&id)
	ts.Require().NoError(err)
	return id
}

// syncWith sends one walk-in sale from the test till through a router using the limiter.
func (ts *TestSuiteData) syncWith(limiter ratelimit.ILimiter) *httptest.ResponseRecorder {
	sale := newSale("", 1_055_000, standardLines()...)
	w := httptest.NewRecorder()
	body := map[string]interface{}{"transactions": []interface{}{sale}}
	req := ts.jsonRequest(http.MethodPost, "/api/v1/transactions/sync", body)
	req.Header.Set("X-DEVICE-KEY", testDeviceKey)
	newTestRouter(limiter).ServeHTTP(w, req)
	return w
}

func (ts *TestSuiteData) TestRequireDevice() {
	type args struct {
		allowed    bool
		retryAfter int
		err        error
	}
	type expected struct {
		status     int
		retryAfter string
		saved      bool
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{
			name:     "a till under its limit is let through",
			args:     args{allowed: true},
			expected: expected{status: http.StatusOK, saved: true},
		},
		{
			name:     "a till over its limit gets 429 with Retry-After",
			args:     args{allowed: false, retryAfter: 42},
			expected: expected{status: http.StatusTooManyRequests, retryAfter: "42"},
		},
		{
			name:     "a sale still goes through when Redis is down",
			args:     args{allowed: true, err: errors.New("dial tcp: connection refused")},
			expected: expected{status: http.StatusOK, saved: true},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			limiter := mockRatelimit.NewILimiter(ts.T())
			limiter.On("Allow", mock.Anything, ts.testDeviceID()).Return(tt.args.allowed, tt.args.retryAfter, tt.args.err).Once()

			w := ts.syncWith(limiter)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			ts.Equal(tt.expected.retryAfter, w.Header().Get("Retry-After"))
			if tt.expected.saved {
				results := ts.decode(w)["results"].([]interface{})
				ts.Equal("created", results[0].(map[string]interface{})["status"])
			}
		})
	}

	ts.Run("no limiter means no limit", func() {
		ts.Equal(http.StatusOK, ts.syncWith(nil).Code)
	})
}
