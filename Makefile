.PHONY: proto tidy build test test-pg up down smoke

proto:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	protoc -I proto \
		--go_out=. --go_opt=module=github.com/ayushdevani01/shipyard \
		--go-grpc_out=. --go-grpc_opt=module=github.com/ayushdevani01/shipyard \
		proto/shipyard/v1/daemon.proto

tidy:
	go mod tidy

build:
	go build -o bin/shipyard-api.exe ./src/cmd/shipyard-api
	go build -o bin/shipyard-daemon.exe ./src/cmd/shipyard-daemon

test:
	go test ./src/...

# Integration tests against local Postgres (docker compose).
# Windows: scripts/test-pg.ps1; Unix: scripts/test-pg.sh (both wait for pg_isready).
POSTGRES_ADMIN_URL ?= postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable

ifeq ($(OS),Windows_NT)
test-pg:
	powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/test-pg.ps1
else
test-pg:
	POSTGRES_ADMIN_URL="$(POSTGRES_ADMIN_URL)" bash ./scripts/test-pg.sh
endif

# Start local stack (Docker Compose V2).
up:
	docker compose up -d

# Stop and remove local stack containers.
down:
	docker compose down

# Run end-to-end smoke checks (Windows-friendly PowerShell).
# Infra-only: make smoke
# Full stack: make smoke SMOKE_ARGS="-SkipCompose -Full"
SMOKE_ARGS ?=
smoke:
	powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke.ps1 $(SMOKE_ARGS)
