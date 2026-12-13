package service

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gofrs/uuid"
)

// visit is one past sale: how many days ago, its total and, for a weighed line, its grams.
type visit struct {
	daysAgo int
	total   int64
	grams   int64
}

// customerWithVisits creates a customer with the given past sales and returns their ID and local phone.
func (ts *TestSuiteData) customerWithVisits(visits ...visit) (uuid.UUID, string) {
	local := ts.newCustomerWithPoints(0)
	var customerID uuid.UUID
	ts.Require().NoError(testPool.QueryRow(context.Background(), "SELECT id FROM customers WHERE phone_number = $1", toE164(local)).Scan(&customerID))
	ts.addVisit(customerID, visits...)
	return customerID, local
}

// addVisit records past sales for a customer.
func (ts *TestSuiteData) addVisit(customerID uuid.UUID, visits ...visit) {
	ctx := context.Background()
	for _, v := range visits {
		var txnID uuid.UUID
		err := testPool.QueryRow(ctx, `
			INSERT INTO transactions (idempotency_key, customer_id, total_amount_kobo, payment_method, occurred_at)
			VALUES      (gen_random_uuid(), $1, $2, 'cash', now() - make_interval(days => $3))
			RETURNING   id`,
			customerID,
			v.total,
			v.daysAgo,
		).Scan(&txnID)
		ts.Require().NoError(err)
		if v.grams > 0 {
			_, err := testPool.Exec(ctx, `
				INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
				SELECT      $1, id, $2, unit_price_kobo, $3
				FROM        products
				WHERE       sku = $4`,
				txnID,
				v.grams,
				v.total,
				testWeightSKU,
			)
			ts.Require().NoError(err)
		}
	}
}

func (ts *TestSuiteData) refreshStats() {
	w := ts.doRequest(http.MethodPost, "/api/v1/analytics/refresh", nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
}

// segmentOf returns a customer's segment and how it was set.
func (ts *TestSuiteData) segmentOf(customerID uuid.UUID) (string, *string) {
	var segment string
	var source *string
	err := testPool.QueryRow(context.Background(), "SELECT segment, segment_source FROM customers WHERE id = $1", customerID).Scan(&segment, &source)
	ts.Require().NoError(err)
	return segment, source
}

func (ts *TestSuiteData) TestRefreshCustomerStats() {
	ts.Run("visits and spend match plain SQL", func() {
		customerID, _ := ts.customerWithVisits(
			visit{daysAgo: 1, total: 500_000},
			visit{daysAgo: 1, total: 250_000},
			visit{daysAgo: 10, total: 1_000_000},
			visit{daysAgo: 45, total: 2_000_000},
			visit{daysAgo: 100, total: 4_000_000},
		)
		ts.refreshStats()

		type stats struct {
			LastVisit                    time.Time
			Visits30, Visits90, VisitAll int
			Spend30, Spend90, SpendAll   int64
		}
		var got, want stats
		err := testPool.QueryRow(context.Background(), `
			SELECT      last_visit_at, visits_30d, visits_90d, visits_total, spend_30d_kobo, spend_90d_kobo, spend_total_kobo
			FROM        customer_stats
			WHERE       customer_id = $1`,
			customerID,
		).Scan(&got.LastVisit, &got.Visits30, &got.Visits90, &got.VisitAll, &got.Spend30, &got.Spend90, &got.SpendAll)
		ts.Require().NoError(err)
		err = testPool.QueryRow(context.Background(), `
			SELECT      MAX(occurred_at),
			            COUNT(*) FILTER (WHERE occurred_at > now() - interval '30 days'),
			            COUNT(*) FILTER (WHERE occurred_at > now() - interval '90 days'),
			            COUNT(*),
			            SUM(total_amount_kobo) FILTER (WHERE occurred_at > now() - interval '30 days'),
			            SUM(total_amount_kobo) FILTER (WHERE occurred_at > now() - interval '90 days'),
			            SUM(total_amount_kobo)
			FROM        transactions
			WHERE       customer_id = $1`,
			customerID,
		).Scan(&want.LastVisit, &want.Visits30, &want.Visits90, &want.VisitAll, &want.Spend30, &want.Spend90, &want.SpendAll)
		ts.Require().NoError(err)

		ts.Equal(want, got)
		ts.Equal(stats{Visits30: 3, Visits90: 4, VisitAll: 5, Spend30: 1_750_000, Spend90: 3_750_000, SpendAll: 7_750_000}, stats{
			Visits30: got.Visits30, Visits90: got.Visits90, VisitAll: got.VisitAll,
			Spend30: got.Spend30, Spend90: got.Spend90, SpendAll: got.SpendAll,
		})
	})

	ts.Run("a caterer's bulk tier changes as monthly spend crosses a threshold, and shows in the summary", func() {
		customerID, local := ts.customerWithVisits(visit{daysAgo: 5, total: 60_000_000})
		ts.refreshStats()
		ts.Equal("silver", ts.balanceOf(local)["bulk_tier"], "₦600,000 this month")

		ts.addVisit(customerID, visit{daysAgo: 2, total: 100_000_000})
		ts.refreshStats()
		ts.Equal("gold", ts.balanceOf(local)["bulk_tier"], "₦1,600,000 this month")
	})

	type args struct {
		visits []visit
		manual string
	}
	type expected struct {
		segment string
		source  interface{}
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{
			name:     "a caterer with big baskets is commercial",
			args:     args{visits: []visit{{daysAgo: 14, total: 12_000_000}, {daysAgo: 40, total: 9_000_000}}},
			expected: expected{segment: "commercial", source: "rule"},
		},
		{
			name:     "a caterer buying 15 kg a visit is commercial even with a smaller basket",
			args:     args{visits: []visit{{daysAgo: 6, total: 6_000_000, grams: 15_000}}},
			expected: expected{segment: "commercial", source: "rule"},
		},
		{
			name:     "a family shop is household",
			args:     args{visits: []visit{{daysAgo: 9, total: 1_200_000, grams: 2_000}, {daysAgo: 30, total: 800_000}}},
			expected: expected{segment: "household", source: "rule"},
		},
		{
			name:     "a segment set by hand never changes",
			args:     args{visits: []visit{{daysAgo: 3, total: 50_000_000, grams: 40_000}}, manual: "household"},
			expected: expected{segment: "household", source: "manual"},
		},
		{
			name:     "a customer with no visits in 90 days stays unclassified",
			args:     args{visits: []visit{{daysAgo: 120, total: 20_000_000}}},
			expected: expected{segment: "unclassified"},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			customerID, local := ts.customerWithVisits(tt.args.visits...)
			if tt.args.manual != "" {
				w := ts.doRequest(http.MethodPut, "/api/v1/customers/"+local+"/segment", map[string]interface{}{"segment": tt.args.manual})
				ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			}

			ts.refreshStats()

			segment, source := ts.segmentOf(customerID)
			ts.Equal(tt.expected.segment, segment)
			if tt.expected.source == nil {
				ts.Nil(source)
			} else {
				ts.Require().NotNil(source)
				ts.Equal(tt.expected.source, *source)
			}
		})
	}
}

func (ts *TestSuiteData) TestGetAtRiskCustomers() {
	tests := []struct {
		name     string
		visits   []visit
		expected bool
	}{
		{
			name:     "weekly for a month, then nothing for 20 days: at risk",
			visits:   []visit{{daysAgo: 20, total: 300_000}, {daysAgo: 27, total: 300_000}, {daysAgo: 34, total: 300_000}, {daysAgo: 41, total: 300_000}},
			expected: true,
		},
		{
			name:     "weekly and last seen 5 days ago: not at risk",
			visits:   []visit{{daysAgo: 5, total: 300_000}, {daysAgo: 12, total: 300_000}, {daysAgo: 19, total: 300_000}},
			expected: false,
		},
		{
			name:     "fewer than 3 visit days is never at risk",
			visits:   []visit{{daysAgo: 60, total: 300_000}, {daysAgo: 67, total: 300_000}},
			expected: false,
		},
		{
			name:     "two sales on one day count as one visit day",
			visits:   []visit{{daysAgo: 60, total: 300_000}, {daysAgo: 60, total: 300_000}, {daysAgo: 67, total: 300_000}},
			expected: false,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			customerID, _ := ts.customerWithVisits(tt.visits...)
			ts.refreshStats()

			found := false
			for offset := 0; ; offset += 500 {
				w := ts.doRequest(http.MethodGet, "/api/v1/analytics/at-risk?limit=500&offset="+strconv.Itoa(offset), nil)
				ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
				page := ts.decode(w)["customers"].([]interface{})
				for _, raw := range page {
					row := raw.(map[string]interface{})
					if row["customer_id"] == customerID.String() {
						found = true
						if tt.expected {
							ts.EqualValues(7, row["usual_gap_days"])
							ts.EqualValues(20, row["days_since_last_visit"])
						}
					}
				}
				if len(page) < 500 {
					break
				}
			}
			ts.Equal(tt.expected, found)
		})
	}
}

func (ts *TestSuiteData) TestSetSegment() {
	type args struct {
		segment string
		unknown bool
	}
	type expected struct {
		status  int
		code    string
		segment string
	}
	tests := []struct {
		name     string
		args     args
		expected expected
	}{
		{name: "sets commercial by hand, and the rule leaves it", args: args{segment: "commercial"}, expected: expected{status: http.StatusOK, segment: "commercial"}},
		{name: "auto hands the customer back to the rule", args: args{segment: "auto"}, expected: expected{status: http.StatusOK, segment: "household"}},
		{name: "refuses unclassified", args: args{segment: "unclassified"}, expected: expected{status: http.StatusBadRequest, code: "validation_error"}},
		{name: "refuses an unknown customer", args: args{segment: "household", unknown: true}, expected: expected{status: http.StatusNotFound, code: "not_found"}},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			customerID, local := ts.customerWithVisits(visit{daysAgo: 4, total: 900_000})
			w := ts.doRequest(http.MethodPut, "/api/v1/customers/"+local+"/segment", map[string]interface{}{"segment": "commercial"})
			ts.Require().Equal(http.StatusOK, w.Code)
			target := local
			if tt.args.unknown {
				target = randomLocalPhone()
			}

			w = ts.doRequest(http.MethodPut, "/api/v1/customers/"+target+"/segment", map[string]interface{}{"segment": tt.args.segment})
			ts.Require().Equal(tt.expected.status, w.Code, w.Body.String())
			if tt.expected.code != "" {
				ts.Equal(tt.expected.code, ts.decode(w)["error"])
				return
			}
			ts.refreshStats()
			segment, _ := ts.segmentOf(customerID)
			ts.Equal(tt.expected.segment, segment)
		})
	}
}

// basketsWith records sales that each contain both products.
func (ts *TestSuiteData) basketsWith(skuA, skuB string, count int) {
	_, err := testPool.Exec(context.Background(), `
		WITH t AS (
		    INSERT INTO transactions (idempotency_key, total_amount_kobo, payment_method, occurred_at)
		    SELECT      gen_random_uuid(), 200, 'cash', now() - interval '1 day'
		    FROM        generate_series(1, $3)
		    RETURNING   id
		)
		INSERT INTO transaction_items (transaction_id, product_id, quantity_or_grams, unit_price_kobo, line_total_kobo)
		SELECT      t.id, p.id, 1, 100, 100
		FROM        t, products p
		WHERE       p.sku IN ($1, $2)`,
		skuA,
		skuB,
		count,
	)
	ts.Require().NoError(err)
}

func (ts *TestSuiteData) TestGetProductPairs() {
	tests := []struct {
		name     string
		baskets  int
		expected bool
	}{
		{name: "a pair in 30 baskets is at the top", baskets: 30, expected: true},
		{name: "a pair in fewer than 20 baskets is left out", baskets: 19, expected: false},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			chicken, maggi := ts.newWeighedProduct(), ts.newUnitProduct()
			ts.basketsWith(chicken, maggi, tt.baskets)

			w := ts.doRequest(http.MethodGet, "/api/v1/analytics/product-pairs?limit=500", nil)
			ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			pairs := ts.decode(w)["pairs"].([]interface{})

			var found map[string]interface{}
			for _, raw := range pairs {
				p := raw.(map[string]interface{})
				if (p["sku_a"] == chicken && p["sku_b"] == maggi) || (p["sku_a"] == maggi && p["sku_b"] == chicken) {
					found = p
				}
			}
			if !tt.expected {
				ts.Nil(found)
				return
			}
			ts.Require().NotNil(found)
			ts.EqualValues(tt.baskets, found["baskets"])
			// near the top: no pair is further above chance
			ts.Equal(pairs[0].(map[string]interface{})["lift"], found["lift"])
		})
	}
}
