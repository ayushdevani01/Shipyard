# Smoke / E2E on Windows

How to run Shipyard’s local smoke checks on Windows. For the full port map, see [ports.md](ports.md). For what each check covers vs product scope, see [feature-matrix.md](feature-matrix.md).

---

## Prerequisites

Install and verify before you start:

| Tool | Purpose |
|------|---------|
| **Docker Desktop** | Compose V2 (`docker compose`) for Mongo, Redis, Postgres, MinIO, Caddy |
| **Go** | Build `shipyard-api` and `shipyard-daemon` |
| **Node.js** | Dashboard (`frontend`) and optional preview app |
| **GNU Make** | `make build`, `make up`, `make smoke` — install via `choco install make` or `scoop install make` |
| **PowerShell** | Run smoke script and stack env vars (Windows PowerShell 5.1+ or pwsh) |

From repo root: `docker compose version`, `go version`, `node --version`, `make --version`.

---

## Compose and Makefile shortcuts

Docker Compose V2 (note the space, not hyphen):

```powershell
docker compose up -d    # start infra
docker compose down     # stop and remove containers
```

Makefile wrappers (same repo root):

```powershell
make up      # docker compose up -d
make down    # docker compose down
make build   # go build -o bin/*.exe ./src/cmd/shipyard-{api,daemon}
make smoke   # runs scripts/smoke.ps1 (infra-only by default)
```

---

## Bring up the stack

### 1. Environment file

Copy placeholders only — no real secrets required for local smoke:

```powershell
Copy-Item .env.example .env
Copy-Item frontend\.env.example frontend\.env.local
```

Root `.env.example` covers API/daemon/compose placeholders (ports **8088 / 50051 / 9100 / 3000**). Frontend defaults point at `127.0.0.1:8088`; dashboard listens on **:3100**. With `SHIPYARD_DEV_AUTH=1`, sign in with token `dev` (see [Troubleshooting](#troubleshooting)).

### 2. Infra

```powershell
make up
# or: docker compose up -d
```

### 3. Build binaries

Canonical packages live under `src/cmd/` (not legacy `control-plane/cmd` or `daemon/cmd`):

```powershell
make build
# or without Make:
go build -o bin\shipyard-api.exe .\src\cmd\shipyard-api
go build -o bin\shipyard-daemon.exe .\src\cmd\shipyard-daemon
```

### 4. Start processes (three terminals)

**Daemon** (gRPC `:50051`, hooks `:9100`):

```powershell
$env:SHIPYARD_MOCK_AGENTS = "1"
$env:SHIPYARD_DAEMON_GRPC = "127.0.0.1:50051"
$env:SHIPYARD_PREVIEW_URL = "http://127.0.0.1:3000"
$env:SHIPYARD_WORK_DIR = "$PWD\workspace"
Copy-Item -Recurse -Force templates\nextjs-postgres workspace -ErrorAction SilentlyContinue
.\bin\shipyard-daemon.exe
```

**API** (`:8088`):

```powershell
$env:SHIPYARD_DEV_AUTH = "1"
$env:SHIPYARD_MEMORY_STORE = "1"
$env:SHIPYARD_DAEMON_ADDR = "127.0.0.1:50051"
$env:SHIPYARD_HOOKS_ADDR = "http://127.0.0.1:9100"
.\bin\shipyard-api.exe
```

**Dashboard** (`:3100`):

```powershell
cd frontend
npm install
npm run dev
```

Optional **preview app** (`:3000`): `cd templates\nextjs-postgres && npm i && npm run dev`.

---

## Run smoke

From repo root:

```powershell
make smoke
```

Or invoke the script directly:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1
```

### Flags

| Flag | Effect |
|------|--------|
| *(none)* | **Infra-only** — runs `docker compose up -d`, checks compose TCP ports, optionally warns if API is down, prints manual startup checklist |
| `-SkipCompose` | Skip `docker compose up -d` (infra already running) |
| `-Full` | Require API, daemon hooks, and gRPC in addition to compose services |

Typical full pass after all processes are up:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1 -SkipCompose -Full
```

With `-Full` and `SHIPYARD_DEV_AUTH=1`, the script also probes `GET /v1/templates` with Bearer `dev` (or `$env:SHIPYARD_DEV_TOKEN` if set).

---

## Expected health checks

| Endpoint / port | Service | Meaning |
|-----------------|---------|---------|
| `http://127.0.0.1:8088/health` | **shipyard-api** | Control-plane HTTP up; auth middleware skips `/health` |
| `http://127.0.0.1:9100/health` | **Daemon hooks** | Lifecycle HTTP server (MicroVM hooks) |
| **TCP `:50051`** | **Daemon gRPC** | Session / agent orchestration (not HTTP — smoke only checks the port is open) |
| **`:3100`** | **Dashboard** | Next.js dev UI (`npm run dev -p 3100`); not probed by default smoke script |
| **`:3000`** | **Preview app** | Generated Next.js preview iframe target; optional for smoke |

Infra-only mode also requires TCP on `:27017` (Mongo), `:6379` (Redis), `:5432` (Postgres), `:9000` (MinIO).

---

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `bind: address already in use` on 8088 / 9100 / 50051 / 3100 / 3000 | Another process on that port | `netstat -ano \| findstr :8088` (swap port), stop the conflicting app, or change listen env vars — see [ports.md](ports.md) |
| Smoke fails Mongo/Redis/Postgres/MinIO | Compose not running | `docker compose ps`; run `make up` or drop `-SkipCompose` |
| API health fails in `-Full` | `shipyard-api.exe` not started or wrong addr | Start API with env vars above; default is `127.0.0.1:8088` |
| Hooks / gRPC fail in `-Full` | Daemon not running | Start `.\bin\shipyard-daemon.exe` first |
| Dashboard login / API 401 | Dev auth off | Set `$env:SHIPYARD_DEV_AUTH = "1"` on the **API** process; sign in with token `dev` |
| `make: command not found` | Make not installed | `choco install make` or `scoop install make` |
| `docker compose` fails | Docker Desktop stopped | Start Docker Desktop; retry `make up` |

---

## Related docs

- [ports.md](ports.md) — full local port map
- [feature-matrix.md](feature-matrix.md) — smoke vs MVP vs full product coverage
- [e2e-checklist.md](e2e-checklist.md) — operator checklist
- [README.md](../../README.md) — quick start and capabilities
