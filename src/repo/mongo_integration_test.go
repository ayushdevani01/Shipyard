//go:build integration

package repo_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
)

func testMongoStore(t *testing.T) repo.Store {
	t.Helper()
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		t.Skip("MONGO_URI not set")
	}
	ctx := context.Background()
	dbName := fmt.Sprintf("shipyard_test_%d", time.Now().UnixNano())
	ms, err := repo.NewMongoStore(ctx, uri, dbName)
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	t.Cleanup(func() {
		_ = ms.Close(context.Background())
	})
	if err := ms.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	return ms
}

func TestMongoCreateAndGetProject(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-a"
	p := sampleProject(owner, "mongo-proj-1", "mongo-app")

	if err := s.CreateProject(ctx, owner, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	got, err := s.GetProject(ctx, owner, "mongo-proj-1")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Slug != "mongo-app" || got.OwnerSub != owner {
		t.Fatalf("got %+v", got)
	}
}

func TestMongoProjectSlugUniqueIndex(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-b"

	if err := s.CreateProject(ctx, owner, sampleProject(owner, "p1", "dup-slug")); err != nil {
		t.Fatalf("CreateProject first: %v", err)
	}
	err := s.CreateProject(ctx, owner, sampleProject(owner, "p2", "dup-slug"))
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}

func TestMongoProjectSameSlugDifferentOwners(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)

	if err := s.CreateProject(ctx, "user-a", sampleProject("user-a", "proj-a", "shared")); err != nil {
		t.Fatalf("CreateProject user-a: %v", err)
	}
	if err := s.CreateProject(ctx, "user-b", sampleProject("user-b", "proj-b", "shared")); err != nil {
		t.Fatalf("CreateProject user-b: %v", err)
	}
}

func TestMongoProjectOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-iso"
	if err := s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "secret")); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	_, err := s.GetProject(ctx, "other", "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	_, err = s.GetProjectBySlug(ctx, "other", "secret")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound by slug, got %v", err)
	}
	err = s.UpdateProject(ctx, "other", sampleProject(owner, "proj-1", "secret"))
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound on update, got %v", err)
	}
	err = s.DeleteProject(ctx, "other", "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound on delete, got %v", err)
	}
}

func TestMongoListProjectsScopedByOwner(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)

	_ = s.CreateProject(ctx, "user-a", sampleProject("user-a", "p1", "a-one"))
	_ = s.CreateProject(ctx, "user-a", sampleProject("user-a", "p2", "a-two"))
	_ = s.CreateProject(ctx, "user-b", sampleProject("user-b", "p3", "b-one"))

	list, err := s.ListProjects(ctx, "user-a")
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 projects, got %d", len(list))
	}
}

func TestMongoUpdateAndDeleteProject(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-upd"
	p := sampleProject(owner, "proj-1", "my-app")
	if err := s.CreateProject(ctx, owner, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	p.Name = "Updated"
	p.GitHubInstallationID = 42
	p.GitHubOwner = "acme"
	p.GitHubRepo = "my-app"
	p.GitHubBranch = "develop"
	if err := s.UpdateProject(ctx, owner, p); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	got, err := s.GetProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Name != "Updated" || got.GitHubInstallationID != 42 || got.GitHubBranch != "develop" {
		t.Fatalf("got %+v", got)
	}

	if err := s.DeleteProject(ctx, owner, "proj-1"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	_, err = s.GetProject(ctx, owner, "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestMongoUpdateProjectSlugConflict(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-slug"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "p1", "alpha"))
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "p2", "beta"))

	p2 := sampleProject(owner, "p2", "alpha")
	err := s.UpdateProject(ctx, owner, p2)
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict on slug takeover, got %v", err)
	}
}

func TestMongoCreateDuplicateProjectID(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-id"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "same-id", "a"))
	err := s.CreateProject(ctx, owner, sampleProject(owner, "same-id", "b"))
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}

func TestMongoSessions(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-sess"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()

	sess := &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: now,
	}
	if err := s.CreateSession(ctx, owner, sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := s.GetSession(ctx, owner, "sess-1")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.Status != repo.SessionStatusActive {
		t.Fatalf("got status %q", got.Status)
	}

	_, err = s.GetSession(ctx, "other", "sess-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound for other owner, got %v", err)
	}

	_ = s.CreateSession(ctx, owner, &repo.Session{
		ID: "sess-2", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: now,
	})
	_ = s.CreateSession(ctx, owner, &repo.Session{
		ID: "sess-other", ProjectID: "proj-2", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: now,
	})
	list, err := s.ListSessionsByProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("ListSessionsByProject: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(list))
	}

	sess.Status = repo.SessionStatusCompleted
	if err := s.UpdateSession(ctx, owner, sess); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}
	got, _ = s.GetSession(ctx, owner, "sess-1")
	if got.Status != repo.SessionStatusCompleted {
		t.Fatalf("got status %q", got.Status)
	}

	err = s.CreateSession(ctx, owner, &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: now,
	})
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict on dup session id, got %v", err)
	}
}

func TestMongoCheckpointsSeq(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-cp"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()
	ref := "s3://bucket/snap-1"

	for _, cp := range []repo.Checkpoint{
		{ID: "cp-3", ProjectID: "proj-1", OwnerSub: owner, Seq: 3, Summary: "third", CreatedAt: now},
		{ID: "cp-1", ProjectID: "proj-1", OwnerSub: owner, Seq: 1, Summary: "first", CreatedAt: now},
		{ID: "cp-2", ProjectID: "proj-1", OwnerSub: owner, Seq: 2, Summary: "second", SnapshotRef: &ref, CreatedAt: now},
	} {
		if err := s.CreateCheckpoint(ctx, owner, &cp); err != nil {
			t.Fatalf("CreateCheckpoint: %v", err)
		}
	}

	got, err := s.GetCheckpoint(ctx, owner, "cp-2")
	if err != nil {
		t.Fatalf("GetCheckpoint: %v", err)
	}
	if got.SnapshotRef == nil || *got.SnapshotRef != ref {
		t.Fatalf("got snapshot ref %+v", got.SnapshotRef)
	}

	_, err = s.GetCheckpoint(ctx, "other", "cp-2")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound for other owner, got %v", err)
	}

	list, err := s.ListCheckpointsByProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 checkpoints, got %d", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i].Seq <= list[i-1].Seq {
			t.Fatalf("checkpoints not ordered by seq ascending: %+v", list)
		}
	}
	if want := int64(4); repo.NextCheckpointSeq(list) != want {
		t.Fatalf("NextCheckpointSeq = %d, want %d", repo.NextCheckpointSeq(list), want)
	}

	err = s.CreateCheckpoint(ctx, owner, &repo.Checkpoint{
		ID: "cp-dup-seq", ProjectID: "proj-1", OwnerSub: owner,
		Seq: 1, Summary: "dup", CreatedAt: now,
	})
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict on dup seq, got %v", err)
	}
}

func TestMongoCheckpointAutoAssignSeq(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-cp-auto"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()

	cp1 := &repo.Checkpoint{
		ID: "cp-auto-1", ProjectID: "proj-1", OwnerSub: owner,
		Seq: 0, Summary: "first", CreatedAt: now,
	}
	if err := s.CreateCheckpoint(ctx, owner, cp1); err != nil {
		t.Fatalf("CreateCheckpoint: %v", err)
	}
	if cp1.Seq != 1 {
		t.Fatalf("auto Seq = %d, want 1", cp1.Seq)
	}

	cp2 := &repo.Checkpoint{
		ID: "cp-auto-2", ProjectID: "proj-1", OwnerSub: owner,
		Summary: "second", CreatedAt: now,
	}
	if err := s.CreateCheckpoint(ctx, owner, cp2); err != nil {
		t.Fatalf("CreateCheckpoint second: %v", err)
	}
	if cp2.Seq != 2 {
		t.Fatalf("auto Seq = %d, want 2", cp2.Seq)
	}

	err := s.CreateCheckpoint(ctx, owner, &repo.Checkpoint{
		ID: "cp-auto-1", ProjectID: "proj-1", OwnerSub: owner,
		Summary: "dup-id", CreatedAt: now,
	})
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict on dup checkpoint id, got %v", err)
	}
}

func TestMongoListGitHubConnectedProjects(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)

	linked := sampleProject("user-a", "linked", "linked-app")
	linked.GitHubInstallationID = 99
	linked.GitHubOwner = "acme"
	linked.GitHubRepo = "app"
	_ = s.CreateProject(ctx, "user-a", linked)
	_ = s.CreateProject(ctx, "user-b", sampleProject("user-b", "plain", "plain-app"))

	list, err := s.ListGitHubConnectedProjects(ctx)
	if err != nil {
		t.Fatalf("ListGitHubConnectedProjects: %v", err)
	}
	if len(list) != 1 || list[0].ID != "linked" {
		t.Fatalf("want [linked], got %+v", list)
	}
}

func TestMongoUserSecretsUpsert(t *testing.T) {
	ctx := context.Background()
	s := testMongoStore(t)
	owner := "mongo-user-c"

	secrets := &repo.UserSecrets{
		OwnerSub:              owner,
		EncryptedOpenAIKey:    "enc",
		EncryptedAnthropicKey: "enc-a",
		EncryptedClaudeOAuth:  "enc-o",
		UpdatedAt:             time.Now().UTC(),
	}
	if err := s.UpsertUserSecrets(ctx, owner, secrets); err != nil {
		t.Fatalf("UpsertUserSecrets: %v", err)
	}
	got, err := s.GetUserSecrets(ctx, owner)
	if err != nil {
		t.Fatalf("GetUserSecrets: %v", err)
	}
	if got.EncryptedOpenAIKey != "enc" || got.EncryptedClaudeOAuth != "enc-o" {
		t.Fatalf("got %+v", got)
	}

	secrets.EncryptedOpenAIKey = "enc-v2"
	if err := s.UpsertUserSecrets(ctx, owner, secrets); err != nil {
		t.Fatalf("UpsertUserSecrets update: %v", err)
	}
	got, _ = s.GetUserSecrets(ctx, owner)
	if got.EncryptedOpenAIKey != "enc-v2" {
		t.Fatalf("got key %q", got.EncryptedOpenAIKey)
	}

	_, err = s.GetUserSecrets(ctx, "nobody")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	if err := s.UpsertUserSecrets(ctx, owner, nil); err == nil {
		t.Fatal("want error for nil UserSecrets")
	}
}
