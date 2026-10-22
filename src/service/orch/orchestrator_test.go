package orch_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func moduleRoot(t *testing.T) string {
	t.Helper()
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	return root
}

func repoTemplatesDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(moduleRoot(t), "templates")
}

func testOrchestrator(t *testing.T, daemonAddr string) *orch.Orchestrator {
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
	})
}

func TestCreateProject(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name:     "Demo App",
		Slug:     "demo-app",
		Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.ID == "" {
		t.Fatal("expected project id")
	}
	if p.DatabaseURL == "" || !strings.Contains(p.DatabaseURL, "postgres://") {
		t.Fatalf("DatabaseURL = %q, want postgres dsn", p.DatabaseURL)
	}
	if p.Template != "nextjs-postgres" {
		t.Fatalf("Template = %q", p.Template)
	}
	wantPreview := "http://preview.test/demo-app"
	if p.PreviewURL != wantPreview {
		t.Fatalf("PreviewURL = %q, want %q", p.PreviewURL, wantPreview)
	}
	got, err := o.GetProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.PreviewURL != wantPreview {
		t.Fatalf("persisted PreviewURL = %q, want %q", got.PreviewURL, wantPreview)
	}

	ws := o.ProjectWorkspace(p.ID)
	for _, rel := range []string{
		"package.json",
		"next.config.js",
		"app/page.tsx",
		"lib/db.ts",
		"components/element-click-bridge.tsx",
	} {
		if _, err := os.Stat(filepath.Join(ws, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("workspace missing seeded %q under %s: %v", rel, ws, err)
		}
	}
	pkg, err := os.ReadFile(filepath.Join(ws, "package.json"))
	if err != nil {
		t.Fatalf("read package.json: %v", err)
	}
	if !strings.Contains(string(pkg), `"next": "16.`) {
		t.Fatalf("seeded package.json missing Next ≥16: %s", pkg)
	}
	if !strings.Contains(string(pkg), `@locator/webpack-loader`) {
		t.Fatalf("seeded package.json missing locator loader")
	}

	envData, err := os.ReadFile(filepath.Join(ws, ".env"))
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	envStr := string(envData)
	if !strings.Contains(envStr, "DATABASE_URL="+p.DatabaseURL) {
		t.Fatalf(".env = %q, want DATABASE_URL=%s", envData, p.DatabaseURL)
	}
	absWS, err := filepath.Abs(ws)
	if err != nil {
		t.Fatalf("Abs(workspace): %v", err)
	}
	wantRoot := "NEXT_PUBLIC_PROJECT_ROOT=" + filepath.ToSlash(absWS)
	if !strings.Contains(envStr, wantRoot) {
		t.Fatalf(".env = %q, want %s", envData, wantRoot)
	}
}

func TestStartProjectAndPrompt(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	o := testOrchestrator(t, daemonAddr)
	ctx := context.Background()

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Run", Slug: "run", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	started, err := o.StartProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject: %v", err)
	}
	if started.MicroVMID == "" {
		t.Fatal("expected microvm id")
	}
	if started.DaemonAddr != daemonAddr {
		t.Fatalf("DaemonAddr = %q, want %q", started.DaemonAddr, daemonAddr)
	}
	wantPreview := "http://preview.test/run"
	if started.PreviewURL != wantPreview {
		t.Fatalf("PreviewURL = %q, want %q", started.PreviewURL, wantPreview)
	}
	got, err := o.GetProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("GetProject after start: %v", err)
	}
	if got.PreviewURL != wantPreview {
		t.Fatalf("persisted PreviewURL = %q, want %q", got.PreviewURL, wantPreview)
	}

	again, err := o.StartProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject again: %v", err)
	}
	if again.PreviewURL != wantPreview {
		t.Fatalf("second Start PreviewURL = %q, want %q", again.PreviewURL, wantPreview)
	}

	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	done := make(chan struct{}, 1)
	o.Hub().Subscribe(sess.ID, &collectWriter{done: done})

	err = o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text:     "build a todo app",
		Model:    "claude-sonnet",
		Provider: "claude",
	})
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for stream events")
	}
}

type collectWriter struct {
	done chan struct{}
	n    int
}

func (c *collectWriter) WriteJSON(_ any) error {
	c.n++
	if c.n >= 2 {
		select {
		case c.done <- struct{}{}:
		default:
		}
	}
	return nil
}

func (c *collectWriter) Close() error { return nil }

func TestPromptMarksSessionFailedOnError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Fail", Slug: "fail-sess", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.Status != repo.SessionStatusActive {
		t.Fatalf("status = %q, want active", sess.Status)
	}

	fail := errors.New("provider down")
	o.SetDaemonConn(p.ID, &orch.FakeDaemonConn{
		FailProviders: map[string]error{
			"opencode": fail,
			"claude":   fail,
			"codex":    fail,
		},
	})

	done := make(chan struct{}, 1)
	o.Hub().Subscribe(sess.ID, &collectWriter{done: done})

	if err := o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text: "do something", Provider: "opencode",
	}); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		got, err := o.GetSession(ctx, "dev-user", sess.ID)
		if err != nil {
			t.Fatalf("GetSession: %v", err)
		}
		if got.Status == repo.SessionStatusFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session status = %q, want failed", got.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}

	err = o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text: "retry", Provider: "opencode",
	})
	if err != nil {
		t.Fatalf("failed sessions must allow a retry: %v", err)
	}
}

func TestCreateSessionStartsActive(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")
	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Sess", Slug: "sess-active", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.Status != repo.SessionStatusActive {
		t.Fatalf("status = %q, want %q", sess.Status, repo.SessionStatusActive)
	}
	got, err := o.GetSession(ctx, "dev-user", sess.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Status != repo.SessionStatusActive {
		t.Fatalf("persisted status = %q", got.Status)
	}
}

func TestStartProjectRepairsEmptyPreviewURL(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	ctx := context.Background()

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
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   repoTemplatesDir(t),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		DaemonAddr:     daemonAddr,
	})

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Repair", Slug: "repair", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	started, err := o.StartProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject: %v", err)
	}

	started.PreviewURL = ""
	if err := st.UpdateProject(ctx, "dev-user", started); err != nil {
		t.Fatalf("clear PreviewURL: %v", err)
	}

	repaired, err := o.StartProject(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject repair: %v", err)
	}
	want := "http://preview.test/repair"
	if repaired.PreviewURL != want {
		t.Fatalf("PreviewURL = %q, want %q", repaired.PreviewURL, want)
	}
	got, err := st.GetProject(ctx, "dev-user", p.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.PreviewURL != want {
		t.Fatalf("persisted PreviewURL = %q, want %q", got.PreviewURL, want)
	}
}

func TestProjectOpsScopedByOwnerSub(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")

	a, err := o.CreateProject(ctx, "user-a", "dev", orch.CreateProjectInput{
		Name: "A", Slug: "shared-slug", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject user-a: %v", err)
	}
	b, err := o.CreateProject(ctx, "user-b", "dev", orch.CreateProjectInput{
		Name: "B", Slug: "shared-slug", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject user-b: %v", err)
	}

	listA, err := o.ListProjects(ctx, "user-a", "dev")
	if err != nil {
		t.Fatalf("ListProjects user-a: %v", err)
	}
	if len(listA) != 1 || listA[0].ID != a.ID {
		t.Fatalf("ListProjects user-a = %+v, want only %s", listA, a.ID)
	}

	listB, err := o.ListProjects(ctx, "user-b", "dev")
	if err != nil {
		t.Fatalf("ListProjects user-b: %v", err)
	}
	if len(listB) != 1 || listB[0].ID != b.ID {
		t.Fatalf("ListProjects user-b = %+v, want only %s", listB, b.ID)
	}

	if _, err := o.GetProject(ctx, "user-b", "dev", a.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("GetProject cross-owner = %v, want ErrNotFound", err)
	}
	gotB, err := o.GetProjectBySlug(ctx, "user-b", "dev", "shared-slug")
	if err != nil {
		t.Fatalf("GetProjectBySlug user-b: %v", err)
	}
	if gotB.ID != b.ID {
		t.Fatalf("GetProjectBySlug user-b id = %s, want %s", gotB.ID, b.ID)
	}
	gotA, err := o.GetProjectBySlug(ctx, "user-a", "dev", "shared-slug")
	if err != nil {
		t.Fatalf("GetProjectBySlug user-a: %v", err)
	}
	if gotA.ID != a.ID {
		t.Fatalf("GetProjectBySlug user-a id = %s, want %s", gotA.ID, a.ID)
	}

	if _, err := o.CreateProject(ctx, "", "dev", orch.CreateProjectInput{
		Name: "X", Slug: "x", Template: "nextjs-postgres",
	}); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub CreateProject = %v, want ErrInvalidInput", err)
	}
	if _, err := o.ListProjects(ctx, "", "dev"); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub ListProjects = %v, want ErrInvalidInput", err)
	}
	if _, err := o.GetProject(ctx, "", "dev", a.ID); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub GetProject = %v, want ErrInvalidInput", err)
	}
	if _, err := o.GetProjectBySlug(ctx, "", "dev", "shared-slug"); !errors.Is(err, orch.ErrInvalidInput) {
		t.Fatalf("empty ownerSub GetProjectBySlug = %v, want ErrInvalidInput", err)
	}
}

func TestSuspendResumeRedialsDaemon(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	fakeVM := microvm.NewFake()
	var dialCount int

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	o := orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        fakeVM,
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   repoTemplatesDir(t),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		DaemonAddr:     daemonAddr,
		DialDaemon: func(ctx context.Context, addr, authToken string) (orch.DaemonConn, error) {
			dialCount++
			if authToken == "" {
				t.Fatal("expected non-empty auth token on dial")
			}
			if !strings.HasPrefix(authToken, "fake-jwe-") {
				t.Fatalf("authToken = %q, want fake-jwe- prefix", authToken)
			}
			return orch.DialDaemon(ctx, addr, authToken)
		},
	})

	ctx := context.Background()
	owner := "dev-user"

	p, err := o.CreateProject(ctx, owner, "dev", orch.CreateProjectInput{
		Name: "Lifecycle", Slug: "lifecycle", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	started, err := o.StartProject(ctx, owner, "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject: %v", err)
	}
	if dialCount != 1 {
		t.Fatalf("dialCount after Start = %d, want 1", dialCount)
	}
	vmID := started.MicroVMID
	if vmID == "" {
		t.Fatal("expected microvm id")
	}

	if _, err := o.SuspendProject(ctx, owner, "dev", p.ID); err != nil {
		t.Fatalf("SuspendProject: %v", err)
	}
	vm, err := fakeVM.Get(ctx, vmID)
	if err != nil {
		t.Fatalf("Get after suspend: %v", err)
	}
	if vm.State != microvm.StateSuspended {
		t.Fatalf("state = %q, want suspended", vm.State)
	}

	resumed, err := o.ResumeProject(ctx, owner, "dev", p.ID)
	if err != nil {
		t.Fatalf("ResumeProject: %v", err)
	}
	if dialCount != 2 {
		t.Fatalf("dialCount after Resume = %d, want 2 (remint+redial)", dialCount)
	}
	if resumed.MicroVMID != vmID {
		t.Fatalf("MicroVMID = %q, want same %q (no orphan Run)", resumed.MicroVMID, vmID)
	}
	vm, err = fakeVM.Get(ctx, vmID)
	if err != nil {
		t.Fatalf("Get after resume: %v", err)
	}
	if vm.State != microvm.StateRunning {
		t.Fatalf("state = %q, want running", vm.State)
	}
	ports := microvm.IntsFromPortSpecs(vm.AllowedPorts)
	if len(ports) != 2 || ports[0] != 50051 || ports[1] != 3000 {
		t.Fatalf("AllowedPorts = %v, want [50051 3000]", ports)
	}

	if _, err := o.TerminateProject(ctx, owner, "dev", p.ID); err != nil {
		t.Fatalf("TerminateProject: %v", err)
	}
	vm, err = fakeVM.Get(ctx, vmID)
	if err != nil {
		t.Fatalf("Get after terminate: %v", err)
	}
	if vm.State != microvm.StateTerminated {
		t.Fatalf("state = %q, want terminated", vm.State)
	}
}
