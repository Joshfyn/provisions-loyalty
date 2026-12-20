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

	"provisions-loyalty/lib/barcode"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/devicekey"
	"provisions-loyalty/lib/ratelimit"
	clog "provisions-loyalty/logger"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testUnitSKU     = "TEST-UNIT-SEASONING"
	testUnitPrice   = 190_000
	testWeightSKU   = "TEST-WGT-CHICKEN"
	testWeightPrice = 450_000
	testOwnerKey    = "test-owner-key"
	// testOwnerPassword's hash is fixed here so tests skip the slow hashing
	testOwnerPassword     = "test-owner-password"
	testOwnerPasswordHash = "pbkdf2-sha256$600000$aMwfPS0zq1QMvG/m8HjutQ$L2z68nN8wB1ivaK5ELxAbzkRZr9W+eEVo5QJuHot4S4"
)

var (
	testPool      *pgxpool.Pool
	testRouter    *gin.Engine
	testDeviceKey string
)

func newTestRouter(limiter ratelimit.ILimiter) *gin.Engine {
	return NewLoyaltyRouter(&LoyaltyService{
		DB:                testPool,
		Limiter:           limiter,
		Logger:            *clog.MustNew(ServiceName, ""),
		KoboPerPoint:      10_000,
		MaxClockSkew:      5 * time.Minute,
		OwnerPasswordHash: testOwnerPasswordHash,
	})
}

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		fmt.Println("TEST_DATABASE_URL not set; skipping service tests")
		os.Exit(m.Run())
	}

	os.Setenv("OWNER_API_KEY", testOwnerKey)
	testPool = db.MustConnect(databaseURL)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO categories (name) VALUES ('test') ON CONFLICT (name) DO NOTHING;
		INSERT INTO products (sku, name, category_id, unit_type, unit_price_kobo, is_active)
		SELECT v.sku, v.sku, c.id, v.unit_type::product_unit_type, v.price, TRUE
		FROM (VALUES
			('TEST-UNIT-SEASONING', 'unit', 190000),
			('TEST-WGT-CHICKEN', 'weight_grams', 450000),
			('SEA-MAGGI-STAR', 'unit', 190000),
			('FRZ-CHK-SOFT', 'weight_grams', 450000)
		) AS v (sku, unit_type, price)
		CROSS JOIN categories c WHERE c.name = 'test'
		ON CONFLICT (sku) DO UPDATE SET unit_price_kobo = EXCLUDED.unit_price_kobo, is_active = TRUE`)
	if err != nil {
		fmt.Println("failed to seed test products:", err)
		os.Exit(1)
	}

	testDeviceKey, err = devicekey.New()
	if err == nil {
		device := model.Device{Name: "test-" + testDeviceKey[5:15]}
		err = device.CreateDevice(context.Background(), testPool, devicekey.Hash(testDeviceKey))
	}
	if err != nil {
		fmt.Println("failed to create test device:", err)
		os.Exit(1)
	}

	gin.SetMode(gin.TestMode)
	testRouter = newTestRouter(nil)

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

func randomSKU() string {
	return fmt.Sprintf("TEST-%012d", rand.Int64N(1_000_000_000_000))
}

func randomPLU() string {
	return fmt.Sprintf("%05d", rand.IntN(100_000))
}

// randomGTIN returns a valid EAN-13 in the GS1 in-store range, which no real product uses.
func randomGTIN() string {
	body := fmt.Sprintf("29%010d", rand.IntN(10_000_000_000))
	return body + string('0'+barcode.CheckDigit(body))
}

func toE164(local string) string {
	return "+234" + local[1:]
}

func doJSON(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return doJSONWith(t, method, path, body, map[string]string{"X-DEVICE-KEY": testDeviceKey})
}

func ownerJSON(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return doJSONWith(t, method, path, body, map[string]string{"X-OWNER-KEY": testOwnerKey})
}

func doJSONWith(t *testing.T, method, path string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	return serveJSON(t, testRouter, method, path, body, headers)
}

func serveJSON(t *testing.T, router *gin.Engine, method, path string, body any, headers map[string]string) (int, map[string]any) {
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
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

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
