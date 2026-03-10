$ErrorActionPreference = "Stop"

$ROOT_DIR = (Get-Location).Path
$COMPOSE_PROJECT_NAME = if ($env:COMPOSE_PROJECT_NAME) { $env:COMPOSE_PROJECT_NAME } else { "messenger" }
$DB_URL = if ($env:POSTGRES_DSN) { $env:POSTGRES_DSN } else { "postgres://postgres:postgres@postgres:5432/messenger?sslmode=disable" }
$NETWORK = "${COMPOSE_PROJECT_NAME}_default"

function Run-Migrate {
    param(
        [string]$Name,
        [string]$Path
    )
    $Table = "schema_migrations_${Name}"
    $FullDir = Join-Path $ROOT_DIR $Path
    
    Write-Host "Running migrations for $Name..."
    & docker run --rm --network "$NETWORK" `
      -v "${FullDir}:/migrations" `
      migrate/migrate -path /migrations -database "${DB_URL}&x-migrations-table=${Table}" up
}

Run-Migrate -Name "auth" -Path "services/auth/migrations"
Run-Migrate -Name "chat" -Path "services/chat/migrations"
Run-Migrate -Name "call" -Path "services/call/migrations"
Run-Migrate -Name "contacts" -Path "services/contacts/migrations"
