# Verifier: gRPC between Go control plane ↔ agent daemon (Lambda MicroVM)

**Date:** 2026-07-26  
**Scope:** Research only — no app code.  
**Verdict:** Native gRPC on the MicroVM endpoint is supported and is the right **control-plane ↔ daemon** transport. Browser still needs a **WebSocket (or Connect unary/server-stream) edge on the control plane** — not direct gRPC to the MicroVM.

---

## 1. Does Lambda MicroVM natively support gRPC?

**YES — first-party.**

AWS documents inbound endpoint protocols explicitly:

- HTTP/1.1
- HTTP/2
- WebSockets
- **gRPC**
- SSE

Endpoint shape: dedicated HTTPS URL `*.lambda-microvm.{region}.on.aws`, TLS terminated at the Lambda proxy; traffic forwarded to an in-VM port (default **8080**, override via `X-aws-proxy-port`).

HTTP/2 (required for gRPC) is ALPN-negotiated client↔proxy. For plaintext HTTP inside the VM, clients can send `X-aws-proxy-force-h2: true` so the proxy uses HTTP/2 to the app. A Go gRPC server on plaintext h2c should set this from the control-plane dialer (or terminate TLS in-VM and let ALPN negotiate).

**Implication for Shipyard:** Control plane (Go) can dial the daemon with standard `google.golang.org/grpc` over the MicroVM endpoint. No custom TCP tunnel needed.

Sources: [Networking](https://docs.aws.amazon.com/lambda/latest/dg/microvms-networking.html), [Launching](https://docs.aws.amazon.com/lambda/latest/dg/microvms-launching.html), [Compute Blog announce](https://aws.amazon.com/blogs/compute/announcing-lambda-microvms-serverless-compute-environments-with-vm-level-isolation-and-near-instant-startup/).

---

## 2. Auth requirements (JWE) for gRPC / WebSocket

**Mandatory for all protocols. No unauthenticated path.**

| Concern | Fact |
|---|---|
| Mechanism | Encrypted **JWE** token from `CreateMicrovmAuthToken` |
| Delivery (HTTP/gRPC) | Header `X-aws-proxy-auth: <token>` |
| Delivery (WebSocket) | Subprotocols: `lambda-microvms`, `lambda-microvms.authentication.<token>`, optional `lambda-microvms.port.N` (browsers cannot set custom WS headers) |
| Port scope | Token `allowedPorts`: single port, range, or `allPorts` |
| TTL | **`expirationInMinutes` 1–60** (max 60 minutes) |
| Proxy hygiene | Lambda strips `X-aws-proxy-*` before app sees the request |
| Failures | Missing/expired/wrong port → **403**; resume failure → **502**; rate limit → **429** |

**gRPC note:** Map proxy headers via gRPC metadata / dial options (`metadata.Pairs("x-aws-proxy-auth", token)`, `"x-aws-proxy-port"`, `"x-aws-proxy-force-h2"`). Tokens must be **refreshed by the control plane** on a timer (&lt;60m); do not mint tokens in the browser or ship them to end users for daemon access.

**WS note:** Same JWE; different carriage (subprotocol). AWS Colyseus sample uses browser→MicroVM WS *with* server-minted tokens — viable for preview shells, **not** recommended for agent control plane secrets / orchestration.

Sources: [CreateMicrovmAuthToken](https://docs.aws.amazon.com/lambda/latest/microvm-api/API_CreateMicrovmAuthToken.html), networking + launching docs, [aws agent-toolkit skill](https://github.com/aws/agent-toolkit-for-aws/blob/main/skills/specialized-skills/serverless-skills/aws-lambda-microvms/SKILL.md).

---

## 3. Best pattern: bidirectional streaming daemon API

**Recommended: one long-lived gRPC bidi stream per session (control plane → daemon).**

Why bidi (not unary fan-out or dual server-streams):

- Prompts / cancel / element-picker context flow **client→daemon**
- Thinking tokens, build logs, app stdout, status events flow **daemon→client**
- Single connection simplifies JWE refresh (reconnect), keepalive, and idle-policy “traffic” signal

**Pattern details:**

1. Control plane opens `AgentDaemon.Session` bidi after `/run` succeeds.
2. Multiplex logical channels inside stream messages (`PROMPT`, `CANCEL`, `LOG_CHUNK`, `STATUS`, `HEARTBEAT`) — one RPC, not N streams.
3. Separate goroutines for Recv vs Send; never concurrent `Send` on same stream.
4. Bounded buffers on the control plane before fanning out to browser WS (spec already wants 50 lines / 100ms + hard caps).
5. Optional unary RPCs for health, one-shot ops (`SyncNow`, `KillProcessGroup`) outside the hot path.

**Avoid:** Exposing the daemon gRPC port’s JWE tokens to the browser; avoid browser↔MicroVM as the agent control channel.

---

## 4. Browser cannot speak gRPC directly — need WS gateway?

**YES for true interactive agent UX (prompts + live logs).**

| Path | Browser capability (2026) |
|---|---|
| Native gRPC | No — Fetch does not expose full HTTP/2 framing |
| gRPC-Web | Unary + **server-streaming only**; **no client/bidi streaming** |
| Connect-RPC (browser) | Unary + server-streaming; client/bidi still blocked (no stable `duplex: 'full'`) |
| WebSocket | Full duplex; native in browsers |

**Shipyard architecture:**

```
Browser  --WS/JSON-->  Go Control Plane  --gRPC bidi-->  Agent Daemon (MicroVM)
                         (mint JWE, throttle logs,
                          session state, auth)
```

The control plane is the **only** holder of MicroVM JWE tokens and the gRPC dialer. Browser talks to control plane with user JWT (AuthService); never with MicroVM JWE.

Optional exception: **preview iframe / direct MicroVM HTTPS** for the Next.js app itself (user-facing preview URL) — separate port from the daemon control port.

---

## 5. Gateway options 2026 (grpc-gateway / connect-rpc / custom WS)

| Option | Fit for Shipyard | Notes |
|---|---|---|
| **Custom WS bridge on control plane** | **Best default** | Matches existing LaunchPad WS logs + spec §7 multiplexing; full duplex; easy backpressure; no Envoy |
| **Connect-RPC on control plane** | Good for REST-ish APIs | Browser Connect for unary/server-stream (project CRUD, history); still need WS for agent chat/logs |
| **grpc-gateway** | Weak for streaming UX | REST/JSON transcoding; poor for long-lived bidi; adds annotations noise |
| **gRPC-Web + Envoy** | Avoid | Extra proxy hop; no bidi; ops cost for a resume project |
| **Browser → MicroVM WS directly** | Avoid for agent control | Leaks/rotates JWE to clients; bypasses orchestrator policy, rate limits, audit |

**Recommendation:**  
- **Daemon API:** plain gRPC (or Connect server speaking gRPC) **inside** MicroVM.  
- **User edge:** custom WebSocket JSON multiplex on control plane (already in `spec.md`).  
- Optionally expose Connect/HTTP JSON for non-streaming control-plane APIs later — orthogonal.

---

## 6. Keepalive, backpressure, reconnect across suspend/resume

### Suspend/resume facts

- Idle = **no inbound traffic** on the MicroVM endpoint for `maxIdleDurationSeconds` → suspend.
- `/suspend` hook: flush writes, close connections.
- `/resume` hook: re-bind listeners, refresh creds; VM stays SUSPENDED until hook returns 200.
- Auto-resume holds the first request, then delivers; failure → **502**.
- Long-lived sockets (WS/gRPC) **do not survive** suspend — treat as hard disconnect (confirmed by AWS Colyseus sample notes + lifecycle guidance).

### Keepalive (control plane ↔ daemon)

- Enable gRPC HTTP/2 PING both sides (Go default keepalive is **off**).
- Typical: client `Time` 30–60s, `Timeout` 10–20s; server `MinTime` ≤ client interval; `PermitWithoutStream: true` if needed between RPCs.
- Misaligned MinTime → `ENHANCE_YOUR_CALM`.
- App-level `HEARTBEAT` messages still useful (detect half-open; also count as “traffic” for idle policy if you keep a stream open while user is idle — **tradeoff:** open bidi prevents idle suspend; prefer closing stream when UI idle and letting idle policy suspend).

### Backpressure

- gRPC `Send` blocks on HTTP/2 window — use that; **bounded** channels only.
- Cap MicroVM→CP log rate; CP→browser throttle (50 lines / 100ms, ~5MB truncate) per spec.
- Bandwidth scales with MicroVM size (0.5GB → 1 MB/s … 8GB → 16 MB/s) — size VMs for log storms.

### Reconnect state machine

```
CONNECTED --(idle/suspend/token expiry/network)--> DISCONNECTED
DISCONNECTED --(user activity / CP policy)--> RESUMING (auto-resume or ResumeMicrovm)
RESUMING --(mint fresh JWE ≤60m)--> DIAL_GRPC --> CONNECTED (resume cursor / last seq)
```

- Stream-level reconnect is **application-owned** (gRPC auto-retry does not resume bidi mid-stream).
- Carry `session_id` + monotonic `seq` / log cursor in stream messages.
- Refresh JWE on every reconnect; rotate before TTL.
- On `/resume`, daemon must accept new gRPC connections even if old stream objects are dead in memory after snapshot restore (validate listeners in hook).

---

## Architecture recommendation (Shipyard)

```
┌─────────────┐   WS JSON (user JWT)    ┌──────────────────────┐
│ Next.js UI  │ ───────────────────────►│ Go Control Plane     │
│             │ ◄── agent_thinking,     │  - session store     │
│             │     build_log,          │  - JWE mint/refresh  │
│             │     app_stdout          │  - log throttle      │
└─────────────┘                         │  - MicroVM lifecycle │
                                        └──────────┬───────────┘
                                                   │ gRPC bidi + JWE headers
                                                   │ X-aws-proxy-auth / port / force-h2
                                                   ▼
                                        ┌──────────────────────┐
                                        │ Agent Daemon (Go)    │
                                        │ Lambda MicroVM :8080 │
                                        │  - CLI supervisor    │
                                        │  - PGID kill         │
                                        │  - stdout capture    │
                                        └──────────────────────┘
```

**Do:** gRPC bidi for CP↔daemon.  
**Do:** WS gateway on CP for browser.  
**Don't:** browser gRPC / gRPC-Web bidi / shipping MicroVM JWE to clients for agent control.

---

## Proto sketch (names / RPCs only)

```protobuf
// package shipyard.daemon.v1;

service AgentDaemon {
  // Long-lived multiplexed control + event stream (primary API).
  rpc Session(stream ClientMsg) returns (stream ServerMsg);

  // Ops outside the hot path.
  rpc Health(HealthRequest) returns (HealthResponse);
  rpc SyncNow(SyncNowRequest) returns (SyncNowResponse);
  rpc KillProcessGroup(KillProcessGroupRequest) returns (KillProcessGroupResponse);
}

// ClientMsg oneof: Prompt | Cancel | AttachContext | Subscribe | Heartbeat | ResumeCursor
// ServerMsg oneof: Accepted | AgentEvent | LogChunk | Status | Heartbeat | Error | End
```

Suggested message roles (not full schema):

- `Prompt` — user text + optional element picker `{file,line}`
- `Cancel` — abort current agent turn
- `LogChunk` — `{stream: AGENT|BUILD|APP, lines[], seq}`
- `AgentEvent` — thinking / tool call / file write markers
- `Status` — `{phase: RUNNING|IDLE|SUSPENDING, cli, exit_code}`
- `ResumeCursor` — last applied `seq` after reconnect

---

## FRESH notes (2026-07-26)

1. **gRPC is natively listed** beside WS/HTTP2/SSE on the MicroVM ingress proxy — not a community workaround.
2. **JWE max TTL is 60 minutes** — control plane must refresh; design dialer with token rotation + reconnect.
3. **Auth carriage differs by protocol:** headers for gRPC/HTTP; **subprotocols** for browser WebSockets.
4. **Browsers still cannot do gRPC bidi in 2026** (Connect/gRPC-Web limited to unary/server-stream; `duplex: 'full'` not stable).
5. **Idle policy is edge-traffic based** — a perpetual open stream prevents suspend; close CP↔daemon when session idle if you want cost savings.
6. **Suspend drops all connections** — `/resume` must re-listen; CP must redial with new JWE; use seq cursors.
7. **Bandwidth is tiny on small VMs** (1 MB/s at 0.5GB) — log backpressure is a product requirement, not optional polish.
8. Prior Shipyard research (`shipyard_research_report.md`) assumed WS end-to-end; **upgrade to: WS at browser edge, gRPC at daemon edge** without changing the UX contract.

---

## Sources

### AWS primary
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-networking.html
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-launching.html
- https://docs.aws.amazon.com/lambda/latest/dg/microvms-best-practices.html
- https://docs.aws.amazon.com/lambda/latest/microvm-api/API_CreateMicrovmAuthToken.html
- https://docs.aws.amazon.com/lambda/latest/microvm-api/API_IdlePolicy.html
- https://aws.amazon.com/blogs/compute/announcing-lambda-microvms-serverless-compute-environments-with-vm-level-isolation-and-near-instant-startup/

### AWS samples / commentary
- https://github.com/aws-samples/sample-host-colyseus-on-awslambda-microvms
- https://github.com/aws/agent-toolkit-for-aws/blob/main/skills/specialized-skills/serverless-skills/aws-lambda-microvms/SKILL.md
- https://awsteele.com/blog/2026/06/23/some-notes-on-lambda-microvms.html
- https://elevata.io/en/aws-lambda-microvms-isolated-execution-ai-agents

### Browser / RPC ecosystem 2026
- https://connectrpc.com / connect-es (browser: unary + server-stream only)
- https://github.com/connectrpc/connect-es/issues/669
- https://kreya.app/blog/grpc-web-deep-dive/
- https://god.ad/learn/how-grpc-web-works
- https://god.ad/learn/grpc-streaming-patterns
- https://dev.to/stevenacoffman/browser-client-to-grpc-server-routing-options-connect-grpc-web-grpc-gateway-and-more-52cm

---

## Swap checklist (Fake → AWS)

Canonical detail: `control-plane/internal/microvm/doc.go`.

| Step | Local (Fake) | AWS cutover |
|---|---|---|
| Client wiring | `microvm.NewFake()` in `shipyard-api/main.go` | AWS SDK `Client` implementing same interface |
| VM identity | UUID in memory | `RunMicrovm` → `microvmId` + `endpoint` |
| Dial target | `SHIPYARD_DAEMON_ADDR` (`127.0.0.1:50051`) | HTTPS `endpoint` + `x-aws-proxy-port: 50051` |
| Auth | `fake-jwe-*` | `CreateMicrovmAuthToken` → `authToken["X-aws-proxy-auth"]` JWE |
| gRPC metadata | `x-aws-proxy-auth` (orch `DialDaemon`) | Same + TLS; refresh token ≤60m |
| Secrets inject | POST `SHIPYARD_HOOKS_ADDR` + `/run` | `runHookPayload` on `RunMicrovm` (≤4096) |
| Hooks paths | Already `/aws/lambda-microvms/runtime/v1/{run,…}` | Image must expose same paths |

**Do not** run mutating `aws lambda-microvms …` until the swap is intentional.
