.PHONY: migrate migrate-status migrate-create

MIGRATIONS_DIR ?= ./database/migrations
GOOSE_DRIVER ?= postgres

migrate:
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" up

migrate-status:
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" status

migrate-create:
	go tool goose -dir $(MIGRATIONS_DIR) $(GOOSE_DRIVER) "$(GOOSE_DBSTRING)" create $(name) sql
