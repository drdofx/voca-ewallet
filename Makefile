-include .env

COMPOSE := docker compose
MIGRATE := $(COMPOSE) run --rm migrate
MYSQL_DATABASE ?= wallet
MYSQL_USER ?= wallet
MYSQL_PASSWORD ?= wallet_dev_only
MYSQL_HOST ?= mysql
MYSQL_PORT ?= 3306
MYSQL_TEST_DATABASE ?= wallet_test
MYSQL_TEST_USER ?= wallet_test
MYSQL_TEST_PASSWORD ?= wallet_test_only
MYSQL_TEST_ROOT_PASSWORD ?= root_test_only
MYSQL_TEST_HOST ?= 127.0.0.1
MYSQL_TEST_PORT ?= 3307
E2E_BASE_URL ?= http://127.0.0.1:8081
MIGRATE_URL = mysql://$(MYSQL_USER):$(MYSQL_PASSWORD)@tcp($(MYSQL_HOST):$(MYSQL_PORT))/$(MYSQL_DATABASE)?multiStatements=true
export MYSQL_DATABASE MYSQL_USER MYSQL_PASSWORD MYSQL_HOST MYSQL_PORT
export MYSQL_TEST_DATABASE MYSQL_TEST_USER MYSQL_TEST_PASSWORD MYSQL_TEST_ROOT_PASSWORD
export MYSQL_TEST_HOST MYSQL_TEST_PORT

.PHONY: db-up db-down migrate-up migrate-down migrate-version e2e-up e2e-down test test-race test-integration test-e2e test-all

db-up:
	$(COMPOSE) up -d mysql

db-down:
	$(COMPOSE) --profile test down

migrate-up:
	$(MIGRATE) -path=/migrations -database="$(MIGRATE_URL)" up

migrate-down:
	$(MIGRATE) -path=/migrations -database="$(MIGRATE_URL)" down 1

migrate-version:
	$(MIGRATE) -path=/migrations -database="$(MIGRATE_URL)" version

test:
	go test ./...

test-race:
	go test -race ./...

test-integration:
	$(COMPOSE) --profile test up -d --wait mysql-test
	go test -tags=integration ./... -count=1

e2e-up: e2e-down
	$(COMPOSE) --profile e2e up -d --build mysql-e2e migrate-e2e api-e2e

e2e-down:
	$(COMPOSE) --profile e2e rm -sf api-e2e migrate-e2e mysql-e2e

test-e2e:
	@set -eu; \
	cleanup() { $(COMPOSE) --profile e2e rm -sf api-e2e migrate-e2e mysql-e2e >/dev/null 2>&1 || true; }; \
	trap cleanup EXIT INT TERM; \
	cleanup; \
	$(COMPOSE) --profile e2e up -d --build mysql-e2e migrate-e2e api-e2e; \
	E2E_BASE_URL="$(E2E_BASE_URL)" go test -tags=e2e ./tests/e2e -count=1

test-all: test-race test-integration test-e2e
