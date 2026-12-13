package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"provisions-loyalty/lib/db"
	clog "provisions-loyalty/logger"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testUnitSKU     = "TEST-UNIT-SEASONING"
	testUnitPrice   = 190_000
	testWeightSKU   = "TEST-WGT-CHICKEN"
	testWeightPrice = 450_000
)

var (
	testPool   *pgxpool.Pool
	testRouter *gin.Engine
)

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		fmt.Println("TEST_DATABASE_URL not set; skipping service tests")
		os.Exit(m.Run())
	}

	testPool = db.MustConnect(databaseURL)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO products (sku, name, category, unit_type, unit_price_kobo, is_active)
		VALUES ($1, $1, 'test', 'unit', $2, TRUE), ($3, $3, 'test', 'weight_grams', $4, TRUE),
			('SEA-MAGGI-STAR', 'Maggi Star Seasoning Cubes (100 pcs)', 'seasoning', 'unit', 190000, TRUE),
			('FRZ-CHK-SOFT', 'Soft Chicken (Whole)', 'poultry', 'weight_grams', 450000, TRUE)
		ON CONFLICT (sku) DO UPDATE
		SET unit_type = EXCLUDED.unit_type, unit_price_kobo = EXCLUDED.unit_price_kobo, is_active = TRUE`,
		testUnitSKU, testUnitPrice, testWeightSKU, testWeightPrice)
	if err != nil {
		fmt.Println("failed to seed test products:", err)
		os.Exit(1)
	}

	gin.SetMode(gin.TestMode)
	testRouter = NewLoyaltyRouter(&LoyaltyService{
		DB:           testPool,
		Logger:       *clog.MustNew(ServiceName, ""),
		KoboPerPoint: 10_000,
		MaxClockSkew: 5 * time.Minute,
	})

	code := m.Run()
	testPool.Close()
	os.Exit(code)
}

func requireDB(t *testing.T) {
	t.Helper()
	if testPool == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
}

func randomLocalPhone() string {
	return fmt.Sprintf("08012%06d", rand.IntN(1_000_000))
}

func toE164(local string) string {
	return "+234" + local[1:]
}

func doJSON(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	var decoded map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid JSON response %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, decoded
}

type line struct {
	SKU             string `json:"sku"`
	QuantityOrGrams int64  `json:"quantity_or_grams"`
	UnitPriceKobo   int64  `json:"unit_price_kobo"`
}

func newSale(customerPhone string, total int64, lines ...line) map[string]any {
	sale := map[string]any{
		"idempotency_key":   uuid.Must(uuid.NewV4()).String(),
		"payment_method":    "pos_card",
		"total_amount_kobo": total,
		"occurred_at":       time.Now().Add(-time.Minute).Format(time.RFC3339),
		"device_id":         "till-test",
		"items":             lines,
	}
	if customerPhone != "" {
		sale["customer_phone"] = customerPhone
	}
	return sale
}

func standardLines() []line {
	return []line{
		{SKU: testUnitSKU, QuantityOrGrams: 2, UnitPriceKobo: testUnitPrice},
		{SKU: testWeightSKU, QuantityOrGrams: 1500, UnitPriceKobo: testWeightPrice},
	}
}

func syncSales(t *testing.T, sales ...map[string]any) (int, map[string]any) {
	t.Helper()
	return doJSON(t, http.MethodPost, "/api/v1/transactions/sync", map[string]any{"transactions": sales})
}

func result(t *testing.T, body map[string]any, i int) map[string]any {
	t.Helper()
	return body["results"].([]any)[i].(map[string]any)
}

// containsJSON checks that every field in want is in got with the same JSON type and value.
func containsJSON(want, got any) error {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("want object, got %T %v", got, got)
		}
		for k, v := range w {
			gv, present := g[k]
			if !present {
				return fmt.Errorf("missing field %q", k)
			}
			if err := containsJSON(v, gv); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
		return nil
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Errorf("want %v, got %v", w, got)
		}
		for i := range w {
			if err := containsJSON(w[i], g[i]); err != nil {
				return fmt.Errorf("[%d]: %w", i, err)
			}
		}
		return nil
	default:
		if fmt.Sprintf("%T", want) != fmt.Sprintf("%T", got) || want != got {
			return fmt.Errorf("want %T %v, got %T %v", want, want, got, got)
		}
		return nil
	}
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
