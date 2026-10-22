// Package orch coordinates project lifecycle: FakeMicroVM (or future AWS Client),
// daemon gRPC dial with X-aws-proxy-auth, secrets REF injection, and streaming.
//
// Canonical layout (src/):
//
//	src/service/orch/orchestrator.go  — Start/Suspend/Resume/Terminate + Prompt
//	src/service/orch/daemon.go        — DialDaemon + x-aws-proxy-auth metadata
//	src/service/orch/secrets.go       — write .shipyard/secrets.env; POST REF to hooks
//	src/service/microvm               — Client / Fake (no AWS mutate locally)
//	src/handler/hooks                 — daemon lifecycle hooks HTTP
//	src/cmd/shipyard-api/main.go      — wires MicroVM: microvm.NewFake()
//
// Local compute never calls mutating AWS Lambda MicroVM APIs. See
// src/service/microvm/doc.go for the intentional AWS swap checklist.
package orch
