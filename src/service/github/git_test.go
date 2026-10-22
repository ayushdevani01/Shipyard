package githubapp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/github"
)

type gitAPIMock struct {
	t             *testing.T
	mu            sync.Mutex
	installToken  string
	parentSHA     string
	emptyRepo     bool
	emptyConflict bool // GET ref returns 409 Git Repository is empty
	defaultBranch string
	missingBranch string // GET this branch returns 404; default branch still exists
	initialized   bool   // set after Contents bootstrap
	blobs         map[string]string
	trees         []map[string]any
	commits       []map[string]any
	refUpdates    []map[string]string
	refCreates    []map[string]string
	contentsPuts  []map[string]string
}

func newGitAPIMock(t *testing.T, installToken, parentSHA string) (*gitAPIMock, *httptest.Server) {
	return newGitAPIMockWithOptions(t, installToken, parentSHA, false, false)
}

func newGitAPIMockWithOptions(t *testing.T, installToken, parentSHA string, emptyRepo, emptyConflict bool) (*gitAPIMock, *httptest.Server) {
	t.Helper()

	m := &gitAPIMock{
		t:             t,
		installToken:  installToken,
		parentSHA:     parentSHA,
		emptyRepo:     emptyRepo,
		emptyConflict: emptyConflict,
		defaultBranch: "main",
		blobs:         make(map[string]string),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return m, srv
}

func (m *gitAPIMock) handle(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()

	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(r.URL.Path, "/app/installations/") {
		if !strings.HasPrefix(auth, "Bearer ") {
			m.t.Errorf("installation request missing app JWT")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":      m.installToken,
			"expires_at": "2030-01-01T00:00:00Z",
		})
		return
	}

	if auth != "Bearer "+m.installToken {
		m.t.Errorf("git request Authorization = %q, want installation token", auth)
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/repos/shipyard/new-repo":
		if m.emptyRepo || m.emptyConflict {
			if !m.initialized {
				http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"default_branch": m.defaultBranch})
	case r.Method == http.MethodGet && (r.URL.Path == "/repos/shipyard/workspace" || r.URL.Path == "/repos/acme/demo" || strings.HasPrefix(r.URL.Path, "/repos/")) &&
		!strings.Contains(r.URL.Path, "/git/") && !strings.Contains(r.URL.Path, "/contents/"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"default_branch": m.defaultBranch})
	case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/contents/"):
		body, _ := io.ReadAll(r.Body)
		var req map[string]string
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("contents request: %v", err)
		}
		if req["content"] == "" || req["message"] == "" {
			m.t.Fatalf("contents missing fields: %+v", req)
		}
		m.contentsPuts = append(m.contentsPuts, req)
		m.initialized = true
		m.parentSHA = "contents-commit"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"commit": map[string]string{"sha": "contents-commit"},
		})
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/git/ref/heads/"):
		branch := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if (m.emptyRepo || m.emptyConflict) && !m.initialized {
			if m.emptyConflict {
				http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
				return
			}
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		if m.missingBranch != "" && branch == m.missingBranch && !m.initialized {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		sha := m.parentSHA
		if branch == m.defaultBranch && m.parentSHA != "" {
			sha = m.parentSHA
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": map[string]string{"sha": sha},
		})
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/git/commits/"):
		if (m.emptyRepo || m.emptyConflict) && !m.initialized {
			http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tree": map[string]string{"sha": "base-tree"},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/blobs"):
		if (m.emptyRepo || m.emptyConflict) && !m.initialized {
			http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Content  string `json:"content"`
			Encoding string `json:"encoding"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("blob request: %v", err)
		}
		if req.Encoding != "base64" {
			m.t.Errorf("blob encoding = %q, want base64", req.Encoding)
		}
		prefix := req.Content
		if len(prefix) > 8 {
			prefix = prefix[:8]
		}
		sha := fmt.Sprintf("blob-%s-%d", prefix, len(m.blobs)+1)
		m.blobs[sha] = req.Content
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/trees"):
		if (m.emptyRepo || m.emptyConflict) && !m.initialized {
			http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("tree request: %v", err)
		}
		m.trees = append(m.trees, req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "tree-new"})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/commits"):
		if (m.emptyRepo || m.emptyConflict) && !m.initialized {
			http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("commit request: %v", err)
		}
		m.commits = append(m.commits, req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "commit-new"})
	case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/git/refs/heads/"):
		body, _ := io.ReadAll(r.Body)
		var req map[string]string
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("ref request: %v", err)
		}
		m.refUpdates = append(m.refUpdates, req)
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
		body, _ := io.ReadAll(r.Body)
		var req map[string]string
		if err := json.Unmarshal(body, &req); err != nil {
			m.t.Fatalf("create ref request: %v", err)
		}
		m.refCreates = append(m.refCreates, req)
		w.WriteHeader(http.StatusCreated)
	default:
		m.t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}
}

func TestGitCreateBlobTreeCommitUpdateRef(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_test"
	mock, srv := newGitAPIMock(t, installToken, "parent-sha")

	app, err := githubapp.New(githubapp.Config{
		AppID:         7,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 42)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	ctx := context.Background()
	blobSHA, err := git.CreateBlob(ctx, "acme", "demo", []byte("hello"))
	if err != nil {
		t.Fatalf("CreateBlob: %v", err)
	}
	if blobSHA == "" {
		t.Fatal("expected blob sha")
	}

	treeSHA, err := git.CreateTree(ctx, "acme", "demo", []githubapp.TreeEntry{
		{Path: "README.md", Mode: "100644", Type: "blob", SHA: blobSHA},
	}, "parent-tree")
	if err != nil {
		t.Fatalf("CreateTree: %v", err)
	}
	if treeSHA != "tree-new" {
		t.Fatalf("tree sha = %q, want tree-new", treeSHA)
	}

	commitSHA, err := git.CreateCommit(ctx, "acme", "demo", "msg", treeSHA, "parent-sha")
	if err != nil {
		t.Fatalf("CreateCommit: %v", err)
	}
	if commitSHA != "commit-new" {
		t.Fatalf("commit sha = %q, want commit-new", commitSHA)
	}

	if err := git.UpdateRef(ctx, "acme", "demo", "main", commitSHA); err != nil {
		t.Fatalf("UpdateRef: %v", err)
	}

	if len(mock.trees) != 1 {
		t.Fatalf("trees created = %d, want 1", len(mock.trees))
	}
	if len(mock.commits) != 1 {
		t.Fatalf("commits created = %d, want 1", len(mock.commits))
	}
	if len(mock.refUpdates) != 1 || mock.refUpdates[0]["sha"] != "commit-new" {
		t.Fatalf("ref update = %+v", mock.refUpdates)
	}
}

func TestPushSnapshotCreatesSingleCommit(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_push"
	mock, srv := newGitAPIMock(t, installToken, "base-commit")

	app, err := githubapp.New(githubapp.Config{
		AppID:         11,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 9001)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	commitSHA, err := git.PushSnapshot(
		context.Background(),
		9001,
		"shipyard",
		"workspace",
		"main",
		map[string][]byte{
			"app/page.tsx": []byte("export default function Page() {}"),
			"README.md":    []byte("# Shipyard"),
		},
		"snapshot: agent turn 3",
	)
	if err != nil {
		t.Fatalf("PushSnapshot: %v", err)
	}
	if commitSHA != "commit-new" {
		t.Fatalf("commit sha = %q, want commit-new", commitSHA)
	}

	if len(mock.blobs) != 2 {
		t.Fatalf("blob count = %d, want 2", len(mock.blobs))
	}
	if len(mock.trees) != 1 {
		t.Fatalf("tree count = %d, want 1", len(mock.trees))
	}
	if len(mock.commits) != 1 {
		t.Fatalf("commit count = %d, want 1", len(mock.commits))
	}
	if mock.commits[0]["message"] != "snapshot: agent turn 3" {
		t.Fatalf("commit message = %v", mock.commits[0]["message"])
	}
	parents, ok := mock.commits[0]["parents"].([]any)
	if !ok || len(parents) != 1 || parents[0] != "base-commit" {
		t.Fatalf("commit parents = %v", mock.commits[0]["parents"])
	}
	if len(mock.refUpdates) != 1 {
		t.Fatalf("ref updates = %d, want 1", len(mock.refUpdates))
	}
}

func TestPushSnapshotEmptyRepoUsesContentsAPI(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_empty"
	mock, srv := newGitAPIMockWithOptions(t, installToken, "", true, false)

	app, err := githubapp.New(githubapp.Config{
		AppID:         13,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 7001)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	commitSHA, err := git.PushSnapshot(
		context.Background(),
		7001,
		"shipyard",
		"new-repo",
		"main",
		map[string][]byte{
			"README.md": []byte("# Hello"),
		},
		"initial snapshot",
	)
	if err != nil {
		t.Fatalf("PushSnapshot: %v", err)
	}
	if commitSHA != "contents-commit" {
		t.Fatalf("commit sha = %q, want contents-commit", commitSHA)
	}

	if len(mock.contentsPuts) != 1 {
		t.Fatalf("contents puts = %d, want 1", len(mock.contentsPuts))
	}
	if mock.contentsPuts[0]["message"] != "initial snapshot" {
		t.Fatalf("contents message = %q", mock.contentsPuts[0]["message"])
	}
	if mock.contentsPuts[0]["branch"] != "main" {
		t.Fatalf("contents branch = %q", mock.contentsPuts[0]["branch"])
	}
	// Git Database create-ref must not be used on a truly empty repo.
	if len(mock.refCreates) != 0 {
		t.Fatalf("ref creates = %d, want 0 (Contents API bootstraps empty repos)", len(mock.refCreates))
	}
	if len(mock.blobs) != 0 {
		t.Fatalf("blobs = %d, want 0 for single-file empty bootstrap", len(mock.blobs))
	}
}

func TestPushSnapshotEmptyRepoConflict409(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_409"
	mock, srv := newGitAPIMockWithOptions(t, installToken, "", false, true)

	app, err := githubapp.New(githubapp.Config{
		AppID:         14,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 7002)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	commitSHA, err := git.PushSnapshot(
		context.Background(),
		7002,
		"shipyard",
		"new-repo",
		"main",
		map[string][]byte{"app.go": []byte("package main")},
		"boot",
	)
	if err != nil {
		t.Fatalf("PushSnapshot: %v", err)
	}
	if commitSHA != "contents-commit" {
		t.Fatalf("commit sha = %q, want contents-commit", commitSHA)
	}
	if len(mock.contentsPuts) != 1 {
		t.Fatalf("contents puts = %d, want 1", len(mock.contentsPuts))
	}
}

func TestPushSnapshotEmptyRepoMultiFileThenGitDB(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_multi"
	mock, srv := newGitAPIMockWithOptions(t, installToken, "", false, true)

	app, err := githubapp.New(githubapp.Config{
		AppID:         15,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 7003)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	commitSHA, err := git.PushSnapshot(
		context.Background(),
		7003,
		"shipyard",
		"new-repo",
		"main",
		map[string][]byte{
			"README.md": []byte("# Hi"),
			"main.go":   []byte("package main"),
		},
		"full snapshot",
	)
	if err != nil {
		t.Fatalf("PushSnapshot: %v", err)
	}
	if commitSHA != "commit-new" {
		t.Fatalf("commit sha = %q, want commit-new (Git DB after Contents bootstrap)", commitSHA)
	}
	if len(mock.contentsPuts) != 1 {
		t.Fatalf("contents puts = %d, want 1 bootstrap", len(mock.contentsPuts))
	}
	if len(mock.blobs) != 2 {
		t.Fatalf("blobs = %d, want 2", len(mock.blobs))
	}
	if len(mock.refUpdates) != 1 {
		t.Fatalf("ref updates = %d, want 1", len(mock.refUpdates))
	}
	parents, ok := mock.commits[0]["parents"].([]any)
	if !ok || len(parents) != 1 || parents[0] != "contents-commit" {
		t.Fatalf("commit parents = %v, want [contents-commit]", mock.commits[0]["parents"])
	}
}

func TestPushSnapshotMissingBranchParentsDefault(t *testing.T) {
	t.Parallel()

	const installToken = "ghs_branch"
	mock, srv := newGitAPIMock(t, installToken, "main-head")
	mock.missingBranch = "shipyard"
	mock.defaultBranch = "main"

	app, err := githubapp.New(githubapp.Config{
		AppID:         16,
		PrivateKeyPEM: testPrivateKeyPEM(t),
		APIBaseURL:    srv.URL,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	git, err := app.GitClient(context.Background(), 8001)
	if err != nil {
		t.Fatalf("GitClient: %v", err)
	}

	commitSHA, err := git.PushSnapshot(
		context.Background(),
		8001,
		"shipyard",
		"workspace",
		"shipyard",
		map[string][]byte{"note.txt": []byte("hi")},
		"feature branch",
	)
	if err != nil {
		t.Fatalf("PushSnapshot: %v", err)
	}
	if commitSHA != "commit-new" {
		t.Fatalf("commit sha = %q, want commit-new", commitSHA)
	}
	parents, ok := mock.commits[0]["parents"].([]any)
	if !ok || len(parents) != 1 || parents[0] != "main-head" {
		t.Fatalf("commit parents = %v, want [main-head]", mock.commits[0]["parents"])
	}
	if len(mock.refCreates) != 1 {
		t.Fatalf("ref creates = %d, want 1", len(mock.refCreates))
	}
	if mock.refCreates[0]["ref"] != "refs/heads/shipyard" {
		t.Fatalf("ref create = %+v", mock.refCreates[0])
	}
	if len(mock.refUpdates) != 0 {
		t.Fatalf("ref updates = %d, want 0", len(mock.refUpdates))
	}
}
