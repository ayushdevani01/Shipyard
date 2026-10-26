# Shipyard Freshness Audit (2026-07-26)

> **Purpose:** Verify every technical claim in `shipyard_research_report.md`, `spec.md`, and `improvements.md` against current primary sources before any implementation plan or code.
>
> **Rule:** No application code until this audit is reconciled and a plan is written from *current* facts.
>
> **Method:** Primary docs (AWS / OpenAI / OpenCode / Next.js) + 20 parallel research agents + triple final verification.

---

## Executive Verdict

The research report’s **architecture intent is still sound** (MicroVM sandboxes + multi-provider agents + S3 sync + LaunchPad deploy). Several **implementation details are STALE** and would produce broken integrations if coded as written.

| Area | Status | Severity if coded as-old |
|---|---|---|
| Lambda MicroVMs existence & lifecycle | **FRESH** | — |
| Hook paths / ports / payload delivery | **STALE paths; PARTIAL port story** | High — wrong paths break hooks; port 9000 can still be valid for hooks |
| Endpoint auth (JWE) | **MISSING / STALE** | Critical — all calls 403 |
| Native gRPC on MicroVM endpoint | **FRESH (under-documented in report)** | — |
| Codex CLI invocation | **STALE** | High — flags wrong |
| Claude Code permission flags | **PARTIAL** | Medium — auth model wrong (no device-code) |
| OpenCode headless | **PARTIAL** | Prefer `serve` + HTTP/SDK; not Go-native (TS/Bun) |
| Next.js 14 template | **STALE** | Use Next.js **≥16.2.11** (prefer 16.2.12) |
| Caddy `/load` every deploy | **STALE** | Use **Caddy Admin `@id`** (locked); not Redis routes in V1 |
| Pricing rates | **FRESH** | — |
| Pricing monthly / size SKU | **STALE** | Invalid 0.5vCPU+2GB; ~$6–20 typical |
| Snapshot uniqueness / no secrets in image | **FRESH** | — |
| Debounced S3 sync + ignore lists | **FRESH** | — |
| One Postgres container per project | **OVERSTATED for V1** | Shared multi-DB better for demo |
| Process-group kill for zombies | **FRESH** | PGID kill + optional cgroup.kill |
| Element picker (custom SWC) | **STALE approach** | Use `@locator/webpack-loader` |
| Secrets via X-Run-Payload / 16KB | **STALE** | Body `runHookPayload`, design ≤**4096** |
| Docker DeployBackend snippet | **STALE SDK** | moby options client; HEALTHCHECK ≠ restart |

---

## 1. AWS Lambda MicroVMs — Primary Source Findings

**Sources:**
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-how-it-works.html
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-launching.html
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-networking.html
- https://aws.amazon.com/lambda/pricing/
- https://aws.amazon.com/blogs/aws/run-isolated-sandboxes-with-full-lifecycle-control-aws-lambda-introduces-microvms/

### 1.1 What is FRESH

| Claim | Verdict | Current fact |
|---|---|---|
| Firecracker-backed MicroVMs for AI/untrusted code | FRESH | Official product |
| Dedicated HTTPS endpoint per MicroVM | FRESH | Pattern `https://{id}.lambda-microvm.{region}.on.aws` |
| Suspend preserves memory+disk; no compute while suspended | FRESH | Confirmed |
| Max duration / suspend window up to 8 hours (28,800s) | FRESH | `maximumDurationInSeconds` range 1–28800 |
| Up to 16 vCPU / 32 GB RAM / 32 GB disk | FRESH | News blog + docs |
| ARM64 | FRESH | Currently ARM64 (Graviton) |
| Protocols: HTTP/1.1, HTTP/2, WebSockets, **gRPC**, SSE | FRESH | Networking docs — **gRPC is first-class** |
| Never bake secrets into image snapshot | FRESH | Build process explicitly warns unique content is shared |
| Regions: us-east-1, us-east-2, us-west-2, eu-west-1, ap-northeast-1 | FRESH | News blog |

### 1.2 What is STALE in the research report

| Old claim | Verdict | Replace with |
|---|---|---|
| Hooks on port **9000** at `/init`, `/run`, `/suspend`, `/resume`, `/terminate` | **STALE (paths & /init)** | **Paths** are under `/aws/lambda-microvms/runtime/v1/{run,resume,suspend,terminate}` (+ build `/ready`, `/validate`). **No `/init`.** Hook **listen port is image-configured** (AWS examples often use **9000**) — that is *not* the same as default **app** ingress (**8080**). Do not conflate hook port with app port. |
| Inject secrets via header `X-Run-Payload` | **STALE** | Use `runHookPayload` on `run-microvm`. Delivered in **JSON body** to `/run`: `{ "microvmId", "runHookPayload" }`. **Hard client max: 4096 bytes** (botocore). Narrative “16 KB” in some docs is conflicting — **design ≤4096**. |
| Open HTTPS preview without auth | **STALE / CRITICAL GAP** | **All** endpoint traffic requires JWE token via `create-microvm-auth-token` → header `X-aws-proxy-auth`. No unauthenticated access. Port must be in token `allowedPorts`. |
| Default route to app on arbitrary port | **STALE** | Default target port **8080**. Override with `X-aws-proxy-port` or WS subprotocol `lambda-microvms.port.N`. |
| Concurrent quota “1000 shared with Lambda functions” | **PARTIAL / VERIFY** | Docs describe **account memory quota** for RUNNING+SUSPENDED MicroVMs (Service Quotas), not a simple shared 1000 function concurrency. Must check console. |
| Configure 0.5 vCPU × 2 GB independently | **STALE sizing model** | Memory configures baseline; **vCPU allocated at 2:1 memory:CPU** (default **2 GB / 1 vCPU**). Peak can scale to **4× baseline**. |
| Pricing `$0.09970/vCPU-hr + $0.01320/GB-hr` | **MOSTLY FRESH** | Official examples use `$0.0000276944/vCPU-second` ≈ `$0.0997/vCPU-hr` and `$0.0000036667/GB-second` ≈ `$0.0132/GB-hr` (us-east-1 ARM). Snapshot storage **`$0.08/GB-month`**. Also bill snapshot **read/write** ops — report underplayed this. |

### 1.3 Architecture implications (must drive plan)

1. **Control plane must mint and refresh MicroVM auth tokens** for every daemon/gRPC/preview connection.
2. **Browser preview cannot talk raw to MicroVM** without a token — prefer **control-plane proxy** (signed short-lived URL or reverse proxy that injects `X-aws-proxy-auth`) rather than exposing tokens to the iframe carelessly.
3. **gRPC agent daemon on a dedicated port** (e.g. 50051) is officially supported through the MicroVM endpoint — align with user requirement for gRPC interconnect.
4. **Preview Next.js** on another port (e.g. 3000) via `X-aws-proxy-port` / subprotocols.
5. **Lifecycle HTTP hooks** are separate from the gRPC daemon API; one process can serve both or two processes share tmpfs secrets. Configure `hooks.port` explicitly (examples often use 9000); keep app/preview on 8080/3000 via `X-aws-proxy-port`.
6. **`runHookPayload` ≤ 4096 bytes** → never shove large OAuth blobs; pass **Secrets Manager ARNs / signed fetch refs**, then hydrate inside `/run`.
7. Build for **ARM64** images only.

---

## 2. Agent CLIs — Freshness

### 2.1 OpenCode (default provider)

**Sources:** https://opencode.ai/docs/server/ , https://opencode.ai/docs/providers/

| Claim | Verdict | Current guidance |
|---|---|---|
| `opencode run --model provider/model "prompt"` | **FRESH** (basic) | Still valid headless one-shot |
| Prefer persistent session inside VM | **BETTER PATH** | Run `opencode serve` (default `:4096`), use session HTTP API (`POST /session`, `POST /session/:id/message`, SSE `/event`) or `opencode run --attach` |
| Custom `baseURL` providers | **FRESH** | Config `provider.*.options.baseURL` |
| Env API keys | **PARTIAL** | Prefer `/connect` / `PUT /auth/:id` / config; env still commonly used — pin exact provider docs at implement time |
| Protect serve in prod | **REQUIRED** | `OPENCODE_SERVER_PASSWORD` basic auth |

**V1 recommendation:** Daemon supervises `opencode serve` per session; orchestrator talks to daemon over **gRPC**; daemon talks to OpenCode over **localhost HTTP**.

### 2.2 Codex CLI

**Sources:** https://developers.openai.com/codex/noninteractive , sandbox docs

| Old claim | Verdict | Replace with |
|---|---|---|
| `codex run --approval-mode full-auto ...` | **STALE** | Use **`codex exec --sandbox danger-full-access`**. `--full-auto` deprecated. |
| Network for npm inside sandbox | **IMPORTANT** | `workspace-write` disables network by default — enable explicitly OR use `danger-full-access` **only because MicroVM already isolates**. |

**V1 MicroVM template (isolated VM):**
```bash
CODEX_API_KEY=… codex exec --sandbox danger-full-access --ephemeral --json "PROMPT"
```
(Document why: MicroVM boundary is the security boundary. Do not use `codex run` or `--approval-mode`. Global `-a never` is optional/legacy for exec; prefer sandbox flag.)

### 2.3 Claude Code

| Old claim | Verdict | Replace with |
|---|---|---|
| `--dangerously-skip-permissions` | **FRESH (equiv.)** | Still works; equivalent to `--permission-mode bypassPermissions`. Prefer explicit `--permission-mode bypassPermissions`. |
| `-p` headless + `--output-format json` | **FRESH** | Keep; add `--max-turns` / `--max-budget-usd`. |
| Device-code Pro auth (RFC 8628) | **STALE / NOT SHIPPED** | Use **`claude setup-token` → inject `CLAUDE_CODE_OAUTH_TOKEN`** (or API key via `ANTHROPIC_API_KEY`). Credential file on Linux is `~/.claude/.credentials.json` — **encrypt in Mongo Global Profile and reinject on `/run`**; **exclude credential files from S3 project sync**. Syncing `.claude/` memory dirs is OK only if credentials are excluded. |

**V1 (API key):**
```bash
ANTHROPIC_API_KEY=… claude --permission-mode bypassPermissions --output-format json --max-turns 15 -p "prompt"
```

**V1 (Pro/Max subscription):**
```bash
CLAUDE_CODE_OAUTH_TOKEN=… claude --permission-mode bypassPermissions --output-format json --max-turns 15 -p "prompt"
```
(Do **not** use `--bare` with subscription OAuth.)
---

## 3. Interconnect: gRPC + WebSocket (user requirement)

**FRESH decision (backed by AWS networking docs):**

```
Browser  --WS/JSON-->  Control Plane (Go)
                         |  gRPC (bidi + unary) + JWE auth headers
                         v
                   MicroVM endpoint
                         |  X-aws-proxy-auth + X-aws-proxy-port
                         v
                   Agent Daemon :50051 (gRPC)
                         |  localhost
                         +--> opencode serve :4096
                         +--> codex/claude subprocess
                         +--> next dev :3000
                         +--> sync daemon (fsnotify → S3)
```

**Why not browser→MicroVM gRPC directly:** browsers don’t speak gRPC well; preview iframe needs HTTP; tokens must be gated.

**Proto sketch (services only — no codegen yet):**
- `MicroVMLifecycle` — Run / Suspend / Resume / Terminate / GetStatus (control plane internal + AWS wrapper)
- `AgentSession` — StartSession / SendPrompt / Abort / StreamEvents (bidi)
- `FileSync` — ForceSync / SyncStatus
- `Preview` — GetPreviewAccess (returns proxied URL + expiry)
- `Deploy` — Build / Deploy / SetRoute / Health

Backpressure: throttle StreamEvents at control plane before WS fanout (50 lines / 100ms, 5MB cap) — **FRESH** relative to improvements.md.

---

## 4. Frontend / Template Stack

| Old claim | Verdict | Replace with |
|---|---|---|
| Next.js **14** + TS + Tailwind + shadcn + Postgres | **STALE major** | Pin **Next ≥16.2.11** (prefer **16.2.12**) + React 19 + Tailwind 4 + shadcn + Drizzle + Postgres 16. App Router + Turbopack. |
| Custom SWC plugin for `data-source-file/line` | **STALE approach for V1** | Use **`@locator/webpack-loader`** under `turbopack.rules` (`env: "development"`). See **LOCKED picker contract** below. |
| postMessage origin validation | **FRESH** | Strict allowlist of preview origin; never `*`; schema-validate payload |

### LOCKED element-picker contract (V1)

Locator injects `data-locatorjs="/abs/path:line:col"` (not `data-source-file`). Shipyard normalizes before the agent sees it:

**Iframe → parent `postMessage` payload:**
```json
{
  "type": "shipyard:element_click",
  "file": "src/components/Button.tsx",
  "line": 12,
  "col": 5,
  "tag": "button"
}
```

**Rules:**
1. Child reads `closest('[data-locatorjs]')`, parses `path:line:col`, strips MicroVM project root → **relative** `file`.
2. `targetOrigin` = dashboard origin only; parent allowlists exact preview origin (or known MicroVM host pattern after URL parse — not naive `endsWith`).
3. Parent opens chat prompt with context: `Edit ${file}:${line} (${tag}): …` and sends that to the agent via control plane.
4. No `@locator/runtime` overlay in V1 — attrs + our thin script only.

---

## 5. LaunchPad / Caddy / Docker

| Approach | Verdict |
|---|---|
| POST full JSON to Caddy Admin `/load` every deploy | **STALE — do not use** |
| Third-party `caddy-redis-router` as V1 dependency | **REJECTED** (immature; 0★) |
| **Caddy Admin API incremental `@id` routes** | **LOCKED V1** (see below) |
| Native Caddy dynamic upstreams SRV/A | Wrong tool for localhost port maps |
| Docker Engine + ECR | **FRESH** — use `moby`/CLI; restart **`on-failure`** (spec LaunchPad); HEALTHCHECK wait ≠ auto-restart; ECR `GetAuthorizationToken` before push |

### LOCKED LaunchPad routing contract (V1)

**Source of truth for live upstreams: Caddy Admin API `@id` documents — not Redis routes.**

On deploy:
1. Local Docker build/run + wait healthy (ECR is AWS-path; V1 local uses Docker images)
2. Idempotent upsert: `DELETE /id/route-{projectId}` (404 OK) then `POST /config/apps/http/servers/srv0/routes` with `"@id": "route-{projectId}"`, host match, `reverse_proxy` dial `{upstreamHost}:{hostPort}`, `terminal: true`. Plain `PUT /id/...` cannot create unknown IDs (Caddy returns "unknown object ID").
3. Mirror deploy URL onto Mongo project (`DeployURL`) for UI/audit only
4. On undeploy: `DELETE /id/route-{projectId}` (404 OK)
5. Never `POST /load` for per-project route changes

**Redis role in V1:** rate-limit keys (`rl:…`) only. **Do not** put `route:` keys in Redis for Caddy in V1.

**TLS:** On-Demand TLS + `ask` endpoint **or** rename hosts to single-label `{project}.shipyard.dev` with DNS-01 wildcard (nested `api.{project}.shipyard.dev` cannot use `*.*.` wildcard).

**V2 option:** own a tiny Redis dynamic-upstream module later; until then Admin `@id` is mandatory.

**Hostname for V1 demo:** prefer `{projectId}.shipyard.dev` (simpler TLS) unless On-Demand TLS `ask` is implemented first.

---

## 6. Data / Secrets / Sync

| Topic | Verdict | Notes |
|---|---|---|
| Debounced fsnotify → S3 (500ms–1s), ignore `node_modules/.next/.cache`, keep `.git` + agent memory dirs | **FRESH** | Sync agent memory dirs **except credential files** (`.credentials.json`, OpenCode `auth.json`) — those stay in Mongo envelope + `/run` inject |
| One Postgres **container** per project | **OVERSTATED for V1** | Spec/improvements prefer it; verifier recommends **shared multi-DB + role** for resume demo; containers later |
| AES-256-GCM + KMS envelope for API keys in Mongo | **FRESH** | Prefer `hashicorp/go-kms-wrapping` envelope; CSFLE optional later |
| `runHookPayload` for secrets | **CONSTRAINT** | ≤**4096** bytes → reference pattern required |
| AuthService JWKS RS256 | **FRESH pattern** | Use modern `lestrrat-go/jwx` v3 or equivalent; cache JWKS |

---

## 7. Explicit STALE Checklist (do not copy into code)

1. Hook **paths** `/init` or bare `/run` (wrong namespace); conflating hook listen port with app port 8080
2. Header `X-Run-Payload`
3. Unauthenticated MicroVM HTTPS
4. `codex run --approval-mode full-auto`
5. Treating `--dangerously-skip-permissions` as the only/canonical Claude flag without documenting equivalence to `bypassPermissions`
6. Next.js 14 as V1 template (must be ≥16.2.11)
7. Independent 0.5 vCPU @ 2 GB sizing without 2:1 rule
8. Caddy `/load` as the production routing story
9. Assuming WebSocket-only (ignoring native gRPC)
10. Stuffing full OAuth config JSON into run hook if >**4096** bytes
11. Forcing one-Postgres-container-per-project at V1 (overbuilt; use shared multi-DB + timeouts, scale later)
12. Ignoring snapshot read/write pricing in cost talk track
13. Blocking `169.254.169.254` (breaks IMDSv2 execution role — scope IAM instead)
14. Assuming managed ARN `VPC_EGRESS` (VPC = customer-created connector)
15. Claude “device code flow” as primary Pro auth (use `setup-token` / `CLAUDE_CODE_OAUTH_TOKEN`)
16. Installation-token-only GitHub user-repo create (needs user-to-server OAuth)
17. Continuous 10-minute GitHub auto-export for V1 (manual Push + Git Database API is enough)
18. Betting V1 routing on immature `n0isy/caddy-redis-router` (0★) without owning the module
19. Citing MicroVM max image 10 GB (that’s Lambda Functions; MicroVM constraint is disk tier)
20. Concurrent “1000 shared with Lambda functions” (MicroVMs use separate memory quota)

---

## 8. Parallel Agent Matrix (20)

| # | Agent focus | Status | Agent |
|---|---|---|---|
| 01 | MicroVM API freshness | **DONE** | [Verify MicroVM API freshness](be49fcf2-ba2b-46da-a1cc-9c43b62d0013) |
| 02 | OpenCode CLI APIs | **DONE** | [Verify OpenCode CLI APIs](d6205c18-c26d-4b07-bb4f-54d57d476c15) |
| 03 | Codex CLI flags | **DONE** | [Verify Codex CLI flags](231cf3aa-8443-4ef1-98c0-cf7c05b69dd4) |
| 04 | Claude Code CLI | **DONE** | [Verify Claude Code CLI](bf3769c7-9f27-48a2-9d6b-3683f5f873fb) |
| 05 | gRPC on MicroVMs | **DONE** | [Verify gRPC on MicroVMs](0824ef78-be66-4b9e-b668-9429ccf80da9) |
| 06 | Caddy Redis routing | **DONE** | [Verify Caddy Redis routing](de384bb2-115d-4c7f-b697-d5923cfa8879) |
| 07 | SWC element picker | **DONE** | [Verify SWC element picker](45357f43-4191-45e9-9dc6-3b835f7c052c) |
| 08 | S3 sync debounce | **DONE** | [Verify S3 sync patterns](2b5b306a-286f-4f33-a177-e349e458fe8b) |
| 09 | Postgres isolation | **DONE** | [Verify Postgres isolation model](8e4270f1-1b1d-4cce-a61f-0305f1e48fd3) |
| 10 | Secrets injection | **DONE** | [Verify secrets injection model](a8d983e9-a0ac-4768-ad57-c6d963b8cd08) |
| 11 | Process group killing | **DONE** | [Verify process group killing](db7b4869-f942-474e-9550-382580d3e3be) |
| 12 | WS backpressure | **DONE** | [Verify WS backpressure patterns](7ea0f076-eb1e-4c22-a6da-d28d591d8271) |
| 13 | GitHub App batching | **DONE** | [Verify GitHub App batching](53d573f1-83e5-4a73-8715-dbb4b9f60462) |
| 14 | Auth JWKS | **DONE** | [Verify Auth JWKS patterns](0f7ea6b1-1869-4d51-b84e-39461421266a) |
| 15 | Docker deploy health | **DONE** | [Verify Docker deploy health](5fa57c0e-807d-4d82-bd54-78328390bac7) |
| 16 | AGENTS.md pattern | **DONE** | [Verify template AGENTS.md pattern](94c3da73-6681-4d6b-a992-638197392488) |
| 17 | Next.js template stack | **DONE** | [Verify Next.js template stack](531e9e20-1a3e-47a7-a45d-c9bd71338009) |
| 18 | Network egress connectors | **DONE** | [Verify network egress connectors](182f8ce6-e607-40dc-baec-3091ccd72865) |
| 19 | Pricing cost model | **DONE** | [Verify pricing cost model](ccfc6287-3191-42b3-abdf-e607f8d017b8) |
| 20 | Mongo schema + stale top-20 | **DONE** | [Find stale items in report](c120724d-101b-4d64-bf8a-d66167dcb402) / [Verify Mongo schema needs](c5386e78-9f58-4872-ba66-fa0d45548fc9) |

---

## 9. Merge Log (agent results)

### 9.1 MicroVM API — DONE
- Hooks: `/aws/lambda-microvms/runtime/v1/{run,resume,suspend,terminate}` (+ `/ready`,`/validate`). No `/init`.
- Secrets: `runHookPayload` in `/run` JSON body; **hard max 4096** (ignore narrative 16KB).
- Capacity: **memory quota** (default ~400 GB), not Lambda function concurrency 1000.
- 32GB/16vCPU = **peak of largest baseline**, not always-on.
- Auth tokens max **60 minutes**; `RunMicrovm` ~5 TPS — queue/backoff.
- “Max image 10 GB” is Functions limit — **STALE** for MicroVMs.

### 9.2 Codex CLI — DONE (STALE old command)
```bash
CODEX_API_KEY=… codex exec --sandbox danger-full-access --ephemeral --json "PROMPT"
```
`--approval-mode`, `codex run`, `--max-turns`, `--quiet` removed/wrong.

### 9.3 Claude Code — DONE (PARTIAL)
- `--dangerously-skip-permissions` ≡ `--permission-mode bypassPermissions` (both current).
- Pro auth: **`claude setup-token` → `CLAUDE_CODE_OAUTH_TOKEN`**; RFC8628 device-code **not shipped**.
- Do not use `--bare` with subscription OAuth.
- Add `--max-turns` / `--max-budget-usd` for unattended runs.

### 9.4 Caddy routing — DONE
- Full `/load` every deploy = **STALE**.
- **LOCKED V1:** Caddy Admin API `@id` DELETE+POST upsert / DELETE undeploy + On-Demand TLS / single-label hosts (not bare PUT create; see §9.22).
- Third-party Redis router **rejected** for V1; Redis = rate limits only.

### 9.5 S3 sync — DONE (FRESH debounce)
- 500ms idle + 5s ceiling; dirty-set SDK `PutObject`; rename-aware; force flush on suspend.
- Keep `.git` + agent **memory** under `.claude/` / `.opencode/` / `.codex/`.
- **Always exclude credential files from S3:** `**/.credentials.json`, `**/.claude/.credentials.json`, `**/.local/share/opencode/auth.json`, and any `auth.json` under agent home. Prefer injecting auth via env / `/run` from Mongo envelope secrets — never rely on S3 for credentials.
- Exclude `node_modules` / `.next` / `.cache`.
- Reject Mountpoint/EFS as V1 workspace.

### 9.6 Postgres — DONE (revise V1)
- **V1: shared Postgres, `CREATE DATABASE` + dedicated role per project.**
- Container-per-project deferred to scale / abusive tenants.
- Mitigate noisy neighbor: `statement_timeout`, connection limits, Docker caps on the one container.

### 9.7 Streaming — DONE
- Daemon→CP: **gRPC bidi** (primary).
- CP→browser: **WS JSON multiplex** + coalesce (~50 lines/100ms knobs) + ~4–8MB ring + `output_truncated`.
- Avoid Redis pub/sub and gRPC-web for these hops.

### 9.8 GitHub — DONE
- GitHub App + **user-to-server** for `POST /user/repos`.
- V1: manual Push → one Git Database API atomic commit.
- Skip 10-min auto-export for V1.

### 9.9 Auth JWKS — DONE (FRESH)
- Prefer `lestrrat-go/jwx/v3` with JWKS cache + kid-miss refresh; 60s skew; pin RS256; extract `tenant_id` after verify.

### 9.10 AGENTS.md — DONE
- Canonical `AGENTS.md` + one-line `CLAUDE.md` with `@AGENTS.md`.
- Claude does **not** natively read `AGENTS.md`.
- Include Next.js 16.2 local-docs directive.

### 9.11 Egress — DONE
- Demo: `INTERNET_EGRESS` + `ALL_INGRESS`.
- Prod mention: **customer-created** VPC connector (no managed `VPC_EGRESS` ARN).
- Do **not** block `169.254.169.254` — scope execution-role IAM instead.

### 9.12 Pricing — DONE
- Unit rates **FRESH**.
- Invalid SKU 0.5vCPU+2GB → use **1GB/0.5vCPU** or **2GB/1vCPU**.
- Solo typical **~$6–20/mo**; ~$20–40 only with significant 4× peaking on 2GB baseline.

### 9.13 Mongo schema — DONE
- Collections: `users`, `projects`, `sessions`, `messages`, `provider_configs`, `secrets`, `checkpoints` (refs only).
- Envelope-encrypted secrets; no unbounded arrays; Redis for **`rl:` rate limits only** (not Caddy routes in V1).

### 9.14 OpenCode — DONE (PARTIAL)
- `opencode run --model` / env keys / baseURL = **FRESH**.
- **Not Go-native** (TypeScript/Bun); “OpenCode Go” is a plan name — research report wrong.
- Prefer long-lived `opencode serve` + `POST /session` / message APIs (or `--attach`).

### 9.15 gRPC — DONE (FRESH)
- Native gRPC on MicroVM ingress confirmed.
- CP↔daemon: bidi `AgentDaemon.Session`; browser↔CP: WebSocket gateway (no browser gRPC bidi).
- Remint JWE on resume; keepalive; seq cursors after suspend.

### 9.16 Element picker — DONE
- Custom SWC WASM = **STALE for V1**.
- Use `@locator/webpack-loader` via `turbopack.rules` + thin postMessage runtime.
- Strict origin allowlist (not naive `endsWith`).

### 9.17 Secrets — DONE
- `runHookPayload` in JSON body; **hard max 4096** (botocore; ignore narrative 16KB).
- `go-kms-wrapping` envelope in Mongo; payload carries short-lived fetch ref only.
- Claude: prefer `CLAUDE_CODE_OAUTH_TOKEN` / `ANTHROPIC_API_KEY` env; file form `~/.claude/.credentials.json` (not `config.json`); OpenCode: `~/.local/share/opencode/auth.json`.
- **Exclude credential files from S3 project sync**; other `.claude/` memory may sync.

### 9.18 Process groups — DONE (FRESH)
- `Setpgid` + `kill(-pid, SIGKILL)` correct on AL2023/ARM64.
- Prefer optional `cgroup.kill` for setsid-escaping trees.
- `/suspend`/`/terminate`: TERM→KILL agents → flush S3 → 200.

### 9.19 Docker deploy — DONE
- Engine (not K8s) still right for resume scale.
- Report snippet STALE: use `github.com/moby/moby/client` options structs (post-v29).
- HEALTHCHECK does **not** auto-restart — orchestrator must wait-healthy + restart-on-unhealthy.
- Prefer `on-failure` (spec LaunchPad); ECR `GetAuthorizationToken` before push/pull; real `PortBindings`.

### 9.20 Next.js stack — DONE
- Next 14 = **EOL / STALE**. Pin **Next ≥16.2.11** (prefer 16.2.12) + React 19 + Tailwind 4 + shadcn + Drizzle + Postgres 16.
- Family (Next/TS/Tailwind/shadcn/Postgres) remains correct.

### 9.21 Extra stale checklist (agent 20) — DONE
Also STALE if coded as-old: MicroVM images via ECR push (use S3 ZIP + `create-microvm-image`); mutable runtime env like Functions; classic VPC/ENI attach (use network connectors); shared load-balanced sandbox URL; long work inside `/run` (1–60s timeout); WS auth via headers only (need subprotocols); UDP/DNS assumptions (`169.254.169.253` for nested DNS); DIY reverse SSH (use shell auth token).

### 9.22 Resolved contradictions — **SOLE SOURCE OF TRUTH for V1 plans**

> If `shipyard_research_report.md`, `spec.md`, or `improvements.md` conflict with this table, **this table wins**.

| Topic | LOCKED V1 decision |
|---|---|
| Postgres | **Shared** Docker Postgres; `CREATE DATABASE` + dedicated role per project. Container-per-project = V2. |
| Caddy routing | **Admin API `@id`**: DELETE `/id/...` + POST onto server routes (not bare PUT create); DELETE on undeploy. On-Demand TLS or single-label hosts. **No** Redis `route:` keys. **No** full `/load`. |
| Redis | Rate limits (`rl:`) only |
| Agents | OpenCode `serve` default; Codex `exec --sandbox danger-full-access`; Claude `bypassPermissions` + `setup-token`/`API key` |
| Interconnect | gRPC bidi CP↔daemon; WS JSON multiplex CP↔browser |
| Template | Next **≥16.2.11** + `@locator/webpack-loader` |
| Picker payload | `shipyard:element_click` with relative `{file,line,col,tag}` (normalized from `data-locatorjs`) |
| Secrets | KMS envelope + `runHookPayload` **≤4096** ref; Claude via env token, not device-code |
| S3 sync excludes | Credential files never synced (`**/.credentials.json`, OpenCode `auth.json`); memory dirs OK |
| MicroVM image | S3 Dockerfile ZIP + `create-microvm-image` (not ECR-as-MicroVM-source). ECR still for LaunchPad app deploys. |

### 9.23 Final verifier A corrections (applied)

Addressed [Final audit pass A](0dbec1ba-b9e0-494b-8b61-b8671cea3724): hook vs app ports; device-code removed; payload ≤4096; Claude cred/S3 split; Next ≥16.2.11.

### 9.24 Final verifier B/C corrections (applied)

Addressed [Final audit pass B](62db5c4f-65c2-4b41-8636-872453370159) and [Final audit pass C](29de9513-62a9-4338-aa92-f184f289f086):
1. Removed competing 16KB / device-code guidance
2. Codex V1 command = `codex exec --sandbox danger-full-access`
3. Locked LaunchPad routing = Caddy Admin `@id` (Redis routes deferred)
4. Locked picker postMessage contract from Locator attrs
5. Marked §9.22 as sole SoT over research/spec/improvements forks

### 9.25 Final verifier A re-check fix (applied)

Addressed [Re-verify audit pass A](89b9c026-86cd-4430-be70-ef6b1ba4379c): §9.5 / §6 / §9.22 now explicitly exclude credential files from S3 while allowing other agent memory sync.

---

## 10. Gate

- [x] All 20 agent reports merged
- [x] Contradictions resolved against primary sources (see §9.22–9.25)
- [x] Three independent final verifiers approve this audit
  - [Re-verify audit pass A again](f91e1a40-809a-4a59-b855-a08c9875f408) — APPROVE
  - [Re-verify audit pass B](2d14ae71-7771-4b9c-b250-fbfe4917f34d) — APPROVE
  - [Re-verify audit pass C](22433645-4b4b-4fc2-953b-ef1c2b27a535) — APPROVE
- [x] Write `docs/superpowers/specs/2026-07-26-shipyard-design.md` + `docs/superpowers/plans/2026-07-26-shipyard-implementation.md` from §9.22 only
- [ ] Only then: code (no AWS account-mutating CLI; no git unless user asks)
