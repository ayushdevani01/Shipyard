# Shipyard E2E Operator Checklist

Operator runbook: [Makefile](../../Makefile), env, ports, smoke.  
Refs: [feature-matrix.md](feature-matrix.md) · [ports.md](ports.md) · [smoke.md](smoke.md) · [README](../../README.md).

---

## 1. Preflight

- [ ] **Docker** Compose V2 (`docker compose version`)
- [ ] **Make** (Windows: `choco install make` / `scoop install make`)
- [ ] **Go** 1.22+ · **Node.js** + npm
- [ ] Copy root `.env.example` → `.env` and `frontend/.env.example` → `frontend/.env.local` — placeholders only; never commit secrets
- [ ] Frontend env uses `NEXT_PUBLIC_*` only (`API_URL` → :8088, `AUTH_*` → AuthService, `PREVIEW_ORIGINS` → :3000 allowlist). Control-plane uses `AUTH_API_URL` / `AUTH_APP_ID` (no `NEXT_PUBLIC_` prefix). See [ports.md](ports.md).
- [ ] Shell cwd = repo root

---

## 2. Bring up infra

```powershell
make up    # or: docker compose up -d
```

- [ ] Compose healthy: Mongo **27017**, Redis **6379**, Postgres **5432**, MinIO **9000**/ **9001**, Caddy **8080**/ **8443**/ admin **2019** ([ports.md](ports.md), [docker-compose.yml](../../docker-compose.yml))

---

## 3. Build & test

```powershell
make build && make test    # or: go test ./...
```

- [ ] `bin/shipyard-api.exe` and `bin/shipyard-daemon.exe` built; tests green
- [ ] *(Optional)* `make test-pg` with postgres container

---

## 4. Run processes

Separate terminals; ports per [ports.md](ports.md).

**Daemon** — gRPC **50051**, hooks **9100**

```powershell
$env:SHIPYARD_MOCK_AGENTS="1"; $env:SHIPYARD_DAEMON_GRPC="127.0.0.1:50051"
$env:SHIPYARD_PREVIEW_URL="http://127.0.0.1:3000"; $env:SHIPYARD_WORK_DIR="$PWD\workspace"
Copy-Item -Recurse -Force templates\nextjs-postgres workspace -EA SilentlyContinue
.\bin\shipyard-daemon.exe
```

- [ ] TCP **50051** · `GET http://127.0.0.1:9100/health` OK

**API** — **8088**

```powershell
$env:SHIPYARD_DEV_AUTH="1"; $env:SHIPYARD_MEMORY_STORE="1"
$env:SHIPYARD_DAEMON_ADDR="127.0.0.1:50051"; $env:SHIPYARD_HOOKS_ADDR="http://127.0.0.1:9100"
# Prod auth: AUTH_API_URL=<url>  AUTH_APP_ID=<your_app_id>
.\bin\shipyard-api.exe
```

- [ ] `GET http://127.0.0.1:8088/health` OK

**Dashboard** — **3100**

```powershell
cd frontend; npm install; npm run dev
# expects frontend/.env.local from .env.example (NEXT_PUBLIC_API_URL → :8088)
```

- [ ] http://127.0.0.1:3100 · paste token `dev` when `SHIPYARD_DEV_AUTH=1`; with real `NEXT_PUBLIC_AUTH_API_URL` + `NEXT_PUBLIC_AUTH_APP_ID`, “Sign in with AuthService” runs PKCE → `/auth/callback`
- [ ] Preview iframe gets `?parentOrigin=http://127.0.0.1:3100`; picker allowlist = `NEXT_PUBLIC_PREVIEW_ORIGINS` (:3000)

**Preview** *(optional)* — **3000**

```powershell
cd templates\nextjs-postgres; npm install; npm run dev
# template-only: NEXT_PUBLIC_PARENT_ORIGIN for non-iframe local tests (not dashboard env)
```

- [ ] http://127.0.0.1:3000 (dashboard iframe)

---

## 5. Smoke

[smoke.md](smoke.md) · [scripts/smoke.ps1](../../scripts/smoke.ps1)

**Infra-only** (default `make smoke`):

- [ ] Mongo/Redis/Postgres/MinIO TCP **PASS**; API :8088 warn-only if down

**Full** (§4 processes up):

```powershell
make smoke SMOKE_ARGS="-SkipCompose -Full"
# or: powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1 -SkipCompose -Full
```

- [ ] API + hooks `/health`, gRPC **50051** **PASS**
- [ ] With `SHIPYARD_DEV_AUTH=1`: `GET /v1/templates` Bearer `dev` **PASS**

---

## 6. Tear down

```powershell
make down    # or: docker compose down
```

- [ ] Compose stopped · daemon/API/frontend Ctrl+C

---

## 7. Definition of done

[feature-matrix.md](feature-matrix.md) · [README](../../README.md) capabilities:

- [ ] **Auth** — dev bypass (`dev`) or AuthService JWKS; optional browser PKCE when `NEXT_PUBLIC_AUTH_*` are real
- [ ] **Projects** — create, template, start session
- [ ] **Multi-agent** — prompt → OpenCode/Codex/Claude (mock or real)
- [ ] **Streaming** — WS logs/thinking + backpressure in UI
- [ ] **Preview** — iframe on **3000**
- [ ] **Element picker** — `shipyard:element_click` to agent
- [ ] **Postgres** — per-project DB+role + `DATABASE_URL`
- [ ] **Sync** — MinIO mirror when `SHIPYARD_SYNC=1`
- [ ] **Deploy** — Caddy `@id` route registered
- [ ] **GitHub** — push/checkpoint when App configured
- [ ] **Rate limits & secrets** — Redis `rl:` + AES-GCM at rest

Demo loop: sign in → create → start → prompt → stream → preview → deploy.
