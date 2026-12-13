package migrate

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"provisions-loyalty/lib/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	dir  string
	pool *pgxpool.Pool
}

func (f fixture) write(t *testing.T, name, sql string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(sql), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	schema := fmt.Sprintf("migrate_test_%d", rand.IntN(1_000_000))
	admin := db.MustConnect(databaseURL)
	if _, err := admin.Exec(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}

	sep := "?"
	if strings.Contains(databaseURL, "?") {
		sep = "&"
	}
	pool := db.MustConnect(databaseURL + sep + "search_path=" + schema)
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	return fixture{dir: t.TempDir(), pool: pool}
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()

	t.Run("second run does nothing", func(t *testing.T) {
		f := newFixture(t)
		f.write(t, "001_a.sql", "BEGIN;\nCREATE TABLE a (id INT);\nCOMMIT;\n")
		f.write(t, "002_b.sql", "CREATE TABLE b (id INT);\n")

		if ran, err := Apply(ctx, f.pool, f.dir); err != nil || len(ran) != 2 {
			t.Fatalf("first run = %v %v, want 2 applied", ran, err)
		}
		if ran, err := Apply(ctx, f.pool, f.dir); err != nil || len(ran) != 0 {
			t.Fatalf("second run = %v %v, want nothing", ran, err)
		}
		var rows int
		if err := f.pool.QueryRow(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&rows); err != nil || rows != 2 {
			t.Fatalf("schema_migrations rows = %d %v, want 2", rows, err)
		}
	})

	t.Run("changed migration stops with its name", func(t *testing.T) {
		f := newFixture(t)
		f.write(t, "001_a.sql", "CREATE TABLE a (id INT);\n")
		if _, err := Apply(ctx, f.pool, f.dir); err != nil {
			t.Fatal(err)
		}
		f.write(t, "001_a.sql", "CREATE TABLE a (id BIGINT);\n")
		if _, err := Apply(ctx, f.pool, f.dir); err == nil || !strings.Contains(err.Error(), "001_a.sql") {
			t.Fatalf("err = %v, want one naming 001_a.sql", err)
		}
	})

	t.Run("pending migration is reported", func(t *testing.T) {
		f := newFixture(t)
		f.write(t, "001_a.sql", "CREATE TABLE a (id INT);\n")
		if err := CheckUpToDate(ctx, f.pool, f.dir); !errors.Is(err, ErrPending) {
			t.Fatalf("err = %v, want ErrPending", err)
		}
	})
}
