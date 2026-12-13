package service

import (
	"context"
	"strings"
	"testing"
)

func TestImportProducts(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	header := "sku,name,category,unit_type,unit_price_kobo,plu,barcodes\n"

	t.Run("second run of the same file changes nothing", func(t *testing.T) {
		csv := header +
			randomSKU() + ",Sample Rice,grocery,unit,950000,," + randomGTIN() + "\n" +
			randomSKU() + ",Sample Fish,fish,weight_grams,648500," + randomPLU() + ",\n"

		first, err := ImportProductsCSV(ctx, testPool, strings.NewReader(csv))
		if err != nil || first.Created != 2 || len(first.Errors) != 0 {
			t.Fatalf("first run = %+v %v, want 2 created", first, err)
		}
		second, err := ImportProductsCSV(ctx, testPool, strings.NewReader(csv))
		if err != nil || second.Unchanged != 2 || second.Created+second.Updated != 0 {
			t.Fatalf("second run = %+v %v, want 2 unchanged", second, err)
		}
	})

	t.Run("lists every bad row and saves nothing", func(t *testing.T) {
		taken := randomGTIN()
		createTestProduct(t, map[string]any{"sku": randomSKU(), "name": "x", "category": "test", "unit_type": "unit", "barcodes": []map[string]any{{"code": taken}}})
		good := randomSKU()
		csv := header +
			randomSKU() + ",Bad Code,test,unit,100,,1234567890123\n" +
			randomSKU() + ",Clash,test,unit,100,," + taken + "\n" +
			good + ",Fine,test,unit,100,,\n"

		report, err := ImportProductsCSV(ctx, testPool, strings.NewReader(csv))
		if err != nil {
			t.Fatal(err)
		}
		lines := map[int]bool{}
		for _, e := range report.Errors {
			lines[e.Line] = true
		}
		if !lines[2] || !lines[3] || report.Created != 0 {
			t.Fatalf("report = %+v, want errors on lines 2 and 3 and nothing created", report)
		}
		if n := countRows(t, "SELECT COUNT(*) FROM products WHERE sku = $1", good); n != 0 {
			t.Fatalf("good row was saved")
		}
	})

	t.Run("broken quote is reported with its line", func(t *testing.T) {
		csv := header + randomSKU() + ",Fine,test,unit,100,,\n\"" + randomSKU() + ",Bad\"x,test,unit,100,,\n"
		report, err := ImportProductsCSV(ctx, testPool, strings.NewReader(csv))
		if err != nil || len(report.Errors) != 1 || report.Errors[0].Line != 3 {
			t.Fatalf("report = %+v %v, want one error on line 3", report, err)
		}
	})
}
