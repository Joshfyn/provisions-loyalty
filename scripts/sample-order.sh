#!/usr/bin/env bash
# Creates a sample supplier order for trying out receiving: 5 cartons of Hard Chicken Lap and 24 Maggi.
set -euo pipefail

: "${OWNER_API_KEY:?Run: source .codespace/env.sh}"
API="${LOYALTY_API_URL:-http://localhost:8080}"

post() {
  curl -fsS -X POST "$API$1" -H "X-OWNER-KEY: $OWNER_API_KEY" -H "Content-Type: application/json" -d "${2:-{\}}"
}

supplier="$(post /api/v1/suppliers "{\"name\":\"Sample Cold Store $(date +%H%M%S)-$RANDOM\",\"email\":\"example123@example.com\"}" | sed -E 's/^\{"id":([0-9]+).*/\1/')"
order="$(post /api/v1/purchase-orders "{
  \"supplier_id\": $supplier,
  \"reference\": \"SAMPLE-$(date +%H%M)\",
  \"lines\": [
    {\"sku\": \"FRZ-CHK-HLAP\", \"pack_name\": \"10 kg carton\", \"quantity_ordered\": 5, \"unit_cost_kobo\": 4200000},
    {\"sku\": \"SEA-MAGGI-STAR\", \"quantity_ordered\": 24, \"unit_cost_kobo\": 150000}
  ]
}" | sed -E 's/^\{"id":"([^"]+)".*/\1/')"
post "/api/v1/purchase-orders/$order/order" >/dev/null

echo "Order $order is waiting to be received: 5 x 10 kg carton of Hard Chicken Lap and 24 Maggi."
