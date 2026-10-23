package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveEnvFileOrder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SHIPYARD_WORKSPACE_ROOT", root)
	t.Setenv("SHIPYARD_DEPLOY_ENV_FILE", "")

	if got := resolveEnvFile("proj"); got != "" {
		t.Fatalf("got %q, want empty", got)
	}

	projEnv := filepath.Join(root, "proj", ".env")
	if err := os.MkdirAll(filepath.Dir(projEnv), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projEnv, []byte("A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveEnvFile("proj"); got != projEnv {
		t.Fatalf("got %q, want %q", got, projEnv)
	}

	override := filepath.Join(root, "override.env")
	if err := os.WriteFile(override, []byte("B=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHIPYARD_DEPLOY_ENV_FILE", override)
	if got := resolveEnvFile("proj"); got != override {
		t.Fatalf("got %q, want override %q", got, override)
	}
}

func TestDockerRunnerAppPortAndHealthPathEnv(t *testing.T) {
	r := NewDockerRunner()
	t.Setenv("SHIPYARD_DEPLOY_APP_PORT", "4000")
	t.Setenv("SHIPYARD_DEPLOY_HEALTH_PATH", "ready")
	if r.appPort() != 4000 {
		t.Fatalf("appPort = %d", r.appPort())
	}
	if r.healthPath() != "/ready" {
		t.Fatalf("healthPath = %q", r.healthPath())
	}
}
