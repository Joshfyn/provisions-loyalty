package service

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"provisions-loyalty/lib/barcode"
)

func createTestProduct(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	status, product := ownerJSON(t, http.MethodPost, "/api/v1/products", body)
	if status != http.StatusCreated {
		t.Fatalf("create product = %d %v, want 201", status, product)
	}
	return product
}

func TestCreateProduct(t *testing.T) {
	requireDB(t)

	t.Run("saves barcodes and pack sizes", func(t *testing.T) {
		single, caseCode := randomGTIN(), "1"+randomGTIN()[:12]
		caseCode += string('0' + barcode.CheckDigit(caseCode))
		product := createTestProduct(t, map[string]any{
			"sku": randomSKU(), "name": "Sample Oil", "category": "oils", "unit_type": "unit", "unit_price_kobo": 1_350_000,
			"pack_sizes": []map[string]any{{"name": "case of 4", "quantity_or_grams": 4}},
			"barcodes":   []map[string]any{{"code": single}, {"code": caseCode, "pack_name": "case of 4"}},
		})
		if len(product["barcodes"].([]any)) != 2 || len(product["pack_sizes"].([]any)) != 1 {
			t.Fatalf("unexpected product %v", product)
		}
	})

	t.Run("refuses a bad check digit", func(t *testing.T) {
		bad := randomGTIN()
		bad = bad[:12] + string('0'+(bad[12]-'0'+1)%10)
		status, _ := ownerJSON(t, http.MethodPost, "/api/v1/products", map[string]any{
			"sku": randomSKU(), "name": "x", "category": "test", "unit_type": "unit", "barcodes": []map[string]any{{"code": bad}},
		})
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", status)
		}
	})

	t.Run("refuses a barcode used by another product", func(t *testing.T) {
		code := randomGTIN()
		createTestProduct(t, map[string]any{"sku": randomSKU(), "name": "x", "category": "test", "unit_type": "unit", "barcodes": []map[string]any{{"code": code}}})
		status, _ := ownerJSON(t, http.MethodPost, "/api/v1/products", map[string]any{
			"sku": randomSKU(), "name": "y", "category": "test", "unit_type": "unit", "barcodes": []map[string]any{{"code": "0" + code}},
		})
		if status != http.StatusConflict {
			t.Fatalf("status = %d, want 409", status)
		}
	})

	t.Run("needs the owner key", func(t *testing.T) {
		status, _ := doJSON(t, http.MethodPost, "/api/v1/products", map[string]any{"sku": randomSKU(), "name": "x", "category": "test", "unit_type": "unit"})
		if status != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", status)
		}
	})
}

func TestUpdateProduct(t *testing.T) {
	requireDB(t)

	t.Run("price change keeps the old price in history", func(t *testing.T) {
		sku := randomSKU()
		product := createTestProduct(t, map[string]any{"sku": sku, "name": "x", "category": "test", "unit_type": "weight_grams", "unit_price_kobo": 450_000})
		if status, _ := ownerJSON(t, http.MethodPatch, "/api/v1/products/"+sku, map[string]any{"unit_price_kobo": 480_000}); status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		ended := countRows(t, "SELECT COUNT(*) FROM product_prices WHERE product_id = $1 AND unit_price_kobo = 450000 AND ends_at IS NOT NULL", product["id"])
		current := countRows(t, "SELECT COUNT(*) FROM product_prices WHERE product_id = $1 AND unit_price_kobo = 480000 AND ends_at IS NULL", product["id"])
		if ended != 1 || current != 1 {
			t.Fatalf("ended = %d, current = %d, want 1 and 1", ended, current)
		}
	})

	t.Run("pack sizes can be changed and removed", func(t *testing.T) {
		sku := randomSKU()
		createTestProduct(t, map[string]any{"sku": sku, "name": "x", "category": "test", "unit_type": "unit",
			"pack_sizes": []map[string]any{{"name": "case", "quantity_or_grams": 4}}})

		_, changed := ownerJSON(t, http.MethodPatch, "/api/v1/products/"+sku, map[string]any{"pack_sizes": []map[string]any{{"name": "case", "quantity_or_grams": 6}}})
		if got := changed["pack_sizes"].([]any)[0].(map[string]any)["quantity_or_grams"]; got != float64(6) {
			t.Fatalf("quantity = %v, want 6", got)
		}
		_, removed := ownerJSON(t, http.MethodPatch, "/api/v1/products/"+sku, map[string]any{"pack_sizes": []map[string]any{}})
		if len(removed["pack_sizes"].([]any)) != 0 {
			t.Fatalf("pack sizes = %v, want none", removed["pack_sizes"])
		}
	})

	t.Run("unknown sku is 404", func(t *testing.T) {
		if status, _ := ownerJSON(t, http.MethodPatch, "/api/v1/products/"+randomSKU(), map[string]any{"name": "x"}); status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})
}

func TestGetProduct(t *testing.T) {
	requireDB(t)

	t.Run("unknown sku is 404", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodGet, "/api/v1/products/"+randomSKU(), nil); status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})
}

func TestLookupProduct(t *testing.T) {
	requireDB(t)

	t.Run("barcode with or without a leading zero finds the same pack", func(t *testing.T) {
		sku, code := randomSKU(), randomGTIN()
		createTestProduct(t, map[string]any{"sku": sku, "name": "x", "category": "test", "unit_type": "unit",
			"pack_sizes": []map[string]any{{"name": "case of 6", "quantity_or_grams": 6}},
			"barcodes":   []map[string]any{{"code": code, "pack_name": "case of 6"}}})

		for _, scanned := range []string{code, "0" + code} {
			status, body := doJSON(t, http.MethodGet, "/api/v1/lookup?barcode="+scanned, nil)
			if status != http.StatusOK || body["product"].(map[string]any)["sku"] != sku || body["pack_size"].(map[string]any)["name"] != "case of 6" {
				t.Fatalf("%s = %d %v", scanned, status, body)
			}
		}
	})

	t.Run("plu finds the weighed item", func(t *testing.T) {
		sku, plu := randomSKU(), randomPLU()
		createTestProduct(t, map[string]any{"sku": sku, "name": "x", "category": "test", "unit_type": "weight_grams", "plu": plu})
		status, body := doJSON(t, http.MethodGet, "/api/v1/lookup?plu="+plu, nil)
		if status != http.StatusOK || body["product"].(map[string]any)["sku"] != sku {
			t.Fatalf("lookup = %d %v", status, body)
		}
	})

	t.Run("unknown barcode is 404", func(t *testing.T) {
		if status, _ := doJSON(t, http.MethodGet, "/api/v1/lookup?barcode="+randomGTIN(), nil); status != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})
}

func TestGetCategories(t *testing.T) {
	requireDB(t)

	t.Run("lists categories", func(t *testing.T) {
		status, body := doJSON(t, http.MethodGet, "/api/v1/categories", nil)
		if status != http.StatusOK || len(body["categories"].([]any)) == 0 {
			t.Fatalf("categories = %d %v", status, body)
		}
	})
}

func TestCreateCategory(t *testing.T) {
	requireDB(t)

	t.Run("duplicate name is 409", func(t *testing.T) {
		name := randomSKU()
		ownerJSON(t, http.MethodPost, "/api/v1/categories", map[string]any{"name": name})
		if status, _ := ownerJSON(t, http.MethodPost, "/api/v1/categories", map[string]any{"name": name}); status != http.StatusConflict {
			t.Fatalf("status = %d, want 409", status)
		}
	})

	t.Run("missing parent is 400", func(t *testing.T) {
		if status, _ := ownerJSON(t, http.MethodPost, "/api/v1/categories", map[string]any{"name": randomSKU(), "parent_id": 999_999_999}); status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", status)
		}
	})
}

func TestListProducts(t *testing.T) {
	requireDB(t)

	t.Run("returns only products changed since the given time, delisted included", func(t *testing.T) {
		old := randomSKU()
		createTestProduct(t, map[string]any{"sku": old, "name": "x", "category": "test", "unit_type": "unit"})
		time.Sleep(1100 * time.Millisecond)
		since := time.Now().Add(-500 * time.Millisecond).UTC().Format(time.RFC3339Nano)

		changed := randomSKU()
		createTestProduct(t, map[string]any{"sku": changed, "name": "x", "category": "test", "unit_type": "unit", "barcodes": []map[string]any{{"code": randomGTIN()}}})
		ownerJSON(t, http.MethodPatch, "/api/v1/products/"+changed, map[string]any{"is_active": false})

		status, body := doJSON(t, http.MethodGet, "/api/v1/products?limit=500&updated_since="+url.QueryEscape(since), nil)
		if status != http.StatusOK {
			t.Fatalf("status = %d %v", status, body)
		}
		var found map[string]any
		for _, p := range body["products"].([]any) {
			product := p.(map[string]any)
			if product["sku"] == old {
				t.Fatalf("unchanged product %s was returned", old)
			}
			if product["sku"] == changed {
				found = product
			}
		}
		if found == nil || found["is_active"] != false || len(found["barcodes"].([]any)) != 1 {
			t.Fatalf("changed product = %v, want delisted with its barcode", found)
		}
	})

	t.Run("pages with a cursor", func(t *testing.T) {
		_, first := doJSON(t, http.MethodGet, "/api/v1/products?limit=1", nil)
		next := first["next"].(map[string]any)
		q := url.Values{"limit": {"1"}, "updated_since": {next["updated_since"].(string)}, "after_id": {strconv.FormatFloat(next["after_id"].(float64), 'f', 0, 64)}}
		_, second := doJSON(t, http.MethodGet, "/api/v1/products?"+q.Encode(), nil)
		a := first["products"].([]any)[0].(map[string]any)["id"]
		b := second["products"].([]any)[0].(map[string]any)["id"]
		if a == b {
			t.Fatalf("second page repeated product %v", a)
		}
	})
}
