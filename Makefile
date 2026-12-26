APP_NAME := go-template
BIN_DIR := bin

.PHONY: help run build test test-cover lint tidy migrate-up migrate-down migrate-reset docker-up docker-down

help: ## Show available make targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-18s\033[0m %s\n", $$1, $$2}'

run: ## Run the API server locally
	go run ./cmd/api -config=configs/config.yaml

build: ## Build API and migration binaries
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN_DIR)/api ./cmd/api
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN_DIR)/migrate ./cmd/migrate

test: ## Run all unit tests with race detector
	go test -race -count=1 -v ./...

test-cover: ## Run tests and generate coverage report
	go test -race -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

tidy: ## Tidy and verify Go module dependencies
	go mod tidy && go mod verify

migrate-up: ## Run all up database migrations
	go run ./cmd/migrate -config=configs/config.yaml -direction=up

migrate-down: ## Rollback the last database migration
	go run ./cmd/migrate -config=configs/config.yaml -direction=down

migrate-reset: ## Rollback all database migrations
	go run ./cmd/migrate -config=configs/config.yaml -direction=reset

docker-up: ## Start PostgreSQL, Redis, and Kafka via Docker Compose
	docker compose up -d

docker-down: ## Stop Docker Compose services
	docker compose down
