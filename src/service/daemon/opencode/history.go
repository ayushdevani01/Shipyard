package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// snapshot is the reconciliation boundary: native REST owns final assistant
// content, while Shipyard retains the canonical submitted user messages.
func (s *activeServer) snapshot(ctx context.Context) (NativeEnvelope, error) {
	p := newEventProjector(s.session, s.env)
	base := s.base + sessionPath(s.env, s.session)
	get := func(path string) (map[string]any, error) {
		raw, err := requestJSON(ctx, s.client, s.env, "GET", path, nil)
		var value map[string]any
		if err == nil {
			err = json.Unmarshal(raw, &value)
		}
		return value, err
	}
	var messages []any
	query := url.Values{"limit": {"100"}, "order": {"asc"}}
	for page := 0; page < 50; page++ {
		value, err := get(base + "/message?" + query.Encode())
		if err != nil {
			return NativeEnvelope{}, err
		}
		for _, item := range array(value["data"]) {
			message := object(item)
			if s.includeUsers && (message["type"] == "user" || message["type"] == "synthetic") {
				id := str(message["id"])
				if id != "" {
					messages = append(messages, map[string]any{"info": map[string]any{"id": id, "role": "user", "time": message["time"]}, "parts": []any{map[string]any{"id": id + ":text", "type": "text", "text": message["text"]}}})
				}
				continue
			}
			if message["type"] != "assistant" {
				continue
			}
			id := str(message["id"])
			if id == "" {
				continue
			}
			info := map[string]any{"id": id, "role": "assistant", "time": message["time"], "tokens": message["tokens"], "cost": message["cost"], "agent": message["agent"], "error": message["error"], "modelID": object(message["model"])["id"]}
			parts := []any{}
			ordinals := map[string]int{}
			for _, content := range array(message["content"]) {
				part := object(content)
				kind := str(part["type"])
				key := id + ":" + kind + ":" + strconv.Itoa(ordinals[kind])
				ordinals[kind]++
				value := map[string]any{"id": key, "type": kind, "messageID": id, "text": part["text"]}
				if kind == "tool" {
					value["id"] = "tool:" + str(part["id"])
					value["tool"], value["callID"] = part["name"], part["id"]
					state := object(part["state"])
					if state != nil {
						state["output"] = toolOutput(state["content"])
						value["state"] = state
					}
				}
				parts = append(parts, value)
			}
			messages = append(messages, map[string]any{"info": info, "parts": parts})
		}
		cursor := object(value["cursor"])["next"]
		if cursor == nil || cursor == "" {
			break
		}
		if page == 49 {
			return NativeEnvelope{}, fmt.Errorf("native transcript exceeds reconciliation page limit")
		}
		if text, ok := cursor.(string); ok {
			query.Del("order")
			query.Set("cursor", text)
		} else {
			return NativeEnvelope{}, fmt.Errorf("invalid native transcript cursor")
		}
	}
	requests := []any{}
	for _, resource := range []string{"permission", "form"} {
		value, err := get(base + "/" + resource)
		if err != nil {
			return NativeEnvelope{}, err
		}
		for _, item := range array(value["data"]) {
			props := object(item)
			typ := "permission.asked"
			if resource == "form" {
				typ, props = "form.created", map[string]any{"form": props}
			}
			raw, _ := json.Marshal(map[string]any{"type": typ, "data": props})
			for _, envelope := range p.project(raw) {
				requests = append(requests, envelope.Event)
			}
		}
	}
	active, err := get(s.base + "/api/session/active")
	if err != nil {
		return NativeEnvelope{}, err
	}
	status := "idle"
	if object(object(active["data"])[s.session])["type"] == "running" {
		status = "running"
	}
	todos := []any{}
	for _, item := range messages {
		for _, part := range array(object(item)["parts"]) {
			value := object(part)
			state := object(value["state"])
			if value["tool"] == "todowrite" && state["status"] == "completed" {
				if value, ok := object(state["metadata"])["todos"].([]any); ok {
					todos = value
				} else if value, ok := object(state["input"])["todos"].([]any); ok {
					todos = value
				}
			}
		}
	}
	return p.encode("session.snapshot", map[string]any{"messages": messages, "requests": requests, "status": status, "todos": todos, "includeUsers": s.includeUsers}, nil), nil
}

func toolOutput(value any) string {
	text := ""
	for _, item := range array(value) {
		part := object(item)
		if part["type"] == "text" {
			if text != "" {
				text += "\n"
			}
			text += str(part["text"])
		}
	}
	return text
}
