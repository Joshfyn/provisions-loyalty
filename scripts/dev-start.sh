#!/usr/bin/env bash
# Starts the loyalty service, the messaging service with the message simulator, and the built cashier app.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL="$ROOT/.codespace"
[[ -f "$LOCAL/env.sh" ]] || { echo "Run ./scripts/codespace-setup.sh first."; exit 1; }
# shellcheck source=/dev/null
source "$LOCAL/env.sh"
mkdir -p "$LOCAL/bin" "$LOCAL/logs" "$LOCAL/pids"

"$ROOT/scripts/dev-stop.sh" >/dev/null 2>&1 || true
"$ROOT/scripts/pg-start.sh"

echo "Applying new database changes"
(cd "$ROOT/backend" && go run ./migrate -dir "$ROOT/migrations" && DATABASE_URL="$TEST_DATABASE_URL" go run ./migrate -dir "$ROOT/migrations") > "$LOCAL/logs/migrate.log" 2>&1 \
  || { echo "The database changes didn't apply. See .codespace/logs/migrate.log"; exit 1; }

start() {
  local dir="$1" name="$2"; shift 2
  (cd "$dir" || exit 1; nohup "$@" > "$LOCAL/logs/$name.log" 2>&1 < /dev/null & echo $! > "$LOCAL/pids/$name")
}

echo "Building the services"
(cd "$ROOT/backend" && go build -o "$LOCAL/bin/loyalty" ./loyalty && go build -o "$LOCAL/bin/engagement" ./engagement)
start "$ROOT/backend" loyalty "$LOCAL/bin/loyalty"
start "$ROOT/backend" engagement "$LOCAL/bin/engagement"

for _ in $(seq 1 30); do
  curl -fs localhost:8080/health >/dev/null && break
  sleep 1
done
curl -fs localhost:8080/health >/dev/null || { echo "The loyalty service didn't start. See .codespace/logs/loyalty.log"; exit 1; }

echo "Building the cashier app"
(cd "$ROOT/frontend" && npm run build > "$LOCAL/logs/app-build.log" 2>&1) || { echo "The app didn't build. See .codespace/logs/app-build.log"; exit 1; }
start "$ROOT/frontend" app ./node_modules/.bin/vite preview --host 0.0.0.0 --port 4173 --strictPort
sleep 2

url() {
  if [[ -n "${CODESPACE_NAME:-}" ]]; then
    echo "https://$CODESPACE_NAME-$1.${GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN:-app.github.dev}$2"
  else
    echo "http://localhost:$1$2"
  fi
}

cat <<MSG

Everything is running.

  Cashier app        $(url 4173 /)
  Owner dashboard    $(url 4173 /owner)
  Receiving (staff)  $(url 4173 /receive)
  Message simulator  $(url 8081 /dev/simulator)

  Till key           $(cat "$LOCAL/till-key")
  Owner password     $(cat "$LOCAL/owner-password")

Logs are in .codespace/logs. Stop everything with ./scripts/dev-stop.sh
MSG
