# Shipyard

A Next.js coding workspace with a shadcn chat interface, real OpenCode sessions, a file editor, and embedded previews. LaunchPad deployment is deferred.

## Run locally

Prerequisites: Go 1.25.5 or newer, Node.js 22 or newer, and npm. This local profile uses trusted OS processes, a file-backed control-plane store, and a fake compute adapter. It does not provision AWS, Firecracker, or a working Postgres database.

```powershell
cd frontend
npm ci
cd ..
./scripts/dev-local.ps1
```

Open [Shipyard locally](http://127.0.0.1:3100). The default profile skips login on loopback, runs real OpenCode, and exposes only models currently advertised as anonymous and free. Availability and provider quotas can change.
 
The script builds the API and daemon, installs the pinned OpenCode CLI if needed, starts hidden local processes, and prints their PIDs. Logs are in `.shipyard/logs/`. Stop those specific processes before restarting; the script refuses occupied ports.

## GitHub

GitHub identity, repository import, and publishing use three separate GitHub Apps. Import requests Contents read. Publishing requests Contents write and Repository creation write. Both repository Apps accept only selected-repository installations; each installation token is narrowed to the one chosen repository. No CI/CD, workflows, automatic publication, or developer-account token reuse.

```powershell
node scripts/setup-github.mjs
# Complete the three reviewed registrations at http://127.0.0.1:4311
# Stop the local stack, then:
./scripts/dev-local.ps1 -GitHubAuth
```

The helper writes credentials directly to ignored `.shipyard/github.env` and private-key files. Never commit or share these files. The GitHub profile uses `.shipyard/github-local-state.json`; playground projects and history stay in their original store and are not reassigned to a GitHub user.

Use **Import from GitHub** on the dashboard or **GitHub** inside a project. Install the appropriate App for **Only select repositories**, then connect the same GitHub account used to sign in. See [setup and permission details](docs/github-setup.md).

## Code structure

- `frontend/`: Next.js dashboard, shadcn components, OpenCode event mapping, code editor, preview toolbar, local voice worker.
- `src/handler/`: HTTP/WebSocket API, gRPC daemon API, and lifecycle hooks.
- `src/service/orch/`: project lifecycle, agent sessions, settings, and workspace operations.
- `src/service/github/`: separate repository OAuth, selected-repository verification, bounded import, and explicit Git publishing.
- `src/service/daemon/`: OpenCode adapter, preview processes, and workspace synchronization.
- `src/repo/`: memory, local JSON, and MongoDB stores.
- `templates/`, `proto/`, `gen/`: starter apps and daemon protocol.
- `scripts/`: local setup and verification utilities.

## Landing-page starters

Shipyard includes the Lume Studio starter and imports the 100 [Cento sites](https://github.com/koative/cento) from a pinned revision. `scripts/dev-local.ps1` installs the Cento source before starting the local API, and `scripts/release.ps1` includes it in the release bundle. For a manually started API, run `./scripts/import-cento.ps1` before starting the server.

Local setup and release packaging also build the live demos served on the preview origin. Run `node scripts/build-starter-previews.mjs` after changing a starter to refresh its demo. The Next.js + Postgres demo shows the database-offline state until a project is created and configured.

## Checks

```powershell
go test ./...
go vet ./...
cd frontend
npm run lint
npm test
npm run build
```

The optional database/cloud integration tests need their documented environment flags and actual infrastructure. A passing local suite does not verify a production deployment or real GitHub authorization.

## Documentation

- [Architecture and remaining work](docs/architecture.md)
- [GitHub setup](docs/github-setup.md) and [permission design](docs/github-integration-design.md)
- [Local OpenCode workflow](docs/local-opencode.md)
- [Preview and session boundaries](docs/preview-sessions.md)
- [AI component mapping](docs/ai-component-map.md) and [UX verification](docs/ux-verification.md)

Earlier specifications and deployment/AuthService experiments are historical material in `docs/archive/` and `docs/superpowers/`. Optional MongoDB, Redis, Postgres, object storage, and legacy deployment adapters remain available for later infrastructure work; the default local script does not start them.

Unused components, old auth UI, scratch files and inactive binaries were moved to the ignored recoverable archive `.shipyard/cleanup-2026-10-25/`. User project files and histories are preserved. This cleanup did not create a commit, push, PR, deployment, or CI pipeline.
