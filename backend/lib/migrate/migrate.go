package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrPending = errors.New("database has pending migrations; run migrate-db")

// Migration files keep their own BEGIN/COMMIT so they still run with psql; the runner strips them
// and wraps each file and its schema_migrations row in one transaction.
var txLine = regexp.MustCompile(`(?mi)^\s*(BEGIN|COMMIT)\s*;\s*$`)

type file struct {
	name     string
	sql      string
	checksum string
}

func readFiles(dir string) ([]file, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no migrations found in %s", dir)
	}
	sort.Strings(paths)

	files := make([]file, 0, len(paths))
	for _, p := range paths {
		if strings.HasSuffix(p, ".down.sql") {
			continue
		}
		content, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		files = append(files, file{name: filepath.Base(p), sql: string(content), checksum: hex.EncodeToString(sum[:])})
	}
	return files, nil
}

func ensureTable(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename   TEXT PRIMARY KEY,
			checksum   TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`)
	return err
}

func applied(ctx context.Context, pool *pgxpool.Pool) (map[string]string, error) {
	rows, err := pool.Query(ctx, "SELECT filename, checksum FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	done := make(map[string]string)
	for rows.Next() {
		var name, sum string
		if err := rows.Scan(&name, &sum); err != nil {
			return nil, err
		}
		done[name] = sum
	}
	return done, rows.Err()
}

func pending(ctx context.Context, pool *pgxpool.Pool, dir string) ([]file, error) {
	files, err := readFiles(dir)
	if err != nil {
		return nil, err
	}
	if err := ensureTable(ctx, pool); err != nil {
		return nil, err
	}
	done, err := applied(ctx, pool)
	if err != nil {
		return nil, err
	}

	var todo []file
	for _, f := range files {
		sum, ok := done[f.name]
		if !ok {
			todo = append(todo, f)
			continue
		}
		if sum != f.checksum {
			return nil, fmt.Errorf("migration %s changed after it ran; add a new migration instead", f.name)
		}
	}
	return todo, nil
}

func Apply(ctx context.Context, pool *pgxpool.Pool, dir string) ([]string, error) {
	todo, err := pending(ctx, pool, dir)
	if err != nil {
		return nil, err
	}

	var ran []string
	for _, f := range todo {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, txLine.ReplaceAllString(f.sql, "")); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)", f.name, f.checksum)
			return err
		})
		if err != nil {
			return ran, fmt.Errorf("migration %s failed: %w", f.name, err)
		}
		ran = append(ran, f.name)
	}
	return ran, nil
}

// Baseline records files up to and including upTo as applied without running them,
// for a database that was built before migrations were tracked.
func Baseline(ctx context.Context, pool *pgxpool.Pool, dir, upTo string) ([]string, error) {
	todo, err := pending(ctx, pool, dir)
	if err != nil {
		return nil, err
	}

	var recorded []string
	for _, f := range todo {
		if !strings.HasPrefix(f.name, upTo) && f.name > upTo {
			break
		}
		if _, err := pool.Exec(ctx, "INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)", f.name, f.checksum); err != nil {
			return recorded, err
		}
		recorded = append(recorded, f.name)
	}
	return recorded, nil
}

func CheckUpToDate(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	todo, err := pending(ctx, pool, dir)
	if err != nil {
		return err
	}
	if len(todo) > 0 {
		return fmt.Errorf("%w (%s)", ErrPending, todo[0].name)
	}
	return nil
}
