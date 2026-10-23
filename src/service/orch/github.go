package orch

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	storerepo "github.com/ayushdevani01/shipyard/src/repo"
)

// githubNameRe matches GitHub owner/repo name characters (aligned with DeployBar).
var githubNameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type GitHubPushInput struct {
	InstallationID int64  `json:"installationId"`
	Owner          string `json:"owner"`
	Repo           string `json:"repo"`
	Branch         string `json:"branch"`
	Message        string `json:"message"`
}

func projectGitHubConnected(p *storerepo.Project) bool {
	return p != nil && p.GitHubInstallationID > 0 && p.GitHubOwner != "" && p.GitHubRepo != ""
}

func githubBranchName(branch string) string {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return "main"
	}
	return branch
}

func validateGitHubTarget(installationID int64, owner, repo string) error {
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	if installationID <= 0 || owner == "" || repo == "" {
		return fmt.Errorf("%w: installationId, owner, repo required", ErrInvalidInput)
	}
	if !githubNameRe.MatchString(owner) || !githubNameRe.MatchString(repo) {
		return fmt.Errorf("%w: owner and repo must be GitHub-name-safe", ErrInvalidInput)
	}
	return nil
}

func snapshotRef(commitSHA, owner, repo, branch string) *string {
	ref := strings.TrimSpace(commitSHA)
	if ref == "" {
		ref = fmt.Sprintf("%s/%s@%s", owner, repo, branch)
	}
	return &ref
}

func (o *Orchestrator) githubLock(projectID string) *sync.Mutex {
	o.githubMu.Lock()
	defer o.githubMu.Unlock()
	if o.githubLocks == nil {
		o.githubLocks = make(map[string]*sync.Mutex)
	}
	if m, ok := o.githubLocks[projectID]; ok {
		return m
	}
	m := &sync.Mutex{}
	o.githubLocks[projectID] = m
	return m
}

func (o *Orchestrator) ConnectGitHub(ctx context.Context, ownerSub, appAud, projectID string, installationID int64, owner, repo, branch string) (*storerepo.Project, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	branch = strings.TrimSpace(branch)
	if err := validateGitHubTarget(installationID, owner, repo); err != nil {
		return nil, err
	}

	p, err := o.GetProject(ctx, ownerSub, appAud, projectID)
	if err != nil {
		return nil, err
	}

	p.GitHubInstallationID = installationID
	p.GitHubOwner = owner
	p.GitHubRepo = repo
	p.GitHubBranch = branch
	if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
		return nil, err
	}
	o.registerAutoPush(ownerSub, projectID)
	out := *p
	return &out, nil
}

func (o *Orchestrator) GitHubPush(ctx context.Context, ownerSub, appAud, projectID string, in GitHubPushInput) (*storerepo.Checkpoint, error) {
	if err := requireOwnerSub(ownerSub); err != nil {
		return nil, err
	}
	if o.cfg.GitHub == nil {
		return nil, fmt.Errorf("orch: github not configured")
	}
	owner := strings.TrimSpace(in.Owner)
	repo := strings.TrimSpace(in.Repo)
	if err := validateGitHubTarget(in.InstallationID, owner, repo); err != nil {
		return nil, err
	}
	p, err := o.GetProject(ctx, ownerSub, appAud, projectID)
	if err != nil {
		return nil, err
	}

	mu := o.githubLock(projectID)
	mu.Lock()
	defer mu.Unlock()

	branch := githubBranchName(in.Branch)
	message := strings.TrimSpace(in.Message)
	if message == "" {
		message = fmt.Sprintf("shipyard checkpoint %s", time.Now().UTC().Format(time.RFC3339))
	}

	// Persist connection so boundary export + auto-push can reuse it.
	p.GitHubInstallationID = in.InstallationID
	p.GitHubOwner = owner
	p.GitHubRepo = repo
	p.GitHubBranch = branch
	if err := o.cfg.Store.UpdateProject(ctx, ownerSub, p); err != nil {
		return nil, err
	}
	o.registerAutoPush(ownerSub, projectID)

	return o.pushCheckpoint(ctx, ownerSub, projectID, in.InstallationID, owner, repo, branch, message)
}

func (o *Orchestrator) ExportAtBoundary(ctx context.Context, ownerSub, projectID string) error {
	if err := requireOwnerSub(ownerSub); err != nil {
		return err
	}
	if o.cfg.GitHub == nil {
		return nil
	}

	p, err := o.cfg.Store.GetProject(ctx, ownerSub, projectID)
	if err != nil {
		return err
	}
	if !projectGitHubConnected(p) {
		o.unregisterAutoPush(ownerSub, projectID)
		return nil
	}
	// Keep the optional ticker registry warm for linked projects (e.g. after restart).
	o.registerAutoPush(ownerSub, projectID)

	mu := o.githubLock(projectID)
	mu.Lock()
	defer mu.Unlock()

	branch := githubBranchName(p.GitHubBranch)
	message := fmt.Sprintf("shipyard boundary %s", time.Now().UTC().Format(time.RFC3339))
	_, err = o.pushCheckpoint(ctx, ownerSub, projectID, p.GitHubInstallationID, p.GitHubOwner, p.GitHubRepo, branch, message)
	return err
}

func (o *Orchestrator) pushCheckpoint(ctx context.Context, ownerSub, projectID string, installationID int64, owner, repo, branch, message string) (*storerepo.Checkpoint, error) {
	files, err := readWorkspaceFiles(o.projectWorkspace(projectID))
	if err != nil {
		return nil, err
	}

	git, err := o.cfg.GitHub.GitClient(ctx, installationID)
	if err != nil {
		return nil, err
	}
	commitSHA, err := git.PushSnapshot(ctx, installationID, owner, repo, branch, files, message)
	if err != nil {
		return nil, err
	}

	ref := snapshotRef(commitSHA, owner, repo, branch)
	c := &storerepo.Checkpoint{
		ID:          uuid.NewString(),
		ProjectID:   projectID,
		OwnerSub:    ownerSub,
		Seq:         0, // CreateCheckpoint assigns monotonic Seq per project
		Summary:     message,
		SnapshotRef: ref,
		CreatedAt:   time.Now().UTC(),
	}
	if err := o.cfg.Store.CreateCheckpoint(ctx, ownerSub, c); err != nil {
		return nil, err
	}
	out := *c
	return &out, nil
}
