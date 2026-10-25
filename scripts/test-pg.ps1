# Run Postgres integration tests against docker-compose postgres.
# Usage: powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/test-pg.ps1
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

$AdminURL = if ($env:POSTGRES_ADMIN_URL) {
    $env:POSTGRES_ADMIN_URL
} else {
    "postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable"
}

Write-Host "Starting postgres..."
docker compose up -d postgres
if ($LASTEXITCODE -ne 0) {
    Write-Error "docker compose up -d postgres failed (exit $LASTEXITCODE)"
    exit $LASTEXITCODE
}

$deadline = (Get-Date).AddSeconds(60)
$ready = $false
Write-Host "Waiting for postgres to become ready (up to 60s)..."
while ((Get-Date) -lt $deadline) {
    docker compose exec -T postgres pg_isready -U shipyard -d shipyard 2>$null | Out-Null
    if ($LASTEXITCODE -eq 0) {
        $ready = $true
        break
    }
    Start-Sleep -Seconds 2
}

if (-not $ready) {
    Write-Error "postgres did not become ready within 60s"
    exit 1
}

Write-Host "Running postgres integration tests..."
$env:SHIPYARD_TEST_PG = "1"
$env:POSTGRES_ADMIN_URL = $AdminURL
go test ./src/service/postgres/... -count=1 -timeout 120s
exit $LASTEXITCODE
