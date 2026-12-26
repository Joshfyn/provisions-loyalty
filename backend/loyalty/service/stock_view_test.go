package service

import (
	"net/http"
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
