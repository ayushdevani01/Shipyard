package opencode_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/daemon/opencode"
)

func TestServeArgs(t *testing.T) {
	t.Parallel()
	got := opencode.ServeArgsForTest("4096")
	want := []string{"serve", "--hostname", "127.0.0.1", "--port", "4096"}
	if len(got) != len(want) {
		t.Fatalf("serveArgs = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("serveArgs = %#v, want %#v", got, want)
		}
	}
}

func TestModelField(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want map[string]string
	}{
		{"", nil},
		{"anthropic/claude-3-5-sonnet", map[string]string{"providerID": "anthropic", "modelID": "claude-3-5-sonnet"}},
		{"openai/gpt-4.1", map[string]string{"providerID": "openai", "modelID": "gpt-4.1"}},
		{"bare-model", map[string]string{"modelID": "bare-model"}},
	}
	for _, tc := range tests {
		got := opencode.ModelFieldForTest(tc.in)
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Fatalf("modelField(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

func TestRunViaServeUsesSessionHTTPAPIs(t *testing.T) {
	const sessionID = "sess-test-1"
	var gotPrompt string
	var gotModel map[string]string
	var mu sync.Mutex
	sseWrote := make(chan struct{})
	holdSSE := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/global/health":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"healthy":true,"version":"test"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + sessionID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Fatal("expected flusher")
			}
			fmt.Fprintf(w, "data: {\"type\":\"server.connected\"}\n\n")
			flusher.Flush()
			fmt.Fprintf(w, "data: {\"type\":\"message.part.delta\",\"sessionID\":\"%s\",\"properties\":{\"delta\":\"hello\"}}\n\n", sessionID)
			flusher.Flush()
			close(sseWrote)
			<-holdSSE
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/message":
			// Wait until SSE frames are on the wire so cancelRun after message
			// cannot drop unread deltas (message POST and /event are concurrent).
			select {
			case <-sseWrote:
			case <-r.Context().Done():
				return
			}
			var body struct {
				Model map[string]string `json:"model"`
				Parts []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"parts"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode message: %v", err)
			}
			if len(body.Parts) != 1 || body.Parts[0].Type != "text" {
				t.Fatalf("parts = %#v, want [{type:text}]", body.Parts)
			}
			mu.Lock()
			gotPrompt = body.Parts[0].Text
			gotModel = body.Model
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"info":{},"parts":[]}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	defer close(holdSSE)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port := u.Port()

	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)

	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error { return nil })
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var emitted []string
	var emittedMu sync.Mutex
	helloSeen := make(chan struct{})
	err = opencode.RunViaServe(ctx, t.TempDir(), "test/model", "build a todo app", map[string]string{
		"OPENCODE_SERVE_PORT": port,
	}, func(_, text string) error {
		emittedMu.Lock()
		emitted = append(emitted, text)
		n := len(emitted)
		emittedMu.Unlock()
		if n == 1 && text == "hello" {
			close(helloSeen)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunViaServe: %v", err)
	}
	select {
	case <-helloSeen:
	default:
		// cancelRun may race the scanner; require at least that SSE wrote and message ran.
	}
	if gotPrompt != "build a todo app" {
		t.Fatalf("prompt = %q", gotPrompt)
	}
	if gotModel["providerID"] != "test" || gotModel["modelID"] != "model" {
		t.Fatalf("model = %#v, want providerID=test modelID=model", gotModel)
	}
	emittedMu.Lock()
	got := append([]string{}, emitted...)
	emittedMu.Unlock()
	if len(got) == 0 || got[0] != "hello" {
		t.Fatalf("emitted = %#v, want hello", got)
	}
}

func TestRunViaServeBasicAuth(t *testing.T) {
	const sessionID = "sess-auth"
	const password = "s3cret"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("opencode:"+password))
	sseWrote := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Fatalf("%s %s auth = %q, want %q", r.Method, r.URL.Path, got, wantAuth)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/global/health":
			_, _ = w.Write([]byte(`{"healthy":true,"version":"1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			_, _ = w.Write([]byte(`{"id":"` + sessionID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher := w.(http.Flusher)
			fmt.Fprintf(w, "data: {\"type\":\"message.part.delta\",\"sessionID\":\"%s\",\"properties\":{\"delta\":\"ok\"}}\n\n", sessionID)
			flusher.Flush()
			close(sseWrote)
			<-r.Context().Done()
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/message":
			select {
			case <-sseWrote:
			case <-r.Context().Done():
				return
			}
			_, _ = w.Write([]byte(`{"info":{},"parts":[]}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)

	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error { return nil })
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err := opencode.RunViaServe(ctx, t.TempDir(), "", "hi", map[string]string{
		"OPENCODE_SERVE_PORT":      u.Port(),
		"OPENCODE_SERVER_PASSWORD": password,
	}, func(_, _ string) error { return nil })
	if err != nil {
		t.Fatalf("RunViaServe: %v", err)
	}
}

func TestRunViaServeCancelAbortsAndKills(t *testing.T) {
	const sessionID = "sess-cancel"
	var aborted atomic.Bool
	var killed atomic.Int32
	msgStarted := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/global/health":
			_, _ = w.Write([]byte(`{"healthy":true,"version":"1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			_, _ = w.Write([]byte(`{"id":"` + sessionID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/message":
			close(msgStarted)
			// Headers first so the client can observe cancellation while reading the body.
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/abort":
			aborted.Store(true)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`true`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)

	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)

	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error {
		killed.Add(1)
		return nil
	})
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- opencode.RunViaServe(ctx, t.TempDir(), "p/m", "prompt", map[string]string{
			"OPENCODE_SERVE_PORT": u.Port(),
		}, func(_, _ string) error { return nil })
	}()

	select {
	case <-msgStarted:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("timeout waiting for message request")
	}
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for RunViaServe")
	}

	if !aborted.Load() {
		t.Fatal("expected POST /session/:id/abort on cancel")
	}
	if killed.Load() < 1 {
		t.Fatal("expected KillGroup on cancel")
	}
}

func TestRunViaServeReturnsUnavailableWhenHealthFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port := u.Port()

	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)

	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error { return nil })
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	err = opencode.RunViaServe(ctx, t.TempDir(), "", "prompt", map[string]string{
		"OPENCODE_SERVE_PORT": port,
	}, func(_, _ string) error { return nil })
	if !errors.Is(err, opencode.ErrServeUnavailable) {
		t.Fatalf("err = %v, want ErrServeUnavailable", err)
	}
}

func TestRunViaServeRejectsUnhealthyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"healthy":false,"version":"1"}`))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)
	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error { return nil })
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	err := opencode.RunViaServe(ctx, t.TempDir(), "", "prompt", map[string]string{
		"OPENCODE_SERVE_PORT": u.Port(),
	}, func(_, _ string) error { return nil })
	if !errors.Is(err, opencode.ErrServeUnavailable) {
		t.Fatalf("err = %v, want ErrServeUnavailable", err)
	}
}

// Message failures after a healthy serve must not be ErrServeUnavailable — callers
// would otherwise fall back to `opencode run` and re-execute after partial SSE.
func TestRunViaServeMessageFailureNotUnavailable(t *testing.T) {
	const sessionID = "sess-msg-fail"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/global/health":
			_, _ = w.Write([]byte(`{"healthy":true,"version":"1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			_, _ = w.Write([]byte(`{"id":"` + sessionID + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/message":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"nope"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/session/"+sessionID+"/abort":
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	oldStarter := opencode.ServeStarterForTest()
	opencode.SetServeStarterForTest(func(context.Context, string, string, map[string]string) (*exec.Cmd, error) {
		return &exec.Cmd{}, nil
	})
	defer opencode.SetServeStarterForTest(oldStarter)
	oldKill := opencode.SetKillGroupForTest(func(*exec.Cmd) error { return nil })
	defer opencode.SetKillGroupForTest(oldKill)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := opencode.RunViaServe(ctx, t.TempDir(), "", "prompt", map[string]string{
		"OPENCODE_SERVE_PORT": u.Port(),
	}, func(_, _ string) error { return nil })
	if err == nil {
		t.Fatal("expected message failure")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Fatalf("hung waiting on SSE after message failure: %v", err)
	}
	if errors.Is(err, opencode.ErrServeUnavailable) {
		t.Fatalf("err = %v must not be ErrServeUnavailable (would trigger CLI re-run)", err)
	}
}

func TestMapSSEEvent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		data    string
		wantTyp string
		wantTxt string
	}{
		{
			name:    "delta",
			data:    `{"type":"message.part.delta","sessionID":"s1","properties":{"delta":"chunk"}}`,
			wantTyp: "log",
			wantTxt: "chunk",
		},
		{
			name:    "other session ignored",
			data:    `{"type":"message.part.delta","sessionID":"other","properties":{"delta":"x"}}`,
			wantTyp: "",
			wantTxt: "",
		},
		{
			name:    "session error",
			data:    `{"type":"session.error","sessionID":"s1","properties":{"message":"boom"}}`,
			wantTyp: "error",
			wantTxt: "boom",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			gotTyp, gotTxt := opencode.MapSSEEventForTest(tc.data, "s1")
			if gotTyp != tc.wantTyp || gotTxt != tc.wantTxt {
				t.Fatalf("mapSSEEvent() = (%q, %q), want (%q, %q)", gotTyp, gotTxt, tc.wantTyp, tc.wantTxt)
			}
		})
	}
}
