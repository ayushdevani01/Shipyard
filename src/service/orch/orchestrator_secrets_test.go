package orch_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func TestCreateProjectGeneratesSlugWhenMissing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name:     "My Cool App",
		Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.Slug != "my-cool-app" {
		t.Fatalf("Slug = %q, want my-cool-app", p.Slug)
	}
}

func TestStartProjectWritesSecretsEnv(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	ctx := context.Background()
	o := testOrchestrator(t, daemonAddr)
	owner := "dev-user"

	_, err := o.UpdateSettingsKeys(ctx, owner, orch.SettingsKeysInput{
		OpenAI:      strPtr("sk-test-openai"),
		Anthropic:   strPtr("sk-test-anthropic"),
		ClaudeOAuth: strPtr("claude-oauth-token"),
	})
	if err != nil {
		t.Fatalf("UpdateSettingsKeys: %v", err)
	}

	p, err := o.CreateProject(ctx, owner, "dev", orch.CreateProjectInput{
		Name: "Secrets", Slug: "secrets", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.DatabaseURL == "" {
		t.Fatal("CreateProject left DatabaseURL empty")
	}

	started, err := o.StartProject(ctx, owner, "dev", p.ID)
	if err != nil {
		t.Fatalf("StartProject: %v", err)
	}
	_ = started

	secretsPath := filepath.Join(o.ProjectWorkspace(p.ID), ".shipyard", "secrets.env")
	data, err := os.ReadFile(secretsPath)
	if err != nil {
		t.Fatalf("read secrets.env: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "OPENAI_API_KEY=sk-test-openai") {
		t.Fatalf("secrets.env missing openai key: %q", content)
	}
	if !strings.Contains(content, "CODEX_API_KEY=sk-test-openai") {
		t.Fatalf("secrets.env missing codex key mirrored from openai: %q", content)
	}
	if !strings.Contains(content, "ANTHROPIC_API_KEY=sk-test-anthropic") {
		t.Fatalf("secrets.env missing anthropic key: %q", content)
	}
	if !strings.Contains(content, "CLAUDE_CODE_OAUTH_TOKEN=claude-oauth-token") {
		t.Fatalf("secrets.env missing claude oauth token: %q", content)
	}
	wantDB := "DATABASE_URL=" + p.DatabaseURL
	if !strings.Contains(content, wantDB) {
		t.Fatalf("secrets.env missing exact DATABASE_URL: got %q, want line %q", content, wantDB)
	}
	if !strings.HasPrefix(content, wantDB) {
		t.Fatalf("DATABASE_URL should be first line: got %q", content)
	}

	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(secretsPath)
		if statErr != nil {
			t.Fatalf("stat secrets.env: %v", statErr)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("secrets.env mode = %o, want 0600", perm)
		}
	}
}

func TestPromptFallsBackWhenPreferredProviderFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")

	p, err := o.CreateProject(ctx, "dev-user", "dev", orch.CreateProjectInput{
		Name: "Fallback", Slug: "fallback", Template: "nextjs-postgres",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	sess, err := o.CreateSession(ctx, "dev-user", "dev", p.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	fake := &orch.FakeDaemonConn{
		FailProviders: map[string]error{
			"claude": errors.New("claude unavailable"),
		},
	}
	o.SetDaemonConn(p.ID, fake)

	done := make(chan struct{}, 1)
	o.Hub().Subscribe(sess.ID, &collectWriter{done: done})

	err = o.Prompt(ctx, "dev-user", sess.ID, orch.PromptInput{
		Text:     "hello",
		Provider: "claude",
	})
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for prompt completion")
	}

	attempts := fake.AttemptedProviders()
	if len(attempts) < 2 {
		t.Fatalf("attempts = %v, want at least 2", attempts)
	}
	if attempts[0] != "claude" {
		t.Fatalf("first attempt = %q, want claude", attempts[0])
	}
	if attempts[1] != "opencode" {
		t.Fatalf("second attempt = %q, want opencode fallback", attempts[1])
	}
}

func TestUpdateSettingsKeysClearsOnEmpty(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	o := testOrchestrator(t, "")
	owner := "dev-user"

	_, err := o.UpdateSettingsKeys(ctx, owner, orch.SettingsKeysInput{
		OpenAI:      strPtr("sk-test-openai"),
		Anthropic:   strPtr("sk-test-anthropic"),
		ClaudeOAuth: strPtr("claude-oauth-token"),
	})
	if err != nil {
		t.Fatalf("UpdateSettingsKeys set: %v", err)
	}

	status, err := o.UpdateSettingsKeys(ctx, owner, orch.SettingsKeysInput{
		OpenAI:      strPtr(""),
		Anthropic:   strPtr("  "),
		ClaudeOAuth: strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpdateSettingsKeys clear: %v", err)
	}
	if status.HasOpenAIKey || status.HasAnthropicKey || status.HasClaudeOAuth {
		t.Fatalf("expected all keys cleared, got %+v", status)
	}

	status, err = o.GetSettingsStatus(ctx, owner)
	if err != nil {
		t.Fatalf("GetSettingsStatus: %v", err)
	}
	if status.HasOpenAIKey || status.HasAnthropicKey || status.HasClaudeOAuth {
		t.Fatalf("persisted status still set: %+v", status)
	}
}

func strPtr(s string) *string { return &s }
