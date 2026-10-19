// Package microvm abstracts Lambda MicroVM lifecycle for the control plane.
//
// Local development uses Fake (in-memory, no AWS calls). Production swaps via
// ClientFromEnv (SHIPYARD_MICROVM_BACKEND=aws) to the HTTP + SigV4 client that
// implements the same Client interface (API version 2025-09-09). See the swap
// checklist below and docs/research/grpc_lambda_microvm_verifier.md.
//
// # Client ↔ AWS Lambda MicroVM API
//
// The Client interface in client.go maps to AWS Lambda MicroVM control-plane APIs
// (service prefix lambda-microvms, API version 2025-09-09). IAM actions use the
// lambda:RunMicrovm, lambda:GetMicrovm, … namespace.
//
//	Interface method     AWS API / CLI                    Notes
//	----------------     -----------------------------    -----
//	Run                  RunMicrovm                       imageID → imageIdentifier; returns microvmId + endpoint HTTPS URL
//	CreateAuthToken      CreateMicrovmAuthToken           ports → allowedPorts; ttl → expirationInMinutes (max 60)
//	Suspend              SuspendMicrovm
//	Resume               ResumeMicrovm
//	Terminate            TerminateMicrovm                 HTTP DELETE (not POST)
//	Get                  GetMicrovm                       state PENDING|RUNNING|SUSPENDED|TERMINATED ↔ package State
//	CreateImage*         CreateMicrovmImage               S3 Dockerfile ZIP (§9.22); *ImageClient on *AWS
//	GetImage*            GetMicrovmImage
//	DeleteImage*         DeleteMicrovmImage
//
// AWS docs:
//   - RunMicrovm: https://docs.aws.amazon.com/lambda/latest/microvm-api/API_RunMicrovm.html
//   - CreateMicrovmAuthToken: https://docs.aws.amazon.com/lambda/latest/microvm-api/API_CreateMicrovmAuthToken.html
//   - Lifecycle: https://docs.aws.amazon.com/lambda/latest/dg/microvms-networking.html
//
// # Auth token (JWE)
//
// CreateMicrovmAuthToken returns authToken as a string map. Use the value at key
// "X-aws-proxy-auth" as the bearer token on every request to the MicroVM endpoint.
//
// Fake.CreateAuthToken returns synthetic tokens prefixed fake-jwe- (no encryption).
//
// The orchestrator passes tokens to orch.DialDaemon, which attaches them as gRPC
// outgoing metadata x-aws-proxy-auth (lowercase) via grpc.WithPerRPCCredentials
// so every RPC (Health, Session) gets the header automatically.
//
// Token constraints on AWS: expirationInMinutes 1–60; allowedPorts must include
// the target port (50051 for daemon gRPC, 3000 for preview app). Lambda strips
// X-aws-proxy-* headers before forwarding to the in-VM listener.
//
// # Endpoint and gRPC dial
//
// Local (Fake):
//   - Control plane dials SHIPYARD_DAEMON_ADDR (default 127.0.0.1:50051).
//   - orch.DialDaemon uses grpc.WithTransportCredentials(insecure); no proxy headers
//     required for a bare local daemon, but Fake still mints tokens and orch sends them.
//
// AWS:
//   - RunMicrovm (and GetMicrovm) return endpoint as a bare host
//     ({id}.lambda-microvm.{region}.on.aws). The AWS client normalizes to https://;
//     orch.preferDaemonAddr stores that as project DaemonAddr.
//   - orch.DialDaemon selects TLS for https:// and *.lambda-microvm.* hosts (dial :443),
//     sets gRPC metadata x-aws-proxy-port=50051 and x-aws-proxy-force-h2=true.
//   - Mint a fresh token before each dial/reconnect; refresh before 60-minute TTL.
//
// Wiring today: src/cmd/shipyard-api/main.go uses microvm.ClientFromEnv()
// (default Fake). Set SHIPYARD_MICROVM_BACKEND=aws + credentials for the
// docs-faithful HTTP client (Signer required for non-loopback hosts).
//
// # Lifecycle hooks (daemon, not Client)
//
// Hooks are HTTP routes on the agent daemon, invoked by Lambda during MicroVM lifecycle.
// Shipyard implements the AWS OpenAPI paths (see src/handler/hooks/server.go):
//
//	/aws/lambda-microvms/runtime/v1/run
//	/aws/lambda-microvms/runtime/v1/resume
//	/aws/lambda-microvms/runtime/v1/suspend
//	/aws/lambda-microvms/runtime/v1/terminate
//	/aws/lambda-microvms/runtime/v1/ready      (image build)
//	/aws/lambda-microvms/runtime/v1/validate   (image build)
//
// Local dev: orch.provisionSecrets POSTs to SHIPYARD_HOOKS_ADDR + /run with JSON
// {microvmId, runHookPayload} where runHookPayload is always a short REF
// (e.g. REF:.shipyard/secrets.env), never raw KEY=value dumps (≤4096, §9.22).
// On AWS, the same ref string is passed via RunMicrovm.runHookPayload and Lambda
// delivers it to /run inside the VM.
//
// Hook listen port is image-configured (AWS examples often use 9000). Shipyard local
// default is 9100 — do not conflate hook port with app ingress (8080 default) or
// daemon gRPC (50051).
//
// # Environment variables
//
//	Variable                        Role
//	----------                      ----
//	SHIPYARD_MICROVM_BACKEND        fake (default) | aws
//	SHIPYARD_MICROVM_API_BASE_URL   optional; default https://lambda-microvms.{region}.amazonaws.com
//	SHIPYARD_MICROVM_RUN_HOOK_PAYLOAD optional ≤4096 for RunMicrovm body
//	AWS_ACCESS_KEY_ID / SECRET…     required for non-loopback aws backend (SigV4)
//	AWS_REGION / AWS_DEFAULT_REGION region for base URL + SigV4 (default us-east-1)
//	SHIPYARD_HOOKS_LISTEN           Daemon bind address (host:port) for hooks HTTP server
//	SHIPYARD_HOOKS_ADDR             Base URL advertised to control plane for POST /run
//	                                (scheme + host + port; path is appended in orch)
//	SHIPYARD_DAEMON_ADDR            Control-plane gRPC dial target in local/Fake mode only
//	SHIPYARD_DAEMON_GRPC            Daemon-side gRPC bind (src/cmd/shipyard-daemon)
//
// Daemon resolves listen via SHIPYARD_HOOKS_LISTEN, falling back to SHIPYARD_HOOKS_ADDR
// with scheme/path stripped. Control plane reads SHIPYARD_HOOKS_ADDR only.
//
// # Swap checklist (intentional AWS cutover only)
//
// The Fake→AWS Client, CreateMicrovmImage HTTP APIs, ClientFromEnv, preferDaemonAddr,
// and DialDaemon TLS paths are already implemented. Do not run mutating AWS CLI
// (run-microvm, create-microvm-image, terminate-microvm, etc.) until cutover is
// deliberate and IAM/network prerequisites exist.
//
// Remaining cutover work:
//  1. Set SHIPYARD_MICROVM_BACKEND=aws + AWS creds + (optional) SHIPYARD_MICROVM_API_BASE_URL.
//  2. Map project Template → real imageIdentifier / ARN (CreateImage is library-only until wired).
//  3. ClientFromEnv defaults RunHookPayload to REF:.shipyard/secrets.env (§9.22);
//     NewAWS rejects non-REF payloads. Local Fake still posts REF via
//     orch.provisionSecrets → SHIPYARD_HOOKS_ADDR /run.
//  4. Confirm persisted DaemonAddr is the MicroVM endpoint (preferDaemonAddr already prefers it).
//  5. Ensure MicroVM image registers hooks on the configured port with paths above.
//  6. Re-test suspend/resume/terminate; gRPC streams do not survive suspend — redial
//     with a fresh token after ResumeMicrovm (see grpc_lambda_microvm_verifier.md).
//
// Fake behavior reference: fake.go (in-memory state machine, no network I/O).
package microvm
