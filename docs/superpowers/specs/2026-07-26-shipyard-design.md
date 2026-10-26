# Shipyard MVP Design

> **MVP only.** One demo loop. Reuse existing repos. Fake MicroVM locally; no live AWS mutations unless you explicitly allow. No git unless you ask.  
> Technical facts still come from `docs/superpowers/research/2026-07-26-freshness-audit.md` §9.22 when we touch MicroVMs/CLIs.

**Date:** 2026-07-26

---

## 1. Demo loop (only this)

1. Sign in (AuthService JWT — validate RS256 via JWKS; tenancy = `aud` app id, **not** a `tenant_id` claim).  
2. Create project → start sandbox (FakeMicroVM locally).  
3. Chat prompt → OpenCode inside sandbox via **gRPC daemon**.  
4. Stream logs to UI over **one WebSocket**.  
5. Live preview iframe.  
6. (Optional later) Deploy via **LaunchPad HTTP API** (static S3 host) — not a new Docker/ECR stack inside Shipyard.

**Out of MVP:** multi-provider agents, element picker, GitHub push, Redis rate limits, KMS/CSFLE, Caddy rewrite, one-Postgres-per-container, checkpoints, VPC egress.

---

## 2. Reuse (D:\Projects)

| Repo | Use |
|---|---|
| `AuthService` | Login + JWKS at `{AUTH_API_URL}/api/v1/apps/{app_id}/jwks`. Verify RS256 + `iss` + `aud` (= publishable app id). Claims: `sub`, `email`, … — **no `tenant_id`**; scope projects by `sub`/`aud`. |
| `LaunchPad` | **HTTP API only** (Node/TS — no Go lib). Today = GitHub → build → S3 → `*.launch-pad.dev`. MVP later: after GitHub push, `POST /projects` or redeploy with LaunchPad JWT; return subdomain URL. **Do not** rebuild ECS/S3/Caddy/logs inside Shipyard. Design’s Docker/ECR/Caddy-Admin path is **not** what LaunchPad is today — keep that out of MVP. |
| `gRPC` | Tiny Go unary sample — use as proto→protoc→`:50051` wiring reference only |
| `opencode-lmarena` | OpenCode monorepo — **invoke** `opencode serve` / session HTTP from the daemon; don’t fork into Shipyard |
| `shipyard-docs` | Research mirror only; MVP design/audit override older report choices |
| `Claude-proxy` / `CP` | Not reusable for MVP (docs-only / competitive programming) |

Shipyard owns only: **control plane + daemon + thin dashboard + one template**.

---

## 3. Architecture (minimal)

```
Browser (Next.js)
   │ JWT + WebSocket logs/chat
   ▼
Go API (control-plane)
   │ Mongo (projects, sessions, encrypted API key)
   │ gRPC → sandbox
   ▼
Sandbox (= FakeMicroVM locally / Lambda MicroVM later)
   Agent daemon (gRPC) → OpenCode only
   Next preview :3000
   Debounced file sync → S3 (or local disk in fake mode)
```

Postgres for *user apps*: **one shared Postgres**, `CREATE DATABASE` per project.  
Secrets: **local AES envelope in Mongo** for MVP (swap to KMS later).  
Agent: **OpenCode only** (`serve` + session HTTP inside VM).

---

## 4. Repo layout (MVP)

```
Shipyard/
├── proto/daemon.proto
├── control-plane/     # Go API + WS + FakeMicroVM
├── daemon/            # hooks + gRPC + OpenCode runner + sync
├── frontend/          # chat + preview
├── templates/nextjs-postgres/
└── docker-compose.yml # mongo + postgres (+ redis only if LaunchPad already needs it — skip for MVP)
```

---

## 5. Hard constraints (when real MicroVM is enabled)

- Hooks: `/aws/lambda-microvms/runtime/v1/{run,resume,suspend,terminate}`
- `runHookPayload` ≤ 4096; refs only  
- JWE `X-aws-proxy-auth` on every MicroVM call  
- gRPC CP↔daemon; WS CP↔browser  
- Next template ≥16.2.11 when scaffolded  

Until then: **FakeMicroVM** only.

---

## 6. Success = MVP done

You can demo: login → create project → “build a todo app” → see agent logs + preview URL. Nothing else required.
