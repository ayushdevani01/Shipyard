package githubapp_test

import (
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"testing"
)

func TestDeploymentRequiresPrivateSelectedRepository(t *testing.T) {
	for _, mode := range []string{"all", "public", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			f := newAccessFixture(t, mode)
			f.connect("publish")
			if _, err := f.access.DeploymentRepository(t.Context(), "github:42", 7); err == nil {
				t.Fatalf("%s deployment authorized", mode)
			}
		})
	}
}
func TestDeploymentTreeReplacesFilesAndPreservesExecutableMode(t *testing.T) {
	f := newAccessFixture(t, "")
	f.connect("publish")
	files := map[string]githubapp.DeploymentSourceFile{"package.json": {Data: []byte(`{"name":"fixture"}`), Mode: "100644"}, "scripts/build.sh": {Data: []byte("#!/bin/sh\ntrue"), Mode: "100755"}, ".env": {Data: []byte("SECRET=private"), Mode: "100644"}}
	if _, err := f.access.DeploymentCommit(t.Context(), "github:42", 7, "main", "remote-head", files); err != nil {
		t.Fatal(err)
	}
	delete(files, "scripts/build.sh")
	if _, err := f.access.DeploymentCommit(t.Context(), "github:42", 7, "main", "remote-head", files); err != nil {
		t.Fatal(err)
	}
	f.gitMu.Lock()
	defer f.gitMu.Unlock()
	if len(f.deploymentTrees) != 2 {
		t.Fatal("missing snapshot trees")
	}
	for _, tree := range f.deploymentTrees {
		if _, ok := tree["base_tree"]; ok {
			t.Fatal("snapshot overlaid the old tree")
		}
	}
	entries := f.deploymentTrees[0]["tree"].([]any)
	if len(entries) != 2 {
		t.Fatal("private file entered snapshot")
	}
	if entries[1].(map[string]any)["mode"] != "100755" {
		t.Fatal("executable bit lost")
	}
	if len(f.deploymentTrees[1]["tree"].([]any)) != 1 {
		t.Fatal("deleted file retained in next snapshot")
	}
}
func TestCheckoutUsesReadOnlySelectedRepositoryToken(t *testing.T) {
	f := newAccessFixture(t, "")
	f.connect("publish")
	token, err := f.access.DeploymentReadToken(t.Context(), "github:42", 7, "main", "remote-head")
	if err != nil || token != "one-repo-only" {
		t.Fatal(token, err)
	}
	f.gitMu.Lock()
	defer f.gitMu.Unlock()
	if len(f.grantLevels) == 0 || f.grantLevels[len(f.grantLevels)-1] != "read" {
		t.Fatal("checkout minted a write token")
	}
}

func TestDeploymentCheckoutRechecksRevocationAndDisconnect(t *testing.T) {
	f := newAccessFixture(t, "")
	f.connect("publish")
	if _, err := f.access.DeploymentRepository(t.Context(), "github:42", 7); err != nil {
		t.Fatal(err)
	}
	before := f.grants.Load()
	f.revoked.Store(true)
	if _, err := f.access.DeploymentReadToken(t.Context(), "github:42", 7, "main", "remote-head"); err == nil {
		t.Fatal("revoked installation received a token")
	}
	if f.grants.Load() != before {
		t.Fatal("revoked checkout minted a token")
	}
	f.revoked.Store(false)
	if err := f.store.SetGitHubConnection(t.Context(), "github:42", "publish", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.access.DeploymentReadToken(t.Context(), "github:42", 7, "main", "remote-head"); err == nil {
		t.Fatal("disconnected user received a token")
	}
}

func TestDeploymentExcludesEnvironmentExamplesWithoutChangingZIPPolicy(t *testing.T) {
	if !githubapp.ProjectFileAllowed(".env.example") {
		t.Fatal("ordinary source export policy changed")
	}
	for _, path := range []string{".env", ".env.example", "config/.env.production", ".github/workflows/build.yml", ".ssh/id_rsa"} {
		if githubapp.DeploymentFileAllowed(path) {
			t.Fatalf("private deployment path allowed: %s", path)
		}
	}
	for _, path := range []string{"package.json", "scripts/build.sh", "public/logo.svg"} {
		if !githubapp.DeploymentFileAllowed(path) {
			t.Fatalf("source unexpectedly excluded: %s", path)
		}
	}
}
