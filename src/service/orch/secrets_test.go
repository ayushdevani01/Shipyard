package orch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

func TestPostRunHook(t *testing.T) {
	t.Parallel()

	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runHookPath {
			http.NotFound(w, r)
			return
		}
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		gotBody = string(buf)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := postRunHook(context.Background(), srv.URL, "arn:aws:ecs:us-east-1:123456789012:task/shipyard/task-id", "REF:.shipyard/secrets.env")
	if err != nil {
		t.Fatalf("postRunHook: %v", err)
	}
	if !strings.Contains(gotBody, `"microvmId":"task-id"`) {
		t.Fatalf("body = %q, want microvmId", gotBody)
	}
	if !strings.Contains(gotBody, `"runHookPayload":"REF:.shipyard/secrets.env"`) {
		t.Fatalf("body = %q, want REF payload", gotBody)
	}
}

func TestBuildSecretEnvLinesDatabaseURL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := repo.NewMemoryStore()
	o := New(Config{
		Store:         st,
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		WorkspaceRoot: t.TempDir(),
	})

	t.Run("present and first when set", func(t *testing.T) {
		t.Parallel()
		dsn := "postgres://p_abc:fakepass@127.0.0.1:5432/db_abc?sslmode=disable"
		p := &repo.Project{ID: "proj-1", DatabaseURL: dsn}
		lines, err := o.buildSecretEnvLines(ctx, "owner", p)
		if err != nil {
			t.Fatalf("buildSecretEnvLines: %v", err)
		}
		if len(lines) == 0 {
			t.Fatal("expected DATABASE_URL line")
		}
		want := "DATABASE_URL=" + dsn
		if lines[0] != want {
			t.Fatalf("lines[0] = %q, want %q", lines[0], want)
		}
	})

	t.Run("omitted when empty", func(t *testing.T) {
		t.Parallel()
		p := &repo.Project{ID: "proj-2", DatabaseURL: ""}
		lines, err := o.buildSecretEnvLines(ctx, "owner", p)
		if err != nil {
			t.Fatalf("buildSecretEnvLines: %v", err)
		}
		for _, line := range lines {
			if strings.HasPrefix(line, "DATABASE_URL=") {
				t.Fatalf("DATABASE_URL should be omitted when empty, got %v", lines)
			}
		}
	})
}

func TestProvisionSecretsWritesExactDatabaseURL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	root, err := ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	ws := t.TempDir()
	o := New(Config{
		Store:         repo.NewMemoryStore(),
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		TemplatesDir:  filepath.Join(root, "templates"),
		WorkspaceRoot: ws,
	})

	p, err := o.CreateProject(ctx, "owner", "dev", CreateProjectInput{
		Name: "DB", Slug: "db", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.DatabaseURL == "" {
		t.Fatal("expected Memory provisioner DSN")
	}

	vm, err := o.cfg.MicroVM.Run(ctx, p.Template)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := o.provisionSecrets(ctx, "owner", p, vm.ID); err != nil {
		t.Fatalf("provisionSecrets: %v", err)
	}

	secretsPath := filepath.Join(o.ProjectWorkspace(p.ID), secretsEnvRel)
	data, err := os.ReadFile(secretsPath)
	if err != nil {
		t.Fatalf("read secrets.env: %v", err)
	}
	content := string(data)
	want := "DATABASE_URL=" + p.DatabaseURL
	if content != want && !strings.HasPrefix(content, want+"\n") {
		t.Fatalf("secrets.env = %q, want first line %q", content, want)
	}
}

func TestProvisionSecretsAlwaysPostsRef(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	envelope := secrets.NewEnvelope(kms)
	st := repo.NewMemoryStore()
	owner := "user-ref"
	ctx := context.Background()

	blob, err := envelope.EncryptString("sk-small")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if err := st.UpsertUserSecrets(ctx, owner, &repo.UserSecrets{
		OwnerSub:           owner,
		EncryptedOpenAIKey: string(blob),
	}); err != nil {
		t.Fatalf("UpsertUserSecrets: %v", err)
	}

	var gotPayload string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		gotPayload = string(buf)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	root, err := ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	ws := t.TempDir()
	o := New(Config{
		Store:         st,
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		Envelope:      envelope,
		TemplatesDir:  filepath.Join(root, "templates"),
		WorkspaceRoot: ws,
		HooksAddr:     srv.URL,
	})

	p, err := o.CreateProject(ctx, owner, "dev", CreateProjectInput{
		Name: "Ref", Slug: "ref-only", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	vm, err := o.cfg.MicroVM.Run(ctx, p.Template)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if err := o.provisionSecrets(ctx, owner, p, vm.ID); err != nil {
		t.Fatalf("provisionSecrets: %v", err)
	}

	if !strings.Contains(gotPayload, `"runHookPayload":"REF:`+secretsEnvRel+`"`) {
		t.Fatalf("payload = %q, want REF-only runHookPayload (no raw keys)", gotPayload)
	}
	if strings.Contains(gotPayload, "OPENAI_API_KEY=") || strings.Contains(gotPayload, "sk-small") {
		t.Fatalf("payload leaked raw secret material: %q", gotPayload)
	}

	secretsPath := filepath.Join(o.ProjectWorkspace(p.ID), ".shipyard", "secrets.env")
	data, err := os.ReadFile(secretsPath)
	if err != nil {
		t.Fatalf("read secrets.env: %v", err)
	}
	if !strings.Contains(string(data), "OPENAI_API_KEY=sk-small") {
		t.Fatalf("secrets.env = %q, want hydrated openai key on disk", string(data))
	}
	if !strings.Contains(string(data), "CODEX_API_KEY=sk-small") {
		t.Fatalf("secrets.env = %q, want mirrored CODEX_API_KEY on disk", string(data))
	}
}

func TestProvisionSecretsUsesRefWhenPayloadTooLarge(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	envelope := secrets.NewEnvelope(kms)
	st := repo.NewMemoryStore()
	owner := "user-1"
	ctx := context.Background()

	// Envelope rejects plaintext >4096; use a large-but-legal value to show the
	// hook body stays REF-only even when secrets.env on disk is bulky.
	longVal := strings.Repeat("x", 3000)
	blob, err := envelope.EncryptString(longVal)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if err := st.UpsertUserSecrets(ctx, owner, &repo.UserSecrets{
		OwnerSub:           owner,
		EncryptedOpenAIKey: string(blob),
	}); err != nil {
		t.Fatalf("UpsertUserSecrets: %v", err)
	}

	var gotPayload string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		gotPayload = string(buf)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	root, err := ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	ws := t.TempDir()
	o := New(Config{
		Store:         st,
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		Envelope:      envelope,
		TemplatesDir:  filepath.Join(root, "templates"),
		WorkspaceRoot: ws,
		HooksAddr:     srv.URL,
	})

	p, err := o.CreateProject(ctx, owner, "dev", CreateProjectInput{
		Name: "Big", Slug: "big", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	vm, err := o.cfg.MicroVM.Run(ctx, p.Template)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if err := o.provisionSecrets(ctx, owner, p, vm.ID); err != nil {
		t.Fatalf("provisionSecrets: %v", err)
	}

	if !strings.Contains(gotPayload, "REF:"+secretsEnvRel) {
		t.Fatalf("payload = %q, want REF", gotPayload)
	}
	if strings.Contains(gotPayload, longVal) {
		t.Fatalf("payload leaked oversized secret material")
	}

	secretsPath := filepath.Join(o.ProjectWorkspace(p.ID), ".shipyard", "secrets.env")
	data, err := os.ReadFile(secretsPath)
	if err != nil {
		t.Fatalf("read secrets.env: %v", err)
	}
	if !strings.Contains(string(data), "OPENAI_API_KEY=") {
		t.Fatalf("secrets.env = %q, want openai key line", string(data))
	}
}

func TestUpdateSettingsKeysStoresCiphertextOnly(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	envelope := secrets.NewEnvelope(kms)
	st := repo.NewMemoryStore()
	ctx := context.Background()
	owner := "user-cipher"

	root, err := ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	o := New(Config{
		Store:         st,
		Postgres:      postgres.NewMemory(),
		MicroVM:       microvm.NewFake(),
		Envelope:      envelope,
		TemplatesDir:  filepath.Join(root, "templates"),
		WorkspaceRoot: t.TempDir(),
	})

	plainOpenAI := "sk-plaintext-openai"
	plainAnthropic := "sk-plaintext-anthropic"
	plainClaude := "oauth-plaintext-claude"
	before := time.Now().UTC().Add(-time.Second)

	status, err := o.UpdateSettingsKeys(ctx, owner, SettingsKeysInput{
		OpenAI:      &plainOpenAI,
		Anthropic:   &plainAnthropic,
		ClaudeOAuth: &plainClaude,
	})
	if err != nil {
		t.Fatalf("UpdateSettingsKeys: %v", err)
	}
	if !status.HasOpenAIKey || !status.HasAnthropicKey || !status.HasClaudeOAuth {
		t.Fatalf("status = %+v", status)
	}

	got, err := st.GetUserSecrets(ctx, owner)
	if err != nil {
		t.Fatalf("GetUserSecrets: %v", err)
	}
	for _, pair := range []struct {
		name, cipher, plain string
	}{
		{"openai", got.EncryptedOpenAIKey, plainOpenAI},
		{"anthropic", got.EncryptedAnthropicKey, plainAnthropic},
		{"claude", got.EncryptedClaudeOAuth, plainClaude},
	} {
		if pair.cipher == "" {
			t.Fatalf("%s ciphertext empty", pair.name)
		}
		if pair.cipher == pair.plain || strings.Contains(pair.cipher, pair.plain) {
			t.Fatalf("%s stored plaintext in DB: %q", pair.name, pair.cipher)
		}
		dec, decErr := envelope.DecryptString(secrets.EncryptedBlob(pair.cipher))
		if decErr != nil {
			t.Fatalf("decrypt %s: %v", pair.name, decErr)
		}
		if dec != pair.plain {
			t.Fatalf("decrypt %s = %q, want %q", pair.name, dec, pair.plain)
		}
	}
	if got.UpdatedAt.Before(before) {
		t.Fatalf("UpdatedAt not refreshed: %v", got.UpdatedAt)
	}

	prevUpdated := got.UpdatedAt
	prevAnthropic := got.EncryptedAnthropicKey
	prevClaude := got.EncryptedClaudeOAuth
	time.Sleep(2 * time.Millisecond)
	newOpenAI := "sk-plaintext-openai-v2"
	if _, err := o.UpdateSettingsKeys(ctx, owner, SettingsKeysInput{OpenAI: &newOpenAI}); err != nil {
		t.Fatalf("partial UpdateSettingsKeys: %v", err)
	}
	got2, err := st.GetUserSecrets(ctx, owner)
	if err != nil {
		t.Fatalf("GetUserSecrets after partial: %v", err)
	}
	if got2.EncryptedAnthropicKey != prevAnthropic {
		t.Fatal("partial update wiped anthropic ciphertext")
	}
	if got2.EncryptedClaudeOAuth != prevClaude {
		t.Fatal("partial update wiped claude ciphertext")
	}
	if !got2.UpdatedAt.After(prevUpdated) {
		t.Fatalf("UpdatedAt not bumped on partial update: prev=%v got=%v", prevUpdated, got2.UpdatedAt)
	}
	if strings.Contains(got2.EncryptedOpenAIKey, newOpenAI) {
		t.Fatal("partial update stored openai plaintext")
	}
}
