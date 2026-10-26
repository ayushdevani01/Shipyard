# Shipyard local ports

Single source of truth for ports used during local development.

Defaults below match `docker-compose.yml` host mappings and code fallbacks in
`src/cmd/shipyard-api/main.go`, `src/cmd/shipyard-daemon/main.go`, and related
`src/service/**` packages. Root `.env.example` mirrors the same values.

Start the backing stack with **Docker Compose V2**:

```bash
docker compose up -d
# or
make up
```

Stop it with `docker compose down` or `make down`.

---

## Application services (host processes)

| Service | Port | Protocol | Default bind / URL | Env var(s) |
|---------|------|----------|--------------------|------------|
| **API** | **8088** | HTTP | `http://127.0.0.1:8088` — health: `GET /health` | `SHIPYARD_API_ADDR` (default `127.0.0.1:8088`) |
| **Daemon gRPC** | **50051** | gRPC | `127.0.0.1:50051` | `SHIPYARD_DAEMON_GRPC` (daemon listen); `SHIPYARD_DAEMON_ADDR` (API → daemon client, default `127.0.0.1:50051`) |
| **Daemon hooks** | **9100** | HTTP | `http://127.0.0.1:9100/health` | `SHIPYARD_HOOKS_LISTEN` (daemon listen, preferred); `SHIPYARD_HOOKS_ADDR` (daemon listen fallback or API hooks URL, default `127.0.0.1:9100` / `http://127.0.0.1:9100`) |
| **Frontend** | **3100** | HTTP | `http://127.0.0.1:3100` | `next dev -p 3100` / `next start -p 3100` in `frontend/package.json`; API base: `NEXT_PUBLIC_API_URL` (default `http://127.0.0.1:8088`) |
| **Preview** | **3000** | HTTP | `http://127.0.0.1:3000` | `SHIPYARD_PREVIEW_URL` (daemon); `SHIPYARD_PREVIEW_BASE_URL` (API orchestrator, default `http://127.0.0.1:3000`). Docker deploy publishes container `:3000` to an ephemeral host port (`-p 0:3000`). |
| **OpenCode serve** | **4096** | HTTP | `http://127.0.0.1:4096` | `OPENCODE_SERVE_PORT` (default `4096`); optional attach via `OPENCODE_SERVE_URL` |

### Env var quick reference

| Variable | Set on | Default | Purpose |
|----------|--------|---------|---------|
| `SHIPYARD_API_ADDR` | `shipyard-api` | `127.0.0.1:8088` | API HTTP listen address |
| `SHIPYARD_DAEMON_GRPC` | `shipyard-daemon` | `127.0.0.1:50051` | Daemon gRPC listen address |
| `SHIPYARD_DAEMON_ADDR` | `shipyard-api` | `127.0.0.1:50051` | Host:port the API uses to dial the daemon |
| `SHIPYARD_HOOKS_LISTEN` | `shipyard-daemon` | — | Hooks HTTP listen address (checked first) |
| `SHIPYARD_HOOKS_ADDR` | `shipyard-daemon` or `shipyard-api` | `127.0.0.1:9100` (daemon) / `http://127.0.0.1:9100` (API) | Daemon hooks bind, or full URL the API uses for hooks |
| `SHIPYARD_PREVIEW_URL` | `shipyard-daemon` | _(unset)_ | Preview app URL injected into agent runs |
| `SHIPYARD_PREVIEW_BASE_URL` | `shipyard-api` | `http://127.0.0.1:3000` | Base URL for project preview links |
| `OPENCODE_SERVE_PORT` | `shipyard-daemon` / agent env | `4096` | Local `opencode serve` listen port |
| `OPENCODE_SERVE_URL` | `shipyard-daemon` / agent env | _(unset)_ | Attach to an existing serve (`opencode run --attach`) instead of starting one |
| `NEXT_PUBLIC_API_URL` | frontend | `http://127.0.0.1:8088` | Browser-facing API base URL |
| `NEXT_PUBLIC_AUTH_API_URL` | frontend | _(AuthService host; example `http://127.0.0.1:8090`)_ | AuthService base for browser PKCE (align with API `AUTH_API_URL`). **Not** Compose Caddy on `:8080`. |
| `NEXT_PUBLIC_AUTH_APP_ID` | frontend | `your_app_id` | AuthService publishable app id (align with `AUTH_APP_ID` / JWT `aud`) |
| `NEXT_PUBLIC_PREVIEW_ORIGINS` | frontend | `http://127.0.0.1:3000,http://localhost:3000` | Comma-separated postMessage allowlist for element picker from preview iframe |

Frontend dev server port is fixed in `frontend/package.json` scripts (`-p 3100`), not via an env var. Preview iframe trust: dashboard injects `?parentOrigin=` from `window.location.origin` (:3100); allowlist is `NEXT_PUBLIC_PREVIEW_ORIGINS` (:3000).

---

## Infrastructure (Docker Compose)

Defined in `docker-compose.yml`. Host ports match container ports unless noted.

| Service | Port(s) | Protocol | Host URL / bind | Env var(s) |
|---------|---------|----------|-----------------|------------|
| **Mongo** | **27017** | TCP | `127.0.0.1:27017` | `MONGO_URI` (default `mongodb://127.0.0.1:27017`); `MONGO_DB` (default `shipyard`) |
| **Redis** | **6379** | TCP | `127.0.0.1:6379` | `REDIS_URL` (default `redis://127.0.0.1:6379/0`) |
| **Postgres** | **5432** | TCP | `127.0.0.1:5432` | `POSTGRES_ADMIN_URL` (default `postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable`; not `DATABASE_URL`). Compose credentials: user/pass/db `shipyard`. |
| **MinIO** | **9000** / **9001** | HTTP | S3 API: `http://127.0.0.1:9000`; console: `http://127.0.0.1:9001` | Compose: `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD`. Host-run daemon sync: `MINIO_ENDPOINT=127.0.0.1:9000`, `MINIO_ACCESS_KEY` / `MINIO_SECRET_KEY` (or `MINIO_ROOT_*`), `MINIO_BUCKET` (default `shipyard-projects`), `MINIO_USE_SSL=0` |
| **Caddy** | **8080** / **8443** / **2019** | HTTP / HTTPS / Admin | HTTP: `http://127.0.0.1:8080`; HTTPS: `https://127.0.0.1:8443`; admin API: `http://127.0.0.1:2019` | LaunchPad edge + Admin API (`SHIPYARD_CADDY_ADMIN_URL`, default `http://127.0.0.1:2019`). **Does not** proxy AuthService — point `AUTH_API_URL` / `NEXT_PUBLIC_AUTH_API_URL` at the real AuthService host. |

Caddy maps host `8080→80`, `8443→443`, `2019→2019` inside the container (`deploy/caddy/Caddyfile` binds admin on `0.0.0.0:2019`).

---

## Typical local layout

```
Browser ──► Frontend :3100
              │
              └──► API :8088 ──► Daemon gRPC :50051
              │                    ├──► Hooks :9100
              │                    └──► OpenCode serve :4096 (agent)
              └──► Preview :3000 (project app)

API ──► Mongo :27017, Redis :6379, Postgres :5432
Caddy :8080 ──► LaunchPad deploy edge (compose); admin :2019
AuthService ──► external (AUTH_API_URL / NEXT_PUBLIC_AUTH_API_URL); not Compose Caddy
MinIO :9000 / :9001 ──► object storage (compose)
```

---

## Related docs

- Code defaults: `src/cmd/shipyard-api/main.go`, `src/cmd/shipyard-daemon/main.go`
- Env templates: `.env.example` (`SHIPYARD_DAEMON_GRPC` listen, `SHIPYARD_DAEMON_ADDR` dial), `frontend/.env.example`
- Stack bring-up: `Makefile` targets `up` / `down` / `build` (bins from `src/cmd`)
- Compose services: `docker-compose.yml` (infra only — daemon gRPC is a host process)
