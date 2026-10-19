package repo_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
)

func testStore(t *testing.T) repo.Store {
	t.Helper()
	return repo.NewMemoryStore()
}

func sampleProject(ownerSub, id, slug string) *repo.Project {
	return &repo.Project{
		ID:          id,
		OwnerSub:    ownerSub,
		AppAud:      "shipyard",
		Name:        "My App",
		Slug:        slug,
		Template:    "nextjs-postgres",
		MicroVMID:   "vm-1",
		PreviewURL:  "https://preview.example",
		DaemonAddr:  "127.0.0.1:50051",
		DatabaseURL: "postgres://local/dev",
		DeployURL:   "",
		CreatedAt:   time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC),
	}
}

func TestCreateAndGetProject(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	p := sampleProject(owner, "proj-1", "my-app")

	if err := s.CreateProject(ctx, owner, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	got, err := s.GetProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Slug != "my-app" || got.OwnerSub != owner {
		t.Fatalf("got %+v", got)
	}
}

func TestGetProjectBySlug(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	p := sampleProject(owner, "proj-1", "my-app")

	if err := s.CreateProject(ctx, owner, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	got, err := s.GetProjectBySlug(ctx, owner, "my-app")
	if err != nil {
		t.Fatalf("GetProjectBySlug: %v", err)
	}
	if got.ID != "proj-1" {
		t.Fatalf("got id %q", got.ID)
	}
}

func TestProjectSlugUniquePerOwner(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"

	if err := s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "dup")); err != nil {
		t.Fatalf("CreateProject first: %v", err)
	}
	err := s.CreateProject(ctx, owner, sampleProject(owner, "proj-2", "dup"))
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}

func TestProjectSameSlugDifferentOwners(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	if err := s.CreateProject(ctx, "user-a", sampleProject("user-a", "proj-a", "shared")); err != nil {
		t.Fatalf("CreateProject user-a: %v", err)
	}
	if err := s.CreateProject(ctx, "user-b", sampleProject("user-b", "proj-b", "shared")); err != nil {
		t.Fatalf("CreateProject user-b: %v", err)
	}
}

func TestProjectOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"

	if err := s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "secret")); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	_, err := s.GetProject(ctx, "user-b", "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	_, err = s.GetProjectBySlug(ctx, "user-b", "secret")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound by slug, got %v", err)
	}
}

func TestListProjectsScopedByOwner(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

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

func TestListGitHubConnectedProjects(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	linked := sampleProject("user-a", "linked-1", "linked")
	linked.GitHubInstallationID = 99
	linked.GitHubOwner = "acme"
	linked.GitHubRepo = "shipyard"
	plain := sampleProject("user-b", "plain-1", "plain")
	partial := sampleProject("user-a", "partial-1", "partial")
	partial.GitHubInstallationID = 1 // missing owner/repo

	if err := s.CreateProject(ctx, "user-a", linked); err != nil {
		t.Fatalf("CreateProject linked: %v", err)
	}
	if err := s.CreateProject(ctx, "user-b", plain); err != nil {
		t.Fatalf("CreateProject plain: %v", err)
	}
	if err := s.CreateProject(ctx, "user-a", partial); err != nil {
		t.Fatalf("CreateProject partial: %v", err)
	}

	got, err := s.ListGitHubConnectedProjects(ctx)
	if err != nil {
		t.Fatalf("ListGitHubConnectedProjects: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 linked project, got %d", len(got))
	}
	if got[0].ID != "linked-1" {
		t.Fatalf("got ID %q, want linked-1", got[0].ID)
	}
}

func TestUpdateProject(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	p := sampleProject(owner, "proj-1", "my-app")
	_ = s.CreateProject(ctx, owner, p)

	p.Name = "Updated"
	p.PreviewURL = "https://new.preview"
	p.GitHubInstallationID = 42
	p.GitHubOwner = "acme-corp"
	p.GitHubRepo = "my-app"
	p.GitHubBranch = "develop"
	if err := s.UpdateProject(ctx, owner, p); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}

	got, err := s.GetProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Name != "Updated" || got.PreviewURL != "https://new.preview" {
		t.Fatalf("got %+v", got)
	}
	if got.GitHubInstallationID != 42 || got.GitHubOwner != "acme-corp" ||
		got.GitHubRepo != "my-app" || got.GitHubBranch != "develop" {
		t.Fatalf("github fields not preserved: %+v", got)
	}
}

func TestUpdateProjectOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	p := sampleProject(owner, "proj-1", "my-app")
	_ = s.CreateProject(ctx, owner, p)

	p.Name = "Hacked"
	err := s.UpdateProject(ctx, "user-b", p)
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDeleteProject(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "gone"))

	if err := s.DeleteProject(ctx, owner, "proj-1"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	_, err := s.GetProject(ctx, owner, "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestDeleteProjectOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "keep"))

	err := s.DeleteProject(ctx, "user-b", "proj-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	got, err := s.GetProject(ctx, owner, "proj-1")
	if err != nil || got.ID != "proj-1" {
		t.Fatalf("owner project should remain, got %+v err=%v", got, err)
	}
}

func TestCreateAndGetSession(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))

	sess := &repo.Session{
		ID:        "sess-1",
		ProjectID: "proj-1",
		OwnerSub:  owner,
		Status:    repo.SessionStatusActive,
		CreatedAt: time.Date(2026, 7, 26, 13, 0, 0, 0, time.UTC),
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
}

func TestSessionOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	sess := &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC(),
	}
	_ = s.CreateSession(ctx, owner, sess)

	_, err := s.GetSession(ctx, "user-b", "sess-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestListSessionsByProject(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()
	for _, id := range []string{"s1", "s2"} {
		_ = s.CreateSession(ctx, owner, &repo.Session{
			ID: id, ProjectID: "proj-1", OwnerSub: owner,
			Status: repo.SessionStatusActive, CreatedAt: now,
		})
	}
	_ = s.CreateSession(ctx, owner, &repo.Session{
		ID: "s-other", ProjectID: "proj-2", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: now,
	})

	list, err := s.ListSessionsByProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("ListSessionsByProject: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(list))
	}
}

func TestListSessionsByProjectOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	_ = s.CreateSession(ctx, owner, &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC(),
	})

	list, err := s.ListSessionsByProject(ctx, "user-b", "proj-1")
	if err != nil {
		t.Fatalf("ListSessionsByProject: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("want empty list for wrong owner, got %d", len(list))
	}
}

func TestUpdateSession(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	sess := &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC(),
	}
	_ = s.CreateSession(ctx, owner, sess)

	sess.Status = repo.SessionStatusCompleted
	if err := s.UpdateSession(ctx, owner, sess); err != nil {
		t.Fatalf("UpdateSession: %v", err)
	}
	got, _ := s.GetSession(ctx, owner, "sess-1")
	if got.Status != repo.SessionStatusCompleted {
		t.Fatalf("got status %q", got.Status)
	}
}

func TestUpdateSessionOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	sess := &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: owner,
		Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC(),
	}
	_ = s.CreateSession(ctx, owner, sess)

	sess.Status = repo.SessionStatusFailed
	err := s.UpdateSession(ctx, "user-b", sess)
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	got, _ := s.GetSession(ctx, owner, "sess-1")
	if got.Status != repo.SessionStatusActive {
		t.Fatalf("status mutated by wrong owner: %q", got.Status)
	}
}

func TestCreateAndListCheckpoints(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()

	ref := "s3://bucket/snap-1"
	// Insert out of seq order to verify ListCheckpointsByProject sorts ascending.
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
}

func TestNextCheckpointSeqEmpty(t *testing.T) {
	if got := repo.NextCheckpointSeq(nil); got != 1 {
		t.Fatalf("NextCheckpointSeq(empty) = %d, want 1", got)
	}
}

func TestCreateCheckpointAutoAssignsSeq(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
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

	list, err := s.ListCheckpointsByProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(list) != 2 || list[0].Seq != 1 || list[1].Seq != 2 {
		t.Fatalf("want ascending seq 1,2 got %+v", list)
	}
}

func TestCreateCheckpointRejectsDuplicateSeq(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	now := time.Now().UTC()

	_ = s.CreateCheckpoint(ctx, owner, &repo.Checkpoint{
		ID: "cp-1", ProjectID: "proj-1", OwnerSub: owner,
		Seq: 1, Summary: "first", CreatedAt: now,
	})
	err := s.CreateCheckpoint(ctx, owner, &repo.Checkpoint{
		ID: "cp-dup", ProjectID: "proj-1", OwnerSub: owner,
		Seq: 1, Summary: "dup", CreatedAt: now,
	})
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}

func TestCreateCheckpointConcurrentAutoSeq(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))

	const n = 20
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			cp := &repo.Checkpoint{
				ID:        fmt.Sprintf("cp-c-%d", i),
				ProjectID: "proj-1",
				OwnerSub:  owner,
				Summary:   "concurrent",
				CreatedAt: time.Now().UTC(),
			}
			errCh <- s.CreateCheckpoint(ctx, owner, cp)
		}(i)
	}
	for i := 0; i < n; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("CreateCheckpoint: %v", err)
		}
	}

	list, err := s.ListCheckpointsByProject(ctx, owner, "proj-1")
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(list) != n {
		t.Fatalf("want %d checkpoints, got %d", n, len(list))
	}
	seen := map[int64]bool{}
	for i, cp := range list {
		want := int64(i + 1)
		if cp.Seq != want {
			t.Fatalf("list[%d].Seq = %d, want %d (list not ascending 1..n)", i, cp.Seq, want)
		}
		if seen[cp.Seq] {
			t.Fatalf("duplicate Seq %d", cp.Seq)
		}
		seen[cp.Seq] = true
	}
}

func TestCheckpointOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.CreateProject(ctx, owner, sampleProject(owner, "proj-1", "app"))
	cp := &repo.Checkpoint{
		ID: "cp-1", ProjectID: "proj-1", OwnerSub: owner,
		Seq: 1, Summary: "x", CreatedAt: time.Now().UTC(),
	}
	_ = s.CreateCheckpoint(ctx, owner, cp)

	_, err := s.GetCheckpoint(ctx, "user-b", "cp-1")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	list, err := s.ListCheckpointsByProject(ctx, "user-b", "proj-1")
	if err != nil {
		t.Fatalf("ListCheckpointsByProject: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("want empty list for wrong owner, got %d", len(list))
	}
}

func TestCreateForcesOwnerSub(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	p := sampleProject("attacker", "proj-1", "app")
	if err := s.CreateProject(ctx, "user-a", p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.OwnerSub != "user-a" {
		t.Fatalf("CreateProject OwnerSub = %q, want user-a", p.OwnerSub)
	}
	gotP, _ := s.GetProject(ctx, "user-a", "proj-1")
	if gotP.OwnerSub != "user-a" {
		t.Fatalf("stored OwnerSub = %q", gotP.OwnerSub)
	}

	sess := &repo.Session{
		ID: "sess-1", ProjectID: "proj-1", OwnerSub: "attacker",
		Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC(),
	}
	if err := s.CreateSession(ctx, "user-a", sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.OwnerSub != "user-a" {
		t.Fatalf("CreateSession OwnerSub = %q, want user-a", sess.OwnerSub)
	}

	cp := &repo.Checkpoint{
		ID: "cp-1", ProjectID: "proj-1", OwnerSub: "attacker",
		Summary: "x", CreatedAt: time.Now().UTC(),
	}
	if err := s.CreateCheckpoint(ctx, "user-a", cp); err != nil {
		t.Fatalf("CreateCheckpoint: %v", err)
	}
	if cp.OwnerSub != "user-a" {
		t.Fatalf("CreateCheckpoint OwnerSub = %q, want user-a", cp.OwnerSub)
	}
}

func TestNilCreateArgs(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.CreateProject(ctx, "user-a", nil); err == nil {
		t.Fatal("want error for nil project")
	}
	if err := s.UpdateProject(ctx, "user-a", nil); err == nil {
		t.Fatal("want error for nil project update")
	}
	if err := s.CreateSession(ctx, "user-a", nil); err == nil {
		t.Fatal("want error for nil session")
	}
	if err := s.UpdateSession(ctx, "user-a", nil); err == nil {
		t.Fatal("want error for nil session update")
	}
	if err := s.CreateCheckpoint(ctx, "user-a", nil); err == nil {
		t.Fatal("want error for nil checkpoint")
	}
}

func TestUserSecretsUpsertAndGet(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	updated := time.Date(2026, 7, 26, 14, 0, 0, 0, time.UTC)

	secrets := &repo.UserSecrets{
		OwnerSub:              owner,
		EncryptedOpenAIKey:    "enc-openai",
		EncryptedAnthropicKey: "enc-anthropic",
		EncryptedClaudeOAuth:  "enc-oauth-blob",
		UpdatedAt:             updated,
	}
	if err := s.UpsertUserSecrets(ctx, owner, secrets); err != nil {
		t.Fatalf("UpsertUserSecrets: %v", err)
	}

	got, err := s.GetUserSecrets(ctx, owner)
	if err != nil {
		t.Fatalf("GetUserSecrets: %v", err)
	}
	if got.EncryptedOpenAIKey != "enc-openai" {
		t.Fatalf("EncryptedOpenAIKey = %q", got.EncryptedOpenAIKey)
	}
	if got.EncryptedAnthropicKey != "enc-anthropic" {
		t.Fatalf("EncryptedAnthropicKey = %q", got.EncryptedAnthropicKey)
	}
	if got.EncryptedClaudeOAuth != "enc-oauth-blob" {
		t.Fatalf("EncryptedClaudeOAuth = %q", got.EncryptedClaudeOAuth)
	}
	if !got.UpdatedAt.Equal(updated) {
		t.Fatalf("UpdatedAt = %v, want %v", got.UpdatedAt, updated)
	}

	secrets.EncryptedOpenAIKey = "enc-openai-v2"
	if err := s.UpsertUserSecrets(ctx, owner, secrets); err != nil {
		t.Fatalf("UpsertUserSecrets update: %v", err)
	}
	got, _ = s.GetUserSecrets(ctx, owner)
	if got.EncryptedOpenAIKey != "enc-openai-v2" {
		t.Fatalf("got key %q", got.EncryptedOpenAIKey)
	}
	if got.EncryptedAnthropicKey != "enc-anthropic" {
		t.Fatalf("partial update wiped Anthropic: %q", got.EncryptedAnthropicKey)
	}
	if got.EncryptedClaudeOAuth != "enc-oauth-blob" {
		t.Fatalf("partial update wiped Claude OAuth: %q", got.EncryptedClaudeOAuth)
	}
}

func TestUpsertUserSecretsNil(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	err := s.UpsertUserSecrets(ctx, "user-a", nil)
	if err == nil {
		t.Fatal("want error for nil UserSecrets")
	}
}

func TestGetUserSecretsNotFound(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	_, err := s.GetUserSecrets(ctx, "nobody")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUserSecretsOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	owner := "user-a"
	_ = s.UpsertUserSecrets(ctx, owner, &repo.UserSecrets{
		OwnerSub: owner, EncryptedOpenAIKey: "k", UpdatedAt: time.Now().UTC(),
	})

	_, err := s.GetUserSecrets(ctx, "user-b")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
