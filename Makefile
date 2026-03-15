.PHONY: build run dev test test-integration migrate-up migrate-down migrate-create docker-up docker-down lint seed

# Variables
APP_NAME=shelfer-api
DB_DSN=postgres://shelfer:shelfer_secret@localhost:5432/shelfer_db?sslmode=disable

build:
	go build -o bin/$(APP_NAME) ./cmd/api

run: build
	./bin/$(APP_NAME)

dev:
	go run ./cmd/api

test:
	go test ./... -v -race

test-integration:
	TESTCONTAINERS_RYUK_DISABLED=true go test -tags=integration -v -count=1 -timeout=300s ./internal/service/ ./internal/http/

lint:
	golangci-lint run

# Database migrations (requires golang-migrate CLI)
migrate-up:
	migrate -path migrations -database "$(DB_DSN)" up

migrate-down:
	migrate -path migrations -database "$(DB_DSN)" down 1

migrate-create:
	@read -p "Migration name: " name; \
	migrate create -ext sql -dir migrations -seq $$name

# Docker
docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-build:
	docker compose build

# Seed demo data
seed:
	go run ./cmd/seed

# Full local setup: start DB, run migrations, seed demo data
setup: docker-up
	@echo "Waiting for database..."
	@sleep 3
	$(MAKE) migrate-up
	$(MAKE) seed
	@echo "Setup complete. Run 'make dev' to start the API."
