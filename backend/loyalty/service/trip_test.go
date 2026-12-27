package service

import (
	"net/http"
	"strconv"
)

// newTrip starts a shopping list with the given SKUs planned at the given amounts, and returns its ID and line IDs.
func (ts *TestSuiteData) newTrip(skus []string, planned []int64) (string, []int64) {
	lines := []map[string]interface{}{}
	for i, sku := range skus {
		lines = append(lines, map[string]interface{}{"sku": sku, "quantity_ordered": planned[i]})
	}
	w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders", map[string]interface{}{"is_trip": true, "lines": lines})
	ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	body := ts.decode(w)
	var ids []int64
	for _, l := range body["lines"].([]interface{}) {
		ids = append(ids, int64(l.(map[string]interface{})["id"].(float64)))
	}
	return body["id"].(string), ids
}

func tripLine(order map[string]interface{}, i int) map[string]interface{} {
	return order["lines"].([]interface{})[i].(map[string]interface{})
}

func (ts *TestSuiteData) TestAddTripLine() {
	ts.Run("an extra bought at the market gets its cost per kg from the total paid, and a resend adds nothing", func() {
		id, _ := ts.newTrip([]string{ts.newUnitProduct()}, []int64{5})
		key := newKey()
		body := map[string]interface{}{
			"client_key": key,
			"sku":        ts.newWeighedProduct(),
			"bought":     map[string]interface{}{"quantity": 20000, "paid_kobo": 10_100_000},
		}
		for range 2 {
			w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+id+"/trip-lines", body)
			ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			order := ts.decode(w)
			ts.Len(order["lines"], 2)
			ts.EqualValues(505_000, tripLine(order, 1)["unit_cost_kobo"])
			ts.EqualValues(10_100_000, tripLine(order, 1)["paid_kobo"])
		}
	})
}

func (ts *TestSuiteData) TestSetTripLine() {
	tests := []struct {
		name       string
		args       map[string]interface{}
		expectedFn func(id string, order map[string]interface{})
	}{
		{
			name: "bought: the amount bought replaces the plan, and the cost comes from the total paid",
			args: map[string]interface{}{"state": "bought", "bought": map[string]interface{}{"quantity": 3, "paid_kobo": 1_000_000}},
			expectedFn: func(_ string, order map[string]interface{}) {
				ts.EqualValues(3, tripLine(order, 0)["quantity_ordered"])
				ts.EqualValues(5, tripLine(order, 0)["planned_quantity"])
				ts.EqualValues(333_333, tripLine(order, 0)["unit_cost_kobo"])
			},
		},
		{
			name: "not found: the item is dropped when the list goes to receiving, and an empty list can't go",
			args: map[string]interface{}{"state": "not_found"},
			expectedFn: func(id string, order map[string]interface{}) {
				ts.Equal(true, tripLine(order, 0)["not_found"])
				w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+id+"/order", nil)
				ts.Equal(http.StatusConflict, w.Code)
				ts.Equal("empty_trip", ts.decode(w)["error"])
			},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			id, lines := ts.newTrip([]string{ts.newUnitProduct()}, []int64{5})
			w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+id+"/trip-lines/"+strconv.FormatInt(lines[0], 10), tt.args)
			ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			tt.expectedFn(id, ts.decode(w))
		})
	}
}

func (ts *TestSuiteData) TestReceiveTrip() {
	ts.Run("one staff count closes the trip; a short count and an item with no cost go to the owner", func() {
		id, lines := ts.newTrip([]string{ts.newUnitProduct(), ts.newUnitProduct()}, []int64{10, 5})
		w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+id+"/trip-lines/"+strconv.FormatInt(lines[0], 10),
			map[string]interface{}{"state": "bought", "bought": map[string]interface{}{"quantity": 10, "paid_kobo": 2_000_000}})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+id+"/order", nil).Code)

		cookie := ts.asNewStaff()
		w = ts.asOwner(cookie, http.MethodPost, "/api/v1/receiving/orders/"+id, map[string]interface{}{
			"idempotency_key": newKey(),
			"lines":           []map[string]interface{}{{"line_id": lines[0], "quantity": 9}, {"line_id": lines[1], "quantity": 5}},
		})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())

		var flagged map[string]interface{}
		for _, d := range ts.decode(ts.doRequest(http.MethodGet, "/api/v1/deliveries/to-check", nil))["deliveries"].([]interface{}) {
			if d.(map[string]interface{})["id"] == id {
				flagged = d.(map[string]interface{})
			}
		}
		ts.Require().NotNil(flagged, "the trip is waiting for the owner")
		ts.Equal("received", flagged["status"])
		ts.Equal([]interface{}{float64(lines[0])}, flagged["short_line_ids"])

		ts.Equal(http.StatusConflict, ts.doRequest(http.MethodPost, "/api/v1/deliveries/"+id+"/confirm", nil).Code, "the unticked item still needs a cost")
		w = ts.doRequest(http.MethodPost, "/api/v1/deliveries/"+id+"/costs", map[string]interface{}{"lines": []map[string]interface{}{{"line_id": lines[1], "unit_cost_kobo": 150_000}}})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal(http.StatusOK, ts.doRequest(http.MethodPost, "/api/v1/deliveries/"+id+"/confirm", nil).Code)
	})
}

func (ts *TestSuiteData) TestTripFeedback() {
	ts.Run("a trip rates each seller it bought from, and no one else", func() {
		seller, other := ts.newSupplier(), ts.newSupplier()
		id, lines := ts.newTrip([]string{ts.newUnitProduct()}, []int64{2})
		ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+id+"/trip-lines/"+strconv.FormatInt(lines[0], 10),
			map[string]interface{}{"state": "bought", "bought": map[string]interface{}{"quantity": 2, "paid_kobo": 400_000, "supplier_id": seller}})
		ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+id+"/order", nil)

		w := ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+id+"/feedback", map[string]interface{}{"rating": 3, "supplier_id": other})
		ts.Equal(http.StatusBadRequest, w.Code)

		w = ts.doRequest(http.MethodPut, "/api/v1/purchase-orders/"+id+"/feedback", map[string]interface{}{"rating": 5, "supplier_id": seller})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		sellers := ts.decode(w)["sellers"].([]interface{})
		ts.Require().Len(sellers, 1)
		ts.EqualValues(5, sellers[0].(map[string]interface{})["feedback"].(map[string]interface{})["rating"])
	})
}
