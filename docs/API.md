# API

JSON in and out. Errors look like `{"error": "message"}`.

## Keys

- Tills send `X-DEVICE-KEY`. Create one per till with `go run ./create-device -name till-01`.
- The owner sends `X-OWNER-KEY`, matching `OWNER_API_KEY` on the server.
- `/health` needs no key. Sync needs a till key. Reading customers, products, categories and stock takes either key. Changing products and categories needs the owner key.
- A wrong or switched-off key gets 401. A till over its rate limit gets 429 with `Retry-After`. If Redis is down, requests are let through.
- The `device_id` stored on a sale is the till that sent it.

The full contract is in [openapi.yaml](openapi.yaml). Example sync batches and the shared pricing cases are in [fixtures/](fixtures/).

## Conventions

- Money is integer kobo (`BIGINT`, `int64`). ₦1 = 100 kobo. Money fields end in `_kobo`.
- Weight is integer grams. Weight-priced products (`unit_type = 'weight_grams'`) are priced per kilogram.
- Loyalty: 1 point per ₦100 (10,000 kobo) of a sale, rounded down. Walk-ins earn none.
- `loyalty_ledger` is append-only. A balance is the sum of `points_delta`. Corrections are new `adjustment` rows.
- Schema changes go in a new numbered file in `migrations/`. Never edit a merged one.
- Every response has an `X-Request-ID` header, and every log line for that request has the same `requestID`. A till can send its own `X-Request-ID` (up to 64 letters, digits, `.`, `_`, `:` or `-`) and gets the same one back; anything else is replaced with a new ID.
- Logs never hold phone numbers, names or keys. The access log records the route pattern, such as `/api/v1/customers/:phone/summary`, not the real path.

## `GET /health`

`200 {"status":"ok","db":"up","db_latency_ms":3}`, or `503 {"status":"degraded","db":"down"}`.

## `POST /api/v1/customers/lookup-or-create`

```json
{ "phone_number": "0801 234 5601", "full_name": "Sample Household 1" }
```

- `201 {"customer": {...}, "created": true}` for a new customer.
- `200 {"customer": {...}, "created": false}` for an existing one.
- Accepted formats: `0801 234 5601`, `08012345601`, `+2348012345601` and `2348012345601`. All are stored as `+2348012345601`.
- `full_name` is optional. It fills a blank name and never overwrites one.
- `400` for an invalid phone number.

## `POST /api/v1/transactions/sync`

At most `SYNC_MAX_BATCH_SIZE` sales per request (default 500, otherwise `413`).

```json
{
  "transactions": [
    {
      "idempotency_key": "5b1c0f7e-9a5e-4a8f-9a8e-3c1b7c9d2e10",
      "customer_phone": "08012345601",
      "customer_name": null,
      "payment_method": "pos_card",
      "total_amount_kobo": 1055000,
      "occurred_at": "2026-12-11T09:14:03+01:00",
      "items": [
        { "sku": "SEA-MAGGI-STAR", "quantity_or_grams": 2, "unit_price_kobo": 190000 },
        { "sku": "FRZ-CHK-SOFT", "quantity_or_grams": 1500, "unit_price_kobo": 450000 }
      ]
    }
  ]
}
```

- `idempotency_key` is a UUID made on the till when the sale completes. Retries reuse it.
- `customer_phone` is optional. Leave it out for walk-ins.
- `unit_price_kobo` is the price shown at the till: per item, or per kg for weight items.
- The server recomputes every line and the total. A different total is rejected.

A well-formed request always gets `200`, with one result per sale in order:

```json
{
  "results": [
    { "idempotency_key": "...", "status": "created", "transaction": { ... }, "points_awarded": 105 },
    { "idempotency_key": "...", "status": "duplicate", "transaction": { ... }, "points_awarded": 105 },
    { "idempotency_key": "...", "status": "rejected", "error": { "code": "TOTAL_MISMATCH", "message": "...", "details": { ... } } },
    { "idempotency_key": "...", "status": "failed", "error": { "code": "INTERNAL_ERROR", "message": "..." } }
  ],
  "summary": { "received": 4, "created": 1, "duplicate": 1, "rejected": 1, "failed": 1 }
}
```

Rejection codes: `VALIDATION_ERROR`, `INVALID_PHONE`, `UNKNOWN_SKU`, `OCCURRED_AT_IN_FUTURE`, `TOTAL_MISMATCH`, `PRICING_ERROR`.

The till removes `created` and `duplicate` sales from its outbox. It keeps `rejected` ones for a supervisor, and sends `failed` ones again later with the same key.

`UNKNOWN_SKU` and `OCCURRED_AT_IN_FUTURE` can succeed if the same sale is sent again later, once the product exists or the server clock has passed the sale time.

## `GET /api/v1/customers/:phone/summary`

```bash
curl -s localhost:8080/api/v1/customers/%2B2348012345601/summary
curl -s localhost:8080/api/v1/customers/08012345601/summary
```

Returns `customer`, `total_spend_kobo`, `points_balance`, `transaction_count`, `line_items_count`, `last_purchase_at` and up to five `top_items` by spend. `404` if the customer doesn't exist.

## Points

Points are only ever added as new rows in `loyalty_ledger`; rows are never changed. Errors here have a code and a message.

- `POST /api/v1/customers/:phone/redemptions` (till or owner key) with `idempotency_key` and `points` spends points. It returns `201` with the new row and `points_balance`. A retry with the same key returns the first result with `200`. More than the balance is `409 insufficient_points`, and two redemptions at the same moment can never take the balance below zero. A key used before for a different amount is `409 idempotency_conflict`.
- `POST /api/v1/customers/:phone/adjustments` (owner key only) with `idempotency_key`, `points` (positive adds, negative removes) and `reason` corrects a balance. No reason or a blank one is `400 validation_error`. Removing more than the balance is `409 insufficient_points`.
- The customer summary has `recent_points`: the last 10 changes, newest first.

```bash
curl -s -X POST localhost:8080/api/v1/customers/08012345601/redemptions \
  -H "X-DEVICE-KEY: $TILL_KEY" -H 'Content-Type: application/json' \
  -d '{"idempotency_key":"'$(uuidgen)'","points":80}'
```

## Messages and consent

Every saved sale adds one `transaction.created` row to `outbox_events` in the same database transaction as the sale. A sale that fails leaves no event, and a resent (duplicate) sale adds none. The event holds IDs, the total and the points earned, never a phone number. The messaging service (PL-13) sends from this table.

Customers choose per channel, `whatsapp` or `sms`. A channel never answered counts as no, and nothing is sent without a yes. Every change is kept in `consent_history` with when it happened and where it came from (`till`, `owner` or `inbound_message`).

- `PUT /api/v1/customers/:phone/consent` (till or owner key) with `channel`, `granted` (true or false) and an optional `note`. A till key is saved as `till`, the owner key as `owner`. The same choice again adds no history. The response and the customer summary both have `consent`.
- `POST /api/v1/messages/inbound` with `provider_message_id`, `channel`, `from` and `text` handles a customer's reply. `STOP` (also `UNSUBSCRIBE`, `END`, `QUIT`, `CANCEL`) turns that channel off at once, and `START` turns it back on. The response `action` is `opted_out`, `opted_in` or `ignored`. The same `provider_message_id` again changes nothing and returns the first action. Only the keyword is stored, never the message text. WhatsApp replies also arrive through the engagement service's signed webhook (below); this route stays for the owner and for testing.

## Segments and customers who stopped coming

A nightly job works out, for each customer: last visit, visits and spend in the last 30 and 90 days and in total, and their usual gap between visit days. A visit is a sale; gaps use Lagos calendar days, so two sales on one day are one visit day. Results are in `customer_stats`.

- **Segments.** Customers who visited in the last 90 days are sorted by a rule: `commercial` when their average sale is at least `SEGMENT_COMMERCIAL_MIN_AVG_BASKET_KOBO` (default 10,000,000, which is ₦100,000) or their average weighed goods per visit is at least `SEGMENT_COMMERCIAL_MIN_AVG_GRAMS` (default 10,000 g); otherwise `household`. A segment set by hand is never changed by the rule.
- **At risk.** A customer with at least 3 visit days is at risk when the time since their last visit is more than twice their usual gap. Someone who came every 7 days and then not for 20 days is at risk.

Owner key only:

- `POST /api/v1/analytics/refresh` runs the nightly job now and returns `segments_changed`.
- `GET /api/v1/analytics/at-risk?limit=100&offset=0` lists at-risk customers from the last run, highest 90-day spend first, with `phone_number`, `full_name`, `segment`, `last_visit_at`, `days_since_last_visit`, `usual_gap_days`, visits and spend.
- `PUT /api/v1/customers/:phone/segment` with `segment` set to `household` or `commercial` sets it by hand. `auto` hands the customer back to the rule.

**Bulk-price tiers.** The same nightly job gives each commercial customer the highest tier their last-30-days spend reaches. Tiers are set with `BULK_TIERS` as `name:min_kobo` pairs; the default is `silver:50000000,gold:150000000` (₦500,000 and ₦1,500,000). Other customers have no tier. The customer summary shows `bulk_tier`.

**Bought together.** `GET /api/v1/analytics/product-pairs?limit=50` lists pairs of items in the same sale over the last 90 days, ranked by `lift`: how many times more often they are bought together than chance (both × all sales ÷ (A × B)). Pairs in fewer than 20 sales are left out; `min_baskets` can raise that floor but not lower it.

## Low stock and reordering

Owner key only. Quantities are grams for weighed items and items for the rest.

- `PUT /api/v1/products/:sku/reorder` with `reorder_point` (the low level), `safety_stock`, an optional `supplier_id` and an optional `pack_name` (the pack you order in, such as `carton 10kg`). Unknown supplier is `400 validation_error`, unknown pack `400 unknown_product`, unknown item `404`. Without a supplier the low level and alert still work, but the item gets no reorder suggestion.
- **Alert.** When stock first falls below the reorder point, from any movement (sale, waste, count, return), the database queues one `stock.low` event in the same transaction. There is no repeat until stock is back at or above the point, and then the next fall alerts again. Setting a point above current stock alerts at once. `low_since` shows an open alert. The engagement service sends it to `OWNER_WHATSAPP_NUMBER` (WhatsApp, then SMS), for example: "Low stock: Sample Chicken (FRZ-CHK-HLAP) is at 45 kg, below the reorder point of 50 kg. Suggested order: 1 x carton 10kg from Sample Supplier."
- **Suggestions.** Each night (or `POST /api/v1/reorder-suggestions/build`), every item with settings gets: average daily sales over the last 28 days × the supplier's lead time + safety stock − stock on hand (below zero counts as none), rounded up to whole packs. Items that need nothing get no suggestion. Building again replaces the open suggestions. `GET /api/v1/reorder-suggestions` lists them with `sold_28d`, `lead_time_days`, `safety_stock`, `on_hand`, `quantity_needed` and `packs`.
- `POST /api/v1/reorder-suggestions/:id/accept` makes a draft purchase order for the supplier, for `packs` of the pack, at the last cost paid for that item and pack. Accepting twice is `409 suggestion_not_open`.

## Inventory reports

Owner key only. Each report takes `format=csv` to download the same figures as a CSV file. Money is kobo.

- `GET /api/v1/reports/stock-value` lists every item with stock: `quantity_on_hand`, `average_cost_kobo` and `value_kobo` (quantity × average cost, per kg for weighed items, rounded half up). Stock below zero is worth nothing. `total_value_kobo` is the sum. The CSV ends with a `TOTAL` row.
- `GET /api/v1/reports/margin?month=2026-12` lists each item's `sales_kobo`, `cost_kobo` (cost of goods) and `margin_kobo` for sales that month (Lagos time), and the same per category. `margin_bp` is the margin as basis points of sales (3333 is 33.33%). A sale's cost is the average cost when it was sold, saved on its stock movement; lines sold before any cost was known count as zero cost and are counted in `cost_missing_lines`.
- `GET /api/v1/reports/losses?month=2026-12` lists what was lost that month per item and reason: `thawed`, `expired`, `damaged` (waste) and `count_difference` (approved stock counts; a negative value is a gain), with `quantity_lost` and `value_kobo` at the cost saved on each movement. `by_reason_kobo` totals each reason.

## Owner login, dashboard and exports

The owner logs in with a password; only its PBKDF2 hash is kept, in `OWNER_PASSWORD_HASH` (make it with `go run ./owner-password`). Every owner route accepts either the login session or `X-OWNER-KEY`; with neither it is `401`.

- `POST /api/v1/owner/login` with `{"password": "..."}` sets an `owner_session` cookie (HttpOnly, SameSite Strict, Secure in production) for 12 hours and returns `204`. A wrong password is `401 unauthorized`. With Redis set, logins are rate-limited (`429 too_many_attempts`).
- `POST /api/v1/owner/logout` ends the session.
- `GET /api/v1/dashboard` returns everything on the owner's screen in one response: `today` and the last 14 days of takings (Lagos days), active and repeat customers in 30 days, the segment mix, how many regulars stopped coming and the five highest spenders among them (phones masked), the top 5 products by takings in 30 days, `stock_value_kobo`, `low_stock` (items below their reorder point) and `expiring_this_week` with its cost value.
- `GET /api/v1/exports/customers.csv` and `GET /api/v1/exports/sales.csv?month=2026-12` download CSV files. Phone numbers are masked like `+234801****601`.

## Messages to a group

Owner only. The owner picks a segment and one of the approved messages; nothing else can be sent.

- `GET /api/v1/campaigns/templates` lists the approved messages with their SMS text.
- `POST /api/v1/campaigns` with `idempotency_key`, `segment` (`at_risk`, `household`, `commercial` or `all`) and `template`. It queues the message for each customer in the segment who agreed to messages, and at most one of these per customer per Lagos day, whichever campaign. The response counts `queued`, `skipped_no_consent` and `skipped_already_messaged_today`. The same key again returns the first result. The engagement service checks consent again just before sending.

Register these WhatsApp templates with Meta as written:

| Template | Text |
|---|---|
| `come_back_v1` | We miss you! Fresh chicken, fish and turkey are in. Come back this week and earn points on every visit. Reply STOP to stop messages. |
| `new_stock_v1` | New stock is in today: frozen chicken, turkey, fish and provisions. See you soon! Reply STOP to stop messages. |
| `bulk_offer_v1` | Buying in bulk for an event or business? Ask at the till about our bulk prices by the carton. Reply STOP to stop messages. |

## Products

Reading is open. Creating and changing products and categories needs the owner key in the `X-OWNER-KEY` header. Those routes answer 401 with a wrong key, and 503 until `OWNER_API_KEY` is set on the server.

- `GET /api/v1/products?updated_since=...&after_id=...&limit=200` returns products changed after that time, oldest change first, delisted ones included. When there are more, `next` holds the `updated_since` and `after_id` for the next page. Leave `updated_since` out to get everything.
- `GET /api/v1/products/:sku` returns the product with its category, PLU, barcodes and pack sizes.
- `GET /api/v1/lookup?barcode=...` or `?plu=...` finds a product. A barcode linked to a pack size also returns that `pack_size`.
- `POST /api/v1/products` (owner) creates a product:

```json
{
  "sku": "OIL-KINGS-5L", "name": "Kings Vegetable Oil 5L", "category": "oils",
  "unit_type": "unit", "unit_price_kobo": 1350000,
  "pack_sizes": [{ "name": "case of 4", "quantity_or_grams": 4 }],
  "barcodes": [{ "code": "2000000000084" }, { "code": "12000000000081", "pack_name": "case of 4" }]
}
```

- `PATCH /api/v1/products/:sku` (owner) changes any of `name`, `category`, `unit_price_kobo`, `plu`, `is_active`. Send `"clear_plu": true` to remove the PLU. Sending `pack_sizes` or `barcodes` replaces the whole list, so leaving one out removes it.
- `GET /api/v1/categories` lists categories. `POST /api/v1/categories` (owner) adds one with an optional `parent_id`.

Barcodes must have a valid check digit. They are stored as 14 digits, so a code and the same code with a leading zero are one barcode, and one barcode belongs to one product only (409 otherwise). For weighed items, `quantity_or_grams` on a pack size is grams, so a 10 kg carton is 10000.

Every price change is kept in `product_prices`. When a synced sale line's till price differs from the catalogue price at `occurred_at`, the sale is still saved at the till price, the line is marked `price_mismatch`, and the result carries a `PRICE_MISMATCH` warning.

## Stock

Every stock change is a row in `stock_movements` (sale, received, returned, wasted, counted, adjusted) that is never edited. Quantities are grams for weighed products and units for the rest. `stock_levels` always equals the sum of the movements.

Each synced sale takes its lines out of stock in the same database transaction. A duplicate sale takes nothing. Offline sales are never refused, so stock can go below zero; such items show `is_negative: true`.

- `GET /api/v1/inventory/:sku` returns `quantity_on_hand`, `is_negative`, `average_cost_kobo` and `stock_value_kobo`.
- `GET /api/v1/inventory?negative=true&limit=100&offset=0` lists stock, optionally only items below zero.

## Stock never goes below zero

- The till warns before adding an item it shows as out of stock, or more than is left, and the cashier can sell it anyway: the goods may be in the shop but not received yet. It works this out from `GET /api/v1/stock-levels` (till or owner key: `levels` of `sku` and `quantity_on_hand`, never below zero) less its own sales that haven't synced yet, so it also works offline.
- A synced sale is still never refused: the money was taken and the goods left. When it takes an item below zero, the server adds an `adjusted` stock change that brings it back to zero, with the reason "sold with none in stock; set to 0 until checked", and a stock note for the owner (see Stock notes).

## Shopping trips

A shopping trip is an inbound the owner buys at the market from any number of sellers. It goes through three stages: shopping list (`draft`), ready to receive (`ordered`), and received. Owner only, except the staff count.

- `POST /api/v1/purchase-orders` with `is_trip: true`, no `supplier_id`, and `lines` of `sku`, optional `pack_name` and `quantity_ordered` (roughly how much to buy) starts a list. Prices are left empty. Orders and lines now have `is_trip`; trip lines have `planned_quantity`, `paid_kobo`, `supplier_id` and `seller` (the seller's name), `bought_at` and `not_found`.
- `PUT /api/v1/purchase-orders/:id/trip-lines/:line_id` ticks an item, with `state`:
  - `bought` and `bought: {quantity, paid_kobo, supplier_id?}`: what was really bought, the total paid for all of it, and the seller. The amount bought replaces the plan, and `unit_cost_kobo` is worked out from the total, rounded half up to the kobo.
  - `not_found`: left out when the list goes to receiving.
  - `to_buy`: back to the plan.
- `POST /api/v1/purchase-orders/:id/trip-lines` adds an item with a `client_key` (a UUID made on the phone), `sku`, optional `pack_name`, and either `planned_quantity` or `bought`. The same `client_key` again adds nothing, so the phone can resend after a lost reply.
- `DELETE /api/v1/purchase-orders/:id/trip-lines/:line_id` takes an item off the list.
- These only work on a trip still being shopped (`409 not_trip` or `409 order_not_editable`). `PUT .../lines` doesn't work on a trip (`409 trip_lines`).
- `POST /api/v1/purchase-orders/:id/order` sends it to receiving. Items not found are dropped. Items not ticked go at the planned amount with no price. Nothing left is `409 empty_trip`.
- Staff count a trip once, on the receiving screen. That count closes it (`received`), and more than expected is allowed. If any count differs from what was expected, or an item that arrived has no price, the trip goes to the owner's deliveries to check, with `short_line_ids` and `over_received_line_ids`. A line nothing arrived for needs no price.
- The owner's page asks for prices as a total paid and saves the changes on the phone when there is no connection, sending them in order when it is back online. It keeps a copy of the product list on the phone so items can be found offline.
- `PUT /api/v1/purchase-orders/:id/feedback` on a trip needs `supplier_id`, one of its sellers (`400 not_seller` otherwise). The trip has `sellers`: each seller's contact and this trip's `feedback`.

## Sales on hold

A cashier can put a sale on hold to serve the next customer, then resume it or cancel it. Held sales live on the till (in IndexedDB, so they survive a restart) and their items count as taken on that till at once, even offline.

- `PUT /api/v1/holds` (till key) with `holds`: every sale this till has on hold now, at most 50, each with `id` (a UUID), `held_at` and 1 to 200 `lines` of `sku` and `quantity_or_grams`. The list replaces the till's last one, so an empty list releases them all. The till sends it whenever it refreshes stock: after each sale, hold and sync, and at least hourly while online. Unknown SKUs are skipped. Answers `holds` and `items` (rows saved).
- `GET /api/v1/stock-levels` gives each item `held_elsewhere`: what other tills hold. The till counts that as taken too. A till's holds stop counting if it hasn't sent them for 4 hours, so a till that goes offline can't keep items forever.
- Like out of stock, a held item is a warning, not a block: the cashier can sell it anyway if there is more on the shelf.

## Stock notes and counts

A stock note is a sale of an item the system showed none of. Owner only, except the staff count.

- `GET /api/v1/stock` items have `notes_to_check`, and the response has `to_check`: how many products have notes. `filter=check` lists only those.
- `GET /api/v1/stock/:sku` has `notes_to_check`: each note's `id`, `quantity` (sold beyond the stock shown), `sold_at` and `till` (the till's name).
- `POST /api/v1/stock/:sku/count` with `counted_quantity` and an optional `note` sets stock to what was counted, as a `counted` stock change, and fixes all the product's notes. The response is the stock detail.
- `POST /api/v1/stock/:sku/notes/:note_id` with `resolution`:
  - `received_later`: the goods came in a delivery received after the sale, so that delivery counted them again. The amount sold comes off stock (down to 0 at most).
  - `dismissed`: already sorted; no stock change.
  A note already fixed is `409 note_not_open`.
- `POST /api/v1/receiving/stock/:sku/count` (staff or owner session) takes the same body as the owner count and answers `sku`, `quantity_on_hand` and `change`. The stock change records who counted.
- Recent stock changes have `by`: the staff member's name for deliveries and counts made on the receiving screen, or `Owner` for deliveries, returns, counts and write-offs the owner made. Sales and automatic corrections have none.

## Stock view for the owner

Owner only.

- `GET /api/v1/stock?q=...&filter=all|low|out|expiring` lists active products with `quantity_on_hand` (grams or items), `average_cost_kobo`, `stock_value_kobo`, `reorder_point`, `status` (`ok`, `low` below the low level, or `out` at zero), `next_expiry` (the soonest expiry date with stock left) and `sold_30d`. `q` matches the name, SKU or category. `low` shows low and out items; `expiring` shows items with stock expiring within 7 days. Out and low items come first. The response also has `total_value_kobo`, `low` and `out` for the items shown.
- `GET /api/v1/stock/:sku` returns the `product` (prices, PLU, barcodes, pack sizes), its `stock` as above, `reorder_supplier`, `batches` still on hand (counted earliest expiry first as sold) with their expiry dates, and its last 20 `recent_movements`.

## Sale prices

Owner only. A sale price takes a percent or an amount off one product for a set time.

- `POST /api/v1/products/:sku/promotions` with `kind` (`percent` or `amount`), `value`, `starts_at` and `ends_at` (RFC 3339 times). `value` is 1 to 90 for a percent, or kobo off per item (per kilogram for weighed products). The sale price is the normal price minus the percent, with the discount rounded half up to the kobo, or minus the amount. An amount as big as the price is `400 promo_too_big`, a sale already over is `400 promo_in_past`, and one that overlaps another sale price for the product is `409 promo_overlap`. The response is the product, with `201`.
- `POST /api/v1/products/:sku/promotions/:id/cancel` ends a sale price now.
- Products (owner and till) carry `promotions`: current and upcoming sale prices that weren't ended. Adding or ending one marks the product changed, so tills pick it up at their next sync and charge the sale price on those days, even offline.
- When a sale syncs, the catalogue price it is checked against is the sale price running at `occurred_at`, so a sale at the sale price isn't flagged.

## Batches and expiry

Owner only. Quantities are grams for weighed products and items for the rest.

- `GET /api/v1/stock?filter=expiring&by=2026-12-31` lists products with stock expiring on or before `by` (a week ahead when left out). Every item in the list has `expiring_quantity`, how much expires by that date, and the response has `expiring_by`.
- `GET /api/v1/stock/:sku` gives each batch on hand its `id`, and `unbatched_quantity`: stock with no batch and so no expiry date, such as opening stock.
- `POST /api/v1/stock/:sku/batches/:batch_id` corrects one batch. Send `counted_quantity` with a `reason` (`recount`, `thawed`, `expired` or `damaged`), a new `expiry_date` (or `clear_expiry: true`), or both. A recount is an `adjusted` stock change and can go up or down; the other reasons are `wasted` and can only go down (`400 waste_must_reduce`). The change belongs to the batch, so other batches stay as they are. A new expiry date is saved as a new row; the newest one counts. Nothing to change is `400 nothing_to_change`. The response is the product's stock detail.
- `POST /api/v1/stock/:sku/batches` with `quantity`, `expiry_date` and an optional `batch_number` gives that much stock with no batch an expiry date. Stock on hand doesn't change. More than has no batch is `409 no_unbatched_stock`.

Batches are read through the `stock_batches_effective` view, which adds each batch's own stock changes and its newest expiry date.

## Suppliers and purchase orders

The owner pages call these "Inbound" and "vendors"; the API keeps the names purchase orders and suppliers. All of these need the owner key. Errors here have a code and a message, for example `{"error": "over_receipt", "message": "more received than is outstanding"}`.

- `POST /api/v1/suppliers` with `name`, `phone_number` or `email` (at least one, so the vendor can be reached) and `lead_time_days` (default 2). `GET /api/v1/suppliers` lists them with `average_rating` (nil before the first rating) and `rating_count`.
- `PATCH /api/v1/suppliers/:id` with any of `name`, `phone_number` and `email` changes them; `""` clears a contact, but a vendor must keep a phone number or an email (`400`).
- `POST /api/v1/purchase-orders` starts a draft: `supplier_id`, optional `reference` and `notes` (up to 1000 characters), and `lines` of `sku`, optional `pack_name`, `quantity_ordered` and `unit_cost_kobo`. When a pack is named, quantity and cost are per pack. The owner pages ask for the total paid for each line and work out `unit_cost_kobo` from it, rounded half up to the kobo, so a line total shown later can differ from what was typed by a kobo or two.
- `GET /api/v1/purchase-orders?status=draft|open|done|cancelled` lists orders, newest first, at most 100: drafts, open ones (sent and waiting for delivery, or part received) or done. Each has `supplier`, `reference`, `status`, dates, `line_count` and `total_cost_kobo`. Deliveries that came with no order are not listed. `open` is the default.
- `GET /api/v1/purchase-orders/:id` returns the order, its lines and `receipts`: each time stock arrived against it, with `by` (the staff member's name, or `Owner`) and `at`. A delivery with no order has one receipt, for whoever recorded it. Each order in the list also has `received_by`, who booked in the last delivery. The order also has `notes`, `feedback` (this inbound's rating, if given) and `vendor`: `phone_number`, `email`, `average_rating`, `rating_count` and `recent_feedback` (the last 5 ratings from the vendor's other inbounds).
- `PATCH /api/v1/purchase-orders/:id` with `notes` changes the notes at any stage; `""` clears them.
- `PUT /api/v1/purchase-orders/:id/feedback` with `rating` (1 to 5) and an optional `comment` (up to 500 characters) rates the vendor for this inbound. Rating again replaces it. A draft is `409 feedback_too_early`; a delivery with no vendor is `409 no_vendor`.
- `PUT /api/v1/purchase-orders/:id/lines` replaces the lines. Only drafts can change (`409 order_not_editable`).
- `POST /api/v1/purchase-orders/:id/order` marks the draft as sent.
- `POST /api/v1/purchase-orders/:id/cancel` cancels a draft, or a sent order before anything has arrived. It then drops off the receiving screen. Once something has arrived it is `409 order_not_cancellable`. Cancelling again changes nothing.
- `POST /api/v1/purchase-orders/:id/receive` with `idempotency_key` and `lines` of `line_id`, `quantity`, and optional `batch_number` and `expiry_date` (`2026-12-20`). Stock goes up by quantity times the pack size, so 20 cartons of 10 kg add 200,000 g. The order becomes `part_received` or `received`. More than is outstanding is `409 over_receipt`. The same key again changes nothing.
- `POST /api/v1/purchase-orders/:id/returns` takes the same body, with an optional `reason` per line, and takes stock out. More than was received is `409 over_return`.

Each delivery updates the product's weighted average cost: per item, or per kg for weighed products, rounded half up to the kobo. Stock below zero counts as none when working this out.

```bash
curl -s -X POST localhost:8080/api/v1/purchase-orders/$PO/receive \
  -H "X-OWNER-KEY: $OWNER_API_KEY" -H 'Content-Type: application/json' \
  -d '{"idempotency_key":"'$(uuidgen)'","lines":[{"line_id":1,"quantity":20}]}'
```

## Staff and receiving

The owner login is the super admin. Staff sign in with a username and PIN, and can only receive deliveries and note items that are not in the system. They never see cost prices.

Owner only:

- `GET /api/v1/staff` lists staff. `POST /api/v1/staff` with `name`, `username` (3 to 32 lowercase letters, digits, `.`, `-`, `_`) and `pin` (4 to 8 digits) adds one; a taken username is `409 username_taken`.
- `PATCH /api/v1/staff/:id` with `is_active` and/or a new `pin`. Switching someone off or setting a new PIN ends their sessions.

Staff, or the owner:

- `POST /api/v1/receiving/login` with `username` and `pin` sets an HttpOnly `staff_session` cookie for 12 hours. A wrong username or PIN is `401`. Five wrong PINs in a row lock the login for 15 minutes (`429 staff_locked`). `POST /api/v1/receiving/logout` ends it.
- `GET /api/v1/receiving/me` says who is signed in. When a browser holds both a staff session and the owner's, the staff session counts.
- `GET /api/v1/receiving/orders` lists orders waiting for delivery, with expected quantities and no costs.
- `GET /api/v1/receiving/products?q=...` finds up to 20 products by barcode, or by text anywhere in the name or SKU, with their pack sizes and `quantity_on_hand`. Names that start with the text come first, then names with a word that starts with it. The receiving and owner screens call it as you type.
- `GET /api/v1/receiving/suppliers` lists supplier names.
- `POST /api/v1/receiving/orders/:id` receives against an order: `idempotency_key`, `lines` of `line_id`, `quantity` and optional `expiry_date` and `batch_number`, and optional `unknown_items`. More than ordered is accepted and flags the delivery for the owner. The same key again changes nothing.
- `POST /api/v1/receiving/deliveries` records a delivery with no order: `idempotency_key` (it becomes the delivery's ID), optional `supplier_id` (leave it out for stock the owner bought themselves; the delivery then has `"supplier_id": null` and `"supplier": ""`), optional `reference`, `lines` of `sku`, optional `pack_name`, `quantity` and optional `expiry_date`, and optional `unknown_items`. Stock goes in at once; the delivery is flagged and its lines have no cost until the owner enters it.

Quantities are packs when the line has a pack, grams for weighed items bought loose, and items otherwise. An unknown item has `name`, optional `barcode`, `unit_type` (`unit` or `weight_grams`), `quantity` (items or grams), and optional `expiry_date` and `note`. It moves no stock until the owner links it.

Staff answers never include costs: they get the delivery's lines, its status and `needs_review`.

Owner checks, all owner only:

- `GET /api/v1/deliveries/to-check` lists flagged deliveries with costs, who received them, `over_received_line_ids` and `unknown_items`.
- `POST /api/v1/deliveries/:id/costs` with `lines` of `line_id` and `unit_cost_kobo` (per pack, or per item or kg when loose) enters costs for lines that have none and updates the average cost, leaving the rest of the stock at its old average. A line that already has a cost is `409 cost_already_set`.
- `POST /api/v1/deliveries/:id/unknown-items/:item_id` with `sku` links the item to a product and puts it into stock as a new line with no cost yet, or with `"dismiss": true` drops it. A weighed item can't link to a product sold by the item, or the other way round (`409 unit_mismatch`). An item already dealt with is `409 item_resolved`.
- `POST /api/v1/deliveries/:id/confirm` clears the flag. It is `409 review_incomplete` while a line has no cost or an unknown item is pending.

## Expiry and waste

Owner key only.

Every received line is saved as a batch. Stock is treated as sold earliest-expiry first, so what is left sits in the batches that expire last. Batches without an expiry date are treated as the last to go.

- `GET /api/v1/inventory/expiring?days=7` lists batches with stock left that expire within `days` (default 7, up to 90), soonest first. Already expired batches are included with a negative `days_left`. Each has `quantity` (grams or items) and `value_kobo` at the batch's delivery cost, and the response has `total_value_kobo`.
- `POST /api/v1/inventory/waste` with `idempotency_key`, `sku`, `quantity` (grams for weighed products) and `reason` (`thawed`, `expired` or `damaged`) writes a `wasted` movement. The response has `quantity_delta` and `value_kobo` at average cost. No reason or another reason is `400 validation_error`. The same key again returns the first record and writes nothing.

## Stock counts

Owner key only. A count goes `open` → `closed` → `approved`.

- `POST /api/v1/stock-counts` with `skus` (a list), or `all: true` for every active item, and an optional `note`. The expected quantity of each item is saved at this moment. An unknown SKU is `400 unknown_product`.
- `GET /api/v1/stock-counts/:id` returns the count and its lines.
- `PUT /api/v1/stock-counts/:id/lines` with `lines` of `sku` and `counted`. Weighed items are counted in kg, such as `"12.345"` or `12.5`, and saved in whole grams (half a gram rounds up). Other items are whole numbers. Entering an item again replaces its count. Items not in the count are `400 not_in_count`, and bad values are `400 invalid_count`.
- `POST /api/v1/stock-counts/:id/close` stops counting and works out `difference` = counted − expected, using the saved expected quantity, so sales that sync during the count don't change it. Items never counted get no difference and are left alone.
- `POST /api/v1/stock-counts/:id/approve` writes one `counted` movement per item that differs, and saves `unit_cost_kobo` and `value_kobo` (negative for a loss) at average cost. Approving an open or already approved count is `409 count_not_closed`.

Find items to count by scanning (`GET /api/v1/lookup`) or from the product list.

## Engagement service

A separate service (default port 8081) that sends the messages. It has no customer API, only health and provider webhooks.

### Sending

- Each new `transaction.created` event becomes one receipt message if the sale has a customer who agreed to at least one channel. Other events are marked done with no message.
- Consent is checked again just before sending. WhatsApp is tried first, then SMS in the same round. Every try is saved in `message_attempts`.
- If every channel fails, the message is tried again after 30 seconds, then 1, 2 and 4 minutes, up to an hour apart. After 5 attempts it is `failed`.
- Each provider has a send cap per minute (`WHATSAPP_PER_MINUTE`, `SMS_PER_MINUTE`, counted in Redis). When the cap is reached the message waits for the next minute, and that wait does not count as an attempt. Without Redis there is no cap.
- Copies of the service claim messages with `FOR UPDATE SKIP LOCKED` and a 2-minute lease, so two copies never send the same message. If a copy stops mid-send, the message is handed back when the lease ends.
- Message statuses: `pending`, `sending`, `sent`, `delivered`, `failed`, `skipped`.

### Webhooks

All POST webhooks check a signature over the raw body before reading it. A missing or wrong signature is `401 invalid_signature` and changes nothing.

- `GET /webhooks/whatsapp` answers Meta's setup check: with `hub.mode=subscribe` and the right `hub.verify_token` it returns `hub.challenge`; otherwise `403`.
- `POST /webhooks/whatsapp` needs `X-Hub-Signature-256: sha256=<hex HMAC-SHA256 of the body with META_APP_SECRET>`. Statuses `delivered` and `read` mark a sent message delivered, and `failed` marks it failed. Text replies go through the STOP and START rules.
- `POST /webhooks/sms` needs `X-Termii-Signature: <hex HMAC-SHA512 of the body with TERMII_WEBHOOK_SECRET>` and a body with `message_id` and `status`. `Delivered` marks the SMS delivered; `Failed`, `Rejected` and `Expired` mark it failed.

### Customer messages

For each sale by a customer who agreed to messages, the service queues:

- **A receipt** with the items, the total, the points earned and the new balance.
- **A reward message** when the sale takes the balance past a multiple of `REWARD_EVERY_POINTS` (default 500). Each threshold is announced once per customer, so passing 500 and then 1000 in one day sends two messages, and passing 500 again after spending points sends none.
- **A name request** for a customer with no name, from their second visit, at most once every 30 days. A reply that looks like a name (up to four words of letters) saves it and adds a one-time `milestone_bonus` of `NAME_BONUS_POINTS` (default 50). Only one bonus row can ever exist per customer.

Reaching a higher bulk-price tier at the nightly refresh queues a `tier.reached` event and one message.

WhatsApp sends approved templates; SMS sends plain text of 160 characters or fewer, using NGN instead of ₦ (₦ would cut an SMS to 70 characters). Register these templates with Meta, in English, exactly as written:

| Template | Text |
|---|---|
| `receipt_v1` | Thank you for shopping with us. Items: {{1}}. Total: {{2}}. Points earned: {{3}}. Your balance: {{4}} points. Reply STOP to stop messages. |
| `name_request_v1` | Thanks for coming back! Reply with your name so we can greet you properly, and get {{1}} bonus points. Reply STOP to stop messages. |
| `reward_v1` | Well done! You have passed {{1}} points. Your balance is {{2}} points. Reply STOP to stop messages. |
| `tier_reached_v1` | You are now a {{1}} bulk customer. Ask at the till about your bulk prices. Reply STOP to stop messages. |
| `stock_low_v1` | Low stock: {{1}} is at {{2}}, below the reorder point of {{3}}. {{4}} |
