package daemonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/daemon/agents"
	"github.com/ayushdevani01/shipyard/src/service/daemon/opencode"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) AgentControl(ctx context.Context, req *shipyardv1.AgentControlRequest) (*shipyardv1.AgentControlReply, error) {
	root, err := filepath.Abs(s.cfg.WorkDir)
	if err != nil {
		return nil, err
	}
	dir := req.GetWorkDir()
	if dir == "" {
		dir = root
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || (s.cfg.LocalWorkspaces && (rel == "." || strings.ContainsAny(rel, "/\\"))) {
		return nil, status.Error(codes.PermissionDenied, "workspace outside daemon scope")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, "workspace unavailable")
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	rel, err = filepath.Rel(resolvedRoot, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, status.Error(codes.PermissionDenied, "workspace outside daemon scope")
	}
	env, err := agents.OpenCodeRunEnv(resolved, agents.LoadSecretsEnv(resolved))
	if err != nil {
		return nil, err
	}
	env[opencode.ChatEnv] = req.GetChatId()
	connection := req.GetModelConnection()
	if err := opencode.ConfigureModelConnection(env, connection.GetBaseUrl(), connection.GetProviders(), ""); err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	raw, err := opencode.Control(ctx, resolved, req.GetAction(), json.RawMessage(req.GetPayloadJson()), env)
	if err != nil {
		var upstream *opencode.HTTPError
		if errors.As(err, &upstream) {
			code := codes.Unavailable
			switch upstream.Status {
			case 400, 422:
				code = codes.InvalidArgument
			case 401, 403:
				code = codes.PermissionDenied
			case 404:
				code = codes.NotFound
			case 409:
				code = codes.FailedPrecondition
			}
			return nil, status.Error(code, upstream.Error())
		}
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &shipyardv1.AgentControlReply{PayloadJson: string(raw)}, nil
}
