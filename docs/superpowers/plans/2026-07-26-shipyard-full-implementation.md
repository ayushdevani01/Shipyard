# Shipyard Full-Product Implementation Plan

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development. After each task: 3 parallel verifier agents (spec / quality / security-or-contracts). No git commits unless user asks. No AWS mutations.

**Goal:** Implement every user-visible capability in `spec.md`, using §9.22 mechanics from the freshness audit and `docs/superpowers/specs/2026-07-26-shipyard-full-design.md`.

**Architecture:** Go control plane + Go daemon (gRPC) + Next dashboard + Next template; FakeMicroVM; MinIO; shared Postgres multi-DB; Caddy Admin `@id`; Redis `rl:` only.

**Tech Stack:** Go 1.22+, gRPC, Next ≥16.2.11, MongoDB, Redis, Postgres 16, MinIO, Caddy 2, Docker (moby), OpenCode/Codex/Claude CLIs (mockable).

**Module:** `github.com/ayushdevani01/shipyard`

---

## File map (create)

- `go.mod`, `Makefile`, `.gitignore`, `docker-compose.yml`, `README.md`
- `proto/shipyard/v1/daemon.proto` → `gen/shipyard/v1/`
- `control-plane/cmd/shipyard-api/main.go`
- `control-plane/internal/{auth,store,secrets,microvm,stream,ratelimit,postgres,deploy,github,agents,api,orch}/`
- `daemon/cmd/shipyard-daemon/main.go`
- `daemon/internal/{grpc,hooks,proc,agents/{opencode,codex,claude},sync}/`
- `frontend/` (Next app)
- `templates/nextjs-postgres/` (Locator + Drizzle + AGENTS.md)
- `deploy/caddy/Caddyfile`

---

## Task 1: Scaffold + proto + compose

- [x] Create `go.mod`, Makefile (`proto`, `build`, `test`), `.gitignore`
- [x] Proto: `AgentDaemon` Health + bidi Session; events include thinking/build/app_stdout/session_state/error/output_truncated; client Prompt (text, model, provider, element context), Abort
- [x] `docker-compose.yml`: mongo, redis, postgres, minio, caddy (admin :2019)
- [x] `make proto` generates code; empty mains compile

**Verify:** 3 agents — proto completeness vs design; compose services; build compiles

---

## Task 2: Auth (JWKS) + tenant scoping

- [x] JWKS verifier `lestrrat-go/jwx/v3`; cache; RS256; iss/aud
- [x] Scope = `sub` + `aud` (TenantID alias = `sub`)
- [x] Dev bypass `SHIPYARD_DEV_AUTH=1`
- [x] Middleware + WS `?token=`
- [x] Tests: valid/invalid/aud mismatch/dev mode

**Verify:** 3 agents — AUTH checklist; no tenant_id hard requirement; tests pass

---

## Task 3: Secrets (AES-GCM + KMS interface)

- [x] Envelope encrypt/decrypt; local DEK from env
- [x] `KMS` interface (LocalKMS + stub AwsKMS)
- [x] Store API keys + Claude OAuth token blob in Mongo global profile
- [x] Tests: round-trip, tamper fail

**Verify:** 3 agents — SEC checklist; ≤4096 runHookPayload ref design; no plaintext in DB

---

## Task 4: Store (Mongo projects/sessions/checkpoints)

- [x] Projects, sessions, checkpoints, user_secrets collections
- [x] Indexes; owner scoped by sub
- [x] Memory backend for tests

**Verify:** 3 agents — schema vs design; isolation; tests

---

## Task 5: FakeMicroVM + hooks contract

- [x] `microvm.Client`: Run, CreateAuthToken, Suspend, Resume, Terminate, Get
- [x] Fake JWE token with allowedPorts
- [x] Daemon hooks server exact AWS paths + runHookPayload ≤4096
- [x] Tests for lifecycle + payload size reject

**Verify:** 3 agents — EXEC hooks contract; JWE header present in CP client calls; Fake parity

---

## Task 6: Process groups + agent runners

- [x] `proc` unix/windows
- [x] OpenCode: prefer `serve`+HTTP; fallback `run`; mock mode
- [x] Codex: `codex exec --sandbox danger-full-access --ephemeral --json`
- [x] Claude: `bypassPermissions` + `-p` + env token/key; mock mode
- [x] Circuit breaker + fallback chain in control-plane `agents` package
- [x] Tests with mocks

**Verify:** 3 agents — AGENT CLI commands locked; breaker behavior; mocks

---

## Task 7: Daemon gRPC Session + app process mgmt

- [x] Session loop: prompt → route provider → stream events → abort kills PGID
- [x] Start/stop Next preview process; emit app_stdout
- [x] Inject secrets from env written by `/run`
- [x] Tests

**Verify:** 3 agents — gRPC contract; abort kill; session states

---

## Task 8: Sync daemon (MinIO/S3)

- [x] fsnotify + 500ms debounce + parallel upload
- [x] Ignore node_modules/.next/.cache; always include .git + .claude/.opencode/.codex memory
- [x] Exclude credential files
- [x] Restore on start
- [x] Tests with local filesystem backend + MinIO optional

**Verify:** 3 agents — STOR checklist; credential exclude; debounce

---

## Task 9: WS hub with backpressure

- [x] Multiplex JSON events
- [x] Buffer + emit ≤50 lines / 100ms
- [x] Hard cap 5MB → `output_truncated`
- [x] Tests

**Verify:** 3 agents — WS checklist; load test flood; truncate

---

## Task 10: Postgres provisioner

- [x] On project create: CREATE DATABASE + ROLE + GRANT; return DSN
- [x] Resource: statement_timeout + connection limits
- [x] Inject DATABASE_URL into sandbox env via runHookPayload ref / env file
- [x] Tests against docker postgres (or skip if down with build tag)

**Verify:** 3 agents — DB isolation; no cross-DB leak

---

## Task 11: Rate limit (Redis rl:)

- [x] Middleware token bucket / fixed window on API
- [x] Keys `rl:{sub}:{route}`
- [x] Tests with miniredis or real redis

**Verify:** 3 agents — ARCH-04; only rl: keys

---

## Task 12: Deploy (Docker + Caddy @id)

- [x] Build image from project workspace Dockerfile (generate if missing); optional ECR tag via `SHIPYARD_ECR_REPOSITORY` (push only if `SHIPYARD_ECR_PUSH` after GetAuthorizationToken)
- [x] Run container healthcheck, `--restart on-failure`; optional `--env-file`
- [x] Caddy Admin `@id` upsert: DELETE `/id/route-{projectId}` (404 ok) then POST onto `srv0/routes` (not bare PUT create; no `/load`)
- [x] Return `https://{projectId}.shipyard.local` (or http local)
- [x] Tests with interfaces mocked

**Verify:** 3 agents — LP capability; no Redis routes; @id only

---

## Task 13: GitHub App + checkpoints

- [x] Checkpoint after agent turns into Mongo
- [x] GitHub App JWT + installation token
- [x] Push via Git Database API (blob/tree/commit/ref)
- [x] Manual Push endpoint + task-boundary auto export hook
- [x] Webhook signature verify stub
- [x] Tests with httptest**Verify:** 3 agents — GH checklist; not OAuth App

---

## Task 14: Control plane HTTP API + orchestrator

- [x] Routes: projects CRUD, start/suspend/resume, sessions, prompt, WS, settings keys, device/setup-token save, deploy, github connect/push, templates list
- [x] Orchestrator wires FakeMicroVM + daemon dial + secrets inject + DB provision + stream
- [x] Element context attached to Prompt
- [x] Integration tests

**Verify:** 3 agents — FLOW checklist; API surface complete

---

## Task 15: Template nextjs-postgres + Locator

- [x] Next ≥16.2.11, Tailwind 4, Drizzle, Locator loader, AGENTS.md, CLAUDE.md
- [x] postMessage bridge script for picker (origin allowlist)

**Verify:** 3 agents — PICK contract; Next version; AGENTS.md

---

## Task 16: Frontend dashboard

- [x] Login (token / AuthService redirect stub)
- [x] Project create + template pick
- [x] Chat + log panel + preview iframe
- [x] Element pick banner + attach to prompt
- [x] Settings: API keys + Claude setup-token paste
- [x] Deploy button + URL
- [x] GitHub connect/push
- [x] Rate-limit error UX

**Verify:** 3 agents — UI covers FLOW; picker wiring; no missing actions

---

## Task 17: E2E smoke + README

- [x] Script: compose up → build → daemon → api → curl flow with mocks
- [x] README: full local demo commands
- [x] Section: enable real MicroVM/KMS/ECR later

**Verify:** 3 agents — E2E passes; README accurate; feature matrix green

---

## Done when

All tasks checked; `go test ./...` green; E2E smoke green; three final verifiers APPROVE full matrix vs design.
