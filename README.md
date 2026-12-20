# Provisions Loyalty

## Requirements

- Go 1.25
- PostgreSQL 16 with `psql`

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

With no provider set it uses console senders, which print each message instead of sending it. To send for real, set `WHATSAPP_PROVIDER=meta` with `META_TOKEN`, `META_PHONE_NUMBER_ID`, `META_APP_SECRET` and `META_VERIFY_TOKEN`, and `SMS_PROVIDER=termii` with `TERMII_API_KEY`, `TERMII_SENDER_ID` and `TERMII_WEBHOOK_SECRET`. With `ENV=prod` it refuses to start with console senders. Set `OWNER_WHATSAPP_NUMBER` to send low-stock alerts to the owner.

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

## 5. Run the tests

```bash
cd backend
make generate
TEST_DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test go test ./...
```

`make generate` installs mockery and makes the mocks in each `mocks/` folder. Run it after cloning and after changing any `interface.go`. `make test` does both steps.

Without `TEST_DATABASE_URL`, only the unit tests in `lib/` run. The tests don't need Redis; it is mocked.
