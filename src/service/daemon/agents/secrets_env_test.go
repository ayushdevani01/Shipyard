package agents_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/daemon/agents"
)

func TestLoadSecretsEnv(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	dir := filepath.Join(workDir, ".shipyard")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "OPENAI_API_KEY=sk-test\n# comment\nANTHROPIC_API_KEY=sk-ant\n"
	if err := os.WriteFile(filepath.Join(dir, "secrets.env"), []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	env := agents.LoadSecretsEnv(workDir)
	if env["OPENAI_API_KEY"] != "sk-test" {
		t.Fatalf("OPENAI_API_KEY = %q", env["OPENAI_API_KEY"])
	}
	if env["ANTHROPIC_API_KEY"] != "sk-ant" {
		t.Fatalf("ANTHROPIC_API_KEY = %q", env["ANTHROPIC_API_KEY"])
	}
}

func TestLoadSecretsEnvMissingFile(t *testing.T) {
	t.Parallel()

	if env := agents.LoadSecretsEnv(t.TempDir()); env != nil {
		t.Fatalf("expected nil, got %v", env)
	}
}

func TestMergeRunEnvMergesSecrets(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	dir := filepath.Join(workDir, ".shipyard")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.env"), []byte("OPENAI_API_KEY=from-file\nEXTRA=1\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	merged := agents.MergeRunEnv(workDir, map[string]string{
		"OPENAI_API_KEY": "from-caller",
		"KEEP":           "yes",
	})
	if merged["OPENAI_API_KEY"] != "from-caller" {
		t.Fatalf("caller env should win, got %q", merged["OPENAI_API_KEY"])
	}
	if merged["EXTRA"] != "1" {
		t.Fatalf("EXTRA = %q", merged["EXTRA"])
	}
	if merged["KEEP"] != "yes" {
		t.Fatalf("KEEP = %q", merged["KEEP"])
	}
}

func TestMergeRunEnvNilEnvLoadsSecrets(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	dir := filepath.Join(workDir, ".shipyard")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.env"), []byte("ANTHROPIC_API_KEY=sk-ant\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	merged := agents.MergeRunEnv(workDir, nil)
	if merged["ANTHROPIC_API_KEY"] != "sk-ant" {
		t.Fatalf("got %v", merged)
	}
}

func TestMergeRunEnvMissingSecrets(t *testing.T) {
	t.Parallel()

	in := map[string]string{"FOO": "bar"}
	got := agents.MergeRunEnv(t.TempDir(), in)
	if got["FOO"] != "bar" {
		t.Fatalf("got %v", got)
	}
}
