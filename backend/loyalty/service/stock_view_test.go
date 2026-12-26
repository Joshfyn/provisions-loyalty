package service

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

func (ts *TestSuiteData) TestGetStockList() {
	ts.Run("the owner sees what is on hand, its value, low stock, batches and recent changes", func() {
		sku := ts.newWeighedProduct()
		ts.receiveBatch(ts.seedCost(sku, 1, 3_000_000), 1, 5)
		ts.Require().Equal(http.StatusOK, ts.setReorder(sku, map[string]interface{}{"reorder_point": 15_000, "supplier_id": ts.newSupplier()}).Code)

		w := ts.doRequest(http.MethodGet, "/api/v1/stock?q="+sku, nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		items := ts.decode(w)["items"].([]interface{})
		ts.Require().Len(items, 1)
		item := items[0].(map[string]interface{})
		ts.Equal(10_000.0, item["quantity_on_hand"])
		ts.Equal(3_000_000.0, item["stock_value_kobo"])
		ts.Equal("low", item["status"])
		ts.NotNil(item["next_expiry"])

		ts.Len(ts.decode(ts.doRequest(http.MethodGet, "/api/v1/stock?filter=out&q="+sku, nil))["items"], 0)
		ts.Len(ts.decode(ts.doRequest(http.MethodGet, "/api/v1/stock?filter=expiring&q="+sku, nil))["items"], 1)

		w = ts.doRequest(http.MethodGet, "/api/v1/stock/"+sku, nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		detail := ts.decode(w)
		ts.Len(detail["batches"], 1)
		ts.Equal("received", detail["recent_movements"].([]interface{})[0].(map[string]interface{})["movement_type"])
		ts.Equal(http.StatusNotFound, ts.doRequest(http.MethodGet, "/api/v1/stock/NO-SUCH-SKU", nil).Code)
	})
}

func (ts *TestSuiteData) TestLowLevelWithoutSupplier() {
	ts.Run("the owner sets a low level with no supplier, and the till sees what is in stock", func() {
		sku := ts.newWeighedProduct()
		ts.receiveBatch(ts.seedCost(sku, 1, 3_000_000), 1, 30)
		ts.Require().Equal(http.StatusOK, ts.setReorder(sku, map[string]interface{}{"reorder_point": 15_000}).Code)

		item := ts.decode(ts.doRequest(http.MethodGet, "/api/v1/stock?q="+sku, nil))["items"].([]interface{})[0].(map[string]interface{})
		ts.Equal(15_000.0, item["reorder_point"])
		ts.Equal("low", item["status"])

		w := ts.doRequestWithKey(http.MethodGet, "/api/v1/stock-levels", nil, "X-DEVICE-KEY", testDeviceKey)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		found := false
		for _, l := range ts.decode(w)["levels"].([]interface{}) {
			level := l.(map[string]interface{})
			ts.GreaterOrEqual(level["quantity_on_hand"].(float64), 0.0)
			if level["sku"] == sku {
				found = true
				ts.Equal(10_000.0, level["quantity_on_hand"])
			}
		}
		ts.True(found)
	})
}

// stockDetail loads a product's stock detail.
func (ts *TestSuiteData) stockDetail(sku string) map[string]interface{} {
	w := ts.doRequest(http.MethodGet, "/api/v1/stock/"+sku, nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	return ts.decode(w)
}

// batchesByExpiry maps each batch's expiry date to its ID and quantity left.
func (ts *TestSuiteData) batchesByExpiry(sku string) map[string][2]float64 {
	out := map[string][2]float64{}
	for _, b := range ts.stockDetail(sku)["batches"].([]interface{}) {
		batch := b.(map[string]interface{})
		out[batch["expiry_date"].(string)] = [2]float64{batch["id"].(float64), batch["quantity"].(float64)}
	}
	return out
}

func (ts *TestSuiteData) TestCorrectBatch() {
	soon := time.Now().In(lagos).AddDate(0, 0, 5).Format(time.DateOnly)
	later := time.Now().In(lagos).AddDate(0, 0, 40).Format(time.DateOnly)
	tests := []struct {
		name       string
		args       func(soonID float64) map[string]interface{}
		expected   int
		expectedFn func(sku string)
	}{
		{
			name: "a recount changes only that batch",
			args: func(id float64) map[string]interface{} {
				return map[string]interface{}{"counted_quantity": 8_000, "reason": "recount"}
			},
			expected: http.StatusOK,
			expectedFn: func(sku string) {
				b := ts.batchesByExpiry(sku)
				ts.Equal(8_000.0, b[soon][1])
				ts.Equal(10_000.0, b[later][1])
				ts.Equal(18_000.0, ts.stockOf(sku)["quantity_on_hand"])
			},
		},
		{
			name: "thawed stock is written off as waste from that batch",
			args: func(id float64) map[string]interface{} {
				return map[string]interface{}{"counted_quantity": 7_000, "reason": "thawed"}
			},
			expected: http.StatusOK,
			expectedFn: func(sku string) {
				ts.Equal(1, ts.countRows(`
					SELECT COUNT(*) FROM stock_movements m JOIN products p ON p.id = m.product_id
					WHERE p.sku = $1 AND m.movement_type = 'wasted' AND m.quantity_delta = -3000 AND m.reason = 'thawed'`, sku))
				ts.Equal(10_000.0, ts.batchesByExpiry(sku)[later][1])
			},
		},
		{
			name: "waste can't add stock",
			args: func(id float64) map[string]interface{} {
				return map[string]interface{}{"counted_quantity": 12_000, "reason": "damaged"}
			},
			expected: http.StatusBadRequest,
		},
		{
			name: "a new expiry date moves the batch out of the expiring filter",
			args: func(id float64) map[string]interface{} {
				return map[string]interface{}{"expiry_date": time.Now().In(lagos).AddDate(0, 0, 60).Format(time.DateOnly)}
			},
			expected: http.StatusOK,
			expectedFn: func(sku string) {
				by := time.Now().In(lagos).AddDate(0, 0, 10).Format(time.DateOnly)
				ts.Len(ts.decode(ts.doRequest(http.MethodGet, "/api/v1/stock?filter=expiring&by="+by+"&q="+sku, nil))["items"], 0)
			},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			f := ts.seedCost(sku, 2, 3_000_000)
			ts.receiveBatch(f, 1, 5)
			ts.receiveBatch(f, 1, 40)
			soonID := ts.batchesByExpiry(sku)[soon][0]

			w := ts.doRequest(http.MethodPost, fmt.Sprintf("/api/v1/stock/%s/batches/%d", sku, int64(soonID)), tt.args(soonID))
			ts.Require().Equal(tt.expected, w.Code, w.Body.String())
			if tt.expectedFn != nil {
				tt.expectedFn(sku)
			}
		})
	}
}

func (ts *TestSuiteData) TestAddBatch() {
	ts.Run("stock with no batch gets an expiry date, but only as much as there is", func() {
		sku := ts.newWeighedProduct()
		_, err := testPool.Exec(context.Background(), `
			INSERT INTO stock_movements (product_id, movement_type, quantity_delta, reason)
			SELECT id, 'counted', 5000, 'opening stock' FROM products WHERE sku = $1`, sku)
		ts.Require().NoError(err)
		expiry := time.Now().In(lagos).AddDate(0, 0, 3).Format(time.DateOnly)

		w := ts.doRequest(http.MethodPost, "/api/v1/stock/"+sku+"/batches", map[string]interface{}{"quantity": 3_000, "expiry_date": expiry})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		detail := ts.decode(w)
		ts.Equal(2_000.0, detail["unbatched_quantity"])
		ts.Equal(3_000.0, ts.batchesByExpiry(sku)[expiry][1])

		w = ts.doRequest(http.MethodPost, "/api/v1/stock/"+sku+"/batches", map[string]interface{}{"quantity": 3_000, "expiry_date": expiry})
		ts.Equal(http.StatusConflict, w.Code)
	})
}
