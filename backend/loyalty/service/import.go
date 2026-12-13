package service

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"provisions-loyalty/lib/barcode"
	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/loyalty/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var importHeader = []string{"sku", "name", "category", "unit_type", "unit_price_kobo", "plu", "barcodes"}

type ImportError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type ImportReport struct {
	Created   int           `json:"created"`
	Updated   int           `json:"updated"`
	Unchanged int           `json:"unchanged"`
	Errors    []ImportError `json:"errors"`
}

type importRow struct {
	line     int
	product  model.Product
	category string
	barcodes []model.Barcode
}

// ImportProductsCSV loads products by SKU. It saves nothing unless every row is valid,
// and reports every bad row, format errors and clashes with stored items alike.
func ImportProductsCSV(ctx context.Context, pool *pgxpool.Pool, r io.Reader) (ImportReport, error) {
	report := ImportReport{Errors: []ImportError{}}
	rows := parseImportRows(r, &report)
	if len(rows) == 0 && len(report.Errors) == 0 {
		report.Errors = append(report.Errors, ImportError{Line: 1, Message: "file has no rows"})
	}

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, row := range rows {
			if err := importRowTx(ctx, tx, row, &report); err != nil {
				return err
			}
		}
		if len(report.Errors) > 0 {
			return errImportRejected
		}
		return nil
	})
	if errors.Is(err, errImportRejected) {
		report.Created, report.Updated, report.Unchanged = 0, 0, 0
		return report, nil
	}
	return report, err
}

var errImportRejected = errors.New("import has errors")

func parseImportRows(r io.Reader, report *ImportReport) []importRow {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if err != nil {
		report.Errors = append(report.Errors, ImportError{Line: 1, Message: "cannot read header: " + err.Error()})
		return nil
	}
	if strings.Join(header, ",") != strings.Join(importHeader, ",") {
		report.Errors = append(report.Errors, ImportError{Line: 1, Message: "header must be " + strings.Join(importHeader, ",")})
		return nil
	}

	var rows []importRow
	seenSKU := map[string]int{}
	seenGTIN := map[string]int{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			line := 0
			var parseErr *csv.ParseError
			if errors.As(err, &parseErr) {
				line = parseErr.StartLine
			}
			report.Errors = append(report.Errors, ImportError{Line: line, Message: err.Error()})
			break
		}
		line, _ := reader.FieldPos(0)

		row, problems := parseImportRecord(line, record)
		if prev, dup := seenSKU[row.product.SKU]; dup && row.product.SKU != "" {
			problems = append(problems, fmt.Sprintf("sku %s is also on line %d", row.product.SKU, prev))
		}
		seenSKU[row.product.SKU] = line
		for _, b := range row.barcodes {
			if prev, dup := seenGTIN[b.GTIN]; dup {
				problems = append(problems, fmt.Sprintf("barcode %s is also on line %d", b.GTIN, prev))
			}
			seenGTIN[b.GTIN] = line
		}
		for _, p := range problems {
			report.Errors = append(report.Errors, ImportError{Line: line, Message: p})
		}
		if len(problems) == 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

func parseImportRecord(line int, record []string) (importRow, []string) {
	row := importRow{line: line}
	if len(record) != len(importHeader) {
		return row, []string{fmt.Sprintf("want %d columns, got %d", len(importHeader), len(record))}
	}
	var problems []string
	field := func(i int) string { return strings.TrimSpace(record[i]) }

	row.product.SKU = field(0)
	row.product.Name = field(1)
	row.category = field(2)
	row.product.UnitType = pricing.UnitType(field(3))
	row.product.IsActive = true
	if row.product.SKU == "" || row.product.Name == "" || row.category == "" {
		problems = append(problems, "sku, name and category are required")
	}
	if row.product.UnitType != pricing.UnitTypeUnit && row.product.UnitType != pricing.UnitTypeWeightGrams {
		problems = append(problems, "unit_type must be unit or weight_grams")
	}
	price, err := strconv.ParseInt(field(4), 10, 64)
	if err != nil || price < 0 {
		problems = append(problems, "unit_price_kobo must be a whole number of kobo")
	}
	row.product.UnitPriceKobo = price
	if plu := field(5); plu != "" {
		normalized, err := barcode.NormalizePLU(plu)
		if err != nil {
			problems = append(problems, err.Error())
		}
		row.product.PLU = &normalized
	}
	if codes := field(6); codes != "" {
		for _, code := range strings.Split(codes, "|") {
			gtin, err := barcode.Normalize(code)
			if err != nil {
				problems = append(problems, err.Error()+": "+code)
				continue
			}
			row.barcodes = append(row.barcodes, model.Barcode{GTIN: gtin})
		}
	}
	return row, problems
}

func importRowTx(ctx context.Context, tx pgx.Tx, row importRow, report *ImportReport) error {
	before := len(report.Errors)
	fail := func(msg string) { report.Errors = append(report.Errors, ImportError{Line: row.line, Message: msg}) }

	existing := model.Product{SKU: row.product.SKU}
	err := existing.GetProductBySKU(ctx, tx)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if found && existing.UnitType != row.product.UnitType {
		fail("unit_type of an existing product can't change")
		return nil
	}
	if row.product.PLU != nil {
		var owner string
		err := tx.QueryRow(ctx, "SELECT sku FROM products WHERE plu = $1", *row.product.PLU).Scan(&owner)
		if err == nil && owner != row.product.SKU {
			fail("PLU " + *row.product.PLU + " belongs to " + owner)
			return nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	for _, b := range row.barcodes {
		var owner string
		err := tx.QueryRow(ctx, "SELECT p.sku FROM product_barcodes b JOIN products p ON p.id = b.product_id WHERE b.gtin = $1", b.GTIN).Scan(&owner)
		if err == nil && owner != row.product.SKU {
			fail("barcode " + b.GTIN + " belongs to " + owner)
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if len(report.Errors) > before {
		return nil
	}

	category := model.Category{Name: row.category}
	if err := category.FindOrCreateCategory(ctx, tx); err != nil {
		return err
	}
	row.product.CategoryID = category.ID

	if !found {
		if err := row.product.CreateProduct(ctx, tx); err != nil {
			return err
		}
		report.Created++
		return row.product.ReplaceBarcodes(ctx, tx, row.barcodes)
	}

	sameBarcodes := len(row.barcodes) == 0 || sameGTINs(existing.Barcodes, row.barcodes)
	if existing.Name == row.product.Name && existing.CategoryID == category.ID &&
		existing.UnitPriceKobo == row.product.UnitPriceKobo && samePLU(existing.PLU, row.product.PLU) && sameBarcodes {
		report.Unchanged++
		return nil
	}

	row.product.ID = existing.ID
	if err := row.product.UpdateProduct(ctx, tx); err != nil {
		return err
	}
	report.Updated++
	if len(row.barcodes) > 0 {
		return row.product.ReplaceBarcodes(ctx, tx, row.barcodes)
	}
	return nil
}

func samePLU(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameGTINs(stored []model.Barcode, given []model.Barcode) bool {
	if len(stored) != len(given) {
		return false
	}
	have := map[string]bool{}
	for _, b := range stored {
		have[b.GTIN] = true
	}
	for _, b := range given {
		if !have[b.GTIN] {
			return false
		}
	}
	return true
}
