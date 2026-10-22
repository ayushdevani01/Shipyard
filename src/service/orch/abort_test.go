package orch_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func TestOrchestratorAbortSendsToDaemon(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	o := orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
	})

	ctx := context.Background()
	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Abort", Slug: "abort-proj", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	fake := &orch.FakeDaemonConn{BlockUntilAbort: true}
	o.SetDaemonConn(p.ID, fake)

	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if err := o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text:     "long running",
		Provider: "opencode",
	}); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(fake.AttemptedProviders()) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(fake.AttemptedProviders()) == 0 {
		t.Fatal("expected SendPrompt to start before Abort")
	}
	sibling, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Abort(ctx, "dev-user", sibling.ID, "wrong chat"); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("sibling abort was not refused: %v", err)
	}
	if len(fake.AbortedReasons()) != 0 {
		t.Fatal("sibling chat interrupted active chat")
	}

	if err := o.Abort(ctx, "dev-user", sess.ID, "stop please"); err != nil {
		t.Fatalf("Abort: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		reasons := fake.AbortedReasons()
		if len(reasons) > 0 {
			if reasons[len(reasons)-1] != "stop please" {
				t.Fatalf("Abort reason = %q, want %q", reasons[len(reasons)-1], "stop please")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for Abort")
}

func TestOrchestratorAbortWithoutDaemon(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	o := orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
	})

	ctx := context.Background()
	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "NoDaemon", Slug: "no-daemon", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	err = o.Abort(ctx, "dev-user", sess.ID, "")
	if !errors.Is(err, orch.ErrNotRunning) {
		t.Fatalf("Abort = %v, want ErrNotRunning", err)
	}
}
