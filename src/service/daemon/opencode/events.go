package opencode

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

const EventSchema = "shipyard.opencode.v1"
const StructuredEnv = "SHIPYARD_OPENCODE_STRUCTURED"

// NativeEnvelope is the versioned UI boundary. Snapshots replace, deltas append.
// The original engine event is never reduced to a formatted log string.
type NativeEnvelope struct {
	Schema    string         `json:"schema"`
	Provider  string         `json:"provider"`
	SessionID string         `json:"sessionID"`
	Event     CanonicalEvent `json:"event"`
	Demo      bool           `json:"demo,omitempty"`
}

type CanonicalEvent struct {
	Type         string         `json:"type"`
	Properties   map[string]any `json:"properties"`
	ID           string         `json:"id,omitempty"`
	Created      int64          `json:"created,omitempty"`
	OriginalType string         `json:"originalType,omitempty"`
	Derived      bool           `json:"derived,omitempty"`
}

type eventProjector struct {
	mu        sync.Mutex
	session   string
	messages  map[string]map[string]any
	parts     map[string]map[string]any
	secrets   []string
	seen      map[string]bool
	seenOrder []string
}

func newEventProjector(session string, env map[string]string) *eventProjector {
	p := &eventProjector{session: session, messages: map[string]map[string]any{}, parts: map[string]map[string]any{}, seen: map[string]bool{}}
	allEnv := make(map[string]string, len(env))
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		allEnv[key] = value
	}
	for key, value := range env {
		allEnv[key] = value
	}
	for key, value := range allEnv {
		key = strings.ToUpper(key)
		compact := strings.NewReplacer("_", "", "-", "").Replace(key)
		if len(value) >= 6 && (strings.Contains(compact, "TOKEN") || strings.Contains(compact, "PASSWORD") || strings.Contains(compact, "APIKEY") || strings.Contains(compact, "ACCESSKEY") || strings.Contains(compact, "PRIVATEKEY") || strings.Contains(compact, "SECRET") || strings.Contains(compact, "CREDENTIAL") || compact == "DATABASEURL" || compact == "REDISURL") {
			p.secrets = append(p.secrets, value)
		}
	}
	sort.Slice(p.secrets, func(i, j int) bool { return len(p.secrets[i]) > len(p.secrets[j]) })
	return p
}

func object(v any) map[string]any { m, _ := v.(map[string]any); return m }
func str(v any) string            { s, _ := v.(string); return s }

func nativeSessionID(event map[string]any) string {
	if id := str(event["sessionID"]); id != "" {
		return id
	}
	props := object(event["properties"])
	if props == nil {
		props = object(event["data"])
	}
	if id := str(props["sessionID"]); id != "" {
		return id
	}
	for _, key := range []string{"part", "info", "request", "form"} {
		if id := str(object(props[key])["sessionID"]); id != "" {
			return id
		}
	}
	return ""
}

func (p *eventProjector) encode(typ string, props map[string]any, original map[string]any) NativeEnvelope {
	props = object(p.redact(props))
	event := CanonicalEvent{Type: typ, Properties: props, ID: str(original["id"])}
	if created, ok := original["created"].(float64); ok {
		event.Created = int64(created)
	}
	if str(original["type"]) != typ {
		event.OriginalType = str(original["type"])
	}
	return NativeEnvelope{Schema: EventSchema, Provider: "opencode", SessionID: p.session, Event: event}
}

func (p *eventProjector) redact(v any) any {
	switch value := v.(type) {
	case string:
		for _, secret := range p.secrets {
			value = strings.ReplaceAll(value, secret, "[redacted]")
		}
		if len(value) > 256<<10 {
			value = value[:256<<10] + "\n[Output truncated by Shipyard]"
		}
		return value
	case map[string]any:
		out := make(map[string]any, len(value))
		for key, child := range value {
			lower := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
			if lower == "authorization" || lower == "apikey" || lower == "password" || lower == "accesstoken" || lower == "refreshtoken" || lower == "clientsecret" || lower == "secretkey" || lower == "privatekey" || lower == "accesskeyid" || lower == "secretaccesskey" || lower == "native" {
				continue
			}
			out[key] = p.redact(child)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			out[i] = p.redact(child)
		}
		return out
	default:
		return v
	}
}

// project accepts both released wire protocols. v2's durable boundaries become
// v1-style full snapshots so replaying a turn never duplicates streamed text.
func (p *eventProjector) project(raw []byte) []NativeEnvelope {
	p.mu.Lock()
	defer p.mu.Unlock()
	var event map[string]any
	if json.Unmarshal(raw, &event) != nil || nativeSessionID(event) != p.session {
		return nil
	}
	typ := str(event["type"])
	if typ == "" {
		return nil
	}
	if id := str(event["id"]); id != "" {
		key := id + ":" + typ
		if p.seen[key] {
			return nil
		}
		p.seen[key] = true
		p.seenOrder = append(p.seenOrder, key)
		if len(p.seenOrder) > 8192 {
			delete(p.seen, p.seenOrder[0])
			p.seenOrder = p.seenOrder[1:]
		}
	}
	if props := object(event["properties"]); props != nil {
		return []NativeEnvelope{p.encode(typ, props, event)}
	}
	data := object(event["data"])
	if data == nil {
		return nil
	}
	mid := str(data["assistantMessageID"])
	var out []NativeEnvelope
	add := func(kind string, props map[string]any) { out = append(out, p.encode(kind, props, event)) }
	message := func() map[string]any {
		info := p.messages[mid]
		if info == nil {
			info = map[string]any{"id": mid, "sessionID": p.session, "role": "assistant", "time": map[string]any{"created": event["created"]}}
			p.messages[mid] = info
		}
		return info
	}
	part := func(id, kind string) map[string]any {
		key := mid + ":" + id
		v := p.parts[key]
		if v == nil {
			v = map[string]any{"id": id, "messageID": mid, "sessionID": p.session, "type": kind}
			p.parts[key] = v
		}
		return v
	}
	if mid != "" && p.messages[mid] == nil {
		add("message.updated", map[string]any{"info": message()})
	}
	switch typ {
	case "session.step.started":
		info := message()
		info["agent"] = data["agent"]
		if model := object(data["model"]); model != nil {
			info["providerID"] = model["providerID"]
			info["modelID"] = model["id"]
			info["variant"] = model["variant"]
		}
		add("message.updated", map[string]any{"info": info})
	case "session.step.ended", "session.step.failed":
		info := message()
		info["finish"] = data["finish"]
		info["cost"] = data["cost"]
		info["tokens"] = data["tokens"]
		if data["error"] != nil {
			info["error"] = data["error"]
		}
		info["time"] = map[string]any{"created": object(info["time"])["created"], "completed": event["created"]}
		add("message.updated", map[string]any{"info": info})
	case "session.text.started", "session.text.delta", "session.text.ended", "session.reasoning.started", "session.reasoning.delta", "session.reasoning.ended":
		kind := "text"
		if strings.HasPrefix(typ, "session.reasoning.") {
			kind = "reasoning"
		}
		id := fmt.Sprintf("%s:%s:%v", mid, kind, data["ordinal"])
		value := part(id, kind)
		if strings.HasSuffix(typ, ".delta") {
			value["text"] = str(value["text"]) + str(data["delta"])
			add("message.part.delta", map[string]any{"sessionID": p.session, "messageID": mid, "partID": id, "field": "text", "delta": data["delta"], "partType": kind})
		} else {
			if text, ok := data["text"].(string); ok {
				value["text"] = text
			} else if value["text"] == nil {
				value["text"] = ""
			}
			if strings.HasSuffix(typ, ".ended") {
				value["time"] = map[string]any{"end": event["created"]}
			}
			add("message.part.updated", map[string]any{"part": value})
		}
	case "session.tool.input.started", "session.tool.input.delta", "session.tool.input.ended", "session.tool.called", "session.tool.progress", "session.tool.success", "session.tool.failed":
		id := str(data["id"])
		value := part("tool:"+id, "tool")
		value["callID"] = id
		if data["name"] != nil {
			value["tool"] = data["name"]
		}
		state := object(value["state"])
		if state == nil {
			state = map[string]any{"status": "pending", "input": map[string]any{}}
			value["state"] = state
		}
		switch typ {
		case "session.tool.input.delta":
			state["raw"] = str(state["raw"]) + str(data["delta"])
		case "session.tool.input.ended":
			var input any
			if json.Unmarshal([]byte(str(data["text"])), &input) == nil {
				state["input"] = input
			}
			state["raw"] = data["text"]
		case "session.tool.called":
			state["status"] = "running"
			state["input"] = data["input"]
		case "session.tool.success", "session.tool.failed":
			state["status"] = "completed"
			if typ == "session.tool.failed" {
				state["status"] = "error"
				state["error"] = data["error"]
			}
			state["content"] = data["content"]
			var output []string
			if content, ok := data["content"].([]any); ok {
				for _, item := range content {
					if text := str(object(item)["text"]); text != "" {
						output = append(output, text)
					}
				}
			}
			state["output"] = strings.Join(output, "\n")
		}
		if data["metadata"] != nil {
			state["metadata"] = data["metadata"]
		}
		add("message.part.updated", map[string]any{"part": value})
		if value["tool"] == "todowrite" && object(state["input"])["todos"] != nil {
			add("todo.updated", map[string]any{"sessionID": p.session, "todos": object(state["input"])["todos"]})
			out[len(out)-1].Event.Derived = true
		}
	case "session.execution.started":
		add("session.status", map[string]any{"sessionID": p.session, "status": map[string]any{"type": "busy"}})
	case "session.execution.succeeded", "session.execution.interrupted":
		add("session.idle", map[string]any{"sessionID": p.session})
	case "session.execution.failed":
		add("session.error", data)
	case "session.status", "session.usage.updated":
		add(typ, data)
	case "session.retry.scheduled":
		add("session.status", map[string]any{"sessionID": p.session, "status": map[string]any{"type": "retry", "attempt": data["attempt"], "next": data["at"], "message": data["error"]}})
	case "permission.asked":
		data["permission"] = data["action"]
		data["patterns"] = data["resources"]
		add(typ, data)
	case "form.created":
		form := object(data["form"])
		if object(form["metadata"])["kind"] != "question" {
			add(typ, data)
			break
		}
		questions := []any{}
		for _, value := range array(form["fields"]) {
			field := object(value)
			options := []any{}
			for _, optionValue := range array(field["options"]) {
				option := object(optionValue)
				options = append(options, map[string]any{"label": option["label"], "value": option["value"], "description": option["description"]})
			}
			header := str(field["title"])
			if header == "" {
				header = str(field["key"])
			}
			question := str(field["description"])
			if question == "" {
				question = str(form["title"])
			}
			questions = append(questions, map[string]any{"header": header, "question": question, "options": options, "multiple": field["type"] == "multiselect", "key": field["key"], "type": field["type"], "required": field["required"], "custom": field["custom"]})
		}
		add("question.asked", map[string]any{"id": form["id"], "sessionID": p.session, "questions": questions, "channel": "form", "fields": form["fields"]})
	case "form.replied", "form.cancelled", "form.deleted":
		add("question.replied", map[string]any{"requestID": data["id"], "sessionID": p.session, "channel": "form"})
	default:
		add(typ, data)
	}
	return out
}

func emitEnvelopes(emit EmitFunc, events []NativeEnvelope) error {
	for _, event := range events {
		raw, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if err := emit("native", string(raw)); err != nil {
			return err
		}
	}
	return nil
}
