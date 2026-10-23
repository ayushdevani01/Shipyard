package deploy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestEnsureDockerfileCreatesWhenMissing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	path, created, err := deploy.EnsureDockerfile(dir)
	if err != nil {
		t.Fatalf("EnsureDockerfile: %v", err)
	}
	if !created {
		t.Fatal("expected created=true")
	}
	if path != filepath.Join(dir, "Dockerfile") {
		t.Fatalf("path = %q, want %s/Dockerfile", path, dir)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	if !strings.HasPrefix(content, "FROM node:22-alpine") {
		t.Fatalf("Dockerfile should start with node:22-alpine base, got:\n%s", content)
	}
	if !strings.Contains(content, "EXPOSE 3000") {
		t.Fatal("Dockerfile should expose port 3000")
	}
	if !strings.Contains(content, "apk add --no-cache wget") {
		t.Fatal("Dockerfile should install wget for HEALTHCHECK on alpine")
	}
	if !strings.Contains(content, "HEALTHCHECK") {
		t.Fatal("Dockerfile should include HEALTHCHECK")
	}
	if !strings.Contains(content, "WORKDIR /app") {
		t.Fatal("Dockerfile should set WORKDIR /app")
	}
	if !strings.Contains(content, "CMD [\"npm\", \"start\"]") {
		t.Fatal("Dockerfile should CMD npm start")
	}
}

func TestEnsureDockerfileSkipsWhenPresent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	existing := filepath.Join(dir, "Dockerfile")
	if err := os.WriteFile(existing, []byte("FROM scratch\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	path, created, err := deploy.EnsureDockerfile(dir)
	if err != nil {
		t.Fatalf("EnsureDockerfile: %v", err)
	}
	if created {
		t.Fatal("expected created=false when Dockerfile exists")
	}
	if path != existing {
		t.Fatalf("path = %q, want %q", path, existing)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != "FROM scratch\n" {
		t.Fatalf("existing Dockerfile modified: %q", data)
	}
}
