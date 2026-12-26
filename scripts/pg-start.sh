#!/usr/bin/env bash
# Starts the codespace's own PostgreSQL as the current user, on localhost:5432. Makes it the first time.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL="$ROOT/.codespace"
PGBIN=/usr/lib/postgresql/16/bin
PGDATA="$LOCAL/pgdata"

if [[ ! -x "$PGBIN/postgres" ]]; then
  echo "PostgreSQL 16 isn't installed in this codespace."
  echo "Rebuild it: open the menu (three lines), View, Command Palette, then 'Codespaces: Full Rebuild Container'."
  exit 1
fi

mkdir -p "$LOCAL/logs"
chmod 700 "$LOCAL"
if [[ ! -f "$PGDATA/PG_VERSION" ]]; then
  "$PGBIN/initdb" -D "$PGDATA" -U postgres --auth=trust -E UTF8 >/dev/null
fi
if "$PGBIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; then
  exit 0
fi
rm -f "$PGDATA/postmaster.pid"
"$PGBIN/pg_ctl" -D "$PGDATA" -w -l "$LOCAL/logs/postgres.log" \
  -o "-p 5432 -k /tmp -c listen_addresses=localhost" start >/dev/null
echo "PostgreSQL is running on localhost:5432"
