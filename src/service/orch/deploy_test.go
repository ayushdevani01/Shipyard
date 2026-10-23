package orch_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/deploy"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

type stubDeployer struct {
	mu      sync.Mutex
	lastID  string
	lastDir string
	fail    error
}

func (s *stubDeployer) Deploy(_ context.Context, projectID, workDir string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID = projectID
	s.lastDir = workDir
	if s.fail != nil {
		return "", s.fail
	}
	return fmt.Sprintf("https://deploy.test/%s", projectID), nil
}

func (s *stubDeployer) Undeploy(_ context.Context, projectID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.lastID = projectID
	return nil
}

var _ deploy.Deployer = (*stubDeployer)(nil)

func testOrchestratorWithOpts(t *testing.T, daemonAddr string, deployer deploy.Deployer, webhookSecret []byte) *orch.Orchestrator {
	t.Helper()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	return orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   repoTemplatesDir(t),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		DaemonAddr:     daemonAddr,
		Deployer:       deployer,
		WebhookSecret:  webhookSecret,
	})
}

func TestDeployGetStatusUndeploy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dep := &stubDeployer{}
	o := testOrchestratorWithOpts(t, "", dep, nil)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Deploy Me", Slug: "deploy-me", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	status, err := o.GetDeployStatus(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetDeployStatus: %v", err)
	}
	if status.Status != "none" || status.DeployURL != "" {
		t.Fatalf("status = %+v, want none", status)
	}

	url, err := o.DeployProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("DeployProject: %v", err)
	}
	wantURL := fmt.Sprintf("https://deploy.test/%s", p.ID)
	if url != wantURL {
		t.Fatalf("DeployProject url = %q, want %q", url, wantURL)
	}
	if dep.lastID != p.ID {
		t.Fatalf("deployer projectID = %q, want %q", dep.lastID, p.ID)
	}
	if dep.lastDir != o.ProjectWorkspace(p.ID) {
		t.Fatalf("deployer workDir = %q, want %q", dep.lastDir, o.ProjectWorkspace(p.ID))
	}

	status, err = o.GetDeployStatus(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetDeployStatus after deploy: %v", err)
	}
	if status.Status != "deployed" || status.DeployURL != wantURL || status.URL != wantURL {
		t.Fatalf("status = %+v, want deployed %s", status, wantURL)
	}

	if err := o.UndeployProject(ctx, "dev-user", "dev", p.ID); err != nil {
		t.Fatalf("UndeployProject: %v", err)
	}
	status, err = o.GetDeployStatus(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetDeployStatus after undeploy: %v", err)
	}
	if status.Status != "none" || status.DeployURL != "" {
		t.Fatalf("status after undeploy = %+v, want none", status)
	}
}

func TestDeployProjectRequiresDeployer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")
	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "No Dep", Slug: "no-dep", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := o.DeployProject(ctx, "dev-user", "dev", p.ID); err == nil {
		t.Fatal("expected error when deployer nil")
	}
	if err := o.UndeployProject(ctx, "dev-user", "dev", p.ID); err == nil {
		t.Fatal("expected undeploy error when deployer nil")
	}
}

func TestHandleGitHubWebhookSignature(t *testing.T) {
	t.Parallel()

	secret := []byte("whsec-test")
	o := testOrchestratorWithOpts(t, "", nil, secret)

	payload := []byte(`{"action":"ping"}`)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if err := o.HandleGitHubWebhook(payload, sig); err != nil {
		t.Fatalf("HandleGitHubWebhook valid: %v", err)
	}
	if err := o.HandleGitHubWebhook(payload, "sha256=deadbeef"); !errors.Is(err, githubapp.ErrInvalidSignature) {
		t.Fatalf("invalid sig err = %v, want ErrInvalidSignature", err)
	}

	oNoSecret := testOrchestrator(t, "")
	if err := oNoSecret.HandleGitHubWebhook(payload, sig); !errors.Is(err, githubapp.ErrInvalidSignature) {
		t.Fatalf("empty secret err = %v, want ErrInvalidSignature", err)
	}
}
