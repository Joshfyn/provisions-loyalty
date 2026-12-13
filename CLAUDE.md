# Provisions Loyalty

Loyalty and inventory system for a frozen foods and provisions store in Lagos. Customers use their phone number as their loyalty ID, every item has its own ID and barcodes, and the tills keep selling offline and sync when the internet is back.

## Working rules

- Build one backlog ticket at a time and check every acceptance criterion before calling it done.
- Commit messages are short and simple, for example `PL-2: fix sync retries and summary totals`. No co-author lines.
- Ask before adding a new top-level service.
- The README only explains how to run the code. API details live in `docs/API.md`.
- Write docs and messages in basic English.
- No Docker. PostgreSQL is the source of truth. Redis only holds rate limits and short-lived caches, and nothing breaks if it is wiped.

## Coding style (Go backend)

Follow the layout of `github.com/joshfyn/health-tech`:

- One folder per service with `main.go`, `dto/`, `model/`, `service/` and `middleware/`. Request keys live in `middleware/constant.go`.
- Middleware validates and normalises the request, then `c.Set(...)`. Handlers read it with `c.MustGet(middleware.ReqBody...)`.
- Handlers are methods on the service struct (`func (svc *LoyaltyService) X(c *gin.Context)`). The router lives in `service/router.go`.
- Database code is methods on model receivers (`func (cu *Customer) GetCustomerByPhone(ctx, db)`), taking `db.DBTX` so they work with the pool or a transaction.
- Shared helpers go in `lib/`. Logging uses `clog`.
- Errors to clients are `gin.H{"error": "message"}`. Log the real error with `svc.Logger.Errorf`.
- Gin, pgx, `gofrs/uuid`. JSON fields are snake_case.
- No unnecessary comments. Only comment what the code can't say for itself.

## Tests

- Only critical test cases. No bulky tests and no repeats of the same check.
- One test function per endpoint (`TestSyncTransactions`), in a file that mirrors the service file. Each scenario is a named `t.Run` subtest, table-driven when only the inputs change.
- Subtests never depend on each other or on their order. Each uses its own random phone and keys.
- The database is never mocked. Service tests run against PostgreSQL when `TEST_DATABASE_URL` is set.
- Done means `gofmt`, `go vet` and `go test ./...` all pass with `TEST_DATABASE_URL` set.

## Domain rules

- Money is integer kobo (`BIGINT`, `int64`). Never floats.
- Weight is integer grams. Weighed products are priced per kilogram, and line totals round half up to the kobo.
- Phone numbers are stored in E.164 (`+234...`).
- Never reject a sale over price. The till price is what the customer paid.
- Ledgers (`loyalty_ledger`, `stock_movements`) are append-only. Corrections are new rows.
- Schema changes go in a new numbered file in `migrations/`. Never edit a merged migration.

## Personal data

- No real-looking personal data anywhere: code, tests, seed data, docs.
- Phone numbers are built from `123456`, such as `08012345601` or `+2348012345601`.
- Emails look like `example123@example.com`. Names are labels like "Sample Household 1".
- Never log phone numbers, names or tokens.

## Front end

- React and TypeScript, installable as a web app (PWA).
- Works offline: sales queue on the device and sync when the internet returns, reusing each sale's idempotency key.
- Prices are worked out in whole kobo with exactly the server's rule.
