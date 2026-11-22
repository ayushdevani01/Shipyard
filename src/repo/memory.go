package repo

import (
	"context"
	"errors"
	"sort"
	"sync"
)

var _ Store = (*MemoryStore)(nil)

type MemoryStore struct {
	mu          sync.RWMutex
	projects    map[string]Project
	sessions    map[string]Session
	checkpoints map[string]Checkpoint
	secrets     map[string]UserSecrets
	github      map[string]string
	avatars     map[string]AvatarPreference
	slugIndex   map[string]string // ownerSub+"\x00"+slug -> project ID
	events      map[string][]SessionEvent
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		projects:    make(map[string]Project),
		sessions:    make(map[string]Session),
		checkpoints: make(map[string]Checkpoint),
		secrets:     make(map[string]UserSecrets),
		github:      make(map[string]string),
		avatars:     make(map[string]AvatarPreference),
		slugIndex:   make(map[string]string),
		events:      make(map[string][]SessionEvent),
	}
}

func slugKey(ownerSub, slug string) string {
	return ownerSub + "\x00" + slug
}

func (m *MemoryStore) CreateProject(_ context.Context, ownerSub string, p *Project) error {
	if p == nil {
		return errors.New("nil project")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	p.OwnerSub = ownerSub
	sk := slugKey(ownerSub, p.Slug)
	if _, ok := m.slugIndex[sk]; ok {
		return ErrConflict
	}
	if _, ok := m.projects[p.ID]; ok {
		return ErrConflict
	}

	m.projects[p.ID] = cloneProject(*p)
	m.slugIndex[sk] = p.ID
	return nil
}

func (m *MemoryStore) GetProject(_ context.Context, ownerSub, id string) (*Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	p, ok := m.projects[id]
	if !ok || p.OwnerSub != ownerSub {
		return nil, ErrNotFound
	}
	out := cloneProject(p)
	return &out, nil
}

func (m *MemoryStore) GetProjectBySlug(_ context.Context, ownerSub, slug string) (*Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	id, ok := m.slugIndex[slugKey(ownerSub, slug)]
	if !ok {
		return nil, ErrNotFound
	}
	p, ok := m.projects[id]
	if !ok || p.OwnerSub != ownerSub {
		return nil, ErrNotFound
	}
	out := cloneProject(p)
	return &out, nil
}

func (m *MemoryStore) ListProjects(_ context.Context, ownerSub string) ([]Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []Project
	for _, p := range m.projects {
		if p.OwnerSub == ownerSub {
			out = append(out, cloneProject(p))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) ListGitHubConnectedProjects(_ context.Context) ([]Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []Project
	for _, p := range m.projects {
		if p.GitHubInstallationID > 0 && p.GitHubOwner != "" && p.GitHubRepo != "" {
			out = append(out, cloneProject(p))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) UpdateProject(_ context.Context, ownerSub string, p *Project) error {
	if p == nil {
		return errors.New("nil project")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.projects[p.ID]
	if !ok || existing.OwnerSub != ownerSub {
		return ErrNotFound
	}
	if p.Slug != existing.Slug {
		sk := slugKey(ownerSub, p.Slug)
		if otherID, taken := m.slugIndex[sk]; taken && otherID != p.ID {
			return ErrConflict
		}
		delete(m.slugIndex, slugKey(ownerSub, existing.Slug))
		m.slugIndex[sk] = p.ID
	}
	p.OwnerSub = ownerSub
	m.projects[p.ID] = cloneProject(*p)
	return nil
}

func (m *MemoryStore) DeleteProject(_ context.Context, ownerSub, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	p, ok := m.projects[id]
	if !ok || p.OwnerSub != ownerSub {
		return ErrNotFound
	}
	delete(m.slugIndex, slugKey(ownerSub, p.Slug))
	delete(m.projects, id)
	return nil
}

func (m *MemoryStore) CreateSession(_ context.Context, ownerSub string, s *Session) error {
	if s == nil {
		return errors.New("nil session")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	s.OwnerSub = ownerSub
	if _, ok := m.sessions[s.ID]; ok {
		return ErrConflict
	}
	m.sessions[s.ID] = cloneSession(*s)
	return nil
}

func (m *MemoryStore) GetSession(_ context.Context, ownerSub, id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s, ok := m.sessions[id]
	if !ok || s.OwnerSub != ownerSub {
		return nil, ErrNotFound
	}
	out := cloneSession(s)
	return &out, nil
}

func (m *MemoryStore) ListSessionsByProject(_ context.Context, ownerSub, projectID string) ([]Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []Session
	for _, s := range m.sessions {
		if s.OwnerSub == ownerSub && s.ProjectID == projectID {
			out = append(out, cloneSession(s))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) UpdateSession(_ context.Context, ownerSub string, s *Session) error {
	if s == nil {
		return errors.New("nil session")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.sessions[s.ID]
	if !ok || existing.OwnerSub != ownerSub {
		return ErrNotFound
	}
	s.OwnerSub = ownerSub
	m.sessions[s.ID] = cloneSession(*s)
	return nil
}

func (m *MemoryStore) CreateCheckpoint(_ context.Context, ownerSub string, c *Checkpoint) error {
	if c == nil {
		return errors.New("nil checkpoint")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	c.OwnerSub = ownerSub
	if _, ok := m.checkpoints[c.ID]; ok {
		return ErrConflict
	}
	if c.Seq <= 0 {
		var existing []Checkpoint
		for _, cp := range m.checkpoints {
			if cp.OwnerSub == ownerSub && cp.ProjectID == c.ProjectID {
				existing = append(existing, cp)
			}
		}
		c.Seq = NextCheckpointSeq(existing)
	} else {
		for _, cp := range m.checkpoints {
			if cp.OwnerSub == ownerSub && cp.ProjectID == c.ProjectID && cp.Seq == c.Seq {
				return ErrConflict
			}
		}
	}
	m.checkpoints[c.ID] = cloneCheckpoint(*c)
	return nil
}

func (m *MemoryStore) GetCheckpoint(_ context.Context, ownerSub, id string) (*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.checkpoints[id]
	if !ok || c.OwnerSub != ownerSub {
		return nil, ErrNotFound
	}
	out := cloneCheckpoint(c)
	return &out, nil
}

func (m *MemoryStore) ListCheckpointsByProject(_ context.Context, ownerSub, projectID string) ([]Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []Checkpoint
	for _, c := range m.checkpoints {
		if c.OwnerSub == ownerSub && c.ProjectID == projectID {
			out = append(out, cloneCheckpoint(c))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seq == out[j].Seq {
			return out[i].ID < out[j].ID
		}
		return out[i].Seq < out[j].Seq
	})
	return out, nil
}

func (m *MemoryStore) GetUserSecrets(_ context.Context, ownerSub string) (*UserSecrets, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s, ok := m.secrets[ownerSub]
	if !ok {
		return nil, ErrNotFound
	}
	out := cloneUserSecrets(s)
	return &out, nil
}

func (m *MemoryStore) UpsertUserSecrets(_ context.Context, ownerSub string, s *UserSecrets) error {
	if s == nil {
		return errors.New("nil user secrets")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	s.OwnerSub = ownerSub
	m.secrets[ownerSub] = cloneUserSecrets(*s)
	return nil
}
