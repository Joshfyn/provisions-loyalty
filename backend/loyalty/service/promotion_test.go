package service

import (
	"net/http"
	"strconv"
	"time"

	"provisions-loyalty/loyalty/model"
)

func (ts *TestSuiteData) TestCreatePromotion() {
	now := time.Now()
	tests := []struct {
		name       string
		args       map[string]interface{}
		expected   int
		expectedFn func(sku string)
	}{
		{
			name:     "10% off: tills get it, and a sale at the sale price is not flagged",
			args:     map[string]interface{}{"kind": "percent", "value": 10, "starts_at": now.Add(-time.Hour), "ends_at": now.Add(48 * time.Hour)},
			expected: http.StatusCreated,
			expectedFn: func(sku string) {
				ts.Len(ts.decode(ts.doRequest(http.MethodGet, "/api/v1/products/"+sku, nil))["promotions"], 1)
				salePrice := model.PromoPrice(testUnitPrice, model.PromoPercent, 10)
				status, body := syncSales(ts.T(), newSale("", 2*salePrice, line{SKU: sku, QuantityOrGrams: 2, UnitPriceKobo: salePrice}))
				ts.Require().Equal(http.StatusOK, status)
				ts.Equal("created", result(ts.T(), body, 0)["status"])
				ts.Empty(body["warnings"])
			},
		},
		{
			name:     "an amount off can't be the whole price",
			args:     map[string]interface{}{"kind": "amount", "value": testUnitPrice, "starts_at": now, "ends_at": now.Add(time.Hour)},
			expected: http.StatusBadRequest,
		},
		{
			name: "two sale prices can't overlap",
			args: map[string]interface{}{"kind": "amount", "value": 100, "starts_at": now, "ends_at": now.Add(time.Hour)},
			expectedFn: func(sku string) {
				w := ts.doRequest(http.MethodPost, "/api/v1/products/"+sku+"/promotions", map[string]interface{}{"kind": "percent", "value": 5, "starts_at": now.Add(30 * time.Minute), "ends_at": now.Add(2 * time.Hour)})
				ts.Equal(http.StatusConflict, w.Code)
			},
			expected: http.StatusCreated,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := ts.newUnitProduct()
			w := ts.doRequest(http.MethodPost, "/api/v1/products/"+sku+"/promotions", tt.args)
			ts.Require().Equal(tt.expected, w.Code, w.Body.String())
			if tt.expectedFn != nil {
				tt.expectedFn(sku)
			}
		})
	}
}

func (ts *TestSuiteData) TestCancelPromotion() {
	ts.Run("a cancelled sale price leaves the till's list", func() {
		sku := ts.newUnitProduct()
		w := ts.doRequest(http.MethodPost, "/api/v1/products/"+sku+"/promotions", map[string]interface{}{"kind": "percent", "value": 20, "starts_at": time.Now(), "ends_at": time.Now().Add(time.Hour)})
		ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		id := int64(ts.decode(w)["promotions"].([]interface{})[0].(map[string]interface{})["id"].(float64))

		w = ts.doRequest(http.MethodPost, "/api/v1/products/"+sku+"/promotions/"+strconv.FormatInt(id, 10)+"/cancel", nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Len(ts.decode(w)["promotions"], 0)
	})
}
