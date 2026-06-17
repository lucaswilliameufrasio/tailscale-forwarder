MIGRATIONS_DIR ?= ./database/migrations
GOOSE_DRIVER ?= postgres

.PHONY: setup test format fmt lint migrate migrate-status migrate-create

setup:
	go mod download
	go get --tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.4.0
	go get --tool mvdan.cc/gofumpt@v0.9.2
	go get --tool golang.org/x/tools/cmd/goimports@latest
	go get --tool gotest.tools/gotestsum@v1.13.0
	go get --tool github.com/pressly/goose/v3/cmd/goose@latest

test:
	go tool gotestsum --format testname -- ./...

format:
	go tool gofumpt -w .
	go tool goimports -w .

fmt: format

lint:
	go tool golangci-lint run ./...

migrate:
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" up

migrate-status:
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" status

migrate-create:
	@if [ -z "$(name)" ]; then echo "Usage: make migrate-create name=add_table"; exit 1; fi
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" create $(name) sql
