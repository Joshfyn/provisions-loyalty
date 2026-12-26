package service

import (
	"context"
	"net/http"
	"strconv"
)

// oversold sells 1.5 kg of a product with 1 kg in stock, so it has one stock note for 500 g, and returns its SKU.
func (ts *TestSuiteData) oversold() string {
	sku := newStockProduct(ts.T(), 1000)
	status, body := syncSales(ts.T(), newSale("", 675_000, line{SKU: sku, QuantityOrGrams: 1500, UnitPriceKobo: testWeightPrice}))
	ts.Require().Equal(http.StatusOK, status)
	ts.Require().Equal("created", result(ts.T(), body, 0)["status"])
	return sku
}

func (ts *TestSuiteData) notesOf(sku string) []interface{} {
	return ts.stockDetail(sku)["notes_to_check"].([]interface{})
}

func (ts *TestSuiteData) TestStockNotes() {
	ts.Run("selling with none in stock is saved, set to 0 and leaves a note", func() {
		sku := ts.oversold()
		ts.Equal(float64(0), ts.stockDetail(sku)["stock"].(map[string]interface{})["quantity_on_hand"])
		notes := ts.notesOf(sku)
		ts.Require().Len(notes, 1)
		ts.Equal(float64(500), notes[0].(map[string]interface{})["quantity"])

		list := ts.decode(ts.doRequest(http.MethodGet, "/api/v1/stock?filter=check&q="+sku, nil))
		ts.Len(list["items"], 1)
		ts.GreaterOrEqual(list["to_check"], float64(1))
	})
}

func (ts *TestSuiteData) TestResolveStockNote() {
	tests := []struct {
		name       string
		args       string
		delivered  int64
		expected   float64
		expectedFn func(sku, path string)
	}{
		{
			name:      "received later: the amount sold comes off the delivery",
			args:      "received_later",
			delivered: 2000,
			expected:  1500,
		},
		{
			name:     "dismissed: no stock change, and it can't be fixed twice",
			args:     "dismissed",
			expected: 0,
			expectedFn: func(sku, path string) {
				w := ts.doRequest(http.MethodPost, path, map[string]interface{}{"resolution": "dismissed"})
				ts.Equal(http.StatusConflict, w.Code)
			},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.oversold()
			if tt.delivered > 0 {
				_, err := testPool.Exec(context.Background(), `
					INSERT INTO stock_movements (product_id, movement_type, quantity_delta)
					SELECT id, 'received', $2 FROM products WHERE sku = $1`, sku, tt.delivered)
				ts.Require().NoError(err)
			}
			id := strconv.FormatInt(int64(ts.notesOf(sku)[0].(map[string]interface{})["id"].(float64)), 10)
			path := "/api/v1/stock/" + sku + "/notes/" + id

			w := ts.doRequest(http.MethodPost, path, map[string]interface{}{"resolution": tt.args})
			ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			d := ts.decode(w)
			ts.Equal(tt.expected, d["stock"].(map[string]interface{})["quantity_on_hand"])
			ts.Empty(d["notes_to_check"])
			if tt.expectedFn != nil {
				tt.expectedFn(sku, path)
			}
		})
	}
}

func (ts *TestSuiteData) TestCountStock() {
	ts.Run("an owner count sets the stock and settles the notes", func() {
		sku := ts.oversold()
		w := ts.doRequest(http.MethodPost, "/api/v1/stock/"+sku+"/count", map[string]interface{}{"counted_quantity": 800})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		d := ts.decode(w)
		ts.Equal(float64(800), d["stock"].(map[string]interface{})["quantity_on_hand"])
		ts.Empty(d["notes_to_check"])
		last := d["recent_movements"].([]interface{})[0].(map[string]interface{})
		ts.Equal("counted", last["movement_type"])
		ts.Equal("Owner", last["by"])
	})
}

func (ts *TestSuiteData) TestStaffCountStock() {
	ts.Run("a staff count sets the stock and the owner sees who counted", func() {
		cookie := ts.asNewStaff()
		sku := ts.newUnitProduct()
		w := ts.asOwner(cookie, http.MethodPost, "/api/v1/receiving/stock/"+sku+"/count", map[string]interface{}{"counted_quantity": 7, "note": "back shelf"})
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Equal(float64(7), ts.decode(w)["change"])

		last := ts.stockDetail(sku)["recent_movements"].([]interface{})[0].(map[string]interface{})
		ts.Equal("Sample Staff", last["by"])
		ts.Equal("shelf count: back shelf", last["reason"])
	})
}
