# Shipyard: Production-Ready Architectural Improvements

> This document details essential architectural improvements to ensure Shipyard is production-ready without stretching the project scope too far. Each item includes the What, Why, and How.

---

## 1. Database Multi-Tenant Isolation & Row-Level Security

**What:** Transition from a single shared Postgres container with database-level separation to a strict **One-Container-Per-Project** model.
**Why:** A single infinite loop or heavy query in one user's generated app can consume all CPU/RAM of a shared container, crashing the database for all active users (noisy neighbor problem). Also, agent-generated code is untrusted; a shared DB risks cross-tenant data leaks if RBAC isn't perfectly configured.
**How:**
*   **Isolation (V1):** The Go orchestrator spins up a dedicated Postgres Docker container for each new project.
*   **Compute Caps (V1.5):** Apply Docker resource limits (e.g., `--memory="256m" --cpus="0.5"`) to each container, natively capping runaway queries.
*   **Lifecycle Management (V2):** Implement a scale-to-zero mechanism where inactive Postgres containers are paused or stopped, and restarted dynamically when the MicroVM resumes.

## 2. File Sync Write Amplification & Debouncing

**What:** Optimize the `inotify`-based file synchronization daemon that pushes changes to S3.
**Why:** Agents generating code and running `npm install` trigger thousands of file writes in milliseconds. Instantly syncing every write to S3 causes massive write amplification, throttles your S3 API limits, increases costs, and results in race conditions (uploading partially written files or lockfiles).
**How:**
*   **Debounce:** The Go sync daemon should aggregate file change events. Wait for a 500ms to 1s idle window (no new writes) before triggering the S3 upload.
*   **Batching:** Upload changed files in parallel chunks rather than sequentially.
*   **Ignore List:** Hardcode rules to ignore transient directories (`node_modules/`, `.next/`, `.cache/`). **Crucially, do NOT ignore the `.git/` directory**; it must be synced so the user's branch state and uncommitted history survive VM suspension. Reconstruct `node_modules` via lockfile hashes on VM resume instead of syncing them.

## 3. MicroVM Zombie Process Management

**What:** Ensure all child processes created by the agent daemon inside the MicroVM are completely terminated when a session ends or restarts.
**Why:** The Go agent daemon executes subprocesses like `opencode run`, `npm run dev`, and linters. If the orchestrator terminates the agent due to a timeout or error, these subprocesses can become "zombies"—orphaned processes that continue consuming RAM and blocking ports (e.g., port 3000), preventing clean VM suspension or future runs.
**How:**
*   Use **Process Groups (PGID)** in the Go daemon.
*   When spawning a command, set `SysProcAttr: &syscall.SysProcAttr{Setpgid: true}`.
*   When terminating, kill the entire process group using a negated PID: `syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)`. This guarantees all nested children (like Node.js workers) die simultaneously.

## 4. WebSocket Backpressure & Log Rate Limiting

**What:** Implement buffer and flow control for real-time streaming logs from the MicroVM to the frontend UI.
**Why:** If a generated app enters an infinite loop logging to `stdout`, it can output tens of thousands of lines per second. Streaming this unmitigated over WebSockets will overwhelm the network socket, freeze the browser's UI thread, and crash the client tab.
**How:**
*   **Buffering:** The Go orchestrator should buffer incoming log lines from the MicroVM.
*   **Chunking & Throttling:** Flush the buffer to the WebSocket client at a maximum rate (e.g., every 100ms or max 50 lines per chunk).
*   **Hard Cap:** If a session's log buffer exceeds a certain size (e.g., 5MB), truncate the older logs or suspend the stream with an "Output truncated" message.

## 5. Caddy Dynamic Routing Scale

**What:** Optimize how Caddy registers new subdomains for deployed apps on LaunchPad.
**Why:** Reloading the entire Caddy JSON configuration via the `/load` API on every deployment becomes a CPU bottleneck at scale and increases deployment latency.
**How (V1 — locked):**
*   **Caddy Admin `@id` (not Redis):** Upsert per-project reverse-proxy routes with `DELETE /id/route-{projectId}` (404 ok) then `POST` onto server routes (not bare `PUT` create); undeploy with `DELETE`. No full `/load`, no Redis `route:` keys.
*   **Redis role:** Rate-limit keys only (`rl:{sub}:{route}`). Do not store host→upstream maps in Redis in V1.
*   **V2 option:** Own a tiny Redis dynamic-upstream module later if Admin `@id` becomes a bottleneck; third-party `caddy-redis-router` remains rejected for V1.

## 6. Egress Security Hardening & Network Isolation

**What:** Restrict outbound internet access from the MicroVMs using strict network namespaces.
**Why:** Giving untrusted AI-generated code full internet access (`INTERNET_EGRESS`) is a vector for crypto-mining, DDoS participation, or data exfiltration. Default-deny networking is necessary for defense-in-depth.
**How:**
*   Use Lambda's `VPC_EGRESS` mode or per-sandbox network namespaces.
*   Attach a Security Group (or iptables) that denies all outbound traffic by default.
*   Explicitly allow outbound HTTPS (port 443) only to necessary registries (npm, PyPI) and authorized LLM API endpoints.
*   **Block Metadata:** Explicitly block access to the cloud metadata endpoint (`169.254.169.254`).

## 7. Context Window Management & Compaction

**What:** Delegate long-running session context management entirely to the Agent CLIs (OpenCode / Codex / Claude Code).
**Why:** A 50-turn conversation with massive file diffs will eventually hit the LLM's token limit. Building custom summarization or context compaction is complex and error-prone, whereas tools like OpenCode and Claude Code have spent years perfecting these algorithms.
**How:**
*   **Offload the Work:** Do not write custom Go logic for this. Simply ensure the Go Orchestrator passes the persistent session ID (or points to the SQLite session database) when invoking the CLIs inside the MicroVM.
*   **Persistence:** Ensure the agent's internal memory files (e.g., `.claude/` or `.opencode/` state) are included in the S3 file sync, so the agent's context and auto-summarization survive VM suspension perfectly.

**What:** Secure storage, injection, and management of user credentials, supporting both API Keys (pay-per-token) and Pro Subscriptions (quota-based).
**Why:** Users who already pay a monthly subscription for Claude Pro or Codex Premium want to use those quotas instead of paying extra for raw API token usage.
**How:**
*   **Dual Authentication Support:**
    *   *Path A (API Keys):* For users using API keys, Shipyard stores the key securely in MongoDB and injects it as an environment variable (e.g., `ANTHROPIC_API_KEY`) on VM start, bypassing logins entirely.
    *   *Path B (Pro Subscriptions):* For users wanting to use their Pro accounts, Shipyard triggers the CLI's "Device Code Flow" (`claude login`) headlessly. It parses the URL and code (e.g., "Enter code ABCD-EFGH at claude.ai/device") and shows it in the Shipyard UI.
*   **Global Config Persistence:** Once the user completes the Device Code flow in their browser, the CLI saves an OAuth token in the VM's home directory (e.g., `~/.claude/config.json`). The Go Orchestrator reads this file, encrypts it, and saves it to the user's global profile in MongoDB.
*   **Seamless Restarts:** On any future MicroVM startup (across any project), the Go Orchestrator decrypts and injects this config file back into the home directory. The user stays logged into their Pro account forever without seeing another login prompt.
*   **Chat History:** Chat history and agent context are scoped per-project (e.g., inside the project's local `.claude/` folder) which is automatically synced to S3 on suspension, preserving context.

## 9. GitHub Integration & Commit Strategy

**What:** Provide GitHub App integration as a persistence layer without spamming commit history.
**Why:** AI agents can produce 30-50 iterations in a single session. Pushing each change clutters git history and triggers unnecessary CI/CD builds.
**How:**
*   **App Selection:** Use a GitHub App (not OAuth) for granular permissions, higher rate limits, and webhook support.
*   **Commit Batching:** Use internal checkpointing in Shipyard's DB during active agent iteration. Perform batched exports to Git every 10 minutes or at task boundaries, using the Git Database API to commit multiple files atomically.
*   **Conflict Resolution:** Treat Git as the source of truth for external edits, pausing to notify users if Shipyard conflicts with upstream changes.

## 10. Multi-Agent Orchestration & Fallback

**What:** Introduce specialized agents using a Supervisor-Worker pattern while maintaining resilience.
**Why:** While OpenCode is the default, switching to Codex for systems engineering or Claude Code for frontend provides optimal results. An agent failure should degrade gracefully rather than collapsing the workflow.
**How:**
*   **Architecture:** Use a custom Go Orchestrator that acts as the Supervisor, delegating to specialized CLI tools (Workers) running in the MicroVM.
*   **Routing:** Employ rule-based routing (by file extension or task keywords) with an LLM classifier fallback.
*   **Resilience:** Apply a circuit breaker pattern—if an agent fails due to timeouts or API errors, fallback to another model (e.g., Claude falls back to GPT-4o-mini).

## 11. JWT Authentication & JWKS Validation

**What:** Secure service-to-service communication using OAuth 2.0 PKCE and RS256 JWTs.
**Why:** Downstream Microservices must efficiently and securely validate the user's identity without relying on stateful sessions or vulnerable symmetric keys.
**How:**
*   Use a JWKS (JSON Web Key Set) endpoint provided by AuthService to cache public keys (with TTL).
*   Enforce `RS256` signature verification, strict claim validation (`exp`, `nbf`, `iss`), and Bearer token format via a standardized Go middleware.
*   Extract `tenant_id` from the verified JWT custom claims for use in RLS queries.

## 12. MicroVM Resource Quotas & DDoS Protection

**What:** Protect platform resources from exhaustion by bounding tenant resource consumption.
**Why:** A runaway agent or a malicious user could overwhelm CPU, memory, API limits, and database connections (noisy neighbor/DDoS).
**How:**
*   **API Gateway:** Implement a Redis-backed token bucket algorithm for rate limiting API requests per tenant.
*   **Hypervisor Limits:** Use cgroups (enforced by Firecracker) to set hard limits on vCPU, max memory (e.g., 1GB), and disk IO.
*   **Timeouts:** Apply strict statement timeouts on Postgres and set a maximum MicroVM lifetime per session.
