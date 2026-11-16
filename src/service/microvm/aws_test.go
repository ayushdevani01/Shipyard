package microvm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAWSRunCreateTokenLifecycle(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	var lastRunBody runMicrovmRequest

	mux.HandleFunc("POST /"+APIVersion+"/microvms", func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&lastRunBody); err != nil {
			t.Errorf("decode run: %v", err)
			http.Error(w, err.Error(), 400)
			return
		}
		_ = json.NewEncoder(w).Encode(microvmAPIResponse{
			MicrovmID: "mvm-1",
			Endpoint:  "abc.lambda-microvm.us-east-1.on.aws",
			ImageArn:  lastRunBody.ImageIdentifier,
			State:     "RUNNING",
		})
	})
	mux.HandleFunc("POST /"+APIVersion+"/microvms/mvm-1/auth-token", func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var req createAuthTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.ExpirationInMinutes < 1 || req.ExpirationInMinutes > 60 {
			http.Error(w, "bad ttl", 400)
			return
		}
		if len(req.AllowedPorts) == 0 {
			http.Error(w, "ports", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(createAuthTokenResponse{
			AuthToken: map[string]string{AuthTokenHeader: "jwe-test-token"},
		})
	})
	mux.HandleFunc("GET /"+APIVersion+"/microvms/mvm-1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(microvmAPIResponse{
			MicrovmID: "mvm-1",
			Endpoint:  "abc.lambda-microvm.us-east-1.on.aws",
			State:     "SUSPENDED",
			ImageArn:  "arn:aws:lambda:us-east-1:1:microvm-image:img",
		})
	})
	mux.HandleFunc("POST /"+APIVersion+"/microvms/mvm-1/suspend", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /"+APIVersion+"/microvms/mvm-1/resume", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("DELETE /"+APIVersion+"/microvms/mvm-1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cli, err := NewAWS(AWSConfig{
		BaseURL:        srv.URL,
		HTTPClient:     srv.Client(),
		RunHookPayload: "REF:.shipyard/secrets.env",
		ImageARN:       "arn:aws:lambda:us-east-1:123456789012:microvm-image:img",
		Region:         "us-east-1",
	})
	if err != nil {
		t.Fatalf("NewAWS: %v", err)
	}

	vm, err := cli.RunProject(t.Context(), "project-a", "nextjs-postgres")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if vm.ID != "mvm-1" || vm.State != StateRunning {
		t.Fatalf("Run vm = %+v", vm)
	}
	if lastRunBody.ImageIdentifier != cli.cfg.ImageARN {
		t.Fatalf("Run image = %q, want %q", lastRunBody.ImageIdentifier, cli.cfg.ImageARN)
	}
	const networkPrefix = "arn:aws:lambda:us-east-1:aws:network-connector:aws-network-connector:"
	if len(lastRunBody.IngressNetworkConnectors) != 1 || lastRunBody.IngressNetworkConnectors[0] != networkPrefix+"HTTP_INGRESS" {
		t.Fatalf("unexpected ingress connectors: %v", lastRunBody.IngressNetworkConnectors)
	}
	if len(lastRunBody.EgressNetworkConnectors) != 1 || lastRunBody.EgressNetworkConnectors[0] != networkPrefix+"INTERNET_EGRESS" {
		t.Fatalf("unexpected egress connectors: %v", lastRunBody.EgressNetworkConnectors)
	}
	if lastRunBody.RunHookPayload != "REF:.shipyard/secrets.env" {
		t.Fatalf("runHookPayload = %q", lastRunBody.RunHookPayload)
	}
	if lastRunBody.MaximumDurationInSeconds != MaxDurationSeconds {
		t.Fatalf("maximumDurationInSeconds = %d, want %d", lastRunBody.MaximumDurationInSeconds, MaxDurationSeconds)
	}
	if lastRunBody.IdlePolicy == nil {
		t.Fatal("idlePolicy missing")
	}
	if lastRunBody.IdlePolicy.MaxIdleDurationSeconds != DefaultMaxIdleDurationSeconds {
		t.Fatalf("maxIdleDurationSeconds = %d, want %d", lastRunBody.IdlePolicy.MaxIdleDurationSeconds, DefaultMaxIdleDurationSeconds)
	}
	if lastRunBody.IdlePolicy.SuspendedDurationSeconds != DefaultSuspendedDurationSeconds {
		t.Fatalf("suspendedDurationSeconds = %d, want %d", lastRunBody.IdlePolicy.SuspendedDurationSeconds, DefaultSuspendedDurationSeconds)
	}
	if vm.Endpoint != "https://abc.lambda-microvm.us-east-1.on.aws" {
		t.Fatalf("Endpoint = %q, want https:// normalized", vm.Endpoint)
	}

	tok, err := cli.CreateAuthToken(t.Context(), vm.ID, []int{50051, 3000}, 30*time.Minute)
	if err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}
	if tok != "jwe-test-token" {
		t.Fatalf("token = %q", tok)
	}

	if err := cli.Suspend(t.Context(), vm.ID); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	got, err := cli.Get(t.Context(), vm.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.State != StateSuspended {
		t.Fatalf("Get state = %s", got.State)
	}
	if err := cli.Resume(t.Context(), vm.ID); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if err := cli.Terminate(t.Context(), vm.ID); err != nil {
		t.Fatalf("Terminate: %v", err)
	}
}

func TestNewAWSRejectsUnsignedRemote(t *testing.T) {
	t.Parallel()
	_, err := NewAWS(AWSConfig{BaseURL: "https://lambda-microvms.us-east-1.amazonaws.com"})
	if err == nil || !strings.Contains(err.Error(), "Signer required") {
		t.Fatalf("err = %v, want Signer required", err)
	}
}

func TestNewAWSRejectsHugeRunHookPayload(t *testing.T) {
	t.Parallel()
	_, err := NewAWS(AWSConfig{
		BaseURL:        "http://127.0.0.1:9",
		RunHookPayload: strings.Repeat("x", MaxRunHookPayloadBytes+1),
	})
	if err == nil {
		t.Fatal("expected payload size error")
	}
}

func TestNewAWSRejectsRawRunHookPayload(t *testing.T) {
	t.Parallel()
	_, err := NewAWS(AWSConfig{
		BaseURL:        "http://127.0.0.1:9",
		RunHookPayload: "OPENAI_API_KEY=sk-secret",
	})
	if err == nil || !strings.Contains(err.Error(), "REF:") {
		t.Fatalf("err = %v, want REF rejection", err)
	}
}

func TestClientFromEnvFakeDefault(t *testing.T) {
	t.Setenv("SHIPYARD_MICROVM_BACKEND", "")
	t.Setenv("SHIPYARD_MICROVM_API_BASE_URL", "")
	cli, mode, err := ClientFromEnv()
	if err != nil {
		t.Fatalf("ClientFromEnv: %v", err)
	}
	if mode != "fake" {
		t.Fatalf("mode = %q", mode)
	}
	if _, ok := cli.(*Fake); !ok {
		t.Fatalf("cli type %T", cli)
	}
}

func TestClientFromEnvAWSUsesLambdaEndpointAndCredentialChain(t *testing.T) {
	t.Setenv("SHIPYARD_MICROVM_BACKEND", "aws")
	t.Setenv("SHIPYARD_MICROVM_API_BASE_URL", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "test-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret")
	client, mode, err := ClientFromEnv()
	if err != nil || mode != "aws" {
		t.Fatalf("ClientFromEnv returned mode %q, error %v", mode, err)
	}
	cfg := client.(*AWS)
	if want := "https://lambda.us-east-1.amazonaws.com"; cfg.base.String() != want {
		t.Fatalf("base URL = %q, want %q", cfg.base, want)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, cfg.base.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.signer.Sign(req, nil); err != nil {
		t.Fatal(err)
	}
	if auth := req.Header.Get("Authorization"); !strings.Contains(auth, "/us-east-1/lambda/aws4_request") {
		t.Fatalf("unexpected signing scope: %q", auth)
	}
}

func TestClientFromEnvAWSDefaultsRunHookREF(t *testing.T) {
	t.Setenv("SHIPYARD_MICROVM_BACKEND", "aws")
	t.Setenv("SHIPYARD_MICROVM_API_BASE_URL", "http://127.0.0.1:9")
	t.Setenv("SHIPYARD_MICROVM_RUN_HOOK_PAYLOAD", "")
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	cli, mode, err := ClientFromEnv()
	if err != nil {
		t.Fatalf("ClientFromEnv: %v", err)
	}
	if mode != "aws" {
		t.Fatalf("mode = %q", mode)
	}
	awsCli, ok := cli.(*AWS)
	if !ok {
		t.Fatalf("cli type %T", cli)
	}
	if awsCli.cfg.RunHookPayload != "REF:.shipyard/secrets.env" {
		t.Fatalf("RunHookPayload = %q, want default REF", awsCli.cfg.RunHookPayload)
	}
}

func TestAWSGetNotFound(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	cli, err := NewAWS(AWSConfig{BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("NewAWS: %v", err)
	}
	_, err = cli.Get(t.Context(), "missing")
	if err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestAWSCreateAuthTokenCapsTTL(t *testing.T) {
	t.Parallel()
	var gotMins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		var req createAuthTokenRequest
		_ = json.Unmarshal(b, &req)
		gotMins = req.ExpirationInMinutes
		_ = json.NewEncoder(w).Encode(createAuthTokenResponse{
			AuthToken: map[string]string{AuthTokenHeader: "t"},
		})
	}))
	t.Cleanup(srv.Close)
	cli, err := NewAWS(AWSConfig{BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("NewAWS: %v", err)
	}
	if _, err := cli.CreateAuthToken(t.Context(), "mvm-1", nil, 2*time.Hour); err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}
	if gotMins != 60 {
		t.Fatalf("expirationInMinutes = %d, want 60", gotMins)
	}
}

func TestNewAWSClampsMaxDuration(t *testing.T) {
	t.Parallel()
	cli, err := NewAWS(AWSConfig{
		BaseURL:                  "http://127.0.0.1:9",
		MaximumDurationInSeconds: MaxDurationSeconds + 1,
	})
	if err != nil {
		t.Fatalf("NewAWS: %v", err)
	}
	if cli.cfg.MaximumDurationInSeconds != MaxDurationSeconds {
		t.Fatalf("MaximumDurationInSeconds = %d, want %d", cli.cfg.MaximumDurationInSeconds, MaxDurationSeconds)
	}
}

func TestNormalizeMicroVMEndpoint(t *testing.T) {
	t.Parallel()
	if got := normalizeMicroVMEndpoint("abc.lambda-microvm.us-east-1.on.aws"); got != "https://abc.lambda-microvm.us-east-1.on.aws" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeMicroVMEndpoint("https://abc.lambda-microvm.us-east-1.on.aws"); got != "https://abc.lambda-microvm.us-east-1.on.aws" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeMicroVMEndpoint("127.0.0.1:50051"); got != "127.0.0.1:50051" {
		t.Fatalf("got %q", got)
	}
}
