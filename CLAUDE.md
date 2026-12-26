# Provisions Loyalty

Loyalty and inventory system for a frozen foods and provisions store in Lagos. Customers use their phone number as their loyalty ID, every item has its own ID and barcodes, and the tills keep selling offline and sync when the internet is back.

## Working rules

- Build one backlog ticket at a time and check every acceptance criterion before calling it done.
- Commit messages are `<type>(<scope>): <short lowercase summary>`, for example `feat(purchasing): add suppliers and receiving`. Types: `feat`, `fix`, `refactor`, `test`, `docs`, `chore`. No co-author lines.
- Work that should be done but is not part of the current change goes in `TODO.md` with the file path and a one-line reason. Don't fix it in passing.
- Ask before adding a new top-level service.
- The README only explains how to run the code. API details live in `docs/API.md`.
- Write docs and messages in basic English.
- No Docker. PostgreSQL is the source of truth. Redis only holds rate limits and short-lived caches, and nothing breaks if it is wiped.

## Coding style (Go backend)

Follow the layout of `github.com/joshfyn/health-tech`:

- One folder per service with `main.go`, `dto/`, `model/`, `service/` and `middleware/`. Request keys live in `middleware/constant.go`. Services: `loyalty` (till and owner API) and `engagement` (sends messages, takes provider webhooks).
- Middleware validates and normalises the request, then `c.Set(...)`. Handlers read it with `c.MustGet(middleware.ReqBody...)`.
- Handlers are methods on the service struct (`func (svc *LoyaltyService) X(c *gin.Context)`). The router lives in `service/router.go`.
- Database code is methods on model receivers (`func (cu *Customer) GetCustomerByPhone(ctx, db)`), taking `db.DBTX` so they work with the pool or a transaction.
- Shared helpers go in `lib/`. Logging uses `clog`.
- Errors to clients are `gin.H{"error": "message"}`. Log the real error with `svc.Logger.Errorf`.
- Gin, pgx, `gofrs/uuid`. JSON fields are snake_case.
- No unnecessary comments. Only comment what the code can't say for itself.

## Rules for new code

Code written from PL-20 on also follows the school-invoice rules below. Older code is left as it is and tracked in `TODO.md`.

- Errors to clients are `dto.ErrorResponse{Error, Message}`: `error` is a snake_case code (`validation_error`, `not_found`, `over_receipt`), `message` is plain text. Handlers use `respondWithError(c, status, code, message)`.
- Sentinel errors are package-level `var ErrX = errors.New("...")` with a one-line comment, next to the code that returns them.
- Functions and types get a one-line doc comment starting with their name. Code steps get a very short comment only where the step isn't obvious.
- Imports in three groups: standard library, third party, then `provisions-loyalty/...`.
- SQL is a backtick string starting on a new line, with UPPERCASE clauses aligned. Always use placeholders.
- Log messages are `<FunctionName> <what happened>`. Field keys are camelCase with initialisms kept (`purchaseOrderID`). Log IDs, never personal data.
- External clients (WhatsApp, SMS, payment) sit behind an `I<Name>` interface in `interface.go` with a mockery directive (`//go:generate mockery --quiet --name=IX --output=mocks --filename=x.go`). The implementation is an unexported struct built by `New...` with functional options. Consumers depend on the interface. `mocks/` is generated and git-ignored.
- New migrations are a pair: `<unix-ts>_<snake_name>.up.sql` and `.down.sql`.

## Tests

- Only critical test cases: the core behaviour and each acceptance criterion, so tests stay quick to review. No bulky tests and no repeats of the same check.
- New tests use testify. API tests are methods on the `TestSuiteData` suite (run by the single `TestRun`), one method per endpoint, in a file that mirrors the service file.
- Tests are table-driven with `name`, `args`, `expected` and optional `beforeTest` / `expectedFn` hooks, each run with `ts.Run`.
- Only external clients are mocked, with mockery mocks created by `mockX.NewIName(t)` so expectations are checked automatically.
- Subtests never depend on each other or on their order. Each uses its own random phone and keys.
- The database is never mocked. Service tests run against PostgreSQL when `TEST_DATABASE_URL` is set.
- Redis is an external client too: tests use the `ratelimit.ILimiter` mock, never a real Redis. WhatsApp and SMS use the `sender.ISender` mock.
- The engagement tests apply all migrations in their own throwaway schema, so their worker never sees rows from the loyalty tests.
- Done means `make vet` and `make test` (which runs `make generate` first) pass with `TEST_DATABASE_URL` set.

## Domain rules

- Money is integer kobo (`BIGINT`, `int64`). Never floats.
- Weight is integer grams. Weighed products are priced per kilogram, and line totals round half up to the kobo.
- Phone numbers are stored in E.164 (`+234...`).
- Never reject a sale over price. The till price is what the customer paid.
- Stock never goes below zero. The till warns before selling an item it shows none of, but the cashier can sell it anyway (it may be in the shop and not received yet). A synced sale that oversells is still saved, an `adjusted` stock change brings the item back to zero, and a stock note asks the owner to check it.
- Ledgers (`loyalty_ledger`, `stock_movements`) are append-only. Corrections are new rows.
- Schema changes go in a new numbered file in `migrations/`. Never edit a merged migration.

## Personal data

- No real-looking personal data anywhere: code, tests, seed data, docs.
- Phone numbers are built from `123456`, such as `08012345601` or `+2348012345601`.
- Emails look like `example123@example.com`. Names are labels like "Sample Household 1".
- Never log phone numbers, names or tokens.

## Front end

- React and TypeScript in `frontend/`, built with Vite, installable as a web app (PWA). On-device data lives in IndexedDB (`idb`).
- Front-end tests use Vitest and only cover the critical rules: pricing against `docs/fixtures/pricing.json`, storage that must survive a restart, and blocked actions. Done means `npm test` and `npm run build` pass.
- Works offline: sales queue on the device and sync when the internet returns, reusing each sale's idempotency key.
- Prices are worked out in whole kobo with exactly the server's rule.
