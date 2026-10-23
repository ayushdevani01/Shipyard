package orch_test

import (
	"context"
	"errors"
	"testing"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/orch"
)

type fileCapturingDaemon struct {
	orch.FakeDaemonConn
	calls   int
	request *shipyardv1.WorkspaceFilesRequest
}

func (d *fileCapturingDaemon) WorkspaceFiles(_ context.Context, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	d.calls++
	d.request = req
	return &shipyardv1.WorkspaceFilesReply{Content: "safe", Revision: "hash"}, nil
}

func TestWorkspaceFilesOwnershipCheckedBeforeDaemon(t *testing.T) {
	ctx := context.Background()
	o := testOrchestrator(t, "")
	p, err := o.CreateProject(ctx, "owner-a", "shipyard", orch.CreateProjectInput{Name: "Files", Template: "nextjs-postgres"})
	if err != nil {
		t.Fatal(err)
	}
	daemon := &fileCapturingDaemon{}
	o.SetDaemonConn(p.ID, daemon)
	for _, scope := range [][2]string{{"owner-b", "shipyard"}, {"owner-a", "other-app"}} {
		_, err := o.WorkspaceFiles(ctx, scope[0], scope[1], p.ID, &shipyardv1.WorkspaceFilesRequest{Action: "read", Path: "page.tsx"})
		if !errors.Is(err, repo.ErrNotFound) {
			t.Fatalf("wrong owner/app accepted: %v", err)
		}
	}
	if daemon.calls != 0 {
		t.Fatal("unauthorized request reached daemon")
	}
	_, err = o.WorkspaceFiles(ctx, "owner-a", "shipyard", p.ID, &shipyardv1.WorkspaceFilesRequest{ProjectId: "injected", WorkDir: "injected", Action: "read", Path: "page.tsx"})
	if err != nil {
		t.Fatal(err)
	}
	if daemon.request.ProjectId != p.ID || daemon.request.WorkDir != o.ProjectWorkspace(p.ID) {
		t.Fatal("client supplied project or workspace was trusted")
	}
}
