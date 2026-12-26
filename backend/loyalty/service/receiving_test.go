package service

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
)

// asNewStaff logs in a new receiver and returns the cookie.
func (ts *TestSuiteData) asNewStaff() *http.Cookie {
	_, username := ts.newStaff()
	cookie, status := ts.staffSession(username, testStaffPIN)
	ts.Require().Equal(http.StatusOK, status)
	return cookie
}

// deliveryToCheck finds a flagged delivery by ID, or nil.
func (ts *TestSuiteData) deliveryToCheck(id string) map[string]interface{} {
	w := ts.doRequest(http.MethodGet, "/api/v1/deliveries/to-check", nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	for _, d := range ts.decode(w)["deliveries"].([]interface{}) {
		if d.(map[string]interface{})["id"] == id {
			return d.(map[string]interface{})
		}
	}
	return nil
}

func (ts *TestSuiteData) TestStaffReceiveOrder() {
	tests := []struct {
		name       string
		cartons    int64
		sends      int
		expected   float64
		expectFlag bool
	}{
		{name: "receiving what was ordered adds the stock with no flag", cartons: 20, sends: 1, expected: 200_000},
		{name: "more than was ordered is accepted and flagged for the owner", cartons: 22, sends: 1, expected: 220_000, expectFlag: true},
		{name: "sending the same delivery twice adds the stock once", cartons: 5, sends: 2, expected: 50_000},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			cookie := ts.asNewStaff()
			f := ts.newOrder(true)
			body := map[string]interface{}{
				"idempotency_key": newKey(),
				"lines":           []map[string]interface{}{{"line_id": f.LineIDs[0], "quantity": tt.cartons}},
			}
			for i := 0; i < tt.sends; i++ {
				w := ts.asOwner(cookie, http.MethodPost, "/api/v1/receiving/orders/"+f.OrderID, body)
				ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
				ts.NotContains(w.Body.String(), "unit_cost_kobo")
			}

			ts.Equal(tt.expected, ts.stockOf(f.SKUs[0])["quantity_on_hand"])
			d := ts.deliveryToCheck(f.OrderID)
			ts.Equal(tt.expectFlag, d != nil)
			if tt.expectFlag {
				ts.Equal("Sample Staff", d["received_by"])
				ts.Len(d["over_received_line_ids"], 1)
			}
			order := ts.decode(ts.doRequest(http.MethodGet, "/api/v1/purchase-orders/"+f.OrderID, nil))
			ts.Require().Len(order["receipts"], 1)
			ts.Equal("Sample Staff", order["receipts"].([]interface{})[0].(map[string]interface{})["by"])
			ts.Equal("Sample Staff", ts.stockDetail(f.SKUs[0])["recent_movements"].([]interface{})[0].(map[string]interface{})["by"])
		})
	}
}

func (ts *TestSuiteData) TestCreateUnplannedDelivery() {
	ts.Run("a delivery with no order goes into stock now, with its cost left for the owner", func() {
		cookie := ts.asNewStaff()
		sku := ts.newWeighedProduct()
		key := newKey()
		body := map[string]interface{}{
			"idempotency_key": key,
			"supplier_id":     ts.newSupplier(),
			"lines":           []map[string]interface{}{{"sku": sku, "pack_name": "carton 10kg", "quantity": 3}},
			"unknown_items":   []map[string]interface{}{{"name": "Sample Fish", "unit_type": "weight_grams", "quantity": 1_500}},
		}
		w := ts.asOwner(cookie, http.MethodPost, "/api/v1/receiving/deliveries", body)
		ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		ts.Equal(http.StatusOK, ts.asOwner(cookie, http.MethodPost, "/api/v1/receiving/deliveries", body).Code)

		ts.Equal(30_000.0, ts.stockOf(sku)["quantity_on_hand"])
		d := ts.deliveryToCheck(key)
		ts.Require().NotNil(d)
		ts.Equal(true, d["unplanned"])
		ts.Nil(d["lines"].([]interface{})[0].(map[string]interface{})["unit_cost_kobo"])
		ts.Len(d["unknown_items"], 1)
	})
}

func (ts *TestSuiteData) TestUnplannedWithoutSupplier() {
	ts.Run("stock the owner bought themselves needs no supplier", func() {
		sku := ts.newWeighedProduct()
		key := newKey()
		w := ts.asOwner(ts.asNewStaff(), http.MethodPost, "/api/v1/receiving/deliveries", map[string]interface{}{
			"idempotency_key": key,
			"lines":           []map[string]interface{}{{"sku": sku, "quantity": 2_500}},
		})
		ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		ts.Equal(2_500.0, ts.stockOf(sku)["quantity_on_hand"])
		ts.Nil(ts.deliveryToCheck(key)["supplier_id"])
	})
}

func (ts *TestSuiteData) TestSearchReceivingProducts() {
	ts.Run("names that start with the typed text come first", func() {
		word := fmt.Sprintf("Zq%06d", rand.IntN(1_000_000))
		for _, name := range []string{"Sample " + word + " Wings", word + " Lap"} {
			ts.Require().Equal(http.StatusCreated, ts.doRequest(http.MethodPost, "/api/v1/products", map[string]interface{}{
				"sku": randomSKU(), "name": name, "category": "test", "unit_type": "unit", "unit_price_kobo": 100_000,
			}).Code)
		}
		w := ts.doRequest(http.MethodGet, "/api/v1/receiving/products?q="+strings.ToLower(word[:5]), nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		products := ts.decode(w)["products"].([]interface{})
		ts.Require().Len(products, 2)
		ts.Equal(word+" Lap", products[0].(map[string]interface{})["name"])
	})
}

func (ts *TestSuiteData) TestReviewDelivery() {
	// unplanned delivers one 10 kg carton of a product already bought at 300,000 kobo per kg, plus 1.5 kg of an unknown item.
	unplanned := func() (string, string, int64, int64) {
		sku := ts.newWeighedProduct()
		f := ts.seedCost(sku, 1, 3_000_000)
		ts.receiveBatch(f, 1, 10)
		key := newKey()
		w := ts.asOwner(ts.asNewStaff(), http.MethodPost, "/api/v1/receiving/deliveries", map[string]interface{}{
			"idempotency_key": key,
			"supplier_id":     f.SupplierID,
			"lines":           []map[string]interface{}{{"sku": sku, "pack_name": "carton 10kg", "quantity": 1}},
			"unknown_items":   []map[string]interface{}{{"name": "Sample Fish", "unit_type": "weight_grams", "quantity": 1_500}},
		})
		ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		d := ts.deliveryToCheck(key)
		lineID := int64(d["lines"].([]interface{})[0].(map[string]interface{})["id"].(float64))
		itemID := int64(d["unknown_items"].([]interface{})[0].(map[string]interface{})["id"].(float64))
		return key, sku, lineID, itemID
	}

	ts.Run("the cost updates the average, and confirming clears the flag only when everything is done", func() {
		key, sku, lineID, itemID := unplanned()
		base := "/api/v1/deliveries/" + key

		ts.Equal(http.StatusConflict, ts.doRequest(http.MethodPost, base+"/confirm", nil).Code)

		w := ts.doRequest(http.MethodPost, base+"/costs", map[string]interface{}{"lines": []map[string]interface{}{{"line_id": lineID, "unit_cost_kobo": 4_000_000}}})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal(350_000.0, ts.stockOf(sku)["average_cost_kobo"])
		ts.Equal(http.StatusConflict, ts.doRequest(http.MethodPost, base+"/costs", map[string]interface{}{"lines": []map[string]interface{}{{"line_id": lineID, "unit_cost_kobo": 1}}}).Code)

		ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPost, base+"/unknown-items/"+strconv.FormatInt(itemID, 10), map[string]interface{}{"dismiss": true}).Code)
		ts.Equal(http.StatusOK, ts.doRequest(http.MethodPost, base+"/confirm", nil).Code)
		ts.Nil(ts.deliveryToCheck(key))
	})

	ts.Run("linking an unknown item puts it into stock, but only to a product counted the same way", func() {
		key, _, _, itemID := unplanned()
		path := "/api/v1/deliveries/" + key + "/unknown-items/" + strconv.FormatInt(itemID, 10)

		unitSKU := randomSKU()
		ts.Require().Equal(http.StatusCreated, ts.doRequest(http.MethodPost, "/api/v1/products", map[string]interface{}{
			"sku": unitSKU, "name": "Sample Item", "category": "test", "unit_type": "unit", "unit_price_kobo": 100_000,
		}).Code)
		ts.Equal(http.StatusConflict, ts.doRequest(http.MethodPost, path, map[string]interface{}{"sku": unitSKU}).Code)

		fishSKU := ts.newWeighedProduct()
		ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPost, path, map[string]interface{}{"sku": fishSKU}).Code)
		ts.Equal(1_500.0, ts.stockOf(fishSKU)["quantity_on_hand"])
		ts.Equal(http.StatusConflict, ts.doRequest(http.MethodPost, path, map[string]interface{}{"sku": fishSKU}).Code)
	})
}

func (ts *TestSuiteData) TestReceiveLooseWeighed() {
	ts.Run("a weighed line bought loose counts grams at a cost per kilogram", func() {
		sku := ts.newWeighedProduct()
		w := ts.doRequest(http.MethodPost, "/api/v1/purchase-orders", map[string]interface{}{
			"supplier_id": ts.newSupplier(),
			"lines":       []map[string]interface{}{{"sku": sku, "quantity_ordered": 1_500, "unit_cost_kobo": 400_000}},
		})
		ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		body := ts.decode(w)
		orderID := body["id"].(string)
		lineID := body["lines"].([]interface{})[0].(map[string]interface{})["id"]
		ts.Require().Equal(http.StatusOK, ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+orderID+"/order", nil).Code)

		w = ts.doRequest(http.MethodPost, "/api/v1/purchase-orders/"+orderID+"/receive", map[string]interface{}{
			"idempotency_key": newKey(),
			"lines":           []map[string]interface{}{{"line_id": lineID, "quantity": 1_500}},
		})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal(400_000.0, ts.stockOf(sku)["average_cost_kobo"])
	})
}
