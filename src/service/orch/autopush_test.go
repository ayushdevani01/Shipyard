package orch

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
)

type stubBoundaryExporter struct {
	mu    sync.Mutex
	calls []exportTarget
	err   error
}

func (s *stubBoundaryExporter) ExportAtBoundary(_ context.Context, ownerSub, projectID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, exportTarget{ownerSub: ownerSub, projectID: projectID})
	return s.err
}

func (s *stubBoundaryExporter) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func TestNewAutoPushDefaultInterval(t *testing.T) {
	t.Parallel()

	ap := NewAutoPush(&Orchestrator{}, 0)
	if ap.interval != defaultAutoPushInterval {
		t.Fatalf("interval = %v, want %v", ap.interval, defaultAutoPushInterval)
	}
	if defaultAutoPushInterval != 10*time.Minute {
		t.Fatalf("defaultAutoPushInterval = %v, want 10m", defaultAutoPushInterval)
	}
}

func TestAutoPushEnabledOptIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		env   string
		ghApp bool
		want  bool
	}{
		{name: "default off", env: "", ghApp: true, want: false},
		{name: "falsey env", env: "0", ghApp: true, want: false},
		{name: "true without app", env: "1", ghApp: false, want: false},
		{name: "enabled", env: "1", ghApp: true, want: true},
		{name: "true string rejected", env: "true", ghApp: true, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := AutoPushEnabled(tc.env, tc.ghApp); got != tc.want {
				t.Fatalf("AutoPushEnabled(%q, %v) = %v, want %v", tc.env, tc.ghApp, got, tc.want)
			}
		})
	}
}

func TestAutoPushOptionalWhenUnset(t *testing.T) {
	t.Parallel()

	o := &Orchestrator{}
	// No SetAutoPush — register must be a no-op (SHIPYARD_GITHUB_AUTO_PUSH unset).
	o.registerAutoPush("user-1", "proj-a")
	if o.autoPush != nil {
		t.Fatal("expected autoPush to remain nil when unset")
	}

	o.SetAutoPush(nil)
	o.registerAutoPush("user-1", "proj-a")
	if o.autoPush != nil {
		t.Fatal("SetAutoPush(nil) should leave autoPush nil")
	}
}

func TestAutoPushRegisterAndExport(t *testing.T) {
	stub := &stubBoundaryExporter{}
	ap := &AutoPush{
		exporter:   stub,
		interval:   30 * time.Millisecond,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("user-1", "proj-a")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ap.Start(ctx)

	deadline := time.Now().Add(500 * time.Millisecond)
	for stub.callCount() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	ap.Stop()

	if stub.callCount() != 1 {
		t.Fatalf("export calls = %d, want 1", stub.callCount())
	}
	stub.mu.Lock()
	got := stub.calls[0]
	stub.mu.Unlock()
	if got.ownerSub != "user-1" || got.projectID != "proj-a" {
		t.Fatalf("export target = %+v, want user-1/proj-a", got)
	}
}

func TestAutoPushDedupWithinInterval(t *testing.T) {
	stub := &stubBoundaryExporter{}
	ap := &AutoPush{
		exporter:   stub,
		interval:   time.Second,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("user-1", "proj-a")

	ctx := context.Background()
	ap.tick(ctx)
	ap.tick(ctx)

	if stub.callCount() != 1 {
		t.Fatalf("export calls = %d, want 1 (dedup within interval)", stub.callCount())
	}
}

func TestAutoPushRetriesAfterInterval(t *testing.T) {
	stub := &stubBoundaryExporter{}
	ap := &AutoPush{
		exporter:   stub,
		interval:   20 * time.Millisecond,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("user-1", "proj-a")

	ctx := context.Background()
	ap.tick(ctx)
	time.Sleep(25 * time.Millisecond)
	ap.tick(ctx)

	if stub.callCount() != 2 {
		t.Fatalf("export calls = %d, want 2", stub.callCount())
	}
}

func TestAutoPushSkipsExportErrors(t *testing.T) {
	stub := &stubBoundaryExporter{err: errors.New("push failed")}
	var logCount atomic.Int32
	orig := autopushLogf
	autopushLogf = func(format string, args ...any) {
		logCount.Add(1)
	}
	t.Cleanup(func() { autopushLogf = orig })

	ap := &AutoPush{
		exporter:   stub,
		interval:   time.Second,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("user-1", "proj-a")
	ap.tick(context.Background())

	if stub.callCount() != 1 {
		t.Fatalf("export calls = %d, want 1", stub.callCount())
	}
	if logCount.Load() != 1 {
		t.Fatalf("log calls = %d, want 1", logCount.Load())
	}
	if len(ap.lastExport) != 0 {
		t.Fatal("expected no lastExport entry after failed export")
	}
}

func TestAutoPushStop(t *testing.T) {
	stub := &stubBoundaryExporter{}
	ap := &AutoPush{
		exporter:   stub,
		interval:   time.Hour,
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		ap.Start(ctx)
		close(done)
	}()

	time.Sleep(20 * time.Millisecond)
	ap.Stop()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Start did not return after Stop")
	}
}

func TestAutoPushRegisterIgnoresEmpty(t *testing.T) {
	t.Parallel()

	ap := &AutoPush{
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("", "proj")
	ap.Register("user", "")
	ap.Register("", "")
	if ap.RegisteredCount() != 0 {
		t.Fatalf("RegisteredCount = %d, want 0", ap.RegisteredCount())
	}
	var nilAP *AutoPush
	nilAP.Register("user", "proj") // must not panic
	if nilAP.RegisteredCount() != 0 {
		t.Fatal("nil AutoPush RegisteredCount should be 0")
	}
}

func TestAutoPushUnregisterByOwnerSubProject(t *testing.T) {
	t.Parallel()

	ap := &AutoPush{
		targets:    make(map[string]exportTarget),
		lastExport: make(map[string]time.Time),
	}
	ap.Register("user-1", "proj-a")
	ap.Register("user-1", "proj-b")
	ap.Register("user-2", "proj-a")
	ap.lastExport[exportTargetKey("user-1", "proj-a")] = time.Now()

	ap.Unregister("user-1", "proj-a")
	if ap.RegisteredCount() != 2 {
		t.Fatalf("RegisteredCount = %d, want 2 after unregister", ap.RegisteredCount())
	}
	if _, ok := ap.targets[exportTargetKey("user-1", "proj-a")]; ok {
		t.Fatal("user-1/proj-a should be removed")
	}
	if _, ok := ap.lastExport[exportTargetKey("user-1", "proj-a")]; ok {
		t.Fatal("lastExport for user-1/proj-a should be cleared")
	}
	if _, ok := ap.targets[exportTargetKey("user-1", "proj-b")]; !ok {
		t.Fatal("user-1/proj-b should remain")
	}
	if _, ok := ap.targets[exportTargetKey("user-2", "proj-a")]; !ok {
		t.Fatal("user-2/proj-a should remain (OwnerSub scoped)")
	}

	var nilAP *AutoPush
	nilAP.Unregister("user", "proj") // must not panic
	ap.Unregister("", "proj-a")
	ap.Unregister("user-1", "")
}

func TestRegisterAutoPushNilSafe(t *testing.T) {
	t.Parallel()

	o := New(Config{Store: repo.NewMemoryStore()})
	// autoPush unset — must not panic
	o.registerAutoPush("user-1", "proj-a")
}

func TestSetAutoPushBootstrapsLinkedProjects(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := repo.NewMemoryStore()

	linked := &repo.Project{
		ID: "proj-linked", OwnerSub: "user-1", AppAud: "shipyard",
		Name: "Linked", Slug: "linked", Template: "nextjs-postgres",
		GitHubInstallationID: 42, GitHubOwner: "acme", GitHubRepo: "app",
		CreatedAt: time.Now().UTC(),
	}
	unlinked := &repo.Project{
		ID: "proj-plain", OwnerSub: "user-1", AppAud: "shipyard",
		Name: "Plain", Slug: "plain", Template: "nextjs-postgres",
		CreatedAt: time.Now().UTC(),
	}
	if err := st.CreateProject(ctx, "user-1", linked); err != nil {
		t.Fatalf("CreateProject linked: %v", err)
	}
	if err := st.CreateProject(ctx, "user-1", unlinked); err != nil {
		t.Fatalf("CreateProject plain: %v", err)
	}

	o := New(Config{Store: st})
	ap := NewAutoPush(o, time.Hour)
	o.SetAutoPush(ap)

	if ap.RegisteredCount() != 1 {
		t.Fatalf("RegisteredCount = %d, want 1 (only GitHub-linked)", ap.RegisteredCount())
	}
}

func TestSetAutoPushNilClearsWithoutPanic(t *testing.T) {
	t.Parallel()

	o := New(Config{Store: repo.NewMemoryStore()})
	o.SetAutoPush(nil)
	o.registerAutoPush("u", "p")
}
