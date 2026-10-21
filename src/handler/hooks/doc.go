// Package hooks implements AWS Lambda MicroVM lifecycle HTTP hooks for the
// Shipyard agent daemon (src/cmd/shipyard-daemon).
//
// Paths match the AWS OpenAPI base /aws/lambda-microvms/runtime/v1:
//
//	POST .../run       — deliver runHookPayload (≤4096); non-empty must be REF:<path>
//	POST .../resume
//	POST .../suspend
//	POST .../terminate
//	POST .../ready     — image build
//	POST .../validate  — image build
//	GET  /health       — local readiness probe (src/handler/hooks/server.go)
//
// Listen address: SHIPYARD_HOOKS_LISTEN (fallback SHIPYARD_HOOKS_ADDR). Default
// local bind is 127.0.0.1:9100. Control plane posts via SHIPYARD_HOOKS_ADDR from
// src/service/orch (provisionSecrets → REF:.shipyard/secrets.env).
package hooks
