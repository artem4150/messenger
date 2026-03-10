#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
COMPOSE_PROJECT_NAME=${COMPOSE_PROJECT_NAME:-messenger}
DB_URL=${POSTGRES_DSN:-postgres://postgres:postgres@postgres:5432/messenger?sslmode=disable}
NETWORK="${COMPOSE_PROJECT_NAME}_default"

run_migrate() {
  local name=$1
  local path=$2
  local table="schema_migrations_${name}"
  docker run --rm --network "$NETWORK" \
    -v "$ROOT_DIR/$path:/migrations" \
    migrate/migrate -path /migrations -database "${DB_URL}&x-migrations-table=${table}" up
}

run_migrate "auth" "services/auth/migrations"
run_migrate "chat" "services/chat/migrations"
run_migrate "call" "services/call/migrations"
run_migrate "contacts" "services/contacts/migrations"
