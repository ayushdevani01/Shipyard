package orch

import (
	"context"
	"fmt"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/repo"
)

func (d *grpcDaemon) WorkspaceFiles(ctx context.Context, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	return d.client.WorkspaceFiles(ctx, req)
}

func (o *Orchestrator) WorkspaceFiles(ctx context.Context, owner, aud, id string, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	p, err := o.GetProject(ctx, owner, aud, id)
	if err != nil {
		return nil, err
	}
	if req.Action != "read" && req.Action != "list" {
		if _, busy := o.runs.LoadOrStore(p.ID, "workspace-control"); busy {
			return nil, fmt.Errorf("%w: wait for the project operation to finish", repo.ErrConflict)
		}
		defer o.runs.Delete(p.ID)
	}
	conn, ok := o.daemonForProject(p.ID)
	if !ok {
		return nil, ErrNotRunning
	}
	files, ok := conn.(interface {
		WorkspaceFiles(context.Context, *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error)
	})
	if !ok {
		return nil, fmt.Errorf("daemon does not support workspace files")
	}
	req.ProjectId = p.ID
	req.WorkDir = o.projectWorkspace(p.ID)
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		req.WorkDir = ""
	}
	return files.WorkspaceFiles(ctx, req)
}
