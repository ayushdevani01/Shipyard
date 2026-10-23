package orch

import (
	"testing"

	storerepo "github.com/ayushdevani01/shipyard/src/repo"
)

// Regression: github.go uses params named owner/repo. The persistence import must
// stay aliased as storerepo so those params cannot shadow package-qualified types.
func TestGitHubRepoParamDoesNotShadowRepoPackage(t *testing.T) {
	t.Parallel()

	p := &storerepo.Project{
		GitHubInstallationID: 42,
		GitHubOwner:          "acme",
		GitHubRepo:           "demo",
	}
	if !projectGitHubConnected(p) {
		t.Fatal("expected projectGitHubConnected true")
	}
	if projectGitHubConnected(&storerepo.Project{GitHubOwner: "acme", GitHubRepo: "demo"}) {
		t.Fatal("expected false without installation id")
	}

	if err := validateGitHubTarget(1, "acme", "demo"); err != nil {
		t.Fatalf("validateGitHubTarget: %v", err)
	}
	// Param names owner/repo collide with package name; validation must still run.
	if err := validateGitHubTarget(0, "acme", "demo"); err == nil {
		t.Fatal("expected error for missing installation id")
	}
}

func TestSnapshotRefPrefersCommitSHA(t *testing.T) {
	t.Parallel()

	got := snapshotRef("abc123", "owner", "repo", "main")
	if got == nil || *got != "abc123" {
		t.Fatalf("SnapshotRef = %v, want abc123", got)
	}
	got = snapshotRef("", "owner", "repo", "main")
	if got == nil || *got != "owner/repo@main" {
		t.Fatalf("SnapshotRef = %v, want owner/repo@main", got)
	}
}
