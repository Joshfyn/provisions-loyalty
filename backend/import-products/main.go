package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/loyalty/service"
)

func main() {
	path := flag.String("file", "", "CSV file with columns sku,name,category,unit_type,unit_price_kobo,plu,barcodes")
	flag.Parse()
	if *path == "" {
		log.Fatal("give the CSV file with -file")
	}

	file, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	pool := db.ConnectToDB()
	defer pool.Close()

	report, err := service.ImportProductsCSV(context.Background(), pool, file)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(report, "", "  ")
	os.Stdout.Write(append(out, '\n'))
	if len(report.Errors) > 0 {
		os.Exit(1)
	}
}
