package orch

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/preview"
)

func (d *grpcDaemon) PrepareWorkspace(ctx context.Context, project, dir string) (int, error) {
	response, err := d.client.Workspace(ctx, &shipyardv1.WorkspaceRequest{ProjectId: project, WorkDir: dir, BasePath: "/p/" + project})
	if err != nil {
		return 0, err
	}
	if !response.Ready || response.Port < 1 || response.Port > 65535 {
		return 0, fmt.Errorf("preview not ready")
	}
	return int(response.Port), nil
}

func (o *Orchestrator) PreviewTarget(ctx context.Context, owner, aud, id string) (preview.Target, error) {
	p, err := o.GetProject(ctx, owner, aud, id)
	if err != nil {
		return preview.Target{}, err
	}
	conn, ok := o.daemonForProject(id)
	if !ok {
		return preview.Target{}, ErrNotRunning
	}
	preparer, ok := conn.(interface {
		PrepareWorkspace(context.Context, string, string) (int, error)
	})
	if !ok {
		return preview.Target{}, fmt.Errorf("daemon does not support project previews")
	}
	dir := o.projectWorkspace(id)
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		dir = ""
	}
	port, err := preparer.PrepareWorkspace(ctx, id, dir)
	if err != nil {
		return preview.Target{}, err
	}
	headers := make(http.Header)
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		target, err := url.Parse(p.DaemonAddr)
		if err != nil {
			return preview.Target{}, err
		}
		token, err := o.cfg.MicroVM.CreateAuthToken(ctx, p.MicroVMID, []int{port}, time.Hour)
		if err != nil {
			return preview.Target{}, err
		}
		headers.Set("X-aws-proxy-auth", token)
		headers.Set("X-aws-proxy-port", strconv.Itoa(port))
		return preview.Target{URL: target, Headers: headers}, nil
	}
	host, _, err := net.SplitHostPort(p.DaemonAddr)
	if err != nil {
		host = "127.0.0.1"
	}
	target := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port))}
	return preview.Target{URL: target, Headers: headers}, nil
}
