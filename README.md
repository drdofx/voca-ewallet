# Voca E-Wallet Backend

A transactional multi-currency e-wallet ledger written in Go. It supports one wallet per owner/currency, exact decimal top-ups and payments, atomic same-currency transfers, suspension and reactivation, current balance queries, and append-only audit history.

## Correctness model

MySQL/InnoDB is the sole source of truth and coordination:

- **Atomicity:** operation/idempotency result, wallet balance, and ledger entries commit or roll back together.
- **Consistency:** domain rules plus unique, check, and foreign-key constraints prevent negative balances and invalid states.
- **Isolation:** mutations use `READ COMMITTED` and `SELECT ... FOR UPDATE`; transfers lock wallet IDs in sorted order.
- **Durability:** HTTP success is returned only after commit succeeds.
- Each wallet must reconcile as `wallet.balance = SUM(ledger_entries.amount)`.

Every mutation requires `Idempotency-Key`. Clients should generate a high-entropy UUID once per logical operation and reuse it only when retrying that operation. Replaying the same key and normalized request returns its stored response with `Idempotent-Replayed: true`; reusing a key with a different request returns `409`. A replayed response is the historical result of that operation and may not contain the wallet's latest balance, so use `GET /api/v1/wallets/{id}` when current state is required.

For this assignment, idempotency keys are globally unique and retained indefinitely because authenticated caller identity and record expiry are out of scope. A production multi-tenant integration should scope keys by authenticated caller and define a retention window independently from its long-lived financial audit records. Money is transported as a JSON string, parsed with `shopspring/decimal`, rounded half-up to two places, and stored as `DECIMAL(20,2)`. Floating point is never used.

Redis is intentionally absent. InnoDB already owns the state and row locks; adding a second distributed lock system would introduce expiry and cross-system failure modes without improving this single-database design.

## Project layout

```text
.
├── cmd/
│   └── api/                    # Composition root and dependency wiring
├── internal/
│   ├── domain/
│   │   └── wallet/             # Aggregate, value objects, and domain rules
│   ├── application/
│   │   └── wallet/             # Use cases, ports, and transaction orchestration
│   ├── adapters/
│   │   ├── http/               # Fiber handlers, middleware, and response mapping
│   │   └── mysql/              # SQL repositories, row locks, and transactor
│   └── platform/               # Configuration, logging, and server lifecycle
├── migrations/                 # Reversible golang-migrate SQL migrations
├── tests/
│   ├── integration/            # Real-MySQL concurrency and rollback tests
│   └── e2e/                    # Black-box HTTP tests against an isolated stack
├── api/
│   └── openapi.yaml            # HTTP API contract
├── Dockerfile                  # Optimized multi-stage application image
├── compose.yaml                # API, MySQL, migration, and test services
└── Makefile                    # Database, migration, and test commands
```

Dependencies point inward: adapters depend on application ports and domain types, while the domain package has no HTTP or database dependency.

## Quick start

Requirements: Docker with Compose v2.

### 1. Configure the local environment

```bash
cp .env.example .env
```

The provided values are development-only defaults. Change them before using this stack outside a local environment.

### 2. Build and start the stack

```bash
docker compose up --build -d
```

Compose starts MySQL 8.4.11 LTS, waits until it is healthy, applies all migrations through the one-shot `migrate` service, and then starts the non-root API container built with Go 1.26.5.

### 3. Verify startup

```bash
docker compose ps -a
make migrate-version
curl -fsS http://localhost:8080/health/ready
```

Expected results:

- `mysql` is `healthy`.
- `migrate` exited successfully with code `0`.
- `api` is running and exposed on port `8080`.
- The migration version is `4`.
- Readiness returns `{"data":{"status":"ready"}}`.

### 4. Try the API

Continue with the [API walkthrough](#api-walkthrough) to create wallets and run top-up, payment, transfer, query, suspension, and reactivation operations.

### 5. Stop the stack

Keep the local database volume:

```bash
docker compose down
```

Reset the complete local environment, including application and integration-test data:

```bash
docker compose --profile test down -v
```

The reset command permanently deletes the local Compose database volumes.

### Troubleshooting

If readiness fails or a service does not start, inspect the service state and logs:

```bash
docker compose ps -a
docker compose logs --tail=100 mysql migrate api
```

## Configuration

`MYSQL_DATABASE`, `MYSQL_USER`, `MYSQL_PASSWORD`, `MYSQL_HOST`, and `MYSQL_PORT` configure the application database. The Go API constructs its driver DSN with `go-sql-driver/mysql`; Compose and Make construct the migration tool's URL from the same fields. `MYSQL_ROOT_PASSWORD` is used only by the application MySQL container.

Integration tests use an isolated `mysql-test` service under the Compose `test` profile. Its `MYSQL_TEST_DATABASE`, `MYSQL_TEST_USER`, `MYSQL_TEST_PASSWORD`, `MYSQL_TEST_ROOT_PASSWORD`, `MYSQL_TEST_HOST`, and `MYSQL_TEST_PORT` values are independent of the application database. The official MySQL image initializes both services, so no custom database-init script is required.

## Common commands

```bash
make db-up
make migrate-up
make migrate-version
make migrate-down
make db-down
make test
make test-race
make test-integration
make test-e2e
make test-all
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
  -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a01' \
  -d '{"owner_id":"user-1","currency":"USD"}'

curl -sS -X POST "$API/wallets" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a02' \
  -d '{"owner_id":"user-2","currency":"USD"}'

WALLET_1=<first-wallet-id>
WALLET_2=<second-wallet-id>
```

Top up, pay, and transfer:

```bash
curl -sS -X POST "$API/wallets/$WALLET_1/topup" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a03' \
  -d '{"amount":"1000.505"}'

curl -sS -X POST "$API/wallets/$WALLET_1/pay" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a04' \
  -d '{"amount":"200.10"}'

curl -sS -X POST "$API/wallets/transfer" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a05' \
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
  -H 'Content-Type: application/json' -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a06' -d '{}'
```

Unsuspend it to restore money operations without changing its balance or ledger:

```bash
curl -sS -X POST "$API/wallets/$WALLET_2/unsuspend" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: 6d64eb74-2d5e-4c7f-8c4f-5d84b18e3a07' -d '{}'
```

Authentication is outside this service's assignment scope. In production, suspend and unsuspend must be protected as privileged administrative operations based on the authenticated caller.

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

The Make target starts and waits for the profile-scoped `mysql-test` service, then resets only `MYSQL_TEST_DATABASE`. The suite proves concurrent overspending protection, one-effect duplicate delivery, opposing-transfer liveness and conservation, transaction rollback, idempotent wallet reactivation, and ledger reconciliation. Never point the test variables at a database containing valuable data.

Black-box API end-to-end suite:

```bash
make test-e2e
```

This target builds and starts an isolated `api-e2e -> mysql-e2e` stack on ports `8081` and `3308`, applies the real migrations, and drives the public API through `net/http`. It covers wallet creation, duplicate handling, exact and large-value money operations, payment, transfer, reads, ledger pagination, validation, idempotent replay/conflict, suspension, and reactivation. E2E MySQL uses container `tmpfs`; the target removes all E2E containers after success or failure and never touches development or integration data.

For manual E2E debugging:

```bash
make e2e-up
E2E_BASE_URL=http://127.0.0.1:8081 go test -tags=e2e ./tests/e2e -count=1
make e2e-down
```

## Assumptions

- `owner_id` is an opaque identifier from an upstream identity system; auth is outside this service.
- All currencies intentionally use two decimal places for this assignment, including IDR.
- Currency conversion, exchange rates, reversals, refunds, and holds are out of scope.
- Reads target the MySQL primary to provide read-after-write consistency.
- Operation records do not expire in this implementation.
