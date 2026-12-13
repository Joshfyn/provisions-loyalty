package service

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// readCSV fetches a report as CSV and returns its rows without the header.
func (ts *TestSuiteData) readCSV(path string) [][]string {
	w := ts.doRequest(http.MethodGet, path, nil)
	ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	ts.Contains(w.Header().Get("Content-Type"), "text/csv")
	rows, err := csv.NewReader(strings.NewReader(w.Body.String())).ReadAll()
	ts.Require().NoError(err)
	return rows[1:]
}

// csvRowFor returns the first CSV row whose column col equals value.
func csvRowFor(rows [][]string, col int, value string) []string {
	for _, r := range rows {
		if r[col] == value {
			return r
		}
	}
	return nil
}

func thisMonth() string {
	return time.Now().In(time.FixedZone("WAT", 3600)).Format("2006-01")
}

func (ts *TestSuiteData) TestGetStockValueReport() {
	ts.Run("the total is the sum of quantity x average cost per item, and the CSV matches", func() {
		skus := []string{ts.stockedChicken(), ts.stockedChicken()}

		w := ts.doRequest(http.MethodGet, "/api/v1/reports/stock-value", nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		body := ts.decode(w)

		var sum float64
		for _, raw := range body["items"].([]interface{}) {
			r := raw.(map[string]interface{})
			if r["average_cost_kobo"] != nil && r["quantity_on_hand"].(float64) > 0 {
				per := 1.0
				if r["unit_type"] == "weight_grams" {
					per = 1000
				}
				ts.Equal(float64(int64(r["quantity_on_hand"].(float64)*r["average_cost_kobo"].(float64)/per+0.5)), r["value_kobo"])
			}
			sum += r["value_kobo"].(float64)
			for _, sku := range skus {
				if r["sku"] == sku {
					ts.EqualValues(30_000_000, r["value_kobo"], "100 kg at ₦3,000 a kg")
				}
			}
		}
		ts.Equal(sum, body["total_value_kobo"])

		rows := ts.readCSV("/api/v1/reports/stock-value?format=csv")
		ts.Equal(strconv.FormatInt(int64(sum), 10), csvRowFor(rows, 0, "TOTAL")[6])
		ts.Equal("30000000", csvRowFor(rows, 1, skus[0])[6])
	})
}

func (ts *TestSuiteData) TestGetMarginReport() {
	ts.Run("each item shows sales, cost of goods and margin matching plain SQL, and the CSV matches", func() {
		sku := ts.stockedChicken()
		status, _ := syncSales(ts.T(), newSale("", 900_000, line{SKU: sku, QuantityOrGrams: 2_000, UnitPriceKobo: 450_000}))
		ts.Require().Equal(http.StatusOK, status)

		w := ts.doRequest(http.MethodGet, "/api/v1/reports/margin?month="+thisMonth(), nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		var row map[string]interface{}
		for _, raw := range ts.decode(w)["items"].([]interface{}) {
			if r := raw.(map[string]interface{}); r["sku"] == sku {
				row = r
			}
		}
		ts.Require().NotNil(row)

		var sales, cost int64
		err := testPool.QueryRow(context.Background(), `
			SELECT      SUM(ti.line_total_kobo),
			            SUM((ti.quantity_or_grams * sm.unit_cost_kobo + 500) / 1000)
			FROM        transaction_items ti
			INNER JOIN  products p
			    ON      p.id = ti.product_id
			INNER JOIN  stock_movements sm
			    ON      sm.transaction_id = ti.transaction_id
			    AND     sm.product_id     = ti.product_id
			WHERE       p.sku = $1`,
			sku,
		).Scan(&sales, &cost)
		ts.Require().NoError(err)
		ts.EqualValues(sales, row["sales_kobo"])
		ts.EqualValues(cost, row["cost_kobo"])
		ts.EqualValues(sales-cost, row["margin_kobo"])
		ts.EqualValues(900_000, sales)
		ts.EqualValues(600_000, cost, "2 kg at the ₦3,000 a kg it cost when sold")

		csvRow := csvRowFor(ts.readCSV("/api/v1/reports/margin?format=csv&month="+thisMonth()), 2, sku)
		ts.Equal([]string{"900000", "600000", "300000", "3333"}, csvRow[4:8])
	})
}

func (ts *TestSuiteData) TestGetLossesReport() {
	ts.Run("losses split by reason with cost value, and the CSV matches", func() {
		sku := ts.stockedChicken()
		for reason, grams := range map[string]int64{"thawed": 12_000, "expired": 1_000} {
			w := ts.doRequest(http.MethodPost, "/api/v1/inventory/waste", map[string]interface{}{"idempotency_key": newKey(), "sku": sku, "quantity": grams, "reason": reason})
			ts.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
		}
		// 87 kg expected, 80 kg counted: 7 kg short
		id := ts.startCount(sku)
		ts.Require().Equal(http.StatusOK, ts.enterCount(id, sku, "80").Code)
		ts.Require().Equal(http.StatusOK, ts.countAction(id, "close").Code)
		ts.Require().Equal(http.StatusOK, ts.countAction(id, "approve").Code)

		w := ts.doRequest(http.MethodGet, "/api/v1/reports/losses?month="+thisMonth(), nil)
		ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
		got := map[string]float64{}
		for _, raw := range ts.decode(w)["items"].([]interface{}) {
			if r := raw.(map[string]interface{}); r["sku"] == sku {
				got[r["reason"].(string)] = r["value_kobo"].(float64)
			}
		}
		ts.Equal(map[string]float64{"thawed": 3_600_000, "expired": 300_000, "count_difference": 2_100_000}, got)

		rows := ts.readCSV("/api/v1/reports/losses?format=csv&month=" + thisMonth())
		for _, r := range rows {
			if r[1] == sku {
				ts.Equal(strconv.FormatInt(int64(got[r[0]]), 10), r[5])
			}
		}
	})
}
