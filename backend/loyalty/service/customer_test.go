package service

import (
	"net/http"
	"net/url"
	"testing"
)

func TestLookupOrCreateCustomer(t *testing.T) {
	requireDB(t)
	path := "/api/v1/customers/lookup-or-create"

	t.Run("every phone format finds the same customer", func(t *testing.T) {
		local := randomLocalPhone()
		e164 := toE164(local)
		status, first := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local})
		if status != http.StatusCreated {
			t.Fatalf("first lookup = %d, want 201", status)
		}
		id := first["customer"].(map[string]any)["id"]

		for _, format := range []string{local[:4] + " " + local[4:7] + " " + local[7:], e164, e164[1:]} {
			status, body := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": format})
			customer := body["customer"].(map[string]any)
			if status != http.StatusOK || customer["id"] != id || customer["phone_number"] != e164 {
				t.Fatalf("%q = %d %v, want 200 for %v stored as %s", format, status, customer, id, e164)
			}
		}
	})

	t.Run("fills a missing name but never overwrites one", func(t *testing.T) {
		local := randomLocalPhone()
		doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local})
		doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local, "full_name": "Sample Customer"})
		_, body := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": local, "full_name": "Sample Other"})
		if got := body["customer"].(map[string]any)["full_name"]; got != "Sample Customer" {
			t.Fatalf("full_name = %v, want Sample Customer", got)
		}
	})

	t.Run("rejects an invalid phone", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodPost, path, map[string]any{"phone_number": "123456"}); status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", status)
		}
	})
}

func TestCustomerSummary(t *testing.T) {
	requireDB(t)

	t.Run("unknown customer is 404", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodGet, "/api/v1/customers/"+randomLocalPhone()+"/summary", nil); status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})

	t.Run("totals match stored sales and ledger", func(t *testing.T) {
		local := randomLocalPhone()
		syncSales(t,
			newSale(local, 1_055_000, standardLines()...),
			newSale(local, 1_055_000, standardLines()...),
			newSale(local, 900_000, line{SKU: testWeightSKU, QuantityOrGrams: 2000, UnitPriceKobo: testWeightPrice}),
		)

		status, summary := doJSON(t, http.MethodGet, "/api/v1/customers/"+url.PathEscape(toE164(local))+"/summary", nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		want := map[string]float64{
			"total_spend_kobo":  3_010_000,
			"points_balance":    300,
			"transaction_count": 3,
			"line_items_count":  5,
		}
		for field, value := range want {
			if summary[field] != value {
				t.Errorf("%s = %v, want %v", field, summary[field], value)
			}
		}
	})
}
