package service

import (
	"net/http"
	"net/http/httptest"

	"github.com/gofrs/uuid"
)

type orderFixture struct {
	SupplierID int64
	OrderID    string
	LineIDs    []int64
	SKUs       []string
}

// newSupplier adds a supplier and returns its ID.
func (ts *TestSuiteData) newSupplier() int64 {
	w := ts.doRequest(http.MethodPost, "/api/v1/suppliers", map[string]interface{}{"name": ts.uniqueName("Sample Supplier"), "email": "example123@example.com"})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return int64(ts.decode(w)["id"].(float64))
}

// newWeighedProduct adds a weighed product sold by the kilo, bought in 10 kg cartons.
func (ts *TestSuiteData) newWeighedProduct() string {
	sku := randomSKU()
	w := ts.doRequest(http.MethodPost, "/api/v1/products", map[string]interface{}{
		"sku":             sku,
		"name":            "Sample Chicken",
		"category":        "test",
		"unit_type":       "weight_grams",
		"unit_price_kobo": 450_000,
		"pack_sizes":      []map[string]interface{}{{"name": "carton 10kg", "quantity_or_grams": 10_000}},
	})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return sku
}

// newOrder creates a purchase order for 20 cartons at 3,000,000 kobo each, optionally sent to the supplier.
func (ts *TestSuiteData) newOrder(send bool) orderFixture {
	f := orderFixture{SupplierID: ts.newSupplier(), SKUs: []string{ts.newWeighedProduct()}}
	w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders", map[string]interface{}{
		"supplier_id": f.SupplierID,
		"lines": []map[string]interface{}{
			{"sku": f.SKUs[0], "pack_name": "carton 10kg", "quantity_ordered": 20, "unit_cost_kobo": 3_000_000},
		},
	})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	body := ts.decode(w)
	f.OrderID = body["id"].(string)
	for _, l := range body["lines"].([]interface{}) {
		f.LineIDs = append(f.LineIDs, int64(l.(map[string]interface{})["id"].(float64)))
	}
	if send {
		w = ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/order", nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	}
	return f
}

func (ts *TestSuiteData) receive(f orderFixture, key string, cartons int64) *httptest.ResponseRecorder {
	return ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/receive", map[string]interface{}{
		"idempotency_key": key,
		"lines":           []map[string]interface{}{{"line_id": f.LineIDs[0], "quantity": cartons}},
	})
}

func newKey() string {
	return uuid.Must(uuid.NewV4()).String()
}

func (ts *TestSuiteData) TestCreateSupplier() {
	existing := ts.uniqueName("Sample Supplier")
	ts.doRequest(http.MethodPost, "/api/v1/suppliers", map[string]interface{}{"name": existing, "email": "example123@example.com"})

	type args struct {
		body map[string]interface{}
	}
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(body map[string]interface{})
	}{
		{
			name:     "saves a supplier with its phone in E.164",
			args:     args{body: map[string]interface{}{"name": ts.uniqueName("Sample Supplier"), "phone_number": "08012345601", "lead_time_days": 3}},
			expected: expected{status: http.StatusCreated},
			expectedFn: func(body map[string]interface{}) {
				ts.Equal("+2348012345601", body["phone_number"])
				ts.EqualValues(3, body["lead_time_days"])
			},
		},
		{
			name:     "refuses a duplicate name",
			args:     args{body: map[string]interface{}{"name": existing, "email": "example124@example.com"}},
			expected: expected{status: http.StatusConflict, code: "supplier_exists"},
		},
		{
			name:     "needs a phone number or an email to reach the vendor",
			args:     args{body: map[string]interface{}{"name": ts.uniqueName("Sample Supplier")}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
		{
			name:     "refuses a bad phone number",
			args:     args{body: map[string]interface{}{"name": ts.uniqueName("Sample Supplier"), "phone_number": "12345"}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			w := ts.doRequest(http.MethodPost, "/api/v1/suppliers", tt.args.body)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			}
			if tt.expectedFn != nil {
				tt.expectedFn(body)
			}
		})
	}
}

func (ts *TestSuiteData) TestCreatePurchaseOrder() {
	supplierID := ts.newSupplier()
	sku := ts.newWeighedProduct()

	type args struct {
		body map[string]interface{}
	}
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(body map[string]interface{})
	}{
		{
			name: "saves a draft with pack quantity copied from the pack size",
			args: args{body: map[string]interface{}{
				"supplier_id": supplierID,
				"lines":       []map[string]interface{}{{"sku": sku, "pack_name": "carton 10kg", "quantity_ordered": 20, "unit_cost_kobo": 3_000_000}},
			}},
			expected: expected{status: http.StatusCreated},
			expectedFn: func(body map[string]interface{}) {
				ts.Equal("draft", body["status"])
				line := body["lines"].([]interface{})[0].(map[string]interface{})
				ts.EqualValues(10_000, line["pack_quantity"])
				ts.EqualValues(20, line["quantity_ordered"])
			},
		},
		{
			name: "refuses an unknown sku",
			args: args{body: map[string]interface{}{
				"supplier_id": supplierID,
				"lines":       []map[string]interface{}{{"sku": randomSKU(), "quantity_ordered": 1}},
			}},
			expected: expected{status: http.StatusBadRequest, code: "unknown_product"},
		},
		{
			name: "refuses an unknown pack size",
			args: args{body: map[string]interface{}{
				"supplier_id": supplierID,
				"lines":       []map[string]interface{}{{"sku": sku, "pack_name": "pallet", "quantity_ordered": 1}},
			}},
			expected: expected{status: http.StatusBadRequest, code: "unknown_product"},
		},
		{
			name: "refuses an unknown supplier",
			args: args{body: map[string]interface{}{
				"supplier_id": 999_999_999,
				"lines":       []map[string]interface{}{{"sku": sku, "quantity_ordered": 1}},
			}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders", tt.args.body)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			}
			if tt.expectedFn != nil {
				tt.expectedFn(body)
			}
		})
	}
}

func (ts *TestSuiteData) TestReplaceOrderLines() {
	type args struct {
		send     bool
		received int64
	}
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "changes a draft", args: args{}, expected: expected{status: http.StatusOK}},
		{name: "refuses an order already sent", args: args{send: true}, expected: expected{status: http.StatusConflict, code: "order_not_editable"}},
		{name: "refuses a received order", args: args{send: true, received: 20}, expected: expected{status: http.StatusConflict, code: "order_not_editable"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(tt.args.send)
			if tt.args.received > 0 {
				ts.Require().Equal(http.StatusOK, ts.receive(f, newKey(), tt.args.received).Code)
			}

			w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+f.OrderID+"/lines", map[string]interface{}{
				"lines": []map[string]interface{}{{"sku": f.SKUs[0], "quantity_ordered": 5_000, "unit_cost_kobo": 3_100}},
			})
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
			}
		})
	}
}

func (ts *TestSuiteData) TestReceivePurchaseOrder() {
	type args struct {
		send      bool
		receipts  []int64
		sameKey   bool
		priorCost int64
	}
	type expected struct {
		status  int
		code    string
		state   string
		grams   float64
		avgCost float64
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(f orderFixture)
		expected   expected
	}{
		{
			name:     "full delivery adds 200,000 g and closes the order",
			args:     args{send: true, receipts: []int64{20}},
			expected: expected{status: http.StatusOK, state: "received", grams: 200_000, avgCost: 300_000},
		},
		{
			name:     "short delivery leaves the order part received",
			args:     args{send: true, receipts: []int64{12}},
			expected: expected{status: http.StatusOK, state: "part_received", grams: 120_000, avgCost: 300_000},
		},
		{
			name:     "resending the same receipt changes nothing",
			args:     args{send: true, receipts: []int64{5, 5}, sameKey: true},
			expected: expected{status: http.StatusOK, state: "part_received", grams: 50_000, avgCost: 300_000},
		},
		{
			name: "average cost weighs old stock against the delivery",
			args: args{send: true, receipts: []int64{10}},
			beforeTest: func(f orderFixture) {
				// 100 kg already on hand at 2,400 naira per kg
				ts.Require().Equal(http.StatusOK, ts.receive(ts.seedCost(f.SKUs[0], 10, 2_400_000), newKey(), 10).Code)
			},
			// (240,000 x 100 kg + 300,000 x 100 kg) / 200 kg
			expected: expected{status: http.StatusOK, state: "part_received", grams: 200_000, avgCost: 270_000},
		},
		{
			name:     "refuses more than is outstanding",
			args:     args{send: true, receipts: []int64{21}},
			expected: expected{status: http.StatusConflict, code: "over_receipt", grams: 0},
		},
		{
			name:     "refuses a draft order",
			args:     args{receipts: []int64{1}},
			expected: expected{status: http.StatusConflict, code: "order_not_receivable", grams: 0},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(tt.args.send)
			if tt.beforeTest != nil {
				tt.beforeTest(f)
			}

			key := newKey()
			var w *httptest.ResponseRecorder
			for _, cartons := range tt.args.receipts {
				if !tt.args.sameKey {
					key = newKey()
				}
				w = ts.receive(f, key, cartons)
			}
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			} else {
				ts.Equal(tt.expected.state, body["status"])
			}

			stock := ts.stockOf(f.SKUs[0])
			ts.Equal(tt.expected.grams, stock["quantity_on_hand"])
			if tt.expected.avgCost > 0 {
				ts.Equal(tt.expected.avgCost, stock["average_cost_kobo"])
				ts.Equal(tt.expected.avgCost*tt.expected.grams/1000, stock["stock_value_kobo"])
			}
		})
	}
}

// seedCost receives stock for a product on a separate order at the given carton cost.
func (ts *TestSuiteData) seedCost(sku string, cartons, cartonCost int64) orderFixture {
	f := orderFixture{SupplierID: ts.newSupplier(), SKUs: []string{sku}}
	w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders", map[string]interface{}{
		"supplier_id": f.SupplierID,
		"lines":       []map[string]interface{}{{"sku": sku, "pack_name": "carton 10kg", "quantity_ordered": cartons, "unit_cost_kobo": cartonCost}},
	})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	body := ts.decode(w)
	f.OrderID = body["id"].(string)
	f.LineIDs = []int64{int64(body["lines"].([]interface{})[0].(map[string]interface{})["id"].(float64))}
	ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/order", nil).Code)
	return f
}

func (ts *TestSuiteData) TestReturnToSupplier() {
	type args struct {
		cartons int64
	}
	type expected struct {
		status int
		code   string
		grams  float64
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "takes returned cartons out of stock with the reason", args: args{cartons: 2}, expected: expected{status: http.StatusOK, grams: 80_000}},
		{name: "refuses more than was received", args: args{cartons: 11}, expected: expected{status: http.StatusConflict, code: "over_return", grams: 100_000}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(true)
			ts.Require().Equal(http.StatusOK, ts.receive(f, newKey(), 10).Code)

			w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/returns", map[string]interface{}{
				"idempotency_key": newKey(),
				"lines":           []map[string]interface{}{{"line_id": f.LineIDs[0], "quantity": tt.args.cartons, "reason": "thawed in transit"}},
			})
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
			} else {
				ts.Equal(1, ts.countRows(
					"SELECT COUNT(*) FROM stock_movements WHERE reference = $1 AND movement_type = 'returned' AND reason = 'thawed in transit'", f.OrderID))
			}
			ts.Equal(tt.expected.grams, ts.stockOf(f.SKUs[0])["quantity_on_hand"])
		})
	}
}

func (ts *TestSuiteData) TestListPurchaseOrders() {
	listed := func(status, id string) map[string]interface{} {
		w := ts.doRequest(http.MethodGet, "/api/v1/purchase-orders?status="+status, nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		for _, o := range ts.decode(w)["orders"].([]interface{}) {
			if o.(map[string]interface{})["id"] == id {
				return o.(map[string]interface{})
			}
		}
		return nil
	}

	tests := []struct {
		name     string
		send     bool
		expected string
	}{
		{name: "a draft is listed under drafts with its total cost", send: false, expected: "draft"},
		{name: "a sent order is listed as open, waiting for delivery", send: true, expected: "open"},
	}
	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(tt.send)
			o := listed(tt.expected, f.OrderID)
			ts.Require().NotNil(o)
			ts.Equal(60_000_000.0, o["total_cost_kobo"])
			ts.Nil(listed("done", f.OrderID))
		})
	}
}

func (ts *TestSuiteData) TestCancelPurchaseOrder() {
	tests := []struct {
		name       string
		beforeTest func(f orderFixture)
		send       bool
		expected   int
	}{
		{name: "a draft can be cancelled", expected: http.StatusOK},
		{name: "a sent order can be cancelled before anything arrives, and leaves the receiving screen", send: true, expected: http.StatusOK},
		{
			name: "an order that has started arriving can't be cancelled",
			send: true,
			beforeTest: func(f orderFixture) {
				ts.receiveBatch(f, 1, 30)
			},
			expected: http.StatusConflict,
		},
	}
	for _, tt := range tests {
		ts.Run(tt.name, func() {
			f := ts.newOrder(tt.send)
			if tt.beforeTest != nil {
				tt.beforeTest(f)
			}
			w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/cancel", nil)
			ts.Require().Equal(tt.expected, w.Code, w.Body.String())
			if tt.expected == http.StatusOK {
				ts.Equal("cancelled", ts.decode(w)["status"])
				ts.NotContains(ts.doRequest(http.MethodGet, "/api/v1/receiving/orders", nil).Body.String(), f.OrderID)
			}
		})
	}
}
