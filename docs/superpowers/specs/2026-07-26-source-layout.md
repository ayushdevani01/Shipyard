# Source layout (handler / repo / service)

Go code lives under `src/` with a clean three-layer split. Frontend/templates stay at repo root.

```
src/
├── cmd/
│   ├── shipyard-api/          # control-plane entrypoint
│   └── shipyard-daemon/       # sandbox daemon entrypoint
├── handler/                   # transport adapters only
│   ├── http/                  # REST + WS routes
│   ├── grpc/                  # AgentDaemon gRPC
│   └── hooks/                 # MicroVM lifecycle HTTP
├── repo/                      # persistence
│   ├── store.go               # interfaces + domain models
│   ├── memory.go
│   └── mongo.go
└── service/                   # business logic
    ├── auth/
    ├── agents/                # CP circuit breaker + router
    ├── orch/                  # project/session orchestration
    ├── secrets/
    ├── microvm/
    ├── stream/
    ├── ratelimit/
    ├── postgres/
    ├── deploy/
    ├── github/
    └── daemon/                # in-sandbox services
        ├── agents/            # OpenCode/Codex/Claude runners
        ├── opencode/
        ├── proc/
        └── sync/
```

**Rules**
- `handler` → parse request, call `service`, map response (no DB)
- `service` → business rules; depends on `repo` + other services
- `repo` → Mongo/memory only

Module paths: `github.com/ayushdevani01/shipyard/src/{handler|repo|service}/...`
