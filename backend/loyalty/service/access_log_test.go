package service

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/mock"

	"provisions-loyalty/lib/ratelimit"
	mockRatelimit "provisions-loyalty/lib/ratelimit/mocks"
	clog "provisions-loyalty/logger"
)

// phonePattern finds Nigerian numbers in either stored or local form.
var phonePattern = regexp.MustCompile(`\+234[0-9]|\b0[789][01][0-9]{8}\b`)

// loggedRouter builds a router whose logs go to the returned buffer.
func (ts *TestSuiteData) loggedRouter(limiter ratelimit.ILimiter) (*gin.Engine, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	logger := clog.MustNew(ServiceName, "")
	logger.SetOutput(buf)

	return NewLoyaltyRouter(&LoyaltyService{
		DB:           testPool,
		Limiter:      limiter,
		Logger:       *logger,
		KoboPerPoint: 10_000,
		MaxClockSkew: 5 * time.Minute,
	}), buf
}

// linesWith returns the log lines that carry the request ID.
func linesWith(buf *bytes.Buffer, id string) []string {
	var lines []string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "requestID="+id) {
			lines = append(lines, line)
		}
	}
	return lines
}

func (ts *TestSuiteData) TestAccessLog() {
	local := ts.newCustomerWithPoints(0)

	type args struct {
		method    string
		path      string
		body      string
		header    string
		key       string
		requestID string
	}
	type expected struct {
		status    int
		sameID    bool
		lines     int
		route     string
		errorLine bool
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(limiter *mockRatelimit.ILimiter)
		expected   expected
	}{
		{
			name:     "makes a request ID and logs the route pattern, not the phone",
			args:     args{method: http.MethodGet, path: "/api/v1/customers/" + local + "/summary", header: "X-OWNER-KEY", key: testOwnerKey},
			expected: expected{status: http.StatusOK, lines: 1, route: "route=/api/v1/customers/:phone/summary"},
		},
		{
			name:     "keeps a request ID the caller sent",
			args:     args{method: http.MethodGet, path: "/api/v1/customers/" + toE164(local) + "/summary", header: "X-OWNER-KEY", key: testOwnerKey, requestID: "till-7.retry-2"},
			expected: expected{status: http.StatusOK, sameID: true, lines: 1, route: "route=/api/v1/customers/:phone/summary"},
		},
		{
			name:     "replaces a request ID that is not safe to log",
			args:     args{method: http.MethodGet, path: "/health", requestID: "08012345601 drop"},
			expected: expected{status: http.StatusOK, lines: 1, route: "route=/health"},
		},
		{
			name: "error lines carry the same ID as the access line",
			args: args{
				method: http.MethodPost,
				path:   "/api/v1/customers/lookup-or-create",
				body:   `{"phone_number":"` + local + `","full_name":"Sample Household 1"}`,
				header: "X-DEVICE-KEY",
				key:    testDeviceKey,
			},
			beforeTest: func(limiter *mockRatelimit.ILimiter) {
				// Redis down makes the auth step log an error for this request
				limiter.On("Allow", mock.Anything, mock.Anything).Return(true, 0, errors.New("dial tcp: connection refused")).Once()
			},
			expected: expected{status: http.StatusOK, lines: 2, route: "route=/api/v1/customers/lookup-or-create", errorLine: true},
		},
		{
			name:     "an unknown path is logged without the path",
			args:     args{method: http.MethodGet, path: "/api/v1/nothing/" + local},
			expected: expected{status: http.StatusNotFound, lines: 1, route: "route=unmatched"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			limiter := mockRatelimit.NewILimiter(ts.T())
			if tt.beforeTest != nil {
				tt.beforeTest(limiter)
			}
			router, buf := ts.loggedRouter(limiter)
			req := httptest.NewRequest(tt.args.method, tt.args.path, strings.NewReader(tt.args.body))
			req.Header.Set("Content-Type", "application/json")
			if tt.args.header != "" {
				req.Header.Set(tt.args.header, tt.args.key)
			}
			if tt.args.requestID != "" {
				req.Header.Set("X-Request-ID", tt.args.requestID)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			id := w.Header().Get("X-Request-ID")
			if tt.expected.sameID {
				ts.Equal(tt.args.requestID, id)
			} else {
				_, err := uuid.FromString(id)
				ts.NoError(err)
			}

			lines := linesWith(buf, id)
			ts.Len(lines, tt.expected.lines, buf.String())
			ts.Contains(strings.Join(lines, "\n"), tt.expected.route)
			if tt.expected.errorLine {
				ts.Contains(strings.Join(lines, "\n"), "level=error")
			}
			ts.Empty(phonePattern.FindAllString(buf.String(), -1), buf.String())
			ts.NotContains(buf.String(), "Sample Household 1")
			ts.NotContains(buf.String(), testDeviceKey)
		})
	}
}
