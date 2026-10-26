# Shipyard - Platform Spec Sheet
> AI-powered full-stack app generation, execution, and deployment platform

---

## One-Line Description

A platform where a user describes an app in natural language, an AI agent generates and runs the full codebase inside an isolated MicroVM, the user can iterate via chat or by clicking UI elements directly, and deploys the app live with one click.

---

## Core User Flow

1. User signs in via AuthService (OAuth 2.0 PKCE, already built).
2. User creates a new project, picks a stack template.
3. User describes what they want in a chat window.
4. Agent generates code, runs it inside a Lambda MicroVM, streams live output.
5. A live preview URL appears instantly showing the running app.
6. User iterates - either via chat or by clicking a specific UI element and prompting on it.
7. Agent tests, fixes errors, iterates autonomously.
8. User clicks Deploy - app gets a production subdomain via LaunchPad.
9. Optional: push to GitHub via GitHub App integration for version control.

### System Architecture

```mermaid
graph TB
    subgraph Browser [User Browser]
        UI[Next.js Dashboard]
        Iframe[App Preview Iframe]
    end

    subgraph ControlPlane [Control Plane]
        Orch[Go Control Plane Orchestrator]
        Mongo[(MongoDB)]
        Redis[(Redis - Rate Limiting rl: only)]
    end

    subgraph Compute [Compute Sandbox - AWS Lambda MicroVM]
        Daemon[Go Agent Daemon]
        Watch[inotify Sync Daemon]
        App[Next.js App Dev Server]
    end

    subgraph Data [Data & Storage]
        S3[(S3 Bucket)]
        DB[(Postgres Containers - One per DB)]
    end

    subgraph Deploy [LaunchPad Deployment Plane]
        ECR[(AWS ECR)]
        Caddy[Caddy Router - Admin @id]
        Docker[Docker Backend Containers]
    end

    UI -->|Prompts / Settings| Orch
    Orch -->|Decrypt Keys / Launch VM| Compute
    Daemon -->|Runs CLI / Manages Zombies| App
    Watch -->|File Sync (Debounced)| S3
    App -.->|postMessage| Iframe
    Iframe -.->|postMessage| UI
    App -->|Queries| DB
    Orch -->|Provision Container DB| DB
    
    UI -->|Deploy Request| Orch
    Orch -->|Build Docker Image| ECR
    Orch -->|Run Container| Docker
    Orch -->|DELETE+POST @id routes| Caddy
    ```

---

## Platform Components

### 1. Auth & Identity
- **Provider**: AuthService (OAuth 2.0 PKCE, RS256 JWT, JWKS endpoint).
- **Service-to-Service Trust**: The Go Orchestrator and other microservices validate user identity strictly via the JWKS endpoint, caching public keys.
- **Tenant ID**: Extracted from JWT custom claims to scope resources properly.

### 2. Code Execution Layer - Lambda MicroVMs
- AWS Lambda MicroVMs (Firecracker-backed).
- Dedicated HTTPS URL automatically provisioned (`*.lambda-microvm.{region}.on.aws`).
- Suspend/resume up to 8 hours.
- Execution is resource-capped per VM (cgroups enforcing CPU/RAM limits) to prevent DDoS/Noisy Neighbor issues. 
- *(Note: Network egress isolation handled externally by AWS VPC configurations).*

### 3. Database Layer - One Container per Project
- **Isolation Strategy**: The Go Orchestrator spins up a dedicated Postgres Docker container for *each* new project, rather than a shared database.
- **Compute Caps**: Docker resource limits (`--memory`, `--cpus`) natively prevent runaway queries from affecting other projects.
- **Future Scale-to-Zero**: Inactive Postgres containers will be paused when the associated MicroVM suspends.

### 4. Agent Loop & Orchestration (Supervisor-Worker)
- **Multi-Agent Routing**: A custom Go Orchestrator acts as a Supervisor. It intelligently routes tasks to specialized agent CLIs running in the MicroVM (e.g., Claude Code for frontend UI, Codex for backend logic).
- **Resilience**: Implements circuit breakers and model fallbacks (e.g., fallback to Claude 3.5 Haiku if Sonnet fails).
- **Process Management**: The Go Agent Daemon uses Process Groups (PGID) to violently kill zombie subprocesses (like stray Next.js dev servers) when sessions end.
- **Context Management**: Offloaded completely to the Agent CLIs natively (OpenCode/Claude Code). The orchestrator just ensures their hidden memory folders (e.g., `.claude/`) are synced via S3 to survive VM suspension.

### 5. Secrets Management & Dual Authentication
- **At Rest**: API keys and global configurations are stored in MongoDB using AES-256-GCM envelope encryption via AWS KMS.
- **Dual CLI Auth Support**:
  1. **API Keys**: Users input their keys (Anthropic/OpenAI) once in the UI. The Orchestrator decrypts and injects them as env vars (via `tmpfs`) into the MicroVM, bypassing CLI logins.
  2. **Pro Subscriptions**: Users can authenticate via the "Device Code Flow" headlessly. The resulting OAuth token (e.g., `~/.claude/config.json`) is backed up to the user's MongoDB Global Profile and dynamically injected on all future VM startups, keeping the user seamlessly logged in across all projects.

### 6. File Storage / Persistence
- **S3 Tiered Sync**: The source of truth for dormant project state is an S3 bucket (`s3://shipyard-projects/{projectId}/`).
- **Debouncing**: An inotify sync daemon runs inside the MicroVM, aggregating file changes and waiting for a ~500ms idle window before parallelizing chunk uploads to S3, reducing write amplification and API rate limits.
- **Ignore List**: `node_modules/`, `.next/`, `.cache/`. 
- **Critical Include**: `.git/` is ALWAYS synced to preserve branch state, along with `.claude/` for agent memory.

### 7. Real-Time Streaming & WebSocket Backpressure
- **Multiplexing**: Single WebSocket connection with JSON payloads for `agent_thinking`, `build_log`, and `app_stdout`.
- **Backpressure**: The Go Orchestrator buffers incoming logs from the MicroVM and throttles emission (e.g., chunks of 50 lines / 100ms) to prevent infinite loops from freezing the browser UI. Implements hard caps (e.g., 5MB) before truncating the stream.

### 8. Element Picker
- **LocatorJS** (`@locator/webpack-loader` via Next `turbopack.rules`, not custom SWC): Injects `data-locatorjs="/abs/path:line:col"` in development.
- **Iframe postMessage**: Clicking an element in the cross-origin live preview sends flat `shipyard:element_click` `{file,line,col,tag}` (relative path) via validated `postMessage` (`?parentOrigin=`) back to the parent UI for agent context (`Edit ${file}:${line} (${tag}): …`).

### 9. LaunchPad Deployment & Caddy Dynamic Routing
- **Container Deployment**: ECR image builds and Docker backend containers deployed on a standard Docker host. Health checks and auto-restarts managed natively via Docker `on-failure` policies.
- **Zero-Config Routing**: Caddy serves as the TLS edge proxy. Instead of reloading a massive JSON file (`/load`) on every deploy, the orchestrator registers per-project routes via the Caddy Admin API `@id` (idempotent `DELETE` then `POST` onto server routes — not bare `PUT` create; `DELETE /id/route-{projectId}` on undeploy).
- **Instant Deploy**: Upstream dial targets are written as `@id` documents (host → `127.0.0.1:{port}` or `host.docker.internal`). **Redis is not used for routing** — Redis keys are `rl:{sub}:{route}` rate limits only.
- **Rejected for V1**: Redis `route:` keys / third-party `caddy-redis-router` (deferred; see full design).

### 10. GitHub Integration
- **GitHub App**: Implemented as a GitHub App (not OAuth) for granular permissions and webhooks.
- **Commit Batching**: To prevent spamming Git history with hundreds of agent iterations, Shipyard uses an internal database checkpointing system, exporting batched checkpoints to GitHub via the Git Database API every ~10 minutes or at logical task boundaries.

---

## Tech Stack Decisions (Final)

| Component | Technology |
|---|---|
| Auth | AuthService (Go, existing) with JWKS validation |
| Execution | AWS Lambda MicroVMs |
| Primary agent | OpenCode CLI + BYO (Codex, Claude Code, custom APIs) |
| Database | Docker Postgres container (One container per project) |
| Deployment | LaunchPad (Docker backend containers) |
| Object Storage | S3 (Debounced sync) |
| TLS/Routing | Caddy Admin API `@id` (no Redis routes) |
| Rate limits | Redis `rl:{sub}:{route}` only |
| Image Registry | AWS ECR |
| Backend services | Go (Orchestrator, Agent Daemon, Sync Daemon) |
| Frontend | Next.js |
| State/Secrets | MongoDB (AES-256-GCM Encrypted) |