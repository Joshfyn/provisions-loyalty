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

## 4. Run the loyalty service

```bash
cd backend
go run loyalty/main.go
```

The API runs on `http://localhost:8080`.

```bash
curl -s localhost:8080/health
```

## 5. Run the tests

```bash
cd backend
TEST_DATABASE_URL=postgres://loyalty:loyalty_dev_password@localhost:5432/loyalty_test go test ./...
```

Without `TEST_DATABASE_URL`, only the unit tests in `lib/` run.
