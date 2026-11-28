MIGRATIONS_DIR ?= ./database/migrations
GOOSE_DRIVER ?= postgres
GOOSE_VERSION ?= v3.29.0
GOOSE_CMD ?= go run github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)

DOTENV_DATABASE_URL := $(shell awk -F= '$$1 == "DATABASE_URL" { print substr($$0, index($$0, "=") + 1) }' .env 2>/dev/null)
GOOSE_DBSTRING ?= $(or $(DATABASE_URL),$(DOTENV_DATABASE_URL))

.PHONY: setup test format fmt lint ci coverage migrate-up migrate-down migrate-status migrate-create migrate-validate

setup:
	go mod download
	go get --tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
	go get --tool mvdan.cc/gofumpt@v0.12.0
	go get --tool golang.org/x/tools/cmd/goimports@latest
	go get --tool gotest.tools/gotestsum@v1.13.0
	go get --tool github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)

test:
	go tool gotestsum --format testname -- ./...

format:
	go tool gofumpt -w .
	go tool goimports -w .

fmt: format

lint:
	go tool golangci-lint run ./...

ci: format lint test

coverage:
	go test ./... -coverprofile=coverage.out -covermode=atomic -count=1
	go tool cover -func=coverage.out | tail -n 1

migrate-up:
	$(GOOSE_CMD) -allow-missing -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" up

migrate-down:
	$(GOOSE_CMD) -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" down

migrate-status:
	$(GOOSE_CMD) -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" status

migrate-validate:
	$(GOOSE_CMD) -dir $(MIGRATIONS_DIR) validate

migrate-create:
	@if [ -z "$(name)" ]; then echo "Usage: make migrate-create name=add_table"; exit 1; fi
	$(GOOSE_CMD) -dir $(MIGRATIONS_DIR) create $(name) sql
