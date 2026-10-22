package orch

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	"github.com/ayushdevani01/shipyard/src/service/stream"
	"google.golang.org/grpc"
)

func TestServerMsgToEventMapsAllProtoPayloads(t *testing.T) {
	t.Parallel()

	const ts int64 = 1_700_000_000_000
	cases := []struct {
		name    string
		msg     *shipyardv1.ServerMsg
		wantTyp string
		want    map[string]string
	}{
		{
			name: "agent_thinking",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_AgentThinking{
				AgentThinking: &shipyardv1.AgentEvent{Text: "plan", TsUnixMs: ts},
			}},
			wantTyp: stream.EventAgentThinking,
			want:    map[string]string{"text": "plan"},
		},
		{
			name: "build_log",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_BuildLog{
				BuildLog: &shipyardv1.AgentEvent{Text: "compile", TsUnixMs: ts},
			}},
			wantTyp: stream.EventBuildLog,
			want:    map[string]string{"text": "compile"},
		},
		{
			name: "app_stdout",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_AppStdout{
				AppStdout: &shipyardv1.AgentEvent{Text: "listening", TsUnixMs: ts},
			}},
			wantTyp: stream.EventAppStdout,
			want:    map[string]string{"text": "listening"},
		},
		{
			name: "error",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_Error{
				Error: &shipyardv1.AgentEvent{Text: "boom", TsUnixMs: ts},
			}},
			wantTyp: stream.EventError,
			want:    map[string]string{"text": "boom"},
		},
		{
			name: "output_truncated",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_OutputTruncated{
				OutputTruncated: &shipyardv1.AgentEvent{Text: "capped", TsUnixMs: ts},
			}},
			wantTyp: stream.EventOutputTruncated,
			want:    map[string]string{"text": "capped"},
		},
		{
			name: "session_state",
			msg: &shipyardv1.ServerMsg{Payload: &shipyardv1.ServerMsg_SessionState{
				SessionState: &shipyardv1.SessionState{State: "running", PreviewUrl: "http://p"},
			}},
			wantTyp: stream.EventSessionState,
			want:    map[string]string{"state": "running", "preview_url": "http://p"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			evt, ok := serverMsgToEvent(tc.msg)
			if !ok {
				t.Fatal("expected mapped event")
			}
			if evt.Type != tc.wantTyp {
				t.Fatalf("type = %q, want %q", evt.Type, tc.wantTyp)
			}
			var got map[string]string
			if err := json.Unmarshal(evt.Payload, &got); err != nil {
				t.Fatalf("payload: %v", err)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Fatalf("payload[%q] = %q, want %q (full=%v)", k, got[k], v, got)
				}
			}
			if tc.name != "session_state" && evt.TS != ts {
				t.Fatalf("ts = %d, want %d", evt.TS, ts)
			}
		})
	}
}

func TestServerMsgToEventNilDropped(t *testing.T) {
	t.Parallel()
	if _, ok := serverMsgToEvent(nil); ok {
		t.Fatal("nil msg should not map")
	}
	if _, ok := serverMsgToEvent(&shipyardv1.ServerMsg{}); ok {
		t.Fatal("empty payload should not map")
	}
}

func TestSendPromptPublishesAllEventTypesToCallback(t *testing.T) {
	t.Parallel()

	addr := StartTestDaemon(t)
	conn, err := DialDaemon(context.Background(), addr, "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	var (
		mu   sync.Mutex
		seen = map[string]int{}
	)
	err = conn.SendPrompt(context.Background(), PromptInput{
		Text:     "ship it",
		Provider: "claude",
	}, func(evt stream.Event) {
		mu.Lock()
		seen[evt.Type]++
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}

	want := []string{
		stream.EventSessionState,
		stream.EventAgentThinking,
		stream.EventBuildLog,
		stream.EventAppStdout,
		stream.EventOutputTruncated,
	}
	mu.Lock()
	defer mu.Unlock()
	for _, typ := range want {
		if seen[typ] == 0 {
			t.Fatalf("missing published event type %q; got %v", typ, seen)
		}
	}
}

func TestSendPromptPublishesConnectIdleBeforePrompt(t *testing.T) {
	t.Parallel()

	// Regression: publish must be registered before ensureSession/recvLoop so
	// the daemon's connect-time session_state idle is not dropped.
	addr := StartTestDaemon(t)
	conn, err := DialDaemon(context.Background(), addr, "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	var (
		mu      sync.Mutex
		sawIdle bool
		states  []string
	)
	err = conn.SendPrompt(context.Background(), PromptInput{
		Text: "idle wire", Provider: "claude",
	}, func(evt stream.Event) {
		if evt.Type != stream.EventSessionState {
			return
		}
		var payload map[string]string
		if err := json.Unmarshal(evt.Payload, &payload); err != nil {
			return
		}
		mu.Lock()
		states = append(states, payload["state"])
		if payload["state"] == "idle" {
			sawIdle = true
		}
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !sawIdle {
		t.Fatalf("expected connect idle session_state via publish; got states %v", states)
	}
}

func TestSendPromptIgnoresStaleDoneBeforeArm(t *testing.T) {
	t.Parallel()

	addr := startStaleDoneDaemon(t)
	conn, err := DialDaemon(context.Background(), addr, "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var gotThinking bool
	err = conn.SendPrompt(ctx, PromptInput{Text: "x", Provider: "claude"}, func(evt stream.Event) {
		if evt.Type == stream.EventAgentThinking {
			gotThinking = true
		}
	})
	if err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}
	if !gotThinking {
		t.Fatal("expected thinking from real prompt; stale done returned early")
	}
}

func TestSendPromptEventsReachHub(t *testing.T) {
	t.Parallel()

	addr := StartTestDaemon(t)
	conn, err := DialDaemon(context.Background(), addr, "")
	if err != nil {
		t.Fatalf("DialDaemon: %v", err)
	}
	defer conn.Close()

	hub := stream.NewHub(stream.WithFlushInterval(5 * time.Millisecond))
	const sessionID = "sess-stream-events"
	w := &eventCollectWriter{want: 3, done: make(chan struct{}, 1)}
	hub.Subscribe(sessionID, w)
	defer hub.Unsubscribe(sessionID, w)

	err = conn.SendPrompt(context.Background(), PromptInput{
		Text: "hub wire", Provider: "claude",
	}, func(evt stream.Event) {
		_ = hub.Publish(sessionID, evt)
	})
	if err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}
	hub.Flush(sessionID)

	select {
	case <-w.done:
	case <-time.After(2 * time.Second):
		t.Fatalf("hub received %d events, want >= 3; types=%v", w.n, w.types)
	}
	has := map[string]bool{}
	for _, typ := range w.types {
		has[typ] = true
	}
	for _, typ := range []string{stream.EventAgentThinking, stream.EventBuildLog, stream.EventSessionState} {
		if !has[typ] {
			t.Fatalf("hub missing %q; got %v", typ, w.types)
		}
	}
}

type eventCollectWriter struct {
	mu    sync.Mutex
	types []string
	n     int
	want  int
	done  chan struct{}
}

func (w *eventCollectWriter) WriteJSON(v any) error {
	evt, ok := v.(stream.Event)
	if !ok {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.types = append(w.types, evt.Type)
	w.n++
	if w.n >= w.want {
		select {
		case w.done <- struct{}{}:
		default:
		}
	}
	return nil
}

func (w *eventCollectWriter) Close() error { return nil }

type staleDoneDaemonServer struct {
	shipyardv1.UnimplementedAgentDaemonServer
}

func (d *staleDoneDaemonServer) Health(_ context.Context, _ *shipyardv1.HealthRequest) (*shipyardv1.HealthReply, error) {
	return &shipyardv1.HealthReply{Ok: true, Version: "test"}, nil
}

func (d *staleDoneDaemonServer) Session(stream grpc.BidiStreamingServer[shipyardv1.ClientMsg, shipyardv1.ServerMsg]) error {
	// Stale terminal before any prompt is processed.
	if err := stream.Send(&shipyardv1.ServerMsg{
		Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "done"},
		},
	}); err != nil {
		return err
	}
	msg, err := stream.Recv()
	if err != nil {
		return err
	}
	if msg.GetPrompt() == nil {
		return nil
	}
	for _, m := range []*shipyardv1.ServerMsg{
		{Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "running"},
		}},
		{Payload: &shipyardv1.ServerMsg_AgentThinking{
			AgentThinking: &shipyardv1.AgentEvent{Text: "real", TsUnixMs: time.Now().UnixMilli()},
		}},
		{Payload: &shipyardv1.ServerMsg_SessionState{
			SessionState: &shipyardv1.SessionState{State: "done"},
		}},
	} {
		if err := stream.Send(m); err != nil {
			return err
		}
	}
	return nil
}

func startStaleDoneDaemon(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gs := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(gs, &staleDoneDaemonServer{})
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String()
}
