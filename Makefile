COMPOSE_FILE=deploy/docker-compose.yml
COMPOSE_PROJECT_NAME=messenger

.PHONY: lint test proto up down migrate

lint:
	@golangci-lint run ./...

test:
	@go test ./...

proto:
	@powershell -ExecutionPolicy Bypass -File ./scripts/proto.ps1 || bash ./scripts/proto.sh

up:
	@docker compose -p $(COMPOSE_PROJECT_NAME) -f $(COMPOSE_FILE) --env-file .env up -d --build

down:
	@docker compose -p $(COMPOSE_PROJECT_NAME) -f $(COMPOSE_FILE) --env-file .env down -v

migrate:
	@powershell -ExecutionPolicy Bypass -File ./scripts/migrate.ps1 || bash ./scripts/migrate.sh
