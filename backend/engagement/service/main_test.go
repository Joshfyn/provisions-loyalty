package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"provisions-loyalty/lib/migrate"
)

var testPool *pgxpool.Pool

// TestMain applies every migration in a throwaway schema, so the worker never sees rows from other test packages.
func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		os.Exit(m.Run())
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		fmt.Println("TestMain failed to connect:", err)
		os.Exit(1)
	}
	schema := fmt.Sprintf("engagement_test_%d", rand.IntN(1_000_000_000))
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		fmt.Println("TestMain failed to create the schema:", err)
		os.Exit(1)
	}

	code := func() int {
		cfg, err := pgxpool.ParseConfig(databaseURL)
		if err != nil {
			fmt.Println("TestMain failed to read TEST_DATABASE_URL:", err)
			return 1
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"
		testPool, err = pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			fmt.Println("TestMain failed to connect to the schema:", err)
			return 1
		}
		defer testPool.Close()

		dir := os.Getenv("MIGRATIONS_DIR")
		if dir == "" {
			dir = "../../../migrations"
		}
		if _, err := migrate.Apply(ctx, testPool, dir); err != nil {
			fmt.Println("TestMain failed to migrate:", err)
			return 1
		}
		return m.Run()
	}()

	if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
		fmt.Println("TestMain failed to drop the schema:", err)
	}
	admin.Close()
	os.Exit(code)
}
