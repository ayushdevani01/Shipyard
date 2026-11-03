# Embedded preview and project sessions

Current implementation: GitHub-only sign-in, a durable project conversation, and an embedded Next.js preview. LaunchPad integration, public sharing, custom domains, and Caddy certificate automation are deliberately deferred.

```text
Dashboard :3100 ── /api + session cookie ── Go API :8088 ── MongoDB
       │                                      │           conversation events
       │                                      └─ gRPC ── project daemon
       │                                                 ├─ OpenCode session
       └─ iframe ── Preview gateway :8089 ── HTTP / WS ────└─ next dev
                    separate browser origin
```

## What persists

- MongoDB owns project identity, stable session IDs, ordered user messages and agent/tool events. Reopening a project reuses `project-<projectID>`, not a new chat. Events are saved before broadcast and replayed on WebSocket reconnect.
- The workspace owns source files and native OpenCode data. Its XDG data/config/state/cache directories are under `.opencode/`, isolated per project. `.opencode/shipyard-session` identifies the native session reused on subsequent turns. If that session disappears, the run fails instead of silently losing context.
- A VM is compute, not the source of truth. The existing workspace sync service must be configured with durable object storage for remote use. Restore code **and** native agent state before resuming. Do not treat copying a live SQLite database as a consistent checkpoint; quiesce the agent before lifecycle flush/snapshot. Crash-safe remote checkpoint/restore still needs live validation.
- In-memory store and mock agents are explicit test modes only. They are not durable or real coding agents.

## Local development

For a login-free UI playground, explicitly set `SHIPYARD_LOCAL_DEMO=1` and `SHIPYARD_DEV_AUTH=1` on the API, with the dashboard/API bound to loopback. The backend rejects remote peers, public forwarded hosts, tunnel headers, and unrelated browser origins in this mode. The dashboard labels it **Local playground**. Normal mode still requires GitHub.

To test without provider credits, also set `SHIPYARD_MOCK_AGENTS=1` and `SHIPYARD_LOCAL_DEMO=1` on the daemon. Demo replies explicitly say they are simulated and do not change files. Use `SHIPYARD_MEMORY_STORE=1` for disposable local data. Never expose this playground through a tunnel.

Requires Go, Node.js, template dependencies, and the actual OpenCode CLI for real runs. Use the local shared daemon only with trusted code; it is not a multi-tenant isolation boundary. Production should run one sandbox per project and must never put control-plane credentials in that sandbox.

1. Copy `.env.example` to `.env`, fill in the GitHub OAuth app configuration and a random session signing secret. Register callback `http://127.0.0.1:3100/auth/github/callback`. GitHub connector/CLI access does not supply an OAuth app client secret. Use `127.0.0.1` consistently, not a mixture with `localhost`.
2. Start MongoDB/Postgres/Redis with `docker compose up -d mongo postgres redis`. For durable chats keep `SHIPYARD_MEMORY_STORE=0`. Set `SHIPYARD_MICROVM_BACKEND=fake` locally; this does not create AWS resources.
3. In separate terminals, load the appropriate environment variables and run:

   ```powershell
   go run ./src/cmd/shipyard-daemon --work-dir ./workspace
   go run ./src/cmd/shipyard-api
   cd frontend
   npm install
   npm run dev
   ```

   Go processes do not auto-load `.env`; export variables in your shell or use your environment manager. For the local daemon set `SHIPYARD_LOCAL_WORKSPACES=1`. Install project dependencies on first preview startup. Preview startup logs are at `workspace/<id>/.opencode/shipyard-logs/preview.log`.

4. Open `http://127.0.0.1:3100`, choose **Continue with GitHub**, create a Next.js project, and send a prompt. Preview startup is independent of chat. Use **Select element**, then click in the preview; the source location attaches to the next prompt. Normal preview clicks keep their normal behavior.

The preview gateway exchanges a one-time, short-lived ticket for an HttpOnly, project-scoped cookie. The ticket is removed before proxying. App requests, assets, streaming responses, and HMR WebSockets keep the `/p/<id>` base path. The gateway strips Shipyard cookies and Authorization before forwarding. Reload obtains a fresh ticket. HTTPS preview cookies use Secure, SameSite=None, and Partitioned for cross-site iframe use; browser compatibility must be checked on the target browsers.

Next.js `Link` handles the configured base path. Raw browser `fetch('/api/...')` and asset URLs do not: generated apps must use the template's `appPath('/api/...')` helper. The template agent guide documents this, and `/api/health` is included for verification. Per-project preview origins will remove this path-prefix constraint later.

Preview grants last one hour; gateway restarts invalidate them. Reload from the app after expiry. Gateway tickets and active runs are currently single-control-plane-process state: multi-replica coordination, shared tickets, durable run leases, idle suspension, and per-project preview origins are follow-up production work. Different projects currently share the dedicated preview origin; do not enable public/untrusted multi-user use before adding per-project origins. The dashboard must never share that origin with generated code.

## Cloudflare Tunnel for temporary reachability

Use two separate origins: dashboard and preview gateway. No DNS changes or Caddy are needed for local embedded previews. To access remotely, install `cloudflared`, then run in separate terminals:

```powershell
cloudflared tunnel --url http://127.0.0.1:3100
cloudflared tunnel --url http://127.0.0.1:8089
```

Set API `SHIPYARD_APP_URL` to the dashboard tunnel URL and `SHIPYARD_PREVIEW_PUBLIC_URL` to the **other** tunnel URL, set the OAuth callback to `<dashboard tunnel>/auth/github/callback`, and update the GitHub OAuth registration to match. Set daemon `SHIPYARD_PREVIEW_ALLOWED_ORIGINS` to the preview tunnel hostname (without scheme). Restart the relevant processes. Keep `NEXT_PUBLIC_API_URL=/api`. Never tunnel daemon gRPC/hooks or the raw Next dev port, and never expose `SHIPYARD_DEV_AUTH=1` to the Internet.

[Cloudflare Quick Tunnels](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/) are development-only, have changing hostnames, and do not support SSE. Shipyard's conversation uses WebSockets; arbitrary generated apps that require SSE need a regular named tunnel. Use a named tunnel with stable hostnames for repeated OAuth testing. No tunnel or DNS resource has been created automatically.

## Checks

```powershell
go test ./src/...
cd frontend
npm run lint
npm test
npm run build
```

Real Next.js gateway integration (install template dependencies first):

```powershell
$env:SHIPYARD_TEST_NEXT_PREVIEW='1'
go test ./src/handler/grpc -run TestNextPreviewIntegration -v -count=1
```

GitHub state/PKCE, signed-cookie validation, cross-origin mutation rejection, owner-scoped history, session reuse, preview ticket replay rejection, credential stripping, and WebSocket proxying are covered by automated tests. Real GitHub OAuth and AWS VM provisioning still require their runtime configuration and live validation.
