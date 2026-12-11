package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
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
		fmt.Println("TEST_DATABASE_URL not set; skipping integration tests")
		os.Exit(m.Run())
	}

	testPool = db.MustConnect(databaseURL)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO products (sku, name, category, unit_type, unit_price_kobo, is_active)
		VALUES ($1, $1, 'test', 'unit', $2, TRUE), ($3, $3, 'test', 'weight_grams', $4, TRUE)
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
	var reader *bytes.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, reader)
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

func firstResult(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	results := body["results"].([]any)
	return results[0].(map[string]any)
}

func TestHealth(t *testing.T) {
	requireDB(t)
	status, body := doJSON(t, http.MethodGet, "/health", nil)
	if status != http.StatusOK || body["db"] != "up" {
		t.Fatalf("health = %d %v, want 200 with db up", status, body)
	}
}

func TestLookupOrCreateCustomer(t *testing.T) {
	requireDB(t)
	local := randomLocalPhone()

	status, first := doJSON(t, http.MethodPost, "/api/v1/customers/lookup-or-create", map[string]any{"phone_number": local})
	if status != http.StatusCreated {
		t.Fatalf("first lookup status = %d, want 201", status)
	}
	customer := first["customer"].(map[string]any)
	if customer["phone_number"] != toE164(local) || customer["segment"] != "unclassified" {
		t.Fatalf("unexpected customer %v", customer)
	}

	status, second := doJSON(t, http.MethodPost, "/api/v1/customers/lookup-or-create", map[string]any{"phone_number": toE164(local)})
	if status != http.StatusOK {
		t.Fatalf("second lookup status = %d, want 200", status)
	}
	if second["customer"].(map[string]any)["id"] != customer["id"] {
		t.Fatalf("second lookup returned a different customer")
	}
}

func TestLookupOrCreateFillsMissingNameOnly(t *testing.T) {
	requireDB(t)
	local := randomLocalPhone()
	path := "/api/v1/customers/lookup-or-create"

	doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local})
	_, named := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local, "full_name": "Sample Customer"})
	if got := named["customer"].(map[string]any)["full_name"]; got != "Sample Customer" {
		t.Fatalf("full_name = %v, want Sample Customer", got)
	}

	_, renamed := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local, "full_name": "Sample Other"})
	if got := renamed["customer"].(map[string]any)["full_name"]; got != "Sample Customer" {
		t.Fatalf("full_name = %v, want it unchanged", got)
	}
}

func TestLookupOrCreateRejectsInvalidPhone(t *testing.T) {
	requireDB(t)
	status, _ := doJSON(t, http.MethodPost, "/api/v1/customers/lookup-or-create", map[string]any{"phone_number": "123456"})
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}

func TestCustomerSummaryNotFound(t *testing.T) {
	requireDB(t)
	status, _ := doJSON(t, http.MethodGet, "/api/v1/customers/"+randomLocalPhone()+"/summary", nil)
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}
}

func TestCustomerSummaryAfterPurchase(t *testing.T) {
	requireDB(t)
	local := randomLocalPhone()

	_, synced := syncSales(t, newSale(local, 900_000, line{SKU: testWeightSKU, QuantityOrGrams: 2000, UnitPriceKobo: testWeightPrice}))
	if firstResult(t, synced)["status"] != "created" {
		t.Fatalf("sale not created: %v", synced)
	}

	status, summary := doJSON(t, http.MethodGet, "/api/v1/customers/"+url.PathEscape(toE164(local))+"/summary", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if summary["total_spend_kobo"] != float64(900_000) || summary["points_balance"] != float64(90) || summary["transaction_count"] != float64(1) {
		t.Fatalf("unexpected summary %v", summary)
	}
	topItem := summary["top_items"].([]any)[0].(map[string]any)
	if topItem["sku"] != testWeightSKU || topItem["total_quantity_or_grams"] != float64(2000) {
		t.Fatalf("unexpected top item %v", topItem)
	}
}

func TestSyncCreatesSaleAndAwardsPoints(t *testing.T) {
	requireDB(t)
	status, body := syncSales(t, newSale(randomLocalPhone(), 1_055_000, standardLines()...))
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	result := firstResult(t, body)
	if result["status"] != "created" || result["points_awarded"] != float64(105) {
		t.Fatalf("unexpected result %v", result)
	}

	txnID := result["transaction"].(map[string]any)["id"]
	rows, err := testPool.Query(context.Background(), "SELECT line_total_kobo FROM transaction_items WHERE transaction_id = $1 ORDER BY line_total_kobo", txnID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var totals []int64
	for rows.Next() {
		var total int64
		if err := rows.Scan(&total); err != nil {
			t.Fatal(err)
		}
		totals = append(totals, total)
	}
	if len(totals) != 2 || totals[0] != 380_000 || totals[1] != 675_000 {
		t.Fatalf("line totals = %v, want [380000 675000]", totals)
	}
}

func TestSyncRetryIsDuplicate(t *testing.T) {
	requireDB(t)
	sale := newSale(randomLocalPhone(), 1_055_000, standardLines()...)

	_, first := syncSales(t, sale)
	status, retry := syncSales(t, sale)
	if status != http.StatusOK {
		t.Fatalf("retry status = %d, want 200", status)
	}

	original := firstResult(t, first)
	duplicate := firstResult(t, retry)
	txnID := original["transaction"].(map[string]any)["id"]
	if duplicate["status"] != "duplicate" || duplicate["transaction"].(map[string]any)["id"] != txnID || duplicate["points_awarded"] != float64(105) {
		t.Fatalf("unexpected retry result %v", duplicate)
	}

	var ledgerRows int
	err := testPool.QueryRow(context.Background(), "SELECT COUNT(*) FROM loyalty_ledger WHERE transaction_id = $1", txnID).Scan(&ledgerRows)
	if err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 1 {
		t.Fatalf("ledger rows = %d, want 1", ledgerRows)
	}
}

func TestSyncWalkInEarnsNoPoints(t *testing.T) {
	requireDB(t)
	_, body := syncSales(t, newSale("", 1_055_000, standardLines()...))
	result := firstResult(t, body)
	if result["status"] != "created" || result["points_awarded"] != float64(0) || result["transaction"].(map[string]any)["customer_id"] != nil {
		t.Fatalf("unexpected walk-in result %v", result)
	}
}

func TestSyncRejectsBadSalesWithoutBlockingBatch(t *testing.T) {
	requireDB(t)
	good := newSale("", 1_055_000, standardLines()...)
	wrongTotal := newSale("", 1_000_000, standardLines()...)
	unknownSKU := newSale("", 100, line{SKU: "DOES-NOT-EXIST", QuantityOrGrams: 1, UnitPriceKobo: 100})
	malformed := map[string]any{"idempotency_key": "not-a-uuid"}
	future := newSale("", 1_055_000, standardLines()...)
	future["occurred_at"] = time.Now().Add(time.Hour).Format(time.RFC3339)

	status, body := syncSales(t, good, wrongTotal, unknownSKU, malformed, future)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	want := []struct{ status, code string }{
		{"created", ""},
		{"rejected", "TOTAL_MISMATCH"},
		{"rejected", "UNKNOWN_SKU"},
		{"rejected", "VALIDATION_ERROR"},
		{"rejected", "OCCURRED_AT_IN_FUTURE"},
	}
	results := body["results"].([]any)
	for i, w := range want {
		result := results[i].(map[string]any)
		if result["status"] != w.status {
			t.Errorf("result %d status = %v, want %s", i, result["status"], w.status)
		}
		if w.code != "" && result["error"].(map[string]any)["code"] != w.code {
			t.Errorf("result %d code = %v, want %s", i, result["error"], w.code)
		}
	}

	summary := body["summary"].(map[string]any)
	if summary["received"] != float64(5) || summary["created"] != float64(1) || summary["rejected"] != float64(4) {
		t.Fatalf("unexpected summary %v", summary)
	}
}

func TestSyncRejectsMalformedEnvelope(t *testing.T) {
	requireDB(t)
	status, _ := doJSON(t, http.MethodPost, "/api/v1/transactions/sync", map[string]any{"foo": 1})
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}
