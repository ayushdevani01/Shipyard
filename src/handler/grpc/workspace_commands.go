package daemonrpc

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) stopProjectPreview(ctx context.Context, project string) error {
	value, exists := s.workspaces.Load(project)
	if !exists {
		return nil
	}
	app := value.(*workspaceApp)
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.cmd == nil {
		return nil
	}
	select {
	case <-app.done:
	default:
		_ = proc.KillGroup(app.cmd)
		select {
		case <-app.done:
		case <-ctx.Done():
			return status.FromContextError(ctx.Err()).Err()
		case <-time.After(5 * time.Second):
			return status.Error(codes.Unavailable, "preview did not stop")
		}
	}
	app.cmd = nil
	return nil
}

type workspaceOutput struct {
	bytes.Buffer
	truncated bool
}

func (o *workspaceOutput) Write(data []byte) (int, error) {
	const max = 64 << 10
	available := max - o.Len()
	if len(data) > available {
		o.truncated = true
	}
	_, _ = o.Buffer.Write(data[:min(available, len(data))])
	return len(data), nil
}

func (s *Server) runWorkspaceScript(ctx context.Context, dir, script string) (*shipyardv1.WorkspaceFilesReply, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	env := previewEnvironment()
	// Let npm and the framework set NODE_ENV for build and test.
	env[0] = "NO_COLOR=1"
	cmd := proc.NewGroupCommand(ctx, npm, []string{"run", script}, proc.StartConfig{Dir: dir, Env: env})
	var output workspaceOutput
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		return nil, status.Error(codes.FailedPrecondition, "unable to start npm")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var result error
	select {
	case result = <-done:
	case <-ctx.Done():
		_ = proc.KillGroup(cmd)
		<-done
		result = ctx.Err()
	}
	report := output.String()
	if output.truncated {
		report += "\n[Output truncated]\n"
	}
	summary := "Command completed"
	if result != nil {
		summary = "Command failed (" + result.Error() + ")"
	}
	return &shipyardv1.WorkspaceFilesReply{
		Content: strings.ToValidUTF8(fmt.Sprintf("npm run %s\n%s\n%s", script, summary, report), "�"),
	}, nil
}
