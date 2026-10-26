# Shipyard Full-Product Design (V1)

> **Authority:** Product intent from `spec.md`; technical mechanics from `docs/superpowers/research/2026-07-26-freshness-audit.md` §9.22 when they conflict.  
> **Compute:** FakeMicroVM locally (no AWS account mutations). Same `microvm.Client` interface swaps to real Lambda MicroVMs later.  
> **Date:** 2026-07-26  
> **Scope:** Every user-visible capability in `spec.md` Core User Flow + 10 platform components. No “thin MVP” feature cuts.

---

## 1. Success criteria

End-to-end demo (local):

1. Sign in (AuthService JWT / `SHIPYARD_DEV_AUTH`)
2. Create project + pick template
3. Chat prompt → multi-agent router → OpenCode/Codex/Claude inside sandbox via gRPC daemon
4. Stream `agent_thinking` | `build_log` | `app_stdout` with backpressure
5. Instant preview URL in iframe
6. Element picker (`shipyard:element_click`) feeds agent context
7. Per-project isolated Postgres (shared server, dedicated DB+role)
8. Debounced file sync to MinIO/S3 (excludes credentials; includes `.git` + agent memory dirs)
9. One-click Deploy → local Docker image + Caddy Admin `@id` route → production-like subdomain
10. Optional GitHub App install + manual Push via Git Database API (checkpointed)
11. Redis `rl:` rate limits; secrets AES-256-GCM (+ local KMS envelope interface)

---

## 2. Architecture

```
Browser (Next.js dashboard)
  │ REST + WS JSON multiplex
  ▼
Go Control Plane
  │ Mongo (projects, sessions, checkpoints, encrypted secrets)
  │ Redis (rl: rate limits only)
  │ Postgres provisioner (CREATE DATABASE + role)
  │ MicroVM Client (Fake → AWS later)
  │ Deployer (Docker + Caddy Admin @id)
  │ GitHub App client
  │ gRPC (+ fake/real JWE headers) ──► Sandbox
  ▼
Sandbox (= FakeMicroVM process group locally)
  Agent Daemon :50051 (gRPC Session)
  Lifecycle hooks :9000 (/aws/lambda-microvms/runtime/v1/{run,resume,suspend,terminate})
  OpenCode :4096 / Codex / Claude CLIs
  Sync daemon (fsnotify, 500ms debounce → MinIO)
  Next app :3000 (+ Locator loader)
```

---

## 3. Spec → implementation mapping (preserve capability)

| Spec capability | V1 implementation |
|---|---|
| AuthService PKCE + JWKS | Real AuthService; CP JWKS verify RS256; cache keys |
| `tenant_id` claim | **Equivalent:** scope by `sub` + `aud` (AuthService has no `tenant_id`) |
| Lambda MicroVM | FakeMicroVM + identical hooks/JWE/gRPC contracts |
| One Postgres container/project | **Equivalent:** shared Postgres + `CREATE DATABASE` + dedicated role/password/DSN per project |
| Multi-agent routing | Supervisor routes to OpenCode / Codex / Claude with locked CLIs |
| Circuit breakers + fallbacks | Per-provider breaker; fallback model/provider chain |
| PGID zombie kill | Daemon process groups |
| AES-GCM + KMS envelope | Local DEK + `KMS` interface (noop/local); prod swaps to AWS KMS |
| Device-code Pro auth | **Equivalent:** `claude setup-token` → store → inject `CLAUDE_CODE_OAUTH_TOKEN` |
| S3 debounce sync | Sync daemon → MinIO locally / S3 when allowed |
| WS backpressure | 50 lines/100ms, 5MB hard cap, `output_truncated` |
| Custom SWC picker | **Equivalent:** `@locator/webpack-loader` → `shipyard:element_click` |
| ECR + Redis Caddy routes | **Equivalent:** local Docker images + Caddy Admin `@id`; Redis only `rl:` |
| GitHub App + 10-min batch | GitHub App + DB checkpoints + Push (manual + boundary); timer optional |
| Instant preview | FakeMicroVM returns preview URL immediately on Run |

---

## 4. Repo layout

```
Shipyard/
├── proto/shipyard/v1/daemon.proto
├── gen/
├── control-plane/          # API, orch, auth, store, microvm, deploy, github, ratelimit, postgres
├── daemon/                 # grpc, hooks, agents, proc, sync
├── frontend/               # dashboard: auth, projects, chat, logs, preview, picker, deploy, settings
├── templates/nextjs-postgres/
├── deploy/caddy/           # Caddyfile with admin API enabled
├── docker-compose.yml      # mongo, redis, postgres, minio, caddy
├── Makefile
└── docs/superpowers/...
```

---

## 5. Hard constraints

- No AWS account-mutating CLI/API until explicitly allowed
- No git commits unless user asks
- Hooks paths and `runHookPayload` ≤4096 as §9.22
- Every MicroVM call carries `X-aws-proxy-auth` (fake JWE locally)
- Credential files never S3-synced

---

## 6. Verification policy

For every subsystem: implement with TDD → run tests → dispatch **three independent verifier agents** → fix until all APPROVE → next subsystem. Final E2E smoke before human review.
