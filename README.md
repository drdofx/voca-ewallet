# Voca E-Wallet Backend

A transactional multi-currency e-wallet ledger written in Go. It supports one wallet per owner/currency, exact decimal top-ups and payments, atomic same-currency transfers, suspension, current balance queries, and append-only audit history.

## Correctness model

MySQL/InnoDB is the sole source of truth and coordination:

- **Atomicity:** operation/idempotency result, wallet balance, and ledger entries commit or roll back together.
- **Consistency:** domain rules plus unique, check, and foreign-key constraints prevent negative balances and invalid states.
- **Isolation:** mutations use `READ COMMITTED` and `SELECT ... FOR UPDATE`; transfers lock wallet IDs in sorted order.
- **Durability:** HTTP success is returned only after commit succeeds.
- Each wallet must reconcile as `wallet.balance = SUM(ledger_entries.amount)`.

Every mutation requires `Idempotency-Key`. Replaying the same key and normalized request returns its stored response; reusing a key with a different request returns `409`. Money is transported as a JSON string, parsed with `shopspring/decimal`, rounded half-up to two places, and stored as `DECIMAL(20,2)`. Floating point is never used.

Redis is intentionally absent. InnoDB already owns the state and row locks; adding a second distributed lock system would introduce expiry and cross-system failure modes without improving this single-database design.

## Project layout

```text
cmd/api                    composition root
internal/domain/wallet     wallet aggregate and value objects
internal/application/wallet transaction-scoped use cases and ports
internal/adapters/http     Fiber handlers and middleware
internal/adapters/mysql    explicit SQL repositories and transaction runner
internal/platform          config, logging, and lifecycle
migrations                 reversible golang-migrate SQL
api/openapi.yaml           HTTP contract
tests/integration          real-MySQL concurrency and rollback tests
```

## Run with Docker Compose

Requirements: Docker with Compose v2.

```bash
cp .env.example .env
docker compose up --build
curl -s http://localhost:8080/health/ready
```

Compose starts MySQL 8.4.11 LTS, waits for health, applies migrations as a one-shot job, then starts the non-root distroless API container. The API is built with Go 1.26.5 and never runs migrations itself. Development credentials in `.env.example` are not production secrets.

`MYSQL_DATABASE`, `MYSQL_USER`, `MYSQL_PASSWORD`, `MYSQL_HOST`, and `MYSQL_PORT` configure the application database. The Go API constructs its driver DSN with `go-sql-driver/mysql`; Compose and Make construct the migration tool's URL from the same fields. `MYSQL_ROOT_PASSWORD` is used only by the application MySQL container.

Integration tests use an isolated `mysql-test` service under the Compose `test` profile. Its `MYSQL_TEST_DATABASE`, `MYSQL_TEST_USER`, `MYSQL_TEST_PASSWORD`, `MYSQL_TEST_ROOT_PASSWORD`, `MYSQL_TEST_HOST`, and `MYSQL_TEST_PORT` values are independent of the application database. The official MySQL image initializes both services, so no custom database-init script is required.

Useful commands:

```bash
make db-up
make migrate-up
make migrate-version
make migrate-down
make db-down
docker compose --profile test down -v   # also removes app and test database data
```

## API walkthrough

Set helper values:

```bash
API=http://localhost:8080/api/v1
```

Create two USD wallets (copy each returned `wallet_id`):

```bash
curl -sS -X POST "$API/wallets" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: create-user-1-usd' \
  -d '{"owner_id":"user-1","currency":"USD"}'

curl -sS -X POST "$API/wallets" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: create-user-2-usd' \
  -d '{"owner_id":"user-2","currency":"USD"}'

WALLET_1=<first-wallet-id>
WALLET_2=<second-wallet-id>
```

Top up, pay, and transfer:

```bash
curl -sS -X POST "$API/wallets/$WALLET_1/topup" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: topup-1' \
  -d '{"amount":"1000.505"}'

curl -sS -X POST "$API/wallets/$WALLET_1/pay" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: pay-1' \
  -d '{"amount":"200.10"}'

curl -sS -X POST "$API/wallets/transfer" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: transfer-1' \
  -d "{\"source_wallet_id\":\"$WALLET_1\",\"destination_wallet_id\":\"$WALLET_2\",\"amount\":\"300.40\"}"
```

Query current state and ledger:

```bash
curl -sS "$API/wallets/$WALLET_1"
curl -sS "$API/wallets/$WALLET_1/ledger?limit=20"
```

Suspend the second wallet; subsequent money operations involving it return `422`:

```bash
curl -sS -X POST "$API/wallets/$WALLET_2/suspend" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: suspend-2' -d '{}'
```

The complete schemas and response codes are in [`api/openapi.yaml`](api/openapi.yaml).

## Tests

Fast suite:

```bash
go version # requires Go 1.26.5
go test ./...
go test -race ./...
go vet ./...
```

Real-MySQL integration suite:

```bash
make test-integration
```

The Make target starts and waits for the profile-scoped `mysql-test` service, then resets only `MYSQL_TEST_DATABASE`. The suite proves concurrent overspending protection, one-effect duplicate delivery, opposing-transfer liveness and conservation, transaction rollback, and ledger reconciliation. Never point the test variables at a database containing valuable data.

## Assumptions

- `owner_id` is an opaque identifier from an upstream identity system; auth is outside this service.
- All currencies intentionally use two decimal places for this assignment, including IDR.
- Currency conversion, exchange rates, reversals, refunds, holds, and wallet reactivation are out of scope.
- Reads target the MySQL primary to provide read-after-write consistency.
- Operation records do not expire in this implementation.
