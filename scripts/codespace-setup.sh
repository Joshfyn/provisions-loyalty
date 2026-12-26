#!/usr/bin/env bash
# Sets up a new GitHub codespace: PostgreSQL 16, both databases, local settings, a till key and the app's packages.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL="$ROOT/.codespace"
mkdir -p "$LOCAL"
chmod 700 "$LOCAL"

if ! command -v /usr/lib/postgresql/16/bin/postgres >/dev/null; then
  echo "Installing PostgreSQL 16"
  sudo apt-get update -qq
  sudo apt-get install -y -qq curl ca-certificates gnupg lsb-release >/dev/null
  sudo install -d /usr/share/postgresql-common/pgdg
  sudo curl -fsSL -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc
  echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt $(lsb_release -cs)-pgdg main" \
    | sudo tee /etc/apt/sources.list.d/pgdg.list >/dev/null
  sudo apt-get update -qq
  sudo apt-get install -y -qq postgresql-16 >/dev/null
fi
sudo service postgresql start

echo "Creating the databases"
sudo -u postgres psql -v ON_ERROR_STOP=1 -q <<'SQL'
SELECT 'CREATE ROLE loyalty LOGIN PASSWORD ''loyalty_dev_password'''
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loyalty') \gexec
SELECT 'CREATE DATABASE loyalty OWNER loyalty'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'loyalty') \gexec
SELECT 'CREATE DATABASE loyalty_test OWNER loyalty'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'loyalty_test') \gexec
SQL

export DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty
export TEST_DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test
"$ROOT/scripts/db-reset.sh"
SKIP_SEED=1 DATABASE_URL="$TEST_DATABASE_URL" "$ROOT/scripts/db-reset.sh"

echo "Making local settings"
if [[ ! -f "$LOCAL/owner-password" ]]; then
  (umask 077 && openssl rand -base64 24 | tr -d '/+=' | cut -c1-20 > "$LOCAL/owner-password")
fi
OWNER_HASH="$(cd "$ROOT/backend" && go run ./owner-password < "$LOCAL/owner-password")"
OWNER_KEY="$( [[ -f "$LOCAL/env.sh" ]] && grep -o 'OWNER_API_KEY=[A-Za-z0-9]*' "$LOCAL/env.sh" | cut -d= -f2 || true)"
OWNER_KEY="${OWNER_KEY:-$(openssl rand -hex 24)}"
{
  grep -v '^#' "$ROOT/.env.example" | grep '=' | sed 's/^/export /'
  echo "export OWNER_PASSWORD_HASH='$OWNER_HASH'"
  echo "export OWNER_API_KEY=$OWNER_KEY"
  echo "export WHATSAPP_PROVIDER=simulator"
  echo "export SMS_PROVIDER=simulator"
} > "$LOCAL/env.sh"
chmod 600 "$LOCAL/env.sh"

echo "Adding a till"
(cd "$ROOT/backend" && go run ./create-device -name ipad-till | sed -n 's/^key: //p') > "$LOCAL/till-key"
chmod 600 "$LOCAL/till-key"

echo "Installing packages"
(cd "$ROOT/frontend" && npm ci --no-audit --no-fund)
(cd "$ROOT/backend" && go mod download && make generate)

echo
echo "Setup finished. Start everything with: ./scripts/dev-start.sh"
