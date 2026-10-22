package orch

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// compactJWE is a realistic RFC7516 compact-serialization-shaped opaque token
// (five base64url segments). Production CreateMicrovmAuthToken returns similar
// opaque JWE strings; Fake returns fake-jwe-* prefixes instead.
const compactJWE = "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0." +
	"Ta6wT3SI0VnYbN0E4eF0wQ." +
	"8IvP_s8V8K3j2Q." +
	"X29yZ2FuaXphdGlvbi1pZC1zaGlweWFyZA." +
	"abc123signature"

func TestMicrovmProxyCredentials_emptyToken_noAuthKey(t *testing.T) {
	t.Parallel()

	creds := microvmProxyCredentials{authToken: ""}
	md, err := creds.GetRequestMetadata(context.Background())
	if err != nil {
		t.Fatalf("GetRequestMetadata: %v", err)
	}
	if _, ok := md["x-aws-proxy-auth"]; ok {
		t.Fatal("expected no x-aws-proxy-auth for empty token")
	}
}

func TestMicrovmProxyCredentials_fakeJWEPassthrough(t *testing.T) {
	t.Parallel()

	const token = "fake-jwe-550e8400-e29b-41d4-a716-446655440000"
	creds := microvmProxyCredentials{authToken: token}
	md, err := creds.GetRequestMetadata(context.Background())
	if err != nil {
		t.Fatalf("GetRequestMetadata: %v", err)
	}
	got, ok := md["x-aws-proxy-auth"]
	if !ok {
		t.Fatal("expected x-aws-proxy-auth metadata key")
	}
	if got != token {
		t.Fatalf("token = %q, want %q unchanged", got, token)
	}
	if len(md) != 1 {
		t.Fatalf("metadata keys = %d, want exactly 1", len(md))
	}
	for key := range md {
		if key != "x-aws-proxy-auth" {
			t.Fatalf("metadata key = %q, want x-aws-proxy-auth (gRPC lowercases headers)", key)
		}
	}
}

func TestMicrovmProxyCredentials_compactJWE_passthrough(t *testing.T) {
	t.Parallel()

	creds := microvmProxyCredentials{authToken: compactJWE}
	md, err := creds.GetRequestMetadata(context.Background())
	if err != nil {
		t.Fatalf("GetRequestMetadata: %v", err)
	}
	got, ok := md["x-aws-proxy-auth"]
	if !ok {
		t.Fatal("expected x-aws-proxy-auth metadata key")
	}
	if got != compactJWE {
		t.Fatalf("token = %q, want compact JWE unchanged", got)
	}
}

type authCapturingHealthServer struct {
	shipyardv1.UnimplementedAgentDaemonServer

	mu       sync.Mutex
	lastAuth []string
}

func (s *authCapturingHealthServer) Health(ctx context.Context, _ *shipyardv1.HealthRequest) (*shipyardv1.HealthReply, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	s.mu.Lock()
	s.lastAuth = append([]string(nil), md.Get("x-aws-proxy-auth")...)
	s.mu.Unlock()
	return &shipyardv1.HealthReply{Ok: true, Version: "test"}, nil
}

func (s *authCapturingHealthServer) capturedAuth() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lastAuth...)
}

func startAuthCaptureDaemon(t *testing.T) (addr string, srv *authCapturingHealthServer, cleanup func()) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	capture := &authCapturingHealthServer{}
	grpcSrv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(grpcSrv, capture)
	go func() {
		_ = grpcSrv.Serve(lis)
	}()

	return lis.Addr().String(), capture, func() {
		grpcSrv.Stop()
		_ = lis.Close()
	}
}

func TestDialDaemon_fakeCreateAuthTokenEndToEnd(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := microvm.NewFake()

	vm, err := fake.Run(ctx, "image-nextjs")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	token, err := fake.CreateAuthToken(ctx, vm.ID, []int{daemonGRPCPort}, time.Hour)
	if err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}
	if !strings.HasPrefix(token, "fake-jwe-") {
		t.Fatalf("token = %q, want fake-jwe- prefix", token)
	}

	addr, capture, cleanup := startAuthCaptureDaemon(t)
	defer cleanup()

	conn, err := DialDaemon(ctx, addr, token)
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	got := capture.capturedAuth()
	if len(got) != 1 {
		t.Fatalf("x-aws-proxy-auth values = %v, want one value from Fake token", got)
	}
	if got[0] != token {
		t.Fatalf("x-aws-proxy-auth = %q, want Fake CreateAuthToken token %q", got[0], token)
	}
}

func TestDialDaemon_attachesAuthMetadata(t *testing.T) {
	t.Parallel()

	addr, capture, cleanup := startAuthCaptureDaemon(t)
	defer cleanup()

	const token = "fake-jwe-dial-daemon-test"
	conn, err := DialDaemon(context.Background(), addr, token)
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	got := capture.capturedAuth()
	if len(got) != 1 {
		t.Fatalf("x-aws-proxy-auth values = %v, want one value", got)
	}
	if got[0] != token {
		t.Fatalf("x-aws-proxy-auth = %q, want %q unchanged", got[0], token)
	}
}

func TestDialDaemon_emptyToken_noAuthMetadata(t *testing.T) {
	t.Parallel()

	addr, capture, cleanup := startAuthCaptureDaemon(t)
	defer cleanup()

	conn, err := DialDaemon(context.Background(), addr, "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	got := capture.capturedAuth()
	if len(got) != 0 {
		t.Fatalf("x-aws-proxy-auth values = %v, want none for empty token", got)
	}
}

func TestDialDaemon_compactJWE_passthrough(t *testing.T) {
	t.Parallel()

	addr, capture, cleanup := startAuthCaptureDaemon(t)
	defer cleanup()

	conn, err := DialDaemon(context.Background(), addr, compactJWE)
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	got := capture.capturedAuth()
	if len(got) != 1 || got[0] != compactJWE {
		t.Fatalf("x-aws-proxy-auth = %v, want %q unchanged", got, compactJWE)
	}
}

func TestParseDaemonTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		addr     string
		wantPort string
		wantTLS  bool
		wantAuth string
	}{
		{addr: "127.0.0.1:50051", wantPort: "", wantTLS: false, wantAuth: "127.0.0.1:50051"},
		{addr: "localhost:50051", wantPort: "", wantTLS: false, wantAuth: "localhost:50051"},
		{addr: "[::1]:50051", wantPort: "", wantTLS: false, wantAuth: "[::1]:50051"},
		{addr: "abc.lambda-microvm.us-east-1.on.aws", wantPort: "50051", wantTLS: true, wantAuth: "abc.lambda-microvm.us-east-1.on.aws:443"},
		{addr: "abc.lambda-microvm.us-east-1.on.aws:443", wantPort: "50051", wantTLS: true, wantAuth: "abc.lambda-microvm.us-east-1.on.aws:443"},
		{addr: "https://abc.lambda-microvm.us-east-1.on.aws", wantPort: "50051", wantTLS: true, wantAuth: "abc.lambda-microvm.us-east-1.on.aws:443"},
		{addr: "not-an-addr", wantPort: "", wantTLS: false, wantAuth: "not-an-addr:50051"},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.addr, func(t *testing.T) {
			t.Parallel()
			got, err := parseDaemonTarget(tc.addr)
			if err != nil {
				t.Fatalf("parseDaemonTarget: %v", err)
			}
			if got.ProxyPort != tc.wantPort {
				t.Fatalf("ProxyPort = %q, want %q", got.ProxyPort, tc.wantPort)
			}
			if got.UseTLS != tc.wantTLS {
				t.Fatalf("UseTLS = %v, want %v", got.UseTLS, tc.wantTLS)
			}
			if got.Authority != tc.wantAuth {
				t.Fatalf("Authority = %q, want %q", got.Authority, tc.wantAuth)
			}
		})
	}
}

func TestPreferDaemonAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		configured string
		endpoint   string
		want       string
	}{
		{name: "https endpoint wins", configured: "127.0.0.1:50051", endpoint: "https://abc.lambda-microvm.us-east-1.on.aws", want: "https://abc.lambda-microvm.us-east-1.on.aws"},
		{name: "bare lambda-microvm wins", configured: "127.0.0.1:50051", endpoint: "abc.lambda-microvm.us-east-1.on.aws", want: "abc.lambda-microvm.us-east-1.on.aws"},
		{name: "configured when fake endpoint", configured: "127.0.0.1:50051", endpoint: "127.0.0.1:50051", want: "127.0.0.1:50051"},
		{name: "endpoint when configured empty", configured: "", endpoint: "127.0.0.1:50051", want: "127.0.0.1:50051"},
		{name: "default port when both empty", configured: "", endpoint: "", want: "127.0.0.1:50051"},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := preferDaemonAddr(tc.configured, tc.endpoint)
			if got != tc.want {
				t.Fatalf("preferDaemonAddr(%q,%q) = %q, want %q", tc.configured, tc.endpoint, got, tc.want)
			}
		})
	}
}

func TestMicrovmProxyCredentials_remoteIncludesProxyPort(t *testing.T) {
	t.Parallel()

	target, err := parseDaemonTarget("abc.lambda-microvm.us-east-1.on.aws:443")
	if err != nil {
		t.Fatal(err)
	}
	creds := microvmProxyCredentials{authToken: "tok", proxyPort: target.ProxyPort, forceH2: target.ForceH2, requireTLS: target.UseTLS}
	md, err := creds.GetRequestMetadata(context.Background())
	if err != nil {
		t.Fatalf("GetRequestMetadata: %v", err)
	}
	if md["x-aws-proxy-auth"] != "tok" {
		t.Fatalf("auth = %q, want tok", md["x-aws-proxy-auth"])
	}
	if md["x-aws-proxy-port"] != "50051" {
		t.Fatalf("port = %q, want 50051", md["x-aws-proxy-port"])
	}
	if md["x-aws-proxy-force-h2"] != "true" {
		t.Fatalf("force-h2 = %q", md["x-aws-proxy-force-h2"])
	}
	if !creds.RequireTransportSecurity() {
		t.Fatal("RequireTransportSecurity = false, want true")
	}
}

type sessionAuthCapturingDaemon struct {
	shipyardv1.UnimplementedAgentDaemonServer

	mu       sync.Mutex
	lastAuth []string
}

func (s *sessionAuthCapturingDaemon) Health(_ context.Context, _ *shipyardv1.HealthRequest) (*shipyardv1.HealthReply, error) {
	return &shipyardv1.HealthReply{Ok: true, Version: "test"}, nil
}

func (s *sessionAuthCapturingDaemon) Session(stream grpc.BidiStreamingServer[shipyardv1.ClientMsg, shipyardv1.ServerMsg]) error {
	md, _ := metadata.FromIncomingContext(stream.Context())
	s.mu.Lock()
	s.lastAuth = append([]string(nil), md.Get("x-aws-proxy-auth")...)
	s.mu.Unlock()

	msg, err := stream.Recv()
	if err != nil {
		return err
	}
	if msg.GetPrompt() == nil {
		return nil
	}
	if err := stream.Send(&shipyardv1.ServerMsg{
		Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "running"},
		},
	}); err != nil {
		return err
	}
	return stream.Send(&shipyardv1.ServerMsg{
		Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "done"},
		},
	})
}

func (s *sessionAuthCapturingDaemon) capturedAuth() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lastAuth...)
}

func startSessionAuthCaptureDaemon(t *testing.T) (addr string, srv *sessionAuthCapturingDaemon) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	capture := &sessionAuthCapturingDaemon{}
	grpcSrv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(grpcSrv, capture)
	go func() {
		_ = grpcSrv.Serve(lis)
	}()
	t.Cleanup(func() {
		grpcSrv.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String(), capture
}

func TestDaemonKeepaliveParams(t *testing.T) {
	t.Parallel()
	if daemonKeepalive.Time < 10*time.Second {
		t.Fatalf("Time = %v, want >= 10s (grpc-go minimum)", daemonKeepalive.Time)
	}
	if daemonKeepalive.Timeout <= 0 {
		t.Fatal("Timeout must be positive")
	}
	if !daemonKeepalive.PermitWithoutStream {
		t.Fatal("PermitWithoutStream must be true for idle MicroVM sessions")
	}
}

func TestDialDaemon_attachesAuthOnSessionStream(t *testing.T) {
	t.Parallel()

	addr, capture := startSessionAuthCaptureDaemon(t)
	const token = "fake-jwe-session-stream"

	conn, err := DialDaemon(context.Background(), addr, token)
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = conn.SendPrompt(ctx, PromptInput{
		Text:     "hello",
		Provider: "claude",
	}, nil)
	if err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}

	got := capture.capturedAuth()
	if len(got) != 1 || got[0] != token {
		t.Fatalf("Session x-aws-proxy-auth = %v, want [%q]", got, token)
	}
}
