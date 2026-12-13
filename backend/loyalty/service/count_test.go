package service

import (
	"net/http"
	"net/http/httptest"
)

// newUnitProduct adds a product sold by the item.
func (ts *TestSuiteData) newUnitProduct() string {
	sku := randomSKU()
	w := ts.doRequest(http.MethodPost, "/api/v1/products", map[string]interface{}{
		"sku":             sku,
		"name":            "Sample Seasoning",
		"category":        "test",
		"unit_type":       "unit",
		"unit_price_kobo": 25_000,
	})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return sku
}

// stockedChicken adds a weighed product with 100 kg received at 300,000 kobo per kg.
func (ts *TestSuiteData) stockedChicken() string {
	sku := ts.newWeighedProduct()
	ts.receiveBatch(ts.seedCost(sku, 10, 3_000_000), 10, 30)
	return sku
}

// startCount opens a count of the SKUs and returns its ID.
func (ts *TestSuiteData) startCount(skus ...string) string {
	w := ts.doRequest(http.MethodPost, "/api/v1/stock-counts", map[string]interface{}{"skus": skus})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return ts.decode(w)["id"].(string)
}

// countLines returns a count's lines by SKU.
func (ts *TestSuiteData) countLines(id string) map[string]map[string]interface{} {
	w := ts.doRequest(http.MethodGet, "/api/v1/stock-counts/"+id, nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	lines := map[string]map[string]interface{}{}
	for _, raw := range ts.decode(w)["lines"].([]interface{}) {
		l := raw.(map[string]interface{})
		lines[l["sku"].(string)] = l
	}
	return lines
}

func (ts *TestSuiteData) enterCount(id, sku string, counted interface{}) *httptest.ResponseRecorder {
	return ts.doRequest(http.MethodPut, "/api/v1/stock-counts/"+id+"/lines", map[string]interface{}{
		"lines": []map[string]interface{}{{"sku": sku, "counted": counted}},
	})
}

func (ts *TestSuiteData) countAction(id, action string) *httptest.ResponseRecorder {
	return ts.doRequest(http.MethodPost, "/api/v1/stock-counts/"+id+"/"+action, nil)
}

func (ts *TestSuiteData) TestStartStockCount() {
	type args struct {
		body func(skus []string) map[string]interface{}
	}
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(id string, skus []string)
	}{
		{
			name:     "freezes the expected quantity of 5 items",
			args:     args{body: func(skus []string) map[string]interface{} { return map[string]interface{}{"skus": skus} }},
			expected: expected{status: http.StatusCreated},
			expectedFn: func(id string, skus []string) {
				ts.sell(skus[0], 30_000)
				lines := ts.countLines(id)
				ts.Len(lines, 5)
				for _, sku := range skus {
					ts.EqualValues(100_000, lines[sku]["expected_quantity"])
					ts.Nil(lines[sku]["counted_quantity"])
				}
			},
		},
		{
			name: "counts every active item",
			args: args{body: func([]string) map[string]interface{} {
				return map[string]interface{}{"all": true}
			}},
			expected: expected{status: http.StatusCreated},
			expectedFn: func(id string, skus []string) {
				ts.Contains(ts.countLines(id), skus[4])
			},
		},
		{
			name: "refuses an unknown sku",
			args: args{body: func(skus []string) map[string]interface{} {
				return map[string]interface{}{"skus": []string{skus[0], "UNKNOWN-SKU-1"}}
			}},
			expected: expected{status: http.StatusBadRequest, code: "unknown_product"},
		},
		{
			name:     "refuses a count with no items",
			args:     args{body: func([]string) map[string]interface{} { return map[string]interface{}{} }},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			skus := make([]string, 5)
			for i := range skus {
				skus[i] = ts.newWeighedProduct()
				ts.sell(skus[i], -100_000)
			}

			w := ts.doRequest(http.MethodPost, "/api/v1/stock-counts", tt.args.body(skus))
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			}
			if tt.expectedFn != nil {
				tt.expectedFn(body["id"].(string), skus)
			}
		})
	}
}

func (ts *TestSuiteData) TestRecordCounts() {
	type args struct {
		weighed bool
		counted interface{}
		closed  bool
		other   bool
	}
	type expected struct {
		status  int
		code    string
		counted float64
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "kg with decimals is stored in grams", args: args{weighed: true, counted: "12.345"}, expected: expected{status: http.StatusOK, counted: 12_345}},
		{name: "kg as a JSON number is stored in grams", args: args{weighed: true, counted: 7.5}, expected: expected{status: http.StatusOK, counted: 7_500}},
		{name: "whole items are stored as they are", args: args{counted: 12}, expected: expected{status: http.StatusOK, counted: 12}},
		{name: "refuses part of an item", args: args{counted: "3.5"}, expected: expected{status: http.StatusBadRequest, code: "invalid_count"}},
		{name: "refuses a negative weight", args: args{weighed: true, counted: "-1"}, expected: expected{status: http.StatusBadRequest, code: "invalid_count"}},
		{name: "refuses an item not in the count", args: args{counted: 1, other: true}, expected: expected{status: http.StatusBadRequest, code: "not_in_count"}},
		{name: "refuses a closed count", args: args{counted: 1, closed: true}, expected: expected{status: http.StatusConflict, code: "count_not_open"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newUnitProduct()
			if tt.args.weighed {
				sku = ts.newWeighedProduct()
			}
			id := ts.startCount(sku)
			if tt.args.closed {
				ts.Require().Equal(http.StatusOK, ts.countAction(id, "close").Code)
			}
			if tt.args.other {
				sku = ts.newUnitProduct()
			}

			w := ts.enterCount(id, sku, tt.args.counted)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				return
			}
			ts.Equal(tt.expected.counted, ts.countLines(id)[sku]["counted_quantity"])
		})
	}
}

func (ts *TestSuiteData) TestCloseStockCount() {
	ts.Run("works out differences against the frozen expected quantity", func() {
		counted, uncounted := ts.stockedChicken(), ts.stockedChicken()
		id := ts.startCount(counted, uncounted)
		ts.sell(counted, 10_000)
		ts.Require().Equal(http.StatusOK, ts.enterCount(id, counted, "88").Code)

		w := ts.countAction(id, "close")
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal("closed", ts.decode(w)["status"])
		lines := ts.countLines(id)
		ts.EqualValues(-12_000, lines[counted]["difference"])
		ts.Nil(lines[uncounted]["difference"])
	})

	ts.Run("refuses closing twice", func() {
		id := ts.startCount(ts.newUnitProduct())
		ts.Require().Equal(http.StatusOK, ts.countAction(id, "close").Code)

		w := ts.countAction(id, "close")
		ts.Equal(http.StatusConflict, w.Code)
		ts.Equal("count_not_open", ts.decode(w)["error"])
	})
}

func (ts *TestSuiteData) TestApproveStockCount() {
	type args struct {
		closed   bool
		approved bool
	}
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(id, short, exact string)
	}{
		{
			name:     "writes one counted movement per item that differs and saves its value",
			args:     args{closed: true},
			expected: expected{status: http.StatusOK},
			expectedFn: func(id, short, exact string) {
				// 100 kg frozen, 10 kg sold during the count, 88 kg counted
				ts.EqualValues(78_000, ts.stockOf(short)["quantity_on_hand"])
				ts.EqualValues(100_000, ts.stockOf(exact)["quantity_on_hand"])
				ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM stock_movements WHERE reference = $1 AND movement_type = 'counted'", id))

				lines := ts.countLines(id)
				ts.EqualValues(-3_600_000, lines[short]["value_kobo"])
				ts.EqualValues(300_000, lines[short]["unit_cost_kobo"])
				ts.EqualValues(0, lines[exact]["value_kobo"])
			},
		},
		{
			name:     "refuses an open count",
			args:     args{},
			expected: expected{status: http.StatusConflict, code: "count_not_closed"},
		},
		{
			name:     "refuses approving twice",
			args:     args{closed: true, approved: true},
			expected: expected{status: http.StatusConflict, code: "count_not_closed"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			short, exact := ts.stockedChicken(), ts.stockedChicken()
			id := ts.startCount(short, exact)
			ts.sell(short, 10_000)
			ts.Require().Equal(http.StatusOK, ts.enterCount(id, short, "88").Code)
			ts.Require().Equal(http.StatusOK, ts.enterCount(id, exact, "100").Code)
			if tt.args.closed {
				ts.Require().Equal(http.StatusOK, ts.countAction(id, "close").Code)
			}
			if tt.args.approved {
				ts.Require().Equal(http.StatusOK, ts.countAction(id, "approve").Code)
			}

			w := ts.countAction(id, "approve")
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				return
			}
			ts.Equal("approved", ts.decode(w)["status"])
			tt.expectedFn(id, short, exact)
		})
	}
}
