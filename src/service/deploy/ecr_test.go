package deploy

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/awscred"
)

func TestSanitizeECRName(t *testing.T) {
	t.Parallel()
	if got := sanitizeECRName("My Project!"); got != "my-project-" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeECRName(""); got != "app" {
		t.Fatalf("empty -> %q", got)
	}
}

func TestRegistryHostFromTag(t *testing.T) {
	t.Parallel()
	got := registryHostFromTag("123.dkr.ecr.us-east-1.amazonaws.com/shipyard/app:latest")
	if got != "123.dkr.ecr.us-east-1.amazonaws.com" {
		t.Fatalf("got %q", got)
	}
}

func TestNewECRBuilderFromEnv(t *testing.T) {
	t.Setenv("SHIPYARD_ECR_REPOSITORY", "")
	if _, ok := NewECRBuilderFromEnv(); ok {
		t.Fatal("expected false")
	}
	t.Setenv("SHIPYARD_ECR_REPOSITORY", "123.dkr.ecr.us-east-1.amazonaws.com/shipyard")
	t.Setenv("SHIPYARD_ECR_PUSH", "false")
	b, ok := NewECRBuilderFromEnv()
	if !ok || b.DoPush {
		t.Fatalf("got %+v ok=%v", b, ok)
	}
	if b.Auth != nil {
		t.Fatal("Auth should be nil when push disabled")
	}
}

func TestNewECRBuilderFromEnvPushWiresAuth(t *testing.T) {
	t.Setenv("SHIPYARD_ECR_REPOSITORY", "123.dkr.ecr.us-east-1.amazonaws.com/shipyard")
	t.Setenv("SHIPYARD_ECR_PUSH", "true")
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIATEST")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("AWS_REGION", "us-east-1")
	b, ok := NewECRBuilderFromEnv()
	if !ok || !b.DoPush {
		t.Fatalf("got %+v ok=%v", b, ok)
	}
	if b.Auth == nil {
		t.Fatal("expected Auth when push + AWS creds set")
	}
}

func TestECRBuilderPushRequiresAuth(t *testing.T) {
	b := &ECRBuilder{
		Repository: "123.dkr.ecr.us-east-1.amazonaws.com/shipyard",
		DoPush:     true,
		Auth:       nil,
	}
	_, err := b.Build(context.Background(), "proj", t.TempDir())
	if err == nil {
		t.Fatal("expected error when DoPush without Auth")
	}
}

func TestECRHTTPAuthGetAuthorizationToken(t *testing.T) {
	token := base64.StdEncoding.EncodeToString([]byte("AWS:super-secret-pass"))
	var gotTarget string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTarget = r.Header.Get("X-Amz-Target")
		if r.Header.Get("Authorization") == "" {
			t.Error("missing Authorization")
		}
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		_, _ = w.Write([]byte(`{"authorizationData":[{"authorizationToken":"` + token + `"}]}`))
	}))
	t.Cleanup(srv.Close)

	auth, err := NewECRHTTPAuth("us-east-1", srv.URL, awscred.Credentials{
		AccessKeyID:     "AKIATEST",
		SecretAccessKey: "secret",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewECRHTTPAuth: %v", err)
	}
	var loggedHost, loggedUser, loggedPass string
	auth.loginFn = func(_ context.Context, host, user, pass string) error {
		loggedHost, loggedUser, loggedPass = host, user, pass
		return nil
	}
	if err := auth.Authorize(context.Background(), "123.dkr.ecr.us-east-1.amazonaws.com"); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if gotTarget != "AmazonEC2ContainerRegistry_V20150921.GetAuthorizationToken" {
		t.Fatalf("X-Amz-Target = %q", gotTarget)
	}
	if loggedHost != "123.dkr.ecr.us-east-1.amazonaws.com" || loggedUser != "AWS" || loggedPass != "super-secret-pass" {
		t.Fatalf("login = host=%q user=%q pass=%q", loggedHost, loggedUser, loggedPass)
	}
}
