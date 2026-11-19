package launchpad

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/google/uuid"
)

type memoryJobs struct {
	mu     sync.Mutex
	jobs   map[string]Job
	nonces map[string]bool
}

func newMemoryJobs() *memoryJobs {
	return &memoryJobs{jobs: map[string]Job{}, nonces: map[string]bool{}}
}
func (m *memoryJobs) Insert(_ context.Context, j *Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.jobs[j.ID]; ok {
		return ErrConflict
	}
	for _, old := range m.jobs {
		if old.Project == j.Project && old.Active {
			return ErrConflict
		}
	}
	m.jobs[j.ID] = *j
	return nil
}
func (m *memoryJobs) Get(_ context.Context, id string) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &j, nil
}
func (m *memoryJobs) History(_ context.Context, project string) ([]Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Job
	for _, j := range m.jobs {
		if j.Project == project {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}
func (m *memoryJobs) Acquire(_ context.Context, lease string) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, j := range m.jobs {
		if j.Active && j.LeaseUntil.Before(time.Now()) {
			j.Lease = lease
			j.LeaseUntil = time.Now().Add(time.Minute)
			m.jobs[id] = j
			return &j, nil
		}
	}
	return nil, ErrNotFound
}
func (m *memoryJobs) Save(_ context.Context, j *Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.jobs[j.ID]
	if old.Lease != j.Lease {
		return ErrConflict
	}
	copy := *j
	copy.DeploymentID = old.DeploymentID
	m.jobs[j.ID] = copy
	return nil
}
func (m *memoryJobs) Renew(_ context.Context, id, lease string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j.Lease != lease || !j.Active {
		return ErrConflict
	}
	j.LeaseUntil = time.Now().Add(time.Minute)
	m.jobs[id] = j
	return nil
}
func (m *memoryJobs) Bind(_ context.Context, id, deployment string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if j.DeploymentID != "" && j.DeploymentID != deployment {
		return ErrConflict
	}
	j.DeploymentID = deployment
	m.jobs[id] = j
	return nil
}
func (m *memoryJobs) Nonce(_ context.Context, n string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.nonces[n] {
		return ErrConflict
	}
	m.nonces[n] = true
	return nil
}
func (m *memoryJobs) claim(t *testing.T) *Job {
	t.Helper()
	m.mu.Lock()
	for id, j := range m.jobs {
		j.LeaseUntil = time.Now().Add(-time.Second)
		m.jobs[id] = j
	}
	m.mu.Unlock()
	j, err := m.Acquire(t.Context(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	return j
}

type fakeGit struct {
	mu           sync.Mutex
	head         string
	commits      int
	confirmCalls int
	loseRef      bool
	files        map[string]githubapp.DeploymentSourceFile
}

func (g *fakeGit) DeploymentRepository(_ context.Context, _ string, id int64) (githubapp.Repository, error) {
	r := githubapp.Repository{ID: id, Name: "private-app", Private: true, DefaultBranch: "main"}
	r.Owner.Login = "fixture"
	return r, nil
}
func (g *fakeGit) DeploymentCommit(_ context.Context, _ string, _ int64, _ string, expected string, files map[string]githubapp.DeploymentSourceFile) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if expected != g.head {
		return "", errors.New("unexpected branch head")
	}
	g.commits++
	g.files = files
	digest := sha256.Sum256([]byte(fmt.Sprintf("snapshot-%d", g.commits)))
	return hex.EncodeToString(digest[:])[:40], nil
}
func (g *fakeGit) ConfirmDeploymentCommit(_ context.Context, _ string, _ int64, _ string, expected, candidate string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.confirmCalls++
	if g.head == candidate {
		return nil
	}
	if g.head != expected {
		return errors.New("branch conflict")
	}
	g.head = candidate
	if g.loseRef {
		g.loseRef = false
		return errors.New("lost ref response")
	}
	return nil
}
func (g *fakeGit) DeploymentReadToken(context.Context, string, int64, string, string) (string, error) {
	return "read-only-fixture-token", nil
}

type harness struct {
	s            *Service
	store        *memoryJobs
	git          *fakeGit
	project      string
	key          []byte
	accepted     map[string]string
	lostResponse bool
	callback     bool
	state        Status
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{store: newMemoryJobs(), git: &fakeGit{}, project: uuid.NewString(), key: []byte(strings.Repeat("\x01", 32)), accepted: map[string]string{}, state: Status{Versions: []Release{}}}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := []byte{}
		if r.Body != nil {
			defer r.Body.Close()
			body, _ = io.ReadAll(r.Body)
		}
		if !ValidSignature(h.key, "launchpad", r.Header.Get("X-Shipyard-Timestamp"), r.Header.Get("X-Shipyard-Nonce"), r.Method, r.URL.RequestURI(), body, r.Header.Get("X-Shipyard-Signature"), time.Now()) {
			http.Error(w, "signature", 401)
			return
		}
		if r.Method == "POST" {
			var in struct {
				ProjectID, OperationID, CommitSHA, Branch, GitURL string
				RepositoryID                                      int64
			}
			if json.Unmarshal(body, &in) != nil {
				t.Error("invalid payload")
			}
			id := h.accepted[in.OperationID]
			if id == "" {
				id = fmt.Sprintf("%024x", len(h.accepted)+1)
				h.accepted[in.OperationID] = id
				h.state.Versions = append([]Release{{ID: id, OperationID: in.OperationID, CommitSHA: in.CommitSHA, Status: "building", CreatedAt: time.Now()}}, h.state.Versions...)
			}
			if h.callback {
				payload, _ := json.Marshal(map[string]any{"projectId": in.ProjectID, "operationId": in.OperationID, "deploymentId": id, "repositoryId": in.RepositoryID, "commitSha": in.CommitSHA})
				reply := h.checkout(payload, "a")
				if reply.Code != 200 {
					t.Errorf("early callback failed: %d %s", reply.Code, reply.Body.String())
				}
			}
			if h.lostResponse {
				h.lostResponse = false
				http.Error(w, "response lost", 503)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"projectId": "fixture", "deploymentId": id})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/logs") {
			_ = json.NewEncoder(w).Encode(map[string]string{"logs": "fixture build log"})
			return
		}
		_ = json.NewEncoder(w).Encode(h.state)
	}))
	t.Cleanup(remote.Close)
	ctx, cancel := context.WithCancel(t.Context())
	s, err := New(ctx, Config{Store: h.store, GitHub: h.git, Origin: remote.URL, Secret: hex.EncodeToString(h.key), Root: t.TempDir(), Projects: []string{h.project},
		Authorize: func(_ context.Context, owner, aud, project string) error {
			if owner != "owner" || aud != "shipyard" || project != h.project {
				return ErrNotFound
			}
			return nil
		},
		Snapshot: func(context.Context, string, string, string) (map[string]githubapp.DeploymentSourceFile, error) {
			return map[string]githubapp.DeploymentSourceFile{"package.json": {Data: []byte(`{"dependencies":{"next":"16"},"scripts":{"build":"next build"}}`), Mode: "100644"}, "scripts/build.sh": {Data: []byte("#!/bin/sh\ntrue"), Mode: "100755"}, ".env": {Data: []byte("SECRET=fixture")}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	s.Close()
	h.s = s
	return h
}
func (h *harness) checkout(body []byte, noncePrefix string) *httptest.ResponseRecorder {
	nonce := strings.Repeat(noncePrefix, 32)
	timestamp := fmt.Sprint(time.Now().Unix())
	r := httptest.NewRequest("POST", "https://ship-yard.page/v1/internal/launchpad/checkout", strings.NewReader(string(body)))
	r.Header.Set("X-Shipyard-Timestamp", timestamp)
	r.Header.Set("X-Shipyard-Nonce", nonce)
	r.Header.Set("X-Shipyard-Signature", Canonical(h.key, "shipyard", timestamp, nonce, "POST", r.URL.Path, body))
	w := httptest.NewRecorder()
	h.s.Checkout(w, r)
	return w
}

func TestLostResponsesResumeExactCommitAndBindEarlyCheckout(t *testing.T) {
	h := newHarness(t)
	h.git.loseRef = true
	operation := uuid.NewString()
	j, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, operation, 42, "")
	if err != nil {
		t.Fatal(err)
	}
	if j.Digest == "" || j.Phase != "queued" {
		t.Fatal("snapshot was not finalized before acceptance")
	}
	h.s.run(t.Context(), h.store.claim(t))
	saved, _ := h.store.Get(t.Context(), operation)
	if saved.Phase != "commit_prepared" || !saved.Active || saved.Candidate == "" {
		t.Fatal(saved)
	}
	h.lostResponse = true
	h.callback = true
	h.s.run(t.Context(), h.store.claim(t))
	saved, _ = h.store.Get(t.Context(), operation)
	if saved.Phase != "handoff_ready" || saved.DeploymentID == "" || !saved.RefConfirmed {
		t.Fatal(saved)
	}
	h.callback = false
	h.s.run(t.Context(), h.store.claim(t))
	saved, _ = h.store.Get(t.Context(), operation)
	if saved.Phase != "handed_off" || len(h.accepted) != 1 || h.git.commits != 1 {
		t.Fatal("lost response caused a duplicate commit or deployment")
	}
	if _, ok := h.git.files[".env"]; ok {
		t.Fatal("secret entered deployment snapshot")
	}
	if h.git.files["scripts/build.sh"].Mode != "100755" {
		t.Fatal("executable bit lost")
	}
	if entries, err := os.ReadDir(h.s.cfg.Root); err != nil || len(entries) != 0 {
		t.Fatal("confirmed snapshot bytes not removed")
	}
	h.state.ActiveID = saved.DeploymentID
	h.state.URL = "https://fixture.launch-pad.dev"
	h.state.Versions[0].Status = "ready"
	h.s.run(t.Context(), h.store.claim(t))
	saved, _ = h.store.Get(t.Context(), operation)
	if saved.Phase != "ready" || saved.Active {
		t.Fatal(saved)
	}
	if _, err := h.s.Start(t.Context(), "other", "shipyard", h.project, operation, 42, ""); !errors.Is(err, ErrConflict) {
		t.Fatal("cross-owner operation accepted")
	}
}

func TestPublishAdmissionSnapshotImmutabilityAndReplays(t *testing.T) {
	h := newHarness(t)
	op := uuid.NewString()
	first, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, op, 42, "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(h.s.cfg.Root, first.Snapshot))
	same, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, op, 42, "")
	if err != nil || same.ID != op {
		t.Fatal(err)
	}
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, op, 43, ""); !errors.Is(err, ErrConflict) {
		t.Fatal("changed repository accepted")
	}
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, op, 42, "different-release"); !errors.Is(err, ErrConflict) {
		t.Fatal("changed operation intent accepted")
	}
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, ""); !errors.Is(err, ErrConflict) {
		t.Fatal("parallel publication accepted")
	}
	after, _ := os.ReadFile(filepath.Join(h.s.cfg.Root, first.Snapshot))
	if string(data) != string(after) {
		t.Fatal("snapshot changed on replay")
	}
	h.s.cfg.Projects = nil
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, op, 42, ""); err != nil {
		t.Fatal("draining rejected accepted operation replay")
	}
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, ""); err == nil {
		t.Fatal("disabled allowlist accepted new operation")
	}
}

func TestCheckoutRejectsReplayTamperAndWrongBinding(t *testing.T) {
	h := newHarness(t)
	operation := uuid.NewString()
	j, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, operation, 42, "")
	if err != nil {
		t.Fatal(err)
	}
	h.s.run(t.Context(), h.store.claim(t))
	j, _ = h.store.Get(t.Context(), operation)
	payload := func(project, sha string) []byte {
		body, _ := json.Marshal(map[string]any{"projectId": project, "operationId": operation, "deploymentId": j.DeploymentID, "repositoryId": 42, "commitSha": sha})
		return body
	}
	if w := h.checkout(payload(uuid.NewString(), j.Candidate), "b"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := h.checkout(payload(h.project, strings.Repeat("f", 40)), "c"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	body := payload(h.project, j.Candidate)
	if w := h.checkout(body, "d"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := h.checkout(body, "d"); w.Code != 401 {
		t.Fatal("nonce reused")
	}
	h.s.cfg.Projects = nil
	if w := h.checkout(body, "e"); w.Code != 200 {
		t.Fatal("accepted checkout could not drain")
	}
}

func TestFailedReleaseKeepsLiveSiteAndRetryPinsSameSHA(t *testing.T) {
	h := newHarness(t)
	first, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, "")
	if err != nil {
		t.Fatal(err)
	}
	h.s.run(t.Context(), h.store.claim(t))
	first, _ = h.store.Get(t.Context(), first.ID)
	h.state.ActiveID = first.DeploymentID
	h.state.URL = "https://fixture.launch-pad.dev"
	h.state.Versions[0].Status = "ready"
	h.s.run(t.Context(), h.store.claim(t))
	second, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, "")
	if err != nil {
		t.Fatal(err)
	}
	h.s.run(t.Context(), h.store.claim(t))
	second, _ = h.store.Get(t.Context(), second.ID)
	h.state.Versions[0].Status = "failed"
	h.state.Versions[0].Error = "intentional fixture failure"
	h.s.run(t.Context(), h.store.claim(t))
	second, _ = h.store.Get(t.Context(), second.ID)
	if second.Active || second.Phase != "failed" || second.Error != "intentional fixture failure" || second.LiveID != first.DeploymentID {
		t.Fatal(second)
	}
	invalidOperation := uuid.NewString()
	if _, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, invalidOperation, 42, first.DeploymentID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("stale retry was accepted: %v", err)
	}
	if _, err := h.store.Get(t.Context(), invalidOperation); !errors.Is(err, ErrNotFound) {
		t.Fatal("stale retry changed publication history")
	}
	retry, err := h.s.Start(t.Context(), "owner", "shipyard", h.project, uuid.NewString(), 42, second.DeploymentID)
	if err != nil {
		t.Fatal(err)
	}
	if retry.Candidate != second.Candidate || !retry.RefConfirmed {
		t.Fatal("retry did not pin the failed SHA")
	}
	h.s.run(t.Context(), h.store.claim(t))
	retry, _ = h.store.Get(t.Context(), retry.ID)
	if retry.DeploymentID == second.DeploymentID || h.git.commits != 2 {
		t.Fatal("retry reused release ID or created a new source commit")
	}
	status, err := h.s.Status(t.Context(), "owner", h.project)
	if err != nil || status.ActiveID != first.DeploymentID {
		t.Fatal("failed update hid previous live site", err)
	}
}
