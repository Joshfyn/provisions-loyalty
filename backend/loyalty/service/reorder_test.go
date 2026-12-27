package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
)

// adjustStock writes an adjusted movement for a product.
func (ts *TestSuiteData) adjustStock(sku string, delta int64) {
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO stock_movements (product_id, movement_type, quantity_delta)
		SELECT      id, 'adjusted', $2
		FROM        products
		WHERE       sku = $1`,
		sku,
		delta,
	)
	ts.Require().NoError(err)
}

// soldBefore records a past sale of grams of a product, so it counts in average daily sales.
func (ts *TestSuiteData) soldBefore(sku string, grams int64, daysAgo int) {
	ctx := context.Background()
	_, err := testPool.Exec(ctx, `
		WITH t AS (
		    INSERT INTO transactions (idempotency_key, total_amount_kobo, payment_method, occurred_at)
		    VALUES      (gen_random_uuid(), 100, 'cash', now() - make_interval(days => $3))
		    RETURNING   id
		)
		INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
		SELECT      t.id, p.id, $2, 100, 100
		FROM        t, products p
		WHERE       p.sku = $1`,
		sku,
		grams,
		daysAgo,
	)
	ts.Require().NoError(err)
}

// newSupplierWithLeadTime adds a supplier who delivers after the given days.
func (ts *TestSuiteData) newSupplierWithLeadTime(days int) int64 {
	w := ts.doRequest(http.MethodPost, "/api/v1/suppliers", map[string]interface{}{"name": ts.uniqueName("Sample Supplier"), "email": "example123@example.com", "lead_time_days": days})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	return int64(ts.decode(w)["id"].(float64))
}

func (ts *TestSuiteData) setReorder(sku string, body map[string]interface{}) *httptest.ResponseRecorder {
	return ts.doRequest(http.MethodPut, "/api/v1/products/"+sku+"/reorder", body)
}

// lowAlerts counts stock.low events for a product.
func (ts *TestSuiteData) lowAlerts(sku string) int {
	return ts.countRows(`
		SELECT      COUNT(*)
		FROM        outbox_events o
		INNER JOIN  products p
		    ON      (o.payload->>'product_id')::bigint = p.id
		WHERE       o.event_type    = 'stock.low'
		    AND     p.sku           = $1`,
		sku,
	)
}

func (ts *TestSuiteData) TestSetReorderSettings() {
	type args struct {
		sku  func(sku string) string
		body func(supplierID int64) map[string]interface{}
	}
	type expected struct {
		status int
		code   string
	}
	settings := func(pack interface{}) func(int64) map[string]interface{} {
		return func(supplierID int64) map[string]interface{} {
			body := map[string]interface{}{"reorder_point": 50_000, "safety_stock": 20_000, "supplier_id": supplierID}
			if pack != nil {
				body["pack_name"] = pack
			}
			return body
		}
	}
	same := func(sku string) string { return sku }
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "saves the settings with an order pack", args: args{sku: same, body: settings("carton 10kg")}, expected: expected{status: http.StatusOK}},
		{name: "refuses an unknown pack", args: args{sku: same, body: settings("pallet")}, expected: expected{status: http.StatusBadRequest, code: "unknown_product"}},
		{
			name: "refuses an unknown supplier",
			args: args{sku: same, body: func(int64) map[string]interface{} {
				return map[string]interface{}{"reorder_point": 1, "supplier_id": 999_999_999}
			}},
			expected: expected{status: http.StatusBadRequest, code: "validation_error"},
		},
		{name: "refuses an unknown item", args: args{sku: func(string) string { return randomSKU() }, body: settings(nil)}, expected: expected{status: http.StatusNotFound, code: "not_found"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			ts.adjustStock(sku, 100_000)

			w := ts.setReorder(tt.args.sku(sku), tt.args.body(ts.newSupplier()))
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				return
			}
			body := ts.decode(w)
			ts.EqualValues(50_000, body["reorder_point"])
			ts.Nil(body["low_since"])
		})
	}

	ts.Run("one alert when stock falls below 50 kg, none again until it is back above", func() {
		sku := ts.newWeighedProduct()
		ts.adjustStock(sku, 60_000)
		ts.Require().Equal(http.StatusOK, ts.setReorder(sku, settings(nil)(ts.newSupplier())).Code)
		ts.Equal(0, ts.lowAlerts(sku))

		ts.adjustStock(sku, -15_000)
		ts.Equal(1, ts.lowAlerts(sku), "45 kg is below 50 kg")
		ts.adjustStock(sku, -5_000)
		ts.Equal(1, ts.lowAlerts(sku), "still low, no repeat")
		ts.adjustStock(sku, 30_000)
		ts.Equal(1, ts.lowAlerts(sku), "back to 70 kg")
		ts.adjustStock(sku, -25_000)
		ts.Equal(2, ts.lowAlerts(sku), "low again after recovering")
	})

	ts.Run("setting a point above current stock alerts at once", func() {
		sku := ts.newWeighedProduct()
		ts.adjustStock(sku, 10_000)

		w := ts.setReorder(sku, settings(nil)(ts.newSupplier()))
		ts.Require().Equal(http.StatusOK, w.Code)
		ts.NotNil(ts.decode(w)["low_since"])
		ts.Equal(1, ts.lowAlerts(sku))
	})

	ts.Run("two sales at the same moment send one alert", func() {
		sku := ts.newWeighedProduct()
		ts.adjustStock(sku, 55_000)
		ts.Require().Equal(http.StatusOK, ts.setReorder(sku, settings(nil)(ts.newSupplier())).Code)

		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ts.adjustStock(sku, -10_000)
			}()
		}
		wg.Wait()
		ts.Equal(1, ts.lowAlerts(sku))
	})
}

// suggestionFor builds suggestions and returns the one for the SKU, or nil.
func (ts *TestSuiteData) suggestionFor(sku string) map[string]interface{} {
	w := ts.doRequest(http.MethodPost, "/api/v1/reorder-suggestions/build", nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	for _, raw := range ts.decode(w)["suggestions"].([]interface{}) {
		s := raw.(map[string]interface{})
		if s["sku"] == sku {
			return s
		}
	}
	return nil
}

func (ts *TestSuiteData) TestBuildReorderSuggestions() {
	type args struct {
		sold    int64
		daysAgo int
		onHand  int64
		safety  int64
	}
	type expected struct {
		packs  float64
		needed float64
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		// 56 kg in 28 days is 2 kg a day; with a 3-day lead time that is 6 kg
		{name: "2 kg a day x 3 days + 20 kg safety - 10 kg on hand = 16 kg, rounded up to 2 cartons", args: args{sold: 56_000, daysAgo: 5, onHand: 10_000, safety: 20_000}, expected: expected{packs: 2, needed: 16_000}},
		{name: "exactly 20 kg is 2 cartons, not 3", args: args{sold: 56_000, daysAgo: 5, onHand: 10_000, safety: 24_000}, expected: expected{packs: 2, needed: 20_000}},
		{name: "one gram over 20 kg is 3 cartons", args: args{sold: 56_000, daysAgo: 5, onHand: 10_000, safety: 24_001}, expected: expected{packs: 3, needed: 20_001}},
		{name: "sales older than 28 days don't count", args: args{sold: 56_000, daysAgo: 30, onHand: 10_000, safety: 20_000}, expected: expected{packs: 1, needed: 10_000}},
		{name: "stock below zero counts as none on hand", args: args{sold: 56_000, daysAgo: 5, onHand: -5_000, safety: 20_000}, expected: expected{packs: 3, needed: 26_000}},
		{name: "no suggestion when there is enough", args: args{sold: 56_000, daysAgo: 5, onHand: 40_000, safety: 20_000}, expected: expected{}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			ts.adjustStock(sku, tt.args.onHand)
			ts.soldBefore(sku, tt.args.sold, tt.args.daysAgo)
			body := map[string]interface{}{"reorder_point": 0, "safety_stock": tt.args.safety, "supplier_id": ts.newSupplierWithLeadTime(3), "pack_name": "carton 10kg"}
			ts.Require().Equal(http.StatusOK, ts.setReorder(sku, body).Code)

			s := ts.suggestionFor(sku)
			if tt.expected.packs == 0 {
				ts.Nil(s)
				return
			}
			ts.Require().NotNil(s)
			ts.Equal(tt.expected.packs, s["packs"])
			ts.Equal(tt.expected.needed, s["quantity_needed"])
			ts.Equal("carton 10kg", s["pack_name"])
			ts.EqualValues(3, s["lead_time_days"])
		})
	}
}

func (ts *TestSuiteData) TestAcceptReorderSuggestion() {
	type expected struct {
		status int
		code   string
	}
	tests := []struct {
		name     string
		accepted bool
		unknown  bool
		expected expected
	}{
		{name: "makes a draft order for the supplier at the last cost paid", expected: expected{status: http.StatusCreated}},
		{name: "refuses accepting twice", accepted: true, expected: expected{status: http.StatusConflict, code: "suggestion_not_open"}},
		{name: "refuses an unknown suggestion", unknown: true, expected: expected{status: http.StatusNotFound, code: "not_found"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newWeighedProduct()
			past := ts.seedCost(sku, 5, 3_200_000)
			supplierID := past.SupplierID
			body := map[string]interface{}{"reorder_point": 0, "safety_stock": 25_000, "supplier_id": supplierID, "pack_name": "carton 10kg"}
			ts.Require().Equal(http.StatusOK, ts.setReorder(sku, body).Code)
			s := ts.suggestionFor(sku)
			ts.Require().NotNil(s)
			id := strconv.Itoa(int(s["id"].(float64)))
			if tt.accepted {
				ts.Require().Equal(http.StatusCreated, ts.doRequest(http.MethodPost, "/api/v1/reorder-suggestions/"+id+"/accept", nil).Code)
			}
			if tt.unknown {
				id = "999999999"
			}

			w := ts.doRequest(http.MethodPost, "/api/v1/reorder-suggestions/"+id+"/accept", nil)
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				return
			}
			rsp := ts.decode(w)
			po := rsp["purchase_order"].(map[string]interface{})
			ts.Equal("draft", po["status"])
			ts.EqualValues(supplierID, po["supplier_id"])
			line := po["lines"].([]interface{})[0].(map[string]interface{})
			ts.Equal(sku, line["sku"])
			ts.Equal("carton 10kg", line["pack_name"])
			ts.EqualValues(3, line["quantity_ordered"], "25 kg safety stock is 3 cartons")
			ts.EqualValues(3_200_000, line["unit_cost_kobo"])
			ts.Equal("accepted", rsp["suggestion"].(map[string]interface{})["status"])
		})
	}
}
