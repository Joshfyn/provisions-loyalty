# Fixtures

Shared examples for the server and the cashier app.

- `pricing.json`: line-total cases. Both the Go tests and the app tests must pass every one.
- `sync_*.json`: example sync batches. `request` is the body for `POST /api/v1/transactions/sync`. `expected_results` lists, in order, the fields each result must contain. The real result can have more fields.

The idempotency keys here are examples. The server tests swap them for fresh keys on each run, keeping repeated keys repeated.

`PRICING_ERROR` has no example, because a request that passes validation can't produce it.
