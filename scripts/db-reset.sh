#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?Set DATABASE_URL (see .env.example)}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "Resetting schema in ${DATABASE_URL%%@*}@…"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<'SQL'
SET client_min_messages = warning;
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
SQL

for f in "$ROOT"/migrations/*.sql; do
  echo "Applying $(basename "$f")"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -f "$f"
done

if [[ "${SKIP_SEED:-0}" != "1" ]]; then
  echo "Seeding"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -f "$ROOT/scripts/seed.sql"
fi

echo "Done."
