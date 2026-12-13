package service

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"provisions-loyalty/lib/devicekey"
	"provisions-loyalty/loyalty/model"
	"sync"
	"testing"

	"github.com/gofrs/uuid"
)

func TestSyncTransactions(t *testing.T) {
	requireDB(t)

	t.Run("creates sale and awards points", func(t *testing.T) {
		_, body := syncSales(t, newSale(randomLocalPhone(), 1_055_000, standardLines()...))
		r := result(t, body, 0)
		if r["status"] != "created" || r["points_awarded"] != float64(105) {
			t.Fatalf("unexpected result %v", r)
		}
	})

	t.Run("retry is a duplicate with one ledger row", func(t *testing.T) {
		sale := newSale(randomLocalPhone(), 1_055_000, standardLines()...)
		_, first := syncSales(t, sale)
		_, retry := syncSales(t, sale)
		id := result(t, first, 0)["transaction"].(map[string]any)["id"]
		r := result(t, retry, 0)
		if r["status"] != "duplicate" || r["transaction"].(map[string]any)["id"] != id || r["points_awarded"] != float64(105) {
			t.Fatalf("unexpected retry %v", r)
		}
		if n := countRows(t, "SELECT COUNT(*) FROM loyalty_ledger WHERE transaction_id = $1", id); n != 1 {
			t.Fatalf("ledger rows = %d, want 1", n)
		}
	})

	t.Run("concurrent retries store one sale", func(t *testing.T) {
		sale := newSale(randomLocalPhone(), 1_055_000, standardLines()...)
		var wg sync.WaitGroup
		statuses := make([]int, 10)
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				statuses[i], _ = syncSales(t, sale)
			}(i)
		}
		wg.Wait()
		for _, s := range statuses {
			if s != http.StatusOK {
				t.Fatalf("statuses = %v, want all 200", statuses)
			}
		}
		key := sale["idempotency_key"]
		if n := countRows(t, "SELECT COUNT(*) FROM transactions WHERE idempotency_key = $1", key); n != 1 {
			t.Fatalf("transactions = %d, want 1", n)
		}
		if n := countRows(t, "SELECT COUNT(*) FROM loyalty_ledger l JOIN transactions t ON t.id = l.transaction_id WHERE t.idempotency_key = $1", key); n != 1 {
			t.Fatalf("ledger rows = %d, want 1", n)
		}
	})

	weightCases := []struct {
		name         string
		grams, price int64
		want         int64
	}{
		{"1.5kg at 648,500 per kg", 1500, 648_500, 972_750},
		{"333g rounds half up", 333, 499_500, 166_334},
	}
	for _, tc := range weightCases {
		t.Run("weight "+tc.name, func(t *testing.T) {
			_, body := syncSales(t, newSale("", tc.want, line{SKU: testWeightSKU, QuantityOrGrams: tc.grams, UnitPriceKobo: tc.price}))
			if r := result(t, body, 0); r["status"] != "created" {
				t.Fatalf("unexpected result %v", r)
			}
		})
	}

	t.Run("walk-in earns no points", func(t *testing.T) {
		_, body := syncSales(t, newSale("", 1_055_000, standardLines()...))
		r := result(t, body, 0)
		if r["status"] != "created" || r["points_awarded"] != float64(0) || r["transaction"].(map[string]any)["customer_id"] != nil {
			t.Fatalf("unexpected walk-in %v", r)
		}
	})

	fixtures, _ := filepath.Glob("../../../docs/fixtures/sync_*.json")
	if len(fixtures) == 0 {
		t.Fatal("no sync fixtures found in docs/fixtures")
	}
	for _, path := range fixtures {
		t.Run("fixture "+filepath.Base(path), func(t *testing.T) {
			var fx struct {
				Request struct {
					Transactions []map[string]any `json:"transactions"`
				} `json:"request"`
				Expected []map[string]any `json:"expected_results"`
			}
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(content, &fx); err != nil {
				t.Fatal(err)
			}

			fresh := map[string]string{}
			rekey := func(m map[string]any) {
				key, ok := m["idempotency_key"].(string)
				if _, err := uuid.FromString(key); !ok || err != nil {
					return
				}
				if fresh[key] == "" {
					fresh[key] = uuid.Must(uuid.NewV4()).String()
				}
				m["idempotency_key"] = fresh[key]
			}
			for _, sale := range fx.Request.Transactions {
				rekey(sale)
			}
			for _, want := range fx.Expected {
				rekey(want)
			}

			status, body := syncSales(t, fx.Request.Transactions...)
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
			for i, want := range fx.Expected {
				if err := containsJSON(want, result(t, body, i)); err != nil {
					t.Errorf("result %d: %v", i, err)
				}
			}
		})
	}

	t.Run("unexpected failure stays on its own sale", func(t *testing.T) {
		ctx := context.Background()
		_, err := testPool.Exec(ctx, `
			CREATE OR REPLACE FUNCTION test_fail_sale() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.total_amount_kobo = 190001 THEN RAISE EXCEPTION 'forced failure'; END IF;
				RETURN NEW;
			END $$;
			DROP TRIGGER IF EXISTS test_fail_sale ON transactions;
			CREATE TRIGGER test_fail_sale BEFORE INSERT ON transactions FOR EACH ROW EXECUTE FUNCTION test_fail_sale();`)
		if err != nil {
			t.Fatal(err)
		}
		defer testPool.Exec(ctx, "DROP TRIGGER IF EXISTS test_fail_sale ON transactions; DROP FUNCTION IF EXISTS test_fail_sale();")

		broken := newSale("", 190_001, line{SKU: testUnitSKU, QuantityOrGrams: 1, UnitPriceKobo: 190_001})
		status, body := syncSales(t, newSale("", 1_055_000, standardLines()...), broken, newSale("", 1_055_000, standardLines()...))
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		got := []any{result(t, body, 0)["status"], result(t, body, 1)["status"], result(t, body, 2)["status"]}
		if got[0] != "created" || got[1] != "failed" || got[2] != "created" {
			t.Fatalf("statuses = %v, want created, failed, created", got)
		}
	})

	t.Run("till price different from the catalogue is saved and flagged", func(t *testing.T) {
		_, body := syncSales(t, newSale("", 600_000, line{SKU: testWeightSKU, QuantityOrGrams: 1500, UnitPriceKobo: 400_000}))
		r := result(t, body, 0)
		warnings, _ := r["warnings"].([]any)
		if r["status"] != "created" || len(warnings) != 1 || warnings[0].(map[string]any)["code"] != "PRICE_MISMATCH" {
			t.Fatalf("unexpected result %v", r)
		}
		id := r["transaction"].(map[string]any)["id"]
		if n := countRows(t, "SELECT COUNT(*) FROM transaction_items WHERE transaction_id = $1 AND price_mismatch AND catalogue_price_kobo = 450000", id); n != 1 {
			t.Fatalf("flagged lines = %d, want 1", n)
		}
	})

	t.Run("needs a valid device key", func(t *testing.T) {
		sale := newSale("", 1_055_000, standardLines()...)
		for _, headers := range []map[string]string{nil, {"X-DEVICE-KEY": "till_wrong"}} {
			if status, _ := doJSONWith(t, http.MethodPost, "/api/v1/transactions/sync", map[string]any{"transactions": []any{sale}}, headers); status != http.StatusUnauthorized {
				t.Fatalf("headers %v: status = %d, want 401", headers, status)
			}
		}
	})

	t.Run("switched-off till is refused on its next request", func(t *testing.T) {
		key, _ := devicekey.New()
		device := model.Device{Name: "off-" + key[5:15]}
		if err := device.CreateDevice(context.Background(), testPool, devicekey.Hash(key)); err != nil {
			t.Fatal(err)
		}
		headers := map[string]string{"X-DEVICE-KEY": key}
		sync := func() int {
			status, _ := doJSONWith(t, http.MethodPost, "/api/v1/transactions/sync", map[string]any{"transactions": []any{newSale("", 1_055_000, standardLines()...)}}, headers)
			return status
		}
		if s := sync(); s != http.StatusOK {
			t.Fatalf("before = %d, want 200", s)
		}
		device.SetDeviceActive(context.Background(), testPool, false)
		if s := sync(); s != http.StatusUnauthorized {
			t.Fatalf("after = %d, want 401", s)
		}
	})

	t.Run("device on the sale is the authenticated till", func(t *testing.T) {
		sale := newSale("", 1_055_000, standardLines()...)
		sale["device_id"] = "fake"
		_, body := syncSales(t, sale)
		if got := result(t, body, 0)["transaction"].(map[string]any)["device_id"]; got == "fake" || got == nil {
			t.Fatalf("device_id = %v, want the till's id", got)
		}
	})

	t.Run("malformed envelope is 400", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodPost, "/api/v1/transactions/sync", map[string]any{"foo": 1}); status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", status)
		}
	})
}

// TestSyncTransactions covers the outbox event each saved sale queues. The older checks are in the plain TestSyncTransactions.
func (ts *TestSuiteData) TestSyncTransactions() {
	ctx := context.Background()
	// fails a sale after its outbox row is written, for one total only
	_, err := testPool.Exec(ctx, `
		CREATE OR REPLACE FUNCTION test_fail_after_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.payload->>'total_amount_kobo' = '7770001' THEN RAISE EXCEPTION 'forced failure after outbox'; END IF;
			RETURN NEW;
		END $$;
		DROP TRIGGER IF EXISTS test_fail_after_outbox ON outbox_events;
		CREATE TRIGGER test_fail_after_outbox AFTER INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION test_fail_after_outbox();`)
	ts.Require().NoError(err)
	defer testPool.Exec(ctx, "DROP TRIGGER IF EXISTS test_fail_after_outbox ON outbox_events; DROP FUNCTION IF EXISTS test_fail_after_outbox();")

	type args struct {
		customer bool
		total    int64
		resend   bool
	}
	type expected struct {
		status string
		events int
	}
	tests := []struct {
		name       string
		args       args
		expected   expected
		expectedFn func(sale map[string]interface{})
	}{
		{
			name:     "a saved sale queues one transaction.created event",
			args:     args{customer: true, total: 1_055_000},
			expected: expected{status: "created", events: 1},
			expectedFn: func(sale map[string]interface{}) {
				var payload string
				err := testPool.QueryRow(ctx, `
					SELECT      o.payload::text
					FROM        outbox_events o
					INNER JOIN  transactions t
					    ON      t.id = o.aggregate_id
					WHERE       t.idempotency_key = $1`,
					sale["idempotency_key"],
				).Scan(&payload)
				ts.Require().NoError(err)
				ts.Contains(payload, `"points_awarded": 105`)
				ts.Contains(payload, `"total_amount_kobo": 1055000`)
				ts.NotRegexp(phonePattern, payload)
			},
		},
		{
			name:     "a resent sale is a duplicate and adds no event",
			args:     args{customer: true, total: 1_055_000, resend: true},
			expected: expected{status: "duplicate", events: 1},
		},
		{
			name:     "a walk-in sale queues an event too",
			args:     args{total: 1_055_000},
			expected: expected{status: "created", events: 1},
		},
		{
			name:     "a sale that fails after its event is written leaves neither",
			args:     args{total: 7_770_001},
			expected: expected{status: "failed", events: 0},
			expectedFn: func(sale map[string]interface{}) {
				ts.Equal(0, ts.countRows("SELECT COUNT(*) FROM transactions WHERE idempotency_key = $1", sale["idempotency_key"]))
			},
		},
	}

	for _, tt := range tests {
		ts.Run(tt.name, func() {
			phone := ""
			if tt.args.customer {
				phone = randomLocalPhone()
			}
			lines := standardLines()
			if tt.args.total == 7_770_001 {
				lines = []line{{SKU: testUnitSKU, QuantityOrGrams: 1, UnitPriceKobo: 7_770_001}}
			}
			sale := newSale(phone, tt.args.total, lines...)
			if tt.args.resend {
				syncSales(ts.T(), sale)
			}

			status, body := syncSales(ts.T(), sale)
			ts.Require().Equal(http.StatusOK, status)
			ts.Equal(tt.expected.status, result(ts.T(), body, 0)["status"])
			ts.Equal(tt.expected.events, ts.countRows(`
				SELECT      COUNT(*)
				FROM        outbox_events o
				INNER JOIN  transactions t
				    ON      t.id = o.aggregate_id
				WHERE       t.idempotency_key = $1
				    AND     o.event_type      = 'transaction.created'`,
				sale["idempotency_key"],
			))
			if tt.expectedFn != nil {
				tt.expectedFn(sale)
			}
		})
	}
}
