# Provisions Loyalty

## Requirements

- Go 1.25
- PostgreSQL 16 with `psql`
- Node 22 with `npm`, for the cashier app and owner dashboard

## Run on an iPad with GitHub Codespaces

A codespace is a Linux computer on GitHub that you use from Safari. Free GitHub accounts get about 60 hours a month on the smallest machine.

1. On github.com, open this repository and pick the branch to run, for example `claude/backlog-build`.
2. Tap **Code**, then the **Codespaces** tab, then **Create codespace on** that branch.
3. Wait for setup to finish (about 5 to 10 minutes the first time). It installs PostgreSQL 16, Go and Node, builds both databases with sample data, makes a till key and an owner password, and installs the app's packages. The terminal says "Setup finished" when it is done. Nothing in it needs a password: if anything asks for a `sudo` password, press Ctrl+C and rebuild the codespace (see the end of this section).
4. In the terminal, start everything:

   ```bash
   ./scripts/dev-start.sh
   ```

   It prints three addresses, the till key and the owner password. If there is no terminal, open the menu (three lines, top left), then **Terminal**, then **New Terminal**.
5. Open each address in its own Safari tab. They are private: Safari must be signed in to GitHub.
   - **Cashier app:** paste the till key once. Products load, and you can sell, weigh and print.
   - **Owner dashboard:** log in with the owner password.
   - **Message simulator:** receipts and replies show here instead of WhatsApp (see "Test messages without Meta").
6. To test offline, open the cashier app once, then turn on Airplane Mode on the iPad and keep selling. Turn it off, and the waiting sales sync within a minute.
7. Run the tests in the terminal:

   ```bash
   source .codespace/env.sh
   (cd backend && make vet && make test)
   (cd frontend && npm test)
   ```

8. When you're done, stop everything with `./scripts/dev-stop.sh`, then on github.com/codespaces open the **…** menu next to the codespace and pick **Stop codespace**, so it doesn't use your free hours. A codespace also stops by itself after 30 minutes without use.

Next time, open the same codespace from github.com/codespaces and run `./scripts/dev-start.sh` again. The databases and settings are kept. After pulling new code, run `./scripts/dev-start.sh` again: it applies any new database changes to both databases, keeping your data, and rebuilds. To start the data again from the sample data, run `./scripts/codespace-setup.sh`.

To rebuild a codespace, for example one made before this setup changed: run `git pull`, then open the menu (three lines, top left), **View**, **Command Palette**, and pick **Codespaces: Full Rebuild Container**. When it opens again, run `./scripts/codespace-setup.sh` if `dev-start.sh` says to.

The till key, owner password and the codespace's database live in `.codespace/`, which is never committed. To see them again: `cat .codespace/till-key .codespace/owner-password`.

## 1. Create the databases

```bash
psql -U postgres -c "CREATE ROLE loyalty LOGIN PASSWORD 'loyalty_dev_password'"
psql -U postgres -c "CREATE DATABASE loyalty OWNER loyalty"
psql -U postgres -c "CREATE DATABASE loyalty_test OWNER loyalty"
```

## 2. Apply migrations and seed data

```bash
DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty ./scripts/db-reset.sh
SKIP_SEED=1 DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test ./scripts/db-reset.sh
```

`db-reset.sh` drops and rebuilds the schema. Run it only on local databases.

To upgrade a database that already holds data, run only the new migrations:

```bash
cd backend
DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty go run ./migrate
```

The service will not start while migrations are pending.

## 3. Set the environment variables

```bash
cp .env.example env.sh
sed -i.bak '/=/s/^/export /' env.sh && rm env.sh.bak
source env.sh
```

`OWNER_API_KEY` is the key the owner sends as `X-OWNER-KEY` to add or change products. Set your own value. Until it is set, those routes answer 503.

`REDIS_URL` is optional. With it, each till is limited to `RATE_LIMIT_PER_MINUTE` requests. Leave it empty to run without Redis.

## 4. Run the loyalty service

```bash
cd backend
go run loyalty/main.go
```

The API runs on `http://localhost:8080`.

```bash
curl -s localhost:8080/health
```

## Run the cashier app

The till is a React app that works offline. It needs Node 22. With the loyalty service running on port 8080, in another terminal:

```bash
cd frontend
npm install
npm run dev
```

Open http://localhost:5173 and paste a till key from `create-device` (see "Add a till" below). The app loads the products once; after that it keeps selling with no network. It sends `/api` calls to `http://localhost:8080`; set `LOYALTY_API_URL` to change that.

To try it as an installed, offline app, build it and serve the build:

```bash
npm run build
npm run preview
```

Then open http://localhost:4173. Run the app's tests with `npm test`.

## Open the owner dashboard

The owner logs in with a password. Make its hash once and put it in `.env` as `OWNER_PASSWORD_HASH`:

```bash
cd backend
echo "a long password of your own" | go run ./owner-password
```

Restart the loyalty service, run the cashier app (above), and open http://localhost:5173/owner (or http://localhost:4173/owner for the built app) on a phone or computer.

## Receive deliveries

Staff receive deliveries at http://localhost:5173/receive (or `/receive` on the built app). The owner adds each staff member under **Staff** on the owner dashboard, with a username and a 4 to 8 digit PIN. Staff can:

- count a delivery against an order, with expiry dates;
- record a delivery that came with no order;
- note an item that isn't in the system, with its name, barcode and count.

Staff can't add products or see cost prices. The owner makes supplier orders under **Orders**: pick or add a supplier, add items with their quantity and cost, then save a draft or send it. Staff then receive the delivery against the order, and it needs no checking unless more arrives than was ordered. Deliveries with no order, more than was ordered, or unknown items show under **Deliveries** for the owner, who enters the cost prices, adds or links each unknown item (its stock goes in then) and confirms. Only the owner adds products, under **Products**.

## Run the nightly jobs

Customer stats, segments, the at-risk list and reorder suggestions come from one nightly job. Run it once by hand:

```bash
cd backend
go run ./nightly
```

To run it every night at 02:00, add a cron line (`crontab -e`), changing the path to your copy:

```
0 2 * * * cd /path/to/provisions-loyalty/backend && DATABASE_URL=... go run ./nightly
```

The owner can also run each part at any time with `POST /api/v1/analytics/refresh` and `POST /api/v1/reorder-suggestions/build`.

## Run the messaging service

The engagement service turns each sale into a receipt message and sends it by WhatsApp, falling back to SMS, to customers who agreed. In another terminal:

```bash
cd backend
ENGAGEMENT_SERVICE_PORT=8081 go run engagement/main.go
```

With no provider set it uses console senders, which print each message instead of sending it. To try messages without a WhatsApp or SMS account, use the simulator (see "Test messages without Meta" below). To send for real, set `WHATSAPP_PROVIDER=meta` with `META_TOKEN`, `META_PHONE_NUMBER_ID`, `META_APP_SECRET` and `META_VERIFY_TOKEN`, and `SMS_PROVIDER=termii` with `TERMII_API_KEY`, `TERMII_SENDER_ID` and `TERMII_WEBHOOK_SECRET`. With `ENV=prod` it refuses to start with console or simulator senders. Set `OWNER_WHATSAPP_NUMBER` to send low-stock alerts to the owner.

You can run more than one copy; no message is sent twice.

## Add a till

Every till needs its own key. The key is shown once, so enter it on the till straight away:

```bash
cd backend
go run ./create-device -name till-01
go run ./create-device -name till-01 -off
```

`-off` switches a till off, and `-on` switches it back on.

## Import your item list

```bash
cd backend
go run ./import-products -file items.csv
```

The CSV columns are `sku,name,category,unit_type,unit_price_kobo,plu,barcodes`, with several barcodes separated by `|`. If any row is bad, nothing is imported and every bad row is listed with its line number.

## Test messages without Meta

The simulator stands in for WhatsApp and SMS until you have accounts. Nothing leaves your computer.

1. Start the loyalty service (step 4).
2. Start the messaging service with the simulator:

   ```bash
   cd backend
   WHATSAPP_PROVIDER=simulator SMS_PROVIDER=simulator ENGAGEMENT_SERVICE_PORT=8081 go run engagement/main.go
   ```

3. Open http://localhost:8081/dev/simulator. It shows one phone per customer.
4. On the till, make a sale for a customer with a test number such as `08012345601`.
5. Record that this customer agreed to WhatsApp messages. The till has no screen for this yet, so use the owner key:

   ```bash
   curl -X PUT localhost:8080/api/v1/customers/08012345601/consent \
     -H "X-OWNER-KEY: $OWNER_API_KEY" -H "Content-Type: application/json" \
     -d '{"channel":"whatsapp","granted":true}'
   ```

6. Make another sale for the same number. Within a few seconds its receipt shows on the page, and because it is a second visit, a name request shows too.
7. Reply on the page as the customer. The reply goes through the same handling as a real WhatsApp reply:
   - a name, such as `Sample Household`, saves the name and adds the bonus points once;
   - `STOP` turns messages off for that channel, and the next sale sends nothing;
   - `START` turns them back on.

Each simulated message is marked delivered about a second after it is sent, as Meta's delivery report would do. The page keeps the last 300 messages in memory and is empty after a restart. The page and its routes only exist when a simulator is set, and `ENV=prod` refuses to start with one.

## 5. Run the tests

### Backend

1. Start PostgreSQL and make sure the `loyalty_test` database exists (step 1).
2. Build the test database once, and again after adding a migration:

   ```bash
   SKIP_SEED=1 DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test ./scripts/db-reset.sh
   ```

3. Run every test:

   ```bash
   cd backend
   export TEST_DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test
   make vet
   make test
   ```

   `make test` first installs mockery if needed and makes the mocks in each `mocks/` folder, then runs every test. Every package line should end in `ok`.

4. To run the tests for one endpoint, name its test method:

   ```bash
   go test ./loyalty/service -run 'TestRun/TestSyncTransactions' -count=1 -v
   go test ./engagement/service -run 'TestRun/TestSimulatorReply' -count=1 -v
   ```

Without `TEST_DATABASE_URL`, only the tests in `lib/` run and the API tests are skipped. The tests don't need Redis, Meta or Termii: they use mocks. Each test uses its own random test phone numbers, so tests can run in any order and on a database that already has test rows.

If a test fails with "connection refused", PostgreSQL is not running. If it fails with a missing table or column, run step 2 again. If it fails with a missing `mocks` package, run `make generate`.

### Cashier app and owner dashboard

```bash
cd frontend
npm install
npm test
npm run build
```

`npm test` checks prices against `docs/fixtures/pricing.json` (the same cases the backend checks), weights and phone numbers, that sales survive closing the app, sync and its back-off, scanning and receipts. These tests need no server or database.

The till won't sell what isn't in stock. New sample data starts with stock; to add sample stock to an older codespace, run `./scripts/sample-stock.sh` after `source .codespace/env.sh`.

Manual smoke tests, to check the whole system by hand after starting it, are at https://claude.ai/artifact/RSS5WBBQSgZfYri9VVGXvW (private until you share it). To make a sample supplier order for the receiving checks, run `./scripts/sample-order.sh` after `source .codespace/env.sh`.
