package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/auth"
	"github.com/ayushdevani01/shipyard/src/service/deploy"
	"github.com/ayushdevani01/shipyard/src/service/microvm"
	"github.com/ayushdevani01/shipyard/src/service/orch"
	"github.com/ayushdevani01/shipyard/src/service/postgres"
	"github.com/ayushdevani01/shipyard/src/service/ratelimit"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func testServer(t *testing.T, daemonAddr string) http.Handler {
	t.Helper()
	h, _ := testServerWithOrch(t, daemonAddr)
	return h
}

func testServerWithOrch(t *testing.T, daemonAddr string) (http.Handler, *orch.Orchestrator) {
	t.Helper()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	v, err := auth.NewVerifier(t.Context(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}

	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	o := orch.New(orch.Config{
		Store:    repo.NewMemoryStore(),
		Postgres: postgres.NewMemory(),
		MicroVM:  microvm.NewFake(),
		Hub:      stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Deployer: deploy.NewService(
			deploy.Config{BaseDomain: "shipyard.test"},
			deploy.NewFakeBuilder(),
			deploy.NewFakeRunner(),
			deploy.NewFakeRouter(),
		),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		DaemonAddr:     daemonAddr,
	})

	limiter := ratelimit.NewMemory(ratelimit.Config{Limit: 1000, Window: time.Minute})
	return NewServer(Config{
		Orchestrator: o,
		Auth:         v,
		Limiter:      limiter,
	}), o
}

func testWebhookServer(t *testing.T, webhookSecret []byte) http.Handler {
	t.Helper()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}

	v, err := auth.NewVerifier(t.Context(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}

	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	o := orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
		WebhookSecret:  webhookSecret,
	})

	return NewServer(Config{
		Orchestrator: o,
		Auth:         v,
	})
}

func githubWebhookSignature(secret, payload []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestHealth(t *testing.T) {
	t.Parallel()

	srv := testServer(t, "")
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestCreateProjectStartPrompt(t *testing.T) {
	t.Parallel()

	daemonAddr := orch.StartTestDaemon(t)
	srv := testServer(t, daemonAddr)

	// Create project
	body := bytes.NewBufferString(`{"name":"Demo","slug":"demo","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", body)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}

	var project struct {
		ID         string `json:"id"`
		PreviewURL string `json:"previewUrl"`
		Slug       string `json:"slug"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.PreviewURL != "http://preview.test/demo" {
		t.Fatalf("create previewUrl = %q, want http://preview.test/demo", project.PreviewURL)
	}

	// Start project
	req = httptest.NewRequest(http.MethodPost, "/v1/projects/"+project.ID+"/start", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("start status = %d body=%s", rec.Code, rec.Body.String())
	}
	var started struct {
		PreviewURL string `json:"previewUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	if started.PreviewURL != "http://preview.test/demo" {
		t.Fatalf("start previewUrl = %q, want http://preview.test/demo", started.PreviewURL)
	}

	// List/get expose previewUrl
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+project.ID, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got struct {
		PreviewURL string `json:"previewUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if got.PreviewURL != "http://preview.test/demo" {
		t.Fatalf("get previewUrl = %q, want http://preview.test/demo", got.PreviewURL)
	}

	// Create session
	req = httptest.NewRequest(http.MethodPost, "/v1/projects/"+project.ID+"/sessions", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("session status = %d body=%s", rec.Code, rec.Body.String())
	}

	var session struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&session); err != nil {
		t.Fatalf("decode session: %v", err)
	}

	// Prompt
	promptBody := bytes.NewBufferString(`{"text":"hello","model":"claude-sonnet","provider":"claude"}`)
	req = httptest.NewRequest(http.MethodPost, "/v1/sessions/"+session.ID+"/prompt", promptBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("prompt status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/sessions/"+session.ID+"/events?after=0&limit=1", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var page struct {
		Events []struct {
			Seq  int64
			Type string
		}
		Running *bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil ||
		page.Running == nil || len(page.Events) != 1 || page.Events[0].Seq != 1 || page.Events[0].Type != "user_message" {
		t.Fatalf("event history status = %d, body = %s, decode error = %v", rec.Code, rec.Body.String(), err)
	}
}

func TestCreateProjectSlugOptionalAndSettingsKeys(t *testing.T) {
	t.Parallel()

	srv := testServer(t, "")

	body := bytes.NewBufferString(`{"name":"My Demo App","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", body)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var project struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&project); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if project.Slug != "my-demo-app" {
		t.Fatalf("slug = %q, want my-demo-app", project.Slug)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/settings/keys", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get settings status = %d body=%s", rec.Code, rec.Body.String())
	}

	putBody := bytes.NewBufferString(`{"openai":"sk-test","anthropic":"sk-ant","claudeOAuth":"oauth-token"}`)
	req = httptest.NewRequest(http.MethodPut, "/v1/settings/keys", putBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	var status struct {
		HasOpenAIKey    bool `json:"hasOpenAIKey"`
		HasAnthropicKey bool `json:"hasAnthropicKey"`
		HasClaudeOAuth  bool `json:"hasClaudeOAuth"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.HasOpenAIKey || !status.HasAnthropicKey || !status.HasClaudeOAuth {
		t.Fatalf("expected all keys set, got %+v", status)
	}

	clearBody := bytes.NewBufferString(`{"openai":"","anthropic":"","claudeOAuth":""}`)
	req = httptest.NewRequest(http.MethodPut, "/v1/settings/keys", clearBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	clearResp := rec.Body.String()
	if err := json.Unmarshal([]byte(clearResp), &status); err != nil {
		t.Fatalf("decode clear status: %v", err)
	}
	if status.HasOpenAIKey || status.HasAnthropicKey || status.HasClaudeOAuth {
		t.Fatalf("expected all keys cleared, got %+v", status)
	}
	if strings.Contains(clearResp, "sk-test") || strings.Contains(clearResp, "oauth-token") {
		t.Fatalf("response echoed plaintext secrets: %s", clearResp)
	}
}

func TestGitHubWebhookPing(t *testing.T) {
	t.Parallel()

	secret := []byte("webhook-test-secret")
	srv := testWebhookServer(t, secret)

	payload := []byte(`{"zen":"Design for failure.","hook_id":1}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/github/webhook", bytes.NewReader(payload))
	req.Header.Set("X-Hub-Signature-256", githubWebhookSignature(secret, payload))
	req.Header.Set("X-GitHub-Event", "ping")
	req.Header.Set("X-GitHub-Delivery", "delivery-abc-123")

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Status string `json:"status"`
		Event  string `json:"event"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != "ok" || resp.Event != "ping" {
		t.Fatalf("response = %+v, want status=ok event=ping", resp)
	}
}

func TestGitHubWebhookBadSignature(t *testing.T) {
	t.Parallel()

	secret := []byte("webhook-test-secret")
	srv := testWebhookServer(t, secret)

	payload := []byte(`{"zen":"Design for failure."}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/github/webhook", bytes.NewReader(payload))
	req.Header.Set("X-Hub-Signature-256", "sha256=deadbeef")
	req.Header.Set("X-GitHub-Event", "ping")
	req.Header.Set("X-GitHub-Delivery", "delivery-bad-sig")

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Error != "invalid signature" {
		t.Fatalf("error = %q, want invalid signature", resp.Error)
	}
}

func TestLegacyGitHubConnectIsRetired(t *testing.T) {
	t.Parallel()

	srv := testServer(t, "127.0.0.1:9")

	createBody := bytes.NewBufferString(`{"name":"GH Connect","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", createBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	connectBody := bytes.NewBufferString(`{"installationId":99,"owner":"acme","repo":"demo","branch":"main"}`)
	req = httptest.NewRequest(http.MethodPost, "/v1/projects/"+created.ID+"/github/connect", connectBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone {
		t.Fatalf("connect status = %d body=%s", rec.Code, rec.Body.String())
	}

	var proj struct {
		GitHubInstallationID int64  `json:"githubInstallationId"`
		GitHubOwner          string `json:"githubOwner"`
		GitHubRepo           string `json:"githubRepo"`
		GitHubBranch         string `json:"githubBranch"`
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if err := json.NewDecoder(rec.Body).Decode(&proj); err != nil {
		t.Fatal(err)
	}
	if proj.GitHubInstallationID != 0 || proj.GitHubOwner != "" || proj.GitHubRepo != "" {
		t.Fatal("retired endpoint persisted an unverified GitHub link")
	}
}

func createProjectAndSession(t *testing.T, srv http.Handler) (projectID, sessionID string) {
	t.Helper()

	// Omit slug — CreateProject slugifies the name; keep name unique for parallel tests.
	body := bytes.NewBufferString(`{"name":"WS Demo ` + fmt.Sprintf("%d", time.Now().UnixNano()) + `","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", body)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var project struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&project); err != nil {
		t.Fatalf("decode project: %v", err)
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/projects/"+project.ID+"/sessions", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("session status = %d body=%s", rec.Code, rec.Body.String())
	}
	var session struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	return project.ID, session.ID
}

func dialSessionWS(t *testing.T, httpURL, sessionID, token string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(httpURL, "http") + "/v1/sessions/" + sessionID + "/ws?token=" + token
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		if resp != nil {
			t.Fatalf("dial WS: %v status=%d", err, resp.StatusCode)
		}
		t.Fatalf("dial WS: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	// Dial returns when the HTTP upgrade completes; give the handler a moment to Hub.Subscribe.
	time.Sleep(20 * time.Millisecond)
	return conn
}

func TestSessionWSRequiresAuth(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}
	o := orch.New(orch.Config{
		Store:          repo.NewMemoryStore(),
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
	})
	// No Auth middleware → handler must reject missing user context.
	h := NewServer(Config{Orchestrator: o})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/v1/sessions/missing/ws"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected dial to fail without auth")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v, want 401", resp)
	}
}

func TestSessionWSNotFound(t *testing.T) {
	t.Parallel()

	srv, _ := testServerWithOrch(t, "")
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/v1/sessions/does-not-exist/ws?token=dev"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected dial to fail for missing session")
	}
	if resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %v, want 404", resp)
	}
}

func TestSessionWSMultiplexJSONEvents(t *testing.T) {
	t.Parallel()

	srv, o := testServerWithOrch(t, "")
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	_, sessionID := createProjectAndSession(t, srv)
	conn := dialSessionWS(t, ts.URL, sessionID, "dev")

	events := []stream.Event{
		stream.NewEvent(stream.EventAgentThinking, map[string]string{"text": "planning"}, time.Now().UnixMilli()),
		stream.NewEvent(stream.EventBuildLog, map[string]string{"text": "npm run build"}, time.Now().UnixMilli()),
		stream.NewEvent(stream.EventAppStdout, map[string]string{"text": "ready"}, time.Now().UnixMilli()),
		stream.NewEvent(stream.EventSessionState, map[string]string{"state": "running", "preview_url": "http://p"}, time.Now().UnixMilli()),
		stream.NewEvent(stream.EventError, map[string]string{"text": "boom"}, time.Now().UnixMilli()),
		stream.NewEvent(stream.EventOutputTruncated, map[string]string{"text": "buffer_cap_exceeded"}, time.Now().UnixMilli()),
	}
	for _, evt := range events {
		if err := o.Hub().Publish(sessionID, evt); err != nil {
			t.Fatalf("Publish %s: %v", evt.Type, err)
		}
	}
	o.Hub().Flush(sessionID)

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotTypes := make([]string, 0, len(events))
	for i := 0; i < len(events); i++ {
		var got stream.Event
		if err := conn.ReadJSON(&got); err != nil {
			t.Fatalf("ReadJSON[%d]: %v (gotTypes=%v)", i, err, gotTypes)
		}
		if got.Type == "" || got.TS == 0 || len(got.Payload) == 0 {
			t.Fatalf("event[%d] incomplete: %+v", i, got)
		}
		gotTypes = append(gotTypes, got.Type)
	}

	want := []string{
		stream.EventAgentThinking,
		stream.EventBuildLog,
		stream.EventAppStdout,
		stream.EventSessionState,
		stream.EventError,
		stream.EventOutputTruncated,
	}
	if strings.Join(gotTypes, ",") != strings.Join(want, ",") {
		t.Fatalf("types = %v, want %v", gotTypes, want)
	}
}

func TestSessionWSUnsubscribesOnDisconnect(t *testing.T) {
	t.Parallel()

	srv, o := testServerWithOrch(t, "")
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	_, sessionID := createProjectAndSession(t, srv)
	conn := dialSessionWS(t, ts.URL, sessionID, "dev")

	// Force disconnect; handler must Unsubscribe + Close without hanging.
	_ = conn.Close()
	time.Sleep(50 * time.Millisecond)

	// Reconnect and still receive events (prior writer cleaned up).
	conn2 := dialSessionWS(t, ts.URL, sessionID, "dev")
	evt := stream.NewEvent(stream.EventBuildLog, map[string]string{"text": "after-reconnect"}, time.Now().UnixMilli())
	if err := o.Hub().Publish(sessionID, evt); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	o.Hub().Flush(sessionID)

	_ = conn2.SetReadDeadline(time.Now().Add(2 * time.Second))
	var got stream.Event
	if err := conn2.ReadJSON(&got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got.Type != stream.EventBuildLog {
		t.Fatalf("type = %q, want %q", got.Type, stream.EventBuildLog)
	}
}

func TestSessionAbortRoute(t *testing.T) {
	t.Parallel()

	srv, o := testServerWithOrch(t, "")
	_, sessionID := createProjectAndSession(t, srv)

	// No daemon dialed → Abort returns ErrNotRunning → 409.
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sessionID+"/abort", strings.NewReader(`{"reason":"stop"}`))
	req.Header.Set("Authorization", "Bearer dev")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("abort without daemon status = %d body=%s, want 409", rec.Code, rec.Body.String())
	}

	// Wire a blocking fake daemon and start a prompt so Abort can succeed.
	projects, err := o.ListProjects(context.Background(), auth.DevUser.Sub, auth.DevUser.Aud)
	if err != nil || len(projects) == 0 {
		t.Fatalf("ListProjects: %v len=%d", err, len(projects))
	}
	fake := &orch.FakeDaemonConn{BlockUntilAbort: true}
	o.SetDaemonConn(projects[0].ID, fake)

	promptReq := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sessionID+"/prompt", strings.NewReader(`{"text":"run","provider":"opencode"}`))
	promptReq.Header.Set("Authorization", "Bearer dev")
	promptReq.Header.Set("Content-Type", "application/json")
	promptRec := httptest.NewRecorder()
	srv.ServeHTTP(promptRec, promptReq)
	if promptRec.Code != http.StatusAccepted {
		t.Fatalf("prompt status = %d body=%s", promptRec.Code, promptRec.Body.String())
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(fake.AttemptedProviders()) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	abortReq := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sessionID+"/abort", strings.NewReader(`{"reason":"user cancelled"}`))
	abortReq.Header.Set("Authorization", "Bearer dev")
	abortReq.Header.Set("Content-Type", "application/json")
	abortRec := httptest.NewRecorder()
	srv.ServeHTTP(abortRec, abortReq)
	if abortRec.Code != http.StatusAccepted {
		t.Fatalf("abort status = %d body=%s, want 202", abortRec.Code, abortRec.Body.String())
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		reasons := fake.AbortedReasons()
		if len(reasons) > 0 {
			if reasons[len(reasons)-1] != "user cancelled" {
				t.Fatalf("abort reason = %q, want user cancelled", reasons[len(reasons)-1])
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for daemon Abort")
}

func TestProjectsOwnerScoped(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	v, err := auth.NewVerifier(t.Context(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	store := repo.NewMemoryStore()
	o := orch.New(orch.Config{
		Store:          store,
		Postgres:       postgres.NewMemory(),
		MicroVM:        microvm.NewFake(),
		Hub:            stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
	})
	srv := NewServer(Config{
		Orchestrator: o,
		Auth:         v,
		Limiter:      ratelimit.NewMemory(ratelimit.Config{Limit: 1000, Window: time.Minute}),
	})

	// Foreign owner project should never appear for DevUser (sub=dev-user).
	foreign := &repo.Project{
		ID:        "foreign-proj",
		OwnerSub:  "other-user",
		AppAud:    "dev",
		Name:      "Secret",
		Slug:      "secret-app",
		Template:  "nextjs-postgres",
		CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateProject(t.Context(), "other-user", foreign); err != nil {
		t.Fatalf("seed foreign project: %v", err)
	}

	body := bytes.NewBufferString(`{"name":"Mine","slug":"mine","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", body)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var mine struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&mine); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", rec.Code, rec.Body.String())
	}
	var list struct {
		Projects []struct {
			ID string `json:"id"`
		} `json:"projects"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Projects) != 1 || list.Projects[0].ID != mine.ID {
		t.Fatalf("list = %+v, want only %s", list.Projects, mine.ID)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+foreign.ID, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get foreign id status = %d, want 404 body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+foreign.Slug, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get foreign slug status = %d, want 404 body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+mine.Slug, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get own slug status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeployStatusAndUndeploy(t *testing.T) {
	t.Parallel()

	srv := testServer(t, "127.0.0.1:9")

	createBody := bytes.NewBufferString(`{"name":"Deploy Demo","template":"nextjs-postgres"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects", createBody)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	// Status before deploy
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+created.ID+"/deploy", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get deploy status = %d body=%s", rec.Code, rec.Body.String())
	}
	var before struct {
		Status    string `json:"status"`
		DeployURL string `json:"deployUrl"`
		URL       string `json:"url"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&before); err != nil {
		t.Fatalf("decode before: %v", err)
	}
	if before.Status != "none" || before.DeployURL != "" || before.URL != "" {
		t.Fatalf("before deploy = %+v, want status=none empty urls", before)
	}

	// Deploy (fake)
	req = httptest.NewRequest(http.MethodPost, "/v1/projects/"+created.ID+"/deploy", bytes.NewBufferString("{}"))
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("deploy status = %d body=%s", rec.Code, rec.Body.String())
	}
	var deployed struct {
		Status    string `json:"status"`
		DeployURL string `json:"deployUrl"`
		URL       string `json:"url"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&deployed); err != nil {
		t.Fatalf("decode deploy: %v", err)
	}
	wantURL := "http://" + created.ID + ".shipyard.test"
	if deployed.Status != "deployed" || deployed.DeployURL != wantURL || deployed.URL != wantURL {
		t.Fatalf("deploy response = %+v, want status=deployed url=%s", deployed, wantURL)
	}

	// Status after deploy
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+created.ID+"/deploy", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get after deploy = %d body=%s", rec.Code, rec.Body.String())
	}
	var after struct {
		Status    string `json:"status"`
		DeployURL string `json:"deployUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&after); err != nil {
		t.Fatalf("decode after: %v", err)
	}
	if after.Status != "deployed" || after.DeployURL != wantURL {
		t.Fatalf("after deploy = %+v, want deployed %s", after, wantURL)
	}

	// Project get includes deployUrl
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get project = %d body=%s", rec.Code, rec.Body.String())
	}
	var project struct {
		DeployURL  string `json:"deployUrl"`
		PreviewURL string `json:"previewUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.DeployURL != wantURL {
		t.Fatalf("project.deployUrl = %q, want %s", project.DeployURL, wantURL)
	}

	// Undeploy
	req = httptest.NewRequest(http.MethodDelete, "/v1/projects/"+created.ID+"/deploy", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("undeploy status = %d body=%s", rec.Code, rec.Body.String())
	}
	var undeployed struct {
		Status    string `json:"status"`
		DeployURL string `json:"deployUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&undeployed); err != nil {
		t.Fatalf("decode undeploy: %v", err)
	}
	if undeployed.Status != "none" || undeployed.DeployURL != "" {
		t.Fatalf("undeploy response = %+v, want status=none empty url", undeployed)
	}

	// Status after undeploy
	req = httptest.NewRequest(http.MethodGet, "/v1/projects/"+created.ID+"/deploy", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get after undeploy = %d body=%s", rec.Code, rec.Body.String())
	}
	var cleared struct {
		Status    string `json:"status"`
		DeployURL string `json:"deployUrl"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&cleared); err != nil {
		t.Fatalf("decode cleared: %v", err)
	}
	if cleared.Status != "none" || cleared.DeployURL != "" {
		t.Fatalf("cleared = %+v, want none", cleared)
	}
}

func TestDeployRequiresAuthAndOwnership(t *testing.T) {
	t.Parallel()

	key, err := secrets.KeyFromBytes([]byte("test-master-key-32-bytes-long!!"))
	if err != nil {
		t.Fatalf("KeyFromBytes: %v", err)
	}
	kms, err := secrets.NewLocalKMS(key)
	if err != nil {
		t.Fatalf("NewLocalKMS: %v", err)
	}
	v, err := auth.NewVerifier(t.Context(), auth.Config{DevAuth: true})
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	root, err := orch.ModuleRoot()
	if err != nil {
		t.Fatalf("ModuleRoot: %v", err)
	}

	store := repo.NewMemoryStore()
	o := orch.New(orch.Config{
		Store:    store,
		Postgres: postgres.NewMemory(),
		MicroVM:  microvm.NewFake(),
		Hub:      stream.NewHub(stream.WithFlushInterval(10 * time.Millisecond)),
		Deployer: deploy.NewService(
			deploy.Config{BaseDomain: "shipyard.test"},
			deploy.NewFakeBuilder(),
			deploy.NewFakeRunner(),
			deploy.NewFakeRouter(),
		),
		Envelope:       secrets.NewEnvelope(kms),
		Templates:      orch.DefaultTemplates(),
		TemplatesDir:   filepath.Join(root, "templates"),
		WorkspaceRoot:  t.TempDir(),
		PreviewBaseURL: "http://preview.test",
	})
	srv := NewServer(Config{
		Orchestrator: o,
		Auth:         v,
		Limiter:      ratelimit.NewMemory(ratelimit.Config{Limit: 1000, Window: time.Minute}),
	})

	foreign := &repo.Project{
		ID:        "foreign-deploy",
		OwnerSub:  "other-user",
		AppAud:    "dev",
		Name:      "Foreign",
		Slug:      "foreign-deploy",
		Template:  "nextjs-postgres",
		CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateProject(t.Context(), "other-user", foreign); err != nil {
		t.Fatalf("seed foreign: %v", err)
	}

	// DevAuth accepts empty token as DevUser — foreign project must still 404.
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		var body *bytes.Buffer
		if method == http.MethodPost {
			body = bytes.NewBufferString("{}")
		}
		var req *http.Request
		if body != nil {
			req = httptest.NewRequest(method, "/v1/projects/"+foreign.ID+"/deploy", body)
		} else {
			req = httptest.NewRequest(method, "/v1/projects/"+foreign.ID+"/deploy", nil)
		}
		req.Header.Set("Authorization", "Bearer dev")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s foreign deploy status = %d, want 404 body=%s", method, rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/projects/missing-id/deploy", nil)
	req.Header.Set("Authorization", "Bearer dev")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing project status = %d, want 404 body=%s", rec.Code, rec.Body.String())
	}
}
