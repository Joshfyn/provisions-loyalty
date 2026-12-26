package service

import (
	"context"
	"net/http"
	"testing"

	"provisions-loyalty/loyalty/model"
)

func newStockProduct(t *testing.T, startGrams int64) string {
	t.Helper()
	sku := randomSKU()
	product := createTestProduct(t, map[string]any{"sku": sku, "name": "x", "category": "test", "unit_type": "weight_grams", "unit_price_kobo": testWeightPrice})
	if startGrams != 0 {
		_, err := testPool.Exec(context.Background(),
			"INSERT INTO stock_movements (product_id, movement_type, quantity_delta) VALUES ($1, 'adjusted', $2)", int64(product["id"].(float64)), startGrams)
		if err != nil {
			t.Fatal(err)
		}
	}
	return sku
}

func stockOf(t *testing.T, sku string) map[string]any {
	t.Helper()
	status, body := doJSON(t, http.MethodGet, "/api/v1/inventory/"+sku, nil)
	if status != http.StatusOK {
		t.Fatalf("stock = %d %v", status, body)
	}
	return body
}

func TestGetStock(t *testing.T) {
	requireDB(t)

	t.Run("sale takes out exactly its grams and a resend takes nothing", func(t *testing.T) {
		sku := newStockProduct(t, 10_000)
		sale := newSale("", 675_000, line{SKU: sku, QuantityOrGrams: 1500, UnitPriceKobo: testWeightPrice})
		syncSales(t, sale)
		if got := stockOf(t, sku)["quantity_on_hand"]; got != float64(8500) {
			t.Fatalf("after sale = %v, want 8500", got)
		}
		syncSales(t, sale)
		if got := stockOf(t, sku)["quantity_on_hand"]; got != float64(8500) {
			t.Fatalf("after resend = %v, want 8500", got)
		}
	})

	t.Run("selling past zero is saved, and stock is corrected to zero with a reason", func(t *testing.T) {
		sku := newStockProduct(t, 1000)
		_, body := syncSales(t, newSale("", 675_000, line{SKU: sku, QuantityOrGrams: 1500, UnitPriceKobo: testWeightPrice}))
		if r := result(t, body, 0); r["status"] != "created" {
			t.Fatalf("sale = %v, want created", r)
		}
		if s := stockOf(t, sku); s["quantity_on_hand"] != float64(0) || s["is_negative"] != false {
			t.Fatalf("stock = %v, want 0", s)
		}
		if n := countRows(t, `
			SELECT COUNT(*) FROM stock_movements m JOIN products p ON p.id = m.product_id
			WHERE p.sku = $1 AND m.movement_type = 'adjusted' AND m.quantity_delta = 500 AND m.reason = $2`, sku, model.NegativeStockReason); n != 1 {
			t.Fatalf("corrections = %d, want one of +500 g", n)
		}
	})

	t.Run("stock levels equal the sum of movements and movements can't change", func(t *testing.T) {
		ctx := context.Background()
		if n := countRows(t, `
			SELECT COUNT(*) FROM stock_levels s
			FULL JOIN (SELECT product_id, SUM(quantity_delta) AS total FROM stock_movements GROUP BY product_id) m USING (product_id)
			WHERE s.quantity IS DISTINCT FROM m.total`); n != 0 {
			t.Fatalf("%d products differ from their movements", n)
		}
		if _, err := testPool.Exec(ctx, "UPDATE stock_movements SET quantity_delta = 1"); err == nil {
			t.Fatal("update of stock_movements was allowed")
		}
		if _, err := testPool.Exec(ctx, "DELETE FROM stock_movements"); err == nil {
			t.Fatal("delete of stock_movements was allowed")
		}
	})

	t.Run("unknown sku is 404", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodGet, "/api/v1/inventory/"+randomSKU(), nil); status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})
}

func TestListStock(t *testing.T) {
	requireDB(t)

	t.Run("an oversold item is never listed below zero", func(t *testing.T) {
		sku := newStockProduct(t, 0)
		syncSales(t, newSale("", 675_000, line{SKU: sku, QuantityOrGrams: 1500, UnitPriceKobo: testWeightPrice}))
		status, body := doJSON(t, http.MethodGet, "/api/v1/inventory?negative=true&limit=500", nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d", status)
		}
		for _, item := range body["items"].([]any) {
			if item.(map[string]any)["sku"] == sku {
				t.Fatalf("oversold %s is listed below zero", sku)
			}
		}
	})
}
