package service

import (
	"context"
	"net/http"
	"time"

	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/devicekey"
)

// heldElsewhere is what the till with key sees as held by other tills for sku.
func (ts *TestSuiteData) heldElsewhere(key, sku string) float64 {
	w := ts.doRequestWithKey(http.MethodGet, "/api/v1/stock-levels", nil, "X-DEVICE-KEY", key)
	ts.Require().Equal(http.StatusOK, w.Code)
	for _, l := range ts.decode(w)["levels"].([]interface{}) {
		if level := l.(map[string]interface{}); level["sku"] == sku {
			return level["held_elsewhere"].(float64)
		}
	}
	ts.FailNow("sku not in stock levels")
	return 0
}

func (ts *TestSuiteData) TestReplaceHolds() {
	tests := []struct {
		name       string
		beforeTest func(key, sku string)
		expected   float64
	}{
		{
			name:     "other tills count the held items",
			expected: 600,
		},
		{
			name: "an empty list releases the holds",
			beforeTest: func(key, _ string) {
				w := ts.doRequestWithKey(http.MethodPut, "/api/v1/holds", map[string]interface{}{"holds": []interface{}{}}, "X-DEVICE-KEY", key)
				ts.Require().Equal(http.StatusOK, w.Code)
			},
			expected: 0,
		},
		{
			name: "holds not sent again for 4 hours stop counting",
			beforeTest: func(key, _ string) {
				_, err := testPool.Exec(context.Background(), "UPDATE till_holds SET updated_at = now() - interval '5 hours' WHERE device_id = (SELECT id FROM devices WHERE key_hash = $1)", devicekey.Hash(key))
				ts.Require().NoError(err)
			},
			expected: 0,
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			sku := newStockProduct(ts.T(), 1000)
			key := "till-hold-" + uuid.Must(uuid.NewV4()).String()
			_, err := testPool.Exec(context.Background(), "INSERT INTO devices (name, key_hash) VALUES ($1, $2)", key, devicekey.Hash(key))
			ts.Require().NoError(err)

			hold := map[string]interface{}{
				"id":      uuid.Must(uuid.NewV4()).String(),
				"held_at": time.Now(),
				"lines": []map[string]interface{}{
					{"sku": sku, "quantity_or_grams": 400},
					{"sku": sku, "quantity_or_grams": 200},
				},
			}
			w := ts.doRequestWithKey(http.MethodPut, "/api/v1/holds", map[string]interface{}{"holds": []interface{}{hold}}, "X-DEVICE-KEY", key)
			ts.Require().Equal(http.StatusOK, w.Code, w.Body.String())
			ts.Equal(float64(0), ts.heldElsewhere(key, sku), "a till doesn't count its own holds twice")

			if tt.beforeTest != nil {
				tt.beforeTest(key, sku)
			}
			ts.Equal(tt.expected, ts.heldElsewhere(testDeviceKey, sku))
		})
	}
}
