include .envrc
MIGRATIONS_PATH = ./cmd/migrate/migrations
# Built with the current Go: a swag binary from an older Go cannot parse newer syntax.
SWAG = go run github.com/swaggo/swag/cmd/swag@v1.16.6

.PHONY: test
test:
	@go test -v ./...

.PHONY: migrate-create
migration:
	@migrate create -seq -ext sql -dir $(MIGRATIONS_PATH) $(filter-out $@,$(MAKECMDGOALS))

.PHONY: migrate-up
migrate-up:
	@migrate -path=$(MIGRATIONS_PATH) -database=$(DB_ADDR) up

.PHONY: migrate-down
migrate-down:
	@migrate -path=$(MIGRATIONS_PATH) -database=$(DB_ADDR) down $(filter-out $@,$(MAKECMDGOALS))

.PHONY: gen-docs
gen-docs:
	@$(SWAG) init -g cmd/api/main.go --parseDependency --parseInternal && $(SWAG) fmt

.PHONY: seed
seed: 
	@go run cmd/migrate/seed/main.go
