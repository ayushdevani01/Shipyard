# LaunchPad Next.js publishing pilot

The existing React/Vite static publisher stays on Shipyard. Selected Next.js
projects publish through LaunchPad, in a separate AWS account, without a
LaunchPad user login. The user first connects the existing Shipyard Publish App
to one initialized private GitHub repository using **Only select repositories**.
No GitHub App registration or webhook changes are required.

## Source and deployment contract

The browser retains one operation UUID across uncertain requests and remounts.
Shipyard claims one active publication per project in Mongo, finalizes a private
source checkpoint, and returns 202. Editor writes and agent mutations share the
snapshot lock. Environment files (including examples), credentials, agent state,
dependencies, generated output, and workflows are excluded. Source executable
bits survive the snapshot.

The worker builds a complete Git tree on `shipyard/publish-<project-uuid>` and
stores the candidate SHA before advancing the ref without force. It refuses an
unrelated/pre-existing branch, pins the repository ID, and reconciles lost ref
responses by comparing the remote head. API restarts recover expired worker
leases; stale workers cannot save over a newer lease. Confirmed source bytes are
removed, and old orphan/terminal checkpoints are swept.

Shipyard sends a signed deployment request with that exact SHA. LaunchPad binds
one integration-only project and deduplicates project/operation IDs in Mongo,
then uses its existing Kafka outbox, dispatcher, Fargate builder, private S3
storage, and Lambda Web Function pipeline. Normal LaunchPad user routes,
private/public checkout, and GitHub push deployment remain separate.

LaunchPad consumes its one-use worker authorization before requesting a short
read-only GitHub token from Shipyard. Shipyard rechecks project ownership, user
connection, selected/private repository membership, and SHA reachability. Its
write token and App private key never leave Shipyard. The callback may bind the
deployment ID before the initial 202 response arrives.

Service calls use the handoff's `shipyard-launchpad-v1` HMAC-SHA256 contract,
32-byte hex-decoded key, audience, exact raw request bytes/path/query, 120-second
clock window, and atomic Mongo nonce claims retained for five minutes. Redirects
are rejected. The callback signs `/v1/internal/launchpad/checkout` while calling
`/api/v1/internal/launchpad/checkout` through Next.js.

## Configuration and release

Shipyard account: `966338433037`, `us-east-1`, instance
`i-05f6282ef19667f57`. Its existing release script installs committed sources
through the release bucket and SSM. LaunchPad account: `990565447483`,
`ap-south-1`, instance `i-048177a50854585ae`, Compose sources at `/opt/launchpad`.
Verify these identities before every rollout; keep both releases reversible.

Shipyard API configuration, delivered through `/shipyard/api.env`:

```dotenv
SHIPYARD_LAUNCHPAD_API_URL=https://api.launch-pad.dev
SHIPYARD_LAUNCHPAD_SECRET=<64 lowercase hex characters; generate privately>
SHIPYARD_LAUNCHPAD_PROJECT_IDS=<one opt-in Next.js project UUID>
SHIPYARD_LAUNCHPAD_STATE_DIR=/var/lib/shipyard/state/launchpad
```

`scripts/push-secrets.ps1` preserves these keys from the existing parameter unless
an explicit local value overrides them. Never rotate unrelated session,
GitHub, database, or envelope encryption credentials for this rollout.

LaunchPad API-only configuration:

```dotenv
SHIPYARD_CHECKOUT_URL=https://ship-yard.page/api/v1/internal/launchpad/checkout
SHIPYARD_LAUNCHPAD_SECRET=<same integration secret>
```

Deploy LaunchPad compatibility first with configuration absent, then Shipyard
with an empty allowlist. Verify existing login, previews, GitHub source publishing,
normal LaunchPad deploys, and legacy static URLs before enabling a single pilot.
The HTTPS integration needs no shared AWS credentials or cross-account IAM.

The first runtime URL is `https://sy-<project-uuid-without-hyphens>.launch-pad.dev`.
Keep the pilot independent of database credentials. Shipyard's loopback Postgres
DSN cannot be used by a LaunchPad Lambda runtime. Branded/custom domains,
Postgres networking, and LaunchPad rollback/unpublish are separate work; those
controls remain hidden for this provider. Existing static controls still work.

To drain, empty the project allowlist while leaving status and the credential
broker configured. Existing accepted operations continue; no new publishes are
accepted. Preserve Mongo, checkpoint state, S3 artifacts, and deployment records
during rollback. Restore previous API images/config and Shipyard's prior release
symlink rather than dropping data or pruning Docker volumes.

## Verification

Local verification covers lost ref/HTTP responses, early callbacks, exact source
replacement/deletions, executable modes, credential revocation/disconnect,
project ownership, duplicate nonces, concurrent Mongo claims, lease fencing,
same-commit retry, and previous-live preservation. The Go-to-Node test uses both
real HTTP services and disposable Mongo; GitHub tokens and build completion are
fixtures. The existing real Kafka restart test uses a mocked ECS endpoint.

Run the test services with LaunchPad's `tests/compose.shipyard.yml`. Optional
Shipyard test variables are `SHIPYARD_TEST_LAUNCHPAD_MONGO`,
`SHIPYARD_TEST_MONGO`, and `SHIPYARD_TEST_LAUNCHPAD_NODE_FIXTURE` (the absolute path
to LaunchPad's `api-server/tests/shipyard-http-fixture.cjs`). All test databases
must be disposable. Run ordinary `go test ./...`, `go vet ./...`, frontend tests
and production build as well as LaunchPad API and reverse-proxy tests.

The live pilot still requires the user's Publish App grant and must verify SSR,
an API route, a static asset, a Server Action, a second update, duplicate request
handling, and a controlled failed build before it is reported complete.

## Production rollout — November 20, 2026

- Shipyard application code `b25988c` is deployed at `ship-yard.page` in release
  `/opt/shipyard/releases/20261119201234`. Both API and UI are active.
- LaunchPad application code `c3aaa83` is deployed in its API and deployment-worker
  containers. The existing services and data volumes were preserved. Reviewed
  differences between live files and baseline `969d46c` were line endings only.
- Matching integration secrets are configured on the APIs; the Shipyard project
  allowlist is **empty**. This is a compatible deployment, not an enabled pilot.
- From the Shipyard host, a signed LaunchPad status request returned 200 and
  replaying its nonce returned 401. From the LaunchPad API container, a correctly
  signed callback through Shipyard's public `/api` route reached authorization
  and returned 403 for a nonexistent job; replay returned 401. Unsigned callbacks
  returned 401. No source credentials were issued by these probes.
- LaunchPad health, existing `vm-smoke-static.launch-pad.dev` and
  `api-test.launch-pad.dev`, and Shipyard's public page returned HTTP 200.
- Previous LaunchPad sources/config and tagged API/worker images are retained at
  `/opt/launchpad/releases/shipyard-c3aaa83-20261119201012`. No Docker volumes were
  pruned. Temporary configuration-transfer objects, including S3 versions, and
  local secret-bearing files were removed.

The current Shipyard user has GitHub **Import** connected, but no **Publish**
connection. Finishing the pilot requires the user to connect “Publish source to
GitHub,” grant **Only select repositories** access to an initialized private test
repository, and identify that repository and a Next.js Shipyard project URL.
Then allowlist that single project and perform the live SSR/API/asset/Server
Action, update, duplicate-request, and failed-build checks above. Those live
build checks have **not** passed yet and general Next.js rollout remains pending.
