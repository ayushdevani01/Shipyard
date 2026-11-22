package repo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileStore is a single-process, local-development store. Production keeps the
// existing Mongo store. Native agent state remains separately in each workspace.
type FileStore struct {
	*MemoryStore
	path   string
	writes sync.Mutex
}

type localSnapshot struct {
	Version     int                         `json:"version"`
	Projects    map[string]Project          `json:"projects"`
	Sessions    map[string]Session          `json:"sessions"`
	Checkpoints map[string]Checkpoint       `json:"checkpoints"`
	Secrets     map[string]UserSecrets      `json:"secrets"`
	Events      map[string][]SessionEvent   `json:"events"`
	GitHub      map[string]string           `json:"github,omitempty"`
	Avatars     map[string]AvatarPreference `json:"avatars,omitempty"`
}

func NewFileStore(path string) (*FileStore, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("local state path must be absolute")
	}
	m := NewMemoryStore()
	s := &FileStore{MemoryStore: m, path: path}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var snapshot localSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, fmt.Errorf("read local state: %w", err)
	}
	if snapshot.Version != 1 {
		return nil, fmt.Errorf("unsupported local state version")
	}
	if snapshot.Projects != nil {
		m.projects = snapshot.Projects
	}
	if snapshot.Sessions != nil {
		m.sessions = snapshot.Sessions
	}
	if snapshot.Checkpoints != nil {
		m.checkpoints = snapshot.Checkpoints
	}
	if snapshot.Secrets != nil {
		m.secrets = snapshot.Secrets
	}
	if snapshot.Events != nil {
		m.events = snapshot.Events
	}
	if snapshot.GitHub != nil {
		m.github = snapshot.GitHub
	}
	if snapshot.Avatars != nil {
		m.avatars = snapshot.Avatars
	}
	for id, project := range m.projects {
		m.slugIndex[slugKey(project.OwnerSub, project.Slug)] = id
	}
	for id, events := range m.events {
		for i := range events {
			events[i].OwnerSub = m.sessions[id].OwnerSub
		}
	}
	return s, nil
}

func (s *FileStore) persist() error {
	s.mu.RLock()
	raw, err := json.Marshal(localSnapshot{Version: 1, Projects: s.projects, Sessions: s.sessions, Checkpoints: s.checkpoints, Secrets: s.secrets, Events: s.events, GitHub: s.github, Avatars: s.avatars})
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(raw)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), s.path)
}

// Serialize mutations and their durable acknowledgements, including streamed
// event sequence assignment. A successful API response means state is on disk.
func (s *FileStore) mutate(write func() error) error {
	s.writes.Lock()
	defer s.writes.Unlock()
	if err := write(); err != nil {
		return err
	}
	return s.persist()
}
func (s *FileStore) CreateProject(c context.Context, o string, p *Project) error {
	return s.mutate(func() error { return s.MemoryStore.CreateProject(c, o, p) })
}
func (s *FileStore) UpdateProject(c context.Context, o string, p *Project) error {
	return s.mutate(func() error { return s.MemoryStore.UpdateProject(c, o, p) })
}
func (s *FileStore) DeleteProject(c context.Context, o, id string) error {
	return s.mutate(func() error { return s.MemoryStore.DeleteProject(c, o, id) })
}
func (s *FileStore) CreateSession(c context.Context, o string, v *Session) error {
	return s.mutate(func() error { return s.MemoryStore.CreateSession(c, o, v) })
}
func (s *FileStore) UpdateSession(c context.Context, o string, v *Session) error {
	return s.mutate(func() error { return s.MemoryStore.UpdateSession(c, o, v) })
}
func (s *FileStore) CreateCheckpoint(c context.Context, o string, v *Checkpoint) error {
	return s.mutate(func() error { return s.MemoryStore.CreateCheckpoint(c, o, v) })
}
func (s *FileStore) UpsertUserSecrets(c context.Context, o string, v *UserSecrets) error {
	return s.mutate(func() error { return s.MemoryStore.UpsertUserSecrets(c, o, v) })
}
func (s *FileStore) AppendSessionEvent(c context.Context, o string, v *SessionEvent) error {
	return s.mutate(func() error { return s.MemoryStore.AppendSessionEvent(c, o, v) })
}

func (s *FileStore) SetGitHubConnection(c context.Context, owner, purpose, ciphertext string) error {
	return s.mutate(func() error { return s.MemoryStore.SetGitHubConnection(c, owner, purpose, ciphertext) })
}
