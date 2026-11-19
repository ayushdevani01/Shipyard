package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type activeServer struct {
	base         string
	client       *http.Client
	env          map[string]string
	session      string
	includeUsers bool
}

var activeServers sync.Map
var optionLocks sync.Map

func workspaceKey(workDir string) string {
	root, _ := filepath.Abs(workDir)
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
	}
	return filepath.Clean(root)
}

func registerActive(workDir, base, session string, client *http.Client, env map[string]string) func() {
	key := workspaceKey(workDir)
	run := &activeServer{base: base, session: session, client: client, env: env}
	activeServers.Store(key, run)
	return func() { activeServers.CompareAndDelete(key, run) }
}

type ModelOption struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	Variants []string `json:"variants"`
	Context  int      `json:"context,omitempty"`
	Output   int      `json:"output,omitempty"`
	Input    []string `json:"input,omitempty"`
	Free     bool     `json:"free"`
}
type NamedOption struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}
type Options struct {
	Models         []ModelOption   `json:"models"`
	Agents         []NamedOption   `json:"agents"`
	Commands       []NamedOption   `json:"commands"`
	Capabilities   map[string]bool `json:"capabilities"`
	Demo           bool            `json:"demo,omitempty"`
	Available      bool            `json:"available"`
	Reason         string          `json:"reason,omitempty"`
	DefaultModel   string          `json:"defaultModel,omitempty"`
	DefaultAgent   string          `json:"defaultAgent,omitempty"`
	DefaultVariant string          `json:"defaultVariant,omitempty"`
	FreeOnly       bool            `json:"freeOnly,omitempty"`
}

func DemoOptions() Options {
	return Options{Models: []ModelOption{{ID: "demo/simulated", Name: "Simulated OpenCode", Provider: "demo", Variants: []string{"standard", "deep"}, Context: 128000}}, Agents: []NamedOption{{Name: "build", Description: "Demo build agent"}, {Name: "plan", Description: "Demo planning agent"}}, Commands: []NamedOption{{Name: "review", Description: "Show a simulated code review"}, {Name: "explain", Description: "Explain the local demo"}}, Capabilities: map[string]bool{"attachments": true, "permissions": false, "questions": false, "commands": true, "variants": true}, Demo: true, Available: true, Reason: "Simulated events only. No files are changed and no model credits are used."}
}

// Control never accepts native URLs, session IDs, or provider credentials from
// the browser. Interactive replies target only this workspace's active run.
func Control(ctx context.Context, workDir, action string, payload json.RawMessage, env map[string]string) (json.RawMessage, error) {
	if os.Getenv("SHIPYARD_MOCK_AGENTS") == "1" {
		if action == "session.sync" {
			return json.RawMessage(`{"events":[]}`), nil
		}
		if action != "options" {
			return nil, fmt.Errorf("interactive approval replies are unavailable in simulated mode")
		}
		raw, err := json.Marshal(DemoOptions())
		return raw, err
	}
	if action == "options" || action == "session.sync" || action == "subagent.read" {
		if run, ok := activeServers.Load(workspaceKey(workDir)); ok {
			return run.(*activeServer).scopedControl(ctx, workDir, action, payload, env)
		}
		lockValue, _ := optionLocks.LoadOrStore(workspaceKey(workDir), &sync.Mutex{})
		lock := lockValue.(*sync.Mutex)
		lock.Lock()
		defer lock.Unlock()
		if run, ok := activeServers.Load(workspaceKey(workDir)); ok {
			return run.(*activeServer).scopedControl(ctx, workDir, action, payload, env)
		}
		env = privateEnv(env)
		env["SHIPYARD_WORKSPACE_DIR"] = workDir
		port := servePort(env)
		base := "http://" + defaultHost + ":" + port
		cmd, err := serveStarter(ctx, workDir, port, env)
		if err != nil {
			return unavailableOptions(err)
		}
		defer stopServe(cmd)
		client := newHTTPClient()
		if err := waitHealthy(ctx, base, client, env); err != nil {
			return unavailableOptions(err)
		}
		s := &activeServer{base: base, client: client, env: env}
		if action != "options" {
			s.session, err = projectSession(ctx, workDir, base, client, env)
			if err != nil {
				return nil, err
			}
		}
		return s.scopedControl(ctx, workDir, action, payload, env)
	}
	runValue, ok := activeServers.Load(workspaceKey(workDir))
	if !ok {
		if action == "session.interrupt" {
			return json.RawMessage(`{"interrupted":false}`), nil
		}
		return nil, fmt.Errorf("no active OpenCode run is waiting for input")
	}
	run := runValue.(*activeServer)
	if run.env[ChatEnv] != env[ChatEnv] {
		return nil, fmt.Errorf("this chat has no active run")
	}
	if action == "session.interrupt" {
		return requestJSON(ctx, run.client, run.env, "POST", run.base+sessionPath(run.env, run.session)+"/interrupt", nil)
	}
	return run.reply(ctx, action, payload)
}

// A chat is selected by the authenticated orchestrator, never by a native ID.
func (s *activeServer) scopedControl(ctx context.Context, dir, action string, payload json.RawMessage, scope map[string]string) (json.RawMessage, error) {
	copy := *s
	copy.env = make(map[string]string, len(s.env))
	for k, v := range s.env {
		copy.env[k] = v
	}
	copy.env[ChatEnv] = scope[ChatEnv]
	if copy.env[ChatEnv] != s.env[ChatEnv] || copy.session == "" && action != "options" {
		id, err := projectSession(ctx, dir, copy.base, copy.client, copy.env)
		if err != nil {
			return nil, err
		}
		copy.session = id
	}
	if action == "subagent.read" {
		return copy.readSubagent(ctx, payload)
	}
	return copy.control(ctx, dir, action)
}

func (s *activeServer) control(ctx context.Context, dir, action string) (json.RawMessage, error) {
	if action == "options" {
		return s.options(ctx, dir)
	}
	if !v2(s.env) {
		return nil, fmt.Errorf("transcript recovery requires OpenCode 2.1.x")
	}
	event, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"events": []NativeEnvelope{event}})
}

func unavailableOptions(err error) (json.RawMessage, error) {
	return json.Marshal(Options{Models: []ModelOption{}, Agents: []NamedOption{}, Commands: []NamedOption{}, Capabilities: map[string]bool{}, Available: false, Reason: "OpenCode is unavailable: " + safeError([]byte(err.Error()), nil)})
}

func (s *activeServer) options(ctx context.Context, dir string) (json.RawMessage, error) {
	out := Options{Models: []ModelOption{}, Agents: []NamedOption{}, Commands: []NamedOption{}, Available: true, Capabilities: map[string]bool{"attachments": true, "permissions": true, "questions": true, "commands": true, "variants": true}}
	out.FreeOnly = freeModelsOnly(s.env)
	query := ""
	prefix := ""
	if v2(s.env) {
		prefix = "/api"
		values := url.Values{}
		values.Set("location[directory]", dir)
		query = "?" + values.Encode()
	}
	get := func(path string) (any, error) {
		raw, err := requestJSON(ctx, s.client, s.env, "GET", s.base+prefix+path+query, nil)
		if err != nil {
			return nil, err
		}
		var value any
		err = json.Unmarshal(raw, &value)
		if v2(s.env) {
			value = object(value)["data"]
		}
		return value, err
	}
	modelsPath := "/provider"
	if v2(s.env) {
		modelsPath = "/model"
	}
	modelsValue, err := get(modelsPath)
	if err != nil {
		return nil, err
	}
	addModel := func(provider string, model map[string]any) {
		free := anonymousFreeModel(provider, model)
		if out.FreeOnly && !free && !connectedModel(s.env, provider, model) {
			return
		}
		if enabled, ok := model["enabled"].(bool); ok && !enabled {
			return
		}
		id := str(model["id"])
		if id == "" {
			return
		}
		variants := []string{}
		switch values := model["variants"].(type) {
		case map[string]any:
			for key := range values {
				variants = append(variants, key)
			}
		case []any:
			for _, value := range values {
				if id := str(object(value)["id"]); id != "" {
					variants = append(variants, id)
				}
			}
		}
		sort.Strings(variants)
		contextLimit, _ := object(model["limit"])["context"].(float64)
		name := str(model["name"])
		if name == "" {
			name = id
		}
		outputLimit, _ := object(model["limit"])["output"].(float64)
		input := []string{}
		for _, modality := range array(object(model["capabilities"])["input"]) {
			if value := str(modality); value != "" {
				input = append(input, value)
			}
		}
		out.Models = append(out.Models, ModelOption{ID: provider + "/" + id, Name: name, Provider: provider, Variants: variants, Context: int(contextLimit), Output: int(outputLimit), Input: input, Free: free})
	}
	if v2(s.env) {
		for _, item := range array(modelsValue) {
			model := object(item)
			addModel(str(model["providerID"]), model)
		}
	} else {
		providers := object(modelsValue)
		connected := map[string]bool{}
		for _, id := range array(providers["connected"]) {
			connected[str(id)] = true
		}
		for _, providerValue := range array(providers["all"]) {
			provider := object(providerValue)
			providerID := str(provider["id"])
			if !connected[providerID] {
				continue
			}
			for _, model := range object(provider["models"]) {
				addModel(providerID, object(model))
			}
		}
	}
	if value, err := get("/agent"); err == nil {
		for _, item := range array(value) {
			info := object(item)
			if info["hidden"] == true || info["mode"] == "subagent" {
				continue
			}
			name := str(info["name"])
			if v2(s.env) {
				name = str(info["id"])
			}
			if name != "" {
				out.Agents = append(out.Agents, NamedOption{Name: name, Description: str(info["description"])})
			}
		}
	} else {
		return nil, err
	}
	if value, err := get("/command"); err == nil {
		for _, item := range array(value) {
			info := object(item)
			if name := str(info["name"]); name != "" {
				out.Commands = append(out.Commands, NamedOption{Name: name, Description: str(info["description"])})
			}
		}
	} else {
		out.Capabilities["commands"] = false
	}
	if len(out.Models) == 0 {
		out.Reason = "No enabled models are available in this project's OpenCode runtime."
		if out.FreeOnly {
			out.Reason = "No coding models are available. Connect a model provider in Settings or try again."
		}
		out.Available = false
	} else {
		sort.Slice(out.Models, func(i, j int) bool { return out.Models[i].ID < out.Models[j].ID })
		for _, model := range out.Models {
			if !out.FreeOnly || model.Free {
				out.DefaultModel = model.ID
				break
			}
		}
		id := s.session
		if id == "" {
			checkpointPath, err := chatCheckpoint(dir, s.env)
			if err != nil {
				return nil, err
			}
			if checkpoint, err := os.ReadFile(checkpointPath); err == nil {
				id = strings.TrimSpace(string(checkpoint))
			}
		}
		if v2(s.env) && id != "" && !strings.ContainsAny(id, "/\\\r\n\x00") {
			if raw, err := requestJSON(ctx, s.client, s.env, "GET", s.base+sessionPath(s.env, id), nil); err == nil {
				var response map[string]any
				if json.Unmarshal(raw, &response) == nil {
					session := object(response["data"])
					ref := object(session["model"])
					current := str(ref["providerID"]) + "/" + str(ref["id"])
					for _, model := range out.Models {
						if model.ID == current && (!out.FreeOnly || model.Free) {
							out.DefaultModel = current
							for _, variant := range model.Variants {
								if variant == str(ref["variant"]) {
									out.DefaultVariant = variant
									break
								}
							}
							break
						}
					}
					out.DefaultAgent = str(session["agent"])
				}
			}
		}
	}
	return json.Marshal(out)
}

func array(v any) []any { a, _ := v.([]any); return a }

func (s *activeServer) reply(ctx context.Context, action string, payload json.RawMessage) (json.RawMessage, error) {
	var input struct {
		RequestID string         `json:"requestID"`
		Reply     string         `json:"reply"`
		Message   string         `json:"message"`
		Answers   [][]string     `json:"answers"`
		Answer    map[string]any `json:"answer"`
		Channel   string         `json:"channel"`
	}
	if len(payload) > 64<<10 || json.Unmarshal(payload, &input) != nil || input.RequestID == "" || len(input.RequestID) > 256 || strings.ContainsAny(input.RequestID, "/\\\x00\r\n") {
		return nil, fmt.Errorf("invalid interactive reply")
	}
	path := s.base + sessionPath(s.env, s.session)
	if !v2(s.env) {
		kind := "/question"
		if action == "permission.reply" {
			kind = "/permission"
		}
		raw, err := requestJSON(ctx, s.client, s.env, "GET", s.base+kind, nil)
		if err != nil {
			return nil, err
		}
		var requests []map[string]any
		if json.Unmarshal(raw, &requests) != nil {
			return nil, fmt.Errorf("invalid pending requests response")
		}
		owned := false
		for _, request := range requests {
			if str(request["id"]) == input.RequestID && str(request["sessionID"]) == s.session {
				owned = true
				break
			}
		}
		if !owned {
			return nil, fmt.Errorf("request is not pending in this project's session")
		}
	}
	switch action {
	case "permission.reply":
		if input.Reply != "once" && input.Reply != "always" && input.Reply != "reject" {
			return nil, fmt.Errorf("invalid permission decision")
		}
		if v2(s.env) {
			path += "/permission/" + url.PathEscape(input.RequestID) + "/reply"
			_, err := requestJSON(ctx, s.client, s.env, "POST", path, map[string]any{"decision": input.Reply, "message": input.Message})
			if err != nil {
				return nil, err
			}
		} else {
			_, err := requestJSON(ctx, s.client, s.env, "POST", s.base+"/permission/"+url.PathEscape(input.RequestID)+"/reply", map[string]string{"reply": input.Reply})
			if err != nil {
				return nil, err
			}
		}
	case "question.reply", "question.reject":
		if v2(s.env) {
			path += "/form/" + url.PathEscape(input.RequestID)
			if action == "question.reject" {
				message := input.Message
				if message == "" {
					message = "The user skipped this question. Continue without this answer."
				}
				path += "?message=" + url.QueryEscape(message)
				if _, err := requestJSON(ctx, s.client, s.env, "DELETE", path, nil); err != nil {
					return nil, err
				}
			} else {
				answer := input.Answer
				if answer == nil {
					answer = map[string]any{}
					for i, answers := range input.Answers {
						if len(answers) == 1 {
							answer[fmt.Sprintf("q%d", i)] = answers[0]
						} else {
							answer[fmt.Sprintf("q%d", i)] = answers
						}
					}
				}
				if _, err := requestJSON(ctx, s.client, s.env, "POST", path+"/reply", map[string]any{"answer": answer}); err != nil {
					return nil, err
				}
			}
		} else {
			endpoint := s.base + "/question/" + url.PathEscape(input.RequestID)
			body := any(nil)
			if action == "question.reply" {
				endpoint += "/reply"
				body = map[string]any{"answers": input.Answers}
			} else {
				endpoint += "/reject"
			}
			if _, err := requestJSON(ctx, s.client, s.env, "POST", endpoint, body); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("unsupported agent action %q", action)
	}
	return json.RawMessage(`{"ok":true}`), nil
}
