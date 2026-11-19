package launchpad

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	githubapp "github.com/ayushdevani01/shipyard/src/service/github"
	"github.com/google/uuid"
)

type GitHub interface {
	DeploymentRepository(context.Context, string, int64) (githubapp.Repository, error)
	DeploymentCommit(context.Context, string, int64, string, string, map[string]githubapp.DeploymentSourceFile) (string, error)
	ConfirmDeploymentCommit(context.Context, string, int64, string, string, string) error
	DeploymentReadToken(context.Context, string, int64, string, string) (string, error)
}
type Config struct {
	Store                Store
	GitHub               GitHub
	Origin, Secret, Root string
	Projects             []string
	Snapshot             func(context.Context, string, string, string) (map[string]githubapp.DeploymentSourceFile, error)
	Authorize            func(context.Context, string, string, string) error
	OnSite               func(context.Context, string, string, string) error
}
type Service struct {
	cfg    Config
	origin string
	key    []byte
	client *http.Client
	cancel context.CancelFunc
	wg     sync.WaitGroup
}
type Release struct {
	ID          string    `json:"id"`
	OperationID string    `json:"operationId"`
	CommitSHA   string    `json:"commitSha"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	Error       string    `json:"error"`
	Log         string    `json:"log"`
}
type Status struct {
	Provider     string    `json:"provider"`
	Available    bool      `json:"available"`
	Supported    bool      `json:"supported"`
	Reason       string    `json:"reason,omitempty"`
	URL          string    `json:"url"`
	ActiveID     string    `json:"activeId"`
	Versions     []Release `json:"versions"`
	RepositoryID int64     `json:"repositoryId,omitempty"`
	Branch       string    `json:"branch,omitempty"`
	Operation    *Job      `json:"operation,omitempty"`
	CanRollback  bool      `json:"canRollback"`
	CanUnpublish bool      `json:"canUnpublish"`
}

func validID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}
func New(ctx context.Context, cfg Config) (*Service, error) {
	origin, key, err := ParseConfig(cfg.Origin, cfg.Secret)
	if err != nil {
		return nil, err
	}
	if cfg.Store == nil || cfg.GitHub == nil || cfg.Snapshot == nil || cfg.Authorize == nil || !filepath.IsAbs(cfg.Root) {
		return nil, fmt.Errorf("LaunchPad publishing configuration is incomplete")
	}
	for _, id := range cfg.Projects {
		if !validID(id) {
			return nil, fmt.Errorf("invalid LaunchPad project allowlist")
		}
	}
	if err := os.MkdirAll(cfg.Root, 0700); err != nil {
		return nil, err
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s := &Service{cfg: cfg, origin: origin.String(), key: key, cancel: cancel, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.worker(workerCtx) }()
	return s, nil
}
func (s *Service) Close() { s.cancel(); s.wg.Wait() }
func (s *Service) Allowed(project string) bool {
	for _, id := range s.cfg.Projects {
		if id == project {
			return true
		}
	}
	return false
}
func (s *Service) Status(ctx context.Context, owner, project string) (Status, error) {
	result := Status{Provider: "launchpad", Available: s.Allowed(project), Supported: true, Versions: []Release{}}
	if !result.Available {
		result.Reason = "Next.js publishing is available to the pilot project only."
	}
	jobs, err := s.cfg.Store.History(ctx, project)
	if err != nil {
		return result, err
	}
	if len(jobs) == 0 {
		return result, nil
	}
	latest := jobs[0]
	if latest.Owner != owner {
		return result, ErrNotFound
	}
	result.RepositoryID, result.Branch, result.Operation = latest.RepositoryID, latest.Branch, &latest
	result.ActiveID, result.URL = latest.LiveID, latest.LiveURL
	var remote Status
	remoteErr := s.request(ctx, "GET", "/integrations/shipyard/projects/"+project, nil, &remote)
	if remoteErr == nil {
		result.ActiveID, result.URL, result.Versions = remote.ActiveID, remote.URL, remote.Versions
	}
	// The remote service is not allowed to choose our browser capabilities.
	result.Provider, result.Available, result.Supported = "launchpad", s.Allowed(project), true
	result.CanRollback, result.CanUnpublish = false, false
	if remoteErr != nil {
		result.Reason = "LaunchPad status is temporarily unavailable."
	}
	if len(result.Versions) > 0 {
		var log struct {
			Logs string `json:"logs"`
		}
		if err := s.request(ctx, "GET", "/integrations/shipyard/projects/"+project+"/deployments/"+result.Versions[0].ID+"/logs", nil, &log); err == nil {
			result.Versions[0].Log = log.Logs
		}
	}
	found := false
	for _, v := range result.Versions {
		if v.OperationID == latest.ID {
			found = true
		}
	}
	if !found {
		status := "queued"
		if latest.Phase == "failed" {
			status = "failed"
		}
		result.Versions = append([]Release{{ID: latest.ID, OperationID: latest.ID, CommitSHA: latest.Candidate, Status: status, CreatedAt: latest.Created, Error: latest.Error, Log: latest.Phase + "\n" + latest.Error}}, result.Versions...)
	}
	return result, nil
}
func (s *Service) Start(ctx context.Context, owner, aud, project, operation string, repository int64, retry string) (created *Job, resultErr error) {
	if !validID(operation) || repository < 0 {
		return nil, fmt.Errorf("%w: invalid operation or repository", ErrInvalid)
	}
	previous, err := s.cfg.Store.Get(ctx, operation)
	if err == nil {
		if previous.Owner != owner || previous.Aud != aud || previous.Project != project || previous.RetryRelease != retry || (repository != 0 && previous.RepositoryID != repository) {
			return nil, ErrConflict
		}
		if previous.Phase == "capturing" {
			return nil, ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if !s.Allowed(project) {
		return nil, fmt.Errorf("%w: Next.js publishing is not enabled for this project", ErrInvalid)
	}
	history, err := s.cfg.Store.History(ctx, project)
	if err != nil {
		return nil, err
	}
	head := ""
	if len(history) > 0 {
		bound := history[0]
		if bound.Owner != owner || bound.Aud != aud {
			return nil, ErrNotFound
		}
		if repository == 0 {
			repository = bound.RepositoryID
		}
		if bound.RepositoryID != repository {
			return nil, fmt.Errorf("%w: the publication repository is already bound to this project", ErrInvalid)
		}
		for _, job := range history {
			if job.RefConfirmed {
				head = job.Candidate
				break
			}
		}
	}
	if retry != "" && (len(history) == 0 || history[0].DeploymentID != retry || history[0].Phase != "failed" || !history[0].RefConfirmed) {
		return nil, fmt.Errorf("%w: only the latest failed committed release can be retried", ErrInvalid)
	}
	repo, err := s.cfg.GitHub.DeploymentRepository(ctx, owner, repository)
	if err != nil {
		return nil, err
	}
	j := &Job{ID: operation, Project: project, Owner: owner, Aud: aud, RepositoryID: repository, GitURL: "https://github.com/" + repo.Owner.Login + "/" + repo.Name + ".git", Branch: "shipyard/publish-" + project, ExpectedHead: head, Phase: "capturing", Active: true, Created: time.Now().UTC(), Lease: uuid.NewString(), LeaseUntil: time.Now().Add(2 * time.Minute)}
	j.RetryRelease = retry
	if len(history) > 0 {
		j.LiveID, j.LiveURL = history[0].LiveID, history[0].LiveURL
	}
	if err = s.cfg.Store.Insert(ctx, j); err != nil {
		if existing, e := s.cfg.Store.Get(ctx, operation); e == nil && existing.Owner == owner && existing.Aud == aud && existing.Project == project && existing.RepositoryID == repository && existing.RetryRelease == retry && existing.Phase != "capturing" {
			return existing, nil
		}
		return nil, err
	}
	defer func() {
		if resultErr != nil {
			j.Phase = "failed"
			j.Active = false
			j.Error = resultErr.Error()
			save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = s.cfg.Store.Save(save, j)
		}
	}()
	if retry != "" {
		j.Candidate = history[0].Candidate
		j.RefConfirmed = true
		j.Phase = "ref_confirmed"
	} else {
		files, err := s.cfg.Snapshot(ctx, owner, aud, project)
		if err != nil {
			return nil, err
		}
		var manifest struct {
			Dependencies, DevDependencies map[string]string
			Scripts                       map[string]string
		}
		if json.Unmarshal(files["package.json"].Data, &manifest) != nil || manifest.Scripts["build"] == "" || (manifest.Dependencies["next"] == "" && manifest.DevDependencies["next"] == "") {
			return nil, fmt.Errorf("%w: a Next.js package with a build script is required", ErrInvalid)
		}
		var buf bytes.Buffer
		archive := zip.NewWriter(&buf)
		names := make([]string, 0, len(files))
		for name := range files {
			if githubapp.DeploymentFileAllowed(name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			file := files[name]
			header := &zip.FileHeader{Name: name, Method: zip.Deflate}
			header.SetMode(0644)
			if file.Mode == "100755" {
				header.SetMode(0755)
			}
			output, err := archive.CreateHeader(header)
			if err != nil {
				return nil, err
			}
			if _, err = output.Write(file.Data); err != nil {
				return nil, err
			}
		}
		if err := archive.Close(); err != nil {
			return nil, err
		}
		digest := sha256.Sum256(buf.Bytes())
		j.Digest = hex.EncodeToString(digest[:])
		j.Snapshot = operation + ".zip"
		if err = s.cfg.Store.Save(ctx, j); err != nil {
			return nil, err
		}
		temp, err := os.CreateTemp(s.cfg.Root, ".capture-")
		if err != nil {
			return nil, err
		}
		defer os.Remove(temp.Name())
		_, writeErr := temp.Write(buf.Bytes())
		err = errors.Join(writeErr, temp.Sync(), temp.Close())
		if err != nil {
			return nil, err
		}
		if err = os.Rename(temp.Name(), filepath.Join(s.cfg.Root, j.Snapshot)); err != nil {
			return nil, err
		}
		if err = syncDirectory(s.cfg.Root); err != nil {
			return nil, err
		}
	}
	if j.Phase == "capturing" {
		j.Phase = "queued"
	}
	j.LeaseUntil = time.Now().Add(-time.Second)
	if err = s.cfg.Store.Save(ctx, j); err != nil {
		return nil, err
	}
	return j, nil
}
func (s *Service) source(j *Job) (map[string]githubapp.DeploymentSourceFile, error) {
	if j.Snapshot != j.ID+".zip" || !validID(j.ID) {
		return nil, fmt.Errorf("invalid snapshot reference")
	}
	body, err := os.ReadFile(filepath.Join(s.cfg.Root, j.Snapshot))
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(body)
	if hex.EncodeToString(digest[:]) != j.Digest {
		return nil, fmt.Errorf("snapshot digest changed")
	}
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, err
	}
	files := map[string]githubapp.DeploymentSourceFile{}
	total := 0
	for _, f := range archive.File {
		if !githubapp.DeploymentFileAllowed(f.Name) || f.UncompressedSize64 > 2<<20 || len(files) >= 2000 {
			return nil, fmt.Errorf("invalid snapshot content")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r, (2<<20)+1))
		r.Close()
		total += len(data)
		if err != nil || len(data) > 2<<20 || total > 25<<20 {
			return nil, fmt.Errorf("snapshot limit exceeded")
		}
		mode := "100644"
		if f.Mode()&0111 != 0 {
			mode = "100755"
		}
		files[f.Name] = githubapp.DeploymentSourceFile{Data: data, Mode: mode}
	}
	return files, nil
}
func (s *Service) worker(ctx context.Context) {
	s.sweep(ctx)
	nextSweep := time.Now().Add(time.Hour)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if time.Now().After(nextSweep) {
			s.sweep(ctx)
			nextSweep = time.Now().Add(time.Hour)
		}
		j, err := s.cfg.Store.Acquire(ctx, uuid.NewString())
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			slog.Error("claim LaunchPad publication", "error", err)
			continue
		}
		s.run(ctx, j)
	}
}
func (s *Service) run(parent context.Context, j *Job) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if s.cfg.Store.Renew(ctx, j.ID, j.Lease) != nil {
					cancel()
					return
				}
			}
		}
	}()
	err := func() error {
		if err := s.cfg.Authorize(ctx, j.Owner, j.Aud, j.Project); err != nil {
			return fmt.Errorf("%w: project authorization is no longer available", ErrInvalid)
		}
		if j.Phase == "capturing" {
			j.Phase = "queued"
		}
		if j.Candidate == "" {
			files, err := s.source(j)
			if err != nil {
				return fmt.Errorf("%w: source checkpoint unavailable", ErrInvalid)
			}
			candidate, err := s.cfg.GitHub.DeploymentCommit(ctx, j.Owner, j.RepositoryID, j.Branch, j.ExpectedHead, files)
			if err != nil {
				return err
			}
			if decoded, err := hex.DecodeString(candidate); err != nil || len(decoded) != 20 || strings.ToLower(candidate) != candidate {
				return fmt.Errorf("%w: GitHub returned an invalid commit SHA", ErrInvalid)
			}
			j.Candidate = candidate
			j.Phase = "commit_prepared"
			if err = s.cfg.Store.Save(ctx, j); err != nil {
				return err
			}
		}
		if j.Phase == "commit_prepared" || j.Phase == "queued" {
			if err := s.cfg.GitHub.ConfirmDeploymentCommit(ctx, j.Owner, j.RepositoryID, j.Branch, j.ExpectedHead, j.Candidate); err != nil {
				return err
			}
			j.Phase = "ref_confirmed"
			j.RefConfirmed = true
			snapshot := j.Snapshot
			j.Snapshot = ""
			if err := s.cfg.Store.Save(ctx, j); err != nil {
				return err
			}
			if snapshot != "" {
				_ = os.Remove(filepath.Join(s.cfg.Root, snapshot))
			}
		}
		if j.Phase == "ref_confirmed" {
			j.Phase = "handoff_ready"
			if err := s.cfg.Store.Save(ctx, j); err != nil {
				return err
			}
		}
		if j.Phase == "handoff_ready" {
			var accepted struct {
				DeploymentID string `json:"deploymentId"`
			}
			payload := map[string]any{"projectId": j.Project, "operationId": j.ID, "repositoryId": j.RepositoryID, "gitUrl": j.GitURL, "branch": j.Branch, "commitSha": j.Candidate}
			if err := s.request(ctx, "POST", "/integrations/shipyard/deployments", payload, &accepted); err != nil {
				return err
			}
			if len(accepted.DeploymentID) != 24 {
				return fmt.Errorf("invalid deployment response")
			}
			if _, err := hex.DecodeString(accepted.DeploymentID); err != nil {
				return fmt.Errorf("invalid deployment response")
			}
			if err := s.cfg.Store.Bind(ctx, j.ID, accepted.DeploymentID); err != nil {
				return err
			}
			j.DeploymentID = accepted.DeploymentID
			j.Phase = "handed_off"
			if err := s.cfg.Store.Save(ctx, j); err != nil {
				return err
			}
		}
		var state Status
		if err := s.request(ctx, "GET", "/integrations/shipyard/projects/"+j.Project, nil, &state); err != nil {
			return err
		}
		j.LiveID, j.LiveURL = state.ActiveID, state.URL
		if s.cfg.OnSite != nil {
			url := ""
			if state.ActiveID != "" {
				url = state.URL
			}
			if err := s.cfg.OnSite(ctx, j.Owner, j.Project, url); err != nil {
				return err
			}
		}
		for _, release := range state.Versions {
			if release.OperationID != j.ID {
				continue
			}
			if release.ID != j.DeploymentID || release.CommitSHA != j.Candidate {
				return fmt.Errorf("deployment binding mismatch")
			}
			if release.Status == "failed" {
				j.Phase = "failed"
				j.Error = release.Error
				j.Active = false
			}
			if release.Status == "ready" && state.ActiveID == release.ID {
				j.Phase = "ready"
				j.Active = false
			}
		}
		return nil
	}()
	if parent.Err() != nil {
		return
	}
	if err != nil {
		j.Error = err.Error()
		if githubapp.PermanentDeploymentError(err) || errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrInvalid) {
			j.Phase = "failed"
			j.Active = false
		}
	}
	if err == nil && j.Phase != "failed" {
		j.Error = ""
	}
	j.LeaseUntil = time.Now().Add(5 * time.Second)
	saveCtx, stop := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer stop()
	if err := s.cfg.Store.Save(saveCtx, j); err != nil {
		slog.Error("save LaunchPad publication", "operation", j.ID, "error", err)
	}
}

func (s *Service) Checkout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	path := r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	nonce := r.Header.Get("X-Shipyard-Nonce")
	if err != nil || !ValidSignature(s.key, "shipyard", r.Header.Get("X-Shipyard-Timestamp"), nonce, r.Method, path, body, r.Header.Get("X-Shipyard-Signature"), time.Now()) {
		http.Error(w, "unauthorized", 401)
		return
	}
	if err = s.cfg.Store.Nonce(r.Context(), nonce); err != nil {
		http.Error(w, "nonce unavailable", 401)
		return
	}
	var input struct {
		ProjectID    string `json:"projectId"`
		OperationID  string `json:"operationId"`
		DeploymentID string `json:"deploymentId"`
		RepositoryID int64  `json:"repositoryId"`
		CommitSHA    string `json:"commitSha"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || !validID(input.OperationID) || !validID(input.ProjectID) || len(input.DeploymentID) != 24 {
		http.Error(w, "invalid request", 400)
		return
	}
	if _, err := hex.DecodeString(input.DeploymentID); err != nil {
		http.Error(w, "invalid deployment", 400)
		return
	}
	j, err := s.cfg.Store.Get(r.Context(), input.OperationID)
	if err != nil || j.Project != input.ProjectID || j.RepositoryID != input.RepositoryID || j.Candidate != input.CommitSHA || !j.RefConfirmed || (j.Phase != "handoff_ready" && j.Phase != "handed_off") || !j.Active {
		http.Error(w, "checkout denied", 403)
		return
	}
	if s.cfg.Authorize == nil || s.cfg.Authorize(r.Context(), j.Owner, j.Aud, j.Project) != nil {
		http.Error(w, "project authorization unavailable", 403)
		return
	}
	if err = s.cfg.Store.Bind(r.Context(), j.ID, input.DeploymentID); err != nil {
		http.Error(w, "checkout binding denied", 403)
		return
	}
	token, err := s.cfg.GitHub.DeploymentReadToken(r.Context(), j.Owner, j.RepositoryID, j.Branch, j.Candidate)
	if err != nil {
		http.Error(w, "repository authorization unavailable", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
}

func ProjectIDs(raw string) []string {
	var ids []string
	for _, id := range strings.Split(raw, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}
