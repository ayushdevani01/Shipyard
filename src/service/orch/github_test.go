package orch_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func testPrivateKeyPEM(t *testing.T) []byte {
	t.Helper()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

type gitAPIMock struct {
	t            *testing.T
	mu           sync.Mutex
	installToken string
	parentSHA    string
}

func newGitAPIMock(t *testing.T, installToken, parentSHA string) (*gitAPIMock, *httptest.Server) {
	t.Helper()

	m := &gitAPIMock{t: t, installToken: installToken, parentSHA: parentSHA}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return m, srv
}

func (m *gitAPIMock) handle(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()

	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(r.URL.Path, "/app/installations/") {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":      m.installToken,
			"expires_at": "2030-01-01T00:00:00Z",
		})
		return
	}

	if auth != "Bearer "+m.installToken {
		m.t.Errorf("git request Authorization = %q, want installation token", auth)
	}

	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": map[string]string{"sha": m.parentSHA},
		})
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/git/commits/"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tree": map[string]string{"sha": "base-tree"},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/blobs"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "blob-sha"})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/trees"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "tree-new"})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/commits"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "commit-new"})
	case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/git/refs/heads/"):
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
		body, _ := io.ReadAll(r.Body)
		if len(body) == 0 {
			m.t.Error("create ref: empty body")
		}
		w.WriteHeader(http.StatusCreated)
	default:
		m.t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}
}

func testOrchestratorWithGitHub(t *testing.T, gh *githubapp.App) (*orch.Orchestrator, repo.Store) {
	t.Helper()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	st := repo.NewMemoryStore()
	return orch.New(orch.Config{
		Store:         st,
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		Hub:           stream.NewHub(),
		Envelope:      secrets.NewEnvelope(kms),
		GitHub:        gh,
		Templates:     orch.DefaultTemplates(),
		TemplatesDir:  repoTemplatesDir(t),
		WorkspaceRoot: t.TempDir(),
	}), st
}

func testGitHubApp(t *testing.T) (*githubapp.App, *httptest.Server) {
	t.Helper()

	_, srv := newGitAPIMock(t, "ghs_orch", "base-commit")
	app, err := githubapp.New(githubapp.Config{
		AppID:         99,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("githubapp.New: %v", err)
	}
	return app, srv
}

func TestConnectGitHubSavesConnection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o, _ := testOrchestratorWithGitHub(t, nil)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "GH", Slug: "gh-proj", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	connected, err := o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 4242, "acme-corp", "demo-repo", "main")
	if err != nil {
		t.Fatalf("ConnectGitHub: %v", err)
	}
	if connected.GitHubInstallationID != 4242 {
		t.Fatalf("GitHubInstallationID = %d, want 4242", connected.GitHubInstallationID)
	}
	if connected.GitHubOwner != "acme-corp" || connected.GitHubRepo != "demo-repo" || connected.GitHubBranch != "main" {
		t.Fatalf("github fields = %+v", connected)
	}

	got, err := o.GetProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.GitHubInstallationID != 4242 || got.GitHubOwner != "acme-corp" {
		t.Fatalf("persisted github fields = %+v", got)
	}
}

func TestGitHubOpsScopedByOwnerSub(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, st := testOrchestratorWithGitHub(t, gh)

	p, err := o.CreateProject(ctx, "owner-a", "dev", orch.CreateProjectInput{
		Name: "Scoped", Slug: "gh-scoped", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if _, err := o.ConnectGitHub(ctx, "owner-b", "dev", p.ID, 1, "acme", "repo", "main"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("ConnectGitHub cross-owner = %v, want ErrNotFound", err)
	}
	if _, err := o.GitHubPush(ctx, "owner-b", "dev", p.ID, orch.GitHubPushInput{
		InstallationID: 1, Owner: "acme", Repo: "repo",
	}); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("GitHubPush cross-owner = %v, want ErrNotFound", err)
	}
	if err := o.ExportAtBoundary(ctx, "owner-b", p.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("ExportAtBoundary cross-owner = %v, want ErrNotFound", err)
	}

	if _, err := o.ConnectGitHub(ctx, "", "dev", p.ID, 1, "acme", "repo", "main"); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub ConnectGitHub = %v, want ErrInvalidInput", err)
	}
	if _, err := o.GitHubPush(ctx, "", "dev", p.ID, orch.GitHubPushInput{
		InstallationID: 1, Owner: "acme", Repo: "repo",
	}); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub GitHubPush = %v, want ErrInvalidInput", err)
	}
	if err := o.ExportAtBoundary(ctx, "", p.ID); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub ExportAtBoundary = %v, want ErrInvalidInput", err)
	}

	if _, err := o.ConnectGitHub(ctx, "owner-a", "dev", p.ID, 42, "acme", "repo", "main"); err != nil {
		t.Fatalf("ConnectGitHub owner-a: %v", err)
	}
	got, err := st.GetProject(ctx, "owner-a", p.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.GitHubInstallationID != 42 {
		t.Fatalf("GitHubInstallationID = %d, want 42", got.GitHubInstallationID)
	}
}

func TestExportAtBoundaryUnregistersWhenUnlinked(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, st := testOrchestratorWithGitHub(t, gh)
	ap := orch.NewAutoPush(o, time.Hour)
	o.SetAutoPush(ap)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Unlink", Slug: "gh-unlink", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 1, "acme", "repo", "main"); err != nil {
		t.Fatalf("ConnectGitHub: %v", err)
	}
	if ap.RegisteredCount() != 1 {
		t.Fatalf("RegisteredCount = %d, want 1 after connect", ap.RegisteredCount())
	}

	p.GitHubInstallationID = 0
	p.GitHubOwner = ""
	p.GitHubRepo = ""
	if err := st.UpdateProject(ctx, "dev-user", p); err != nil {
		t.Fatalf("UpdateProject unlink: %v", err)
	}

	if err := o.ExportAtBoundary(ctx, "dev-user", p.ID); err != nil {
		t.Fatalf("ExportAtBoundary: %v", err)
	}
	if ap.RegisteredCount() != 0 {
		t.Fatalf("RegisteredCount = %d, want 0 after unlink", ap.RegisteredCount())
	}
}

func TestConnectGitHubRejectsInvalidTarget(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o, _ := testOrchestratorWithGitHub(t, nil)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "GH", Slug: "gh-invalid", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	_, err = o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 0, "acme", "repo", "main")
	if err == nil {
		t.Fatal("expected error for missing installation id")
	}

	_, err = o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 1, "Bad Owner", "repo", "main")
	if err == nil {
		t.Fatal("expected error for invalid owner")
	}
}

func TestGitHubPushUsesCommitSHAAndSeq(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, _ := testOrchestratorWithGitHub(t, gh)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Push", Slug: "gh-push", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	ws := o.ProjectWorkspace(p.ID)
	if err := os.WriteFile(filepath.Join(ws, "snapshot.txt"), []byte("v1"), 0o644); err != nil {
		t.Fatalf("write workspace file: %v", err)
	}

	cp1, err := o.GitHubPush(ctx, "dev-user", "dev", p.ID, orch.GitHubPushInput{
		InstallationID: 9001,
		Owner:          "shipyard",
		Repo:           "workspace",
		Branch:         "main",
		Message:        "first push",
	})
	if err != nil {
		t.Fatalf("GitHubPush: %v", err)
	}
	if cp1.Seq != 1 {
		t.Fatalf("first checkpoint Seq = %d, want 1", cp1.Seq)
	}
	if cp1.SnapshotRef == nil || *cp1.SnapshotRef != "commit-new" {
		t.Fatalf("SnapshotRef = %v, want commit-new", cp1.SnapshotRef)
	}

	if err := os.WriteFile(filepath.Join(ws, "snapshot.txt"), []byte("v2"), 0o644); err != nil {
		t.Fatalf("write workspace file: %v", err)
	}

	cp2, err := o.GitHubPush(ctx, "dev-user", "dev", p.ID, orch.GitHubPushInput{
		InstallationID: 9001,
		Owner:          "shipyard",
		Repo:           "workspace",
		Message:        "second push",
	})
	if err != nil {
		t.Fatalf("GitHubPush second: %v", err)
	}
	if cp2.Seq != 2 {
		t.Fatalf("second checkpoint Seq = %d, want 2", cp2.Seq)
	}
}

func TestGitHubPushRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, _ := testOrchestratorWithGitHub(t, gh)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Bad", Slug: "gh-bad", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	_, err = o.GitHubPush(ctx, "dev-user", "dev", p.ID, orch.GitHubPushInput{
		InstallationID: 1,
		Owner:          "not slug!",
		Repo:           "repo",
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestExportAtBoundaryNoOpWithoutConnection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, st := testOrchestratorWithGitHub(t, gh)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "NoGH", Slug: "no-gh", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if err := o.ExportAtBoundary(ctx, "dev-user", p.ID); err != nil {
		t.Fatalf("ExportAtBoundary: %v", err)
	}

	cps, err := st.ListCheckpointsByProject(ctx, "dev-user", p.ID)
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(cps) != 0 {
		t.Fatalf("checkpoints = %d, want 0", len(cps))
	}
}

func TestExportAtBoundaryNoOpWithoutGitHubApp(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o, st := testOrchestratorWithGitHub(t, nil)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "NoApp", Slug: "no-app", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if _, err := o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 1, "acme", "repo", "main"); err != nil {
		t.Fatalf("ConnectGitHub: %v", err)
	}

	if err := o.ExportAtBoundary(ctx, "dev-user", p.ID); err != nil {
		t.Fatalf("ExportAtBoundary: %v", err)
	}

	cps, err := st.ListCheckpointsByProject(ctx, "dev-user", p.ID)
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(cps) != 0 {
		t.Fatalf("checkpoints = %d, want 0", len(cps))
	}
}

func TestExportAtBoundaryPushesWhenConnected(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gh, _ := testGitHubApp(t)
	o, st := testOrchestratorWithGitHub(t, gh)

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Export", Slug: "gh-export", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if _, err := o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 9001, "shipyard", "workspace", "main"); err != nil {
		t.Fatalf("ConnectGitHub: %v", err)
	}

	ws := o.ProjectWorkspace(p.ID)
	if err := os.WriteFile(filepath.Join(ws, "boundary.txt"), []byte("export"), 0o644); err != nil {
		t.Fatalf("write workspace file: %v", err)
	}

	if err := o.ExportAtBoundary(ctx, "dev-user", p.ID); err != nil {
		t.Fatalf("ExportAtBoundary: %v", err)
	}

	cps, err := st.ListCheckpointsByProject(ctx, "dev-user", p.ID)
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(cps) != 1 {
		t.Fatalf("checkpoints = %d, want 1", len(cps))
	}
	if cps[0].SnapshotRef == nil || *cps[0].SnapshotRef != "commit-new" {
		t.Fatalf("SnapshotRef = %v, want commit-new", cps[0].SnapshotRef)
	}
}

func TestPromptTriggersExportWhenGitHubConnected(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	gh, _ := testGitHubApp(t)

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	st := repo.NewMemoryStore()
	o := orch.New(orch.Config{
		Store:          st,
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		GitHub:         gh,
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   repoTemplatesDir(t),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		DaemonAddr:     daemonAddr,
	})

	ctx := context.Background()
	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "PromptGH", Slug: "prompt-gh", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if _, err := o.ConnectGitHub(ctx, "dev-user", "dev", p.ID, 9001, "shipyard", "workspace", "main"); err != nil {
		t.Fatalf("ConnectGitHub: %v", err)
	}

	if _, err := o.StartProject(ctx, "dev-user", "dev", p.ID); err != nil {
		t.Fatalf("StartProject: %v", err)
	}

	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	done := make(chan struct{}, 1)
	o.Hub().Subscribe(sess.ID, &collectWriter{done: done})

	if err := o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text:     "hello",
		Model:    "claude-sonnet",
		Provider: "claude",
	}); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for prompt stream")
	}
	o.Hub().Flush(sess.ID)

	// ExportAtBoundary runs after the prompt goroutine finishes (after stream
	// "done"), and pushing a seeded nextjs-postgres workspace can take several
	// seconds against the mock GitHub API — allow ample headroom.
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		cps, listErr := st.ListCheckpointsByProject(ctx, "dev-user", p.ID)
		if listErr != nil {
			t.Fatalf("ListCheckpointsByProject: %v", listErr)
		}
		if len(cps) >= 1 {
			if cps[0].SnapshotRef == nil || *cps[0].SnapshotRef != "commit-new" {
				t.Fatalf("SnapshotRef = %v, want commit-new", cps[0].SnapshotRef)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for boundary export checkpoint")
}
