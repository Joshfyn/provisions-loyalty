package service

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// lagos is West Africa Time, which has no daylight saving.
var lagos = time.FixedZone("WAT", 3600)

// receiveBatch books cartons against the first line of an order, expiring after the given days.
func (ts *TestSuiteData) receiveBatch(f orderFixture, cartons int64, expiresInDays int) {
	w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+f.OrderID+"/receive", map[string]interface{}{
		"idempotency_key": newKey(),
		"lines": []map[string]interface{}{{
			"line_id":      f.LineIDs[0],
			"quantity":     cartons,
			"batch_number": fmt.Sprintf("B%d", expiresInDays),
			"expiry_date":  time.Now().In(lagos).AddDate(0, 0, expiresInDays).Format(time.DateOnly),
		}},
	})
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
}

// sell writes a sale movement for a product.
func (ts *TestSuiteData) sell(sku string, grams int64) {
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta)
		SELECT      id, 'sale', $2
		FROM        products
		WHERE       sku = $1`,
		sku,
		-grams,
	)
	ts.Require().NoError(err)
}

// expiringFor returns the expiring list for one SKU as batch number to quantity, in list order.
func (ts *TestSuiteData) expiringFor(sku, query string) ([]string, map[string]float64) {
	w := ts.doRequest(http.MethodGet, "/api/v1/inventory/expiring"+query, nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())

	var order []string
	quantities := map[string]float64{}
	for _, raw := range ts.decode(w)["batches"].([]interface{}) {
		b := raw.(map[string]interface{})
		if b["sku"] != sku {
			continue
		}
		order = append(order, b["batch_number"].(string))
		quantities[b["batch_number"].(string)] = b["quantity"].(float64)
		ts.Equal(b["quantity"].(float64)*300, b["value_kobo"], "value at 300,000 kobo per kg")
	}
	return order, quantities
}

func (ts *TestSuiteData) TestGetExpiringStock() {
	type args struct {
		soldGrams int64
		query     string
	}
	type expected struct {
		order      []string
		quantities map[string]float64
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{
			name:     "lists batches within 7 days, soonest first",
			args:     args{},
			expected: expected{order: []string{"B3", "B5"}, quantities: map[string]float64{"B3": 100_000, "B5": 100_000}},
		},
		{
			name:     "sales come out of the earliest batch first",
			args:     args{soldGrams: 30_000},
			expected: expected{order: []string{"B3", "B5"}, quantities: map[string]float64{"B3": 70_000, "B5": 100_000}},
		},
		{
			name:     "a sold-out batch drops off and the rest come from the next",
			args:     args{soldGrams: 120_000},
			expected: expected{order: []string{"B5"}, quantities: map[string]float64{"B5": 80_000}},
		},
		{
			name:     "a wider window shows later batches",
			args:     args{query: "?days=30"},
			expected: expected{order: []string{"B3", "B5", "B20"}, quantities: map[string]float64{"B3": 100_000, "B5": 100_000, "B20": 100_000}},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			f := ts.seedCost(sku, 30, 3_000_000)
			ts.receiveBatch(f, 10, 20)
			ts.receiveBatch(f, 10, 5)
			ts.receiveBatch(f, 10, 3)
			if tt.args.soldGrams > 0 {
				ts.sell(sku, tt.args.soldGrams)
			}

			order, quantities := ts.expiringFor(sku, tt.args.query)
			ts.Equal(tt.expected.order, order)
			ts.Equal(tt.expected.quantities, quantities)
		})
	}

	ts.Run("refuses a window over 90 days", func() {
		w := ts.doRequest(http.MethodGet, "/api/v1/inventory/expiring?days=91", nil)
		ts.Equal(http.StatusBadRequest, w.Code)
		ts.Equal("validation_error", ts.decode(w)["error"])
	})
}

func (ts *TestSuiteData) TestRecordWaste() {
	type args struct {
		body func(sku, key string) map[string]interface{}
	}
	type expected struct {
		status int
		code   string
		grams  float64
	}
	waste := func(reason interface{}) func(sku, key string) map[string]interface{} {
		return func(sku, key string) map[string]interface{} {
			body := map[string]interface{}{"idempotency_key": key, "sku": sku, "quantity": 12_000}
			if reason != nil {
				body["reason"] = reason
			}
			return body
		}
	}
	tests := []struct {
		name       string
		args       args
		beforeTest func(sku, key string)
		expected   expected
		expectedFn func(body map[string]interface{})
	}{
		{
			name:     "12 kg of thawed chicken is written off with its cost value",
			args:     args{body: waste("thawed")},
			expected: expected{status: http.StatusCreated, grams: 88_000},
			expectedFn: func(body map[string]interface{}) {
				ts.EqualValues(-12_000, body["quantity_delta"])
				ts.Equal("thawed", body["reason"])
				ts.EqualValues(3_600_000, body["value_kobo"])
			},
		},
		{
			name: "sending the same waste again writes it once",
			args: args{body: waste("thawed")},
			beforeTest: func(sku, key string) {
				ts.Require().Equal(http.StatusCreated, ts.doRequest(http.MethodPost, "/api/v1/inventory/waste", waste("thawed")(sku, key)).Code)
			},
			expected: expected{status: http.StatusCreated, grams: 88_000},
		},
		{
			name:     "refuses waste without a reason",
			args:     args{body: waste(nil)},
			expected: expected{status: http.StatusBadRequest, code: "validation_error", grams: 100_000},
		},
		{
			name:     "refuses an unknown reason",
			args:     args{body: waste("lost")},
			expected: expected{status: http.StatusBadRequest, code: "validation_error", grams: 100_000},
		},
		{
			name: "refuses an unknown sku",
			args: args{body: func(_, key string) map[string]interface{} {
				return map[string]interface{}{"idempotency_key": key, "sku": randomSKU(), "quantity": 1, "reason": "damaged"}
			}},
			expected: expected{status: http.StatusNotFound, code: "not_found", grams: 100_000},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			ts.receiveBatch(ts.seedCost(sku, 10, 3_000_000), 10, 10)
			key := newKey()
			if tt.beforeTest != nil {
				tt.beforeTest(sku, key)
			}

			w := ts.doRequest(http.MethodPost, "/api/v1/inventory/waste", tt.args.body(sku, key))
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			body := ts.decode(w)
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, body["error"])
			}
			if tt.expectedFn != nil {
				tt.expectedFn(body)
			}
			ts.Equal(tt.expected.grams, ts.stockOf(sku)["quantity_on_hand"])
		})
	}
}
