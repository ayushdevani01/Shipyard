package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/deploy"
)

func TestImageTagFor(t *testing.T) {
	t.Parallel()

	// Expected tag format used by DockerBuilder.Build: shipyard/{projectID}:latest
	got := deploy.ImageTagFor("proj-abc")
	want := "shipyard/proj-abc:latest"
	if got != want {
		t.Fatalf("ImageTagFor = %q, want %q", got, want)
	}
}

func TestDockerBuilderBuildMissingDocker(t *testing.T) {
	// Isolate from a host docker binary so Build must fail on exec.
	t.Setenv("PATH", t.TempDir())

	dir := t.TempDir()
	b := deploy.NewDockerBuilder()
	_, err := b.Build(context.Background(), "proj-missing-docker", dir)
	if err == nil {
		t.Fatal("expected error when docker binary is missing")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "docker") {
		t.Fatalf("error should mention docker, got: %v", err)
	}
}

func TestDockerBuilderBuildEnsuresDockerfile(t *testing.T) {
	// Empty workDir has no Dockerfile; Build must call EnsureDockerfile before docker build.
	// With PATH cleared, docker fails after EnsureDockerfile — or skip assert on success if docker is present.
	emptyPath := t.TempDir()
	t.Setenv("PATH", emptyPath)

	dir := t.TempDir()
	dockerfile := filepath.Join(dir, "Dockerfile")
	if _, err := os.Stat(dockerfile); !os.IsNotExist(err) {
		t.Fatalf("precondition: Dockerfile should not exist: %v", err)
	}

	b := deploy.NewDockerBuilder()
	tag, err := b.Build(context.Background(), "proj-ensure-df", dir)

	if _, statErr := os.Stat(dockerfile); statErr != nil {
		t.Fatalf("Build should create Dockerfile via EnsureDockerfile before docker: %v", statErr)
	}

	if err == nil {
		// Docker happened to be available (e.g. absolute path on some hosts) — tag must still match.
		want := deploy.ImageTagFor("proj-ensure-df")
		if tag != want {
			t.Fatalf("tag = %q, want %q", tag, want)
		}
		return
	}
	if !strings.Contains(strings.ToLower(err.Error()), "docker") {
		t.Fatalf("expected docker-related failure after EnsureDockerfile, got: %v", err)
	}
}
