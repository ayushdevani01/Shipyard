package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
)

var nativeIDPattern = regexp.MustCompile(`^ses_[a-zA-Z0-9]{1,128}$`)

// This is deliberately read-only: only descendants of this chat's native root
// can be inspected. A child ID is not an authorization token.
func (s *activeServer) readSubagent(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
	var input struct {
		SessionID string `json:"sessionID"`
	}
	if json.Unmarshal(payload, &input) != nil || !nativeIDPattern.MatchString(input.SessionID) || input.SessionID == s.session {
		return nil, fmt.Errorf("invalid subagent identity")
	}
	current := input.SessionID
	visited := map[string]bool{}
	owned := false
	for depth := 0; depth < 16; depth++ {
		if visited[current] {
			break
		}
		visited[current] = true
		raw, err := requestJSON(ctx, s.client, s.env, "GET", s.base+sessionPath(s.env, current), nil)
		if err != nil {
			return nil, err
		}
		var response map[string]any
		if json.Unmarshal(raw, &response) != nil {
			return nil, fmt.Errorf("invalid subagent response")
		}
		parent := str(object(response["data"])["parentID"])
		if parent == s.session {
			owned = true
			break
		}
		if !nativeIDPattern.MatchString(parent) {
			break
		}
		current = parent
	}
	if !owned {
		return nil, fmt.Errorf("subagent does not belong to this chat")
	}
	child := *s
	child.session, child.includeUsers = input.SessionID, true
	event, err := child.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"events": []NativeEnvelope{event}})
}
