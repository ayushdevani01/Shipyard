package publish

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	return Config{Root: t.TempDir(), WorkspaceRoot: t.TempDir(), Domain: "shipyard.test", Build: func(ctx context.Context, id, dir string, log func(string) error, compute func(string) error) error {
		if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
			return errors.New("private source was copied")
		}
		data, err := os.ReadFile(filepath.Join(dir, "page.html"))
		if err != nil {
			return err
		}
		if string(data) == "fail" {
			return errors.New("intentional build failure")
		}
		if err := os.Mkdir(filepath.Join(dir, "dist"), 0755); err != nil {
			return err
		}
		if err := log("build output\n"); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "dist", "index.html"), data, 0644)
	}}
}

func startVersion(t *testing.T, s *Service, id, body string) Version {
	t.Helper()
	state, err := s.Start(id, "example", map[string]SourceFile{"page.html": {Data: []byte(body), Mode: 0644}, ".env": {Data: []byte("SECRET=value"), Mode: 0600}})
	if err != nil {
		t.Fatal(err)
	}
	version := state.Versions[0].ID
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, v := range s.Status(id, "example").Versions {
			if v.ID == version && (v.Status == "ready" || v.Status == "failed") {
				return v
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("build did not finish")
	return Version{}
}

func getWebsite(s *Service, host, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "https://"+host+path, nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestPublicationLifecyclePersistsAndPreservesLiveVersion(t *testing.T) {
	cfg := testConfig(t)
	s, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	first := startVersion(t, s, id, "<h1>first</h1>")
	if first.Status != "ready" {
		t.Fatal(first)
	}
	second := startVersion(t, s, id, "<h1>second</h1>")
	if second.Status != "ready" {
		t.Fatal(second)
	}
	failed := startVersion(t, s, id, "fail")
	if failed.Status != "failed" || !strings.Contains(failed.Log, "intentional build failure") {
		t.Fatal(failed)
	}
	if s.Status(id, "").ActiveID != second.ID {
		t.Fatal("failed update replaced live version")
	}
	if got := getWebsite(s, "example.shipyard.test", "/"); got.Code != 200 || !strings.Contains(got.Body.String(), "second") {
		t.Fatal(got)
	}
	if _, err := s.Activate(id, failed.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("activated failed version: %v", err)
	}
	if _, err := s.Activate(id, first.ID); err != nil {
		t.Fatal(err)
	}
	if got := getWebsite(s, "example.shipyard.test", "/client/route"); got.Code != 200 || !strings.Contains(got.Body.String(), "first") {
		t.Fatal(got)
	}
	s.Close()
	s, err = New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Status(id, "").ActiveID != first.ID {
		t.Fatal("active version not restored")
	}
	if err := s.Unpublish(id); err != nil {
		t.Fatal(err)
	}
	if got := getWebsite(s, "example.shipyard.test", "/"); got.Code != 404 {
		t.Fatalf("unpublished status: %d", got.Code)
	}
	if _, err := s.Activate(id, second.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Status(id, "").Versions) != 3 {
		t.Fatal("history lost")
	}
	for _, host := range []string{"preview.shipyard.test", "www.shipyard.test", "other.shipyard.test", "example.attacker.test", "nested.example.shipyard.test"} {
		if got := getWebsite(s, host, "/"); got.Code != 404 {
			t.Fatalf("served reserved or unknown host %s", host)
		}
	}
	for _, path := range []string{"/.env", "/../state.json", "/.git/config"} {
		if got := getWebsite(s, "example.shipyard.test", path); got.Code != 404 {
			t.Fatalf("served private path %s", path)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "https://example.shipyard.test/", nil)
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if response.Code != 405 {
		t.Fatal("static gateway accepted a write")
	}
	files, _ := os.ReadDir(cfg.WorkspaceRoot)
	if len(files) != 0 {
		t.Fatal("build snapshots not removed")
	}
}

func TestConcurrentPublishAndHostnameOwnership(t *testing.T) {
	cfg := testConfig(t)
	cfg.Build = func(ctx context.Context, _, _ string, _ func(string) error, _ func(string) error) error {
		<-ctx.Done()
		return ctx.Err()
	}
	s, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	first, err := s.Start(id, "example", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Start(id, "example", nil)
	if err != nil || len(second.Versions) != 1 || second.Versions[0].ID != first.Versions[0].ID {
		t.Fatal("duplicate build launched")
	}
	if _, err := s.Start(uuid.NewString(), "example", nil); !errors.Is(err, ErrConflict) {
		t.Fatal("hostname takeover allowed")
	}
	for _, slug := range []string{"www", "api", "preview", "../escape", "nested.host", "UpperCase"} {
		if _, err := s.Start(uuid.NewString(), slug, nil); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid hostname accepted: %s", slug)
		}
	}
	if err := s.Unpublish(id); !errors.Is(err, ErrConflict) {
		t.Fatal("unpublish raced active build")
	}
	s.Close()
}

func TestArtifactValidationRejectsPrivateFilesAndSymlinks(t *testing.T) {
	for _, invalid := range []string{".env", "link", "missing-index"} {
		t.Run(invalid, func(t *testing.T) {
			cfg := testConfig(t)
			if invalid == "link" {
				probe := filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(cfg.Root, probe); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}
			cfg.Build = func(_ context.Context, _, dir string, _ func(string) error, _ func(string) error) error {
				if err := os.Mkdir(filepath.Join(dir, "dist"), 0755); err != nil {
					return err
				}
				if invalid == "missing-index" {
					return nil
				}
				if err := os.WriteFile(filepath.Join(dir, "dist", "index.html"), []byte("safe"), 0644); err != nil {
					return err
				}
				if invalid == "link" {
					return os.Symlink(filepath.Join(dir, "page.html"), filepath.Join(dir, "dist", "link"))
				}
				return os.WriteFile(filepath.Join(dir, "dist", ".env"), []byte("private"), 0644)
			}
			s, err := New(t.Context(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			id := uuid.NewString()
			version := startVersion(t, s, id, "source")
			if version.Status != "failed" || s.Status(id, "").ActiveID != "" {
				t.Fatal("unsafe artifact became live")
			}
		})
	}
}

func TestRestartFailsInterruptedBuildAndCleansCompute(t *testing.T) {
	cfg := testConfig(t)
	id, version := uuid.NewString(), uuid.NewString()
	state := journal{ProjectID: id, Slug: "example", Versions: []Version{{ID: version, Status: "building"}}, Compute: map[string]string{version: "test-task"}}
	initial, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := initial.save(state); err != nil {
		t.Fatal(err)
	}
	initial.Close()
	cleaned := make(chan string, 1)
	cfg.Cleanup = func(_ context.Context, handle string) error { cleaned <- handle; return nil }
	restarted, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if got := restarted.Status(id, ""); got.Versions[0].Status != "failed" || got.ActiveID != "" {
		t.Fatal(got)
	}
	select {
	case handle := <-cleaned:
		if handle != "test-task" {
			t.Fatal(handle)
		}
	case <-time.After(time.Second):
		t.Fatal("orphan task cleanup not called")
	}
}
