package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/migrate"
)

func main() {
	dir := flag.String("dir", lib.GetMigrationsDir(), "folder holding the numbered .sql migrations")
	baseline := flag.String("baseline", "", "record migrations up to this prefix (for example 002) as applied without running them")
	flag.Parse()

	ctx := context.Background()
	pool := db.ConnectToDB()
	defer pool.Close()

	if *baseline != "" {
		recorded, err := migrate.Baseline(ctx, pool, *dir, *baseline)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("recorded %d migration(s) as applied: %v\n", len(recorded), recorded)
		return
	}

	ran, err := migrate.Apply(ctx, pool, *dir)
	for _, name := range ran {
		fmt.Println("applied", name)
	}
	if err != nil {
		log.Fatal(err)
	}
	if len(ran) == 0 {
		fmt.Println("database is up to date")
	}
}
