package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

const SessionStatusActive = "active"
const SessionStatusCompleted = "completed"
const SessionStatusFailed = "failed"

type Project struct {
	ID                   string
	OwnerSub             string
	AppAud               string
	Name                 string
	Slug                 string
	Template             string
	MicroVMID            string
	PreviewURL           string
	DaemonAddr           string
	DatabaseURL          string
	DeployURL            string
	GitHubInstallationID int64
	GitHubOwner          string
	GitHubRepo           string
	GitHubBranch         string // empty means "main" at use sites
	CreatedAt            time.Time
}

type Session struct {
	ID        string
	ProjectID string
	OwnerSub  string
	Status    string
	CreatedAt time.Time
}

type Checkpoint struct {
	ID          string
	ProjectID   string
	OwnerSub    string
	Seq         int64
	Summary     string
	SnapshotRef *string
	CreatedAt   time.Time
}

type SessionEvent struct {
	ID        string          `json:"id" bson:"_id"`
	SessionID string          `json:"sessionId" bson:"sessionId"`
	OwnerSub  string          `json:"-" bson:"ownerSub"`
	Seq       int64           `json:"seq" bson:"seq"`
	Type      string          `json:"type" bson:"type"`
	Payload   json.RawMessage `json:"payload" bson:"payload"`
	TS        int64           `json:"ts" bson:"ts"`
}

// UserSecrets is the global per-owner secrets profile.
// Encrypted* fields must hold envelope ciphertext only (secrets.EncryptedBlob
// encoded as a string). Plaintext API keys / OAuth tokens must never be stored.
type UserSecrets struct {
	OwnerSub              string
	EncryptedOpenAIKey    string
	EncryptedGeminiKey    string
	EncryptedAnthropicKey string
	EncryptedClaudeOAuth  string
	UpdatedAt             time.Time
}

type Store interface {
	ProfileStore

	CreateProject(ctx context.Context, ownerSub string, p *Project) error
	GetProject(ctx context.Context, ownerSub, id string) (*Project, error)
	GetProjectBySlug(ctx context.Context, ownerSub, slug string) (*Project, error)
	ListProjects(ctx context.Context, ownerSub string) ([]Project, error)
	// ListGitHubConnectedProjects returns projects (any owner) with a persisted GitHub link.
	// Used to bootstrap the optional ~10m auto-push ticker after process restart.
	ListGitHubConnectedProjects(ctx context.Context) ([]Project, error)
	UpdateProject(ctx context.Context, ownerSub string, p *Project) error
	DeleteProject(ctx context.Context, ownerSub, id string) error

	CreateSession(ctx context.Context, ownerSub string, s *Session) error
	GetSession(ctx context.Context, ownerSub, id string) (*Session, error)
	ListSessionsByProject(ctx context.Context, ownerSub, projectID string) ([]Session, error)
	UpdateSession(ctx context.Context, ownerSub string, s *Session) error
	AppendSessionEvent(ctx context.Context, ownerSub string, event *SessionEvent) error
	ListSessionEvents(ctx context.Context, ownerSub, sessionID string, after int64, limit int) ([]SessionEvent, error)

	CreateCheckpoint(ctx context.Context, ownerSub string, c *Checkpoint) error
	GetCheckpoint(ctx context.Context, ownerSub, id string) (*Checkpoint, error)
	ListCheckpointsByProject(ctx context.Context, ownerSub, projectID string) ([]Checkpoint, error)

	GetUserSecrets(ctx context.Context, ownerSub string) (*UserSecrets, error)
	UpsertUserSecrets(ctx context.Context, ownerSub string, s *UserSecrets) error
	GetGitHubConnection(ctx context.Context, ownerSub, purpose string) (string, error)
	SetGitHubConnection(ctx context.Context, ownerSub, purpose, ciphertext string) error
}

func cloneProject(p Project) Project {
	return p
}

func cloneSession(s Session) Session {
	return s
}

func cloneCheckpoint(c Checkpoint) Checkpoint {
	out := c
	if c.SnapshotRef != nil {
		ref := *c.SnapshotRef
		out.SnapshotRef = &ref
	}
	return out
}

func cloneUserSecrets(s UserSecrets) UserSecrets {
	return s
}

// NextCheckpointSeq returns the sequence number for a new checkpoint: 1 when
// there are no checkpoints, otherwise max(Seq)+1. ListCheckpointsByProject
// returns checkpoints sorted ascending by Seq. Prefer CreateCheckpoint with
// Seq<=0 so the store assigns the next Seq under its concurrency controls.
func NextCheckpointSeq(checkpoints []Checkpoint) int64 {
	var max int64
	for _, c := range checkpoints {
		if c.Seq > max {
			max = c.Seq
		}
	}
	return max + 1
}
