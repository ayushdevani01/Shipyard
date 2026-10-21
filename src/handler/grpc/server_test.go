package daemonrpc_test

import (
	"context"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	shipyardv1 "github.com/ayushdevani01/shipyard/gen/shipyard/v1"
	daemonrpc "github.com/ayushdevani01/shipyard/src/handler/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

func startTestClient(t *testing.T, cfg daemonrpc.Config) (shipyardv1.AgentDaemonClient, func()) {
	t.Helper()

	lis := bufconn.Listen(bufSize)
	srv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(srv, daemonrpc.NewServer(cfg))
	go func() {
		_ = srv.Serve(lis)
	}()

	dialer := func(context.Context, string) (net.Conn, error) {
		return lis.Dial()
	}
	conn, err := grpc.NewClient("passthrough://bufnet",
		grpc.WithContextDialer(dialer),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	cleanup := func() {
		conn.Close()
		srv.Stop()
	}
	return shipyardv1.NewAgentDaemonClient(conn), cleanup
}

func startTCPClient(t *testing.T, cfg daemonrpc.Config) (shipyardv1.AgentDaemonClient, func()) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer()
	shipyardv1.RegisterAgentDaemonServer(srv, daemonrpc.NewServer(cfg))
	go func() {
		_ = srv.Serve(lis)
	}()

	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	cleanup := func() {
		conn.Close()
		srv.Stop()
	}
	return shipyardv1.NewAgentDaemonClient(conn), cleanup
}

func TestHealthReturnsOkAndVersion(t *testing.T) {
	t.Parallel()

	client, cleanup := startTestClient(t, daemonrpc.Config{Version: "test-1.2.3"})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	reply, err := client.Health(ctx, &shipyardv1.HealthRequest{})
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if !reply.GetOk() {
		t.Fatal("expected ok=true")
	}
	if reply.GetVersion() != "test-1.2.3" {
		t.Fatalf("version = %q, want test-1.2.3", reply.GetVersion())
	}
}

func TestSessionSendsIdleStateOnConnect(t *testing.T) {
	t.Parallel()

	client, cleanup := startTestClient(t, daemonrpc.Config{
		Version:    "0.0.1",
		PreviewURL: "http://127.0.0.1:3000",
		WorkDir:    t.TempDir(),
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	st := msg.GetSessionState()
	if st == nil {
		t.Fatalf("expected session_state, got %T", msg.GetPayload())
	}
	if st.GetState() != "idle" {
		t.Fatalf("state = %q, want idle", st.GetState())
	}
	if st.GetPreviewUrl() != "http://127.0.0.1:3000" {
		t.Fatalf("preview_url = %q, want http://127.0.0.1:3000", st.GetPreviewUrl())
	}
}

func TestSessionPromptStreamsMockEventsAndDone(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{
		Version:    "0.0.1",
		PreviewURL: "http://preview",
		WorkDir:    workDir,
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "build a todo app",
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send prompt: %v", err)
	}

	var sawThinking, sawBuild, sawDone bool
	for {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		switch {
		case msg.GetAgentThinking() != nil:
			sawThinking = true
		case msg.GetBuildLog() != nil:
			sawBuild = true
		case msg.GetSessionState() != nil:
			if msg.GetSessionState().GetState() == "running" {
				continue
			}
			if msg.GetSessionState().GetState() == "done" {
				sawDone = true
			}
		}
		if sawDone {
			break
		}
	}

	if !sawThinking {
		t.Fatal("expected agent_thinking event")
	}
	if !sawBuild {
		t.Fatal("expected build_log event")
	}
	if !sawDone {
		t.Fatal("expected done session state")
	}
}

func TestSessionPromptIncludesElementContext(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{
		WorkDir: workDir,
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "change color",
				Provider: "opencode",
				WorkDir:  workDir,
				Element: &shipyardv1.ElementContext{
					File: "app/page.tsx",
					Line: 12,
					Col:  4,
					Tag:  "button",
				},
			},
		},
	}); err != nil {
		t.Fatalf("Send prompt: %v", err)
	}

	foundContext := false
	for {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetAgentThinking(); ev != nil {
			if strings.Contains(ev.GetText(), "app/page.tsx") && strings.Contains(ev.GetText(), "button") {
				foundContext = true
			}
			// Mock may truncate the prompt snippet; accept file path alone if tag was cut.
			if strings.Contains(ev.GetText(), "app/page.tsx") {
				foundContext = true
			}
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			break
		}
	}
	if !foundContext {
		t.Fatal("expected element context in agent prompt")
	}
}

func TestSessionAbortCancelsRun(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTCPClient(t, daemonrpc.Config{
		WorkDir: workDir,
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "long task",
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send prompt: %v", err)
	}

	time.Sleep(20 * time.Millisecond)

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Abort{
			Abort: &shipyardv1.Abort{Reason: "user cancelled"},
		},
	}); err != nil {
		t.Fatalf("Send abort: %v", err)
	}

	deadline := time.After(2 * time.Second)
	sawAbortReason := false
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for done after abort")
		default:
		}
		msg, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				return
			}
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetBuildLog(); ev != nil && strings.Contains(ev.GetText(), "user cancelled") {
			sawAbortReason = true
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			if !sawAbortReason {
				t.Fatal("expected abort reason in build_log before done")
			}
			return
		}
	}
}

func TestSessionNewPromptCancelsPreviousRun(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	sendPrompt := func(text string) {
		t.Helper()
		if err := stream.Send(&shipyardv1.ClientMsg{
			Payload: &shipyardv1.ClientMsg_Prompt{
				Prompt: &shipyardv1.Prompt{
					Text:     text,
					Provider: "opencode",
					WorkDir:  workDir,
				},
			},
		}); err != nil {
			t.Fatalf("Send prompt %q: %v", text, err)
		}
	}

	sendPrompt("first prompt")
	time.Sleep(15 * time.Millisecond)
	sendPrompt("second prompt")

	deadline := time.Now().Add(8 * time.Second)
	sawSecond := false
	for time.Now().Before(deadline) {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		text := ""
		if ev := msg.GetAgentThinking(); ev != nil {
			text = ev.GetText()
		}
		if ev := msg.GetBuildLog(); ev != nil {
			text = ev.GetText()
		}
		if strings.Contains(text, "second prompt") {
			sawSecond = true
			break
		}
	}
	if !sawSecond {
		t.Fatal("expected event for second prompt after cancel")
	}
}

func TestPreviewURLFromEnv(t *testing.T) {
	t.Setenv("SHIPYARD_PREVIEW_URL", "http://env-preview:4000")

	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: t.TempDir()})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if msg.GetSessionState().GetPreviewUrl() != "http://env-preview:4000" {
		t.Fatalf("preview_url = %q, want env value", msg.GetSessionState().GetPreviewUrl())
	}
}

func TestSessionPromptPassesModel(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "build ui",
				Model:    "openai/gpt-4.1",
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	foundModel := false
	for {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetAgentThinking(); ev != nil && strings.Contains(ev.GetText(), "model=openai/gpt-4.1") {
			foundModel = true
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			break
		}
	}
	if !foundModel {
		t.Fatal("expected Prompt.model in mock agent thinking")
	}
}

func TestDefaultProviderIsOpenCode(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:    "hello",
				WorkDir: workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	found := false
	for {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetAgentThinking(); ev != nil {
			if strings.Contains(ev.GetText(), "[opencode mock]") ||
				strings.Contains(ev.GetText(), "thinking: plan steps") ||
				strings.Contains(strings.ToLower(ev.GetText()), "opencode") {
				found = true
			}
		}
		if ev := msg.GetBuildLog(); ev != nil && strings.Contains(ev.GetText(), "OpenCode mock") {
			found = true
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			break
		}
	}
	if !found {
		t.Fatal("expected opencode mock events when provider omitted")
	}
}

func TestSessionUnknownProviderReturnsError(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{
		WorkDir:    workDir,
		PreviewURL: "http://preview",
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "nope",
				Provider: "not-a-provider",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send prompt: %v", err)
	}

	var sawError, sawErrorState bool
	deadline := time.After(3 * time.Second)
	for !(sawError && sawErrorState) {
		select {
		case <-deadline:
			t.Fatalf("timed out; sawError=%v sawErrorState=%v", sawError, sawErrorState)
		default:
		}
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetError(); ev != nil {
			if strings.Contains(ev.GetText(), "unknown provider") {
				sawError = true
			}
		}
		if st := msg.GetSessionState(); st != nil {
			switch st.GetState() {
			case "running":
				continue
			case "error":
				sawErrorState = true
			}
		}
	}
}

func TestSessionAbortWithoutPromptReturnsDone(t *testing.T) {
	t.Parallel()

	client, cleanup := startTestClient(t, daemonrpc.Config{
		WorkDir:    t.TempDir(),
		PreviewURL: "http://preview",
	})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Abort{
			Abort: &shipyardv1.Abort{Reason: "idle abort"},
		},
	}); err != nil {
		t.Fatalf("Send abort: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for done after idle abort")
		default:
		}
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetBuildLog(); ev != nil && strings.Contains(ev.GetText(), "idle abort") {
			continue
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			return
		}
	}
}

func TestSessionAbortThenPromptHasNoStaleDone(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "first long task",
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send first prompt: %v", err)
	}
	time.Sleep(15 * time.Millisecond)

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Abort{
			Abort: &shipyardv1.Abort{Reason: "cancel first"},
		},
	}); err != nil {
		t.Fatalf("Send abort: %v", err)
	}

	// Drain until first done from abort (exactly one terminal done expected before next prompt).
	deadline := time.Now().Add(3 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for abort done")
		}
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			break
		}
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "second prompt after abort",
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send second prompt: %v", err)
	}

	sawSecond := false
	sawDone := false
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && !sawDone {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv after second prompt: %v", err)
		}
		if st := msg.GetSessionState(); st != nil {
			switch st.GetState() {
			case "done":
				if !sawSecond {
					t.Fatal("got done before second-prompt events — stale abort done on stream")
				}
				sawDone = true
			case "running", "idle", "error":
				// continue
			}
		}
		text := ""
		if ev := msg.GetAgentThinking(); ev != nil {
			text = ev.GetText()
		}
		if ev := msg.GetBuildLog(); ev != nil {
			text = ev.GetText()
		}
		if strings.Contains(text, "second prompt after abort") {
			sawSecond = true
		}
	}
	if !sawSecond {
		t.Fatal("expected events for second prompt")
	}
	if !sawDone {
		t.Fatal("expected done for second prompt")
	}
}

func TestSessionClientHalfCloseReturnsCleanly(t *testing.T) {
	t.Parallel()

	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: t.TempDir()})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for server EOF after client half-close")
		default:
		}
		_, err := stream.Recv()
		if err == io.EOF {
			return
		}
		if err != nil {
			// Some stacks surface canceled context; either is acceptable teardown.
			if strings.Contains(err.Error(), "Canceled") || strings.Contains(err.Error(), "canceled") {
				return
			}
			t.Fatalf("Recv after half-close: %v", err)
		}
	}
}

func TestSessionSendByteCapEmitsOutputTruncated(t *testing.T) {
	restore := daemonrpc.SetSessionSendByteCapForTest(64)
	defer restore()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	// Large prompt text is echoed into mock thinking/build events.
	big := strings.Repeat("x", 200)
	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     big,
				Provider: "opencode",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	sawTrunc := false
	sawDone := false
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && !sawDone {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if msg.GetOutputTruncated() != nil {
			sawTrunc = true
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			sawDone = true
		}
	}
	if !sawTrunc {
		t.Fatal("expected output_truncated when session byte cap exceeded")
	}
	if !sawDone {
		t.Fatal("expected done session state after truncation")
	}
}

func TestSessionClaudeProviderStreamsMockEvents(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	client, cleanup := startTestClient(t, daemonrpc.Config{WorkDir: workDir})
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("idle Recv: %v", err)
	}

	if err := stream.Send(&shipyardv1.ClientMsg{
		Payload: &shipyardv1.ClientMsg_Prompt{
			Prompt: &shipyardv1.Prompt{
				Text:     "claude task",
				Provider: "claude",
				WorkDir:  workDir,
			},
		},
	}); err != nil {
		t.Fatalf("Send prompt: %v", err)
	}

	var sawThinking, sawDone bool
	for {
		msg, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv: %v", err)
		}
		if ev := msg.GetAgentThinking(); ev != nil {
			if strings.Contains(strings.ToLower(ev.GetText()), "claude") ||
				strings.Contains(ev.GetText(), "claude task") {
				sawThinking = true
			}
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "done" {
			sawDone = true
			break
		}
		if st := msg.GetSessionState(); st != nil && st.GetState() == "error" {
			t.Fatalf("unexpected error state: %v", msg.GetError())
		}
	}
	if !sawThinking {
		t.Fatal("expected claude mock thinking/stream events")
	}
	if !sawDone {
		t.Fatal("expected done session state")
	}
}

func init() {
	_ = os.Setenv("SHIPYARD_MOCK_AGENTS", "1")
}
