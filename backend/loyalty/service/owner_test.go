package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
)

// ownerSession logs in with the password and returns the session cookie, or nil.
func (ts *TestSuiteData) ownerSession(password string) (*http.Cookie, int) {
	w := ts.doRequestWithKey(http.MethodPost, "/api/v1/owner/login", map[string]interface{}{"password": password}, "", "")
	for _, c := range w.Result().Cookies() {
		if c.Name == OwnerCookie && c.Value != "" {
			return c, w.Code
		}
	}
	return nil, w.Code
}

// asOwner calls a route with the session cookie and no key.
func (ts *TestSuiteData) asOwner(cookie *http.Cookie, method, path string, body interface{}) *httptest.ResponseRecorder {
	req := ts.jsonRequest(method, path, body)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	testRouter.ServeHTTP(w, req)
	return w
}

func (ts *TestSuiteData) TestOwnerLogin() {
	tests := []struct {
		name     string
		password string
		expected int
	}{
		{name: "the right password opens the dashboard and exports", password: testOwnerPassword, expected: http.StatusOK},
		{name: "a wrong password gets no session, and the routes stay closed", password: "wrong-password", expected: http.StatusUnauthorized},
		{name: "with no login the routes are closed", password: "", expected: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			var cookie *http.Cookie
			if tt.password != "" {
				var status int
				cookie, status = ts.ownerSession(tt.password)
				if tt.expected == http.StatusOK {
					ts.Require().Equal(http.StatusNoContent, status)
					ts.True(cookie.HttpOnly)
				} else {
					ts.Equal(http.StatusUnauthorized, status)
				}
			}

			for _, path := range []string{"/api/v1/dashboard", "/api/v1/exports/customers.csv", "/api/v1/exports/sales.csv"} {
				ts.Equal(tt.expected, ts.asOwner(cookie, http.MethodGet, path, nil).Code, path)
			}
		})
	}
}

func (ts *TestSuiteData) TestGetDashboard() {
	ts.Run("shows stock value, low stock and items expiring this week next to the sales", func() {
		sku := ts.newWeighedProduct()
		ts.receiveBatch(ts.seedCost(sku, 10, 3_000_000), 10, 3)
		ts.Require().Equal(http.StatusOK, ts.setReorder(sku, map[string]interface{}{"reorder_point": 150_000, "supplier_id": ts.newSupplier()}).Code)
		status, _ := syncSales(ts.T(), newSale("", 900_000, line{SKU: sku, QuantityOrGrams: 2_000, UnitPriceKobo: 450_000}))
		ts.Require().Equal(http.StatusOK, status)

		cookie, _ := ts.ownerSession(testOwnerPassword)
		w := ts.asOwner(cookie, http.MethodGet, "/api/v1/dashboard", nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		d := ts.decode(w)

		ts.GreaterOrEqual(d["today"].(map[string]interface{})["sales_kobo"].(float64), 900_000.0)
		ts.Len(d["daily"], 14)
		ts.GreaterOrEqual(d["stock_value_kobo"].(float64), 29_400_000.0, "98 kg left at ₦3,000 a kg")
		ts.Contains(skusIn(d["low_stock"]), sku)
		ts.Contains(skusIn(d["expiring_this_week"]), sku)
	})
}

func skusIn(list interface{}) []string {
	var skus []string
	for _, raw := range list.([]interface{}) {
		skus = append(skus, raw.(map[string]interface{})["sku"].(string))
	}
	return skus
}

func (ts *TestSuiteData) TestExportCustomers() {
	ts.Run("phone numbers are masked like +234801****601", func() {
		local := ts.newCustomerWithPoints(0)
		e164 := toE164(local)

		rows := ts.readCSV("/api/v1/exports/customers.csv")
		body := ""
		for _, r := range rows {
			body += strings.Join(r, ",") + "\n"
		}
		ts.Contains(body, e164[:7]+"****"+e164[len(e164)-3:])
		ts.NotContains(body, e164)
		ts.NotContains(body, local)
	})
}

// atRiskCustomer makes a customer flagged at risk, with the given WhatsApp consent (nil means never asked).
func (ts *TestSuiteData) atRiskCustomer(consent *bool) string {
	local := ts.newCustomerWithPoints(0)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO customer_stats
		            (customer_id, visits_total, visit_days_total, visits_30d, visits_90d, spend_total_kobo,
		             spend_30d_kobo, spend_90d_kobo, avg_basket_kobo, avg_grams_90d, at_risk, refreshed_at)
		SELECT      id, 4, 4, 0, 4, 1200000, 0, 1200000, 300000, 0, true, now()
		FROM        customers
		WHERE       phone_number = $1`,
		toE164(local),
	)
	ts.Require().NoError(err)
	if consent != nil {
		ts.Require().Equal(http.StatusOK, ts.setConsent(local, "X-OWNER-KEY", testOwnerKey, map[string]interface{}{"channel": "whatsapp", "granted": *consent}))
	}
	return local
}

// campaignMessages counts the campaign messages queued for a customer.
func (ts *TestSuiteData) campaignMessages(local string) int {
	return ts.countRows(`
		SELECT      COUNT(*)
		FROM        outbox_events o
		INNER JOIN  customers c
		    ON      c.id::text = o.payload->>'customer_id'
		WHERE       o.event_type    = 'campaign.message'
		    AND     c.phone_number  = $1`,
		toE164(local),
	)
}

func (ts *TestSuiteData) TestCreateCampaign() {
	ts.Run("sending to the at-risk segment twice in a day reaches each customer once, and never the opted out", func() {
		yes, no := true, false
		agreed, optedOut, neverAsked := ts.atRiskCustomer(&yes), ts.atRiskCustomer(&no), ts.atRiskCustomer(nil)

		for i := 0; i < 2; i++ {
			w := ts.doRequest(http.MethodPost, "/api/v1/campaigns", map[string]interface{}{"idempotency_key": newKey(), "segment": "at_risk", "template": "come_back_v1"})
			ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		}

		ts.Equal(1, ts.campaignMessages(agreed))
		ts.Equal(0, ts.campaignMessages(optedOut))
		ts.Equal(0, ts.campaignMessages(neverAsked))
	})
}
