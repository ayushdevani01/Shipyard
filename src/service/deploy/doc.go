// Package deploy publishes project workspaces behind a public URL.
//
// # Orchestration
//
// [Service] is the [Deployer] implementation. Deploy builds an image, runs a
// container, then registers an edge route; Undeploy stops the container and
// deletes the route. Components are injected as [ImageBuilder], [Runner], and
// [Router].
//
// # Modes (SHIPYARD_DEPLOY_MODE)
//
// [ComponentsFromEnv] selects backends from SHIPYARD_DEPLOY_MODE:
//
//   - fake (default): in-memory [FakeBuilder], [FakeRunner], and [FakeRouter]
//     for unit and mode tests (Last* / count helpers included).
//   - docker: local Docker CLI builder/runner plus [CaddyRouter] against the
//     Caddy Admin API (SHIPYARD_CADDY_ADMIN_URL, SHIPYARD_BASE_DOMAIN,
//     optional SHIPYARD_CADDY_UPSTREAM_HOST). When SHIPYARD_ECR_REPOSITORY is
//     set, the builder is [ECRBuilder] (local build + tag; push only if
//     SHIPYARD_ECR_PUSH=1 after GetAuthorizationToken + docker login).
//
// # Docker path
//
// Images are built and run with the local Docker CLI. Tags default to
// shipyard/{projectId}:latest. Optional ECR path: set SHIPYARD_ECR_REPOSITORY
// to retag for Amazon ECR; remote `docker push` stays opt-in via
// SHIPYARD_ECR_PUSH and always authorizes via ECR GetAuthorizationToken first.
//
// Runner restart policy is Docker `on-failure`. Optional `--env-file` comes from
// SHIPYARD_DEPLOY_ENV_FILE or {SHIPYARD_WORKSPACE_ROOT}/{projectID}/.env.
//
// [CaddyRouter] manages reverse-proxy routes by Caddy Admin @id (no /load):
// upsert = DELETE /id/route-{projectId} (404 ok) then POST the route (with @id)
// onto /config/apps/http/servers/srv0/routes; undeploy = DELETE /id/....
// Upstream dial targets use 127.0.0.1 by default; set
// SHIPYARD_CADDY_UPSTREAM_HOST=host.docker.internal when the edge proxy runs in
// Compose and must reach ports published on the host (compose maps
// host.docker.internal via extra_hosts host-gateway).
//
// If SetRoute fails after Run succeeds, [Service.Deploy] stops the container so
// a failed edge registration cannot leave an orphaned publish.
package deploy
