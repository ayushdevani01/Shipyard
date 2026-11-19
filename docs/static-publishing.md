# Static website publishing

React + Vite projects publish from the studio's **Publish** button to
`https://<project-slug>.ship-yard.page`. The dialog shows build output, saved
versions, rollback, and unpublish. GitHub source publishing remains accessible
inside that dialog. Next.js and other server-backed applications are not yet
supported by this flow.

Each build copies saved source into a separate EFS workspace and launches a
fresh Fargate task without an application IAM task role. Project `.env` files,
model credentials, agent state, and existing build output are excluded. The
worker installs dependencies and invokes the Vite build with a root-relative
base and `dist` output. The task must stop completely before artifact capture.

Artifacts and the deployment journal live at `SHIPYARD_PUBLISH_ROOT`, defaulting
to `/var/lib/shipyard/state/published`. Back up this directory with the control
plane's persistent state. Do not place it under the EFS project workspace root.
The static gateway binds only to `127.0.0.1:8090`; Caddy routes wildcard project
hosts there while preserving the dashboard and preview hosts. Existing
Cloudflare wildcard DNS and HTTPS cover these URLs. No Pages project or Worker
is needed. The API enables this gateway in Fargate mode.

Successful builds switch the active version only after artifact validation and
journal persistence. Failed builds keep the previous site live. Rollback swaps
the active version without rebuilding. Unpublish returns HTTP 404 while retaining
saved versions. Stopping the editable workspace leaves the published site live.
API restart marks interrupted builds failed and cleans journaled build tasks.

The initial source limits match workspace recovery: 2 MB per file, 25 MB total,
2,000 files. Static output permits 50 MiB per file, 250 MiB total, 10,000 files;
symlinks and private paths fail validation. Build logs retain the most recent
256 KiB. Versions are retained until explicitly removed by an operator; monitor
state-disk usage. Multiple API instances need a shared transactional publication
store before serving the same journal concurrently.

Routes (authenticated and project-owner scoped):

- `GET /v1/projects/{id}/website`: availability, live version, history, logs.
- `POST /v1/projects/{id}/website`: queue a build; returns HTTP 202.
- `DELETE /v1/projects/{id}/website`: unpublish.
- `POST /v1/projects/{id}/website/{version}/activate`: rollback or republish.

To verify the real build pipeline, compile `./src/cmd/shipyard-publish-probe` for
Linux and run it on the control plane as `shipyard`, with the API's agent
environment and templates directory loaded. It launches three disposable build
tasks and checks update, failure, rollback, unpublish, and stopped-workspace
behavior using an in-memory project and a separate temporary publication store.
It does not alter production users' projects or public deployment state.
