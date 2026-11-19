package opencode

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/daemon/proc"
)

const (
	defaultHost   = "127.0.0.1"
	defaultPort   = "4096"
	healthTimeout = 30 * time.Second
)

// ErrServeUnavailable indicates opencode serve could not be started or reached.
var ErrServeUnavailable = fmt.Errorf("opencode serve unavailable")

// EmitFunc delivers mapped stream events to the caller.
type EmitFunc func(eventType, text string) error

// serveStarter starts opencode serve; overridden in tests.
var serveStarter = startServeProcess

// killGroup terminates the serve process group; overridden in tests.
var killGroup = proc.KillGroup

// RunViaServe starts a private local server on a free port, reuses the workspace's
// native session, and stops the server after the turn. Only startup/health errors
// permit CLI fallback; a lost native session must never silently lose context.
func RunViaServe(ctx context.Context, workDir, model, prompt string, env map[string]string, emit EmitFunc) error {
	resolved, err := filepath.Abs(workDir)
	if err != nil {
		return fmt.Errorf("resolve OpenCode workspace: %w", err)
	}
	workDir = resolved
	lockValue, _ := optionLocks.LoadOrStore(workspaceKey(workDir), &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	locked := true
	defer func() {
		if locked {
			lock.Unlock()
		}
	}()
	env = privateEnv(env)
	env["SHIPYARD_WORKSPACE_DIR"] = workDir
	port := servePort(env)
	baseURL := fmt.Sprintf("http://%s:%s", defaultHost, port)

	serveCmd, err := serveStarter(ctx, workDir, port, env)
	if err != nil {
		return fmt.Errorf("%w: start serve: %v", ErrServeUnavailable, err)
	}
	defer stopServe(serveCmd)

	client := newHTTPClient()
	if err := waitHealthy(ctx, baseURL, client, env); err != nil {
		return fmt.Errorf("%w: %v", ErrServeUnavailable, err)
	}
	if relayEnabled(env) && !v2(env) {
		return fmt.Errorf("connected models require OpenCode v2")
	}

	sessionID, err := projectSession(ctx, workDir, baseURL, client, env)
	if err != nil {
		return fmt.Errorf("restore native session: %w", err)
	}
	unregister := registerActive(workDir, baseURL, sessionID, client, env)
	defer unregister()
	lock.Unlock()
	locked = false
	if v2(env) && env[StructuredEnv] == "1" {
		return (&activeServer{base: baseURL, client: client, env: env, session: sessionID}).runTurnV2(ctx, workDir, model, prompt, emit)
	}

	// Child cancel stops the long-lived /event SSE after the turn ends.
	// Without this, <-eventsDone hangs forever on a healthy serve (SSE never EOFs).
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	eventsDone := make(chan struct{})
	eventsReady := make(chan error, 1)
	eventsErr := make(chan error, 1)
	go func() {
		defer close(eventsDone)
		eventsErr <- streamEventsReady(runCtx, baseURL, client, env, sessionID, emit, eventsReady)
	}()
	select {
	case err := <-eventsReady:
		if err != nil {
			return fmt.Errorf("subscribe native session: %w", err)
		}
	case <-ctx.Done():
		return ctx.Err()
	}

	msgDone := make(chan error, 1)
	go func() {
		msgDone <- sendMessage(runCtx, baseURL, client, env, sessionID, model, prompt, emit)
	}()

	select {
	case msgErr := <-msgDone:
		if ctx.Err() != nil {
			cancelRun()
			_ = abortSession(context.Background(), baseURL, client, env, sessionID)
			stopServe(serveCmd)
			<-eventsDone
			return ctx.Err()
		}
		if msgErr != nil {
			cancelRun()
			<-eventsDone
			// Serve was reached (health + session OK). Do not wrap as
			// ErrServeUnavailable — that would make callers fall back to
			// `opencode run` and re-execute the prompt after SSE may have
			// already streamed partial events.
			return fmt.Errorf("send message: %w", msgErr)
		}
		// Message POST returns after the turn; give in-flight SSE frames a
		// moment to land before cancelling the long-lived /event stream.
		select {
		case <-eventsDone:
			if err := <-eventsErr; err != nil && ctx.Err() == nil {
				return fmt.Errorf("native event stream: %w", err)
			}
			return nil
		case <-time.After(100 * time.Millisecond):
			cancelRun()
			<-eventsDone
			return nil
		}
	case <-ctx.Done():
		cancelRun()
		_ = abortSession(context.Background(), baseURL, client, env, sessionID)
		stopServe(serveCmd)
		<-eventsDone
		// Allow the in-flight message request to observe cancel and close.
		select {
		case <-msgDone:
		case <-time.After(2 * time.Second):
		}
		return ctx.Err()
	}
}

func stopServe(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	_ = killGroup(cmd)
}

func servePort(env map[string]string) string {
	if env != nil {
		if p := env["OPENCODE_SERVE_PORT"]; p != "" {
			return p
		}
	}
	if p := os.Getenv("OPENCODE_SERVE_PORT"); p != "" {
		return p
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return defaultPort
	}
	defer listener.Close()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

func serveArgs(port string) []string {
	return []string{"serve", "--hostname", defaultHost, "--port", port}
}

func startServeProcess(ctx context.Context, workDir, port string, env map[string]string) (*exec.Cmd, error) {
	binary, err := serveExecutable()
	if err != nil {
		return nil, err
	}
	cmd, err := proc.StartInGroup(context.Background(), binary, serveArgs(port), proc.StartConfig{
		Dir: workDir,
		Env: envSlice(env),
	})
	if err != nil {
		return nil, err
	}

	// The owner defers stopServe; cancellation must first send /interrupt while
	// the process is still alive. Reap it exactly once.
	go func() { _ = cmd.Wait() }()

	return cmd, nil
}

func serveExecutable() (string, error) {
	if configured := os.Getenv("SHIPYARD_OPENCODE_BIN"); configured != "" {
		return exec.LookPath(configured)
	}
	path, err := exec.LookPath("opencode")
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Ext(path), ".cmd") || strings.EqualFold(filepath.Ext(path), ".bat") {
		// The v2 npm shim invokes a native executable. Launch it directly so
		// Windows needs no command shell and no shell-escaped user arguments.
		candidate := filepath.Join(filepath.Dir(path), "node_modules", "@opencode", "cli", "bin", "opencode.exe")
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
		return "", fmt.Errorf("OpenCode native executable unavailable; install its native Windows package")
	}
	return path, nil
}

func waitDone(cmd *exec.Cmd) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ch)
	}()
	return ch
}

func envSlice(base map[string]string) []string {
	env := os.Environ()
	for k, v := range base {
		env = append(env, k+"="+v)
	}
	return env
}

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: 0}
}

func setAuth(req *http.Request, env map[string]string) {
	password := lookupEnv(env, "OPENCODE_SERVER_PASSWORD")
	if password == "" {
		return
	}
	username := lookupEnv(env, "OPENCODE_SERVER_USERNAME")
	if username == "" {
		username = "opencode"
	}
	token := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	req.Header.Set("Authorization", "Basic "+token)
}

func lookupEnv(env map[string]string, key string) string {
	if env != nil {
		if v := env[key]; v != "" {
			return v
		}
	}
	return os.Getenv(key)
}

func waitHealthy(ctx context.Context, baseURL string, client *http.Client, env map[string]string) error {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	deadline := time.Now().Add(healthTimeout)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/global/health", nil)
		if err != nil {
			return err
		}
		setAuth(req, env)
		resp, err := client.Do(req)
		if err == nil {
			ok := resp.StatusCode == http.StatusOK && decodeHealthy(resp.Body)
			resp.Body.Close()
			if ok && lookupEnv(env, "SHIPYARD_OPENCODE_REQUIRE_V2") != "1" {
				return nil
			}
		} else if resp != nil {
			resp.Body.Close()
		}
		// OpenCode 2 uses /api/info; /global/health returns its HTML app shell.
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/info", nil)
		setAuth(request, env)
		if response, err := client.Do(request); err == nil {
			var info struct {
				Version string `json:"version"`
				PID     int    `json:"pid"`
			}
			ok := response.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&info) == nil && info.Version != "" && info.PID > 0
			response.Body.Close()
			if ok {
				if !strings.HasPrefix(info.Version, "2.1.") {
					return fmt.Errorf("unsupported OpenCode version %s; this adapter requires 2.1.x", info.Version)
				}
				if env != nil {
					env[apiVersionEnv] = "2"
					env["SHIPYARD_OPENCODE_SERVER_VERSION"] = info.Version
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("health check timed out")
}

func decodeHealthy(r io.Reader) bool {
	var body struct {
		Healthy bool `json:"healthy"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return false
	}
	return body.Healthy
}

func createSession(ctx context.Context, baseURL string, client *http.Client, env map[string]string) (string, error) {
	path, body := "/session", "{}"
	if v2(env) {
		path = "/api/session"
		raw, _ := json.Marshal(map[string]any{"location": map[string]string{"directory": env["SHIPYARD_WORKSPACE_DIR"]}})
		body = string(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	setAuth(req, env)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, safeError(body, env))
	}

	var session struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		return "", err
	}
	if session.ID == "" {
		session.ID = session.Data.ID
	}
	if session.ID == "" {
		return "", fmt.Errorf("empty session id")
	}
	return session.ID, nil
}

// modelField maps CLI-style "provider/model" into the OpenAPI model object
// {providerID, modelID}. Bare ids become {modelID} only.
func modelField(model string) map[string]string {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil
	}
	provider, modelID, ok := strings.Cut(model, "/")
	if ok && provider != "" && modelID != "" {
		return map[string]string{
			"providerID": provider,
			"modelID":    modelID,
		}
	}
	return map[string]string{"modelID": model}
}

func sendMessage(ctx context.Context, baseURL string, client *http.Client, env map[string]string, sessionID, model, prompt string, emit EmitFunc) error {
	if v2(env) {
		return sendMessageV2(ctx, baseURL, client, env, sessionID, model, prompt)
	}
	body := map[string]any{
		"parts": []map[string]string{
			{"type": "text", "text": prompt},
		},
	}
	if m := modelField(model); m != nil {
		body["model"] = m
	}
	if variant := env[VariantEnv]; variant != "" {
		body["variant"] = variant
	}
	if agent := env[AgentEnv]; agent != "" {
		body["agent"] = agent
	}
	attachments, err := promptAttachments(env["SHIPYARD_WORKSPACE_DIR"], env)
	if err != nil {
		return err
	}
	parts := []map[string]string{{"type": "text", "text": prompt}}
	for _, file := range attachments {
		parts = append(parts, map[string]string{"type": "file", "url": attachmentURI(file), "mime": file.Mime, "filename": file.Name})
	}
	body["parts"] = parts
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/session/%s/message", baseURL, url.PathEscape(sessionID))
	if command := env[CommandEnv]; command != "" {
		body["command"] = strings.TrimPrefix(command, "/")
		body["arguments"] = prompt
		delete(body, "parts")
		payload, _ = json.Marshal(body)
		endpoint = baseURL + sessionPath(env, sessionID) + "/command"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(payload)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	setAuth(req, env)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("status %d: %s", resp.StatusCode, safeError(raw, env))
	}

	// Response is {info, parts}; stream tokens arrive via SSE /event.
	// Close the body on cancel so a hung server response cannot block forever.
	readDone := make(chan struct{})
	defer close(readDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = resp.Body.Close()
		case <-readDone:
		}
	}()
	var result struct {
		Info  map[string]any   `json:"info"`
		Parts []map[string]any `json:"parts"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&result); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if result.Info["error"] != nil {
		raw, _ := json.Marshal(result.Info["error"])
		return fmt.Errorf("agent returned an error: %s", safeError(raw, env))
	}
	if env[StructuredEnv] == "1" {
		p := newEventProjector(sessionID, env)
		if str(result.Info["id"]) != "" {
			if err := emitEnvelopes(emit, []NativeEnvelope{p.encode("message.updated", map[string]any{"info": result.Info}, nil)}); err != nil {
				return err
			}
		}
		for _, part := range result.Parts {
			if str(part["id"]) != "" {
				if err := emitEnvelopes(emit, []NativeEnvelope{p.encode("message.part.updated", map[string]any{"part": part}, nil)}); err != nil {
					return err
				}
			}
		}
		return ctx.Err()
	}
	var answer strings.Builder
	for _, part := range result.Parts {
		if part["type"] == "text" {
			answer.WriteString(str(part["text"]))
		}
	}
	if answer.Len() > 0 {
		if err := emit("answer", answer.String()); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

// Native session data lives in the workspace's isolated XDG data directory.
// Never silently replace a missing native session with an empty conversation.
var chatIDPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{1,100}$`)
var checkpointLocks sync.Map

func chatCheckpoint(dir string, env map[string]string) (string, error) {
	id := env[ChatEnv]
	if id != "" && !chatIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid chat identity")
	}
	if id == "" || strings.HasPrefix(id, "project-") {
		return filepath.Join(dir, ".opencode", "shipyard-session"), nil
	}
	if !chatIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid chat identity")
	}
	return filepath.Join(dir, ".opencode", "shipyard-sessions", id), nil
}

func projectSession(ctx context.Context, dir, base string, client *http.Client, env map[string]string) (string, error) {
	lockValue, _ := checkpointLocks.LoadOrStore(workspaceKey(dir)+":"+env[ChatEnv], &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	versionPath := filepath.Join(dir, ".opencode", "shipyard-version")
	if version := env["SHIPYARD_OPENCODE_SERVER_VERSION"]; version != "" {
		stored, err := os.ReadFile(versionPath)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if len(stored) > 0 && !strings.HasPrefix(strings.TrimSpace(string(stored)), "2.1.") {
			return "", fmt.Errorf("native session was created with an unsupported OpenCode version")
		}
		if err := os.MkdirAll(filepath.Dir(versionPath), 0700); err != nil {
			return "", err
		}
		if err := os.WriteFile(versionPath, []byte(version+"\n"), 0600); err != nil {
			return "", err
		}
	}
	path, err := chatCheckpoint(dir, env)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		id := strings.TrimSpace(string(raw))
		if id == "" || strings.ContainsAny(id, "/\\\r\n") {
			return "", fmt.Errorf("invalid native session checkpoint")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+sessionPath(env, id), nil)
		if err != nil {
			return "", err
		}
		setAuth(req, env)
		response, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return "", fmt.Errorf("native session unavailable (%d); restore its workspace checkpoint before continuing", response.StatusCode)
		}
		return id, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	id, err := createSession(ctx, base, client, env)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	if err = os.WriteFile(path, []byte(id+"\n"), 0600); err != nil {
		return "", err
	}
	return id, nil
}

func abortSession(ctx context.Context, baseURL string, client *http.Client, env map[string]string, sessionID string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	endpoint := baseURL + sessionPath(env, sessionID) + "/abort"
	if v2(env) {
		endpoint = baseURL + sessionPath(env, sessionID) + "/interrupt"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	setAuth(req, env)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("OpenCode interrupt failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

func streamEvents(ctx context.Context, baseURL string, client *http.Client, env map[string]string, sessionID string, emit EmitFunc) error {
	return streamEventsReady(ctx, baseURL, client, env, sessionID, emit, nil)
}

func streamEventsReady(ctx context.Context, baseURL string, client *http.Client, env map[string]string, sessionID string, emit EmitFunc, ready chan<- error) (result error) {
	return streamEventsProjected(ctx, baseURL, client, env, sessionID, emit, ready, newEventProjector(sessionID, env))
}

func streamEventsProjected(ctx context.Context, baseURL string, client *http.Client, env map[string]string, sessionID string, emit EmitFunc, ready chan<- error, projector *eventProjector) (result error) {
	announced := false
	defer func() {
		if ready != nil && !announced {
			ready <- result
		}
	}()
	path := "/event"
	if v2(env) {
		path = "/api/event"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	setAuth(req, env)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("OpenCode event stream status %d", resp.StatusCode)
	}
	if ready != nil {
		ready <- nil
		announced = true
	}

	// Unblock bufio.Scanner when the run is cancelled (body read may otherwise hang).
	readDone := make(chan struct{})
	defer close(readDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = resp.Body.Close()
		case <-readDone:
		}
	}()

	sc := bufio.NewScanner(resp.Body)
	watchdog := time.AfterFunc(45*time.Second, func() { _ = resp.Body.Close() })
	defer watchdog.Stop()
	sc.Buffer(make([]byte, 64<<10), 2<<20)
	var frame []string
	frameBytes := 0
	dispatch := func() error {
		data := strings.Join(frame, "\n")
		frame = nil
		frameBytes = 0
		if env[StructuredEnv] == "1" {
			return emitEnvelopes(emit, projector.project([]byte(data)))
		}
		evType, text := mapSSEEvent(data, sessionID)
		if text != "" {
			return emit(evType, text)
		}
		return nil
	}
	for sc.Scan() {
		watchdog.Reset(45 * time.Second)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := sc.Text()
		if line == "" {
			if len(frame) > 0 {
				if err := dispatch(); err != nil {
					return err
				}
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			frameBytes += len(line)
			if frameBytes > 2<<20 {
				return fmt.Errorf("native event exceeds 2 MiB limit")
			}
			frame = append(frame, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if len(frame) > 0 {
		if err := dispatch(); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return sc.Err()
}

func mapSSEEvent(data, sessionID string) (eventType, text string) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		return "log", data
	}

	typ, _ := payload["type"].(string)
	if sid, _ := payload["sessionID"].(string); sid != "" && sid != sessionID {
		return "", ""
	}

	switch typ {
	case "message.part.delta":
		if props, ok := payload["properties"].(map[string]any); ok {
			if delta, ok := props["delta"].(string); ok && delta != "" {
				return "log", delta
			}
		}
	case "session.error":
		if props, ok := payload["properties"].(map[string]any); ok {
			if msg, ok := props["message"].(string); ok {
				return "error", msg
			}
		}
	case "message.updated", "message.part.updated":
		if props, ok := payload["properties"].(map[string]any); ok {
			if part, ok := props["part"].(map[string]any); ok {
				if t, ok := part["type"].(string); ok && t == "reasoning" {
					if txt, ok := part["text"].(string); ok && txt != "" {
						return "thinking", txt
					}
				}
				if txt, ok := part["text"].(string); ok && txt != "" {
					return "log", txt
				}
			}
		}
	}
	return "", ""
}
