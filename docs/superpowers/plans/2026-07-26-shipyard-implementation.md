# Shipyard MVP Implementation Plan

> **For agentic workers:** Use subagent-driven-development or execute in-session.  
> **SoT:** `docs/superpowers/specs/2026-07-26-shipyard-design.md` (MVP).  
> **Rules:** No AWS account-mutating calls. No git unless user asks. Keep it small.

**Goal:** Chat → OpenCode in sandbox → streamed logs + live preview. Reuse AuthService + (later) LaunchPad.

**Architecture:** One Go control plane, one Go daemon (gRPC), one Next dashboard, one Next template. FakeMicroVM for local.

**Tech Stack:** Go, gRPC, Next.js ≥16.2.11, MongoDB, Postgres (shared), OpenCode.

---

## Do NOT build in MVP

- Codex / Claude providers  
- Element picker / Locator  
- GitHub App  
- LaunchPad rewrite / Caddy Redis / ECR-in-Shipyard (call LaunchPad HTTP API later if needed; see [Explore LaunchPad reuse](ad71b31e-253f-4640-8b22-073885b0cdaa))  
- Redis rate limiting  
- KMS (use local AES)  
- Per-project Postgres containers  
- Multi-template registry  

---

## Tasks (8 only)

### Task 1: Scaffold + proto

**Files:** `proto/daemon.proto`, `control-plane/go.mod`, `daemon/go.mod`, `Makefile`

- [x] Proto: `AgentDaemon.Session` bidi + `Health` only  
- [x] `make proto` generates Go code  
- [x] Empty `main` packages compile  

### Task 2: FakeMicroVM + session store

**Files:** `control-plane/internal/microvm/fake.go`, `control-plane/internal/store/mongo.go`

- [x] Fake: Run / Token / Suspend / Resume / Terminate in-memory  
- [x] Mongo: `projects`, `sessions` (+ encrypted `openai_api_key` on user/project)  
- [x] Tests for fake lifecycle  

### Task 3: Auth (reuse AuthService)

**Files:** `control-plane/internal/auth/jwks.go`

- [x] JWKS URL: `{AUTH_API_URL}/api/v1/apps/{AUTH_APP_ID}/jwks` (pattern from [Explore AuthService reuse](0746c029-95cc-4eaf-b120-c4e0da0b3ca8))
- [x] Verify RS256 + `iss` + `aud` (== `AUTH_APP_ID`); put `sub` (and email if present) on context
- [x] **Do not** require `tenant_id` — AuthService doesn’t mint it; scope data by `sub` / `aud`
- [x] Local mode: dev bypass flag when AuthService isn’t up

### Task 4: Daemon — OpenCode + gRPC

**Files:** `daemon/cmd/shipyard-daemon`, `daemon/internal/grpc`, `daemon/internal/opencode`, `daemon/internal/proc`

- [x] gRPC Session: receive prompt → run OpenCode (`serve` or `run`) → stream stdout lines  
- [x] Process group kill on abort  
- [x] Minimal `/run` hook stub (parse `runHookPayload`, write env) for later MicroVM  

### Task 5: Control plane API + WS

**Files:** `control-plane/cmd/shipyard-api`, `control-plane/internal/api`, `control-plane/internal/stream`

- [x] `POST /projects`, `POST /projects/:id/sessions`, `POST .../prompt`  
- [x] `GET /ws/sessions/:id` JSON lines: `agent_thinking` | `build_log` | `app_stdout`  
- [x] Wire FakeMicroVM + dial daemon gRPC (local process)  

### Task 6: Frontend (thin)

**Files:** `frontend/`

- [x] Login (AuthService or local stub)  
- [x] Project page: chat box + log panel + preview iframe  
- [x] WS client only — no settings jungle (one API key field max)  

### Task 7: Template

**Files:** `templates/nextjs-postgres/`

- [x] Next ≥16.2.11 + Tailwind + one Postgres example via `DATABASE_URL`  
- [x] Short `AGENTS.md`  
- [x] Fake mode: template runs on host or in local docker, daemon watches that dir  

### Task 8: Local compose + README

**Files:** `docker-compose.yml`, `README.md`

- [x] mongo + postgres (+ optional daemon/api)  
- [x] README: how to run MVP demo in 5 commands  
- [x] Section “Enable real MicroVM later” (no commands run now)  

---

## Done when

`docker compose up` + API + frontend: prompt returns streamed OpenCode output and a preview URL from FakeMicroVM.

**Ready to execute Task 1?**
