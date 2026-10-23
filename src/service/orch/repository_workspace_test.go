package orch_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayushdevani01/shipyard/src/repo"
	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

func TestRepositoryImportDoesNotOverlayStarterAndExportsOnlyOwnedSource(t *testing.T) {
	root := t.TempDir()
	o := orch.New(orch.Config{Store: repo.NewMemoryStore(), Postgres: postgres.NewMemory(), MicroVM: microvm.NewFake(), WorkspaceRoot: root})
	files := map[string][]byte{"package.json": []byte(`{"dependencies":{"next":"16"},"scripts":{"dev":"next dev"}}`), "app/page.tsx": []byte("custom application source"), "public/image.png": {0, 1, 2}}
	p, err := o.ImportRepository(t.Context(), "github:42", "shipyard", "Imported app", githubapp.Repository{}, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{"app/layout.tsx", "components/shipyard-preview-bridge.tsx"} {
		if _, err = os.Stat(filepath.Join(root, p.ID, filepath.FromSlash(extra))); !os.IsNotExist(err) {
			t.Fatalf("starter file overlaid imported application: %s", extra)
		}
	}
	if _, err = o.RepositorySnapshot(t.Context(), "github:99", "shipyard", p.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal("export crossed project ownership")
	}
	if _, err = o.RepositorySnapshot(t.Context(), "github:42", "other-app", p.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal("export crossed application audience")
	}
	if err = os.WriteFile(filepath.Join(root, p.ID, "private.pem"), []byte("excluded"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := o.RepositorySnapshot(t.Context(), "github:42", "shipyard", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != len(files) || string(snapshot["app/page.tsx"]) != "custom application source" || snapshot[".env"] != nil || snapshot["private.pem"] != nil {
		t.Fatal("snapshot changed source or included credentials")
	}
}
