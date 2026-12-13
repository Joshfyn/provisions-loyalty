package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
)

// newCustomerWithPoints creates a customer and gives them a starting balance. It returns the local phone.
func (ts *TestSuiteData) newCustomerWithPoints(points int64) string {
	local := randomLocalPhone()
	w := ts.doRequest(http.MethodPost, "/api/v1/customers/lookup-or-create", map[string]interface{}{"phone_number": local})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	if points > 0 {
		_, err := testPool.Exec(context.Background(), `
			INSERT INTO loyalty_ledger (customer_id, points_delta, reason, note)
			SELECT      id, $2, 'adjustment', 'test opening balance'
			FROM        customers
			WHERE       phone_number = $1`,
			toE164(local),
			points,
		)
		ts.Require().NoError(err)
	}
	return local
}

func (ts *TestSuiteData) redeem(local, key string, points int64) *httptest.ResponseRecorder {
	return ts.doRequestWithKey(http.MethodPost, "/api/v1/customers/"+local+"/redemptions",
		map[string]interface{}{"idempotency_key": key, "points": points}, "X-DEVICE-KEY", testDeviceKey)
}

// balanceOf reads the points balance from the customer summary.
func (ts *TestSuiteData) balanceOf(local string) map[string]interface{} {
	w := ts.doRequest(http.MethodGet, "/api/v1/customers/"+local+"/summary", nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return ts.decode(w)
}

func (ts *TestSuiteData) TestRedeemPoints() {
	type args struct {
		points  int64
		sameKey bool
		unknown bool
	}
	type expected struct {
		status  int
		code    string
		balance float64
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(local, key string)
		expected   expected
		expectedFn func(local, key string, body map[string]interface{})
	}{
		{
			name:     "spends points and shows them in the summary",
			args:     args{points: 30},
			expected: expected{status: http.StatusCreated, balance: 70},
			expectedFn: func(local, _ string, body map[string]interface{}) {
				ts.EqualValues(-30, body["entry"].(map[string]interface{})["points_delta"])
				recent := ts.balanceOf(local)["recent_points"].([]interface{})
				ts.EqualValues(-30, recent[0].(map[string]interface{})["points_delta"])
				ts.Equal("redemption", recent[0].(map[string]interface{})["reason"])
			},
		},
		{
			name: "a retry with the same key writes one row",
			args: args{points: 30},
			beforeTest: func(local, key string) {
				ts.Require().Equal(http.StatusCreated, ts.redeem(local, key, 30).Code)
			},
			expected: expected{status: http.StatusOK, balance: 70},
			expectedFn: func(_, key string, _ map[string]interface{}) {
				ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM loyalty_ledger WHERE idempotency_key = $1", key))
			},
		},
		{
			name: "refuses a key already used for a different amount",
			args: args{points: 40},
			beforeTest: func(local, key string) {
				ts.Require().Equal(http.StatusCreated, ts.redeem(local, key, 30).Code)
			},
			expected: expected{status: http.StatusConflict, code: "idempotency_conflict", balance: 70},
		},
		{
			name:     "refuses more than the balance",
			args:     args{points: 101},
			expected: expected{status: http.StatusConflict, code: "insufficient_points", balance: 100},
		},
		{
			name:     "refuses zero points",
			args:     args{points: 0},
			expected: expected{status: http.StatusBadRequest, code: "validation_error", balance: 100},
		},
		{
			name:     "refuses an unknown customer",
			args:     args{points: 1, unknown: true},
			expected: expected{status: http.StatusNotFound, code: "not_found", balance: 100},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			local := ts.newCustomerWithPoints(100)
			key := newKey()
			if tt.beforeTest != nil {
				tt.beforeTest(local, key)
			}

			target := local
			if tt.args.unknown {
				target = randomLocalPhone()
			}
			w := ts.redeem(target, key, tt.args.points)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			} else {
				ts.Equal(tt.expected.balance, body["points_balance"])
			}
			ts.Equal(tt.expected.balance, ts.balanceOf(local)["points_balance"])
			if tt.expectedFn != nil {
				tt.expectedFn(local, key, body)
			}
		})
	}

	ts.Run("two redemptions of 80 at the same moment: one wins, balance 20", func() {
		local := ts.newCustomerWithPoints(100)

		statuses := make([]int, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				statuses[i] = ts.redeem(local, newKey(), 80).Code
			}(i)
		}
		wg.Wait()

		ts.ElementsMatch([]int{http.StatusCreated, http.StatusConflict}, statuses)
		ts.EqualValues(20, ts.balanceOf(local)["points_balance"])
	})
}

func (ts *TestSuiteData) TestAdjustPoints() {
	type args struct {
		body   func(key string) map[string]interface{}
		header string
	}
	type expected struct {
		status  int
		code    string
		balance float64
	}
	adjust := func(points int64, reason interface{}) func(key string) map[string]interface{} {
		return func(key string) map[string]interface{} {
			body := map[string]interface{}{"idempotency_key": key, "points": points}
			if reason != nil {
				body["reason"] = reason
			}
			return body
		}
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(body map[string]interface{})
	}{
		{
			name:     "adds points with the reason saved",
			args:     args{body: adjust(25, "missed points on a receipt")},
			expected: expected{status: http.StatusCreated, balance: 125},
			expectedFn: func(body map[string]interface{}) {
				entry := body["entry"].(map[string]interface{})
				ts.Equal("adjustment", entry["reason"])
				ts.Equal("missed points on a receipt", entry["note"])
			},
		},
		{
			name:     "removes points",
			args:     args{body: adjust(-40, "points given twice")},
			expected: expected{status: http.StatusCreated, balance: 60},
		},
		{
			name:     "refuses no reason",
			args:     args{body: adjust(25, nil)},
			expected: expected{status: http.StatusBadRequest, code: "validation_error", balance: 100},
		},
		{
			name:     "refuses a blank reason",
			args:     args{body: adjust(25, "   ")},
			expected: expected{status: http.StatusBadRequest, code: "validation_error", balance: 100},
		},
		{
			name:     "refuses taking the balance below zero",
			args:     args{body: adjust(-101, "correction")},
			expected: expected{status: http.StatusConflict, code: "insufficient_points", balance: 100},
		},
		{
			name:     "refuses a till key",
			args:     args{body: adjust(25, "correction"), header: "X-DEVICE-KEY"},
			expected: expected{status: http.StatusUnauthorized, balance: 100},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			local := ts.newCustomerWithPoints(100)
			header, key := "X-OWNER-KEY", testOwnerKey
			if tt.args.header != "" {
				header, key = tt.args.header, testDeviceKey
			}

			w := ts.doRequestWithKey(http.MethodPost, "/api/v1/customers/"+local+"/adjustments", tt.args.body(newKey()), header, key)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			}
			if tt.expectedFn != nil {
				tt.expectedFn(body)
			}
			ts.Equal(tt.expected.balance, ts.balanceOf(local)["points_balance"])
		})
	}

	ts.Run("ledger rows can never be updated", func() {
		local := ts.newCustomerWithPoints(100)
		_, err := testPool.Exec(context.Background(), `
			UPDATE  loyalty_ledger
			SET     points_delta = 1
			WHERE   customer_id = (SELECT id FROM customers WHERE phone_number = $1)`,
			toE164(local),
		)
		ts.ErrorContains(err, "append-only")
	})
}
