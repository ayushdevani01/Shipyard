# Shipyard

AI-powered full-stack app generation, execution, and deployment.

Current local workflow: **shadcn workspace → real OpenCode → file edits → embedded Next.js preview**, with sign-in bypassed on loopback and only anonymous free models exposed. Start with [local OpenCode testing](docs/local-opencode.md). LaunchPad deployment integration remains deferred; older deployment/AuthService sections below describe legacy scaffolding, not the current dashboard workflow.

Implements the full product loop from `spec.md` with technical contracts from `docs/superpowers/research/2026-07-26-freshness-audit.md` §9.22. Local compute uses **FakeMicroVM** (no AWS account mutations).

## Capabilities

- GitHub OAuth (state + PKCE), HttpOnly sessions; explicit API-only dev auth
- Owner-scoped conversation event history in MongoDB with replay
- Multi-agent routing: OpenCode (`serve` preferred), Codex, Claude + circuit breakers
- gRPC daemon Session + MicroVM lifecycle hooks
- WS multiplex with backpressure (50/100ms, 5MB truncate)
- Element picker (`shipyard:element_click` via Locator)
- Per-project Postgres DB+role (shared server)
- Debounced sync → MinIO/S3 (credential files excluded)
- Embedded preview gateway (HTTP, streams, WebSockets); LaunchPad integration deferred
- GitHub App push via Git Database API + checkpoints
- Redis `rl:` rate limits; AES-256-GCM secrets (+ AwsKMS stub)

## Ports

| Service | Port | Notes |
|---------|------|-------|
| API (HTTP) | **8088** | `SHIPYARD_API_ADDR` |
| Daemon (gRPC) | **50051** | `SHIPYARD_DAEMON_GRPC` / `SHIPYARD_DAEMON_ADDR` |
| Daemon (hooks) | **9100** | `SHIPYARD_HOOKS_LISTEN` / `SHIPYARD_HOOKS_ADDR` |
| Dashboard | **3100** | Next.js dev server (`frontend/`) |
| Preview app | **3000** | Generated project template / dev preview |
| Preview gateway | **8089** | Separate browser origin; dynamic app ports locally |

Docker Compose infrastructure (via `make up` or `docker compose up -d`):

| Service | Port(s) |
|---------|---------|
| MongoDB | 27017 |
| Redis | 6379 |
| Postgres | 5432 |
| MinIO (API / console) | 9000 / 9001 |
| Caddy (HTTP / HTTPS / admin) | 8080 / 8443 / 2019 |

## Quick start

**Prerequisites:** Go 1.22+, Node.js, Docker with Compose V2 (`docker compose`, not `docker-compose`). On Windows, install GNU Make if needed: `choco install make` or `scoop install make`.

Copy root `.env.example` to `.env` and adjust values as needed — **never commit secrets**.

```powershell
# 1) Infra
make up
# or: docker compose up -d

# 2) Build & test
make build
# or: go build -o bin/shipyard-api.exe ./src/cmd/shipyard-api
#     go build -o bin/shipyard-daemon.exe ./src/cmd/shipyard-daemon
make test
# or: go test ./...

# 3) Daemon (new terminal) — gRPC :50051, hooks :9100
$env:SHIPYARD_MOCK_AGENTS="1"
$env:SHIPYARD_DAEMON_GRPC="127.0.0.1:50051"
$env:SHIPYARD_PREVIEW_URL="http://127.0.0.1:3000"
$env:SHIPYARD_WORK_DIR="$PWD\workspace"
Copy-Item -Recurse -Force templates\nextjs-postgres workspace -ErrorAction SilentlyContinue
.\bin\shipyard-daemon.exe

# 4) API (new terminal) — HTTP :8088
$env:SHIPYARD_DEV_AUTH="1"
$env:SHIPYARD_MEMORY_STORE="1"   # or use Mongo via compose without this
$env:SHIPYARD_DAEMON_ADDR="127.0.0.1:50051"
$env:SHIPYARD_HOOKS_ADDR="http://127.0.0.1:9100"
.\bin\shipyard-api.exe

# 5) Dashboard (new terminal) — :3100
cd frontend
Copy-Item .env.example .env.local -ErrorAction SilentlyContinue
npm install
npm run dev
```

Open http://127.0.0.1:3100 → token `dev` → create project → start → prompt.

Optional preview app on **:3000**: `cd templates\nextjs-postgres && npm i && npm run dev`.

## Postgres

Shared server via Compose (`postgres:16.14`, user/pass/db `shipyard`). On project create, Shipyard runs `CREATE DATABASE` + dedicated `ROLE` and stores the DSN on the project. On **Start**, that DSN is written as `DATABASE_URL` into `.shipyard/secrets.env` (and optionally posted via run-hook when under the 4096-byte limit).

Resource guards on each provisioned DB/role: `statement_timeout` (5s) and connection limits (10).

Integration tests (skip unless opted in):

```powershell
docker compose up -d postgres
make test-pg
# or Windows:
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/test-pg.ps1
# or:
$env:SHIPYARD_TEST_PG="1"
$env:POSTGRES_ADMIN_URL="postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable"
go test ./src/service/postgres/... -count=1 -timeout 120s
```

Admin DSN: set `POSTGRES_ADMIN_URL` (default compose DSN if unset). Do not use app `DATABASE_URL` as admin. Quick start’s `SHIPYARD_MEMORY_STORE=1` uses the in-memory provisioner — unset it for real Postgres. Without `SHIPYARD_TEST_PG=1`, Postgres integration tests skip.

## GitHub App

Shipyard integrates via a **GitHub App** (not an OAuth App). Create one under GitHub → Developer settings → GitHub Apps; grant **Contents: Read & write**. The **installation ID** comes from the app install (URL or `GET /app/installations`).

Set on the API process (Quick start step 4):

| Variable | Description |
|----------|-------------|
| `GITHUB_APP_ID` | Numeric App ID from GitHub App settings |
| `GITHUB_APP_PRIVATE_KEY_PEM` | Full RSA private key PEM (PKCS#1 or PKCS#8), or a path to a `.pem` file |
| `GITHUB_APP_PRIVATE_KEY_PATH` | Alternative: absolute path to the App private key PEM on the API host |
| `GITHUB_WEBHOOK_SECRET` | Shared secret for `X-Hub-Signature-256` HMAC verification on `POST /v1/github/webhook` |
| `SHIPYARD_GITHUB_AUTO_PUSH` | Optional. Set to `1` to enable ~10 minute batched checkpoint export to connected repos |

Without `GITHUB_APP_ID` and a private key (`GITHUB_APP_PRIVATE_KEY_PEM` or `GITHUB_APP_PRIVATE_KEY_PATH`), GitHub push is disabled. App credentials stay on the API process — the dashboard only collects installation ID, owner, and repo.

**Connect:** `POST /v1/projects/{id}/github/connect` with `{ "installationId", "owner", "repo" }` (optional `branch`) saves the repo for boundary export and auto-push.

**Push:** dashboard DeployBar or `POST /v1/projects/{id}/github/push` with `{ "installationId", "owner", "repo" }` (optional `branch`, `message`). Push also persists the connection. Uses the Git Database API with `X-GitHub-Api-Version: 2026-03-10`. Task-boundary export runs after successful agent turns when connected; with `SHIPYARD_GITHUB_AUTO_PUSH=1`, a 10-minute ticker also exports registered projects.

## Smoke

Infra-only (Compose TCP + checklist):

```powershell
make smoke
# or: powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1
```

Full stack (API `:8088`, hooks `:9100`, gRPC `:50051`) after daemon + API are up:

```powershell
make smoke SMOKE_ARGS="-SkipCompose -Full"
# or: powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1 -SkipCompose -Full
```

Details: [docs/superpowers/smoke.md](docs/superpowers/smoke.md).

## Auth

API (`src/cmd/shipyard-api`) verifies AuthService JWTs via JWKS (`src/service/auth`). Production: set `AUTH_API_URL` + `AUTH_APP_ID`. Local: `SHIPYARD_DEV_AUTH=1` (or omit Auth env so JWKS is unavailable) accepts Bearer `dev` / empty as `dev-user`.

Verification is **RS256-only** (JWKS keys filtered by `alg=RS256`). Expected `iss` is `AUTH_API_URL` (trailing slash stripped); expected `aud` is `AUTH_APP_ID`. Tenancy scopes by JWT `sub` / `aud` — there is **no `tenant_id` claim**.

### API (`shipyard-api`)

| Variable | Required | Description |
|----------|----------|-------------|
| `AUTH_API_URL` | Prod | AuthService base URL (external; **not** Compose Caddy `:8080`). Used as the JWT `iss` claim. JWKS is fetched from `{AUTH_API_URL}/api/v1/apps/{AUTH_APP_ID}/jwks` (keys cached ~15m). |
| `AUTH_APP_ID` | Prod | Publishable app id. Must match the JWT `aud` claim. |
| `SHIPYARD_DEV_AUTH` | Dev | Set to `1` to enable dev bypass: Bearer `dev` or missing token → `dev-user`. Also active when `AUTH_API_URL` / `AUTH_APP_ID` are unset (no JWKS URL). |

Example (production-shaped; point at a real AuthService host):

```powershell
$env:AUTH_API_URL="http://127.0.0.1:8090"   # AuthService base; must equal JWT iss (not Caddy :8080)
$env:AUTH_APP_ID="your_app_id"              # must equal JWT aud
# JWKS: http://127.0.0.1:8090/api/v1/apps/your_app_id/jwks
```

Local quick start (already in Quick start above):

```powershell
$env:SHIPYARD_DEV_AUTH="1"
```

### Frontend (`NEXT_PUBLIC_*`)

Dashboard on **:3100** (`frontend/package.json`). Copy `frontend/.env.example` → `frontend/.env.local`.

| Variable | Default | Description |
|----------|---------|-------------|
| `NEXT_PUBLIC_API_URL` | `http://127.0.0.1:8088` | API HTTP base for browser REST/WS. |
| `NEXT_PUBLIC_AUTH_API_URL` | `http://127.0.0.1:8090` | AuthService base for browser PKCE (`/oauth/authorize`, `/oauth/token`). Align with API `AUTH_API_URL` (not the same env name; not Caddy). |
| `NEXT_PUBLIC_AUTH_APP_ID` | `your_app_id` | Publishable app id (`client_id`); must match API `AUTH_APP_ID` / JWT `aud`. Placeholder keeps paste/dev-token login. |
| `NEXT_PUBLIC_PREVIEW_ORIGINS` | `:3000` localhost hosts | Comma-separated allowlist for preview iframe `postMessage` (element picker). Live preview URL origin is also accepted. |

**Preview / parentOrigin:** `PreviewFrame` appends `?parentOrigin=<dashboard origin>` (`window.location.origin`, typically `http://127.0.0.1:3100`) so the preview app can `postMessage` back. That is not a dashboard env var. Template-only `NEXT_PUBLIC_PARENT_ORIGIN` (in `templates/nextjs-postgres`) is a fallback when testing the preview app outside the iframe.

When auth vars are set to real (non-placeholder) values, the login UI runs AuthService **PKCE S256**: `startPKCELogin()` → `/oauth/authorize`, `/auth/callback` → `/oauth/token`. Dev/manual JWT paste remains available; with `SHIPYARD_DEV_AUTH=1`, token `dev` still works.

## Deploy

One-click deploy builds and routes a project via local Docker + Caddy. No AWS ECR.

| Mode | `SHIPYARD_DEPLOY_MODE` | Behavior |
|------|------------------------|----------|
| **fake** (default) | unset or `fake` | No Docker; suitable for local API without a daemon |
| **docker** | `docker` | Local Docker CLI `build` / `run` + Caddy Admin routes |

**Env (API process):**

| Variable | Default | Notes |
|----------|---------|-------|
| `SHIPYARD_DEPLOY_MODE` | `fake` | `fake` \| `docker` |
| `SHIPYARD_BASE_DOMAIN` | `shipyard.local` | Host suffix for public URLs |
| `SHIPYARD_CADDY_ADMIN_URL` | `http://127.0.0.1:2019` | Caddy Admin API |
| `SHIPYARD_CADDY_UPSTREAM_HOST` | `127.0.0.1` | Dial host for reverse_proxy; use `host.docker.internal` when Caddy runs in Compose |

**Prerequisites (docker mode):** `docker compose up` (Caddy + deps), Docker daemon for builds/runs.

**Flow:** `EnsureDockerfile` → `docker build -t shipyard/{projectId}:latest` → `docker run` (healthcheck) → Caddy Admin upsert (`DELETE /id/route-{projectId}` then `POST .../servers/srv0/routes` with `@id`).

**Public URL:** `http://{projectId}.{SHIPYARD_BASE_DOMAIN}` (Caddy HTTP on host **:8080**).

## Workspace sync

The daemon can mirror the workspace to durable storage so branch state and agent memory survive restarts. Sync is **off by default**; local compose uses **MinIO only** — it does not touch AWS S3 (see [Enable real AWS later](#enable-real-aws-later)).

Set `SHIPYARD_SYNC=1` on the daemon. On start it **restores** objects into `SHIPYARD_WORK_DIR`, then watches for changes (500ms debounce).

### Backend selection

| Mode | When | Store |
|------|------|-------|
| **Local mirror** | `SHIPYARD_SYNC=1`, no `MINIO_ENDPOINT` | Files under `SHIPYARD_SYNC_MIRROR` (default: `<work-dir>/.shipyard-mirror`) |
| **MinIO** | `SHIPYARD_SYNC=1` + `MINIO_ENDPOINT` set | S3-compatible API against compose MinIO |

**Local mirror:**

```powershell
$env:SHIPYARD_SYNC="1"
$env:SHIPYARD_WORK_DIR="$PWD\workspace"
# optional: $env:SHIPYARD_SYNC_MIRROR="$PWD\sync-mirror"
.\bin\shipyard-daemon.exe
```

**MinIO** (after `docker compose up -d`; bucket `shipyard-projects` from `minio-init`):

```powershell
$env:SHIPYARD_SYNC="1"
$env:MINIO_ENDPOINT="127.0.0.1:9000"   # host:port — not http://; console is :9001
$env:MINIO_BUCKET="shipyard-projects"
$env:MINIO_ACCESS_KEY="shipyard"       # compose MINIO_ROOT_USER
$env:MINIO_SECRET_KEY="shipyardsecret" # compose MINIO_ROOT_PASSWORD
$env:MINIO_USE_SSL="0"
# optional: $env:SHIPYARD_SYNC_PREFIX="projects/<id>"
.\bin\shipyard-daemon.exe
```

`MINIO_ACCESS_KEY`/`MINIO_SECRET_KEY` fall back to `MINIO_ROOT_USER`/`MINIO_ROOT_PASSWORD` when unset.

### What gets synced

- **Excluded:** `node_modules/`, `.next/`, `.cache/`
- **Always included:** `.git/`, `.claude/`, `.opencode/`, `.codex/` (agent memory)
- **Never synced:** `**/.credentials.json` and agent `auth.json` under `.claude` / `.opencode` / `.codex` / `.local/share/opencode` — secrets stay in the control-plane envelope + `/run` inject

## Docs

- Index: `docs/superpowers/README.md`
- Spec: `spec.md`
- Feature matrix: `docs/superpowers/feature-matrix.md`
- Ports: `docs/superpowers/ports.md`
- Smoke: `docs/superpowers/smoke.md`
- E2E checklist: `docs/superpowers/e2e-checklist.md`
- Design: `docs/superpowers/specs/2026-07-26-shipyard-full-design.md`
- Plan: `docs/superpowers/plans/2026-07-26-shipyard-full-implementation.md`
- Research SoT: `docs/superpowers/research/2026-07-26-freshness-audit.md` §9.22

## Enable real AWS later

Do not run mutating AWS CLI until allowed. Swap FakeMicroVM → real client; LocalKMS → AwsKMS; MinIO → S3; local Docker images → ECR. Hook paths, `runHookPayload` ≤4096, and JWE `X-aws-proxy-auth` already match the production contract. MicroVM swap points: `src/service/microvm/doc.go`.

## Source layout

Go code lives under `src/` (handler / repo / service). Frontend and templates stay at repo root.

```
src/
├── cmd/
│   ├── shipyard-api/       # API entrypoint
│   └── shipyard-daemon/    # sandbox daemon entrypoint
├── handler/                # http, grpc, hooks (transport only)
├── repo/                   # Mongo/memory persistence
└── service/                # business logic (auth, orch, deploy, daemon/*, …)
```

Module paths: `github.com/ayushdevani01/shipyard/src/{handler|repo|service}/...`. Full rules: `docs/superpowers/specs/2026-07-26-source-layout.md`.
