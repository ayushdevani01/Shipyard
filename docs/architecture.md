# Shipyard architecture

This describes the current local stack. A Go package is a module, not a separate microservice: the API and preview gateway share one process; gRPC and lifecycle hooks share the daemon process. No Firecracker instance or cloud deployment is running in this profile.

```mermaid
flowchart TB
  subgraph Browser[Browser]
    UI[shadcn workspace UI]
    Voice[Local Whisper worker]
    Frame[Embedded preview and element picker]
    UI <--> Voice
    UI <--> Frame
  end
  Next[Next.js dashboard server :3100]
  subgraph Control[Go API process]
    API[HTTP API and WebSockets :8088]
    Orch[Auth, projects, chats and orchestration]
    GH[GitHub identity / import / publish modules]
    Gateway[Preview gateway :8089]
    API --> Orch
    API --> GH
  end
  subgraph Worker[Go daemon process]
    RPC[gRPC :50051]
    Hooks[Lifecycle hooks :9100]
    Bridge[OpenCode adapter and preview manager]
    RPC --> Bridge
    Hooks --> Bridge
  end
  OC[Private OpenCode server - dynamic port]
  App[Project Next.js dev server - dynamic port]
  Store[(Local JSON control-plane store)]
  Files[(Workspace source and native OpenCode session state)]
  Models[External free model provider]
  GitHub[GitHub - three Apps and Git APIs]
  UI <--> Next
  Next <--> API
  Orch <--> Store
  Orch <--> RPC
  Orch --> Hooks
  Bridge <--> OC
  Bridge --> App
  OC <--> Files
  OC <--> Models
  Orch <--> Files
  App --> Files
  Frame <--> Gateway
  Gateway <--> App
  GH <--> Store
  GH <--> GitHub
```

## Ownership and session lifetime

Project metadata, Shipyard chat/session IDs, canonical streamed history, attachment metadata, and encrypted user connections belong to the control plane. Code lives in each project workspace. Native OpenCode session state is retained under that project's `.opencode/shipyard-sessions/` directories. Multiple chats share project files but keep separate native sessions. Only one run per project is allowed at a time to avoid concurrent edits.

The daemon runs OpenCode privately and translates its native events and snapshots through Shipyard's existing API to the shadcn components. Read-only child-session views expose subagent activity. Plan, reasoning, edits, diffs, tool results and pending-input forms come from the native stream and reconciliation. OpenCode remains the agent engine.

The preview gateway forwards HTTP, streaming and WebSocket traffic to each dev server. Preview tickets gate access. The dashboard validates the preview iframe origin and window before accepting picker events. The starter bridge maps multi-selection to source locations and attaches them to chat prompts.

Local voice transcription runs in a browser worker. Model downloads and device support are required, while audio inference stays local. The free-only model catalog is provider-controlled; anonymous availability is not a guaranteed token allowance supplied by Shipyard.

## Optional infrastructure, not started by the local script

| Component | Existing role | Current local substitute |
| --- | --- | --- |
| MongoDB | Durable project, session, history, secrets and GitHub connections | Ignored JSON file |
| Redis | Shared rate limits | In-process limiter |
| Postgres | Per-project database and role | Metadata-only memory provisioner; no working DB |
| MinIO / S3 | Workspace synchronization and snapshots | Workspace on local disk |
| AWS KMS | Envelope key wrapping | Development key; random configured key in GitHub profile |
| Compute provider | Isolated runtime lifecycle | Fake lifecycle adapter and trusted host processes |
| Caddy / custom preview domains | Production preview ingress | Loopback preview gateway |

Legacy AuthService, Codex/Claude adapters and Docker deployment experiments are not part of the current local user flow. Their historical documents are not the source of truth for this architecture. LaunchPad is deliberately not integrated yet. GitHub import/publish does not configure CI/CD.

## Remaining work

1. The three GitHub Apps are registered with verified minimal permissions; live Identity OAuth passed. Install only the selected repositories and verify live import, private repo creation and publishing. Add organization creation only if needed; import supports organization-selected repos already.
2. Add source-aware picker instrumentation to imported applications without overwriting their layouts; monorepos and Git LFS remain unsupported.
3. Production compute isolation, start/stop/suspend recovery, resource quotas, idle shutdown, durable workspace storage and billing. Local OS processes are not a tenant sandbox.
4. Durable production databases/backups, real Postgres provisioning tests, KMS, distributed OAuth/token refresh coordination, and load/abuse testing. Mongo/Redis/Postgres/object-store integrations require separate environment-backed verification.
5. Production GitHub HTTPS callbacks and separate preview hostnames/cookie boundaries, shared-preview policy and custom domains.
6. Paid model/token budgets if Shipyard funds usage; anonymous free models can change or be rate-limited.
7. Physical microphone permission/device testing in the embedded browser. File-based local transcription was verified previously.
8. LaunchPad deployment integration at the end.

## Cleanup recovery

Unused UI/auth source, inactive binaries, old logs and scratch files were moved into `.shipyard/cleanup-2026-10-25/`. `source-before.zip` and `git-config-before` preserve the original source/config. No user workspace, conversation history, provider credentials or repository changes were discarded. Moving files into this same-disk archive does not reclaim disk space.
