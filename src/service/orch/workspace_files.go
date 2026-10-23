package orch

import (
	"context"
	"fmt"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
)

func (d *grpcDaemon) WorkspaceFiles(ctx context.Context, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	return d.client.WorkspaceFiles(ctx, req)
}

func (o *Orchestrator) WorkspaceFiles(ctx context.Context, owner, aud, id string, req *shipyardv1.WorkspaceFilesRequest) (*shipyardv1.WorkspaceFilesReply, error) {
	p, err := o.GetProject(ctx, owner, aud, id)
	if err != nil {
		return nil, err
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
