# Shipyard Feature Matrix

Shipyard implements the full product loop from `spec.md` against local infrastructure (Docker Compose). **Local compute uses FakeMicroVM** — an in-process `microvm.Client` that mirrors AWS Lambda MicroVM lifecycle, JWE auth tokens, and hook contracts without mutating an AWS account. Swap to real MicroVMs, AWS KMS, S3, and ECR when explicitly allowed.

| Feature | Area | Status | Notes |
|---|---|---|---|
| AuthService JWKS (RS256, cached) | Auth | Done | `AUTH_API_URL` + `AUTH_APP_ID` → JWKS verify; middleware + WS `?token=` |
| `SHIPYARD_DEV_AUTH=1` dev bypass | Auth | Done | Accepts Bearer `dev`; skips JWKS fetch |
| AuthService OAuth PKCE redirect | Auth | Done | Browser PKCE S256 (`startPKCELogin` → `/oauth/authorize`) + `/auth/callback` code exchange (`/oauth/token`); requires real `NEXT_PUBLIC_AUTH_*` (placeholder keeps paste/`dev` local path) |
| Multi-agent routing (OpenCode, Codex, Claude) | Agents | Done | Daemon registry + orchestrator `runPromptWithRouter`; mock via `SHIPYARD_MOCK_AGENTS=1` |
| Circuit breakers + provider fallback | Agents | Done | Per-provider breaker in `src/service/agents` |
| gRPC daemon Session (`:50051`) | Daemon | Done | Bidi `AgentDaemon.Session`; prompt, abort, stream events |
| Lifecycle hooks HTTP (`:9100`) | Daemon | Done | AWS paths `/aws/lambda-microvms/runtime/v1/{run,resume,suspend,terminate}`; `runHookPayload` ≤4096 |
| WS multiplex + backpressure | Control plane | Done | JSON events; ≤50 lines / 100ms; 5MB cap → `output_truncated` |
| Element picker (`shipyard:element_click`) | Frontend / template | Done | `@locator/webpack-loader` + bridge; dashboard `ElementPickerBanner` |
| Per-project Postgres (DB + role) | Data | Done | Shared Postgres server; `CREATE DATABASE` + dedicated role/DSN per project |
| Debounced sync → MinIO/S3 | Daemon | Done | fsnotify + 500ms debounce + credential excludes; `S3Store` + `StoreFromEnv` (`MINIO_ENDPOINT`); default local mirror when unset |
| One-click deploy (Docker + Caddy `@id`) | Deploy | Done | Fake default + docker mode; Caddy DELETE+POST `@id`; POST/GET/DELETE deploy API; `--restart on-failure`; `--env-file` from workspace `.env`; optional ECR tag + opt-in push after GetAuthorizationToken; configurable app port/health path |
| GitHub App push (Git Database API) | Integrations | Done | JWT+install token, Git DB checkpoint (+ Contents bootstrap), optional 10m auto-push, Connect/Push UI (needs `GITHUB_APP_*` for live push) |
| Redis rate limits (`rl:{sub}:{route}`) | Control plane | Done | Middleware on API; memory fallback when `SHIPYARD_MEMORY_STORE=1` |
| AES-256-GCM secrets envelope | Secrets | Done | Mongo global profile; local DEK via `LocalKMS` / env |
| AwsKMS | Secrets | Done | Real KMS HTTP+SigV4 (`NewAwsKMSFromEnv`) when `SHIPYARD_AWS_KMS_KEY_ID` + AWS creds; else LocalKMS |
| FakeMicroVM local compute | Compute | Done (default) | Run/Suspend/Resume/Terminate + fake JWE; `SHIPYARD_MICROVM_BACKEND=fake` |
| AWS Lambda MicroVM client | Compute | Done | SigV4 + HTTP API 2025-09-09 (Run/Get/Suspend/Resume/DELETE Terminate) + Create/Get/Delete image; TLS dial for HTTPS endpoints; default Fake |
| Frontend dashboard (`:3100`) | Frontend | Done | Login, projects, chat, logs, preview iframe, settings, deploy, GitHub actions |
| Preview Next.js template (`:3000`) | Template | Done | Next ≥16.2, Drizzle, Locator, `element-click-bridge` |
| Makefile `up` / `down` / `smoke` | DevOps | Done | Compose stack; `scripts/smoke.ps1` (infra-only default, `-Full` for API/hooks/gRPC) |
| E2E smoke script | DevOps | Done | Probes mongo, redis, postgres, minio; optional API `/health`, hooks, gRPC |

**Sources:** `README.md`, `spec.md`, `docs/superpowers/specs/2026-07-26-shipyard-full-design.md`, `docs/superpowers/research/2026-07-26-freshness-audit.md`, and code under `src/`, `frontend/`, `templates/`.
