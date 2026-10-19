package repo_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayushdevani01/shipyard/src/repo"
)

func TestGitHubConnectionsPersistWithOwnerAndPurposeIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := repo.NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetGitHubConnection(t.Context(), "github:42", "import", "envelope-ciphertext"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := repo.NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	value, err := reloaded.GetGitHubConnection(t.Context(), "github:42", "import")
	if err != nil || value != "envelope-ciphertext" {
		t.Fatal("connection did not persist")
	}
	for _, target := range [][2]string{{"github:99", "import"}, {"github:42", "publish"}} {
		if _, err = reloaded.GetGitHubConnection(t.Context(), target[0], target[1]); !errors.Is(err, repo.ErrNotFound) {
			t.Fatal("connection crossed owner/purpose")
		}
	}
	if err = reloaded.SetGitHubConnection(t.Context(), "github:42", "import", ""); err != nil {
		t.Fatal(err)
	}
	reloaded, err = repo.NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reloaded.GetGitHubConnection(t.Context(), "github:42", "import"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal("disconnect was not durable")
	}
}
