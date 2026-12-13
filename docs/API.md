# API

JSON in and out. Errors look like `{"error": "message"}`.

The full contract is in [openapi.yaml](openapi.yaml). Example sync batches and the shared pricing cases are in [fixtures/](fixtures/).

## Conventions

- Money is integer kobo (`BIGINT`, `int64`). ₦1 = 100 kobo. Money fields end in `_kobo`.
- Weight is integer grams. Weight-priced products (`unit_type = 'weight_grams'`) are priced per kilogram.
- Loyalty: 1 point per ₦100 (10,000 kobo) of a sale, rounded down. Walk-ins earn none.
- `loyalty_ledger` is append-only. A balance is the sum of `points_delta`. Corrections are new `adjustment` rows.
- Schema changes go in a new numbered file in `migrations/`. Never edit a merged one.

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
      "device_id": "till-01",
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
