package orch

import (
	"context"
	"encoding/json"
	"fmt"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
)

func (d *grpcDaemon) AgentControl(ctx context.Context, req *shipyardv1.AgentControlRequest) (*shipyardv1.AgentControlReply, error) {
	return d.client.AgentControl(ctx, req)
}

func (o *Orchestrator) AgentControl(ctx context.Context, owner, aud, projectID, action string, payload json.RawMessage) (json.RawMessage, error) {
	p, err := o.GetProject(ctx, owner, aud, projectID)
	if err != nil {
		return nil, err
	}
	if action != "options" && action != "permission.reply" && action != "question.reply" && action != "question.reject" && action != "session.sync" && action != "session.interrupt" && action != "subagent.read" {
		return nil, fmt.Errorf("%w: unsupported agent action", ErrInvalidInput)
	}
	if len(payload) > 64<<10 || (len(payload) > 0 && !json.Valid(payload)) {
		return nil, fmt.Errorf("%w: invalid agent action payload", ErrInvalidInput)
	}
	conn, ok := o.daemonForProject(p.ID)
	var scope struct {
		ChatID string `json:"chatID"`
	}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &scope)
	}
	if scope.ChatID == "" {
		defaultChat, err := o.EnsureProjectSession(ctx, owner, aud, projectID)
		if err != nil {
			return nil, err
		}
		scope.ChatID = defaultChat.ID
	}
	chat, err := o.cfg.Store.GetSession(ctx, owner, scope.ChatID)
	if err != nil {
		return nil, err
	}
	if chat.ProjectID != projectID {
		return nil, fmt.Errorf("%w: chat outside project", ErrInvalidInput)
	}
	if !ok {
		return nil, ErrNotRunning
	}
	control, ok := conn.(interface {
		AgentControl(context.Context, *shipyardv1.AgentControlRequest) (*shipyardv1.AgentControlReply, error)
	})
	if !ok {
		return nil, fmt.Errorf("daemon does not support agent controls")
	}
	dir := o.projectWorkspace(p.ID)
	if isRemoteMicroVMEndpoint(p.DaemonAddr) {
		dir = ""
	}
	var connection *shipyardv1.ModelConnection
	if action == "options" {
		connection, err = o.catalogConnection(ctx, owner)
		if err != nil {
			return nil, err
		}
	}
	response, err := control.AgentControl(ctx, &shipyardv1.AgentControlRequest{WorkDir: dir, Action: action, PayloadJson: string(payload), ChatId: scope.ChatID, ModelConnection: connection})
	if err != nil {
		return nil, err
	}
	if !json.Valid([]byte(response.GetPayloadJson())) {
		return nil, fmt.Errorf("invalid agent control response")
	}
	return json.RawMessage(response.GetPayloadJson()), nil
}
