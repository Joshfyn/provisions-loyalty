#!/usr/bin/env bash
# Adds sample stock for trying out the till: 50 kg of each weighed sample item and 40 of everything else,
# as one delivery with no order and no supplier. It shows under Deliveries for the owner to add costs.
set -euo pipefail

: "${OWNER_API_KEY:?Run: source .codespace/env.sh}"
API="${LOYALTY_API_URL:-http://localhost:8080}"

lines=""
for sku in FRZ-CHK-HLAP FRZ-CHK-SOFT FRZ-CHK-GIZZ FRZ-TKY-WING FRZ-FSH-TITUS FRZ-FSH-CROAK FRZ-FSH-SHAWA; do
  lines+="{\"sku\":\"$sku\",\"quantity\":50000},"
done
for sku in OIL-KINGS-5L OIL-POWER-3L SEA-MAGGI-STAR GRO-SEMO-1KG GRO-RICE-5KG; do
  lines+="{\"sku\":\"$sku\",\"quantity\":40},"
done

key="$(cat /proc/sys/kernel/random/uuid)"
curl -fsS -o /dev/null -X POST "$API/api/v1/receiving/deliveries" \
  -H "X-OWNER-KEY: $OWNER_API_KEY" -H "Content-Type: application/json" \
  -d "{\"idempotency_key\":\"$key\",\"reference\":\"SAMPLE-STOCK\",\"lines\":[${lines%,}]}"

echo "Added 50 kg of each weighed sample item and 40 of the rest. Reload the till to see it."
