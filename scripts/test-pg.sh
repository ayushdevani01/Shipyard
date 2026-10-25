#!/usr/bin/env bash
# Run Postgres integration tests against docker-compose postgres.
# Usage: ./scripts/test-pg.sh
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

ADMIN_URL="${POSTGRES_ADMIN_URL:-postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable}"

echo "Starting postgres..."
docker compose up -d postgres

echo "Waiting for postgres to become ready (up to 60s)..."
ready=0
deadline=$((SECONDS + 60))
while (( SECONDS < deadline )); do
  if docker compose exec -T postgres pg_isready -U shipyard -d shipyard >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 2
done

if (( ready != 1 )); then
  echo "postgres did not become ready within 60s" >&2
  exit 1
fi

echo "Running postgres integration tests..."
export SHIPYARD_TEST_PG=1
export POSTGRES_ADMIN_URL="$ADMIN_URL"
exec go test ./src/service/postgres/... -count=1 -timeout 120s
