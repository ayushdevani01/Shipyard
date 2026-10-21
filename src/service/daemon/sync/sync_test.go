package sync_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	dsync "github.com/ayushdevani01/shipyard/src/service/daemon/sync"
)

func pollOnly() *bool {
	v := false
	return &v
}

func TestDefaultDebounceIs500ms(t *testing.T) {
	t.Parallel()
	if got := dsync.DefaultDebounce(); got != 500*time.Millisecond {
		t.Fatalf("DefaultDebounce() = %v, want 500ms", got)
	}
	if got := dsync.DefaultCeiling(); got != 5*time.Second {
		t.Fatalf("DefaultCeiling() = %v, want 5s", got)
	}

	d, err := dsync.New(dsync.Config{
		WorkDir: t.TempDir(),
		Store:   dsync.NewLocalFS(t.TempDir()),
		// Debounce/Ceiling unset / zero → defaults
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := d.DebounceForTest(); got != 500*time.Millisecond {
		t.Fatalf("effective Debounce = %v, want 500ms", got)
	}
	if got := d.CeilingForTest(); got != 5*time.Second {
		t.Fatalf("effective Ceiling = %v, want 5s", got)
	}
}

func TestSyncDebouncesUploadBatch(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)

	// Debounce must be >> poll interval so we can assert the reset window
	// (past the original deadline, before the reset deadline) without races.
	const debounce = 400 * time.Millisecond
	const poll = 40 * time.Millisecond
	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     debounce,
		UseFSNotify:  pollOnly(),
		PollInterval: poll,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := d.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = d.Stop() }()

	writeFile(t, filepath.Join(workDir, "a.txt"), "one")
	writeFile(t, filepath.Join(workDir, "b.txt"), "two")
	writeFile(t, filepath.Join(workDir, "a.txt"), "one-updated")

	// No upload before the idle debounce window elapses.
	time.Sleep(120 * time.Millisecond)
	if storeObjectCount(t, mirror) != 0 {
		t.Fatal("expected no uploads before debounce idle window")
	}

	// Further writes must reset AfterFunc so the original deadline does not flush.
	// Check after original deadline (~detect+400ms) would have passed, but before
	// the reset deadline (~c-detect+400ms).
	writeFile(t, filepath.Join(workDir, "c.txt"), "three")
	time.Sleep(350 * time.Millisecond) // total ~470ms from first batch; reset keeps quiet
	if storeObjectCount(t, mirror) != 0 {
		t.Fatal("expected no uploads after debounce timer reset")
	}

	waitFor(t, 3*time.Second, func() bool {
		return storeObjectCount(t, mirror) >= 3
	})

	data, err := os.ReadFile(filepath.Join(mirror, "a.txt"))
	if err != nil {
		t.Fatalf("read mirrored a.txt: %v", err)
	}
	if string(data) != "one-updated" {
		t.Fatalf("mirrored a.txt = %q, want one-updated", data)
	}
}

func TestSyncIgnoresTransientDirs(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)

	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     100 * time.Millisecond,
		UseFSNotify:  pollOnly(),
		PollInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := d.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = d.Stop() }()

	writeFile(t, filepath.Join(workDir, "src", "app.go"), "package main")
	writeFile(t, filepath.Join(workDir, "node_modules", "pkg", "index.js"), "ignored")
	writeFile(t, filepath.Join(workDir, ".next", "cache", "x"), "ignored")
	writeFile(t, filepath.Join(workDir, ".cache", "y"), "ignored")

	waitFor(t, 3*time.Second, func() bool {
		return storeObjectCount(t, mirror) >= 1
	})

	if _, err := os.Stat(filepath.Join(mirror, "src", "app.go")); err != nil {
		t.Fatalf("expected src/app.go synced: %v", err)
	}
	for _, ignored := range []string{
		filepath.Join("node_modules", "pkg", "index.js"),
		filepath.Join(".next", "cache", "x"),
		filepath.Join(".cache", "y"),
	} {
		if _, err := os.Stat(filepath.Join(mirror, ignored)); !os.IsNotExist(err) {
			t.Fatalf("expected %s not synced, err = %v", ignored, err)
		}
	}
}

func TestSyncExcludesCredentialFiles(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)

	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     100 * time.Millisecond,
		UseFSNotify:  pollOnly(),
		PollInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := d.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = d.Stop() }()

	writeFile(t, filepath.Join(workDir, ".claude", "projects", "p.json"), `{"ok":true}`)
	writeFile(t, filepath.Join(workDir, ".claude", ".credentials.json"), `{"secret":true}`)
	writeFile(t, filepath.Join(workDir, ".local", "share", "opencode", "auth.json"), `{"token":"x"}`)
	writeFile(t, filepath.Join(workDir, ".codex", "auth.json"), `{"token":"y"}`)
	writeFile(t, filepath.Join(workDir, ".opencode", "auth.json"), `{"token":"z"}`)

	waitFor(t, 3*time.Second, func() bool {
		_, err := os.Stat(filepath.Join(mirror, ".claude", "projects", "p.json"))
		return err == nil
	})

	if _, err := os.Stat(filepath.Join(mirror, ".claude", "projects", "p.json")); err != nil {
		t.Fatalf("expected claude project file synced: %v", err)
	}
	for _, cred := range []string{
		filepath.Join(".claude", ".credentials.json"),
		filepath.Join(".local", "share", "opencode", "auth.json"),
		filepath.Join(".codex", "auth.json"),
		filepath.Join(".opencode", "auth.json"),
	} {
		if _, err := os.Stat(filepath.Join(mirror, cred)); !os.IsNotExist(err) {
			t.Fatalf("expected credential %s excluded, err = %v", cred, err)
		}
	}
}

func TestSyncCeilingFlushesUnderContinuousWrites(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)

	const (
		debounce = 300 * time.Millisecond
		ceiling  = 450 * time.Millisecond
		poll     = 40 * time.Millisecond
	)
	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     debounce,
		Ceiling:      ceiling,
		UseFSNotify:  pollOnly(),
		PollInterval: poll,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := d.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = d.Stop() }()

	path := filepath.Join(workDir, "busy.txt")
	deadline := time.Now().Add(ceiling + 200*time.Millisecond)
	n := 0
	for time.Now().Before(deadline) {
		n++
		writeFile(t, path, fmt.Sprintf("v%d", n))
		time.Sleep(80 * time.Millisecond) // keep resetting idle debounce
	}

	waitFor(t, 2*time.Second, func() bool {
		return storeObjectCount(t, mirror) >= 1
	})
}

func TestFlushDrainsPendingImmediately(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)

	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     time.Hour, // never idle-flush during test
		Ceiling:      time.Hour,
		UseFSNotify:  pollOnly(),
		PollInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := d.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = d.Stop() }()

	writeFile(t, filepath.Join(workDir, "urgent.txt"), "now")
	time.Sleep(120 * time.Millisecond) // allow poll to mark dirty
	if storeObjectCount(t, mirror) != 0 {
		t.Fatal("expected no upload before Flush")
	}
	if err := d.Flush(context.Background()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(mirror, "urgent.txt"))
	if err != nil {
		t.Fatalf("read after Flush: %v", err)
	}
	if string(data) != "now" {
		t.Fatalf("mirrored = %q, want now", data)
	}
}

func seedStore(t *testing.T, store *dsync.LocalFS, files map[string]string) {
	t.Helper()
	ctx := context.Background()
	for key, body := range files {
		if err := store.Put(ctx, key, []byte(body)); err != nil {
			t.Fatalf("seed Put %q: %v", key, err)
		}
	}
}

func assertRestoredFiles(t *testing.T, workDir string, want map[string]string) {
	t.Helper()
	for key, body := range want {
		path := filepath.Join(workDir, filepath.FromSlash(key))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read restored %s: %v", key, err)
		}
		if string(data) != body {
			t.Fatalf("restored %s = %q, want %q", key, data, body)
		}
	}
}

func assertPathsMissing(t *testing.T, workDir string, keys []string) {
	t.Helper()
	for _, key := range keys {
		path := filepath.Join(workDir, filepath.FromSlash(key))
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expected %s absent from workDir, stat err = %v", key, err)
		}
	}
}

func workDirFileCount(t *testing.T, workDir string) int {
	t.Helper()
	count := 0
	err := filepath.Walk(workDir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk workDir: %v", err)
	}
	return count
}

// TestRestoreOnStart verifies seed store → empty workDir → Restore → Start → upload.
func TestRestoreOnStart(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	mirror := t.TempDir()
	store := dsync.NewLocalFS(mirror)
	ctx := context.Background()

	seeded := map[string]string{
		"README.md":               "# shipyard",
		"src/app.go":              "package main",
		".git/HEAD":               "ref: refs/heads/main",
		".claude/projects/p.json": `{"ok":true}`,
	}
	seedStore(t, store, seeded)
	seedStore(t, store, map[string]string{
		"node_modules/react/index.js":     "ignored",
		".next/cache/build-manifest.json": "ignored",
		".claude/.credentials.json":       `{"secret":true}`,
	})

	if workDirFileCount(t, workDir) != 0 {
		t.Fatal("workDir must be empty before restore")
	}

	d, err := dsync.New(dsync.Config{
		WorkDir:      workDir,
		Store:        store,
		Debounce:     100 * time.Millisecond,
		UseFSNotify:  pollOnly(),
		PollInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := d.Restore(ctx); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	assertRestoredFiles(t, workDir, seeded)
	assertPathsMissing(t, workDir, []string{
		"node_modules/react/index.js",
		".next/cache/build-manifest.json",
		".claude/.credentials.json",
	})
	if got := workDirFileCount(t, workDir); got != len(seeded) {
		t.Fatalf("workDir file count = %d, want %d", got, len(seeded))
	}

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := d.Start(runCtx); err != nil {
		t.Fatalf("Start after restore: %v", err)
	}
	defer func() { _ = d.Stop() }()

	writeFile(t, filepath.Join(workDir, "README.md"), "# shipyard updated")
	waitFor(t, 3*time.Second, func() bool {
		data, err := os.ReadFile(filepath.Join(mirror, "README.md"))
		return err == nil && string(data) == "# shipyard updated"
	})
}

func TestRestoreOnStart_EmptyStore(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	store := dsync.NewLocalFS(t.TempDir())
	d, err := dsync.New(dsync.Config{WorkDir: workDir, Store: store})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := d.Restore(context.Background()); err != nil {
		t.Fatalf("Restore empty store: %v", err)
	}
	if workDirFileCount(t, workDir) != 0 {
		t.Fatal("expected empty workDir after restore from empty store")
	}
}

func TestRestoreOnStart_ContextCancelled(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	store := dsync.NewLocalFS(t.TempDir())
	seedStore(t, store, map[string]string{"a.txt": "a"})

	d, err := dsync.New(dsync.Config{WorkDir: workDir, Store: store})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Restore(ctx); err == nil {
		t.Fatal("Restore with cancelled context: expected error, got nil")
	}
}

func TestRestoreOnStart_Idempotent(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	store := dsync.NewLocalFS(t.TempDir())
	seedStore(t, store, map[string]string{"x.txt": "same"})

	d, err := dsync.New(dsync.Config{WorkDir: workDir, Store: store})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := d.Restore(context.Background()); err != nil {
			t.Fatalf("Restore pass %d: %v", i+1, err)
		}
	}
	assertRestoredFiles(t, workDir, map[string]string{"x.txt": "same"})
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func storeObjectCount(t *testing.T, mirror string) int {
	t.Helper()
	count := 0
	_ = filepath.Walk(mirror, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			count++
		}
		return nil
	})
	return count
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}
