package sync_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	dsync "github.com/ayushdevani01/shipyard/src/service/daemon/sync"
)

func TestLocalFSListMissingRootIsEmpty(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "does-not-exist-yet")
	store := dsync.NewLocalFS(root)
	keys, err := store.List(context.Background(), "")
	if err != nil {
		t.Fatalf("List missing root: %v", err)
	}
	if len(keys) != 0 {
		t.Fatalf("List = %v, want empty", keys)
	}
}

func TestLocalFSPutGetListDelete(t *testing.T) {
	t.Parallel()

	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)
	ctx := context.Background()

	content := []byte("hello shipyard")
	if err := store.Put(ctx, "src/main.go", content); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := store.Get(ctx, "src/main.go")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("Get = %q, want %q", got, content)
	}

	mirrorPath := filepath.Join(mirror, "src", "main.go")
	data, err := os.ReadFile(mirrorPath)
	if err != nil {
		t.Fatalf("read mirror: %v", err)
	}
	if !bytes.Equal(data, content) {
		t.Fatalf("mirror file = %q, want %q", data, content)
	}

	keys, err := store.List(ctx, "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(keys) != 1 || keys[0] != "src/main.go" {
		t.Fatalf("List = %v, want [src/main.go]", keys)
	}

	if err := store.Delete(ctx, "src/main.go"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(mirrorPath); !os.IsNotExist(err) {
		t.Fatalf("expected mirror file removed, stat err = %v", err)
	}
}

func TestRestoreDownloadsAllObjects(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)
	ctx := context.Background()

	files := map[string]string{
		"README.md":              "# shipyard",
		".git/HEAD":              "ref: refs/heads/main",
		".claude/projects/a.json": `{"id":"a"}`,
	}
	for key, body := range files {
		if err := store.Put(ctx, key, []byte(body)); err != nil {
			t.Fatalf("Put %s: %v", key, err)
		}
	}

	d, err := dsync.New(dsync.Config{
		WorkDir: workDir,
		Store:   store,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := d.Restore(ctx); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	for key, want := range files {
		data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(key)))
		if err != nil {
			t.Fatalf("read restored %s: %v", key, err)
		}
		if string(data) != want {
			t.Fatalf("restored %s = %q, want %q", key, data, want)
		}
	}
}
