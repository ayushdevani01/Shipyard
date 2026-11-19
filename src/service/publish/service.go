// Package publish stores immutable static website versions outside agent workspaces.
package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrConflict  = errors.New("publishing conflict")
	ErrInvalid   = errors.New("invalid publication")
	ErrNotFound  = errors.New("publication not found")
	labelPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

type Version struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Log        string     `json:"log"`
	Error      string     `json:"error,omitempty"`
}

// Compute IDs are journaled separately from the browser-facing version model.
type journal struct {
	ProjectID string            `json:"projectId"`
	Slug      string            `json:"slug"`
	ActiveID  string            `json:"activeId"`
	Versions  []Version         `json:"versions"`
	Compute   map[string]string `json:"compute,omitempty"`
}

type Status struct {
	URL      string    `json:"url"`
	ActiveID string    `json:"activeId"`
	Versions []Version `json:"versions"`
}

type BuildFunc func(context.Context, string, string, func(string) error, func(string) error) error

type Config struct {
	Root          string
	WorkspaceRoot string
	Domain        string
	Build         BuildFunc
	Cleanup       func(context.Context, string) error
}

type Service struct {
	cfg    Config
	mu     sync.Mutex
	states map[string]journal
	hosts  map[string]string
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.Root == "" || cfg.WorkspaceRoot == "" || cfg.Build == nil || strings.ContainsAny(cfg.Domain, "/:\\") || cfg.Domain == "" {
		return nil, fmt.Errorf("%w: publishing configuration is incomplete", ErrInvalid)
	}
	if err := os.MkdirAll(cfg.Root, 0700); err != nil {
		return nil, err
	}
	serviceCtx, cancel := context.WithCancel(ctx)
	s := &Service{cfg: cfg, states: make(map[string]journal), hosts: make(map[string]string), ctx: serviceCtx, cancel: cancel}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(cfg.Root)
	if err != nil {
		cancel()
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validID(entry.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(cfg.Root, entry.Name(), "state.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			cancel()
			return nil, err
		}
		var state journal
		if err := json.Unmarshal(data, &state); err != nil || state.ProjectID != entry.Name() || !validSlug(state.Slug) {
			cancel()
			return nil, fmt.Errorf("invalid publication journal for %s", entry.Name())
		}
		if other := s.hosts[state.Slug]; other != "" && other != state.ProjectID {
			cancel()
			return nil, fmt.Errorf("duplicate publication hostname")
		}
		s.hosts[state.Slug] = state.ProjectID
		if state.Compute == nil {
			state.Compute = make(map[string]string)
		}
		for i := range state.Versions {
			version := &state.Versions[i]
			if !validID(version.ID) {
				cancel()
				return nil, fmt.Errorf("invalid publication version")
			}
			if version.Status == "queued" || version.Status == "building" {
				version.Status = "failed"
				version.Error = "Build interrupted by a service restart. Publish again to retry."
				now := time.Now().UTC()
				version.FinishedAt = &now
			}
		}
		if err := s.save(state); err != nil {
			cancel()
			return nil, err
		}
		s.states[state.ProjectID] = state
		for versionID, computeID := range state.Compute {
			s.wg.Add(1)
			go func(project, version, compute string) {
				defer s.wg.Done()
				cleanup, stop := context.WithTimeout(context.WithoutCancel(serviceCtx), 90*time.Second)
				defer stop()
				if cfg.Cleanup != nil && cfg.Cleanup(cleanup, compute) == nil {
					_ = s.update(project, version, func(st *journal, _ *Version) { delete(st.Compute, version) })
					_ = os.RemoveAll(filepath.Join(cfg.WorkspaceRoot, version))
				}
			}(state.ProjectID, versionID, computeID)
		}
	}
	return s, nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func validID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}
func validSlug(slug string) bool {
	return len(slug) <= 63 && labelPattern.MatchString(slug) && slug != "www" && slug != "preview" && slug != "api"
}

func copyJournal(in journal) journal {
	out := in
	out.Versions = append([]Version{}, in.Versions...)
	out.Compute = make(map[string]string, len(in.Compute))
	for key, value := range in.Compute {
		out.Compute[key] = value
	}
	return out
}

func (s *Service) save(state journal) error {
	dir := filepath.Join(s.cfg.Root, state.ProjectID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	err = errors.Join(writeErr, file.Sync(), file.Close())
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "state.json"))
}

func (s *Service) update(project, id string, change func(*journal, *Version)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := copyJournal(s.states[project])
	for i := range state.Versions {
		if state.Versions[i].ID != id {
			continue
		}
		change(&state, &state.Versions[i])
		if err := s.save(state); err != nil {
			return err
		}
		s.states[project] = state
		return nil
	}
	return ErrNotFound
}

func (s *Service) Status(project, slug string) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, exists := s.states[project]
	if exists {
		slug = state.Slug
	}
	return Status{URL: "https://" + slug + "." + s.cfg.Domain, ActiveID: state.ActiveID, Versions: append([]Version{}, state.Versions...)}
}

func (s *Service) HasProject(project string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.states[project]
	return ok
}

func (s *Service) Start(project, slug string, files map[string]SourceFile) (Status, error) {
	if !validID(project) || !validSlug(slug) {
		return Status{}, fmt.Errorf("%w: choose a project slug with up to 63 lowercase letters, digits or hyphens; www, api and preview are reserved", ErrInvalid)
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		return Status{}, s.ctx.Err()
	}
	if owner := s.hosts[slug]; owner != "" && owner != project {
		s.mu.Unlock()
		return Status{}, fmt.Errorf("%w: this public hostname is already in use", ErrConflict)
	}
	state := copyJournal(s.states[project])
	for _, version := range state.Versions {
		if version.Status == "queued" || version.Status == "building" {
			s.mu.Unlock()
			return s.Status(project, slug), nil
		}
	}
	state.ProjectID, state.Slug = project, slug
	id := uuid.NewString()
	state.Versions = append([]Version{{ID: id, Status: "queued", CreatedAt: time.Now().UTC(), Log: "Preparing an isolated build from saved source.\n"}}, state.Versions...)
	if err := s.save(state); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.states[project], s.hosts[slug] = state, project
	s.wg.Add(1)
	s.mu.Unlock()
	go func() { defer s.wg.Done(); s.build(project, id, files) }()
	return s.Status(project, slug), nil
}

func (s *Service) Activate(project, id string) (Status, error) {
	if !validID(id) {
		return Status{}, ErrNotFound
	}
	if err := s.setActive(project, id); err != nil {
		return Status{}, err
	}
	return s.Status(project, ""), nil
}

func (s *Service) Unpublish(project string) error {
	return s.setActive(project, "")
}

func (s *Service) setActive(project, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, exists := s.states[project]
	if !exists {
		if id == "" {
			return nil
		}
		return ErrNotFound
	}
	ready := id == ""
	for _, version := range state.Versions {
		if version.Status == "queued" || version.Status == "building" {
			return fmt.Errorf("%w: wait for the current build to finish", ErrConflict)
		}
		if version.ID == id && version.Status == "ready" {
			ready = true
		}
	}
	if !ready {
		return fmt.Errorf("%w: choose a successful deployment", ErrInvalid)
	}
	if id != "" {
		index, err := os.Stat(filepath.Join(s.artifactPath(project, id), "index.html"))
		if err != nil || !index.Mode().IsRegular() {
			return fmt.Errorf("%w: deployment artifact is unavailable", ErrNotFound)
		}
	}
	state = copyJournal(state)
	state.ActiveID = id
	if err := s.save(state); err != nil {
		return err
	}
	s.states[project] = state
	return nil
}
